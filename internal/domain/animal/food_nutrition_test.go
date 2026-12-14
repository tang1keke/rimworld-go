// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import (
	"testing"

	"rimworld-go/internal/domain/economy/item"
)

// TestAnimalDailyNeed (FOOD-1, wiki: Cow, Alpaca): on the nutrition scale
// a cow eats about 0.86 a day and an alpaca 0.44; babies and juveniles
// eat 40 % and 75 % of that.
func TestAnimalDailyNeed(t *testing.T) {
	t.Parallel()
	perDay := func(s Species) int { return FoodPerDay * 100 / Meal(s, 100) }
	if c := perDay(Cow); c < 8500 || c > 8700 {
		t.Fatalf("cow eats %d a day, want about 8600", c)
	}
	if a := perDay(Alpaca); a < 4350 || a > 4450 {
		t.Fatalf("alpaca eats %d a day, want about 4400", a)
	}
	j, a := LifeOf(Cow).JuvenileDays, LifeOf(Cow).AdultDays
	if AgeHunger(Cow, j-1) != 400 || AgeHunger(Cow, j) != 750 || AgeHunger(Cow, a) != 1000 {
		t.Fatal("life-stage hunger: baby 40 %, juvenile 75 %, adult 100 %")
	}
}

// TestEggAndCarcassNutrition (FOOD-1, wiki: Egg): eggs feed by species, an
// untagged one as a chicken's; a carcass by its meat, never a mechanoid's
// wreck or a rotten one.
func TestEggAndCarcassNutrition(t *testing.T) {
	t.Parallel()
	for s, want := range map[Species]int{Chicken: 2500, Duck: 2500, Goose: 5000, Turkey: 5000, Ostrich: 6000} {
		if got := StackNutrition(item.Stack{Kind: item.Egg, Animal: uint8(s)}); got != want {
			t.Errorf("%v egg %d, want %d", s, got, want)
		}
	}
	if StackNutrition(item.Stack{Kind: item.Egg}) != 2500 || StackNutrition(item.Stack{Kind: item.Meal}) != 9000 {
		t.Fatal("an old egg is a chicken's; a meal its kind's")
	}
	deer := item.Stack{Kind: item.CorpseAnimal, Animal: uint8(Deer)}
	if !EdibleCorpse(deer) || StackNutrition(deer) != CarcassFood(Deer) {
		t.Fatal("a deer carcass feeds its meat")
	}
	for s := Species(0); s < numSpecies; s++ {
		if IsMech(s) && EdibleCorpse(item.Stack{Kind: item.CorpseAnimal, Animal: uint8(s)}) {
			t.Fatalf("%v wreck is edible", s)
		}
	}
	if EdibleCorpse(item.Stack{Kind: item.CorpseHuman}) {
		t.Fatal("human corpses stay uneaten")
	}
}

// TestProductBySaturation (FOOD-1, wiki: Saturation): products fill at
// 100 / 50 / 25 / 0 % for fed, hungry, ravenous and malnourished.
func TestProductBySaturation(t *testing.T) {
	t.Parallel()
	full := ProductPerDay(Cow, Full)
	if full <= 0 || ProductPerDay(Cow, ProductFedFood-1) != full/2 || ProductPerDay(Cow, ProductFedFood/2-1) != full/4 || ProductPerDay(Cow, 0) != 0 {
		t.Fatalf("cow product: %d %d %d %d", full, ProductPerDay(Cow, ProductFedFood-1), ProductPerDay(Cow, ProductFedFood/2-1), ProductPerDay(Cow, 0))
	}
}

func TestDogMetabolismBySpeciesAndStage(t *testing.T) {
	t.Parallel()
	// wiki: Husky, Labrador retriever, Yorkshire terrier, Saturation (FOOD-3).
	for _, tc := range []struct {
		s               Species
		capacity, daily int
	}{{Husky, 8600, 8000}, {Labrador, 7500, 6400}, {YorkshireTerrier, 3200, 2400}} {
		for _, stage := range []struct{ days, capacity, rate int }{{0, 600, 400}, {LifeOf(tc.s).JuvenileDays, 750, 750}, {LifeOf(tc.s).AdultDays, 1000, 1000}} {
			full := tc.capacity * stage.capacity / 1000
			if got := MealAt(tc.s, stage.days, full); got != Full {
				t.Fatalf("%s stage %d: food bar %d for %d nutrition", tc.s, stage.days, got, full)
			}
			daily := tc.daily * stage.rate / 1000
			if got := DailyNutrition(tc.s, stage.days); got != daily {
				t.Fatalf("%s stage %d: daily %d, want %d", tc.s, stage.days, got, daily)
			}
			want := daily * Full / full
			if got := HungerDrain(tc.s, stage.days); got < want-1 || got > want {
				t.Fatalf("%s stage %d: drain %d, want %d", tc.s, stage.days, got, want)
			}
		}
	}
}

// original tuning: synthetic wrapped birth tick and quarter-tick growth rates.
func TestGrowthDelayAccumulatesAtNutritionRates(t *testing.T) {
	born := BornAt(10, 100)
	a := State{Species: Goat, Born: born}
	for _, tc := range []struct {
		food int
		lost uint64
	}{
		{0, 4},
		{ProductFedFood/2 - 1, 3},
		{ProductFedFood / 2, 2},
		{ProductFedFood, 0},
	} {
		before := a.GrowthDelay
		a.Food = tc.food
		AdvanceDevelopment(&a, 10)
		if got := a.GrowthDelay - before; got != tc.lost {
			t.Fatalf("food %d: lost %d quarter ticks, want %d", tc.food, got, tc.lost)
		}
	}
	if age := DevelopmentDays(a.Species, a.Born, a.GrowthDelay, 10); age != 0 {
		t.Fatalf("wrapped birth tick: age %d", age)
	}
}

func TestCarcassResourceRetainsExactRemainderAndButcherShare(t *testing.T) {
	t.Parallel()
	// wiki: Corpse, Nutrition (Stat), Cow (FOOD-3): 5.2 per body-size unit, cow size 2.4.
	// original tuning: integer scale and synthetic legacy fractions and debits.
	for _, legacy := range []uint32{0, 1, 500, 1000} {
		st := item.Stack{Kind: item.CorpseAnimal, Qty: 1, Animal: uint8(Cow), Yield: legacy}
		want := 124800
		if legacy != 0 {
			want = want * int(legacy) / 1000
		}
		if got := StackNutrition(st); got != want {
			t.Fatalf("legacy yield %d: nutrition %d, want %d", legacy, got, want)
		}
		// Debits smaller than one legacy permille must never vanish.
		for _, debit := range []int{1, 3, 17, 71} {
			if debit >= want {
				break
			}
			want -= debit
			var ok bool
			st, ok = PartialCarcass(st, want)
			if got := StackNutrition(st); !ok || got != want {
				t.Fatalf("legacy %d debit %d: nutrition %d, want %d", legacy, debit, got, want)
			}
			meat, leather := Butcher(st)
			// wiki: Cow (FOOD-3), adult yields 336 meat and 96 leather.
			if meat.Qty != (336*want+62400)/124800 || leather != (96*want+62400)/124800 {
				t.Fatalf("remaining %d: butcher yields %d/%d", want, meat.Qty, leather)
			}
		}
		if _, ok := PartialCarcass(st, 0); ok {
			t.Fatal("empty body survived")
		}
	}
	// The largest living bodies exceed the old uint16 range.
	st := item.Stack{Kind: item.CorpseAnimal, Qty: 1, Animal: uint8(Elephant)}
	part, ok := PartialCarcass(st, CarcassFood(Elephant)-1)
	if !ok || StackNutrition(part) != CarcassFood(Elephant)-1 {
		t.Fatalf("large body truncated: %+v", part)
	}
}
