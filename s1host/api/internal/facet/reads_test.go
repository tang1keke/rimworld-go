// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
)

// TestReadsLeaveTheColonyAlone runs the readers that need no more than the
// colony, a person or a building on a map whose rooms are out of date.
func TestReadsLeaveTheColonyAlone(t *testing.T) {
	reads := map[string]func(c colony, pawn, bed entity.EntityID) any{
		"walk grid":        func(c colony, _, _ entity.EntityID) any { return BehaviorWalkGrid(c.g) },
		"terrain grid":     func(c colony, _, _ entity.EntityID) any { return BehaviorTerrainGrid(c.g) },
		"building power":   func(c colony, _, bed entity.EntityID) any { r, _ := BehaviorBuildingPower(c.g, uint64(bed)); return r },
		"power":            func(c colony, _, _ entity.EntityID) any { return BehaviorPowerGenerating(c.g) },
		"deep ore":         func(c colony, _, _ entity.EntityID) any { return BehaviorDeepOre(c.g) },
		"pump cells":       func(c colony, _, _ entity.EntityID) any { return BehaviorPumpCells(c.g) },
		"food cuts":        func(c colony, _, _ entity.EntityID) any { return BehaviorPendingFoodCuts(c.g) },
		"apparel policies": func(c colony, _, _ entity.EntityID) any { return BehaviorReadApparelPolicies(c.g) },
		"climate":          func(c colony, _, _ entity.EntityID) any { return BehaviorReadClimate(c.g) },
		"soil":             func(c colony, _, _ entity.EntityID) any { a, _, _ := BehaviorSoilFacts(c.g, 9, 9); return a },
		"research benches": func(c colony, _, _ entity.EntityID) any { return BehaviorResearchBenches(c.g) },
		"warm spot":        func(c colony, pawn, _ entity.EntityID) any { x, _, _ := BehaviorWarmSpot(c.g, pawn); return x },
		"items":            func(c colony, _, _ entity.EntityID) any { return BehaviorItemsReadOnly(c.g) },
		"plants":           func(c colony, _, _ entity.EntityID) any { return BehaviorVisiblePlantCensus(c.g) },
		"wood":             func(c colony, _, _ entity.EntityID) any { return BehaviorWoodCutCensus(c.g) },
		"light":            func(c colony, _, bed entity.EntityID) any { return BehaviorShining(c.g, uint64(bed)) },
		"architect":        func(c colony, _, _ entity.EntityID) any { return BehaviorArchitect(c.g) },
		"material":         func(c colony, _, _ entity.EntityID) any { return BehaviorMaterialFacts(c.g) },
		"resident work":    func(c colony, pawn, _ entity.EntityID) any { return BehaviorResidentWork(c.g, pawn) },
		"diets":            func(c colony, _, _ entity.EntityID) any { return BehaviorDiets(c.g) },
		"food reserve":     func(c colony, _, _ entity.EntityID) any { return BehaviorFoodReserve(c.g) },
		"recipes":          func(c colony, _, _ entity.EntityID) any { return BehaviorRecipeCatalog(c.g) },
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			c := stocked(t)
			pawn := game.S1MapPawnIDs(c.m)[0]
			c.g.BuildNow("bed", "wood", "south", 9, 11)
			if !game.S1MapRoomDirty(c.m) {
				t.Fatal("the rooms are up to date")
			}
			ids := game.S1MapBldgIDs(c.m)
			before := c.g.StateHash()
			first := read(c, pawn, ids[len(ids)-1])
			if c.g.StateHash() != before || !game.S1MapRoomDirty(c.m) {
				t.Errorf("the read changed the colony: %v", first)
			}
		})
	}
}
