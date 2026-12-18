// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"strconv"
	"testing"

	"rimworld-go/internal/application/game/crowd"
	"rimworld-go/internal/application/game/spatial"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// Query-versus-scan benchmarks for the spatial indexes (40.4). Each runs
// an `index` and a `scan` row, with allocations reported; `cold` rows move
// the index's key once per op. The scans are the HEAD oracles of
// spatial_index_test.go. Compare with
//   go test -run '^$' -bench 'CrowdRebuild|RaiderAt|ThreatActive|FoesNear|InRoom|HasEdible|HaulCands|AutoEngageTick|SocialPartnerTick' ./internal/application/game/

// benchWorld is crowdWorld with the self-check off, scaled to side tiles
// (the external loadFixture cannot be imported by this package's tests).
func benchWorld(b *testing.B, side, raiders, animals int) *Game {
	b.Helper()
	prev := indexSelfCheck
	indexSelfCheck = false
	b.Cleanup(func() { indexSelfCheck = prev })
	g := NewColony(Config{Seed: 7, Width: side, Height: side})
	walledRoom(g, 10, 10, 16, 16)
	g.ensureRooms()
	species := []animal.Species{animal.Deer, animal.Donkey, animal.TimberWolf}
	for i := range raiders {
		crowdRaider(b, g, 8+i%20, 8+i/20)
	}
	for i := range animals {
		crowdAnimal(b, g, species[i%3], 5+i%(side/2), 5+i/(side/2))
	}
	return g
}

func BenchmarkCrowdRebuild(b *testing.B) {
	for _, side := range []int{120, 500} {
		g := benchWorld(b, side, 10, side*5/3)
		h, _, _ := ixHosts(g)
		b.Run(strconv.Itoa(side)+"/index", func(b *testing.B) {
			b.ReportAllocs()
			ix := &crowd.Index{}
			for b.Loop() {
				g.clock.Advance(1) // a new tick: one grid rebuild
				ix.Grid(h)
			}
		})
		b.Run(strconv.Itoa(side)+"/scan", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				g.clock.Advance(1)
				oracleWithin(g, 20, 20, 8, crowd.All) // the scan one query costs
			}
		})
		b.Run(strconv.Itoa(side)+"/oldgrid", func(b *testing.B) { // the pre-crowd rebuild: plain loops, no closures
			b.ReportAllocs()
			var sg spatial.Grid[crowd.Entry]
			lists := [3][]entity.EntityID{g.pawnIDs, g.raiderIDs, g.animalIDs}
			for b.Loop() {
				sg.Reset(g.grid.Width(), g.grid.Height())
				sg.Begin(len(g.pawnIDs) + len(g.raiderIDs) + len(g.animalIDs))
				i := 0
				for _, ids := range lists {
					for _, id := range ids {
						bk := -1
						if p, ok := g.positions.Get(id); ok {
							bk = sg.Bucket(p.X, p.Y)
						}
						sg.Add(i, bk)
						i++
					}
				}
				sg.Seal()
				i = 0
				for k, ids := range lists {
					for _, id := range ids {
						sg.Put(i, crowd.Entry{ID: id, Kind: crowd.Pawn << k, Ord: int32(i)})
						i++
					}
				}
			}
		})
	}
}

func BenchmarkRaiderAt(b *testing.B) {
	g := benchWorld(b, 120, 10, 200)
	h, _, _ := ixHosts(g)
	ix := &crowd.Index{}
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			x, y := 8+i%20, 8+i/20%2
			if ix.At(h, x, y, crowd.Raider, nil) == 0 {
				ix.At(h, x, y, crowd.Pawn, func(id entity.EntityID) bool { return false })
			}
			i++
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			oracleRaiderAt(g, 8+i%20, 8+i/20%2)
			i++
		}
	})
}

func BenchmarkThreatActive(b *testing.B) {
	g := benchWorld(b, 120, 0, 200) // no raider: the animals decide
	h, _, f := ixHosts(g)
	now := func() uint64 { return uint64(g.clock.Now()) }
	viaIndex := func(ix *crowd.Index) bool {
		for _, id := range ix.FoeIDs(h, f) {
			if foeNow(g, id, now()) {
				return true
			}
		}
		return false
	}
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		ix := &crowd.Index{}
		for b.Loop() {
			viaIndex(ix)
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			oracleThreatActive(g, now())
		}
	})
	flip := func(i int) { // the think loop's write: one Mode change, via Assign
		id := g.animalIDs[i%len(g.animalIDs)]
		s, _ := g.animals.Get(id)
		if s.Mode == animal.Attack {
			s.Mode, s.Target = animal.Wander, 0
		} else {
			s.Mode, s.Target = animal.Attack, g.pawnIDs[0]
		}
		g.animals.Assign(id, g.animals.Ref(id), s)
	}
	b.Run("cold/index", func(b *testing.B) {
		b.ReportAllocs()
		ix := &crowd.Index{}
		i := 0
		for b.Loop() {
			g.clock.Advance(1)
			flip(i)
			viaIndex(ix)
			i++
		}
	})
	b.Run("cold/scan", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			g.clock.Advance(1)
			flip(i)
			oracleThreatActive(g, now())
			i++
		}
	})
}

func BenchmarkFoesNear(b *testing.B) {
	g := benchWorld(b, 120, 10, 200)
	h, _, f := ixHosts(g)
	for i := 0; i < len(g.animalIDs); i += 10 {
		s, _ := g.animals.Get(g.animalIDs[i])
		s.Mode, s.Target = animal.Attack, g.pawnIDs[0]
		g.animals.Assign(g.animalIDs[i], g.animals.Ref(g.animalIDs[i]), s)
	}
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		ix := &crowd.Index{}
		n := 0
		for b.Loop() {
			ix.NearFoes(h, f, 20, 20, 12, crowd.Raider|crowd.Animal, func(entity.EntityID, int, int) bool { n++; return true })
		}
	})
	b.Run("scan", func(b *testing.B) {
		// the same query without the index: the full roster, the same
		// foe-candidate, kind and distance checks, the same callback work.
		b.ReportAllocs()
		n := 0
		visit := func(id entity.EntityID, kind uint8, isFoe bool) {
			if kind&(crowd.Raider|crowd.Animal) == 0 || !isFoe {
				return
			}
			if p, ok := g.positions.Get(id); ok && weapon.Distance(20, 20, p.X, p.Y) <= 12 {
				n++
			}
		}
		for b.Loop() {
			for _, id := range g.raiderIDs {
				visit(id, crowd.Raider, true)
			}
			for _, id := range g.animalIDs {
				visit(id, crowd.Animal, f.Candidate(id))
			}
		}
	})
}

func BenchmarkInRoom(b *testing.B) {
	g := benchWorld(b, 120, 0, 200)
	for i, id := range g.animalIDs {
		if i%4 == 0 {
			g.positions.Set(id, Position{X: 11 + i%5, Y: 11 + i/40%5})
		}
	}
	g.invalidateCreatures()
	h, rm, _ := ixHosts(g)
	room := g.roomAt(12, 12)
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		ix := &crowd.Index{}
		n := 0
		for b.Loop() {
			ix.InRoom(h, rm, room, crowd.Pawn|crowd.Raider|crowd.Animal, func(entity.EntityID, int, int) { n++ })
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			oracleInRoom(g, room, crowd.All)
		}
	})
}

// itemWorld is the colony with 5000 loose stacks, 50 of them food.
func itemWorld(b *testing.B) *Game {
	b.Helper()
	g := benchWorld(b, 120, 0, 0)
	for i := range 5000 {
		k := item.Wood
		if i%100 == 0 {
			k = item.Kind(0)
			for c := range item.Kind(item.CoreKinds) {
				if c.IsFood() {
					k = c
					break
				}
			}
		}
		if _, err := g.SpawnStack(k, 5, i%120, i/120%120); err != nil {
			b.Fatal(err)
		}
	}
	return g
}

func BenchmarkHasEdible(b *testing.B) {
	g := itemWorld(b)
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			edibleVia(g, true)
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			oracleHasEdible(g, true)
		}
	})
	b.Run("cold", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			g.idx.ground.Moved()
			edibleVia(g, true)
		}
	})
}

func BenchmarkHaulCands(b *testing.B) {
	g := itemWorld(b)
	pawn := g.pawnIDs[0]
	b.Run("index", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			viaCategory(g, pawn, item.Wood)
		}
	})
	b.Run("scan", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			oracleHaulCands(g, pawn, item.Wood)
		}
	})
	b.Run("cold", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			g.idx.ground.Moved()
			viaCategory(g, pawn, item.Wood)
		}
	})
}

// BenchmarkAutoEngageTick times a tick's foe searches by 5 drafted pawns:
// the foe grid against the creature grid (nearestWhere) on the same state,
// with one animal Mode write between consecutive pawns.
func BenchmarkAutoEngageTick(b *testing.B) {
	g := benchWorld(b, 120, 10, 200)
	h, _, f := ixHosts(g)
	pawns := g.pawnIDs[:min(5, len(g.pawnIDs))]
	write := func(i int) {
		id := g.animalIDs[i%len(g.animalIDs)]
		s, _ := g.animals.Get(id)
		if s.Mode == animal.Attack {
			s.Mode, s.Target = animal.Wander, 0
		} else {
			s.Mode, s.Target = animal.Attack, pawns[0]
		}
		g.animals.Assign(id, g.animals.Ref(id), s)
	}
	b.Run("foes", func(b *testing.B) {
		b.ReportAllocs()
		ix := &crowd.Index{}
		i := 0
		for b.Loop() {
			g.clock.Advance(1)
			for _, p := range pawns {
				pos, _ := g.positions.Get(p)
				ix.NearFoes(h, f, pos.X, pos.Y, 20, crowd.Raider|crowd.Animal, func(entity.EntityID, int, int) bool { return true })
				write(i)
				i++
			}
		}
	})
	b.Run("grid", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			g.clock.Advance(1)
			for _, p := range pawns {
				pos, _ := g.positions.Get(p)
				g.nearestWhere(pos.X, pos.Y, 20, crowd.Raider|crowd.Animal, func(entity.EntityID, Position) bool { return false })
				write(i)
				i++
			}
		}
	})
}

// BenchmarkSocialPartnerTick times every pawn's partner search after one
// position write: the room list against the creature grid.
func BenchmarkSocialPartnerTick(b *testing.B) {
	g := benchWorld(b, 120, 0, 0)
	h, rm, _ := ixHosts(g)
	pawns := g.pawnIDs
	move := func(i int) {
		g.positions.Set(pawns[i%len(pawns)], Position{X: 12 + i%3, Y: 12})
	}
	b.Run("room", func(b *testing.B) {
		b.ReportAllocs()
		ix := &crowd.Index{}
		i := 0
		for b.Loop() {
			move(i)
			i++
			for _, p := range pawns {
				pos, _ := g.positions.Get(p)
				ix.InRoom(h, rm, g.roomAt(pos.X, pos.Y), crowd.Pawn|crowd.Raider, func(entity.EntityID, int, int) {})
			}
		}
	})
	b.Run("grid", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			move(i)
			i++
			g.invalidateCreatures()
			for _, p := range pawns {
				pos, _ := g.positions.Get(p)
				g.nearestWhere(pos.X, pos.Y, partnerRadius, crowd.Pawn|crowd.Raider, nil)
			}
		}
	})
}
