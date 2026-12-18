// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import (
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/clock"
)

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
		// original tuning: the saved butcher yield is a finite food resource.
		nutrition := CarcassFood(Species(st.Animal))
		if st.Yield > 0 {
			nutrition = nutrition * int(st.Yield) / 1000 // original tuning: legacy yield is permille
		}
		return nutrition
	}
	return st.Kind.Nutrition()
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

// DevelopmentDays tracks maturity separately from chronological age.
// original tuning: delay is stored in quarter ticks; absent delay keeps the original stage.
func DevelopmentDays(s Species, born, delay, now uint64, policy ...clock.CalendarPolicy) int {
	if born == 0 {
		return AgeDays(born, now, s, policy...)
	}
	elapsed := int64(now - born)
	if elapsed <= 0 {
		return 0
	}
	lost := delay / 4
	if delay%4 != 0 {
		lost++
	}
	if lost >= uint64(elapsed) {
		return 0
	}
	return int(clock.Policy(policy...).BiologicalDays((uint64(elapsed) - lost) / clock.TicksPerDay))
}

// GrowthRate uses the existing nutrition-dependent production bands.
// original tuning: quarter-tick rates 0, 1, 2, 4 for development and gestation.
func GrowthRate(food int) uint64 {
	switch {
	case food <= 0:
		return 0
	case food < ProductFedFood/2:
		return 1
	case food < ProductFedFood:
		return 2
	default:
		return 4
	}
}

// AdvanceDevelopment records lost time during the current simulation tick.
// The clock advances after this tick, and mature animals stay mature.
func AdvanceDevelopment(a *State, now uint64, policy ...clock.CalendarPolicy) {
	if a.Born == 0 || NeedsFree(a.Species) || int64(now-a.Born) < 0 || a.Food >= ProductFedFood {
		return
	}
	if Adult(a.Species, DevelopmentDays(a.Species, a.Born, a.GrowthDelay, now, policy...)) {
		return
	}
	a.GrowthDelay += 4 - GrowthRate(a.Food)
}

// StateAdult reports maturity, including nutrition-dependent development.
func StateAdult(a State, now uint64, policy clock.CalendarPolicy) bool {
	return Adult(a.Species, DevelopmentDays(a.Species, a.Born, a.GrowthDelay, now, policy))
}

// StateMeal converts physical nutrition at the current development stage.
func StateMeal(a *State, now uint64, nutrition int, policy clock.CalendarPolicy) int {
	return MealAt(a.Species, DevelopmentDays(a.Species, a.Born, a.GrowthDelay, now, policy), nutrition)
}
