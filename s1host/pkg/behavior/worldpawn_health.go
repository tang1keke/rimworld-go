// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "slices"

// WorldPawnHealth is the body of a colonist stashed off the map, read from
// the same native body the world-pawn pass keeps ticking. Status is "alive"
// or "downed" (a dead pawn is not stashed). Injury is the vital injury level
// (0..100, downed at 70), Wounds the open wounds and UntendedWounds those not
// yet tended, BleedPerDay the bleeding rate. MissingParts are the labels of
// lost parts that no implant replaces (HealParts mends them) and VitalLost
// that one of them is vital. Conditions are the pawn's illnesses and
// long-lived conditions; Acute marks those HealIllness cures (not aging).
// NeedsTending: a wound or illness is due a tend.
type WorldPawnHealth struct {
	Status, Cause           string // Cause: the vital cause of a downing (PawnHealthFacts.Cause)
	Injury                  int
	Wounds, UntendedWounds  int
	BleedPerDay             int
	MissingParts            []string
	VitalLost, NeedsTending bool
	Conditions              []WorldPawnCondition
}

// WorldPawnCondition is one condition of a stashed pawn's body.
type WorldPawnCondition struct {
	Label string
	Acute bool
	Sev   int
}

// Clone prevents a provider from modifying another provider's view.
func (w WorldPawn) Clone() WorldPawn {
	w.Native = w.Native.Clone()
	w.TraitKeys = slices.Clone(w.TraitKeys)
	if w.Health != nil {
		h := *w.Health
		h.MissingParts = slices.Clone(h.MissingParts)
		h.Conditions = slices.Clone(h.Conditions)
		w.Health = &h
	}
	return w
}
