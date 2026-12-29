// Copyright 2025, 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/signal"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Carbonfrost/joe-cli/internal/privatekey"
	"github.com/Carbonfrost/joe-cli/internal/support"
	"github.com/Carbonfrost/joe-cli/internal/synopsis"
)

// ActionFunc provides the basic function for an Action
type ActionFunc func(*Context) error

type actionFunc func(context.Context) error

//counterfeiter:generate -o internal/joe-clifakes . Action

// Action represents the building block of the various actions
// to perform when an app, command, flag, or argument is being evaluated.
// In order for actions to properly handle middleware and pipelines, they
// must be units whenever aggregation happens. To denote this,
// an Action may implement interface { Pipeline()Action }, which returns
// the result of calling the Pipeline method for the action and guarantees
// a result that is in units. Custom implementations of Action which are composites of
// other actions should implement this method.
type Action interface {

	// Execute will execute the action.  If the action returns an error, this
	// may cause subsequent actions in the pipeline not to be run and cause
	// the app to exit with an error exit status.
	Execute(context.Context) error
}

// pipeliner is the convention mentioned in the Action overview which
// can produce a pipeline where necessary
type pipeliner interface {
	Pipeline() Action
}

// legacyAction uses *Context instead of context.Context in the Execute func.
// Allow this to be used in ActionOf
type legacyAction interface {
	Execute(*Context) error
}

type legacyActionWrapper struct {
	a legacyAction
}

type actionTiming interface {
	timing() Timing
	action() Action
}

//counterfeiter:generate -o internal/joe-clifakes . Middleware

// Middleware provides an action which controls how and whether the next
// action in the pipeline is executed
type Middleware interface {
	Action

	// ExecuteWithNext will execute the action and invoke Execute on the next
	// action
	ExecuteWithNext(context.Context, Action) error
}

// Setup provides simple initialization, typically used in Uses pipeline.  The Setup action
// will add the specified actions to the Before, main, and After action and run
// the Uses action immediately.
// Compared to Prototype, a Setup depends upon the
// timing, which means that an error will occur if Setup is used within a timing context
// that is later than the corresponding pipelines.
// For example, if you have Setup.Uses set,
// this implies that the Setup can only be itself added to a Uses pipeline; if you add it
// to a Before, Action, or After pipeline, an error will occur because it is too late to process
// the pipeline set in Setup.Uses.
type Setup struct {
	Uses   any
	Before any
	Action any
	After  any
}

// Prototype implements an action which sets up a flag, arg, command, or value target.  The
// prototype copies its values to the corresponding target if they have not
// already been set.  Irrelevant fields are not set and do not cause errors; for example,
// setting FilePath, Value, and EnvVars, for a Command prototype has no effect.
// When prototypes are applied to generic value targets, the value must implement
// conventional methods to control some of the setters (see ProvideValueInitializer).
// To query the existing state of the values on the value target, the value may
// implement fields or methods with the corresponding names (e.g. the method
// Name() string can get the name)
//
// Some values are merged rather than overwritten:
// Data, Options, EnvVars, and Aliases.
//
// If setup has been prevented with the PreventSetup action,
// the prototype will do nothing.  The main use of prototype is in extensions to provide
// reasonable defaults within the initialization context.
//
// Compared to Setup, in a Prototype, the Uses, Before, Action, and After pipelines ignore timing errors;
// if it is too late to apply any of them, they are skipped.
//
// The common use case is to allow defining new actions by simply returning a Prototype, and letting
// the user of the new action decide which parts get used by allowing them to specify the
// it in the pipeline of their choice.
type Prototype struct {
	Aliases     []string
	Category    string
	Data        map[string]any
	DefaultText string
	Description any
	EnvVars     []string
	FilePath    string
	HelpText    string
	ManualText  string
	Name        string
	Options     Option
	UsageText   string
	Value       any
	Completion  Completion
	NArg        any

	// Add introduces flags, args, sub-commands, or value initializers by name
	// using their decorated syntax (see [ContextPath]). This is equivalent to
	// invoking [Add] for each one using the key for the name and the value for
	// its initializer.
	Add map[string]Action

	Uses   any
	Before any
	Action any
	After  any
}

// ValidatorFunc defines an Action that applies a validation rule to a command, flag,
// or argument.  The factories Validate and ValidateRawOccurrences provide the common
// cases of obtaining the value or the explicit raw occurrence values to check.
//
// ValidatorFunc implements Action: executing it registers the validator so that it is
// run at ValidatorTiming.  Composition occurs with validators already registered (see
// ComposeValidatorFunc), which is the difference between using a ValidatorFunc and
// running an Action directly at ValidatorTiming.
//
// Because the composition is consulted at ValidatorTiming, a ValidatorFunc has to be
// registered within the Uses pipeline; registering one later is an internal error.
//
// The composed validator for the current target is available from Context.Validator.
type ValidatorFunc func(context.Context) error

// TransformFunc implements a transformation from raw occurrences, which customizes
// the behavior of parsing. The function can return string, []byte, or io.Reader.
type TransformFunc func(rawOccurrences []string) (any, error)

type hookable interface {
	hook(at Timing, handler Action) error
	executeInitializeHooks(context.Context) error
	executeBeforeHooks(context.Context) error
	executeAfterHooks(context.Context) error
	valueTargets() []*valueTarget
	addValueTarget(*valueTarget)
}

type target interface {
	SetData(name any, v any)
	LookupData(name any) (any, bool)

	uses() *actionPipelines
	options() *Option
	pipeline(Timing) any
	appendAction(Timing, Action)
	deferAction(Action)
	takeDeferred() []Action
	setDescription(any)
	setHelpText(string)
	setUsageText(string)
	setManualText(string)
	setCategory(name string)
	setDefaultText(string)
	setCompletion(Completion)
	description() any
	helpText() string
	usageText() string
	manualText() string
	category() string
	defaultText() string
	setInternalFlags(internalFlags, bool)
	internalFlags() internalFlags
	completion() Completion
	data() map[string]any
	contextName() string
}

type hooksSupport struct {
	hooks  actionPipelines
	values []*valueTarget
}

type targetSupport struct {
	p        actionPipelines
	flags    internalFlags
	private  map[any]any
	deferred []Action // Registered by descendents; see Context.WithParent
}

type actionPipelines struct {
	Initializers Action // Must be strictly initializers (no automatic regrouping)
	Before       beforePipeline
	Action       Action
	After        Action
}

type withTimingWrapper struct {
	Action
	t Timing
}

type withTimingMWWrapper struct {
	Middleware
	t Timing
}

type middlewareFunc func(context.Context, Action) error

// MiddlewareFunc provides the basic function for middleware
type MiddlewareFunc func(*Context, Action) error

// beforePipeline has sub-timings, defined in actualBeforeIndex map
type beforePipeline [actualBeforeIndexMaxValue]Action

type panicData struct {
	recovered string
	stack     string
}

// Timing enumerates the timing of an action
type Timing int

const (
	// InitialTiming which occurs during the Uses pipeline
	InitialTiming Timing = iota

	// BeforeTiming which occurs before the command executes
	BeforeTiming

	// ActionTiming which occurs for the primary action
	ActionTiming

	// AfterTiming which occurs after the command executes
	AfterTiming

	syntheticTiming

	// ValidatorTiming represents timing that happens when values are being validated
	// for an arg or flag.  This timing can be set with the At function which affects
	// the sort order of actions so that validation occurs before all other actions in Before
	// pipeline.  When the action runs, the actual timing will be BeforeTiming.
	//
	// Two kinds of validation run at this timing, in this order:
	//
	//   - The validator composed from any ValidatorFunc which was registered on the
	//     target (see ComposeValidatorFunc and Context.Validator).  It runs once, and
	//     because the composition aggregates errors, every validator in it runs even
	//     when an earlier one fails.
	//   - Actions which were registered directly with At(ValidatorTiming, …), in the
	//     order they were registered.  These stop the pipeline on the first error, so
	//     use them when a rule only makes sense once the preceding ones have passed and
	//     use a ValidatorFunc when the rules are independent.
	ValidatorTiming

	// ImplicitValueTiming represents timing that happens when an implied value is being
	// computed for an arg or flag.  This timing can be set with the At function
	// which affects the sort order of actions so that implied value timing occurs just before
	// the action.  When the action runs, the actual timing will be BeforeTiming;
	// use Context.IsImplicitTiming to detect that the action is running in
	// implicit value timing.
	ImplicitValueTiming

	// justBeforeTiming is internally used for actions that must happen just before the
	// Action timing
	justBeforeTiming
)

const (
	panicDataKey           = privatekey.PanicData
	optionalAliasesDataKey = privatekey.OptionalAliases
	dependsOnDataKey       = privatekey.DependsOn
	validatorDataKey       = privatekey.Validator
)

const (
	actualBeforeIndexValidatorTiming = iota
	actualBeforeIndexBeforeTiming
	actualBeforeIndexImplicitValueTiming
	actualBeforeIndexJustBeforeTiming
	actualBeforeIndexMaxValue
)

type targetType int

const (
	targetTypeCommand targetType = iota
	targetTypeFlag
	targetTypeArg
	targetTypeValue
	targetTypeMaxValue
)

var (
	emptyAction Action = ActionFunc(emptyActionImpl)
	patFlagName        = regexp.MustCompile(`{}`)

	actualBeforeIndex = map[Timing]int{
		ValidatorTiming:     actualBeforeIndexValidatorTiming,
		BeforeTiming:        actualBeforeIndexBeforeTiming,
		ImplicitValueTiming: actualBeforeIndexImplicitValueTiming,
		justBeforeTiming:    actualBeforeIndexJustBeforeTiming,
	}

	triggerBeforeOptions = triggerOptionsHO(BeforeTiming, (*Context).executeBefore)
	triggerAfterOptions  = triggerOptionsHO(AfterTiming, (*Context).executeAfter)

	triggerBeforeValueTargets = triggerValueTargetsHO(BeforeTiming, (*Context).executeBefore)
	triggerAfterValueTargets  = triggerValueTargetsHO(AfterTiming, (*Context).executeAfter)
	triggerValueTargets       = triggerValueTargetsHO(ActionTiming, (*Context).executeSelf)
	initializeValueTargets    = triggerValueTargetsHO(InitialTiming, (*Context).initialize)

	// defaultCommand defines the flow for how a command is executed during the
	// initialization and other pipeline stages.  (See also defaultOption.)
	//
	// _Deferred pipelines_ accumulate actions that were registered in previous
	//    steps in the flow, including possibly from other targets.  Note that
	//    deferred pipelines occur BEFORE user pipelines because the user
	//    cannot re-entrantly queue additional deferrals at the particular timing
	//    anyway.  (Said another way and by example, calling Before() within a
	//    Before action just invokes it immediately rather than try queueing it.)
	//
	defaultCommand = actionPipelines{
		Initializers: actions(
			IfMatch(RootCommand,
				actions(
					ActionFunc(setupDefaultData),
					ActionFunc(setupDefaultIO),
					ActionFunc(fixupCommandInternals),
					ActionFunc(setupDefaultTemplateFuncs),
					ActionFunc(setupDefaultTemplates),
					SuggestCommand(),
				),
			),
			actionFunc(preventSetupIfPresent),
			executePipelines(InitialTiming),
			actionFunc(applyUserOptions),
			ActionFunc(applyImplicitVisibility),
			IfMatch(RootCommand,
				actions(
					optionalCommand("help", ActionOf(func(c context.Context) error {
						// HACK For some reason, in this context DisplayHelpScreen is not
						// pure and can capture state in between unit tests, so we need
						// this wrapping action func
						return Do(c, DisplayHelpScreen())
					})),
					optionalFlag("help", DisplayHelpScreen()),
					optionalCommand("version", PrintVersion()),
					optionalFlag("version", PrintVersion()),
					actionFunc(setupCompletion),
					setupExtensionUsings(),
				),
			),
			actionFunc(ensureSubcommands),
			ActionFunc(initializeFlagsArgs),
			ActionFunc(initializeSubcommands),
			ActionFunc(initializeValueTargets),
			ActionFunc(triggerDeferredActions),
			ActionFunc(finalizeArgsAndFlags),
			ActionFunc(orderFlags),
			ActionFunc(finalizeSubcommands),
			ActionFunc(finalizeValueTargets),
			ActionFunc(enforceReservedOptions),
			ActionFunc(setInternalFlag(internalFlagInitialized)),
			At(ActionTiming, actionFunc(triggerRobustParsingAndCompletion)),
		),
		Action: actions(
			ActionFunc(triggerOptions),
			ActionFunc(triggerValueTargets),
			IfMatch(subcommandDidNotExecute,
				actions(
					ActionFunc(checkPersistentInFilters),
					executePipelines(ActionTiming),
				),
			),
		),
		Before: beforePipeline{
			actualBeforeIndexValidatorTiming: actions(
				ActionFunc(triggerValidator),
			),
			actualBeforeIndexBeforeTiming: actions(
				actionFunc(executeBeforeHooks),
				executePipelines(BeforeTiming),
				ActionFunc(triggerBeforeOptions),
				ActionFunc(triggerBeforeValueTargets),
			),
		},
		After: actions(
			actionFunc(executeAfterHooks),
			executePipelines(AfterTiming),
			ActionFunc(triggerAfterOptions),
			ActionFunc(triggerAfterValueTargets),
			ActionFunc(failWithContextError),
		),
	}

	defaultOption = actionPipelines{
		Initializers: actions(
			actionFunc(preventSetupIfPresent),
			executePipelines(InitialTiming),
			actionFunc(applyUserOptions),
			ActionFunc(applyImplicitVisibility),
			actionFunc(setupValueInitializer),
			actionFunc(setupOptionFromEnv),
			ActionFunc(initializeValueTargets),
			ActionFunc(triggerDeferredActions),
			ActionFunc(finalizeValueTargets),
			ActionFunc(checkForSupportedFlagType),
			ActionFunc(enforceReservedOptions),
			ActionFunc(setInternalFlag(internalFlagInitialized)),
		),
		Before: beforePipeline{
			actualBeforeIndexValidatorTiming: actions(
				ActionFunc(triggerValidator),
			),
			actualBeforeIndexBeforeTiming: actions(
				executePipelines(BeforeTiming),
				ActionFunc(triggerBeforeValueTargets),
			),
			actualBeforeIndexJustBeforeTiming: actions(
				ActionFunc(checkForRequiredOption),
			),
		},
		Action: actions(
			executePipelines(ActionTiming),
			ActionFunc(triggerValueTargets),
		),
		After: actions(
			executePipelines(AfterTiming),
			ActionFunc(triggerAfterValueTargets),
		),
	}

	defaultValue = actionPipelines{
		Initializers: actions(
			executePipelines(InitialTiming),
			ActionFunc(applyImplicitVisibility),
			ActionFunc(initializeFlagsArgs),
			ActionFunc(triggerDeferredActions),
			ActionFunc(finalizeArgsAndFlags),
			ActionFunc(copyFlagsFromValueTarget),
			ActionFunc(setInternalFlag(internalFlagInitialized)),
		),
		Before: beforePipeline{
			actualBeforeIndexValidatorTiming: actions(
				ActionFunc(triggerValidator),
			),
			actualBeforeIndexBeforeTiming: actions(
				executePipelines(BeforeTiming),
				ActionFunc(triggerBeforeOptions),
			),
		},
		Action: actions(
			ActionFunc(triggerOptions),
			executePipelines(ActionTiming),
		),
		After: actions(
			executePipelines(AfterTiming),
			ActionFunc(triggerAfterOptions),
		),
	}

	errCantHook      = errors.New("hooks are not supported in this context")
	errCantRemove    = errors.New("the target cannot be removed")
	errAssertFailed  = errors.New("context does not meet requirements for action")
	errFlagOnly      = errors.New("action can only be used with a flag")
	errFlagOrArgOnly = errors.New("action can only be used with a flag or arg")
	errNoContainer   = errors.New("no container available to defer the action")

	errPseudoNoCommands = errors.New("pseudo command requires at least one command")

	timingLabels = map[Timing][2]string{
		ActionTiming:        {"action timing", "ACTION"},
		AfterTiming:         {"after timing", "AFTER"},
		BeforeTiming:        {"before timing", "BEFORE"},
		ImplicitValueTiming: {"implicit value timing", "IMPLICIT_VALUE"},
		InitialTiming:       {"initial timing", "INITIAL"},
		ValidatorTiming:     {"validator timing", "VALIDATOR"},
	}

	// ErrImplicitValueAlreadySet occurs when the value for a flag
	// or arg is set multiple times within the implicit timing.
	ErrImplicitValueAlreadySet = errors.New("value already set implicitly")

	// In order to break an initialization cycle, this is a value
	// that is late initialized in init() rather than
	// a function that directly depends upon its values.
	flow [targetTypeMaxValue]*actionPipelines

	tagged  = Data(SourceAnnotation())
	pkgPath = reflect.TypeFor[Action]().PkgPath()

	globals = struct {
		sync.RWMutex
		uses []Action
	}{}
)

func init() {
	flow = [...]*actionPipelines{
		targetTypeFlag:    &defaultOption,
		targetTypeArg:     &defaultOption,
		targetTypeCommand: &defaultCommand,
		targetTypeValue:   &defaultValue,
	}
}

// Execute executes the Setup, which assigns the various parts to their
// pipelines
func (s Setup) Execute(ctx context.Context) error {
	return s.Pipeline().Execute(ctx)
}

// Pipeline converts the setup into a pipeline
func (s Setup) Pipeline() Action {
	return Pipeline(
		atRare(InitialTiming, s.Uses),
		atRare(BeforeTiming, s.Before),
		atRare(ActionTiming, s.Action),
		atRare(AfterTiming, s.After),
	)
}

func atRare(t Timing, v any) Action {
	if v == nil {
		return nil
	}

	return At(t, Pipeline(
		v,

		// TODO Seems like a hack to workaround middleware not working from nested prototypes
		copyContextToOrigin,
	))
}

// internal type so we can flatten nested pipelines
type pipeline struct {
	actions []Action
}

func (p pipeline) Execute(ctx context.Context) error {
	return toCons(ctx, p.actions).Execute(ctx)
}

type simplePipeline []Action

func (p simplePipeline) Execute(ctx context.Context) error {
	for _, a := range p {
		if err := execute(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

func flatten(actions []Action) []Action {
	var result []Action

	for _, a := range actions {
		switch v := a.(type) {
		case pipeline:
			result = append(result, flatten(v.actions)...)
		case pipeliner:
			result = append(result, flatten([]Action{v.Pipeline()})...)
		case nil:
			continue
		default:
			result = append(result, a)
		}
	}

	return result
}

func toCons(ctx context.Context, actions []Action) Action {
	if len(actions) == 0 {
		return ActionOf(nil)
	}

	// As an optimization, look for pipelineFunc before copying
	if slices.ContainsFunc(actions, func(a Action) bool {
		_, ok := a.(pipelineFunc)
		return ok
	}) {
		actual := make([]Action, 0, len(actions))
		for _, a := range actions {
			if pf, ok := a.(pipelineFunc); ok {
				actual = append(actual, flatten(pf(ctx).actions)...)
			} else {
				actual = append(actual, a)
			}
		}
		actions = actual
	}

	// Generation of middleware traces backward from the end so that the next pointer
	// is available for middleware or the general case. This is a singly linked list.
	var hasMiddleware bool
	next := actions[len(actions)-1]
	for i := len(actions) - 2; i >= 0; i-- {
		current := ActionOf(actions[i])

		if mw, ok := current.(Middleware); ok {
			next = middlewareCons{
				mw:   mw,
				next: next,
			}
			hasMiddleware = true
		} else if c, ok := current.(*cons); ok {
			// When present, *cons is a label which is updated to the correct
			// references so that it can be named within middleware (see IfMatch, the only
			// case where this pertains)
			c.next = next

			next = cons{
				current: emptyAction,
				next:    next,
			}

			hasMiddleware = true
		} else {
			next = cons{
				current: current,
				next:    next,
			}
		}
	}

	if hasMiddleware {
		return next
	}

	return simplePipeline(actions)
}

// pipelineFunc is a special pipeline that is computed within the
// final steps before executing a pipeline.
type pipelineFunc func(context.Context) pipeline

func (pipelineFunc) Execute(context.Context) error {
	panic("unexpected call to sentinel type")
}

type middlewareCons struct {
	mw   Middleware
	next Action
}

func (m middlewareCons) Execute(ctx context.Context) error {
	return m.mw.ExecuteWithNext(ctx, m.next)
}

type cons struct {
	current Action
	next    Action
}

func (s cons) Execute(ctx context.Context) error {
	if err := s.current.Execute(ctx); err != nil {
		return err
	}
	return s.next.Execute(ctx)
}

// Pipeline combines various actions into a single action.
// The result is a pipeline, a sequence of actions atomized into units.
// In particular, pipelines are "flattened" when they contain other pipelines,
// and clients must identify whenever actions require conversion into pipelines
// (see docs for Action)
func Pipeline(actions ...any) Action {
	if len(actions) == 0 {
		return ActionOf(nil)
	}

	myActions := make([]Action, len(actions))
	for i, a := range actions {
		myActions[i] = ActionOf(a)
	}

	return pipelineActions(myActions)
}

func pipelineActions(actions []Action) pipeline {
	flat := flatten(actions)
	return pipeline{actions: flat}
}

// Do invokes the actions with the given context
func Do(c context.Context, action Action) error {
	if action == nil {
		return nil
	}
	return action.Execute(c)
}

// SourceAnnotation gets the name and value of the annotation added to the Data
// of all flags and commands that are initialized from this package
func SourceAnnotation() (string, string) {
	return "Source", pkgPath
}

// Extend inserts an action into the initialization of new apps.  Generally, this is used
// within extensions to simplify integration of extensions with apps.
func Extend(a Action) {
	globals.Lock()
	defer globals.Unlock()

	globals.uses = append(globals.uses, a)
}

// SuppressError wraps an action to ignore its error.
func SuppressError(a Action) Action {
	return ActionOf(func(c context.Context) error {
		a.Execute(c)
		return nil
	})
}

// Once wraps an action to ensure that it is run once and only once, similar to how
// [sync.Once] works. If the underlying action returns an error, then that error is returned on
// subsequent calls to Once.
func Once(a Action) Action {
	if a == nil {
		return nil
	}
	var once sync.Once
	var err error

	return actionFunc(func(ctx context.Context) error {
		once.Do(func() {
			err = a.Execute(ctx)
		})
		return err
	})
}

// Recover wraps an action to recover from a panic
func Recover(a Action) Action {
	return actionFunc(func(c context.Context) error {
		defer func() {
			if rvr := recover(); rvr != nil {
				FromContext(c).SetData(panicDataKey, &panicData{
					recovered: fmt.Sprint(rvr),
					stack:     formatStack(),
				})
			}
		}()
		return Do(c, a)
	})
}

func formatStack() string {
	return string(debug.Stack())
}

func failWithContextError(c *Context) error {
	if r, ok := c.LookupData(panicDataKey); ok {
		rvr := r.(*panicData)
		fmt.Fprint(c.Stderr, rvr.stack)
		return c.internalError(errors.New(rvr.recovered))
	}
	return nil
}

// Before revises the timing of the action so that it runs in the Before pipeline.
// This function is used to wrap actions in the initialization pipeline that will be
// deferred until later.
func Before(a Action) Action {
	return At(BeforeTiming, a)
}

// After revises the timing of the action so that it runs in the After pipeline.
// This function is used to wrap actions in the initialization pipeline that will be
// deferred until later.
func After(a Action) Action {
	return At(AfterTiming, a)
}

// Initializer marks an action handler as being for the initialization phase.  When such a handler
// is added to the Uses pipeline, it will automatically be associated correctly with the initialization
// of the value.  Otherwise, this handler is not special
func Initializer(a Action) Action {
	return At(InitialTiming, a)
}

// At wraps an action and causes it to execute at the given timing.
func At(t Timing, a Action) Action {
	if t == ImplicitValueTiming {
		a = Before(Pipeline(
			setInternalFlag(internalFlagImplicitTimingActive),
			a,
			unsetInternalFlag(internalFlagImplicitTimingActive)))
	}
	if at, ok := a.(actionTiming); ok {
		if at.timing().actual() == t.actual() {
			return a
		}
		a = at.action()
	}
	if mw, ok := a.(Middleware); ok {
		return withTimingMWWrapper{mw, t}
	}
	return withTimingWrapper{a, t}
}

// ActionOf converts a value to an Action.  Any of the following types can be converted:
//
//   - func(*Context) error
//   - func(*Context)
//   - func(context.Context) error  (same signature as Action.Execute)
//   - func(context.Context)
//   - func() error
//   - func()
//   - Action
//   - error
//
// You can also implement the legacy Action interface which used *Context instead of
// context.Context in the Execute method (i.e. Execute(*Context) error)
// As a special case, these signatures are allowed in order to provide middleware:
//
//   - func(Action)Action
//   - func(*Context, Action) error
//
// Remember that the next action can be nil, and indeed the implementation of
// Execute (for implementing plain Action) the approach is to delegate to this function
// using a nil next action.
//
// Any other type causes a panic.
func ActionOf(item any) Action {
	switch a := item.(type) {
	case nil:
		return emptyAction
	case []Action:
		return pipelineActions(a)
	case func(*Context) error:
		return ActionFunc(a)
	case Action:
		return a
	case legacyAction:
		return legacyActionWrapper{a}
	case func(*Context):
		return ActionFunc(func(c *Context) error {
			a(c)
			return nil
		})
	case func(context.Context) error:
		return actionFunc(a)
	case func(context.Context):
		return actionFunc(func(c context.Context) error {
			a(c)
			return nil
		})
	case func() error:
		return actionFunc(func(context.Context) error {
			return a()
		})
	case func():
		return actionFunc(func(context.Context) error {
			a()
			return nil
		})
	case func(*Context, Action) error:
		return MiddlewareFunc(a)
	case func(context.Context, Action) error:
		return middlewareFunc(a)
	case func(Action) Action:
		return middlewareFunc(func(c context.Context, next Action) error {
			return Do(c, a(next))
		})
	case error:
		return ActionOf(func() error {
			return a
		})
	}
	panic(fmt.Sprintf("unexpected type: %T", item))
}

// ContextValue provides an action which updates the context with a
// value.
//
// Deprecated: Use WithContextValue middleware instead
func ContextValue(key, value any) Action {
	return actionThunk2((*Context).SetContextValue, key, value)
}

// SetContext provides an action which sets the context
//
// Deprecated: Use WithContext middleware instead to avoid mutation
func SetContext(ctx context.Context) Action {
	return actionThunk1((*Context).SetContext, ctx)
}

// WithContext provides middleware that wraps the context for subsequent actions
func WithContext(fn func(context.Context) context.Context) Middleware {
	return MiddlewareFunc(func(c *Context, next Action) error {
		newCtx := fn(c.Context())
		wrapped := c.withWrappedContext(newCtx)
		return Do(wrapped, next)
	})
}

// WithContextValue provides middleware for adding values
func WithContextValue(key, value any) Middleware {
	return WithContext(func(ctx context.Context) context.Context {
		return context.WithValue(ctx, key, value)
	})
}

// withWrappedContext creates a shallow copy with a different ref
// Used internally by middleware to propagate context without mutation
func (c *Context) withWrappedContext(ctx context.Context) *Context {
	wrapped := *c
	wrapped.state = &wrappedContextState{
		orig: c,
		ref:  ctx,
	}
	return &wrapped
}

// WithContextOf provides middleware that wraps the context for subsequent actions
func WithContextOf(name any, a Action) Action {
	return ActionFunc(func(c *Context) error {
		ctx := c.ContextOf(name)
		if ctx == nil {
			return nil
		}
		return ctx.Do(a)
	})
}

// Timeout provides an action which adds a timeout to the context.  The
// duration can be specified explicitly; however, when omitted and used
// within the Uses pipeline of a flag or arg, it sets up reasonable
// defaults and reads the duration from the flag or arg. If Timeout is run where
// no duration was ever specified (either explicitly or read from the flag
// or arg), this is an internal error.
func Timeout(timeoutopt ...time.Duration) Action {
	if len(timeoutopt) > 1 {
		panic("expected 0 or 1 args for timeoutopt")
	}

	return Pipeline(
		&Prototype{
			Name:     "timeout",
			HelpText: "Set a timeout after which the operation is canceled",
			Value:    new(time.Duration),
		},
		Before(ActionFunc(func(c1 *Context) error {
			timeout, err := timeoutDuration(c1, timeoutopt)
			if err != nil {
				return err
			}

			// Refer to comments in HandleSignal
			ctx, cancel := context.WithTimeout(c1.Context(), timeout)
			return Do(c1, Pipeline(
				SetContext(ctx),
				cancelAfter(cancel),
			))
		})),
	)
}

func timeoutDuration(c *Context, timeoutopt []time.Duration) (time.Duration, error) {
	if len(timeoutopt) == 1 {
		return timeoutopt[0], nil
	}
	if d := c.Duration(""); d != 0 {
		return d, nil
	}
	return 0, c.internalError(fmt.Errorf("timeout: no duration was specified"))
}

func cancelAfter(fn context.CancelFunc) Action {
	var f func() = fn
	return After(ActionOf(f))
}

// SetValue provides an action which sets the value of the flag or argument.  As a special
// case, nil resets the value to its zero value.  (See Set for more information about how
// values are set.)
func SetValue(v any) Action {
	return actionThunk1((*Context).SetValue, v)
}

// Accessory provides an action which sets up an accessory flag for the current flag or argument.
// A common pattern is that a flag has a related sibling flag that can be used to refine the value.
// For example, you might define a --recursive flag next to a FileSet argument.  When a Value
// supports an accessory flag prototype, you can use this action to activate it from its Uses pipeline.
//
// The value of name determines the accessory flag name.  There are two special cases.  If it is blank,
// then the name from the prototype will be used.  If it is "-", then it will be derived from the other flag.
// For example, in the case of the FileSet recursive flag as described earlier, if the FileSet flag were
// named "files", then the accessory flag would be named --files-recursive.
func Accessory[T any, A Action](name string, fn func(T) A, actionopt ...Action) Action {
	return ActionFunc(func(c *Context) error {
		if !c.isOption() {
			return c.internalError(errFlagOrArgOnly)
		}
		val := c.Value("").(T)
		var proto Action
		if fn != nil {
			proto = fn(val)
		}

		return c.AddFlag(nil, accessory(c, proto, name, actionopt...))
	})
}

// Accessory0 provides an action which sets up an accessory flag for the current flag or argument.
// A common pattern is that a flag has a related sibling flag that can be used to refine the value.
//
// The value of name determines the accessory flag name.  There are two special cases.
// If it is "-", then it will be derived from the other flag.
// For example, if a FileSet flag were named "files", then the accessory flag for the
// recursive option would be named--files-recursive.
func Accessory0(name string, actionopt ...Action) Action {
	return actionFunc(func(ctx context.Context) error {
		c := FromContext(ctx)
		if !c.isOption() {
			return c.internalError(errFlagOrArgOnly)
		}
		return Do(c, AddFlag(nil, accessory(c, nil, name, actionopt...)))
	})
}

func accessory(ctx context.Context, proto Action, name string, actionopt ...Action) Action {
	c := FromContext(ctx)
	var (
		dep = withoutDecorators(c.Name())

		ensureCategory = Prototype{
			Category: c.option().category(),
		}
		ensureName = func() Action {
			switch name {
			case "":
				return nil
			case "-":
				return ActionFunc(func(c *Context) error {
					return c.SetName(dep + "-" + withoutDecorators(c.Name()))
				})
			default:
				return Name(name)
			}
		}()
	)
	return Pipeline(Data("DependentFlag", dep), proto, ensureCategory, ensureName, actions(actionopt...))
}

// Enum provides validation that a particular flag or arg value matches a given set of
// legal values.  The operation applies to the raw values in the occurrences.
// When used, it also sets the flag synopsis to a reasonable default derived from the values
// unless the flag provides its own specific synopsis.  This enables completion on the enumerated
// values.
func Enum(opts ...any) Action {
	oset := map[string]bool{}
	options := make([]string, len(opts))
	var actions []Action

	for i, opt := range opts {
		o := fmt.Sprint(opt)
		options[i] = o
		actions = append(actions, ValueHelpText(opt, ""))
		oset[o] = true
	}
	var usageText string
	if len(options) > 3 {
		usageText = "(" + strings.Join(options[0:3], "|") + "|...)"
	} else {
		usageText = "(" + strings.Join(options, "|") + ")"
	}

	return Pipeline(
		&Prototype{
			UsageText:  usageText,
			Completion: ValueCompletion(options...),
		},
		Pipeline(actions),
		ValidatorFunc(func(ctx context.Context) error {
			c := FromContext(ctx)
			name := c.Name()
			expected := listOfValues(options, true)
			for _, occur := range c.RawOccurrences("") {
				if _, ok := oset[occur]; !ok {
					cause := fmt.Errorf("unrecognized value %q for %s, expected %s", occur, name, expected)
					return argTakerError(name, occur, cause, nil)
				}
			}
			return nil
		}),
	)
}

// Requires indicates a flag that requires another flag be present.
func Requires(names ...string) ValidatorFunc {
	return func(ctx context.Context) error {
		c := FromContext(ctx)
		if c.Seen("") {
			unseen := make([]string, 0, len(names))
			for _, o := range names {
				if !c.Seen(o) {
					unseen = append(unseen, optionName(o))
				}
			}
			if len(unseen) == 0 {
				return nil
			}

			return fmt.Errorf("%s must be specified with %s", c.Name(), listOfValues(unseen, false, "and"))
		}

		return nil
	}
}

// DependsOn declares that the flag must run after the named flags, which provides
// the topological sort order in which the flags of a command are actually executed
// and hooked.  This action is set up within the Uses pipeline, and it does not itself
// affect the Uses pipeline: flags always initialize in no guaranteed order, though
// likely in the order in which they were defined.  When present, the ordering applies
// to the other timings, which is to say the Before, Action, and After pipelines of
// the flag along with the hooks that were registered on it.
//
//	&cli.Flag{
//	    Name: "output",
//	    Uses: cli.DependsOn("format"),  // --format runs before --output
//	}
//
// The ordering does not affect the relative order of flags, persistent flags, and args
// as a whole; flags always run before args and persistent flags before local flags.
// It is an internal error for a flag to name an arg as a dependency or to name a
// flag which doesn't exist by the conclusion of the command's initialization.  Naming a
// persistent flag is redundant though not an error, because the general ordering
// already implies that local flags depend upon the ones defined by an ancestor command.
// It is also an internal error for the dependencies to introduce a cycle.
//
// The options OrderFirst and OrderLast provide absolute ordering.  They only break ties;
// the more specific ordering from DependsOn supersedes them.
func DependsOn(flags ...string) Action {
	return ActionFunc(func(c *Context) error {
		if err := c.requireInit(); err != nil {
			return err
		}
		if !c.IsFlag() {
			return c.internalError(errFlagOnly)
		}

		existing, _ := c.target().LookupData(dependsOnDataKey)
		names, _ := existing.([]string)
		return c.SetData(dependsOnDataKey, append(names, flags...))
	})
}

// Mutex validates that explicit values are used mutually exclusively.
// When used on any flag in a mutex group, the other named flags are not allowed to be
// used.
func Mutex(names ...any) ValidatorFunc {
	return func(ctx context.Context) error {
		c := FromContext(ctx)
		if c.isOption() && c.Seen("") {
			alsoSeen := make([]string, 0, len(names))
			for _, o := range names {
				if opt, ok := c.lookupOption(o); ok && c.Seen(o) {
					if c.option() == opt {
						continue // Don't count self
					}
					alsoSeen = append(alsoSeen, opt.contextName())
				}
			}
			return alsoSeenError(c.Name(), alsoSeen)

		} else if c.IsCommand() {
			seen := make([]string, 0, len(names))
			for _, o := range names {
				if opt, ok := c.lookupOption(o); ok && c.Seen(o) {
					seen = append(seen, opt.contextName())
				}
			}
			if len(seen) == 0 {
				return nil
			}
			return alsoSeenError(seen[0], seen[1:])
		}

		return nil
	}
}

func alsoSeenError(name string, alsoSeen []string) error {
	switch len(alsoSeen) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("either %s or %s can be used, but not both", name, alsoSeen[0])
	default:
		return fmt.Errorf("can't use %s together with %s", name, listOfValues(alsoSeen, false))
	}
}

// Validate provides a validator which obtains the value of the flag or arg and checks it
// against the specified function.  The value is converted to the type T, which is an
// internal error if the flag or arg was not defined with a compatible Value.
//
//	&cli.Flag{
//	    Name: "port",
//	    Value: new(int),
//	    Uses: cli.Validate(func(port int) error {
//	        if port < 1024 {
//	            return errors.New("must be a non-privileged port")
//	        }
//	        return nil
//	    }),
//	}
//
// The validator runs whether or not the flag or arg was actually specified, which means
// that it also applies to the default value.  Compare ValidateRawOccurrences which checks
// the values as they were specified rather than as they were parsed.
func Validate[T any](fn func(T) error) ValidatorFunc {
	if fn == nil {
		return nil
	}
	return func(ctx context.Context) error {
		c := FromContext(ctx)
		value, ok := c.Value("").(T)
		if !ok {
			return c.internalError(fmt.Errorf("can't validate %s: value is not %v", c.Name(), reflect.TypeFor[T]()))
		}
		return fn(value)
	}
}

// ValidateRawOccurrences provides a validator which applies a validation rule to the
// explicit raw occurrence values for a flag or argument.  The resulting error names the
// flag or arg which was being validated.  Compare Validate which checks the parsed
// value.
func ValidateRawOccurrences(rawOccurrences func([]string) error) ValidatorFunc {
	if rawOccurrences == nil {
		return nil
	}
	return func(ctx context.Context) error {
		c := FromContext(ctx)
		if err := rawOccurrences(c.RawOccurrences("")); err != nil {
			return argTakerError(c.Name(), "", err, nil)
		}
		return nil
	}
}

// ComposeValidatorFunc combines validators into a single validator.  Every validator is
// invoked, even when an earlier one fails, and the errors are aggregated using
// [errors.Join].  When only one validator fails, its error is returned as-is so that its
// type is preserved (which matters to ExitCoder and ParseError).  Nil validators are
// ignored, and the result is nil if no validator remains.
func ComposeValidatorFunc(validators ...ValidatorFunc) ValidatorFunc {
	actual := make([]ValidatorFunc, 0, len(validators))
	for _, v := range validators {
		if v != nil {
			actual = append(actual, v)
		}
	}
	if len(actual) == 0 {
		return nil
	}
	if len(actual) == 1 {
		return actual[0]
	}
	return func(ctx context.Context) error {
		errs := make([]error, 0, len(actual))
		for _, v := range actual {
			if err := v(ctx); err != nil {
				errs = append(errs, err)
			}
		}
		if len(errs) == 1 {
			return errs[0]
		}
		return errors.Join(errs...)
	}
}

// Data sets metadata for a command, flag, arg, or expression.  This handler is generally
// set up inside a Uses pipeline. When value is nil, the corresponding
// metadata is deleted. If key is a string, it is considered public data (equivalent to setting
// to the Data map on the target). Other types are private
func Data(key any, value any) Action {
	return actionThunk2((*Context).SetData, key, value)
}

// Category sets the category of a command, flag, or expression.  This handler is generally
// set up inside a Uses pipeline.
func Category(name string) Action {
	return actionThunk1((*Context).SetCategory, name)
}

// SynopsisCategory sets the synopsis category of a flag, which is a name that is used
// to condense the flag together with the other flags of the category within the synopsis
// of a command.  Rather than being listed individually, the flags of a synopsis category
// are suppressed and the category is represented by a single opaque category label.
// Synopsis categories are listed last among the flags in the synopsis.  This behavior can
// be turned off for a command with the option DisableSynopsisCategories.  This handler is
// generally set up inside a Uses pipeline.
//
//	&cli.Flag{Uses: cli.SynopsisCategory("http-client")}
//
// The synopsis category is unrelated to Category, which groups flags on the help screen.
func SynopsisCategory(name string) Action {
	return Data(synopsis.CategoryData, name)
}

// Name sets the name of a command, flag, or expression.  This handler is generally
// set up inside a Uses pipeline.
func Name(name string) Action {
	return actionThunk1((*Context).SetName, name)
}

// Alias sets the given alias on the flag or command.  For args, the action is ignored
func Alias(a ...string) Action {
	return actionThunkVar1((*Context).AddAlias, a)
}

// OptionalAlias adds an alias to a flag or command only if the name has not been
// defined yet. This action is added to the Uses pipeline, and the insertion of
// the alias happens during finalization of args and flags.
func OptionalAlias(a ...string) Action {
	return ActionFunc(func(c *Context) error {
		optionalAliases, _ := c.target().LookupData(optionalAliasesDataKey)
		aliases, _ := optionalAliases.([]string)
		aliases = append(aliases, a...)
		c.SetData(optionalAliasesDataKey, aliases)
		return nil
	})
}

// Description sets the description of a command, flag, or expression.  This handler is generally
// set up inside a Uses pipeline.  The type should be string or fmt.Stringer
// Consider implementing a custom Stringer value that defers calculation of the description if the
// description is expensive to calculate.  One convenient implementation is from Template.Bind or
// Template.BindFunc. The implementation can also provide:
//
//   - SortUsage()        called when the option [SortedExprs] was used, which generally
//     indicates that any expressions or other sub-details should be sorted.
func Description(v any) Action {
	return actionThunk1((*Context).SetDescription, v)
}

// HelpText sets the help text for the current target
func HelpText(s string) Action {
	return actionThunk1((*Context).SetHelpText, s)
}

// ValueHelpText describes one of the values which is possible for a flag.  This handler is
// generally set up inside a Uses pipeline, and each use appends to the table of values for
// the flag.  The table is rendered on the default help screen indented beneath the flag.
// The table is only descriptive; it does not affect which values the flag accepts.
// Use a validator or a Value implementation for that purpose.
func ValueHelpText(value any, helpText string) Action {
	return actionThunk2((*Context).SetValueHelpText, value, helpText)
}

// ValueManualText sets the manual text for one of the values which is possible for a flag.
// If the value was already described (such as by ValueHelpText), its manual text is merged
// into the existing entry of the table; otherwise, a new entry is appended.
func ValueManualText(value any, manualText string) Action {
	return actionThunk2((*Context).SetValueManualText, value, manualText)
}

// DefaultText sets the default text of a command, flag, or expression.  This handler is generally
// set up inside a Uses pipeline.
func DefaultText(name string) Action {
	return actionThunk1((*Context).SetDefaultText, name)
}

// UsageText sets the help text for the current target
func UsageText(s string) Action {
	return actionThunk1((*Context).SetUsageText, s)
}

// ManualText sets the manual text of a command, flag, arg, or expression.
func ManualText(s string) Action {
	return actionThunk1((*Context).SetManualText, s)
}

// Hook registers a hook that runs for any context in the given timing.
func Hook(timing Timing, handler Action) Action {
	return actionThunk2((*Context).Hook, timing, handler)
}

// HookBefore registers a hook that runs for the matching elements.  See ContextPath for
// the syntax of patterns and how they are matched.
func HookBefore(pattern string, handler Action) Action {
	return actionThunk2((*Context).HookBefore, pattern, handler)
}

// HookAfter registers a hook that runs for the matching elements.  See ContextPath for
// the syntax of patterns and how they are matched.
func HookAfter(pattern string, handler Action) Action {
	return actionThunk2((*Context).HookAfter, pattern, handler)
}

// HandleSignal provides an action that provides simple handling of a signal, usually os.Interrupt.
// HandleSignal updates the Context to handle the signal by exposing the context Done() channel.
// Compare this behavior to os/signal.NotifyContext.  Here's an example:
//
//	&cli.Command{
//	   Name: "command",
//	   Uses: cli.HandleSignal(os.Interrupt),
//	   Action: func(c *cli.Context) error {
//	       for {
//	           select {
//	           case <-c.Done():
//	               // Ctrl+C was called
//	               return nil
//	           default:
//	               // process another step, use return to exit
//	           }
//	       }
//	   }
//	}
//
// The signal handler is unregistered in the After pipeline.  The recommended approach
// is therefore to place cleanup into After and consider using a timeout.
// The process will be terminated when the user presses ^C for the second time:
func HandleSignal(s ...os.Signal) Action {
	// Derive from c1.Context() rather than c1 itself; the latter would create a
	// cycle, which SetContext rejects with ErrContextCycle.
	return Before(ActionFunc(func(c1 *Context) error {
		ctx, stop := signal.NotifyContext(c1.Context(), s...)
		return Do(c1, Pipeline(
			SetContext(ctx),
			cancelAfter(stop),
		))
	}))
}

// OptionalValue makes the flag's value optional, and when its value is not specified
// or is blank, the value of the flag is set to the value v.  Say a flag is defined as:
//
//	&Flag {
//	  Name: "secure",
//	  Aliases: []string{"s"},
//	  Value: cli.String(),
//	  Uses: cli.OptionalValue("TLS1.2"),
//	}
//
// This example means that --secure without a value is the same as --secure=TLS1.2.
// The synopsis of the flag names the value and encloses it in brackets to convey that it
// can be omitted, which in this example reads --secure[=TLS1.2].
// As a special case, the trailing equal sign does not set the value; that is, --secure= and --secure
// are the same and both equivalent to --secure=TLS1.2. The idiomatic way to allow clearing the value
// is to enable the [No] option, which would create the --no-secure flag whose behavior is to
// explicitly set the --secure flag to the empty string.
// This main use case for this feature is when you have a flag that has three
// configurations: an implied default value (when the flag is not present at all),
// a common and often different opt-in shorthand value (when the flag is specified
// but no value is), and an explicit value (when the flag is specified in the
// typical fashion). For short options, no space can be between the flag and value
// (e.g. you need -sTLS1.2 to specify a String to the -s option, which in the example
// is set up as its alias).
// In general, making the value of a non-Boolean flag optional is not recommended when
// the command also allows arguments because it can make the syntax ambiguous.
func OptionalValue(v any) Action {
	return actionThunk1((*Context).SetOptionalValue, v)
}

// ProvideValueInitializer causes an additional child context to be created
// which is used to initialize an arbitrary value.  For more information,
// refer to the implementation provided by Context.ProvideValueInitializer.
func ProvideValueInitializer(v any, name string, actionopt ...Action) Action {
	return actionThunkVar3((*Context).ProvideValueInitializer, v, name, actionopt...)
}

// WithCommand defers the action so that it runs in the context of the nearest
// containing command.  See [Context.WithCommand].
func WithCommand(a Action) Action {
	return actionThunk1((*Context).WithCommand, a)
}

// WithArg defers the action so that it runs in the context of the nearest
// containing arg.  See [Context.WithArg].
func WithArg(a Action) Action {
	return actionThunk1((*Context).WithArg, a)
}

// WithFlag defers the action so that it runs in the context of the nearest
// containing flag.  See [Context.WithFlag].
func WithFlag(a Action) Action {
	return actionThunk1((*Context).WithFlag, a)
}

// WithParent defers the action so that it runs in the context of the immediate
// parent, whatever its type.  See [Context.WithParent].
func WithParent(a Action) Action {
	return actionThunk1((*Context).WithParent, a)
}

// Add adds a flag, arg, sub-command, or value target. If the argument
// is nil, it is ignored. If the argument is App, this method panics.
// For other types, an unnamed value target is added. See
// [ProvideValueInitializer].
func Add(target any, actionopt ...Action) Action {
	return actionThunkVar2((*Context).Add, target, actionopt)
}

// AddFlag provides an action which adds a flag to the command or app
func AddFlag(f *Flag, actionopt ...Action) Action {
	return actionThunkVar2((*Context).AddFlag, f, actionopt)
}

// AddCommand provides an action which adds a sub-command to the command or app.  When used in
// the pipeline of a flag after PseudoCommand, it adds a pseudo command to the flag.
func AddCommand(c *Command, actionopt ...Action) Action {
	return actionThunkVar2((*Context).AddCommand, c, actionopt)
}

// AddArg provides an action which adds an arg to the command or app
// Args can also be added to a value which has been provided
// to a value initializer (see [ProvideValueInitializer])
func AddArg(a *Arg, actionopt ...Action) Action {
	return actionThunkVar2((*Context).AddArg, a, actionopt)
}

// Remove provides an action which removes the current flag, arg, or sub-command from
// the command or app that contains it.  See [Context.Remove].
func Remove() Action {
	return ActionFunc((*Context).Remove)
}

// RemoveArg provides an action which removes an arg from the command or app.
// The name specifies the name, index, or arg itself.  The name can be
// the empty string, which means that the arg removes itself.
func RemoveArg(name any) Action {
	return actionThunk1((*Context).RemoveArg, name)
}

// RemoveFlag provides an action which removes a flag from the command or app.
// The name specifies the name, index, or Flag itself.  The name can be
// the empty string, which means that the flag removes itself.
func RemoveFlag(name any) Action {
	return actionThunk1((*Context).RemoveFlag, name)
}

// RemoveCommand provides an action which removes a Command from the command or app.
// The name specifies the name, index, or Command itself.  The name can be
// the empty string, which means that the sub-command removes itself.  When used in
// the pipeline of a flag after PseudoCommand, it removes a pseudo command from the flag.
func RemoveCommand(name any) Action {
	return actionThunk1((*Context).RemoveCommand, name)
}

// RemoveAlias removes the alias from the flag or command.
func RemoveAlias(a string) Action {
	return actionThunk1((*Context).RemoveAlias, a)
}

// AddFlags provides an action which adds the specified flags to the command
func AddFlags(flags ...*Flag) Action {
	return actionThunkVar1((*Context).AddFlags, flags)
}

// AddArgs provides an action which adds the specified args to the command
// Args can also be added to a value which has been provided
// to a value initializer (see [ProvideValueInitializer])
func AddArgs(args ...*Arg) Action {
	return actionThunkVar1((*Context).AddArgs, args)
}

// AddCommands provides an action which adds the specified commands to the command.  When used in
// the pipeline of a flag after PseudoCommand, it adds pseudo commands to the flag.
func AddCommands(commands ...*Command) Action {
	return actionThunkVar1((*Context).AddCommands, commands)
}

// FlagSetup action is used to apply set-up to a flag.  This is typically
// used within the Uses pipeline for actions that provide some default
// setup.  The setup function fn will only be called in the initialization
// timing and only if setup hasn't been blocked by PreventSetup.
func FlagSetup(fn func(*Flag)) Action {
	return optionalSetup(func(c *Context) {
		if f := c.Flag(); f != nil {
			fn(f)
		}
	})
}

// ArgSetup action is used to apply set-up to a Arg.  This is typically
// used within the Uses pipeline for actions that provide some default
// setup.  The setup function fn will only be called in the initialization
// timing and only if setup hasn't been blocked by PreventSetup.
func ArgSetup(fn func(*Arg)) Action {
	return optionalSetup(func(c *Context) {
		if a := c.Arg(); a != nil {
			fn(a)
		}
	})
}

// CommandSetup action is used to apply set-up to a Command.  This is typically
// used within the Uses pipeline for actions that provide some default
// setup.  It applies to the command in scope, so it can also be used within an
// arg or flag to affect the containing command.  The setup function fn will only be
// called in the initialization timing and only if setup hasn't been blocked by PreventSetup.
func CommandSetup(fn func(*Command)) Action {
	return commandSetupCore(false, fn)
}

func commandSetupCore(direct bool, fn func(*Command)) Action {
	return optionalSetup(func(c *Context) {
		if direct {
			if cmd, ok := c.Target().(*Command); ok {
				fn(cmd)
			}
			return
		}
		if cmd := c.Command(); cmd != nil {
			fn(cmd)
		}
	})
}

func optionalSetup(a func(*Context)) ActionFunc {
	return func(c *Context) error {
		if c.SkipImplicitSetup() {
			return nil
		}
		if c.IsInitializing() {
			a(c)
		}
		return nil
	}
}

// ImplicitValue sets the implicit value, which is a value specified for
// the arg or flag when it was not specified from the command line arguments.
// Any errors setting the value are suppressed.  In particular, note that
// the error ErrImplicitValueAlreadySet could be generated from setting value
// but it is also ignored.
func ImplicitValue(fn func(*Context) (string, bool)) Action {
	return Implicitly(ActionFunc(func(c *Context) error {
		if v, ok := fn(c); ok {
			c.SetValue(v)
		}
		return nil
	}))
}

// Implicitly runs an action when there are zero occurrences (when an implicit value is
// set)
func Implicitly(a Action) Action {
	return At(ImplicitValueTiming, actionFunc(func(c context.Context) error {
		if FromContext(c).Occurrences("") == 0 {
			return Do(c, a)
		}
		return nil
	}))
}

// Implies is used to set the implied value of another flag.   For example,
// an app might have two flags, --mode and --encryption-key, and you might allow --encryption-key
// to imply --mode=encrypt which saves power users from having to type both.  Because it is an
// implied value, if the other flag is explicitly specified, the explicit value wins regardless of
// its position in the command line.  If the name is the empty string, returns a no-op.
func Implies(name, value string) Action {
	if name == "" {
		return nil
	}
	if name[0] != '-' {
		name = "--" + name
	}
	return ActionFunc(func(c *Context) error {
		return c.Parent().HookBefore(name, ImplicitValue(func(_ *Context) (string, bool) {
			if c.Occurrences("") == 0 {
				return "", false
			}
			return value, true
		}))
	})
}

// IfMatch provides an action that only runs on a matching context.
// If and only if the filter f matches will the corresponding action
// be run. If f is nil, this is a no-op.
func IfMatch(f ContextFilter, then Action, elseopt ...Action) Action {
	if len(elseopt) > 1 {
		panic("expected 0 or 1 args for elseopt")
	}
	if f == nil {
		return then
	}
	return &ifMatchNode{
		f:         f,
		then:      ActionOf(then),
		otherwise: ActionOf(elseopt),
	}
}

type ifMatchNode struct {
	f         ContextFilter
	then      Action
	otherwise Action
}

func (i *ifMatchNode) Execute(ctx context.Context) error {
	return i.Pipeline().Execute(ctx)
}

func (i *ifMatchNode) Pipeline() Action {
	var value bool
	var endLabel = newLabelCons()
	var otherwiseLabel = newLabelCons()

	// This implements a simple program with middleware which branches
	// to the corresponding label depending upon whether the condition (cached) matches.
	// This is necessary to support pipeline aggregation properly when it contains middleware.
	return Pipeline(
		middlewareFunc(func(c context.Context, next Action) error {
			value = i.f.Matches(c)
			if value {
				return next.Execute(c)
			}
			return otherwiseLabel.Execute(c)
		}),
		i.then,

		middlewareFunc(func(c context.Context, _ Action) error {
			if value {
				return endLabel.Execute(c)
			}
			return nil
		}),
		otherwiseLabel,
		i.otherwise,
		endLabel,
	)
}

func newLabelCons() *cons {
	return &cons{
		current: emptyAction,
		next:    emptyAction,
	}
}

// Assert provides an action that returns an error if the context filter does not
// match the context or otherwise runs the action. If the filter value has a method
// Describe() or String() that returns a string, it is consulted in order to produce the error
// message; otherwise, a generic error is returned.   Compare to IfMatch.
func Assert(filter ContextFilter, a Action) Action {
	return IfMatch(
		filter,
		a,
		actionFunc(func(ctx context.Context) error {
			var desc string
			if d, ok := filter.(interface{ Describe() string }); ok {
				desc = d.Describe()
			} else if d, ok := filter.(fmt.Stringer); ok {
				desc = d.String()
			}
			if desc != "" {
				c := FromContext(ctx)
				return c.internalError(fmt.Errorf("context must be %s", desc))
			}
			return errAssertFailed
		}))
}

// PersistentIn narrows the commands where a persistent flag can be used.  A flag defined
// by a command is inherited by all of its sub-commands, which is inconvenient when the
// flag is meaningful to many but not all of them.  This action, which belongs in the Uses
// pipeline of the flag, names the command contexts where the flag actually applies:
//
//	&cli.Flag{
//	    Name:  "global",
//	    Value: cli.Bool(),
//	    Uses:  cli.PersistentIn(cli.PatternFilter("app sub")),
//	}
//
// The filter is matched against the command that executes rather than the command where
// the flag happened to be written, so app --global sub and app sub --global are treated
// the same.  Within a command that doesn't match, the flag continues to parse, but its
// Action doesn't run and it is left out of the persistent flags shown on the help screen.
// If the flag was used at all, the command fails with a parse error before its own Action
// runs.  Compare the NonPersistent option, which stops inheritance outright.
//
// Pseudo commands are matched by their path, which is the path of the command that defines
// them followed by their name, so app browse names the pseudo command of the flag --browse.
// The synopses on the help screen only list the flag with the operations where it applies.
//
// PersistentIn only applies to flags, and it can only be used during initialization.
// Using it more than once replaces the previous filter.
func PersistentIn(f ContextFilter) Action {
	return ActionFunc(func(c *Context) error {
		if err := c.requireInit(); err != nil {
			return err
		}
		flag, ok := c.Target().(*Flag)
		if !ok {
			return c.internalError(errFlagOnly)
		}
		flag.persistentIn = f
		return nil
	})
}

// Customize matches a flag, arg, or command and runs additional pipeline steps.  Customize
// is usually used to apply further customization after an extension has done setup of
// the defaults.
func Customize(pattern string, a Action) Action {
	return actionThunk2((*Context).Customize, pattern, a)
}

// Transform defines how to interpret raw values passed to a flag or arg.  The action
// is added to the Uses pipeline.  The typical use of transforms is to interpret the
// value passed to an argument as instead a reference to a file which is loaded.
// The function fn can return string, []byte, or io.Reader.  If the Value implements
// method SetData(io.Reader) error, then this is called instead when setting the Value.
// If it doesn't, then bytes or readers are read in and treated as a string and the
// usual Set method is used.  See also: FileReference and AllowFileReference, which provide
// common transforms.
func Transform(fn TransformFunc) Action {
	return actionThunk1((*Context).SetTransform, fn)
}

// TransformFS defines how to interpret raw values passed to a flag or arg and
// using a file system, which is specified to fn, to compute the actual TransformFunc
// to use. Refer to [Transform] for more information on how transforms are used.
func TransformFS(fn func(fs.FS) TransformFunc) Action {
	return ActionFunc(func(c *Context) error {
		return Do(c, Transform(fn(c.actualFS())))
	})
}

// ValueTransformFS sets the transform that applies to the syntax of the value in
// NameValue, NameValues, or Map and with the specified file system.  Refer to
// [ValueTransform] for how it parses.
func ValueTransformFS(fn func(fs.FS) TransformFunc) Action {
	return ActionFunc(func(c *Context) error {
		return Do(c, ValueTransform(fn(c.actualFS())))
	})
}

// ValueTransform sets the transform that applies to the syntax of the value in
// NameValue, NameValues, or Map.  The first occurrence of an unescaped equal sign is treated
// as the delimiter between the name and value (as with any of the types just mentioned).
// The value portion is transformed using the logic of the transform function.
func ValueTransform(valueFn TransformFunc) Action {
	return Transform(func(raw []string) (any, error) {
		name, value, hasValue := splitValuePair(raw[1])
		if hasValue {
			values := append([]string{name, value}, raw[2:]...)
			f, err := valueFn(values)
			if err != nil {
				return nil, err
			}

			txt, err := transformOutputToString(f)
			if err != nil {
				return nil, err
			}
			return name + "=" + txt, nil
		}

		return name, nil
	})
}

func transformOutputToString(v any) (string, error) {
	switch val := v.(type) {
	case string:
		return val, nil
	case io.Reader:
		bb, err := io.ReadAll(val)
		if err != nil {
			return "", err
		}
		return string(bb), nil
	case []byte:
		return string(val), nil
	}
	panic(fmt.Sprintf("unexpected transform output %T", v))
}

// TransformOptionalFileReference obtains the transform for the given
// file system to treat the input as a file.  When the
// prefix @ is specified, the file is loaded and its contents
// are returned by the transform.  For other cases where the
// prefix is not present, it is interpretted as a literal value.
// When f is nil, the file system is determined from the Context.
func TransformOptionalFileReference(fsys ...fs.FS) TransformFunc {
	return func(raw []string) (any, error) {
		f := actualFS(fsys...)
		readers := make([]io.Reader, len(raw)-1)
		for i, s := range raw[1:] {
			if strings.HasPrefix(s, "@") {
				f, err := f.Open(s[1:])
				if err != nil {
					return nil, err
				}
				readers[i] = f
			} else {
				readers[i] = strings.NewReader(s)
			}
		}
		return io.MultiReader(readers...), nil
	}
}

// TransformFileReference obtains the transform for the given file system.
func TransformFileReference(fsys ...fs.FS) TransformFunc {
	return func(raw []string) (any, error) {
		f := actualFS(fsys...)
		readers := make([]io.Reader, len(raw)-1)
		for i, s := range raw[1:] {
			f, err := f.Open(s)
			if err != nil {
				return nil, err
			}
			readers[i] = f
		}
		return io.MultiReader(readers...), nil
	}
}

// FromEnv loads the flag or arg value from the given environment variable(s).
// Alternatively, you can set the EnvVars field on Flag or Arg to achieve the same
// behavior.
//
// The special pattern "{}" can be used to represent the long name of the
// flag transformed into uppercase, replacing internal dashes with underscores, and
// introducing an additional underscore to separate it from other text
// (hence, "APP{}" is an acceptable value to get env var APP_FLAG_NAME for the
// --flag-name flag.)
func FromEnv(vars ...string) Action {
	return Implicitly(ActionFunc(func(c *Context) error {
		if c.ImplicitlySet() {
			return nil
		}

		// Name should be long name transformed into SCREAMING_SNAKE_CASE.
		name := flagScreamingSnakeCase(c.option())
		for _, v := range vars {
			envVar := expandEnvVarName(v, name)

			// Env vars have to be present and set explicitly to non-empty string.
			// This addresses the case where Boolean flags are typically interpreted
			// as true even when empty (i.e. --bool is the same as -bool=true and perhaps
			// surprisingly --bool= ).  But ENV_VAR= is not treated as true if present.
			if val := os.Getenv(envVar); val != "" {
				c.SetValue(val)
				return nil
			}
		}
		return nil
	}))
}

func flagScreamingSnakeCase(o option) string {
	name := o.name()
	if f, ok := o.(*Flag); ok {
		name = f.LongName()
	}
	name = strings.Trim(name, "-")
	name = strings.ReplaceAll(name, "-", "_")
	return strings.ToUpper(name)
}

// FromFilePath loads the value from the given file path.
// If the file does not exist or fails to load, the error is
// silently ignored.
// Alternatively, you can set the Flag or Arg field FilePath.
func FromFilePath(f fs.FS, filePath string) Action {
	return Implicitly(ActionFunc(func(c *Context) error {
		if f == nil {
			f = c.actualFS()
		}
		if c.ImplicitlySet() {
			return nil
		}
		if len(filePath) > 0 {
			data, err := fs.ReadFile(f, filePath)
			if err == nil {
				c.SetValue(string(data))
				return nil
			}
		}
		return nil
	}))
}

func expandEnvVarName(content, name string) string {
	var buf bytes.Buffer
	var prev int

	for _, idx := range patFlagName.FindAllStringIndex(content, -1) {
		buf.WriteString(content[prev:idx[0]])
		if idx[0] > 0 {
			buf.WriteString("_")
		}
		buf.WriteString(name)
		if idx[1] < len(content) {
			buf.WriteString("_")
		}
		prev = idx[1]
	}
	buf.WriteString(content[prev:])
	return buf.String()
}

// Error provides an action that returns an error.
func Error(a string) Action {
	return ActionOf(func() error {
		return errors.New(a)
	})
}

// Errorf provides an action that formats an error like fmt.Errorf and returns it.
func Errorf(format string, a ...any) Action {
	return ActionOf(func() error {
		return fmt.Errorf(format, a...)
	})
}

// Print provides an action that formats using the default formats for its operands and writes to
// standard output using the behavior of fmt.Print.
func Print(a ...any) Action {
	return unwrapPrintFunc((*Context).Print, a)
}

// Println provides an action that formats using the default formats for its operands and writes to
// standard output using the behavior of fmt.Println
func Println(a ...any) Action {
	return unwrapPrintFunc((*Context).Println, a)
}

// Printf provides an action that formats according to a format specifier and writes to standard
// output using the behavior of fmt.Printf
func Printf(format string, a ...any) Action {
	return unwrapPrintFunc2((*Context).Printf, format, a)
}

// Fprint provides an action that formats using the default formats for its operands and writes to
// a file using the behavior of fmt.Fprint.
func Fprint(w io.Writer, a ...any) Action {
	return unwrapPrintFunc2((*Context).Fprint, w, a)
}

// Fprintln provides an action that formats using the default formats for its operands and writes to
// a file using the behavior of fmt.Fprintln
func Fprintln(w io.Writer, a ...any) Action {
	return unwrapPrintFunc2((*Context).Fprintln, w, a)
}

// Fprintf provides an action that formats according to a format specifier and writes to a file
// using the behavior of fmt.Fprintf
func Fprintf(w io.Writer, format string, a ...any) Action {
	return unwrapPrintFunc3((*Context).Fprintf, w, format, a)
}

func unwrapPrintFunc(f func(*Context, ...any) (int, error), a []any) ActionFunc {
	return func(c *Context) error {
		_, err := f(c, a...)
		return err
	}
}

func unwrapPrintFunc2[T any](f func(*Context, T, ...any) (int, error), t T, a []any) ActionFunc {
	return func(c *Context) error {
		_, err := f(c, t, a...)
		return err
	}
}

func unwrapPrintFunc3[T, U any](f func(*Context, T, U, ...any) (int, error), t T, u U, a []any) ActionFunc {
	return func(c *Context) error {
		_, err := f(c, t, u, a...)
		return err
	}
}

// actual coalesces synthetic timing into the actual timing category
func (t Timing) actual() Timing {
	if t > syntheticTiming {
		return BeforeTiming
	}
	return t
}

func (t Timing) Matches(ctx context.Context) bool {
	c := FromContext(ctx)
	switch t {
	case InitialTiming:
		return c.IsInitializing()
	case AfterTiming:
		return c.IsAfter()
	case ActionTiming:
		return c.IsAction()
	case BeforeTiming:
	}
	return c.IsBefore()
}

// String produces a textual representation of the timing
func (t Timing) String() string {
	return timingLabels[t][1]
}

// MarshalText provides the textual representation
func (t Timing) MarshalText() ([]byte, error) {
	return []byte(t.String()), nil
}

// UnmarshalText converts the textual representation
func (t *Timing) UnmarshalText(b []byte) error {
	token := strings.TrimSpace(string(b))
	for k, y := range timingLabels {
		if token == y[1] {
			*t = k
			return nil
		}
	}
	return nil
}

// Describe produces a representation of the timing suitable for use in messages
func (t Timing) Describe() string {
	return timingLabels[t][0]
}

// Execute implements the Action interface
func (p Prototype) Execute(ctx context.Context) error {
	return p.Pipeline().Execute(ctx)
}

// Pipeline converts the prototype to a pipeline
func (p Prototype) Pipeline() Action {
	return Pipeline(
		p.copyToFlag,
		p.copyToArg,
		p.copyToValue,
		commandSetupCore(true, p.copyToCommand),
		p.addChildren,

		// Only apply pipelines if initializing
		IfMatch(InitialTiming, Setup{
			Uses:   p.Uses,
			Action: p.Action,
			After:  p.After,
			Before: p.Before,
		}),
	)
}

func (p Prototype) addChildren(c *Context) error {
	for k, v := range p.Add {
		err := c.Add(k, v)
		if err != nil {
			return err
		}
	}
	return nil
}

func copyCommonToTarget(o target, p *Prototype) error {
	if o.category() == "" {
		o.setCategory(p.Category)
	}
	if o.helpText() == "" {
		o.setHelpText(p.HelpText)
	}
	if o.manualText() == "" {
		o.setManualText(p.ManualText)
	}
	if o.usageText() == "" {
		o.setUsageText(p.UsageText)
	}
	if o.description() == "" || o.description() == nil {
		o.setDescription(p.Description)
	}
	if o.defaultText() == "" {
		o.setDefaultText(p.DefaultText)
	}
	return nil
}

func (p *Prototype) copyToCommand(o *Command) {
	if o.Name == "" {
		o.Name = p.Name
	}
	copyCommonToTarget(o, p)

	o.Options |= p.Options
	if o.Data == nil {
		o.Data = map[string]any{}
	}
	maps.Copy(o.Data, p.Data)
	if o.Completion == nil {
		o.Completion = p.Completion
	}
	o.Aliases = append(o.Aliases, p.Aliases...)
}

func (p *Prototype) copyToArg(c *Context) {
	o, ok := c.Target().(*Arg)
	if !ok {
		return
	}
	copyCommonToTarget(o, p)

	if o.Name == "" {
		o.Name = p.Name
	}
	if o.FilePath == "" {
		o.FilePath = p.FilePath
	}
	if o.NArg == nil {
		o.NArg = p.NArg
	}
	if p.Value != nil && (o.internalFlags().destinationImplicitlyCreated() || o.Value == nil) {
		o.Value = p.Value
		o.setInternalFlags(internalFlagDestinationImplicitlyCreated, false)
	}
	if o.Completion == nil {
		o.Completion = p.Completion
	}

	o.EnvVars = append(o.EnvVars, p.EnvVars...)
	o.Options |= p.Options
	if o.Data == nil {
		o.Data = map[string]any{}
	}
	maps.Copy(o.Data, p.Data)
}

func (p *Prototype) copyToFlag(c *Context) {
	o, ok := c.Target().(*Flag)
	if !ok {
		return
	}
	copyCommonToTarget(o, p)

	if o.Name == "" {
		o.Name = p.Name
	}
	if o.FilePath == "" {
		o.FilePath = p.FilePath
	}
	if p.Value != nil && (o.internalFlags().destinationImplicitlyCreated() || o.Value == nil) {
		o.Value = p.Value
		o.setInternalFlags(internalFlagDestinationImplicitlyCreated, false)
	}
	if o.Completion == nil {
		o.Completion = p.Completion
	}

	o.Aliases = append(o.Aliases, p.Aliases...)
	o.EnvVars = append(o.EnvVars, p.EnvVars...)
	o.Options |= p.Options
	if o.Data == nil {
		o.Data = map[string]any{}
	}
	maps.Copy(o.Data, p.Data)
}

func (p *Prototype) copyToValue(c *Context) error {
	o, ok := c.target().(*valueTarget)
	if !ok {
		return nil
	}

	// Can't actually query valueTarget's underlying values (they are always
	// empty), so only apply non-empty values FROM the prototype
	if p.Name != "" && !o.isNameSet() {
		o.setName(p.Name)
	}
	if p.Category != "" && o.category() == "" {
		o.setCategory(p.Category)
	}
	if p.HelpText != "" && o.helpText() == "" {
		o.setHelpText(p.HelpText)
	}
	if p.ManualText != "" && o.manualText() == "" {
		o.setManualText(p.ManualText)
	}
	if p.UsageText != "" && o.usageText() == "" {
		o.setUsageText(p.UsageText)
	}
	if p.Description != nil && o.description() == "" {
		o.setDescription(p.Description)
	}
	if p.DefaultText != "" && o.defaultText() == "" {
		o.setDefaultText(p.DefaultText)
	}
	for k, v := range p.Data {
		o.SetData(k, v)
	}
	o.setAliases(p.Aliases)
	p.Options.Execute(c)
	return nil
}

// Execute the action by calling the function
func (af ActionFunc) Execute(ctx context.Context) error {
	if af == nil {
		return nil
	}
	return af(FromContext(ctx))
}

func (af actionFunc) Execute(ctx context.Context) error {
	if af == nil {
		return nil
	}
	return af(ctx)
}

func (p *actionPipelines) add(t Timing, h Action) {
	switch t {
	case InitialTiming:
		p.Initializers = Pipeline(p.Initializers, h)

	case BeforeTiming, ValidatorTiming, ImplicitValueTiming, justBeforeTiming:
		actualIndex := actualBeforeIndex[t]
		p.Before[actualIndex] = Pipeline(p.Before[actualIndex], h)

	case ActionTiming:
		p.Action = Pipeline(p.Action, h)

	case AfterTiming:
		p.After = Pipeline(p.After, h)
	default:
		panic("unreachable!")
	}
}

func (p *actionPipelines) pipeline(t Timing) Action {
	switch t {
	case AfterTiming:
		return p.After
	case BeforeTiming:
		return p.Before
	case InitialTiming:
		return p.Initializers
	case ActionTiming:
		return p.Action
	default:
		panic("unreachable!")
	}
}

func (w withTimingWrapper) Execute(ctx context.Context) error {
	c := FromContext(ctx)

	// For the purposes of determining whether we can run this action,
	// remove synthetic timing
	desired := w.t
	actual := desired.actual()
	switch {
	case c.Timing() < actual:
		c.target().appendAction(desired, w.Action)
		return nil
	case c.Timing() == actual:
		return execute(c, w.Action)
	default: // c.Timing() > actual:
		return c.internalError(ErrTimingTooLate)
	}
}

func (w withTimingWrapper) timing() Timing {
	return w.t
}

func (w withTimingWrapper) action() Action {
	return w.Action
}

func (w withTimingMWWrapper) Execute(ctx context.Context) error {
	return w.ExecuteWithNext(ctx, nil)
}

func (w withTimingMWWrapper) action() Action {
	return w.Middleware
}

func (w withTimingMWWrapper) ExecuteWithNext(ctx context.Context, next Action) error {
	c := FromContext(ctx)

	// For the purposes of determining whether we can run this action,
	// remove synthetic timing
	desired := w.t
	actual := desired.actual()
	switch {
	case c.Timing() < actual:
		c.target().appendAction(desired, w.Middleware)
		return nil
	case c.Timing() == actual:
		return w.Middleware.ExecuteWithNext(ctx, next)
	default: // c.Timing() > actual:
		return c.internalError(ErrTimingTooLate)
	}
}

func (w withTimingMWWrapper) timing() Timing {
	return w.t
}

func (b beforePipeline) Execute(c context.Context) error {
	return pipelineActions(slices.Concat(b[:])).Execute(c)
}

func (i *hooksSupport) hook(at Timing, a Action) error {
	i.hooks.add(at, a)
	return nil
}

func (i *hooksSupport) executeBeforeHooks(target context.Context) error {
	return Do(target, i.hooks.Before)
}

func (i *hooksSupport) executeAfterHooks(target context.Context) error {
	return Do(target, i.hooks.After)
}

func (i *hooksSupport) executeInitializeHooks(target context.Context) error {
	return Do(target, i.hooks.Initializers)
}

func (i *hooksSupport) valueTargets() []*valueTarget {
	return i.values
}

func (i *hooksSupport) addValueTarget(v *valueTarget) {
	i.values = append(i.values, v)
}

func (s *targetSupport) uses() *actionPipelines {
	return &s.p
}

func (s *targetSupport) appendAction(t Timing, ah Action) {
	s.p.add(t, ah)
}

func (s *targetSupport) deferAction(a Action) {
	s.deferred = append(s.deferred, a)
}

func (s *targetSupport) takeDeferred() []Action {
	res := s.deferred
	s.deferred = nil
	return res
}

func (s *targetSupport) setInternalFlags(f internalFlags, v bool) {
	if v {
		s.flags |= f
	} else {
		s.flags &= ^f
	}
}

func (s *targetSupport) internalFlags() internalFlags {
	return s.flags
}

func (s *targetSupport) privateData(public *map[string]any) support.PD {
	return support.PrivateData(public, &s.private)
}

func (m middlewareFunc) Execute(c context.Context) error {
	return m.ExecuteWithNext(c, nil)
}

func (m middlewareFunc) ExecuteWithNext(ctx context.Context, a Action) error {
	return m(ctx, a)
}

// Execute provides the implementation of the Action interface
func (m MiddlewareFunc) Execute(c context.Context) error {
	return m.ExecuteWithNext(c, nil)
}

// ExecuteWithNext provides the implementation of the middleware interface
func (m MiddlewareFunc) ExecuteWithNext(ctx context.Context, a Action) error {
	c := FromContext(ctx)
	return m(c, a)
}

// Execute provides the Action implementation for ValidatorFunc, which is the behavior
// of registering and composing validators and enforcing the timing, which must be in
// the Uses pipeline.
func (v ValidatorFunc) Execute(ctx context.Context) error {
	c := FromContext(ctx)
	if err := c.requireInit(); err != nil {
		return err
	}
	if v == nil {
		return c.SetData(validatorDataKey, nil)
	}
	return c.SetData(validatorDataKey, ComposeValidatorFunc(c.Validator(), v))
}

// Execute provides the implementation of the Action interface
func (t TransformFunc) Execute(ctx context.Context) error {
	return Do(ctx, Transform(t))
}

func (w legacyActionWrapper) Execute(ctx context.Context) error {
	return w.a.Execute(FromContext(ctx))
}

func actions(actions ...Action) Action {
	return pipelineActions(actions)
}

func emptyActionImpl(*Context) error {
	return nil
}

// actionThunk1 is a higher order function that takes an argument
// and creates an Action by currying on the specified argument
func actionThunk1[T any](fn func(*Context, T) error, arg T) ActionFunc {
	return func(c *Context) error {
		return fn(c, arg)
	}
}

func actionThunkVar1[T any](fn func(*Context, ...T) error, t []T) Action {
	return ActionFunc(func(c *Context) error {
		return fn(c, t...)
	})
}

func actionThunkVar2[T, U any](fn func(*Context, T, ...U) error, t T, u []U) Action {
	return ActionFunc(func(c *Context) error {
		return fn(c, t, u...)
	})
}

func actionThunk2[T, U any](fn func(*Context, T, U) error, arg1 T, arg2 U) Action {
	return ActionFunc(func(c *Context) error {
		return fn(c, arg1, arg2)
	})
}

func actionThunkVar3[T, U, V any](fn func(*Context, T, U, ...V) error, arg1 T, arg2 U, arg3 ...V) Action {
	return ActionFunc(func(c *Context) error {
		return fn(c, arg1, arg2, arg3...)
	})
}

func execute(c context.Context, af Action) error {
	if af == nil {
		return nil
	}
	return af.Execute(c)
}

func doThenExit(a Action) Action {
	a = ActionOf(a) // prevent nil
	return actionFunc(func(c context.Context) error {
		err := a.Execute(c)
		if err != nil {
			return err
		}
		return Exit(0)
	})
}

func bind[V any](fn func(V) error) Action {
	proto := &Prototype{Value: support.BindSupportedValue(new(V))}
	return Pipeline(proto, At(ActionTiming, ActionFunc(func(c *Context) error {
		return fn(c.Value("").(V))
	})))
}

var (
	_ Action       = withTimingWrapper{}
	_ Middleware   = withTimingMWWrapper{}
	_ actionTiming = withTimingWrapper{}
	_ actionTiming = withTimingMWWrapper{}
	_ Action       = Setup{}
	_ Action       = Prototype{}
	_ Action       = beforePipeline{}
	_ Action       = ValidatorFunc(nil)
	_ hookable     = (*hooksSupport)(nil)
)
