// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

// The old readers often serve many facets in one function that starts with
// `if facet == X`. A function named in the table's "split" is moved once per
// value of that parameter, with the branches of the other values left out.

// fixed is one parameter whose value is known.
type fixed struct {
	param types.Object
	value constant.Value
}

// live is what is left of a function once a parameter is known.
type live struct {
	p *port
	fixed
	dead map[ast.Node]bool
	kept map[ast.Node]kept
}

// kept is the branch that stands in for an if or switch statement.
type kept struct {
	list []ast.Stmt
	last bool // nothing after it is reachable: it needs no block of its own
}

// variant returns the stand-in for f with its split parameter set to v.
func (p *port) variant(f types.Object, v constant.Value) types.Object {
	key := p.old.key(f)
	name := fmt.Sprintf("Is%s", v.ExactString())
	par := p.splitParam(f)
	scope, prefix := p.splitConsts()
	for _, n := range scope.Names() {
		if c, ok := scope.Lookup(n).(*types.Const); ok && strings.HasPrefix(n, prefix) && types.Identical(c.Type(), par.Type()) && constant.Compare(c.Val(), token.EQL, v) {
			name = strings.TrimPrefix(n, prefix)
			break
		}
	}
	k := key + "@" + name
	if o := p.old.byKey[k]; o != nil {
		return o
	}
	o := types.NewFunc(f.Pos(), f.Pkg(), f.Name()+name, f.Type().(*types.Signature))
	p.old.byKey[k], p.old.keyOf[o], p.old.decl[o] = o, k, p.old.decl[f]
	l := &live{p: p, fixed: fixed{par, v}, dead: map[ast.Node]bool{}, kept: map[ast.Node]kept{}}
	l.block(p.old.decl[f].p, p.old.decl[f].node.(*ast.FuncDecl).Body.List)
	l.unused(p.old.decl[f].p, p.old.decl[f].node)
	p.live[o] = l
	return o
}

// splitConsts is the scope and the common prefix of the names a split goes by.
func (p *port) splitConsts() (*types.Scope, string) {
	path, prefix := p.c.SplitConsts, ""
	if i := strings.LastIndex(path, "."); i > strings.LastIndex(path, "/") {
		path, prefix = path[:i], path[i+1:]
	}
	if q := p.old.t.pkgs[path]; q != nil {
		return q.types.Scope(), prefix
	}
	return types.NewScope(nil, token.NoPos, token.NoPos, ""), prefix
}

func (p *port) splitParam(f types.Object) *types.Var {
	want := p.c.Split[p.old.key(f)]
	ps := f.Type().(*types.Signature).Params()
	for i := range ps.Len() {
		if ps.At(i).Name() == want {
			return ps.At(i)
		}
	}
	return nil
}

// variantOf is the variant a call reaches: its split argument is a constant,
// or the parameter that is known in the calling variant.
func (p *port) variantOf(q *pkg, c *ast.CallExpr, f types.Object, in *live) types.Object {
	f = origin(f)
	if p.c.Split[p.old.key(f)] == "" {
		return f
	}
	ps, par := f.Type().(*types.Signature).Params(), p.splitParam(f)
	for i := range ps.Len() {
		if ps.At(i) == par && i < len(c.Args) {
			if v := in.eval(q, c.Args[i]); v != nil {
				return p.variant(f, v)
			}
		}
	}
	return f
}

// eval is e's value if it is known.
func (l *live) eval(q *pkg, e ast.Expr) constant.Value {
	e = ast.Unparen(e)
	if v := q.info.Types[e].Value; v != nil {
		return v
	}
	if l == nil {
		return nil
	}
	switch e := e.(type) {
	case *ast.Ident:
		if q.info.Uses[e] == l.param {
			return l.value
		}
		return l.p.initial(q.info.Uses[e])
	case *ast.UnaryExpr:
		if v := l.eval(q, e.X); v != nil && e.Op == token.NOT {
			return constant.UnaryOp(token.NOT, v, 0)
		}
	case *ast.BinaryExpr:
		a, b := l.eval(q, e.X), l.eval(q, e.Y)
		switch e.Op {
		case token.LAND, token.LOR:
			stop := e.Op == token.LOR
			if a != nil && constant.BoolVal(a) == stop || b != nil && constant.BoolVal(b) == stop {
				return constant.MakeBool(stop)
			}
			if a != nil && b != nil {
				return constant.MakeBool(!stop)
			}
		case token.EQL, token.NEQ:
			if a != nil && b != nil {
				return constant.MakeBool(constant.Compare(a, e.Op, b))
			}
		}
	}
	return nil
}

// initial is the constant a package variable of the old game starts with and,
// as nothing assigns it, keeps.
func (p *port) initial(o types.Object) constant.Value {
	s := p.old.decl[o]
	if _, ok := o.(*types.Var); !ok || s == nil || s.p != p.oldGame {
		return nil
	}
	if p.assigned == nil {
		p.assigned = map[types.Object]bool{}
		for _, f := range p.oldGame.files {
			ast.Inspect(f, func(n ast.Node) bool {
				var set []ast.Expr
				switch n := n.(type) {
				case *ast.AssignStmt:
					set = n.Lhs
				case *ast.IncDecStmt:
					set = []ast.Expr{n.X}
				case *ast.UnaryExpr:
					if n.Op == token.AND {
						set = []ast.Expr{n.X}
					}
				}
				for _, e := range set {
					if id := firstIdent(e); id != nil {
						p.assigned[p.oldGame.info.Uses[id]] = true
					}
				}
				return true
			})
		}
	}
	v, ok := s.node.(*ast.ValueSpec)
	if !ok || p.assigned[o] {
		return nil
	}
	for i, n := range v.Names {
		if p.oldGame.info.Defs[n] == o && i < len(v.Values) {
			return p.oldGame.info.Types[v.Values[i]].Value
		}
	}
	return nil
}

// unused drops the locals that only the dead branches read.
func (l *live) unused(q *pkg, fn ast.Node) {
	for grew := true; grew; {
		grew = false
		uses := map[types.Object]bool{}
		l.inspect(fn, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				uses[q.info.Uses[id]] = true
			}
			return true
		})
		l.inspect(fn, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok || a.Tok != token.DEFINE || l.dead[a] {
				return true
			}
			for _, e := range a.Lhs {
				if id := firstIdent(e); id.Name != "_" && (q.info.Defs[id] == nil || uses[q.info.Defs[id]]) {
					return true
				}
			}
			for _, e := range a.Rhs {
				if !quietExpr(q, e) {
					return true
				}
			}
			l.dead[a], grew = true, true
			return false
		})
	}
}

// quietExpr: evaluating e has no effect.
func quietExpr(q *pkg, e ast.Expr) bool {
	quiet := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			t := q.info.Types[n.Fun]
			quiet = quiet && (t.IsType() || t.IsBuiltin())
		case *ast.UnaryExpr:
			quiet = quiet && n.Op != token.ARROW
		}
		return quiet
	})
	return quiet
}

func (l *live) block(q *pkg, list []ast.Stmt) {
	for i, s := range list {
		if l.stmt(q, s) {
			for _, rest := range list[i+1:] {
				l.dead[rest] = true
			}
			if k, ok := l.kept[s]; ok {
				k.last = true
				l.kept[s] = k
			}
			return
		}
	}
}

// stmt decides s and reports whether control cannot pass it.
func (l *live) stmt(q *pkg, s ast.Stmt) bool {
	keep := func(list []ast.Stmt) bool {
		if len(list) == 0 {
			l.dead[s] = true
			return false
		}
		l.block(q, list)
		l.kept[s] = kept{list: list}
		return ends(list)
	}
	switch s := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		l.block(q, s.List)
		return ends(s.List)
	case *ast.IfStmt:
		v := l.eval(q, s.Cond)
		if v == nil || s.Init != nil {
			l.block(q, s.Body.List)
			if s.Else != nil {
				l.stmt(q, s.Else)
			}
			return false
		}
		if constant.BoolVal(v) {
			return keep(s.Body.List)
		}
		if b, ok := s.Else.(*ast.BlockStmt); ok {
			return keep(b.List)
		} else if s.Else != nil {
			return keep([]ast.Stmt{s.Else})
		}
		l.dead[s] = true
	case *ast.SwitchStmt:
		if s.Init != nil || s.Tag == nil || breaks(s.Body) {
			break
		}
		tag := l.eval(q, s.Tag)
		if tag == nil {
			break
		}
		var pick, other []ast.Stmt
		found := false
		for _, c := range s.Body.List {
			c := c.(*ast.CaseClause)
			if c.List == nil {
				other = c.Body
			}
			for _, e := range c.List {
				v := l.eval(q, e)
				if v == nil {
					return false
				}
				if !found && constant.Compare(v, token.EQL, tag) {
					pick, found = c.Body, true
				}
			}
		}
		if !found {
			pick = other
		}
		return keep(pick)
	case *ast.ForStmt:
		l.block(q, s.Body.List)
	case *ast.RangeStmt:
		l.block(q, s.Body.List)
	}
	return false
}

func ends(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	switch s := list[len(list)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BlockStmt:
		return ends(s.List)
	}
	return false
}

// breaks: a break or fallthrough would mean something else without the switch.
func breaks(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if b, ok := n.(*ast.BranchStmt); ok && b.Label == nil && (b.Tok == token.BREAK || b.Tok == token.FALLTHROUGH) {
			found = true
		}
		return !found
	})
	return found
}

// inspect walks the part of n that is left.
func (l *live) inspect(n ast.Node, f func(ast.Node) bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if l != nil && n != nil {
			if l.dead[n] {
				return false
			}
			if k, ok := l.kept[n]; ok {
				for _, s := range k.list {
					l.inspect(s, f)
				}
				return false
			}
		}
		return f(n)
	})
}
