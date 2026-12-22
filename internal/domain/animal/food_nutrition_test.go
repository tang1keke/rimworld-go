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

// Every meal takes exactly its nutrition from a body, and butchery gives
// the uneaten share. wiki: Corpse, Nutrition (Stat), Cow (FOOD-3): 5.2 per
// unit of body size, a cow 2.4; 336 meat and 96 leather.
func TestCarcassMealsAndButcheryShareOneBody(t *testing.T) {
	t.Parallel()
	const cow = 124800
	for _, yield := range []uint16{0, 1, 500, 1000} {
		st := item.Stack{Kind: item.CorpseAnimal, Qty: 3, Animal: uint8(Cow), Carcass: item.Carcass{Yield: yield}}
		permille := int(yield)
		if yield == 0 {
			permille = 1000
		}
		left := cow * permille / 1000
		for _, meal := range []int{1, 3, 17, 71} { // under a permille of the body
			left -= meal
			var ok bool
			if st, ok = EatCarcass(st, meal); !ok || st.Qty != 1 || st.Yield != yield || StackNutrition(st) != left {
				t.Fatalf("yield %d, meal %d: %+v holds %d, want %d", yield, meal, st, StackNutrition(st), left)
			}
		}
		if _, ok := EatCarcass(st, left); ok {
			t.Fatalf("yield %d: an eaten up body is still there", yield)
		}
	}
	// the uneaten share of 336 and 96, rounded to nearest
	for _, tc := range []struct{ left, meat, leather int }{
		{cow, 336, 96}, {cow / 2, 168, 48}, {650, 2, 1}, {649, 2, 0}, {558, 2, 0}, {557, 1, 0}, {185, 0, 0},
	} {
		st, _ := EatCarcass(item.Stack{Kind: item.CorpseAnimal, Qty: 1, Animal: uint8(Cow)}, cow-tc.left)
		if meat, leather := Butcher(st); meat.Qty != tc.meat || leather != tc.leather {
			t.Errorf("%d left: %d meat and %d leather, want %d and %d", tc.left, meat.Qty, leather, tc.meat, tc.leather)
		}
	}
	whole := item.Stack{Kind: item.CorpseAnimal, Qty: 1, Animal: uint8(Elephant)}
	if st, ok := EatCarcass(whole, CarcassFood(Elephant)-1); !ok || StackNutrition(st) != 1 {
		t.Fatalf("the largest body: %+v", st)
	}
}
