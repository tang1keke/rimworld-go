// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngen

import (
	"math"

	"rimworld-go/internal/domain/pawn/stat"
	"rimworld-go/internal/domain/pawn/trait"
)

const (
	// Biological age rate default, scale and upper bound in permille (original tuning).
	DefaultBiologicalAgeRate = 1000  // original tuning
	ageRateScale             = 1000  // original tuning
	MaxBiologicalAgeRate     = 10000 // original tuning
)

// BiologicalAgeRate bounds a composed stat to 0..MaxBiologicalAgeRate.
func BiologicalAgeRate(rate int32) int32 { return min(max(rate, 0), MaxBiologicalAgeRate) }

// PawnBiologicalAgeRate returns p's bounded biological age rate from its bio
// layers plus any extra stat mods.
func PawnBiologicalAgeRate(p Pawn, tb trait.Book, extra ...stat.Mod) int32 {
	return BiologicalAgeRate(Stats(p, tb).Apply(extra...)[stat.BiologicalAgeRate])
}

// AdvanceBiologicalDay steps one biological calendar day at rate (permille).
// It returns the crossed biological birthday in whole days, or 0 if none was
// crossed. At most ten biological days advance per step, so at most one
// birthday can be crossed. Fractional progress stays in AgeRemainder.
func (p *Pawn) AdvanceBiologicalDay(rate int32) int {
	rate = BiologicalAgeRate(rate)
	if rate == 0 {
		return 0
	}
	before := p.AgeYears()
	total := int32(min(p.AgeRemainder, ageRateScale-1)) + rate
	p.AgeDays = int32(min(int64(p.AgeDays)+int64(total/ageRateScale), math.MaxInt32))
	p.AgeRemainder = uint16(total % ageRateScale)
	if after := p.AgeYears(); after > before {
		return after * DaysPerYear
	}
	return 0
}
