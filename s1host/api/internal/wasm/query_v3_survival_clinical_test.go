// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"bytes"
	"encoding/json"

	"testing"

	"rimworld-go/pkg/behavior"
)

// The old wire shape must retain its old semantics. Historical omission is
// unknown, never evidence that a patient is not eligible or not carried.
type legacySurvivalHealth struct {
	Status                    string
	Bleeding, InfectionLosing bool
	BleedDeathHours           int
	Hypothermia, Heatstroke   int
	AirTemperature            int
	ComfortMin, ComfortMax    int
}
type legacySurvivalCare struct {
	NeedsTending            bool
	PatientReservationOwner uint64
	PatientReserved         bool
}
type legacySurvivalRow struct {
	Pawn         behavior.PawnSurvivalIdentity
	FactsPresent bool
	Facts        struct {
		Needs            behavior.PawnSurvivalNeeds
		Asleep, Breaking bool
		QueuedOrderCount int
		Job              behavior.PawnSurvivalJob
		Health           legacySurvivalHealth
		Care             legacySurvivalCare
		Thoughts         []behavior.PawnThoughtFact
		BreakThresholds  behavior.PawnBreakThresholds
	}
}

func TestNativeSurvivalClinicalLegacyWire(t *testing.T) {
	var row legacySurvivalRow
	row.Pawn.ID, row.Pawn.Alive, row.Pawn.Colonist = 1, true, true
	row.FactsPresent = true
	row.Facts.Health.Status = "downed"
	for _, format := range []struct {
		name      string
		marshal   func(any) ([]byte, error)
		unmarshal func([]byte, any) error
	}{
		{"CBOR", queryV3CanonicalCBOR.Marshal, c4CBORDecodeMode.Unmarshal},
		{"JSON", json.Marshal, json.Unmarshal},
	} {
		t.Run(format.name, func(t *testing.T) {
			before, err := format.marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			var current behavior.PawnSurvivalRow
			if err := format.unmarshal(before, &current); err != nil {
				t.Fatal(err)
			}
			if current.Facts.Care.PatientAssignmentKnown || current.Facts.Care.PatientAssignmentEligible || current.Facts.Care.OnMedicalBed || current.Facts.Care.CarriedBy != 0 || current.Facts.Care.Helpless || current.Facts.Health.Cause != "" {
				t.Fatal("historical payload invented clinical evidence")
			}
			after, err := format.marshal(current)
			if err != nil {
				t.Fatal(err)
			}
			// Canonical CBOR is byte-identical. JSON field order is also
			// unchanged when the additive fields are all omitted.
			if !bytes.Equal(before, after) {
				t.Fatalf("legacy encoding changed: %d vs %d", len(before), len(after))
			}
			current.Facts.Health.Cause = "organ failure"
			current.Facts.Care.PatientAssignmentKnown = true
			current.Facts.Care.Helpless = true
			raw, err := format.marshal(current)
			if err != nil {
				t.Fatal(err)
			}
			var old legacySurvivalRow
			if err := format.unmarshal(raw, &old); err != nil {
				t.Fatal(err)
			}
			oldRaw, err := format.marshal(old)
			if err != nil || !bytes.Equal(before, oldRaw) {
				t.Fatal("old reader semantics changed")
			}
			var next behavior.PawnSurvivalRow
			if err := format.unmarshal(raw, &next); err != nil || !next.Facts.Care.PatientAssignmentKnown || next.Facts.Care.PatientAssignmentEligible || !next.Facts.Care.Helpless || next.Facts.Health.Cause != "organ failure" {
				t.Fatal("explicit known false lost")
			}
		})
	}
}
