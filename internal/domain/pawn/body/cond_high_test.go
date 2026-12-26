// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package body

import "testing"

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
