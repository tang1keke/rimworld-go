// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package craft

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/entity"
)

// TestS1BillReadyIsWhatAssignDoes asks on random benches and then hands the
// work out.
func TestS1BillReadyIsWhatAssignDoes(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(7, 8))
	mask := work.Mask(0).Set(work.Cook, true).Set(work.Craft, true)
	seen := map[bool]int{}
	for range 400 {
		f := newFake()
		c := New(f)
		for bid := entity.EntityID(10); bid < 12; bid++ {
			kind, bill := construction.Workbench, recipe.Bill{Recipe: recipe.Club, Mode: recipe.DoCount, Target: r.IntN(3)}
			if r.IntN(2) == 0 {
				kind, bill.Recipe = construction.Stove, recipe.SimpleMeal
			}
			f.build(bid, kind, 5*int(bid), 5)
			b := f.bldgs[bid]
			b.Forbidden, b.Deconstruct = r.IntN(4) == 0, r.IntN(6) == 0
			f.bldgs[bid] = b
			c.Bills.Set(bid, []recipe.Bill{bill})
			if r.IntN(5) == 0 {
				f.claims[bid] = 99
			}
			if r.IntN(5) == 0 {
				f.postp[[2]entity.EntityID{pawn, bid}] = true
			}
		}
		for i, k := range []item.Kind{item.Wood, item.Berries} {
			f.put(entity.EntityID(50+i), item.Stack{Kind: k, Qty: r.IntN(3) * 40, X: 8, Y: 8, Forbidden: r.IntN(4) == 0})
		}
		bills := map[entity.EntityID][]recipe.Bill{10: slices.Clone(c.Bills.list[10]), 11: slices.Clone(c.Bills.list[11])}
		ready := S1BillReady(c.Shop, func(id, bench entity.EntityID) bool { return f.postp[[2]entity.EntityID{id, bench}] })
		said := ready(pawn, mask)
		if again := ready(pawn, mask); again != said {
			t.Fatal("the second answer differs")
		}
		for bid, rows := range bills {
			if !reflect.DeepEqual(rows, c.Bills.list[bid]) {
				t.Fatal("the question changed a bill")
			}
		}
		if len(f.jobs) != 0 || len(f.msgs) != 0 {
			t.Fatal("the question sent somebody")
		}
		if did := c.Shop.Assign(pawn, mask); did != said {
			t.Fatalf("said %v, the shop did %v", said, did)
		}
		seen[said]++
	}
	if seen[true] < 40 || seen[false] < 40 {
		t.Fatalf("answers %v", seen)
	}
}
