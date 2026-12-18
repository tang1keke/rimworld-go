// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package forage

import (
	"sort"

	"rimworld-go/internal/domain/animal"
)

// CarcassBite debits raw nutrition and returns the actual bar gain. The
// original tuning of integer meal conversion is preserved for every species.
func CarcassBite(s animal.Species, days, room, available int) (used, gain int) {
	if room <= 0 || available <= 0 {
		return 0, 0
	}
	gain = min(room, animal.MealAt(s, days, available))
	if gain <= 0 {
		return 0, 0
	}
	used = sort.Search(available, func(i int) bool { return animal.MealAt(s, days, i+1) >= gain }) + 1
	return used, gain
}
