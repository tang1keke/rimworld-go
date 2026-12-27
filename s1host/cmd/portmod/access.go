// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"go/types"
	"sort"
	"strings"
)

// accessor is one generated declaration of package game.
type accessor struct {
	name    string
	pkg     string
	file    string // game, mapstate or other; "" in every package but game
	pointer bool   // returns a pointer to the value instead of the value
	text    func(q *qualifier) string
	users   map[string]bool
}

func (a *accessor) use(by string) { a.users[by] = true }

// qualifier spells new types inside package game and collects the imports.
type qualifier struct {
	p    *port
	in   string // import path of the package the text is in
	pkgs map[string]bool
}

func (q *qualifier) typ(t types.Type) string {
	return typeString(t, func(n *types.TypeName) string {
		if n.Pkg() == nil || n.Pkg().Path() == q.in {
			return n.Name()
		}
		q.pkgs[n.Pkg().Path()] = true
		return q.p.alias(n.Pkg().Path()) + "." + n.Name()
	})
}

func (p *port) accessor(id, pkg, name, file string, make func(a *accessor)) *accessor {
	if a := p.acc[id]; a != nil {
		return a
	}
	if p.taken[pkg+"."+name] {
		name += "Port" // a hand-written declaration has the name
	}
	if pkg != gamePath {
		file = ""
	}
	a := &accessor{name: name, pkg: pkg, file: file, users: map[string]bool{}}
	make(a)
	p.acc[id] = a
	return a
}

// portNames gives every unexported name of the core its accessor name, whether
// it is used or not: a name must not change when another slice starts to use a
// second accessor. In package game a member of Game goes first, then one of
// mapState, then a package-level name; who comes later gets a longer one.
func (p *port) portNames() {
	p.names = map[types.Object]string{}
	seen := map[string]bool{gamePath + ".S1MapState": true, gamePath + ".S1CurrentMap": true, gamePath + ".S1SetMap": true}
	var base [4][]types.Object
	parts := func(o types.Object) []string {
		return strings.Split(strings.TrimPrefix(p.new.key(o), pathOf(o)+"."), ".")
	}
	for _, k := range sortedKeys(p.new.byKey) {
		o := p.new.byKey[k]
		if !strings.HasPrefix(pathOf(o), "rimworld-go/internal/") || o.Exported() || p.new.key(o) != k {
			continue
		}
		ps, rank := parts(o), 3
		switch {
		case len(ps) == 1:
			rank = 2
		case pathOf(o) == gamePath && len(ps) == 2 && ps[0] == "Game":
			rank = 0
		case pathOf(o) == gamePath && len(ps) == 2 && ps[0] == "mapState":
			rank = 1
		}
		base[rank] = append(base[rank], o)
	}
	for rank, list := range base {
		for _, o := range list {
			name := "S1"
			switch rank {
			case 0, 2:
				name += title(o.Name())
			case 1:
				name += "Map" + title(o.Name())
			case 3:
				for _, s := range parts(o) {
					name += title(s)
				}
			}
			for seen[pathOf(o)+"."+name] {
				name += [...]string{"OfGame", "OfMap", "Name", "Member"}[rank]
			}
			seen[pathOf(o)+"."+name] = true
			p.names[o] = name
		}
	}
	if m := p.newGame.Scope().Lookup("mapState"); m != nil {
		p.names[m] = "S1MapState"
		p.names[p.new.byKey[gamePath+".Game.mapState"]] = "S1CurrentMap"
	}
}

// ownerOf is the type a member belongs to and the file its accessor goes to.
func (p *port) ownerOf(o types.Object) (typ, name, file string) {
	k := strings.Split(strings.TrimPrefix(p.new.key(o), pathOf(o)+"."), ".")
	typ = strings.Join(k[:len(k)-1], ".")
	switch typ {
	case "Game":
		return typ, p.names[o], "game"
	case "mapState":
		return typ, p.names[o], "mapstate"
	}
	return typ, p.names[o], "other"
}

// accessorOf is the accessor of a new name, nil if there can be none.
func (p *port) accessorOf(k string) *accessor {
	switch o := p.new.byKey[k].(type) {
	case nil:
		return nil
	case *types.Var:
		if o.IsField() {
			return p.fieldAccessor(o)
		}
		return p.nameAccessor(o)
	case *types.Func:
		if receiver(o) != nil {
			return p.methodAccessor(o)
		}
		return p.nameAccessor(o)
	default:
		return p.nameAccessor(o)
	}
}

// generic: o belongs to a type with type parameters, which no accessor covers.
func (p *port) generic(o types.Object) bool {
	k := p.new.key(o)
	for i := strings.LastIndex(k, "."); i > strings.LastIndex(k, "/"); i = strings.LastIndex(k, ".") {
		k = k[:i]
		if t, ok := p.new.byKey[k].(*types.TypeName); ok {
			if n, ok := t.Type().(*types.Named); ok && n.TypeParams().Len() > 0 {
				return true
			}
		}
	}
	return false
}

// fieldAccessor returns the core's own field: the value itself where that is
// a word or a reference, a pointer where it is a struct or an array.
func (p *port) fieldAccessor(f *types.Var) *accessor {
	id := p.new.key(f)
	typ, name, file := p.ownerOf(f)
	return p.accessor(id, pathOf(f), name, file, func(a *accessor) {
		a.pointer = big(f.Type())
		a.text = func(q *qualifier) string {
			star, amp := "", ""
			if a.pointer {
				star, amp = "*", "&"
			}
			return fmt.Sprintf("func %s(v *%s) %s%s { return %sv.%s }", a.name, typ, star, q.typ(f.Type()), amp, f.Name())
		}
	})
}

func big(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Struct, *types.Array:
		return true
	}
	return false
}

func (p *port) methodAccessor(f *types.Func) *accessor {
	_, name, file := p.ownerOf(f)
	return p.accessor(p.new.key(f), pathOf(f), name, file, func(a *accessor) {
		a.text = func(q *qualifier) string {
			sig := f.Type().(*types.Signature)
			return q.wrap(a.name, sig, sig.Recv().Type(), f.Name())
		}
	})
}

// wrap is a function that passes its arguments to f, a method when recv is set.
func (q *qualifier) wrap(name string, sig *types.Signature, recv types.Type, f string) string {
	var ps, args []string
	if recv != nil {
		ps, f = append(ps, "v "+q.typ(recv)), "v."+f
	}
	for i := range sig.Params().Len() {
		n, t := fmt.Sprintf("a%d", i), q.typ(sig.Params().At(i).Type())
		if sig.Variadic() && i == sig.Params().Len()-1 {
			t, args = "..."+strings.TrimPrefix(t, "[]"), append(args, n+"...")
		} else {
			args = append(args, n)
		}
		ps = append(ps, n+" "+t)
	}
	res, ret := "", ""
	if r := sig.Results(); r.Len() > 0 {
		var ts []string
		for i := range r.Len() {
			ts = append(ts, q.typ(r.At(i).Type()))
		}
		res, ret = " ("+strings.Join(ts, ", ")+")", "return "
	}
	return fmt.Sprintf("func %s(%s)%s { %s%s(%s) }", name, strings.Join(ps, ", "), res, ret, f, strings.Join(args, ", "))
}

// nameAccessor exports a package-level name (nil for a generic one).
func (p *port) nameAccessor(o types.Object) *accessor {
	id, name := p.new.key(o), p.names[o]
	switch o := o.(type) {
	case *types.TypeName:
		if n, ok := o.Type().(*types.Named); ok && n.TypeParams().Len() > 0 {
			return nil
		}
		return p.typeAlias(o, name)
	case *types.Const:
		return p.accessor(id, pathOf(o), name, "other", func(a *accessor) {
			a.text = func(*qualifier) string { return "const " + a.name + " = " + o.Name() }
		})
	case *types.Var:
		return p.accessor(id, pathOf(o), name, "other", func(a *accessor) {
			a.pointer = big(o.Type())
			a.text = func(q *qualifier) string {
				star, amp := "", ""
				if a.pointer {
					star, amp = "*", "&"
				}
				return fmt.Sprintf("func %s() %s%s { return %s%s }", a.name, star, q.typ(o.Type()), amp, o.Name())
			}
		})
	case *types.Func:
		sig := o.Type().(*types.Signature)
		if sig.TypeParams().Len() > 0 {
			return nil
		}
		return p.accessor(id, pathOf(o), name, "other", func(a *accessor) {
			a.text = func(q *qualifier) string { return q.wrap(a.name, sig, nil, o.Name()) }
		})
	}
	return nil
}

func (p *port) typeAlias(o *types.TypeName, name string) *accessor {
	return p.accessor(p.new.key(o), pathOf(o), name, "other", func(a *accessor) {
		a.text = func(*qualifier) string { return "type " + a.name + " = " + o.Name() }
	})
}

// constructor builds a value of an unexported type from the given fields.
func (p *port) constructor(t *types.TypeName, fields []string) *accessor {
	name := "S1New" + title(t.Name())
	id := p.new.key(t) + "{" + strings.Join(fields, ",") + "}"
	for _, f := range fields {
		name += title(f)
	}
	return p.accessor(id, pathOf(t), name, "other", func(a *accessor) {
		a.pointer = true
		a.text = func(q *qualifier) string {
			var ps, set []string
			for i, f := range fields {
				o := p.new.byKey[p.new.key(t)+"."+f]
				ps = append(ps, fmt.Sprintf("a%d %s", i, q.typ(o.Type())))
				set = append(set, fmt.Sprintf("%s: a%d", f, i))
			}
			return fmt.Sprintf("func %s(%s) *%s { return &%s{%s} }", a.name, strings.Join(ps, ", "), t.Name(), t.Name(), strings.Join(set, ", "))
		}
	})
}

// neededConstructor resolves a constructor name used by a hand-written file.
func (p *port) neededConstructor(k string) *accessor {
	if p.taken[k] {
		return nil
	}
	dot := strings.LastIndex(k, ".")
	if dot <= 0 {
		return nil
	}
	pkgPath, name := k[:dot], k[dot+1:]
	if !strings.HasPrefix(name, "S1New") {
		return nil
	}
	rest := strings.TrimPrefix(name, "S1New")
	pkgPrefix := pkgPath + "."
	for _, key := range sortedKeys(p.new.byKey) {
		if !strings.HasPrefix(key, pkgPrefix) || strings.Contains(key[len(pkgPrefix):], ".") {
			continue
		}
		tn, ok := p.new.byKey[key].(*types.TypeName)
		if !ok || tn.Exported() || tn.IsAlias() {
			continue
		}
		if named, ok := tn.Type().(*types.Named); ok && named.TypeParams().Len() > 0 {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		prefix := title(tn.Name())
		if !strings.HasPrefix(rest, prefix) {
			continue
		}
		if fields, ok := matchStructFields(st, strings.TrimPrefix(rest, prefix)); ok {
			return p.constructor(tn, fields)
		}
	}
	return nil
}

func matchStructFields(st *types.Struct, rest string) ([]string, bool) {
	if rest == "" {
		return nil, true
	}
	var fields []string
	used := map[int]bool{}
	var walk func(string) bool
	walk = func(s string) bool {
		if s == "" {
			return true
		}
		for i := range st.NumFields() {
			if used[i] {
				continue
			}
			f := st.Field(i)
			part := title(f.Name())
			if !strings.HasPrefix(s, part) {
				continue
			}
			used[i] = true
			fields = append(fields, f.Name())
			if walk(strings.TrimPrefix(s, part)) {
				return true
			}
			fields = fields[:len(fields)-1]
			used[i] = false
		}
		return false
	}
	if walk(rest) {
		return fields, true
	}
	return nil, false
}

// setMap is the one write a reader may do: which map is current.
func (p *port) setMap() *accessor {
	return p.accessor(gamePath+".Game.mapState=", gamePath, "S1SetMap", "game", func(a *accessor) {
		a.text = func(*qualifier) string { return "func " + a.name + "(v *Game, m *mapState) { v.mapState = m }" }
	})
}

type portFile struct{ pkg, text string }

// portFiles renders the accessors, in package game one file per owner,
// sorted by name.
func (p *port) portFiles() map[string]portFile {
	byFile := map[[2]string][]*accessor{}
	for _, k := range sortedKeys(p.acc) {
		a := p.acc[k]
		byFile[[2]string{a.pkg, a.file}] = append(byFile[[2]string{a.pkg, a.file}], a)
	}
	out := map[string]portFile{}
	for k, list := range byFile {
		sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
		q := &qualifier{p: p, in: k[0], pkgs: map[string]bool{}}
		var body strings.Builder
		for _, a := range list {
			body.WriteString(a.text(q) + "\n\n")
		}
		name := "s1_port_gen.go"
		if k[1] != "" {
			name = "s1_port_" + k[1] + "_gen.go"
		}
		out[dirOf(k[0])+"/"+name] = portFile{k[0], p.file(p.new.t.meta[k[0]].Name, q.pkgs, body.String())}
	}
	return out
}
