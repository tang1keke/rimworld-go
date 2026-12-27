// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

type PawnSurvivalReadView interface {
	PawnSurvival(mapID uint32, ids []uint64) ([]PawnSurvivalRow, bool)
}

type PawnSurvivalRow struct {
	Pawn         PawnSurvivalIdentity
	FactsPresent bool
	Facts        PawnSurvivalDetails
}

type PawnSurvivalIdentity struct {
	ID                                         uint64
	Name                                       string
	X, Y                                       int
	Alive, Colonist, Prisoner, Drafted, HasBed bool
	HomeVisibleKnown                           bool `json:",omitempty" cbor:",omitempty"`
	HomeVisible                                bool `json:",omitempty" cbor:",omitempty"`
	NoTorsoClothing, NoLegClothing             bool
	Recreation, Mood                           int
	State                                      PawnState
}

type PawnSurvivalDetails struct {
	Needs            PawnSurvivalNeeds
	Asleep, Breaking bool
	QueuedOrderCount int
	Job              PawnSurvivalJob
	Health           PawnSurvivalHealth
	Care             PawnSurvivalCare
	Thoughts         []PawnThoughtFact
	BreakThresholds  PawnBreakThresholds
}

type PawnSurvivalNeeds struct {
	Hunger, Rest, Recreation, Mood int
}

type PawnSurvivalJob struct {
	Kind           string
	Active, Forced bool
}

type PawnSurvivalHealth struct {
	Status                    string
	Cause                     string `json:",omitempty" cbor:",omitempty"`
	Bleeding, InfectionLosing bool
	BleedDeathHours           int
	// Native clinical severity is permille; temperatures are tenths Celsius.
	Hypothermia, Heatstroke int
	AirTemperature          int
	ComfortMin, ComfortMax  int
}

type PawnSurvivalCare struct {
	NeedsTending bool
	// Exclusive native entity claim held on this patient, if any.
	PatientReservationOwner uint64
	PatientReserved         bool
	// Same patient-only necessary condition as PawnCareFacts. A known
	// ineligible patient is excluded from ordinary AssignPatient, not forced tending
	// or independent feeding. Historical PF16 omits this witness.
	// When Known, the medical-bed, carried-by and helpless values (even
	// false/zero) and Health.Cause are the actual current Native facts.
	PatientAssignmentKnown    bool   `json:",omitempty" cbor:",omitempty"`
	PatientAssignmentEligible bool   `json:",omitempty" cbor:",omitempty"`
	OnMedicalBed              bool   `json:",omitempty" cbor:",omitempty"`
	CarriedBy                 uint64 `json:",omitempty" cbor:",omitempty"`
	Helpless                  bool   `json:",omitempty" cbor:",omitempty"`
}
