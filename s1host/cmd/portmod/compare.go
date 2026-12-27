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
			if c.Direct = p.c.Judged[p.old.key(x.old)] == "" && !p.sameBody(x.old, x.new); !c.Direct {
				if below := changed[x.old]; len(below) > 0 {
					c.Below = true
					c.Detail = strings.Join(sortedKeys(below), ", ")
				}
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

// sameBody: the bodies agree but for layout, local names, the old hooks and
// functions of another name that agree themselves.
func (p *port) sameBody(o, n types.Object) bool {
	o, n = origin(o), origin(n)
	pair := [2]types.Object{o, n}
	if same, ok := p.same[pair]; ok {
		return same
	}
	p.same[pair] = true // for a call of itself
	same := p.sameText(o, n)
	if bo, bn := p.old.behind(o), p.new.behind(n); !same && (bo != o || bn != n) {
		same = p.sameBody(bo, bn)
	}
	p.same[pair] = same
	return same
}

func (p *port) sameText(o, n types.Object) bool {
	a, _ := print(p.old, o, p.mapKey, p)
	b, _ := print(p.new, n, p.new.key, nil)
	return (a == nil) == (b == nil) && slices.EqualFunc(a, b, func(x, y word) bool {
		if x.text == y.text {
			return true
		}
		if x.o == nil || y.o == nil {
			return false
		}
		_, fx := x.o.(*types.Func)
		_, fy := y.o.(*types.Func)
		if fx && fy {
			return p.old.decl[x.o] != nil && p.new.decl[y.o] != nil && p.sameBody(x.o, y.o)
		}
		cx, ok := x.o.(*types.Const)
		cy, ok2 := y.o.(*types.Const)
		return ok && ok2 && cx.Val().ExactString() == cy.Val().ExactString()
	})
}

// behind is what a function that only passes its arguments on stands for.
func (x *index) behind(o types.Object) types.Object {
	for range 8 {
		s := x.decl[o]
		if s == nil {
			return o
		}
		f, ok := s.node.(*ast.FuncDecl)
		if !ok || f.Body == nil || len(f.Body.List) != 1 {
			return o
		}
		r, ok := f.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(r.Results) != 1 {
			return o
		}
		c, ok := r.Results[0].(*ast.CallExpr)
		if !ok {
			return o
		}
		var ps []types.Object
		for _, l := range f.Type.Params.List {
			for _, n := range l.Names {
				ps = append(ps, s.p.info.Defs[n])
			}
		}
		if len(ps) != len(c.Args) || len(ps) == 0 {
			return o
		}
		for i, a := range c.Args {
			if id := firstIdent(a); id == nil || s.p.info.Uses[id] != ps[i] {
				return o
			}
		}
		id := calleeIdent(c)
		if id == nil {
			return o
		}
		to, ok := s.p.info.Uses[id].(*types.Func)
		if !ok || x.decl[to.Origin()] == nil || receiver(to) != nil {
			return o
		}
		o = to.Origin()
	}
	return o
}

// changedBelow follows the calls from every object on the boundary and says
// which functions with another body, and without a verdict, each one reaches.
func (p *port) changedBelow(from []*external) map[types.Object]map[string]bool {
	calls := map[types.Object][]types.Object{}
	changed := map[types.Object]map[string]bool{}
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
		calls[o] = nil
		k := p.old.key(o)
		if p.c.Judged[k] != "" {
			continue
		}
		n := p.new.byKey[p.mapKey(o)]
		_, cs := print(p.old, o, p.mapKey, p)
		if n == nil || !p.sameBody(o, n) {
			changed[o] = map[string]bool{shortKey(k): true}
			continue
		}
		calls[o] = cs
		queue = append(queue, cs...)
	}
	for grew := true; grew; {
		grew = false
		for o, cs := range calls {
			for _, c := range cs {
				for k := range changed[c] {
					if changed[o] == nil {
						changed[o] = map[string]bool{}
					}
					if !changed[o][k] {
						changed[o][k], grew = true, true
					}
				}
			}
		}
	}
	return changed
}

// word is one token of a body, with the package-level object it names.
type word struct {
	text string
	o    types.Object
}

// print is a function's body as tokens that do not depend on layout, comments,
// local names, package paths or the old hooks. calls are its own-module callees.
// hooks is the run whose hooks are left out, nil for the new tree.
func print(x *index, o types.Object, name func(types.Object) string, hooks *port) (out []word, calls []types.Object) {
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
	w := &writer{q: s.p, p: hooks, ended: map[types.Object]bool{}, quiet: true}
	words := map[token.Pos]word{}
	skip := map[token.Pos]token.Pos{}
	ast.Inspect(f.Body, func(n ast.Node) bool {
		if hooks != nil {
			switch b := n.(type) {
			case *ast.BlockStmt:
				w.findEnds(b.List)
			case *ast.CaseClause:
				w.findEnds(b.Body)
			case ast.Stmt:
				if w.hookStmt(b) {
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
			words[id.Pos()] = word{k, o}
			if fn, ok := o.(*types.Func); ok && x.decl[fn] != nil {
				calls = append(calls, o)
			}
		} else if o.Pkg() == s.p.types && o.Parent() != nil {
			words[id.Pos()] = word{local(o), nil}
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
		case words[at].text != "":
			out = append(out, words[at])
		case lit != "":
			out = append(out, word{lit, nil})
		default:
			out = append(out, word{tok.String(), nil})
		}
	}
}
