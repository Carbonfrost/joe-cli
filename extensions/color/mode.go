// Copyright 2025 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package color

import (
	"flag"
	"fmt"
	"strings"
)

// Mode enumerates the color mode: on, off, or auto-detect
type Mode int

const (
	// Auto will enable color depending upon whether stdout is detected as TTY.
	Auto Mode = iota

	// Always enable terminal color
	Always

	// Never enable terminal color
	Never
)

// Synopsis describes the accepted values of the mode for use in usage text
func (*Mode) Synopsis() string {
	return "{auto|always|never}"
}

// Set parses the mode from its textual form. The values are case-insensitive:
// "auto"; "always", "true", "on", or empty; and "never", "false", or "off".
func (m *Mode) Set(arg string) error {
	switch strings.ToLower(arg) {
	case "auto":
		*m = Auto
	case "always", "true", "on", "":
		*m = Always
	case "never", "false", "off":
		*m = Never
	default:
		return fmt.Errorf("invalid value: %q", arg)
	}
	return nil
}

// String returns the textual form of the mode: "auto", "always", or "never"
func (m Mode) String() string {
	switch m {
	case Never:
		return "never"
	case Always:
		return "always"
	}
	return "auto"
}

var _ flag.Value = (*Mode)(nil)
