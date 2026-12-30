// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strings"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func init() { Scenes["plants"] = Plants }

func woodCellSelector(cells ...[2]int) []byte {
	b := []byte{2}
	for _, c := range cells {
		b = binary.LittleEndian.AppendUint32(b, uint32(c[0]))
		b = binary.LittleEndian.AppendUint32(b, uint32(c[1]))
	}
	return b
}

// Plants plays the scene of facets 18, 77 and 99: a wild tree, a berry bush, a
// sown field that ripens, blight, a cut mark, a claim by a cutter, a plant cut
// down, a wall that closes the way, and fog that opens.
func Plants(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 40, Height: 30, Content: content})
	g.ClearPlants(0, 0, 39, 29)
	if !g.SetGround(0, 0, 39, 29, "soil", "", "") {
		return fmt.Errorf("soil")
	}
	who, err := g.SpawnNamedPawn(10, 10, "Ada")
	if err != nil {
		return err
	}
	g.SetNeeds(who, 1<<20, 1<<20)
	g.SetWork(who, work.Grow, true)
	g.SetWork(who, work.PlantCut, true)

	if _, err := g.SpawnStack(item.Meal, 4, 10, 11); err != nil {
		return err
	}
	wildTree, err := g.SpawnPlantSpecies("tree", 14, 10, plant.DefOf(plant.Tree).GrowTicks)
	if err != nil {
		return err
	}
	if _, err := g.SpawnPlantSpecies("tree", 15, 10, 10); err != nil {
		return err
	}
	berry, err := g.SpawnPlantSpecies("berry_bush", 12, 12, plant.DefOf(plant.BerryBush).GrowTicks)
	if err != nil {
		return err
	}
	if _, err := g.SpawnPlantSpecies("berry_bush", 34, 24, plant.DefOf(plant.BerryBush).GrowTicks); err != nil {
		return err
	}
	nearRipe, err := g.SpawnPlantSpecies("rice", 10, 14, plant.DefOf(plant.Rice).GrowTicks-150)
	if err != nil {
		return err
	}
	if _, err := g.SpawnPlantSpecies("shrub", 16, 10, plant.DefOf(plant.Shrub).GrowTicks); err != nil {
		return err
	}

	forageCandMask := modapi.ObservationFamilyMask(modapi.ObservationFacetFoodForage) &^ 1
	s := tell(out, g, attach(g),
		Whole(modapi.ObservationFacetFoodForage),
		modapi.FacetFamilies{Facet: modapi.ObservationFacetFoodForage, Families: forageCandMask, Selector: modapi.ObservationForageLocalMarkedSelector(8)},
		Whole(modapi.ObservationFacetVisiblePlants),
		Whole(modapi.ObservationFacetVisiblePlants, modapi.ObservationCultivationPlantSelector()...),
		Whole(modapi.ObservationFacetVisiblePlants, modapi.ObservationHarvestPlantSelector([]uint64{uint64(wildTree), uint64(berry)})...),
		Whole(modapi.ObservationFacetWoodCut),
		Whole(modapi.ObservationFacetWoodCut, 1),
		Whole(modapi.ObservationFacetWoodCut, binary.LittleEndian.AppendUint32([]byte{3}, 8)...),
		Whole(modapi.ObservationFacetWoodCut, woodCellSelector([2]int{14, 10}, [2]int{15, 10}, [2]int{16, 10})...),
	)
	look, do := s.look, s.do
	look("start")

	do("grow zone", command.Command{Kind: command.DesignateGrowZone, X: 10, Y: 14, X2: 11, Y2: 14, Build: uint8(plant.Rice)})
	g.Enqueue(command.Command{Kind: command.Prioritize, Pawn: uint64(who), Order: command.OrderSow, X: 11, Y: 14})
	g.ApplyPending()
	sown := false
	for range 2000 {
		g.Step(1)
		if slices.ContainsFunc(g.World().Plants, func(p game.PlantView) bool { return p.X == 11 && p.Y == 14 }) {
			sown = true
			break
		}
	}
	if !sown {
		return fmt.Errorf("sown crop did not appear")
	}
	look("sown field")

	// Let the rice in the grow zone finish ripening.
	ripened := false
	for range 4000 {
		g.Step(1)
		if slices.ContainsFunc(g.World().Plants, func(p game.PlantView) bool { return p.ID == nearRipe && p.Harvestable }) {
			ripened = true
			break
		}
	}
	if !ripened {
		return fmt.Errorf("rice did not ripen")
	}
	look("field ripens")

	// Blight strikes the sown crop.
	if !g.FireIncident("crop_blight") {
		return fmt.Errorf("crop_blight did not fire")
	}
	look("blight")

	// Remote wild berry bush enters and leaves local-marked forage.
	do("mark far berry", command.Command{Kind: command.DesignateHarvest, X: 34, Y: 24, X2: 34, Y2: 24, Enabled: true})
	do("unmark far berry", command.Command{Kind: command.DesignateHarvest, X: 34, Y: 24, X2: 34, Y2: 24, Enabled: false})

	// Cut mark on both the ripe and immature trees.
	do("cut mark", command.Command{Kind: command.DesignateCut, X: 14, Y: 10, X2: 15, Y2: 10, Enabled: true})

	// Cutter claims the ripe wild tree and cuts it down.
	g.SetNeeds(who, 1<<20, 1<<20)
	do("cutter claims tree", command.Command{Kind: command.Prioritize, Pawn: uint64(who), Order: command.OrderCut, X: 14, Y: 10})
	cutDown := false
	for range 4000 {
		g.Step(1)
		if !slices.ContainsFunc(g.World().Plants, func(p game.PlantView) bool { return p.ID == wildTree }) {
			cutDown = true
			break
		}
	}
	if !cutDown {
		return fmt.Errorf("wild tree was not cut down")
	}
	look("tree cut down")

	// Walls close the way to the berry bush.
	for _, at := range [][2]int{{12, 11}, {12, 13}, {11, 12}, {13, 12}} {
		if !g.BuildNow("wall", "wood", "south", at[0], at[1]) {
			return fmt.Errorf("no wall at %v", at)
		}
	}
	look("wall closes the way")

	if s.failed != nil {
		return s.failed
	}

	// Fog that opens: a small fogged setup colony where a hidden tree and berry
	// bush sit behind rock until the rock opens.
	return fogOpensPlants(out, content, attach)
}

func fogOpensPlants(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	def, _ := scenario.Builtin("broken_hull")
	def.People, def.Arrival = 1, scenario.Standing
	setup := &game.Setup{
		Scenario: def, Storyteller: "steady", Preset: difficulty.Settled, Difficulty: difficulty.Of(difficulty.Settled),
		Site: site.Site{
			Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate,
			Hills: site.LargeHills, Caves: true,
			Stones: []geology.Stone{geology.Granite, geology.Marble},
		},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(11)),
		MapSize:  40, Season: game.SeasonSpring, Seed: 11,
	}
	setup.Colonists = game.NewCandidatePool(11, def.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: setup, Seed: 11, Width: 40, Height: 40, Content: content})
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	g := b.Game()
	g.ClearPlants(0, 0, 39, 39)
	// Find a rock tile bordering open ground on one side and fogged ground on another.
	var wall, hidden [2]int
	found := false
	for y := 2; y < 38 && !found; y++ {
		for x := 2; x < 38 && !found; x++ {
			if g.Fogged(x, y) {
				continue
			}
			var open, dark bool
			var darkAt [2]int
			for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
				nx, ny := x+d[0], y+d[1]
				if g.Fogged(nx, ny) {
					dark, darkAt = true, [2]int{nx, ny}
				} else {
					open = true
				}
			}
			if open && dark {
				wall, hidden, found = [2]int{x, y}, darkAt, true
			}
		}
	}
	if !found {
		return fmt.Errorf("no fog boundary found")
	}
	g.SetGround(hidden[0], hidden[1], hidden[0], hidden[1], "soil", "", "")
	if !g.Fogged(hidden[0], hidden[1]) {
		return fmt.Errorf("hidden cell was not fogged")
	}
	tree, err := g.SpawnPlantSpecies("tree", hidden[0], hidden[1], plant.DefOf(plant.Tree).GrowTicks)
	if err != nil {
		return err
	}
	// The two cores put another number of things on a new map, so the tree has
	// another ID.
	var text strings.Builder
	s := tell(&text, g, attach(g),
		Whole(modapi.ObservationFacetVisiblePlants),
		Whole(modapi.ObservationFacetWoodCut),
	)
	s.look("fog closed")
	g.SetGround(wall[0], wall[1], wall[0], wall[1], "soil", "", "")
	if g.Fogged(hidden[0], hidden[1]) {
		return fmt.Errorf("fog did not open")
	}
	s.look("fog opens")
	if _, err := io.WriteString(out, strings.ReplaceAll(text.String(), fmt.Sprint(tree), "tree")); err != nil {
		return err
	}
	return s.failed
}
