// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package haul

import (
	"fmt"
	"slices"

	"rimworld-go/internal/application/game/mapview"
	"rimworld-go/internal/application/game/spatial"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/mathx"
)

// Category lists on the ground index (checklist 40.4): the loose stacks
// by category rank, in item-list order, and by (category, bucket), synced
// lazily on the first category query after Moved, a load or a map
// resize. Loose, First, Room and Shelf never pay for them. Like the cell
// lists they are verified, not trusted: every hit is re-checked against
// the store, and under the game's self-check each answer is compared with
// the item-list scan. A callback must not call Category or NearCategory.

// catRanks is how many ranks the lists hold: every category, plus the
// rank item.CategoryRank gives an unknown name.
// (TestCategoryOfMatchesRank pins it to item.Categories).
const catRanks = 9

// CategoryOf is kind k's category rank (item.CategoryRank of its
// category), the key Category and NearCategory take.
func CategoryOf(k item.Kind) int { return item.CategoryRank(k.Category()) }

// cats is the category part of Ground (its own key; Loose never builds it).
type cats struct {
	ok      bool
	at      uint64 // Moved's count the lists were built at
	src     any
	w, h    int
	builds  uint64
	rank    [256]int8 // per kind: rank+1 (0: not yet known)
	lids    []entity.EntityID
	keys    []int32 // scratch: the key per loose stack
	byCat   mapview.Buckets
	byCatBk mapview.Buckets
	hits    []int32
	out     []entity.EntityID // the self-check's answer
	scan    []entity.EntityID
}

// kindRank is the memoized CategoryOf (a field, not package state).
func (c *cats) kindRank(k item.Kind) int {
	if r := c.rank[k]; r != 0 {
		return int(r) - 1
	}
	r := CategoryOf(k)
	c.rank[k] = int8(r + 1)
	return r
}

// bucket is the clamped (category, bucket) chunk of tile (x, y).
func (c *cats) bucket(x, y int) int {
	bw, bh := (c.w+spatial.BucketSize-1)/spatial.BucketSize, (c.h+spatial.BucketSize-1)/spatial.BucketSize
	bx, by := mathx.Clamp(x/spatial.BucketSize, 0, bw-1), mathx.Clamp(y/spatial.BucketSize, 0, bh-1)
	return by*bw + bx
}

// buckets is how many buckets cover the map.
func (c *cats) buckets() int {
	return max(1, (c.w+spatial.BucketSize-1)/spatial.BucketSize) * max(1, (c.h+spatial.BucketSize-1)/spatial.BucketSize)
}

// sync rebuilds the lists when the generation moved, the store was
// replaced or the map changed size.
func (c *cats) sync(h Items, gen uint64) {
	w, ht := h.MapSize()
	src := h.Store()
	if c.ok && c.at == gen && c.src == src && c.w == w && c.h == ht {
		return
	}
	c.ok, c.at, c.src, c.w, c.h = true, gen, src, w, ht
	c.builds++
	c.lids = c.lids[:0]
	for _, id := range h.ItemIDs() {
		if st := h.StackRef(id); st != nil && st.Carrier == 0 {
			c.lids = append(c.lids, id)
		}
	}
	n, nb := len(c.lids), c.buckets()
	c.keys = slices.Grow(c.keys[:0], n)[:n]
	for i, id := range c.lids {
		st := h.StackRef(id)
		c.keys[i] = int32(c.kindRank(st.Kind))
	}
	c.byCat.Fill(catRanks, n, func(i int) int { return int(c.keys[i]) })
	for i, id := range c.lids {
		st := h.StackRef(id)
		c.keys[i] = c.keys[i]*int32(nb) + int32(c.bucket(st.X, st.Y))
	}
	c.byCatBk.Fill(catRanks*nb, n, func(i int) int { return int(c.keys[i]) })
}

// CategoryBuilds counts the category lists' rebuilds so far (tests).
func (gr *Ground) CategoryBuilds() uint64 { return gr.cats.builds }

// catHit is stack id's store entry when it is still there, loose and of
// category rank cat, else nil.
func (gr *Ground) catHit(h Items, id entity.EntityID, cat int) *item.Stack {
	st := h.StackRef(id)
	if st == nil || st.Carrier != 0 || gr.cats.kindRank(st.Kind) != cat {
		return nil
	}
	return st
}

// Category calls fn for every stack lying loose of category rank cat, in
// item-list order, until fn returns false.
func (gr *Ground) Category(h Items, cat int, fn func(id entity.EntityID) bool) {
	c := &gr.cats
	c.sync(h, gr.gen)
	if h.SelfCheck() {
		c.out = gr.categoryIndexed(h, cat, c.out[:0], nil)
		c.scan = categoryScan(h, cat, c.scan[:0], nil)
		if !slices.Equal(c.out, c.scan) {
			panic(fmt.Sprintf("haul.Ground.Category(%d) index %v, scan %v", cat, c.out, c.scan))
		}
	}
	gr.categoryIndexed(h, cat, nil, fn)
}

// NearCategory calls fn for every stack lying loose of category rank cat
// within Chebyshev radius r of (x, y), in item-list order, until fn
// returns false.
func (gr *Ground) NearCategory(h Items, cat, x, y, r int, fn func(id entity.EntityID) bool) {
	c := &gr.cats
	c.sync(h, gr.gen)
	if h.SelfCheck() {
		c.out = gr.nearIndexed(h, cat, x, y, r, c.out[:0], nil)
		c.scan = categoryScan(h, cat, c.scan[:0], func(st *item.Stack) bool {
			return mathx.Abs(st.X-x) <= r && mathx.Abs(st.Y-y) <= r
		})
		if !slices.Equal(c.out, c.scan) {
			panic(fmt.Sprintf("haul.Ground.NearCategory(%d,%d,%d,%d) index %v, scan %v", cat, x, y, r, c.out, c.scan))
		}
	}
	gr.nearIndexed(h, cat, x, y, r, nil, fn)
}

// categoryIndexed walks the category's list: into out when fn is nil.
func (gr *Ground) categoryIndexed(h Items, cat int, out []entity.EntityID, fn func(id entity.EntityID) bool) []entity.EntityID {
	c := &gr.cats
	for _, i := range c.byCat.Of(cat) {
		id := c.lids[i]
		if gr.catHit(h, id, cat) == nil {
			continue
		}
		if fn == nil {
			out = append(out, id)
		} else if !fn(id) {
			break
		}
	}
	return out
}

// nearIndexed walks the buckets within r of (x, y) in item-list order.
func (gr *Ground) nearIndexed(h Items, cat, x, y, r int, out []entity.EntityID, fn func(id entity.EntityID) bool) []entity.EntityID {
	c := &gr.cats
	if cat < 0 || cat >= catRanks || r < 0 {
		return out
	}
	bs := spatial.BucketSize
	bw, bh := (c.w+bs-1)/bs, (c.h+bs-1)/bs
	if bw == 0 || bh == 0 {
		return out
	}
	bx0, by0 := mathx.Clamp((x-r)/bs, 0, bw-1), mathx.Clamp((y-r)/bs, 0, bh-1)
	bx1, by1 := mathx.Clamp((x+r)/bs, 0, bw-1), mathx.Clamp((y+r)/bs, 0, bh-1)
	c.hits = c.hits[:0]
	for by := by0; by <= by1; by++ {
		for bx := bx0; bx <= bx1; bx++ {
			c.hits = append(c.hits, c.byCatBk.Of(cat*bw*bh+by*bw+bx)...)
		}
	}
	if (bx1-bx0+1)*(by1-by0+1) > 1 {
		slices.Sort(c.hits)
	}
	for _, i := range c.hits {
		id := c.lids[i]
		st := gr.catHit(h, id, cat)
		if st == nil || mathx.Abs(st.X-x) > r || mathx.Abs(st.Y-y) > r {
			continue
		}
		if fn == nil {
			out = append(out, id)
		} else if !fn(id) {
			break
		}
	}
	return out
}

// categoryScan is the original search: the item list, loose stacks of
// category cat that pass keep (nil: all).
func categoryScan(h Items, cat int, out []entity.EntityID, keep func(st *item.Stack) bool) []entity.EntityID {
	for _, id := range h.ItemIDs() {
		if st := h.StackRef(id); st != nil && st.Carrier == 0 && CategoryOf(st.Kind) == cat && (keep == nil || keep(st)) {
			out = append(out, id)
		}
	}
	return out
}
