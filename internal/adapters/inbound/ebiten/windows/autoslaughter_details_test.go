// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"math"
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/application/game"
)

func TestDetailedCapStepperBeyondLegacyRange(t *testing.T) {
	for _, test := range []struct {
		value int
		up    bool
		want  int
		ok    bool
	}{
		{-1, true, 0, true},
		{30, true, 31, true},
		{40, true, 41, true},
		{40, false, 39, true},
		{math.MaxInt, true, math.MaxInt, false},
		{-1, false, -1, false},
	} {
		got, ok := stepDetailedCap(test.value, test.up, 1)
		if ok != test.ok || got != test.want {
			t.Errorf("stepDetailedCap(%d, %v) = %d, %v; want %d, %v", test.value, test.up, got, ok, test.want, test.ok)
		}
	}
	if got, ok := stepDetailedCap(40, true, 100); !ok || got != 140 {
		t.Fatalf("bulk increase: %d, %v", got, ok)
	}
	if got, ok := stepDetailedCap(math.MaxInt-1, true, 1000); !ok || got != math.MaxInt {
		t.Fatalf("bulk overflow: %d, %v", got, ok)
	}
	if got, ok := stepDetailedCap(40, false, 100); !ok || got != -1 {
		t.Fatalf("bulk decrease: %d, %v", got, ok)
	}
	if got, ok := StepCap(30, true); ok || got != 31 {
		t.Fatalf("legacy cap boundary changed: %d, %v", got, ok)
	}
}

func TestDetailedYoungSummary(t *testing.T) {
	for _, test := range []struct {
		males, females int
		want           string
	}{
		{-1, -1, "-/-"},
		{0, -1, "0/-"},
		{-1, 3, "-/3"},
		{4, 8, "4/8"},
	} {
		if got := detailedYoungSummary(test.males, test.females); got != test.want {
			t.Errorf("young male/female caps = %q, want %q", got, test.want)
		}
	}
}

// original tuning: three unmarked young of each sex, two protected females,
// one already marked male. The suggested split must leave room for the
// protected females and preserve the former combined limit.
func TestAutoSlaughterDraftAndPreview(t *testing.T) {
	animals := []game.AnimalView{
		{Species: "goat", CullCategory: 3},
		{Species: "goat", CullCategory: 3},
		{Species: "goat", CullCategory: 3},
		{Species: "goat", CullCategory: 4, BondID: 1},
		{Species: "goat", CullCategory: 4, BondID: 2, Pregnant: true},
		{Species: "goat", CullCategory: 4},
		{Species: "goat", CullCategory: 3, Designated: true},
		{Species: "goat"}, // wild or no longer live
		{Species: "cow", CullCategory: 3},
	}
	row := autoRow{species: "goat", caps: [3]int{-1, -1, 3}}
	c := autoDraft(row, animals)
	if c.MaxTotal != 7 || c.MaxYoungMales != 1 || c.MaxYoungFemales != 2 {
		t.Fatalf("conversion defaults: %+v", c)
	}
	p := autoPopulation(animals, "goat", c)
	if p.Counts != ([5]int{6, 0, 0, 3, 3}) || p.Eligible != ([5]int{4, 0, 0, 3, 1}) || p.Marked != 1 {
		t.Fatalf("population: %+v", p)
	}
	if plan := p.Plan(autoDetailedCaps(c)); plan != ([5]int{0, 0, 0, 2, 1}) {
		t.Fatalf("legacy limit preview: %v", plan)
	}
	c.MaxTotal, c.MaxYoungMales, c.MaxYoungFemales = 0, -1, -1
	if plan := p.Plan(autoDetailedCaps(c)); plan != ([5]int{4, 0, 0, 0, 0}) {
		t.Fatalf("protected total-only preview: %v", plan)
	}
	c.AllowBonded = true
	p = autoPopulation(animals, "goat", c)
	if plan := p.Plan(autoDetailedCaps(c)); plan != ([5]int{5, 0, 0, 0, 0}) {
		t.Fatalf("bond allowance must keep pregnancy protection: %v", plan)
	}
	c.AllowPregnant = true
	p = autoPopulation(animals, "goat", c)
	if plan := p.Plan(autoDetailedCaps(c)); plan != ([5]int{6, 0, 0, 0, 0}) {
		t.Fatalf("both allowances preview: %v", plan)
	}
}

// A policy draft belongs to the map on which it was opened. Switching maps
// closes the editor before the new map's herd can be previewed or edited.
func TestAutoSlaughterDraftCannotCrossMaps(t *testing.T) {
	sh, w := newFake()
	sh.env.Game = fakeReader{}
	sh.world.AutoSlaughter = []game.AutoSlaughterView{{Species: "chicken", Detailed: true, MaxTotal: 2}}
	sh.env.ViewedMap = 3
	w.Animals().autoOpenDetails("chicken")
	if w.KitID() != AutoSlaughterDetailModalID {
		t.Fatal("detailed editor did not open")
	}
	originalDraw := w.modal.Draw
	sh.env.ViewedMap = 4
	sh.world.AutoSlaughter = []game.AutoSlaughterView{{Species: "chicken", Detailed: true, MaxTotal: 12}}
	originalDraw(gfx.Rect{X: 10, Y: 10, W: 520, H: 460})
	if w.KitID() != AutoSlaughterModalID || len(sh.cmds) != 0 {
		t.Fatalf("map switch retained draft or emitted commands: %s %+v", w.KitID(), sh.cmds)
	}
	c := autoDetailedCommand("chicken", game.AutoSlaughterView{MaxTotal: 2}, 3)
	if !c.MapSet || c.Map != 3 || c.Count != 2 {
		t.Fatalf("draft command lost its source map: %+v", c)
	}
}
