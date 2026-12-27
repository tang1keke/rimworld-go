// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

func TestCommandKindsUseNativeCapability(t *testing.T) {
	for kind, want := range map[command.Kind]Capability{
		command.DraftPawn:              ControlTactics,
		command.SetThreatResponse:      ControlTactics,
		command.AssignBedOwner:         ManageBuilding,
		command.MovePawn:               ControlTactics,
		command.AttackPawn:             ControlTactics,
		command.RetreatRaidGroup:       ControlTactics,
		command.SetTurretHold:          ControlTactics,
		command.SetMortarTarget:        ControlTactics,
		command.ClearMortarTarget:      ControlTactics,
		command.BehaviorCrops:          ManageCrops,
		command.BehaviorInfrastructure: ManageInfrastructure,
		command.ScriptMessage:          PostMessages,
		command.ScriptSpawn:            SpawnItemsCap,
	} {
		caps := capabilitiesOf(kind)
		if len(caps) != 1 || caps[0] != want {
			t.Errorf("kind %d capabilities %v, want %q", kind, caps, want)
		}
		if !allowedCapability(want) {
			t.Errorf("capability %q not accepted by the core API", want)
		}
	}
	if got := capabilitiesOf(command.DesignateBuild); len(got) != 2 {
		t.Errorf("DesignateBuild capabilities %v", got)
	}
	for _, k := range []command.Kind{command.ModCommand, command.None, command.DevFinishResearch} {
		if len(capabilitiesOf(k)) != 0 {
			t.Errorf("kind %d must never be a provider's", k)
		}
	}
}

func TestProviderCommandNeedsItsCapability(t *testing.T) {
	r := NewRegistry()
	p := registryTestProvider{manifest: manifestFor("test.alpha"), call: func(ReadView, []byte) (Proposal, error) {
		return Proposal{Commands: []command.Command{{Kind: command.DraftPawn}}}, nil
	}}
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	submitted := 0
	r.Step(5, func() ReadView { return &registryReadView{} }, func(string, []command.Command) error { submitted++; return nil })
	if submitted != 0 || len(r.Failures()) != 1 {
		t.Fatalf("a Draft command without ControlTactics passed: submitted=%d failures=%v", submitted, r.Failures())
	}
}

type deferringProvider struct {
	registryTestProvider
	accept *int // events taken per delivery
	got    *[]uint64
}

func (p deferringProvider) OnEvents(_ ReadView, _ []byte, ev []Event) (Proposal, error) {
	var out Proposal
	for i, e := range ev {
		if i >= *p.accept {
			out.DeferFrom = e.Sequence
			break
		}
		*p.got = append(*p.got, e.Sequence)
	}
	return out, nil
}

func TestDeferFromKeepsTheSuffixForRedelivery(t *testing.T) {
	var got []uint64
	accept := 0
	m := manifestFor("test.defer")
	m.Capabilities = append(m.Capabilities, SubscribeEvents)
	m.Events = []EventKind{HourTick}
	p := deferringProvider{registryTestProvider{manifest: m, call: func(ReadView, []byte) (Proposal, error) { return Proposal{}, nil }}, &accept, &got}
	r := NewRegistry()
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	submit := func(string, []command.Command) error { return nil }
	world := func() ReadView { return &registryReadView{} }
	r.Deliver(Event{Kind: HourTick, Tick: 1}, world, submit) // full: takes none, defers event 1
	saved := r.Export()
	if len(saved[0].Deferred) != 1 || saved[0].Deferred[0].Sequence != 1 || len(got) != 0 {
		t.Fatalf("deferred=%+v got=%v", saved[0].Deferred, got)
	}
	r2 := NewRegistry() // the deferred event survives a save and load
	if err := r2.Restore(saved); err != nil {
		t.Fatal(err)
	}
	if err := r2.Register(p); err != nil {
		t.Fatal(err)
	}
	accept = 1
	r2.Deliver(Event{Kind: HourTick, Tick: 3}, world, submit) // batch {1, 2}: takes 1, defers 2
	r2.Deliver(Event{Kind: HourTick, Tick: 4}, world, submit) // batch {2, 3}: takes 2, defers 3
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("accepted sequences %v, want 1 then 2 in order", got)
	}
	if d := r2.Export()[0].Deferred; len(d) != 1 || d[0].Sequence != 3 {
		t.Fatalf("deferred after redelivery=%+v", d)
	}
}

func TestSharedOrderKindsAreNarrowedByOrder(t *testing.T) {
	mining := registered{caps: map[Capability]bool{ManageMining: true, ManageTrade: true}}
	for c, want := range map[command.Command]bool{
		{Kind: command.Undesignate, Order: command.OrderMine}:    true,
		{Kind: command.Undesignate, Order: command.OrderCut}:     false,
		{Kind: command.Prioritize, Order: command.OrderTrade}:    true,
		{Kind: command.Prioritize, Order: command.OrderUseComms}: true,
		{Kind: command.Prioritize, Order: command.OrderMine}:     false,
	} {
		if got := mining.permits(c); got != want {
			t.Errorf("%+v permitted=%v, want %v", c, got, want)
		}
	}
}

func TestDeliverToTellsOnlyTheNamedProvider(t *testing.T) {
	r := NewRegistry()
	var gotA, gotB []uint64
	for _, x := range []struct {
		id  string
		got *[]uint64
	}{{"test.a", &gotA}, {"test.b", &gotB}} {
		m := manifestFor(x.id)
		m.Capabilities = append(m.Capabilities, SubscribeEvents)
		m.Events = []EventKind{CommandResult}
		accept := 5
		p := deferringProvider{registryTestProvider{manifest: m, call: func(ReadView, []byte) (Proposal, error) { return Proposal{}, nil }}, &accept, x.got}
		if err := r.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	r.DeliverTo("test.b", Event{Kind: CommandResult, Receipt: &CommandReceiptFacts{Request: 7, Applied: true}},
		func() ReadView { return &registryReadView{} }, func(string, []command.Command) error { return nil })
	if len(gotA) != 0 || len(gotB) != 1 {
		t.Fatalf("a=%v b=%v: only test.b is told", gotA, gotB)
	}
}

// A provider's proposal carries as many commands as it needs, atomically with
// its state (a joiner's whole profile: 24 schedule hours plus priorities, and
// several joiners in one tick). Only the state size is bounded; the cap that
// remains is a player's ModCommand answer (MaxPlayerCommands).
func TestProviderProposalIsNotBoundedInCommandCount(t *testing.T) {
	const many = 5 * 64
	m := manifestFor("test.many")
	m.Capabilities = append(m.Capabilities, ControlTactics)
	r := NewRegistry()
	p := registryTestProvider{manifest: m, call: func(ReadView, []byte) (Proposal, error) {
		cmds := make([]command.Command, many)
		for i := range cmds {
			cmds[i] = command.Command{Kind: command.DraftPawn, Pawn: uint64(i + 1)}
		}
		return Proposal{Commands: cmds, State: []byte("done")}, nil
	}}
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	var submitted []command.Command
	r.Step(5, func() ReadView { return &registryReadView{} }, func(_ string, c []command.Command) error {
		submitted = append(submitted, c...)
		return nil
	})
	if len(submitted) != many || len(r.Failures()) != 0 {
		t.Fatalf("submitted %d of %d commands, failures=%v", len(submitted), many, r.Failures())
	}
	if state, _ := r.State("test.many"); string(state) != "done" {
		t.Fatalf("the state was not stored with the proposal: %q", state)
	}
}

// The global delivery ordinal is not the provider's last queued event.
// Completed deliveries and dispatches without an interested provider both
// advance it. Restoring the native save must keep that exact watermark.
func TestRestoreDeliveryWatermark(t *testing.T) {
	var got []uint64
	accept := 1
	m := manifestFor("test.watermark")
	m.Capabilities = append(m.Capabilities, SubscribeEvents)
	m.Events = []EventKind{HourTick}
	p := deferringProvider{registryTestProvider{manifest: m, call: func(ReadView, []byte) (Proposal, error) { return Proposal{}, nil }}, &accept, &got}
	r := NewRegistry()
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	submit := func(string, []command.Command) error { return nil }
	world := func() ReadView { return &registryReadView{} }
	r.Deliver(Event{Kind: HourTick, Tick: 1}, world, submit)
	r.DeliverTo("test.absent", Event{Kind: HourTick, Tick: 2}, world, submit)
	accept = 0
	r.Deliver(Event{Kind: HourTick, Tick: 3}, world, submit)
	r.DeliverTo("test.absent", Event{Kind: HourTick, Tick: 4}, world, submit)
	saved, seq := r.Export(), r.EventSequence()
	if seq != 4 || len(saved[0].Deferred) != 1 || saved[0].Deferred[0].Sequence != 3 {
		t.Fatalf("wrong completed/deferred watermark: %d %+v", seq, saved)
	}
	if err := NewRegistry().RestoreAt(saved, 2); err == nil {
		t.Fatal("accepted watermark before a saved deferred event")
	}
	legacy := NewRegistry()
	if err := legacy.Restore(saved); err != nil || legacy.EventSequence() != 3 {
		t.Fatalf("legacy floor=%d, %v", legacy.EventSequence(), err)
	}
	replay := NewRegistry()
	if err := replay.RestoreAt(saved, seq); err != nil {
		t.Fatal(err)
	}
	if err := replay.Register(p); err != nil {
		t.Fatal(err)
	}
	accept = 2
	replay.Deliver(Event{Kind: HourTick, Tick: 5}, world, submit)
	if len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 5 || replay.EventSequence() != 5 {
		t.Fatalf("restored actual delivery sequence %v watermark=%d", got, replay.EventSequence())
	}
}

func TestHuntDesignationNeedsManageAnimals(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		c := command.Command{Kind: command.DesignateHunt, Enabled: enabled, X: 2, Y: 3}
		for _, cap := range []Capability{ManageAnimals, ControlJobs, ControlTactics, ManageMining, ProposeCommands} {
			if got := Permits(map[Capability]bool{cap: true}, c); got != (cap == ManageAnimals) {
				t.Fatalf("hunt enabled=%v cap=%q permitted=%v", enabled, cap, got)
			}
		}
		if Permits(nil, c) {
			t.Fatal("hunt passed without capability")
		}
	}
}

func TestDeconstructionCancellationRequiresExistingCapability(t *testing.T) {
	c := command.Command{Kind: command.Undesignate, Order: command.OrderDeconstruct}
	for _, cap := range []Capability{DesignateDeconstructs, ManageMining, ManageBuilding, ControlJobs, ProposeCommands} {
		if got := Permits(map[Capability]bool{cap: true}, c); got != (cap == DesignateDeconstructs) {
			t.Fatalf("cap %s cancellation permitted=%v", cap, got)
		}
	}
	for _, ord := range []command.Order{command.OrderMine, command.OrderCut, command.OrderTame} {
		if Permits(map[Capability]bool{DesignateDeconstructs: true}, command.Command{Kind: command.Undesignate, Order: ord}) {
			t.Fatalf("deconstruct capability permitted unrelated cancellation %v", ord)
		}
	}
}
