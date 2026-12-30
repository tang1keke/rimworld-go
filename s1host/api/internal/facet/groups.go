// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/observe"
)

// Groups are the facets that are answered. One that no group names is unknown.
func Groups() []observe.Group {
	return slices.Concat(
		stockGroups(),
		plantGroups(),
		buildingGroups(),
		cellGroups(),
		pathGroups(),
		pawnGroups(),
		needGroups(),
		clinicalGroups(),
		workGroups(),
		animalGroups(),
		tacticalGroups(),
		placementGroups(),
		worldGroups(),
	)
}
