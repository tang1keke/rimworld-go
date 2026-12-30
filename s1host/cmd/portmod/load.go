// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// listed is what `go list` says about one package.
type listed struct {
	ImportPath, Dir, Name string
	GoFiles               []string
	ImportMap             map[string]string
	Standard              bool
	Error                 *struct{ Err string }
}

// pkg is one loaded package. Files, src and info are set only for packages
// of the game's module (own).
type pkg struct {
	path, dir string
	own       bool
	names     []string // file base names, as go list orders them
	files     []*ast.File
	src       map[string][]byte // full file name -> text
	types     *types.Package
	info      *types.Info
	errs      []string
}

// tree is one checkout, type-checked from source: no export data, no cache.
type tree struct {
	fset *token.FileSet
	meta map[string]*listed
	pkgs map[string]*pkg
	dirs []string // of the modules, to list what a generated file imports anew
}

// source is a directory of a module and the packages wanted from it.
type source struct {
	dir      string
	patterns []string
}

func load(sources ...source) (*tree, error) {
	t := &tree{fset: token.NewFileSet(), meta: map[string]*listed{}, pkgs: map[string]*pkg{}}
	var order []string
	for _, s := range sources {
		t.dirs = append(t.dirs, s.dir)
		more, err := t.list(s)
		if err != nil {
			return nil, err
		}
		order = append(order, more...)
	}
	for _, p := range order {
		if _, err := t.load(p); err != nil {
			return nil, err
		}
	}
	for _, p := range order {
		if q := t.pkgs[p]; q.own && len(q.errs) > 0 {
			return nil, fmt.Errorf("%s does not type-check: %s", p, q.errs[0])
		}
	}
	return t, nil
}

// list asks the go command about packages and what they import; it returns the
// new ones, importers last.
func (t *tree) list(s source) (order []string, err error) {
	cmd := exec.Command("go", append([]string{"list", "-e", "-deps",
		"-json=ImportPath,Dir,Name,GoFiles,ImportMap,Standard,Error"}, s.patterns...)...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list in %s: %w\n%s", s.dir, err, stderr.String())
	}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var l listed
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			return order, nil
		} else if err != nil {
			return nil, err
		}
		if l.Error != nil && len(l.GoFiles) == 0 {
			return nil, fmt.Errorf("go list in %s: %s: %s", s.dir, l.ImportPath, l.Error.Err)
		}
		if t.meta[l.ImportPath] == nil && l.ImportPath != "unsafe" {
			t.meta[l.ImportPath] = &l
			order = append(order, l.ImportPath)
		}
	}
}

func (t *tree) load(path string) (*pkg, error) {
	if path == "unsafe" {
		return &pkg{path: path, types: types.Unsafe}, nil
	}
	if p := t.pkgs[path]; p != nil {
		return p, nil
	}
	var err error
	for i := 0; i < len(t.dirs) && t.meta[path] == nil && !isOwn(path); i++ {
		_, err = t.list(source{t.dirs[i], []string{path}})
	}
	l := t.meta[path]
	if l == nil && err != nil {
		return nil, err
	}
	if l == nil && len(t.dirs) > 0 && strings.HasPrefix(path, ownPrefix+"api/") {
		return t.loadHand(path)
	}
	if l == nil {
		return nil, fmt.Errorf("package %s is not listed", path)
	}
	src := map[string][]byte{}
	var names []string
	for _, f := range l.GoFiles {
		full := filepath.Join(l.Dir, f)
		b, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		src[full] = b
		names = append(names, full)
	}
	return t.check(path, l.Dir, names, src)
}

// loadHand loads a package of the host that nothing is written into. The go
// command cannot list one while the generated packages it imports are not
// written yet; those are checked before it.
func (t *tree) loadHand(path string) (*pkg, error) {
	dir := filepath.Join(t.dirs[0], dirOf(path))
	names, err := handFiles(dir)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("package %s is not written", path)
	}
	src := map[string][]byte{}
	for _, n := range names {
		if src[n], err = os.ReadFile(n); err != nil {
			return nil, err
		}
	}
	p, err := t.check(path, dir, names, src)
	if err == nil && len(p.errs) > 0 {
		err = fmt.Errorf("%s does not type-check: %s", path, p.errs[0])
	}
	return p, err
}

// check parses and type-checks one package from the given texts.
func (t *tree) check(path, dir string, names []string, src map[string][]byte) (*pkg, error) {
	p := &pkg{path: path, dir: dir, own: isOwn(path)}
	mode := parser.SkipObjectResolution
	if p.own {
		mode |= parser.ParseComments
		p.src = src
		p.info = &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
			Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
			Implicits: map[ast.Node]types.Object{}, Scopes: map[ast.Node]*types.Scope{}}
	}
	for _, full := range names {
		f, err := parser.ParseFile(t.fset, full, src[full], mode)
		if err != nil {
			return nil, err
		}
		p.names = append(p.names, filepath.Base(full))
		p.files = append(p.files, f)
	}
	var vendored map[string]string
	if l := t.meta[path]; l != nil {
		vendored = l.ImportMap
	}
	conf := types.Config{IgnoreFuncBodies: !p.own, FakeImportC: true, Sizes: types.SizesFor("gc", "amd64"),
		Error: func(err error) { p.errs = append(p.errs, err.Error()) },
		Importer: importer(func(imp string) (*types.Package, error) {
			if m := vendored[imp]; m != "" {
				imp = m
			}
			q, err := t.load(imp)
			if err != nil {
				return nil, err
			}
			return q.types, nil
		})}
	p.types, _ = conf.Check(path, t.fset, p.files, p.info)
	t.pkgs[path] = p
	return p, nil
}

type importer func(string) (*types.Package, error)

func (f importer) Import(p string) (*types.Package, error) { return f(p) }

const ownPrefix = "rimworld-go/"

func isOwn(path string) bool { return strings.HasPrefix(path, ownPrefix) }
