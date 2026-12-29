// Copyright 2025, 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"testing/fstest"
	"time"

	cli "github.com/Carbonfrost/joe-cli"
	"github.com/Carbonfrost/joe-cli/extensions/bind"
	joeclifakes "github.com/Carbonfrost/joe-cli/internal/joe-clifakes"
	"github.com/Carbonfrost/joe-cli/internal/synopsis"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"github.com/onsi/gomega/types"
)

var _ = Describe("timings", func() {

	Describe("before", func() {
		var (
			captured  *cli.Context
			before    cli.Action
			uses      cli.Action
			flags     []*cli.Flag
			commands  []*cli.Command
			arguments []string
		)

		JustBeforeEach(func() {
			act := new(joeclifakes.FakeAction)
			app := &cli.App{
				Name:     "app",
				Before:   before,
				Action:   act,
				Flags:    flags,
				Commands: commands,
				Uses:     uses,
			}
			err := app.RunContext(context.Background(), arguments...)
			Expect(err).NotTo(HaveOccurred())
			if act.ExecuteCallCount() > 0 {
				captured = cli.FromContext(act.ExecuteArgsForCall(0))
			}
		})

		Context("ContextValue", func() {

			BeforeEach(func() {
				uses = nil
				arguments = []string{"app"}
				before = cli.ContextValue(privateKey("mykey"), "context value")
			})

			It("ContextValue can set and retrieve context value via Value", func() {
				Expect(captured.Value(privateKey("mykey"))).To(BeIdenticalTo("context value"))
			})

			Context("when defined on the app", func() {

				var (
					beforeFlag, afterFlag, flagAct, commandUses *joeclifakes.FakeAction
				)

				BeforeEach(func() {
					uses = cli.ContextValue(privateKey("app"), "has value")
					beforeFlag = new(joeclifakes.FakeAction)
					afterFlag = new(joeclifakes.FakeAction)
					flagAct = new(joeclifakes.FakeAction)
					commandUses = new(joeclifakes.FakeAction)

					arguments = []string{"app", "--flag=0"}
					flags = []*cli.Flag{
						{
							Name:   "flag",
							Before: beforeFlag,
							After:  afterFlag,
							Action: flagAct,
						},
					}
					commands = []*cli.Command{
						{
							Name: "non",
							Uses: commandUses,
						},
					}
				})

				It("makes value available to before flag action", func() {
					captured := beforeFlag.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("app"))).To(BeIdenticalTo("has value"))
				})

				It("makes value available to after flag action", func() {
					captured := afterFlag.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("app"))).To(BeIdenticalTo("has value"))
				})

				It("makes value available to flag action", func() {
					captured := flagAct.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("app"))).To(BeIdenticalTo("has value"))
				})

				It("makes value available to command uses action", func() {
					captured := commandUses.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("app"))).To(BeIdenticalTo("has value"))
				})
			})

			Context("when defined on a command", func() {

				var (
					beforeFlag, afterFlag, flagAct, afterUses, beforeCommand, afterCommand, commandAct *joeclifakes.FakeAction
				)

				BeforeEach(func() {
					beforeFlag = new(joeclifakes.FakeAction)
					afterFlag = new(joeclifakes.FakeAction)
					flagAct = new(joeclifakes.FakeAction)
					afterUses = new(joeclifakes.FakeAction)
					beforeCommand = new(joeclifakes.FakeAction)
					afterCommand = new(joeclifakes.FakeAction)
					commandAct = new(joeclifakes.FakeAction)
					arguments = []string{"app", "sub", "--flag=0"}
					flags = nil
					commands = []*cli.Command{
						{
							Name: "sub",
							Uses: cli.Pipeline(
								cli.ContextValue(privateKey("command"), "context value"),
								afterUses,
							),
							Before: beforeCommand,
							After:  afterCommand,
							Action: commandAct,
							Flags: []*cli.Flag{
								{
									Name:   "flag",
									Before: beforeFlag,
									Action: flagAct,
									After:  afterFlag,
								},
							},
						},
					}
				})

				It("makes value available to subsequent uses", func() {
					captured := afterUses.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

				It("makes value available to before", func() {
					captured := beforeCommand.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

				It("makes value available to after", func() {
					captured := afterCommand.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

				It("makes value available to command action", func() {
					captured := commandAct.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

				It("makes value available to before flag action", func() {
					captured := beforeFlag.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

				It("makes value available to after flag action", func() {
					captured := afterFlag.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

				It("makes value available to flag action", func() {
					captured := flagAct.ExecuteArgsForCall(0)
					Expect(captured.Value(privateKey("command"))).To(BeIdenticalTo("context value"))
				})

			})
		})

		Context("WithContextValue", func() {

			BeforeEach(func() {
				uses = nil
				arguments = []string{"app"}
				before = cli.WithContextValue(privateKey("mykey"), "context value")
			})

			It("WithContextValue can set and retrieve context value via Value", func() {
				Expect(captured.Value(privateKey("mykey"))).To(BeIdenticalTo("context value"))
			})

			Context("when defined on the app", func() {

				var (
					beforeFlag, afterFlag, flagAct             string
					beforeCommand, afterCommand, actionCommand string
				)

				BeforeEach(func() {
					arguments = []string{"app", "non", "--flag=0"}
					before = cli.WithContextValue(privateKey("app"), "has value")
					flags = []*cli.Flag{
						{
							Name:   "flag",
							Before: contextCapturer(privateKey("app"), &beforeFlag),
							After:  contextCapturer(privateKey("app"), &afterFlag),
							Action: contextCapturer(privateKey("app"), &flagAct),
						},
					}
					commands = []*cli.Command{
						{
							Name:   "non",
							Before: contextCapturer(privateKey("app"), &beforeCommand),
							Action: contextCapturer(privateKey("app"), &actionCommand),
							After:  contextCapturer(privateKey("app"), &afterCommand),
						},
					}
				})

				It("makes value available to before flag action", func() {
					Expect(beforeFlag).To(Equal("has value"))
				})

				It("makes value available to after flag action", func() {
					Expect(afterFlag).To(Equal("has value"))
				})

				It("makes value available to flag action", func() {
					Expect(flagAct).To(Equal("has value"))
				})

				It("makes value available to sub-command before action", func() {
					Expect(beforeCommand).To(Equal("has value"))
				})

				It("makes value available to sub-command action", func() {
					Expect(actionCommand).To(Equal("has value"))
				})

				It("makes value available to sub-command after action", func() {
					Expect(afterCommand).To(Equal("has value"))
				})
			})

			Context("when defined on a command", func() {

				var (
					afterUses                               string
					beforeFlag, afterFlag, flagAct          string
					beforeCommand, afterCommand, commandAct string
				)

				BeforeEach(func() {
					arguments = []string{"app", "sub", "--flag=0"}
					flags = nil
					commands = []*cli.Command{
						{
							Name: "sub",
							Uses: cli.Pipeline(
								cli.WithContextValue(privateKey("command"), "context value"),
								contextCapturer(privateKey("command"), &afterUses),
							),
							Before: contextCapturer(privateKey("command"), &beforeCommand),
							After:  contextCapturer(privateKey("command"), &afterCommand),
							Action: contextCapturer(privateKey("command"), &commandAct),
							Flags: []*cli.Flag{
								{
									Name:   "flag",
									Before: contextCapturer(privateKey("command"), &beforeFlag),
									Action: contextCapturer(privateKey("command"), &flagAct),
									After:  contextCapturer(privateKey("command"), &afterFlag),
								},
							},
						},
					}
				})

				It("makes value available to subsequent uses", func() {
					Expect(afterUses).To(BeIdenticalTo("context value"))
				})

				It("makes value available to before", func() {
					Expect(beforeCommand).To(BeIdenticalTo("context value"))
				})

				It("makes value available to after", func() {
					Expect(afterCommand).To(BeIdenticalTo("context value"))
				})

				It("makes value available to command action", func() {
					Expect(commandAct).To(BeIdenticalTo("context value"))
				})

				It("makes value available to before flag action", func() {
					Expect(beforeFlag).To(BeIdenticalTo("context value"))
				})

				It("makes value available to after flag action", func() {
					Expect(afterFlag).To(BeIdenticalTo("context value"))
				})

				It("makes value available to flag action", func() {
					Expect(flagAct).To(BeIdenticalTo("context value"))
				})

			})
		})

		Context("SetValue", func() {

			BeforeEach(func() {
				arguments = []string{"app"}
				uses = nil
				flags = []*cli.Flag{
					{
						Name:   "int",
						Value:  cli.Int(),
						Before: cli.SetValue("420"),
					},
				}
			})

			It("can set and retrieve value", func() {
				Expect(captured.Value("int")).To(Equal(420))
			})

			Context("when in the ImplicitValueTiming", Ordered, func() {

				UseEnvVars(map[string]string{
					"TEST_IMPLICIT_1": "implicit 1",
					"TEST_IMPLICIT_2": "implicit 2",
				})

				It("only sets the implicit value once", func() {
					app := cli.App{
						Flags: []*cli.Flag{
							{
								Name: "hello",
								Uses: cli.Pipeline(cli.FromEnv("TEST_IMPLICIT_1"), cli.FromEnv("TEST_IMPLICIT_2")),
							},
						},
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(app.Flags[0].Value).To(PointTo(Equal("implicit 1")))
				})

				It("returns ErrImplicitValueAlreadySet when called twice in implicit timing", func() {
					app := cli.App{
						Flags: []*cli.Flag{
							{
								Name: "hello",
								Uses: cli.Pipeline(
									cli.At(cli.ImplicitValueTiming, cli.SetValue("ok")),
									cli.At(cli.ImplicitValueTiming, cli.SetValue("be")),
								),
							},
						},
					}
					err := app.RunContext(context.Background(), "app")
					Expect(err).To(Equal(cli.ErrImplicitValueAlreadySet))
				})
			})
		})

		Describe("No", func() {
			var (
				flagAct, flagBefore, flagAfter *joeclifakes.FakeAction
			)

			BeforeEach(func() {
				initial := true
				uses = nil
				flagAct = new(joeclifakes.FakeAction)
				flagBefore = new(joeclifakes.FakeAction)
				flagAfter = new(joeclifakes.FakeAction)
				flags = []*cli.Flag{
					{
						Name:     "flag",
						Aliases:  []string{"f"},
						Options:  cli.No,
						Value:    &initial,
						Action:   flagAct,
						Before:   flagBefore,
						After:    flagAfter,
						Category: "matching-category",
						Uses:     cli.SynopsisCategory("synopsis-category"),
					},
				}
				arguments = []string{"app", "--no-flag"}
				commands = nil
			})

			It("sets negative value", func() {
				Expect(captured.Value("flag")).To(BeFalse())
			})

			It("creates secondary flag", func() {
				s, _ := captured.LookupFlag("no-flag")
				Expect(s.Name).To(Equal("no-flag"))
				Expect(s.Category).To(Equal("matching-category"))

				data, _ := s.LookupData(synopsis.CategoryData)
				Expect(data).To(Equal("synopsis-category"))
			})

			It("sets custom synopsis on original flag", func() {
				s, _ := captured.LookupFlag("flag")
				Expect(s.Synopsis()).To(Equal("-f, --[no-]flag"))
			})

			Context("when invoking mirror flag", func() {
				BeforeEach(func() {
					arguments = []string{"app", "--no-flag"}
				})

				It("invokes action", func() {
					Expect(flagAct.ExecuteCallCount()).To(Equal(1))
				})

				It("invokes before", func() {
					Expect(flagBefore.ExecuteCallCount()).To(Equal(1))
				})

				It("invokes after", func() {
					Expect(flagAfter.ExecuteCallCount()).To(Equal(1))
				})

				It("action has expected value", func() {
					context := flagAct.ExecuteArgsForCall(0)
					Expect(context.Value("")).To(BeFalse())
				})
			})

			Context("when invoking flag", func() {
				BeforeEach(func() {
					arguments = []string{"app", "--flag"}
				})

				It("invokes action", func() {
					Expect(flagAct.ExecuteCallCount()).To(Equal(1))
				})

				It("has expected value", func() {
					context := flagAct.ExecuteArgsForCall(0)
					Expect(context.Value("")).To(BeTrue())
				})

			})

			Context("when the flag is not Boolean", func() {
				BeforeEach(func() {
					flags = []*cli.Flag{
						{
							Name:    "planet",
							Options: cli.No,
							Value:   cli.List(),
						},
						{
							Name:    "name",
							Options: cli.No,
							Value:   cli.String(),
						},
					}
					arguments = []string{"app", "--planet", "Mars", "--no-planet", "--name", "Bob", "--no-name"}
				})

				It("resets the value to the zero value of its type", func() {
					Expect(captured.Value("planet")).To(BeEmpty())
					Expect(captured.Value("name")).To(Equal(""))
				})
			})
		})

	})

	Describe("initialization", func() {
		var (
			captured               *cli.Context
			initializer, actionApp cli.Action
		)
		JustBeforeEach(func() {
			act := new(joeclifakes.FakeAction)
			app := &cli.App{
				Name: "app",
				Commands: []*cli.Command{
					{
						Name:   "sub",
						Uses:   initializer,
						Action: cli.Pipeline(act, actionApp),
					},
				},
			}
			app.RunContext(context.Background(), []string{"app", "sub"}...)
			Expect(act.ExecuteCallCount()).To(Equal(1))
			captured = cli.FromContext(act.ExecuteArgsForCall(0))
		})

		Context("Data", func() {
			BeforeEach(func() {
				initializer = cli.Data("ok", "money")
			})

			It("can set data", func() {
				Expect(captured.Data()).To(HaveKeyWithValue("ok", "money"))
			})
		})

		Context("Category", func() {
			BeforeEach(func() {
				initializer = cli.Category("bags")
			})

			It("can set category", func() {
				Expect(captured.Category()).To(Equal("bags"))
			})
		})

		Context("Name", func() {
			BeforeEach(func() {
				initializer = cli.Pipeline(
					cli.Alias("sub"), // so that the invocation 'app sub' still works
					cli.Name("subcommand"),
				)
			})

			It("can set name", func() {
				Expect(captured.Name()).To(Equal("subcommand"))
			})
		})

		Context("Alias", func() {
			BeforeEach(func() {
				initializer = cli.Alias("a", "b")
			})

			It("can add an alias", func() {
				Expect(captured.Aliases()).To(Equal([]string{"a", "b"}))
			})
		})

		Context("RemoveAlias", func() {
			BeforeEach(func() {
				initializer = cli.Pipeline(
					func(c *cli.Context) {
						c.Command().Aliases = []string{"a", "b", "c"}
					},
					cli.RemoveAlias("b"),
				)
			})

			It("can remove an alias", func() {
				Expect(captured.Aliases()).To(Equal([]string{"a", "c"}))
			})
		})

	})

	It("ensures that validation runs before other Before funcs", func() {
		var (
			events []string
			stub   = func(evt string) cli.ActionFunc {
				return func(_ *cli.Context) error {
					events = append(events, evt)
					return nil
				}
			}
		)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.Before(stub("before")),
						cli.At(cli.ValidatorTiming, stub("validator")),
						cli.At(cli.ImplicitValueTiming, stub("implicitValue")),
					),
				},
			},
		}

		args, _ := cli.Split("app -f S")
		_ = app.RunContext(context.Background(), args...)
		Expect(events).To(Equal([]string{"validator", "before", "implicitValue"}))
	})

	It("ensures that validation runs before other Before funcs even when wrapped in Before", func() {
		var (
			events []string
			stub   = func(evt string) cli.ActionFunc {
				return func(_ *cli.Context) error {
					events = append(events, evt)
					return nil
				}
			}
		)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.Before(stub("before")),
						cli.Before(cli.At(cli.ValidatorTiming, stub("validator"))),
						cli.Before(cli.At(cli.ImplicitValueTiming, stub("implicitValue"))),
					),
				},
			},
		}

		args, _ := cli.Split("app -f S")
		_ = app.RunContext(context.Background(), args...)
		Expect(events).To(Equal([]string{"validator", "before", "implicitValue"}))
	})

})

var _ = Context("WorkingDirectory", func() {

	DescribeTableSubtree("examples", func(valueFn func() any) {

		original, _ := os.Getwd()

		runApp := func(arguments string) {
			SkipOnWindows()

			app := &cli.App{
				Name:   "app",
				Action: new(joeclifakes.FakeAction),
				Flags: []*cli.Flag{
					{
						Name:    "dir",
						Value:   valueFn(),
						Options: cli.WorkingDirectory,
					},
				},
			}

			args, _ := cli.Split(arguments)
			err := app.RunContext(context.Background(), args...)

			Expect(err).NotTo(HaveOccurred())
		}

		BeforeEach(func() {
			os.Chdir(original)
		})

		It("sets the working directory", func() {
			runApp("app --dir=/usr")
			Expect(os.Getwd()).To(Equal("/usr"))
		})

		It("does nothing when unset", func() {
			runApp("app")
			Expect(os.Getwd()).To(Equal(original))
		})

		It("does nothing when blank", func() {
			runApp("app --dir=")
			Expect(os.Getwd()).To(Equal(original))
		})
	},

		Entry("Flag flag", func() any { return new(cli.File) }),
		Entry("string flag", func() any { return new(string) }),
	)
})

var _ = Describe("At", func() {

	It("can overwrite existing timing", func() {
		var (
			events []string
			stub   = func(evt string) cli.ActionFunc {
				return func(c *cli.Context) error {
					events = append(events, fmt.Sprintf("%s actually %v", evt, c.Timing()))
					return nil
				}
			}
		)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.After(cli.Before(stub("before"))),
						cli.Before(cli.At(cli.ValidatorTiming, stub("validator"))),
						cli.After(cli.At(cli.ImplicitValueTiming, stub("implicitValue"))),
					),
				},
			},
		}

		args, _ := cli.Split("app -f S")
		_ = app.RunContext(context.Background(), args...)
		Expect(events).To(Equal([]string{
			"validator actually BEFORE",
			"before actually AFTER",
			"implicitValue actually AFTER",
		}))
	})
})

var _ = Describe("OptionalAlias", func() {

	Describe("command aliases", func() {

		It("adds alias when name is not already defined", func() {
			var command1, command2 *cli.Command
			app := &cli.App{
				Name: "app",
				Commands: []*cli.Command{
					{
						Name: "status",
						Uses: cli.OptionalAlias("s"),
					},
					{
						Name: "version",
					},
				},
				Action: func(c *cli.Context) error {
					command1, _ = c.LookupCommand("status")
					command2, _ = c.LookupCommand("version")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(command1.Aliases).To(ContainElement("s"))
			Expect(command2.Aliases).To(BeEmpty())
		})

		It("adds alias only once when name is not already defined", func() {
			var command1, command2 *cli.Command
			app := &cli.App{
				Name: "app",
				Commands: []*cli.Command{
					{
						Name: "status",
						Uses: cli.OptionalAlias("X"),
					},
					{
						Name: "version",
						Uses: cli.OptionalAlias("X"),
					},
				},
				Action: func(c *cli.Context) error {
					command1, _ = c.LookupCommand("status")
					command2, _ = c.LookupCommand("version")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(command1.Aliases).To(ContainElement("X"))
			Expect(command2.Aliases).To(BeEmpty())
		})

		It("does not add alias when name is already defined", func() {
			var command1, command2 *cli.Command
			app := &cli.App{
				Name: "app",
				Commands: []*cli.Command{
					{
						Name: "status",
						Uses: cli.OptionalAlias("s"),
					},
					{
						Name: "s", // This conflicts with the optional alias
					},
				},
				Action: func(c *cli.Context) error {
					command1, _ = c.LookupCommand("status")
					command2, _ = c.LookupCommand("s")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(command1.Aliases).NotTo(ContainElement("s"))
			Expect(command2.Name).To(Equal("s"))
		})

		It("does not add optional alias when it conflicts with existing alias", func() {
			var command1, command2 *cli.Command
			app := &cli.App{
				Name: "app",
				Commands: []*cli.Command{
					{
						Name: "status",
						Uses: cli.OptionalAlias("x"),
					},
					{
						Name:    "version",
						Aliases: []string{"x"},
					},
				},
				Action: func(c *cli.Context) error {
					command1, _ = c.LookupCommand("status")
					command2, _ = c.LookupCommand("version")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(command1.Aliases).NotTo(ContainElement("x"))
			Expect(command2.Aliases).To(ContainElement("x"))
		})
	})

	Describe("flag aliases", func() {

		It("adds alias when name is not already defined", func() {
			var flag1, flag2 *cli.Flag
			app := &cli.App{
				Name: "app",
				Flags: []*cli.Flag{
					{
						Name: "verbose",
						Uses: cli.OptionalAlias("v"),
					},
					{
						Name: "version",
					},
				},
				Action: func(c *cli.Context) error {
					flag1, _ = c.LookupFlag("verbose")
					flag2, _ = c.LookupFlag("version")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(flag1.Aliases).To(ContainElement("v"))
			Expect(flag2.Aliases).To(BeEmpty())
		})

		It("does not add alias when name is already defined", func() {
			var flag1, flag2 *cli.Flag
			app := &cli.App{
				Name: "app",
				Flags: []*cli.Flag{
					{
						Name: "verbose",
						Uses: cli.OptionalAlias("v"),
					},
					{
						Name: "v", // This conflicts with the optional alias
					},
				},
				Action: func(c *cli.Context) error {
					flag1, _ = c.LookupFlag("verbose")
					flag2, _ = c.LookupFlag("v")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(flag1.Aliases).NotTo(ContainElement("v"))
			Expect(flag2.Name).To(Equal("v"))
		})

		It("does not add optional alias when it conflicts with existing alias", func() {
			var flag1, flag2 *cli.Flag
			app := &cli.App{
				Name: "app",
				Flags: []*cli.Flag{
					{
						Name: "verbose",
						Uses: cli.OptionalAlias("x"),
					},
					{
						Name:    "version",
						Aliases: []string{"x"},
					},
				},
				Action: func(c *cli.Context) error {
					flag1, _ = c.LookupFlag("verbose")
					flag2, _ = c.LookupFlag("version")
					return nil
				},
			}

			err := app.RunContext(context.Background(), "app")
			Expect(err).NotTo(HaveOccurred())
			Expect(flag1.Aliases).NotTo(ContainElement("x"))
			Expect(flag2.Aliases).To(ContainElement("x"))
		})

	})
})

var _ = Describe("Timing", func() {

	Describe("MarshalJSON", func() {

		DescribeTable("examples", func(val cli.Timing, expected string) {
			actual, _ := json.Marshal(val)
			Expect(string(actual)).To(Equal("\"" + expected + "\""))

			var o cli.Timing
			_ = json.Unmarshal(actual, &o)
			Expect(o).To(Equal(val))
			Expect(o.String()).To(Equal(expected))
		},
			Entry("ActionTiming", cli.ActionTiming, "ACTION"),
			Entry("AfterTiming", cli.AfterTiming, "AFTER"),
			Entry("BeforeTiming", cli.BeforeTiming, "BEFORE"),
			Entry("ImplicitValueTiming", cli.ImplicitValueTiming, "IMPLICIT_VALUE"),
			Entry("InitialTiming", cli.InitialTiming, "INITIAL"),
			Entry("ValidatorTiming", cli.ValidatorTiming, "VALIDATOR"),
		)
	})

	Describe("Describe", func() {

		DescribeTable("examples", func(val cli.Timing, expected string) {
			actual := val.Describe()
			Expect(actual).To(Equal(expected))
		},
			Entry("ActionTiming", cli.ActionTiming, "action timing"),
			Entry("AfterTiming", cli.AfterTiming, "after timing"),
			Entry("BeforeTiming", cli.BeforeTiming, "before timing"),
			Entry("ImplicitValueTiming", cli.ImplicitValueTiming, "implicit value timing"),
			Entry("InitialTiming", cli.InitialTiming, "initial timing"),
			Entry("ValidatorTiming", cli.ValidatorTiming, "validator timing"),
		)
	})
})

var _ = Describe("Uses", func() {

	DescribeTable("timing examples",
		func(arguments string, actualApp func(cli.Action) *cli.App) {
			var actual = new(struct {
				IsInitializing bool
				CallCount      int
			})
			handler := cli.ActionFunc(func(c *cli.Context) error {
				actual.IsInitializing = c.IsInitializing()
				actual.CallCount += 1
				return nil
			})
			app := actualApp(handler)
			args, _ := cli.Split(arguments)
			_ = app.RunContext(context.Background(), args...)
			Expect(actual.CallCount).To(Equal(1))
			Expect(actual.IsInitializing).To(BeTrue())
		},
		Entry("app", "app", func(h cli.Action) *cli.App {
			return &cli.App{
				Uses: h,
			}
		}),
		Entry("command", "app r", func(h cli.Action) *cli.App {
			return &cli.App{
				Commands: []*cli.Command{
					{
						Name: "r",
						Uses: h,
					},
				},
			}
		}),
		Entry("arg", "app a", func(h cli.Action) *cli.App {
			return &cli.App{
				Args: []*cli.Arg{
					{
						Name: "r",
						Uses: h,
					},
				},
			}
		}),
		Entry("flag", "app -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  h,
					},
				},
			}
		}),
		Entry("persistent flag", "app c -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  h,
					},
				},
				Commands: []*cli.Command{
					{
						Name: "c",
					},
				},
			}
		}),
		Entry("persistent flag 2", "app c d -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  h,
					},
				},
				Commands: []*cli.Command{
					{
						Name: "c",
						Subcommands: []*cli.Command{
							{
								Name: "d",
							},
						},
					},
				},
			}
		}),
	)

	Context("concurrent modifications", func() {

		// When a flag, etc. is added during our initialization pass, we also
		// process its initialization

		DescribeTableSubtree("new values are initialized on commands",
			func(uses func(cli.Action) cli.Action) {
				It("on app", func() {
					act := new(joeclifakes.FakeAction)
					app := &cli.App{
						Flags: []*cli.Flag{
							{Name: "1"},
							{Name: "2"},
						},
						Args: []*cli.Arg{
							{Name: "A"},
						},
						Uses:   uses(act),
						Stderr: io.Discard,
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(act.ExecuteCallCount()).To(Equal(1))
				})

				It("on sub-command", func() {
					act := new(joeclifakes.FakeAction)
					app := &cli.App{
						Flags: []*cli.Flag{
							{Name: "1"},
							{Name: "2"},
						},
						Args: []*cli.Arg{
							{Name: "A"},
						},
						Commands: []*cli.Command{
							{Name: "C", Uses: uses(act)},
						},
						Stderr: io.Discard,
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(act.ExecuteCallCount()).To(Equal(1))
				})

			},
			Entry("add Flag to end", func(act cli.Action) cli.Action {
				return cli.AddFlag(&cli.Flag{Name: "f", Uses: act})
			}),
			Entry("add Arg to end", func(act cli.Action) cli.Action {
				return cli.AddArg(&cli.Arg{Name: "f", Uses: act})
			}),
			Entry("add Command to end", func(act cli.Action) cli.Action {
				return cli.AddCommand(&cli.Command{Name: "f", Uses: act})
			}),
			Entry("add Flag at beginning", func(act cli.Action) cli.Action {
				return cli.ActionFunc(func(c *cli.Context) error {
					c.Command().Flags = append([]*cli.Flag{{Name: "f", Uses: act}}, c.Command().Flags...)
					return nil
				})
			}),
			Entry("add Arg at beginning", func(act cli.Action) cli.Action {
				return cli.ActionFunc(func(c *cli.Context) error {
					c.Command().Args = append([]*cli.Arg{{Name: "f", Uses: act}}, c.Command().Args...)
					return nil
				})
			}),
		)

		DescribeTable("new values are initialized on sub-commands",
			func(uses func(cli.Action) cli.Action) {
				act := new(joeclifakes.FakeAction)
				app := &cli.App{
					Flags: []*cli.Flag{
						{Name: "1"},
						{Name: "2"},
					},
					Args: []*cli.Arg{
						{Name: "A"},
					},
					Commands: []*cli.Command{
						{Name: "C", Uses: uses(act)},
					},
					Stderr: io.Discard,
				}
				_ = app.RunContext(context.Background(), "app")
				Expect(act.ExecuteCallCount()).To(Equal(1))
			},

			Entry("add Command to parent", func(act cli.Action) cli.Action {
				return cli.ActionFunc(func(c *cli.Context) error {
					c.Parent().AddCommand(&cli.Command{Name: "f", Uses: act})
					return nil
				})
			}),
		)

		DescribeTableSubtree("new values are initialized on flags or args",
			func(uses func(cli.Action) cli.Action) {

				It("supported on peer flag level", func() {
					act := new(joeclifakes.FakeAction)
					app := &cli.App{
						Flags: []*cli.Flag{
							{Name: "1"},
							{Name: "2"},
							{Name: "3", Uses: uses(act)},
						},
						Args: []*cli.Arg{
							{Name: "A"},
						},
						Stderr: io.Discard,
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(act.ExecuteCallCount()).To(Equal(1))
				})

				It("supported on peer arg level", func() {
					act := new(joeclifakes.FakeAction)
					app := &cli.App{
						Flags: []*cli.Flag{
							{Name: "1"},
							{Name: "2"},
						},
						Args: []*cli.Arg{
							{Name: "A"},
							{Name: "B", Uses: uses(act)},
						},
						Stderr: io.Discard,
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(act.ExecuteCallCount()).To(Equal(1))
				})

			},
			Entry("add Flag to end", func(act cli.Action) cli.Action {
				return cli.AddFlag(&cli.Flag{Name: "f", Uses: act})
			}),
			Entry("add Arg to end", func(act cli.Action) cli.Action {
				return cli.AddArg(&cli.Arg{Name: "f", Uses: act})
			}),
			Entry("add Command to end", func(act cli.Action) cli.Action {
				return cli.AddCommand(&cli.Command{Name: "f", Uses: act})
			}),

			// adding a flag at the beginning is not allowed in either flags or args
		)

		DescribeTableSubtree("new values are initialized on flags or args",
			func(uses func(cli.Action) cli.Action) {

				It("supported on peer flag level", func() {
					act := new(joeclifakes.FakeAction)
					app := &cli.App{
						Flags: []*cli.Flag{
							{Name: "1"},
							{Name: "2"},
							{Name: "3"},
						},
						Args: []*cli.Arg{
							{Name: "A"},
						},
						Commands: []*cli.Command{
							{Name: "R", Uses: uses(act)},
						},
						Stderr: io.Discard,
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(act.ExecuteCallCount()).To(Equal(1))
				})

				It("supported on peer arg level", func() {
					act := new(joeclifakes.FakeAction)
					app := &cli.App{
						Flags: []*cli.Flag{
							{Name: "1"},
							{Name: "2"},
						},
						Args: []*cli.Arg{
							{Name: "A"},
							{Name: "B", Uses: uses(act)},
						},
						Stderr: io.Discard,
					}
					_ = app.RunContext(context.Background(), "app")
					Expect(act.ExecuteCallCount()).To(Equal(1))
				})

			},
			Entry("add Flag to end", func(act cli.Action) cli.Action {
				return cli.AddFlag(&cli.Flag{Name: "f", Uses: act})
			}),
			Entry("add Arg to end", func(act cli.Action) cli.Action {
				return cli.AddArg(&cli.Arg{Name: "f", Uses: act})
			}),
			Entry("add Command to end", func(act cli.Action) cli.Action {
				return cli.AddCommand(&cli.Command{Name: "f", Uses: act})
			}),

			// adding a flag at the beginning is not allowed in either flags or args
		)

		DescribeTable("new values are initialized on flags",
			func(uses func(cli.Action) cli.Action) {

				act := new(joeclifakes.FakeAction)
				app := &cli.App{
					Flags: []*cli.Flag{
						{Name: "1"},
						{Name: "2"},
						{Name: "3", Uses: uses(act)},
					},
					Args: []*cli.Arg{
						{Name: "A"},
						{Name: "B"},
					},
					Stderr: io.Discard,
				}
				_ = app.RunContext(context.Background(), "app")
				Expect(act.ExecuteCallCount()).To(Equal(1))

			},
			// Allowed on flags (but NOT on args)
			Entry("add Arg at beginning", func(act cli.Action) cli.Action {
				return cli.ActionFunc(func(c *cli.Context) error {
					c.Command().Args = append([]*cli.Arg{{Name: "f", Uses: act}}, c.Command().Args...)
					return nil
				})
			}),
		)

		Describe("RemoveArg", func() {

			var findArgNames = func(app *cli.App) []string {
				cmd, _ := app.Command("")
				args := cmd.Args
				actual := make([]string, 0, len(args))
				for _, f := range args {
					actual = append(actual, f.Name)
				}
				return actual
			}

			It("can remove itself", func() {
				app := &cli.App{
					Args: []*cli.Arg{
						{Name: "1", Uses: cli.RemoveArg("")},
						{Name: "2"},
						{Name: "3"},
						{Name: "4"},
					},
				}
				_, err := app.Initialize(context.Background())
				actual := findArgNames(app)
				Expect(err).NotTo(HaveOccurred())
				Expect(actual).NotTo(ContainElement("1"))
			})

			DescribeTable("examples", func(name any, expected []string) {
				var actual []string
				app := &cli.App{
					Args: []*cli.Arg{
						{Name: "1"},
						{Name: "2"},
						{Name: "3"},
						{Name: "4"},
					},
					Action: func(c *cli.Context) {
						args := c.Command().Args
						actual = make([]string, len(args))
						for i, a := range args {
							actual[i] = a.Name
						}
					},
					Uses:   cli.RemoveArg(name),
					Stderr: io.Discard,
				}
				err := app.RunContext(context.Background(), "app")
				Expect(err).NotTo(HaveOccurred())
				Expect(actual).To(Equal(expected))
			},
				Entry("by name", "3", []string{"1", "2", "4"}),
				Entry("by decorated name", "<3>", []string{"1", "2", "4"}),
				Entry("by index", 1, []string{"1", "3", "4"}),
				Entry("by negative index", -1, []string{"1", "2", "3"}),
				Entry("by negative index", -2, []string{"1", "2", "4"}),
				Entry("by negative index", -4, []string{"2", "3", "4"}),
			)
		})

		Describe("RemoveFlag", func() {

			var findFlagNames = func(app *cli.App) []string {
				cmd, _ := app.Command("")
				flags := cmd.Flags
				actual := make([]string, 0, len(flags))
				for _, f := range flags {
					if f.Name == "help" || f.Name == "version" || f.Name == "zsh-completion" {
						continue
					}
					actual = append(actual, f.Name)
				}
				return actual
			}

			It("can remove itself", func() {
				app := &cli.App{
					Flags: []*cli.Flag{
						{Name: "1", Uses: cli.RemoveFlag("")},
						{Name: "2"},
						{Name: "3"},
						{Name: "4"},
					},
				}
				_, err := app.Initialize(context.Background())
				actual := findFlagNames(app)
				Expect(err).NotTo(HaveOccurred())
				Expect(actual).NotTo(ContainElement("1"))
			})

			DescribeTable("examples", func(name any, expected []string) {
				app := &cli.App{
					Flags: []*cli.Flag{
						{Name: "1"},
						{Name: "2"},
						{Name: "3"},
						{Name: "4"},
					},
					Uses: cli.RemoveFlag(name),
				}
				_, err := app.Initialize(context.Background())
				actual := findFlagNames(app)
				Expect(err).NotTo(HaveOccurred())
				Expect(actual).To(Equal(expected))
			},
				Entry("by name", "3", []string{"1", "2", "4"}),
				Entry("by decorated name", "-3", []string{"1", "2", "4"}),
			)
		})

		Describe("removing self", func() {

			var (
				initialized []string
				remaining   []string
			)

			BeforeEach(func() {
				initialized = nil
				remaining = nil
			})

			track := func(name string, others ...cli.Action) cli.Action {
				return cli.Pipeline(
					cli.ActionFunc(func(*cli.Context) error {
						initialized = append(initialized, name)
						return nil
					}),
					cli.Pipeline(others),
				)
			}

			DescribeTable("flags", func(remove cli.Action) {
				app := &cli.App{
					Flags: []*cli.Flag{
						{Name: "1", Uses: track("1")},
						{Name: "2", Uses: track("2", remove)},
						{Name: "3", Uses: track("3")},
						{Name: "4", Uses: track("4")},
					},
					Action: func(c *cli.Context) {
						for _, f := range c.Command().Flags {
							if f.Name == "help" || f.Name == "version" || f.Name == "zsh-completion" {
								continue
							}
							remaining = append(remaining, f.Name)
						}
					},
					Stderr: io.Discard,
				}
				Expect(app.RunContext(context.Background(), "app")).To(Succeed())
				Expect(initialized).To(Equal([]string{"1", "2", "3", "4"}))
				Expect(remaining).To(Equal([]string{"1", "3", "4"}))
			},
				Entry("RemoveFlag", cli.RemoveFlag("")),
				Entry("Remove", cli.Remove()),
			)

			DescribeTable("args", func(remove cli.Action) {
				app := &cli.App{
					Args: []*cli.Arg{
						{Name: "1", Uses: track("1")},
						{Name: "2", Uses: track("2", remove)},
						{Name: "3", Uses: track("3")},
						{Name: "4", Uses: track("4")},
					},
					Action: func(c *cli.Context) {
						for _, a := range c.Command().Args {
							remaining = append(remaining, a.Name)
						}
					},
					Stderr: io.Discard,
				}
				Expect(app.RunContext(context.Background(), "app")).To(Succeed())
				Expect(initialized).To(Equal([]string{"1", "2", "3", "4"}))
				Expect(remaining).To(Equal([]string{"1", "3", "4"}))
			},
				Entry("RemoveArg", cli.RemoveArg("")),
				Entry("Remove", cli.Remove()),
			)

			DescribeTable("sub-commands", func(remove cli.Action) {
				newApp := func() *cli.App {
					return &cli.App{
						Commands: []*cli.Command{
							{Name: "1", Uses: track("1")},
							{Name: "2", Uses: track("2", remove)},
							{Name: "3", Uses: track("3")},
							{Name: "4", Uses: track("4")},
						},
						Action: func(c *cli.Context) {
							for _, cmd := range c.Command().Subcommands {
								if cmd.Name == "help" || cmd.Name == "version" {
									continue
								}
								remaining = append(remaining, cmd.Name)
							}
						},
						Stderr: io.Discard,
					}
				}
				Expect(newApp().RunContext(context.Background(), "app")).To(Succeed())
				Expect(initialized).To(Equal([]string{"1", "2", "3", "4"}))
				Expect(remaining).To(Equal([]string{"1", "3", "4"}))

				err := newApp().RunContext(context.Background(), "app", "2")
				Expect(err).To(MatchError(ContainSubstring(`"2" is not a command`)))
			},
				Entry("RemoveCommand", cli.RemoveCommand("")),
				Entry("Remove", cli.Remove()),
			)

			It("removes a flag that was added during initialization", func() {
				app := &cli.App{
					Uses: cli.AddFlag(nil, cli.Pipeline(cli.Prototype{Name: "late"}, cli.Remove())),
					Action: func(c *cli.Context) {
						for _, f := range c.Command().Flags {
							remaining = append(remaining, f.Name)
						}
					},
					Stderr: io.Discard,
				}
				Expect(app.RunContext(context.Background(), "app")).To(Succeed())
				Expect(remaining).NotTo(ContainElement("late"))
			})

			It("does nothing when the target isn't the expected kind", func() {
				app := &cli.App{
					Flags:    []*cli.Flag{{Name: "f"}},
					Args:     []*cli.Arg{{Name: "a"}},
					Commands: []*cli.Command{{Name: "c"}},
					Uses: cli.Pipeline(
						cli.RemoveFlag(""),
						cli.RemoveArg(""),
						cli.RemoveCommand(""),
					),
					Action: func(c *cli.Context) {
						Expect(c.Command().Flags).To(ContainElement(HaveField("Name", "f")))
						Expect(c.Command().Args).To(ContainElement(HaveField("Name", "a")))
						Expect(c.Command().Subcommands).To(ContainElement(HaveField("Name", "c")))
					},
					Stderr: io.Discard,
				}
				Expect(app.RunContext(context.Background(), "app")).To(Succeed())
			})

			It("errors on the root command", func() {
				app := &cli.App{
					Uses:   cli.Remove(),
					Stderr: io.Discard,
				}
				err := app.RunContext(context.Background(), "app")
				Expect(err).To(MatchError(ContainSubstring("the target cannot be removed")))
			})
		})
	})
})

var _ = Describe("Action", func() {
	DescribeTable("timing examples",
		func(arguments string, actualApp func(cli.Action) *cli.App) {
			var actual = new(struct {
				IsInitializing bool
				IsAction       bool
				CallCount      int
			})
			handler := cli.ActionFunc(func(c *cli.Context) error {
				actual.IsInitializing = c.IsInitializing()
				actual.IsAction = c.Timing() == cli.ActionTiming
				actual.CallCount += 1
				return nil
			})
			app := actualApp(handler)
			args, _ := cli.Split(arguments)
			_ = app.RunContext(context.Background(), args...)
			Expect(actual.CallCount).To(Equal(1))
			Expect(actual.IsInitializing).To(BeFalse())
			Expect(actual.IsAction).To(BeTrue())
		},
		Entry("app", "app", func(h cli.Action) *cli.App {
			return &cli.App{
				Uses: func(c *cli.Context) { c.Action(h) },
			}
		}),
		Entry("command", "app r", func(h cli.Action) *cli.App {
			return &cli.App{
				Commands: []*cli.Command{
					{
						Name: "r",
						Uses: func(c *cli.Context) { c.Action(h) },
					},
				},
			}
		}),
		Entry("arg", "app a", func(h cli.Action) *cli.App {
			return &cli.App{
				Args: []*cli.Arg{
					{
						Name: "r",
						Uses: func(c *cli.Context) { c.Action(h) },
					},
				},
			}
		}),
		Entry("flag", "app -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  func(c *cli.Context) { c.Action(h) },
					},
				},
			}
		}),
	)
})

var _ = Describe("With actions", func() {

	var (
		order    []string
		timings  map[string]cli.Timing
		record   func(string) cli.Action
		runOK    func(*cli.App, string)
		contexts map[string]*cli.Context
	)

	BeforeEach(func() {
		order = nil
		timings = map[string]cli.Timing{}
		contexts = map[string]*cli.Context{}
		record = func(name string) cli.Action {
			return cli.ActionFunc(func(c *cli.Context) error {
				order = append(order, name)
				timings[name] = c.Timing()
				contexts[name] = c
				return nil
			})
		}
		runOK = func(app *cli.App, line string) {
			args, _ := cli.Split(line)
			Expect(app.RunContext(context.Background(), args...)).To(Succeed())
		}
	})

	It("WithCommand runs after initialization of flags, args, and sub-commands", func() {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "a", Uses: cli.Pipeline(cli.WithCommand(record("deferred")), record("a"))},
				{Name: "b", Uses: record("b")},
			},
			Args: []*cli.Arg{
				{Name: "c", Uses: record("c")},
			},
			Commands: []*cli.Command{
				{Name: "sub", Uses: record("sub")},
			},
			Stderr: io.Discard,
		}
		runOK(app, "app")

		Expect(order).To(Equal([]string{"a", "b", "c", "sub", "deferred"}))
		Expect(contexts["deferred"].IsCommand()).To(BeTrue())
		Expect(timings["deferred"]).To(Equal(cli.InitialTiming))
	})

	It("WithCommand runs before the command is finalized", func() {
		app := &cli.App{
			Name: "app",
			Args: []*cli.Arg{
				{Uses: cli.WithCommand(cli.ActionFunc(func(c *cli.Context) error {
					// Unnamed args are given names during finalization
					order = append(order, "name="+c.Command().Args[0].Name)
					return nil
				}))},
			},
		}
		runOK(app, "app x")

		Expect(order).To(Equal([]string{"name="}))
	})

	It("WithCommand from sub-command acts on the containing command", func() {
		app := &cli.App{
			Name: "app",
			Uses: record("root"),
			Commands: []*cli.Command{
				{Name: "sub", Uses: cli.WithCommand(record("deferred"))},
			},
		}
		runOK(app, "app sub")

		Expect(contexts["deferred"].Command()).To(BeIdenticalTo(contexts["root"].Command()))
		Expect(contexts["deferred"].Command().Name).NotTo(Equal("sub"))
	})

	It("WithArg runs in the context of the containing arg after value targets", func() {
		app := &cli.App{
			Name: "app",
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.Pipeline(
						cli.ProvideValueInitializer(nil, "first", cli.Setup{
							Uses: cli.Pipeline(cli.WithArg(record("deferred")), record("first")),
						}),
						cli.ProvideValueInitializer(nil, "second", record("second")),
					),
				},
			},
		}
		runOK(app, "app 0")

		Expect(order).To(Equal([]string{"first", "second", "deferred"}))
		Expect(contexts["deferred"].IsArg()).To(BeTrue())
		Expect(contexts["deferred"].Name()).To(Equal("<r>"))
	})

	It("WithFlag runs in the context of the containing flag", func() {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.ProvideValueInitializer(nil, "v", cli.WithFlag(record("deferred"))),
				},
			},
		}
		runOK(app, "app")

		Expect(contexts["deferred"].IsFlag()).To(BeTrue())
		Expect(contexts["deferred"].Name()).To(Equal("-f"))
	})

	It("WithParent runs in the context of the immediate parent", func() {
		app := &cli.App{
			Name: "app",
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.ProvideValueInitializer(nil, "v", cli.WithParent(record("deferred"))),
				},
			},
		}
		runOK(app, "app 0")

		Expect(contexts["deferred"].IsArg()).To(BeTrue())
	})

	It("runs multiple deferred actions in registration order", func() {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "a", Uses: cli.WithCommand(record("1"))},
				{Name: "b", Uses: cli.WithCommand(record("2"))},
			},
		}
		runOK(app, "app")

		Expect(order).To(Equal([]string{"1", "2"}))
	})

	DescribeTable("errors",
		func(app *cli.App, line string) {
			args, _ := cli.Split(line)
			err := app.RunContext(context.Background(), args...)
			Expect(err).To(HaveOccurred())
		},
		Entry("no containing command", &cli.App{
			Name: "app",
			Uses: cli.WithCommand(cli.ActionFunc(func(*cli.Context) error { return nil })),
		}, "app"),
		Entry("no containing arg", &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "f", Uses: cli.WithArg(cli.ActionFunc(func(*cli.Context) error { return nil }))},
			},
		}, "app"),
		Entry("no containing flag", &cli.App{
			Name: "app",
			Args: []*cli.Arg{
				{Name: "a", Uses: cli.WithFlag(cli.ActionFunc(func(*cli.Context) error { return nil }))},
			},
		}, "app"),
	)

	It("reports ErrTimingTooLate outside Uses", func() {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "f", Value: new(bool), Before: cli.WithCommand(cli.ActionFunc(func(*cli.Context) error { return nil }))},
			},
		}
		args, _ := cli.Split("app --f")
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(MatchError(cli.ErrTimingTooLate))
	})
})

var _ = Describe("ProvideValueInitializer", func() {
	It("invokes a context scope on the value", func() {
		setup := cli.Setup{
			Uses:   new(joeclifakes.FakeAction),
			Before: new(joeclifakes.FakeAction),
			Action: new(joeclifakes.FakeAction),
			After:  new(joeclifakes.FakeAction),
		}
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.ProvideValueInitializer(nil, "myname", setup),
				},
			},
		}
		args, _ := cli.Split("app 0")
		_ = app.RunContext(context.Background(), args...)

		Expect(setup.Uses.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.Before.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.After.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.Action.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))

		captured := cli.FromContext(setup.Uses.(*joeclifakes.FakeAction).ExecuteArgsForCall(0))
		Expect(captured.Name()).To(Equal("<-myname>"))
		Expect(captured.IsValueTarget()).To(BeTrue())
	})

	It("invokes a context scope on nested arguments", func() {
		setup := cli.Setup{
			Uses:   new(joeclifakes.FakeAction),
			Before: new(joeclifakes.FakeAction),
			Action: new(joeclifakes.FakeAction),
			After:  new(joeclifakes.FakeAction),
		}

		// Using Trigger to ensure that the arguments within
		// run their actions
		valueInit := &haveArgs{
			Args: []*cli.Arg{
				{Name: "_1", Uses: setup, Options: cli.Trigger},
			},
		}
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.ProvideValueInitializer(valueInit, "myname"),
				},
			},
		}
		args, _ := cli.Split("app 0")
		_ = app.RunContext(context.Background(), args...)

		Expect(setup.Uses.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.Before.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.After.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.Action.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
	})

	It("invokes a context scope on values within nested arguments", func() {
		setup := cli.Setup{
			Uses:   new(joeclifakes.FakeAction),
			Before: new(joeclifakes.FakeAction),
			Action: new(joeclifakes.FakeAction),
			After:  new(joeclifakes.FakeAction),
		}

		// Using Trigger to ensure that the arguments within
		// run their actions
		valueInit := &haveArgs{
			Args: []*cli.Arg{
				{
					Value: &customValue{
						init: cli.ProvideValueInitializer(nil, "n", setup),
					},
					Uses: cli.Trigger,
				},
			},
		}
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.ProvideValueInitializer(valueInit, "myname"),
				},
			},
		}
		args, _ := cli.Split("app 0")
		_ = app.RunContext(context.Background(), args...)

		Expect(setup.Uses.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.Before.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.After.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
		Expect(setup.Action.(*joeclifakes.FakeAction).ExecuteCallCount()).To(Equal(1))
	})

	It("an error to re-use value target names", func() {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.ProvideValueInitializer(nil, "x", nil),
						cli.ProvideValueInitializer(nil, "x", nil),
					),
				},
			},
		}
		_, err := app.Initialize(context.Background())
		Expect(err).To(MatchError(ContainSubstring(`errors initializing flag:`)))
		Expect(err).To(MatchError(ContainSubstring(`internal error, at "app -f" (initial timing):`)))
		Expect(err).To(MatchError(ContainSubstring(`duplicate name used: "x" (value target)`)))
	})

	It("is initialized afterwards", func() {
		var target any
		capture := func(c *cli.Context) {
			target = cli.ValueTarget(c)
		}
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.ProvideValueInitializer(nil, "x", cli.ActionOf(capture)),
					),
				},
			},
		}
		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(cli.IsInitialized(target)).To(BeTrue())
	})
})

var _ = Describe("Required", func() {

	It("returns an error if unspecified", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Value:   new(string),
					Options: cli.Required,
				},
			},
			Action: func() {},
		}
		err := app.RunContext(context.Background(), "app")
		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError("-f is required and must be specified"))
	})
})

var _ = Describe("Exits", func() {

	It("implicitly sets Boolean flag", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Options: cli.Exits,
				},
			},
			Action: func() {},
		}
		_ = app.RunContext(context.Background(), []string{"app", "-f"}...)

		flag := app.Flags[0]
		Expect(flag.Value).To(Equal(new(true)))
	})

	DescribeTable("waives the required args of the command",
		func(arguments string) {
			var ran bool
			app := &cli.App{
				Args: []*cli.Arg{{Name: "name", NArg: 2}},
				Flags: []*cli.Flag{
					{
						Name:    "f",
						Options: cli.Exits,
						Action:  func() { ran = true },
					},
				},
				Action: func() {},
			}
			args, _ := cli.Split("app " + arguments)
			err := app.RunContext(context.Background(), args...)
			Expect(err).To(Or(Not(HaveOccurred()), MatchError(ContainSubstring("exit"))))
			Expect(ran).To(BeTrue())
		},
		Entry("args omitted", "-f"),
		Entry("too few args after", "-f a"),
	)

	It("does not waive the required args when not used", func() {
		app := &cli.App{
			Args:   []*cli.Arg{{Name: "name", NArg: 1}},
			Flags:  []*cli.Flag{{Name: "f", Options: cli.Exits}},
			Action: func() {},
		}
		err := app.RunContext(context.Background(), "app")
		Expect(err).To(MatchError("expected argument"))
	})
})

var _ = Describe("Trigger", func() {

	It("invokes the action regardless of not being used", func() {
		fakeAct := new(joeclifakes.FakeAction)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Value:   new(string),
					Options: cli.Trigger,
					Action:  fakeAct,
				},
			},
			Action: func() {},
		}
		_ = app.RunContext(context.Background(), "app")
		Expect(fakeAct.ExecuteCallCount()).To(Equal(1))
	})
})

var _ = Describe("ValidatorFunc", func() {
	It("invokes the function", func() {
		e := fmt.Errorf("validator err")
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.ValidatorFunc(func(context.Context) error { return e }),
				},
			},
		}
		args, _ := cli.Split("app 0")

		err := app.RunContext(context.Background(), args...)
		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError("validator err"))
	})

	It("invokes the function at validator timing", func() {
		var actual cli.Timing
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name: "r",
					Uses: cli.ValidatorFunc(func(ctx context.Context) error {
						actual = cli.FromContext(ctx).Timing()
						return nil
					}),
				},
			},
		}
		args, _ := cli.Split("app 0")

		Expect(app.RunContext(context.Background(), args...)).To(Succeed())
		Expect(actual).To(Equal(cli.BeforeTiming))
	})

	It("runs before actions which were registered directly at validator timing", func() {
		var events []string
		stub := func(evt string) cli.ActionFunc {
			return func(*cli.Context) error {
				events = append(events, evt)
				return nil
			}
		}
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.At(cli.ValidatorTiming, stub("timing")),
						cli.ValidatorFunc(func(context.Context) error {
							events = append(events, "validator")
							return nil
						}),
					),
				},
			},
		}
		args, _ := cli.Split("app -f S")

		Expect(app.RunContext(context.Background(), args...)).To(Succeed())
		Expect(events).To(Equal([]string{"validator", "timing"}))
	})

	It("composes with the validator which was previously registered", func() {
		var events []string
		validator := func(evt string) cli.ValidatorFunc {
			return func(context.Context) error {
				events = append(events, evt)
				return fmt.Errorf("%s err", evt)
			}
		}
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(validator("first"), validator("second")),
				},
			},
		}
		args, _ := cli.Split("app -f S")

		err := app.RunContext(context.Background(), args...)

		// Each validator runs and the errors are aggregated
		Expect(events).To(Equal([]string{"first", "second"}))
		Expect(err).To(MatchError("first err\nsecond err"))
	})

	It("is an internal error to register after the Uses pipeline", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Before(cli.ValidatorFunc(func(context.Context) error { return nil })),
				},
			},
		}
		args, _ := cli.Split("app -f S")

		err := app.RunContext(context.Background(), args...)
		Expect(err).To(BeAssignableToTypeOf(&cli.InternalError{}))
		Expect(err).To(MatchError(ContainSubstring("too late")))
	})

	It("resets the behavior when nil", func() {
		var called bool
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.Pipeline(
						cli.ValidatorFunc(func(context.Context) error {
							called = true
							return nil
						}),
						cli.ValidatorFunc(nil),
					),
				},
			},
		}
		args, _ := cli.Split("app -f S")

		Expect(app.RunContext(context.Background(), args...)).To(Succeed())
		Expect(called).To(BeFalse())
	})

	Describe("Validate", func() {
		It("retrieves the value to check", func() {
			var actual int
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: new(int),
						Uses: cli.Validate(func(v int) error {
							actual = v
							return nil
						}),
					},
				},
			}
			args, _ := cli.Split("app -f 420")

			Expect(app.RunContext(context.Background(), args...)).To(Succeed())
			Expect(actual).To(Equal(420))
		})

		It("propagates the error from the function", func() {
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: new(int),
						Uses:  cli.Validate(func(int) error { return fmt.Errorf("validate err") }),
					},
				},
			}
			args, _ := cli.Split("app -f 420")

			Expect(app.RunContext(context.Background(), args...)).To(MatchError("validate err"))
		})

		It("detects an incompatible value as an internal error", func() {
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: new(string),
						Uses:  cli.Validate(func(int) error { return nil }),
					},
				},
			}
			args, _ := cli.Split("app -f S")

			err := app.RunContext(context.Background(), args...)
			Expect(err).To(BeAssignableToTypeOf(&cli.InternalError{}))
			Expect(err).To(MatchError(ContainSubstring("value is not int")))
		})
	})

	Describe("ValidateRawOccurrences", func() {
		It("retrieves the raw occurrences to check", func() {
			var actual []string
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name:    "f",
						Value:   new([]string),
						Options: cli.EachOccurrence,
						Uses: cli.ValidateRawOccurrences(func(raw []string) error {
							actual = raw
							return nil
						}),
					},
				},
			}
			args, _ := cli.Split("app -f a -f b")

			Expect(app.RunContext(context.Background(), args...)).To(Succeed())
			Expect(actual).To(Equal([]string{"a", "b"}))
		})

		It("names the flag in the resulting error", func() {
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name: "f",
						Uses: cli.ValidateRawOccurrences(func([]string) error {
							return fmt.Errorf("raw err")
						}),
					},
				},
			}
			args, _ := cli.Split("app -f S")

			err := app.RunContext(context.Background(), args...)
			Expect(err).To(BeAssignableToTypeOf(&cli.ParseError{}))
			Expect(err.(*cli.ParseError).Name).To(Equal("-f"))
		})
	})
})

var _ = Describe("ComposeValidatorFunc", func() {
	It("aggregates the errors of each validator", func() {
		validator := cli.ComposeValidatorFunc(
			func(context.Context) error { return fmt.Errorf("a") },
			nil,
			func(context.Context) error { return nil },
			func(context.Context) error { return fmt.Errorf("b") },
		)

		Expect(validator(context.Background())).To(MatchError("a\nb"))
	})

	It("preserves the error as-is when only one validator fails", func() {
		expected := cli.Exit("exit err")
		validator := cli.ComposeValidatorFunc(
			func(context.Context) error { return nil },
			func(context.Context) error { return expected },
		)

		// The type is retained rather than aggregated, which ExitCoder depends upon
		Expect(validator(context.Background())).To(BeIdenticalTo(expected))
	})

	It("is nil when no validator remains", func() {
		Expect(cli.ComposeValidatorFunc()).To(BeNil())
		Expect(cli.ComposeValidatorFunc(nil, nil)).To(BeNil())
	})
})

var _ = Describe("Before", func() {

	DescribeTable("timing examples",
		func(arguments string, actualApp func(cli.Action) *cli.App) {
			var actual = new(struct {
				IsInitializing bool
				IsBefore       bool
				CallCount      int
			})
			handler := cli.ActionFunc(func(c *cli.Context) error {
				actual.IsInitializing = c.IsInitializing()
				actual.IsBefore = c.IsBefore()
				actual.CallCount += 1
				return nil
			})
			app := actualApp(handler)
			args, _ := cli.Split(arguments)
			_ = app.RunContext(context.Background(), args...)
			Expect(actual.CallCount).To(Equal(1))
			Expect(actual.IsInitializing).To(BeFalse())
			Expect(actual.IsBefore).To(BeTrue())
		},
		Entry("app", "app", func(h cli.Action) *cli.App {
			return &cli.App{
				Uses: cli.Before(h),
			}
		}),
		Entry("command", "app r", func(h cli.Action) *cli.App {
			return &cli.App{
				Commands: []*cli.Command{
					{
						Name: "r",
						Uses: cli.Before(h),
					},
				},
			}
		}),
		Entry("arg", "app a", func(h cli.Action) *cli.App {
			return &cli.App{
				Args: []*cli.Arg{
					{
						Name: "r",
						Uses: cli.Before(h),
					},
				},
			}
		}),
		Entry("flag", "app -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  cli.Before(h),
					},
				},
			}
		}),
		Entry("persistent flag", "app c -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  cli.Before(h),
					},
				},
				Commands: []*cli.Command{
					{
						Name: "c",
					},
				},
			}
		}),
		Entry("persistent flag 2", "app c d -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  cli.Before(h),
					},
				},
				Commands: []*cli.Command{
					{
						Name: "c",
						Subcommands: []*cli.Command{
							{
								Name: "d",
							},
						},
					},
				},
			}
		}),
	)
})

var _ = Describe("Do", func() {

	var (
		handler cli.Action
		err     error
	)

	JustBeforeEach(func() {
		app := &cli.App{
			Commands: []*cli.Command{
				{
					Name: "r",
					Action: func(c *cli.Context) error {
						return c.Do(handler)
					},
				},
			},
		}

		args, _ := cli.Split("app r")
		err = app.RunContext(context.Background(), args...)
	})

	// When Do is called on an action that has timing specified, it should
	// be run later
	Context("when After timing", func() {
		var actual = new(struct {
			IsAfter   bool
			CallCount int
		})

		BeforeEach(func() {
			handler = cli.After(cli.ActionFunc(func(c *cli.Context) error {
				actual.IsAfter = c.IsAfter()
				actual.CallCount += 1
				return nil
			}))
		})

		It("applies After timing if specified", func() {
			Expect(err).NotTo(HaveOccurred())
			Expect(actual.CallCount).To(Equal(1))
			Expect(actual.IsAfter).To(BeTrue())
		})
	})

	Context("when Before timing", func() {
		BeforeEach(func() {
			handler = cli.Before(new(joeclifakes.FakeAction))
		})

		It("applies Before timing if specified", func() {
			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError(ContainSubstring("too late for requested action timing")))
		})
	})
})

var _ = Describe("After", func() {
	DescribeTable("timing examples",
		func(arguments string, actualApp func(cli.Action) *cli.App) {
			var actual = new(struct {
				IsInitializing bool
				IsAfter        bool
				CallCount      int
			})
			handler := cli.ActionFunc(func(c *cli.Context) error {
				actual.IsInitializing = c.IsInitializing()
				actual.IsAfter = c.IsAfter()
				actual.CallCount += 1
				return nil
			})
			app := actualApp(handler)
			args, _ := cli.Split(arguments)
			_ = app.RunContext(context.Background(), args...)
			Expect(actual.CallCount).To(Equal(1))
			Expect(actual.IsInitializing).To(BeFalse())
			Expect(actual.IsAfter).To(BeTrue())
		},
		Entry("app", "app", func(h cli.Action) *cli.App {
			return &cli.App{
				Uses: cli.After(h),
			}
		}),
		Entry("command", "app r", func(h cli.Action) *cli.App {
			return &cli.App{
				Commands: []*cli.Command{
					{
						Name: "r",
						Uses: cli.After(h),
					},
				},
			}
		}),
		Entry("arg", "app a", func(h cli.Action) *cli.App {
			return &cli.App{
				Args: []*cli.Arg{
					{
						Name: "r",
						Uses: cli.After(h),
					},
				},
			}
		}),
		Entry("flag", "app -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  cli.After(h),
					},
				},
			}
		}),
		Entry("local flag", "app c -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Commands: []*cli.Command{
					{
						Name: "c",
						Flags: []*cli.Flag{
							{
								Name:  "f",
								Value: cli.Bool(),
								Uses:  cli.After(h),
							},
						},
					},
				},
			}
		}),
		Entry("local flag 2", "app c d -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Commands: []*cli.Command{
					{
						Name: "c",
						Subcommands: []*cli.Command{
							{
								Name: "d",
								Flags: []*cli.Flag{
									{
										Name:  "f",
										Value: cli.Bool(),
										Uses:  cli.After(h),
									},
								},
							},
						},
					},
				},
			}
		}),
		Entry("persistent flag", "app c -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  cli.After(h),
					},
				},
				Commands: []*cli.Command{
					{
						Name: "c",
					},
				},
			}
		}),
		Entry("persistent flag 2", "app c d -f", func(h cli.Action) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: cli.Bool(),
						Uses:  cli.After(h),
					},
				},
				Commands: []*cli.Command{
					{
						Name: "c",
						Subcommands: []*cli.Command{
							{
								Name: "d",
							},
						},
					},
				},
			}
		}),
	)
})

var _ = Describe("ActionOf", func() {

	var called bool
	act := func() { called = true }

	DescribeTable("examples",
		func(thunk any) {
			var handler cli.Action
			Expect(func() {
				handler = cli.ActionOf(thunk)
			}).NotTo(Panic())

			called = false
			handler.Execute(newStubContext())
			Expect(called).To(BeTrue())
		},
		Entry("func(*cli.Context) error", func(*cli.Context) error { act(); return nil }),
		Entry("func(*cli.Context)", func(*cli.Context) { act() }),
		Entry("func(context.Context) error", func(context.Context) error { act(); return nil }),
		Entry("func(context.Context)", func(context.Context) { act() }),
		Entry("func() error", func() error { act(); return nil }),
		Entry("middleware: func(Action) Action", func(cli.Action) cli.Action { act(); return nil }),
		Entry("middleware: func(*cli.Context, Action) error", func(*cli.Context, cli.Action) error { act(); return nil }),
		Entry("middleware: func(context.Context, Action) error", func(context.Context, cli.Action) error { act(); return nil }),
		Entry("legacy action", &legacy{act}),
	)

	It("supports nil as action", func() {
		Expect(func() {
			cli.ActionOf(nil)
		}).NotTo(Panic())
	})

	It("supports error as action", func() {
		act := cli.ActionOf(errors.New("e"))
		Expect(act.Execute(context.Background())).To(MatchError("e"))
	})

	It("supports []Action as action", func() {
		f1 := new(joeclifakes.FakeAction)
		f2 := new(joeclifakes.FakeAction)
		act := cli.ActionOf([]cli.Action{f1, f2})

		act.Execute(context.Background())
		Expect(f1.ExecuteCallCount()).To(Equal(1))
		Expect(f2.ExecuteCallCount()).To(Equal(1))
	})

	It("invokes the context action", func() {
		ctx := newStubContext()
		var called int
		handlers := []cli.Action{
			cli.ActionOf(func(c context.Context) {
				called++
				Expect(c).To(BeIdenticalTo(ctx))
			}), cli.ActionOf(func(c context.Context) error {
				Expect(c).To(BeIdenticalTo(ctx))
				called++
				return nil
			}),
		}
		for _, handler := range handlers {
			handler.Execute(ctx)
		}

		Expect(called).To(Equal(2))
	})

	DescribeTable("errors",
		func(thunk any) {
			called = false

			Expect(func() { cli.ActionOf(thunk) }).To(Panic())
			Expect(called).To(BeFalse())
		},
		Entry("unknown type", func(int) error { act(); return nil }),
	)
})

var _ = Describe("events", func() {
	DescribeTable("execution order of events",
		func(arguments string, expected types.GomegaMatcher) {
			result := make([]string, 0)
			event := func(name string) cli.Action {
				return cli.ActionOf(func() {
					result = append(result, name)
				})
			}
			app := &cli.App{
				Before: event("before app"),
				Action: event("app"),
				After:  event("after app"),
				Uses: cli.Pipeline(
					cli.HookBefore("*", event("app hook before")),
					cli.HookAfter("*", event("app hook after")),
				),
				Flags: []*cli.Flag{
					{
						Name:   "global",
						Value:  cli.Bool(),
						Before: event("before --global"),
						Action: event("--global"),
						After:  event("after --global"),
					},
				},
				Commands: []*cli.Command{
					{
						Name:   "sub",
						Before: event("before sub"),
						Action: event("sub"),
						After:  event("after sub"),
						Flags: []*cli.Flag{
							{
								Name:   "local",
								Value:  cli.Bool(),
								Before: event("before --local"),
								Action: event("--local"),
								After:  event("after --local"),
							},
						},
						Subcommands: []*cli.Command{
							{
								Name:   "dom",
								Before: event("before dom"),
								After:  event("after dom"),
								Action: event("dom"),
								Flags: []*cli.Flag{
									{
										Name:   "nest",
										Value:  cli.Bool(),
										Before: event("before --nest"),
										Action: event("--nest"),
									},
								},
								Args: []*cli.Arg{
									{
										Name:   "a",
										Before: event("before a"),
										Action: event("a"),
									},
								},
							},
						},
					},
				},
			}
			args, _ := cli.Split(arguments)
			err := app.RunContext(context.Background(), args...)
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(expected)
		},
		Entry(
			"persistent flags always run before sub-command flags",
			"app sub --local --global", // despite being used after, before --global is run first
			ContainElements("before --global", "before --local"),
		),
		Entry(
			"persistent flags only run Before once",
			"app sub --global",
			WithTransform(countOccurrences, HaveKeyWithValue("before --global", 1)),
		),
		Entry(
			"sub-command call",
			"app sub",
			And(
				ContainElements("before app", "before sub"),
				ContainElements("after sub", "after app"),
			),
		),
		Entry(
			"nested command persistent flag is called",
			"app sub --global ",
			ContainElements("before --global", "--global"),
		),
		Entry(
			"doubly nested command before hooks",
			"app sub dom",
			ContainElements("before app", "before sub", "before dom", "app hook before", "dom"),
		),
		Entry(
			"doubly nested command after hooks",
			"app sub dom",
			ContainElements("dom", "after dom", "after sub", "app hook after", "after app"),
		),
	)
})

var _ = Describe("Add", func() {

	DescribeTable("examples", func(name string, expected func(context.Context) bool) {
		var success bool
		app := &cli.App{
			Uses: cli.Add(name, cli.ActionOf(func(c context.Context) {
				success = expected(c)
			})),
		}

		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(success).To(BeTrue())
	},
		Entry("flag name", "--flag", cli.AnyFlag.Matches),
		Entry("arg name", "<arg>", cli.AnyArg.Matches),
		Entry("command name", "command", cli.AnyCommand.Matches),
		Entry("value name", "<-value>", cli.AnyValueTarget.Matches),
	)
})

var _ = Describe("Pipeline", func() {
	It("invokes all actions in pipeline", func() {
		act1 := new(joeclifakes.FakeAction)
		act2 := new(joeclifakes.FakeAction)

		pipe := cli.Pipeline(act1, act2)
		pipe.Execute(newStubContext())

		Expect(act1.ExecuteCallCount()).To(Equal(1))
		Expect(act2.ExecuteCallCount()).To(Equal(1))
	})

	It("delegates to middleware when it exists", func() {
		act1 := new(joeclifakes.FakeMiddleware)
		act2 := new(joeclifakes.FakeAction)

		pipe := cli.Pipeline(act1, act2)
		pipe.Execute(newStubContext())

		Expect(act1.ExecuteWithNextCallCount()).To(Equal(1))
	})

	It("invoking middleware calls next", func() {
		act1 := new(joeclifakes.FakeMiddleware)
		act2 := new(joeclifakes.FakeAction)

		act1.ExecuteWithNextStub = func(_ context.Context, a cli.Action) error {
			return a.Execute(context.Background())
		}

		pipe := cli.Pipeline(act1, act2)
		pipe.Execute(newStubContext())

		Expect(act2.ExecuteCallCount()).To(Equal(1))
	})

	It("invoking middleware calls next two", func() {
		act1 := new(joeclifakes.FakeMiddleware)
		act2 := new(joeclifakes.FakeAction)
		act3 := new(joeclifakes.FakeAction)

		act1.ExecuteWithNextStub = func(_ context.Context, a cli.Action) error {
			return a.Execute(context.Background())
		}
		act2.ExecuteStub = func(_ context.Context) error {
			return nil
		}

		pipe := cli.Pipeline(act1, act2, act3)
		pipe.Execute(newStubContext())

		Expect(act3.ExecuteCallCount()).To(Equal(1))
	})

	It("applies context value", func() {
		act := new(joeclifakes.FakeAction)
		value := new(struct{})

		pipe := cli.Pipeline(cli.WithContextValue(privateKey("c"), value), act)
		c := newStubContext()
		c.SetContext(context.Background())
		pipe.Execute(c)

		Expect(act.ExecuteCallCount()).To(Equal(1))

		ctx := act.ExecuteArgsForCall(0)
		Expect(ctx.Value(privateKey("c"))).To(Equal(value))
	})

	It("appends to the pipeline in order", func() {
		calls := trackCalls()
		makeAction := calls.makeAction
		pipe := cli.Pipeline(makeAction("1"), makeAction("2"), makeAction("3"))
		pipe.Execute(context.Background())

		Expect(calls.called).To(Equal([]string{"1", "2", "3"}))
	})

	It("flattens nested pipelines and invokes in order", func() {
		calls := trackCalls()
		makeAction := calls.makeAction
		var act1 cli.Action
		act2 := makeAction("2")
		act1a := makeAction("1a")
		act1b := makeAction("1b")
		act1 = cli.Pipeline(act1a, act1b)
		pipe := cli.Pipeline(cli.Pipeline(act1, act2))
		pipe.Execute(context.Background())
		Expect(calls.called).To(Equal([]string{"1a", "1b", "2"}))
		Expect(cli.PipelineContents(pipe)).To(HaveLen(3))
	})
})

var _ = Describe("printing", func() {

	DescribeTableSubtree("examples", func(printf cli.Action) {
		It("writes to Stderr when nil", func() {
			var buffer bytes.Buffer
			app := &cli.App{
				Action: printf,
				Stderr: &buffer,
			}
			_ = app.RunContext(context.Background(), "app")
			Expect(buffer.String()).To(Equal("special case stderr\n"))
		})

	},
		Entry("Fprint", cli.Fprint(nil, "special case stderr\n")),
		Entry("Fprintln", cli.Fprintln(nil, "special case stderr")),
		Entry("Fprint", cli.Fprintf(nil, "special %s stderr%s", "case", "\n")),
	)

})

var _ = Describe("Error", func() {

	DescribeTable("examples", func(act cli.Action, expected OmegaMatcher) {
		app := &cli.App{
			Action: act,
		}
		err := app.RunContext(context.Background(), "app")
		Expect(err).To(expected)
	},
		Entry("Errorf", cli.Error("e"), MatchError("e")),
		Entry("Errorf", cli.Errorf("typical error message: %s", "arg"), MatchError("typical error message: arg")),
	)

})

var _ = Describe("HandleSignal", Ordered, func() {

	BeforeAll(func() {
		SkipOnWindows()
		signal.Reset(os.Interrupt) // remove ginkgo signal handling
	})

	It("can use context done", func() {
		proc, err := os.FindProcess(os.Getpid())
		if err != nil {
			Fail(err.Error())
		}

		// Simulate ^C being pressed
		sigc := make(chan os.Signal, 1)
		signal.Notify(sigc, os.Interrupt)

		go func() {
			<-sigc
			signal.Stop(sigc)
		}()

		app := &cli.App{
			Name: "any",
			Uses: cli.HandleSignal(os.Interrupt),
			Before: func() {
				// Simulate user key press when app is ready
				proc.Signal(os.Interrupt)
			},
			Action: func(c context.Context) error {
				select {
				case <-time.After(2 * time.Second):
					return fmt.Errorf("expected signal to be handled within action before timeout")
				case <-c.Done():
					return fmt.Errorf("expected output error")
				}
			},
		}

		err = app.RunContext(context.Background(), "app")

		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError("expected output error"))
	})
})

var _ = Describe("Timeout", func() {

	It("can use context done", func() {
		app := &cli.App{
			Name: "any",
			Uses: cli.Timeout(200 * time.Millisecond),
			Action: func(c context.Context) error {
				select {
				case <-time.After(1 * time.Second):
					return fmt.Errorf("expected proper timeout to be handled within action")
				case <-c.Done():
					return fmt.Errorf("expected output error")
				}
			},
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError("expected output error"))
	})

	It("provides a flag prototype with a conventional Duration default", func() {
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Name: "timeout",
					Uses: cli.Timeout(),
				},
			},
			Action: func(_ context.Context) error {
				return nil
			},
		}

		err := app.RunContext(context.Background(), "app", "--timeout", "5s")
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Value).To(BeAssignableToTypeOf(new(time.Duration)))
	})

	It("derives the duration from the flag where it was used when omitted", func() {
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Name: "timeout",
					Uses: cli.Timeout(),
				},
			},
			Action: func(c context.Context) error {
				select {
				case <-time.After(1 * time.Second):
					return fmt.Errorf("expected proper timeout to be handled within action")
				case <-c.Done():
					return fmt.Errorf("expected output error")
				}
			},
		}

		err := app.RunContext(context.Background(), "app", "--timeout", "200ms")

		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError("expected output error"))
	})

	It("is an internal error to use without ever specifying a duration", func() {
		app := &cli.App{
			Name: "any",
			Uses: cli.Timeout(),
			Action: func(_ context.Context) error {
				return nil
			},
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).To(BeAssignableToTypeOf(&cli.InternalError{}))
	})
})

var _ = Describe("SetContext", func() {

	It("rejects a context derived from *Context itself", func() {
		app := &cli.App{
			Name: "any",
			Uses: cli.Before(cli.ActionFunc(func(c *cli.Context) error {
				ctx, cancel := context.WithCancel(c)
				defer cancel()
				return c.SetContext(ctx)
			})),
		}

		err := app.RunContext(context.Background(), "app")
		Expect(err).To(MatchError(cli.ErrContextCycle))
	})

	It("allows a context derived from Context()", func() {
		var actual any
		app := &cli.App{
			Name: "any",
			Uses: cli.Before(cli.ActionFunc(func(c *cli.Context) error {
				return c.SetContext(context.WithValue(c.Context(), privateKey("k"), "v"))
			})),
			Action: func(c *cli.Context) {
				actual = c.Value(privateKey("k"))
			},
		}

		err := app.RunContext(context.Background(), "app")
		Expect(err).NotTo(HaveOccurred())
		Expect(actual).To(Equal("v"))
	})
})

var _ = Describe("Once", func() {

	It("executes only once", func() {
		var calls atomic.Int32

		action := cli.Once(cli.ActionOf(func() error {
			calls.Add(1)
			return nil
		}))

		err := action.Execute(context.Background())
		Expect(err).NotTo(HaveOccurred())

		err = action.Execute(context.Background())
		Expect(err).NotTo(HaveOccurred())

		Expect(int(calls.Load())).To(Equal(1))
	})

	It("propagates error", func() {
		wantErr := errors.New("action failed")
		var calls atomic.Int32

		action := cli.Once(cli.ActionOf(func(_ context.Context) error {
			calls.Add(1)
			return wantErr
		}))

		err := action.Execute(context.Background())
		Expect(err).To(MatchError(wantErr))

		err = action.Execute(context.Background())
		Expect(err).To(MatchError(wantErr))

		Expect(int(calls.Load())).To(Equal(1))
	})

})

var _ = Describe("Recover", func() {

	It("will print out the debug stack", func() {
		var capture bytes.Buffer
		app := &cli.App{
			Name:   "any",
			Stderr: &capture,
			Action: cli.Recover(cli.ActionFunc(func(_ *cli.Context) error {
				panic("panic in action")
			})),
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError(`internal error, at "any" (after timing): panic in action`))
		Expect(capture.String()).To(ContainSubstring("runtime/debug.Stack()"))
	})

	It("can be used as middleware", func() {
		app := &cli.App{
			Name:   "any",
			Stderr: io.Discard,
			Action: cli.Pipeline(
				cli.Recover,
				func() {
					// this intervening action is fine
				},
				func() {
					panic("panic in action")
				},
			),
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError(`internal error, at "any" (after timing): panic in action`))
	})
})

var _ = Describe("SuppressError", func() {

	It("will print out the debug stack", func() {
		var capture bytes.Buffer
		var called bool
		app := &cli.App{
			Name:   "any",
			Stderr: &capture,
			Action: cli.SuppressError(cli.ActionFunc(func(_ *cli.Context) error {
				called = true
				return fmt.Errorf("not me")
			})),
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(called).To(BeTrue())
	})

	It("can be used as middleware", func() {
		var called bool
		app := &cli.App{
			Name:   "any",
			Stderr: io.Discard,
			Action: cli.Pipeline(
				cli.SuppressError,
				func() {
					// this intervening action is fine
				},
				func() error {
					called = true
					return fmt.Errorf("not me")
				},
			),
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(called).To(BeTrue())
	})
})

var _ = Describe("Data", func() {

	type (
		privateKey       struct{}
		targetLookupData interface {
			LookupData(any) (any, bool)
		}
	)

	DescribeTable("private key", func(add func(cli.Action) cli.Action) {
		var actual any
		app := &cli.App{
			Name: "any",
			Uses: add(cli.Pipeline(
				cli.Data(privateKey{}, "value"),
				cli.ActionFunc(func(c *cli.Context) error {
					actual, _ = c.Target().(targetLookupData).LookupData(privateKey{})
					return nil
				}),
			)),
		}

		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(actual).To(Equal("value"))
	},
		Entry("flag", func(a cli.Action) cli.Action { return cli.AddFlag(&cli.Flag{Name: "f", Uses: a}) }),
		Entry("command", func(a cli.Action) cli.Action { return cli.AddCommand(&cli.Command{Name: "c", Uses: a}) }),
		Entry("arg", func(a cli.Action) cli.Action { return cli.AddArg(&cli.Arg{Name: "a", Uses: a}) }),
	)
})

var _ = Describe("Prototype", func() {

	DescribeTable("examples", func(proto cli.Prototype, expected Fields) {
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Uses:    proto,
					Options: cli.Required,
					EnvVars: []string{"V"},
					Data:    map[string]any{"A": 1},
				},
			},
			Args: []*cli.Arg{
				{
					Uses:    proto,
					Options: cli.Required,
					EnvVars: []string{"V"},
					Data:    map[string]any{"A": 1},
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(app.Flags[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
		Expect(app.Args[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("DefaultText", cli.Prototype{DefaultText: "e"}, Fields{"DefaultText": Equal("e")}),
		Entry("Description", cli.Prototype{Description: "d"}, Fields{"Description": Equal("d")}),
		Entry("FilePath", cli.Prototype{FilePath: "f"}, Fields{"FilePath": Equal("f")}),
		Entry("Category", cli.Prototype{Category: "f"}, Fields{"Category": Equal("f")}),
		Entry("HelpText", cli.Prototype{HelpText: "new help text"}, Fields{"HelpText": Equal("new help text")}),
		Entry("ManualText", cli.Prototype{ManualText: "explain"}, Fields{"ManualText": Equal("explain")}),
		Entry("Name", cli.Prototype{Name: "nom"}, Fields{"Name": Equal("nom")}),
		Entry("UsageText", cli.Prototype{UsageText: "nom"}, Fields{"UsageText": Equal("nom")}),
		Entry("Options", cli.Prototype{Options: cli.Hidden}, Fields{"Options": Equal(cli.Hidden | cli.Required)}),
		Entry("EnvVars", cli.Prototype{EnvVars: []string{"A"}}, Fields{"EnvVars": Equal([]string{"V", "A"})}),
		Entry("Data", cli.Prototype{Data: map[string]any{"B": 3}}, Fields{"Data": Equal(map[string]any{"A": 1, "B": 3})}),
		Entry("Value", cli.Prototype{Value: new(time.Duration)}, Fields{"Value": Equal(new(time.Duration))}),
		Entry("Completion", cli.Prototype{
			Completion: cli.CompletionFunc(func(*cli.Context) []cli.CompletionItem {
				return nil
			}),
		}, Fields{"Completion": Not(BeNil())}),
	)

	DescribeTable("Command examples", func(proto cli.Prototype, expected Fields) {
		app := &cli.App{
			Name:   "any",
			Stderr: io.Discard,
			Commands: []*cli.Command{
				{
					Uses:    proto,
					Data:    map[string]any{"A": 1},
					Options: cli.RightToLeft,
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(app.Commands[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("Add flag", cli.Prototype{Add: map[string]cli.Action{"-f": nil}}, Fields{"Flags": HaveLen(1)}),
		Entry("Add command", cli.Prototype{Add: map[string]cli.Action{"c": nil}}, Fields{"Subcommands": HaveLen(1)}),
		Entry("Add arg", cli.Prototype{Add: map[string]cli.Action{"<a>": nil}}, Fields{"Args": HaveLen(1)}),
		Entry("Description", cli.Prototype{Description: "d"}, Fields{"Description": Equal("d")}),
		Entry("Category", cli.Prototype{Category: "f"}, Fields{"Category": Equal("f")}),
		Entry("HelpText", cli.Prototype{HelpText: "new help text"}, Fields{"HelpText": Equal("new help text")}),
		Entry("ManualText", cli.Prototype{ManualText: "explain"}, Fields{"ManualText": Equal("explain")}),
		Entry("Name", cli.Prototype{Name: "nom"}, Fields{"Name": Equal("nom")}),
		Entry("UsageText", cli.Prototype{UsageText: "nom"}, Fields{"UsageText": Equal("nom")}),
		Entry("Options", cli.Prototype{Options: cli.Hidden}, Fields{"Options": Equal(cli.Hidden | cli.RightToLeft)}),
		Entry("Data", cli.Prototype{Data: map[string]any{"B": 3}}, Fields{"Data": Equal(map[string]any{"A": 1, "B": 3})}),
		Entry("Completion", cli.Prototype{
			Completion: cli.CompletionFunc(func(*cli.Context) []cli.CompletionItem {
				return nil
			}),
		}, Fields{"Completion": Not(BeNil())}),
	)

	Describe("Data", func() {

		var (
			checked bool

			checkData cli.ActionFunc = func(c *cli.Context) error {
				actual, _ := c.LookupData("X")
				Expect(actual).To(Equal(0))
				checked = true
				return nil
			}

			proto = cli.Prototype{Data: map[string]any{"X": 0}, Uses: checkData}
		)
		Describe("doesn't panic on setting Data", func() {

			DescribeTable("examples", func(v any) {
				app := &cli.App{
					Name: "any",
					Uses: cli.Pipeline(v),
				}

				checked = false
				_, _ = app.Initialize(context.Background())
				Expect(checked).To(BeTrue())
			},

				// These have Data set to nil, which other tests don't account for
				Entry("flag", cli.Add(&cli.Flag{Name: "f"}, proto)),
				Entry("command", cli.Add(&cli.Command{Name: "c"}, proto)),
				Entry("arg", cli.Add(&cli.Arg{Name: "a"}, proto)),
			)
		})

	})

	Describe("Value targets", func() {

		var (
			checked bool

			checkValueTargets cli.ActionFunc = func(c *cli.Context) error {
				actual := cli.ValueTargets(c.Target())
				Expect(actual).To(HaveLen(1))
				checked = true
				return nil
			}

			proto = cli.Prototype{Add: map[string]cli.Action{"<-expr>": nil}, Uses: checkValueTargets}
		)
		Describe("obtains the value targets", func() {

			DescribeTable("examples", func(v any) {
				app := &cli.App{
					Name: "any",
					Uses: cli.Pipeline(v),
				}

				checked = false
				_, _ = app.Initialize(context.Background())
				Expect(checked).To(BeTrue())
			},
				Entry("flag", cli.Add(&cli.Flag{Name: "f"}, proto)),
				Entry("command", cli.Add(&cli.Command{Name: "c"}, proto)),
				Entry("arg", cli.Add(&cli.Arg{Name: "a"}, proto)),
			)
		})

	})

	DescribeTable("preserve existing values", func(proto cli.Prototype, expected Fields) {
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Uses:        proto,
					Value:       new(int),
					DefaultText: "existing DefaultText",
					HelpText:    "existing HelpText",
					ManualText:  "existing ManualText",
					UsageText:   "existing UsageText",
					Description: "existing Description",
					Category:    "existing Category",
				},
			},
			Args: []*cli.Arg{
				{
					Uses:        proto,
					Value:       new(int),
					DefaultText: "existing DefaultText",
					HelpText:    "existing HelpText",
					ManualText:  "existing ManualText",
					UsageText:   "existing UsageText",
					Description: "existing Description",
					Category:    "existing Category",
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(app.Flags[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
		Expect(app.Args[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("DefaultText", cli.Prototype{DefaultText: "e"}, Fields{"DefaultText": Equal("existing DefaultText")}),
		Entry("Description", cli.Prototype{Description: "d"}, Fields{"Description": Equal("existing Description")}),
		Entry("Category", cli.Prototype{Category: "d"}, Fields{"Category": Equal("existing Category")}),
		Entry("HelpText", cli.Prototype{HelpText: "e"}, Fields{"HelpText": Equal("existing HelpText")}),
		Entry("ManualText", cli.Prototype{ManualText: "d"}, Fields{"ManualText": Equal("existing ManualText")}),
		Entry("UsageText", cli.Prototype{UsageText: "d"}, Fields{"UsageText": Equal("existing UsageText")}),
		Entry("FilePath", cli.Prototype{FilePath: "f"}, Fields{"FilePath": Equal("f")}),
		Entry("Name", cli.Prototype{Name: "nom"}, Fields{"Name": Equal("nom")}),
		Entry("Value", cli.Prototype{Value: new(time.Duration)}, Fields{"Value": Equal(new(int))}),
	)

	DescribeTable("flag-only examples", func(proto cli.Prototype, expected Fields) {
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Uses:    proto,
					Aliases: []string{"r"},
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(app.Flags[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("Aliases", cli.Prototype{Aliases: []string{"age"}}, Fields{"Aliases": Equal([]string{"r", "age"})}),
	)

	DescribeTable("arg-only examples", func(proto cli.Prototype, expected Fields) {
		app := &cli.App{
			Name: "any",
			Args: []*cli.Arg{
				{
					Uses: proto,
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(app.Args[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("NArg", cli.Prototype{NArg: -2}, Fields{"NArg": Equal(-2)}),
	)

	DescribeTable("command-only examples", func(proto cli.Prototype, expected Fields) {
		app := &cli.App{
			Name: "any",
			Commands: []*cli.Command{
				{
					Uses:    proto,
					Aliases: []string{"r"},
				},
			},
			Stderr: io.Discard,
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(app.Commands[0]).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("Aliases", cli.Prototype{Aliases: []string{"age"}}, Fields{"Aliases": Equal([]string{"r", "age"})}),
	)

	It("does not return timing mismatch error", func() {
		act1 := new(joeclifakes.FakeAction)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "b",
					Action: cli.Prototype{
						Uses: act1,
					},
				},
			},
		}

		args, _ := cli.Split("app -b d")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(act1.ExecuteCallCount()).To(Equal(0))
	})

	It("ensures value inside nested prototype (addresses bug)", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					// The inner prototype value should not apply because
					// the outer should have cleared the owner bit
					Name: "b",
					Uses: cli.Prototype{
						Value: new(bool),
						Uses: cli.Prototype{
							Value: new(string),
						},
					},
					Action: act,
				},
			},
		}
		args, _ := cli.Split("app -b")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		value := act.ExecuteArgsForCall(0).Value("")
		Expect(value).To(BeTrue())
	})

	It("ensures middleware handling", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Uses: &cli.Prototype{
				Uses: cli.Pipeline(
					cli.WithContextValue(privateKey("o"), "s"),
				),
			},
			Action: act,
		}
		args, _ := cli.Split("app")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		value := act.ExecuteArgsForCall(0).Value(privateKey("o"))
		Expect(value).To(Equal("s"))
	})

	It("does not generate errors at invalid timing", func() {

		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Name: "f",
					Before: &cli.Prototype{
						Category: "c",
					},
					Action: &cli.Prototype{
						Category: "c",
					},
					After: &cli.Prototype{
						Category: "c",
					},
				},
			},
		}

		err := app.RunContext(context.Background(), []string{"app", "-f", "s"}...)
		Expect(err).NotTo(HaveOccurred())
	})

	DescribeTable("value target examples", func(proto cli.Prototype, expected Fields) {
		value := new(protoValue)
		app := &cli.App{
			Name: "any",
			Args: []*cli.Arg{
				{
					Uses: cli.ProvideValueInitializer(value, "v", proto),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(value).To(PointTo(MatchFields(IgnoreExtras, expected)))
	},
		Entry("Name", cli.Prototype{Name: "n"}, Fields{"Name": Equal("n")}),
		Entry("Description", cli.Prototype{Description: "d"}, Fields{"Description": Equal("d")}),
		Entry("Category", cli.Prototype{Category: "f"}, Fields{"Category": Equal("f")}),
		Entry("HelpText", cli.Prototype{HelpText: "new help text"}, Fields{"HelpText": Equal("new help text")}),
		Entry("ManualText", cli.Prototype{ManualText: "explain"}, Fields{"ManualText": Equal("explain")}),
		Entry("UsageText", cli.Prototype{UsageText: "nom"}, Fields{"UsageText": Equal("nom")}),
		Entry("DefaultText", cli.Prototype{DefaultText: "def"}, Fields{"DefaultText": Equal("def")}),
		Entry("Options", cli.Prototype{Options: cli.Hidden}, Fields{"Hidden": BeTrue()}),
		Entry("Data", cli.Prototype{Data: map[string]any{"B": 3}}, Fields{"Data": Equal(map[string]any{"B": 3})}),
		Entry("Aliases", cli.Prototype{Aliases: []string{"B"}}, Fields{"Aliases": Equal([]string{"B"})}),
		Entry("Required", cli.Prototype{Options: cli.Required}, Fields{"Required": BeTrue()}),
		Entry("Numeric", cli.Prototype{Options: cli.Numeric}, Fields{"Numeric": BeTrue()}),
	)

	DescribeTableSubtree("value target empty examples", func(expected Fields) {

		It("does not copy empty values to target", func() {

			var proto cli.Prototype
			value := &protoValue{
				Name:        "n",
				Description: "d",
				Category:    "f",
				HelpText:    "new help text",
				ManualText:  "explain",
				UsageText:   "nom",
				DefaultText: "d",
			}
			app := &cli.App{
				Name: "any",
				Args: []*cli.Arg{
					{
						Uses: cli.ProvideValueInitializer(value, "v", proto),
					},
				},
			}

			_ = app.RunContext(context.Background(), "app")
			Expect(value).To(PointTo(MatchFields(IgnoreExtras, expected)))
		})

		It("does not overwrite existing values to target via field convention", func() {

			proto := cli.Prototype{
				Name:        "clobberin' time",
				Description: "clobberin' time",
				Category:    "clobberin' time",
				HelpText:    "clobberin' time",
				ManualText:  "clobberin' time",
				UsageText:   "clobberin' time",
				DefaultText: "clobberin' time",
			}
			value := &protoValue{
				Name:        "n",
				Description: "d",
				Category:    "f",
				HelpText:    "new help text",
				ManualText:  "explain",
				UsageText:   "nom",
				DefaultText: "d",
			}
			app := &cli.App{
				Name: "any",
				Args: []*cli.Arg{
					{
						Uses: cli.ProvideValueInitializer(value, "v", proto),
					},
				},
			}

			_ = app.RunContext(context.Background(), "app")
			Expect(value).To(PointTo(MatchFields(IgnoreExtras, expected)))
		})
	},
		Entry("Name", Fields{"Name": Equal("n")}),
		Entry("Description", Fields{"Description": Equal("d")}),
		Entry("Category", Fields{"Category": Equal("f")}),
		Entry("HelpText", Fields{"HelpText": Equal("new help text")}),
		Entry("ManualText", Fields{"ManualText": Equal("explain")}),
		Entry("UsageText", Fields{"UsageText": Equal("nom")}),
		Entry("DefaultText", Fields{"DefaultText": Equal("d")}),
	)
})

type protoValue struct {
	Name        string
	Category    string
	HelpText    string
	ManualText  string
	UsageText   string
	Aliases     []string
	Description string
	DefaultText string
	Data        map[string]any
	Hidden      bool
	Required    bool
	Numeric     bool
}

func (p *protoValue) SetName(v string)        { p.Name = v }
func (p *protoValue) SetCategory(v string)    { p.Category = v }
func (p *protoValue) SetHidden(v bool)        { p.Hidden = v }
func (p *protoValue) SetHelpText(v string)    { p.HelpText = v }
func (p *protoValue) SetManualText(v string)  { p.ManualText = v }
func (p *protoValue) SetUsageText(v string)   { p.UsageText = v }
func (p *protoValue) SetDescription(v string) { p.Description = v }
func (p *protoValue) SetDefaultText(v string) { p.DefaultText = v }
func (p *protoValue) SetAliases(v []string)   { p.Aliases = v }
func (p *protoValue) SetRequired(v bool)      { p.Required = v }
func (p *protoValue) SetNumeric(v bool)       { p.Numeric = v }
func (p *protoValue) SetData(k string, v any) {
	if p.Data == nil {
		p.Data = map[string]any{}
	}
	p.Data[k] = v
}

var _ = Describe("Setup", func() {

	It("returns timing mismatch error", func() {
		app := &cli.App{
			Name: "app",
			Action: cli.Setup{
				Uses: func() {},
			},
		}

		err := app.RunContext(context.Background(), "app")

		Expect(err).To(HaveOccurred())
		Expect(errors.Is(err, cli.ErrTimingTooLate)).To(BeTrue())
		Expect(errors.Unwrap(err)).To(Equal(cli.ErrTimingTooLate))
		Expect(err.(*cli.InternalError).Path.String()).To(Equal("app"))
		Expect(err.Error()).To(Equal(`internal error, at "app" (action timing): too late for requested action timing`))
	})

	It("ensures middleware handling", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Uses: &cli.Setup{
				Uses: cli.Pipeline(
					// This nested pipeline needs to propagate its middleware
					cli.WithContextValue(privateKey("o"), "s"),
				),
			},
			Action: act,
		}
		args, _ := cli.Split("app")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		value := act.ExecuteArgsForCall(0).Value(privateKey("o"))
		Expect(value).To(Equal("s"))
	})

	It("ensures middleware handling", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Uses: cli.Pipeline(
				&cli.Setup{
					// This nested pipeline needs to propagate its middleware
					Uses: cli.WithContextValue(privateKey("o"), "s"),
				},
			),
			Action: act,
		}
		args, _ := cli.Split("app")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		value := act.ExecuteArgsForCall(0).Value(privateKey("o"))
		Expect(value).To(Equal("s"))
	})
})

var _ = Describe("FlagSetup", func() {
	It("is called to apply to the flag", func() {
		var called bool
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Name: "ok",
					Uses: cli.FlagSetup(func(f *cli.Flag) {
						Expect(f.Name).To(Equal("ok"))
						called = true
					}),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(called).To(BeTrue())
	})

	It("is ignored on non-Flag", func() {
		var called bool
		app := &cli.App{
			Name: "any",
			Args: []*cli.Arg{
				{
					Name: "ok",
					Uses: cli.FlagSetup(func(_ *cli.Flag) {
						called = true
					}),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(called).To(BeFalse())
	})
})

var _ = Describe("ArgSetup", func() {
	It("is called to apply to the Arg", func() {
		var called bool
		app := &cli.App{
			Name: "any",
			Args: []*cli.Arg{
				{
					Name: "ok",
					Uses: cli.ArgSetup(func(a *cli.Arg) {
						Expect(a.Name).To(Equal("ok"))
						called = true
					}),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(called).To(BeTrue())
	})

	It("is ignored on non-Arg", func() {
		var called bool
		app := &cli.App{
			Name: "any",
			Flags: []*cli.Flag{
				{
					Name: "ok",
					Uses: cli.ArgSetup(func(_ *cli.Arg) {
						called = true
					}),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(called).To(BeFalse())
	})
})

var _ = Describe("CommandSetup", func() {
	It("is called to apply to the Command", func() {
		var called bool
		app := &cli.App{
			Name:   "any",
			Stderr: io.Discard,
			Commands: []*cli.Command{
				{
					Name: "ok",
					Uses: cli.CommandSetup(func(c *cli.Command) {
						Expect(c.Name).To(Equal("ok"))
						called = true
					}),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(called).To(BeTrue())
	})

	It("can apply to inherited command scope", func() {
		var called bool
		var which string
		app := &cli.App{
			Name: "root",
			Flags: []*cli.Flag{
				{
					Name: "ok",
					Uses: cli.CommandSetup(func(c *cli.Command) {
						called = true
						which = c.Name
					}),
				},
			},
		}

		_ = app.RunContext(context.Background(), "app")
		Expect(called).To(BeTrue())
		Expect(which).To(Equal("root"))
	})
})

var _ = Describe("PreventSetup", func() {
	var (
		flagSetup = func(thunk func()) cli.Action {
			return cli.FlagSetup(func(*cli.Flag) {
				thunk()
			})
		}
		argSetup = func(thunk func()) cli.Action {
			return cli.ArgSetup(func(*cli.Arg) {
				thunk()
			})
		}
		commandSetup = func(thunk func()) cli.Action {
			return cli.CommandSetup(func(*cli.Command) {
				thunk()
			})
		}
	)

	It("when used, it skips built-in flags", func() {
		// Ordinarily, the flags --help, --version,
		// and the completion flags get defined. When PreventSetup
		// is present on the app, these are skipped
		app := &cli.App{
			Options: cli.PreventSetup,
		}

		_, _ = app.Initialize(context.Background())
		cmd, _ := app.Command("")
		Expect(cmd.Flags).To(BeEmpty())
	})

	DescribeTable("entry", func(create func(func()) *cli.App) {
		thunk := func() {
			Fail("should not call setup method")
		}
		app := create(thunk)

		args, _ := cli.Split("app")
		err := app.RunContext(context.Background(), args...)

		Expect(err).NotTo(HaveOccurred())
	},
		Entry("flag", func(t func()) *cli.App {
			return &cli.App{
				Flags: []*cli.Flag{
					{
						Name:    "f",
						Options: cli.PreventSetup,
						Uses:    flagSetup(t),
					},
				},
			}
		}),
		Entry("arg", func(t func()) *cli.App {
			return &cli.App{
				Args: []*cli.Arg{
					{
						Options: cli.PreventSetup,
						Uses:    argSetup(t),
					},
				},
			}
		}),
		Entry("command", func(t func()) *cli.App {
			return &cli.App{
				Stderr: io.Discard,
				Commands: []*cli.Command{
					{
						Options: cli.PreventSetup,
						Name:    "sub",
						Uses:    commandSetup(t),
					},
				},
				Action: func() {}, // override default help screen
			}
		}),
		Entry("flag recursive", func(t func()) *cli.App {
			return &cli.App{
				Options: cli.PreventSetup,
				Flags: []*cli.Flag{
					{
						Name: "f",
						Uses: flagSetup(t),
					},
				},
			}
		}),
		Entry("flag via command recursive", func(t func()) *cli.App {
			return &cli.App{
				Options: cli.PreventSetup,
				Stderr:  io.Discard,
				Commands: []*cli.Command{
					{
						Name: "c_",
						Flags: []*cli.Flag{
							{
								Name: "f",
								Uses: flagSetup(t),
							},
						},
					},
				},
				Action: func() {}, // override default help screen
			}
		}),
	)
})

var _ = Describe("HookAfter", func() {

	It("flag can hook itself", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.HookAfter("", cli.Data("ok", "2")),
				},
			},
		}
		err := app.RunContext(context.Background(), []string{"app", "-f", "_"}...)
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Data).To(HaveKeyWithValue("ok", "2"))
	})

	DescribeTable("examples",
		func(a *cli.App) {
			err := a.RunContext(context.Background(), []string{"app", "-f", "_"}...)
			cmd, _ := a.Command("")
			Expect(err).NotTo(HaveOccurred())
			Expect(cmd.Data).To(HaveKeyWithValue("f", "set"))
		},
		Entry(
			"in action",
			&cli.App{
				Action: cli.HookAfter("*", cli.Data("f", "set")),
				Flags: []*cli.Flag{
					{
						Name: "f",
					},
				},
			}),
		Entry(
			"implies self using empty string",
			&cli.App{
				Action: cli.HookAfter("", cli.Data("f", "set")),
				Flags: []*cli.Flag{
					{
						Name: "f",
					},
				},
			}),
		Entry(
			"in flag action delegating to parent command",
			&cli.App{
				Flags: []*cli.Flag{
					{
						Name: "f",
						Action: func(c *cli.Context) error {
							return c.Parent().HookAfter("", cli.Data("f", "set"))
						},
					},
				},
			}),
	)
})

var _ = Describe("HookBefore", func() {

	It("flag can hook itself", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "f",
					Uses: cli.HookBefore("", cli.Data("ok", "2")),
				},
			},
		}
		err := app.RunContext(context.Background(), []string{"app", "-f", "_"}...)
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Data).To(HaveKeyWithValue("ok", "2"))
	})

	It("flag can hook a contained value initializer", func() {
		valueInit := &haveArgs{
			Args: cli.Args("z", new(int)),
		}
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:  "f",
					Value: valueInit,
					Uses: cli.Pipeline(
						cli.ProvideValueInitializer(valueInit, "value", nil),
						cli.HookBefore("<-value>", cli.Data("ok", "4")),
					),
				},
			},
		}
		err := app.RunContext(context.Background(), []string{"app", "-f", "_"}...)
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Value.(*haveArgs).Data).To(HaveKeyWithValue(any("ok"), "4"))
	})

	Describe("flag can hook contained arg", func() {

		DescribeTable("examples", func(pattern string) {
			valueInit := &haveArgs{
				Args: cli.Args("z", new(int)),
			}
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "f",
						Value: valueInit,
						Uses: cli.Pipeline(
							cli.ProvideValueInitializer(valueInit, "value", nil),
							cli.HookBefore(pattern, cli.Data("ok", "4")),
						),
					},
				},
			}

			_ = app.RunContext(context.Background(), []string{"app", "-f", "_"}...)
			Expect(app.Flags[0].Value.(*haveArgs).LocalArgs()[0].Data).To(HaveKeyWithValue("ok", "4"))
		},
			Entry("direct name", "<z>"),
			Entry("flag name", "-f <-value> <z>"),
			Entry("full name", "* -f <-value> <z>"),
			Entry("value initializer name", "<-value> <z>"),
		)
	})

	DescribeTable("errors",
		func(a *cli.App) {
			err := a.RunContext(context.Background(), []string{"app", "-f", "_"}...)
			Expect(err).To(HaveOccurred())
			Expect(err).To(MatchError(cli.ErrTimingTooLate))
		},
		Entry(
			"in action",
			&cli.App{
				Action: cli.HookBefore("*", nil),
				Flags: []*cli.Flag{
					{
						Name: "f",
					},
				},
			}),
		Entry(
			"delegated to parent in action",
			&cli.App{
				Flags: []*cli.Flag{
					{
						Name:   "f",
						Action: cli.Implies("other", ""), // works by using a hook on parent command
					},
				},
			}),
	)
})

var _ = Describe("Customize", func() {
	DescribeTable("examples",
		func(uses cli.Action, expected func(app *cli.App)) {
			valueInit := &haveArgs{
				Args: cli.Args("m", new(int)),
			}
			app := &cli.App{
				Flags: []*cli.Flag{
					{
						Name: "flag",
					},
				},
				Args: []*cli.Arg{
					{
						Name:  "arg",
						Value: valueInit,
						Uses: cli.Pipeline(
							cli.Data("arg", 1),
							cli.ProvideValueInitializer(valueInit, "value", nil),
						),
					},
				},
				Commands: []*cli.Command{
					{
						Name: "sub",
						Flags: []*cli.Flag{
							{
								Name: "goflag",
							},
						},
					},
					{
						Name:  "dom",
						Flags: []*cli.Flag{},
					},
				},
				Uses: uses,
			}
			_, err := app.Initialize(context.Background())
			Expect(err).NotTo(HaveOccurred())
			expected(app)
		},

		Entry("customizes a flag",
			cli.Customize("--flag", cli.Data("match", "flag")),
			func(app *cli.App) {
				Expect(app.Flags[0].Data).To(HaveKeyWithValue("match", "flag"))
			}),

		Entry("customizes flags recursively within commands",
			cli.Customize("--goflag", cli.Data("match", "goflag")),
			func(app *cli.App) {
				Expect(app.Commands[0].Flags[0].Data).To(
					HaveKeyWithValue("match", "goflag"),
				)
			}),

		Entry("customizes a command",
			cli.Customize("sub", cli.Hidden),
			func(app *cli.App) {
				root, _ := app.Command("")
				Expect(root.VisibleSubcommands()).To(HaveLen(1 + 2)) // Includes "help" and "version"
			}),

		Entry("customizes a command that was renamed",
			cli.Customize("sub", cli.Name("par")),
			func(app *cli.App) {
				root, _ := app.Command("")
				cmd, _ := root.Command("par")
				Expect(cmd).NotTo(BeNil())
			}),

		Entry("customizes an arg",
			cli.Customize("<arg>", cli.Name("renamed")),
			func(app *cli.App) {
				root, _ := app.Command("")
				arg, _ := root.Arg(0)
				Expect(arg.Name).To(Equal("renamed"))
			}),

		Entry("customizes an arg within a value",
			cli.Customize("<arg> <-value> <m>", cli.Name("renamed")),
			func(app *cli.App) {
				root, _ := app.Command("")
				arg, _ := root.Arg(0)
				Expect(arg.Value.(*haveArgs).LocalArgs()[0].Name).To(Equal("renamed"))
			}),

		Entry("customizes the built-in version flag",
			cli.Customize("-version", cli.Alias("V")),
			func(app *cli.App) {
				root, _ := app.Command("")
				flag, _ := root.Flag("version")
				Expect(flag.Aliases).To(ContainElement("V"))
			}),

		Entry("customizes the built-in help flag",
			cli.Customize("-help", cli.Alias("?")),
			func(app *cli.App) {
				root, _ := app.Command("")
				flag, _ := root.Flag("help")
				Expect(flag.Aliases).To(ContainElement("?"))
			}),

		Entry("customizes the built-in version command",
			cli.Customize("version", cli.Alias("V")),
			func(app *cli.App) {
				root, _ := app.Command("")
				cmd, _ := root.Command("version")
				Expect(cmd.Aliases).To(ContainElement("V"))
			}),

		Entry("customizes the built-in help command",
			cli.Customize("help", cli.Alias("?")),
			func(app *cli.App) {
				root, _ := app.Command("")
				cmd, _ := root.Command("help")
				Expect(cmd.Aliases).To(ContainElement("?"))
			}),
	)

	It("flag can customize itself", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "flag",
					Uses: cli.Customize("", cli.FlagSetup(func(f *cli.Flag) {
						f.Data = map[string]any{"ok": "2"}
					})),
				},
			},
		}
		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Data).To(HaveKeyWithValue("ok", "2"))
	})

	It("inner customization win over outer", func() {
		innerCustomization := cli.Customize("--flag", cli.Data("scope", "inner"))
		outerCustomization := cli.Customize("--flag", cli.Data("scope", "outer"))

		app := &cli.App{
			Commands: []*cli.Command{
				{
					Name: "sub",
					Flags: []*cli.Flag{
						{
							Name: "flag",
						},
					},
					Uses: innerCustomization,
				},
			},
			Uses: outerCustomization,
		}
		app.Initialize(context.Background())
		Expect(app.Commands[0].Flags[0].Data).To(
			HaveKeyWithValue("scope", "inner"),
		)
	})

	It("runs customizations after prototype (addresses bug)", func() {
		app := &cli.App{
			Uses: cli.Customize("-a", cli.Description("description")),
			Flags: []*cli.Flag{
				{
					// The flag uses a prototype and the outer
					// command defines a customization, which should
					// run after the prototype has been applied.
					Uses: cli.Prototype{
						Name: "a",
					},
				},
			},
		}

		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Description).To(Equal("description"))
	})

	It("runs customizations to flags that were created", func() {
		app := &cli.App{
			Uses: cli.Pipeline(
				cli.Customize("-", cli.Description("description")),
				cli.AddFlag(&cli.Flag{Name: "f"}),
			),
		}

		_, err := app.Initialize(context.Background())
		root, _ := app.Command("")
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Flags[0].Description).To(Equal("description"))
	})

	It("runs customizations on commands that were created", func() {
		app := &cli.App{
			Uses: cli.Pipeline(
				cli.Customize("*", cli.Description("description")),
				cli.AddCommand(&cli.Command{Name: "f"}),
			),
		}

		_, err := app.Initialize(context.Background())
		root, _ := app.Command("")
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Subcommands[0].Description).To(Equal("description"))
	})
})

var _ = Describe("Accessory", func() {

	It("creates the flag", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:     "files",
					Value:    new(cli.FileSet),
					Category: "same category",
					Uses:     cli.Accessory("custom", (*cli.FileSet).RecursiveFlag),
				},
			},
			Action: act,
		}
		_ = app.RunContext(context.Background(), "app")
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]
		dep, _ := flag.LookupData("DependentFlag")

		Expect(flag.Name).To(Equal("custom"))
		Expect(flag.Value).To(Equal(new(bool)))
		Expect(flag.Category).To(Equal("same category"))
		Expect(dep).To(Equal("files"))
	})

	It("creates the flag with user specified name", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:  "files",
					Value: new(cli.FileSet),
					Uses:  cli.Accessory("", (*cli.FileSet).RecursiveFlag),
				},
			},
			Action: act,
		}

		_ = app.RunContext(context.Background(), "app")
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]
		Expect(flag.Name).To(Equal("recursive"))
	})

	It("allows nil func as prototype", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:  "s",
					Value: new(string),
					Uses:  cli.Accessory("name", (func(string) cli.Prototype)(nil)),
				},
			},
			Action: act,
		}

		_ = app.RunContext(context.Background(), "app")
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]
		Expect(flag.Name).To(Equal("name"))
	})

	It("creates the flag with implied name", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:  "files",
					Value: new(cli.FileSet),
					Uses:  cli.Accessory("-", (*cli.FileSet).RecursiveFlag),
				},
			},
			Action: act,
		}

		_ = app.RunContext(context.Background(), "app")
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]
		Expect(flag.Name).To(Equal("files-recursive"))
	})

	It("runs additional actions on the generated flag", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:  "files",
					Value: new(cli.FileSet),
					Uses:  cli.Accessory("n", (*cli.FileSet).RecursiveFlag, cli.Description("my custom description")),
				},
			},
			Action: act,
		}

		_ = app.RunContext(context.Background(), "app")
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]
		Expect(flag.Description).To(Equal("my custom description"))
	})

	It("works with actions pipelines", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:     "files",
					Value:    new(cli.FileSet),
					Category: "same category",
					Uses:     cli.Accessory("", (*cli.FileSet).RecursiveFlag, cli.Category(""), cli.Name("recursive")),
				},
			},
			Action: act,
		}
		Expect(func() {
			_ = app.RunContext(context.Background(), "app")
		}).NotTo(Panic())
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]

		Expect(flag.Name).To(Equal("recursive"))
		Expect(flag.Value).To(Equal(new(bool)))
		Expect(flag.Category).To(Equal(""))

	})

	It("is an error to use it on commands", func() {

		app := &cli.App{
			Uses: cli.Accessory("", (*cli.FileSet).RecursiveFlag),
		}
		_, err := app.Initialize(context.Background())
		Expect(err).To(MatchError(ContainSubstring("action can only be used with a flag or arg")))
	})

})

var _ = Describe("Accessory0", func() {

	It("works with actions pipelines", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Args: []*cli.Arg{
				{
					Name:     "files",
					Value:    new(cli.FileSet),
					Category: "same category",
					Uses:     cli.Accessory0("custom", cli.Category(""), cli.Name("recursive")),
				},
			},
			Action: act,
		}
		Expect(func() {
			_ = app.RunContext(context.Background(), "app")
		}).NotTo(Panic())
		flags := cli.FromContext(act.ExecuteArgsForCall(0)).Command().Flags
		flag := flags[len(flags)-1]

		Expect(flag.Name).To(Equal("recursive"))
		Expect(flag.Value).To(Equal(new(string)))
		Expect(flag.Category).To(Equal(""))

	})

	It("is an error to use it on commands", func() {
		app := &cli.App{
			Uses: cli.Accessory0(""),
		}
		_, err := app.Initialize(context.Background())
		Expect(err).To(MatchError(ContainSubstring("action can only be used with a flag or arg")))
	})
})

var _ = Describe("EachOccurrence", func() {

	It("provides access to Raw and RawOccurrence", func() {
		act := new(joeclifakes.FakeAction)
		raw := [][]string{}
		rawOccurrences := [][]string{}
		act.ExecuteCalls(func(ctx context.Context) error {
			c := cli.FromContext(ctx)
			raw = append(raw, c.Raw(""))
			rawOccurrences = append(rawOccurrences, c.RawOccurrences(""))
			return nil
		})

		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Value:   new(string),
					Action:  act,
					Options: cli.EachOccurrence,
				},
			},
		}
		args, _ := cli.Split("app -f h -f i")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())

		Expect(rawOccurrences).To(Equal([][]string{{"h"}, {"i"}}))
		Expect(raw).To(Equal([][]string{{"-f", "h"}, {"-f", "i"}}))
	})

	It("works with Bind in Uses pipeline", func() {
		// Tests for a bug:  pipeline additions provided by Bind
		// where not wrapped in EachOccurrence
		var values []uint64
		binder := func(r uint64) error {
			values = append(values, r)
			return nil
		}

		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Options: cli.EachOccurrence,
					Uses:    bind.Call(binder),
				},
			},
		}
		args, _ := cli.Split("app -f 1019 -f 1044")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())

		Expect(values).To(Equal([]uint64{1019, 1044}))
	})

	It("stops after first error", func() {
		var values []uint64
		binder := func(r uint64) error {
			values = append(values, r)
			if r == 1 {
				return fmt.Errorf("error: 1")
			}
			return nil
		}

		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Options: cli.EachOccurrence,
					Uses:    bind.Call(binder),
				},
			},
		}
		args, _ := cli.Split("app -f 0 -f 1 -f 1044")
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(MatchError("error: 1"))
		Expect(values).To(Equal([]uint64{0, 1}))
	})

	It("sets the value of the Flag to the last value", func() {
		binder := func(_ uint64) error {
			return nil
		}

		ptr := new(uint64)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Value:   ptr,
					Options: cli.EachOccurrence,
					Uses:    bind.Call(binder),
				},
			},
		}
		args, _ := cli.Split("app -f 2 -f 1 -f 1044")
		err := app.RunContext(context.Background(), args...)

		Expect(err).NotTo(HaveOccurred())
		Expect(*ptr).To(Equal(uint64(1044)))
	})

	DescribeTable("examples", func(flag *cli.Flag, arguments string, expected []any) {
		act := new(joeclifakes.FakeAction)
		var callIndex int // keep track of which index is called
		act.ExecuteCalls(func(ctx context.Context) error {
			c := cli.FromContext(ctx)
			actual := c.Value("")
			Expect(actual).To(Equal(expected[callIndex]))
			callIndex++
			return nil
		})
		flag.Action = act
		flag.Options |= cli.EachOccurrence

		app := &cli.App{
			Flags: []*cli.Flag{
				flag,
			},
		}
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(callIndex).To(Equal(len(expected)))
	},
		Entry("string",
			&cli.Flag{
				Name:  "f",
				Value: new(string),
			},
			"app -f h -f u -f g",
			[]any{"h", "u", "g"},
		),
		Entry("string merged",
			&cli.Flag{
				Name:    "f",
				Value:   new(string),
				Options: cli.Merge,
			},
			"app -f h -f u -f g",
			[]any{"h", "h u", "h u g"},
		),
		Entry("string initial value",
			&cli.Flag{
				Name: "f",
				Value: func() *string {
					s := "hello"
					return &s
				}(),
			},
			"app -f world -f earth",
			[]any{"world", "earth"},
		),
		Entry("int",
			&cli.Flag{
				Name:  "f",
				Value: new(int),
			},
			"app -f 1 -f 2",
			[]any{1, 2},
		),
		Entry("bool",
			&cli.Flag{
				Name:  "f",
				Value: new(bool),
			},
			"app -f -f -f",
			[]any{true, true, true},
		),
		Entry("NameValue",
			&cli.Flag{
				Name:  "f",
				Value: new(cli.NameValue),
			},
			"app -f a=b -f d=e -f j=k",
			[]any{&cli.NameValue{Name: "a", Value: "b"}, &cli.NameValue{Name: "d", Value: "e"}, &cli.NameValue{Name: "j", Value: "k"}},
		),
	)
})

var _ = Describe("Implies", func() {

	DescribeTable("examples", func(arguments string, expected map[string]string) {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "encryption-key",
					Uses: cli.Implies("mode", "encrypt"),
				},
				{
					Name: "mode",
				},
			},
			Action: act,
		}
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())

		c := cli.FromContext(act.ExecuteArgsForCall(0))
		actual := map[string]string{
			"encryption-key": c.String("encryption-key"),
			"mode":           c.String("mode"),
		}

		Expect(actual).To(Equal(expected))
	},
		Entry("implicit value", "app --encryption-key=AAA", map[string]string{
			"mode":           "encrypt",
			"encryption-key": "AAA",
		}),
		Entry("explicit value wins no matter order", "app --mode=decrypt --encryption-key=AAA", map[string]string{
			"mode":           "decrypt",
			"encryption-key": "AAA",
		}),
		Entry("don't invoke when not set", "app", map[string]string{
			"mode":           "",
			"encryption-key": "",
		}),
	)

	It("invokes action when ImpliedAction is set", func() {
		act := new(joeclifakes.FakeAction)
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "encryption-key",
					Uses: cli.Implies("mode", "encrypt"),
				},
				{
					Name:    "mode",
					Options: cli.ImpliedAction,
					Action:  act,
				},
			},
		}
		args, _ := cli.Split("app --encryption-key=AAA")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(act.ExecuteCallCount()).To(Equal(1))
	})

	It("sets ImplicitlySet", func() {
		var implicitlySet bool
		act := new(joeclifakes.FakeAction)
		act.ExecuteStub = func(ctx context.Context) error {
			implicitlySet = cli.FromContext(ctx).ImplicitlySet()
			return nil
		}
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name: "encryption-key",
					Uses: cli.Implies("mode", "encrypt"),
				},
				{
					Name:    "mode",
					Options: cli.ImpliedAction,
					Action:  act,
				},
			},
		}
		args, _ := cli.Split("app --encryption-key=AAA")
		_ = app.RunContext(context.Background(), args...)
		Expect(cli.IsSeenImplied(app.Flags[1])).To(BeTrue())
		Expect(implicitlySet).To(BeTrue())
	})
})

var _ = Describe("Enum", func() {

	It("set expected values in prototype", func() {
		flag := &cli.Flag{
			Name:    "test",
			Aliases: []string{"t"},
			Uses:    cli.Enum("case", "suite"),
		}
		_ = cli.Initialized(flag)

		Expect(flag.UsageText).To(Equal("(case|suite)"))
	})

	DescribeTable("validation", func(arguments string, uses cli.Action, expected types.GomegaMatcher) {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "long", Uses: uses},
			},
			Action: func() {},
		}
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(HaveOccurred())
		Expect(err).To(expected)
	},
		Entry("two options",
			"app --long yes",
			cli.Enum("ok", "no"),
			MatchError("unrecognized value \"yes\" for --long, expected `ok' or `no'"),
		),
		Entry("three options",
			"app --long oui",
			cli.Enum("ok", "no", "yes"),
			MatchError("unrecognized value \"oui\" for --long, expected `ok', `no', or `yes'"),
		),
	)

	DescribeTable("completion", func(arguments string, incomplete string, uses cli.Action, expected types.GomegaMatcher) {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "long", Aliases: []string{"s"}, Uses: uses},
			},
			Action: func() {},
		}
		args, _ := cli.Split(arguments)
		ctx, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(cli.FromContext(ctx).Complete(args, incomplete)).To(expected)
	},
		Entry("long enum", "app --long=", "--long=", cli.Enum("ok", "no"), ConsistOf([]cli.CompletionItem{
			{Value: "--long=ok"},
			{Value: "--long=no"},
		})),
		Entry("short enum", "app -s", "-s", cli.Enum("ok", "no"), ConsistOf([]cli.CompletionItem{
			{Value: "-sok"},
			{Value: "-sno"},
		})),
	)

	DescribeTable("synopsis", func(uses cli.Action, expected types.GomegaMatcher) {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{Name: "s", Uses: uses},
			},
			Action: func() {},
		}
		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Flags[0].Synopsis()).To(expected)
	},
		Entry("2 items", cli.Enum("ok", "no"), Equal("-s (ok|no)")),
		Entry("3 items", cli.Enum("ok", "maybe", "no"), Equal("-s (ok|maybe|no)")),
		Entry("overflow", cli.Enum("ok", "maybe", "no", "duh"), Equal("-s (ok|maybe|no|...)")),
	)

	It("generates help text from convention", func() {
		var actual []*cli.ValueHelp
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name: "s",
					Uses: cli.Pipeline(
						cli.Enum(&hasValueHelpText{value: 1, helpText: "L"}),
						func(c *cli.Context) {
							actual = c.ValueHelpText()
						},
					),
				},
			},
		}
		_, err := app.Initialize(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(actual).To(HaveLen(1))
		Expect(actual[0].HelpText).To(Equal("L"))
	})
})

var _ = Describe("Requires", func() {
	DescribeTable("examples", func(arguments string, expected types.GomegaMatcher) {
		app := cli.App{
			Flags: []*cli.Flag{
				{
					Name:  "a",
					Uses:  cli.Requires("b", "c", "d"),
					Value: cli.Bool(),
				},
				{Name: "b", Value: cli.Bool()},
				{Name: "c", Value: cli.Bool()},
				{Name: "d", Value: cli.Bool()},
			},
		}
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(expected)
	},
		Entry("nominal", "app -a", MatchError("-a must be specified with -b, -c, and -d")),
		Entry("counter-example", "app -b", Not(HaveOccurred())),
	)

})

var _ = Describe("Mutex", func() {
	DescribeTableSubtree("examples", func(arguments string, expected types.GomegaMatcher) {

		It("when applied at command level", func() {
			app := cli.App{
				Uses: cli.Mutex("a", "b", "c", "d"),
				Flags: []*cli.Flag{
					{Name: "a", Value: cli.Bool()},
					{Name: "b", Value: cli.Bool()},
					{Name: "c", Value: cli.Bool()},
					{Name: "d", Value: cli.Bool()},
					{
						Name:  "e",
						Uses:  cli.Mutex("z"),
						Value: cli.Bool(),
					},
				},
				Args: []*cli.Arg{
					{Name: "z"},
				},
			}
			args, _ := cli.Split(arguments)
			err := app.RunContext(context.Background(), args...)
			Expect(err).To(expected)

		})

		It("when applied on flag", func() {
			app := cli.App{
				Flags: []*cli.Flag{
					{
						Name:  "a",
						Uses:  cli.Mutex("b", "c", "d"),
						Value: cli.Bool(),
					},
					{Name: "b", Value: cli.Bool()},
					{Name: "c", Value: cli.Bool()},
					{Name: "d", Value: cli.Bool()},
					{
						Name:  "e",
						Uses:  cli.Mutex("z"),
						Value: cli.Bool(),
					},
				},
				Args: []*cli.Arg{
					{Name: "z"},
				},
			}
			args, _ := cli.Split(arguments)
			err := app.RunContext(context.Background(), args...)
			Expect(err).To(expected)
		})

	},
		Entry("nominal", "app", Succeed()),
		Entry("one other", "app -ab", MatchError("either -a or -b can be used, but not both")),
		Entry("two others", "app -abc", MatchError("can't use -a together with -b or -c")),
		Entry("three others", "app -abcd", MatchError("can't use -a together with -b, -c, or -d")),
		Entry("arg", "app -e z", MatchError("either -e or <z> can be used, but not both")),
	)

	It("flag can specify itself but is redundant", func() {
		app := cli.App{
			Flags: []*cli.Flag{
				{
					Name:  "a",
					Uses:  cli.Mutex("a"),
					Value: cli.Bool(),
				},
			},
		}
		args, _ := cli.Split("app -a")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
	})
})

var _ = Describe("validation composition", func() {
	It("aggregates the errors of each validator on the flag", func() {
		app := cli.App{
			Flags: []*cli.Flag{
				{
					Name:  "a",
					Uses:  cli.Pipeline(cli.Requires("b"), cli.Mutex("c")),
					Value: cli.Bool(),
				},
				{Name: "b", Value: cli.Bool()},
				{Name: "c", Value: cli.Bool()},
			},
		}
		args, _ := cli.Split("app -ac")

		// Both rules are violated, and each is reported
		err := app.RunContext(context.Background(), args...)
		Expect(err).To(MatchError("-a must be specified with -b\neither -a or -c can be used, but not both"))
	})

	It("aggregates the error of a user validator with the built-in ones", func() {
		app := cli.App{
			Flags: []*cli.Flag{
				{
					Name: "a",
					Uses: cli.Pipeline(
						cli.Enum("ok", "no"),
						cli.Validate(func(string) error { return fmt.Errorf("validate err") }),
					),
				},
			},
		}
		args, _ := cli.Split("app -a yes")

		err := app.RunContext(context.Background(), args...)
		Expect(err).To(MatchError("unrecognized value \"yes\" for -a, expected `ok' or `no'\nvalidate err"))
	})
})

var _ = Describe("DependsOn", func() {

	// orderedFlags creates flags named for each key of the given specification,
	// tracking the order in which their Before, Action, and After pipelines run.
	// The value of each entry provides the Uses pipeline and options of the flag.
	type flagSpec struct {
		Name    string
		Uses    cli.Action
		Options cli.Option
	}

	var (
		app       func(...flagSpec) *cli.App
		before    *callTracker
		action    *callTracker
		after     *callTracker
		orderedBy = func(t *callTracker) []string { return t.called }
	)

	BeforeEach(func() {
		before, action, after = trackCalls(), trackCalls(), trackCalls()
		app = func(specs ...flagSpec) *cli.App {
			flags := make([]*cli.Flag, len(specs))
			for i, s := range specs {
				flags[i] = &cli.Flag{
					Name:    s.Name,
					Value:   cli.Bool(),
					Options: s.Options,
					Uses:    s.Uses,
					Before:  before.makeAction(s.Name),
					Action:  action.makeAction(s.Name),
					After:   after.makeAction(s.Name),
				}
			}
			return &cli.App{
				Name:  "app",
				Flags: flags,
			}
		}
	})

	It("orders the flag after its dependencies in Before timing", func() {
		err := app(
			flagSpec{Name: "a", Uses: cli.DependsOn("b")},
			flagSpec{Name: "b"},
			flagSpec{Name: "c", Uses: cli.DependsOn("a")},
		).RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(orderedBy(before)).To(Equal([]string{"b", "a", "c"}))
	})

	It("applies to the Action and After timings", func() {
		err := app(
			flagSpec{Name: "a", Uses: cli.DependsOn("b")},
			flagSpec{Name: "b"},
			flagSpec{Name: "c", Uses: cli.DependsOn("a")},
		).RunContext(context.Background(), []string{"app", "-a", "-b", "-c"}...)

		Expect(err).NotTo(HaveOccurred())
		Expect(orderedBy(action)).To(Equal([]string{"b", "a", "c"}))
		Expect(orderedBy(after)).To(Equal([]string{"b", "a", "c"}))
	})

	It("applies to the hooks which were registered on the flags", func() {
		hooked := trackCalls()
		res := app(
			flagSpec{Name: "a", Uses: cli.DependsOn("b")},
			flagSpec{Name: "b"},
		)
		res.Uses = cli.HookBefore("-", cli.ActionFunc(func(c *cli.Context) error {
			return cli.Do(c, hooked.makeAction(c.Name()))
		}))

		Expect(res.RunContext(context.Background(), "app")).NotTo(HaveOccurred())
		Expect(hooked.called[0:2]).To(Equal([]string{"-b", "-a"}))
	})

	It("supersedes OrderFirst", func() {
		err := app(
			flagSpec{Name: "a", Options: cli.OrderFirst, Uses: cli.DependsOn("b")},
			flagSpec{Name: "b"},
			flagSpec{Name: "c"},
		).RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(orderedBy(before)).To(Equal([]string{"b", "a", "c"}))
	})

	It("supersedes OrderLast", func() {
		err := app(
			flagSpec{Name: "a"},
			flagSpec{Name: "b", Options: cli.OrderLast},
			flagSpec{Name: "c", Uses: cli.DependsOn("b")},
		).RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(orderedBy(before)).To(Equal([]string{"a", "b", "c"}))
	})

	It("accumulates dependencies from multiple uses", func() {
		err := app(
			flagSpec{Name: "a", Uses: cli.Pipeline(cli.DependsOn("b"), cli.DependsOn("c"))},
			flagSpec{Name: "b", Uses: cli.DependsOn("c")},
			flagSpec{Name: "c"},
		).RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(orderedBy(before)).To(Equal([]string{"c", "b", "a"}))
	})

	It("allows the name of an alias", func() {
		a := &cli.Flag{Name: "a", Value: cli.Bool(), Uses: cli.DependsOn("bee"), Before: before.makeAction("a")}
		b := &cli.Flag{Name: "b", Aliases: []string{"bee"}, Value: cli.Bool(), Before: before.makeAction("b")}
		err := (&cli.App{Name: "app", Flags: []*cli.Flag{a, b}}).RunContext(context.Background(), "app")

		Expect(err).NotTo(HaveOccurred())
		Expect(orderedBy(before)).To(Equal([]string{"b", "a"}))
	})

	It("does not affect the order in which flags are displayed", func() {
		res := app(
			flagSpec{Name: "a", Uses: cli.DependsOn("b")},
			flagSpec{Name: "b"},
		)
		Expect(res.RunContext(context.Background(), "app")).NotTo(HaveOccurred())
		Expect(res.Flags[0].Name).To(Equal("a"))
		Expect(res.Flags[1].Name).To(Equal("b"))
	})

	It("treats a dependency upon a persistent flag as redundant", func() {
		res := &cli.App{
			Name:  "app",
			Flags: []*cli.Flag{{Name: "g", Value: cli.Bool(), Before: before.makeAction("g")}},
			Commands: []*cli.Command{
				{
					Name: "sub",
					Flags: []*cli.Flag{
						{Name: "a", Value: cli.Bool(), Uses: cli.DependsOn("g"), Before: before.makeAction("a")},
					},
				},
			},
		}
		Expect(res.RunContext(context.Background(), []string{"app", "sub"}...)).NotTo(HaveOccurred())
		Expect(orderedBy(before)).To(Equal([]string{"g", "a"}))
	})

	DescribeTable("errors", func(a *cli.App, expected types.GomegaMatcher) {
		Expect(a.RunContext(context.Background(), "app")).To(expected)
	},
		Entry("name of an arg",
			&cli.App{
				Name:  "app",
				Flags: []*cli.Flag{{Name: "a", Uses: cli.DependsOn("f")}},
				Args:  []*cli.Arg{{Name: "f"}},
			},
			MatchError(ContainSubstring("flag -a can't depend upon arg f"))),
		Entry("name which does not exist",
			&cli.App{
				Name:  "app",
				Flags: []*cli.Flag{{Name: "a", Uses: cli.DependsOn("nope")}},
			},
			MatchError(ContainSubstring("flag -a depends upon --nope, which does not exist"))),
		Entry("own name",
			&cli.App{
				Name:  "app",
				Flags: []*cli.Flag{{Name: "a", Uses: cli.DependsOn("a")}},
			},
			MatchError(ContainSubstring("flag -a can't depend upon itself"))),
		Entry("cycle",
			&cli.App{
				Name: "app",
				Flags: []*cli.Flag{
					{Name: "a", Uses: cli.DependsOn("b")},
					{Name: "b", Uses: cli.DependsOn("a")},
				},
			},
			MatchError(ContainSubstring("cyclic flag dependency among -a and -b"))),
		Entry("used on an arg",
			&cli.App{
				Name: "app",
				Args: []*cli.Arg{{Name: "f", Uses: cli.DependsOn("a")}},
			},
			MatchError(ContainSubstring("action can only be used with a flag"))),
	)
})

var _ = Describe("OrderFirst and OrderLast", func() {

	DescribeTable("examples", func(options [3]cli.Option, expected []string) {
		tracker := trackCalls()
		flags := make([]*cli.Flag, 3)
		for i, name := range []string{"a", "b", "c"} {
			flags[i] = &cli.Flag{
				Name:    name,
				Value:   cli.Bool(),
				Options: options[i],
				Before:  tracker.makeAction(name),
			}
		}

		app := &cli.App{Name: "app", Flags: flags}
		Expect(app.RunContext(context.Background(), "app")).NotTo(HaveOccurred())
		Expect(tracker.called).To(Equal(expected))
	},
		Entry("none", [3]cli.Option{}, []string{"a", "b", "c"}),
		Entry("OrderFirst", [3]cli.Option{2: cli.OrderFirst}, []string{"c", "a", "b"}),
		Entry("OrderLast", [3]cli.Option{0: cli.OrderLast}, []string{"b", "c", "a"}),
		Entry("both on the same flag prefers first", [3]cli.Option{1: cli.OrderFirst | cli.OrderLast}, []string{"b", "a", "c"}),
		Entry("several OrderFirst keep their relative order",
			[3]cli.Option{1: cli.OrderFirst, 2: cli.OrderFirst}, []string{"b", "c", "a"}),
	)
})

var _ = Describe("Numeric", func() {

	It("sets up implied int type", func() {
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "n",
					Options: cli.Numeric,
				},
			},
		}
		_, _ = app.Initialize(context.Background())
		Expect(app.Flags[0].Value).To(BeAssignableToTypeOf(new(int)))
	})

	DescribeTable("examples", func(arguments string, expected int) {
		var p int
		app := &cli.App{
			Flags: []*cli.Flag{
				{
					Name:    "n",
					Value:   &p,
					Options: cli.Numeric,
				},
				{
					Name:    "9",
					Value:   new(bool),
					Aliases: []string{"8"},
				},
			},
		}

		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(p).To(Equal(expected))
	},
		Entry("zero", "app -0", 0),
		Entry("nominal", "app -1", 1),
		Entry("multiple digits", "app -619", 619),
		Entry("leading with existing numeric", "app -98", 0), // not set
		Entry("existing wins", "app -9", 0),                  // not set
		Entry("normal argument", "app -n 2", 2),
		Entry("normal inline argument", "app -n2", 2),
	)
})

var _ = Describe("Transform", func() {

	DescribeTable("examples", func(arguments string, opts cli.Option, fn cli.TransformFunc, expected types.GomegaMatcher) {
		var str string
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name:      "long",
					Transform: fn,
					Options:   opts,
					Value:     &str,
				},
			},
			Action: func() {},
		}
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(str).To(expected)
	},
		Entry("nominal",
			"app --long=exec",
			nil,
			cli.TransformFunc(func(rawOccurrences []string) (any, error) {
				return strings.Join(rawOccurrences, ","), nil
			}),
			Equal("--long,exec"),
		),
		Entry("multiple last one wins",
			"app --long exec --long read",
			nil,
			cli.TransformFunc(func(rawOccurrences []string) (any, error) {
				return strings.Join(rawOccurrences, ","), nil
			}),
			Equal("--long,read"),
		),
		Entry("multiple merging",
			"app --long exec --long read",
			cli.Merge,
			cli.TransformFunc(func(rawOccurrences []string) (any, error) {
				return strings.Join(rawOccurrences, ","), nil
			}),
			Equal("--long,exec --long,read"),
		),
	)
})

var _ = Describe("ValueTransform", func() {

	testFileSystem := fstest.MapFS{
		"world": {Data: []byte("earth")},
		"plan":  {Data: []byte("b")},
	}

	DescribeTable("examples", func(arguments string, value any, expected types.GomegaMatcher) {
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name:  "long",
					Uses:  cli.ValueTransform(cli.TransformFileReference(testFileSystem)),
					Value: value,
				},
			},
			Action: func() {},
		}
		args, _ := cli.Split(arguments)
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(value).To(expected)
	},
		Entry("NameValues",
			"app --long file=world --long file2=plan",
			cli.NameValues(),
			Equal(&[]*cli.NameValue{
				{
					Name:  "file",
					Value: "earth",
				},
				{
					Name:  "file2",
					Value: "b",
				},
			}),
		),
		Entry("Map",
			"app --long exec=plan",
			cli.Map(),
			Equal(&map[string]string{
				"exec": "b",
			}),
		),
	)
})

var _ = Describe("FromEnv", Ordered, func() {
	UseEnvVars(map[string]string{
		"NOMINAL":           "nominal_value",
		"FLAG_NAME":         "flag_name",
		"APP_FLAG_NAME":     "app_flag_name",
		"APP__FLAG_NAME":    "app_dbl_flag_name",
		"FLAG_NAME__APP":    "flag_name_dbl_app",
		"APP_FLAG_NAME_APP": "app_flag_name_app",
		"EMPTY_VAR":         "",
	})

	DescribeTable("examples", func(pattern string, expected string) {
		var value string
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name:    "f",
					Uses:    cli.FromEnv(pattern),
					Value:   &value,
					Aliases: []string{"flag-name"},
				},
			},
			Action: func() {},
		}
		args, _ := cli.Split("app")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(value).To(Equal(expected))
	},
		Entry("nominal", "NOMINAL", "nominal_value"),
		Entry("flag name template", "{}", "flag_name"),
		Entry("flag name template end", "APP{}", "app_flag_name"),
		Entry("add underscore", "APP_{}", "app_dbl_flag_name"),
		Entry("flag name template start", "{}_APP", "flag_name_dbl_app"),
		Entry("flag name template middle", "APP{}APP", "app_flag_name_app"),
	)

	It("empty env var is not treated as true (addresses a bug)", func() {
		var value bool
		app := &cli.App{
			Name: "app",
			Flags: []*cli.Flag{
				{
					Name:  "f",
					Uses:  cli.FromEnv("EMPTY_VAR"),
					Value: &value,
				},
			},
			Action: func() {},
		}
		args, _ := cli.Split("app")
		err := app.RunContext(context.Background(), args...)
		Expect(err).NotTo(HaveOccurred())
		Expect(value).To(BeFalse())
	})
})

var _ = Describe("FromFilePath", func() {

	It("sets up value from option", func() {
		act := new(joeclifakes.FakeAction)
		testFileSystem := fstest.MapFS{
			"src/a/b.txt": {Data: []byte("b contents")},
		}

		var actual string

		app := &cli.App{
			FS: testFileSystem,
			Args: []*cli.Arg{
				{
					Name:  "f",
					Uses:  cli.FromFilePath(nil, "src/a/b.txt"),
					Value: &actual,
				},
			},
			Action: act,
		}

		args, _ := cli.Split("app")
		app.RunContext(context.Background(), args...)

		Expect(actual).To(Equal("b contents"))
		Expect(act.ExecuteCallCount()).To(Equal(1))
	})
})

type legacy struct {
	act func()
}

func (l *legacy) Execute(*cli.Context) error {
	l.act()
	return nil
}

type privateKey string

func SkipOnWindows() {
	if runtime.GOOS == "windows" {
		Skip("not tested on Windows")
	}
}

func UseEnvVars(env map[string]string) {
	BeforeAll(func() {
		for k, v := range env {
			os.Setenv(k, v)
		}
	})
	AfterAll(func() {
		for k := range env {
			os.Unsetenv(k)
		}
	})
}

func countOccurrences(v any) any {
	// Used with WithTransform -- converts to a map counting the
	// occurrences of a string
	res := map[string]int{}
	for _, s := range v.([]string) {
		res[s]++
	}
	return res
}

func trackCalls() *callTracker {
	return &callTracker{}
}

type callTracker struct {
	called []string
}

func (t *callTracker) makeAction(name string) cli.Action {
	fa := new(joeclifakes.FakeAction)
	fa.ExecuteStub = func(context.Context) error {
		t.called = append(t.called, name)
		return nil
	}
	return fa
}

func contextCapturer(key any, s *string) cli.ActionFunc {
	*s = ""
	return func(c *cli.Context) error {
		*s, _ = c.Value(key).(string)
		return nil
	}
}
