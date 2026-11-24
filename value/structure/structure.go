// Copyright 2025 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package structure provides a flag Value which can be used to initialize a structure.
// Under the covers, mergo is used.  The default configuration supports string-based conversion
// from all the types that joe-cli supports built-in.
package structure

import (
	"encoding"
	"flag"
	"net/url"
	"reflect"

	"github.com/Carbonfrost/joe-cli/internal/support"
	"github.com/mitchellh/mapstructure"
)

// Value is a value that uses structured initialization.  This allows arbitrary key value pairs
// to be used to initialize the inner value.  It uses the same semantics and syntax as cli.Map,
// including the short hand key-value pair syntax, a flag with multiple occurrences, and
// disabling splitting.
type Value struct {
	// V is the value that is actually initialized, a pointer to the struct.
	V any

	// Options specifies the mapstructure options to use during the conversion.
	// If nil, some default options are specified that supports viable weakly typed
	// parsing.  To stop this, the options must be explicitly set to non-nil slice
	// (or some other custom decoder config)
	Options []DecoderOption

	disableSplitting bool
}

// DecoderOption provides an option to the decoder
type DecoderOption func(*mapstructure.DecoderConfig)

var (
	valueType = reflect.TypeFor[flag.Value]()
	urlType   = reflect.TypeFor[*url.URL]()
)

// ErrorUnused is an option which makes it an error to have input specify fields that
// are unused by the decoder
func ErrorUnused(cfg *mapstructure.DecoderConfig) {
	cfg.ErrorUnused = true
}

// Of creates a Value which can be initialized using name-value pairs.  The argument v
// must be a pointer to a struct.   By default, a set of
// viable options provide conversions is also specified.  (To stop this,
// you must set or clear Options directly)
func Of(v any) *Value {
	return &Value{
		V: v,
	}
}

// Decode will apply values to the given output
func Decode(input, output any, opts ...DecoderOption) error {
	config := &mapstructure.DecoderConfig{
		Result: output,
	}
	if opts == nil {
		opts = viableOptions()
	}
	for _, opt := range opts {
		opt(config)
	}

	decoder, err := mapstructure.NewDecoder(config)
	if err != nil {
		return err
	}
	return decoder.Decode(input)
}

// Parse converts obtains the struct from text
func Parse(input string, output any, opts ...DecoderOption) error {
	if m, ok := output.(encoding.TextUnmarshaler); ok {
		return m.UnmarshalText([]byte(input))
	}
	args := parseArgs(input, false)
	return Decode(args, output, opts...)
}

// WithOptions applies additional options.
func (v *Value) WithOptions(options ...DecoderOption) *Value {
	v.Options = append(v.Options, options...)
	return v
}

// Value obtains the inner value.
func (v *Value) Value() any {
	return v.V
}

// DisableSplitting causes commas to be treated literally instead of as
// delimiters between values.
func (v *Value) DisableSplitting() {
	v.disableSplitting = true
}

// Set the text of the value.  Can be called successively to append.
func (v *Value) Set(arg string) error {
	args := parseArgs(arg, v.disableSplitting)
	return Decode(args, v.V, v.Options...)
}

func parseArgs(arg string, disableSplitting bool) map[string]string {
	if disableSplitting {
		key, value, _ := support.ParseKeyValue(arg)
		return map[string]string{key: value}

	}
	return support.FlattenValues(support.ParseMap(arg))
}

// String formats the value as comma-separated name-value pairs
func (v *Value) String() string {
	switch val := v.V.(type) {
	case map[string]string:
		return support.FormatMap(val, ",")
	default:
		output := map[string]string{}
		_ = mapstructure.Decode(val, &output)
		return support.FormatMap(output, ",")
	}
}

func viableOptions() []DecoderOption {
	return []DecoderOption{
		func(m *mapstructure.DecoderConfig) {
			m.WeaklyTypedInput = true
			m.DecodeHook = mapstructure.ComposeDecodeHookFunc(
				mapstructure.StringToIPHookFunc(),
				mapstructure.StringToIPNetHookFunc(),
				mapstructure.StringToSliceHookFunc(","),
				mapstructure.StringToTimeDurationHookFunc(),
				mapstructure.DecodeHookFunc(urlHook),
				mapstructure.DecodeHookFunc(valueHook),
				mapstructure.TextUnmarshallerHookFunc(),
				mapstructure.RecursiveStructToMapHookFunc(),
			)
		},
	}
}

func urlHook(from, to reflect.Type, data any) (any, error) {
	if from.Kind() != reflect.String || to != urlType {
		return data, nil
	}
	return url.Parse(data.(string))
}

func valueHook(from, to reflect.Value) (any, error) {
	if from.Kind() != reflect.String {
		return from.Interface(), nil
	}

	if !to.Type().Implements(valueType) {
		return from.Interface(), nil
	}

	result := to.Interface()
	err := result.(flag.Value).Set(from.String())
	return result, err
}

var _ flag.Value = (*Value)(nil)
