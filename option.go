// Copyright 2025, 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli

import (
	"context"
	"encoding"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// Option provides a built-in convenience configuration for flags, args, and commands.
type Option uint64

// Feature provides the intrinsic integral types which can be used in FeatureMap.
// This is a type constraint not an interface
type Feature interface {
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr | ~int | ~int8 | ~int16 | ~int32 | ~int64
}

// FeatureMap provides a map from a feature identifier to an action.  A common idiom within
// joe-cli is to define a bitmask representing features that apply in an extension
type FeatureMap[T Feature] map[T]Action

type internalFlags uint64

const (
	// Hidden causes the option to be Hidden
	Hidden = Option(1 << iota)

	// Required marks a flag as required.  When set, an error is generated if the flag is  not
	// specified
	Required

	// Exits marks a flag that causes the app to exit.  This value is added to the options of flags
	// like --help and --version to indicate that they cause the app to exit when used.  It implicitly
	// causes the action of the flag to return SuccessStatus if they return no other error.  When this
	// option is set, it also causes the flag to be set apart visually on the help screen.
	Exits

	// MustExist indicates that when a File or Path value is used, it must represent a file
	// or path that exists.
	MustExist

	// SkipFlagParsing when applied to a Command causes everything submitted to the command
	// to be treated as if they are arguments.  Generally with this option, you must either define
	// an Arg that is a list that takes all the values or you must parse manually from the context
	// args
	SkipFlagParsing

	// DisallowFlagsAfterArgs option when used on a Command prevents flags from being specified after args.
	// To ease ergonomics, flags can be specified after arguments by default; however, to stop this, this
	// option can be set, which causes the first occurrence of an argument to indicate that the rest of the
	// command line consists only of arguments.  This option is implicitly set if any expressions or
	// sub-commands are defined.
	DisallowFlagsAfterArgs

	// WorkingDirectory labels a flag or argument as specifying the process working directory.
	// When used, the working directory will be changed to this path.
	WorkingDirectory

	// Optional makes the flag's value optional.  When this is set, the value of a flag is optional,
	// and the following values are set when the flag is present but its value is omitted:
	//
	//   integers (int, int32, int64, etc.)     1
	//   floats (float32, float64, etc.)        1.0
	//   time.Duration                          1 second
	//   bool                                   true
	//   string                                 empty
	//   []string                               empty
	//   []byte                                 empty
	//   resettable Value                       reset
	//   other Value                            *
	//
	//   * For Value implementations, using this option generates an internal error
	//     during initialization.
	//
	// By default, meaningful non-zero values are used; however, for strings, bytes, and
	// other Values where there is no logical non-zero value that could be a meaningful default,
	// the value is reset. To use a different value, use the [OptionalValue] action in the Uses pipeline.
	//
	// The synopsis of the flag encloses its value in brackets to convey that the value
	// can be omitted (e.g. --level[=NUMBER]).
	//
	// For short options, no space can be between the flag and value (e.g. you need -sString to
	// specify a String to the -s option).
	// This option is available to but not useful for bool because this is the default behavior
	// for bool.  If you need more customization, then you can use OptionalValue middleware.
	//
	Optional

	// No introduces a mirror flag which resets a flag to the zero value of its type.
	// When set as the option on a flag, this causes a mirror flag to be created with the
	// prefix no-.  For example, for the flag --color, --no-color gets generated.  In addition,
	// the mirror flag is hidden and the help screen provides a concise summary.  The mirror
	// flag inherits the Before, After, and Action middleware pipelines; however, the Value
	// for the flag in the context always matches the original flag.
	//
	// The typical use case is a Boolean flag, where the mirror flag provides the false
	// value; however, any flag whose value can be reset is supported.  For example, for a
	// list flag --planet, the generated --no-planet empties the list.  Resetting uses the
	// Reset() convention (see the overview for Value), and it panics if a custom Value
	// does not implement the convention.
	No

	// NonPersistent marks a flag as being non-persistent.  By default, any flag defined by an ancestor
	// command can be set by a sub-command.  However, when present, the NonPersistent option causes this to
	// be treated as a usage error.  A non-persistent flag is also left out of the persistent flags of
	// the sub-command (see Context.PersistentFlags) and is not triggered again within it.
	// Pseudo commands are treated the same way, so a non-persistent flag only applies when
	// the command runs without naming an operation (see PseudoCommand).
	NonPersistent

	// DisableSplitting disable splitting on commas.  This affects List arguments and flags.
	// By default, commas are used as delimiters to split list values.
	// For example --planet Mars,Jupiter is equivalent to --planet Mars --planet Jupiter by default;
	// however, by enabling this option, such splitting is disabled.  For custom implementations of
	// flag Value, you can implement this method DisableSplitting() to hook into this option.
	DisableSplitting

	// Merge when set, indicates that rather than overwrite values set in list, there should
	// be strategic merging.  This pertains to strings, list, fileset, and map flags.  By default,
	// the value that is used to initialize any of these flags is treated as a default which
	// is overwritten if the user specifies an environment variable or any value.  To stop this,
	// the Merge option can be used
	Merge

	// RightToLeft causes arguments to bind right-to-left instead of left-to-right.
	// This option applies to commands and expressions, and it affects how optional args are
	// interpreted when there are fewer values than are optional.  By default, with left-to-right binding,
	// in this situation, the leftmost optional args are filled first, leaving any subsequent args empty.
	// However, with right-to-left binding, we fill as many rightmost args as there are available
	// values.  For example, if arg a and b are optional (as in, Arg.NArg set to 0) and a subsequent
	// arg r exists, then if there is one value passed to the command, only r will be set.  If there
	// are two values, both b and r will be set.
	// Note that despite its name, args still bind in order.
	//
	RightToLeft

	// PreventSetup is used to opt-out of any setup actions.  Typically,
	// reusable actions provide implicit setup such as choosing a good default
	// name or environment variables.  To stop this, add PreventSetup to
	// the pipeline which will taint the implicit setup actions causing them
	// to be skipped.  However, note that preventing setup could cause the
	// flag, arg, or command not to work properly if any required
	// configurations go missing. PreventSetup only applies in the Uses
	// pipeline and to actions in the Uses pipeline.  The action is recursive to
	// the scope of the app, flag, arg, or command.
	PreventSetup

	// EachOccurrence causes the Action for a flag or arg to be called once for each occurrence
	// rather than just once for the winning value.  This makes sense for flags or args
	// where each occurrence is treated as distinct whereas by default, clients are usually
	// only concerned with the last occurrence or the aggregated value.  For example, for the
	// command "app -a first -a last", the value for -a is "last" (or "first last" if -a is set to Merge);
	// however, if EachOccurrence were specified, then the
	// Action associated with -a will be called twice with the context value set equal to the corresponding
	// occurrence.  Note that only the default lookup will contain the occurrence; other lookups will
	// use the winning value.  (i.e. for the example, String("") will vary as "first" and "last" in the
	// two corresponding Action calls; however String("a") will always be "last").  This also applies to
	// Raw("").
	//
	// EachOccurrence can be used with built-in flag value types or any value which defines a method
	// named Copy with zero arguments, which is called after each occurrence
	EachOccurrence

	// FileReference indicates that the flag or argument is a reference to a file which is loaded
	// and whose contents provide the actual value of the flag.
	FileReference

	// AllowFileReference allows a flag or argument to use the special syntax @file to mean that
	// the value is obtained by loading the contents of a file rather than directly.  When the
	// plain syntax without @ is used, the value is taken as the literal contents of an unnamed
	// file.
	AllowFileReference

	// SortedFlags causes flags to be sorted on the help screen generated for the command or app.
	SortedFlags

	// SortedCommands causes sub-commands to be sorted on the help screen generated for the command or app.
	SortedCommands

	// SortedExprs causes the expression listing to be sorted on the help screen generated for
	// the command or app.
	SortedExprs

	// ImpliedAction causes the Action for a flag or arg to be run if it was implicitly
	// set.  By default, the Action for a flag or arg is only executed when it is
	// set explicitly.  When this option is used, if the flag or arg has an implied value
	// set via an environment variable, loaded file, Implies, or any mechanism that modifies
	// it with ImplicitValueTiming, the action will also be run.  Note that setting the value in
	// the initializer or an ordinary Before pipeline won't trigger the action.
	// The option can be set on the command to apply this behavior to all flags and args.
	ImpliedAction

	// Visible sets a flag or command as being visible in usage
	Visible

	// DisableAutoVisibility disables the default behavior of treating flags
	// and commands whose names start with underscores as hidden.  This is typically
	// used on commands to prevent the behavior for sub-commands and flags.
	DisableAutoVisibility

	// Trigger marks a flag or arg action to be triggered. Generally,
	// a flag or arg Action is only triggered if it is set or if it or its
	// parent command is marked with ImpliedAction. To mark the Action to be triggered for some
	// other reason, you can use this action.
	Trigger

	// ParseUnknownFlagsAsArgs causes the parser for the command to treat a missing
	// flag as the value for an argument rather than generate an immediate error.
	// This may allow clients to have special handling within arguments to treat
	// flag-like syntax specially.
	ParseUnknownFlagsAsArgs

	// Numeric is set on the flag handles numeric syntax.
	// Some commands use flags like -0, -1, -2, etc. When set, this option indicates
	// which flag receives such values.  If any other flag has a name or alias
	// which is numeric, it will have precedence over the flag selected
	// with this option.
	Numeric

	// DisableSynopsisCategories when applied to a Command causes the flags which belong
	// to a synopsis category to be displayed individually within the synopsis of the
	// command rather than being condensed into the identifier of their category.
	// See also SynopsisCategory.
	DisableSynopsisCategories

	// DisableSuggestions opts out of displaying command suggestions when a
	// sub-command cannot be found.  By default, the root command uses
	// SuggestCommand to display similarly named sub-commands when one is not
	// found; this option prevents that behavior.
	DisableSuggestions

	// OrderFirst causes a flag to run before the other flags of its command.
	// This affects the order in which the flag's Before, Action, and After pipelines
	// (and the hooks registered on it) are executed; it has no effect on the
	// Uses pipeline, on the order in which flags are displayed, or on the relative
	// order of flags, persistent flags, and args as a whole.  Any ordering implied by
	// DependsOn is more specific and supersedes this option.
	// See also DependsOn and OrderLast.
	OrderFirst

	// OrderLast causes a flag to run after the other flags of its command.
	// It is the counterpart of OrderFirst.  If a flag sets both OrderFirst and
	// OrderLast, OrderFirst wins.
	OrderLast

	// ExpandSubcommandSynopses when applied to a Command causes the usage on its help screen
	// to list the synopsis of each visible sub-command, one per line, rather than the
	// generic <command> [<args>].  This is most useful for commands whose sub-commands have
	// distinct, non-overlapping forms.  The synopses are also available from
	// Command.Synopses.
	ExpandSubcommandSynopses

	maxNonReservedOption = ExpandSubcommandSynopses

	// None represents no options
	None Option = 0

	// Sorted causes flags and sub-commands to be sorted on the help screen generated for the command or app.
	Sorted = SortedExprs | SortedFlags | SortedCommands
)

// Reserved options. These values
// can be used within extensions to denote additional options that are
// applied within the scope of the extension. The extension or client must remove each
// reserved option within its handler if it has significance. In the main package, this
// option cannot be present on any target.
const (
	_ = Option(maxNonReservedOption << iota)

	ReservedOption1
	ReservedOption2
	ReservedOption3
	ReservedOption4
	ReservedOption5
	ReservedOption6
	ReservedOption7
	ReservedOption8

	maxOption

	reservedOptionMask = ReservedOption1 | ReservedOption2 | ReservedOption3 | ReservedOption4 |
		ReservedOption5 | ReservedOption6 | ReservedOption7 | ReservedOption8
)

const (
	internalFlagHidden = internalFlags(1 << iota)
	internalFlagRequired
	internalFlagExits
	internalFlagSkipFlagParsing
	internalFlagDisallowFlagsAfterArgs
	internalFlagNonPersistent
	internalFlagDisableSplitting
	internalFlagMerge
	internalFlagMergeExplicitlyRequested // only set when the user sets Options: cli.Merge explicitly
	internalFlagRightToLeft
	internalFlagFlagOnly   // true for Flag without an argument
	internalFlagOptional   // true if value is optional
	internalFlagPersistent // true when the option is a clone of a persistent parent flag
	internalFlagDestinationImplicitlyCreated
	internalFlagImpliedAction
	internalFlagSeenImplied
	internalFlagDidSubcommandExecute
	internalFlagInitialized
	internalFlagSearchingAlternateCommand
	internalFlagRobustParseModeEnabled
	internalFlagImplicitTimingActive
	internalFlagTaintSetup
	internalFlagDisableAutoVisibility
	internalFlagVisibleExplicitlyRequested
	internalFlagTriggerRequested
	internalFlagParseUnknownFlagsAsArgs
	internalFlagEachOccurrence
	internalFlagNumeric
	internalFlagDisableSynopsisCategories
	internalFlagDisableSuggestions
	internalFlagOrderFirst
	internalFlagOrderLast
	internalFlagExpandSubcommandSynopses
)

var (
	builtinOptions = FeatureMap[Option]{
		Hidden:                  setInternalFlag(internalFlagHidden),
		Visible:                 ActionFunc(visibleOption),
		DisableAutoVisibility:   setInternalFlag(internalFlagDisableAutoVisibility),
		Required:                setInternalFlag(internalFlagRequired),
		Exits:                   ActionFunc(wrapWithExit),
		MustExist:               Before(ActionFunc(mustExistOption)),
		SkipFlagParsing:         setInternalFlag(internalFlagSkipFlagParsing),
		WorkingDirectory:        Pipeline(DirectoryCompletion, workingDirectoryOption()),
		Optional:                ActionFunc(optionalOption),
		DisallowFlagsAfterArgs:  setInternalFlag(internalFlagDisallowFlagsAfterArgs),
		No:                      ActionFunc(noOption),
		NonPersistent:           setInternalFlag(internalFlagNonPersistent),
		DisableSplitting:        setInternalFlag(internalFlagDisableSplitting),
		Merge:                   setInternalFlag(internalFlagMerge | internalFlagMergeExplicitlyRequested),
		RightToLeft:             setInternalFlag(internalFlagRightToLeft),
		PreventSetup:            Initializer(setInternalFlag(internalFlagTaintSetup)),
		EachOccurrence:          setInternalFlag(internalFlagEachOccurrence),
		AllowFileReference:      allowFileReferenceOpt(),
		FileReference:           fileReferenceOpt(),
		SortedFlags:             Before(ActionFunc(sortedFlagsOpt)),
		SortedCommands:          Before(ActionFunc(sortedCommandsOpt)),
		SortedExprs:             Before(ActionFunc(sortedExprsOpt)),
		ImpliedAction:           setInternalFlag(internalFlagImpliedAction),
		Trigger:                 setInternalFlag(internalFlagTriggerRequested),
		ParseUnknownFlagsAsArgs: setInternalFlag(internalFlagParseUnknownFlagsAsArgs),
		Numeric:                 ActionFunc(numericOption),
		DisableSuggestions:      setInternalFlag(internalFlagDisableSuggestions),
		OrderFirst:              setInternalFlag(internalFlagOrderFirst),
		OrderLast:               setInternalFlag(internalFlagOrderLast),
		ReservedOption1:         ActionFunc(nil), // Reserved options are enforced in the default pipelines
		ReservedOption2:         ActionFunc(nil),
		ReservedOption3:         ActionFunc(nil),
		ReservedOption4:         ActionFunc(nil),
		ReservedOption5:         ActionFunc(nil),
		ReservedOption6:         ActionFunc(nil),
		ReservedOption7:         ActionFunc(nil),
		ReservedOption8:         ActionFunc(nil),

		DisableSynopsisCategories: setInternalFlag(internalFlagDisableSynopsisCategories),
		ExpandSubcommandSynopses:  setInternalFlag(internalFlagExpandSubcommandSynopses),
	}

	builtinOptionLabels = map[Option]string{
		Hidden:                  "HIDDEN",
		Required:                "REQUIRED",
		Exits:                   "EXITS",
		MustExist:               "MUST_EXIST",
		SkipFlagParsing:         "SKIP_FLAG_PARSING",
		WorkingDirectory:        "WORKING_DIRECTORY",
		Optional:                "OPTIONAL",
		DisallowFlagsAfterArgs:  "DISALLOW_FLAGS_AFTER_ARGS",
		No:                      "NO",
		NonPersistent:           "NON_PERSISTENT",
		DisableSplitting:        "DISABLE_SPLITTING",
		Merge:                   "MERGE",
		RightToLeft:             "RIGHT_TO_LEFT",
		PreventSetup:            "PREVENT_SETUP",
		EachOccurrence:          "EACH_OCCURRENCE",
		AllowFileReference:      "ALLOW_FILE_REFERENCE",
		FileReference:           "FILE_REFERENCE",
		SortedFlags:             "SORTED_FLAGS",
		SortedCommands:          "SORTED_COMMANDS",
		SortedExprs:             "SORTED_EXPRS",
		ImpliedAction:           "IMPLIED_ACTION",
		Visible:                 "VISIBLE",
		DisableAutoVisibility:   "DISABLE_AUTO_VISIBILITY",
		Trigger:                 "TRIGGER",
		ParseUnknownFlagsAsArgs: "PARSE_UNKNOWN_FLAGS_AS_ARGS",
		Numeric:                 "NUMERIC",
		DisableSuggestions:      "DISABLE_SUGGESTIONS",
		OrderFirst:              "ORDER_FIRST",
		OrderLast:               "ORDER_LAST",
		ReservedOption1:         "RESERVED_OPTION_1",
		ReservedOption2:         "RESERVED_OPTION_2",
		ReservedOption3:         "RESERVED_OPTION_3",
		ReservedOption4:         "RESERVED_OPTION_4",
		ReservedOption5:         "RESERVED_OPTION_5",
		ReservedOption6:         "RESERVED_OPTION_6",
		ReservedOption7:         "RESERVED_OPTION_7",
		ReservedOption8:         "RESERVED_OPTION_8",

		DisableSynopsisCategories: "DISABLE_SYNOPSIS_CATEGORIES",
		ExpandSubcommandSynopses:  "EXPAND_SUBCOMMAND_SYNOPSES",
	}
)

// UseReservedOptions specifies how to map reserved options.
// This action is typically provided by extensions to unmap reserved options to their
// actual internal actions. This function panics if any option in the map is not a reserved
// option. For the target where it is applied, this action also automatically removes the
// corresponding reserved option flags so that they are not present within core initialization,
// which is a requirement of using reserved options. See the documentation in [Option].
func UseReservedOptions(reserved FeatureMap[Option]) Action {
	var sum Option
	for key := range maps.Keys(reserved) {
		if !key.IsReserved() {
			panic(fmt.Errorf("not a reserved option %v", key))
		}
		sum |= key
	}
	return ActionFunc(func(c *Context) error {
		target := c.target()
		opts := target.options()
		pipe := reserved.Pipeline(*opts)

		// Clear the reserved options then run pipeline
		*opts &^= sum
		return c.Do(pipe)
	})
}

// String provides a string representation of the Option
func (o Option) String() string {
	var res []string
	splitOptionsHO(o, func(current Option) {
		name := builtinOptionLabels[current]
		if name != "" {
			res = append(res, name)
		}
	})
	return strings.Join(res, ", ")
}

// MarshalText provides the textual representation
func (o Option) MarshalText() ([]byte, error) {
	return []byte(o.String()), nil
}

// UnmarshalText converts the textual representation
func (o *Option) UnmarshalText(b []byte) error {
	res := *o
	for s := range strings.SplitSeq(string(b), ",") {
		token := strings.TrimSpace(s)
		res |= unmarshalText(token)
	}
	*o = res
	return nil
}

func unmarshalText(token string) Option {
	for k, v := range builtinOptionLabels {
		if token == v {
			return k
		}
	}
	return None
}

// Execute treats the options as if an action
func (o Option) Execute(c context.Context) (err error) {
	return o.Pipeline().Execute(c)
}

// Pipeline converts the option into a pipeline
func (o Option) Pipeline() Action {
	return builtinOptions.Pipeline(o)
}

// IsReserved detects whether the option is a reserved option
func (o Option) IsReserved() bool {
	return (o & reservedOptionMask) > 0
}

func (m FeatureMap[T]) Pipeline(values T) Action {
	parts := decompose(m).items(values)
	if len(parts) == 0 {
		return ActionOf(nil)
	}
	return pipelineActions(parts)
}

func (f internalFlags) hidden() bool {
	return f&internalFlagHidden == internalFlagHidden
}

func (f internalFlags) required() bool {
	return f&internalFlagRequired == internalFlagRequired
}

func (f internalFlags) exits() bool {
	return f&internalFlagExits == internalFlagExits
}

func (f internalFlags) skipFlagParsing() bool {
	return f&internalFlagSkipFlagParsing == internalFlagSkipFlagParsing
}

func (f internalFlags) disallowFlagsAfterArgs() bool {
	return f&internalFlagDisallowFlagsAfterArgs == internalFlagDisallowFlagsAfterArgs
}

func (f internalFlags) nonPersistent() bool {
	return f&internalFlagNonPersistent == internalFlagNonPersistent
}

func (f internalFlags) didSubcommandExecute() bool {
	return f&internalFlagDidSubcommandExecute == internalFlagDidSubcommandExecute
}

func (f internalFlags) disableSplitting() bool {
	return f&internalFlagDisableSplitting == internalFlagDisableSplitting
}

func (f internalFlags) merge() bool {
	return f&internalFlagMerge == internalFlagMerge
}

func (f internalFlags) mergeExplicitlyRequested() bool {
	return f&internalFlagMergeExplicitlyRequested == internalFlagMergeExplicitlyRequested
}

func (f internalFlags) rightToLeft() bool {
	return f&internalFlagRightToLeft == internalFlagRightToLeft
}

func (f internalFlags) flagOnly() bool {
	return f&internalFlagFlagOnly == internalFlagFlagOnly
}

func (f internalFlags) optional() bool {
	return f&internalFlagOptional == internalFlagOptional
}

func (f internalFlags) persistent() bool {
	return f&internalFlagPersistent == internalFlagPersistent
}

func (f internalFlags) destinationImplicitlyCreated() bool {
	return f&internalFlagDestinationImplicitlyCreated == internalFlagDestinationImplicitlyCreated
}

func (f internalFlags) impliedAction() bool {
	return f&internalFlagImpliedAction == internalFlagImpliedAction
}

func (f internalFlags) seenImplied() bool {
	return f&internalFlagSeenImplied == internalFlagSeenImplied
}

func (f internalFlags) initialized() bool {
	return f&internalFlagInitialized == internalFlagInitialized
}

func (f internalFlags) searchingAlternateCommand() bool {
	return f&internalFlagSearchingAlternateCommand == internalFlagSearchingAlternateCommand
}

func (f internalFlags) robustParseModeEnabled() bool {
	return f&internalFlagRobustParseModeEnabled == internalFlagRobustParseModeEnabled
}

func (f internalFlags) implicitTimingActive() bool {
	return f&internalFlagImplicitTimingActive == internalFlagImplicitTimingActive
}

func (f internalFlags) taintSetup() bool {
	return f&internalFlagTaintSetup == internalFlagTaintSetup
}

func (f internalFlags) disableAutoVisibility() bool {
	return f&internalFlagDisableAutoVisibility == internalFlagDisableAutoVisibility
}

func (f internalFlags) visibleExplicitlyRequested() bool {
	return f&internalFlagVisibleExplicitlyRequested == internalFlagVisibleExplicitlyRequested
}

func (f internalFlags) triggerRequested() bool {
	return f&internalFlagTriggerRequested == internalFlagTriggerRequested
}

func (f internalFlags) parseUnknownFlagsAsArgs() bool {
	return f&internalFlagParseUnknownFlagsAsArgs == internalFlagParseUnknownFlagsAsArgs
}

func (f internalFlags) eachOccurrence() bool {
	return f&internalFlagEachOccurrence == internalFlagEachOccurrence
}

func (f internalFlags) numeric() bool {
	return f&internalFlagNumeric == internalFlagNumeric
}

func (f internalFlags) disableSynopsisCategories() bool {
	return f&internalFlagDisableSynopsisCategories == internalFlagDisableSynopsisCategories
}

func (f internalFlags) expandSubcommandSynopses() bool {
	return f&internalFlagExpandSubcommandSynopses == internalFlagExpandSubcommandSynopses
}

func (f internalFlags) disableSuggestions() bool {
	return f&internalFlagDisableSuggestions == internalFlagDisableSuggestions
}

func (f internalFlags) orderFirst() bool {
	return f&internalFlagOrderFirst == internalFlagOrderFirst
}

func (f internalFlags) orderLast() bool {
	return f&internalFlagOrderLast == internalFlagOrderLast
}

// orderClass produces a sort key to break ties when DependsOn is used
func (f internalFlags) orderClass() int {
	switch {
	case f.orderFirst():
		return -1
	case f.orderLast():
		return 1
	default:
		return 0
	}
}

func (f internalFlags) toRaw() RawParseFlag {
	var flags RawParseFlag
	if f.skipFlagParsing() {
		flags |= RawSkipFlagParsing
	}
	if f.disallowFlagsAfterArgs() {
		flags |= RawDisallowFlagsAfterArgs
	}
	if f.rightToLeft() {
		flags |= RawRTL
	}
	if f.parseUnknownFlagsAsArgs() {
		flags |= RawParseUnknownFlagsAsArgs
	}
	return flags
}

func splitOptionsHO(opts Option, fn func(Option)) {
	options := int(opts)
	for current := 1; options != 0 && current < int(maxOption); current <<= 1 {
		if options&current == current {
			fn(Option(current))
			options &^= current
		}
	}
}

func visibleOption(c *Context) error {
	c.target().setInternalFlags(internalFlagVisibleExplicitlyRequested, true)
	c.target().setInternalFlags(internalFlagHidden, false)
	return nil
}

func numericOption(c *Context) error {
	c.target().setInternalFlags(internalFlagNumeric, true)
	c.Do(Prototype{Value: new(int)})
	return nil
}

func wrapWithExit(c *Context) error {
	c.target().setInternalFlags(internalFlagExits, true)
	c.Do(Prototype{Value: new(bool)})
	return c.At(ActionTiming, ActionOf(doThenExit))
}

func mustExistOption(c *Context) error {
	v := c.Value("")
	if v == nil {
		return nil
	}
	switch f := v.(type) {
	case string:
		if f == "" {
			return nil
		}
		_, err := wrapFS(c.actualFS()).Stat(f)
		return err
	case fileExists:
		if f.Exists() {
			return nil
		}
	case fileStat:
		_, err := f.Stat()

		// If the file name was blank, we ignore this error because
		// it implies a blank value was set and the user must handle
		return ignoreBlankPathError(err)
	}
	return fmt.Errorf("%v: no such file or directory", v)
}

func workingDirectoryOption() Action {
	return At(ValidatorTiming, ActionFunc(func(c *Context) error {
		if c.Seen("") {
			newDir := fmt.Sprint(c.Value(""))
			if newDir == "" {
				return nil
			}
			return os.Chdir(newDir)
		}
		return nil
	}))
}

func optionalOption(c *Context) error {
	f, ok := c.target().(*Flag)
	if !ok {
		// Ignored when used on other
		return nil
	}
	v, err := valueSmartOptionalDefault(f.Value)
	if err != nil {
		return c.internalError(err)
	}
	f.setImpliedOptionalValue(v)
	return nil
}

func setInternalFlag(f internalFlags) ActionFunc {
	return func(c *Context) error {
		c.target().setInternalFlags(f, true)
		return nil
	}
}

func unsetInternalFlag(f internalFlags) ActionFunc {
	return func(c *Context) error {
		c.target().setInternalFlags(f, false)
		return nil
	}
}

func noOption(c *Context) error {
	f := c.Flag()

	syn := f.synopsis()
	syn.WithNo()

	return Do(c, AddFlag(&Flag{
		HelpText:  f.HelpText,
		UsageText: f.UsageText,
		Name:      "no-" + f.Name,
		Category:  f.Category,
		Value:     Bool(),
		Options:   Hidden,
		Uses:      SynopsisCategory(syn.Category),
		Before: func(c *Context) error {
			if c.Seen("") {
				return Do(c.ContextOf(f), Trigger)
			}
			return nil
		},
		Action: func(c *Context) error {
			// nil resets the flag to the zero value of its type, which is false
			// for the usual case of a Boolean flag
			return c.ContextOf(f).SetValue(nil)
		},
	}))
}

func wrapEachOccurrence(c *Context, newTarget target, t internalContext) *Context {
	lookup := newLookupCore(t, c)
	return &Context{
		Stdin:      c.Stdin,
		Stdout:     c.Stdout,
		Stderr:     c.Stderr,
		FS:         c.FS,
		lookupCore: lookup,
		state: &childContextState{ // TODO Would be better as custom state impl
			internalCtx: t,
			tgt:         newTarget,
			par:         c,
			tim:         ActionTiming,
			ref:         c.Context(),
		},
	}
}

func eachOccurrenceOpt() MiddlewareFunc {
	return MiddlewareFunc(func(c *Context, next Action) error {
		opt := c.option()
		opt.reset() // TODO Seems like reset is a workaround

		mini := &wrapOccurrenceContext{
			optionContext: c.state.getInternal().(*optionContext),
		}

		scope := wrapEachOccurrence(c, opt, mini)

		for i := range mini.numOccurs() {
			mini.index = i

			if err := rawApplyToOption(
				[][]string{mini.Raw("")},
				opt.transformFunc(),
				opt,
			); err != nil {
				return err
			}

			mini.val = c.option().OccurrenceValue(i)

			if err := next.Execute(scope); err != nil {
				return err
			}
		}
		return nil
	})
}

func allowFileReferenceOpt() Action {
	return TransformFS(applyVarArgs(TransformOptionalFileReference))
}

func fileReferenceOpt() Action {
	return TransformFS(applyVarArgs(TransformFileReference))
}

func applyVarArgs[T, R any](fn func(...T) R) func(T) R {
	return func(t T) R {
		return fn(t)
	}
}

func sortedFlagsOpt(c *Context) error {
	cmd := c.Command()
	slices.SortFunc(cmd.Flags, flagsByNameOrder)
	return nil
}

func sortedCommandsOpt(c *Context) error {
	cmd := c.Command()
	slices.SortFunc(cmd.Subcommands, commandsByNameOrder)
	return nil
}

func sortedExprsOpt(c *Context) error {
	exp, ok := c.target().description().(interface{ SortUsage() })
	if !ok {
		return nil
	}

	exp.SortUsage()
	return nil
}

func enforceReservedOptions(c *Context) error {
	if c.target().options() != nil {
		opts := *c.target().options()
		if opts.IsReserved() {
			return c.internalError(fmt.Errorf("cannot use reserved options"))
		}
	}
	return nil
}

var (
	_ encoding.TextMarshaler   = (Option)(0)
	_ encoding.TextUnmarshaler = (*Option)(nil)
	_ Action                   = (*Option)(nil)
)
