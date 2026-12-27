// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// PlantReadView is an optional, map-scoped ecology facet of ReadView.
type PlantReadView interface {
	Plants(mapID uint32) []Plant
	GrowZones(mapID uint32) []GrowZone
	Pots(mapID uint32) []Pot
}

// AnimalReadView is an optional, map-scoped animal husbandry facet.
type AnimalReadView interface {
	Animals(mapID uint32) []Animal
	Pens(mapID uint32) []Pen
}

// DietReadView is an optional food-policy facet.
type DietReadView interface {
	Diets(mapID uint32) []DietPolicy
}
