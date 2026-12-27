// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"errors"
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

type deadlineTestProvider struct {
	manifest Manifest
	onDue    func(DueContext) (Proposal, error)
}

func (p *deadlineTestProvider) Manifest() Manifest                   { return p.manifest }
func (p *deadlineTestProvider) OnDue(c DueContext) (Proposal, error) { return p.onDue(c) }

func deadlineRegistry(t *testing.T, p *deadlineTestProvider) *Registry {
	t.Helper()
	r := NewRegistry()
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	if !r.BindDeadlineModule("test") {
		t.Fatal("deadline module not bound")
	}
	return r
}

func deadlineSubmit(string, []command.Command) error { return nil }

func TestAbsoluteDeadlinesMapScopedAndQuietUntilExactTick(t *testing.T) {
	var got []dueCall
	p := &deadlineTestProvider{manifest: dueManifest(Cadence{Name: "review", Scope: ScopeMap, DeadlineOnly: true})}
	p.onDue = func(ctx DueContext) (Proposal, error) {
		switch ctx.Reason {
		case DueRestored:
			return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 12}, {Cadence: "review", MapID: 2, At: 15}}}, nil
		case DueDeadline:
			got = append(got, dueCall{ctx.Tick, ctx.EntityID, ctx.MapID, ctx.Cadence, ctx.Reason})
			if ctx.MapID == 1 && ctx.Tick == 12 {
				return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 17}}}, nil
			}
		}
		return Proposal{}, nil
	}
	r := deadlineRegistry(t, p)
	if len(r.Slots("test")) != 0 {
		t.Fatal("on-demand cadence registered a polling slot")
	}
	var reads int
	query := func() ReadView { reads++; return &cadenceView{} }
	r.RestoreDue("test", 10, query, deadlineSubmit)
	for tick := uint64(11); tick < 21; tick++ {
		if r.HasDeadline("test", tick) {
			r.RunDeadlines("test", tick, query, deadlineSubmit, nil)
		}
	}
	want := []dueCall{{12, 0, 1, "review", DueDeadline}, {15, 0, 2, "review", DueDeadline}, {17, 0, 1, "review", DueDeadline}}
	if !slices.Equal(got, want) || reads != 4 {
		t.Fatalf("absolute tick/map or view allocation mismatch: got=%+v reads=%d", got, reads)
	}
	for tick := uint64(21); tick < 1021; tick++ {
		if r.HasDeadline("test", tick) {
			t.Fatalf("idle tick %d called provider", tick)
		}
	}
}

func TestDeadlineRearmStaleCancelAndMapGeneration(t *testing.T) {
	p := &deadlineTestProvider{manifest: dueManifest(Cadence{
		Name: "review", Scope: ScopeMap, EventOnly: true, WakeOn: []EventKind{BuildingAdded},
	})}
	var calls int
	p.onDue = func(c DueContext) (Proposal, error) {
		if c.Reason == DueRestored {
			return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 12}}}, nil
		}
		if c.Reason == DueDeadline {
			calls++
			return Proposal{}, nil
		}
		switch c.Event.Name {
		case "rearm":
			return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 24}}}, nil
		case "stale":
			return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 12, Cancel: true}}}, nil
		case "cancel":
			return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 24, Cancel: true}}}, nil
		}
		return Proposal{}, nil
	}
	r := deadlineRegistry(t, p)
	query := func() ReadView { return &cadenceView{} }
	r.RestoreDue("test", 10, query, deadlineSubmit)
	for _, name := range []string{"rearm", "stale"} {
		r.Deliver(Event{Kind: BuildingAdded, Tick: 11, Map: 1, Name: name}, query, deadlineSubmit)
	}
	if r.HasDeadline("test", 12) || !r.HasDeadline("test", 24) {
		t.Fatal("stale cancellation removed a newer deadline")
	}
	r.CancelMapDeadlines(1) // retired map; new map may reuse this ID
	if r.HasDeadline("test", 100) {
		t.Fatal("retired map's deadline remained active")
	}
	r.applyDeadlines(p.manifest.ID, []Deadline{{Cadence: "review", MapID: 1, At: 30}})
	r.RunDeadlines("test", 30, query, deadlineSubmit, nil)
	if calls != 1 {
		t.Fatalf("reused map invoked %d deadlines, want only the new generation", calls)
	}
	r.applyDeadlines(p.manifest.ID, []Deadline{{Cadence: "review", MapID: 1, At: 40}})
	r.Deliver(Event{Kind: BuildingAdded, Tick: 31, Map: 1, Name: "cancel"}, query, deadlineSubmit)
	if !r.HasDeadline("test", 40) {
		t.Fatal("cancel of an older timer removed a newer due")
	}
}

type deadlineTxProvider struct {
	manifest             Manifest
	value, before, fired int
	panicOnce            bool
}

func (p *deadlineTxProvider) Manifest() Manifest { return p.manifest }
func (p *deadlineTxProvider) OnDue(c DueContext) (Proposal, error) {
	if c.Reason == DueRestored {
		return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 15}}}, nil
	}
	p.before = p.value
	p.value++
	p.fired++
	if p.panicOnce {
		p.panicOnce = false
		panic("injected failure")
	}
	return Proposal{Commands: []command.Command{{Kind: command.ScriptMessage, Name: "review"}}, Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: c.Tick + 10}}}, nil
}
func (p *deadlineTxProvider) CommitState()   {}
func (p *deadlineTxProvider) RollbackState() { p.value = p.before }

func TestDeadlineCommandRefusalAndPanicRetryWithStateTx(t *testing.T) {
	for _, failure := range []string{"refused", "panic"} {
		t.Run(failure, func(t *testing.T) {
			p := &deadlineTxProvider{manifest: dueManifest(Cadence{Name: "review", Scope: ScopeMap, DeadlineOnly: true}), panicOnce: failure == "panic"}
			p.manifest.Capabilities = append(p.manifest.Capabilities, PostMessages)
			r := NewRegistry()
			if err := r.Register(p); err != nil {
				t.Fatal(err)
			}
			r.BindDeadlineModule("test")
			query := func() ReadView { return &cadenceView{} }
			r.RestoreDue("test", 10, query, deadlineSubmit)
			refuse := func(string, []command.Command) error { return errors.New("refused") }
			if failure == "panic" {
				refuse = deadlineSubmit
			}
			r.RunDeadlines("test", 15, query, refuse, nil)
			if p.value != 0 || !r.HasDeadline("test", 15) || len(r.Failures()) != 1 {
				t.Fatalf("failed deadline lost state or retry: value=%d due=%v failure=%v", p.value, r.HasDeadline("test", 15), r.Failures())
			}
			r.RunDeadlines("test", 16, query, deadlineSubmit, nil)
			if p.value != 1 || p.fired != 2 || r.HasDeadline("test", 16) || !r.HasDeadline("test", 26) {
				t.Fatalf("accepted retry/rearm incorrect: value=%d fired=%d", p.value, p.fired)
			}
		})
	}
}

func TestDeadlineRejectsMalformedProposalsBeforeCommands(t *testing.T) {
	for _, changes := range [][]Deadline{
		{{Cadence: "missing", MapID: 1, At: 50}},
		{{Cadence: "review", MapID: 1, EntityID: 9, At: 50}},
		{{Cadence: "review", MapID: 1, At: 50}, {Cadence: "review", MapID: 1, At: 51}},
	} {
		p := &deadlineTestProvider{manifest: dueManifest(Cadence{Name: "review", Scope: ScopeMap, DeadlineOnly: true})}
		p.onDue = func(c DueContext) (Proposal, error) { return Proposal{Deadlines: changes}, nil }
		r := deadlineRegistry(t, p)
		r.RestoreDue("test", 10, func() ReadView { return &cadenceView{} }, deadlineSubmit)
		if r.HasDeadline("test", 100) || len(r.Failures()) != 1 {
			t.Fatalf("invalid proposal installed deadline: changes=%+v errors=%+v", changes, r.Failures())
		}
	}
}

func TestRaidGroupLifecycleKindsAcceptedAtCoreBoundary(t *testing.T) {
	p := &deadlineTestProvider{manifest: dueManifest(Cadence{Name: "raid-change", Scope: ScopeMap,
		EventOnly: true, WakeOn: []EventKind{RaidGroupStarted, RaidGroupEnded}})}
	p.onDue = func(DueContext) (Proposal, error) { return Proposal{}, nil }
	r := deadlineRegistry(t, p)
	if !r.Subscribed("test", RaidGroupStarted) || !r.Subscribed("test", RaidGroupEnded) {
		t.Fatal("real native raid group events unavailable to provider")
	}
}

func TestDeadlineRestoredOverdueRunsOnFirstEligibleTickOnce(t *testing.T) {
	p := &deadlineTestProvider{manifest: dueManifest(Cadence{Name: "review", Scope: ScopeMap, DeadlineOnly: true})}
	var got []DueContext
	p.onDue = func(c DueContext) (Proposal, error) {
		if c.Reason == DueRestored {
			return Proposal{Deadlines: []Deadline{{Cadence: "review", MapID: 1, At: 45}}}, nil
		}
		got = append(got, c)
		return Proposal{}, nil
	}
	r := deadlineRegistry(t, p)
	query := func() ReadView { return &cadenceView{} }
	r.RestoreDue("test", 52, query, deadlineSubmit)
	if !r.HasDeadline("test", 52) {
		t.Fatal("overdue restored deadline was lost")
	}
	r.RunDeadlines("test", 52, query, deadlineSubmit, nil)
	if len(got) != 1 || got[0].Tick != 52 || got[0].ScheduledAt != 45 || got[0].Reason != DueDeadline || got[0].MapID != 1 {
		t.Fatalf("overdue restored call=%+v", got)
	}
	if r.HasDeadline("test", 1000) {
		t.Fatal("overdue timer called more than once")
	}
}

func TestDeadlineCoincidentNativeEventAndIntervalShareOneCommandGate(t *testing.T) {
	for _, first := range []string{"event", "interval"} {
		t.Run(first, func(t *testing.T) {
			p := &deadlineTestProvider{manifest: dueManifest(Cadence{
				Name: "review", Scope: ScopeMap, Interval: 5, WakeOn: []EventKind{BuildingAdded},
			})}
			p.manifest.Capabilities = append(p.manifest.Capabilities, PostMessages)
			var reasons []DueReason
			p.onDue = func(c DueContext) (Proposal, error) {
				reasons = append(reasons, c.Reason)
				return Proposal{Commands: []command.Command{{Kind: command.ScriptMessage, Name: "review"}}}, nil
			}
			r := deadlineRegistry(t, p)
			r.applyDeadlines(p.manifest.ID, []Deadline{{Cadence: "review", MapID: 1, At: 2500}})
			query := func() ReadView { return &cadenceView{} }
			var accepted int
			submit := func(string, []command.Command) error { accepted++; return nil }
			wake := func() { r.Deliver(Event{Kind: BuildingAdded, Tick: 2500, Map: 1, Subject: 90}, query, submit) }
			interval := func() { r.Due(p.manifest.ID, "review", 2500, 1, 0, query(), submit) }
			if first == "event" {
				wake()
				interval()
			} else {
				interval()
				wake()
			}
			r.RunDeadlines("test", 2500, query, submit, nil)
			if accepted != 1 || len(reasons) != 1 || r.HasDeadline("test", 2500) {
				t.Fatalf("coincident callback repeated: accepted=%d reasons=%v", accepted, reasons)
			}
		})
	}
}

func TestDeadlineRejectedSameTickEventKeepsAbsoluteRetry(t *testing.T) {
	p := &deadlineTestProvider{manifest: dueManifest(Cadence{
		Name: "review", Scope: ScopeMap, EventOnly: true, WakeOn: []EventKind{BuildingAdded},
	})}
	p.manifest.Capabilities = append(p.manifest.Capabilities, PostMessages)
	var fired []DueReason
	p.onDue = func(c DueContext) (Proposal, error) {
		fired = append(fired, c.Reason)
		return Proposal{Commands: []command.Command{{Kind: command.ScriptMessage, Name: "retry"}}}, nil
	}
	r := deadlineRegistry(t, p)
	r.applyDeadlines(p.manifest.ID, []Deadline{{Cadence: "review", MapID: 1, At: 2499}})
	query := func() ReadView { return &cadenceView{} }
	r.Deliver(Event{Kind: BuildingAdded, Tick: 2499, Map: 1}, query, func(string, []command.Command) error { return errors.New("refused") })
	r.RunDeadlines("test", 2499, query, deadlineSubmit, nil)
	if !r.HasDeadline("test", 2500) || !slices.Equal(fired, []DueReason{DueEvent}) {
		t.Fatalf("same-tick refused wake lost retry: %+v", fired)
	}
	r.RunDeadlines("test", 2500, query, deadlineSubmit, nil)
	if !slices.Equal(fired, []DueReason{DueEvent, DueDeadline}) || r.HasDeadline("test", 2501) {
		t.Fatalf("deadline recovery failed: %+v", fired)
	}
}

func TestDeadlineSameTickRearmExecutesNextEligibleTick(t *testing.T) {
	p := &deadlineTestProvider{manifest: dueManifest(Cadence{Name: "instant", Scope: ScopeMap, DeadlineOnly: true})}
	var at []uint64
	p.onDue = func(c DueContext) (Proposal, error) {
		at = append(at, c.Tick)
		if len(at) == 1 {
			return Proposal{Deadlines: []Deadline{{Cadence: "instant", MapID: 1, At: c.Tick}}}, nil
		}
		return Proposal{}, nil
	}
	r := deadlineRegistry(t, p)
	r.applyDeadlines(p.manifest.ID, []Deadline{{Cadence: "instant", MapID: 1, At: 2499}})
	query := func() ReadView { return &cadenceView{} }
	r.RunDeadlines("test", 2499, query, deadlineSubmit, nil)
	if !slices.Equal(at, []uint64{2499}) || !r.HasDeadline("test", 2500) {
		t.Fatalf("same-tick rearm recursed: calls=%v", at)
	}
	r.RunDeadlines("test", 2500, query, deadlineSubmit, nil)
	if !slices.Equal(at, []uint64{2499, 2500}) || r.HasDeadline("test", 2501) {
		t.Fatalf("next eligible dispatch failed: calls=%v", at)
	}
}
