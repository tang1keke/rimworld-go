// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/randx"
)

// Landed is a colony of the setup path: fog, rock, people with gear.
func Landed(seed uint64, side int) *game.Game {
	def, _ := scenario.Builtin("broken_hull")
	def.People, def.Arrival = 4, scenario.Standing
	setup := &game.Setup{Scenario: def, Storyteller: "steady", Preset: difficulty.Settled, Difficulty: difficulty.Of(difficulty.Settled),
		Site: site.Site{Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate, Hills: site.LargeHills, Caves: true,
			Stones: []geology.Stone{geology.Granite, geology.Marble}},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(seed)), MapSize: side, Season: game.SeasonSpring, Seed: seed}
	setup.Colonists = game.NewCandidatePool(seed, def.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: setup, Seed: seed, Width: side, Height: side})
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	return b.Game()
}

// AnyCommand is a command a player could give now.
func AnyCommand(g *game.Game, r *randx.Rand) command.Command {
	m := game.S1CurrentMap(g)
	x, y := r.IntN(g.Width()), r.IntN(g.Height())
	if r.IntN(3) != 0 { // mostly around home
		hx, hy := game.S1Home(g)
		x, y = hx+r.IntN(25)-12, hy+r.IntN(25)-12
	}
	cmd := command.Command{X: x, Y: y, X2: x + r.IntN(6), Y2: y + r.IntN(6), Enabled: r.IntN(2) == 0}
	one := func(ids []entity.EntityID) uint64 {
		if len(ids) == 0 {
			return 0
		}
		return uint64(ids[r.IntN(len(ids))])
	}
	area := func() uint64 {
		zones := game.S1MapZones(m).Zones()
		if len(zones) == 0 {
			return 0
		}
		return uint64(zones[r.IntN(len(zones))].ID)
	}
	switch r.IntN(20) {
	case 0, 1:
		cmd.Kind, cmd.Build = command.DesignateStockpile, uint8(r.IntN(2))
	case 2:
		cmd.Kind, cmd.Target = command.RemoveZoneCells, area()
	case 3:
		cmd.Kind, cmd.Target, cmd.Name = command.SetStockpileFilter, area(), []string{"wood", "steel", "meals", "weapons", "corpses", "chunks"}[r.IntN(6)]
	case 4:
		cmd.Kind, cmd.Target = command.SetForbidden, one(game.S1MapItemIDs(m))
	case 5:
		cmd.Kind = command.DesignateForbid
	case 6:
		cmd.Kind = command.DesignateHaul
	case 7:
		cmd.Kind = command.HaulUrgently
	case 8, 9:
		cmd.Kind, cmd.Build, cmd.Stuff = command.DesignateBuild, uint8([]construction.Kind{construction.Wall, construction.Door, construction.Bed, construction.Shelf}[r.IntN(4)]), uint8(item.Wood)
	case 10:
		cmd.Kind, cmd.Enabled = command.DesignateDeconstruct, true
	case 11:
		cmd.Kind = command.DesignateMine
	case 12:
		cmd.Kind = command.DesignateCut
	case 13:
		cmd.Kind = command.DesignateHarvest
	case 14:
		cmd.Kind, cmd.Pawn = command.DraftPawn, one(game.S1MapPawnIDs(m))
	case 15:
		cmd.Kind, cmd.Pawn = command.MovePawn, one(game.S1MapPawnIDs(m))
	case 16:
		cmd.Kind = command.DesignateCancel
	case 17:
		cmd.Kind, cmd.X2, cmd.Y2 = command.DesignateHunt, cmd.X+20, cmd.Y+20
	case 18:
		cmd.Kind, cmd.Target = command.DeleteZone, area()
	case 19:
		cmd.Kind, cmd.Target = command.CancelFrame, one(game.S1MapFrameIDs(m))
	}
	return cmd
}

// AnyEvent does what no command does.
func AnyEvent(g *game.Game, r *randx.Rand) {
	m := game.S1CurrentMap(g)
	hx, hy := game.S1Home(g)
	x, y := hx+r.IntN(17)-8, hy+r.IntN(17)-8
	pawns := game.S1MapPawnIDs(m)
	switch r.IntN(8) {
	case 0, 1:
		kinds := []item.Kind{item.Wood, item.Steel, item.Meal, item.Berries, item.HerbalMedicine, item.Parka, item.MachinePistol, item.Cloth}
		g.SpawnStack(kinds[r.IntN(len(kinds))], 1+r.IntN(60), x, y)
	case 2:
		g.BuildNow([]string{"shelf", "tall shelf", "wall", "bed"}[r.IntN(4)], "wood", "south", x, y)
	case 3:
		g.SpawnAnimal("deer", x, y)
	case 4:
		if len(pawns) > 0 {
			g.SetNeeds(pawns[r.IntN(len(pawns))], r.IntN(400), 300+r.IntN(600))
		}
	case 5:
		if len(pawns) > 2 && r.IntN(6) == 0 {
			g.Injure(pawns[len(pawns)-1], health.MaxHP)
		}
	case 6:
		if len(pawns) < 6 {
			g.SpawnPawn(x, y)
		}
	case 7:
		if frames := game.S1MapFrameIDs(m); len(frames) > 0 {
			for _, id := range frames[:1+r.IntN(len(frames))] {
				if fr, ok := game.S1MapFrames(m).Get(id); ok {
					g.SpawnStack(item.Wood, 40, fr.X+1, fr.Y)
				}
			}
		}
	}
}

// Busy is the colony that costs are measured on: 29 people and 500 stacks to
// haul.
func Busy() (*game.Game, error) {
	names := make([]string, 29)
	for i := range names {
		names[i] = "P" + string(rune('A'+i))
	}
	g, err := game.S1NewColony(game.Config{Seed: 5, Width: 120, Height: 120}, names)
	if err != nil {
		return nil, err
	}
	hx, hy := game.S1Home(g)
	for i := range 500 {
		k := []item.Kind{item.Wood, item.Steel, item.Meal, item.Cloth}[i%4]
		if _, err := g.SpawnStack(k, 40, hx-20+i%40, hy+10+i/40); err != nil {
			return nil, err
		}
	}
	g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: hx - 20, Y: hy - 25, X2: hx + 20, Y2: hy - 12})
	g.Enqueue(command.Command{Kind: command.DesignateHaul, X: 0, Y: 0, X2: 119, Y2: 119, Enabled: true})
	return g, nil
}
