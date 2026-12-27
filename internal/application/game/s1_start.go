// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"fmt"
	"slices"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/research"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/world/planet"
)

// S1ApplyInitialSchedule sets the colony default schedule and updates existing
// colonists before the first tick.
func S1ApplyInitialSchedule(g *Game, grid schedule.Grid) {
	g.sched = grid
	for _, id := range g.pawnIDs {
		g.scheds[id] = grid
	}
	g.viewGen++
}

// S1StartAtDayZero anchors a newly built setup colony's clock to day 0 morning
// before the first tick, shifting build-time tick stamps by the same offset.
func S1StartAtDayZero(g *Game) {
	if !g.hasSetup() || g.ng.startDay == 0 {
		return
	}
	oldTick := uint64(g.clock.Now())
	newTick := uint64(clock.StartingMorning())
	delta := oldTick - newTick
	g.ng.startDay = 0
	g.clock = clock.NewAt(clock.StartingMorning(), g.clock.Calendar())
	for i := range g.ng.pods {
		if g.ng.pods[i].Tick >= delta {
			g.ng.pods[i].Tick -= delta
		} else {
			g.ng.pods[i].Tick = newTick
		}
	}
	g.setPlan(g.ng.plan)
	for _, id := range g.animalIDs {
		a, ok := g.animals.Get(id)
		if !ok {
			continue
		}
		if a.Born != 0 {
			a.Born = animal.BornAt(newTick, oldTick-a.Born)
		}
		if a.NextThink >= delta {
			a.NextThink -= delta
		} else {
			a.NextThink = newTick
		}
		g.animals.Set(id, a)
	}
	if len(g.rooms) > 0 {
		now := clock.StartingMorning()
		g.thermo.Remap(nil, g.roomGrid, len(g.rooms), g.climate.Outdoor(now), g.climate.Indoor(now))
	}
	g.viewGen++
}

// S1NewColony builds a legacy colony with explicit founder names in roster order.
func S1NewColony(cfg Config, startNames []string) (*Game, error) {
	if len(startNames) == 0 {
		return NewColony(cfg), nil
	}
	g := New(cfg)
	g.generate(cfg.Seed, planet.LegacySite(cfg.Seed, g.biome))
	g.seedGrass()
	if err := s1LoadStartKit(g, startNames); err != nil {
		return nil, err
	}
	g.startHome()
	g.spawnWildlife()
	g.scheduleThreats()
	g.lab.Prog = research.Progress{}
	g.warmIndexes(false)
	return g, nil
}

func s1LoadStartKit(g *Game, names []string) error {
	g.viewGen++
	cx, cy := g.grid.Width()/2, g.grid.Height()/2
	spots := []Position{{X: cx - 1, Y: cy}, {X: cx, Y: cy}, {X: cx + 1, Y: cy}}
	for r := 1; len(spots) < len(names) && r <= max(g.Width(), g.Height()); r++ {
		for y := cy - r; y <= cy+r && len(spots) < len(names); y++ {
			for x := cx - r; x <= cx+r && len(spots) < len(names); x++ {
				if p := (Position{X: x, Y: y}); g.grid.Walkable(x, y) && !slices.Contains(spots, p) {
					spots = append(spots, p)
				}
			}
		}
	}
	if len(spots) < len(names) {
		return fmt.Errorf("not enough safe tiles for starting roster")
	}
	for i, n := range names {
		if n == "" {
			return fmt.Errorf("empty starting resident name")
		}
		if _, err := g.SpawnNamedPawn(spots[i].X, spots[i].Y, n); err != nil {
			return err
		}
	}
	if _, err := g.SpawnStack(item.SurvivalMeal, 20, cx+2, cy+1); err != nil {
		return err
	}
	if _, err := g.SpawnStack(item.SurvivalMeal, 10, cx+3, cy+1); err != nil {
		return err
	}
	if _, err := g.SpawnStack(item.Wood, 30, cx+2, cy+3); err != nil {
		return err
	}
	if _, err := g.SpawnStack(item.Rifle, 1, cx-2, cy+2); err != nil {
		return err
	}
	for i := range 4 {
		if _, err := g.SpawnPlant(cx+2+i, cy-4); err != nil {
			return err
		}
	}
	g.seedFamilies()
	return nil
}
