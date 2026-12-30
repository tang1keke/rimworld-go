// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/modapi"
)

// BenchmarkCellsEndOfTick is what the host does at the end of a tick on a map
// of 250x250 with 20 stockpiles, 5 allowed areas and one large store, after one
// kind of write.
func BenchmarkCellsEndOfTick(b *testing.B) {
	lanes := map[string][]modapi.FacetFamilies{
		"areas":      {{Facet: modapi.ObservationFacetAreas, Families: cellAreaAll}},
		"home reach": {{Facet: modapi.ObservationFacetHomeReach, Families: cellHomeReachAll}},
	}
	for i := range 20 {
		read := modapi.FacetFamilies{Facet: modapi.ObservationFacetCurrentGroundFacts, Families: cellGroundDeltaBase, Selector: encodeGroundCells([2]int{100 + i, 100}, [2]int{100 + i, 101})}
		if i == 0 {
			lanes["1 selection"] = []modapi.FacetFamilies{read}
		}
		lanes["20 selections"] = append(lanes["20 selections"], read)
	}
	for _, name := range []string{"areas", "home reach", "1 selection", "20 selections"} {
		for _, write := range []string{"nothing", "a stack", "a building", "ground"} {
			b.Run(name+"/"+write, func(b *testing.B) {
				g := game.New(game.Config{Seed: 5, Width: 250, Height: 250})
				g.ClearPlants(0, 0, 249, 249)
				g.SetGround(0, 0, 249, 249, "soil", "", "")
				m := game.S1CurrentMap(g)
				w := watchOver(colony{&testing.T{}, g, m}, cellGroups()...)
				for i := range 20 {
					w.do(command.Command{Kind: command.DesignateStockpile, X: 10 + i*6, Y: 10, X2: 13 + i*6, Y2: 13})
				}
				w.do(command.Command{Kind: command.DesignateStockpile, X: 20, Y: 40, X2: 39, Y2: 59})
				for i := range 5 {
					w.do(command.Command{Kind: command.CreateArea, Name: "A"})
					w.do(command.Command{Kind: command.PaintArea, Index: i + 1, X: 5, Y: 5, X2: 200, Y2: 200, Enabled: true})
				}
				id, err := g.SpawnStack(item.Wood, 40, 20, 40)
				if err != nil {
					b.Fatal(err)
				}
				g.BuildNow("wall", "wood", "south", 150, 150)
				wall := game.S1MapBldgIDs(m)[len(game.S1MapBldgIDs(m))-1]
				for _, l := range lanes[name] {
					w.lane(l)
				}
				w.e.Announce()
				w.q.Reset()
				b.ReportAllocs()
				b.ResetTimer()
				for i := range b.N {
					switch write {
					case "a stack":
						st, _ := game.S1MapStacks(m).Get(id)
						st.X = 20 + i%2
						game.S1MapStacks(m).Set(id, st)
					case "a building":
						bl, _ := game.S1MapBldgs(m).Get(wall)
						bl.Damage = i % 9
						game.S1MapBldgs(m).Set(wall, bl)
					case "ground":
						b.StopTimer()
						g.SetGround(180, 180, 180, 180, [2]string{"sand", "soil"}[i%2], "", "")
						b.StartTimer()
					}
					w.e.Announce()
					w.q.Reset()
				}
			})
		}
	}
}

// BenchmarkHomeReachRead is a read after a wall closed or opened a way.
func BenchmarkHomeReachRead(b *testing.B) {
	g := game.New(game.Config{Seed: 5, Width: 250, Height: 250})
	g.ClearPlants(0, 0, 249, 249)
	g.SetGround(0, 0, 249, 249, "soil", "", "")
	m := game.S1CurrentMap(g)
	w := watchOver(colony{&testing.T{}, g, m}, cellGroups()...)
	s := w.scope(modapi.ObservationFacetHomeReach, cellHomeReachAll)
	b.ResetTimer()
	for i := range b.N {
		game.S1MapGrid(m).SetWalkable(180, 180, i%2 == 1)
		s.at = w.e.ChangesSince(0, s.at.Epoch, s.at.To, []modapi.FacetFamilies{s.read}, 8)
	}
}
