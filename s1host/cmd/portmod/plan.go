// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// decl is one old declaration that moves.
type decl struct {
	key   string
	obj   types.Object
	site  *declSite
	dest  string // import path it goes to
	recv  string // the type of a method that becomes a function
	name  string // its name in the new package
	group string // the slice it belongs to, "shared" for several
	// text is the rewritten source; pkgs are the import paths it names.
	text          string
	pkgs          map[string]bool
	lines         int // in the old file
	written, open int // in the new one: all, and with an open point
	issues        []issue
	waits         bool // it uses one with an open point, directly or not
}

// issue is one thing the tool did not decide.
type issue struct {
	Kind, Old, Detail, Pos string
}

// Issue kinds.
const (
	missing    = "name missing"
	kindOther  = "kind differs"
	typeOther  = "type differs"
	valueOther = "value differs"
	meaning    = "meaning differs"
	unjudged   = "body differs"
	write      = "writes core state"
	unsupport  = "not expressible"
	compiler   = "compiler"
)

// port is the whole run: both trees, the table, what moves and which
// accessors the moved code needs.
type port struct {
	c         *table
	old, new  *index
	oldGame   *pkg
	newGame   *types.Package
	decls     map[types.Object]*decl     // moved one by one
	groups    map[string]map[*decl]bool  // slice -> its closure
	moved     map[string]string          // old import path -> new, for packages that move whole
	hand      map[string]map[string]bool // names a target package already declares by hand
	acc       map[string]*accessor       // generated accessors by name
	taken     map[string]bool            // "<path>.<name>" the core declares outside the generated files
	used      map[types.Object]*external // same-name objects of the new tree that moved code uses
	hooks     []issue
	whole     []*decl // declarations of the packages that move whole
	resolved  map[types.Object]resolution
	live      map[types.Object]*live
	aliases   map[string]string
	assigned  map[types.Object]bool   // package variables of the old game that something sets
	names     map[types.Object]string // accessor name of every unexported new name
	same      map[[2]types.Object]bool
	needed    map[string]string // accessors that hand-written files call -> the file
	mentioned map[string]bool   // identifiers of the hand-written files
	drop      map[string]bool   // old names that -clean leaves out
}

// external is one same-name object on the boundary.
type external struct {
	old, new types.Object
	users    map[string]bool
}

type resolution struct {
	obj types.Object
	bad *issue
}

func newPort(c *table, old, new *index) *port {
	p := &port{c: c, old: old, new: new, oldGame: old.t.pkgs[gamePath], newGame: new.t.pkgs[gamePath].types,
		decls: map[types.Object]*decl{}, groups: map[string]map[*decl]bool{}, moved: map[string]string{},
		hand: map[string]map[string]bool{}, acc: map[string]*accessor{}, taken: map[string]bool{},
		used: map[types.Object]*external{}, resolved: map[types.Object]resolution{}, live: map[types.Object]*live{}}
	p.same, p.needed, p.mentioned = map[[2]types.Object]bool{}, map[string]string{}, map[string]bool{}
	for path, q := range new.t.pkgs {
		if q.own {
			for _, n := range q.types.Scope().Names() {
				p.taken[path+"."+n] = true
			}
		}
	}
	p.portNames()
	return p
}

// brings: o, whose file is the core's, is named by the table as ours. A
// member goes with its type.
func (p *port) brings(o types.Object) bool {
	k := p.old.key(o)
	if p.old.decl[o] == nil || p.inFiles(o) || p.stays(o) || p.new.byKey[p.mapKey(o)] != nil || p.c.Objects[k].Call != "" {
		return false
	}
	if r := receiver(o); r != nil {
		if n := namedOf(r); n != nil && p.brings(n) {
			return true
		}
	}
	return anyMatch(p.c.bring, strings.TrimPrefix(shortKey(k), "application/game/"))
}

// stays: the table keeps o where it is.
func (p *port) stays(o types.Object) bool {
	k := p.old.key(o)
	return p.c.Leave[k] != "" || anyMatch(p.c.stay, strings.TrimPrefix(shortKey(k), "application/game/"))
}

// rules: the table writes every use of o another way.
func (p *port) rules(o types.Object) bool {
	r := p.c.Objects[p.old.key(o)]
	return r.Call != "" || r.To != ""
}

// single: o moves on its own and not with a whole package.
func (p *port) single(o types.Object) bool { return pathOf(o) == gamePath || p.brings(o) }

// goesTo is the package o moves to with its own package, "" if it does not.
func (p *port) goesTo(o types.Object) string {
	if o.Pkg() == nil || !p.inFiles(o) {
		return ""
	}
	return p.moved[o.Pkg().Path()]
}

// inFiles: o is in the part of its package that the table moves.
func (p *port) inFiles(o types.Object) bool {
	r := p.c.Packages[o.Pkg().Path()]
	return r.Move && (r.files == nil || anyMatch(r.files, filepath.Base(p.old.t.fset.Position(o.Pos()).Filename)))
}

// mapPath is where the names of o's package are found now.
func (p *port) mapPath(o types.Object) string {
	old := o.Pkg().Path()
	if to := p.goesTo(o); to != "" {
		return to
	}
	if r, ok := p.c.Packages[old]; ok && !r.Move {
		return r.To
	}
	return old
}

// mapKey applies the rename table to an old name.
func (p *port) mapKey(o types.Object) string {
	k := p.old.key(o)
	if k == "" {
		return ""
	}
	best := ""
	for from := range p.c.Objects {
		if p.c.Objects[from].To != "" && len(from) > len(best) && (k == from || strings.HasPrefix(k, from+".")) {
			best = from
		}
	}
	if best != "" {
		return p.c.Objects[best].To + k[len(best):]
	}
	if q := o.Pkg(); q != nil {
		path, name := splitKey(k)
		if path == q.Path() {
			return p.mapPath(o) + "." + name
		}
		// A field that a type of another package took over with its definition.
		if to := p.moved[path]; to != "" {
			path = to
		} else if r, ok := p.c.Packages[path]; ok && !r.Move {
			path = r.To
		}
		return path + "." + name
	}
	return k
}

func (p *port) oldName(t *types.TypeName) string {
	if t.Pkg() == nil {
		return t.Name()
	}
	if k := p.mapKey(t); k != "" {
		if n, ok := p.new.byKey[k].(*types.TypeName); ok && n.IsAlias() {
			if a := namedOf(n.Type()); a != nil && !isPointer(n.Type()) {
				return newName(a)
			}
		}
		return k
	}
	return t.Pkg().Path() + "." + t.Name()
}

func newName(t *types.TypeName) string {
	if t.Pkg() == nil {
		return t.Name()
	}
	return t.Pkg().Path() + "." + t.Name()
}

// resolve finds the new object for an old one that does not move.
func (p *port) resolve(o types.Object) (types.Object, *issue) {
	o = origin(o)
	if r, ok := p.resolved[o]; ok {
		return r.obj, r.bad
	}
	k := p.old.key(o)
	mk := p.mapKey(o)
	n := p.new.byKey[mk]
	var bad *issue
	switch {
	case k == "":
		return o, nil // a member of an unnamed type
	case n == nil:
		if p.c.Below != "" && strings.HasPrefix(mk, p.c.Below+".") || strings.HasPrefix(mk, p.c.Target+".") || p.handAway(o, mk) {
			return o, nil // written by hand in the package code goes to
		}
		bad = &issue{Kind: missing, Old: shortKey(k), Detail: p.hint(o, mk)}
	default:
		ok, ot, ov := shape(o, p.oldName)
		if r := receiver(o); r != nil && receiver(n) == nil {
			ot = strings.Replace(strings.Replace(ot, "func(", "func("+typeString(r, p.oldName)+", ", 1), ", )", ")", 1)
		}
		for from, to := range p.c.Types {
			ot = strings.ReplaceAll(ot, from, to)
		}
		nk, nt, nv := shape(n, newName)
		switch {
		case ok != nk:
			bad = &issue{Kind: kindOther, Old: shortKey(k), Detail: ok + ", now " + nk}
		case ot != nt:
			bad = &issue{Kind: typeOther, Old: shortKey(k), Detail: short(ot) + ", now " + short(nt)}
		case ov != nv && !anyMatch(p.c.renumbered, shortKey(k)):
			bad = &issue{Kind: valueOther, Old: shortKey(k), Detail: ov + ", now " + nv}
		}
	}
	if note := p.c.Objects[k].Note; note != "" && n != nil {
		bad = &issue{Kind: meaning, Old: shortKey(k), Detail: note}
	}
	if f, ok := o.(*types.Func); ok && bad == nil && n != nil && p.c.Judged != nil && p.c.Judged[k] == "" &&
		!types.IsInterface(orEmpty(receiver(f))) && !p.sameBody(o, n) {
		bad = &issue{Kind: unjudged, Old: shortKey(k), Detail: "read both and judge"}
	}
	p.resolved[o] = resolution{n, bad}
	return n, bad
}

// handAway: the table sends o to a name written by hand outside of the target
// package.
func (p *port) handAway(o types.Object, mk string) bool {
	path, name := splitKey(mk)
	return p.hand[path][name] && path != p.mapPath(o)
}

// splitKey divides "<package path>.<name>[.<member>]".
func splitKey(k string) (path, name string) {
	at := strings.LastIndex(k, "/") + 1
	i := strings.Index(k[at:], ".")
	if i < 0 {
		return k, ""
	}
	return k[:at+i], k[at+i+1:]
}

func receiver(o types.Object) types.Type {
	if f, ok := o.(*types.Func); ok {
		if r := f.Type().(*types.Signature).Recv(); r != nil {
			return r.Type()
		}
	}
	return nil
}

func short(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, gamePath+"/", ""), "rimworld-go/internal/", "")
}

// hint says where a missing name was declared and which new names look alike.
// It only informs: the tool never picks one.
func (p *port) hint(o types.Object, mapped string) string {
	out := "was in " + p.where(o)
	if why := p.c.Leave[p.old.key(o)]; why != "" {
		out += "; left out: " + why
	}
	var like []string
	scope := p.newGame.Scope()
	for _, n := range scope.Names() {
		if strings.EqualFold(n, o.Name()) {
			like = append(like, gamePath+"."+n)
		}
	}
	for _, t := range []string{"Game", "mapState"} {
		if k := gamePath + "." + t + "." + o.Name(); p.new.byKey[k] != nil && k != mapped {
			like = append(like, k)
		}
		lower := strings.ToLower(o.Name()[:1]) + o.Name()[1:]
		if k := gamePath + "." + t + "." + lower; lower != o.Name() && p.new.byKey[k] != nil {
			like = append(like, k)
		}
	}
	for _, k := range like {
		out += "; see " + shortKey(k) + p.sameType(o, p.new.byKey[k])
	}
	return out
}

func (p *port) sameType(o, n types.Object) string {
	ok, ot, _ := shape(o, p.oldName)
	nk, nt, _ := shape(n, newName)
	if ok == nk && ot == nt {
		return " (same type)"
	}
	return " (other type)"
}

func (p *port) where(o types.Object) string {
	pos := p.old.t.fset.Position(o.Pos())
	return fmt.Sprintf("%s:%d", filepath.Base(pos.Filename), pos.Line)
}

func (p *port) isHook(o types.Object) bool {
	f, ok := o.(*types.Func)
	return ok && f.Pkg() != nil && f.Pkg().Path() == gamePath && anyMatch(p.c.hks, f.Name()) && p.new.byKey[p.mapKey(f)] == nil
}

// plan finds everything each slice moves: its roots and, from the host files,
// what they use and the new tree does not have.
func (p *port) plan() error {
	if err := p.close(); err != nil {
		return err
	}
	p.nameDecls()
	return nil
}

// close fills the slices and tells each declaration its file.
func (p *port) close() error {
	sets := map[string]map[*decl]bool{}
	for _, g := range p.c.Groups {
		var err error
		if sets[g.Name], err = p.closure(g); err != nil {
			return err
		}
	}
	p.groups = sets
	owners := map[*decl][]string{}
	for _, g := range p.c.Groups {
		for d := range p.groups[g.Name] {
			owners[d] = append(owners[d], g.Name)
		}
	}
	for d, in := range owners {
		if d.group = in[0]; len(in) > 1 {
			d.group = "shared"
		}
	}
	return nil
}

// closure is what slice g moves. What a declaration written by hand no longer
// uses stays behind.
func (p *port) closure(g group) (map[*decl]bool, error) {
	set := map[*decl]bool{}
	var queue []types.Object
	for _, r := range g.Roots {
		objs, err := p.root(r)
		if err != nil {
			return nil, fmt.Errorf("slice %s: %w", g.Name, err)
		}
		for _, o := range objs {
			if !p.rules(o) {
				queue = append(queue, o)
			}
		}
	}
	for o, d := range p.decls {
		if p.groups[g.Name][d] && p.mentioned[d.name] {
			queue = append(queue, o)
		}
	}
	seenPkg := map[string]bool{}
	for len(queue) > 0 {
		o := queue[0]
		queue = queue[1:]
		if !p.single(o) {
			path := o.Pkg().Path()
			if !seenPkg[path] {
				seenPkg[path] = true
				if p.c.Packages[path].To == "" {
					return nil, fmt.Errorf("%s moves, but the table has no place for its package", p.old.key(o))
				}
				p.moved[path] = p.c.Packages[path].To
				for i, f := range p.old.t.pkgs[path].files {
					if r := p.c.Packages[path].files; r != nil && !anyMatch(r, p.old.t.pkgs[path].names[i]) {
						continue
					}
					for _, n := range f.Decls {
						if g, ok := n.(*ast.GenDecl); ok {
							for _, s := range g.Specs {
								if !p.specLeftOut(path, s) {
									queue = append(queue, p.follow(p.old.t.pkgs[path], s, nil)...)
								}
							}
						} else if !p.leftOut(p.old.t.pkgs[path], n) {
							queue = append(queue, p.follow(p.old.t.pkgs[path], n, nil)...)
						}
					}
				}
			}
			continue
		}
		d := p.add(o)
		if set[d] {
			continue
		}
		set[d] = true
		if !p.byHand(d) {
			queue = append(queue, p.follow(d.site.p, d.site.node, p.live[o])...)
		}
		if d.wholeGroup() {
			queue = append(queue, p.follow(d.site.p, d.site.gen, nil)...)
		}
		if tn, ok := o.(*types.TypeName); ok && !tn.IsAlias() {
			if n, ok := tn.Type().(*types.Named); ok {
				for i := range n.NumMethods() {
					if m := n.Method(i); !p.stays(m) && !p.rules(m) {
						queue = append(queue, m)
					}
				}
			}
		}
	}
	return set, nil
}

func (p *port) root(r string) ([]types.Object, error) {
	if path, ok := strings.CutPrefix(r, "package:"); ok {
		q := p.old.t.pkgs[path]
		if q == nil || !p.c.Packages[path].Move {
			return nil, fmt.Errorf("root %s: no package rule with move", r)
		}
		return []types.Object{q.types.Scope().Lookup(q.types.Scope().Names()[0])}, nil
	}
	if file, ok := strings.CutPrefix(r, "file:"); ok {
		var out []types.Object
		for i, n := range p.oldGame.names {
			if n != file {
				continue
			}
			for o, s := range p.old.decl {
				if s.p == p.oldGame && s.file == i && o != nil && o.Name() != "_" && p.moveable(o) {
					out = append(out, o)
				}
			}
		}
		if out == nil {
			return nil, fmt.Errorf("root %s: no such file", r)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Pos() < out[j].Pos() })
		return out, nil
	}
	r, value, split := strings.Cut(r, "@")
	o := p.old.byKey[fullKey(r)]
	if o == nil || p.old.decl[o] == nil {
		return nil, fmt.Errorf("root %s: no such declaration", r)
	}
	if split {
		scope, _ := p.splitConsts()
		if p.splitParam(o) == nil {
			return nil, fmt.Errorf("root %s: the table does not split it", r)
		}
		c, ok := scope.Lookup(value).(*types.Const)
		if !ok {
			return nil, fmt.Errorf("root %s: no constant %s", r, value)
		}
		o = p.variant(o, c.Val())
	}
	return []types.Object{o}, nil
}

// moveable: a file root takes neither the hooks nor what the table leaves out,
// and a method only if its type is Game or mapState (others bring theirs).
func (p *port) moveable(o types.Object) bool {
	if p.isHook(o) || p.stays(o) {
		return false
	}
	owner := p.old.key(o)
	if r := receiver(o); r != nil {
		n := namedOf(r)
		if n == nil || n.Name() != "Game" && n.Name() != "mapState" {
			return false
		}
	}
	return p.c.Leave[owner] == ""
}

// add makes o's declaration one that moves. All names of one var or const
// line, and all of a const block that counts with iota, are one declaration.
func (p *port) add(o types.Object) *decl {
	if d := p.decls[o]; d != nil {
		return d
	}
	s := p.old.decl[o]
	d := &decl{key: p.old.key(o), obj: o, site: s, name: o.Name(), dest: p.c.Target}
	if pathOf(o) != gamePath {
		d.dest = p.c.Below
	}
	if r := receiver(o); r != nil {
		if n := namedOf(r); n != nil && !p.typeMoves(n) {
			d.recv = n.Name()
		}
	}
	p.decls[o] = d
	if v, ok := s.node.(*ast.ValueSpec); ok {
		specs := []ast.Spec{v}
		if d.wholeGroup() {
			specs = s.gen.Specs
		}
		for _, sp := range specs {
			for _, n := range sp.(*ast.ValueSpec).Names {
				if q := s.p.info.Defs[n]; q != nil {
					p.decls[q] = d
				}
			}
		}
	}
	return d
}

// typeMoves: the type n leaves the core, and its methods stay methods.
func (p *port) typeMoves(n *types.TypeName) bool {
	if pathOf(n) == gamePath {
		return p.decls[n] != nil || p.follows(n)
	}
	return p.brings(n)
}

// wholeGroup: a const block whose values depend on their place in it.
func (d *decl) wholeGroup() bool {
	if d.site.gen == nil || d.site.gen.Tok != token.CONST {
		return false
	}
	for _, s := range d.site.gen.Specs {
		v := s.(*ast.ValueSpec)
		if len(v.Values) == 0 {
			return true
		}
		iota := false
		ast.Inspect(v, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "iota" {
				iota = true
			}
			return true
		})
		if iota {
			return true
		}
	}
	return false
}

// follow lists the old host-layer objects n uses that must move with it.
func (p *port) follow(q *pkg, n ast.Node, l *live) []types.Object {
	var out []types.Object
	reached := map[*ast.Ident]types.Object{}
	l.inspect(n, func(n ast.Node) bool {
		if s, ok := n.(ast.Stmt); ok && p.unknownFamily(q, s) {
			return false
		}
		if c, ok := n.(*ast.CallExpr); ok {
			if id := calleeIdent(c); id != nil {
				if f, ok := q.info.Uses[id].(*types.Func); ok {
					reached[id] = p.variantOf(q, c, f, l)
				}
			}
		}
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		o := reached[id]
		if o == nil {
			o = q.info.Uses[id]
		}
		if o == nil || o.Pkg() == nil || !isOwn(o.Pkg().Path()) {
			return true
		}
		o = origin(o)
		if o.Pkg().Path() != gamePath {
			if p.inFiles(o) || p.brings(o) {
				out = append(out, o)
			}
			return true
		}
		if p.old.decl[o] != nil && p.follows(o) {
			out = append(out, o)
		}
		return true
	})
	return out
}

func calleeIdent(c *ast.CallExpr) *ast.Ident {
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		return f
	case *ast.SelectorExpr:
		return f.Sel
	}
	return nil
}

func (p *port) follows(o types.Object) bool {
	k := p.old.key(o)
	if p.stays(o) || p.c.Objects[k].To != "" || p.c.Objects[k].Call != "" || p.isHook(o) || p.new.byKey[p.mapKey(o)] != nil {
		return false
	}
	if p.brings(o) {
		return true
	}
	if f, ok := o.(*types.Func); ok {
		if r := f.Type().(*types.Signature).Recv(); r != nil {
			// The methods of an old core type stay with it.
			if n := namedOf(r.Type()); n != nil && n.Name() != "Game" && n.Name() != "mapState" && !p.isHostFile(n) {
				return false
			}
		}
	}
	return p.isHostFile(o)
}

func (p *port) isHostFile(o types.Object) bool {
	return anyMatch(p.c.host, filepath.Base(p.old.t.fset.Position(o.Pos()).Filename))
}

// nameDecls gives the moved functions their names: a method of Game or of
// mapState loses its receiver type, so two of them, or a local variable,
// can stand in its way.
func (p *port) nameDecls() {
	all := p.sorted()
	byName := map[string][]*decl{}
	for _, d := range all {
		if _, ok := d.obj.(*types.Func); ok && d.recv == "" && receiver(d.obj) != nil {
			continue
		}
		if d.recv != "" && d.recv != "Game" && d.recv != "mapState" {
			d.name = strings.ToLower(d.recv[:1]) + d.recv[1:] + title(d.name)
		}
		if _, ok := d.obj.(*types.Func); ok && d.dest == p.c.Below {
			d.name = title(d.name)
		}
		byName[d.dest+"."+d.name] = append(byName[d.dest+"."+d.name], d)
	}
	for _, n := range sortedKeys(byName) {
		if len(byName[n]) > 1 {
			for _, d := range byName[n] {
				switch {
				case d.dest == p.c.Below:
					if _, ok := d.obj.(*types.Func); ok {
						d.name = title(path.Base(pathOf(d.obj))) + d.name
						if !d.obj.Exported() {
							d.name += "Own"
						}
					}
				case d.recv == "Game":
					d.name = "game" + title(d.name)
				case d.recv == "mapState":
					d.name = "map" + title(d.name)
				}
			}
		}
	}
	hidden := map[*decl]bool{}
	for _, d := range all {
		ast.Inspect(d.site.node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if o := d.site.p.info.Uses[id]; o != nil {
					if t := p.decls[origin(o)]; t != nil && t.recv != "" && p.shadowed(d.site.p, t.name, id.Pos()) {
						hidden[t] = true
					}
				}
			}
			return true
		})
	}
	for d := range hidden {
		d.name += "Of"
	}
}

// shadowed: a local declaration of name is in scope at pos.
func (p *port) shadowed(q *pkg, name string, pos token.Pos) bool {
	in := q.types.Scope().Innermost(pos)
	if in == nil {
		return false
	}
	_, o := in.LookupParent(name, pos)
	return o != nil && o.Parent() != types.Universe && o.Parent() != q.types.Scope() && o.Pkg() == q.types && !isFileName(o)
}

func isFileName(o types.Object) bool { _, ok := o.(*types.PkgName); return ok }

// sorted is every moved declaration once, in source order.
func (p *port) sorted() []*decl {
	seen := map[*decl]bool{}
	var out []*decl
	for _, d := range p.decls {
		if !seen[d] && p.planned(d) {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.site.p != b.site.p {
			return a.site.p.path < b.site.p.path
		}
		if a.site.file != b.site.file {
			return a.site.p.names[a.site.file] < b.site.p.names[b.site.file]
		}
		if a.site.node != b.site.node {
			return a.site.node.Pos() < b.site.node.Pos()
		}
		return a.key < b.key // variants of one function
	})
	return out
}

// alias is the one name a package has in every written file. Two packages of
// one name both get their directory in front, whether a file uses one or both.
func (p *port) alias(importPath string) string {
	if p.aliases == nil {
		p.aliases = map[string]string{}
		byName := map[string][]string{}
		paths := map[string]bool{}
		for k := range p.new.t.meta {
			paths[k] = isOwn(k)
		}
		for _, k := range p.moved {
			paths[k] = true
		}
		for k, own := range paths {
			n := path.Base(k)
			if q := p.new.t.pkgs[k]; q != nil && q.types != nil {
				n = q.types.Name()
			}
			if p.aliases[k] = n; own {
				byName[n] = append(byName[n], k)
			}
		}
		for n, ks := range byName {
			if len(ks) > 1 {
				for _, k := range ks {
					p.aliases[k] = path.Base(path.Dir(k)) + n
				}
			}
		}
		p.aliases[gamePath] = "game"
	}
	if a := p.aliases[importPath]; a != "" {
		return a
	}
	return path.Base(importPath)
}

// planned: some slice moves d.
func (p *port) planned(d *decl) bool {
	for _, in := range p.groups {
		if in[d] {
			return true
		}
	}
	return false
}
