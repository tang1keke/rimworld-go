// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package forage

import (
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"sort"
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

// PartialCarcass reduces butcher yield along with direct nutrition. Zero
// yield denotes a legacy whole adult; fractions below one permille are consumed.
func PartialCarcass(st item.Stack, before, left int) (item.Stack, bool) {
	yield := int(st.Yield)
	if yield == 0 {
		yield = 1000 // original tuning: zero in legacy saves means one whole body
	}
	remaining := yield * left / before
	if remaining <= 0 {
		return st, false
	}
	st.Qty, st.Yield = 1, uint16(remaining)
	return st, true
}
