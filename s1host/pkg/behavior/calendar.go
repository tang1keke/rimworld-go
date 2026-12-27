// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// Calendar is the native date and its units at the snapshot's tick.
type Calendar struct {
	Year, Quadrum, Day, Hour      int
	QuadrumDays, QuadrumsPerYear  int
	TicksPerHour, TicksPerDay     int
	TicksPerQuadrum, TicksPerYear int
}

// MonthAt is the quadrum (0..QuadrumsPerYear-1) that tick falls in, counted
// from tick 0.
func (c Calendar) MonthAt(tick uint64) int {
	if c.TicksPerQuadrum <= 0 || c.QuadrumsPerYear <= 0 {
		return 0
	}
	return int(tick/uint64(c.TicksPerQuadrum)) % c.QuadrumsPerYear
}
