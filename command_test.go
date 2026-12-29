// Copyright 2025, 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/Carbonfrost/joe-cli"
	"github.com/Carbonfrost/joe-cli/internal/joe-clifakes"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"github.com/onsi/gomega/types"
)

var _ = Describe("Command", func() {

	It("sub-command invocation should not split arguments", func() {
		var t, u string
		app := &cli.App{
			Commands: []*cli.Command{
				{
					Name: "sub",
					Args: cli.Args("t", &t, "u", &u),
				},
			},
		}
		args, _ := cli.Split("app sub t,a,b u")
		_ = app.RunContext(context.Background(), args...)
		Expect(t).To(Equal("t,a,b"))
		Expect(u).To(Equal("u"))
	})

	It("implicit args has source metadata", func() {
		app := &cli.App{
			Commands: []*cli.Command{{Name: "sub"}},
		}

		ctx, _ := app.Initialize(context.Background())
		args := cli.FromContext(ctx).ContextOf("command")
		Expect(args).NotTo(BeNil())
		Expect(args.Matches(cli.Defines)).To(BeTrue())
	})

	It("allow arguments and sub-commands", func() {
		// to support pastiche, reversing previous behavior to require only sub-commands
		var t string
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name: "scope",
					NArg: cli.OptionalArg(regexp.MustCompile("^https?:").MatchString),
				},
			},
			Commands: []*cli.Command{
				{
					Name:   "sub",
					Args:   cli.Args("t", &t),
					Action: act,
				},
			},
		}
		args, _ := cli.Split("app https://example.com sub t")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())

		Expect(t).To(Equal("t"))
		Expect(act.ExecuteCallCount()).To(Equal(1))
	})

	Describe("default commands", func() {

		DescribeTableSubtree("examples", func(name string) {

			It("is present", func() {
				var cmd *cli.Command

				app := &cli.App{
					Action: func(c *cli.Context) {
						cmd, _ = c.Command().Command(name)
					},
					Commands: []*cli.Command{
						{Name: "c"},
					},
				}
				app.RunContext(context.Background(), "app")
				Expect(cmd).ToNot(BeNil())
			})

			It("is tagged", func() {
				var cmd *cli.Command

				app := &cli.App{
					Action: func(c *cli.Context) {
						cmd, _ = c.Command().Command(name)
					},
					Commands: []*cli.Command{
						{Name: "c"},
					},
				}
				app.RunContext(context.Background(), "app")
				Expect(cmd.Data).To(HaveKeyWithValue(cli.SourceAnnotation()))
			})
		},

			Entry("include version", "version"),
			Entry("include help", "help"),
		)

	})

	Describe("IsInitialized", func() {

		It("is set after initializing a command", func() {
			cmd := &cli.Command{}
			_ = cli.Initialized(cmd)
			Expect(cli.IsInitialized(cmd)).To(BeTrue())
		})

	})

	Describe("actions", func() {

		var (
			act       *joeclifakes.FakeAction
			beforeAct *joeclifakes.FakeAction

			app *cli.App
		)

		BeforeEach(func() {
			act = new(joeclifakes.FakeAction)
			beforeAct = new(joeclifakes.FakeAction)

			app = &cli.App{
				Name: "a",
				Commands: []*cli.Command{
					{
						Name:   "c",
						Action: act,
						Before: beforeAct,
						Args: []*cli.Arg{
							{
								Name: "a",
								NArg: -1,
							},
						},
					},
				},
			}

			args, _ := cli.Split("app c args args")
			app.RunContext(context.Background(), args...)
		})

		It("executes action on executing sub-command", func() {
			Expect(act.ExecuteCallCount()).To(Equal(1))
		})

		It("contains args in captured context", func() {
			captured := cli.FromContext(act.ExecuteArgsForCall(0))
			Expect(captured.Args()).To(Equal([]string{"c", "args", "args"}))
		})

		It("executes before action on executing sub-command", func() {
			Expect(beforeAct.ExecuteCallCount()).To(Equal(1))
		})

		It("obtains context path", func() {
			captured := cli.FromContext(act.ExecuteArgsForCall(0))
			Expect(captured.Path().IsCommand()).To(BeTrue())
			Expect(captured.Path().Last()).To(Equal("c"))
			Expect(captured.Path().String()).To(Equal("a c"))
		})
	})

	DescribeTable("initializers", func(act cli.Action, expected types.GomegaMatcher) {
		app := &cli.App{
			Name: "a",
			Commands: []*cli.Command{
				{
					Name: "c",
					Uses: act,
					Args: []*cli.Arg{
						{
							Name: "a",
							NArg: -1,
						},
					},
				},
			},
		}

		args, _ := cli.Split("app c args args")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		cmd, ok := app.Command("c")
		Expect(ok).To(BeTrue())
		Expect(cmd).To(PointTo(expected))
	},
		Entry(
			"Category",
			cli.Category("abc"),
			MatchFields(IgnoreExtras, Fields{"Category": Equal("abc")}),
		),
		Entry(
			"Alias",
			cli.Alias("abc"),
			MatchFields(IgnoreExtras, Fields{"Aliases": Equal([]string{"abc"})}),
		),
		Entry(
			"ManualText",
			cli.ManualText("abc"),
			MatchFields(IgnoreExtras, Fields{"ManualText": Equal("abc")}),
		),
		Entry(
			"HelpText",
			cli.HelpText("abc"),
			MatchFields(IgnoreExtras, Fields{"HelpText": Equal("abc")}),
		),
		Entry(
			"UsageText",
			cli.UsageText("abc"),
			MatchFields(IgnoreExtras, Fields{"UsageText": Equal("abc")}),
		),
		Entry(
			"Description",
			cli.Description("abc"),
			MatchFields(IgnoreExtras, Fields{"Description": Equal("abc")}),
		),
	)

	Describe("visibility", func() {
		DescribeTable("examples", func(cmd *cli.Command, finder string, visibleExpected bool) {
			var found any
			app := &cli.App{
				Commands: []*cli.Command{cmd},
				Action: func(c *cli.Context) {
					parent, _ := c.FindTarget(strings.Fields("app " + finder))
					found = parent.Target()
				},
				Name: "app",
			}
			args, _ := cli.Split("app")
			err := app.RunContext(context.Background(), args...)
			Expect(err).NotTo(HaveOccurred())
			Expect(cli.IsVisible(found)).To(Equal(visibleExpected))
		},
			Entry("nominal", &cli.Command{Name: "visible"}, "visible", true),
			Entry("visible", &cli.Command{Name: "visible", Options: cli.Visible}, "visible", true),
			Entry("implicitly hidden by name", &cli.Command{Name: "_hidden"}, "_hidden", false),
			Entry("disable implicitly hidden behavior (self)", &cli.Command{Name: "_hidden", Options: cli.DisableAutoVisibility}, "_hidden", true),
			Entry("disable implicitly hidden behavior of a command (parent)", &cli.Command{
				Name:    "parent",
				Options: cli.DisableAutoVisibility,
				Subcommands: []*cli.Command{
					{Name: "_hidden"},
				},
			}, "parent _hidden", true),
			Entry("disable implicitly hidden behavior of a flag (parent)", &cli.Command{
				Name:    "parent",
				Options: cli.DisableAutoVisibility,
				Flags: []*cli.Flag{
					{Name: "_hidden"},
				},
			}, "parent -_hidden", true),
			Entry("explicitly made visible implicitly hidden behavior", &cli.Command{Name: "_hidden", Options: cli.Visible}, "_hidden", true),
			Entry("hidden wins over visible", &cli.Command{Name: "hidden", Options: cli.Hidden | cli.Visible}, "hidden", false),
		)
	})

	Describe("SkipFlagParsing", func() {

		It("disables parsing of flags", func() {
			act := new(joeclifakes.FakeAction)
			app := &cli.App{
				Name:    "app",
				Options: cli.SkipFlagParsing,
				Action:  act,
				Args: []*cli.Arg{
					{
						Name: "args",
						NArg: -1,
					},
				},
			}

			err := app.RunContext(context.Background(), []string{"app", "-a", "-b"}...)
			Expect(err).NotTo(HaveOccurred())
			captured := cli.FromContext(act.ExecuteArgsForCall(0))

			Expect(captured.List("args")).To(Equal([]string{"-a", "-b"}))
		})

	})

	Describe("ParseUnknownFlagsAsArgs", func() {

		DescribeTable("examples", func(args string, argCounter int, expected map[string]types.GomegaMatcher) {
			act := new(joeclifakes.FakeAction)
			app := &cli.App{
				Name:    "app",
				Options: cli.ParseUnknownFlagsAsArgs,
				Action:  act,
				Args: []*cli.Arg{
					{
						Name:  "args",
						NArg:  argCounter,
						Value: cli.List(),
					},
				},
				Flags: []*cli.Flag{
					{Name: "long", Value: new(bool)},
					{Name: "f", Value: new(bool)},
					{Name: "g", Value: new(bool)},
				},
			}

			arguments, _ := cli.Split(args)
			err := app.RunContext(context.Background(), arguments...)
			Expect(err).NotTo(HaveOccurred())
			captured := cli.FromContext(act.ExecuteArgsForCall(0))

			for k, v := range expected {
				Expect(captured.Value(k)).To(v)
			}
		},
			Entry("TakeUntilNextFlag", "app --unknown --long", cli.TakeUntilNextFlag, map[string]types.GomegaMatcher{
				"args": Equal([]string{"--unknown"}),
				"long": BeTrue(),
			}),
			Entry("TakeRemaining", "app --unknown --long --other", cli.TakeRemaining, map[string]types.GomegaMatcher{
				"args": Equal([]string{"--unknown", "--long", "--other"}),
				"long": BeFalse(),
			}),
			Entry("TakeExceptForFlags", "app --unknown --long --other", cli.TakeExceptForFlags, map[string]types.GomegaMatcher{
				"args": Equal([]string{"--unknown", "--other"}),
				"long": BeTrue(),
			}),

			Entry("TakeUntilNextFlag - short", "app -x -f", cli.TakeUntilNextFlag, map[string]types.GomegaMatcher{
				"args": Equal([]string{"-x"}),
				"f":    BeTrue(),
			}),
			Entry("TakeRemaining - short", "app -x -f -y", cli.TakeRemaining, map[string]types.GomegaMatcher{
				"args": Equal([]string{"-x", "-f", "-y"}),
				"long": BeFalse(),
			}),
			Entry("TakeExceptForFlags - short", "app -x -f -y", cli.TakeExceptForFlags, map[string]types.GomegaMatcher{
				"args": Equal([]string{"-x", "-y"}),
				"f":    BeTrue(),
			}),

			Entry("run-in flags", "app -xfg", cli.TakeUntilNextFlag, map[string]types.GomegaMatcher{
				"args": Equal([]string{"-xfg"}),
				"f":    BeFalse(),
				"g":    BeFalse(),
			}),
		)

		It("treats run-in flags as error when ambiguous", func() {
			act := new(joeclifakes.FakeAction)
			app := &cli.App{
				Name:    "app",
				Options: cli.ParseUnknownFlagsAsArgs,
				Action:  act,
				Args: []*cli.Arg{
					{
						Name:  "args",
						NArg:  cli.TakeUntilNextFlag,
						Value: cli.List(),
					},
				},
				Flags: []*cli.Flag{
					{Name: "f", Value: new(bool)},
					{Name: "g", Value: new(bool)},
				},
			}

			// This is treated as an error because even though -x is not defined, earlier flags
			// -f and -g are
			arguments, _ := cli.Split("app -fgx")
			err := app.RunContext(context.Background(), arguments...)
			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError("unknown option: -x"))
		})
	})

	Describe("DisallowFlagsAfterArgs", func() {
		DescribeTable("causes flags after args error", func(arguments string) {
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name:    "whitespace",
						Aliases: []string{"w"},
					},
				},
				Args: []*cli.Arg{
					{
						Name: "items",
						NArg: -2,
					},
				},
				Options: cli.DisallowFlagsAfterArgs,
			}
			args, _ := cli.Split(arguments)
			err := app.RunContext(context.Background(), args...)
			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError(MatchRegexp("can't use -.+ after arguments")))
		},
			Entry("short", "app arg -w"),
			Entry("long", "app arg --whitespace"),
		)
	})

	Describe("RightToLeft", func() {

		It("propagates errors on implicitly skipped arguments", func() {
			// If the arg counter actually enforces an error (on the Done() call),
			// then this error should be available
			counter := new(joeclifakes.FakeArgCounter)
			counter.DoneReturnsOnCall(0, fmt.Errorf("done error"))
			app := &cli.App{
				Name:    "app",
				Options: cli.RightToLeft,
				Args: []*cli.Arg{
					{
						Name: "a", NArg: counter, Value: cli.List(),
					},
					{
						Name: "r", NArg: 1, Value: cli.List(),
					},
				},
			}

			args, _ := cli.Split("app one")
			err := app.RunContext(context.Background(), args...)
			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError("done error"))
			Expect(counter.DoneCallCount()).To(Equal(1))
		})

		DescribeTable("examples", func(options []*cli.Arg, arguments string, expected []string) {
			act := new(joeclifakes.FakeAction)
			app := &cli.App{
				Name:    "app",
				Options: cli.RightToLeft,
				Action:  act,
				Args:    options,
			}

			args, _ := cli.Split("app " + arguments)
			err := app.RunContext(context.Background(), args...)
			Expect(err).NotTo(HaveOccurred())
			captured := cli.FromContext(act.ExecuteArgsForCall(0))

			actual := func() []string {
				res := []string{}
				for _, v := range captured.Values() {
					res = append(res, strings.Trim(fmt.Sprint(v), "[]"))
				}
				return res
			}()

			Expect(actual).To(Equal(expected))
		},
			Entry("fill remaining first", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: 1, Value: cli.List(),
				},
			}, "1", []string{"", "1"}),

			Entry("fill remaining first 2", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "b", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: 1, Value: cli.List(),
				},
			}, "1", []string{"", "", "1"}),

			Entry("fill remaining first 3", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "b", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: 1, Value: cli.List(),
				},
			}, "1 2", []string{"", "1", "2"}),

			Entry("fill remaining first 3", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "b", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: 1, Value: cli.List(),
				},
			}, "1 2 3", []string{"1", "2", "3"}),

			Entry("fill list remaining first", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: -1, Value: cli.List(),
				},
			}, "1", []string{"", "1"}),

			Entry("fill list remaining first 2", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "b", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: -1, Value: cli.List(),
				},
			}, "1", []string{"", "", "1"}),

			Entry("fill list remaining first 3", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "b", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: -1, Value: cli.List(),
				},
			}, "1 2", []string{"", "1", "2"}),

			Entry("minimum requirement met", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: -1, Value: cli.List(),
				},
			}, "1 2", []string{"1", "2"}),

			Entry("minimum requirement met excess", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "r", NArg: -1, Value: cli.List(),
				},
			}, "1 2 3", []string{"1", "2 3"}),

			Entry("discrete counts", []*cli.Arg{
				{
					Name: "a", NArg: 0, Value: cli.List(),
				},
				{
					Name: "b", NArg: 2, Value: cli.List(),
				},
				{
					Name: "r", NArg: -1, Value: cli.List(),
				},
			}, "1 2 3", []string{"", "1 2", "3"}),
		)
	})

	Describe("Synopsis", func() {

		DescribeTable("examples",
			func(cmd *cli.Command, expected string) {
				cli.Initialized(cmd)

				// Normalize strings so that we can visualize non-breaking spaces
				Expect(cmd.Synopsis()).To(WithTransform(normalizeWS, Equal(normalizeWS(expected))))
			},
			Entry(
				"combine and sort boolean short flags",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "t", Value: cli.Bool()},
						{Name: "s", Value: cli.Bool()},
						{Name: "g", Value: cli.Bool()},
						{Name: "h", Value: cli.Bool()},
						{Name: "o", Value: cli.Bool()},
					},
					Name: "cmd",
				},
				"cmd [-ghost]",
			),
			Entry(
				"use long name with value",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "tan", Aliases: []string{"a"}, Value: cli.String()},
						{Name: "h", Aliases: []string{"cos"}, Value: cli.String()},
					},
					Name: "cmd",
				},
				"cmd [--tan=STRING] [--cos=STRING]",
			),
			Entry(
				"flags and args",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "t", Value: cli.Bool()},
					},
					Args: []*cli.Arg{
						{Name: "arg", NArg: 1},
					},
					Name: "cmd",
				},
				"cmd [-t] <arg>",
			),
			Entry(
				"optional arguments",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "arg"},
					},
					Name: "cmd",
				},
				"cmd [<arg>]",
			),
			Entry(
				"right-to-left arguments",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a"},
						{Name: "b"},
					},
					Options: cli.RightToLeft,
					Name:    "cmd",
				},
				"cmd [[<a>] <b>]",
			),
			Entry(
				"right-to-left arguments non-optional",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", NArg: 1},
						{Name: "b"},
						{Name: "c"},
					},
					Options: cli.RightToLeft,
					Name:    "cmd",
				},
				"cmd <a> [[<b>] <c>]",
			),
			Entry(
				"Required arg",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", Options: cli.Required},
					},
					Name: "cmd",
				},
				"cmd <a>",
			),
			Entry(
				"Required arg taking remaining",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", Options: cli.Required, NArg: cli.TakeRemaining},
					},
					Name: "cmd",
				},
				"cmd <a>...",
			),
			Entry(
				"Required arg using counter",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", Options: cli.Required, NArg: cli.OptionalArg(nil)},
					},
					Name: "cmd",
				},
				"cmd <a>",
			),
			Entry(
				"Required then optional",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", Options: cli.Required},
						{Name: "b"},
					},
					Name: "cmd",
				},
				"cmd <a> [<b>]",
			),
			Entry(
				"optional then Required keeps order",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a"},
						{Name: "b", Options: cli.Required},
					},
					Name: "cmd",
				},
				"cmd [<a>] <b>",
			),
			Entry(
				"optional then counted keeps order",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a"},
						{Name: "b", NArg: 1},
					},
					Name: "cmd",
				},
				"cmd [<a>] <b>",
			),
			Entry(
				"right-to-left all Required",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", Options: cli.Required},
						{Name: "b", Options: cli.Required},
					},
					Options: cli.RightToLeft,
					Name:    "cmd",
				},
				"cmd <a> <b>",
			),
			Entry(
				"right-to-left all counted",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", NArg: 1},
						{Name: "b", NArg: 1},
					},
					Options: cli.RightToLeft,
					Name:    "cmd",
				},
				"cmd <a> <b>",
			),
			Entry(
				"right-to-left optional then Required",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a"},
						{Name: "b"},
						{Name: "c", Options: cli.Required},
					},
					Options: cli.RightToLeft,
					Name:    "cmd",
				},
				"cmd [[<a>] <b>] <c>",
			),
			Entry(
				"right-to-left optional between Required",
				&cli.Command{
					Args: []*cli.Arg{
						{Name: "a", Options: cli.Required},
						{Name: "b"},
						{Name: "c", Options: cli.Required},
					},
					Options: cli.RightToLeft,
					Name:    "cmd",
				},
				"cmd <a> [<b>] <c>",
			),
			Entry(
				"synopsis category condenses flags",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "t", Value: cli.Bool()},
						{Name: "timeout", Value: cli.Duration(), Uses: cli.SynopsisCategory("http-client")},
						{Name: "user-agent", Value: cli.String(), Uses: cli.SynopsisCategory("http-client")},
					},
					Name: "cmd",
				},
				"cmd [-t] {&nbsp;http-client-flags&nbsp;}",
			),
			Entry(
				"synopsis categories are sorted and listed last",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "timeout", Value: cli.Duration(), Uses: cli.SynopsisCategory("http-client")},
						{Name: "tan", Value: cli.String()},
						{Name: "verbose", Value: cli.Bool(), Uses: cli.SynopsisCategory("diagnostics")},
					},
					Name: "cmd",
				},
				"cmd [--tan=STRING] {&nbsp;diagnostics-flags&nbsp;} {&nbsp;http-client-flags&nbsp;}",
			),
			Entry(
				"hidden flags don't contribute a synopsis category",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "tan", Value: cli.String()},
						{
							Name:    "timeout",
							Value:   cli.Duration(),
							Options: cli.Hidden,
							Uses:    cli.SynopsisCategory("http-client"),
						},
					},
					Name: "cmd",
				},
				"cmd [--tan=STRING]",
			),
			Entry(
				"DisableSynopsisCategories displays flags individually",
				&cli.Command{
					Flags: []*cli.Flag{
						{Name: "timeout", Value: cli.Duration(), Uses: cli.SynopsisCategory("http-client")},
						{Name: "user-agent", Value: cli.String(), Uses: cli.SynopsisCategory("http-client")},
					},
					Options: cli.DisableSynopsisCategories,
					Name:    "cmd",
				},
				"cmd [--timeout=DURATION] [--user-agent=STRING]",
			),
		)

	})

	Describe("Synopses", func() {

		DescribeTable("examples",
			func(cmd *cli.Command, expected ...string) {
				cli.Initialized(cmd)

				actual := make([]string, 0, len(expected))
				for _, s := range cmd.Synopses() {
					actual = append(actual, normalizeWS(s))
				}
				for i := range expected {
					expected[i] = normalizeWS(expected[i])
				}
				Expect(actual).To(Equal(expected))
			},
			Entry(
				"one synopsis by default",
				&cli.Command{
					Name:        "cmd",
					Subcommands: []*cli.Command{{Name: "add"}},
				},
				"cmd <command> [<args>]...",
			),
			Entry(
				"one synopsis without sub-commands",
				&cli.Command{
					Name:    "cmd",
					Flags:   []*cli.Flag{{Name: "v", Value: cli.Bool()}},
					Options: cli.ExpandSubcommandSynopses,
				},
				"cmd [-v]",
			),
			Entry(
				"one synopsis for each sub-command",
				&cli.Command{
					Name:    "cmd",
					Options: cli.ExpandSubcommandSynopses,
					Flags:   []*cli.Flag{{Name: "v", Value: cli.Bool()}},
					Subcommands: []*cli.Command{
						{
							Name:  "add",
							Flags: []*cli.Flag{{Name: "n", Value: cli.Bool()}},
							Args:  []*cli.Arg{{Name: "name", NArg: 1}, {Name: "url", NArg: 1}},
						},
						{Name: "remove", Args: []*cli.Arg{{Name: "name", NArg: 1}}},
					},
				},
				"cmd [-v] add [-n] <name> <url>",
				"cmd [-v] remove <name>",
			),
			Entry(
				"leaves out hidden sub-commands",
				&cli.Command{
					Name:    "cmd",
					Options: cli.ExpandSubcommandSynopses,
					Subcommands: []*cli.Command{
						{Name: "add"},
						{Name: "secret", Options: cli.Hidden},
					},
				},
				"cmd add",
			),
		)

		It("leaves out the implicit help and version commands", func() {
			app := &cli.App{
				Name:    "app",
				Options: cli.ExpandSubcommandSynopses,
				Commands: []*cli.Command{
					{Name: "add"},
				},
			}
			ctx, _ := app.Initialize(context.Background())

			Expect(cli.FromContext(ctx).Command().Synopses()).To(Equal([]string{
				"app add",
				"app {--help | --version}",
			}))
		})
	})

	Describe("naming", func() {

		It("implicitly names args", func() {
			app := &cli.App{
				Args: []*cli.Arg{
					{},
				},
			}

			_, _ = app.Initialize(context.Background())
			Expect(app.Args[0].Name).To(Equal("_1"))
		})

		It("implicitly names app", func() {
			app := &cli.App{}

			_ = app.RunContext(context.Background(), "app")
			Expect(app.Name).NotTo(BeEmpty())
		})

		var addChild = func(option any) cli.Action {
			return cli.Add(option)
		}

		var (
			beInvalid = MatchError(ContainSubstring("not a valid name"))
		)

		DescribeTable("errors", func(option any, expected types.GomegaMatcher) {
			app := &cli.App{
				Flags: []*cli.Flag{
					{Name: "inuse", Aliases: []string{"alsoinuse"}},
				},
				Args: []*cli.Arg{
					{Name: "arg"},
				},
				Commands: []*cli.Command{
					{Name: "command", Aliases: []string{"alias"}},
				},
				Uses: addChild(option),
			}

			_, err := app.Initialize(context.Background())
			Expect(err).To(expected)
		},
			Entry(
				"no flag name",
				&cli.Flag{},
				MatchError(ContainSubstring("flag at index #1 must have a name"))),
			Entry(
				"no command name",
				&cli.Command{},
				MatchError(ContainSubstring("command at index #1 must have a name"))),
			Entry(
				"duplicate flag name",
				&cli.Flag{Name: "inuse"},
				MatchError(ContainSubstring(`duplicate name used: "inuse"`))),
			Entry(
				"duplicate arg name",
				&cli.Arg{Name: "arg"},
				MatchError(ContainSubstring(`duplicate name used: "arg"`))),
			Entry(
				"duplicate command name",
				&cli.Command{Name: "command"},
				MatchError(ContainSubstring(`duplicate name used: "command"`))),
			Entry(
				"arg duplicates flag name",
				&cli.Arg{Name: "inuse"},
				MatchError(ContainSubstring(`duplicate name used: "inuse"`))),
			Entry(
				"arg duplicates flag alias",
				&cli.Arg{Name: "alsoinuse"},
				MatchError(ContainSubstring(`duplicate name used: "alsoinuse"`))),
			Entry(
				"flag duplicates flag alias",
				&cli.Flag{Name: "alsoinuse"},
				MatchError(ContainSubstring(`duplicate name used: "alsoinuse"`))),
			Entry(
				"command duplicates command alias",
				&cli.Command{Name: "alias"},
				MatchError(ContainSubstring(`duplicate name used: "alias"`))),

			Entry("flag with dashes", &cli.Flag{Name: "flag-dash"}, Succeed()),
			Entry("flag with underscores", &cli.Flag{Name: "flag_under"}, Succeed()),
			Entry("flag with numeric", &cli.Flag{Name: "123"}, Succeed()),
			Entry("flag with special char @", &cli.Flag{Name: "@"}, Succeed()),
			Entry("flag with special char #", &cli.Flag{Name: "#"}, Succeed()),
			Entry("flag with special char *", &cli.Flag{Name: "*"}, Succeed()),
			Entry("flag with special char +", &cli.Flag{Name: "+"}, Succeed()),
			Entry("flag with special char :", &cli.Flag{Name: ":"}, Succeed()),
			Entry("flag with spaces", &cli.Flag{Name: "flag name with spaces"}, beInvalid),
			Entry("flag with invalid char", &cli.Flag{Name: "flag&flag"}, beInvalid),
			Entry("flag with invalid alias char", &cli.Flag{Name: "r", Aliases: []string{"flag&flag"}}, beInvalid),
		)
	})

	Describe("parsing", func() {

		Describe("mistyped long flag name", func() {

			var run = func(options cli.Option) error {
				app := &cli.App{
					Name: "app",
					Flags: []*cli.Flag{
						{Name: "f", Value: new(bool)},
						{Name: "bar", Value: new(bool)},
					},
					Options: options,
				}

				arguments, _ := cli.Split("app -bar")
				return app.RunContext(context.Background(), arguments...)
			}
			It("suggests mistyped long flag name", func() {
				err := run(cli.None)
				Expect(err).To(MatchError(ContainSubstring("`--bar' (with two dashes)")))
			})

			It("can be disabled with DisableSuggestions", func() {
				err := run(cli.DisableSuggestions)

				// It's inconsistent with the command handler, but Suggestions are always
				// populated in the ParseError but they aren't rendered into the error when DisableSuggestions
				// is set
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(Equal("unknown option: -b"))
			})

		})
	})

})

var _ = Describe("HandleCommandNotFound", func() {

	Context("when a default handler is specified", func() {

		var (
			fn        func(*cli.Context, error) (*cli.Command, error)
			err       error
			arguments string = "app unknown --flag --option 3"

			existsAct *joeclifakes.FakeAction
		)

		JustBeforeEach(func() {
			existsAct = new(joeclifakes.FakeAction)
			app := &cli.App{
				Name: "app",
				Uses: cli.HandleCommandNotFound(fn),
				Commands: []*cli.Command{
					{
						Name:   "exists",
						Action: existsAct,
						Flags: []*cli.Flag{
							{
								Name:  "flag",
								Value: new(bool),
							},
							{
								Name: "option",
							},
						},
					},
				},
				Stderr: io.Discard,
			}

			args, _ := cli.Split(arguments)
			err = app.RunContext(context.Background(), args...)
		})

		Context("when func specifies an existing command", func() {

			BeforeEach(func() {
				fn = func(c *cli.Context, _ error) (*cli.Command, error) {
					cmd, _ := c.Command().Command("exists")
					return cmd, nil
				}
			})

			It("invokes selected command", func() {
				Expect(existsAct.ExecuteCallCount()).To(Equal(1))

				captured := cli.FromContext(existsAct.ExecuteArgsForCall(0))
				Expect(captured.Args()).To(Equal([]string{"unknown", "--flag", "--option", "3"}))
			})

			It("uses the default command handler to locate other commands", func() {
				Expect(err).NotTo(HaveOccurred())
			})
		})
	})

	It("composes function call", func() {
		var fn1Called, fn2Called bool
		fn1 := func(*cli.Context, error) (*cli.Command, error) {
			fn1Called = true
			return nil, nil
		}
		fn2 := func(*cli.Context, error) (*cli.Command, error) {
			fn2Called = true
			return nil, nil
		}

		app := cli.App{
			Commands: []*cli.Command{
				{Name: "exists"},
			},
			Uses: cli.Pipeline(
				cli.HandleCommandNotFound(fn1),
				cli.HandleCommandNotFound(fn2),
			),
			Stderr: io.Discard,
		}

		args, _ := cli.Split("app unknown")
		_ = app.RunContext(context.Background(), args...)
		Expect(fn1Called).To(BeTrue())
		Expect(fn2Called).To(BeTrue())
	})

	It("inherits behavior from containing sub-command", func() {
		var inheritedCalled bool
		inheritedFn := func(*cli.Context, error) (*cli.Command, error) {
			inheritedCalled = true
			return nil, nil
		}

		app := cli.App{
			Commands: []*cli.Command{
				{
					Name: "sub",
					Subcommands: []*cli.Command{
						{Name: "dom"},
					},
				},
			},
			Uses: cli.Pipeline(
				cli.HandleCommandNotFound(inheritedFn),
			),
			Stderr: io.Discard,
		}

		args, _ := cli.Split("app sub unknown")
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(HaveOccurred())
		Expect(inheritedCalled).To(BeTrue())
	})

	It("resets behavior when set to nil", func() {
		var fnCalled bool
		fn := func(*cli.Context, error) (*cli.Command, error) {
			fnCalled = true
			return nil, nil
		}

		app := cli.App{
			Commands: []*cli.Command{
				{
					Name: "sub",
				},
			},
			Uses: cli.Pipeline(
				cli.HandleCommandNotFound(fn),
				cli.HandleCommandNotFound(nil), // Should reset handling to default
			),
			Stderr: io.Discard,
		}

		args, _ := cli.Split("app rex")
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(HaveOccurred())
		Expect(fnCalled).To(BeFalse())
	})

	It("resets inherited behavior when set to nil", func() {
		var inheritedCalled bool
		inheritedFn := func(*cli.Context, error) (*cli.Command, error) {
			inheritedCalled = true
			return nil, nil
		}

		app := cli.App{
			Commands: []*cli.Command{
				{
					Name: "sub",
					Subcommands: []*cli.Command{
						{Name: "dom"},
					},
					Uses: cli.Pipeline(
						cli.HandleCommandNotFound(nil),
					),
				},
			},
			Uses: cli.Pipeline(
				cli.HandleCommandNotFound(inheritedFn),
			),
			Stderr: io.Discard,
		}

		args, _ := cli.Split("app sub unknown")
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(HaveOccurred())
		Expect(inheritedCalled).To(BeFalse())
		Expect(err).To(MatchError(`"unknown" is not a command`))
	})

})

var _ = Describe("HandleOptionError", func() {
	type calledWith struct {
		ctx *cli.Context
		err error
	}

	var runApp = func() ([]calledWith, error) {
		var actual []calledWith
		app := cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "e", Action: fmt.Errorf("e error")},
				{Name: "f", Action: fmt.Errorf("f error")},
			},
			Uses: cli.HandleOptionError(func(ctx *cli.Context, err error) error {
				actual = append(actual, calledWith{ctx, err})
				return nil
			}),
			Stderr: io.Discard,
		}
		args, _ := cli.Split("app -e _ -f _")
		err := app.RunContext(context.Background(), args...)
		return actual, err
	}

	It("filter on each option and error", func() {
		actual, _ := runApp()
		Expect(len(actual)).To(BeNumerically(">=", 2))
		Expect(actual[0].ctx.Name()).To(Equal("-e"))
		Expect(actual[0].err).To(MatchError("e error"))
		Expect(actual[1].ctx.Name()).To(Equal("-f"))
		Expect(actual[1].err).To(MatchError("f error"))
	})

	It("called last with the command itself", func() {
		actual, _ := runApp()

		last := actual[len(actual)-1]
		Expect(last.ctx.Name()).To(Equal("app"))
		Expect(last.err).To(BeNil())
	})

	It("composes function call", func() {
		var called []string
		fn1 := func(*cli.Context, error) error {
			called = append(called, "fn1")
			return nil
		}
		fn2 := func(*cli.Context, error) error {
			called = append(called, "fn2")
			return nil
		}

		app := cli.App{
			Flags: []*cli.Flag{
				{Name: "e", Action: fmt.Errorf("e error")},
				{Name: "f", Action: fmt.Errorf("f error")},
			},
			Uses: cli.Pipeline(
				cli.HandleOptionError(fn1),
				cli.HandleOptionError(fn2),
			),
			Stderr: io.Discard,
		}

		args, _ := cli.Split("app -e _ -f _")
		_ = app.RunContext(context.Background(), args...)

		// It gets called once for each flag and then for the command itself
		Expect(called).To(ConsistOf("fn2", "fn1", "fn2", "fn1", "fn2", "fn1"))
	})

})

var _ = Describe("ImplicitCommand", func() {

	It("invokes with the correct arguments", func() {
		act := new(joeclifakes.FakeAction)
		app := cli.App{
			Commands: []*cli.Command{
				{
					Name: "exec",
					Args: []*cli.Arg{
						{
							Name:  "cmd",
							NArg:  1,
							Value: new(string),
						},
						{
							Name:  "args",
							NArg:  cli.TakeUntilNextFlag,
							Value: new([]string),
						},
					},
					Flags: []*cli.Flag{
						{
							Name:  "f",
							Value: new(bool),
						},
					},
					Action: act,
				},
			},
			Uses: cli.ImplicitCommand("exec"),
		}

		args, _ := cli.Split("app tail /var/output/logs -f")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(act.ExecuteCallCount()).To(Equal(1))

		captured := cli.FromContext(act.ExecuteArgsForCall(0))
		Expect(captured.Args()).To(Equal([]string{"exec", "tail", "/var/output/logs", "-f"}))
		Expect(app.Commands[0].Args[0].Value).To(PointTo(Equal("tail")))
		Expect(app.Commands[0].Args[1].Value).To(PointTo(Equal([]string{"/var/output/logs"})))
		Expect(app.Commands[0].Flags[0].Value).To(PointTo(BeTrue()))
	})

	It("returns original error on missing implicit command", func() {
		act := new(joeclifakes.FakeAction)
		app := cli.App{
			Commands: []*cli.Command{
				{
					Name:   "cmd",
					Action: act,
				},
			},
			Uses: cli.ImplicitCommand("missing"), // doesn't exist either
		}

		args, _ := cli.Split("app tail /var/output/logs -f")
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(MatchError(`"tail" is not a command`))
	})
})

var _ = Describe("ExpandCommand", func() {

	var (
		act    *joeclifakes.FakeAction
		newApp = func(expand func(*cli.Context, string) ([]string, bool)) *cli.App {
			return &cli.App{
				Name: "app",
				Commands: []*cli.Command{
					{
						Name:  "checkout",
						Flags: []*cli.Flag{{Name: "force", Value: new(bool)}, {Name: "b", Value: new(string)}},
						Args:  []*cli.Arg{{Name: "branch", Value: new(string)}},
						Action: func(c context.Context) error {
							return act.Execute(c)
						},
					},
				},
				Uses: cli.ExpandCommand(expand),
			}
		}
	)

	BeforeEach(func() {
		act = new(joeclifakes.FakeAction)
	})

	aliases := func(_ *cli.Context, name string) ([]string, bool) {
		switch name {
		case "co":
			return []string{"checkout"}, true
		case "cof":
			return []string{"checkout", "--force"}, true
		case "missing":
			return []string{"nothing"}, true
		}
		return nil, false
	}

	It("runs the replacement with the rest of the arguments", func() {
		app := newApp(aliases)
		Expect(app.RunContext(context.Background(), "app", "co", "main")).To(Succeed())
		Expect(act.ExecuteCallCount()).To(Equal(1))
		Expect(app.Commands[0].Args[0].Value).To(PointTo(Equal("main")))
	})

	It("replaces the name with flags too", func() {
		app := newApp(aliases)
		Expect(app.RunContext(context.Background(), "app", "cof", "-b", "x", "main")).To(Succeed())
		Expect(app.Commands[0].Flags[0].Value).To(PointTo(BeTrue()))
		Expect(app.Commands[0].Flags[1].Value).To(PointTo(Equal("x")))
		Expect(app.Commands[0].Args[0].Value).To(PointTo(Equal("main")))
	})

	It("doesn't expand a command that exists", func() {
		called := false
		app := newApp(func(*cli.Context, string) ([]string, bool) {
			called = true
			return nil, false
		})
		Expect(app.RunContext(context.Background(), "app", "checkout")).To(Succeed())
		Expect(called).To(BeFalse())
	})

	It("returns the original error when the function doesn't handle the name", func() {
		app := newApp(aliases)
		err := app.RunContext(context.Background(), "app", "other")
		Expect(err).To(MatchError(`"other" is not a command`))
	})

	It("returns the original error when the replacement is not a command", func() {
		app := newApp(aliases)
		err := app.RunContext(context.Background(), "app", "missing")
		Expect(err).To(MatchError(`"missing" is not a command`))
		Expect(act.ExecuteCallCount()).To(Equal(0))
	})

	It("is not expanded again", func() {
		app := newApp(func(_ *cli.Context, _ string) ([]string, bool) {
			return []string{"co"}, true // an alias of an alias
		})
		err := app.RunContext(context.Background(), "app", "x")
		Expect(err).To(MatchError(ContainSubstring(`"x" is not a command`)))
	})

	It("is the only handler that runs a command when it runs one", func() {
		exec := new(joeclifakes.FakeAction)
		app := newApp(aliases)
		app.Commands = append(app.Commands, &cli.Command{
			Name:   "exec",
			Args:   []*cli.Arg{{Name: "cmd", NArg: cli.TakeRemaining, Value: new([]string)}},
			Action: exec,
		})
		app.Uses = cli.Pipeline(
			cli.ImplicitCommand("exec"),
			cli.ExpandCommand(aliases), // the last one registered is consulted first
		)

		Expect(app.RunContext(context.Background(), "app", "co", "main")).To(Succeed())
		Expect(act.ExecuteCallCount()).To(Equal(1))
		Expect(exec.ExecuteCallCount()).To(Equal(0))
	})

	It("consults the other handlers when it doesn't handle the name", func() {
		app := newApp(aliases)
		app.Uses = cli.Pipeline(
			cli.ImplicitCommand("checkout"),
			cli.ExpandCommand(aliases),
		)
		Expect(app.RunContext(context.Background(), "app", "main")).To(Succeed())
		Expect(app.Commands[0].Args[0].Value).To(PointTo(Equal("main")))
	})
})

var _ = Describe("SuggestCommand", func() {

	var newApp = func(opts cli.Option) (*cli.App, *bytes.Buffer) {
		var stderr bytes.Buffer
		app := &cli.App{
			Name:    "app",
			Options: opts,
			Commands: []*cli.Command{
				{Name: "status"},
				{Name: "stash"},
				{Name: "checkout"},
			},
			Stderr: &stderr,
		}
		return app, &stderr
	}

	DescribeTable("default behavior examples", func(arguments string, expected types.GomegaMatcher) {
		app, _ := newApp(cli.None)
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)

		pe := err.(*cli.ParseError)

		Expect(pe).To(expected)
	},

		// "stash" (distance 2) is more similar than "status" (distance 3)
		Entry("by similarity then name", "app stab", HaveField("Suggestions", []string{"stash", "status"})),
		Entry("displays the suggestions", "app stat", MatchError("\"stat\" is not a command\nDid you mean?\n\tstash\n\tstatus")),
		Entry("no suggestions", "app totally-different", MatchError("\"totally-different\" is not a command")),
	)

	It("can be disabled with DisableSuggestions", func() {
		app, _ := newApp(cli.DisableSuggestions)
		args, _ := cli.Split("app stat")
		err := app.RunContext(context.Background(), args...)

		Expect(err).To(HaveOccurred())
		pe := err.(*cli.ParseError)
		Expect(pe.Suggestions).To(BeEmpty())
		Expect(err.Error()).To(Equal("\"stat\" is not a command"))
	})

	It("defers to a handler that resolves a command", func() {
		var act = new(joeclifakes.FakeAction)
		var stderr bytes.Buffer
		app := &cli.App{
			Name: "app",
			Commands: []*cli.Command{
				{Name: "status", Action: act},
			},
			Uses: cli.HandleCommandNotFound(func(c *cli.Context, _ error) (*cli.Command, error) {
				cmd, _ := c.Command().Command("status")
				return cmd, nil
			}),
			Stderr: &stderr,
		}

		args, _ := cli.Split("app stat")
		err := app.RunContext(context.Background(), args...)

		Expect(err).NotTo(HaveOccurred())
		Expect(act.ExecuteCallCount()).To(Equal(1))
	})
})

func normalizeWS(s string) string {
	const nonBreakingSpace = "\u00a0"
	return strings.ReplaceAll(s, nonBreakingSpace, "&nbsp;")
}

func denormalizeWS(s string) string {
	const nonBreakingSpace = "\u00a0"
	return strings.ReplaceAll(s, "&nbsp;", nonBreakingSpace)
}
