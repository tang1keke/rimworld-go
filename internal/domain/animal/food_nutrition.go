// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import "rimworld-go/internal/domain/economy/item"

// EggNutrition is the nutrition of one egg laid by species s (FOOD-1,
// wiki: Egg: chicken, duck, cobra, iguana and tortoise 0.25; goose,
// turkey, cassowary and emu 0.5; ostrich 0.6).
func EggNutrition(s Species) int {
	switch s {
	case Goose, Turkey, Cassowary, Emu:
		return 5000
	case Ostrich:
		return 6000
	}
	return item.Egg.Nutrition()
}

// StackNutrition is what one unit of stack st feeds a pawn: an egg by the
// species that laid it (Stack.Animal; 0, a deer, lays none: an egg from
// before FOOD-1 counts as a chicken's), a carcass by its meat
// (CarcassFood), anything else by its kind.
func StackNutrition(st item.Stack) int {
	switch {
	case (st.Kind == item.Egg || st.Kind == item.FertileEgg) && st.Animal != 0: // FOOD-3: fertilized eggs are eaten too
		return EggNutrition(Species(st.Animal))
	case st.Kind == item.CorpseAnimal:
		if !EdibleCorpse(st) {
			return 0
		}
		left, _ := CarcassLeft(st)
		return left
	}
	return st.Kind.Nutrition()
}

// CarcassLeft is the nutrition left in one body of animal corpse st, and
// what it held untouched: a whole adult's (CarcassFood) at its yield.
func CarcassLeft(st item.Stack) (left, whole int) {
	whole = CarcassFood(Species(st.Animal))
	if st.Yield > 0 {
		whole = whole * int(st.Yield) / 1000 // permille
	}
	return max(0, whole-int(st.Eaten)), whole
}

// EatCarcass is one body of st after a meal of nutrition used; false when
// nothing is left of it.
func EatCarcass(st item.Stack, used int) (item.Stack, bool) {
	st.Qty = 1
	st.Eaten += uint32(used)
	left, _ := CarcassLeft(st)
	return st, left > 0
}

// StackFeedValue is one item of stack st as food for diet d; an egg feeds
// what its layer's egg holds.
func StackFeedValue(d Diet, st item.Stack) int {
	if v := FeedValue(d, st.Kind); v <= 0 || st.Kind != item.Egg {
		return v
	}
	return StackNutrition(st)
}

// EdibleCorpse reports a carcass a malnourished pawn may eat (wiki:
// Malnutrition: anything, corpses too): an animal's, not rotten, never a
// mechanoid's wreck. Human corpses stay uneaten (cannibals are FOOD-4's).
func EdibleCorpse(st item.Stack) bool {
	return st.Kind == item.CorpseAnimal && BodySize(Species(st.Animal)) > 0 && !IsMech(Species(st.Animal)) && !st.Rotten()
}

// AgeHunger is the hunger rate (permille) of an animal of species s aged
// days: a baby 400, a juvenile 750, an adult 1000. wiki: Saturation
// (life-stage factors); the stages are the species' (breeding.go).
func AgeHunger(s Species, days int) int {
	switch {
	case Adult(s, days):
		return 1000
	case !Juvenile(s, days):
		return 400
	}
	return 750
}
