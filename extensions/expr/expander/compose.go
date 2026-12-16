// Copyright 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package expander

import (
	"fmt"
	"slices"
	"strings"
)

const placeholder = "{}"

// New creates an expander from pairs of names and implementations.
// Each pair has a name and a value. The value can be an implementation
// of Interface, such as Map or Func. Other values are reflected over
// with Dig. Names can themselves contain dots as separators and the
// name with the longest prefix path is consulted first.
// The sequence {} can be used as a placeholder.
// This function panics if an odd number of arguments is specified or if
// names are not strings.
//
// A key is matched against each name segment by segment, and a placeholder
// matches exactly one segment of the key. Names with more segments are
// consulted before shorter ones and, among names with the same number of
// segments, literal segments are preferred to placeholders. When the value
// doesn't produce a result (nil), the next best matching name is consulted.
// The empty name matches every key, which makes it possible to provide a
// fallback.
//
// When the value is an Interface, it expands what remains of the key after
// the name, except that placeholders at the end of the name are not
// consumed: the value is given the segments that they matched as the start
// of its key. This allows the value to determine what to do based on the
// segment, as Factory does. For example,
//
//	expander.New(
//		"login", currentToken,
//		"login.{}", expander.PrefixFactory(loginByName),
//	)
//
// expands "login" to the current token, and expands "login.production.expires"
// by giving "production.expires" to the factory, which uses the expander that
// loginByName creates for "production" to expand "expires".
//
// Values which aren't an Interface consume the entire name. When the key is
// exactly the name, the value itself is the result. Otherwise, the remainder
// of the key is expanded with Dig.
func New(namevalue ...any) Interface {
	if len(namevalue)%2 != 0 {
		panic("expander.New: odd number of arguments; expected pairs of names and values")
	}
	if len(namevalue) == 0 {
		return Nil
	}

	result := &tree{}
	for i := 0; i < len(namevalue); i += 2 {
		name, ok := namevalue[i].(string)
		if !ok {
			panic(fmt.Sprintf("expander.New: name at index %d must be a string, got %T", i, namevalue[i]))
		}

		// Currently not defined - see tests
		if !hasValidPlaceholders(name) {
			panic(fmt.Sprintf("expander.New: name at index %d: placeholders must be at end, got %q", i, namevalue[i]))
		}
		result.entries = append(result.entries, newEntry(name, namevalue[i+1]))
	}

	// Stable so that declaration order breaks any remaining ties
	slices.SortStableFunc(result.entries, compareEntries)
	return result
}

func hasValidPlaceholders(name string) bool {
	var segments []string
	if name != "" {
		segments = strings.Split(name, ".")
	}
	return !slices.Contains(segments[0:trailingPlaceholders(segments)], placeholder)
}

func trailingPlaceholders(segments []string) int {
	consume := len(segments)
	for consume > 0 && segments[consume-1] == placeholder {
		consume--
	}
	return consume
}

// PrefixFactory creates an expander implementation which resolves the
// actual expander to use by extracting the first segment of a key, which is given to f,
// and the expander that f returns expands the remainder of the key.
// If f returns nil, the key expands to nil.
//
// PrefixFactory is typically used in New with a name that ends in a placeholder,
// which passes the segment that the placeholder matched to the factory.
func PrefixFactory(f func(string) Interface) Interface {
	return Func(func(key string) any {
		name, rest, _ := strings.Cut(key, ".")
		e := f(name)
		if e == nil {
			return nil
		}
		return e.Expand(rest)
	})
}

// Value provides an expander which expands the empty key to v and
// expands all other keys using attrs. This is useful with New
// when a name has both a value of its own and some attributes.
// For example, Value(t, Time(t)) expands to the time itself
// and its qualified attributes, such as year.
func Value(v any, attrs Interface) Interface {
	if attrs == nil {
		attrs = Nil
	}
	return Func(func(k string) any {
		if k == "" {
			return v
		}
		return attrs.Expand(k)
	})
}

type tree struct {
	entries []entry
}

type entry struct {
	segments []string

	// consume is the number of segments of the key consumed before passing
	// the remainder to an Interface, which excludes trailing placeholders
	consume int
	impl    any
}

func newEntry(name string, impl any) entry {
	var segments []string
	if name != "" {
		segments = strings.Split(name, ".")
	}
	consume := trailingPlaceholders(segments)
	return entry{segments, consume, impl}
}

func compareEntries(a, b entry) int {
	if len(a.segments) != len(b.segments) {
		return len(b.segments) - len(a.segments)
	}
	for i := range a.segments {
		ap := a.segments[i] == placeholder
		bp := b.segments[i] == placeholder
		if ap != bp {
			if ap {
				return 1
			}
			return -1
		}
	}
	return 0
}

func (t *tree) Expand(key string) any {
	var parts []string
	if key != "" {
		parts = strings.Split(key, ".")
	}
	for _, e := range t.entries {
		if len(e.segments) > len(parts) || !e.matches(parts) {
			continue
		}

		if result := e.expand(parts); result != nil {
			return result
		}
	}
	return nil
}

func (e entry) matches(parts []string) bool {
	for i, s := range e.segments {
		if s != placeholder && s != parts[i] {
			return false
		}
	}
	return true
}

func (e entry) expand(parts []string) any {
	switch impl := e.impl.(type) {
	case nil:
		return nil
	case Interface:
		return impl.Expand(strings.Join(parts[e.consume:], "."))
	}

	if len(parts) == len(e.segments) {
		return e.impl
	}
	return Dig(e.impl).Expand(strings.Join(parts[len(e.segments):], "."))
}

var _ Interface = (*tree)(nil)
