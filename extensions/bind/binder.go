// Copyright 2025, 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package bind provides functions for creating late-bound actions.
// It's common to produce actions that delegate to other
// actions, to values in the context, or to models where the values
// that are needed have been set.  This package provides idioms that can simplify
// this code and encourage the pattern of separating the concerns.
//
// For example, compare the equivalent flags:
//
//	&cli.App{
//	    Name: "a",
//	    Flags: []*cli.Flag{
//	        {
//	            Name: "cumbersome",
//	            Action: func(c *cli.Context) error {
//	                value := c.Int("")
//	                return logic(value)
//	            },
//	            Value: new(int),
//	        },
//	        {
//	            Name: "clean",
//	            Uses: bind.Call(logic, bind.Int()),
//	        },
//	    },
//	}
//
// With the clean flag, you benefit from the implicit declaration of the type
// of the flag's Value and not having to map the value manually. In addition, it
// encourages you to factor out the logic as its own function with the
// signature func(int)error, which is decoupled from Joe's types and probably easier
// to test.
//
// # Binders
//
// For binders built-in to this package as well as any that implement the interface
// interface { SetName(any) }, the name of the binder can be omitted and is
// implicitly set.  The name will be the index of the binder in
// the function call used within a command or the empty string if used within an arg
// or flag. For example, the following are equivalent if they are used within the
// Uses pipeline of a command that defines two args "first" and "second",
// because of this built-in behavior:
//
//	bind.Call2(myFunction, bind.String(), bind.Int())   // names omitted
//	bind.Call2(myFunction, bind.String(0), bind.Int(1))
//	bind.Call2(myFunction, bind.String("first"), bind.Int("second"))
//
// ## Struct Binders
//
// The binder obtained from [Struct] creates an instance of a struct from the values
// in the context.  The name of each exported field is inflected to the naming
// convention of flags, which is lower case words delimited by hyphens, in order to
// retrieve the corresponding value.  Acronyms and words with digits have special
// handling. Here are some examples:
//
//	ConfigFile     => config-file
//	HTTPPort       => http-port
//	IDs            => ids
//	IPv4Address    => ipv4-address
//
// # Functions
//
// There are multiple functions in this package which specify the form of the
// binding function and their timing. They have the form:
//
//	(Before|Action|After) (Call)? <arg-count>
//
// For example, [Before] takes a function that takes one argument and returns the
// [cli.Action] that is actually run during the Before timing. The [BeforeCall3] function
// takes three arguments and simply returns an error. The function gets
// directly invoked during the Before timing.
// Instead of "ActionCall", since it is so common, the plain name [Call] is used.
//
// These functions can be added to the Uses timing, but will actually be run in the
// corresponding timing, and the binders can also provide initializers if they
// have the method Initializer() Action (as the binders in this package do).
// Notice that these functions are generic, allowing covariance over the type of
// cli.Action that is returned.
//
// There are some zero arity functions, Action0, Before0, etc. that provide completeness
// but since they don't take parameters, have no special semantic over [cli.At].
// The thunk and its output will actually run during the corresponding timings.
package bind

import (
	"context"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"time"

	cli "github.com/Carbonfrost/joe-cli"
	"github.com/Carbonfrost/joe-cli/internal/support"
)

//go:generate go tool counterfeiter -generate

//counterfeiter:generate -o ../../internal/bindfakes . Binder

// Binder provides a strategy for obtaining a value from the context.
//
// A Binder can also provide the following convention, which allows
// telling a missing value from an empty one:
//
//	BindOptional(context.Context) (value T, found bool, err error)
type Binder[T any] interface {
	// Bind obtains the value from the context
	Bind(context.Context) (T, error)
}

type optionalBinder[T any] interface {
	BindOptional(context.Context) (T, bool, error)
}

// Func provides a function that binds
type Func[T any] func(c *cli.Context) (T, error)

// Bind provides the implementation of Binder
func (f Func[T]) Bind(c context.Context) (T, error) {
	return f(cli.FromContext(c))
}

type bindFunc[T any] func(context.Context) (T, error)

func (f bindFunc[T]) Bind(c context.Context) (T, error) {
	return f(c)
}

type exactBinder[V any] struct {
	binderSupport[V]
	v V
}

func (b *exactBinder[V]) Bind(_ context.Context) (V, error) {
	return b.v, nil
}

func (b *exactBinder[V]) BindOptional(c context.Context) (V, bool, error) {
	return defaultBindOptional(b.Bind(c))
}

func (b *exactBinder[V]) Initializer() cli.Action {
	return b.boolFlag()
}

// ActionBinder provides a binder which can also be used as an action
type ActionBinder[T any] interface {
	cli.Action
	Binder[T]
}

type actionBinder[T any] struct {
	cli.Action
	Binder[T]
}

func (v actionBinder[_]) Initializer() cli.Action {
	bin, ok := v.Binder.(binderInit)
	if ok {
		return cli.Pipeline(bin.Initializer(), v.Action)
	}
	return v.Action
}

// binderSupport facilitates the implied naming/initializer logic that
// ensures that any flag or arg referenced by a binder gets a corresponding
// default value
type binderSupport[V any] struct {
	impliedName any
}

type binderInit interface {
	Initializer() cli.Action
}

type binderImpliedName interface {
	SetName(any)
}

// binderSupportInterface provides all the conventions on Binder this package
// allows which ensures that they exist when binders are delegated to or composed
type binderSupportInterface[V any] interface {
	binderInit
	binderImpliedName
	Binder[V]
	BindOptional(context.Context) (V, bool, error)
}

type binder[V any] struct {
	binderSupport[V]
	lookupValue func(*cli.Context, any) V
}

func (b *binderSupport[_]) SetName(name any) {
	if b.impliedName == nil {
		b.impliedName = name
	}
}

func (b *binderSupport[V]) Initializer() cli.Action {
	return b.prototypeThunk(func() *cli.Prototype {
		return &cli.Prototype{Value: support.BindSupportedValue(new(V))}
	})
}

func (b *binderSupport[_]) name() any {
	if b.impliedName == nil {
		return ""
	}
	return b.impliedName
}

func (b *binderSupport[_]) boolFlag() cli.Action {
	return b.prototypeThunk(func() *cli.Prototype {
		return &cli.Prototype{Value: new(bool)}
	})
}

func (b *binderSupport[V]) prototypeThunk(fn func() *cli.Prototype) cli.Action {
	// This additional thunk is needed so that the b.name() is captured at the right
	// moment
	return cli.ActionOf(func(ctx context.Context) error {
		return cli.Do(ctx, cli.WithContextOf(b.name(), fn()))
	})
}

func (b *binder[V]) Bind(c context.Context) (V, error) {
	return b.lookupValue(cli.FromContext(c), b.binderSupport.name()), nil
}

func (b *binder[V]) BindOptional(c context.Context) (V, bool, error) {
	return defaultBindOptional(b.Bind(c))
}

// NewActionBinder provides a binder which also provides an action.
// The typical use is to implement an initializer within the action
// that sets up the required flags and actions that the binder
// depends on. The action binder is usually placed both into the Uses
// pipeline and used in context of the bind where its value is
// calculated.
func NewActionBinder[T any](action cli.Action, binder Binder[T]) ActionBinder[T] {
	return &actionBinder[T]{
		Action: cli.ActionOf(action), // allow action to be nil
		Binder: binder,
	}
}

// Elem dereferences a pointer binder, returning a binder for the element type.
func Elem[T any, TP *T](src Binder[TP]) Binder[T] {
	return then(src, func(v TP) T {
		return *v
	})
}

// Pointer wraps a binder to return a pointer to the bound value.
func Pointer[T any](src Binder[T]) Binder[*T] {
	return then(src, func(v T) *T {
		return &v
	})
}

// Exact takes either the exact value that is specified
// or will take the value from the flag or arg.
func Exact[T any](valopt ...T) Binder[T] {
	if len(valopt) == 0 {
		return Value[T]()
	}
	if len(valopt) > 1 {
		panic("expected 0 or 1 args for valopt")
	}
	return wrapWithComposite(&exactBinder[T]{v: valopt[0]}).(Binder[T])
}

// Seen provides a binder which sets the value according to whether the value
// has been seen.
func Seen(nameopt ...any) *BoolBinder {
	if len(nameopt) == 0 {
		return Occurrences(nil, false, true).(*BoolBinder)
	}
	if len(nameopt) > 1 {
		panic("expected 0 or 1 args for valopt")
	}
	return Occurrences(nameopt[0], false, true).(*BoolBinder)
}

// Occurrences provides a binder that maps the occurrence count of the named flag
// to a value. The first argument after name is returned when the flag does not appear,
// and valuesopt specifies each of the values for the corresponding number of occurrences.
// If the flag appears more times than
// there are values, the last value is returned.
// As a special case, if the value is set to zero (and no other values for valuesopt
// and the type is strictly int),
// it actually means the count of occurrences will be used.
func Occurrences[T any](name any, value T, valuesopt ...T) Binder[T] {
	re := reflect.ValueOf(value)

	if re.IsZero() && reflect.TypeFor[int]() == re.Type() && len(valuesopt) == 0 {
		return wrapWithComposite(&occurrenceCountBinder{
			impliedName: name,
		}).(Binder[T])
	}

	values := append([]T{value}, valuesopt...)
	return wrapWithComposite(&occurrencesBinder[T]{
		impliedName: name,
		values:      values,
	}).(Binder[T])
}

type occurrencesBinder[V any] struct {
	binderSupport[V]
	values []V
}

func (b *occurrencesBinder[V]) Bind(ctx context.Context) (V, error) {
	c := cli.FromContext(ctx)
	occurs := c.Occurrences(b.name())
	if occurs == -1 {
		// The name wasn't present, return this as-is
		return b.values[0], undefinedError(c, b.name())
	}
	return b.values[min(occurs, len(b.values)-1)], nil
}

func (b *occurrencesBinder[V]) BindOptional(ctx context.Context) (V, bool, error) {
	return defaultBindOptional(b.Bind(ctx))
}

func (b *occurrencesBinder[V]) Initializer() cli.Action {
	return b.boolFlag()
}

type occurrenceCountBinder struct {
	binderSupport[int]
}

func (b *occurrenceCountBinder) Bind(c context.Context) (int, error) {
	occurs := cli.FromContext(c).Occurrences(b.name())
	return occurs, nil
}

func (b *occurrenceCountBinder) BindOptional(c context.Context) (int, bool, error) {
	return defaultBindOptional(b.Bind(c))
}

func (b *occurrenceCountBinder) Initializer() cli.Action {
	return b.boolFlag()
}

// Value obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Value[T any](nameopt ...any) Binder[T] {
	return wrapWithComposite(byName(contextValue[T], nameopt)).(Binder[T])
}

func contextValue[T any](c *cli.Context, name any) T {
	v := c.Value(name)
	// It's possible the value is a pointer, which is copied
	if value, ok := v.(*T); ok {
		return *value
	}
	return v.(T)
}

// FromContext locates a value within the context.
// A common value for the argument is cli.FromContext to obtain the cli.Context
// pointer. Indeed, the function [Context] provides this behavior.
func FromContext[T any](fn func(context.Context) T) Binder[T] {
	return bindFunc[T](func(c context.Context) (T, error) {
		return fn(c), nil
	})
}

// ContextValue returns a binder that retrieves the value stored under key in
// the standard [context.Context].
func ContextValue[T any](key any) Binder[T] {
	return FromContext(func(c context.Context) T {
		return c.Value(key).(T)
	})
}

// Context binds the context as a parameter.
func Context() *ContextBinder {
	return &ContextBinder{}
}

// ContextBinder is a [Binder] for [cli.Context] values. In addition to the
// standard Binder interface, it exposes derived bindings.
type ContextBinder struct {
}

// Bind obtains the Boolean value from the context
func (b *ContextBinder) Bind(c context.Context) (*cli.Context, error) {
	result, ok := cli.TryFromContext(c)
	if !ok {
		return nil, fmt.Errorf("context does not provide *cli.Context")
	}
	return result, nil
}

// Matches obtains a binder over whether the context matches the filter
func (b *ContextBinder) Matches(f cli.ContextFilter) *BoolBinder {
	return then(b, func(v *cli.Context) bool {
		return f.Matches(v)
	}).(*BoolBinder)
}

// Context obtains the underlying context
func (b *ContextBinder) Context() Binder[context.Context] {
	return then(b, func(v *cli.Context) context.Context {
		return v.Context()
	})
}

// Getenv provides a binder which looks up a variable from the environment. If the
// variable is unset, a fallback value can be specified. An error occurs if the
// variable is unset but there is no fallback.
func Getenv(name string, fallbackopt ...string) Binder[string] {
	if len(fallbackopt) > 1 {
		panic("expected zero or one arg")
	}
	return bindFunc[string](func(context.Context) (string, error) {
		if result, ok := os.LookupEnv(name); ok {
			return result, nil
		}
		if len(fallbackopt) == 0 {
			return "", fmt.Errorf("env var %s must be set", name)
		}
		return fallbackopt[0], nil
	})
}

// FS binds the file system as a parameter.
func FS() Binder[cli.FS] {
	return then(Context(), func(c *cli.Context) cli.FS {
		return cli.NewFS(c.FS)
	})
}

// Stdout binds stdout.
func Stdout() Binder[io.Writer] {
	return bindFunc[io.Writer](func(c context.Context) (io.Writer, error) {
		if ctx, ok := cli.TryFromContext(c); ok {
			return ctx.Stdout, nil
		}
		return os.Stdout, nil
	})
}

// Stderr binds stderr.
func Stderr() Binder[io.Writer] {
	return bindFunc[io.Writer](func(c context.Context) (io.Writer, error) {
		if ctx, ok := cli.TryFromContext(c); ok {
			return ctx.Stderr, nil
		}
		return os.Stderr, nil
	})
}

// Stdin binds stdin.
func Stdin() Binder[io.Reader] {
	return then(Context(), func(c *cli.Context) io.Reader {
		return c.Stdin
	})
}

// Bool obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Bool(nameopt ...any) *BoolBinder {
	return wrapWithComposite(byName((*cli.Context).Bool, nameopt)).(*BoolBinder)
}

// String obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func String(nameopt ...any) *StringBinder {
	return wrapWithComposite(byName((*cli.Context).String, nameopt)).(*StringBinder)
}

// List obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func List(nameopt ...any) Binder[[]string] {
	return byName((*cli.Context).List, nameopt)
}

// Int obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Int(nameopt ...any) Binder[int] {
	return byName((*cli.Context).Int, nameopt)
}

// Int8 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Int8(nameopt ...any) Binder[int8] {
	return byName((*cli.Context).Int8, nameopt)
}

// Int16 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Int16(nameopt ...any) Binder[int16] {
	return byName((*cli.Context).Int16, nameopt)
}

// Int32 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Int32(nameopt ...any) Binder[int32] {
	return byName((*cli.Context).Int32, nameopt)
}

// Int64 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Int64(nameopt ...any) Binder[int64] {
	return byName((*cli.Context).Int64, nameopt)
}

// Uint obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Uint(nameopt ...any) Binder[uint] {
	return byName((*cli.Context).Uint, nameopt)
}

// Uint8 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Uint8(nameopt ...any) Binder[uint8] {
	return byName((*cli.Context).Uint8, nameopt)
}

// Uint16 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Uint16(nameopt ...any) Binder[uint16] {
	return byName((*cli.Context).Uint16, nameopt)
}

// Uint32 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Uint32(nameopt ...any) Binder[uint32] {
	return byName((*cli.Context).Uint32, nameopt)
}

// Uint64 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Uint64(nameopt ...any) Binder[uint64] {
	return byName((*cli.Context).Uint64, nameopt)
}

// Float32 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Float32(nameopt ...any) Binder[float32] {
	return byName((*cli.Context).Float32, nameopt)
}

// Float64 obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Float64(nameopt ...any) Binder[float64] {
	return byName((*cli.Context).Float64, nameopt)
}

// Duration obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Duration(nameopt ...any) *DurationBinder {
	return wrapWithComposite(byName((*cli.Context).Duration, nameopt)).(*DurationBinder)
}

// File obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func File(nameopt ...any) *FileBinder {
	return wrapWithComposite(byName((*cli.Context).File, nameopt)).(*FileBinder)
}

// FileSet obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func FileSet(nameopt ...any) Binder[*cli.FileSet] {
	return byName((*cli.Context).FileSet, nameopt)
}

// Map obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Map(nameopt ...any) Binder[map[string]string] {
	return byName((*cli.Context).Map, nameopt)
}

// NameValue obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func NameValue(nameopt ...any) *NameValueBinder {
	return wrapWithComposite(byName((*cli.Context).NameValue, nameopt)).(*NameValueBinder)
}

// NameValues obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func NameValues(nameopt ...any) Binder[[]*cli.NameValue] {
	return byName((*cli.Context).NameValues, nameopt)
}

// URL obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func URL(nameopt ...any) Binder[*url.URL] {
	return byName((*cli.Context).URL, nameopt)
}

// Regexp obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Regexp(nameopt ...any) Binder[*regexp.Regexp] {
	return byName((*cli.Context).Regexp, nameopt)
}

// IP obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func IP(nameopt ...any) Binder[net.IP] {
	return byName((*cli.Context).IP, nameopt)
}

// BigInt obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func BigInt(nameopt ...any) Binder[*big.Int] {
	return byName((*cli.Context).BigInt, nameopt)
}

// BigFloat obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func BigFloat(nameopt ...any) Binder[*big.Float] {
	return byName((*cli.Context).BigFloat, nameopt)
}

// Bytes obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Bytes(nameopt ...any) Binder[[]byte] {
	return byName((*cli.Context).Bytes, nameopt)
}

// Interface obtains a binder that obtains a value from the context. If the name is
// not specified, then either the current flag or arg is used or the corresponding
// argument by index.
// When present in the Uses pipeline, this also sets up the corresponding flag or
// arg with a reasonable default of the same type.
func Interface(nameopt ...any) Binder[any] {
	return byName((*cli.Context).Value, nameopt)
}

func byName[T any](f func(*cli.Context, any) T, nameopt []any) *binder[T] {
	var name any
	switch len(nameopt) {
	case 0:
		break
	case 1:
		name = nameopt[0]
	default:
		panic("expected 0 or 1 args for nameopt")
	}
	return &binder[T]{
		impliedName: name,
		lookupValue: f,
	}
}

func bind[T any](c context.Context, t Binder[T]) (T, error) {
	return t.Bind(c)
}

func bind2[T, U any](c context.Context, t Binder[T], u Binder[U]) (a0 T, a1 U, err error) {
	a0, err = t.Bind(c)
	if err != nil {
		return
	}
	a1, err = u.Bind(c)
	return
}

func bind3[T, U, V any](c context.Context, t Binder[T], u Binder[U], v Binder[V]) (a0 T, a1 U, a2 V, err error) {
	a0, err = t.Bind(c)
	if err != nil {
		return
	}
	a1, err = u.Bind(c)
	if err != nil {
		return
	}

	a2, err = v.Bind(c)
	return
}

// BoolBinder is a [Binder] for bool values. In addition to the standard Binder
// interface it exposes derived bindings such as [BoolBinder.Negated].
type BoolBinder struct {
	binderSupportInterface[bool]
}

// Bind obtains the Boolean value from the context
func (b *BoolBinder) Bind(c context.Context) (bool, error) {
	return b.binderSupportInterface.Bind(c)
}

// Negated obtains the logical NOT value for a Boolean
func (b *BoolBinder) Negated() Binder[bool] {
	return then(b, func(v bool) bool {
		return !v
	})
}

// StringBinder is a [Binder] for string values. In addition to the standard
// Binder interface it exposes derived bindings such as [StringBinder.OfType].
type StringBinder struct {
	binderSupportInterface[string]
}

// Bind obtains the string value from the context
func (b *StringBinder) Bind(c context.Context) (string, error) {
	return b.binderSupportInterface.Bind(c)
}

// OfType converts the string to T. See [OfType] for the conversions and for
// how the fallback is used; because the source is a flag or arg, the empty
// string means no value.
func (b *StringBinder) OfType[T any](fallbackopt ...T) Binder[T] {
	return OfType(b, fallbackopt...)
}

// DurationBinder provides a binder for [time.Duration]
type DurationBinder struct {
	binderSupportInterface[time.Duration]
}

// Bind obtains the duration value from the context
func (d *DurationBinder) Bind(c context.Context) (time.Duration, error) {
	return d.binderSupportInterface.Bind(c)
}

// Hours obtains the hours from the Duration
func (d *DurationBinder) Hours() Binder[float64] {
	return then(d, func(v time.Duration) float64 {
		return v.Hours()
	})
}

// Milliseconds obtains the milliseconds from the Duration
func (d *DurationBinder) Milliseconds() Binder[int64] {
	return then(d, func(v time.Duration) int64 {
		return v.Milliseconds()
	})
}

// Seconds obtains the seconds from the Duration
func (d *DurationBinder) Seconds() Binder[float64] {
	return then(d, func(v time.Duration) float64 {
		return v.Seconds()
	})
}

// FileBinder provides a binder for [cli.File]
type FileBinder struct {
	binderSupportInterface[*cli.File]
}

// Bind obtains the *File value from the context
func (f *FileBinder) Bind(c context.Context) (*cli.File, error) {
	return f.binderSupportInterface.Bind(c)
}

// Name obtains the name for the file
func (f *FileBinder) Name() Binder[string] {
	return then(f, func(f *cli.File) string {
		return f.Name
	})
}

// Dir obtains the directory component of the file path
func (f *FileBinder) Dir() Binder[string] {
	return then(f, (*cli.File).Dir)
}

// Exists reports whether the file exists
func (f *FileBinder) Exists() Binder[bool] {
	return then(f, (*cli.File).Exists)
}

// Ext obtains the file extension
func (f *FileBinder) Ext() Binder[string] {
	return then(f, (*cli.File).Ext)
}

// Base obtains the base name of the file
func (f *FileBinder) Base() Binder[string] {
	return then(f, (*cli.File).Base)
}

// OpenReader obtains a reader for the file
func (f *FileBinder) OpenReader() Binder[io.Reader] {
	return then(f, (*cli.File).OpenReader)
}

// CreateWriter obtains a writer for the file
func (f *FileBinder) CreateWriter() Binder[io.Writer] {
	return then(f, (*cli.File).CreateWriter)
}

// NameValueBinder provides a binder for [cli.NameValue]
type NameValueBinder struct {
	binderSupportInterface[*cli.NameValue]
}

// Bind obtains the *NameValue value from the context
func (f *NameValueBinder) Bind(c context.Context) (*cli.NameValue, error) {
	return f.binderSupportInterface.Bind(c)
}

// Name provides a delegate binder which obtains the name part
func (f *NameValueBinder) Name() Binder[string] {
	return then(f, func(f *cli.NameValue) string {
		return f.Name
	})
}

// Value provides a delegate binder which obtains the value part
func (f *NameValueBinder) Value() Binder[string] {
	return then(f, func(f *cli.NameValue) string {
		return f.Value
	})
}

func defaultBindOptional[T any](result T, err error) (T, bool, error) {
	rv := reflect.ValueOf(result)
	isZero := rv.IsValid() && rv.IsZero()
	return result, !isZero, err
}

// WithFallback implements a binder which can fall back to the
// given value. When the src binder returns the zero value, the
// fallback is used, or the zero value of T if there is no
// fallback given. As a special case, src may implement BindOptional,
// as described in [Binder] to determine whether the fallback is
// used.
func WithFallback[T any](src Binder[T], fallbackopt ...T) Binder[T] {
	if len(fallbackopt) > 1 {
		panic("expected zero or one arg")
	}

	return wrapWithComposite(&withFallbackBinder[T]{newDelegate(src), fallbackopt}).(Binder[T])
}

type withFallbackBinder[T any] struct {
	*delegateBinder[T]
	fallback []T
}

func (b *withFallbackBinder[T]) Bind(c context.Context) (result T, err error) {
	s, found, err := defaultLookupBind(b.src(), c)
	if err != nil {
		return result, err
	}
	if found {
		return s, nil
	}
	if !found && len(b.fallback) > 0 {
		return b.fallback[0], nil
	}
	return result, nil
}

type delegateBinder[T any] struct {
	Binder[T]
}

func newDelegate[T any](src Binder[T]) *delegateBinder[T] {
	return &delegateBinder[T]{src}
}

func (d *delegateBinder[V]) BindOptional(c context.Context) (V, bool, error) {
	return defaultBindOptional(d.src().Bind(c))
}

func (d *delegateBinder[T]) src() Binder[T] {
	return d.Binder
}

func (d *delegateBinder[_]) Initializer() cli.Action {
	if i, ok := d.src().(binderInit); ok {
		return i.Initializer()
	}
	return nil
}

func (d *delegateBinder[_]) SetName(name any) {
	if try, ok := d.src().(binderImpliedName); ok {
		try.SetName(name)
	}
}

func defaultLookupBind[T any](src Binder[T], c context.Context) (result T, found bool, err error) {
	if o, ok := src.(optionalBinder[T]); ok {
		return o.BindOptional(c)
	}
	s, err := src.Bind(c)
	if err != nil {
		return s, false, err
	}
	rv := reflect.ValueOf(s)
	isZero := rv.IsValid() && rv.IsZero()
	return s, !isZero, nil
}

// OfType converts a binder of string into a binder of T. The string is
// converted in the same way as setting the value of a flag or arg whose
// value is T, so any type described in [cli.Value] works, and an invalid
// string is an error.
//
// If the source has no value, the fallback is used, or the zero value of T if
// there is no fallback. A source reports that it has no value by implementing
// BindOptional (see [Binder]). For a source that doesn't, such as [String],
// the empty string means no value. The fallback is not converted, and it is
// not used for a source that has a value, including one that is empty.
func OfType[T any](src Binder[string], fallbackopt ...T) Binder[T] {
	if len(fallbackopt) > 1 {
		panic("expected zero or one arg")
	}
	return WithFallback(&ofTypeBinder[T]{newDelegate(src)}, fallbackopt...)
}

type ofTypeBinder[T any] struct {
	*delegateBinder[string]
}

func (b *ofTypeBinder[T]) Bind(c context.Context) (T, error) {
	result, _, err := b.BindOptional(c)
	return result, err
}

func (b *ofTypeBinder[T]) BindOptional(c context.Context) (result T, found bool, err error) {
	s, found, err := defaultLookupBind(b.src(), c)
	if !found || err != nil {
		return result, false, err
	}

	// Same conversions as SetValue; *T is unwrapped when T is itself a Value
	dest := support.BindSupportedValue(new(T))
	if err := cli.Set(dest, s); err != nil {
		return result, true, err
	}
	if v, ok := dest.(T); ok {
		return v, true, nil
	}
	return *dest.(*T), true, nil
}

// Seq applies an additional function to a binding. As a special case, if the original binder
// implements additional conventions, those are propagated into the result.
func Seq[T, U any](binder Binder[T], then func(T) (U, error)) Binder[U] {
	return SeqContext(binder, func(_ context.Context, t T) (U, error) {
		return then(t)
	})
}

// SeqContext applies an additional function with a context to a binding. As a
// special case, if the original binder implements additional conventions, those are propagated
// into the result.
func SeqContext[T, U any](binder Binder[T], then func(context.Context, T) (U, error)) Binder[U] {
	return wrapWithComposite(&thenBinder[T, U]{
		binder: binder,
		thunk:  then,
	}).(Binder[U])
}

func then[T, U any](b Binder[T], fn func(T) U) Binder[U] {
	return SeqContext(b, func(_ context.Context, t T) (U, error) {
		return fn(t), nil
	})
}

type thenBinder[T, U any] struct {
	binder Binder[T]
	thunk  func(context.Context, T) (U, error)
}

func (b *thenBinder[_, U]) BindOptional(c context.Context) (U, bool, error) {
	u, found, err := b.lookup(c)
	return u, found, err
}

func (b *thenBinder[_, U]) Bind(c context.Context) (U, error) {
	u, _, err := b.lookup(c)
	return u, err
}

func (b *thenBinder[_, U]) lookup(c context.Context) (U, bool, error) {
	t, found, err := defaultLookupBind(b.binder, c)
	if !found || err != nil {
		var zero U
		return zero, false, err
	}
	result, err := b.thunk(c, t)
	return result, true, err
}

func (b *thenBinder[_, _]) Initializer() cli.Action {
	if i, ok := b.binder.(binderInit); ok {
		return i.Initializer()
	}
	return nil
}

func (b *thenBinder[_, _]) SetName(name any) {
	if try, ok := b.binder.(binderImpliedName); ok {
		try.SetName(name)
	}
}

func wrapWithComposite[V any](in binderSupportInterface[V]) any {
	var zero V
	switch any(zero).(type) {
	case string:
		return &StringBinder{in.(binderSupportInterface[string])}
	case bool:
		return &BoolBinder{in.(binderSupportInterface[bool])}
	case time.Duration:
		return &DurationBinder{in.(binderSupportInterface[time.Duration])}
	case *cli.File:
		return &FileBinder{in.(binderSupportInterface[*cli.File])}
	case *cli.NameValue:
		return &NameValueBinder{in.(binderSupportInterface[*cli.NameValue])}
	}
	return in
}

func undefinedError(c *cli.Context, name any) error {
	return &cli.InternalError{
		Path:   c.Path(),
		Timing: c.Timing(),
		Err:    fmt.Errorf("flag or arg named in binding but not defined %q", name),
	}
}

var (
	_ binderSupportInterface[any] = (*binder[any])(nil)
	_ binderSupportInterface[any] = (*exactBinder[any])(nil)
	_ binderSupportInterface[any] = (*occurrencesBinder[any])(nil)
	_ binderSupportInterface[any] = (*withFallbackBinder[any])(nil)
	_ binderSupportInterface[any] = (*delegateBinder[any])(nil)
	_ Binder[*cli.File]           = (*FileBinder)(nil)
	_ Binder[bool]                = (*BoolBinder)(nil)
	_ Binder[string]              = (*StringBinder)(nil)
	_ Binder[*cli.NameValue]      = (*NameValueBinder)(nil)
)
