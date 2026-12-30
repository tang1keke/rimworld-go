// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"reflect"
	"slices"

	"rimworld-go/api/internal/observe"
	"rimworld-go/pkg/modapi"
)

// single is a group of one facet.
func single(id modapi.FacetID, open func(observe.Site, *observe.Log) observe.Source) observe.Group {
	return observe.Group{Facets: []modapi.FacetID{id}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		return []observe.Source{open(at, logs[0])}
	}}
}

// current is a facet of which nothing is kept: every read works its rows out
// from the selector.
type current func(selector []byte, families modapi.FamilyMask) observe.Scope

func (c current) Scope(selector []byte, families modapi.FamilyMask) observe.Scope {
	return c(selector, families)
}
func (current) Follow(modapi.FamilyMask)  {}
func (current) Refresh(modapi.FamilyMask) {}

// picked are the rows of a selector with n entries: row i+1 answers entry i.
type picked struct {
	n    int
	read func(i int, families modapi.FamilyMask) (map[string]any, bool)
}

func (p picked) Next(after uint64) (uint64, bool) { return after + 1, after < uint64(p.n) }

func (picked) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask { return asked }

func (p picked) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	if id == 0 || id > uint64(p.n) {
		return nil, false
	}
	return p.read(int(id-1), families)
}

// compared is a facet whose rows are kept as last told and compared with what
// they are now. A family in a gate is only looked at when the gate moved or its
// row was touched; all others whenever they are asked for.
type compared struct {
	facet modapi.FacetID
	log   *observe.Log
	// ids are the rows there are now, ascending.
	ids func() []uint64
	// has are the families of a row; nil when every row has them all.
	has func(id uint64) modapi.FamilyMask
	// read must return values that nothing changes later.
	read  func(id uint64, families modapi.FamilyMask) (map[string]any, bool)
	gates []gate
	// roster moves whenever rows may have come or gone without a touch; nil
	// when they never do.
	roster     func() any
	lastRoster any
	// listen starts what calls touch and gone, while somebody follows.
	listen func() (stop []func())

	stop     []func()
	followed modapi.FamilyMask
	kept     map[uint64]map[string]any
	touched  []uint64
}

// gate says when its families may have changed in rows that were not touched:
// now moves then, or rows names them. With neither, touched rows are all there is.
type gate struct {
	families modapi.FamilyMask
	now      func() any
	rows     func() []uint64 // those that may have changed since the last call
	last     any
}

func (g *gate) moved() bool {
	if g.now == nil {
		return false
	}
	now := g.now()
	was := g.last
	g.last = now
	return was != now
}

func (c *compared) rosterMoved() bool {
	if c.roster == nil {
		return false
	}
	now := c.roster()
	was := c.lastRoster
	c.lastRoster = now
	return was != now
}

// touch says that row id was written.
func (c *compared) touch(id uint64) {
	if c.followed != 0 {
		c.touched = append(c.touched, id)
	}
}

// gone says that row id was removed. If it comes back, that is another life.
func (c *compared) gone(id uint64) {
	if c.kept[id] != nil {
		delete(c.kept, id)
		c.log.Remove(id, c.of(id, c.followed))
	}
}

func (c *compared) of(id uint64, families modapi.FamilyMask) modapi.FamilyMask {
	if c.has != nil {
		families &= c.has(id)
	}
	return families
}

func (c *compared) Follow(families modapi.FamilyMask) {
	if families == 0 {
		for _, stop := range c.stop {
			stop()
		}
		c.stop, c.followed, c.kept, c.touched = nil, 0, nil, nil
		return
	}
	if c.kept == nil {
		c.kept = make(map[uint64]map[string]any)
		if c.listen != nil {
			c.stop = c.listen()
		}
		c.rosterMoved()
	}
	added, dropped := families&^c.followed, c.followed&^families
	c.followed = families
	for i := range c.gates {
		if g := &c.gates[i]; g.families&added != 0 {
			g.moved()
			if g.rows != nil {
				g.rows()
			}
		}
	}
	if dropped != 0 {
		for _, row := range c.kept {
			for path := range row {
				if nativeObservationFamily(c.facet, path)&dropped != 0 {
					delete(row, path)
				}
			}
		}
	}
	if added == 0 {
		return
	}
	for _, id := range c.ids() {
		of := c.of(id, added)
		if of == 0 {
			continue
		}
		if fields, ok := c.read(id, of); ok {
			c.keep(id, fields)
		}
	}
}

func (c *compared) keep(id uint64, fields map[string]any) {
	row := c.kept[id]
	if row == nil {
		row = make(map[string]any, len(fields))
		c.kept[id] = row
	}
	for path, v := range fields {
		row[path] = v
	}
}

func (c *compared) Refresh(families modapi.FamilyMask) {
	var gated, due modapi.FamilyMask
	for i := range c.gates {
		g := &c.gates[i]
		gated |= g.families
		if g.families&c.followed != 0 && g.moved() {
			due |= g.families
		}
	}
	due = (due | families&^gated) & c.followed
	c.compareTouched(gated & c.followed)
	for i := range c.gates {
		if g := &c.gates[i]; g.rows != nil && g.families&c.followed != 0 {
			for _, id := range g.rows() {
				c.compare(id, g.families&c.followed)
			}
		}
	}
	if moved := c.rosterMoved(); due == 0 && !moved {
		return
	}
	ids := c.ids()
	for _, id := range ids {
		if due != 0 || c.kept[id] == nil {
			c.compare(id, due)
		}
	}
	if len(c.kept) == len(ids) {
		return
	}
	var left []uint64
	for id := range c.kept {
		if _, ok := slices.BinarySearch(ids, id); !ok {
			left = append(left, id)
		}
	}
	slices.Sort(left)
	for _, id := range left {
		c.gone(id)
	}
}

// compareTouched looks at the touched rows in the order of their last touch.
func (c *compared) compareTouched(families modapi.FamilyMask) {
	if len(c.touched) == 0 {
		return
	}
	last := make(map[uint64]int, len(c.touched))
	for i, id := range c.touched {
		last[id] = i
	}
	for i, id := range c.touched {
		if last[id] == i {
			c.compare(id, families)
		}
	}
	c.touched = c.touched[:0]
}

func (c *compared) compare(id uint64, families modapi.FamilyMask) {
	row := c.kept[id]
	if row == nil {
		families = c.followed
	}
	if families = c.of(id, families); families == 0 {
		return
	}
	now, ok := c.read(id, families)
	switch {
	case !ok:
		c.gone(id)
		return
	case row == nil:
		c.keep(id, now)
		c.log.Mark(id, families)
		return
	}
	var changed modapi.FamilyMask
	for path, v := range now {
		if was, had := row[path]; !had || !reflect.DeepEqual(was, v) {
			changed |= nativeObservationFamily(c.facet, path)
			row[path] = v
		}
	}
	for path := range row {
		if _, has := now[path]; !has {
			if f := nativeObservationFamily(c.facet, path); f&families != 0 {
				changed |= f
				delete(row, path)
			}
		}
	}
	c.log.Mark(id, changed)
}

// rows are the rows as they are now, for one page.
func (c *compared) rows() observe.Rows { return &comparedRows{c: c} }

type comparedRows struct {
	c   *compared
	ids []uint64
}

func (r *comparedRows) Next(after uint64) (uint64, bool) {
	if r.ids == nil {
		r.ids = r.c.ids()
	}
	return nextID(r.ids, after)
}

func nextID(ids []uint64, after uint64) (uint64, bool) {
	i, found := slices.BinarySearch(ids, after)
	if found {
		i++
	}
	if i == len(ids) {
		return 0, false
	}
	return ids[i], true
}

func (r *comparedRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return r.c.of(id, asked)
}

func (r *comparedRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return r.c.read(id, families)
}
