// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"fmt"
	"io"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

func init() { Scenes["stock"] = Stock }

// Stock plays the scene of facets 3, 74, 82 and 98.
func Stock(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 40, Height: 30, Content: content})
	g.ClearPlants(0, 0, 39, 29)
	s := tell(out, g, attach(g), Whole(modapi.ObservationFacetItems), Whole(modapi.ObservationFacetStockSource),
		Whole(modapi.ObservationFacetMapStock), Whole(modapi.ObservationFacetMaterialFacts))
	look, do, add := s.look, s.do, s.add

	wood := add(item.Wood, 30, 8, 8)
	add(item.Meal, 6, 9, 8)
	add(item.HerbalMedicine, 4, 10, 8)
	add(item.MachinePistol, 1, 11, 8)
	add(item.Parka, 1, 12, 8)
	add(item.CorpseAnimal, 1, 13, 8)
	look("start")

	add(item.Steel, 20, 8, 10)
	look("a new stack")
	do("forbid a stack", command.Command{Kind: command.SetForbidden, Target: wood, Enabled: true})
	do("allow it", command.Command{Kind: command.SetForbidden, Target: wood})
	do("haul it urgently", command.Command{Kind: command.HaulUrgently, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: true})
	do("a stockpile under two", command.Command{Kind: command.DesignateStockpile, X: 8, Y: 8, X2: 9, Y2: 8})
	do("its filter without wood", command.Command{Kind: command.SetStockpileFilter, Target: 1, Name: "wood"})
	do("with wood again", command.Command{Kind: command.SetStockpileFilter, Target: 1, Name: "wood", Enabled: true})
	do("without its second cell", command.Command{Kind: command.RemoveZoneCells, Target: 1, X: 9, Y: 8, X2: 9, Y2: 8})
	do("without the stockpile", command.Command{Kind: command.DeleteZone, Target: 1})
	do("a wall to build", command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 20, Y: 8})
	do("a bed to build", command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Bed), Stuff: uint8(item.Wood), X: 22, Y: 8})
	do("no wall after all", command.Command{Kind: command.DesignateCancel, X: 20, Y: 8, X2: 20, Y2: 8})
	if !g.BuildNow("shelf", "wood", "south", 15, 15) {
		return fmt.Errorf("no shelf")
	}
	add(item.Cloth, 9, 15, 15)
	add(item.Steel, 5, 15, 15)
	look("two stacks on a shelf")
	for _, at := range [][2]int{{8, 9}, {8, 7}, {7, 8}, {9, 8}} {
		g.BuildNow("wall", "wood", "south", at[0], at[1])
	}
	look("walls around the wood")
	g.Step(600)
	look("600 ticks later")

	who, err := g.SpawnNamedPawn(18, 14, "Ada")
	if err != nil {
		return err
	}
	g.Injure(entity.EntityID(who), 1000)
	look("a death")
	if s.failed == nil {
		s.failed = hauling(g, look, add(item.Steel, 12, 25, 20), 25, 20)
	}
	return s.failed
}
