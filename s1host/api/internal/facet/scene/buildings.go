// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"fmt"
	"io"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/modapi"
)

func init() { Scenes["buildings"] = Buildings }

// Buildings plays the scene of facets 4, 5, 81 and 84.
func Buildings(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 44, Height: 36, Content: content})
	g.ClearPlants(0, 0, 43, 35)
	g.SetGround(0, 0, 43, 35, "grass", "", "")
	billsMask, _ := modapi.ObservationFieldFamily(modapi.ObservationFacetBuildings, "Bills")
	detailPowerMask, _ := modapi.ObservationFieldFamily(modapi.ObservationFacetBuildingDetails, "Power")
	s := tell(out, g, attach(g),
		Whole(modapi.ObservationFacetBuildings),
		modapi.FacetFamilies{Facet: modapi.ObservationFacetBuildings, Selector: []byte{1}, Families: billsMask},
		Whole(modapi.ObservationFacetConstruction),
		Whole(modapi.ObservationFacetConfiguration),
		Whole(modapi.ObservationFacetBuildingDetails),
		modapi.FacetFamilies{Facet: modapi.ObservationFacetBuildingDetails, Selector: modapi.ObservationBuildingPowerSelector(), Families: detailPowerMask},
	)
	look, do, add := s.look, s.do, s.add

	build := func(kind, stuff string, x, y int) uint64 {
		if !g.BuildNow(kind, stuff, "south", x, y) {
			if s.failed == nil {
				s.failed = fmt.Errorf("build %s at %d,%d failed", kind, x, y)
			}
			return 0
		}
		for _, b := range g.World().Buildings {
			if b.X == x && b.Y == y && b.Kind == kind {
				return uint64(b.ID)
			}
		}
		return 0
	}
	bldgAt := func(x, y int) (game.BuildingView, bool) {
		for _, b := range g.World().Buildings {
			if b.X == x && b.Y == y {
				return b, true
			}
		}
		return game.BuildingView{}, false
	}
	bldgByID := func(id uint64) (game.BuildingView, bool) {
		for _, b := range g.World().Buildings {
			if uint64(b.ID) == id {
				return b, true
			}
		}
		return game.BuildingView{}, false
	}

	ada, err := g.SpawnNamedPawn(8, 14, "Ada")
	if err != nil {
		return err
	}
	g.SetNeeds(ada, 1<<20, 1<<20)
	draft := func(on bool) {
		g.Enqueue(command.Command{Kind: command.DraftPawn, Pawn: uint64(ada), Enabled: on})
		g.ApplyPending()
	}
	draft(true)

	// A wall, a small room with a door and a bed, a bench, a generator and a
	// lamp, a heater, a campfire, a grave, a fenced pen with a marker and a trough.
	build("wall", "wood", 10, 10)
	for x := 13; x <= 15; x++ {
		for y := 8; y <= 12; y++ {
			switch {
			case x == 14 && y == 12:
				build("door", "wood", x, y)
			case x == 13 || x == 15 || y == 8 || y == 12:
				build("wall", "wood", x, y)
			}
		}
	}
	bedID := build("bed", "wood", 14, 10)
	build("workbench", "wood", 18, 10)
	genID := build("wood-fired generator", "steel", 6, 16)
	g.FuelCampfire(6, 16)
	lampID := build("lamp", "wood", 10, 16)
	heaterID := build("heater", "steel", 14, 16)
	fireID := build("campfire", "wood", 24, 10)
	graveID := build("grave", "", 28, 10)
	for x := 31; x <= 37; x++ {
		for y := 15; y <= 21; y++ {
			switch {
			case x == 34 && y == 21:
				build("fence gate", "wood", x, y)
			case x == 31 || x == 37 || y == 15 || y == 21:
				build("fence", "wood", x, y)
			}
		}
	}
	penID := build("pen marker", "wood", 34, 18)
	troughID := build("feeding trough", "wood", 33, 18)

	g.Step(1)
	look("start")

	// Damage to the wall.
	g.DamageAt(10, 10, 40)
	look("damage a wall")

	// A bed and its owner.
	do("assign a bed", command.Command{Kind: command.AssignBedOwner, Target: bedID, Pawn: uint64(ada)})

	// A bench with two bills.
	do("first bill", command.Command{Kind: command.AddBill, X: 18, Y: 10, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1})
	do("second bill", command.Command{Kind: command.AddBill, X: 18, Y: 10, Recipe: uint8(recipe.Spear), Mode: uint8(recipe.Forever), Count: 1})

	// A door held open and released.
	do("hold a door open", command.Command{Kind: command.SetDoorHoldOpen, X: 14, Y: 12, Enabled: true})
	do("let the door close", command.Command{Kind: command.SetDoorHoldOpen, X: 14, Y: 12, Enabled: false})

	// Trough, pen and heater configuration.
	do("trough filter", command.Command{Kind: command.SetTroughFilter, Target: troughID, Mode: uint8(game.TroughMeat)})
	do("pen settings", command.Command{Kind: command.SetPenSettings, Target: penID, Name: game.EncodePenSettings(game.PenSettings{AutoCut: []string{"bramble"}})})
	do("heater thermostat", command.Command{Kind: command.SetThermostat, Target: heaterID, Count: 185})

	// A lamp and a generator switched off and on.
	stepUntil := func(what string, limit int, done func() bool) error {
		for range limit {
			if done() {
				return nil
			}
			g.SetNeeds(ada, 1<<20, 1<<20)
			g.Step(1)
		}
		return fmt.Errorf("%s: timed out", what)
	}
	do("want generator off", command.Command{Kind: command.SetPowerWanted, Target: genID, Enabled: false})
	draft(false)
	g.Enqueue(command.Command{Kind: command.Prioritize, Order: command.OrderFlick, Pawn: uint64(ada), X: 6, Y: 16})
	g.ApplyPending()
	if err := stepUntil("generator off", 2000, func() bool {
		b, ok := bldgByID(lampID)
		return ok && !b.Powered
	}); err != nil {
		return err
	}
	draft(true)
	look("generator switched off")

	do("want generator on", command.Command{Kind: command.SetPowerWanted, Target: genID, Enabled: true})
	draft(false)
	g.Enqueue(command.Command{Kind: command.Prioritize, Order: command.OrderFlick, Pawn: uint64(ada), X: 6, Y: 16})
	g.ApplyPending()
	if err := stepUntil("generator on", 2000, func() bool {
		b, ok := bldgByID(lampID)
		return ok && b.Powered
	}); err != nil {
		return err
	}
	draft(true)
	look("generator switched on")

	// A grave that is filled.
	bo, err := g.SpawnNamedPawn(27, 10, "Bo")
	if err != nil {
		return err
	}
	g.Injure(bo, 1000)
	g.Enqueue(command.Command{Kind: command.DesignateForbid, X: 27, Y: 10, X2: 27, Y2: 10, Enabled: false})
	g.ApplyPending()
	g.SetWork(ada, work.Construct, false)
	g.SetWork(ada, work.Haul, true)
	draft(false)
	if err := stepUntil("grave filled", 4000, func() bool {
		b, ok := bldgByID(graveID)
		return ok && b.Occupant != ""
	}); err != nil {
		return err
	}
	draft(true)
	g.SetWork(ada, work.Construct, true)
	look("grave filled")

	// A campfire that is fuelled with one log and burns down. Its bill goes
	// first: the old core fuels an empty fire that has one before other work,
	// and would do everything after this at another time.
	do("no bill on the campfire", command.Command{Kind: command.RemoveBill, X: 24, Y: 10})
	add(item.Wood, 1, 23, 10)
	draft(false)
	if err := stepUntil("campfire fuelled", 2000, func() bool {
		b, ok := bldgByID(fireID)
		return ok && b.FuelPct > 0
	}); err != nil {
		return err
	}
	draft(true)
	look("campfire fuelled")
	g.SetNeeds(ada, 1<<20, 1<<20)
	g.Step(1500)
	look("campfire burns lower")
	for range 80 {
		b, ok := bldgByID(fireID)
		if ok && b.FuelPct == 0 && !b.Burning {
			break
		}
		g.SetNeeds(ada, 1<<20, 1<<20)
		g.Step(150)
	}
	if b, ok := bldgByID(fireID); !ok || b.FuelPct != 0 || b.Burning {
		return fmt.Errorf("campfire burns out: timed out (pct=%d burning=%v)", b.FuelPct, b.Burning)
	}
	look("campfire burns out")

	// A frame that is supplied and finished.
	do("wall frame", command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 20, Y: 14})
	add(item.Wood, 20, 19, 14)
	draft(false)
	g.Enqueue(command.Command{Kind: command.Prioritize, Order: command.OrderSupply, Pawn: uint64(ada), X: 20, Y: 14})
	g.ApplyPending()
	if err := stepUntil("frame supplied", 3000, func() bool {
		for _, fr := range g.World().Frames {
			if fr.X == 20 && fr.Y == 14 && fr.Wood >= fr.Need {
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	look("frame supplied")
	if err := stepUntil("frame finished", 3000, func() bool {
		b, ok := bldgAt(20, 14)
		return ok && b.Kind == "wall"
	}); err != nil {
		return err
	}
	draft(true)
	look("frame finished")

	// A wall replaced by another stuff.
	do("replace wall with granite", command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.GraniteBlocks), X: 10, Y: 10})
	add(item.GraniteBlocks, 20, 9, 10)
	draft(false)
	if err := stepUntil("wall replaced", 5000, func() bool {
		b, ok := bldgAt(10, 10)
		return ok && b.Kind == "wall" && b.Stuff == "granite blocks"
	}); err != nil {
		return err
	}
	draft(true)
	look("wall replaced")

	// A building torn down.
	do("mark wall to tear down", command.Command{Kind: command.DesignateDeconstruct, X: 20, Y: 14, X2: 20, Y2: 14})
	draft(false)
	g.Enqueue(command.Command{Kind: command.Prioritize, Order: command.OrderDeconstruct, Pawn: uint64(ada), X: 20, Y: 14})
	g.ApplyPending()
	if err := stepUntil("building torn down", 4000, func() bool {
		_, ok := bldgAt(20, 14)
		return !ok
	}); err != nil {
		return err
	}
	draft(true)
	look("building torn down")

	return s.failed
}
