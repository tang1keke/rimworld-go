// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/domain/world/plant"

// PlantInfo is the native definition of one plant species. ID is the
// Command.Build SetZoneCrop and DesignateGrowZone take; ResearchKey is the
// key Map.Locked lists while the crop is still locked by research.
type PlantInfo struct {
	ID               uint8
	Name             string
	Crop             bool // sown in grow zones, harvested as produce, frost-killed
	ZoneSowable      bool // a grow zone can grow it (crops and sowable trees)
	FoodYield        bool // yields food, including animal feed
	YieldKind        string
	YieldCount       int
	NutritionPerUnit int // needs.Full units per harvested item
	Wood             int // wood from cutting a fully grown plant
	MinSkill         int // the Plants level a grower needs to sow it
	ResearchKey      string
}

func plantInfo(s plant.Species) PlantInfo {
	d := plant.DefOf(s)
	return PlantInfo{ID: uint8(s), Name: d.Name, Crop: d.Crop, ZoneSowable: d.ZoneSowable(), FoodYield: d.Yield > 0 && d.Yields.IsFood(),
		YieldKind: d.Yields.String(), YieldCount: d.Yield, NutritionPerUnit: d.Yields.Nutrition(),
		Wood: d.Wood, MinSkill: d.MinSkill, ResearchKey: "crop:" + d.Name}
}

// PlantDef is the definition of the species named name.
func PlantDef(name string) (PlantInfo, bool) {
	s, ok := plant.Parse(name)
	if !ok {
		return PlantInfo{}, false
	}
	return plantInfo(s), true
}

// PlantDefByID is the definition of the species Command.Build id names.
func PlantDefByID(id uint8) (PlantInfo, bool) {
	d := plant.DefOf(plant.Species(id))
	if d.Name == "" {
		return PlantInfo{}, false
	}
	return plantInfo(plant.Species(id)), true
}

// PlantGrowDays is the real days species takes from sown to ripe on soil of
// the given fertility (percent), 0 when it does not grow there.
func PlantGrowDays(species string, fertility int) float64 {
	s, ok := plant.Parse(species)
	if !ok {
		return 0
	}
	return plant.GrowDays(s, fertility)
}

// PlantTempFactor is the growth multiplier (permille) at tenthsC tenths of a
// degree Celsius.
func PlantTempFactor(tenthsC int) int { return plant.TempFactor(tenthsC) }

// PlantRouteKinds returns the actual Native species which change route
// cost when inserted or removed. Zero-cost plants (including ordinary
// crops) do not change the physical path solver's walk cost.
func PlantRouteKinds() []string {
	var kinds []string
	for id := 0; id < 256; id++ {
		d := plant.DefOf(plant.Species(id))
		if d.Name != "" && d.WalkCost > 100 {
			kinds = append(kinds, d.Name)
		}
	}
	return kinds
}
