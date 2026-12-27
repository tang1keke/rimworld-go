// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"cmp"
	"slices"

	"rimworld-go/internal/application/game/mapview"
	"rimworld-go/internal/application/game/spatial"
	"rimworld-go/internal/domain/sim/entity"
)

// Creature kinds in the index (a query asks for a mask of them). The
// values equal combat.Who's bits.
const (
	Pawn   uint8 = 1 << iota // a colonist
	Raider                   // a raider or a visitor
	Animal                   // an animal
	All    = Pawn | Raider | Animal
)

// Entry is one creature in the index: its id, kind and input index (the
// pawns, raiders and animals lists concatenated), so "first in list
// order" is the lowest Ord.
type Entry struct {
	ID   entity.EntityID
	Kind uint8
	Ord  int32
}

// Index is the creature index: the bucket grid, the foe candidates and
// the room lists, each rebuilt on its own key. The zero value is ready to
// use; it is never saved.
type Index struct {
	grid  gridPart
	foes  foePart
	rooms roomPart
	// scratch, reused (taken while in use, so a nested query allocates)
	hits []hit
	a, b []Entry
}

// gridPart is every creature by bucket, keyed by (tick, count, ok).
type gridPart struct {
	g      spatial.Grid[Entry]
	ok     bool
	at     uint64 // tick it was built
	n      int    // creatures it was built over (a spawn or removal rebuilds)
	builds uint64
}

// foePart is the candidate list, keyed by (registry, threat version,
// animal count, ok), and its bucket grid with the raiders, keyed by
// (tick, list build, creature count, ok).
type foePart struct {
	ids        []entity.EntityID // candidate animals, in animal-list order
	idx        []int32           // their index in the animal list
	ok         bool
	src        any
	ver        uint64
	n          int
	builds     uint64
	grid       spatial.Grid[Entry]
	gridOK     bool
	gridAt     uint64
	gridGen    uint64 // the list build it holds
	gridN      int
	gridBuilds uint64
}

// roomPart is every creature by the room of its tile, keyed by (room key,
// count, ok).
type roomPart struct {
	b      mapview.Buckets
	keys   []int32 // each entry's room key (-1: none)
	ents   []Entry // input order
	ok     bool
	key    [3]uint64
	n      int
	rooms  int // RoomCount at the build
	builds uint64
}

type hit struct {
	id   entity.EntityID
	x, y int
}

// Invalidate drops every part (a creature appeared or a group changed
// mid-tick).
func (ix *Index) Invalidate() {
	ix.grid.ok, ix.foes.ok, ix.foes.gridOK, ix.rooms.ok = false, false, false, false
}

// Builds counts the rebuilds of each part so far (tests).
func (ix *Index) Builds() (grid, foes, rooms uint64) {
	return ix.grid.builds, ix.foes.builds, ix.rooms.builds
}

// count is how many creatures h lists.
func count(h Host) int {
	p, r, a := h.Lists()
	return len(p) + len(r) + len(a)
}

// fresh reports the grid current, rebuilding it when stale; false while
// frozen and stale (the caller scans instead).
func (ix *Index) fresh(h Host) bool {
	g, n := &ix.grid, count(h)
	if g.ok && g.at == h.Now() && g.n == n {
		return true
	}
	if h.Frozen() {
		return false
	}
	fill(&g.g, h, n)
	g.ok, g.at, g.n = true, h.Now(), n
	g.builds++
	return true
}

// fill buckets every listed creature, in input order (the two passes of
// spatial.Grid).
func fill(b *spatial.Grid[Entry], h Host, n int) {
	b.Reset(h.MapSize())
	b.Begin(n)
	lists := [3][]entity.EntityID{}
	lists[0], lists[1], lists[2] = h.Lists() // plain loops: no closure call per creature
	i := 0
	for _, ids := range lists {
		for _, id := range ids {
			b.Add(i, bucket(b, h, id))
			i++
		}
	}
	b.Seal()
	i = 0
	for k, ids := range lists {
		for _, id := range ids {
			b.Put(i, Entry{ID: id, Kind: Pawn << k, Ord: int32(i)})
			i++
		}
	}
}

// bucket is the bucket of creature id's tile in b (-1: no tile).
func bucket(b *spatial.Grid[Entry], h Host, id entity.EntityID) int {
	x, y, ok := h.Pos(id)
	if !ok {
		return -1
	}
	return b.Bucket(x, y)
}

// Grid is the creature bucket grid, rebuilt at most once a tick. While
// frozen and stale it is a fresh grid the index does not keep.
func (ix *Index) Grid(h Host) *spatial.Grid[Entry] {
	if ix.fresh(h) {
		return &ix.grid.g
	}
	g := new(spatial.Grid[Entry])
	fill(g, h, count(h))
	return g
}

// each calls fn for every entry that may stand within r of (x, y): the
// grid's buckets one ring wider (a creature steps one tile at most since
// the build), or every listed creature while frozen and stale.
func (ix *Index) each(h Host, x, y, r int, fn func(Entry) bool) {
	if ix.fresh(h) {
		ix.grid.g.Each(x, y, r+1, fn)
		return
	}
	eachListed(h, fn)
}

// Nearest is the creature of a kind in kinds nearest to (x, y) within
// Chebyshev radius r that keep accepts (nil: any), with its tile; ties go
// to the lower id.
func (ix *Index) Nearest(h Host, x, y, r int, kinds uint8, keep func(id entity.EntityID, x, y int) bool) (entity.EntityID, int, int, bool) {
	check := h.SelfCheck()
	var best hit
	bestD := r + 1
	ix.each(h, x, y, r, func(e Entry) bool {
		px, py, d, ok := match(h, e, x, y, r, kinds)
		if !ok || d > bestD || d == bestD && e.ID > best.id {
			return true
		}
		if keep == nil || keep(e.ID, px, py) {
			best, bestD = hit{e.ID, px, py}, d
		}
		return true
	})
	if check {
		ix.verify(h, x, y, r, kinds, "Nearest")
	}
	return best.id, best.x, best.y, best.id != 0
}

// Any reports whether a creature of a kind in kinds within Chebyshev
// radius r of (x, y) passes keep, stopping at the first that does.
func (ix *Index) Any(h Host, x, y, r int, kinds uint8, keep func(id entity.EntityID, x, y int) bool) bool {
	check, found := h.SelfCheck(), false
	ix.each(h, x, y, r, func(e Entry) bool {
		px, py, _, ok := match(h, e, x, y, r, kinds)
		found = ok && keep(e.ID, px, py)
		return !found
	})
	if check {
		ix.verify(h, x, y, r, kinds, "Any")
	}
	return found
}

// Within calls fn, in ascending id order, for every creature of a kind in
// kinds within Chebyshev radius r of (x, y).
func (ix *Index) Within(h Host, x, y, r int, kinds uint8, fn func(id entity.EntityID, x, y int)) {
	check := h.SelfCheck()
	hits := ix.hits[:0]
	ix.hits = nil // fn may query again
	ix.each(h, x, y, r, func(e Entry) bool {
		if px, py, _, ok := match(h, e, x, y, r, kinds); ok {
			hits = append(hits, hit{e.ID, px, py})
		}
		return true
	})
	if check {
		ix.verify(h, x, y, r, kinds, "Within")
	}
	slices.SortFunc(hits, func(a, b hit) int { return cmp.Compare(a.id, b.id) })
	for _, c := range hits {
		fn(c.id, c.x, c.y)
	}
	ix.hits = hits[:0]
}

// At is the first creature of a kind in kinds standing on (x, y) that
// keep accepts (nil: any), in list order (lowest Ord); 0: none.
func (ix *Index) At(h Host, x, y int, kinds uint8, keep func(id entity.EntityID) bool) entity.EntityID {
	check := h.SelfCheck()
	var best entity.EntityID
	bestOrd := int32(-1)
	ix.each(h, x, y, 0, func(e Entry) bool {
		if bestOrd >= 0 && e.Ord >= bestOrd {
			return true
		}
		if _, _, _, ok := match(h, e, x, y, 0, kinds); ok && (keep == nil || keep(e.ID)) {
			best, bestOrd = e.ID, e.Ord
		}
		return true
	})
	if check {
		ix.verify(h, x, y, 0, kinds, "At")
	}
	return best
}

// match reports entry e of a kind in kinds standing within Chebyshev
// radius r of (x, y) now, with its tile and distance.
func match(h Host, e Entry, x, y, r int, kinds uint8) (px, py, d int, ok bool) {
	if e.Kind&kinds == 0 {
		return 0, 0, 0, false
	}
	px, py, ok = h.Pos(e.ID)
	if !ok {
		return 0, 0, 0, false
	}
	d = max(px-x, x-px, py-y, y-py)
	return px, py, d, d <= r
}
