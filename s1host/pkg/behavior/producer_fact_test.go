// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"testing"

	"rimworld-go/pkg/event"
)

type factOnly struct{ kind EventKind }

func (p factOnly) Manifest() Manifest {
	return Manifest{ID: "test.one", StateVersion: 1, EveryTicks: 100, Events: []EventKind{p.kind}, Capabilities: []Capability{ReadWorld, ProposeCommands, SubscribeEvents}}
}
func (factOnly) Propose(ReadView, []byte) (Proposal, error)           { return Proposal{}, nil }
func (factOnly) OnEvents(ReadView, []byte, []Event) (Proposal, error) { return Proposal{}, nil }

// A provider that takes one kind of the fact queue and nothing else is due for
// the facts of a tick, whichever kind it is.
func TestOneKindOfFactIsEnough(t *testing.T) {
	for kind, want := range map[EventKind]bool{
		PawnDied: true, PawnTreated: true, ItemStored: true, BuildingDestroyed: true, BuildingRebuildCreated: true, PawnOrderProgress: true,
		EventKind(event.KindDamageResolved): true, EventKind(event.KindBuildingConstructed): true, EventKind(event.KindJobFailed): true,
		EventKind(event.KindIncidentResolved): true, EventKind(event.KindCaravanLeft): true, EventKind(event.KindNewYear): true,
		HourTick: false, DayTick: false, IncidentFired: false, CommandResult: false, PlayerCommand: false,
	} {
		r := NewRegistry()
		if err := r.Register(factOnly{kind}); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if _, facts := r.TickInterest("test"); facts != want {
			t.Errorf("%s: due for facts %v, want %v", kind, facts, want)
		}
	}
}
