// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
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

// A tame tree-eater passes over a tree marked for cutting, which feedThere
// would refuse, and takes the next tree.
func TestTameTreeEaterSkipsCutMarkedTree(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	grown := plant.DefOf(plant.Tree).GrowTicks
	near, _ := g.spawnPlant(plant.Tree, 12, 10, grown)
	far, _ := g.spawnPlant(plant.Tree, 16, 10, grown)
	p, _ := g.plants.Get(near)
	p.Cut = true
	g.plants.Set(near, p)
	id := hungryTame(t, g, "timbergnaw", 10, 10, "Gnaw")
	if a := firstFeed(g, id, 2*animal.DecideEvery); a.Feed.Kind != animal.FeedTree || a.Feed.ID != far {
		t.Fatalf("tame tree-eater target %+v, want tree %d", a.Feed, far)
	}
}

// wiki: Egg (FOOD-3): a goose egg holds twice a chicken egg's nutrition,
// so a dog needs fewer of them.
func TestLargeEggFeedsItsOwnNutrition(t *testing.T) {
	t.Parallel()
	ate := map[animal.Species]int{}
	for _, layer := range []animal.Species{animal.Chicken, animal.Goose} {
		g := feedField(30, 20)
		id := hungryTame(t, g, "husky", 11, 10, "Dog")
		sid := stack(t, g, item.Egg, 10, 12, 10)
		st, _ := g.stacks.Get(sid)
		st.Animal = uint8(layer)
		g.putStack(sid, st)
		a := animalOf(g, id)
		g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedItem, ID: sid, X: 12, Y: 10}, uint64(g.Tick()))
		left, _ := g.stacks.Get(sid)
		ate[layer] = st.Qty - left.Qty
	}
	if ate[animal.Goose] == 0 || ate[animal.Goose] >= ate[animal.Chicken] {
		t.Fatalf("eggs eaten: goose %d, chicken %d", ate[animal.Goose], ate[animal.Chicken])
	}
}

func penTrough(t *testing.T, g *Game) entity.EntityID {
	t.Helper()
	fenceRing(t, g, 14, 4, 23, 13, [2]int{18, 13})
	buildMarker(t, g, 16, 10)
	placeBuilt(t, g, construction.FeedingTrough, construction.South, 18, 8)
	for _, id := range g.bldgIDs {
		if b, _ := g.bldgs.Get(id); b.Kind == construction.FeedingTrough {
			return id
		}
	}
	t.Fatal("no trough")
	return 0
}

// The trough sweep leaves a forbidden stack alone; once allowed it goes in.
func TestTroughSweepKeepsForbiddenFeed(t *testing.T) {
	t.Parallel()
	g := feedField(40, 24)
	bid := penTrough(t, g)
	sid := stack(t, g, item.Hay, 10, 30, 20)
	st, _ := g.stacks.Get(sid)
	st.Forbidden = true
	g.putStack(sid, st)
	g.absorbInto(bid, sid)
	if got, ok := g.stacks.Get(sid); !ok || got.Qty != 10 || g.troughFill(bid) != 0 {
		t.Fatalf("forbidden hay absorbed: %+v, fill %d", got, g.troughFill(bid))
	}
	st.Forbidden = false
	g.putStack(sid, st)
	g.absorbInto(bid, sid)
	if g.troughFill(bid) != 10 {
		t.Fatalf("allowed hay not absorbed: fill %d", g.troughFill(bid))
	}
}

// A pen of dogs, which eat meat and harvested food but no hay, gets a meat
// trough, so hay cannot fill it.
func TestDogPenTroughRefusesHay(t *testing.T) {
	t.Parallel()
	g := feedField(40, 24)
	bid := penTrough(t, g)
	hungryTame(t, g, "husky", 16, 6, "Dog")
	if f := g.trough(bid).Filter; f != TroughMeat || troughFeeds(f, item.Hay) {
		t.Fatalf("dog pen trough filter %d", f)
	}
}

// A frost-stripped tree is no meal until its leaves grow back; Bare is the
// regrowth tick, so a tree past it is food again.
func TestTreeEaterWaitsForLeavesToReturn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		bare func(now uint64) uint64
		food bool
	}{{"leafless", func(now uint64) uint64 { return now + 1<<30 }, false}, {"recovered", func(uint64) uint64 { return 1 }, true}} {
		t.Run(tc.name, func(t *testing.T) {
			g := feedField(30, 20)
			tree, _ := g.spawnPlant(plant.Tree, 12, 10, plant.DefOf(plant.Tree).GrowTicks)
			p, _ := g.plants.Get(tree)
			p.Bare = tc.bare(uint64(g.clock.Now()))
			g.plants.Set(tree, p)
			id := hungryTame(t, g, "timbergnaw", 10, 10, "Gnaw")
			a := firstFeed(g, id, 2*animal.DecideEvery)
			if got := a.Feed.Kind == animal.FeedTree && a.Feed.ID == tree; got != tc.food {
				t.Fatalf("tree chosen %v, want %v: %+v", got, tc.food, a.Feed)
			}
		})
	}
}
