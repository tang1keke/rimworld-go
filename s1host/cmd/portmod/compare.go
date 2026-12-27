// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// comparison is how one same-name object differs between the trees.
type comparison struct {
	Key, Kind string
	// Direct: its own body, or its own fields, differ. Below: everything of
	// its own agrees but something it calls differs.
	Direct, Below bool
	Detail        string
	Users         int
}

// compare looks at every same-name object of the core that moved code uses:
// functions by body, types by field set.
func (p *port) compare() []comparison {
	boundary := p.boundary()
	changed := p.changedBelow(boundary)
	var out []comparison
	for _, x := range boundary {
		c := comparison{Key: shortKey(p.old.key(x.old)), Users: len(x.users)}
		switch o := x.old.(type) {
		case *types.Func:
			c.Kind = "func"
			if types.IsInterface(orEmpty(receiver(o))) {
				c.Kind = "interface method"
				break
			}
			if c.Direct = !p.sameBody(x.old, x.new); !c.Direct {
				c.Below = changed[x.old]
			}
		case *types.TypeName:
			c.Kind = "type"
			a, b := members(o, p.oldName), members(x.new, newName)
			c.Detail = setDiff(a, b)
			c.Direct = c.Detail != ""
		default:
			continue
		}
		out = append(out, c)
	}
	return out
}

func orEmpty(t types.Type) types.Type {
	if t == nil {
		return types.Typ[types.Int]
	}
	return t
}

// boundary is the used same-name objects, with the types that own a used
// field or method, by old name.
func (p *port) boundary() []*external {
	all := map[string]*external{}
	add := func(k string, old, new types.Object, users map[string]bool) {
		if all[k] == nil {
			all[k] = &external{old: old, new: new, users: map[string]bool{}}
		}
		for u := range users {
			all[k].users[u] = true
		}
	}
	for o, x := range p.used {
		k := p.old.key(o)
		add(k, x.old, x.new, x.users)
		owner := k
		for {
			i := strings.LastIndex(owner, ".")
			if i <= strings.LastIndex(owner, "/") {
				break
			}
			owner = owner[:i]
			t, ok := p.old.byKey[owner].(*types.TypeName)
			if !ok {
				continue
			}
			n, bad := p.resolve(t)
			if n == nil || bad != nil || owner == gamePath+".Game" || owner == gamePath+".mapState" {
				continue
			}
			add(owner, t, n, x.users)
		}
	}
	var out []*external
	for _, k := range sortedKeys(all) {
		out = append(out, all[k])
	}
	return out
}

func setDiff(a, b []string) string {
	var out []string
	for _, s := range a {
		if !slices.Contains(b, s) {
			out = append(out, "-"+short(s))
		}
	}
	for _, s := range b {
		if !slices.Contains(a, s) {
			out = append(out, "+"+short(s))
		}
	}
	return strings.Join(out, ", ")
}

func (p *port) sameBody(o, n types.Object) bool {
	a, _ := print(p.old, o, func(o types.Object) string { return p.mapKey(o) }, p.isHook)
	b, _ := print(p.new, n, func(o types.Object) string { return p.new.key(o) }, func(types.Object) bool { return false })
	return slices.Equal(a, b)
}

// changedBelow follows the calls from every object on the boundary and returns
// the old functions that have another body or reach one that does.
func (p *port) changedBelow(from []*external) map[types.Object]bool {
	calls := map[types.Object][]types.Object{}
	changed := map[types.Object]bool{}
	var queue []types.Object
	for _, x := range from {
		queue = append(queue, x.old)
	}
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		if _, seen := calls[o]; seen {
			continue
		}
		n, bad := p.resolve(o)
		if _, cs := print(p.old, o, func(types.Object) string { return "" }, p.isHook); n == nil || bad != nil || !p.sameBody(o, n) {
			calls[o], changed[o] = nil, true
		} else {
			calls[o] = cs
			queue = append(queue, cs...)
		}
	}
	for grew := true; grew; {
		grew = false
		for o, cs := range calls {
			if !changed[o] && slices.ContainsFunc(cs, func(c types.Object) bool { return changed[c] }) {
				changed[o], grew = true, true
			}
		}
	}
	return changed
}

// print is a function's body as tokens that do not depend on layout, comments,
// local names, package paths or the old hooks. calls are its own-module callees.
func print(x *index, o types.Object, name func(types.Object) string, hook func(types.Object) bool) (out []string, calls []types.Object) {
	s := x.decl[o]
	if s == nil {
		return nil, nil
	}
	f, ok := s.node.(*ast.FuncDecl)
	if !ok || f.Body == nil {
		return nil, nil
	}
	info := s.p.info
	locals := map[types.Object]string{}
	local := func(o types.Object) string {
		if locals[o] == "" {
			locals[o] = fmt.Sprintf("v%d", len(locals))
		}
		return locals[o]
	}
	for _, l := range []*ast.FieldList{f.Recv, f.Type.Params, f.Type.Results} {
		if l != nil {
			for _, fd := range l.List {
				for _, n := range fd.Names {
					local(info.Defs[n])
				}
			}
		}
	}
	w := &writer{q: s.p, p: &port{c: &table{}, old: x}, ended: map[types.Object]bool{}}
	words := map[token.Pos]string{}
	skip := map[token.Pos]token.Pos{}
	ast.Inspect(f.Body, func(n ast.Node) bool {
		if b, ok := n.(*ast.ExprStmt); ok {
			if c, ok := b.X.(*ast.CallExpr); ok {
				if callee := w.callee(c); callee != nil && hook(callee) {
					skip[b.Pos()] = b.End()
					return false
				}
			}
		}
		if e, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := e.X.(*ast.Ident); ok {
				if _, ok := info.Uses[id].(*types.PkgName); ok {
					skip[id.Pos()] = e.Sel.Pos()
				}
			}
		}
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		o := info.Uses[id]
		if o == nil {
			o = info.Defs[id]
		}
		if o == nil {
			return true
		}
		o = origin(o)
		if k := name(o); x.key(o) != "" {
			words[id.Pos()] = k
			if fn, ok := o.(*types.Func); ok && x.decl[fn] != nil {
				calls = append(calls, o)
			}
		} else if o.Pkg() == s.p.types && o.Parent() != nil {
			words[id.Pos()] = local(o)
		}
		return true
	})
	tf := x.t.fset.File(f.Pos())
	src := s.p.src[tf.Name()][tf.Offset(f.Body.Pos()):tf.Offset(f.Body.End())]
	var sc scanner.Scanner
	fs := token.NewFileSet()
	in := fs.AddFile("", fs.Base(), len(src))
	sc.Init(in, src, nil, 0)
	until := token.NoPos
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			return out, calls
		}
		at := f.Body.Pos() + token.Pos(in.Offset(pos))
		if at < until {
			continue
		}
		if end, ok := skip[at]; ok {
			until = end
			continue
		}
		switch {
		case tok == token.SEMICOLON || tok == token.COMMA:
			continue
		case words[at] != "":
			out = append(out, words[at])
		case lit != "":
			out = append(out, lit)
		default:
			out = append(out, tok.String())
		}
	}
}
