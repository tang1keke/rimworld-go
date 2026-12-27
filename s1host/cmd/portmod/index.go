// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// index names every package-level object, method and struct field of a tree
// by "<package path>.<Type>.<member>".
type index struct {
	t     *tree
	byKey map[string]types.Object
	keyOf map[types.Object]string
	decl  map[types.Object]*declSite
}

// declSite is where an object is declared.
type declSite struct {
	p    *pkg
	file int
	node ast.Node // *ast.FuncDecl, *ast.TypeSpec or *ast.ValueSpec
	gen  *ast.GenDecl
}

func newIndex(t *tree) *index {
	x := &index{t: t, byKey: map[string]types.Object{}, keyOf: map[types.Object]string{}, decl: map[types.Object]*declSite{}}
	for _, path := range sortedKeys(t.pkgs) {
		if p := t.pkgs[path]; p.own {
			x.add(p)
		}
	}
	return x
}

func (x *index) add(p *pkg) {
	set := func(k string, o types.Object) {
		x.byKey[k] = o
		if x.keyOf[o] == "" {
			x.keyOf[o] = k
		}
	}
	scope := p.types.Scope()
	for _, name := range scope.Names() {
		o := scope.Lookup(name)
		k := p.path + "." + name
		set(k, o)
		tn, ok := o.(*types.TypeName)
		if !ok {
			continue
		}
		if tn.IsAlias() {
			x.fields(k, tn.Type().Underlying(), func(k string, o types.Object) { x.byKey[k] = o })
			if n, ok := types.Unalias(tn.Type()).(*types.Named); ok {
				for i := range n.NumMethods() {
					x.byKey[k+"."+n.Method(i).Name()] = n.Method(i)
				}
			}
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		for i := range named.NumMethods() {
			set(k+"."+named.Method(i).Name(), named.Method(i))
		}
		if in, ok := named.Underlying().(*types.Interface); ok {
			for i := range in.NumExplicitMethods() {
				set(k+"."+in.ExplicitMethod(i).Name(), in.ExplicitMethod(i))
			}
		}
		x.fields(k, named.Underlying(), set)
	}
	for i, f := range p.files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				x.decl[p.info.Defs[d.Name]] = &declSite{p, i, d, nil}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						x.decl[p.info.Defs[s.Name]] = &declSite{p, i, s, d}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							x.decl[p.info.Defs[n]] = &declSite{p, i, s, d}
						}
					}
				}
			}
		}
	}
}

// fields names the members of a struct. An alias gives them a second name.
func (x *index) fields(k string, t types.Type, set func(string, types.Object)) {
	switch u := t.(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			f := u.Field(i)
			if x.byKey[k+"."+f.Name()] == f {
				continue
			}
			set(k+"."+f.Name(), f)
			x.fields(k+"."+f.Name(), f.Type(), set)
		}
	case *types.Slice:
		x.fields(k, u.Elem(), set)
	case *types.Array:
		x.fields(k, u.Elem(), set)
	case *types.Pointer:
		x.fields(k, u.Elem(), set)
	case *types.Map:
		x.fields(k, u.Elem(), set)
	}
}

// key is o's name in the tree ("" for a local or foreign object).
func (x *index) key(o types.Object) string { return x.keyOf[origin(o)] }

func origin(o types.Object) types.Object {
	switch o := o.(type) {
	case *types.Func:
		return o.Origin()
	case *types.Var:
		return o.Origin()
	}
	return o
}

// typeString spells t with every named type passed through name, so that the
// types of two trees can be compared.
func typeString(t types.Type, name func(*types.TypeName) string) string {
	s := func(t types.Type) string { return typeString(t, name) }
	tuple := func(v *types.Tuple, variadic bool) string {
		out := make([]string, v.Len())
		for i := range out {
			if out[i] = s(v.At(i).Type()); variadic && i == len(out)-1 {
				out[i] = "..." + strings.TrimPrefix(out[i], "[]")
			}
		}
		return strings.Join(out, ", ")
	}
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		out := name(t.Obj())
		if a := t.TypeArgs(); a.Len() > 0 {
			args := make([]string, a.Len())
			for i := range args {
				args[i] = s(a.At(i))
			}
			out += "[" + strings.Join(args, ", ") + "]"
		}
		return out
	case *types.Pointer:
		return "*" + s(t.Elem())
	case *types.Slice:
		return "[]" + s(t.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), s(t.Elem()))
	case *types.Map:
		return "map[" + s(t.Key()) + "]" + s(t.Elem())
	case *types.Chan:
		return [...]string{"chan ", "chan<- ", "<-chan "}[t.Dir()] + s(t.Elem())
	case *types.Signature:
		out := "func(" + tuple(t.Params(), t.Variadic()) + ")"
		switch r := t.Results(); r.Len() {
		case 0:
		case 1:
			out += " " + s(r.At(0).Type())
		default:
			out += " (" + tuple(r, false) + ")"
		}
		return out
	case *types.Struct:
		var fs []string
		for i := range t.NumFields() {
			f := t.Field(i)
			one := f.Name() + " " + s(f.Type())
			if f.Embedded() {
				one = s(f.Type())
			}
			fs = append(fs, one)
		}
		return "struct{ " + strings.Join(fs, "; ") + " }"
	case *types.Interface:
		var ms []string
		for i := range t.NumMethods() {
			ms = append(ms, t.Method(i).Name()+strings.TrimPrefix(s(t.Method(i).Type()), "func"))
		}
		if len(ms) == 0 {
			return "any"
		}
		return "interface{ " + strings.Join(ms, "; ") + " }"
	}
	return types.Unalias(t).String()
}

// shape is what must agree for two objects of one name to be the same: the
// kind, the type and, for a constant, the value.
func shape(o types.Object, name func(*types.TypeName) string) (kind, typ, value string) {
	switch o := o.(type) {
	case *types.Const:
		return "const", typeString(o.Type(), name), o.Val().ExactString()
	case *types.TypeName:
		return "type", "", ""
	case *types.Var:
		return "var", typeString(o.Type(), name), ""
	case *types.Func:
		return "func", typeString(o.Type(), name), ""
	}
	return fmt.Sprintf("%T", o), "", ""
}

// members lists the fields of a struct type, or the methods of an interface.
func members(o types.Object, name func(*types.TypeName) string) []string {
	var out []string
	switch u := o.Type().Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			out = append(out, u.Field(i).Name()+" "+typeString(u.Field(i).Type(), name))
		}
	case *types.Interface:
		for i := range u.NumMethods() {
			out = append(out, u.Method(i).Name()+" "+typeString(u.Method(i).Type(), name))
		}
	default:
		return []string{typeString(u, name)}
	}
	sort.Strings(out)
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func deref(t types.Type) types.Type {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		return types.Unalias(p.Elem())
	}
	return types.Unalias(t)
}

func isPointer(t types.Type) bool {
	_, ok := t.Underlying().(*types.Pointer)
	return ok
}

func namedOf(t types.Type) *types.TypeName {
	if n, ok := deref(t).(*types.Named); ok {
		return n.Obj()
	}
	return nil
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lineCount(fset *token.FileSet, n ast.Node) int {
	return fset.Position(n.End()).Line - fset.Position(n.Pos()).Line + 1
}
