// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"math/rand/v2"
	"slices"

	"rimworld-go/internal/domain/sim/entity"
)

// fakeHost is an in-memory Host: three id lists, a position per id.
type fakeHost struct {
	lists         [3][]entity.EntityID
	pos           map[entity.EntityID][2]int
	w, h          int
	now           uint64
	check, frozen bool
}

func (f *fakeHost) Lists() (pawns, raiders, animals []entity.EntityID) {
	return f.lists[0], f.lists[1], f.lists[2]
}
func (f *fakeHost) Pos(id entity.EntityID) (int, int, bool) {
	p, ok := f.pos[id]
	return p[0], p[1], ok
}
func (f *fakeHost) MapSize() (int, int) { return f.w, f.h }
func (f *fakeHost) Now() uint64         { return f.now }
func (f *fakeHost) SelfCheck() bool     { return f.check }
func (f *fakeHost) Frozen() bool        { return f.frozen }

// fakeRooms: 10-tile-wide rooms split by wall columns (x%10 == 0), the
// lower half of the map outdoors.
type fakeRooms struct {
	h   *fakeHost
	key [3]uint64
}

func (r *fakeRooms) RoomAt(x, y int) int {
	switch {
	case x < 0 || y < 0 || x >= r.h.w || y >= r.h.h || y >= r.h.h/2:
		return -1 // outdoors
	case x%10 == 0:
		return -2 // wall
	}
	return x / 10
}
func (r *fakeRooms) RoomCount() int     { return (r.h.w + 9) / 10 }
func (r *fakeRooms) RoomKey() [3]uint64 { return r.key }

// fakeFoes: a candidate set and its key.
type fakeFoes struct {
	cand map[entity.EntityID]bool
	src  any
	ver  uint64
}

func (f *fakeFoes) FoeKey() (any, uint64)             { return f.src, f.ver }
func (f *fakeFoes) Candidate(id entity.EntityID) bool { return f.cand[id] }

// randomWorld fills a w x h world with up to n creatures in each list
// (ids unique and shuffled, some with no tile, many sharing tiles).
func randomWorld(rng *rand.Rand, w, h, n int) *fakeHost {
	f := &fakeHost{pos: map[entity.EntityID][2]int{}, w: w, h: h, now: 1}
	next := entity.EntityID(1)
	var ids []entity.EntityID
	for range 3 * rng.IntN(n+1) {
		ids = append(ids, next)
		next++
	}
	rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	for _, id := range ids {
		k := rng.IntN(3)
		f.lists[k] = append(f.lists[k], id)
		if rng.IntN(12) != 0 {
			f.pos[id] = [2]int{rng.IntN(w), rng.IntN(h)}
		}
	}
	return f
}

// step moves every creature at most one tile (within a tick: the index
// keeps its one-ring slack).
func step(rng *rand.Rand, f *fakeHost) {
	for _, ids := range f.lists {
		for _, id := range ids {
			if p, ok := f.pos[id]; ok && rng.IntN(3) == 0 {
				p[0] = min(max(p[0]+rng.IntN(3)-1, 0), f.w-1)
				p[1] = min(max(p[1]+rng.IntN(3)-1, 0), f.h-1)
				f.pos[id] = p
			}
		}
	}
}

// The oracles below are plain scans of the lists (the code the index
// replaced), written independently of the index.

type found struct {
	id   entity.EntityID
	x, y int
}

func cheb(ax, ay, bx, by int) int {
	return max(ax-bx, bx-ax, ay-by, by-ay)
}

func oracleNearest(f *fakeHost, x, y, r int, kinds uint8, keep func(entity.EntityID, int, int) bool) found {
	best, bestD := found{}, r+1
	for k, ids := range f.lists {
		if kinds&(Pawn<<k) == 0 {
			continue
		}
		for _, id := range ids {
			p, ok := f.pos[id]
			if !ok {
				continue
			}
			d := cheb(x, y, p[0], p[1])
			if d > r || d > bestD || d == bestD && id > best.id || keep != nil && !keep(id, p[0], p[1]) {
				continue
			}
			best, bestD = found{id, p[0], p[1]}, d
		}
	}
	return best
}

func oracleWithin(f *fakeHost, x, y, r int, kinds uint8) []found {
	var out []found
	for k, ids := range f.lists {
		for _, id := range ids {
			if p, ok := f.pos[id]; ok && kinds&(Pawn<<k) != 0 && cheb(x, y, p[0], p[1]) <= r {
				out = append(out, found{id, p[0], p[1]})
			}
		}
	}
	slices.SortFunc(out, func(a, b found) int { return int(a.id) - int(b.id) })
	return out
}

func oracleAt(f *fakeHost, x, y int, kinds uint8, keep func(entity.EntityID) bool) entity.EntityID {
	for k, ids := range f.lists {
		for _, id := range ids {
			if p, ok := f.pos[id]; ok && kinds&(Pawn<<k) != 0 && p == [2]int{x, y} && (keep == nil || keep(id)) {
				return id
			}
		}
	}
	return 0
}

func oracleInRoom(f *fakeHost, rm Rooms, room int, kinds uint8) []found {
	var out []found
	for k, ids := range f.lists {
		for _, id := range ids {
			if p, ok := f.pos[id]; ok && kinds&(Pawn<<k) != 0 && rm.RoomAt(p[0], p[1]) == room {
				out = append(out, found{id, p[0], p[1]})
			}
		}
	}
	return out
}

func oracleFoesNear(f *fakeHost, fo *fakeFoes, x, y, r int, kinds uint8) []found {
	var out []found
	for k, ids := range f.lists[1:] {
		for _, id := range ids {
			kind := Raider << k
			if p, ok := f.pos[id]; ok && kinds&kind != 0 && (kind == Raider || fo.cand[id]) && cheb(x, y, p[0], p[1]) <= r {
				out = append(out, found{id, p[0], p[1]})
			}
		}
	}
	slices.SortFunc(out, func(a, b found) int { return int(a.id) - int(b.id) })
	return out
}

func oracleFoeIDs(f *fakeHost, fo *fakeFoes) []entity.EntityID {
	var out []entity.EntityID
	for _, id := range f.lists[2] {
		if fo.cand[id] {
			out = append(out, id)
		}
	}
	return out
}
