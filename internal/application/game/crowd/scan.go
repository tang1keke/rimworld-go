// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"cmp"
	"fmt"
	"slices"

	"rimworld-go/internal/domain/sim/entity"
)

// The list scans: the answers the index replaces, used while frozen and
// by the self-check (Host.SelfCheck), which compares the candidate
// entries (kind and tile, before a caller's keep or fn, so a callback
// never runs twice) and panics on a difference, as haul.Ground does.

// eachListed calls fn for every listed creature in input order (pawns,
// raiders, animals), until fn returns false.
func eachListed(h Host, fn func(Entry) bool) {
	p, r, a := h.Lists()
	ord := int32(0)
	for k, ids := range [3][]entity.EntityID{p, r, a} {
		for _, id := range ids {
			if !fn(Entry{ID: id, Kind: Pawn << k, Ord: ord}) {
				return
			}
			ord++
		}
	}
}

func byOrd(a, b Entry) int { return cmp.Compare(a.Ord, b.Ord) }

// verify compares the grid's candidates for a query at (x, y) within r
// with the scan's (skipped while frozen and stale: the answer was the
// scan).
func (ix *Index) verify(h Host, x, y, r int, kinds uint8, what string) {
	if !ix.fresh(h) {
		return
	}
	a, b := ix.a[:0], ix.b[:0]
	keepIf := func(dst *[]Entry) func(Entry) bool {
		return func(e Entry) bool {
			if _, _, _, ok := match(h, e, x, y, r, kinds); ok {
				*dst = append(*dst, e)
			}
			return true
		}
	}
	ix.grid.g.Each(x, y, r+1, keepIf(&a))
	slices.SortFunc(a, byOrd)
	eachListed(h, keepIf(&b))
	if !slices.Equal(a, b) {
		panic(fmt.Sprintf("crowd.%s(%d,%d r%d kinds %b): index %v, scan %v", what, x, y, r, kinds, a, b))
	}
	ix.a, ix.b = a[:0], b[:0]
}
