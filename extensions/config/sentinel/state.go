// Copyright 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sentinel

import (
	"maps"
	"time"
)

// State provides the state of a sentinel for the current startup. It exposes
// what was recorded by previous invocations and lets rules store values that
// are persisted when the current startup is recorded.
type State struct {
	now    time.Time
	prev   record
	values map[string]string
}

type record struct {
	Count       int               `json:"count"`
	LastStartup time.Time         `json:"lastStartup,omitzero"`
	LastActive  time.Time         `json:"lastActive,omitzero"`
	Failed      bool              `json:"failed,omitempty"`
	Values      map[string]string `json:"values,omitempty"`
}

func newState(prev record, now time.Time) *State {
	values := maps.Clone(prev.Values)
	if values == nil {
		values = map[string]string{}
	}
	return &State{
		now:    now,
		prev:   prev,
		values: values,
	}
}

// Now gets the time of the current startup
func (s *State) Now() time.Time {
	return s.now
}

// Count gets the number of startups that were recorded prior to the current one
func (s *State) Count() int {
	return s.prev.Count
}

// Startup gets the number of the current startup, starting from 1
func (s *State) Startup() int {
	return s.prev.Count + 1
}

// LastStartup gets the time of the last recorded startup, which is the zero
// time if no startup has been recorded
func (s *State) LastStartup() time.Time {
	return s.prev.LastStartup
}

// LastActive gets the time of the last recorded startup where the sentinel
// was active, which is the zero time if the sentinel has never been active
func (s *State) LastActive() time.Time {
	return s.prev.LastActive
}

// LastFailed gets whether the previous invocation failed
func (s *State) LastFailed() bool {
	return s.prev.Failed
}

// Value gets a value that was stored by a previous invocation
func (s *State) Value(key string) (string, bool) {
	v, ok := s.prev.Values[key]
	return v, ok
}

// SetValue stores a value which is persisted when the current startup is
// recorded. If they are not set in the current invocation, the values are
// carried over from the previous invocation..
func (s *State) SetValue(key, value string) {
	s.values[key] = value
}

func (s *State) recorded(active bool) record {
	r := record{
		Count:       s.prev.Count + 1,
		LastStartup: s.now,
		LastActive:  s.prev.LastActive,
		Values:      maps.Clone(s.values),
	}
	if active {
		r.LastActive = s.now
	}
	return r
}
