// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "testing"

func TestGuardedIncidentNeedsBothCapabilities(t *testing.T) {
	plain := Command{Kind: FireIncident, Name: "visitor_group"}
	guarded := plain
	guarded.Mode = GuardDown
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
	party := Command{Kind: FireIncident, Name: "party", MapSet: true, Index: 3}
	if !Permits(caps, party) {
		t.Fatal("actual plain party denied")
	}
	for _, bad := range []Command{
		{Kind: FireIncident, Name: "party", Mode: GuardDown},
		{Kind: FireIncident, Name: "party", Mode: GuardStash},
		{Kind: FireIncident, Name: "party", Payload: "{}"},
		{Kind: FireIncident, Name: "visitor_group"},
		{Kind: FireIncident, Name: "rival_raid"},
		{Kind: FireIncident, Name: "eclipse"},
		{Kind: FireIncident, Name: "Party"},
		{Kind: FireIncident, Name: "party_plugin"},
		{Kind: DamageBuilding, Name: "party"},
		{Kind: InjurePawn, Name: "party"},
		{Kind: PostChoiceLetter, Name: "party"},
		{Kind: SetFatalGuard, Name: "party"},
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
