// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/entity"
)

// collect gathers a fn-style answer.
func collectWithin(ix *Index, h Host, x, y, r int, kinds uint8) []found {
	var out []found
	ix.Within(h, x, y, r, kinds, func(id entity.EntityID, x, y int) { out = append(out, found{id, x, y}) })
	return out
}

func collectRoom(ix *Index, h Host, rm Rooms, room int, kinds uint8) []found {
	var out []found
	ix.InRoom(h, rm, room, kinds, func(id entity.EntityID, x, y int) { out = append(out, found{id, x, y}) })
	return out
}

func collectFoes(ix *Index, h Host, fo Foes, x, y, r int, kinds uint8) []found {
	var out []found
	ix.NearFoes(h, fo, x, y, r, kinds, func(id entity.EntityID, x, y int) bool {
		out = append(out, found{id, x, y})
		return true
	})
	slices.SortFunc(out, func(a, b found) int { return int(a.id) - int(b.id) })
	return out
}

// queryAll compares every query with its oracle at a few random points.
func queryAll(t *testing.T, rng *rand.Rand, ix *Index, f *fakeHost, rm *fakeRooms, fo *fakeFoes, tag string) {
	t.Helper()
	keep := func(id entity.EntityID, _, _ int) bool { return id%3 != 0 }
	keepAt := func(id entity.EntityID) bool { return id%2 == 0 }
	for q := range 6 {
		x, y, r := rng.IntN(f.w), rng.IntN(f.h), rng.IntN(12)
		kinds := uint8(1 + rng.IntN(int(All)))
		where := fmt.Sprintf("%s q%d (%d,%d) r%d kinds %b", tag, q, x, y, r, kinds)
		for _, k := range []func(entity.EntityID, int, int) bool{nil, keep} {
			id, bx, by, ok := ix.Nearest(f, x, y, r, kinds, k)
			if want := oracleNearest(f, x, y, r, kinds, k); (found{id, bx, by}) != want || ok != (want.id != 0) {
				t.Fatalf("%s: Nearest %v %v, scan %v", where, found{id, bx, by}, ok, want)
			}
		}
		if got, want := ix.Any(f, x, y, r, kinds, keep), oracleNearest(f, x, y, r, kinds, keep).id != 0; got != want {
			t.Fatalf("%s: Any %v, scan %v", where, got, want)
		}
		if got, want := collectWithin(ix, f, x, y, r, kinds), oracleWithin(f, x, y, r, kinds); !slices.Equal(got, want) {
			t.Fatalf("%s: Within %v, scan %v", where, got, want)
		}
		for _, k := range []func(entity.EntityID) bool{nil, keepAt} {
			if got, want := ix.At(f, x, y, kinds, k), oracleAt(f, x, y, kinds, k); got != want {
				t.Fatalf("%s: At %d, scan %d", where, got, want)
			}
		}
		room := rm.RoomAt(x, y)
		if got, want := collectRoom(ix, f, rm, room, kinds), oracleInRoom(f, rm, room, kinds); !slices.Equal(got, want) {
			t.Fatalf("%s: InRoom(%d) %v, scan %v", where, room, got, want)
		}
		if got, want := collectFoes(ix, f, fo, x, y, r, kinds), oracleFoesNear(f, fo, x, y, r, kinds); !slices.Equal(got, want) {
			t.Fatalf("%s: NearFoes %v, scan %v", where, got, want)
		}
		if got, want := ix.FoeIDs(f, fo), oracleFoeIDs(f, fo); !slices.Equal(got, want) {
			t.Fatalf("%s: FoeIDs %v, scan %v", where, got, want)
		}
	}
	// At on a creature's own tile (most random points hold nobody).
	for _, ids := range f.lists {
		for _, id := range ids {
			if p, ok := f.pos[id]; ok {
				if got, want := ix.At(f, p[0], p[1], All, nil), oracleAt(f, p[0], p[1], All, nil); got != want {
					t.Fatalf("%s: At(%v) %d, scan %d", tag, p, got, want)
				}
			}
		}
	}
}

// TestIndexMatchesScan (C1): on random worlds, before and after one-tile
// moves inside a tick, and across ticks, every query equals a list scan,
// ties included; half the seeds run with the self-check on.
func TestIndexMatchesScan(t *testing.T) {
	t.Parallel()
	for seed := range uint64(600) {
		rng := rand.New(rand.NewPCG(seed, 40))
		f := randomWorld(rng, 8+rng.IntN(50), 8+rng.IntN(50), 1+rng.IntN(30))
		f.check = seed%2 == 0
		rm := &fakeRooms{h: f}
		fo := &fakeFoes{cand: map[entity.EntityID]bool{}, src: "reg"}
		for _, id := range f.lists[2] {
			fo.cand[id] = rng.IntN(3) == 0
		}
		var ix Index
		tag := fmt.Sprintf("seed %d", seed)
		queryAll(t, rng, &ix, f, rm, fo, tag)
		step(rng, f) // same tick: the grids keep their slack
		rm.key[0]++  // positions moved
		queryAll(t, rng, &ix, f, rm, fo, tag+" moved")
		f.now++
		step(rng, f)
		rm.key[0]++
		queryAll(t, rng, &ix, f, rm, fo, tag+" next tick")
	}
}

// TestKindsMatchList: an entry's kind and Ord follow the input lists.
func TestKindsMatchList(t *testing.T) {
	t.Parallel()
	f := &fakeHost{pos: map[entity.EntityID][2]int{1: {1, 1}, 2: {1, 1}, 3: {1, 1}}, w: 16, h: 16, now: 1}
	f.lists = [3][]entity.EntityID{{3}, {1}, {2}}
	var ix Index
	var got []Entry
	ix.Grid(f).Each(1, 1, 0, func(e Entry) bool { got = append(got, e); return true })
	want := []Entry{{3, Pawn, 0}, {1, Raider, 1}, {2, Animal, 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("grid entries %v, want %v", got, want)
	}
	if All != Pawn|Raider|Animal || Pawn != 1 || Raider != 2 || Animal != 4 {
		t.Fatalf("kind bits %d %d %d %d", Pawn, Raider, Animal, All)
	}
}

// TestAtFirstInListOrder: two creatures on one tile, the first listed wins
// whatever their ids; keep skips to the next.
func TestAtFirstInListOrder(t *testing.T) {
	t.Parallel()
	f := &fakeHost{pos: map[entity.EntityID][2]int{9: {8, 8}, 4: {8, 8}, 5: {7, 8}}, w: 32, h: 32, now: 1, check: true}
	f.lists = [3][]entity.EntityID{nil, {9, 4, 5}, nil}
	var ix Index
	if got := ix.At(f, 8, 8, Raider, nil); got != 9 {
		t.Fatalf("At = %d, want 9 (first in list)", got)
	}
	if got := ix.At(f, 8, 8, Raider, func(id entity.EntityID) bool { return id != 9 }); got != 4 {
		t.Fatalf("At with keep = %d, want 4", got)
	}
	if got := ix.At(f, 8, 8, Pawn, nil); got != 0 {
		t.Fatalf("At(Pawn) = %d, want 0", got)
	}
	f.pos[5] = [2]int{8, 8} // stepped onto the tile after the build (same tick)
	f.pos[9] = [2]int{9, 8} // and the first one stepped off
	if got := ix.At(f, 8, 8, Raider, nil); got != 4 {
		t.Fatalf("At after moves = %d, want 4", got)
	}
}
