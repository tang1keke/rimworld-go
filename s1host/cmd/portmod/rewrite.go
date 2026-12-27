// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type placed struct {
	text string
	ptr  bool
}

// writer turns one old declaration (or one file of a moved package) into its
// new text. It copies the source and replaces only the parts it understands,
// so comments and layout stay.
type writer struct {
	p    *port
	q    *pkg
	src  []byte
	base token.Pos // position of src[0]
	user string
	home string // import path the text goes to
	pkgs map[string]bool
	out  []issue
	// places remembers what place said, so that nothing is listed twice.
	places map[ast.Expr]placed
	// ended are the locals that held a hook's finish function.
	ended map[types.Object]bool
	skip  map[ast.Node]bool // specs that are written by hand already
	live  *live             // set for one variant of a split function
	quiet bool              // only looking: a removed hook is not listed
}

func (p *port) writer(q *pkg, file int, user, home string) *writer {
	f := q.files[file]
	tf := p.old.t.fset.File(f.Pos())
	return &writer{p: p, q: q, src: q.src[tf.Name()], base: token.Pos(tf.Base()), user: user, home: home,
		pkgs: map[string]bool{}, places: map[ast.Expr]placed{}, ended: map[types.Object]bool{}}
}

func (w *writer) text(from, to token.Pos) string { return string(w.src[from-w.base : to-w.base]) }

func (w *writer) list(at token.Pos, i issue) string {
	pos := w.p.old.t.fset.Position(at)
	i.Pos = fmt.Sprintf("%s:%d", shortFile(pos.Filename), pos.Line)
	w.out = append(w.out, i)
	return " /* portmod: " + i.Kind + ": " + strings.ReplaceAll(strings.ReplaceAll(i.Old+": "+i.Detail, "*/", "* /"), "\n", " ") + " */"
}

func shortFile(f string) string {
	if i := strings.Index(f, "/internal/"); i >= 0 {
		return f[i+1:]
	}
	return f
}

// copy is n's text with its direct children rewritten.
func (w *writer) copy(n ast.Node) string {
	var kids []ast.Node
	ast.Inspect(n, func(c ast.Node) bool {
		if c == nil || c == n {
			return c == n
		}
		kids = append(kids, c)
		return false
	})
	return w.join(n.Pos(), n.End(), kids)
}

func (w *writer) join(from, to token.Pos, kids []ast.Node) string {
	sort.SliceStable(kids, func(i, j int) bool { return kids[i].Pos() < kids[j].Pos() })
	var b strings.Builder
	at := from
	for _, k := range kids {
		if k.Pos() < at || k.End() > to {
			continue // a line comment lies outside its field
		}
		if s := w.node(k); s != "" || k.Pos() == k.End() {
			b.WriteString(w.text(at, k.Pos()))
			b.WriteString(s)
		} else if gap, _, more := strings.Cut(w.text(at, k.Pos()), "\n"); more {
			b.WriteString(gap + "\n") // a statement that goes takes the comment above it along
		} else {
			b.WriteString(gap)
			if w.src[k.End()-w.base] == ';' { // one of several on a line
				at = k.End() + 1
				continue
			}
		}
		at = k.End()
	}
	b.WriteString(w.text(at, to))
	return b.String()
}

func (w *writer) node(n ast.Node) string {
	if w.skip[n] {
		return ""
	}
	if w.live != nil {
		if w.live.dead[n] {
			return ""
		}
		if k, ok := w.live.kept[n]; ok {
			w.findEnds(k.list)
			kids := make([]ast.Node, len(k.list))
			for i, s := range k.list {
				kids[i] = s
			}
			s := w.join(k.list[0].Pos(), k.list[len(k.list)-1].End(), kids)
			if !k.last {
				s = "{\n" + s + "\n}"
			}
			return s
		}
	}
	switch n := n.(type) {
	case *ast.Comment, *ast.CommentGroup, *ast.BasicLit:
		return w.text(n.Pos(), n.End())
	case *ast.BlockStmt:
		w.findEnds(n.List)
	case *ast.CaseClause:
		w.findEnds(n.Body)
	case *ast.AssignStmt:
		return w.assign(n)
	case *ast.IncDecStmt:
		if w.reaches(n.X) {
			return w.text(n.Pos(), n.End()) + w.list(n.Pos(), issue{Kind: write, Old: w.text(n.X.Pos(), n.X.End())})
		}
	case ast.Expr:
		return w.expr(n)
	}
	if s, ok := n.(ast.Stmt); ok && (w.hookStmt(s) || w.p.unknownFamily(w.q, s)) {
		return ""
	}
	return w.copy(n)
}

// unknownFamily: s fills the fields of a family that the table calls unknown.
func (p *port) unknownFamily(q *pkg, s ast.Stmt) bool {
	i, ok := s.(*ast.IfStmt)
	if !ok || i.Init != nil || i.Else != nil {
		return false
	}
	c, ok := i.Cond.(*ast.BinaryExpr)
	if !ok || c.Op != token.NEQ {
		return false
	}
	a, ok := ast.Unparen(c.X).(*ast.BinaryExpr)
	if !ok || a.Op != token.AND {
		return false
	}
	id := firstIdent(a.Y)
	if id == nil || q.info.Uses[id] == nil {
		return false
	}
	_, unknown := p.c.Unknown[shortKey(p.old.key(q.info.Uses[id]))]
	return unknown
}

// Hooks

func (w *writer) hookCall(e ast.Expr) types.Object {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return nil
	}
	if o := w.callee(c); o != nil && w.p.isHook(o) {
		return o
	}
	return w.hookCall(c.Fun) // captureX(...)()
}

func (w *writer) callee(c *ast.CallExpr) types.Object {
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		return w.q.info.Uses[f]
	case *ast.SelectorExpr:
		return w.q.info.Uses[f.Sel]
	}
	return nil
}

func (w *writer) dropped(at token.Pos, o types.Object) {
	if w.quiet {
		return
	}
	pos := w.p.old.t.fset.Position(at)
	w.p.hooks = append(w.p.hooks, issue{Kind: "hook removed", Old: shortKey(w.p.old.key(o)), Detail: w.user,
		Pos: fmt.Sprintf("%s:%d", shortFile(pos.Filename), pos.Line)})
}

// findEnds notes the locals set from a hook alone: `done := g.captureX()`.
func (w *writer) findEnds(list []ast.Stmt) {
	for _, s := range list {
		if a, ok := s.(*ast.AssignStmt); ok && a.Tok == token.DEFINE && len(a.Lhs) == 1 && len(a.Rhs) == 1 && w.hookCall(a.Rhs[0]) != nil {
			if _, isFunc := w.q.info.TypeOf(a.Lhs[0]).Underlying().(*types.Signature); isFunc {
				if o := w.q.info.Defs[firstIdent(a.Lhs[0])]; o != nil {
					w.ended[o] = true
				}
			}
		}
	}
}

// hookStmt reports (and lists) a statement that does nothing but feed the
// old journal.
func (w *writer) hookStmt(s ast.Stmt) bool {
	var e ast.Expr
	switch s := s.(type) {
	case *ast.ExprStmt:
		e = s.X
	case *ast.DeferStmt:
		e = s.Call
	case *ast.AssignStmt:
		if s.Tok != token.DEFINE || len(s.Lhs) != 1 || len(s.Rhs) != 1 || !w.ended[w.q.info.Defs[firstIdent(s.Lhs[0])]] {
			return false
		}
		e = s.Rhs[0]
	case *ast.IfStmt:
		c, ok := s.Cond.(*ast.BinaryExpr)
		if !ok || s.Init != nil || s.Else != nil || c.Op != token.NEQ || !w.ended[w.q.info.Uses[firstIdent(c.X)]] {
			return false
		}
		for _, b := range s.Body.List {
			if !w.endCall(b) {
				return false
			}
		}
		return true
	default:
		return false
	}
	if w.endCall(s) {
		return true
	}
	if o := w.hookCall(e); o != nil {
		w.dropped(s.Pos(), o)
		return true
	}
	return false
}

func (w *writer) endCall(s ast.Stmt) bool {
	var e ast.Expr
	switch s := s.(type) {
	case *ast.ExprStmt:
		e = s.X
	case *ast.DeferStmt:
		e = s.Call
	}
	c, ok := e.(*ast.CallExpr)
	return ok && w.ended[w.q.info.Uses[firstIdent(c.Fun)]]
}

func firstIdent(e ast.Expr) *ast.Ident {
	id, _ := ast.Unparen(e).(*ast.Ident)
	return id
}

// Writes

func (w *writer) assign(n *ast.AssignStmt) string {
	if w.hookStmt(n) {
		return ""
	}
	if n.Tok == token.DEFINE {
		return w.copy(n)
	}
	for i, l := range n.Lhs {
		if !w.reaches(l) {
			continue
		}
		// Switching the current map is the one write a reader may do.
		if s, ok := ast.Unparen(l).(*ast.SelectorExpr); ok && len(n.Lhs) == 1 && w.p.old.key(w.q.info.Uses[s.Sel]) == gamePath+".Game.mapState" {
			g, _ := w.pointer(s.X)
			return w.setMap() + "(" + g + ", " + w.expr(n.Rhs[i]) + ")"
		}
		return w.text(n.Pos(), n.End()) + w.list(n.Pos(), issue{Kind: write, Old: w.text(l.Pos(), l.End())})
	}
	return w.copy(n)
}

func (w *writer) setMap() string {
	a := w.p.setMap()
	a.use(w.user)
	return w.game(a.name)
}

// reaches: e is storage inside an unexported part of the core.
func (w *writer) reaches(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.IndexExpr:
		return w.reaches(e.X)
	case *ast.StarExpr:
		return w.reaches(e.X)
	case *ast.SelectorExpr:
		sel := w.q.info.Selections[e]
		if sel == nil {
			o := w.q.info.Uses[e.Sel]
			v, ok := o.(*types.Var)
			return ok && !v.IsField() && !w.moves(o)
		}
		return w.port(sel.Obj()) || w.reaches(e.X)
	case *ast.Ident:
		o := w.q.info.Uses[e]
		return o != nil && o.Pkg() != nil && o.Parent() == o.Pkg().Scope() && !w.moves(o)
	}
	return false
}

// port: o is an unexported member or name of a core package that stays there.
func (w *writer) port(o types.Object) bool {
	return isOwn(pathOf(o)) && !o.Exported() && !w.moves(o) && w.p.old.key(o) != ""
}

// moves: o's declaration moves (a member moves with its type).
func (w *writer) moves(o types.Object) bool {
	if o.Pkg() == nil {
		return false
	}
	if w.p.goesTo(o) != "" {
		return true
	}
	if !isOwn(pathOf(o)) {
		return false
	}
	mk := w.p.mapKey(o)
	return strings.HasPrefix(mk, w.p.c.Target+".") || w.p.handAway(o, mk) || w.p.movesWith(o) // written by hand, or by this run
}

func (p *port) movesWith(o types.Object) bool {
	o = origin(o)
	if p.decls[o] != nil {
		return true
	}
	k := p.old.key(o)
	if k == "" {
		return o.Pkg() != nil && o.Parent() != o.Pkg().Scope() // local, or a member of an unnamed type
	}
	path := pathOf(o)
	rest := strings.TrimPrefix(k, path+".")
	t, _, member := strings.Cut(rest, ".")
	if !member {
		return false
	}
	tn := p.old.byKey[path+"."+t]
	return tn != nil && p.decls[tn] != nil
}

// Expressions

func (w *writer) expr(e ast.Expr) string {
	if s, ptr := w.place(e); ptr {
		return "(*" + s + ")"
	} else if s != "" {
		return s
	}
	switch e := e.(type) {
	case *ast.Ident:
		return w.ident(e)
	case *ast.SelectorExpr:
		return w.selector(e)
	case *ast.CallExpr:
		return w.call(e)
	case *ast.CompositeLit:
		return w.literal(e, false)
	case *ast.IndexExpr: // a pointer to an array indexes like the array
		return w.operand(e.X) + w.join(e.X.End(), e.End(), []ast.Node{e.Index})
	case *ast.UnaryExpr:
		if e.Op == token.AND {
			if c, ok := ast.Unparen(e.X).(*ast.CompositeLit); ok {
				return w.literal(c, true)
			}
			if s, ptr := w.place(e.X); ptr {
				return s
			}
		}
	}
	return w.copy(e)
}

// operand is e's text as the operand of a selector or an index: a pointer to
// the value does as well there.
func (w *writer) operand(e ast.Expr) string {
	if s, _ := w.place(e); s != "" {
		return s
	}
	return w.expr(e)
}

// pointer is the text of a pointer to e's value (or of e, if it is one).
func (w *writer) pointer(e ast.Expr) (string, bool) {
	if isPointer(w.q.info.TypeOf(e)) {
		return w.expr(e), true
	}
	if s, ptr := w.place(e); ptr {
		return s, true
	}
	if w.q.info.Types[e].Addressable() {
		return "&" + w.expr(e), true
	}
	return w.expr(e), false
}

// place handles a field of the core that only an accessor can reach. ptr
// says the text is a pointer to the field; "" means e is no such field.
func (w *writer) place(e ast.Expr) (text string, ptr bool) {
	p, ok := w.places[e]
	if !ok {
		p.text, p.ptr = w.findPlace(e)
		w.places[e] = p
	}
	return p.text, p.ptr
}

func (w *writer) findPlace(e ast.Expr) (text string, ptr bool) {
	s, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	sel := w.q.info.Selections[s]
	if sel == nil {
		return "", false
	}
	f, ok := sel.Obj().(*types.Var)
	if !ok || !isOwn(pathOf(f)) || w.moves(f) || w.p.old.key(f) == "" {
		return "", false
	}
	if t := w.p.c.Objects[w.p.old.key(f)].Call; t != "" {
		return w.fill(t, s.X, sel, nil), false
	}
	n, bad := w.p.resolve(f)
	if n != nil && n.Exported() {
		if f.Exported() && n.Name() == f.Name() {
			return "", false // plainField writes it
		}
		note := ""
		if bad != nil {
			note = w.list(s.Sel.Pos(), *bad)
		}
		w.use(f, n)
		return w.operand(s.X) + "." + n.Name() + note, false
	}
	if bad != nil && bad.Kind != meaning {
		return w.inner(s) + w.list(s.Sel.Pos(), *bad), false
	}
	if n == nil {
		return "", false
	}
	if w.p.generic(n) {
		return w.inner(s) + w.list(s.Sel.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.old.key(f)), Detail: "generic"}), false
	}
	note := ""
	if bad != nil {
		note = w.list(s.Sel.Pos(), *bad)
	}
	recv, _, ok := w.walk(s.X, sel, len(sel.Index())-1)
	if !ok {
		return w.inner(s) + w.list(s.Sel.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.old.key(f)), Detail: "the value it is read from has no address"}), false
	}
	w.use(f, n)
	a := w.p.fieldAccessor(n.(*types.Var))
	a.use(w.user)
	return w.core(a) + "(" + recv + ")" + note, a.pointer
}

// inner is a selector left as it was, with its operand rewritten.
func (w *writer) inner(s *ast.SelectorExpr) string { return w.operand(s.X) + "." + s.Sel.Name }

// walk goes from x along the first n steps of the selection's path (all but
// the last are embedded fields) and returns a pointer to where they end.
func (w *writer) walk(x ast.Expr, sel *types.Selection, n int) (string, types.Type, bool) {
	at, ok := w.pointer(x)
	t := sel.Recv()
	for _, i := range sel.Index()[:n] {
		f := deref(t).Underlying().(*types.Struct).Field(i)
		switch {
		case w.port(f):
			nf, bad := w.p.resolve(f)
			if bad != nil && bad.Kind != meaning {
				return at + "." + f.Name() + w.list(x.End(), *bad), f.Type(), true
			}
			if !ok {
				return at, t, false
			}
			a := w.p.fieldAccessor(nf.(*types.Var))
			a.use(w.user)
			at = w.core(a) + "(" + at + ")"
			ok = a.pointer || isPointer(f.Type())
		case isPointer(f.Type()):
			at, ok = strings.TrimPrefix(at, "&")+"."+f.Name(), true
		default:
			at = "&" + strings.TrimPrefix(at, "&") + "." + f.Name()
		}
		t = f.Type()
	}
	return at, t, ok
}

func (w *writer) use(old, new types.Object) {
	old = origin(old)
	if old == new {
		return
	}
	x := w.p.used[old]
	if x == nil {
		x = &external{old: old, new: new, users: map[string]bool{}}
		w.p.used[old] = x
	}
	x.users[w.user] = true
}

// game is the text of a name in package game, marking its import.
func (w *writer) game(name string) string {
	w.pkgs[gamePath] = true
	return w.p.alias(gamePath) + "." + name
}

// core is the text of an accessor's name.
func (w *writer) core(a *accessor) string {
	w.pkgs[a.pkg] = true
	return w.p.alias(a.pkg) + "." + a.name
}

func (w *writer) ident(id *ast.Ident) string {
	o := w.q.info.Uses[id]
	if o == nil {
		return id.Name // a definition, or the blank name
	}
	if o.Pkg() == nil || o.Pkg() != w.q.types {
		return id.Name + w.keyIssue(id, o)
	}
	if v, ok := o.(*types.Var); ok && v.IsField() {
		return id.Name + w.keyIssue(id, o)
	}
	if o.Parent() != o.Pkg().Scope() {
		return id.Name
	}
	return w.top(id, o)
}

func (w *writer) mapState() string {
	a := w.p.nameAccessor(w.p.newGame.Scope().Lookup("mapState"))
	a.use(w.user)
	return a.name
}

// keyIssue checks a field named in a composite literal.
func (w *writer) keyIssue(id *ast.Ident, o types.Object) string {
	v, ok := o.(*types.Var)
	if !ok || !v.IsField() || !isOwn(pathOf(o)) || w.moves(o) {
		return ""
	}
	n, bad := w.p.resolve(o)
	if bad != nil {
		return w.list(id.Pos(), *bad)
	}
	w.use(o, n)
	return ""
}

func pathOf(o types.Object) string {
	if o.Pkg() == nil {
		return ""
	}
	return o.Pkg().Path()
}

// top is a package-level name, qualified for where the text goes.
func (w *writer) top(id *ast.Ident, o types.Object) string {
	o = origin(o)
	qualify := func(path, name string) string {
		if path == w.home {
			return name
		}
		w.pkgs[path] = true
		alias := w.p.alias(path)
		if w.p.shadowed(w.q, alias, id.Pos()) {
			return alias + "." + name + w.list(id.Pos(), issue{Kind: unsupport, Old: alias, Detail: "a local variable hides the package"})
		}
		return alias + "." + name
	}
	if d := w.p.decls[o]; d != nil {
		name := o.Name()
		if _, ok := o.(*types.Func); ok {
			name = d.name
		}
		return qualify(d.dest, name)
	}
	path := pathOf(o)
	if !isOwn(path) {
		return qualify(path, o.Name())
	}
	if to := w.p.goesTo(o); to != "" {
		return qualify(to, o.Name())
	}
	if w.p.old.key(o) == gamePath+".mapState" {
		return qualify(gamePath, w.mapState())
	}
	if mk := w.p.mapKey(o); strings.HasPrefix(mk, w.p.c.Target+".") {
		return qualify(w.p.c.Target, mk[len(w.p.c.Target)+1:])
	}
	if mk := w.p.mapKey(o); w.p.handAway(o, mk) {
		return qualify(splitKey(mk))
	}
	n, bad := w.p.resolve(o)
	if n == nil {
		if path == gamePath {
			w.pkgs[gamePath] = true
			return w.p.alias(gamePath) + "." + o.Name() + w.list(id.Pos(), *bad)
		}
		return qualify(w.p.mapPath(o), o.Name()) + w.list(id.Pos(), *bad)
	}
	note := ""
	if bad != nil {
		note = w.list(id.Pos(), *bad)
		if bad.Kind != meaning && bad.Kind != valueOther {
			return qualify(pathOf(n), n.Name()) + note
		}
	}
	w.use(o, n)
	if n.Exported() {
		return qualify(pathOf(n), n.Name()) + note
	}
	a := w.p.nameAccessor(n)
	if a == nil {
		return qualify(pathOf(n), n.Name()) + w.list(id.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.new.key(n)), Detail: "generic"})
	}
	a.use(w.user)
	s := qualify(a.pkg, a.name) + note
	if v, ok := n.(*types.Var); ok && !v.IsField() {
		if s += "()"; a.pointer {
			s = "(*" + s + ")"
		}
	}
	return s
}

func (w *writer) selector(e *ast.SelectorExpr) string {
	sel := w.q.info.Selections[e]
	if sel == nil {
		return w.top(e.Sel, w.q.info.Uses[e.Sel])
	}
	o := sel.Obj()
	f, isFunc := o.(*types.Func)
	if !isFunc {
		return w.plainField(e, sel)
	}
	if sel.Kind() == types.MethodExpr {
		if isOwn(pathOf(o)) && !w.moves(o) {
			if n, bad := w.p.resolve(o); bad != nil {
				return w.copy(e) + w.list(e.Pos(), *bad)
			} else if !n.Exported() {
				return w.copy(e) + w.list(e.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.old.key(o)), Detail: "expression of a method that is not exported"})
			}
		} else if d := w.p.decls[origin(o)]; d != nil && d.recv != "" {
			return d.name
		}
		return w.copy(e)
	}
	r := w.p.c.Objects[w.p.old.key(o)]
	var fn, recv, note string
	if r.Call == "" {
		var as bool
		if fn, recv, note, as = w.method(e, sel, f); !as {
			return fn + note
		}
	}
	// A method value of a function with a receiver argument, or of one that
	// the table writes another way, becomes a closure.
	sig := f.Type().(*types.Signature)
	var ps, args []string
	for i := range sig.Params().Len() {
		n := fmt.Sprintf("a%d", i)
		t := w.typeText(sig.Params().At(i).Type(), e.Pos())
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
			ts = append(ts, w.typeText(r.At(i).Type(), e.Pos()))
		}
		res, ret = " ("+strings.Join(ts, ", ")+")", "return "
	}
	body := fn + "(" + strings.Join(append([]string{recv}, args...), ", ") + ")"
	if r.Call != "" {
		body = w.fill(r.Call, e.X, sel, args)
	}
	return "func(" + strings.Join(ps, ", ") + ")" + res + " { " + ret + body + " }" + note
}

// plainField is a field reachable under its own name.
func (w *writer) plainField(e *ast.SelectorExpr, sel *types.Selection) string {
	o := origin(sel.Obj())
	s := w.inner(e)
	if !isOwn(pathOf(o)) || w.moves(o) || w.p.old.key(o) == "" {
		return s
	}
	n, bad := w.p.resolve(o)
	if n != nil {
		w.use(o, n)
	}
	if bad != nil {
		return s + w.list(e.Sel.Pos(), *bad)
	}
	return s
}

// method resolves the method a selector names. With as set, fn is a function
// and recv its first argument; otherwise fn is the whole selector.
func (w *writer) method(e *ast.SelectorExpr, sel *types.Selection, f *types.Func) (fn, recv, note string, as bool) {
	o := origin(f)
	if d := w.p.decls[o]; d != nil {
		if d.recv == "" {
			return w.inner(e), "", "", false
		}
		at, _, ok := w.walk(e.X, sel, len(sel.Index())-1)
		name := d.name
		if _, byPointer := o.(*types.Func).Type().(*types.Signature).Recv().Type().(*types.Pointer); !byPointer {
			if ok {
				at = strings.TrimPrefix("*"+at, "*&")
			}
		} else if !ok {
			note = w.list(e.Pos(), issue{Kind: unsupport, Old: shortKey(d.key), Detail: "receiver has no address"})
		}
		if d.dest != w.home {
			w.pkgs[d.dest] = true
			if name = w.p.alias(d.dest) + "." + name; !ast.IsExported(d.name) {
				note = w.list(e.Pos(), issue{Kind: unsupport, Old: shortKey(d.key), Detail: "another package calls it and it is not exported"})
			}
		}
		return name, at, note, true
	}
	if !isOwn(pathOf(o)) || w.moves(o) || w.p.old.key(o) == "" {
		return w.inner(e), "", "", false
	}
	n, bad := w.p.resolve(o)
	if bad != nil {
		note = w.list(e.Sel.Pos(), *bad)
		if bad.Kind != meaning {
			return w.inner(e), "", note, false
		}
	}
	w.use(o, n)
	if _, isMethod := n.Type().(*types.Signature); !isMethod || n.(*types.Func).Type().(*types.Signature).Recv() == nil {
		// The table turned a method into a function: the receiver is its first argument.
		at, _, _ := w.walk(e.X, sel, len(sel.Index())-1)
		return w.top(e.Sel, o), at, note, true
	}
	if n.Exported() {
		s := w.operand(e.X) + "." + n.Name()
		return s, "", note, false
	}
	if w.p.generic(n) {
		return w.inner(e), "", note + w.list(e.Sel.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.old.key(o)), Detail: "generic"}), false
	}
	if types.IsInterface(sel.Recv()) {
		a := w.p.methodAccessor(n.(*types.Func))
		a.use(w.user)
		return w.core(a), w.expr(e.X), note, true
	}
	at, t, ok := w.walk(e.X, sel, len(sel.Index())-1)
	_, byPointer := f.Type().(*types.Signature).Recv().Type().(*types.Pointer)
	if byPointer && !ok {
		note += w.list(e.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.old.key(o)), Detail: "receiver has no address"})
	}
	if !byPointer && ok && !types.IsInterface(t) {
		at = "*" + at
		at = strings.TrimPrefix(at, "*&")
	}
	a := w.p.methodAccessor(n.(*types.Func))
	a.use(w.user)
	return w.core(a), at, note, true
}

func (w *writer) call(c *ast.CallExpr) string {
	if id := calleeIdent(c); id != nil {
		if o := w.q.info.Uses[id]; o != nil {
			if r := w.p.c.Objects[w.p.old.key(o)]; r.Call != "" {
				return w.template(c, o, r)
			}
		}
	}
	e, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok {
		if id := calleeIdent(c); id != nil {
			if f, ok := w.q.info.Uses[id].(*types.Func); ok && w.p.c.Split[w.p.old.key(f)] != "" {
				kids := make([]ast.Node, len(c.Args))
				for i, a := range c.Args {
					kids[i] = a
				}
				return w.top(id, w.p.variantOf(w.q, c, f, w.live)) + w.text(c.Lparen, c.Lparen+1) + w.join(c.Lparen+1, c.End(), kids)
			}
		}
		return w.copy(c)
	}
	sel := w.q.info.Selections[e]
	if sel == nil || sel.Kind() != types.MethodVal {
		return w.copy(c)
	}
	f := sel.Obj().(*types.Func)
	fn, recv, note, as := w.method(e, sel, w.p.variantOf(w.q, c, f, w.live).(*types.Func))
	kids := make([]ast.Node, len(c.Args))
	for i, a := range c.Args {
		kids[i] = a
	}
	args := w.join(c.Lparen+1, c.Rparen, kids)
	if !as {
		return fn + note + "(" + args + ")"
	}
	if strings.TrimSpace(args) != "" {
		recv += ", "
	}
	return fn + note + "(" + recv + args + ")"
}

var inTemplate = regexp.MustCompile(`\$r|\$g|\$[0-9]|\{@?[^{}\s]+\}`)

// template writes a call the way the table says.
func (w *writer) template(c *ast.CallExpr, o types.Object, r objectRule) string {
	var recv ast.Expr
	if e, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok {
		recv = e.X
	}
	var sel *types.Selection
	if recv != nil {
		sel = w.q.info.Selections[ast.Unparen(c.Fun).(*ast.SelectorExpr)]
	}
	args := make([]string, len(c.Args))
	for i, a := range c.Args {
		args[i] = w.expr(a)
	}
	s := w.fill(r.Call, recv, sel, args)
	if r.Note != "" {
		s += w.list(c.Pos(), issue{Kind: meaning, Old: shortKey(w.p.old.key(o)), Detail: r.Note})
	}
	return s
}

// gameOf is the Game that the selection from recv passes on its way.
func (w *writer) gameOf(recv ast.Expr, sel *types.Selection) string {
	t := sel.Recv()
	for n := range sel.Index() {
		if o := namedOf(t); o != nil && w.p.old.key(o) == gamePath+".Game" {
			at, _, _ := w.walk(recv, sel, n)
			return at
		}
		if n == len(sel.Index())-1 {
			break
		}
		t = deref(t).Underlying().(*types.Struct).Field(sel.Index()[n]).Type()
	}
	return w.operand(recv) + w.list(recv.Pos(), issue{Kind: unsupport, Old: w.text(recv.Pos(), recv.End()), Detail: "no Game at hand"})
}

// fill puts a receiver and arguments into a template.
func (w *writer) fill(text string, recv ast.Expr, sel *types.Selection, args []string) string {
	return inTemplate.ReplaceAllStringFunc(text, func(m string) string {
		switch {
		case m == "$r":
			if recv != nil {
				return w.operand(recv)
			}
		case m == "$g":
			if sel != nil {
				return w.gameOf(recv, sel)
			}
		case m[0] == '$':
			if i, _ := strconv.Atoi(m[1:]); i > 0 && i <= len(args) {
				return args[i-1]
			}
		case strings.HasPrefix(m, "{@"):
			if a := w.p.accessorOf(fullKey(m[2 : len(m)-1])); a != nil {
				a.use(w.user)
				return w.core(a)
			}
		case m[0] == '{':
			w.pkgs[m[1:len(m)-1]] = true
			return w.p.alias(m[1 : len(m)-1])
		}
		return m
	})
}

// literal is a composite literal. One of an unexported core type goes through
// a constructor, because its fields cannot be named from outside.
func (w *writer) literal(c *ast.CompositeLit, address bool) string {
	amp := ""
	if address {
		amp = "&"
	}
	tn := namedOf(w.q.info.TypeOf(c))
	st, isStruct := w.q.info.TypeOf(c).Underlying().(*types.Struct)
	if tn == nil || !isStruct || !w.port(tn) && !w.namesHidden(c, st) || w.moves(tn) {
		return amp + w.copy(c)
	}
	n, bad := w.p.resolve(tn)
	if bad != nil {
		return amp + w.copy(c) + w.list(c.Pos(), *bad)
	}
	if nt, ok := n.Type().(*types.Named); ok && nt.TypeParams().Len() > 0 {
		return amp + w.copy(c) + w.list(c.Pos(), issue{Kind: unsupport, Old: shortKey(w.p.old.key(tn)), Detail: "generic"})
	}
	var fields, values []string
	for i, el := range c.Elts {
		name := st.Field(i).Name()
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			name = kv.Key.(*ast.Ident).Name
		}
		if old := w.p.old.byKey[w.p.old.key(tn)+"."+name]; old != nil {
			if _, bad := w.p.resolve(old); bad != nil {
				return amp + w.copy(c) + w.list(el.Pos(), *bad)
			}
		}
	}
	for i, el := range c.Elts {
		name, v := "", el
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			name, v = kv.Key.(*ast.Ident).Name, kv.Value
		} else {
			name = st.Field(i).Name()
		}
		fields, values = append(fields, name), append(values, w.expr(v))
	}
	w.use(tn, n)
	a := w.p.constructor(n.(*types.TypeName), fields)
	a.use(w.user)
	s := w.core(a) + "(" + strings.Join(values, ", ") + ")"
	if address {
		return s
	}
	return "(*" + s + ")"
}

func (w *writer) namesHidden(c *ast.CompositeLit, st *types.Struct) bool {
	for i, el := range c.Elts {
		f := (*types.Var)(nil)
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			f, _ = w.q.info.Uses[kv.Key.(*ast.Ident)].(*types.Var)
		} else {
			f = st.Field(i)
		}
		if f != nil && w.port(f) {
			return true
		}
	}
	return false
}

// typeText spells an old type in the new text.
func (w *writer) typeText(t types.Type, at token.Pos) string {
	return typeString(t, func(n *types.TypeName) string {
		if n.Pkg() == nil {
			return n.Name()
		}
		return w.top(&ast.Ident{NamePos: at, Name: n.Name()}, n)
	})
}

// Declarations

// declText is a moved declaration as it stands in the target package.
func (w *writer) declText(d *decl) string {
	switch n := d.site.node.(type) {
	case *ast.FuncDecl:
		doc := ""
		if n.Doc != nil {
			doc = w.text(n.Doc.Pos(), n.Doc.End()) + "\n"
		}
		return doc + w.funcText(n, d)
	case *ast.TypeSpec:
		return w.genText(d.site.gen, n, n.Doc)
	case *ast.ValueSpec:
		if d.wholeGroup() {
			return w.node(d.site.gen)
		}
		return w.genText(d.site.gen, n, n.Doc)
	}
	return ""
}

func (w *writer) genText(g *ast.GenDecl, s ast.Spec, doc *ast.CommentGroup) string {
	out := ""
	if !g.Lparen.IsValid() {
		doc = g.Doc
	}
	if doc != nil {
		out = w.text(doc.Pos(), doc.End()) + "\n"
	}
	var kids []ast.Node
	switch s := s.(type) {
	case *ast.TypeSpec:
		if s.TypeParams != nil {
			kids = append(kids, s.TypeParams)
		}
		kids = append(kids, s.Type)
		return out + g.Tok.String() + " " + w.join(s.Name.Pos(), s.End(), kids)
	case *ast.ValueSpec:
		if s.Type != nil {
			kids = append(kids, s.Type)
		}
		for _, v := range s.Values {
			kids = append(kids, v)
		}
		end := s.End()
		return out + g.Tok.String() + " " + w.join(s.Names[0].Pos(), end, kids)
	}
	return out
}

func (w *writer) funcText(n *ast.FuncDecl, d *decl) string {
	params := w.fields(n.Type.Params)
	name := n.Name.Name
	recv := ""
	if n.Recv != nil {
		recv = "(" + w.fields(n.Recv) + ") "
		if d != nil && d.recv != "" {
			if len(n.Recv.List[0].Names) == 0 {
				recv = "_ " + w.fields(n.Recv)
			} else {
				recv = w.fields(n.Recv)
			}
			if params != "" {
				recv += ", "
			}
			params, recv = recv+params, ""
		}
	}
	if d != nil && d.site.gen == nil {
		name = d.name
	}
	out := "func " + recv + name
	if n.Type.TypeParams != nil {
		out += "[" + w.fields(n.Type.TypeParams) + "]"
	}
	out += "(" + params + ")"
	if r := n.Type.Results; r != nil {
		if s := w.fields(r); r.Opening.IsValid() {
			out += " (" + s + ")"
		} else {
			out += " " + s
		}
	}
	if n.Body != nil {
		out += " " + w.node(n.Body)
	}
	return out
}

func (w *writer) fields(l *ast.FieldList) string {
	if l == nil || len(l.List) == 0 {
		return ""
	}
	kids := make([]ast.Node, len(l.List))
	for i, f := range l.List {
		kids[i] = f
	}
	return w.join(l.List[0].Pos(), l.List[len(l.List)-1].End(), kids)
}
