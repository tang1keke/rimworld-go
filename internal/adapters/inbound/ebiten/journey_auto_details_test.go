// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"testing"

	windows "rimworld-go/internal/adapters/inbound/ebiten/windows"
	"rimworld-go/internal/domain/sim/command"
)

func TestJourneyAutoSlaughterDetailedCapsPreserveMode(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.update(1)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterStepID("chicken", 0, true))
	j.update(2)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	if top := j.a.uiModalTop(); top != windows.AutoSlaughterDetailModalID {
		t.Fatalf("detailed editor not shown: %q", top)
	}
	j.clickID(windows.AutoSlaughterApplyID)
	c, ok := j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Count != 1 || c.X != 0 || c.Y != -1 || c.X2 != -1 || c.Y2 != -1 {
		t.Fatalf("conversion changed the old protection: %+v", c)
	}
	j.update(2)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	before := len(j.cmds)
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	j.clickID("autoslaughter.detail.chicken.pregnant")
	j.clickID("autoslaughter.detail.chicken.bonded")
	if len(j.cmds) != before {
		t.Fatal("editing the draft mutated the policy")
	}
	j.clickID(windows.AutoSlaughterApplyID)
	c, ok = j.lastCmd(command.SetAutoSlaughter)
	if !ok || len(j.cmds) != before+1 || c.Mode != 1 || c.Count != 2 || c.X != 0 || c.Y != -1 || c.X2 != -1 || c.Y2 != -1 || !c.Enabled || !c.Queue {
		t.Fatalf("atomic edit corrupted settings: %+v", c)
	}
	j.update(2)
	if top := j.a.uiModalTop(); top != windows.AutoSlaughterModalID {
		t.Fatalf("did not return to original window: %q", top)
	}
	before = len(j.cmds)
	if j.clickID(windows.AutoSlaughterStepID("chicken", 0, true)) {
		t.Fatal("legacy stepper remained enabled for detailed limits")
	}
	if len(j.cmds) != before {
		t.Fatal("legacy stepper overwrote detailed caps")
	}
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 4, true))
	j.clickID(windows.AutoSlaughterApplyID)
	c, ok = j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Y2 != 0 || c.Count != 2 || c.X != 0 || !c.Enabled || !c.Queue {
		t.Fatalf("young-female edit lost other detailed settings: %+v", c)
	}
	j.update(2)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	before = len(j.cmds)
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 4, true))
	j.clickID("autoslaughter.details.back")
	if len(j.cmds) != before {
		t.Fatal("cancel committed a draft")
	}
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterApplyID)
	c, _ = j.lastCmd(command.SetAutoSlaughter)
	if c.Y2 != 0 {
		t.Fatalf("cancelled edit survived reopening: %+v", c)
	}
}

func TestJourneyAutoSlaughterLegacyYoungCapConvertsAtomically(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.update(2)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterStepID("chicken", 2, true))
	j.update(2)
	rows := j.world().AutoSlaughter
	if len(rows) != 1 || rows[0].MaxYoung != 0 || rows[0].Detailed {
		t.Fatalf("old combined young limit: %+v", rows)
	}
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	before := len(j.cmds)
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 3, true))
	j.update(2)
	rows = j.world().AutoSlaughter
	if len(j.cmds) != before || len(rows) != 1 || rows[0].MaxYoung != 0 || rows[0].Detailed {
		t.Fatalf("draft changed legacy policy: %+v", rows)
	}
	j.clickID(windows.AutoSlaughterApplyID)
	c, ok := j.lastCmd(command.SetAutoSlaughter)
	if !ok || len(j.cmds) != before+1 || c.Mode != 1 || c.X2 != 1 || c.Y2 != 0 || c.X != -1 || c.Y != -1 {
		t.Fatalf("atomic conversion: %+v", c)
	}
}

// original tuning: 40/41 checks the previously unreachable boundary.
func TestJourneyAutoSlaughterDetailedCapAboveLegacyMaximum(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.g.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "chicken", Mode: 1, Count: 40, X: -1, Y: -1, X2: -1, Y2: -1})
	j.tick(1)
	j.update(2)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	j.clickID(windows.AutoSlaughterApplyID)
	c, ok := j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Count != 41 || c.X != -1 || c.Y != -1 {
		t.Fatalf("detailed limit could not increase past 30: %+v", c)
	}
}

func TestJourneyAutoSlaughterUnlimitedPolicyAndReset(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.g.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "chicken", Mode: 1, Count: 0, X: -1, Y: -1, X2: -1, Y2: -1, Enabled: true, Queue: true})
	j.tick(1)
	j.update(2)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, false))
	j.clickID(windows.AutoSlaughterApplyID)
	j.update(2)
	rows := j.world().AutoSlaughter
	if len(rows) != 1 || !rows[0].Detailed || rows[0].MaxTotal != -1 || !rows[0].AllowPregnant || !rows[0].AllowBonded {
		t.Fatalf("unlimited policy lost: %+v", rows)
	}
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterResetID)
	j.update(2)
	if rows := j.world().AutoSlaughter; len(rows) != 0 {
		t.Fatalf("reset did not remove the policy: %+v", rows)
	}
}

func TestJourneyAutoSlaughterSwitchMapDiscardsDraft(t *testing.T) {
	j, away, _ := mapsJourney(t)
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.update(1)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	if j.a.uiModalTop() != windows.AutoSlaughterDetailModalID {
		t.Fatal("draft editor did not open on the home map")
	}
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	before := len(j.cmds)
	j.key("BracketRight", 0)
	if got := j.g.ViewedMap(); got != away {
		t.Fatalf("map switch stayed on %d, want %d", got, away)
	}
	j.update(1)
	j.draw(1)
	if got := j.a.uiModalTop(); got == windows.AutoSlaughterDetailModalID {
		t.Fatal("draft from home remained open on the second map")
	}
	if len(j.cmds) != before {
		t.Fatalf("old draft applied to map %d: %+v", away, j.cmds[before:])
	}
	j.key("BracketLeft", 0)
	j.update(1)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterApplyID)
	c, ok := j.lastCmd(command.SetAutoSlaughter)
	if !ok || !c.MapSet || c.Map != 0 || c.Count != 1 {
		t.Fatalf("home draft was changed or lost its map: %+v", c)
	}
}
