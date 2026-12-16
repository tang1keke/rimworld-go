// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/world/plant"
)

// original tuning: the browse threshold and the regrowing harvest stage
// coincide. Grazing at that stage must consume actual plant growth.
func TestSharedBerryBushCanOnlyFeedOnce(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	def := plant.DefOf(plant.BerryBush)
	bush, err := g.spawnPlant(plant.BerryBush, 12, 10, def.GrowTicks*def.RegrowTo/100)
	if err != nil {
		t.Fatal(err)
	}
	first := hungryTame(t, g, "deer", 11, 10, "First")
	second := hungryTame(t, g, "deer", 12, 11, "Second")
	target := animal.FeedTarget{Kind: animal.FeedPlant, ID: bush, X: 12, Y: 10}
	now := uint64(g.Tick())
	a, b := animalOf(g, first), animalOf(g, second)
	before := a.Food
	g.eat(first, &a, target, now)
	if a.Food <= before || g.plantAt(12, 10) != 0 {
		t.Fatalf("grazing must consume the remaining growth: food=%d -> %d, plant=%d", before, a.Food, g.plantAt(12, 10))
	}
	before = b.Food
	g.eat(second, &b, target, now)
	if b.Food != before {
		t.Fatalf("stale target created nutrition: %d -> %d", before, b.Food)
	}
}

// original tuning: a plant below the existing browse threshold.
func TestStaleBrowseCannotRegrowPlantOrFeed(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	def := plant.DefOf(plant.BerryBush)
	bush, err := g.spawnPlant(plant.BerryBush, 12, 10, def.GrowTicks*5/100) // original tuning: below browse threshold
	if err != nil {
		t.Fatal(err)
	}
	id := hungryTame(t, g, "deer", 11, 10, "Deer")
	a := animalOf(g, id)
	p, _ := g.plants.Get(bush)
	g.wl.Forage.Searching(id, 0)
	g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedPlant, ID: bush, X: 12, Y: 10}, uint64(g.Tick()))
	if got, ok := g.plants.Get(bush); !ok || got.Growth != p.Growth || a.Food != animalOf(g, id).Food || !g.wl.Forage.IsFar(id) {
		t.Fatalf("stale feed changed growth, hunger or starving search: %+v, food=%d", got, a.Food)
	}
}
