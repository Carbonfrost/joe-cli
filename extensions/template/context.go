// Copyright 2025 The Joe-cli Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package template

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/Carbonfrost/joe-cli"
)

// OutputContext is the state shared by generators while a template runs. It
// tracks the working directory, template variables, and the file system
// where output is written. It implements cli.FS: file names passed to its
// methods are expanded as templates using Vars and resolved relative to
// the working directory, and the operation is performed on the underlying FS.
// Methods that create or modify files also create any missing parent
// directories.
type OutputContext struct {
	// Vars contains the template variables. File names and file templates
	// are expanded using these values.
	Vars map[string]any

	// Overwrite indicates that existing files may be overwritten
	Overwrite bool

	// DryRun indicates that generators should report their changes without
	// writing them
	DryRun bool

	// MakeDirs controls whether the Dir generator implicitly creates directories
	MakeDirs bool

	// FS is the underlying file system where output is written
	FS cli.FS

	working []string
	out     cli.Writer
}

var (
	colors = map[string]cli.Color{
		"error":     cli.Red,
		"create":    cli.Green,
		"overwrite": cli.Cyan,
		"identical": cli.Gray,
	}
	padding = strings.Repeat(" ", 12)
)

// Do runs each of the generators in order, stopping at the first error
func (c *OutputContext) Do(ctx context.Context, gens ...Generator) error {
	for _, g := range gens {
		err := g.Generate(ctx, c)
		if err != nil {
			return err
		}
	}
	return nil
}

// Exists tests whether the named file exists. Any error other than the file
// not existing is treated as the file existing.
func (c *OutputContext) Exists(name string) bool {
	_, err := c.Stat(name)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

// File resolves the name of a file to a path. Names that start with a slash
// are returned as is. Otherwise, the name is expanded as a template using Vars and
// joined to the working directory.
func (c *OutputContext) File(name string) string {
	if strings.HasPrefix(name, "/") {
		return name
	}
	return filepath.Join(c.WorkDir(), c.expandName(name))
}

// WorkDir is the path to the working directory
func (c *OutputContext) WorkDir() string {
	return filepath.Clean(filepath.Join(c.working...))
}

// PushDir changes the working directory to the given name, relative to the current
// working directory. Use PopDir to restore the previous working directory.
func (c *OutputContext) PushDir(name string) error {
	c.working = append(c.working, name)
	return nil
}

// PopDir restores the working directory in effect before the last PushDir.
// It returns an error if there is no directory to pop.
func (c *OutputContext) PopDir() error {
	if len(c.working) == 0 {
		return fmt.Errorf("cannot pop dir")
	}

	c.working = c.working[0 : len(c.working)-1]
	return nil
}

// SetData sets a template variable
func (c *OutputContext) SetData(name string, value any) {
	c.Vars[name] = value
}

func (c *OutputContext) error(file string) {
	c.trace("error", file)
}

func (c *OutputContext) create(file string) {
	c.trace("create", file)
}

func (c *OutputContext) identical(file string) {
	c.trace("identical", file)
}

func (c *OutputContext) overwrite(file string) {
	c.trace("overwrite", file)
}

func (c *OutputContext) trace(category string, file string) {
	color, ok := colors[category]
	if !ok {
		color = cli.DefaultColor
	}
	out := c.out
	fmt.Fprint(out, padding[0:len(padding)-len(category)])
	out.SetForeground(color)
	fmt.Fprint(out, category)
	out.Reset()
	fmt.Fprint(out, "  ")

	fmt.Fprint(out, file)
	if c.DryRun {
		fmt.Fprint(out, " (dry-run)")
	}
	fmt.Fprintln(out)
}

func (c *OutputContext) reportChange(original []byte, name string, created bool) {
	if created {
		c.create(name)
		return
	}

	newContents, _ := func() ([]byte, error) {
		f, err := c.actualFS().Open(c.File(name))
		if err != nil {
			return nil, nil
		}
		return io.ReadAll(f)
	}()
	if bytes.Equal(original, newContents) {
		c.identical(name)
	} else {
		c.overwrite(name)
	}
}

func (c *OutputContext) expandName(name string) string {
	var buf bytes.Buffer
	tpl, err := template.New("fileName").Parse(name)
	if err != nil {
		return name
	}
	err = tpl.Execute(&buf, c.Vars)
	if err != nil {
		return name
	}
	return buf.String()
}

// Stat obtains information about the named file
func (c *OutputContext) Stat(name string) (fs.FileInfo, error) {
	return c.actualFS().Stat(c.File(name))
}

// Open opens the named file for reading
func (c *OutputContext) Open(name string) (fs.File, error) {
	return c.actualFS().Open(c.File(name))
}

// OpenContext opens the named file for reading using the given context
func (c *OutputContext) OpenContext(ctx context.Context, name string) (fs.File, error) {
	return c.actualFS().OpenContext(ctx, c.File(name))
}

// Chmod changes the mode of the named file
func (c *OutputContext) Chmod(name string, mode fs.FileMode) error {
	name, err := c.pathEnsure(name)
	if err != nil {
		return err
	}
	return c.actualFS().Chmod(name, mode)
}

// Chown changes the numeric uid and gid of the named file
func (c *OutputContext) Chown(name string, uid, gid int) error {
	name, err := c.pathEnsure(name)
	if err != nil {
		return err
	}
	return c.actualFS().Chown(name, uid, gid)
}

// Create creates or truncates the named file
func (c *OutputContext) Create(name string) (fs.File, error) {
	name, err := c.pathEnsure(name)
	if err != nil {
		return nil, err
	}
	return c.actualFS().Create(name)
}

// Mkdir creates a directory with the given permissions
func (c *OutputContext) Mkdir(name string, perm fs.FileMode) error {
	name, err := c.pathEnsure(name)
	if err != nil {
		return err
	}
	return c.actualFS().Mkdir(name, perm)
}

// MkdirAll creates a directory and any necessary parents
func (c *OutputContext) MkdirAll(path string, perm fs.FileMode) error {
	return c.actualFS().MkdirAll(c.File(path), perm)
}

// OpenFile opens the named file with the given flags and permissions
func (c *OutputContext) OpenFile(name string, flag int, perm fs.FileMode) (fs.File, error) {
	name = c.File(name)
	return c.actualFS().OpenFile(name, flag, perm)
}

// Remove removes the named file or empty directory
func (c *OutputContext) Remove(name string) error {
	name = c.File(name)
	return c.actualFS().Remove(name)
}

// RemoveAll removes the path and any children it contains
func (c *OutputContext) RemoveAll(path string) error {
	return c.actualFS().RemoveAll(c.File(path))
}

// Chtimes changes the access and modification times of the named file
func (c *OutputContext) Chtimes(name string, atime time.Time, mtime time.Time) error {
	name, err := c.pathEnsure(name)
	if err != nil {
		return err
	}
	return c.actualFS().Chtimes(name, atime, mtime)
}

// Rename renames (moves) a file or directory
func (c *OutputContext) Rename(oldpath, newpath string) error {
	oldpath, err := c.pathEnsure(oldpath)
	if err != nil {
		return err
	}

	newpath, err = c.pathEnsure(newpath)
	if err != nil {
		return err
	}

	return c.actualFS().Rename(oldpath, newpath)
}

func (c *OutputContext) pathEnsure(name string) (string, error) {
	name = c.expandName(name)
	if strings.HasPrefix(name, "/") {
		return name, nil
	}

	dir := filepath.Dir(name)
	if _, err := c.actualFS().Stat(dir); os.IsNotExist(err) {
		err = c.actualFS().MkdirAll(dir, 0755)
		if err != nil {
			return c.File(name), err
		}
	}

	return c.File(name), nil
}

func (c *OutputContext) actualFS() cli.FS {
	return c.FS
}

var (
	_ cli.FS = (*OutputContext)(nil)
)
