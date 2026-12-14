// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"os"
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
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

func TestRottenCarcassCannotFeed(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	id := hungryTame(t, g, "husky", 11, 10, "Dog")
	corpse := g.dropCorpse(animal.Hare, 12, 10)
	st, _ := g.stacks.Get(corpse)
	st.Rot = st.Shelf()
	g.putStack(corpse, st)
	a := animalOf(g, id)
	before := a.Food
	g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedCarcass, ID: corpse, X: 12, Y: 10}, uint64(g.Tick()))
	if a.Food != before {
		t.Fatal("rotten carcass fed an animal")
	}
	if got, ok := g.stacks.Get(corpse); !ok || got.Qty != st.Qty {
		t.Fatal("rotten carcass was consumed")
	}
}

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

// The fixture was written by the v21 writer before partial carcass feeding.
func TestLegacyCarcassAndPartialMealRoundTrip(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/historical-v21-feeding.sav")
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != 21 {
		t.Fatalf("fixture version %d", info.Version)
	}
	c, old := alCarcass(t, g, animal.Cow, 12, 10)
	before := animal.StackNutrition(old)
	if old.Yield != 500 || before != animal.CarcassFood(animal.Cow)/2 {
		t.Fatalf("legacy body: %+v nutrition %d", old, before)
	}
	id := hungryTame(t, g, "husky", 11, 10, "Dog")
	a := animalOf(g, id)
	a.Food = animal.Full - 1000
	g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedCarcass, ID: c, X: 12, Y: 10}, uint64(g.Tick()))
	st, ok := g.stacks.Get(c)
	if !ok || a.Food != animal.Full || st.Yield == 0 || animal.StackNutrition(st) >= before {
		t.Fatalf("partial meal: food %d body %+v", a.Food, st)
	}
	spent := before - animal.StackNutrition(st)
	// wiki: Husky, Saturation (FOOD-3): a full adult bar is 0.86
	// nutrition, so a tenth of it consumes exactly 860 nutrition units.
	if spent != 860 {
		t.Fatalf("nutrition debit %d, want 860", spent)
	}
	beforeMeat, beforeLeather := animal.Butcher(old)
	afterMeat, afterLeather := animal.Butcher(st)
	if afterMeat.Qty >= beforeMeat.Qty || afterLeather > beforeLeather {
		t.Fatalf("butcher output grew after eating: %d/%d -> %d/%d", beforeMeat.Qty, beforeLeather, afterMeat.Qty, afterLeather)
	}
	var buf bytes.Buffer
	if err := g.Save(&buf, "partial carcass"); err != nil {
		t.Fatal(err)
	}
	h, _, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	_, after := alCarcass(t, h, animal.Cow, 12, 10)
	if animal.StackNutrition(after) != animal.StackNutrition(st) || after.Yield != st.Yield {
		t.Fatalf("reload changed body %+v -> %+v", st, after)
	}
}

// original tuning: two adjacent hungry wolves and one adult cow carcass.
func TestPackMealConservesCarcassNutrition(t *testing.T) {
	t.Parallel()
	g := alGame(30, 20)
	c := g.dropCorpse(animal.Cow, 12, 10)
	first, second := alWolf(t, g, 11, 10), alWolf(t, g, 13, 10)
	alHold(g, first, c)
	alHold(g, second, c)
	old, _ := g.stacks.Get(c)
	available := animal.StackNutrition(old)
	a, b := animalOf(g, first), animalOf(g, second)
	g.eat(first, &a, a.Feed, uint64(g.Tick()))
	afterB := animalOf(g, second)
	st, ok := g.stacks.Get(c)
	if !ok || a.Food != animal.Full || afterB.Food != animal.Full || st.Yield == 0 || animal.StackNutrition(st) >= available {
		t.Fatalf("shared meal: %d %d, body %+v", a.Food, afterB.Food, st)
	}
	debit := func(s animal.State, gain int) int {
		days := animal.AgeDays(s.Born, uint64(g.Tick()), s.Species, g.clock.Calendar())
		for n := 1; n <= available; n++ {
			if animal.MealAt(s.Species, days, n) >= gain {
				return n
			}
		}
		return available + 1
	}
	// Independently find each minimum sufficient integer meal; all remaining raw nutrition must be physical.
	want := debit(a, animal.Full-2000) + debit(b, afterB.Food-b.Food)
	if spent := available - animal.StackNutrition(st); spent != want {
		t.Fatalf("shared debit %d does not conserve both meals", spent)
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
