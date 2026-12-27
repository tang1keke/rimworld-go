// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/orders"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/modapi"
)

var (
	nativeObsWoodIdentity    = nativeObservationFamily(modapi.ObservationFacetWoodCut, "ID")
	nativeObsWoodPosition    = nativeObservationFamily(modapi.ObservationFacetWoodCut, "X")
	nativeObsWoodGrowth      = nativeObservationFamily(modapi.ObservationFacetWoodCut, "Mature")
	nativeObsWoodDesignation = nativeObservationFamily(modapi.ObservationFacetWoodCut, "ClaimOwner")
	nativeObsWoodYield       = nativeObservationFamily(modapi.ObservationFacetWoodCut, "WoodYield")
	nativeObsWoodMask        = nativeObsWoodIdentity | nativeObsWoodPosition | nativeObsWoodGrowth | nativeObsWoodDesignation | nativeObsWoodYield
)

func observationWorkFoodFieldsVisiblePlants(g *game.Game, m *game.S1MapState, facet modapi.FacetID, id uint64, mask modapi.FamilyMask) (map[string]any, bool) {
	if m == nil {
		return nil, false
	}
	p, ok := game.S1MapPlants(m).Get(entity.EntityID(id))
	if !ok || !observationPlantVisible(m, &p) {
		return nil, false
	}
	fields := make(map[string]any)
	if mask&nativeObsVisiblePlantIdentity != 0 {
		fields["ID"], fields["Species"] = id, p.Species.String()
	}
	if mask&nativeObsVisiblePlantPosition != 0 {
		fields["X"], fields["Y"] = p.X, p.Y
	}
	if mask&nativeObsVisiblePlantGrowth != 0 {
		fields["Harvestable"] = p.Harvestable()
	}
	if mask&nativeObsVisiblePlantDesignation != 0 {
		fields["Designated"], fields["Cut"] = p.Designated, p.Cut
	}
	if mask&nativeObsVisiblePlantDisease != 0 {
		fields["BlightKnown"], fields["Blighted"] = true, p.Blight > 0
	}
	if mask&nativeObsVisiblePlantZone != 0 {
		fields["ZoneID"], fields["Sown"] = observationGrowZoneID(m, p.X, p.Y), p.Zone
	}
	return fields, true
}

func observationWoodCutFields(m *game.S1MapState, id uint64, mask modapi.FamilyMask) (map[string]any, bool) {
	if m == nil {
		return nil, false
	}
	p, ok := game.S1MapPlants(m).Get(entity.EntityID(id))
	if !ok || !observationPlantVisible(m, &p) || !isWoodCensusPlant(p) {
		return nil, false
	}
	fields := make(map[string]any)
	if mask&nativeObsWoodIdentity != 0 {
		fields["ID"], fields["Species"], fields["Tree"] = id, p.Species.String(), orders.Tree(p)
	}
	if mask&nativeObsWoodPosition != 0 {
		fields["X"], fields["Y"] = p.X, p.Y
	}
	if mask&nativeObsWoodGrowth != 0 {
		fields["Mature"], fields["Choppable"] = p.Ripe(), orders.Choppable(p)
	}
	if mask&nativeObsWoodDesignation != 0 {
		var owner entity.EntityID
		if r := game.S1MapReserve(m); r != nil {
			owner, _ = r.EntityOwner(entity.EntityID(id))
		}
		fields["Cut"], fields["ClaimOwner"] = p.Cut, uint64(owner)
	}
	if mask&nativeObsWoodYield != 0 {
		fields["WoodYield"], fields["CutWork"] = p.WoodYield(), plant.DefOf(p.Species).CutWork
	}
	return fields, true
}
