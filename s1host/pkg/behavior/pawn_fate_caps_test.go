// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

func TestGuardedIncidentNeedsBothCapabilities(t *testing.T) {
	plain := command.Command{Kind: command.FireIncident, Name: "visitor_group"}
	guarded := plain
	guarded.Mode = command.GuardDown
	incidentOnly := registered{caps: map[Capability]bool{ManageIncidents: true}}
	both := registered{caps: map[Capability]bool{ManageIncidents: true, ControlPawnFate: true}}
	fateOnly := registered{caps: map[Capability]bool{ControlPawnFate: true}}
	if !incidentOnly.permits(plain) || incidentOnly.permits(guarded) {
		t.Fatal("ManageIncidents alone fires an incident but may not guard its arrivals")
	}
	if !both.permits(guarded) || fateOnly.permits(guarded) {
		t.Fatal("a guarded incident needs ManageIncidents and ControlPawnFate")
	}
}

func TestNarrowGatheringCapabilityCannotGrantOtherIncidents(t *testing.T) {
	caps := map[Capability]bool{ManageGatherings: true}
	if !allowedCapability(ManageGatherings) {
		t.Fatal("narrow manifest capability unavailable")
	}
	party := command.Command{Kind: command.FireIncident, Name: "party", MapSet: true, Index: 3}
	if !Permits(caps, party) {
		t.Fatal("actual plain party denied")
	}
	for _, bad := range []command.Command{
		{Kind: command.FireIncident, Name: "party", Mode: command.GuardDown},
		{Kind: command.FireIncident, Name: "party", Mode: command.GuardStash},
		{Kind: command.FireIncident, Name: "party", Payload: "{}"},
		{Kind: command.FireIncident, Name: "visitor_group"},
		{Kind: command.FireIncident, Name: "rival_raid"},
		{Kind: command.FireIncident, Name: "eclipse"},
		{Kind: command.FireIncident, Name: "Party"},
		{Kind: command.FireIncident, Name: "party_plugin"},
		{Kind: command.DamageBuilding, Name: "party"},
		{Kind: command.InjurePawn, Name: "party"},
		{Kind: command.PostChoiceLetter, Name: "party"},
		{Kind: command.SetFatalGuard, Name: "party"},
	} {
		if Permits(caps, bad) {
			t.Fatalf("narrow grant leaked: %+v", bad)
		}
	}
	if Permits(map[Capability]bool{}, party) {
		t.Fatal("ungranted party")
	}
	if !Permits(map[Capability]bool{ManageIncidents: true}, party) {
		t.Fatal("legacy incident grant changed")
	}
}
