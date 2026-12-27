// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

// cadenceView is two maps with colonists, a stranger and buildings.
type cadenceView struct{ registryReadView }

func (v *cadenceView) MapIDs() []uint32 { return []uint32{1, 2} }
func (v *cadenceView) PawnIDs(m uint32) []uint64 {
	if m == 1 {
		return []uint64{10, 11, 12, 13}
	}
	return []uint64{20}
}
func (v *cadenceView) Pawn(_ uint32, id uint64) (Pawn, bool) {
	return Pawn{ID: id, Colonist: id != 13, Alive: true}, true
}
func (v *cadenceView) BuildingIDs(m uint32) []uint64 {
	if m == 1 {
		return []uint64{100, 101}
	}
	return nil
}

type dueCall struct {
	Tick, Entity uint64
	Map          uint32
	Name         string
	Reason       DueReason
}

type dueProvider struct {
	manifest Manifest
	calls    *[]dueCall
	states   *[][]byte
}

func (p dueProvider) Manifest() Manifest { return p.manifest }
func (p dueProvider) OnDue(c DueContext) (Proposal, error) {
	*p.calls = append(*p.calls, dueCall{c.Tick, c.EntityID, c.MapID, c.Cadence, c.Reason})
	if p.states != nil {
		*p.states = append(*p.states, c.State)
	}
	return Proposal{}, nil
}

func dueManifest(cs ...Cadence) Manifest {
	return Manifest{ID: "test.due", StateVersion: 1, Cadences: cs,
		Capabilities: []Capability{ReadWorld, ProposeCommands, SubscribeEvents}}
}

func TestWakeOnCallsOnDueWithTheEventsEntity(t *testing.T) {
	var calls []dueCall
	r := NewRegistry()
	c := Cadence{Name: "w", Scope: ScopePawn, Interval: IntervalDay, WakeOn: []EventKind{PawnDowned}}
	if err := r.Register(dueProvider{manifest: dueManifest(c), calls: &calls}); err != nil {
		t.Fatal(err)
	}
	if !r.Subscribed("", PawnDowned) || r.Subscribed("", PawnSpawned) {
		t.Fatal("Subscribed ignores WakeOn")
	}
	view := &cadenceView{}
	submit := func(string, []command.Command) error { return nil }
	r.Deliver(Event{Kind: PawnSpawned, Tick: 7, Subject: 1}, func() ReadView { return view }, submit)
	r.Deliver(Event{Kind: PawnDowned, Tick: 9, Subject: 11, Map: 1}, func() ReadView { return view }, submit)
	if want := []dueCall{{9, 11, 1, "w", DueEvent}}; !slices.Equal(calls, want) {
		t.Fatalf("calls %+v, want %+v", calls, want)
	}
}

func TestRegisterRejectsBadSchedules(t *testing.T) {
	bad := map[string]Manifest{
		"none":       dueManifest(),
		"no name":    dueManifest(Cadence{Scope: ScopeMap, Interval: 1}),
		"no ivl":     dueManifest(Cadence{Name: "a", Scope: ScopeMap}),
		"dup":        dueManifest(Cadence{Name: "a", Scope: ScopeMap, Interval: 1}, Cadence{Name: "a", Scope: ScopeMap, Interval: 2}),
		"bad scope":  dueManifest(Cadence{Name: "a", Interval: 1}),
		"bad kind":   dueManifest(Cadence{Name: "a", Scope: ScopeEntity, Kind: "plant", Interval: 1}),
		"kind":       dueManifest(Cadence{Name: "a", Scope: ScopeMap, Kind: "item", Interval: 1}),
		"bad wake":   dueManifest(Cadence{Name: "a", Scope: ScopeMap, Interval: 1, WakeOn: []EventKind{"nope"}}),
		"dup wake":   dueManifest(Cadence{Name: "a", Scope: ScopeMap, Interval: 1, WakeOn: []EventKind{PawnDowned, PawnDowned}}),
		"wake nocap": {ID: "test.due", StateVersion: 1, Capabilities: []Capability{ReadWorld, ProposeCommands}, Cadences: []Cadence{{Name: "a", Scope: ScopeMap, Interval: 1, WakeOn: []EventKind{PawnDowned}}}},
	}
	for name, m := range bad {
		var calls []dueCall
		if err := NewRegistry().Register(dueProvider{manifest: m, calls: &calls}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// EveryTicks without Propose, and cadences without OnDue.
	if err := NewRegistry().Register(onlyManifest{Manifest{ID: "test.x", StateVersion: 1, EveryTicks: 5, Capabilities: []Capability{ReadWorld, ProposeCommands}}}); err == nil {
		t.Error("EveryTicks without Propose accepted")
	}
	if err := NewRegistry().Register(onlyManifest{dueManifest(Cadence{Name: "a", Scope: ScopeMap, Interval: 1})}); err == nil {
		t.Error("cadences without DueHandler accepted")
	}
}

type onlyManifest struct{ m Manifest }

func (o onlyManifest) Manifest() Manifest { return o.m }

func TestRestoreDueCallsEveryCadenceOnceWithoutAnEntity(t *testing.T) {
	var calls []dueCall
	var states [][]byte
	r := NewRegistry()
	m := dueManifest(Cadence{Name: "a", Scope: ScopeMap, Interval: 5}, Cadence{Name: "b", Scope: ScopePawn, Interval: 150, Stagger: true})
	if err := r.Register(dueProvider{manifest: m, calls: &calls, states: &states}); err != nil {
		t.Fatal(err)
	}
	r.RestoreDue("", 40, func() ReadView { return &cadenceView{} }, func(string, []command.Command) error { return nil })
	if want := []dueCall{{40, 0, 0, "a", DueRestored}, {40, 0, 0, "b", DueRestored}}; !slices.Equal(calls, want) {
		t.Fatalf("calls %+v, want %+v", calls, want)
	}
}
