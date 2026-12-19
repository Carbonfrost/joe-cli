# Changelog

## v0.26.0 (December 19, 2026)

### New Features

* `Once` (df71b1fe)
* Bind extension:
    * `WithFallback` and `OfType` (2de5b93d)
    * Allow stdout, stderr without cli.Context (7cd01dc2)
* Expr extension: add `expander.New`; `PrefixFactory` (ddf94bf8)
* Config extension: sentinels (27860e22)
* `ExpandCommand` handler (eeccc8cb)

### Bug fixes and improvements

* Allow pseudo-commands to be non-exhaustive (03c164f1)
* Breaking change: Remove table extension (3247f5d5)
* Update documentation comments (fb840151)
* Enable flags to waive required args on parent command (e29cd1de)
* `RemoveFlag`, `RemoveArg`: support removing self (11a38880)
* Log extension: rename `LogFormat` to just `Format` (79b581bf)
* `PseudoCommand`: `AddCommand`, `AddCommands`, `RemoveCommand` target the flag (83a50fc1)
* Expose `PseudoCommands` from context (77e1fc17)
* Update `ParseBool` to accept yes and no (d10bf6cc)
* Bug fix: ensure defer function execution (212d152a)
* Bug fix: composed handlers need to stop on `ErrSkipCommand` (684feedd)
* Loosen fixture parsing to exclude trailing whitespace (102a37c4)
* Chores:
    * Address lint errors: unused parameters (4bcd1408)
    * Address linter errors (c9fa1f3d)
    * Update dependent versions; regenerate fakes (5d04530e)
    * Update dependent versions (364027cb)


## v0.25.0 (October 4, 2026)

### New Features

* Expr extension:
    * `Binding`, `BindingState` (ba550108)
    * Comma operator (b93d6802)
* Pseudo commands; show sub-command synopses (84bdf922)
* `WithParent`, `WithArg`, `WithFlag`, `WithCommand` (366533d8)
* Prompt extension: autoconfirm (95bb70f8)
* Bind extension: `DurationBinder` (6bf8fb92)

### Bug fixes and improvements

* Include providers on help screen (62061e53)
* Marshal extension: expose certain private data with model (f0d112a4)
* Bug fix: ensure non-persistent don't double invoke flag actions (cf72a63a)
* Bug fix: fix `marshal.SetOutput` and `marshal.SetInput` prototypes (53e0ed4b)
* Bug fix: stablize order in provider value help text (b95ebc7c)
* Bug fix: ensure value target and command are initialized afterwards (19419450)
* Bug fix: detect duplicate value target names (1dd8676c)
* Fix examples build; update modern Expr compiler (b7bb6188)
* Update test to check for implicitly seen (7af62f2a)
* Chores:
    * Update dependent versions (46d01520)


## v0.24.0 (October 4, 2026)

### New Features

* `Millisecond` value (92c6a361)
* `structure.Parse` (4ce44a0a)
* Expr extension:
    * `Parallel` compiler (a075b946)
    * Parse operators (a044a3f4)
* Prompt extension:
    * `SetConfirmed` (b815638c)
    * Introduce binders (f06f2680)
    * Allow setting in context (a5230c9e)
* `IsImplicitTiming` method (4510f6f8)

### Bug fixes and improvements

* Bug fix: ensure expr `LookupData` works with prior nil private data map (d0c5e783)
* Bug fix: ensure private data map works with prior nil (68377391)
* Bug fix: prevent cycles on `SetContext` (135159f2)
* Bug fix: avoid panic on `Prototype` setting to nil map (09fde3d6)
* Remove dependency on core package from structure (1df65b27)
* Bind extension: revamp `Context` binder (7a42e75d)
* Prompt extension: fakes (3f9628a8)
* Introduce conventional defaults to `Timeout` (32d0b836)
* Improve formatting of value help text (730e8484)
* Remove data to private keys (b82a54cb)
* Update command metadata docs (0da590b3)


## v0.23.0 (September 29, 2026)

### New Features

* `ValueManualText` (d6727df2)
* Breaking change: Allow `Enum` to be untyped and help text convention (ecae356a)
* Marshal extension: `WithProviderDefaults` codec option (86ba7ddb)
* Expr extension:
    * Operators (5b8bc5b1)
    * Add `Invariant` initializer (83f72630)
    * `PredicateContext` (207984f1)
    * `Evaluate`; `EvaluateParallel` actions (a28f9c97)
    * Support `Initializer` pattern; `FromContext` implicit rules (c414d2a6)
* Prototype integrates with support to query value targets (d4ca6a1e)

### Bug fixes and improvements

* Improve handling of wrapping (a7b7bc25)
* Fix `NameValue.AllowFileReferenceFlag`: name; unexported bind method (45a77db7)
* Provide help text for values by convention (e1741d82)
* Remove `structure` extension into `value/structure` package (126919e1)
* Relocate reserved options in internal package (e83ca94b)
* Marshal extension: allow configuring codec in Dumper (13b95d80)
* Clitest: add `Run` method (75e3bb29)
* Bug fix: don't double wrap `NewWriter` (fb47da41)
* Bug fix: copy synopsis category to No flag (be72c382)
* Bug fix: use non-breaking spaces in consolidated flags to prevent wrapping (0af5f834)
* Codec extension:
    * Bug fix: rename `--list-codec` to `--list-codecs` (plural) (c11569c0)
    * Bug fix: ensure default JSON codec configuration via registry is used by provider (5499ee7e)
    * Bug fix: remove extraneous NL between dump output (5347f748)


## v0.22.0 (September 19, 2026)

### New Features

* `ExternalCommand` (13fd1dbf)
* `ValueHelpText` (4a01c67e)
* `Expression` compiler (ba454bb3)
* `UseReservedOptions` (cde6dc24)
* `HandleOptionError` (74498696)
* Prompt extension: initial interface (8bf14d74)
* Expr expression: `NewEvaluator` (1645aec8)
* Bind extension: `Getenv` (bd977606)

### Bug fixes and improvements

* Breaking change: Make `Run` and `RunContext` variadic to match os/exec (4368ae37)
* `ValidatorFunc` composition; rework (1636e1ae)
* Marshal extension: rename `Option` to `ConverterOption`; use `Option` as alias to codec (79a3b8a0)
* Reserved options: add more, docs and tests (61eaac74)
* `Option.IsReserved` helper (a7eb8d1c)
* Add `Transform` accessor to Context (f9e73b69)
* Chores:
    * Update dependent versions (a9a79d5e)
    * Modernize: error type assertions (899bc6d5)
    * Help screen integration tests: synopsis category (7132e842)


## v0.21.1 (September 4, 2026)

### New Features

* `Time` value (43183cf2)
* Log extension: `Action` action (2ea1572a)

### Bug fixes and improvements

* Default to help screen on nested sub-commands (d67f5131)
* Remove exit status 2 from help screen (0dfb3191)
* Bug fix: Improve provider argument flag parity with SetArgument (949e83d3)
* Bug fix: Codec extension: separate the conventional interfaces for the common codec options into two (e2de8be1)
* Bug fix: remove extraneous generics from `Call0`, etc. (59cb7e69)
* Bug fix: Enforce `Accessory` can only be used on flags/args (6b6fedcd)
* Bug fix: use flags instead of accessory flags in template extension (6b6fedcd)
* `Accessory`: fix documentation and tests (25dd711f)
* Mutex improvements and fixes (df194f91)
* Chores:
    * Bump actions/setup-go from 6 to 7 (b0bae2db)


## v0.21.0 (August 30, 2026)

### New Features

* `Set`: make args untyped, support reset (0a9c34af)
* `PatternValue` (a1ee3e1a)
* Help topics (bce8672d)
* Bind extension:
    * `Stderr` (b8282a6c)
    * `bind.Struct` (89f4f56a)
* Introduce `clitest` and basic rendering tests (89963681)
* Template extension: `GeneratorFunc` (9242994b)
* `Interactive` filter mode (b232e583)
* `DefaultText` actions and helpers (85ec7631)

### Bug fixes and improvements

* Breaking change: Rename `Name` to `Named`; update documentation of `SetName` (255ef50a)
* Breaking change: Remove `Trigger` and `PreventSetup` from Context (04779a64)
* Breaking change: Rename `cli.Use` to `Extend` (f722ebd2)
* Bug fix: `PromoteOptionalAliases` support two optional aliases same name (b73b8f3c)
* Bug fix: expander pattern should handle nil without panic (8f6022cd)
* Bug fix: ensure app copies `HelpText` to root command (c5bb1fc6)
* Bug fix: missing space between flags on help screen (d70be85a)
* Bug fix: improve Interactive tests on other OSes (ec6026aa)
* Bug fix: fix joefind example build (805bb02a)
* Display optional values in synopsis text (d4f4c0d1)
* Make `Optional` eligibile in more use cases for ease of use (a1bfb80c)
* Allow `No` to support any type generically (d17ac564)
* `OptionalValue`: update documentation, synopsis, support `No` (cb1ec8ce)
* Bind extension:
    * Update `Seen` to `BoolBinder` return type (388bd847)
    * Bug fix: Return error rather than panic on missing name in `bind.Redirect` (653530a4)
    * Wrap results of `Seq` with composite (c8be8173)
* Marshal extension: Add help text and usage text to codec `SetOutput` (7c472d60)
* Template extension:
    * Remove `Mode`; make `FileMode` use `fs.FileMode` (365bd936)
    * Encapsulate Root as a Dir (9242994b)
    * Template extension fixes (ceca1b70)
    * Track start process workdir and hint in output (23376019)
* Test improvements:
    * Add golden-file test for help screen layout (4d37b60f)
    * Remove `WorkingDirectory` unit tests to own scope (3db50003)
    * Fix integration tests on Windows: normalize line endings (05714b7e)
* Chores:
    * Remove fake generation to an internal package (vanity) (75dd6d15)
    * Improve test coverage over binders (b8282a6c)
    * Modernize: inline embedded structs (5c1e234a)
    * Modernize: modern type assertions (bc222872)
    * Update to go1.27 (674398f3)


## v0.20.0 (August 8, 2026)

### New Features

* `DependentFlag` (fc92af9d)
* `DependsOn` to set ordering of flag execution (1d64485b)
* `PersistentIn` (2b51ad1c)
* Add `SuggestCommand`; suggestions (fb2e5384)
* Add support for scanners, fields, and tokens to `FileInput` (a5b693c0)
* Log extension: flags, args, context services (2037a7cd)
* Expr extension: accept more specific value types in `EvaluatorOf` via reflection (c64f3aa6)
* Expander extension:
    * `Dig` (f86cc07b)
    * `Reflect` adds support for map, slice (c6c3b7f4)


### Bug fixes and improvements

* Encapsulate and rename `BindingMap` to `BindingResult` (cb6a124f)
* Support `ISOWeek`, `Clock`, `Date` on time expander (7a3491c4)
* Bind extension: niladic variations (47d5a3e4)
* Support optional aliases and private data in `Expr` (79fdc421)
* Simplify error generation (bd29d100)
* Provider extension:
    * Bug fix: Provider extension: unwrap structures on provider factories (750d97f1)
    * Bug fix: Provider extension: support named redirections (9e253e66)
* Expression printer improvements:
    * Fields (a6af7739)
    * Allow configuring new line (08c10bfb)
    * Make Printer.File into API (2dfc05df)
* Codec extension: split input and output (023f3eed)
* Bug fix: allow `bind.Redirect` to utilize applied string parsing (8a6f3e1f)
* Bug fix: address bad assertion in test (76deca46)
* Improve command suggestions unit tests (6c7e703e)
* Bind extension: improve documentation (47d5a3e4)
* Simplify `codec.SetOutput` by making provider type conversion more robust (eed5fd7a)


## v0.19.0 (August 1, 2026)

### New Features

* Codec extension: `Dumper` (e38b7be)
* `SynopsisCategory` to hide flags in long command synopses (372c36b)
* Breaking change: Provider arguments are now untyped (b7cde79)
* Expander extension
    * `SubexpNames` (1393742)
    * Allow expander `Reflect` to work on methods (90abae2)
* Expr extension: printer and Unix-like printer expressions (2aedbfa)
* Marshal extension: convert expressions and values (d9d1600)
* Lines and line number tracking in `FileInput` (658b4d4)
* `FileInput`: add output controller (0996f27)
* Introduce `WorkspaceFileSet` for strongly typed workspace file loading (35c5e52)
* Codec extension: YAML (70147e4)

### Bug fixes and improvements

* Expander extension: don't expand unexported fields; remove `WithMeta` from API (7574fab)
* Codec extension: improve names, docs; DisallowUnknownFields tests (70147e4)
* Improve handling of optional flags by removing a panic (9081a77)
* Bug fix: Report original error on missing `ImplicitCommand` (9ec9a8e)
* Bug fix: Set `Option` to uint64 explicitly; improve type flexibility of `FeatureMap` (939116b)
* Bug fix: Ensure `Exit` option sets up Boolean flag by default (e41b339)
* Bug fix: Prevent sharing of prototype in Numeric option (e41b339)
* Chores:
    * Bug fix: Enable a pending test, which has since been fixed (probably in ddfb4fe5) (e152937)
    * Update dependent versions (38a56b3)
    * Update documentation: expr expander (9d19eff)

## v0.18.0 (July 11, 2026)

### New Features

* `Numeric` flags (4f02f5f)
* Support `Numeric` on expr and all value targets by convention (3c120b1)
* Codec extension:
    * `EscapeHTML` (2bb96e4)
    * Context-bound providers; `Dump` (1054c50)
    * Add codec provider `Registry` and `ListCodecs` (88c46c9)
    * Add `SetIndent` common codec option with `IndentStyle` enum (fdb2342)
* `Globber` on file sets (e265422)
* `FileInput` (5acc882)
* `IsValueTarget` (e10d5f3)

### Bug fixes and improvements

* Template extension: use `Generator`, `Path` in `Root` (101c1be)
* Breaking change: Split `template.Contents` into use cases (6cfd004)
* `Hidden` and `Required` conventions; simplify target interface (0dcc186)
* Remove unused methods (3982014)
* Bug fix: Resolve local args from names in value targets (e10d5f3)
* Bug fix: provider extension global state shouldn't be shared between apps (ddfb4fe)
* Bug fix: Avoid panic on missing bind reference (97b52c1)
* Bug fix: allow SetName to apply to value targets (1a063a5)
* Add tests for `TransformFunc` (4545eea)


## v0.17.0 (July 5, 2026)

### New Features

* Expander extension:
    * `ExpandSlice` (dbdafc0b)
    * Introduce options-based constructor for `expander.Pattern` (fa56dfbe)
* Config extension: Introduce env handling to workspace (b39a54f1)
* Marshal extension: Add `Schema` type and introduce `BuiltinType` (5b62134b)
* Customize synopsis color and style (db6349e7)

### Bug fixes and improvements

* Bug fix: Don't clobber value targets with `Prototype` values (6955c919)
* Bug fix: Propagate implicit naming with sequence binder (dd6fa0f6)
* Breaking change: Template extension: remove `Interface` type (a31abfbc)
* Expander extension:
    * Add marshaling support to `expander.Pattern` (5c74db87)
    * Replace arg type of `expander.Fprint` and introduce `Expand` function (66bbf462)
* Code cleanup in color extension: simplify expressions; switches (8681b936)
* Allow `Args` to support nil, `Action` (cc727257, 1998bd19)
* `ExecuteTemplate`: generalize data signature (c9620f6e)
* Introduce shell support package (90a29d67)
* Support private data; move common keys into private (bf627967)
* Encapsulate `CommandNotFoundHandler` (39908e70)
* Consolidate pipelines and internal flags support into `targetSupport` (978d0379)
* Chores:
    * Apply modernizations (06e100cf)


## v0.16.1 (June 22, 2026)

### New Features

* Exec extension: `FindEditor` (763f0d43)

### Bug fixes and improvements

* Bug fix: stricter testing of bind occurrences when using int (4065269f)
* Exec extension: `Open` now requires file (763f0d43)
* Simplify `tryFindCommandOrIntercept` (d50b013b)
* Chores:
    * Fix tests on Windows: file mode assertion (f1f12bad)
    * Bump actions/checkout from 6 to 7 (e00bb0aa)
    * Update dependent versions (8a8d9220)


## v0.16.0 (June 20, 2026)

### New Features

* `OptionalAlias` (32704bd9)
* Bind extension:
    * `Setter` (e5c06318)
    * `Seen` (40c10b63)
* Template extension:
    * `FS` generator (1be0a92a)
    * `Exec` generator (039f0427)
* Exec extension: `Editor` (9a82d6ec)
* Expr and expander extensions:
    * Go runtime variable expander (b03db08e)
* Expander extension
    * `ExpandAny` (4ed5c8d2)
    * Introduce `Nil` (75f3d5f0)
    * Add support for formatting to expander recursive syntax (5b302858)
* Config extension:
    * Empty store (6ec2f591)
    * Locations and parsing locations (99db9e2f)
    * Add OS, Arch to idiomatic location (80ee0a58)
    * Additional files support (00ef0210)
    * Reloadable stores; loading (a559d8e4)
    * Workspace link (299fa1be)
    * Additional values; `FromValues` (3c0e2e90)
    * Default loader caching store (3c8a1fcb)
    * Store using map (9db47977)
    * Cache location (85fda7c2)
    * Wrapper store (2787978c)

### Bug fixes and improvements

* Breaking change: Remove `AddAlias` (32704bd9)
* Delegate `BindingState` within flags and args; encapsulate `EachOccurrence`'s binding state (bbf28a50)
* Encapsulate internal context state; remove copying hacks (7f190604)
* API, naming, and documentation improvements:
    * Unify `Context` and `BindingLookup` interfaces (005b6f5a)
    * Rename `SetReader`; new top-level API (3dd81143)
    * Bind extension: Update documentation; consistent exported API (f26f7978, 62e07ac5, 41bff8a5)
    * Expr extension: Rename `ExecuteParallel` to `EvaluateParallel` (99d5a459)
    * Push up internal methods into `BindingState` exported API (6698ab6f)
    * Breaking change: Remove binding functions to unexported (df9f4529)
    * Documentation updates (945c67a3, 75f3d5f0)
* Codec extension:
    * Codec helper functions (fda846fe)
    * Codec options as data (2095c4ee)
* Config extension:
    * Simplify and modernize `WorkspaceOption` (ffbd4ee6)
    * Proactive loading and in correct order (5b34d938)
    * Basic test for loading (58a83bd6)
    * Make default workspace finder const (5b20be4b)
    * Fix config to use its internal options when resolving idiomatic locations (b3e80eee)
* Bind extension:
    * Treat special case zero int `Occurrences` (6941e177)
* Expander extension
    * Rework `Fprint` into a method on `Pattern` (75f3d5f0)
    * Rework `Renderer` into a convention (75f3d5f0)
* Template extension:
    * Template extension: allow `Vars` as params to FS (a18680e0)
    * Template extension: Data generator accepts name-value pairs (42db29e0)
* Disallow duplicate command names (5f520be9)
* Bug fix: Ensure config option timings (8e8943fe)
* Bug fix: De-dupe timing wrappers even over synthetic timings (f083cb64)
* Bug fix: limit each occurrence to ActionTiming (722deafe)
* Bug fix: List flags take one value by default (89ac5108)
* Bug fix: ensure `bind.Occurrences` propagates implied name (a97b3d99)
* Bug fix: early termination of initialization of flags (e5943a36)
* Demote help alias to optional (43abce18)
* Remove completion request into context data (e77702ab)
* Test and simplify lookup (027e440a)
* Optimize `dereference` for common values (33b51e90)
* Chores:
    * Addresses lint errors; revive configuration (6de88f16, 945c67a3)
    * Modernize tool invocations (8ab657fb)
    * Update dependent versions (535a4d01)
    * Fix file system-based tests on Windows (4d2d21cb, 1d1cf83d)
    * Modernize/cleanup (e5943a36)


## v0.15.0 (May 1, 2026)

### New Features

* Config extension:
    * Proactive loading (5b34d93)
    * Reloadable stores; loading (a559d8e)
    * Link workspace and Config (299fa1b)
    * Additional values; `FromValues` (3c0e2e9)
    * Default loader caching store (3c8a1fc)
    * Store using map (9db4797)
    * Cache location (85fda7c)
    * Wrapper store (2787978)
* Codec helper functions (fda846f)
* Codec options as data (2095c4e)
* Bind extension: `Setter` (e5c0631)
* Template extension
    * `FS` generator (1be0a92)
    * `Exec` generator (039f042)
* Go runtime variable expander (b03db08)

### Bug fixes and improvements

* Remove binding functions to unexported (df9f452)
* Config extension:
    * Make default workspace finder const (5b20be4)
    * Basic test for loading (58a83bd)
    * Fix config to use its internal options when resolving idiomatic locations (b3e80ee)
* Fix file system-based tests on Windows (1d1cf83, 4d2d21c)


## v0.14.2 (April 26, 2026)

### New Features

* `OptionalAlias`; remove `AddAlias` (32704bd)
* Config extension:
    * Locations and parsing locations (99db9e2)
    * Empty lookup and empty store (6ec2f59)
    * Add OS, Arch to idiomatic location (80ee0a5)
    * Support additional files (00ef021)

### Bug fixes and improvements

* Encapsulate internal context state; remove copying hacks (7f19060)
* Demote help alias to optional (43abce1)
* Disallow duplicate command names (5f520be)
* Remove completion request into context data (e77702a)
* Config extension: Simplify and modernize `WorkspaceOption` (ffbd4ee)
* Bug fix: Ensure config option timings (8e8943f)
* Bug fix: De-dupe timing wrappers even over synthetic timings (f083cb6)
* Bug fix: Limit each occurrence to ActionTiming (722deaf)


## v0.14.1 (April 20, 2026)

### New Features

* `WithContextOf` (b9f7b86)
* Add support for reading, writer convenience methods on `File` (e49adf2)
* Completion to support token generation, rename `ValueCompletion` for consistency (97ebdfe)
* Codec extension:
    * `DisallowUnknownFields` (c06881b)
    * TOML codec and codec registration (cc8e08b)
* Bind extension:
    * `Occurrences` (aa5a706)
* Config extension:
    * Update `Store` to include `Has` (142c060)
    * Set profile as an option (3ca1f24)
    * Lookup, constructor, context-bound API (e95e146)
    * `IdiomaticLocationProvider` (6f0d847)
* Provider extension:
    * Additional text conventions (18cbf60)

### Bug fixes and improvements

* Breaking changes:
    * Remove simple delegates for data and internal flags (7095e7a)


## v0.14.0 (April 18, 2026)

### New Features

* Introduce `WithContext`, `WithContextValue` (3e1669d)
* `NewActionEvaluator` (2118a92)
* Reserved options (a2af267)
* Configuration extension:
    * Initial configuration store interface (461f989)
* Expr extension
    * Introduce `ExecuteParallel` (8ac8b4f)
    * `ParseAllowInlineValues` (8b6aef6)
* `MiddlewareFunc` (3e7f144)
* Provider conventions for help text and defaults (54affd5)

### Bug fixes and improvements

* Rename `Default` to `DefaultColor` (ca88bac)
* Ensure source metadata on sub-command arguments (30ecaf9)
* Simplify `ContextOf` to re-use lookup (44e0248)
* Bug fix: `DisplayHelpScreen` exit code (a7243a8)
* Bug fix: ensure `After` flag pipeline runs for persistent flags (c61dce2)
* Expose joe cmd metadata (bf5c556)
* Expr extension:
    * Parsing error tests (fe1b9fc)
    * Improve duplicate, invalid, default naming (d5eb3e9)
    * Rename `Binding` to `BindingEvaluator` (18ffbfa)
* Rework `Assert` in terms of `IfMatch` (97e8260)
* Rework of internal pipelines plumbing:
    * Pipelines simplification, remove APIs (89c05b6)
    * Rework deferred and user pipelines (f3f5275)
* Remove path cache from context (f8e4101)
* Additional tests: allow reinitialization in additional contexts (25448c6)
* Chores:
    * Modernizations: map.Keys (aa91d8a)
    * Update dependent versions (18e9fd6)


## v0.13.0 (March 28, 2026)

### New Features

* `Add` (7afe9f5)
* `Requires` (d2fd10b)
* `Error` (c375c2d)
* `HaveLookPath` (d4563bc)
* Introduce `expr.Do` (be79d87)

### Bug fixes and improvements

* Automatically copy of bind Value when a pointer (e86ec38)
* Make `ActionBinder` action should be initializer (f75ab3d)
* Breaking changes:
    * Re-work `Setup` to remove `Optional`; inline within Prototype (6162ef3)
    * Remove `Use` methods (968fc50)
* Bug fix: define behavior of duplicate aliases; allow -? as flag name (a610332)
* Color improvements; remove `NewBuffer` (0b3f208)
* Chores:
    * Update GitHub pipeline configuration (29d5651)
    * Update dependent versions (6656d38)
    * Lint and documentation fixes (e86ec38)


## v0.12.0 (March 11, 2026)

### New Features

* `HasFlag`, `HasArg`, `HasCommand`, `LocalCommands` (099ca2e)
* User override of version, help flags and commands (9191817)
* `Defines` context filter (9c370d5)
* Expr expander extension: Reflect expander (2e3f55e)
* Bind extension:
    * `Seq`, `SeqContext` (4cc0e74)
    * `ActionBinder` (d3c70d7)
    * `Elem`, `Pointer` binders (e9eb662)
* Color extension (a284937)
    * Remove support for string typed flags
    * Modernize to use bind extension
    * Introduce the `Defines` context filter
* Make FS optional in some functions (b42b1d1)
* `IfMatch` support for else clause (e0f92fd)

### Bug fixes and improvements

* Bug fix: Allow composite binders to propagate implicit underlying bindings (1a97b9c)
* Chores:
    * Apply go fix and modernize (4a03322)
    * Update documentation: filters (d1f15b2)


## v0.11.0 (March 1, 2026)

### New Features

* Expander extension (a8e894c)
* `Descendents` (091963f)
* Global uses (afcbec9)
* Introduce stdin, stdout binders (d66f98f)
* Provider binder (f5301aa)
* Introduce `OpenContextFS` as interface (8538c5b)
* `BoolBinder` (2e5bece)

### Bug fixes and improvements

* Breaking change: Remove `Bind`, `BindContext`, etc. from root package (2d0f7b7)
* Provider extension: allow case insensitive lookup (9b51c5f)
* Change codec interface to simplify it (b5d4da4)
* Rework provider registry into global services (f35601d)
* Move working directory option into `ValidatorTiming` (a8c0faa)
* Bug fix: persistent flag overrides (72d64df)
* Chores:
    * Update to go1.26 (8ea3ea7)
    * Update dependent versions (7df38d3)
    * Documentation fixes (876d5e8)
    * Apply go fix and modernize (654f87b)

## v0.10.0 (February 1, 2026)

### New Features

* Introduce `TryFromContext` (e6b477d)
* Introduce log extension (76c49bf)
* Introduce codec interface (2ebb0ff)
* Config extension: workspaces (63dcaec)
* Bind extension:
    * Breaking change: Merge `bind.Value` and `bind.For` (cbdceca)
    * Breaking change: Relocate binding of evaluators into `expr` (b533be8)
    * Add covariance to functors (e0d2bd0)
    * Introduce `NameValueBinder` (63b1a02)
    * Ensure composite `FileBinder` is returned when `File` is used (da1d3e6)
    * `FS` binder (d05ed90)
    * Make `Initializers` API (18cbb42)
    * Introduce `Before` and `After` to bind extension (22009a6)
* Provider extension
    * Allow discrete values in provider definitions (4cc72f2)
    * Breaking change: Rename `Factory/FactoryOf` (6982110)
    * Support alias lookup (169827f)
* Support filtering data in marshal conversion (4d03b35)
* `Completing` filter mode (249fef6)
* `Any`, `All` context filters (dd3bd5b)
* `HasData` and parsing of filters (1c6045a)

### Bug fixes and improvements

* Revamp parsing of maps and lists (6a508ff)
* Bug fix: allow `FS` to be nil in `TransformOptionalFileReference` and infer default (97a2dba)
* Fix tests: context filter func conversion (53d258d)
* Update Mutex to use listOfValue's convention for its message (abf3493)
* Update dependent versions; re-go generate (a7760f2, d61d32d)
* Chores:
    * Fix GitHub configuration to 1.25 (4e0ef7a)
    * Address minor linter errors and improvements (70f0009, 2b95b71)
    * Ignore `_examples, eng, bin` dirs in go module (975c5fc)
    * Update copyright headers and package documentation (07d078b)
    * go.mod: Update ignore filter (acafbc9)

## v0.9.4 (December 22, 2025)

### New Feature

* `marshal` package to support API representation of command lines (e18d31c)

### Bug fixes and improvements

* Allow reading from stdin multiple times; other file improvements (f952bb3)
* Update source annotation in color extension (682ef2b)
* Cleanup unused test setup (c064e61)


## v0.9.3 (November 16, 2025)

### New Features

* `bind.SetPointer` (a5ace84)
* Handle fallback from unknown flags (2317fb8)
* `HasSeen` (c80ea55)

### Bug fixes and improvements

* Bug fix: allow JSON wrapper to ignore EOF (d7d48ae)
* Add source annotations to built-in version/help flags (9a15594)
* JSON wrapper support for copying and resetting inner value (d7d48ae)
* Convert args only into raw flag (c7e0076)
* Cleanup in `File`, `FileSet` (20f8a68)
* Chores:
    * Update GitHub configuration (9e5d188, ba50254, 5130bf1)
    * Update dependent versions (8fc0631, d17ed24)

## v0.9.2 (July 13, 2025)

### New Features

* `ActionOf`, add support for `error` as argument (9a3a7b4)
* Allow typed value dereferences (27e1af9)
* Bind extension:
    * Add `FileBinder` and delegates, allowing easier use of file components as bindings (242d3a8)
* Expression extension:
    * `EvaluatorOf`: Support additional function signatures (d370117)
    * `ComposeEvaluator` (78ba84b)

### Bug fixes and improvements

* Bug: Ensure `OptionalArg` is treated as optional in synopsis (f1a9a33)
* Chores:
    * Update to go1.24 (8a5d3cd)
    * Adopt coverralls (2ffc8b9)
    * Licensing and copyright information (6895338)
    * Adopt a code of conduct (8c1a09d)
    * Lint: address spelling errors; modernizations (e1549e9)
    * Address minor linter errors (95cf25a)
    * Remove a redundant call to `FromContext` (95cf25a)
* Adopt debug symbol info to control version in `joe` (a9743f2)
* Bug fix: ensure name value arg counter doesn't consume possible flags (c3f0a08)


## v0.9.1 (April 14, 2025)

### New Features

* Expr extension:
    * `Error` and additional signatures for `EvaluatorOf` (e143248)
    * `Predicate` and `Invariant` as types (cceef77)
* Breaking changes:
    * `TransformFileReference` change API to remove Boolean (`TransformOptionalFileReference`) (7eb6714)
* `FileSet` support for loading pathspec format files as input (3272b92)

### Bug fixes and improvements

* Bug fix: Ensure value splitting within `provider.Value` maps (04aeb81)
* Bug fix: Re-initialize sub-commands on rename (94ec6e1)
* Bug fixes: Usage template typos; visibility (2814c5b)
* Bug fix: Fix parse error to report all remaining (7f7d241)
* Validate names used in expression operators (e15dc20)
* Improve handling of ANSI colors on usage screen (5b01e62)
* Expr extension: remove need for `*Context` where unneeded (211bd0d)
* Rename `TokenCompletionType`, etc. to `CompletionTypeToken` for idiomaticness (ec69ae7)
* Chores:
    * Update dependent versions (d209b87)
    * Apply Go modernizations (4de634a, f07f29e)
    * Unit tests: Instead of `context.TODO` use `context.Background` (08cb8d2)


## v0.9.0 (March 17, 2025)

### New Features

* Introduces new APIs:
    * `InternalError` (d4254ed)
    * `Bindings` method on `Expression` (4751ed8)
    * `AddExpr`, `AddExprs` (43a49cd)
    * `SetEvaluator` (9a0c926)
    * `Trigger` (d950146)
    * `LookupValueTarget` (153f4a6)
    * `LookupFunc` (e7b2716)
    * Introduce `BindingMap.Apply` as API (d79a1f4)
    * Bind extension: `Redirect` (b12e771)
* Allow setting local args by convention (df0b5ed)
* Breaking changes:
    * Relocate expressions into own extension, `extensions/expr` (7a8a67f)
    * Relocate specialized value types into own package `value` (fd20f64)
    * Improve API consistency in use of `Action` and pipelines (2c20a0a)

### Bug fixes and improvements

* Bug fix: ensure `Customize` works with built-in version, help flags (4b2b3e5)
* Bug fix: `No` flag double invocation of before, after pipelines (11249b7)
* Bug: Fix cycles in context signals/channels leading to stackoverflow (a5f887d)
* Support visibility of expressions (ee4fc44)
* Detect internal errors:
    * Check valid identifiers in flag names (cdae336)
    * Detect duplicate names within args, flags, exprs (30b28e7)
    * Adds defense for invalid types for values (0d14827)
* Update `Fprint` methods to support `nil` with special semantics (2fe2e11)
* Add support for `Prototype` to value initializers (9747a08)
* Enable hook support on flags and args (8a8b162)
* Improvements to usage template (16832f2, b212b02, 596c077, 956d73d)
* Refactor to `DisplayHelpScreen`; bug fixes (4a675fb)
* Bind extension:
    * Allow more general naming of arguments (b12e771)
    * Allow later pipelines to use implicit name binds (3d567bf)
* Various generalizations, which are enablers for `expr` extension:
    * Generalization of expression bindings, binding map (0a6663f)
    * Generalization of sorted usage for expressions (6e4e87f)
    * Generalize set to handle Binding as API (c4e8114)
* Various cleanups and simplifications of internal implementation:
    * Terser implementation of Expression (9170b4d)
    * Refactor code clones: `EachOccurrence`, bind extension (3529317, b12e771)
    * Remove `internalCommandContext` (07a22f2)
    * Remove internal option (e54f867, a9908e0)
    * Rework updating args, flags, commands methods (1b80778)
    * Cleanup internal context lookup API (a5b64ae)
    * Move hooks actions into default command action pipelines (4a99dfc)
    * Push up methods on BindingMap from set (3a554da)
    * Remove `FromContext` calls where not necessary (387cdf6)
    * Remove internal context event methods (3c4ea11)
    * Unify methods that create child contexts (c593fcf)
* Chores:
    * Use base library `fstest` where possible (90b418a)
    * Addresses some linter errors (10dbd50)
    * Lint; modern configuration for tools (9d0aeb0)
    * Addresses documentation and lint errors (e0b284a)


## v0.8.0 (March 1, 2025)

### New Features

* `Named` (e18a8f9)
* `ValueContextOf` (845f5ac)
* `Fprint` actions (2c22b35)
* `Accessory0` action, a simpler version to support accessories (5d6ee2a)
* Expose `ColorCapable` as API (e1e696f)
* Bind extension: Indirect, Exact, Value (cf95843, b369930)
* Breaking changes:
    * Improve the signature of `Accessory` so that it is contravariant (5d6ee2a)

### Bug fixes and improvements

* Improve `Args` method by panicking sooner with invalid args (c19c091)
* Make `ProvideValueInitializer` implicitly initialize args and flags (5920087)
* Bug fix: License template and its generation from joe (c557a93)
* Bug fix: `ContextOf` should resolve from flag, arg contexts (34c4a22)
* Bug fix: avoid panics and incorrect results in `Lookup{Arg,Flag,Command}` when nil or out of range index is used (b95cd89)
* Convert `Synopsis` templates and logic into ordinary string manipulation (a463b1a)
* Ensure typing of color constants (41d9993)
* Additional unit tests and documentation improvements (43e01ac, 73ad697, fc006b2)
* Chores:
    * Use base library fstest where possible (90b418a)
    * Cleanup to remove some spurious calls or generalize (7943f6d)

## v0.7.0 (February 17, 2025)

### New Features

* Introduce the `bind` extension to facilitate common idioms (a1a6799)
* Introduce `ContextOf` (72cd831)
* Introduce `SortedExprs` (a50971c)
* Introduce `HasValue` filter modes (80fbbcf)
* Introduce `Assert` action (a4bcb98)
* Introduce `iter` support to `FileSet` (cdc4dc5)
* Add marshaling, describe to `FilterModes` and `Timing` (b8e7455)
* Support implicit and explicit visibility of flags and commands (e8d774c)
* Introduce `Context.Matches` method to increase symmetry between actions and context methods (144f09c)
* Allow `Target` to support for values in value initialization contexts (80e5bc0)
* Breaking changes:
    * Merge `CompletionContext` into `Context` (286f328)
    * Replace return value in `Initialize` with `context.Context` (5cba6a6)
    * Rename `Flag.{Short,Long}Name()` (3eab579)

### Bug fixes and improvements

* Split `lookupSupport` logic from `Context` (e936eee)
* Documentation fixes (be48a05)
* Various modernizations and cleanup (d290ad2, b1d7e2b, 046293d, acef537, a50971c, ef92c89)
* Remove internal state from annotations to internal flags (da285dd)
* Improve consistency in the definition of hooks; additional tests (90bdd8d)

## v0.6.0 (January 20, 2025)

### New Features

* Introduce `RemoveAlias` (f07d145)
* Introduce `Aliases` function (86aac47)
* Introduce `Print` and `Printf` (9bc2601)
* Introduce `UsageText`, `HelpText` actions (ed33e49)
* Shell detection improvements (e0c9bab)
* Improve consistency of action/context API by providing `Action` accessors where a similar `Context method exists (bef39bd)
* Support marshaling values as JSON using the `JSON` wrapper (4c51ed8)
* Breaking changes:
    * Allow `Quote` to be invoked with an untyped argument (4b5aaff)

### Bug fixes and improvements

* Improve safety of `exec.ArgList` API (fc6f9e6)
* Rename `RenderTemplate` to `ExecuteTemplate` (e1a9bef)
* Improvements to test coverage; test fixes (acd004b, 86aac47, 36c5da0, b33cdfa)
* Various code cleanups and documentation fixes (7d1e8d3, 767bc48, d0b508f)
* Bug fix: Detect `RawOccurrences` with `Before` on flags with zero occurrences (eead11b)
* Template extension refactoring (3769777)
* Chores:
    * Upgrade to go1.23 (2c50f72)
        * Take advantage of newer features such as `maps.Copy` (75cf239)
    * Upgrade dependent versions (a625b8b, 74c170c, 50ca385, cf5892a, f5f674d, 403ccf5, 800c9c4, e4ccb54, 61fe300, 5e7b0a5)
    * Completion: split out ZSH to own file (fb41688)

## v0.5.2 (May 4, 2023)

### New Features

* Provider extension help text; `ListProviders` improvements (b2ae12f)
* Export and document `ValueReader` (10f001f)

### Bug fixes and improvements

* Optimization: remove unnecessary syncing of internal option state (d750276)
* Bug fix: Ensure that default App Name propogates (9b8642f)
* Optimization: remove unneeded At invocation and use justBeforeTiming directly (4d408b2)
* Provider extension: Make list provider template conditional (88af848)
* Chores:
    * Fix CI configuration to go1.20 only (7a30ff0)
    * GitHub configuration: Dependabot (f6745b6)
    * Addresses issues of style to please linter (9ce729c)

## v0.5.1 (April 24, 2023)

### New Features

* Make `SetValue` untyped, allowing directly setting (b2b13eb)
* `Data`: get the data map from the context (218cc17)
* Expose Binding and binding names from context and binding lookup (77a6938)
* Expose `Flag` short and long name API (9ef19b6)
* Allow resetting `HandleCommandNotFound` and inheritance (5d68328)
* Expose `OpenContext` from FS API (c604cc4)
* Implicit value error, `ErrImplicitValueAlreadySet` (1087d73)
* Context API improvements; `Do` (36a1795)

### Bug fixes and improvements

* Allow simple action func in plain usages (1153507)
* Bug fix: Ensure `Context` is unwrapped in provider context services (edc2fcc)
* Allow legacy `Action` to be used in `ActionOf` (d250d94)
* Allow `[]byte` to have optional values (b08525b)

## v0.5.0 (April 19, 2023)

### New Features

* Breaking changes:
    * Remove custom context from `Action` interface (8fce8d9)
    * Fix spelling of `Uint` to be idiomatic (dd17c3f)
    * Encapsulation of context (86a4836)
* `ArgCount` support for `*Arg`, `*Flag` (10eb0b8)
* Make `Transform` API (e4bfb43)
* Make `flag.Getter` provide the semantics of `dereference()` (c5dfaed)
* Expose `Flags`, `PersistentFlags`, `LocalFlags`, `LocalArgs` as API (09fbb9a)
* `SetData`; make setting transform results API (2b3ee10)
* Allow decoder options to `provider.Factory` (bcc7d70)
* Expose `ErrorUnused` as option to providers (bcc7d70)
* Introduce `provider.WithServices` using basic context type (2a631d8)

### Bug fixes and improvements

* Bug fixes: expression parsing (daa8921)
* Use `option` in binding instead of internals (ae3aa84)
* Simplification to triggering before/after options (5630833)
* Remove args from command context (23db2a2)
* Remove handling of names from internal option solely to binding (6615a07)
* Clean up internals and encapsulation of `internalOption` and remove `generic` (36575b8, a9587c9, 6a2674f)
* Optimization: remove unnecessary allocations (1dd9574)
* Addresses issues of style; update staticcheck (abadd68)
* Formalization/additional test coverage (64aa7f6)
* Cleanup: remove `exprContext` (2cf7b08)
* Chores:
    * GitHub CI update (4b92a47)
    * Goreleaser configuration (b5a99e4)


## v0.4.0 (March 19, 2023)

### New Features

* Introduce `RemoveFlag`, `RemoveCommand` and initialization internal state (d9796c4)
* Provider `Factory` reflection helper (5f347fe)
* Generalize provider `Lookup`; `Registry`.`New` (37d5c63)
* Structure: extract `Decode` function as API (afb0e11)
* Porcelain table format (bbabac9)
* Export `SplitMap` as API (812291b)
* `ByteLength`, `Hex`, `Octal` (30a8595)
* `FromContext` (63a17e6)
* `Alias` action (786c966)
* Breaking changes:
    * Drop `AtTiming` (2c789f7)

### Bug fixes and improvements

* Allow implicit conversion to primitives in lookup (8a62a20)
* Improvements to decoding maps (01c129c)
* Detect `COLUMNS` var; Relocate `guessWidth` to support (4e1affe)
* Chores:
    * Remove documentation from joe-cli repo (39db584)
    * Update engineering platform (c5fa6f8)
    * Update CI to go1.19 and go1.20 (874af1b)
    * Update dependent versions (1791d42)

## v0.3.1 (February 20, 2023)

### New Features

* Allow FS as argument to `FromFilePath` (e5dc8b3)
* Introduce `TransformFunc` as API (218c806)
* Allow `PrintVersion` to be used as an initializer; add -h alias (4291c94)
* Introduce `At` (to eventually replace `AtTiming`) (5218990)

### Bug fixes and improvements

* Updates to documentation (c30d8fc)
* Improve semantics of `SetData` to make it consistent on all targets (64127e5)
* Bug fix: Avoid possible panics if context FS is unset in some places (2da44ec)
* Bug fix: Treat explicitly set empty value as false when a flag is initialized via an environment variable  (755b4e0)
* Bug fix: Use primary flag synopsis in action group on the help screen (4291c94)
* Bug fix: copy `Aliases` to command in prototype (7756b81)
* Bug fix: check `HookBefore` used at correct timing (2de5a86)
* Bug fix: Ensure context value available in the proper context (2da4d23)
* Optimizations:
    * Refactor to move context pipeline behavior into global definitions (f1bd86b)
    * Set - use binding impl (3ea1e1f)
    * Remove closure from bubble, tunnel; from actions (ec9f71b)
    * Remove non-necessary code that simplifies test setup (cc80928)
    * Use decompose in `FeatureMap` to reduce code clones (147508d)
    * Remove unecessary deferred initialization in `hooksSupport` (748b3e3)
    * Remove redundant invocation of `Pipeline` (1d3fb24)
    * Change `copy(_, false)` to `copyWithoutReparent` (f7c7931)
    * Increase test coverage (ed0d25f)
* Address various issues of style (f9b1234)

## v0.3.0 (February 15, 2023)

### New Features
* Make `CurrentApp` function API and use sync atomic value (7828191)
* Introduce `Context.Use` (e7cb5bc)
* Introduce `Hook` to allow hooks at other timings (201472d)
* `FromEnv`, `FromFilePath` to extract logic of obtaining values from env and file path (fa837c4)
* Context filters to support custom predicates (9ea8f2f, a75cade)
* License support in joe (7791369)
* Add `PrintLicense` action, template (a499cf0)
* Add `NArg` to `Prototype`, supporting args (c846efd)
* Add support for prototype to `Command` (2da5267)
* Add `ManualText` action (41ab65f)
* Templates: `Touch`, allow nil file generators (6fe8207)

### Bug fixes and improvements

* Remove `exec.Args` API (81d53fc)
* Bug fixes: context paths (7ab1177)
* Bug fixes: `CurrentApp` not being cleared (7828191)
* Tests for exit (a6b0f66)
* Simplify `Accessory` to remove formatting logic (3e976ab)
* Refactor `ExecuteSubcommand` as prototype (ca73637)
* Add -h as default alias to help version (ed9a51c)
* Simplify hooks code by using pipelines (201472d)
* Bug fix: implies requires an occurrence (44984ab)
* Consolidate formatting logic into internal support package (01b7621)
* Fix Goreleaser description of `joe` (9f254c5)
* Decouple set and make `BindingLookup` API (2113636)
* Fix: Allow `File` to use `Synopsis` convention (cb03443)
* Chores:
    * Address linter errors (b3c1875)
    * Re-generate rad stubs (bc249b1)
    * Increase code coverage in exec extension (cde87e9)

## v0.2.2 (August 15, 2022)

### New Features

* Introduce `joe`, a command line utility for generating Joe-cli commands (998cdfa, d500da1)
* Template extension (10c790d)
* Add Emoji to color extension (a1c84e0)
* Introduce FS and update File to use it (b9a8232)
* Support `TextUnmarshaler` as flag automatically (5052364)
* Introduce `SetDescription`/`SetCategory` API on context (cb6a4ca)
* Make `Description` into `interface{}` (c4ea46b)
* Introduce template binding (0839520)
* Allow `CompletionFunc`, `StandardCompletion` as action (0dba5fd)
* Add `SpaceBefore`, `SpaceAfter` as template funcs (a4487d9)
* Support hidden commands (778b880)
* NameValue file references (cfadcad)

Introduction of a variety of new APIs:

* `CurrentApp` (c9650a9)
* `Implicitly` (c0c9ebf)
* `Mutex` (03379ec)
* `TakeExceptForFlags`  (9208241)
* `Use` (0196c9f)
* `SetCompletion` (0dba5fd)
* `ValueTransform` (89e9991)
* `TransformFileReference` (89e9991)

### Bug fixes and improvements

* Increase code coverage, fixes (e76166a, e916d04, 3f68a19)
* Improvements to color extension (edb078a)
* Improvements to transforms, `EachOccurrence` (89e9991)
* Additional tests for `FileReference`: multiple files (f0eb9d7)
* Bug fixes: allow string to be used with `MustExist` (ce324dc)
* Bug fix: call underlying `Context` indirectly when used as the param in action (41aba83)
* Factor internal flags out of expression (4b80709)
* Parsing and bind prototype bug fixes (8a0e2fa)
* Chores:
    * Collapse generated output in Makefile (117edd3)
    * Update engineering platform (656582d)
    * Fix build and CI on Windows (d3adbce, be4b4f1, d81e09f)
    * Linter, go mod tidy (7d1f186)
    * Adopt go1.19 formatting and builds (866fc0b, 293b8a8)
    * Update dependent versions (6b1bfa0)
    * Makefile: Introduce coveragereport, coverage (b75586b)


## v0.2.1 (July 9, 2022)

* Completion bug fixes (d04498d)
* Build fixes on Linux (15ced0b) and CI workflow (bbcc3ab)

## v0.2.0 (July 7, 2022)

### New Features

* Initial implementation of shell completion, supporting ZSH (c4c5f6d and 9c7aa52)
* Provides initial implementation of exec (399faff) and table (70aff80, 991e2ad) extensions
* Support `Bytes` from hex as a value (9560952)

Introduction of a variety of new APIs:

* `Accessory` (7a52416)
* `Bind`, `BindContext`, `BindIndirect` (0bceae9)
* `CompletionValues` (9c7aa52)
* `EachOccurrence` (6371979)
* `Enum` (83d19a6)
* `HandleCommandNotFound` (2ba8172)
* `ImplicitCommand` (cf54f74)
* `ImpliedAction`  (1d719df)
* `Implies` (8216a9e)
* `Prototype` (d0b6271)
* `Raw` (4d346cf)
* `RawParse` (f1baa7c)
* `ReadString` and `ReadPasswordString` (1237270)
* `Root` (59a5533)
* `Sorted` (82598c2)
* `Transform`  (9560952)
* `ValidatorFunc` (2a99dc1)

Examples:

* Introduce find, git examples (c3aa52c)

### Bug fixes and improvements

* Bug fix: allow blank names in `MustExists`, `WorkingDirectory` (52de5f4)
* Bug fix: detect short equal sign usages (19ae384)
* Bug fix: return template error when template is missing (11c9cba)
* Bug fix: nested prototypes should apply in order (1f505a3)
* Fix: standalone `--no-color` flag should have unique help text (99cedf5)
* Bug fix: middleware handling when added via `Uses` doesn't nest properly (85d6ca3)
* Bug fix: improve short parsing for flag-only flags (013121b)
* Bug fix: bind pointer semantics (d3c1dc7)
* Bug fix: `RawOccurrences` with an arg (17bcb53)
* Sub-timings for `Before` pipeline (1d719df)
* Make `Append` variadic like its counterpart (dc3ccab)
* Introduce `Arg.Category` (aa17730)
* Optional setup (3600852)
* Add `Comment` to app and command (9979239)
* Rework parsing and add `RawParse` API (f1baa7c)
* Color (5680116) and provider (237d092) extension improvements
* Replace `os.Exit` with panic for improperly registered flags (c1d8a31)
* Treat arg counter default differently between flag and arg (19a58a8)
* Allow `OpenContext` convention in FS (3f723c5)
* Provide `IsBoolFlag` convention for values per package flag (ad878eb)
* Unify `Execute` and `ExecuteSubcommand` (7841447)
* Remove appContext (59a5533) and consolidate option context (13a9e26)
* Improve tests and documentation for `Optional`/`OptionalValue` (cca5d7e)
* Earlier, definite initialization of flag set; remove RTL from internals (9e319c3)
* Remove redundant call to setTiming (92f6f37)
* Drop target conventions (dfcf10e)
* Bug fix: app from context should check (afbd103)
* Parsing bug fixes (547822c)
* Tag and source annotation in color extension (348773b)
* `RemoveArg`, plus generalization of arg by index in `Seen`, `Occurrences` (db4dc30)
* Various chores (bad4c37 and ffad000)
* Encapsulate panic data (6bb4e84)
* Bug fix: hide empty flag and command categories (2b31d74)
* Templates refactoring, global context (027e00f)
* Bug fix: Accessory should use conditional sprintf (e91aae6)

## v0.1.0 (May 1, 2022)

* Initial version :sunrise:
