// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"fmt"
	"sort"
	"strings"
)

// count sets, per declaration, how many written lines it has and how many of
// them carry a marker or a compiler error.
func (p *port) count(files map[string]*written) {
	for _, f := range sortedKeys(files) {
		bad := map[int]bool{}
		lines := strings.Split(files[f].text, "\n")
		for _, d := range files[f].owners {
			if d == nil {
				continue
			}
			for _, i := range d.issues {
				var at int
				if i.Kind == compiler {
					if name, l, ok := strings.Cut(i.Pos, ".go:"); ok && name+".go" == f {
						_, _ = fmt.Sscan(l, &at)
						bad[at] = true
					}
				}
			}
		}
		for l, d := range files[f].owners {
			if d == nil || l == 0 || l > len(lines) || strings.TrimSpace(lines[l-1]) == "" {
				continue
			}
			d.written++
			if bad[l] || strings.Contains(lines[l-1], "/* portmod: ") {
				d.open++
			}
		}
	}
}

type tally struct{ decls, clean, lines, open int }

func (t *tally) add(d *decl) {
	t.decls++
	t.lines += d.written
	t.open += d.open
	if len(d.issues) == 0 {
		t.clean++
	}
}

func (t tally) String() string {
	share := 100.0
	if t.lines > 0 {
		share = 100 * float64(t.lines-t.open) / float64(t.lines)
	}
	return fmt.Sprintf("%d | %d | %d | %d | %.1f %%", t.decls, t.clean, t.lines, t.open, share)
}

func (p *port) report() string {
	var b strings.Builder
	pf := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	all := p.sorted()
	pf("# portmod report\n")
	pf("Lines are written lines that are not blank. \"Open\" lines carry a marker or a compiler error.\n")
	pf("## Slices\n")
	pf("| Slice | Declarations | Without an open point | Lines | Open lines | Done |\n|---|---|---|---|---|---|")
	for _, g := range p.c.Groups {
		var t tally
		for d := range p.groups[g.Name] {
			if !p.byHand(d) {
				t.add(d)
			}
		}
		pf("| %s, with what it shares | %s |", g.Name, t)
	}
	var games, whole tally
	for _, d := range all {
		if !p.byHand(d) {
			games.add(d)
		}
	}
	for _, d := range p.whole {
		whole.add(d)
	}
	pf("| all from package game, once | %s |", games)
	pf("| packages moved whole | %s |\n", whole)

	accs := map[string]int{}
	for _, a := range p.acc {
		accs[a.file]++
	}
	hand := 0
	for _, d := range all {
		if p.byHand(d) {
			hand++
		}
	}
	pf("Accessors: %d (Game %d, mapState %d, other %d). Hook calls removed: %d. Written by hand and left out: %d.\n",
		len(p.acc), accs["game"], accs["mapstate"], accs["other"], len(p.hooks), hand)

	pf("## Open points by cause\n")
	kinds, byOld := map[string]int{}, map[string]*openPoint{}
	for _, d := range append(all, p.whole...) {
		for _, i := range d.issues {
			kinds[i.Kind]++
			k := i.Kind + "\x00" + i.Old + "\x00" + i.Detail
			if byOld[k] == nil {
				byOld[k] = &openPoint{issue: i, in: map[string]bool{}}
			}
			byOld[k].n++
			byOld[k].in[shortKey(d.key)] = true
		}
	}
	for _, k := range sortedKeys(kinds) {
		pf("- %s: %d", k, kinds[k])
	}
	pf("\n| Uses | Cause | Old name | What is known | In |\n|---|---|---|---|---|")
	points := sortedKeys(byOld)
	sort.SliceStable(points, func(i, j int) bool { return byOld[points[i]].n > byOld[points[j]].n })
	for _, k := range points {
		o := byOld[k]
		in := sortedKeys(o.in)
		more := ""
		if len(in) > 3 {
			more, in = fmt.Sprintf(" and %d more", len(in)-3), in[:3]
		}
		pf("| %d | %s | `%s` | %s | `%s`%s |", o.n, o.Kind, cell(o.Old), cell(o.Detail), strings.Join(in, "`, `"), more)
	}

	cs := p.compare()
	var direct, below, fields, funcs, typs int
	for _, c := range cs {
		switch {
		case c.Kind == "type":
			typs++
			if c.Direct {
				fields++
			}
		case c.Kind == "func":
			funcs++
			if c.Direct {
				direct++
			} else if c.Below {
				below++
			}
		}
	}
	pf("\n## Same name, not the same thing\n")
	pf("Of %d functions used under their old name, %d have another body and %d more call something that has. Of %d types, %d have another set of fields or methods.\n", funcs, direct, below, typs, fields)
	pf("| Object | Kind | Differs | Users |\n|---|---|---|---|")
	for _, c := range cs {
		switch {
		case c.Direct && c.Kind == "type":
			pf("| `%s` | type | %s | %d |", c.Key, cell(c.Detail), c.Users)
		case c.Direct:
			pf("| `%s` | func | body | %d |", c.Key, c.Users)
		case c.Below:
			pf("| `%s` | func | below: %s | %d |", c.Key, cell(c.Detail), c.Users)
		}
	}

	if len(p.c.Judged) > 0 {
		pf("\n## Judged by reading\n\n| Function | Verdict | Used by |\n|---|---|---|")
		for _, k := range sortedKeys(p.c.Judged) {
			var in []string
			if x := p.used[p.old.byKey[k]]; x != nil {
				for _, u := range sortedKeys(x.users) {
					in = append(in, "`"+shortKey(u)+"`")
				}
			}
			pf("| `%s` | %s | %s |", shortKey(k), cell(p.c.Judged[k]), strings.Join(in, ", "))
		}
	}

	pf("\n## Accessors\n")
	pf("| Accessor | For | Users |\n|---|---|---|")
	for _, k := range sortedKeys(p.acc) {
		us := sortedKeys(p.acc[k].users)
		for i := range us {
			us[i] = shortKey(us[i])
		}
		pf("| `%s` | `%s` | %s |", p.acc[k].name, shortKey(k), strings.Join(us, ", "))
	}

	pf("\n## Hook calls removed\n")
	for _, h := range p.hooks {
		pf("- %s `%s` in `%s`", h.Pos, h.Old, shortKey(h.Detail))
	}
	pf("\n## Declarations\n")
	pf("| Slice | Old | New name | Lines | Open |\n|---|---|---|---|---|")
	for _, d := range append(all, p.whole...) {
		state := fmt.Sprint(d.open)
		if p.byHand(d) {
			state = "by hand"
		}
		pf("| %s | `%s` | `%s` | %d | %s |", shortKey(d.group), shortKey(d.key), d.name, d.written, state)
	}
	return b.String()
}

type openPoint struct {
	issue
	n  int
	in map[string]bool
}

func cell(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}
