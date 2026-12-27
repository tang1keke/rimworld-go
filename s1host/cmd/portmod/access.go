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
	file    string // game, mapstate or other
	pointer bool   // returns a pointer to the value instead of the value
	text    func(q *qualifier) string
	users   map[string]bool
}

func (a *accessor) use(by string) { a.users[by] = true }

// qualifier spells new types inside package game and collects the imports.
type qualifier struct {
	p    *port
	pkgs map[string]bool
}

func (q *qualifier) typ(t types.Type) string {
	return typeString(t, func(n *types.TypeName) string {
		if n.Pkg() == nil || n.Pkg() == q.p.newGame {
			return n.Name()
		}
		q.pkgs[n.Pkg().Path()] = true
		return q.p.alias(n.Pkg().Path()) + "." + n.Name()
	})
}

func (p *port) accessor(id, name, file string, make func(a *accessor)) *accessor {
	if a := p.acc[id]; a != nil {
		return a
	}
	if p.taken[name] {
		name += "Port" // a hand-written declaration has the name
	}
	a := &accessor{name: name, file: file, users: map[string]bool{}}
	make(a)
	p.acc[id] = a
	return a
}

// portNames gives every unexported name of the new package game its accessor
// name, whether it is used or not: a name must not change when another slice
// starts to use a second accessor. Game goes first, then mapState, then a
// package-level name; who comes later gets a longer one.
func (p *port) portNames() {
	p.names = map[types.Object]string{}
	seen := map[string]bool{"S1MapState": true, "S1CurrentMap": true, "S1SetMap": true}
	base := map[int][]types.Object{}
	for _, k := range sortedKeys(p.new.byKey) {
		o := p.new.byKey[k]
		if pathOf(o) != gamePath || o.Exported() {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(k, gamePath+"."), ".")
		switch {
		case parts[0] == "Game" && len(parts) == 2:
			base[0] = append(base[0], o)
		case parts[0] == "mapState" && len(parts) == 2:
			base[1] = append(base[1], o)
		case len(parts) == 1:
			base[2] = append(base[2], o)
		default:
			base[3] = append(base[3], o)
		}
	}
	for rank := range 4 {
		for _, o := range base[rank] {
			name := "S1"
			switch rank {
			case 0, 2:
				name += title(o.Name())
			case 1:
				name += "Map" + title(o.Name())
			case 3:
				for _, s := range strings.Split(strings.TrimPrefix(p.new.key(o), gamePath+"."), ".") {
					name += title(s)
				}
			}
			for seen[name] {
				name += [...]string{"OfGame", "OfMap", "Name", "Member"}[rank]
			}
			seen[name] = true
			p.names[o] = name
		}
	}
	p.names[p.newGame.Scope().Lookup("mapState")] = "S1MapState"
	p.names[p.new.byKey[gamePath+".Game.mapState"]] = "S1CurrentMap"
}

// ownerOf is the type a member belongs to and the file its accessor goes to.
func (p *port) ownerOf(o types.Object) (typ, name, file string) {
	k := strings.Split(strings.TrimPrefix(p.new.key(o), gamePath+"."), ".")
	typ = strings.Join(k[:len(k)-1], ".")
	switch typ {
	case "Game":
		return typ, p.names[o], "game"
	case "mapState":
		return typ, p.names[o], "mapstate"
	}
	return typ, p.names[o], "other"
}

// fieldAccessor returns the core's own field: the value itself where that is
// a word or a reference, a pointer where it is a struct or an array.
func (p *port) fieldAccessor(f *types.Var) *accessor {
	id := p.new.key(f)
	typ, name, file := p.ownerOf(f)
	return p.accessor(id, name, file, func(a *accessor) {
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
	return p.accessor(p.new.key(f), name, file, func(a *accessor) {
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
		return p.accessor(id, name, "other", func(a *accessor) {
			a.text = func(*qualifier) string { return "const " + a.name + " = " + o.Name() }
		})
	case *types.Var:
		return p.accessor(id, name, "other", func(a *accessor) {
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
		return p.accessor(id, name, "other", func(a *accessor) {
			a.text = func(q *qualifier) string { return q.wrap(a.name, sig, nil, o.Name()) }
		})
	}
	return nil
}

func (p *port) typeAlias(o *types.TypeName, name string) *accessor {
	return p.accessor(p.new.key(o), name, "other", func(a *accessor) {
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
	return p.accessor(id, name, "other", func(a *accessor) {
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

// setMap is the one write a reader may do: which map is current.
func (p *port) setMap() *accessor {
	return p.accessor(gamePath+".Game.mapState=", "S1SetMap", "game", func(a *accessor) {
		a.text = func(*qualifier) string { return "func " + a.name + "(v *Game, m *mapState) { v.mapState = m }" }
	})
}

// portFiles renders the accessors, one file per owner, sorted by name.
func (p *port) portFiles() map[string]string {
	byFile := map[string][]*accessor{}
	for _, k := range sortedKeys(p.acc) {
		a := p.acc[k]
		byFile[a.file] = append(byFile[a.file], a)
	}
	out := map[string]string{}
	for f, list := range byFile {
		sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
		q := &qualifier{p: p, pkgs: map[string]bool{}}
		var body strings.Builder
		for _, a := range list {
			body.WriteString(a.text(q) + "\n\n")
		}
		out["s1_port_"+f+"_gen.go"] = p.file("game", q.pkgs, body.String())
	}
	return out
}
