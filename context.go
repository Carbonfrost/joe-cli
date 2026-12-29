// Copyright 2025, 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"math/big"
	"net"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/Carbonfrost/joe-cli/internal/privatekey"
	"github.com/Carbonfrost/joe-cli/internal/support"
)

// Context provides the context in which the app, command, or flag is executing or initializing.
// Context is used to facilitate interactions with the Joe-cli application context
// that is currently being initialized or executed.  It wraps context.Context and
// can be obtained from FromContext
type Context struct {

	// Stdout is the output writer to Stdout
	Stdout Writer

	// Stderr is the output writer to Stderr
	Stderr Writer

	// Stdin is the input reader
	Stdin io.Reader

	// FS is the file system used by the context.
	// If the FS implements func OpenContext(context.Context, string)(fs.File, error), note that
	// this will be called instead of Open in places where the Context is available.
	// For os.File this means that if the context has a Deadline, SetReadDeadline
	// and/or SetWriteDeadline will be set.  Clients can implement similar functions in their
	// own fs.File implementations provided from an FS implementation.
	FS fs.FS

	lookupCore
	state contextState
}

// WalkFunc provides the callback for the Walk function
type WalkFunc func(cmd *Context) error

// internalContext provides the context-specific mechanism
// for resolving bindings and values for the command or option.
// This is used as a BindingLookup when wrapped by newBindingLookup
type internalContext interface {
	lookupCore
	Raw(name string) []string
	RawOccurrences(name string) []string
	Bindings(name string) [][]string
	BindingNames() []string
	OccurrenceValue(name string, index int) any
	OccurrenceValues(name string) []any
}

// contextState represents the internal state of a Context, which varies
// based on how the context was created (child vs wrapped)
type contextState interface {
	getInternal() internalContext
	getTarget() target
	getParent() *Context
	getTiming() Timing
	getOrigin() *Context
	getRef() context.Context
	updateRef(context.Context)
	close()
}

// childContextState represents state for a context created for a target or child
type childContextState struct {
	internalCtx internalContext
	tgt         target
	par         *Context
	tim         Timing
	ref         context.Context // TODO Would be better for this to be on root only
	sealed      bool
}

// wrappedContextState represents state for a shallow clone created by middleware
type wrappedContextState struct {
	orig   *Context
	ref    context.Context
	sealed bool
}

func (s *childContextState) getInternal() internalContext { return s.internalCtx }
func (s *childContextState) getTarget() target            { return s.tgt }
func (s *childContextState) getParent() *Context          { return s.par }
func (s *childContextState) getTiming() Timing            { return s.tim }
func (s *childContextState) getOrigin() *Context          { return nil }
func (s *childContextState) getRef() context.Context      { return s.ref }
func (s *childContextState) updateRef(c context.Context) {
	s.demandUnsealed()
	s.ref = c
}
func (s *childContextState) close() {
	s.demandUnsealed()
	if s.getParent() != nil {
		s.getParent().state.updateRef(s.getRef())
	}
}
func (s *childContextState) demandUnsealed() {
	if s.sealed {
		panic("unexpected mutation of internal context state")
	}
}

// wrappedContextState methods - delegates to origin for most state
func (s *wrappedContextState) getInternal() internalContext { return s.orig.state.getInternal() }
func (s *wrappedContextState) getTarget() target            { return s.orig.target() }
func (s *wrappedContextState) getParent() *Context          { return s.orig.state.getParent() }
func (s *wrappedContextState) getTiming() Timing            { return s.orig.state.getTiming() }
func (s *wrappedContextState) getOrigin() *Context          { return s.orig }
func (s *wrappedContextState) getRef() context.Context      { return s.ref }
func (s *wrappedContextState) updateRef(c context.Context) {
	s.demandUnsealed()
	s.ref = c
	s.orig.state.updateRef(c)
}
func (s *wrappedContextState) close() {
	s.demandUnsealed()
	s.orig.state.updateRef(s.getRef())
}
func (s *wrappedContextState) demandUnsealed() {
	if s.sealed {
		panic("unexpected mutation of internal context state")
	}
}

type bindingLookupWrapper struct {
	internalContext
	Lookup
}

type parentLookup struct {
	lookupCore // delegates to the internal context
	parent     lookupCore
}

type valueTarget struct {
	targetSupport

	v    any
	name string
}

type haveLocalArgs interface {
	LocalArgs() []*Arg
}

// ContextPath provides a list of strings that name each one of the parent components
// in the context.  Each string follows the form:
//
//	command  a command matching the name "command"
//	-flag    a flag matching the flag name
//	<arg>    an argument matching the arg name
type ContextPath []string

type contextPathPattern struct {
	parts []string
}

// contextKeyType is the type of the key referencing *Context
type contextKeyType struct{}

const (
	synopsisKey          = privatekey.Synopsis
	completionRequestKey = privatekey.CompletionRequest
	valueHelpTextKey     = privatekey.ValueHelpText
)

var (
	// ErrSkipCommand is used as a return value from WalkFunc to indicate that the command in the call is to be skipped.
	// This is also used to by ExecuteSubcommand (or HandleCommandNotFound) to indicate that no command should
	// be executed.
	ErrSkipCommand = errors.New("skip this command")

	// ErrTimingTooLate occurs when attempting to run an action in a pipeline
	// when the pipeline is later than requested by the action.
	ErrTimingTooLate = errors.New("too late for requested action timing")

	// ErrContextCycle occurs when setting the context to one derived from the
	// *Context itself rather than from its Context() method, which would cause
	// lookups to recurse indefinitely.
	ErrContextCycle = errors.New("context cycle: derive from Context() instead of *Context itself")
)

// FromContext obtains the Context, which faciliates interactions with the application
// that is initializing or running. If the argument is nil, the return value will be.
// Otherwise, if it can't be found, it panics
func FromContext(ctx context.Context) *Context {
	c, ok := TryFromContext(ctx)
	if !ok {
		panic("ctx does not provide *cli.Context")
	}
	return c
}

// TryFromContext obtains the context if it is present.
func TryFromContext(ctx context.Context) (*Context, bool) {
	if ctx == nil {
		return nil, false
	}
	return fromContext(ctx)
}

func fromContext(ctx context.Context) (*Context, bool) {
	if ctx == nil {
		return nil, false
	}
	var key contextKeyType
	c, ok := ctx.Value(key).(*Context)
	return c, ok
}

func newValueTarget(v any, name string, action Action) *valueTarget {
	return &valueTarget{
		v:    v,
		name: name,
		p: actionPipelines{
			Initializers: action,
		},
	}
}

// newBindingLookup provides an adapter on internal context.
// Context can't implement BindingLookup directly because it uses
// Raw(any) instead of Raw(string), for example. See degenerateBindingLookup
func newBindingLookup(ic internalContext) BindingLookup {
	return &bindingLookupWrapper{
		internalContext: ic,
		Lookup:          LookupFunc(ic.lookupValue),
	}
}

// Execute executes the context with the given arguments.
func (c *Context) Execute(args []string) error {
	err := c.execute(args)
	if pe, ok := err.(interface{ renderDetail(*Context) }); ok {
		pe.renderDetail(c)
	}
	return err
}

func (c *Context) execute(args []string) error {
	if cmd, ok := c.target().(*Command); ok {
		if cmd.fromApp != nil {
			defer provideCurrentApp(cmd.fromApp)()
		}
	}
	res := c.parse(args)
	if res.err != nil {
		return res.err
	}

	if err := c.executeBefore(); err != nil {
		return err
	}

	if err := c.executeSelf(); err != nil {
		return err
	}

	return c.executeAfter()
}

func (c *Context) parse(args []string) *robustParseResult {
	root := c.Command()
	set := root.buildSet(c)
	flags := root.internalFlags().toRaw() | RawSkipProgramName
	err := set.parse(args, flags)
	return &robustParseResult{bindings: set.BindingResult, err: err}
}

func (c *Context) Deadline() (deadline time.Time, ok bool) {
	return c.Context().Deadline()
}

func (c *Context) Done() <-chan struct{} {
	return c.Context().Done()
}

func (c *Context) Err() error {
	return c.Context().Err()
}

func (c *Context) Context() context.Context {
	return c.state.getRef()
}

// SetContext sets the context.  The context must be derived from c.Context() rather
// than c itself; otherwise, ErrContextCycle is returned.
//
// Deprecated: Use WithContext middleware instead to avoid mutation
func (c *Context) SetContext(ctx context.Context) error {
	if p, ok := fromContext(ctx); ok && p == c {
		return ErrContextCycle
	}
	c.state.updateRef(ctx)
	return nil
}

// SetContextValue updates the context with a value.
//
// Deprecated: Use WithContextValue middleware instead
func (c *Context) SetContextValue(key, value any) error {
	return c.SetContext(context.WithValue(c.Context(), key, value))
}

// Matches detects if the given context filter matches the current
// context
func (c *Context) Matches(f ContextFilter) bool {
	if f == nil {
		return true
	}
	return f.Matches(c)
}

// Parent obtains the parent context or nil if the root context
func (c *Context) Parent() *Context {
	if c == nil {
		return nil
	}
	return c.state.getParent()
}

// App obtains the app
func (c *Context) App() *App {
	if app, ok := c.app(); ok {
		return app
	}
	return c.Parent().App()
}

func (c *Context) app() (*App, bool) {
	if root, ok := c.target().(*Command); ok {
		a := root.fromApp
		return a, a != nil
	}
	return nil, false
}

// Root obtains the root command.
func (c *Context) Root() *Context {
	if c.Parent() == nil {
		return c
	}

	return c.Parent().Root()
}

func (c *Context) root() *rootCommandData {
	return c.Root().target().(*Command).rootData()
}

func (c *Context) target() target {
	return c.state.getTarget()
}

// Command obtains the command.  The command could be a synthetic command that was
// created to represent the root command of the app.
func (c *Context) Command() *Command {
	if c == nil {
		return nil
	}
	if cmd, ok := c.target().(*Command); ok {
		return cmd
	}
	return c.Parent().Command()
}

// Arg retrieves the argument in scope if any
func (c *Context) Arg() *Arg {
	if c == nil {
		return nil
	}
	if a, ok := c.target().(*Arg); ok {
		return a
	}
	return c.Parent().Arg()
}

// Flag retrieves the flag in scope if any
func (c *Context) Flag() *Flag {
	if c == nil {
		return nil
	}
	if f, ok := c.target().(*Flag); ok {
		return f
	}
	return c.Parent().Flag()
}

// IsInitializing returns true if the context represents initialization
func (c *Context) IsInitializing() bool { return c.Timing() == InitialTiming }

// IsBefore returns true if the context represents actions running before executing the command
func (c *Context) IsBefore() bool { return c.Timing() == BeforeTiming }

// IsAfter returns true if the context represents actions running after executing the command
func (c *Context) IsAfter() bool { return c.Timing() == AfterTiming }

// IsAction returns true if the context represents actions running for the actual execution of the command
func (c *Context) IsAction() bool { return c.Timing() == ActionTiming }

// IsImplicitTiming returns true if the context represents actions running in
// ImplicitValueTiming.  Because the actual timing is BeforeTiming in this case,
// IsBefore also returns true.
func (c *Context) IsImplicitTiming() bool { return c.implicitTimingActive() }

// IsInteractive returns true if TTY is connected to stdin
func (c *Context) IsInteractive() bool {
	_, ok := terminalReaderFD(c.Stdin)
	return ok
}

// Timing retrieves the timing
func (c *Context) Timing() Timing {
	return c.state.getTiming()
}

// HasValue tests whether the target has a value
func (c *Context) HasValue() bool {
	_, ok := c.target().(*valueTarget)
	return c.isOption() || ok
}

// IsCommand tests whether the last segment of the path represents a command
func (c *Context) IsCommand() bool {
	if c == nil {
		return false
	}
	_, ok := c.target().(*Command)
	return ok
}

// IsFlag tests whether the last segment of the path represents a flag
func (c *Context) IsFlag() bool {
	_, ok := c.target().(*Flag)
	return ok
}

// IsArg tests whether the last segment of the path represents an argument
func (c *Context) IsArg() bool {
	_, ok := c.target().(*Arg)
	return ok
}

func (c *Context) isOption() bool {
	_, ok := c.target().(option)
	return ok
}

// IsValueTarget gets whether the target represents a value setup via
// ProvideValueInitializer
func (c *Context) IsValueTarget() bool {
	_, ok := c.target().(*valueTarget)
	return ok
}

func (c *Context) subcommandDidNotExecute() bool {
	return !c.target().internalFlags().didSubcommandExecute()
}

// Args retrieves the arguments.  IF the context corresponds to a command, these
// represent the name of the command plus the arguments passed to it.  For flags and arguments,
// this is the value passed to them
func (c *Context) Args() []string {
	return c.state.getInternal().Raw("")
}

// Flags obtains the flags from the command, including
// persistent flags which were defined by ancestor commands.
// If the current context is not a command, this is nil.
// Compare Flags, PersistentFlags, and LocalFlags.
func (c *Context) Flags() []*Flag {
	if !c.IsCommand() {
		return nil
	}
	return append(c.PersistentFlags(), c.LocalFlags()...)
}

// LocalFlags obtains the flags from the command.  If the current
// context is not a command, this is nil.
// Compare Flags, PersistentFlags, and LocalFlags.
func (c *Context) LocalFlags() []*Flag {
	if !c.IsCommand() {
		return nil
	}
	return c.Target().(*Command).Flags
}

// flagsInOrder is the counterpart of Flags which uses the order in which flags are
// executed and hooked rather than the order in which they were defined
func (c *Context) flagsInOrder() []*Flag {
	if !c.IsCommand() {
		return nil
	}
	return append(c.persistentFlagsInOrder(), c.localFlagsInOrder()...)
}

func (c *Context) persistentFlagsInOrder() []*Flag {
	if !c.IsCommand() || c.Parent() == nil {
		return nil
	}
	return withoutNonPersistent(c.Parent().flagsInOrder())
}

// localFlagsInOrder is the counterpart of LocalFlags which uses the order in which
// flags are executed and hooked, as established by DependsOn, OrderFirst, and OrderLast
func (c *Context) localFlagsInOrder() []*Flag {
	if !c.IsCommand() {
		return nil
	}

	cmd := c.Target().(*Command)
	if cmd.flagOrder == nil {
		return cmd.Flags
	}
	if len(cmd.flagOrder) == len(cmd.Flags) {
		return cmd.flagOrder
	}

	// Flags introduced after the order was computed simply run last
	res := slices.Clone(cmd.flagOrder)
	for _, f := range cmd.Flags {
		if !slices.Contains(cmd.flagOrder, f) {
			res = append(res, f)
		}
	}
	return res
}

// LocalArgs obtains the args from the command or value target.  If the current context
// is not a command or value target, this is nil.
func (c *Context) LocalArgs() []*Arg {
	if c.IsCommand() {
		return c.Command().Args
	}
	if aa, ok := c.Target().(haveLocalArgs); ok {
		return aa.LocalArgs()
	}
	return nil
}

// LocalCommands obtains the commands from the command.  If the current
// context is not a command, this is nil.
func (c *Context) LocalCommands() []*Command {
	if !c.IsCommand() {
		return nil
	}
	return c.Target().(*Command).Subcommands
}

// PseudoCommands retrieves the pseudo commands associated with the flag, if any.
func (c *Context) PseudoCommands() []*Command {
	if ops, ok := pseudoOf(c.target()); ok {
		return ops.commands
	}
	return nil
}

// PersistentFlags locates the nearest command and obtains flags
// from its parent and ancestor commands.  If the current
// context is not a command, this is nil.
// Compare Flags, PersistentFlags,  and LocalFlags.
func (c *Context) PersistentFlags() []*Flag {
	if !c.IsCommand() {
		return nil
	}
	if c.Parent() == nil {
		return nil
	}
	return withoutNonPersistent(c.Parent().Flags())
}

func withoutNonPersistent(flags []*Flag) []*Flag {
	return slices.DeleteFunc(slices.Clone(flags), func(f *Flag) bool {
		return f.internalFlags().nonPersistent()
	})
}

// ValueContextOf creates a context for the use with values that
// may have initialization steps.
func (c *Context) ValueContextOf(name string, v any) *Context {
	switch v.(type) {
	case *Arg, *Flag, *Command, *App:
		panic(fmt.Sprintf("unexpected type %T", v))
	}
	return c.newChild(newValueTarget(v, name, nil), c.Timing())
}

type target_ = target

// ContextOf creates a context for use with the given target, which must
// be a flag, arg, or sub-command, or it must be the name of a flag or arg
// (using the typing and rules of LookupFlag and LookupArg). This method
// does not check whether the target is actually in the scope of the
// current target. The result could be nil if the name or index does not
// exist.
func (c *Context) ContextOf(target any) *Context {
	if target == "" {
		return c
	}

	// Always resolve options from the containing command. Value targets
	// and commands can resolve themselves
	if c.isOption() {
		return c.Parent().ContextOf(target)
	}
	switch name := target.(type) {
	case *Command:

		return c.newChild(target.(target_), c.Timing())
	case *Arg, *Flag, int, rune, string:
		o, ok := c.lookupOption(name)
		if !ok {
			return nil
		}
		return c.newChild(o, c.Timing())
	default:
		panic(fmt.Sprintf("unexpected target type %T", target))
	}
}

// LookupCommand finds the command by name.  The name can be a string or *Command
func (c *Context) LookupCommand(name any) (*Command, bool) {
	if c == nil {
		return nil, false
	}
	switch v := name.(type) {
	case string:
		if v == "" {
			return c.Command(), true
		}
		if aa, ok := c.target().(*Command); ok {
			if r, _, found := findCommandByName(aa.Subcommands, v); found {
				return r, true
			}
		}
	case *Command:
		return v, v != nil
	default:
		panic(fmt.Sprintf("unexpected type: %T", name))
	}

	return nil, false
}

// LookupFlag finds the flag by name.  The name can be a string, rune, or *Flag
func (c *Context) LookupFlag(name any) (*Flag, bool) {
	if c == nil {
		return nil, false
	}
	switch v := name.(type) {
	case rune:
		return c.LookupFlag(string(v))
	case string:
		if v == "" {
			if c.isOption() {
				return c.LookupFlag(c.option())
			}
			name = c.Name()
		}
		if aa, ok := c.target().(*Command); ok {
			if f, _, found := findFlagByName(aa.Flags, v); found {
				return f, true
			}
		}
	case *Flag:
		return v, v != nil
	default:
		panic(fmt.Sprintf("unexpected type: %T", name))
	}

	return c.Parent().LookupFlag(name)
}

// LookupArg finds the arg by name.  The name can be a string, rune, or *Arg
func (c *Context) LookupArg(name any) (*Arg, bool) {
	if c == nil {
		return nil, false
	}
	switch v := name.(type) {
	case int:
		return c.LookupArg(c.logicalArg(v))
	case string:
		if v == "" {
			if c.isOption() {
				return c.LookupArg(c.option())
			}
			name = c.Name()
		}
		if a, _, found := findArgByName(c.LocalArgs(), v); found {
			return a, true
		}
	case *Arg:
		return v, v != nil
	default:
		panic(fmt.Sprintf("unexpected type: %T", name))
	}
	return c.Parent().LookupArg(name)
}

// LookupValueTarget finds the value formerly provided to a value initializer
// by name.
func (c *Context) LookupValueTarget(name string) (any, bool) {
	if c == nil {
		return nil, false
	}

	// Dereference the internal *valueTarget in this context
	v, ok := c.lookupValueTarget(name)
	if ok {
		return v.v, ok
	}
	return nil, false
}

func (c *Context) lookupValueTarget(name string) (*valueTarget, bool) {
	if c == nil {
		return nil, false
	}
	if name == "" {
		if t, ok := c.target().(*valueTarget); ok {
			return t, true
		}
		name = c.Name()
	}
	if h, ok := c.hookable(); ok {
		return findValueTargetByName(h.valueTargets(), name)
	}
	return nil, false
}

// FindTarget finds the given target corresponding to the context path.
func (c *Context) FindTarget(path ContextPath) (res *Context, ok bool) {
	res = c
	ok = true
	if len(path) == 0 || path[0] == "" {
		return res, true
	}
	if !matchField(path[0], res.Name()) {
		return res, false
	}
	for _, p := range path[1:] {
		res, ok = res.findTarget(p)
		if !ok {
			break
		}
	}
	return
}

func (c *Context) findTarget(name string) (*Context, bool) {
	if name == "" {
		return c, false
	}
	switch matchTargetType(name) {
	case targetTypeFlag:
		if f, ok := c.LookupFlag(name); ok {
			return c.newChild(f, c.Timing()), true
		}
	case targetTypeArg:
		if a, ok := c.LookupArg(name); ok {
			return c.newChild(a, c.Timing()), true
		}
	case targetTypeValue:
		if a, ok := c.lookupValueTarget(name); ok {
			return c.newChild(a, c.Timing()), true
		}
	case targetTypeCommand:
		if m, ok := c.LookupCommand(name); ok {
			return c.newChild(m, c.Timing()), true
		}
	}
	return nil, false
}

// Seen returns true if the specified flag or argument has been used at least once.
// This is false in the context of commands.
func (c *Context) Seen(name any) bool {
	f, ok := c.lookupOption(name)
	return ok && f.Seen()
}

// Occurrences returns the number of times the specified flag or argument has been used
// This is -1 in the context of commands.
func (c *Context) Occurrences(name any) int {
	if f, ok := c.lookupOption(name); ok {
		return f.Occurrences()
	}
	return -1
}

// ImplicitlySet returns true if the flag or arg was implicitly
// set.
func (c *Context) ImplicitlySet() bool {
	return c.target().internalFlags().seenImplied()
}

// NValue gets the maximum number available, exclusive, as an argument Value.
func (c *Context) NValue() int {
	return len(c.LocalArgs())
}

// Values gets all the values from the context .
func (c *Context) Values() []any {
	res := make([]any, c.NValue())
	for i := range res {
		res[i] = c.Value(i)
	}
	return res
}

// Value obtains the value of the flag or argument with the specified name.  If name
// is the empty string or nil, this is interpreted as using the name of whatever is the
// current context flag or argument.  The name can also be one of several other types:
//
//   - rune - corresponds to the short name of a flag
//   - int - obtain the argument by index
//   - *Arg - get value of the arg
//   - *Flag - get value of the flag
//
// All other types are delegated to the underlying Context.  This implies that you can only
// use your own (usually unexported) hashable type when setting up keys in the
// context.Context.  (This is the recommended practice in any case, but it is made explicit
// by how this method works.)
func (c *Context) Value(name any) any {
	if c == nil {
		return nil
	}

	switch v := name.(type) {
	case rune, string, nil, *Arg, *Flag, int:
		it, _ := tryLookup(c.lookupCore, c.nameToString(v), true)
		return it
	case contextKeyType:
		return c
	default:
		return c.Context().Value(name)
	}
}

// Raw gets the exact value which was passed to the arg, flag including
// the name that was used.  Value can be the empty string if no value
// was passed
func (c *Context) Raw(name any) []string {
	return c.rawCore(name, (internalContext).Raw)
}

// RawOccurrences gets the exact value which was passed to the arg, flag
// excluding the name that was used.  Value can be the empty string if no value
// was passed
func (c *Context) RawOccurrences(name any) []string {
	return c.rawCore(name, (internalContext).RawOccurrences)
}

func (c *Context) rawCore(name any, occurs func(internalContext, string) []string) []string {
	if c == nil {
		return []string{}
	}

	switch f := name.(type) {
	case rune, string, nil, int, *Arg, *Flag:
		d := occurs(c.state.getInternal(), c.nameToString(f))
		if f != "" && len(d) == 0 {
			return c.Parent().rawCore(c.nameToString(f), occurs)
		}

		return d

	default:
		return []string{}
	}
}

// BindingLookup returns the parse data for the context.  Note that this lookup
// only applies to the current context and does not traverse inherited contexts.
// Compare Raw and RawOccurrences which perform this for you.
func (c *Context) BindingLookup() BindingLookup {
	if c == nil {
		return nil
	}
	return newBindingLookup(c.state.getInternal())
}

// Bindings obtains values which were specified for a flag or arg
// including the flag or arg name and grouped into occurrences.
func (c *Context) Bindings(name any) [][]string {
	return c.state.getInternal().Bindings(nameToString(name))
}

// BindingNames obtains the names of the flags/args which are available,
// in the order in which they first occurred.
func (c *Context) BindingNames() []string {
	return c.state.getInternal().BindingNames()
}

// LookupData gets the data matching the key, including recursive traversal
// up the lineage contexts
func (c *Context) LookupData(name any) (any, bool) {
	if c == nil || c.target() == nil {
		return nil, false
	}
	if res, ok := c.target().LookupData(name); ok {
		return res, true
	}
	return c.Parent().LookupData(name)
}

// Aliases obtains the aliases for the current command or flag; otherwise,
// for args it is nill
func (c *Context) Aliases() []string {
	switch t := c.Target().(type) {
	case *Command:
		return t.Aliases
	case *Flag:
		return t.Aliases
	}
	return nil
}

// AddAlias adds one or more aliases to the current command or flag.
// For other targets, this operation is ignored.  An error is returned
// if this is called after initialization.
func (c *Context) AddAlias(aliases ...string) error {
	return c.updateAliases(func(aa []string) []string {
		return append(aa, aliases...)
	})
}

// RemoveAlias removes the given alias from the current command or
// flag. For other targets, this operation is ignored. An error is
// returned if this is caleld after initialization.
func (c *Context) RemoveAlias(a string) error {
	return c.updateAliases(func(aliases []string) []string {
		return slices.DeleteFunc(aliases, func(s string) bool {
			return s == a
		})
	})
}

func (c *Context) updateAliases(fn func([]string) []string) error {
	err := c.requireInit()
	if err != nil {
		return err
	}
	switch t := c.Target().(type) {
	case *Command:
		t.Aliases = fn(t.Aliases)
	case *Flag:
		t.Aliases = fn(t.Aliases)
	}
	return nil
}

// SetTransform sets the transform for the current flag or arg.
// For other targets, this operation is ignored.  An error is returned
// if this is called after initialization.
func (c *Context) SetTransform(fn TransformFunc) error {
	err := c.requireInit()
	if err != nil {
		return err
	}
	if option, ok := c.target().(option); ok {
		option.setTransform(fn)
	}

	return nil
}

// Transform retrieves the transform func for the option. If the current
// context does not refer to an option or the transform is not specified,
// the result will be nil
func (c *Context) Transform() TransformFunc {
	if option, ok := c.target().(option); ok {
		return option.transformFunc()
	}
	return nil
}

// DependentFlag retrieves the flag the current flag is dependent upon
// because it was set up as its accessory.
func (c *Context) DependentFlag() string {
	s, _ := c.target().LookupData("DependentFlag")
	return s.(string)
}

// Data obtains the data for the current target.  This could be a nil map.
func (c *Context) Data() map[string]any {
	return c.target().data()
}

// Category obtains the category for the current target.
func (c *Context) Category() string {
	return c.target().category()
}

// Description obtains the description for the current target.
func (c *Context) Description() any {
	return c.target().description()
}

// HelpText obtains the help text for the current target.
func (c *Context) HelpText() string {
	return c.target().helpText()
}

// DefaultText obtains the default text for the current target.
func (c *Context) DefaultText() string {
	return c.target().defaultText()
}

// UsageText obtains the usageText for the current target.
func (c *Context) UsageText() string {
	return c.target().usageText()
}

// ManualText obtains the manualText for the current target.
func (c *Context) ManualText() string {
	return c.target().manualText()
}

// Completion obtains the completion for the current target.
func (c *Context) Completion() Completion {
	return c.target().completion()
}

// ValueHelpText obtains the table which describes the values that are possible for the
// current target.  The table is in the order that the values were added.  The result is
// nil when no values have been described.
func (c *Context) ValueHelpText() []*ValueHelp {
	res, _ := c.target().LookupData(valueHelpTextKey)
	table, _ := res.([]*ValueHelp)
	return table
}

// Validator obtains the validator for the current target, which is the composition of
// each ValidatorFunc that was registered on it (see ComposeValidatorFunc), or nil if
// none was registerd. Validators are not inherited from the lineage contexts nor are
// standalone Actions registered at the ValidatorTiing.
func (c *Context) Validator() ValidatorFunc {
	res, _ := c.target().LookupData(validatorDataKey)
	validator, _ := res.(ValidatorFunc)
	return validator
}

// OptionErrorHandler obtains the handler for the current command, which intercepts
// the errors on options.
func (c *Context) OptionErrorHandler() OptionErrorHandler {
	res, _ := c.target().LookupData(privatekey.OptionError)
	fn, _ := res.(OptionErrorHandler)
	return fn
}

// SetData sets data on the current target.  Despite the return value,
// this method never returns an error.
func (c *Context) SetData(key any, value any) error {
	c.target().SetData(key, value)
	return nil
}

func (c *Context) nameToString(name any) string {
	switch v := name.(type) {
	case rune, string, nil, *Arg, *Flag:
		return nameToString(name)
	case int:
		return c.logicalArg(v).Name
	default:
		panic(fmt.Sprintf("unexpected type: %T", name))
	}
}

// SetOptionalValue sets the optional value for the flag
func (c *Context) SetOptionalValue(v any) error {
	err := c.requireInit()
	if err != nil {
		return err
	}
	c.Flag().setOptionalValue(v)
	return nil
}

// SetName sets the name on the current target. This method can
// only be called in or prior to initialization. Names are validated
// within their parents during initialization, which can lead to
// an internal error being generated when they contain illegal characters,
// duplicate other names in the scope, or are empty when they are
// required.
func (c *Context) SetName(name string) error {
	err := c.requireInit()
	if err != nil {
		return err
	}
	switch o := c.target().(type) {
	case *Arg:
		o.Name = name
	case *Flag:
		o.Name = name
	case *Command:
		o.Name = name
	case *valueTarget:
		o.setName(name)
	}
	return nil
}

// SetCategory sets the category on the current target
func (c *Context) SetCategory(name string) error {
	c.target().setCategory(name)
	return nil
}

// SetDescription sets the description on the current target
func (c *Context) SetDescription(v any) error {
	c.target().setDescription(v)
	return nil
}

// SetHelpText sets the help text on the current target
func (c *Context) SetHelpText(s string) error {
	c.target().setHelpText(s)
	return nil
}

// SetDefaultText sets the default text on the current target
func (c *Context) SetDefaultText(name string) error {
	c.target().setDefaultText(name)
	return nil
}

// SetUsageText sets the usage text on the current target
func (c *Context) SetUsageText(s string) error {
	c.target().setUsageText(s)
	return nil
}

// SetManualText sets the manualText on the current target
func (c *Context) SetManualText(v string) error {
	c.target().setManualText(v)
	return nil
}

// SetValueHelpText appends the help text which describes one of the values that is
// possible for the current target to the table of values.  Despite the return value,
// this method never returns an error.
func (c *Context) SetValueHelpText(value any, helpText string) error {
	if c, ok := value.(interface{ HelpText() string }); helpText == "" && ok {
		helpText = c.HelpText()
	}
	if helpText == "" {
		return nil
	}
	c.valueHelp(value).HelpText = helpText
	return nil
}

// SetValueManualText sets the manual text for one of the values that is possible for
// the current target.  If the value was already described, the manual text is merged
// into its existing entry; otherwise, it is appended to the table of values.
// Despite the return value, this method never returns an error.
func (c *Context) SetValueManualText(value any, manualText string) error {
	c.valueHelp(value).ManualText = manualText
	return nil
}

func (c *Context) valueHelp(value any) *ValueHelp {
	table := c.ValueHelpText()
	for _, v := range table {
		if reflect.DeepEqual(v.Value, value) {
			return v
		}
	}

	v := &ValueHelp{Value: value}
	c.target().SetData(valueHelpTextKey, append(table, v))
	return v
}

// SetValue checks the timing and sets the value of the current
// flag or arg.  This method can be called at any time to set
// the value; however, if the current timing is the ImplicitValueTiming,
// calling this method will return ErrImplicitValueAlreadySet for
// the second and subsequent invocations of this method.  Clients
// typically ignore this error and don't bubble it up as a usage error,
// or they can check ImplicitlySet() to preempt it.  Note that you can
// always set the value on the Arg or Flag directly with no checks
// for these timing semantics.
func (c *Context) SetValue(arg any) error {
	if c.implicitTimingActive() {
		if c.target().internalFlags().seenImplied() {
			return ErrImplicitValueAlreadySet
		}

		c.target().setInternalFlags(internalFlagSeenImplied, true)
	}
	return c.target().(option).Set(arg)
}

// At either stores or executes the action at the given timing.
func (c *Context) At(t Timing, v Action) error {
	return Do(c, At(t, v))
}

// Action either stores or executes the action. When called from the initialization or before pipelines, this
// appends the action to the pipeline for the current flag, arg, or command/app.
// When called from the action pipeline, this simply causes the action to be invoked immediately.
func (c *Context) Action(action Action) error {
	return c.At(ActionTiming, action)
}

// Before either stores or executes the action.  When called from the initialization pipeline, this appends
// the action to the Before pipeline for the current flag, arg, expression, or command/app.  If called
// from the Before pipeline, this causes the action to be invoked immediately.  If called
// at any other time, this causes the action to be ignored and an error to be returned.
func (c *Context) Before(action Action) error {
	return c.At(BeforeTiming, action)
}

// After either stores or executes the action.  When called from the initialization, before, or action pipelines,
// this appends the action to the After pipeline for the current flag, arg, expression, or command/app.  If called
// from the After pipeline itself, the action is invoked immediately
func (c *Context) After(action Action) error {
	return c.At(AfterTiming, action)
}

// Use can only be used during initialization timing, in which case the action is just invoked.  In other timings,
// this is an error
func (c *Context) Use(action Action) error {
	return c.At(InitialTiming, action)
}

// Target retrieves the target of the context, which is *App, *Command, *Flag, or *Arg.
// When provided via ProvideValueInitializer, then the underlying target is returned (such as [extensions/expr.Expr])
func (c *Context) Target() any {
	if val, ok := c.target().(*valueTarget); ok {
		return val.v
	}
	return c.target()
}

// Hook registers a hook that runs for any context in the given timing.
func (c *Context) Hook(timing Timing, handler Action) error {
	if h, ok := c.hookable(); ok {
		if c.Timing() <= timing {
			return h.hook(timing, handler)
		}

		return c.internalError(fmt.Errorf("%s: %w", errCantHook, ErrTimingTooLate))
	}
	return errCantHook
}

// HookBefore registers a hook that runs for the matching elements.  See ContextPath for
// the syntax of patterns and how they are matched.
func (c *Context) HookBefore(pattern string, handler Action) error {
	return c.hookAt(BeforeTiming, pattern, handler)
}

// HookAfter registers a hook that runs for the matching elements.  See ContextPath for
// the syntax of patterns and how they are matched.
func (c *Context) HookAfter(pattern string, handler Action) error {
	return c.hookAt(AfterTiming, pattern, handler)
}

func (c *Context) hookAt(timing Timing, pattern string, handler Action) error {
	// Specifying the empty string for the pattern is the same as acting
	// on itself and therefore does not need a hook
	if pattern == "" {
		return c.At(timing, handler)
	}
	return c.Hook(timing, IfMatch(PatternFilter(pattern), handler))
}

func (c *Context) hookable() (hookable, bool) {
	h, ok := c.target().(hookable)
	return h, ok
}

// Descendents enumerates the current command and all descendent sub-commands
// recursively
func (c *Context) Descendents() iter.Seq[*Context] {
	return func(yield func(*Context) bool) {
		_ = c.Walk(func(d *Context) error {
			if !yield(d) {
				return errStopWalk
			}

			return nil
		})
	}
}

// Walk traverses the hierarchy of commands.  The provided function fn is called once for each command
// that is encountered.  If fn returns an error, the traversal stops and the error is returned; however, the
// specialized return value SkipCommand indicates that traversal skips the sub-commands of the current
// command and continues.
func (c *Context) Walk(fn WalkFunc) error {
	return c.walkCore(fn)
}

func (c *Context) walkCore(fn WalkFunc) error {
	current := c.Command()
	err := fn(c)
	switch err {
	case nil:
		for _, sub := range current.Subcommands {
			if err := c.newChild(sub, c.Timing()).walkCore(fn); err != nil {
				return err
			}
		}
		return nil
	case ErrSkipCommand:
		return nil
	default:
		return err
	}
}

// Do executes the specified actions in succession.  If an action returns an error, that
// error is returned and the rest of the actions aren't run
func (c *Context) Do(action Action) error {
	return Do(c, action)
}

// Template retrieves a template by name
func (c *Context) Template(name string) *Template {
	t := c.root().ensureTemplates().Lookup(name)
	if t == nil {
		return nil
	}
	return &Template{
		Template: t,
		Debug:    debugTemplates(),
	}
}

func (c *Context) builtinTemplate(name string) (*Template, error) {
	tpl := c.Template(name)
	if tpl == nil {
		return nil, c.internalError(fmt.Errorf("template does not exist: %q", "HelpTopicListing"))
	}
	return tpl, nil
}

func withExecute(funcMap template.FuncMap, self *template.Template) template.FuncMap {
	// Execute function needs a closure containing the template itself, so is
	// added afterwards
	funcMap["Execute"] = func(name string, data any) (string, error) {
		buf := bytes.NewBuffer(nil)
		if err := self.ExecuteTemplate(buf, name, data); err != nil {
			return "", err
		}
		return buf.String(), nil
	}
	return funcMap
}

func debugTemplates() bool {
	return os.Getenv("CLI_DEBUG_TEMPLATES") == "1"
}

// Name gets the name of the context, which is the name of the command, arg, flag, or expression
// operator in use
func (c *Context) Name() string {
	if c.state.getInternal() == nil {
		// Due to tests this could be unset
		return ""
	}
	return c.target().contextName()
}

// Path retrieves all of the names on the context and its ancestors to the root.
// If the root command had no name, it is implied name from os.Args.
func (c *Context) Path() ContextPath {
	if c == nil {
		return nil
	}
	res := make([]string, 0)
	c.lineageFunc(func(ctx *Context) {
		res = append(res, ctx.Name())
	})

	// Reverse to get the proper order, and remove the root context if present
	slices.Reverse(res)
	if res[0] == "" {
		res = res[1:]
	}
	return ContextPath(res)
}

// Lineage retrieves all of the ancestor contexts up to the root.  The result
// contains the current context and all contexts up to the root.
func (c *Context) Lineage() []*Context {
	res := make([]*Context, 0)
	c.lineageFunc(func(ctx *Context) {
		res = append(res, ctx)
	})
	return res
}

func (c *Context) lineageFunc(f func(*Context)) {
	current := c
	for current != nil {
		f(current)
		current = current.Parent()
	}
}

func (c *Context) logicalArg(index int) *Arg {
	args := c.LocalArgs()
	_, idx, _ := findArgByName(args, index)
	if idx < 0 || idx >= len(args) {
		return nil
	}
	return args[idx]
}

// Add adds a flag, arg, sub-command, or value target. If the argument
// is nil, it is ignored. If the argument is App, this method panics.
// If target is a string, then it is interpreted
// as the name of the item being added. The syntax determines what
// type of item, the same as in [ContextPath], which is -flag, <arg>,
// command (with no decorations), or <-expr> for value initializers.
// For value initializers, an anonymous value is set.
//
// For other types, an unnamed value target is added. See
// [ProvideValueInitializer].
func (c *Context) Add(target any, actionopt ...Action) error {
	if target == nil {
		return nil
	}
	switch t := target.(type) {
	case *Flag:
		return c.AddFlag(t, actionopt...)
	case *Arg:
		return c.AddArg(t, actionopt...)
	case *Command:
		return c.AddCommand(t, actionopt...)
	case string:
		switch matchTargetType(t) {
		case targetTypeFlag:
			return c.Add(&Flag{Name: withoutDecorators(t)}, actionopt...)
		case targetTypeArg:
			return c.Add(&Arg{Name: withoutDecorators(t)}, actionopt...)
		case targetTypeCommand:
			return c.Add(&Command{Name: withoutDecorators(t)}, actionopt...)
		case targetTypeValue:
			return c.Add(new(struct{ Name string }{Name: withoutDecorators(t)}), actionopt...)
		default:
			panic("unreachable!")
		}

	case *App:
		panic(fmt.Sprintf("unexpected type: %T", target))
	default:
		return c.ProvideValueInitializer(target, "", actionopt...)
	}
}

// AddFlag provides a convenience method that adds a flag to the current command or app.  This
// is only valid during the initialization phase.  An error is returned for other timings.
// actionopt can specify an optional initializer for the flag.
// Either the flag or the initializer can be nil, but not both.
// When the flag is nil, it is implicitly created.
func (c *Context) AddFlag(f *Flag, actionopt ...Action) error {
	return c.updateFlags(func(flags []*Flag) []*Flag {
		return append(flags, withInitializer(f, actionopt...))
	})
}

// AddCommand provides a convenience method that adds a Command to the current command or app.  This
// is only valid during the initialization phase.  An error is returned for other timings.
// When the current target is a flag that has been set up by PseudoCommand, the command
// is added to the pseudo commands of the flag instead.
// actionopt can specify an optional initializer for the command.
// Either the command or the initializer can be nil, but not both.
// When the command is nil, it is implicitly created.
func (c *Context) AddCommand(v *Command, actionopt ...Action) error {
	return c.updateSubcommands(func(cmds []*Command) []*Command {
		return append(cmds, withInitializer(v, actionopt...))
	})
}

// AddArg provides a convenience method that adds an Arg to the current command or app.  This
// is only valid during the initialization phase.  An error is returned for other timings.
// Args can also be added to a value which has been provided
// to a value initializer (see [ProvideValueInitializer])
// actionopt can specify an optional initializer for the arg.
// Either the arg or the initializer can be nil, but not both.
// When the arg is nil, it is implicitly created.
func (c *Context) AddArg(v *Arg, actionopt ...Action) error {
	return c.updateArgs(func(args []*Arg) []*Arg {
		return append(args, withInitializer(v, actionopt...))
	})
}

func withInitializer[T any, TP interface {
	*T
	target
}](in TP, actionopt ...Action) TP {
	if in == nil && len(actionopt) == 0 {
		panic("must specify at least one parameter")
	}
	if len(actionopt) > 1 {
		panic("expected zero or one arg")
	}
	if in == nil {
		in = new(T)
	}
	if len(actionopt) == 1 {
		in.appendAction(InitialTiming, actionopt[0])
	}
	return in
}

// Remove provides a convenience method that removes the current target from its parent.
// The target must be a flag, arg, or sub-command, and it is removed from the command or app
// that contains it. This is only valid during the initialization phase.  An error is returned
// for other timings.  An error is also returned if the target cannot be removed, such as
// the root command.  This is the equivalent of calling [Context.RemoveFlag], [Context.RemoveArg],
// or [Context.RemoveCommand] with the empty string.
func (c *Context) Remove() error {
	if err := c.requireInit(); err != nil {
		return err
	}
	switch c.target().(type) {
	case *Flag:
		return c.RemoveFlag("")
	case *Arg:
		return c.RemoveArg("")
	case *Command:
		if c.Parent() != nil {
			return c.RemoveCommand("")
		}
	}
	return c.internalError(errCantRemove)
}

// RemoveArg provides a convenience method that removes an Arg from the current command or app.
// The name specifies the name, index, or actual arg.  As a special case, if the empty string
// is specified, it removes the current arg. This
// is only valid during the initialization phase.  An error is returned for other timings.
// If the arg does not exist, if the name or index is out of bounds, the operation
// will still succeed.  The name can be the empty string, which means that the current
// arg removes itself; when the current target is not an arg, nothing is removed.
func (c *Context) RemoveArg(name any) error {
	owner, name, err := c.removalScope(name, (*Context).IsArg)
	if err != nil || owner == nil {
		return err
	}
	return owner.updateArgs(func(args []*Arg) []*Arg {
		if _, index, ok := findArgByName(args, name); ok {
			// return append(args[0:index], args[index+1:]...)
			return slices.Concat(args[:index], args[index+1:])
		}
		return args
	})
}

// RemoveCommand provides a convenience method that removes a command from the current command or app.
// The name specifies the name or actual command.  As a special case, if the empty string
// is specified, it removes the current sub-command. This
// is only valid during the initialization phase.  An error is returned for other timings.
// If the Command does not exist, if the name or index is out of bounds, the operation
// will still succeed.  When the current target is a flag that has been set up by PseudoCommand,
// the command is removed from the pseudo commands of the flag instead.
// The name can be the empty string, which means that the current sub-command removes itself;
// when the current target is not a command, nothing is removed.
func (c *Context) RemoveCommand(name any) error {
	owner, name, err := c.removalScope(name, (*Context).IsCommand)
	if err != nil || owner == nil {
		return err
	}
	if name == c.target() {
		// Pseudo commands are initialized within the parent command, but belong to the flag
		if ops, ok := pseudoOfCommand(c.Command()); ok {
			ops.commands = slices.DeleteFunc(slices.Clone(ops.commands), func(cmd *Command) bool {
				return cmd == name
			})
			return nil
		}
	}
	return owner.updateSubcommands(func(cmds []*Command) []*Command {
		if _, index, ok := findCommandByName(cmds, name); ok {
			return slices.Concat(cmds[:index], cmds[index+1:])
		}
		return cmds
	})
}

// RemoveFlag provides a convenience method that removes a Flag from the current command or app.
// The name specifies the name, index, or actual flag.  As a special case, if the empty string
// is specified, it removes the current flag. This action
// is only valid during the initialization phase.  An error is returned for other timings.
// If the flag does not exist, if the name or index is out of bounds, the operation
// will still succeed.  The name can be the empty string, which means that the current
// flag removes itself; when the current target is not a flag, nothing is removed.
func (c *Context) RemoveFlag(name any) error {
	owner, name, err := c.removalScope(name, (*Context).IsFlag)
	if err != nil || owner == nil {
		return err
	}
	return owner.updateFlags(func(flags []*Flag) []*Flag {
		if _, index, ok := findFlagByName(flags, name); ok {
			return slices.Concat(flags[:index], flags[index+1:])
		}
		return flags
	})
}

func (c *Context) removalScope(name any, isKind func(*Context) bool) (*Context, any, error) {
	if err := c.requireInit(); err != nil {
		return nil, nil, err
	}
	if name != "" {
		return c, name, nil
	}
	if !isKind(c) || c.Parent() == nil {
		return nil, nil, nil
	}
	return c.Parent(), c.target(), nil
}

// AddFlags provides a convenience method for adding flags to the current command or app.
func (c *Context) AddFlags(flags ...*Flag) (err error) {
	for _, f := range flags {
		if err = c.AddFlag(f); err != nil {
			break
		}
	}
	return
}

// AddCommands provides a convenience method for adding commands to the current command or app.
// As with AddCommand, when the current target is a flag that has been set up by PseudoCommand,
// the commands are added to the pseudo commands of the flag.
func (c *Context) AddCommands(commands ...*Command) (err error) {
	for _, cmd := range commands {
		if err = c.AddCommand(cmd); err != nil {
			break
		}
	}
	return
}

// AddArgs provides a convenience method for adding args to the current command or app.
// Args can also be added to a value which has been provided
// to a value initializer (see [ProvideValueInitializer])
func (c *Context) AddArgs(args ...*Arg) (err error) {
	for _, a := range args {
		if err = c.AddArg(a); err != nil {
			break
		}
	}
	return
}

func (c *Context) updateFlags(fn func([]*Flag) []*Flag) error {
	err := c.requireInit()
	if err != nil {
		return err
	}
	cmd := c.Command()
	cmd.Flags = fn(cmd.Flags)
	return nil
}

func (c *Context) updateArgs(fn func([]*Arg) []*Arg) error {
	err := c.requireInit()
	if err != nil {
		return err
	}

	if a, ok := c.Target().(haveLocalArgs); ok {
		switch aa := a.(type) {
		case interface{ SetLocalArgs([]*Arg) error }:
			return aa.SetLocalArgs(fn(a.LocalArgs()))

		case interface{ SetLocalArgs([]*Arg) }:
			aa.SetLocalArgs(fn(a.LocalArgs()))
			return nil
		}
	}

	cmd := c.Command()
	cmd.Args = fn(cmd.Args)
	return nil
}

func (c *Context) updateSubcommands(fn func([]*Command) []*Command) error {
	err := c.requireInit()
	if err != nil {
		return err
	}

	if f, ok := c.target().(*Flag); ok {
		if ops, ok := pseudoOf(f); ok {
			ops.commands = fn(ops.commands)
			return nil
		}
	}

	cmd := c.Command()
	cmd.Subcommands = fn(cmd.Subcommands)
	return nil
}

// SkipImplicitSetup gets whether implicit setup steps should be skipped
func (c *Context) SkipImplicitSetup() bool {
	return c.flagSetOrAncestor((internalFlags).taintSetup)
}

// SetColor sets whether terminal color and styles are enabled on stdout.
func (c *Context) SetColor(v bool) {
	c.Stderr.SetColorCapable(v)
	c.Stdout.SetColorCapable(v)
}

// AutodetectColor causes terminal color and styles to automatically
// detect support for stdout.  Auto-detection is the default behavior, but this
// is provided to reset if SetColor has modified.
func (c *Context) AutodetectColor() {
	c.Stderr.ResetColorCapable()
	c.Stdout.ResetColorCapable()
}

// ProvideValueInitializer causes an additional child context to be created
// which is used to initialize an arbitrary value.  Typically, the value is
// the value of the flag or arg.  Indeed, a pattern is to expose this action as
// the return value of a method Initializer()Action (refer to the overview in [Value]
// about methods implemented by values by convention).
//
// The value can also provide methods such as SetDescription(string),
// SetHelpText(string), SetManualText(string), SetLocalArgs([]*Arg)error,
// SetAliases([]string), etc. in order to operate with actions that set these values.
//
// If the value has local args (a method LocalArgs() []*Arg), then their
// pipelines are triggered.
func (c *Context) ProvideValueInitializer(v any, name string, actionopt ...Action) error {
	h, ok := c.hookable()
	if !ok {
		return c.internalError(errCantHook)
	}

	adapter := newValueTarget(v, name, pipelineActions(actionopt))
	h.addValueTarget(adapter)
	return nil
}

// WithCommand defers the action so that it runs in the context of the nearest
// containing command.  See [Context.WithParent] for the behavior shared by
// the With family of methods.
func (c *Context) WithCommand(a Action) error {
	return c.deferToAncestor(a, "command", isTargetType[*Command])
}

// WithArg defers the action so that it runs in the context of the nearest
// containing arg, such as the arg which provided a value initializer.  See
// [Context.WithParent] for the behavior shared by the With family of methods.
func (c *Context) WithArg(a Action) error {
	return c.deferToAncestor(a, "arg", isTargetType[*Arg])
}

// WithFlag defers the action so that it runs in the context of the nearest
// containing flag, such as the flag which provided a value initializer.  See
// [Context.WithParent] for the behavior shared by the With family of methods.
func (c *Context) WithFlag(a Action) error {
	return c.deferToAncestor(a, "flag", isTargetType[*Flag])
}

// WithParent defers the action so that it runs in the context of the immediate
// parent, whatever its type.
//
// The With family of methods (WithCommand, WithArg, WithFlag, and WithParent)
// schedules an additional action which runs after all other initialization of the
// container's flags, args, sub-commands, and value targets has completed, but
// before the container itself is finalized.  A typical use is for a descendent to make final
// changes to the container with knowledge of the peers that also initialized.
// These methods never apply to the current target, even when it is
// the same type as requested; for example, calling WithCommand from a sub-command
// affects the containing command, not the sub-command.  It is an internal error
// to call them when no such container is available or outside initialization
// If several actions are deferred to the same container, they run in the order
// they were registered.
func (c *Context) WithParent(a Action) error {
	return c.deferToAncestor(a, "parent", func(target) bool { return true })
}

func (c *Context) deferToAncestor(a Action, kind string, match func(target) bool) error {
	if err := c.requireInit(); err != nil {
		return err
	}
	if a == nil {
		return nil
	}

	for p := c.Parent(); p != nil; p = p.Parent() {
		if match(p.target()) {
			p.target().deferAction(a)
			return nil
		}
	}
	return c.internalError(fmt.Errorf("%w: %s", errNoContainer, kind))
}

func isTargetType[T target](t target) bool {
	_, ok := t.(T)
	return ok
}

// Customize matches a flag, arg, or command and runs additional pipeline steps.  Customize
// is usually used to apply further customization after an extension has done setup of
// the defaults.  As a special case, if pattern is the empty string, this is the same as
// calling Use, because it pertains to the current target.
//
// During the initialization process, the customization action will be run for each matching
// flag, arg, or command.  As a special case, if the flag or arg is created or changes its
// name during its own initialization process, customizations will be re-run on it.
func (c *Context) Customize(pattern string, a Action) error {
	return c.hookAt(InitialTiming, pattern, a)
}

// ReadPasswordString securely gets a password, without the trailing '\n'.
// An error will be returned if the reader is not stdin connected to TTY.
func (c *Context) ReadPasswordString(prompt string) (string, error) {
	return c.displayPrompt(prompt, ReadPasswordString)
}

// ReadString securely gets a password, without the trailing '\n'.
// An error will be returned if the reader is not stdin connected to TTY.
func (c *Context) ReadString(prompt string) (string, error) {
	return c.displayPrompt(prompt, ReadString)
}

func (c *Context) displayPrompt(prompt string, fn func(io.Reader) (string, error)) (string, error) {
	fmt.Fprint(c.Stderr, prompt)
	return fn(c.Stdin)
}

// Print formats using the default formats for its operands and writes to
// standard output using the behavior of fmt.Print.
func (c *Context) Print(a ...any) (n int, err error) {
	return fmt.Fprint(c.Stdout, a...)
}

// Println formats using the default formats for its operands and writes to
// standard output using the behavior of fmt.Println
func (c *Context) Println(a ...any) (n int, err error) {
	return fmt.Fprintln(c.Stdout, a...)
}

// Printf formats according to a format specifier and writes to standard
// output using the behavior of fmt.Printf
func (c *Context) Printf(format string, a ...any) (n int, err error) {
	return fmt.Fprintf(c.Stdout, format, a...)
}

// Fprint formats using the default formats for its operands and writes to
// a file using the behavior of fmt.Fprint.
// As a special case, if writer is nil, [Context.Stderr] is used.
func (c *Context) Fprint(w io.Writer, a ...any) (n int, err error) {
	return fmt.Fprint(cmp.Or[io.Writer](w, c.Stderr), a...)
}

// Fprintln formats using the default formats for its operands and writes to
// a file using the behavior of fmt.Fprintln
// As a special case, if writer is nil, [Context.Stderr] is used.
func (c *Context) Fprintln(w io.Writer, a ...any) (n int, err error) {
	return fmt.Fprintln(cmp.Or[io.Writer](w, c.Stderr), a...)
}

// Fprintf formats according to a format specifier and writes to a file
// using the behavior of fmt.Fprintf
// As a special case, if writer is nil, [Context.Stderr] is used.
func (c *Context) Fprintf(w io.Writer, format string, a ...any) (n int, err error) {
	return fmt.Fprintf(cmp.Or[io.Writer](w, c.Stderr), format, a...)
}

func (c *Context) implicitTimingActive() bool {
	return c.flagSetOrAncestor((internalFlags).implicitTimingActive)
}

func (c *Context) flagSetOrAncestor(fn func(internalFlags) bool) bool {
	var result bool
	c.lineageFunc(func(c1 *Context) {
		result = result || fn(c1.target().internalFlags())
	})
	return result
}

// Last gets the last name in the path
func (c ContextPath) Last() string {
	return c[len(c)-1]
}

// IsCommand tests whether the last segment of the path represents a command
func (c ContextPath) IsCommand() bool {
	return matchTargetType(c.Last()) == targetTypeCommand
}

// IsFlag tests whether the last segment of the path represents a flag
func (c ContextPath) IsFlag() bool {
	return matchTargetType(c.Last()) == targetTypeFlag
}

// IsArg tests whether the last segment of the path represents an argument
func (c ContextPath) IsArg() bool {
	return matchTargetType(c.Last()) == targetTypeArg
}

// IsExpr tests whether the last segment of the path represents an expression
func (c ContextPath) IsExpr() bool {
	return matchTargetType(c.Last()) == targetTypeValue
}

// String converts the context path to a string
func (c ContextPath) String() string {
	return strings.Join([]string(c), " ")
}

// Match determines if the path matches the given pattern.  Pattern elements:
//
// - *        any command
// - command  a command matching the name "command"
// - -        any flag
// - -flag    a flag matching the flag name
// - <>       any argument
// - <arg>    an argument matching the arg name
// - <->      any expression
// - <-expr>  an expression matching the arg name
func (c ContextPath) Match(pattern string) bool {
	return contextPathPattern{strings.Fields(pattern)}.Match(c)
}

func (cp contextPathPattern) Matches(c context.Context) bool {
	return cp.Match(FromContext(c).Path())
}

func (cp contextPathPattern) Match(c ContextPath) bool {
	if len(cp.parts) == 0 {
		return true
	}
	for i, j := len(cp.parts)-1, len(c)-1; i >= 0 && j >= 0; i, j = i-1, j-1 {
		if !matchField(cp.parts[i], c[j]) {
			return false
		}
	}
	return true
}

func matchField(pattern, field string) bool {
	if pattern == "" {
		return true
	}
	tt := matchTargetType(field)
	if pattern == "*" {
		return tt == targetTypeCommand
	}
	if pattern == "-" || pattern == "--" {
		return tt == targetTypeFlag
	}
	if pattern == "<>" {
		return tt == targetTypeArg
	}
	if pattern == "<->" {
		return tt == targetTypeValue
	}
	if pattern == field {
		return true
	}

	// Special case: long flag names are allowed to use one dash
	if strings.HasPrefix(pattern, "-") && ("-"+pattern) == field {
		return true
	}
	return false
}

func matchTargetType(field string) targetType {
	switch {
	case strings.HasPrefix(field, "<-"):
		return targetTypeValue
	case strings.HasPrefix(field, "<"):
		return targetTypeArg
	case strings.HasPrefix(field, "-"):
		return targetTypeFlag
	}
	return targetTypeCommand
}

func rootContext(cctx context.Context, app *App) *Context {
	internal := &commandContext{
		set: newSet(nil), // See comment in commandContext below
	}
	cmd := app.createRoot()
	cmd.fromApp = app
	lookup := newLookupCore(internal, nil)
	state := &childContextState{
		internalCtx: internal,
		tgt:         cmd,
		par:         nil,
		tim:         InitialTiming,
		ref:         cctx,
	}
	return &Context{
		lookupCore: lookup,
		state:      state,
	}
}

func newLookupCore(t internalContext, parent lookupCore) lookupCore {
	if parent == nil {
		return t
	}

	return &parentLookup{t, parent}
}

func (c *Context) setTiming(t Timing) *Context {
	c.state.(*childContextState).tim = t
	return c
}

func triggerOptionsHO(t Timing, on func(*Context) error) ActionFunc {
	return func(ctx *Context) error {
		for _, f := range ctx.localFlagsInOrder() {
			child := ctx.newChild(f, t)
			err := on(child)
			if err != nil {
				return err
			}
			child.state.close()
		}
		for _, f := range ctx.LocalArgs() {
			child := ctx.newChild(f, t)
			err := on(child)
			if err != nil {
				return err
			}
			child.state.close()
		}

		return nil
	}
}

func triggerValueTargetsHO(t Timing, on func(*Context) error) ActionFunc {
	return func(ctx *Context) error {
		me, _ := ctx.hookable()
		for _, sub := range me.valueTargets() {
			child := ctx.newChild(sub, t)
			err := on(child)
			if err != nil {
				return err
			}
			child.state.close()
		}

		return nil
	}
}

func (c *Context) initialize() error {
	if c == nil {
		return nil
	}
	c.setTiming(InitialTiming)
	return tunnel(
		c,
		(*Context).initializeSelf,
		(*Context).initializeDescendent,
	)
}

// reinitialize is a special case where hooks need to be
// re-run because a flag or arg changed its name during its
// own initialization process
func (c *Context) reinitialize() error {
	if c == nil {
		return nil
	}
	c.setTiming(InitialTiming)
	return tunnel(
		c,
		nil,
		(*Context).initializeDescendent,
	)
}

func (c *Context) requireInit() error {
	if !c.IsInitializing() {
		return c.internalError(ErrTimingTooLate)
	}
	return nil
}

func (c *Context) internalError(err error) error {
	return &InternalError{Path: c.Path(), Timing: c.Timing(), Err: err}
}

func (c *Context) newChild(newTarget target, timing Timing) *Context {
	var internal internalContext
	switch t := newTarget.(type) {
	case *Command:
		internal = &commandContext{
			// This set doesn't have a binding yet mainly to
			// allow command contexts to be used within
			// initialization. Some tests depend upon this being
			// non-nil early on
			set: newSet(nil),
		}

	case option:
		internal = &optionContext{
			option:       t,
			parentLookup: c.state.getInternal(),
		}

	case *valueTarget:
		internal = &valueContext{
			v:      t,
			lookup: t.lookup(),
		}
	default:
		panic("unreachable!")
	}

	lookup := newLookupCore(internal, c)
	state := &childContextState{
		internalCtx: internal,
		tgt:         newTarget,
		par:         c,
		tim:         timing,
		ref:         c.state.getRef(),
	}
	return &Context{
		Stdin:      c.Stdin,
		Stdout:     c.Stdout,
		Stderr:     c.Stderr,
		FS:         c.FS,
		lookupCore: lookup,
		state:      state,
	}
}

func bubble(start *Context, self, anc func(*Context, context.Context) error) error {
	current := start
	fn := self
	for current != nil {
		if err := fn(current, start); err != nil {
			return err
		}
		fn = anc
		current = current.Parent()
	}
	return nil
}

func tunnel(start *Context, self, anc func(*Context, context.Context) error) error {
	lineage := start.Lineage()
	fn := anc
	for i, current := range slices.Backward(lineage) {

		if i == 0 {
			fn = self
		}
		if fn == nil {
			continue
		}
		if err := fn(current, start); err != nil {
			return err
		}
	}
	return nil
}

func (c *Context) executeBefore() error {
	c.setTiming(BeforeTiming)
	return bubble(
		c,
		(*Context).executeBeforeSelf,
		(*Context).executeBeforeDescendent,
	)
}

func (c *Context) executeAfter() error {
	c.setTiming(AfterTiming)
	return tunnel(
		c,
		(*Context).executeAfterSelf,
		(*Context).executeAfterDescendent,
	)
}

func (c *Context) initializeSelf(ctx context.Context) error {
	return execute(ctx, c.flow().Initializers)
}

func (c *Context) executeBeforeSelf(ctx context.Context) error {
	return execute(ctx, c.flow().Before)
}

func (c *Context) initializeDescendent(ctx context.Context) error {
	h, ok := c.hookable()
	if !ok {
		return nil
	}
	return h.executeInitializeHooks(ctx)
}

func (c *Context) executeBeforeDescendent(ctx context.Context) error {
	h, ok := c.hookable()
	if !ok {
		return nil
	}
	return h.executeBeforeHooks(ctx)
}

func (c *Context) executeAfterDescendent(ctx context.Context) error {
	h, ok := c.hookable()
	if !ok {
		return nil
	}
	return h.executeAfterHooks(ctx)
}

func (c *Context) executeAfterSelf(ctx context.Context) error {
	return execute(ctx, c.flow().After)
}

func (c *Context) executeSelf() error {
	c.setTiming(ActionTiming)
	return execute(c, c.flow().Action)
}

func (c *Context) flow() *actionPipelines {
	switch c.target().(type) {
	case *Flag:
		return flow[targetTypeFlag]
	case *Arg:
		return flow[targetTypeArg]
	case *Command:
		return flow[targetTypeCommand]
	default:
		return flow[targetTypeValue]
	}
}

func (c *Context) lookupOption(name any) (option, bool) {
	if name == "" {
		o, ok := c.target().(option)
		return o, ok
	}
	switch name.(type) {
	case *Arg, int:
		return c.LookupArg(name)
	case *Flag, rune:
		return c.LookupFlag(name)
	case string:
		if f, ok := c.LookupFlag(name); ok {
			return f, true
		}
		return c.LookupArg(name)
	}
	panic(fmt.Sprintf("unexpected target type %T", name))
}

func (c *Context) option() option {
	return c.target().(option)
}

func (c *Context) actualFS() fs.FS {
	if c.FS == nil {
		return newDefaultFS(c.Stdin, c.Stdout)
	}
	return c.FS
}

// Bool obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Bool(name any) bool {
	return lookupBool(c, name)
}

// String obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) String(name any) string {
	return lookupString(c, name)
}

// List obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) List(name any) []string {
	return lookupList(c, name)
}

// Int obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Int(name any) int {
	return lookupInt(c, name)
}

// Int8 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Int8(name any) int8 {
	return lookupInt8(c, name)
}

// Int16 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Int16(name any) int16 {
	return lookupInt16(c, name)
}

// Int32 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Int32(name any) int32 {
	return lookupInt32(c, name)
}

// Int64 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Int64(name any) int64 {
	return lookupInt64(c, name)
}

// Uint obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Uint(name any) uint {
	return lookupUint(c, name)
}

// Uint8 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Uint8(name any) uint8 {
	return lookupUint8(c, name)
}

// Uint16 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Uint16(name any) uint16 {
	return lookupUint16(c, name)
}

// Uint32 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Uint32(name any) uint32 {
	return lookupUint32(c, name)
}

// Uint64 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Uint64(name any) uint64 {
	return lookupUint64(c, name)
}

// Float32 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Float32(name any) float32 {
	return lookupFloat32(c, name)
}

// Float64 obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Float64(name any) float64 {
	return lookupFloat64(c, name)
}

// Duration obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Duration(name any) time.Duration {
	return lookupDuration(c, name)
}

// File obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) File(name any) *File {
	return lookupFile(c, name)
}

// FileSet obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) FileSet(name any) *FileSet {
	return lookupFileSet(c, name)
}

// Map obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Map(name any) map[string]string {
	return lookupMap(c, name)
}

// NameValue obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) NameValue(name any) *NameValue {
	return lookupNameValue(c, name)
}

// NameValues obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) NameValues(name any) []*NameValue {
	return lookupNameValues(c, name)
}

// URL obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) URL(name any) *url.URL {
	return lookupURL(c, name)
}

// Regexp obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Regexp(name any) *regexp.Regexp {
	return lookupRegexp(c, name)
}

// IP obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) IP(name any) net.IP {
	return lookupIP(c, name)
}

// BigInt obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) BigInt(name any) *big.Int {
	return lookupBigInt(c, name)
}

// BigFloat obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) BigFloat(name any) *big.Float {
	return lookupBigFloat(c, name)
}

// Bytes obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Bytes(name any) []byte {
	return lookupBytes(c, name)
}

// Interface obtains a value by the name of the flag, arg, or other value in scope
func (c *Context) Interface(name any) (any, bool) {
	return tryLookup(c, name, false)
}

func (v *valueTarget) contextName() string {
	return "<-" + v.name + ">"
}

func (v *valueTarget) builtin[T any](fn func(in T) string) string {
	if convention, ok := v.v.(T); ok {
		return fn(convention)
	}

	// Try reflection over the corresponding field
	value := reflect.ValueOf(v.v)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}

	if value.Kind() == reflect.Struct {
		name := reflect.TypeFor[T]().Method(0).Name
		result := value.FieldByName(name).Interface()
		if str, ok := result.(string); ok {
			return str
		}
		return ""
	}
	return ""
}

func (v *valueTarget) isNameSet() bool {
	return v.builtin(func(in interface{ Name() string }) string {
		return in.Name()
	}) != ""
}

func (v *valueTarget) setDescription(arg any) {
	switch val := v.v.(type) {
	case interface{ SetDescription(string) }:
		val.SetDescription(fmt.Sprint(arg))
	case interface{ SetDescription(any) }:
		val.SetDescription(arg)
	}
}

func (v *valueTarget) setName(arg any) {
	switch val := v.v.(type) {
	case interface{ SetName(string) }:
		val.SetName(fmt.Sprint(arg))
	}
}

func (v *valueTarget) setAliases(arg []string) {
	switch val := v.v.(type) {
	case interface{ SetAliases([]string) }:
		val.SetAliases(arg)
	}
}

func (v *valueTarget) setDefaultText(arg string) {
	if val, ok := v.v.(interface{ SetDefaultText(string) }); ok {
		val.SetDefaultText(arg)
	}
}

func (v *valueTarget) setHelpText(arg string) {
	if val, ok := v.v.(interface{ SetHelpText(string) }); ok {
		val.SetHelpText(arg)
	}
}

func (v *valueTarget) setManualText(arg string) {
	if val, ok := v.v.(interface{ SetManualText(string) }); ok {
		val.SetManualText(arg)
	}
}

func (v *valueTarget) setUsageText(arg string) {
	if val, ok := v.v.(interface{ SetUsageText(string) }); ok {
		val.SetUsageText(arg)
	}
}

func (v *valueTarget) setCategory(arg string) {
	if val, ok := v.v.(interface{ SetCategory(string) }); ok {
		val.SetCategory(arg)
	}
}

func (v *valueTarget) setCompletion(c Completion) {
	if val, ok := v.v.(interface{ SetCompletion(Completion) }); ok {
		val.SetCompletion(c)
	}
}

func (v *valueTarget) description() any {
	return v.builtin(func(in interface{ Description() string }) string {
		return in.Description()
	})
}

func (v *valueTarget) helpText() string {
	return v.builtin(func(in interface{ HelpText() string }) string {
		return in.HelpText()
	})
}

func (v *valueTarget) usageText() string {
	return v.builtin(func(in interface{ UsageText() string }) string {
		return in.UsageText()
	})
}

func (v *valueTarget) manualText() string {
	return v.builtin(func(in interface{ ManualText() string }) string {
		return in.ManualText()
	})
}

func (v *valueTarget) category() string {
	return v.builtin(func(in interface{ Category() string }) string {
		return in.Category()
	})
}

func (v *valueTarget) defaultText() string {
	return v.builtin(func(in interface{ DefaultText() string }) string {
		return in.DefaultText()
	})
}

func (v *valueTarget) data() map[string]any {
	return nil
}

func (v *valueTarget) SetData(name any, val any) {
	if t, ok := v.v.(interface{ SetData(any, any) }); ok {
		t.SetData(name, val)
		return
	}
	if t, ok := v.v.(interface{ SetData(string, any) }); ok {
		t.SetData(name.(string), val)
		return
	}
}

func (v *valueTarget) LookupData(name any) (any, bool) {
	if t, ok := v.v.(interface {
		LookupData(any) (any, bool)
	}); ok {
		return t.LookupData(name)
	}
	return nil, false
}

func (v *valueTarget) LocalArgs() []*Arg {
	if a, ok := v.v.(haveLocalArgs); ok {
		return a.LocalArgs()
	}
	return nil
}

func (*valueTarget) completion() Completion {
	return nil
}

func (*valueTarget) options() *Option {
	return nil
}

func (*valueTarget) pipeline(Timing) any {
	return nil
}

func (v *valueTarget) lookup() BindingLookup {
	b, _ := v.v.(BindingLookup)
	return b
}

func copyFlagsFromValueTarget(c *Context) error {
	v := c.target().(*valueTarget)

	if val, ok := v.v.(interface{ SetHidden(bool) }); ok {
		val.SetHidden(v.internalFlags().hidden())
	}
	if val, ok := v.v.(interface{ SetRequired(bool) }); ok {
		val.SetRequired(v.internalFlags().required())
	}
	if val, ok := v.v.(interface{ SetNumeric(bool) }); ok {
		val.SetNumeric(v.internalFlags().numeric())
	}

	return nil
}

func applyImplicitVisibility(c *Context) error {
	if strings.HasPrefix(strings.TrimLeft(c.Name(), "<-"), "_") {
		if c.target().internalFlags().visibleExplicitlyRequested() {
			return nil
		}
		if c.flagSetOrAncestor((internalFlags).disableAutoVisibility) {
			return nil
		}

		c.target().setInternalFlags(internalFlagHidden, true)
	}
	return nil
}

func preventSetupIfPresent(c context.Context) error {
	// PreventSetup if specified must be handled before all other options
	opts := FromContext(c).target().options()
	return execute(c, *opts&PreventSetup)
}

func applyUserOptions(c context.Context) error {
	opts := FromContext(c).target().options()
	return execute(c, opts)
}

func executeBeforeHooks(c context.Context) error {
	h, _ := FromContext(c).hookable()
	return execute(c, actionFunc(h.executeBeforeHooks))
}

func executeAfterHooks(c context.Context) error {
	h, _ := FromContext(c).hookable()
	return execute(c, actionFunc(h.executeAfterHooks))
}

func executePipelines(at Timing) Action {
	return pipelineFunc(func(ctx context.Context) pipeline {
		c := FromContext(ctx)
		deferred := c.target().uses().pipeline(at)
		user := c.target().pipeline(at)

		var actions []any
		if c.IsAction() && c.target().internalFlags().eachOccurrence() {
			actions = []any{eachOccurrenceOpt()}
		}

		actions = append(actions, deferred, user, ActionFunc(copyContextToOrigin))
		return Pipeline(actions...).(pipeline)
	})
}

func triggerOptions(ctx *Context) error {
	// Invoke the Before action on all flags and args, but only the actual
	// Action when the flag or arg was set
	handler := ctx.OptionErrorHandler()
	if handler == nil {
		handler = func(_ context.Context, err error) error {
			return err
		}
	}

	for _, f := range ctx.flagsInOrder() {
		err := triggerOption(ctx, f, handler)
		if err != nil {
			return handler(ctx, err)
		}
	}

	for _, f := range ctx.LocalArgs() {
		err := triggerOption(ctx, f, handler)
		if err != nil {
			return handler(ctx, err)
		}
	}

	return handler(ctx, nil)
}

func triggerOption(ctx *Context, f option, handler OptionErrorHandler) error {
	if flag, ok := f.(*Flag); ok && !flag.appliesIn(ctx) {
		// The flag was narrowed by PersistentIn and doesn't belong to this
		// command, so it stays dormant here.  checkPersistentInFilters reports the
		// error if the command which executes is one that can't use it.
		return nil
	}
	if f.Seen() || hasSeenImplied(f, ctx.target()) {
		child := ctx.newChild(f, ctx.Timing())
		return handler(child, child.executeSelf())
	}
	return nil
}

// checkPersistentInFilters fails the command which executes when it uses a flag that
// PersistentIn narrowed to other commands.
func checkPersistentInFilters(c *Context) error {
	for _, f := range c.Flags() {
		if f.persistentIn == nil || !f.Seen() {
			continue
		}
		if !f.appliesIn(c) {
			return optionNotAvailable(f.contextName(), c.Name())
		}
	}
	return nil
}

func hasSeenImplied(f option, parent target) bool {
	if f.internalFlags().triggerRequested() {
		return true
	}
	if f.internalFlags().seenImplied() {
		return f.internalFlags().impliedAction() || parent.internalFlags().impliedAction()
	}
	return false
}

func setupValueInitializer(c context.Context) error {
	if v, ok := FromContext(c).option().value().(valueInitializer); ok {
		return Do(c, v.Initializer())
	}
	return nil
}

func setupOptionFromEnv(c context.Context) error {
	opt := FromContext(c).option()
	return Do(c, Pipeline(
		FromEnv(opt.envVars()...),
		FromFilePath(nil, opt.filePath()),
	))
}

func triggerDeferredActions(c *Context) error {
	if pending := c.target().takeDeferred(); len(pending) > 0 {
		return Do(c, actions(pending...))
	}
	return nil
}

func triggerValidator(c *Context) error {
	if v := c.Validator(); v != nil {
		return v(c)
	}
	return nil
}

func checkForRequiredOption(c *Context) error {
	if c.option().internalFlags().required() {
		if !c.Seen("") {
			return expectedRequiredOption(c.Name())
		}
	}
	return nil
}

func checkForSupportedFlagType(c *Context) error {
	if err := checkSupportedFlagType(c.option().value()); err != nil {
		return c.internalError(err)
	}
	return nil
}

func findValueTargetByName(items []*valueTarget, name string) (*valueTarget, bool) {
	name = strings.TrimPrefix(name, "<-")
	name = strings.TrimSuffix(name, ">")
	for _, sub := range items {
		if sub.name == name {
			return sub, true
		}
	}
	return nil, false
}

func finalizeValueTargets(c *Context) error {
	h, ok := c.hookable()
	if !ok {
		return nil
	}

	var errs []error
	names := map[string]bool{}
	extra := func(string) string {
		return " (value target)"
	}
	for _, c := range h.valueTargets() {
		if c.name == "" {
			continue
		}
		errs = append(errs, support.ValidateNames(names, c.name, nil, extra)...)
	}

	if len(errs) > 0 {
		return c.internalError(fmt.Errorf("errors initializing %s: %w", targetTypeName(c.Target()), errors.Join(errs...)))
	}
	return nil
}

func targetTypeName(v any) string {
	switch v.(type) {
	case *Arg:
		return "arg"
	case *Flag:
		return "flag"
	case *Command:
		return "command"
	case *App:
		return "app"
	}
	panic(fmt.Sprintf("unexpected type %T", v))
}

var (
	_ degenerateBindingLookup = (*Context)(nil)
	_ context.Context         = (*Context)(nil)
	_ internalContext         = (*commandContext)(nil)
	_ internalContext         = (*optionContext)(nil)
	_ internalContext         = (*valueContext)(nil)
	_ BindingLookup           = (*bindingLookupWrapper)(nil)
)
