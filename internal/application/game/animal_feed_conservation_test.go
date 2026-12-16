// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/world/plant"
)

func TestStaleItemCannotConsumeForbiddenOrInedibleFood(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	id := hungryTame(t, g, "deer", 11, 10, "Deer")
	for _, tc := range []struct {
		kind      item.Kind
		forbidden bool
	}{{item.Meat, false}, {item.Berries, true}} {
		sid := stack(t, g, tc.kind, 3, 12, 10)
		st, _ := g.stacks.Get(sid)
		st.Forbidden = tc.forbidden
		g.putStack(sid, st)
		a := animalOf(g, id)
		before := a.Food
		g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedItem, ID: sid, X: 12, Y: 10}, uint64(g.Tick()))
		if got, ok := g.stacks.Get(sid); !ok || got.Qty != st.Qty || a.Food != before {
			t.Fatalf("stale %s target consumed or fed: %+v food=%d", tc.kind, got, a.Food)
		}
	}
}

func TestOrdinaryOmnivoreUsesHarvestedFood(t *testing.T) {
	t.Parallel()
	for _, species := range []animal.Species{animal.Husky, animal.Labrador, animal.GrizzlyBear, animal.PolarBear, animal.YorkshireTerrier} {
		d := animal.EcologyOf(species).Diet
		if d.Plants() || animal.FeedValue(d, item.Hay) > 0 || animal.FeedValue(d, item.Straw) > 0 {
			t.Fatalf("%s grazes or eats hay", species)
		}
		for _, k := range []item.Kind{item.Berries, item.Rice, item.Strawberries, item.Meat, item.Milk, item.Egg, item.Kibble} {
			if animal.FeedValue(d, k) <= 0 {
				t.Fatalf("%s cannot eat harvested %s", species, k)
			}
		}
	}
	g := feedField(30, 20)
	id := hungryTame(t, g, "husky", 11, 10, "Dog")
	def := plant.DefOf(plant.BerryBush)
	bush, err := g.spawnPlant(plant.BerryBush, 12, 10, def.GrowTicks)
	if err != nil {
		t.Fatal(err)
	}
	sid := stack(t, g, item.Berries, 3, 11, 11)
	a := firstFeed(g, id, 2*animal.DecideEvery)
	if a.Feed.Kind != animal.FeedItem || a.Feed.ID != sid {
		t.Fatalf("dog did not choose harvested berries: %+v", a.Feed)
	}
	p, _ := g.plants.Get(bush)
	if p.Growth != def.GrowTicks {
		t.Fatal("dog grazed the bush")
	}
}

// wiki: Animals (FOOD-3), omnivore diets include milk and eggs.
// original tuning: synthetic adjacent stacks and hungry adult dog.
func TestOrdinaryOmnivoreMilkAndEggMeals(t *testing.T) {
	t.Parallel()
	for _, kind := range []item.Kind{item.Milk, item.Egg} {
		t.Run(kind.String(), func(t *testing.T) {
			g := feedField(30, 20)
			id := hungryTame(t, g, "husky", 11, 10, "Dog")
			sid := stack(t, g, kind, 10, 12, 10)
			target := animal.FeedTarget{Kind: animal.FeedItem, ID: sid, X: 12, Y: 10}
			a := animalOf(g, id)
			before := a.Food
			st, _ := g.stacks.Get(sid)
			st.Forbidden = true
			g.putStack(sid, st)
			g.eat(id, &a, target, uint64(g.Tick()))
			if got, ok := g.stacks.Get(sid); !ok || got.Qty != st.Qty || a.Food != before {
				t.Fatalf("forbidden food changed: %+v, food %d", got, a.Food)
			}
			st.Forbidden = false
			g.putStack(sid, st)
			g.eat(id, &a, target, uint64(g.Tick()))
			left, _ := g.stacks.Get(sid)
			if left.Qty >= st.Qty || a.Food <= before {
				t.Fatalf("allowed food was not eaten: %+v, food %d", left, a.Food)
			}
		})
	}
}

func TestOrdinaryOmnivoreStaysInAllowedArea(t *testing.T) {
	t.Parallel()
	g := feedField(40, 20)
	paintArea(g, 1, 0, 0, 7, 19)
	inside := stack(t, g, item.Berries, 10, 1, 10)
	stack(t, g, item.Berries, 10, 8, 11)
	id := hungryTame(t, g, "labrador", 6, 10, "Bo")
	assign(g, id, 1)
	if a := firstFeed(g, id, 2*animal.DecideEvery); a.Feed.Kind != animal.FeedItem || a.Feed.ID != inside {
		t.Fatalf("dog eats harvested food in its allowed area: %+v", a.Feed)
	}
}
