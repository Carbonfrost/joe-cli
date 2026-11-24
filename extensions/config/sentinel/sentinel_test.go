// Copyright 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sentinel_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	cli "github.com/Carbonfrost/joe-cli"
	"github.com/Carbonfrost/joe-cli/extensions/config/sentinel"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("File", func() {

	var (
		dir     string
		version string
	)

	failing := func() error { return errors.New("failed") }

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		version = "1.0.0"
	})

	run := func(action any, opts ...sentinel.Option) (active bool, s *sentinel.File) {
		s = sentinel.New(append([]sentinel.Option{sentinel.WithDir(dir)}, opts...)...)
		app := &cli.App{
			Name:    "myapp",
			Version: version,
			Uses:    s,
			Before: cli.IfMatch(s.Active(), cli.ActionOf(func() {
				active = true
			})),
			Action: action,
		}
		_ = app.RunContext(context.Background(), "myapp")
		return
	}

	runN := func(n int, opts ...sentinel.Option) []bool {
		res := make([]bool, n)
		for i := range res {
			res[i], _ = run(nil, opts...)
		}
		return res
	}

	writeSentinel := func(contents map[string]any) {
		data, _ := json.Marshal(contents)
		Expect(os.WriteFile(filepath.Join(dir, "myapp"), data, 0o644)).To(Succeed())
	}

	DescribeTable("startup rules",
		func(opts []sentinel.Option, expected []bool) {
			Expect(runN(len(expected), opts...)).To(Equal(expected))
		},
		Entry("no rules is never active",
			[]sentinel.Option{},
			[]bool{false, false, false}),
		Entry("OnNthStartup first",
			[]sentinel.Option{sentinel.OnNthStartup(1)},
			[]bool{true, false, false}),
		Entry("OnNthStartup second",
			[]sentinel.Option{sentinel.OnNthStartup(2)},
			[]bool{false, true, false}),
		Entry("OnEveryNthStartup",
			[]sentinel.Option{sentinel.OnEveryNthStartup(3)},
			[]bool{false, false, true, false, false, true, false}),
		Entry("OnEveryNthStartup ignores zero",
			[]sentinel.Option{sentinel.OnEveryNthStartup(0)},
			[]bool{false, false}),
		Entry("rules combine as any",
			[]sentinel.Option{sentinel.OnNthStartup(1), sentinel.OnEveryNthStartup(3)},
			[]bool{true, false, true, false, false, true}),
		Entry("OnVersionChange is not active without a change",
			[]sentinel.Option{sentinel.OnVersionChange()},
			[]bool{false, false}),
		Entry("AfterFailure is not active after success",
			[]sentinel.Option{sentinel.AfterFailure()},
			[]bool{false, false}),
	)

	Describe("OnEveryInterval", func() {

		It("is active on first startup", func() {
			Expect(runN(1, sentinel.OnEveryInterval(time.Hour))).To(Equal([]bool{true}))
		})

		It("is not active within the interval", func() {
			Expect(runN(2, sentinel.OnEveryInterval(time.Hour))).To(Equal([]bool{true, false}))
		})

		It("is active once the interval has elapsed since last active", func() {
			past := time.Now().Add(-2 * time.Hour)

			// Startups more recent than the interval do not postpone the sentinel
			writeSentinel(map[string]any{
				"count":       5,
				"lastStartup": time.Now().Add(-time.Minute),
				"lastActive":  past,
			})

			active, s := run(nil, sentinel.OnEveryInterval(time.Hour))
			Expect(active).To(BeTrue())
			Expect(s.State().LastActive()).To(BeTemporally("~", past, time.Second))
		})

		It("is not postponed by startups where it is inactive", func() {
			opts := []sentinel.Option{sentinel.OnEveryInterval(time.Hour)}
			run(nil, opts...) // active
			run(nil, opts...) // inactive
			_, s := run(nil, opts...)

			Expect(s.State().LastActive()).To(BeTemporally("<", s.State().LastStartup()))
		})
	})

	Describe("OnChange", func() {

		It("is active when the value changes", func() {
			value := "a"
			opts := []sentinel.Option{
				sentinel.OnChange("v", func(context.Context) string { return value }),
			}

			first, _ := run(nil, opts...)
			second, _ := run(nil, opts...)
			value = "b"
			third, _ := run(nil, opts...)
			fourth, _ := run(nil, opts...)

			Expect([]bool{first, second, third, fourth}).To(Equal([]bool{false, false, true, false}))
		})

		It("evaluates even when an earlier rule matched", func() {
			value := "a"
			opts := []sentinel.Option{
				sentinel.OnNthStartup(1),
				sentinel.OnChange("v", func(context.Context) string { return value }),
			}
			run(nil, opts...)
			_, s := run(nil, opts...)

			v, ok := s.State().Value("v")
			Expect(ok).To(BeTrue())
			Expect(v).To(Equal("a"))
		})
	})

	Describe("OnVersionChange", func() {

		It("is active when the app version changes", func() {
			run(nil, sentinel.OnVersionChange())
			version = "1.1.0"
			active, _ := run(nil, sentinel.OnVersionChange())
			Expect(active).To(BeTrue())

			active, _ = run(nil, sentinel.OnVersionChange())
			Expect(active).To(BeFalse())
		})

		It("remains active until a successful invocation when using exit success", func() {
			opts := []sentinel.Option{sentinel.WithExitSuccess(true), sentinel.OnVersionChange()}
			run(nil, opts...)
			version = "1.1.0"

			first, _ := run(failing, opts...)
			second, _ := run(nil, opts...)
			third, _ := run(nil, opts...)
			Expect([]bool{first, second, third}).To(Equal([]bool{true, true, false}))
		})
	})

	Describe("AfterFailure", func() {

		DescribeTable("examples", func(exitSuccess bool) {
			opts := []sentinel.Option{sentinel.WithExitSuccess(exitSuccess), sentinel.AfterFailure()}

			first, _ := run(failing, opts...)
			second, _ := run(nil, opts...)
			third, _ := run(nil, opts...)
			Expect([]bool{first, second, third}).To(Equal([]bool{false, true, false}))
		},
			Entry("counting all invocations", false),
			Entry("counting successful invocations", true),
		)

		It("detects a panic", func() {
			opts := []sentinel.Option{sentinel.AfterFailure()}
			func() {
				defer func() { _ = recover() }()
				run(func() { panic("boom") }, opts...)
			}()

			active, _ := run(nil, opts...)
			Expect(active).To(BeTrue())
		})
	})

	Describe("WithRule", func() {

		It("provides state to custom rules and persists values", func() {
			var seen []int
			rule := sentinel.RuleFunc(func(_ context.Context, s *sentinel.State) bool {
				prev, _ := s.Value("trail")
				s.SetValue("trail", prev+"x")
				seen = append(seen, s.Startup())
				return prev == "xx"
			})

			Expect(runN(4, sentinel.WithRule(rule))).To(Equal([]bool{false, false, true, false}))
			Expect(seen).To(Equal([]int{1, 2, 3, 4}))
		})
	})

	Describe("WithExitSuccess", func() {

		It("does not count failed invocations", func() {
			opts := []sentinel.Option{sentinel.WithExitSuccess(true)}
			run(failing, opts...)
			run(failing, opts...)
			_, s := run(nil, opts...)

			Expect(s.State().Count()).To(Equal(0))
			Expect(s.State().LastStartup()).To(BeZero())
			_, s = run(nil, opts...)
			Expect(s.State().Count()).To(Equal(1))
		})

		It("counts failed invocations by default", func() {
			run(failing)
			run(failing)
			_, s := run(nil)

			Expect(s.State().Count()).To(Equal(2))
			Expect(s.State().Startup()).To(Equal(3))
		})
	})

	Describe("Path", func() {

		It("uses the name when specified", func() {
			_, s := run(nil, sentinel.WithName("check-for-updates"))
			Expect(s.Path()).To(Equal(filepath.Join(dir, "check-for-updates")))
			Expect(s.Path()).To(BeAnExistingFile())
		})

		It("derives the name from the context path", func() {
			_, s := run(nil)
			Expect(s.Path()).To(Equal(filepath.Join(dir, "myapp")))
		})

		It("derives the name from the context path of subcommands", func() {
			s := sentinel.New(sentinel.WithDir(dir))
			app := &cli.App{
				Name: "myapp",
				Commands: []*cli.Command{
					{Name: "sub", Uses: s},
				},
			}
			Expect(app.RunContext(context.Background(), "myapp", "sub")).To(Succeed())
			Expect(s.Path()).To(Equal(filepath.Join(dir, "myapp-sub")))
		})

		It("defaults to the user cache directory", func() {
			cache, err := os.UserCacheDir()
			if err != nil {
				Skip("no user cache directory")
			}
			s := sentinel.New(sentinel.WithName("n"))
			app := &cli.App{Name: "myapp", Uses: s}
			_, err = app.Initialize(context.Background())
			Expect(err).NotTo(HaveOccurred())
			Expect(s.Path()).To(Equal(filepath.Join(cache, "myapp", "sentinel", "n")))
		})
	})

	It("treats corrupt contents as no recorded startups", func() {
		Expect(os.WriteFile(filepath.Join(dir, "myapp"), []byte("not json"), 0o644)).To(Succeed())
		active, s := run(nil, sentinel.OnNthStartup(1))
		Expect(active).To(BeTrue())
		Expect(s.State().Count()).To(Equal(0))
	})

	It("is not active before set up", func() {
		s := sentinel.New(sentinel.OnNthStartup(1))
		Expect(s.Active().Matches(context.Background())).To(BeFalse())
		Expect(s.State()).To(BeNil())
	})

	It("reports an error when used outside the Uses pipeline", func() {
		s := sentinel.New(sentinel.WithDir(dir))
		app := &cli.App{Name: "myapp", Action: s}
		err := app.RunContext(context.Background(), "myapp")
		Expect(err).To(MatchError(cli.ErrTimingTooLate))
	})
})
