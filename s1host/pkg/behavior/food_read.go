// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "maps"

// FoodReserve is the native potential human-edible stocked nutrition
// before individual diet policy decisions. Its denominator counts people,
// not livestock, so animal-only feed is excluded. Availability preserves
// the original home reach, claims, spoilage and accessible pack rules;
// this aggregate is not a guarantee that every person's menu admits it.
// DaysTenths is diet.Days(Nutrition, Eaters).
type FoodReserve struct {
	Nutrition  int
	Eaters     int
	DaysTenths int
	// FreeKindNutrition is the complete current loose, visible, unspoiled,
	// unclaimed-quantity food stock by original kind, using native home reach.
	// Unlike Nutrition it does not include carried packs or haul claims.
	// Nil is unknown, not an empty census.
	FreeKindNutrition map[string]int
}

func (r FoodReserve) Equal(other FoodReserve) bool {
	return r.Nutrition == other.Nutrition && r.Eaters == other.Eaters && r.DaysTenths == other.DaysTenths &&
		(r.FreeKindNutrition == nil) == (other.FreeKindNutrition == nil) && maps.Equal(r.FreeKindNutrition, other.FreeKindNutrition)
}

func (r FoodReserve) Clone() FoodReserve {
	r.FreeKindNutrition = maps.Clone(r.FreeKindNutrition)
	return r
}

// ForageCandidate is a wild plant that yields food, including animal-feed hay.
// ReachablePawns contains living, non-visitor colony pawns that can reach
// its harvest cell using the native movement-region rules.
type ForageCandidate struct {
	ID               uint64
	X, Y             int
	Species          string
	FoodKind         string
	NutritionPerUnit int
	Harvestable      bool
	Designated       bool
	Visible          bool
	Reachable        bool
	HomeReachable    bool // home-anchor path, independently of a pawn's area
	ReachablePawns   []uint64
}

// GrowZone is one grow zone: ID is the zone id SetZoneCrop, SetZoneSow and
// SetZoneCut take (Command.Target), Species the plant it grows, AllowSow
// and AllowCut the player's switches. Planted counts the plants standing on
// its cells and Harvestable the ones ripe now.
type GrowZone struct {
	ID                   uint16
	Name                 string
	Species              string
	AllowSow, AllowCut   bool
	Cells                []Cell
	Planted, Harvestable int
}

// TroughContents is the feed held in a pen's troughs, in items: Plant what
// plant eaters take (crops, hay, straw), Meat meat and fish, Kibble kibble
// (every eater).
type TroughContents struct {
	Plant, Meat, Kibble int
}
