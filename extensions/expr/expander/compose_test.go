// Copyright 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package expander_test

import (
	"time"

	"github.com/Carbonfrost/joe-cli/extensions/expr/expander"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"
)

var _ = Describe("New", func() {

	DescribeTable("examples", func(e expander.Interface, key string, expected types.GomegaMatcher) {
		Expect(e.Expand(key)).To(expected)
	},
		Entry("empty", expander.New(), "a", BeNil()),
		Entry("value", expander.New("a", "b"), "a", Equal("b")),
		Entry("value unknown", expander.New("a", "b"), "x", BeNil()),
		Entry("nil value", expander.New("a", nil), "a", BeNil()),
		Entry("value with extra segments is dug",
			expander.New("a", struct{ B string }{"c"}), "a.b", Equal("c")),
		Entry("value with unknown attribute",
			expander.New("a", struct{ B string }{"c"}), "a.x", BeNil()),
		Entry("interface",
			expander.New("a", expander.Map{"b": 1}), "a.b", Equal(1)),
		Entry("func",
			expander.New("a", expander.Func(func(k string) any { return "<" + k + ">" })), "a.b.c", Equal("<b.c>")),
		Entry("dotted name",
			expander.New("a.b", "c"), "a.b", Equal("c")),
		Entry("dotted name partial",
			expander.New("a.b", "c"), "a", BeNil()),
		Entry("dotted name mismatch",
			expander.New("a.b", "c"), "a.x", BeNil()),
		Entry("nested",
			expander.New("a", expander.New("b", expander.New("c", 3))), "a.b.c", Equal(3)),
		Entry("longest prefix consulted first",
			expander.New("a", expander.Map{"b.c": "short"}, "a.b", expander.Map{"c": "long"}), "a.b.c", Equal("long")),
		Entry("declaration order is irrelevant for specificity",
			expander.New("a.b", expander.Map{"c": "long"}, "a", expander.Map{"b.c": "short"}), "a.b.c", Equal("long")),
		Entry("falls back when longer is nil",
			expander.New("a", expander.Map{"b.c": "short"}, "a.b", expander.Map{}), "a.b.c", Equal("short")),
		Entry("empty name is a fallback",
			expander.New("", expander.Map{"x": "fallback"}, "a", "b"), "x", Equal("fallback")),
		Entry("empty name loses to specific",
			expander.New("", expander.Map{"a": "fallback"}, "a", "b"), "a", Equal("b")),
		Entry("placeholder",
			expander.New("a.{}", "x"), "a.anything", Equal("x")),
		Entry("placeholder matches exactly one segment",
			expander.New("a.{}", "x"), "a.b.c", BeNil()),
		Entry("placeholder requires segment",
			expander.New("a.{}", "x"), "a", BeNil()),
		Entry("placeholder with remainder",
			expander.New("a.{}", "x"), "a.b.y", BeNil()),
		Entry("placeholder with remainder dug",
			expander.New("a.{}", struct{ Y int }{2}), "a.b.y", Equal(2)),

		Entry("interface is given trailing placeholder segment",
			expander.New("a.{}", echo), "a.b", Equal("<b>")),
		Entry("interface is given trailing placeholder segment and remainder",
			expander.New("a.{}", echo), "a.b.c.d", Equal("<b.c.d>")),
		Entry("interface is given all trailing placeholder segments",
			expander.New("a.{}.{}", echo), "a.b.c.d", Equal("<b.c.d>")),
		Entry("interface is given entire key for placeholder name",
			expander.New("{}", echo), "a.b", Equal("<a.b>")),
		Entry("map keyed by trailing placeholder segment",
			expander.New("a.{}", expander.Map{"b.y": 2}), "a.b.y", Equal(2)),
		Entry("literal preferred to placeholder",
			expander.New("a.{}", "any", "a.b", "literal"), "a.b", Equal("literal")),
		Entry("literal falls back to placeholder",
			expander.New("a.b", "literal", "a.{}", "any"), "a.c", Equal("any")),
	)

	DescribeTable("panics", func(args ...any) {
		Expect(func() { expander.New(args...) }).To(Panic())
	},
		Entry("odd", "a", "b", "c"),
		Entry("name is not a string", 1, "b"),
		Entry("name is nil", nil, "b"),

		// TODO We currently don't allow placeholders in the middle because it does not seem useful:
		// expander.New("a.{}.c", echo) given "a.b.c.d" could return <b.c.d> or <d>, but if it is
		// the former, it is equivalent to expander.New("a.{}", echo), and if it is the latter, you
		// don't have access to the placeholder value in the delegate.
		Entry("placeholder in middle", "a.{}.x", "b"),
	)

	It("can be used in patterns", func() {
		e := expander.New(
			"user", struct{ Name string }{"gary"},
			"go", expander.Runtime(),
		)
		Expect(expander.Expand("%(user.name)", e)).To(Equal("gary"))
	})
})

var _ = Describe("PrefixFactory", func() {

	It("creates the expander for the segment on its own", func() {
		var seen []string
		e := expander.PrefixFactory(func(name string) expander.Interface {
			seen = append(seen, name)
			return expander.Map{"x": "from " + name}
		})

		Expect(e.Expand("a.x")).To(Equal("from a"))
		Expect(seen).To(Equal([]string{"a"}))
	})

	It("expands empty remainder", func() {
		e := expander.PrefixFactory(func(name string) expander.Interface {
			return expander.Func(func(k string) any { return "[" + k + "]" })
		})
		Expect(e.Expand("a")).To(Equal("[]"))
	})

	It("is nil when factory returns nil", func() {
		e := expander.PrefixFactory(func(string) expander.Interface { return nil })
		Expect(e.Expand("a.b")).To(BeNil())
	})

	It("is given the segment matched by trailing placeholder in New", func() {
		var seen []string
		e := expander.New("login.{}", expander.PrefixFactory(func(name string) expander.Interface {
			seen = append(seen, name)
			return expander.Map{"x": 1}
		}))

		Expect(e.Expand("login.production.x")).To(Equal(1))
		Expect(e.Expand("login.production.y")).To(BeNil())
		Expect(e.Expand("login")).To(BeNil())
		Expect(seen).To(Equal([]string{"production", "production"}))
	})

	DescribeTable("is given the same segment when wrapped", func(wrap func(expander.Interface) expander.Interface) {
		var seen string
		f := expander.PrefixFactory(func(name string) expander.Interface {
			seen = name
			return echo
		})
		e := expander.New("login.{}", wrap(f))

		Expect(e.Expand("login.production.expires")).To(Equal("<expires>"))
		Expect(seen).To(Equal("production"))
	},
		Entry("unwrapped", func(f expander.Interface) expander.Interface { return f }),
		Entry("Compose", func(f expander.Interface) expander.Interface { return expander.Compose(f) }),
		Entry("user-defined", func(f expander.Interface) expander.Interface { return wrapper{f} }),
		Entry("New with empty name", func(f expander.Interface) expander.Interface { return expander.New("", f) }),
		Entry("New with placeholder", func(f expander.Interface) expander.Interface { return expander.New("{}", f) }),
	)

	It("falls through to the next entry when nil", func() {
		e := expander.New(
			"a.{}", expander.PrefixFactory(func(string) expander.Interface { return nil }),
			"a", expander.Map{"b": "fallthrough"},
		)
		Expect(e.Expand("a.b")).To(Equal("fallthrough"))
	})
})

var _ = Describe("Value", func() {

	var now = time.Date(2026, 2, 1, 20, 30, 33, 300, time.UTC)

	DescribeTable("examples", func(e expander.Interface, key string, expected types.GomegaMatcher) {
		Expect(e.Expand(key)).To(expected)
	},
		Entry("value", expander.Value(now, expander.Time(now)), "", Equal(now)),
		Entry("attribute", expander.Value(now, expander.Time(now)), "year", Equal(2026)),
		Entry("nil attributes", expander.Value(1, nil), "x", BeNil()),
		Entry("nil attributes value", expander.Value(1, nil), "", Equal(1)),
	)
})

var echo = expander.Func(func(k string) any { return "<" + k + ">" })

type wrapper struct {
	inner expander.Interface
}

func (w wrapper) Expand(k string) any {
	return w.inner.Expand(k)
}

type login struct {
	Token   string
	Expires *time.Time
}

// Compose the login expander from the motivating example
func newLoginExpander(logins map[string]*login) expander.Interface {
	return expander.New(
		"login", "current-token",
		"login.{}", expander.PrefixFactory(func(name string) expander.Interface {
			l, ok := logins[name]
			if !ok {
				return nil
			}

			var expires expander.Interface = expander.Nil
			if l != nil && l.Expires != nil {
				expires = expander.Value(*l.Expires, expander.Time(*l.Expires))
			}
			return expander.New(
				"", l.Token,
				"expires", expires,
			)
		}),
	)
}

var _ = Describe("New login example", func() {
	var expires = time.Date(2027, 3, 4, 5, 6, 7, 0, time.UTC)

	DescribeTable("examples", func(key string, expected types.GomegaMatcher) {
		e := newLoginExpander(map[string]*login{
			"production": {Token: "prod-token", Expires: &expires},
			"staging":    {Token: "stage-token"},
		})
		Expect(e.Expand(key)).To(expected)
	},
		Entry("current", "login", Equal("current-token")),
		Entry("by name", "login.production", Equal("prod-token")),
		Entry("unknown name", "login.other", BeNil()),
		Entry("expires", "login.production.expires", Equal(expires)),
		Entry("expires attribute", "login.production.expires.year", Equal(2027)),
		Entry("expires nested attribute", "login.production.expires.date.month", Equal(time.March)),
		Entry("no expiration", "login.staging.expires", BeNil()),
		Entry("unknown property", "login.production.other", BeNil()),
	)
})
