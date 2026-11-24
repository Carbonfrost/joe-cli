// Copyright 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sentinel

import (
	"context"
	"time"

	cli "github.com/Carbonfrost/joe-cli"
)

// Rule determines whether the sentinel is active for the current startup.
// Rules are evaluated once while the sentinel is set up in the Uses pipeline.
// Every rule is evaluated, even when another rule has already matched, so a
// rule may use [State.SetValue] to store values for subsequent invocations.
type Rule interface {
	// Matches gets whether the sentinel is active given its state
	Matches(ctx context.Context, s *State) bool
}

// RuleFunc provides a function that implements Rule
type RuleFunc func(ctx context.Context, s *State) bool

const versionKey = "version"

// WithRule adds a rule to the sentinel
func WithRule(r Rule) Option {
	return optionFunc(func(f *File) {
		f.rules = append(f.rules, r)
	})
}

// OnNthStartup causes the sentinel to be active on the nth startup, starting
// from 1, which is the first startup.
func OnNthStartup(n int) Option {
	return WithRule(RuleFunc(func(_ context.Context, s *State) bool {
		return s.Startup() == n
	}))
}

// OnEveryNthStartup causes the sentinel to be active on every nth startup,
// so for n = 3, on the 3rd, 6th, 9th, ... startup. Values of n less than 1
// are ignored.
func OnEveryNthStartup(n int) Option {
	return WithRule(RuleFunc(func(_ context.Context, s *State) bool {
		return n > 0 && s.Startup()%n == 0
	}))
}

// OnEveryInterval causes the sentinel to be active when at least the given
// duration has elapsed since the sentinel was last active. The sentinel is
// also active when it has never been active. Because the interval is measured
// from when the sentinel was last active rather than from the last startup,
// frequent startups do not postpone it.
func OnEveryInterval(d time.Duration) Option {
	return WithRule(RuleFunc(func(_ context.Context, s *State) bool {
		last := s.LastActive()
		return last.IsZero() || s.Now().Sub(last) >= d
	}))
}

// OnChange causes the sentinel to be active when the value produced by fn
// differs from the value recorded under key by the previous invocation. The
// first time a value is recorded is not considered a change. The value is
// stored using the given key, so each OnChange rule must use a distinct key.
func OnChange(key string, fn func(context.Context) string) Option {
	return WithRule(RuleFunc(func(ctx context.Context, s *State) bool {
		current := fn(ctx)
		prev, ok := s.Value(key)
		s.SetValue(key, current)
		return ok && prev != current
	}))
}

// OnVersionChange causes the sentinel to be active when the version of the
// app differs from the version recorded by the previous invocation. This uses
// OnChange with the key "version".
func OnVersionChange() Option {
	return OnChange(versionKey, appVersion)
}

// AfterFailure causes the sentinel to be active when the previous invocation
// failed.
func AfterFailure() Option {
	return WithRule(RuleFunc(func(_ context.Context, s *State) bool {
		return s.LastFailed()
	}))
}

// Matches gets whether the sentinel is active given its state
func (f RuleFunc) Matches(ctx context.Context, s *State) bool {
	return f(ctx, s)
}

func appVersion(ctx context.Context) string {
	if app := cli.FromContext(ctx).App(); app != nil {
		return app.Version
	}
	return ""
}

var (
	_ Rule = RuleFunc(nil)
)
