// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"encoding/binary"
	"fmt"
	"io"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/modapi"
)

func init() { Scenes["cells"] = Cells }

func groundCellSelector(cells ...[2]int) []byte {
	var b []byte
	for _, c := range cells {
		b = binary.LittleEndian.AppendUint32(b, uint32(c[0]))
		b = binary.LittleEndian.AppendUint32(b, uint32(c[1]))
	}
	return b
}

// Cells plays the scene of facets 8, 14, 90, 94 and 106: a stockpile, its
// filter, a stack on it, a grow zone, an allowed area, the home area changed,
// a fire that grows and is put out, walls that close the way home, a floor, a
// roof removed, a chosen cell that gets a stack, a building, who may cut and
// mine there, and a pawn's claim.
func Cells(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 40, Height: 30, Content: content})
	g.ClearPlants(0, 0, 39, 29)
	if !g.SetGround(0, 0, 39, 29, "soil", "", "") {
		return fmt.Errorf("soil")
	}
	// Small enclosed room centered at (26, 12) so it is roofed.
	for y := 11; y <= 13; y++ {
		for x := 25; x <= 27; x++ {
			if x == 26 && y == 12 {
				continue
			}
			kind := "wall"
			if x == 26 && y == 13 {
				kind = "door"
			}
			if !g.BuildNow(kind, "wood", "south", x, y) {
				return fmt.Errorf("room %s at %d,%d", kind, x, y)
			}
		}
	}
	if !g.SetGround(8, 20, 8, 20, "rock", "granite", "steel") {
		return fmt.Errorf("ore")
	}
	if _, err := g.SpawnPlantSpecies("tree", 5, 20, plant.DefOf(plant.Tree).GrowTicks); err != nil {
		return err
	}
	if _, err := g.SpawnPlantSpecies("berry_bush", 13, 12, plant.DefOf(plant.BerryBush).GrowTicks); err != nil {
		return err
	}
	who, err := g.SpawnNamedPawn(17, 12, "Ada")
	if err != nil {
		return err
	}
	g.SetNeeds(who, 1<<20, 1<<20)
	g.SetWork(who, work.Firefight, false)
	g.SetWork(who, work.Mine, false)
	g.SetWork(who, work.Haul, false)
	g.SetWork(who, work.Construct, false)
	g.SetWork(who, work.Grow, true)
	g.SetWork(who, work.PlantCut, false)
	// Let rooms and roofs settle so the outdoor selection binds as outdoor.
	g.Step(1)

	outdoorSel := groundCellSelector([2]int{12, 12}, [2]int{13, 12})
	mixedSel := groundCellSelector([2]int{24, 22}, [2]int{26, 12})
	workSel := groundCellSelector([2]int{5, 20}, [2]int{8, 20}) // a tree and a wall with ore

	s := tell(out, g, attach(g),
		Whole(modapi.ObservationFacetAreas),
		Whole(modapi.ObservationFacetMasks),
		Whole(modapi.ObservationFacetHomeReach),
		Whole(modapi.ObservationFacetFireCells),
		Whole(modapi.ObservationFacetCurrentGroundFacts, outdoorSel...),
		Whole(modapi.ObservationFacetCurrentGroundFacts, mixedSel...),
		Whole(modapi.ObservationFacetCurrentGroundFacts, workSel...),
	)
	look, do, add := s.look, s.do, s.add
	look("start")

	do("stockpile", command.Command{Kind: command.DesignateStockpile, X: 8, Y: 8, X2: 10, Y2: 8})
	do("stockpile filter without wood", command.Command{Kind: command.SetStockpileFilter, Target: 1, Name: "wood"})
	do("stockpile filter with wood", command.Command{Kind: command.SetStockpileFilter, Target: 1, Name: "wood", Enabled: true})
	add(item.Wood, 20, 8, 8)
	look("stack on stockpile")

	do("grow zone", command.Command{Kind: command.DesignateGrowZone, X: 12, Y: 8, X2: 14, Y2: 8, Build: uint8(plant.Rice)})

	do("allowed area created", command.Command{Kind: command.CreateArea, Name: "Work"})
	do("allowed area painted", command.Command{Kind: command.PaintArea, Index: 1, X: 6, Y: 6, X2: 10, Y2: 10, Enabled: true})
	do("allowed area renamed", command.Command{Kind: command.RenameArea, Index: 1, Name: "Safe"})
	do("allowed area inverted", command.Command{Kind: command.InvertArea, Index: 1})

	do("home area changed", command.Command{Kind: command.DesignateHome, X: 12, Y: 12, X2: 18, Y2: 12, Enabled: true})
	do("snow clear painted", command.Command{Kind: command.DesignateSnowClear, X: 12, Y: 12, X2: 14, Y2: 12, Enabled: true})

	// Fire with fuel that grows and is then put out by Ada.
	add(item.Wood, 30, 18, 12)
	do("fire starts", command.Command{Kind: command.DevStartFire, X: 18, Y: 12})
	g.Step(120)
	look("fire grows")
	g.SetNeeds(who, 1<<20, 1<<20)
	g.SetWork(who, work.Firefight, true)
	outPut := false
	for range 2000 {
		g.Step(1)
		if len(g.World().Fires) == 0 {
			outPut = true
			break
		}
	}
	if !outPut {
		return fmt.Errorf("fire was not put out")
	}
	look("fire out")
	g.SetWork(who, work.Firefight, false)

	// Walls that close off a pocket from the way home.
	for _, at := range [][2]int{{37, 25}, {37, 26}, {37, 27}, {38, 25}, {38, 27}, {39, 25}, {39, 26}, {39, 27}} {
		if !g.BuildNow("wall", "wood", "south", at[0], at[1]) {
			return fmt.Errorf("wall at %d,%d", at[0], at[1])
		}
	}
	look("walls close way home")

	// Floor on chosen cell (12, 12).
	if !g.BuildNow("floor", "wood", "south", 12, 12) {
		return fmt.Errorf("floor")
	}
	look("floor")

	// Roof removal plan on roofed room cell (26, 12).
	do("roof removed", command.Command{Kind: command.DesignateRemoveRoof, X: 26, Y: 12, X2: 26, Y2: 12})

	// Chosen cell (12, 12) gets a stack.
	add(item.Steel, 15, 12, 12)
	look("chosen cell stack")

	// Chosen cell (13, 12) gets a building (clear its bush first).
	g.ClearPlants(13, 12, 13, 12)
	if !g.BuildNow("stool", "wood", "south", 13, 12) {
		return fmt.Errorf("stool")
	}
	look("chosen cell building")

	// Pawn claims chosen cell (24, 22) to sow.
	g.SetNeeds(who, 1<<20, 1<<20)
	do("grow zone on chosen cell", command.Command{Kind: command.DesignateGrowZone, X: 24, Y: 22, X2: 24, Y2: 22, Build: uint8(plant.Rice)})
	// Who may cut the tree and mine the ore.
	g.SetWork(who, work.Mine, true)
	g.SetWork(who, work.PlantCut, true)
	look("may cut and mine")
	g.SetWork(who, work.Mine, false)
	g.SetWork(who, work.PlantCut, false)
	do("pawn claim", command.Command{Kind: command.Prioritize, Pawn: uint64(who), Order: command.OrderSow, X: 24, Y: 22})

	return s.failed
}
