// Copyright 2026 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sentinel provides sentinel files, which persist a small amount of
// state between invocations of an app so that behavior can recur on a
// schedule, such as checking for updates on the first startup, every third
// startup, whenever 30 seconds have passed since the check last ran, or
// whenever the app version changes.
//
// A sentinel file is stored in the user cache directory. Its contents record
// the number of startups, the times of the last startup and of the last
// startup where the sentinel was active, whether the last invocation failed,
// and any values that rules store (see [State.SetValue]).
//
//	var maintenance = sentinel.New(
//	    sentinel.WithName("check-for-updates"),
//	    sentinel.WithExitSuccess(true),
//	    sentinel.OnNthStartup(1),
//	    sentinel.OnEveryNthStartup(3),
//	    sentinel.OnEveryInterval(30*time.Second),
//	    sentinel.OnVersionChange(),
//	)
//
//	app := &cli.App{
//	    Uses:   maintenance,
//	    Before: cli.IfMatch(maintenance.Active(), checkForUpdates),
//	}
package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	cli "github.com/Carbonfrost/joe-cli"
)

// File provides a sentinel file. It is an action which must be added to the
// Uses pipeline, where it reads the sentinel file, evaluates the rules to
// determine whether the sentinel is active, and arranges for the current
// startup to be recorded. The *File should be added to a single pipeline only.
//
// Recording happens in two steps. In the Before pipeline, the invocation is
// provisionally recorded as failed. In the After pipeline, which only runs
// when the invocation succeeds, the startup is recorded as successful. This
// allows failures to be detected even when the process exits abruptly.
// Invocations that fail before reaching the Before pipeline, such as those
// with usage errors, are not recorded at all.
type File struct {
	name        string
	dir         string
	exitSuccess bool
	rules       []Rule

	path   string
	state  *State
	active bool
}

// Option provides an option for configuring a sentinel file
type Option interface {
	apply(*File)
}

type optionFunc func(*File)

type activeFilter struct {
	f *File
}

const (
	dirName      = "sentinel"
	fileMode     = 0o644
	dirMode      = 0o755
	fallbackName = "default"
)

// New creates a sentinel file with the given options. Unless a rule is
// specified, the sentinel is never active.
func New(opts ...Option) *File {
	f := &File{}
	for _, o := range opts {
		o.apply(f)
	}
	return f
}

// WithName sets the name of the sentinel, which determines the name of the
// sentinel file. When not specified, the name is derived from the context path
// of the target where the sentinel is used. A name should be specified when
// more than one sentinel is used on the same target.
func WithName(name string) Option {
	return optionFunc(func(f *File) {
		f.name = name
	})
}

// WithDir sets the directory where the sentinel file is stored. When not
// specified, the file is stored in a directory named after the app within
// the user cache directory (see [os.UserCacheDir]).
func WithDir(dir string) Option {
	return optionFunc(func(f *File) {
		f.dir = dir
	})
}

// WithExitSuccess sets whether only successful invocations are counted.
// When true, a failed invocation does not increment the startup count, update
// the last startup or last active times, or persist values set by rules;
// it is only recorded as having failed. Otherwise, every invocation that
// reaches the Before pipeline is counted.
func WithExitSuccess(v bool) Option {
	return optionFunc(func(f *File) {
		f.exitSuccess = v
	})
}

// Execute sets up the sentinel. It must be called from the Uses pipeline.
func (f *File) Execute(ctx context.Context) error {
	c := cli.FromContext(ctx)
	if !c.IsInitializing() {
		return fmt.Errorf("sentinel must be set up in the Uses pipeline: %w", cli.ErrTimingTooLate)
	}

	path, err := f.resolvePath(c)
	if err != nil {
		return err
	}
	f.path = path
	f.state = newState(load(path), time.Now())
	f.active = f.evaluate(ctx)

	err = c.Before(cli.ActionOf(func() {
		pending := f.state.prev
		if !f.exitSuccess {
			pending = f.state.recorded(f.active)
		}
		pending.Failed = true
		f.write(pending)
	}))
	if err != nil {
		return err
	}
	return c.After(cli.ActionOf(func() {
		f.write(f.state.recorded(f.active))
	}))
}

// Active obtains a filter which matches when the sentinel is active for the
// current startup. The sentinel is active when any of its rules match. The
// filter never matches before the sentinel has been set up.
func (f *File) Active() cli.ContextFilter {
	return activeFilter{f}
}

// IsActive gets whether the sentinel is active for the current startup
func (f *File) IsActive() bool {
	return f.state != nil && f.active
}

// Path gets the path to the sentinel file, which is available once the
// sentinel has been set up
func (f *File) Path() string {
	return f.path
}

// State gets the state of the sentinel for the current startup, which is
// nil until the sentinel has been set up
func (f *File) State() *State {
	return f.state
}

func (f *File) evaluate(ctx context.Context) bool {
	// Every rule is evaluated so that each has the opportunity to store values
	var active bool
	for _, r := range f.rules {
		if r.Matches(ctx, f.state) {
			active = true
		}
	}
	return active
}

func (f *File) resolvePath(c *cli.Context) (string, error) {
	path := c.Path()
	appName := filepath.Base(os.Args[0])
	if len(path) > 0 {
		appName = path[0]
	}

	dir := f.dir
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(cache, sanitize(appName), dirName)
	}

	name := f.name
	if name == "" {
		name = strings.Join(path, "-")
	}
	name = sanitize(name)
	if name == "" {
		name = fallbackName
	}
	return filepath.Join(dir, name), nil
}

// load reads the sentinel file. A missing, unreadable, or corrupt file is
// treated as having no recorded startups.
func load(path string) record {
	var r record
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &r) != nil {
		return record{}
	}
	r.Count = max(0, r.Count)
	return r
}

// write persists the record to the sentinel file. Because the sentinel is a
// cache, failures to write it are not reported as errors of the app.
func (f *File) write(r record) {
	data, err := json.Marshal(r)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(f.path), dirMode); err != nil {
		return
	}
	_ = writeFile(f.path, data)
}

func writeFile(path string, data []byte) error {
	// Write to a temporary file then rename so that concurrent readers never
	// observe partial contents
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(fileMode), tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// sanitize converts the name into a portable file name
func sanitize(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '.', r == '_', r == '-':
			return r
		case r == '<', r == '>':
			return -1
		default:
			return '_'
		}
	}, name)
	return strings.Trim(name, ".-")
}

func (a activeFilter) Matches(context.Context) bool {
	return a.f.IsActive()
}

func (o optionFunc) apply(f *File) {
	o(f)
}

var (
	_ cli.Action        = (*File)(nil)
	_ cli.ContextFilter = activeFilter{}
	_ Option            = optionFunc(nil)
)
