// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "slices"

// GatheringFacts is the read-only state of the colony's parties and
// weddings: whether the native rules would let a party start now and the
// gathering under way. It states facts; whether to ask for one is the
// provider's.
type GatheringFacts struct {
	Admission GatheringAdmission
	// Active is the running gathering (nil: none).
	Active *ActiveGathering
}

// GatheringAdmission is the native party can-start test, term by term.
// CanStart is true when none runs (Running), no threat is active (Threat),
// at least MinGuests ready colonists (Guests, in id order) have a mean mood
// of at least MinMood (MeanMood, percent) and a venue exists (Venue, with
// its cell and kind "party_spot" or "campfire").
type GatheringAdmission struct {
	CanStart, Running, Threat bool
	Guests                    []uint64
	MinGuests                 int
	MeanMood, MinMood         int
	Venue                     bool
	VenueKind                 string
	VenueX, VenueY            int
}

// ActiveGathering is the running party or wedding: Kind "party" or
// "wedding", Phase the native phase, Hosts the host pawns (one or two) and
// X, Y the spot; PhaseAt is the tick the phase began.
type ActiveGathering struct {
	Kind, Phase string
	Hosts       []uint64
	X, Y        int
	PhaseAt     uint64
}

// Clone returns an independent copy.
func (f GatheringFacts) Clone() GatheringFacts {
	f.Admission.Guests = slices.Clone(f.Admission.Guests)
	if f.Active != nil {
		a := *f.Active
		a.Hosts = slices.Clone(a.Hosts)
		f.Active = &a
	}
	return f
}
