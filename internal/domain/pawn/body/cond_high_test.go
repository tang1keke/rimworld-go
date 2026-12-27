// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package body

import (
	"testing"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
)

// TestDrugEffectsOnTheBody (MED-15): each high and withdrawal changes pain,
// capacities and needs by its wiki numbers, and nothing once it is gone.
func TestDrugEffectsOnTheBody(t *testing.T) {
	t.Parallel()
	type row struct{ pain, cons, move, sight, manip, pump, hunger, rest int32 }
	for _, c := range []struct {
		k    CondKind
		want row
	}{
		{CondAshFlakeHigh, row{50, 1000, 1000, 1000, 1000, 1000, 1000, 330}},
		{CondSilverdustHigh, row{50, 1000, 1150, 1000, 1000, 1000, 1000, 330}},
		{CondBattleTonicHigh, row{10, 1200, 1500, 1350, 1000, 1000, 1000, 1000}},
		{CondRefinedLeafWithdrawal, row{100, 800, 600, 1000, 600, 1000, 1000, 1300}},
		{CondBattleTonicWithdrawal, row{300, 0, 0, 800, 0, 800, 1500, 1300}},
	} {
		// pain 100 is the most that costs no consciousness
		b := Body{Wounds: []Wound{{Part: Torso, Dmg: 8, Kind: Bruise}}}
		if !SetDrugEffect(&b, c.k, 700, 1) || SetDrugEffect(&b, c.k, 600, 2) || len(b.Conds) != 1 || b.Conds[0].Sev != 600 {
			t.Fatalf("%d: it comes once, then only its severity moves: %+v", c.k, b.Conds)
		}
		h, r := NeedRates(&b, 1000, 1000, false)
		got := row{b.Pain(), b.Capacity(Consciousness), b.Capacity(Moving), b.Capacity(Sight), b.Capacity(Manipulation), b.Capacity(BloodPumping), h, r}
		if c.k == CondBattleTonicWithdrawal { // pain and weak pumping weigh on these too
			if got.cons >= 800 || got.move >= got.cons-400 || got.manip >= got.cons {
				t.Errorf("battle tonic withdrawal: %+v", got)
			}
			got.cons, got.move, got.manip = 0, 0, 0
		}
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", DefOfCond(c.k).Label, got, c.want)
		}
		if !DrugAffected(&b) || !SetDrugEffect(&b, c.k, 0, 3) || SetDrugEffect(&b, c.k, 0, 3) || b.Conds != nil || b.Pain() != 100 {
			t.Errorf("%s: gone without a trace, %+v", DefOfCond(c.k).Label, b.Conds)
		}
	}
}

// TestTonicKeepsOverdoseCap: whichever came first, a battle tonic's boost
// does not wake a colonist whom an overdose has knocked out.
func TestTonicKeepsOverdoseCap(t *testing.T) {
	t.Parallel()
	for _, first := range []bool{true, false} {
		var b Body
		if first {
			SetDrugEffect(&b, CondBattleTonicHigh, 500, 0)
		}
		RaiseOverdose(&b, 900, 0)
		SetDrugEffect(&b, CondBattleTonicHigh, 500, 0)
		if got := b.Capacity(Consciousness); got != 100 {
			t.Errorf("tonic first %v: consciousness %d, want 100", first, got)
		}
	}
}

// TestRaiseOverdose: a major overdose lifts a lower one to its severity and
// leaves a higher one alone.
func TestRaiseOverdose(t *testing.T) {
	t.Parallel()
	var b Body
	b.AddOverdose(300, 0)
	if RaiseOverdose(&b, 870, 1) != 870 || b.OverdoseStage() != OverdoseStageExtreme || RaiseOverdose(&b, 850, 2) != 870 {
		t.Fatalf("%+v", b.Conds)
	}
}

// TestDrugEffectsAreNoIllness: a high heads the Health tab neither as an
// illness nor over one.
func TestDrugEffectsAreNoIllness(t *testing.T) {
	t.Parallel()
	var b Body
	SetDrugEffect(&b, CondAshFlakeHigh, 700, 0)
	if !AgingHeads(&b) || AgingHeadline(&b, "Healthy", 0) != "Healthy" {
		t.Fatalf("headline %q", AgingHeadline(&b, "Healthy", 0))
	}
	b.AddCond(Condition{Kind: CondFlu, Part: Torso, Sev: 100})
	if AgingHeads(&b) || ConditionHeadline(&b, false) != "Flu: winning" {
		t.Fatalf("headline %q", ConditionHeadline(&b, false))
	}
}

// capGone lists, per capacity, the parts without which it is nothing.
var capGone = map[Capacity][][]Part{
	Consciousness:   {{Brain}},
	Moving:          {{Spine}, {LegL, LegR}, {FootL, FootR}, {LegL, FootR}},
	Manipulation:    {{ArmL, ArmR}, {HandL, HandR}, {ArmR, HandL}},
	Sight:           {{EyeL, EyeR}},
	Hearing:         {{EarL, EarR}},
	Talking:         {{Jaw}, {Tongue}},
	Breathing:       {{LungL, LungR}},
	BloodPumping:    {{Heart}},
	BloodFiltration: {{KidneyL, KidneyR}, {Liver}},
	Digestion:       {{Stomach, Liver}},
}

// lift is a condition that adds 500 to capacity c and nothing else.
func lift(c Capacity) condLookup {
	return func(CondKind) CondDef {
		return CondDef{Stages: []Stage{{Mods: CapMods{{Cap: c, Off: 500}}}}}
	}
}

// TestOffsetsStandInForNoPart: no offset lifts a capacity whose parts are gone,
// for any capacity and every body plan; where a part is only hurt, or one of a
// pair is left, it counts in full.
func TestOffsetsStandInForNoPart(t *testing.T) {
	t.Parallel()
	high := []Condition{{Kind: CondBattleTonicHigh, Sev: 500}}
	for c := Capacity(0); c < NumCaps; c++ {
		if len(capGone[c]) == 0 {
			t.Fatalf("capacity %d: no parts listed", c)
		}
		for _, gone := range capGone[c] {
			b := Body{Conds: high}
			for _, p := range gone {
				b.destroy(p)
			}
			if got := b.capacity(c, lift(c)); got != 0 {
				t.Errorf("capacity %d without %v: %d, want 0", c, gone, got)
			}
			b = Body{Wounds: []Wound{{Part: gone[0], Dmg: 1, Kind: Bruise}}}
			hurt := b.Capacity(c)
			b.Conds = high
			if got := b.capacity(c, lift(c)); hurt <= 0 || got != hurt+500 {
				t.Errorf("capacity %d with %v hurt: %d, want %d and the whole 500", c, gone[0], got, hurt)
			}
			if len(gone) < 2 {
				continue
			}
			b = Body{}
			b.destroy(gone[0])
			left := b.Capacity(c)
			b.Conds = high
			if got := b.capacity(c, lift(c)); left <= 0 || got != left+500 {
				t.Errorf("capacity %d without %v only: %d, want %d and the whole 500", c, gone[0], got, left)
			}
		}
	}
	for a := Quadruped; a < NumAnatomies; a++ {
		for c := Capacity(0); c < NumCaps; c++ {
			b := Body{Anatomy: a, Conds: high}
			parts := planOf(a).caps[c].parts()
			if c == Consciousness {
				parts = []Part{planOf(a).brain}
			}
			if len(parts) == 0 {
				continue // no part serves it: it stays full
			}
			for _, p := range parts {
				b.destroy(p)
			}
			if got := b.capacity(c, lift(c)); got != 0 {
				t.Errorf("%s, capacity %d with its parts gone: %d, want 0", a, c, got)
			}
		}
	}
}

// TestHighsWalkNobodyWithoutLegs: under both highs at once a body that cannot
// move is down and a blind one stays blind; a spinal brace gives the legs back,
// highs and all.
func TestHighsWalkNobodyWithoutLegs(t *testing.T) {
	t.Parallel()
	down := func(b *Body) bool {
		return health.BodyDowns(b.Capacity(Consciousness), b.Capacity(Moving), b.Pain(), health.PainShock)
	}
	for _, gone := range capGone[Moving] {
		var b Body
		SetDrugEffect(&b, CondSilverdustHigh, 500, 0)
		SetDrugEffect(&b, CondBattleTonicHigh, 500, 0)
		if b.Capacity(Moving) != 1650 || down(&b) {
			t.Fatalf("a whole body: moving %d", b.Capacity(Moving))
		}
		for _, p := range gone {
			b.destroy(p)
		}
		b.Fresh, b.Wounds = 0, nil // the stumps have healed
		if b.Capacity(Moving) != 0 || !down(&b) {
			t.Errorf("without %v: moving %d, down %v", gone, b.Capacity(Moving), down(&b))
		}
	}
	var b Body
	SetDrugEffect(&b, CondBattleTonicHigh, 500, 0)
	b.destroy(EyeL)
	b.destroy(EyeR)
	if b.Capacity(Sight) != 0 {
		t.Errorf("blind: sight %d", b.Capacity(Sight))
	}
	b.destroy(Spine)
	if !b.InstallReplacement(Spine, item.SpinalBrace) || b.Capacity(Moving) != 1500 {
		t.Errorf("spinal brace: moving %d, want 1500", b.Capacity(Moving))
	}
}
