// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/crowd"
	"rimworld-go/internal/application/game/spatial"
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/sim/entity"
)

// Creature and food indexes (SIM-024): the creature index is package crowd
// (its doc). The food index is a bucket grid of loose items and plants,
// rebuilt from the lists on the first food search of a tick.

// Creature kinds in the index (crowd's: a colonist, a raider or visitor,
// an animal; a query asks for a mask of them).
const ckPawn, ckRaider, ckAnimal, ckAll = crowd.Pawn, crowd.Raider, crowd.Animal, crowd.All

// creatureCount is how many creatures the lists hold now.
func (g *Game) creatureCount() int { return len(g.pawnIDs) + len(g.raiderIDs) + len(g.animalIDs) }

// invalidateCreatures drops the creature index (a creature appeared or a
// visit group changed mid-tick).
func (g *Game) invalidateCreatures() { g.wl.idx.Invalidate() }

// nearestWhere is the creature of a kind in kinds nearest to (x, y) within
// Chebyshev radius r that keep accepts, with its position; ties go to the
// lower id.
func (g *Game) nearestWhere(x, y, r int, kinds uint8, keep func(id entity.EntityID, p Position) bool) (entity.EntityID, Position, bool) {
	var k func(entity.EntityID, int, int) bool
	if keep != nil {
		k = func(id entity.EntityID, x, y int) bool { return keep(id, Position{X: x, Y: y}) }
	}
	id, px, py, ok := g.wl.idx.Nearest(crowdHost{g}, x, y, r, kinds, k)
	return id, Position{X: px, Y: py}, ok
}

// within calls fn, in ascending id order, for every creature of a kind in
// kinds within Chebyshev radius r of (x, y).
func (g *Game) within(x, y, r int, kinds uint8, fn func(id entity.EntityID, p Position)) {
	g.wl.idx.Within(crowdHost{g}, x, y, r, kinds, func(id entity.EntityID, x, y int) { fn(id, Position{X: x, Y: y}) })
}

// foodIndex is the per-tick grid of loose items and plants food searches
// look in.
type foodIndex struct {
	items  spatial.Grid[entity.EntityID]
	plants spatial.Grid[entity.EntityID]
	ok     bool
	at     uint64
	ni, np int
	builds uint64 // rebuilds so far (tests)
	// the plant grid's own key (plants never move: see food)
	plantsOK       bool
	plantGen       uint64
	plantSrc       any
	plantW, plantH int
}

// food is the food index, rebuilt once per tick (and when an item or plant
// list changed size) on first use.
func (g *Game) food() *foodIndex {
	fx := &g.wl.food
	if fx.ok && fx.at == uint64(g.clock.Now()) && fx.ni == len(g.itemIDs) && fx.np == len(g.plantIDs) {
		return fx
	}
	w, h := g.grid.Width(), g.grid.Height()
	fx.items.Reset(w, h)
	fx.items.Begin(len(g.itemIDs))
	for i, id := range g.itemIDs {
		bi := -1
		if st, ok := g.stacks.Get(id); ok && st.Carrier == 0 {
			bi = fx.items.Bucket(st.X, st.Y)
		}
		fx.items.Add(i, bi)
	}
	fx.items.Seal()
	for i, id := range g.itemIDs {
		fx.items.Put(i, id)
	}
	// Plants never move: the plant grid is rebuilt only when the plant
	// list changed since (or the store was replaced: Load), which is the
	// grid a rebuild would make anyway.
	if !fx.plantsOK || fx.plantGen != g.idx.jobs.plantGen || fx.plantSrc != g.plants || fx.plantW != w || fx.plantH != h {
		g.fillFoodPlants(&fx.plants, w, h)
		fx.plantsOK, fx.plantGen, fx.plantSrc, fx.plantW, fx.plantH = true, g.idx.jobs.plantGen, g.plants, w, h
	} else if checkIndex(g) {
		var fresh spatial.Grid[entity.EntityID]
		g.fillFoodPlants(&fresh, w, h)
		if !spatial.Same(&fresh, &fx.plants) {
			panic("food index: the plant list changed without plantsChanged")
		}
	}
	fx.ok, fx.at, fx.ni, fx.np = true, uint64(g.clock.Now()), len(g.itemIDs), len(g.plantIDs)
	fx.builds++
	return fx
}

// fillFoodPlants buckets every plant, in list order.
func (g *Game) fillFoodPlants(b *spatial.Grid[entity.EntityID], w, h int) {
	b.Reset(w, h)
	b.Begin(len(g.plantIDs))
	for i, id := range g.plantIDs {
		bi := -1
		if p, ok := g.plants.Get(id); ok {
			bi = b.Bucket(p.X, p.Y)
		}
		b.Add(i, bi)
	}
	b.Seal()
	for i, id := range g.plantIDs {
		b.Put(i, id)
	}
}

// crowd's roles (40.4): the creature lists, the room map and the foe rule
// (the queries passing them check they implement crowd.Host, Rooms, Foes).
type crowdHost struct{ g *Game }
type crowdRooms struct{ g *Game }
type crowdFoes struct{ g *Game }

func (h crowdHost) Lists() (pawns, raiders, animals []entity.EntityID) {
	return h.g.pawnIDs, h.g.raiderIDs, h.g.animalIDs
}
func (h crowdHost) Pos(id entity.EntityID) (x, y int, ok bool) {
	p, ok := h.g.positions.Get(id)
	return p.X, p.Y, ok
}
func (h crowdHost) MapSize() (w, h2 int) { return h.g.grid.Width(), h.g.grid.Height() }
func (h crowdHost) Now() uint64          { return uint64(h.g.clock.Now()) }
func (h crowdHost) SelfCheck() bool      { return checkIndex(h.g) }
func (h crowdHost) Frozen() bool         { return pathsFrozen(h.g) }

func (r crowdRooms) RoomAt(x, y int) int { return r.g.roomAt(x, y) }
func (r crowdRooms) RoomCount() int      { r.g.ensureRooms(); return len(r.g.rooms) }

// RoomKey is (positions, room map, grid) versions. The room map moves
// whenever a room id changes: ensureRooms replaces roomGrid then (copy on
// write), and the old grid is held so its address cannot come back. A
// frozen path stage writes nothing: the last key stands.
func (r crowdRooms) RoomKey() [3]uint64 {
	g := r.g
	if s := &g.wl.rooms; !pathsFrozen(g) {
		if g.ensureRooms(); len(s.grid) != len(g.roomGrid) || len(s.grid) > 0 && &s.grid[0] != &g.roomGrid[0] {
			s.grid, s.gen = g.roomGrid, s.gen+1
		}
	}
	return [3]uint64{g.positions.Ver(), g.wl.rooms.gen, g.grid.Version()}
}

// roomSeen is the room grid crowdRooms last keyed (derived, never saved).
type roomSeen struct {
	grid []int
	gen  uint64
}

func (f crowdFoes) FoeKey() (src any, ver uint64) { return f.g.animals, f.g.animals.ThreatVer() }

// Candidate is the foe rule, a superset of hostile, Enraged, foe and
// foeID/PackEnemy: attacking someone, enraged now, a hidden-faction
// species, or a pack animal of any visit group (dead, tame and departed
// ones included; callers re-check).
func (f crowdFoes) Candidate(id entity.EntityID) bool {
	a := f.g.animals.Ref(id)
	if a == nil {
		return false
	}
	if _, hidden := faction.Creature(a.Species); hidden || a.Mode == animal.Attack && a.Target != 0 || a.Manhunter > uint64(f.g.clock.Now()) {
		return true
	}
	if f.g.worldSt == nil { // no world: no visit groups (as PackEnemy)
		return false
	}
	for _, gr := range f.g.worldSt.visitGroups {
		for _, m := range gr.Members {
			if m.ID == id && m.Role == visit.RolePackAnimal {
				return true
			}
		}
	}
	return false
}
