// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"rimworld-go/internal/domain/sim/entity"
)

func smallWorld() (*fakeHost, *fakeRooms, *fakeFoes) {
	f := &fakeHost{pos: map[entity.EntityID][2]int{}, w: 40, h: 40, now: 5}
	f.lists = [3][]entity.EntityID{{1, 2}, {3}, {4, 5, 6}}
	for i, id := range []entity.EntityID{1, 2, 3, 4, 5, 6} {
		f.pos[id] = [2]int{3 + 2*i, 4}
	}
	return f, &fakeRooms{h: f}, &fakeFoes{cand: map[entity.EntityID]bool{5: true}, src: "reg", ver: 1}
}

func queryEvery(ix *Index, f *fakeHost, rm *fakeRooms, fo *fakeFoes) {
	ix.Nearest(f, 5, 4, 6, All, nil)
	ix.Within(f, 5, 4, 6, All, func(entity.EntityID, int, int) {})
	ix.At(f, 5, 4, All, nil)
	ix.InRoom(f, rm, 0, All, func(entity.EntityID, int, int) {})
	ix.NearFoes(f, fo, 5, 4, 6, All, func(entity.EntityID, int, int) bool { return true })
	ix.FoeIDs(f, fo)
	ix.Grid(f)
}

// TestBuildKeys (C2): each part rebuilds only when its own key moves.
func TestBuildKeys(t *testing.T) {
	t.Parallel()
	f, rm, fo := smallWorld()
	var ix Index
	want := func(step string, grid, foes, rooms, foeGrid uint64) {
		t.Helper()
		g, fs, r := ix.Builds()
		if g != grid || fs != foes || r != rooms || ix.foes.gridBuilds != foeGrid {
			t.Fatalf("%s: builds grid %d foes %d rooms %d foe grid %d, want %d %d %d %d", step, g, fs, r, ix.foes.gridBuilds, grid, foes, rooms, foeGrid)
		}
	}
	want("none yet", 0, 0, 0, 0)
	for range 5 {
		queryEvery(&ix, f, rm, fo)
	}
	want("many queries in one tick", 1, 1, 1, 1)
	f.now++
	queryEvery(&ix, f, rm, fo)
	want("tick alone", 2, 1, 1, 2)
	fo.ver++
	queryEvery(&ix, f, rm, fo)
	want("threat version", 2, 2, 1, 3)
	fo.src = "loaded registry"
	queryEvery(&ix, f, rm, fo)
	want("registry identity", 2, 3, 1, 4)
	rm.key[1]++
	queryEvery(&ix, f, rm, fo)
	want("room key", 2, 3, 2, 4)
	f.lists[2] = append(f.lists[2], 7)
	queryEvery(&ix, f, rm, fo)
	want("creature count", 3, 4, 3, 5)
	f.lists[0] = append(f.lists[0], 8) // a pawn: not in the candidate list's key
	queryEvery(&ix, f, rm, fo)
	want("pawn count", 4, 4, 4, 6)
	ix.Invalidate()
	queryEvery(&ix, f, rm, fo)
	want("invalidate", 5, 5, 5, 7)
	for range 3 {
		f.now++
		ix.FoeIDs(f, fo)
	}
	want("ticks with FoeIDs only", 5, 5, 5, 7)
}

// TestFrozenAnswersFromScan (C3): while a path stage runs, a stale part
// is not rebuilt; the answers equal the scan and Builds does not move.
func TestFrozenAnswersFromScan(t *testing.T) {
	t.Parallel()
	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 3))
		f := randomWorld(rng, 30, 30, 20)
		rm := &fakeRooms{h: f}
		fo := &fakeFoes{cand: map[entity.EntityID]bool{}, src: "reg"}
		for _, id := range f.lists[2] {
			fo.cand[id] = rng.IntN(2) == 0
		}
		var ix Index
		queryEvery(&ix, f, rm, fo)
		g0, f0, r0 := ix.Builds()
		fg0 := ix.foes.gridBuilds
		grid0 := gridEntries(&ix.grid.g) // a deep copy: a shallow Grid copy shares its backing arrays
		f.now++
		for _, id := range f.lists[2] { // move far: a stale grid would miss them
			f.pos[id] = [2]int{rng.IntN(30), rng.IntN(30)}
		}
		if len(f.lists[2]) > 0 { // a new candidate the stale list lacks
			fo.cand[f.lists[2][0]] = true
		}
		fo.ver++
		rm.key[0]++
		f.frozen = true
		queryAll(t, rng, &ix, f, rm, fo, "frozen")
		if g, fs, r := ix.Builds(); g != g0 || fs != f0 || r != r0 || ix.foes.gridBuilds != fg0 {
			t.Fatalf("seed %d: frozen queries rebuilt (%d %d %d -> %d %d %d)", seed, g0, f0, r0, g, fs, r)
		}
		if gr := ix.Grid(f); gr == &ix.grid.g {
			t.Fatalf("seed %d: frozen Grid returned the stale grid", seed)
		}
		if !slices.Equal(grid0, gridEntries(&ix.grid.g)) {
			t.Fatalf("seed %d: frozen Grid wrote the index", seed)
		}
		f.frozen = false
		queryAll(t, rng, &ix, f, rm, fo, "thawed")
	}
}

// gridEntries is a fresh copy of every entry the grid holds.
func gridEntries(g interface {
	Each(x, y, r int, fn func(Entry) bool)
}) []Entry {
	var out []Entry
	g.Each(0, 0, 1<<20, func(e Entry) bool { out = append(out, e); return true })
	return out
}

// mustPanic runs fn and returns its panic message ("" when none).
func mustPanic(fn func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg, _ = r.(string)
			if msg == "" {
				msg = "panic"
			}
		}
	}()
	fn()
	return ""
}

// TestSelfCheckCatchesStaleIndex: the self-check panics when the index
// misses what the scan sees, and allows a stale foe candidate.
func TestSelfCheckCatchesStaleIndex(t *testing.T) {
	t.Parallel()
	f, rm, fo := smallWorld()
	f.check = true
	var ix Index
	queryEvery(&ix, f, rm, fo)
	f.pos[2] = [2]int{30, 30} // teleported within the tick: the grid misses it
	if msg := mustPanic(func() { ix.Nearest(f, 30, 30, 2, All, nil) }); !strings.Contains(msg, "Nearest") {
		t.Fatalf("Nearest: panic %q", msg)
	}
	if msg := mustPanic(func() { ix.Within(f, 30, 30, 2, All, func(entity.EntityID, int, int) {}) }); !strings.Contains(msg, "Within") {
		t.Fatalf("Within: panic %q", msg)
	}
	if msg := mustPanic(func() { ix.At(f, 30, 30, All, nil) }); !strings.Contains(msg, "At") {
		t.Fatalf("At: panic %q", msg)
	}
	f.pos[3] = [2]int{31, 30} // the raider
	if msg := mustPanic(func() { ix.NearFoes(f, fo, 30, 30, 2, All, func(entity.EntityID, int, int) bool { return true }) }); !strings.Contains(msg, "NearFoes") {
		t.Fatalf("NearFoes: panic %q", msg)
	}
	f.pos[2], f.pos[3] = [2]int{5, 4}, [2]int{7, 4}
	ix.Invalidate()
	ix.InRoom(f, rm, 0, All, func(entity.EntityID, int, int) {})
	f.pos[1] = [2]int{15, 4} // into room 1 with no room-key move
	if msg := mustPanic(func() { ix.InRoom(f, rm, 1, All, func(entity.EntityID, int, int) {}) }); !strings.Contains(msg, "InRoom") {
		t.Fatalf("InRoom: panic %q", msg)
	}
	ix.FoeIDs(f, fo)
	fo.cand[5] = false // expired with no write: a stale extra is allowed
	if msg := mustPanic(func() { ix.FoeIDs(f, fo) }); msg != "" {
		t.Fatalf("stale extra candidate panicked: %q", msg)
	}
	fo.cand[6] = true // became a candidate without a version move
	if msg := mustPanic(func() { ix.FoeIDs(f, fo) }); !strings.Contains(msg, "FoeIDs") {
		t.Fatalf("missing candidate: panic %q", msg)
	}
}

// TestSteadyStateAllocs (C9): the room path and the point queries
// allocate nothing once built.
func TestSteadyStateAllocs(t *testing.T) {
	f, rm, fo := smallWorld()
	var ix Index
	queryEvery(&ix, f, rm, fo)
	var best entity.EntityID
	visit := func(id entity.EntityID, _, _ int) {
		if id > best {
			best = id
		}
	}
	keep := func(entity.EntityID, int, int) bool { return true }
	cases := map[string]func(){
		"InRoom":   func() { ix.InRoom(f, rm, 0, Pawn|Raider, visit) },
		"Nearest":  func() { ix.Nearest(f, 5, 4, 6, All, keep) },
		"At":       func() { ix.At(f, 5, 4, All, nil) },
		"Within":   func() { ix.Within(f, 5, 4, 6, All, visit) },
		"FoeIDs":   func() { ix.FoeIDs(f, fo) },
		"NearFoes": func() { ix.NearFoes(f, fo, 5, 4, 6, All, func(entity.EntityID, int, int) bool { return true }) },
	}
	for _, name := range []string{"InRoom", "Nearest", "At", "Within", "FoeIDs", "NearFoes"} {
		if n := testing.AllocsPerRun(50, cases[name]); n != 0 {
			t.Errorf("%s allocates %.1f per call", name, n)
		}
	}
}
