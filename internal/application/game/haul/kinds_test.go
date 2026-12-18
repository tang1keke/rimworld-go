// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package haul

import (
	"math/rand"
	"slices"
	"testing"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// countItems counts ItemIDs calls (the lists' rebuild reads it).
type countItems struct {
	*fakeItems
	calls int
}

func (c *countItems) ItemIDs() []entity.EntityID { c.calls++; return c.fakeItems.ItemIDs() }

// catKinds are kinds spread over several categories.
var catKinds = []item.Kind{item.Wood, item.Stone, item.Components, item.Bones, item.Leather}

func collectCat(gr *Ground, h Items, cat int) []entity.EntityID {
	var out []entity.EntityID
	gr.Category(h, cat, func(id entity.EntityID) bool { out = append(out, id); return true })
	return out
}

func collectNear(gr *Ground, h Items, cat, x, y, r int) []entity.EntityID {
	var out []entity.EntityID
	gr.NearCategory(h, cat, x, y, r, func(id entity.EntityID) bool { out = append(out, id); return true })
	return out
}

func scanCat(f *fakeItems, cat int, keep func(st *item.Stack) bool) []entity.EntityID {
	var out []entity.EntityID
	for _, id := range f.ids {
		if st := f.stacks[id]; st != nil && st.Carrier == 0 && CategoryOf(st.Kind) == cat && (keep == nil || keep(st)) {
			out = append(out, id)
		}
	}
	return out
}

// mutate applies one random change, calling Moved the way the game does.
func mutate(rng *rand.Rand, f *fakeItems, gr *Ground, next *entity.EntityID) {
	pos := func() (int, int) { return rng.Intn(40) - 4, rng.Intn(30) - 3 } // some off the map
	switch op := rng.Intn(5); {
	case op == 0 || len(f.ids) < 4:
		x, y := pos()
		*next++
		f.add(*next, item.Stack{Kind: catKinds[rng.Intn(len(catKinds))], Qty: rng.Intn(3), X: x, Y: y})
		gr.Moved()
	case op == 1:
		x, y := pos()
		f.move(f.ids[rng.Intn(len(f.ids))], x, y, gr)
	case op == 2:
		f.stacks[f.ids[rng.Intn(len(f.ids))]].Carrier = entity.EntityID(1 + rng.Intn(2))
		gr.Moved()
	case op == 3:
		i := rng.Intn(len(f.ids))
		delete(f.stacks, f.ids[i])
		f.ids = slices.Delete(f.ids, i, i+1)
		gr.Moved()
	default:
		st := f.stacks[f.ids[rng.Intn(len(f.ids))]]
		st.Kind = catKinds[rng.Intn(len(catKinds))]
		st.Carrier = 0
		gr.Moved()
	}
}

// TestCategoryMatchesScan: C1.
func TestCategoryMatchesScan(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	f := newFakeItems(32, 24)
	var gr Ground
	var next entity.EntityID
	for step := 0; step < 400; step++ {
		mutate(rng, f, &gr, &next)
		for cat := 0; cat < catRanks; cat++ {
			if got, want := collectCat(&gr, f, cat), scanCat(f, cat, nil); !slices.Equal(got, want) {
				t.Fatalf("step %d cat %d: got %v want %v", step, cat, got, want)
			}
		}
	}
}

// TestNearCategoryMatchesScan: C2.
func TestNearCategoryMatchesScan(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	f := newFakeItems(32, 24)
	var gr Ground
	var next entity.EntityID
	for step := 0; step < 300; step++ {
		mutate(rng, f, &gr, &next)
		for q := 0; q < 8; q++ {
			cat := rng.Intn(catRanks)
			x, y, r := rng.Intn(44)-6, rng.Intn(34)-5, rng.Intn(12)
			if q == 0 {
				r = 0
			}
			want := scanCat(f, cat, func(st *item.Stack) bool {
				return max(st.X-x, x-st.X) <= r && max(st.Y-y, y-st.Y) <= r
			})
			if got := collectNear(&gr, f, cat, x, y, r); !slices.Equal(got, want) {
				t.Fatalf("step %d cat %d (%d,%d) r%d: got %v want %v", step, cat, x, y, r, got, want)
			}
		}
	}
}

// TestCategoryStopsAndEdges: fn returning false stops; out-of-range ranks
// and negative radii answer nothing.
func TestCategoryStopsAndEdges(t *testing.T) {
	f := newFakeItems(16, 16)
	for i := 1; i <= 5; i++ {
		f.add(entity.EntityID(i), item.Stack{Kind: item.Wood, Qty: 1, X: i, Y: 1})
	}
	var gr Ground
	wood := CategoryOf(item.Wood)
	n := 0
	gr.Category(f, wood, func(entity.EntityID) bool { n++; return n < 2 })
	if n != 2 {
		t.Fatalf("Category stop: %d calls", n)
	}
	n = 0
	gr.NearCategory(f, wood, 3, 1, 5, func(entity.EntityID) bool { n++; return n < 3 })
	if n != 3 {
		t.Fatalf("NearCategory stop: %d calls", n)
	}
	for _, cat := range []int{-1, catRanks, 99} {
		if got := collectNear(&gr, f, cat, 3, 1, 5); len(got) != 0 {
			t.Fatalf("cat %d: %v", cat, got)
		}
		if got := collectCat(&gr, f, cat); len(got) != 0 {
			t.Fatalf("cat %d: %v", cat, got)
		}
	}
	if got := collectNear(&gr, f, wood, 3, 1, -1); len(got) != 0 {
		t.Fatalf("r<0: %v", got)
	}
	empty := newFakeItems(0, 0)
	if got := collectNear(&gr, empty, wood, 0, 0, 3); len(got) != 0 {
		t.Fatalf("empty map: %v", got)
	}
}

// TestCategoryBuildsOnlyOnChange: C3.
func TestCategoryBuildsOnlyOnChange(t *testing.T) {
	c := &countItems{fakeItems: newFakeItems(16, 16)}
	c.check = false
	for i := 1; i <= 20; i++ {
		c.add(entity.EntityID(i), item.Stack{Kind: catKinds[i%len(catKinds)], Qty: 1, X: i % 16, Y: i / 2})
	}
	var gr Ground
	wood := CategoryOf(item.Wood)
	gr.Category(c, wood, func(entity.EntityID) bool { return true })
	b, calls := gr.CategoryBuilds(), c.calls
	for i := 0; i < 100; i++ {
		gr.Category(c, wood, func(entity.EntityID) bool { return true })
		gr.NearCategory(c, wood, 4, 4, 6, func(entity.EntityID) bool { return true })
	}
	if c.calls != calls || gr.CategoryBuilds() != b {
		t.Fatalf("rebuilt: calls %d->%d builds %d->%d", calls, c.calls, b, gr.CategoryBuilds())
	}
	for i := 0; i < 50; i++ {
		gr.Loose(c, i%16, i/4)
	}
	if gr.CategoryBuilds() != b {
		t.Fatalf("Loose built the category lists: %d -> %d", b, gr.CategoryBuilds())
	}
	gr.Moved()
	gr.Category(c, wood, func(entity.EntityID) bool { return true })
	if gr.CategoryBuilds() != b+1 {
		t.Fatalf("no rebuild after Moved: %d", gr.CategoryBuilds())
	}
	c.w = 20 // a map resize
	gr.Category(c, wood, func(entity.EntityID) bool { return true })
	if gr.CategoryBuilds() != b+2 {
		t.Fatalf("no rebuild after resize: %d", gr.CategoryBuilds())
	}
}

// TestCategorySelfCheckPanics: C4.
func TestCategorySelfCheckPanics(t *testing.T) {
	setup := func() (*fakeItems, *Ground) {
		f := newFakeItems(16, 16)
		f.add(1, item.Stack{Kind: item.Wood, Qty: 1, X: 2, Y: 2})
		f.add(2, item.Stack{Kind: item.Wood, Qty: 1, X: 3, Y: 3})
		gr := &Ground{}
		collectCat(gr, f, CategoryOf(item.Wood)) // build
		return f, gr
	}
	mustPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s: no panic", name)
			}
		}()
		fn()
	}
	f, gr := setup()
	f.stacks[1].Kind = item.Components // no Moved
	mustPanic("Category kind", func() { collectCat(gr, f, CategoryOf(item.Components)) })
	f, gr = setup()
	f.stacks[2].Kind = item.Components
	mustPanic("NearCategory kind", func() { collectNear(gr, f, CategoryOf(item.Components), 3, 3, 1) })
	f, gr = setup()
	f.stacks[1].X = 14 // moved out of range without Moved
	mustPanic("NearCategory pos", func() { collectNear(gr, f, CategoryOf(item.Wood), 14, 2, 0) })
	f.check = false
	collectCat(gr, f, CategoryOf(item.Wood)) // no panic when the check is off
}

// TestCategoryOfMatchesRank: C5.
func TestCategoryOfMatchesRank(t *testing.T) {
	if catRanks != len(item.Categories())+1 {
		t.Fatalf("catRanks %d, categories %d", catRanks, len(item.Categories()))
	}
	var c cats
	for k := item.Kind(0); int(k) < item.NumKinds; k++ {
		if got, want := CategoryOf(k), item.CategoryRank(k.Category()); got != want {
			t.Fatalf("%v: %d != %d", k, got, want)
		}
		first, again := c.kindRank(k), c.kindRank(k) // filled, then memoized
		if first != CategoryOf(k) || again != first {
			t.Fatalf("%v: memo disagrees", k)
		}
	}
}
