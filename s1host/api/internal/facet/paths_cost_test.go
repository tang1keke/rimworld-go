// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/binary"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/modapi"
)

// BenchmarkPathsRead is what a reader who follows pays on a generated map of
// 250x250 after one kind of write.
func BenchmarkPathsRead(b *testing.B) {
	mining := nativeResourceMineRows | nativeResourceMineOre | nativeResourceMineAnchor
	radius := func(r uint32) []byte { return binary.LittleEndian.AppendUint32(nil, r) }
	lanes := []struct {
		name string
		read modapi.FacetFamilies
	}{
		{"tactical", modapi.FacetFamilies{Facet: modapi.ObservationFacetTacticalCells, Families: nativeObsTacticalBounds | nativeObsTacticalFire | nativeObsTacticalGeometry&^nativeObsTacticalCover}},
		{"mining", modapi.FacetFamilies{Facet: modapi.ObservationFacetMiningSites, Families: mining}},
		{"mining radius", modapi.FacetFamilies{Facet: modapi.ObservationFacetMiningSites, Families: mining, Selector: radius(30)}},
	}
	for _, l := range lanes {
		for _, write := range []string{"nothing", "damage", "ground", "wall", "mark", "claim"} {
			b.Run(l.name+"/"+write, func(b *testing.B) {
				g := game.New(game.Config{Seed: 5, Width: 250, Height: 250})
				m := game.S1CurrentMap(g)
				g.SetGround(120, 120, 140, 140, "soil", "", "")
				g.SetGround(150, 120, 150, 120, "rock", "granite", "steel")
				w := watchOver(colony{&testing.T{}, g, m}, pathGroups()...)
				pawn := w.pawn(125, 125)
				g.BuildNow("wall", "wood", "south", 122, 122)
				wall := game.S1MapBldgIDs(m)[len(game.S1MapBldgIDs(m))-1]
				game.S1EnsureRooms(g)
				lane := w.lane(l.read)
				b.ReportAllocs()
				b.ResetTimer()
				for i := range b.N {
					b.StopTimer()
					switch write {
					case "damage":
						bl, _ := game.S1MapBldgs(m).Get(wall)
						bl.Damage = i % 9
						game.S1MapBldgs(m).Set(wall, bl)
					case "ground":
						g.SetGround(130, 130, 130, 130, [2]string{"rock", "soil"}[i%2], [2]string{"granite", ""}[i%2], "")
						game.S1EnsureRooms(g)
					case "wall": // its rooms are still to be built
						g.SetGround(130, 130, 130, 130, [2]string{"rock", "soil"}[i%2], [2]string{"granite", ""}[i%2], "")
					case "mark":
						w.do(command.Command{Kind: [2]command.Kind{command.DesignateMine, command.DesignateCancel}[i%2], X: 150, Y: 120, X2: 150, Y2: 120})
					case "claim":
						if i%2 == 0 {
							game.S1MapReserve(m).TryTile(pawn, 150, 120)
						} else {
							game.S1MapReserve(m).ReleaseTile(150, 120)
						}
					}
					b.StartTimer()
					lane.at = w.e.ChangesSince(0, lane.at.Epoch, lane.at.To, []modapi.FacetFamilies{l.read}, 128)
				}
			})
		}
	}
}
