// Copyright 2025 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli_test

import (
	"strings"

	"github.com/Carbonfrost/joe-cli"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"github.com/onsi/gomega/types"
)

var _ = Describe("RawParse", func() {

	It("expected argument", func() {
		args, _ := cli.Split("app first")
		set := &testFlagSet{
			args: []string{"arg"},
			counters: map[string]cli.ArgCounter{
				"arg": cli.ArgCount(2),
			},
			aliases: map[string]string{},
		}

		actual, err := cli.RawParse(args, set, cli.RawSkipProgramName)
		actualFlat := flattenParseResults(actual)

		Expect(err).To(PointTo(MatchFields(IgnoreExtras, Fields{
			"Code":      Equal(cli.ExpectedArgument),
			"Name":      Equal("<arg>"),
			"Err":       MatchError("expected 2 arguments"),
			"Value":     Equal(""),
			"Remaining": BeNil(),
		})))
		Expect(err).To(MatchError("expected 2 arguments for <arg>"))

		Expect(actualFlat).To(Equal(map[string][]string{
			"arg": {"<arg> first"},
		}))
	})

	DescribeTable("examples", func(arguments string, mode int, expected, expectedErr types.GomegaMatcher) {
		args, _ := cli.Split(arguments)
		set := &testFlagSet{
			args: []string{"arg"},
			counters: map[string]cli.ArgCounter{
				"arg":   cli.ArgCount(mode),
				"long":  cli.DefaultFlagCounter(),
				"short": cli.ArgCount(1),
				"boolt": cli.NoArgs(),
				"boolv": cli.NoArgs(),
			},
			aliases: map[string]string{
				"s": "short",
				"t": "boolt",
				"v": "boolv",
			},
		}

		actual, err := cli.RawParse(args, set, cli.RawSkipProgramName)

		// Flatten actual one layer to simplify comparisons
		actualFlat := flattenParseResults(actual)

		Expect(err).To(expectedErr)
		Expect(actualFlat).To(expected)
	},
		Entry("nominal args bind", "app a b c", cli.TakeUntilNextFlag,
			Equal(map[string][]string{
				"arg": {"<arg> a", "<arg> b", "<arg> c"},
			}),
			Not(HaveOccurred())),

		Entry("nominal long flag", "app --long space", cli.TakeUntilNextFlag,
			HaveKeyWithValue("long", []string{"--long space"}),
			Not(HaveOccurred())),

		Entry("nominal short flag", "app -s a", cli.TakeUntilNextFlag,
			HaveKeyWithValue("short", []string{"-s a"}),
			Not(HaveOccurred())),

		Entry("short flag run-in", "app -space", cli.TakeUntilNextFlag,
			HaveKeyWithValue("short", []string{"-s pace"}),
			Not(HaveOccurred())),

		// This allows args and flags to be interspersed:
		// git add set.go -u set_test.go  -- is a valid invocation
		Entry("mix flags and args", "app a --boolt b", cli.TakeExceptForFlags,
			Equal(map[string][]string{
				"arg":   {"<arg> a", "<arg> b"},
				"boolt": {"--boolt "},
			}),
			Not(HaveOccurred())),

		// If an equal sign is present in the short flag syntax, it
		// is always interpreted as setting the value (including the
		// leading =)
		Entry("equal in short flag is its value", "app -s=pace", cli.TakeUntilNextFlag,
			HaveKeyWithValue("short", []string{"-s =pace"}),
			Not(HaveOccurred()),
		),

		// Equal sign leads to an error because value is unexpected
		Entry("equal in short flag causes error", "app -vt=always", cli.TakeUntilNextFlag,
			Equal(map[string][]string{
				"boolv": {"-v "}, // { "-v", ""}
			}),
			Equal(&cli.ParseError{
				Code:      cli.InvalidArgument,
				Name:      "-t",
				Value:     "=always",
				Remaining: []string{"-t=always"},
			}),
		),

		Entry("stop on unknown long flag", "app --unknown rest of args", cli.TakeUntilNextFlag,
			BeEmpty(),
			Equal(&cli.ParseError{
				Code:      cli.UnknownOption,
				Name:      "--unknown",
				Value:     "",
				Remaining: []string{"--unknown", "rest", "of", "args"},
			}),
		),

		Entry("stop on unknown short flag", "app -u rest of args", cli.TakeUntilNextFlag,
			BeEmpty(),
			Equal(&cli.ParseError{
				Code:      cli.UnknownOption,
				Name:      "-u",
				Value:     "",
				Remaining: []string{"-u", "rest", "of", "args"},
			}),
		),

		Entry("stop on unknown positional arg", "app 1 2 3 unknown rest of args", 3,
			Equal(map[string][]string{
				"arg": {"<arg> 1", "<arg> 2", "<arg> 3"},
			}),
			Equal(&cli.ParseError{
				Code:      cli.UnexpectedArgument,
				Name:      "",
				Value:     "unknown",
				Remaining: []string{"unknown", "rest", "of", "args"},
			}),
		),

		Entry("stop on unknown short flag run-in", "app -tuvwx another", cli.TakeUntilNextFlag,
			Equal(map[string][]string{
				"boolt": {"-t "}, // {"-t", ""}
			}),
			Equal(&cli.ParseError{
				Code:      cli.UnknownOption,
				Name:      "-u",
				Value:     "",
				Remaining: []string{"-uvwx", "another"},
			}),
		),

		Entry("long flag missing required arg", "app --short", cli.TakeUntilNextFlag,
			BeEmpty(),
			And(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Code":      Equal(cli.ExpectedArgument),
					"Name":      Equal("--short"),
					"Err":       MatchError("expected argument"),
					"Value":     Equal(""),
					"Remaining": Equal([]string{"--short"}),
				})),
				MatchError("expected argument for --short"),
			),
		),

		Entry("long flag missing arg by default", "app --long", cli.TakeUntilNextFlag,
			BeEmpty(),
			And(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Code":      Equal(cli.ExpectedArgument),
					"Name":      Equal("--long"),
					"Err":       MatchError("expected argument"),
					"Value":     Equal(""),
					"Remaining": Equal([]string{"--long"}),
				})),
				MatchError("expected argument for --long"),
			),
		),

		Entry("short flag missing required arg", "app -s", cli.TakeUntilNextFlag,
			BeEmpty(),
			And(
				PointTo(MatchFields(IgnoreExtras, Fields{
					"Code":      Equal(cli.ExpectedArgument),
					"Name":      Equal("--short"),
					"Err":       MatchError("expected argument"),
					"Value":     Equal(""),
					"Remaining": Equal([]string{"-s"}),
				})),
				MatchError("expected argument for --short"),
			),
		),

		Entry("unexpected argument", "app arg -s a other args", cli.TakeUntilNextFlag,
			Equal(map[string][]string{
				"arg":   {"<arg> arg"},
				"short": {"-s a"},
			}),
			Equal(&cli.ParseError{
				Code:      cli.UnexpectedArgument,
				Name:      "",
				Value:     "other",
				Remaining: []string{"other", "args"},
			}),
		),
		Entry("suggest long mistyped with single dash", "app -long", cli.TakeUntilNextFlag,
			BeEmpty(),
			Equal(&cli.ParseError{
				Code:        cli.UnknownOption,
				Name:        "-l",
				Value:       "",
				Remaining:   []string{"-long"},
				Suggestions: []string{"`--long' (with two dashes)"},
			}),
		),
		Entry("don't suggest long name when short is available", "app -boolt", cli.TakeUntilNextFlag,
			BeEmpty(),
			Equal(&cli.ParseError{
				Code:        cli.UnknownOption,
				Name:        "-b",
				Value:       "",
				Remaining:   []string{"-boolt"},
				Suggestions: nil, // No suggestions because -t is also a flag
			}),
		),
	)

	It("contains the input args", func() {
		args, _ := cli.Split("app -s a arg")
		actual, err := cli.RawParse(args, newTestFlagSet(), cli.RawSkipProgramName)

		Expect(err).NotTo(HaveOccurred())
		Expect(actual.Args()).To(Equal([]string{"app", "-s", "a", "arg"}))
	})

	It("contains binding names in the order they occurred", func() {
		args, _ := cli.Split("app --long b -s a --long c arg")
		actual, err := cli.RawParse(args, newTestFlagSet(), cli.RawSkipProgramName)

		Expect(err).NotTo(HaveOccurred())
		Expect(actual.BindingNames()).To(Equal([]string{"long", "short", "arg"}))
	})
})

func newTestFlagSet() *testFlagSet {
	return &testFlagSet{
		args: []string{"arg"},
		counters: map[string]cli.ArgCounter{
			"arg":   cli.ArgCount(cli.TakeUntilNextFlag),
			"long":  cli.DefaultFlagCounter(),
			"short": cli.ArgCount(1),
		},
		aliases: map[string]string{
			"s": "short",
		},
	}
}

type testFlagSet struct {
	args     []string
	counters map[string]cli.ArgCounter
	aliases  map[string]string
	numeric  string
}

func (t *testFlagSet) PositionalArgNames() []string {
	return t.args
}

func (t *testFlagSet) BehaviorFlags(_ string) cli.RawBehaviorFlag {
	return 0
}

func (t *testFlagSet) Reset() {
}

func (t *testFlagSet) Numeric() string {
	return t.numeric
}

func (t *testFlagSet) LookupOption(name string) (cli.TransformFunc, cli.ArgCounter, cli.BindingState, bool) {
	c, ok := t.counters[name]
	return nil, c, nil, ok
}

func (t *testFlagSet) ResolveAlias(name string) (string, bool) {
	c, ok := t.aliases[name]
	if ok {
		return c, true
	}
	_, ok = t.counters[name]
	return name, ok
}

func (*testFlagSet) SetOccurrenceData(_ string, _ any) error {
	return nil
}

func (*testFlagSet) SetOccurrence(_ string, _ ...string) error {
	return nil
}

// Flatten actual one layer to simplify comparisons
func flattenParseResults(actual *cli.BindingResult) map[string][]string {
	actualFlat := map[string][]string{}
	for _, n := range actual.BindingNames() {
		v := actual.Bindings(n)
		flat := make([]string, len(v))
		for i, occur := range v {
			flat[i] = strings.Join(occur, " ")
		}
		actualFlat[n] = flat
	}
	return actualFlat
}
