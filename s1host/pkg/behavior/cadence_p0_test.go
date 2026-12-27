// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

// Explicit event-only cadences have no periodic scheduler slot. They still
// receive the initial restored call and the actual event with its source.
func TestP0EventOnlyRegistrationWithoutSyntheticInterval(t *testing.T) {
	var calls []dueCall
	p := dueProvider{manifest: dueManifest(Cadence{
		Name: "job", Scope: ScopePawn, EventOnly: true,
		WakeOn: []EventKind{PawnJobEnded},
	}), calls: &calls}
	r := NewRegistry()
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	if got := r.Slots(""); len(got) != 0 {
		t.Fatalf("event-only registered periodic scheduler slots %+v", got)
	}
	if !r.Subscribed("", PawnJobEnded) || r.Subscribed("", PawnSpawned) {
		t.Fatal("event-only subscription not exposed to native fact queue")
	}
	view := &cadenceView{}
	var reads int
	query := func() ReadView { reads++; return view }
	submit := func(string, []command.Command) error { return nil }
	r.Deliver(Event{Kind: PawnSpawned, Map: 2, Subject: 20, Tick: 9}, query, submit)
	if reads != 0 || len(calls) != 0 {
		t.Fatalf("unsubscribed event built view or called provider: reads=%d %+v", reads, calls)
	}
	r.Deliver(Event{Kind: PawnJobEnded, Map: 2, Subject: 20, Tick: 10,
		Change: &ChangeFacts{Kind: "haul", Idle: true}}, query, submit)
	if reads != 1 || len(calls) != 1 || calls[0] != (dueCall{10, 20, 2, "job", DueEvent}) {
		t.Fatalf("native wake did not preserve subject/map: reads=%d calls=%+v", reads, calls)
	}
	r.RestoreDue("", 13, query, submit)
	if want := []dueCall{{10, 20, 2, "job", DueEvent}, {13, 0, 0, "job", DueRestored}}; !slices.Equal(calls, want) {
		t.Fatalf("event-only lost DueRestored: %+v", calls)
	}
}

func TestP0EventOnlyRequiresExplicitPermissionAndValidWake(t *testing.T) {
	for _, c := range []Cadence{
		{Name: "invalid", Scope: ScopePawn},
		{Name: "no-wake", Scope: ScopePawn, EventOnly: true},
		{Name: "sneaky-interval", Scope: ScopePawn, Interval: 1, EventOnly: true, WakeOn: []EventKind{PawnJobEnded}},
		{Name: "stagger", Scope: ScopePawn, EventOnly: true, Stagger: true, WakeOn: []EventKind{PawnJobEnded}},
		{Name: "offset", Scope: ScopePawn, EventOnly: true, Offset: 2, WakeOn: []EventKind{PawnJobEnded}},
	} {
		var calls []dueCall
		if err := NewRegistry().Register(dueProvider{manifest: dueManifest(c), calls: &calls}); err == nil {
			t.Errorf("invalid event-only cadence %+v accepted", c)
		}
	}
	var calls []dueCall
	m := dueManifest(Cadence{Name: "w", Scope: ScopePawn, EventOnly: true, WakeOn: []EventKind{PawnJobEnded}})
	m.Capabilities = []Capability{ReadWorld, ProposeCommands}
	if err := NewRegistry().Register(dueProvider{manifest: m, calls: &calls}); err == nil {
		t.Fatal("SubscribeEvents permission absent, event-only cadence accepted")
	}
}

// Both subscription mechanisms can name the same event. An event must enter
// exactly one proposal/command gate (WakeOn wins) and its sequence advances
// only once. A scheduled interval at that same tick cannot repeat its intent.
type p0DualProvider struct {
	manifest             Manifest
	eventCalls, dueCalls int
	seen                 []Event
}

func (p *p0DualProvider) Manifest() Manifest { return p.manifest }
func (p *p0DualProvider) OnEvents(_ ReadView, _ []byte, events []Event) (Proposal, error) {
	p.eventCalls++
	p.seen = append(p.seen, events...)
	return Proposal{Commands: []command.Command{{Kind: command.ScriptMessage, Name: "double", Mode: command.ScriptNote}}}, nil
}
func (p *p0DualProvider) OnDue(c DueContext) (Proposal, error) {
	p.dueCalls++
	if c.Reason == DueEvent && c.Event != nil {
		p.seen = append(p.seen, *c.Event)
	}
	return Proposal{Commands: []command.Command{{Kind: command.ScriptMessage, Name: "single", Mode: command.ScriptNote}}}, nil
}

func TestP0DualSubscriberAndWakeDoesNotDuplicateCommands(t *testing.T) {
	p := &p0DualProvider{manifest: dueManifest(Cadence{
		Name: "event", Scope: ScopeMap, Interval: 5, WakeOn: []EventKind{BuildingAdded},
	})}
	p.manifest.Events = []EventKind{BuildingAdded}
	p.manifest.Capabilities = append(p.manifest.Capabilities, PostMessages)
	r := NewRegistry()
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	var accepted []command.Command
	submit := func(_ string, cmds []command.Command) error {
		accepted = append(accepted, cmds...)
		return nil
	}
	r.Deliver(Event{Kind: BuildingAdded, Tick: 10, Map: 2, Subject: 91,
		Change: &ChangeFacts{Kind: "bed", X: 4, Y: 6}}, func() ReadView { return &cadenceView{} }, submit)
	r.Due(p.manifest.ID, "event", 10, 2, 0, &cadenceView{}, submit)
	if p.dueCalls != 1 || p.eventCalls != 0 || len(accepted) != 1 || accepted[0].Name != "single" {
		t.Fatalf("dual handlers/interval duplicated same intent: due=%d events=%d cmds=%+v", p.dueCalls, p.eventCalls, accepted)
	}
	if len(p.seen) != 1 || p.seen[0].Kind != BuildingAdded || p.seen[0].Map != 2 ||
		p.seen[0].Subject != 91 || p.seen[0].Sequence != 1 || p.seen[0].Change.Kind != "bed" {
		t.Fatalf("source event provenance lost: %+v", p.seen)
	}
	// A later periodic tick with no event is still called once.
	r.Due(p.manifest.ID, "event", 15, 2, 0, &cadenceView{}, submit)
	if p.dueCalls != 2 || len(accepted) != 2 {
		t.Fatalf("subsequent interval suppressed: %+v", accepted)
	}
}
