// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngen

import (
	"math"
	"testing"
)

func TestBiologicalAgeRateBounds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want int32
	}{
		{-5000, 0},
		{-1, 0},
		{0, 0},
		{500, 500},
		{1000, 1000},
		{2500, 2500},
		{10000, 10000},
		{10001, 10000},
		{50000, 10000},
	} {
		if got := BiologicalAgeRate(tc.in); got != tc.want {
			t.Errorf("BiologicalAgeRate(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestAdvanceBiologicalDayRates(t *testing.T) {
	t.Parallel()
	const start = 30 * DaysPerYear
	const steps = 121
	for _, tc := range []struct {
		rate       int32
		wantDays   int32
		wantRem    uint16
		wantBirths int
	}{
		{0, start, 0, 0},
		{500, start + 60, 500, 1},
		{1000, start + 121, 0, 2},
		{2500, start + 302, 500, 5},
		{10000, start + 1210, 0, 20},
	} {
		p := Pawn{AgeDays: start}
		births := 0
		for range steps {
			if b := p.AdvanceBiologicalDay(tc.rate); b > 0 {
				births++
			}
		}
		if p.AgeDays != tc.wantDays || p.AgeRemainder != tc.wantRem || births != tc.wantBirths {
			t.Errorf("rate %d: got days=%d rem=%d births=%d, want days=%d rem=%d births=%d",
				tc.rate, p.AgeDays, p.AgeRemainder, births, tc.wantDays, tc.wantRem, tc.wantBirths)
		}
	}
}

func TestAdvanceBiologicalDayKeepsRemainderAcrossRateChanges(t *testing.T) {
	t.Parallel()
	p := Pawn{AgeDays: 30 * DaysPerYear}
	if b := p.AdvanceBiologicalDay(500); b != 0 || p.AgeDays != 30*DaysPerYear || p.AgeRemainder != 500 {
		t.Fatalf("after 500: b=%d days=%d rem=%d", b, p.AgeDays, p.AgeRemainder)
	}
	for range 5 {
		if b := p.AdvanceBiologicalDay(0); b != 0 {
			t.Fatalf("zero rate crossed birthday %d", b)
		}
	}
	if p.AgeDays != 30*DaysPerYear || p.AgeRemainder != 500 {
		t.Fatalf("zero rate changed age or remainder: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if b := p.AdvanceBiologicalDay(2500); b != 0 || p.AgeDays != 30*DaysPerYear+3 || p.AgeRemainder != 0 {
		t.Fatalf("after 2500 with 500 rem: b=%d days=%d rem=%d", b, p.AgeDays, p.AgeRemainder)
	}
}

func TestAdvanceBiologicalDayBirthdayOnceWhenSkippedOrHeld(t *testing.T) {
	t.Parallel()
	// Jumping across the exact multiple still reports the birthday once.
	fast := Pawn{AgeDays: 40*DaysPerYear - 1}
	if got := fast.AdvanceBiologicalDay(2500); got != 40*DaysPerYear {
		t.Fatalf("fast jump birthday = %d, want %d (days=%d rem=%d)", got, 40*DaysPerYear, fast.AgeDays, fast.AgeRemainder)
	}
	if fast.AgeDays != 40*DaysPerYear+1 || fast.AgeRemainder != 500 {
		t.Fatalf("fast jump state: days=%d rem=%d", fast.AgeDays, fast.AgeRemainder)
	}
	if got := fast.AdvanceBiologicalDay(2500); got != 0 {
		t.Fatalf("second fast step reported birthday %d", got)
	}

	// Lingering on a birthday day at half rate fires the birthday only on crossing.
	slow := Pawn{AgeDays: 40*DaysPerYear - 1, AgeRemainder: 500}
	if got := slow.AdvanceBiologicalDay(500); got != 40*DaysPerYear {
		t.Fatalf("slow crossing birthday = %d, want %d", got, 40*DaysPerYear)
	}
	if got := slow.AdvanceBiologicalDay(500); got != 0 {
		t.Fatalf("staying on birthday day fired again: %d", got)
	}
	if slow.AgeDays != 40*DaysPerYear || slow.AgeRemainder != 500 {
		t.Fatalf("slow lingering state: days=%d rem=%d", slow.AgeDays, slow.AgeRemainder)
	}

	// Corrupt remainder and int32 saturation are bounded safely.
	capPawn := Pawn{AgeDays: math.MaxInt32 - 1, AgeRemainder: 5000}
	capPawn.AdvanceBiologicalDay(10000)
	if capPawn.AgeDays != math.MaxInt32 || capPawn.AgeRemainder >= ageRateScale {
		t.Fatalf("saturation: days=%d rem=%d", capPawn.AgeDays, capPawn.AgeRemainder)
	}
}
