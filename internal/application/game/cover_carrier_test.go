// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/needs"
)

// An armed rescuer shot at on the way steps into cover without its patient:
// the patient is put down, not dragged along with the step.
func TestCoverStepPutsThePatientDown(t *testing.T) {
	t.Parallel()
	g, doc, bo, hosp, plain := rescueScene(t)
	// One bed, far enough for the walk to last.
	g.removeBuilding(hosp)
	g.removeBuilding(plain)
	buildNow(t, g, construction.Bed, item.Wood, construction.South, 24, 4)
	for i := 0; i < 1500 && g.care.Carry.Patient(doc) != bo; i++ {
		g.Step(1)
		g.SetNeeds(doc, needs.Full, needs.Full)
	}
	if g.care.Carry.Patient(doc) != bo {
		t.Fatal("no rescue under way")
	}
	// Closed wounds: a bleeding patient would hold off the fight.
	g.bodies[bo].TendAll(500, uint64(g.clock.Now()))
	at := g.positionOf(doc)
	g.Arm(doc, item.Rifle)
	buildNow(t, g, construction.Sandbags, item.Wood, construction.South, at.X+1, at.Y+1)
	g.Raid(1)
	g.positions.Set(g.raiderIDs[0], Position{X: at.X + 12, Y: at.Y + 1})
	g.equip[g.raiderIDs[0]] = item.Rifle
	g.invalidateCreatures()
	for i := 0; i < 1500 && g.care.Carry.Patient(doc) == bo; i++ {
		g.Step(1)
		j, _ := g.jobs.Get(doc)
		if g.care.Carry.Patient(doc) == bo && (j.Kind != job.Rescue || !j.Active()) {
			t.Fatalf("tick %d: Bo is dragged along with %s", i, j.Line())
		}
	}
	if g.care.Carry.Len() != 0 {
		t.Fatal("the rescue never ended")
	}
}
