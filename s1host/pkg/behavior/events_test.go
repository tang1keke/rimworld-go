// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"errors"
	"testing"

	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/event"
)

func TestCloneEventClonesPlayerCommandTargets(t *testing.T) {
	targets := []uint64{11, 22}
	got := cloneEvent(Event{
		Kind:          PlayerCommand,
		PlayerCommand: &PlayerCommandFacts{Kind: command.DraftPawn, Targets: targets},
	})
	targets[0] = 99
	if got.PlayerCommand == nil || got.PlayerCommand.Kind != command.DraftPawn ||
		len(got.PlayerCommand.Targets) != 2 || got.PlayerCommand.Targets[0] != 11 || got.PlayerCommand.Targets[1] != 22 {
		t.Fatalf("cloned player command = %+v", got.PlayerCommand)
	}
	got.PlayerCommand.Targets[1] = 88
	if targets[1] != 22 {
		t.Fatalf("deferred event shares target backing array: source=%v clone=%v", targets, got.PlayerCommand.Targets)
	}
	if !ValidEvent(Event{Kind: PlayerCommand}) {
		t.Fatal("PlayerCommand is not a valid deferred event kind")
	}
}

func TestNativeJourneyEventClone(t *testing.T) {
	p := &CaravanJourneyFacts{Origin: event.JourneyOrigin{ID: 1}, Caravan: 2, Stage: "returned", RestoredMembers: []uint64{9}, RestoredAnimals: []uint64{10}, FailedMembers: []uint64{11}, FailedAnimals: []uint64{12}, LeftBehind: []uint64{13}, Delivered: []event.CargoDelivery{{Stack: 14, Count: 7}}, LostCargo: []event.CargoLoss{{Kind: "wood", Count: 1}}}
	e := cloneEvent(Event{Kind: CaravanJourney, Journey: p})
	p.RestoredMembers[0] = 99
	p.RestoredAnimals[0] = 99
	p.FailedMembers[0] = 99
	p.FailedAnimals[0] = 99
	p.LeftBehind[0] = 99
	p.Delivered[0].Count = 99
	p.LostCargo[0].Count = 99
	if !ValidEvent(e) || e.Journey.RestoredMembers[0] != 9 || e.Journey.RestoredAnimals[0] != 10 || e.Journey.FailedMembers[0] != 11 || e.Journey.FailedAnimals[0] != 12 || e.Journey.LeftBehind[0] != 13 || e.Journey.Delivered[0].Count != 7 || e.Journey.LostCargo[0].Count != 1 {
		t.Fatalf("deferred native event aliases %+v", e.Journey)
	}
}

// Observation enrollment changes which invalidations are emitted, not the
// native semantic event stream. A pure invalidation must reach its reader,
// without consuming a saved ordinal or draining a deferred gameplay event.
func TestObservationInvalidationDoesNotChangeDurableDelivery(t *testing.T) {
	type seen struct {
		observer, other []uint64
	}
	run := func(withObservation bool) (uint64, seen) {
		t.Helper()
		r := NewRegistry()
		var got seen
		accept := 0
		observer := manifestFor("test.observer")
		observer.Capabilities = append(observer.Capabilities, SubscribeEvents)
		observer.Events = []EventKind{HourTick, ObservationChanged}
		other := manifestFor("test.other")
		other.Capabilities = append(other.Capabilities, SubscribeEvents)
		other.Events = []EventKind{HourTick}
		for _, p := range []deferringProvider{
			{registryTestProvider{manifest: observer}, &accept, &got.observer},
			{registryTestProvider{manifest: other}, &accept, &got.other},
		} {
			if err := r.Register(p); err != nil {
				t.Fatal(err)
			}
		}
		world := func() ReadView { return &registryReadView{} }
		submit := func(string, []command.Command) error { return nil }
		r.Deliver(Event{Kind: HourTick, Tick: 1}, world, submit)
		accept = 8
		if withObservation {
			if !r.HasDeliveryTarget("", ObservationChanged) {
				t.Fatal("enrolled observer not selected")
			}
			if r.HasDeliveryTarget("test.other", ObservationChanged) {
				t.Fatal("observation incorrectly targets deferred gameplay")
			}
			r.Deliver(Event{Kind: ObservationChanged, Tick: 2, Map: 1, ObservationChanges: []event.ObservationChange{{Facet: 1, ID: 2, Families: 4}}}, world, submit)
			if len(got.observer) != 1 || got.observer[0] != 0 || len(got.other) != 0 {
				t.Fatalf("observation delivery %+v", got)
			}
		}
		if r.EventSequence() != 1 {
			t.Fatal("observation consumed semantic ordinal", r.EventSequence())
		}
		for _, st := range r.Export() {
			if len(st.Deferred) != 1 || st.Deferred[0].Sequence != 1 {
				t.Fatalf("retained gameplay event changed: %+v", st)
			}
		}
		r.Deliver(Event{Kind: HourTick, Tick: 3}, world, submit)
		if withObservation {
			got.observer = got.observer[1:]
		}
		for _, seq := range [][]uint64{got.observer, got.other} {
			if len(seq) != 2 || seq[0] != 1 || seq[1] != 2 {
				t.Fatalf("semantic order %v", seq)
			}
		}
		if len(r.Failures()) != 0 {
			t.Fatal(r.Failures())
		}
		return r.EventSequence(), got
	}
	live, _ := run(true)
	replay, _ := run(false)
	if live != 2 || replay != live {
		t.Fatalf("live/replay delivery ordinals %d/%d", live, replay)
	}
}

type observationRejectingProvider struct {
	deferringProvider
	value, before int
}

func (p *observationRejectingProvider) OnEvents(v ReadView, state []byte, events []Event) (Proposal, error) {
	if len(events) == 1 && events[0].Kind == ObservationChanged {
		p.before = p.value
		p.value++
		*p.got = append(*p.got, events[0].Sequence)
		return Proposal{
			State:    []byte("uncommitted"),
			Commands: []command.Command{{Kind: command.ScriptMessage, Name: "observation"}},
		}, nil
	}
	return p.deferringProvider.OnEvents(v, state, events)
}

func (p *observationRejectingProvider) CommitState()   {}
func (p *observationRejectingProvider) RollbackState() { p.value = p.before }

func TestObservationInvalidationRefusalPreservesDeferredSemanticEvents(t *testing.T) {
	r := NewRegistry()
	accept := 0
	var got []uint64
	manifest := manifestFor("test.observer")
	manifest.Capabilities = append(manifest.Capabilities, SubscribeEvents, PostMessages)
	manifest.Events = []EventKind{HourTick, ObservationChanged}
	p := &observationRejectingProvider{deferringProvider: deferringProvider{registryTestProvider{manifest: manifest}, &accept, &got}}
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	world := func() ReadView { return &registryReadView{} }
	submissions, rejects := 0, 0
	submit := func(id string, cmds []command.Command) error {
		submissions++
		if id != manifest.ID || len(cmds) != 1 || cmds[0].Name != "observation" {
			t.Fatalf("unexpected submission %s %+v", id, cmds)
		}
		return errors.New("observation submit refused")
	}
	r.OnReject = func(id string, c command.Command, reason string) {
		rejects++
		if id != manifest.ID || c.Name != "observation" || reason != "gate_refused" {
			t.Fatalf("wrong rejection receipt: %s %+v %s", id, c, reason)
		}
	}
	r.Deliver(Event{Kind: HourTick, Tick: 1}, world, submit)
	accept = 8
	r.Deliver(Event{Kind: ObservationChanged, Tick: 2, Map: 1}, world, submit)
	failures := r.Failures()
	if submissions != 1 || rejects != 1 || len(failures) != 1 || failures[0].ID != manifest.ID ||
		failures[0].Tick != 2 || failures[0].Cause != "observation submit refused" {
		t.Fatalf("lost original failure: submit=%d reject=%d failures=%+v", submissions, rejects, failures)
	}
	st := r.states[manifest.ID]
	if p.value != 0 || len(st.Data) != 0 || len(st.Deferred) != 1 || st.Deferred[0].Sequence != 1 ||
		r.EventSequence() != 1 || len(got) != 1 || got[0] != 0 {
		t.Fatalf("failed observation changed semantic state: %+v live=%d seq=%d got=%v", st, p.value, r.EventSequence(), got)
	}
	r.Deliver(Event{Kind: HourTick, Tick: 3}, world, submit)
	if len(got) != 3 || got[1] != 1 || got[2] != 2 || len(r.states[manifest.ID].Deferred) != 0 ||
		r.EventSequence() != 2 || submissions != 1 || rejects != 1 {
		t.Fatalf("semantic delivery did not resume in order: got=%v seq=%d state=%+v", got, r.EventSequence(), r.states[manifest.ID])
	}
}
