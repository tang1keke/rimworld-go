// SPDX-License-Identifier: GPL-3.0-only

package modapi

import "rimworld-go/internal/domain/animal"

// LooseDogMinimumDailyNutrition is a conservative bound for dogs that do
// not graze or hunt. Account for the youngest life stage and the lowest
// resting hunger rate, even if the current life stage is not observed.
func LooseDogMinimumDailyNutrition(species string) (int, bool) {
	s, ok := animal.ParseSpecies(species)
	if !ok {
		return 0, false
	}
	switch s {
	case animal.Labrador, animal.YorkshireTerrier, animal.Husky:
		return animal.DailyNutrition(s, 0) / 2, true
	default:
		return 0, false
	}
}
