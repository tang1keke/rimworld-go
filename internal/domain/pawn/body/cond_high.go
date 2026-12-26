// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package body

import "slices"

// Hard drugs on the body (MED-15): what an acting high and a withdrawal do to
// the capacities, pain, tiredness and hunger. The drug state owns when they
// come and go (game/dose sets them with SetDrugEffect); none races immunity,
// takes a tend or has more than one stage, so there is nothing to flap.
// wiki: Flake, Yayo, Go-juice, Psychite.
var condsHigh = []CondEntry{
	{CondAshFlakeHigh, CondDef{Label: "ash flake high", NoImmunity: true,
		Stages: []Stage{{PainMul: 500, RestMul: 330}}}}, // wiki: Flake
	{CondSilverdustHigh, CondDef{Label: "silverdust high", NoImmunity: true,
		Stages: []Stage{{PainMul: 500, RestMul: 330, Mods: CapMods{{Cap: Moving, Off: 150}}}}}}, // wiki: Yayo
	{CondBattleTonicHigh, CondDef{Label: "battle tonic high", NoImmunity: true,
		Stages: []Stage{{PainMul: 100, Mods: CapMods{ // wiki: Go-juice
			{Cap: Consciousness, Off: 200}, {Cap: Sight, Off: 350}, {Cap: Moving, Off: 500}}}}}},
	{CondRefinedLeafWithdrawal, CondDef{Label: "refined leaf withdrawal", NoImmunity: true,
		Stages: []Stage{{RestMul: 1300, Mods: CapMods{ // wiki: Psychite
			{Cap: Consciousness, Off: -200}, {Cap: Moving, Off: -200}, {Cap: Manipulation, Off: -200}}}}}},
	{CondBattleTonicWithdrawal, CondDef{Label: "battle tonic withdrawal", NoImmunity: true,
		Stages: []Stage{{PainMul: 3000, RestMul: 1300, HungerAdd: 500, Mods: CapMods{ // wiki: Go-juice
			{Cap: Consciousness, Off: -200}, {Cap: Moving, Off: -500}, {Cap: Sight, Off: -200},
			{Cap: BloodPumping, Off: -200}, {Cap: Manipulation, Off: -100}}}}}},
}

// IsDrugEffect reports a hard drug's high or withdrawal.
func IsDrugEffect(k CondKind) bool {
	return k >= CondAshFlakeHigh && k <= CondBattleTonicWithdrawal
}

// DrugAffected reports a hard drug's high or withdrawal on the body.
func DrugAffected(b *Body) bool {
	return slices.ContainsFunc(b.Conds, func(c Condition) bool { return IsDrugEffect(c.Kind) })
}

// SetDrugEffect puts drug effect k on b at severity sev (permille), or takes
// it off at 0, and reports whether it came or went. It goes before the other
// conditions: a capacity takes its offsets first and its caps last, so a
// tonic never lifts an overdose's cap on consciousness.
func SetDrugEffect(b *Body, k CondKind, sev int32, now uint64) bool {
	c, on := b.Cond(k)
	switch {
	case sev <= 0:
		return on && b.RemoveCond(k)
	case on:
		c.Sev = sev
		return false
	}
	b.Conds = slices.Insert(b.Conds, 0, Condition{Kind: k, Part: Torso, Sev: sev, Since: now})
	return true
}

// RaiseOverdose lifts the body's overdose to sev when it is lower: a dose
// that is a major overdose by itself. wiki: Overdose (random overdose).
func RaiseOverdose(b *Body, sev int32, now uint64) int32 {
	return b.AddOverdose(sev-b.Overdose(), now)
}
