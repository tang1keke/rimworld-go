// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"fmt"
	"slices"

	"rimworld-go/internal/domain/sim/entity"
)

// The foe candidates: the animals that could pass a threat predicate
// before the next rebuild, decided at a build. The list has no tick in its
// key (a quiet tick does not rebuild it); its bucket grid, with the
// raiders, is rebuilt at most once a tick at O(foes). Callers re-check
// every candidate, so a stale extra (an expired manhunter) is harmless.

// foesFresh reports the candidate list current, rebuilding it when its
// key moved; false while frozen and stale.
func (ix *Index) foesFresh(h Host, f Foes) bool {
	fp := &ix.foes
	src, ver := f.FoeKey()
	_, _, animals := h.Lists()
	if fp.ok && fp.src == src && fp.ver == ver && fp.n == len(animals) {
		return true
	}
	if h.Frozen() {
		return false
	}
	fp.ids, fp.idx = fp.ids[:0], fp.idx[:0]
	for i, id := range animals {
		if f.Candidate(id) {
			fp.ids, fp.idx = append(fp.ids, id), append(fp.idx, int32(i))
		}
	}
	fp.ok, fp.src, fp.ver, fp.n = true, src, ver, len(animals)
	fp.builds++
	return true
}

// foeGridFresh reports the foe bucket grid current, rebuilding it when
// stale; false while frozen and stale.
func (ix *Index) foeGridFresh(h Host, f Foes) bool {
	if !ix.foesFresh(h, f) {
		return false
	}
	fp, n := &ix.foes, count(h)
	if fp.gridOK && fp.gridAt == h.Now() && fp.gridGen == fp.builds && fp.gridN == n {
		return true
	}
	if h.Frozen() {
		return false
	}
	pawns, raiders, _ := h.Lists()
	b := &fp.grid
	b.Reset(h.MapSize())
	b.Begin(len(raiders) + len(fp.ids))
	eachFoe(pawns, raiders, fp, func(i int, e Entry) { b.Add(i, bucket(b, h, e.ID)) })
	b.Seal()
	eachFoe(pawns, raiders, fp, func(i int, e Entry) { b.Put(i, e) })
	fp.gridOK, fp.gridAt, fp.gridGen, fp.gridN = true, h.Now(), fp.builds, n
	fp.gridBuilds++
	return true
}

// eachFoe calls fn for every raider, then every candidate animal, in
// input order, with its input index in the foe grid.
func eachFoe(pawns, raiders []entity.EntityID, fp *foePart, fn func(i int, e Entry)) {
	base := int32(len(pawns))
	for i, id := range raiders {
		fn(i, Entry{ID: id, Kind: Raider, Ord: base + int32(i)})
	}
	base += int32(len(raiders))
	for j, id := range fp.ids {
		fn(len(raiders)+j, Entry{ID: id, Kind: Animal, Ord: base + fp.idx[j]})
	}
}

// eachFoeListed is the foe scan: every raider, then every animal that is
// a candidate now, in input order, until fn returns false.
func eachFoeListed(h Host, f Foes, fn func(Entry) bool) {
	eachListed(h, func(e Entry) bool {
		if e.Kind == Raider || e.Kind == Animal && f.Candidate(e.ID) {
			return fn(e)
		}
		return true
	})
}

// NearFoes calls fn for every raider and foe-candidate animal of a kind
// in kinds within Chebyshev radius r of (x, y), until fn returns false.
func (ix *Index) NearFoes(h Host, f Foes, x, y, r int, kinds uint8, fn func(id entity.EntityID, x, y int) bool) {
	check := h.SelfCheck()
	visit := func(e Entry) bool {
		if px, py, _, ok := match(h, e, x, y, r, kinds); ok {
			return fn(e.ID, px, py)
		}
		return true
	}
	if !ix.foeGridFresh(h, f) {
		eachFoeListed(h, f, visit)
		return
	}
	if check {
		ix.verifyFoes(h, f)
		ix.verifyFoesNear(h, f, x, y, r, kinds)
	}
	ix.foes.grid.Each(x, y, r+1, visit)
}

// FoeIDs are the foe-candidate animals in the animal list's order. The
// slice is reused by the next call (while frozen and stale it is a fresh
// scan).
func (ix *Index) FoeIDs(h Host, f Foes) []entity.EntityID {
	check := h.SelfCheck()
	if !ix.foesFresh(h, f) {
		var out []entity.EntityID
		_, _, animals := h.Lists()
		for _, id := range animals {
			if f.Candidate(id) {
				out = append(out, id)
			}
		}
		return out
	}
	if check {
		ix.verifyFoes(h, f)
	}
	return ix.foes.ids
}

// verifyFoes: the list holds every animal that is a candidate now, in
// animal-list order, and nothing that is not listed (stale extras pass).
func (ix *Index) verifyFoes(h Host, f Foes) {
	_, _, animals := h.Lists()
	ids, j := ix.foes.ids, 0
	for _, id := range animals {
		if j < len(ids) && ids[j] == id {
			j++
		} else if f.Candidate(id) {
			panic(fmt.Sprintf("crowd.FoeIDs: candidate %d missing from %v", id, ids))
		}
	}
	if j != len(ids) {
		panic(fmt.Sprintf("crowd.FoeIDs: %v is not in animal-list order", ids))
	}
}

// verifyFoesNear compares the foe grid's candidates near (x, y) with a
// scan of the raiders and the current list.
func (ix *Index) verifyFoesNear(h Host, f Foes, x, y, r int, kinds uint8) {
	a, b := ix.a[:0], ix.b[:0]
	ix.foes.grid.Each(x, y, r+1, func(e Entry) bool {
		if _, _, _, ok := match(h, e, x, y, r, kinds); ok {
			a = append(a, e)
		}
		return true
	})
	slices.SortFunc(a, byOrd)
	pawns, raiders, _ := h.Lists()
	eachFoe(pawns, raiders, &ix.foes, func(_ int, e Entry) {
		if _, _, _, ok := match(h, e, x, y, r, kinds); ok {
			b = append(b, e)
		}
	})
	if !slices.Equal(a, b) {
		panic(fmt.Sprintf("crowd.NearFoes(%d,%d r%d kinds %b): index %v, scan %v", x, y, r, kinds, a, b))
	}
	ix.a, ix.b = a[:0], b[:0]
}
