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
//
// Whether a sentinel is active can also be overridden for a single run, such
// as by a flag. Use [SetActive] to define flags like --check-for-updates and
// --no-check-for-updates.
package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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

	path     string
	id       string
	state    *State
	active   bool
	override *bool
	sources  []func() (value, ok bool)
}

// Option provides an option for configuring a sentinel file
type Option interface {
	apply(*File)
}

type optionFunc func(*File)

type activeFilter struct {
	f *File
}

type nameFilter struct {
	name string
}

type services struct {
	mu    sync.RWMutex
	files map[string]*File
}

type servicesKeyType struct{}

var servicesKey servicesKeyType

func init() {
	cli.Extend(cli.WithContext(func(ctx context.Context) context.Context {
		return context.WithValue(ctx, servicesKey, &services{files: map[string]*File{}})
	}))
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
	f.id = f.resolveName(c)
	f.state = newState(load(path), time.Now())
	f.active = f.evaluate(ctx)

	err = c.Before(cli.ActionOf(func(ctx context.Context) {
		// The services are not available until after the Uses pipeline
		if svc, ok := ctx.Value(servicesKey).(*services); ok {
			svc.register(f)
		}
		pending := f.state.prev
		if !f.exitSuccess {
			pending = f.state.recorded(f.IsActive())
		}
		pending.Failed = true
		f.write(pending)
	}))
	if err != nil {
		return err
	}
	return c.After(cli.ActionOf(func() {
		f.write(f.state.recorded(f.IsActive()))
	}))
}

// FromContext retrieves a sentinel by name from the context. The name is
// the name specified using [WithName] or, when that was not specified, the name
// that was derived from the context path of the target where the sentinel is
// used. It returns nil if the sentinel has not been set up in the context.
func FromContext(ctx context.Context, name string) *File {
	svc, ok := ctx.Value(servicesKey).(*services)
	if !ok {
		return nil
	}
	return svc.lookup(name)
}

func (s *services) register(f *File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[f.id] = f
}

func (s *services) lookup(name string) *File {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.files[name]
}

// Active obtains a filter which matches when the sentinel with the given name
// is active for the current startup. The sentinel is retrieved from the
// context (see [FromContext]). The filter does not match if there is no such
// sentinel.
func Active(name string) cli.ContextFilter {
	return nameFilter{name}
}

// SetActive provides an action which overrides whether a sentinel is active
// for the current run of the app, regardless of the evaluation of its rules
// and the contents of the sentinel file (see [File.SetActive]).
// The sentinel is either a *File or the name of a sentinel (see [FromContext]).
// If value is specified, it is the value to set. Otherwise, the value is read
// from the flag or argument.
//
// The action provides a prototype which makes it suitable to define a flag
// that triggers or suppresses the sentinel. The prototype sets the name of
// the flag to the name of the sentinel, if known, and its value to a bool.
// Using the [cli.No] option for the flag provides a corresponding flag to
// suppress the sentinel.
//
//	&cli.Flag{
//	    Name:    "check-for-updates",
//	    Options: cli.No,
//	    Uses:    sentinel.SetActive(maintenance),
//	}
//
// When used with a flag or argument, the override applies only if it was
// specified. When the sentinel is a *File, the override is in effect as soon as
// the command line has been parsed, which is before the Before pipelines run.
// When the sentinel is identified by name, it can't be found until
// the Before pipeline runs, so the override is applied then, which is
// after the Before pipeline of the parent command.
func SetActive(sentinel any, value ...bool) cli.Action {
	if len(value) > 1 {
		panic("expected 0 or 1 args for value")
	}

	var name string
	file, _ := sentinel.(*File)
	switch s := sentinel.(type) {
	case *File:
		name = s.name
	case string:
		name = s
	default:
		panic(fmt.Sprintf("sentinel: expected *File or string for sentinel, but got %T", sentinel))
	}

	// resolve gets the override requested by the context, if any
	resolve := func(c *cli.Context) (bool, bool) {
		if len(value) > 0 {
			return value[0], overrideRequested(c)
		}
		return c.Bool(""), overrideRequested(c)
	}

	apply := func(c *cli.Context) error {
		f := file
		if f == nil {
			f = FromContext(c, name)
		}
		if f == nil {
			return fmt.Errorf("sentinel: no sentinel named %q in context", name)
		}
		if v, ok := resolve(c); ok {
			f.SetActive(v)
		}
		return nil
	}

	return cli.Pipeline(
		&cli.Prototype{
			Name:  name,
			Value: new(bool),
		},
		cli.ActionFunc(func(c *cli.Context) error {
			if !c.IsInitializing() {
				return apply(c)
			}
			if file != nil {
				// Read lazily so that the override takes effect as soon as
				// the command line is parsed
				file.sources = append(file.sources, func() (bool, bool) { return resolve(c) })
			}
			return c.Before(cli.ActionFunc(apply))
		}),
	)
}

// overrideRequested gets whether the context calls for an override. Flags and
// args apply the override only when specified, either directly or using the
// flag which is added by the cli.No option.
func overrideRequested(c *cli.Context) bool {
	switch {
	case c.IsFlag():
		return c.Seen("") || c.Seen("no-"+c.Flag().Name)
	case c.IsArg():
		return c.Seen("")
	}
	return true
}

// SetActive overrides whether the sentinel is active for the current run of
// the app. The override applies regardless of what the rules evaluate to and
// what is recorded in the sentinel file. It also determines whether the startup
// is recorded as one where the sentinel was active. The rules are still
// evaluated so that they can store values.
func (f *File) SetActive(value bool) {
	f.override = &value
}

// Active obtains a filter which matches when the sentinel is active for the
// current startup. The sentinel is active when any of its rules match. The
// filter never matches before the sentinel has been set up.
func (f *File) Active() cli.ContextFilter {
	return activeFilter{f}
}

// IsActive gets whether the sentinel is active for the current startup. If an
// override was set (see [File.SetActive]), it is the value of the override.
func (f *File) IsActive() bool {
	if f.override != nil {
		return *f.override
	}
	for _, src := range slices.Backward(f.sources) {
		if v, ok := src(); ok {
			return v
		}
	}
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

	name := sanitize(f.resolveName(c))
	if name == "" {
		name = fallbackName
	}
	return filepath.Join(dir, name), nil
}

func (f *File) resolveName(c *cli.Context) string {
	if f.name != "" {
		return f.name
	}
	return strings.Join(c.Path(), "-")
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

func (a nameFilter) Matches(ctx context.Context) bool {
	f := FromContext(ctx, a.name)
	return f != nil && f.IsActive()
}

func (o optionFunc) apply(f *File) {
	o(f)
}

var (
	_ cli.Action        = (*File)(nil)
	_ cli.ContextFilter = activeFilter{}
	_ cli.ContextFilter = nameFilter{}
	_ Option            = optionFunc(nil)
)
