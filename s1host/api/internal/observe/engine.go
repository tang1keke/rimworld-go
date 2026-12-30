// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package observe

import (
	"math/bits"
	"sync/atomic"

	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// epochs numbers every tracker of the process, so that no cursor of a loaded
// game or a replaced map is taken for one of this map.
var epochs atomic.Uint64

// Engine answers the observation reads of one game.
type Engine struct {
	world    *watch.World
	groups   map[modapi.FacetID]*Group
	trackers map[*watch.Map]*tracker
	queue    *event.Queue
	catalogs map[modapi.FacetID]*catalog
	buf      encoder
	shared   *acquisition
}

// New is the engine of w's game with the given facets. queue takes the
// notifications; nil sends none.
func New(w *watch.World, queue *event.Queue, groups ...Group) *Engine {
	e := &Engine{world: w, queue: queue, groups: make(map[modapi.FacetID]*Group),
		trackers: make(map[*watch.Map]*tracker), catalogs: make(map[modapi.FacetID]*catalog)}
	for i := range groups {
		for _, id := range groups[i].Facets {
			if e.groups[id] != nil {
				panic("observe: two sources for one facet")
			}
			e.groups[id] = &groups[i]
		}
	}
	w.OnMaps(func(*watch.Map) {}, e.close)
	return e
}

// close drops what is kept for a map that is gone.
func (e *Engine) close(m *watch.Map) {
	if t := e.trackers[m]; t != nil {
		for _, f := range t.facets {
			f.source.Follow(0)
		}
		delete(e.trackers, m)
	}
}

// Epoch is the read generation of a map, 0 before its first read.
func (e *Engine) Epoch(mapID uint32) uint64 {
	if t := e.trackers[e.world.Map(mapID)]; t != nil {
		return t.epoch
	}
	return 0
}

// Announce tells the providers what changed in this tick, for the families
// they have read so far and that are announced at all. Call it once at the end
// of a tick, before the queue is drained.
func (e *Engine) Announce() {
	if e.queue == nil || !e.queue.Wants(event.KindObservationChanged) {
		return
	}
	e.world.Sync()
	for _, m := range e.world.Maps() {
		if t := e.trackers[m]; t != nil {
			m.On(t.announce)
		}
	}
}

// tracker is the observation of one map.
type tracker struct {
	engine *Engine
	site   Site
	epoch  uint64
	// revision counts writes, issued the cursors handed out: a page can end in
	// the middle of a revision.
	revision, issued uint64
	facets           []*facet // in the order they were opened
	byID             map[modapi.FacetID]*facet
	cursors          map[uint64]position
}

type facet struct {
	group  *Group
	log    *Log
	source Source
	// held counts the cursors per family that a log must be kept for.
	held      [64]int32
	following modapi.FamilyMask
	// told are the families that somebody hears of, over all its logs.
	told modapi.FamilyMask
}

func (e *Engine) tracker(m *watch.Map) *tracker {
	t := e.trackers[m]
	if t == nil {
		t = &tracker{engine: e, epoch: epochs.Add(1), byID: make(map[modapi.FacetID]*facet), cursors: make(map[uint64]position)}
		t.site = Site{m, e}
		e.trackers[m] = t
	}
	return t
}

// facet is the source of id, opened with its group on first use.
func (t *tracker) facet(id modapi.FacetID) *facet {
	if f := t.byID[id]; f != nil {
		return f
	}
	g := t.engine.groups[id]
	if g == nil {
		return nil
	}
	logs := make([]*Log, len(g.Facets))
	for i, id := range g.Facets {
		logs[i] = &Log{t: t, facet: id}
	}
	for i, src := range g.Open(t.site, logs) {
		f := &facet{group: g, log: logs[i], source: src}
		t.byID[g.Facets[i]] = f
		t.facets = append(t.facets, f)
	}
	return t.byID[id]
}

func (t *tracker) announce() {
	var done *Group
	for _, f := range t.facets { // the facets of a group stand together
		if f.told == 0 || f.group == done {
			continue
		}
		if a, ok := f.source.(Announcer); ok {
			a.Announce()
			done = f.group
		} else {
			f.source.Refresh(f.told)
		}
	}
}

// follow asks the source for the families that a cursor, an announcement or
// the read at hand needs.
func (f *facet) follow(now modapi.FamilyMask) {
	need := f.told | now
	for i, n := range f.held {
		if n > 0 {
			need |= 1 << i
		}
	}
	if need != f.following {
		if need&f.following != 0 {
			f.source.Refresh(f.following)
		}
		f.following = need
		f.source.Follow(need)
	}
}

func (t *tracker) hold(p position, by int32) {
	for i := range p.scope.reads {
		r := &p.scope.reads[i]
		if r.delta == 0 {
			continue
		}
		held := &t.byID[r.facet].held
		for m := uint64(r.delta); m != 0; m &= m - 1 {
			held[bits.TrailingZeros64(m)] += by
		}
	}
}

func (t *tracker) keep(cursor uint64, p position) {
	t.hold(p, 1)
	t.cursors[cursor] = p
}

func (t *tracker) drop(cursor uint64) {
	if p, ok := t.cursors[cursor]; ok {
		t.hold(p, -1)
		delete(t.cursors, cursor)
	}
}

// acquisition is what the reads of one provider callback share.
type acquisition struct {
	m              *watch.Map
	tick, view, at uint64
	values         map[any]any
}

// BeginAcquisition opens the scratch of one provider callback.
func (e *Engine) BeginAcquisition() (end func()) {
	was := e.shared
	e.shared = &acquisition{}
	return func() { e.shared = was }
}

func (e *Engine) share(m *watch.Map, key any, build func() any) any {
	a := e.shared
	if a == nil {
		return build()
	}
	tick, view, at := uint64(m.G.Tick()), game.S1ViewGen(m.G), e.tracker(m).revision
	if a.m != m || a.tick != tick || a.view != view || a.at != at {
		*a = acquisition{m: m, tick: tick, view: view, at: at, values: make(map[any]any)}
	}
	v, ok := a.values[key]
	if !ok {
		v = build()
		a.values[key] = v
	}
	return v
}
