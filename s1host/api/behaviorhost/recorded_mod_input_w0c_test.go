// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva
package behaviorhost

import (
	"errors"
	"strings"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

// The sandbox runtime is the only stage authority; the Core Game never gets
// an external feed, credential, owner, request-ID, input bytes or queue.
// This owner-owned fixture exercises the actual registered native provider,
// existing typed Registry.commit, physical Game step, Save/fresh replay, and
// refusal reasons without creating an S1 policy engine or a synthetic command
// gate. W15/W16 alone bind their actual runtime ModInput under that callback.
type w0cRecordedInputProvider struct {
	callbacks int
	chosen    bool
	bad       bool
}

func (*w0cRecordedInputProvider) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: "test.recorded.native", StateVersion: 1, EveryTicks: 500,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames}}
}
func (*w0cRecordedInputProvider) Propose(behavior.ReadView, []byte) (behavior.Proposal, error) {
	return behavior.Proposal{}, nil // Native tick never pulls from an external planner
}
func (p *w0cRecordedInputProvider) OnExternalArrival(v behavior.ReadView) (behavior.Proposal, error) {
	p.callbacks++
	if v.Tick() == 0 {
		return behavior.Proposal{}, errors.New("missing original Native tick")
	}
	if !p.chosen {
		return behavior.Proposal{}, errors.New("mod input not supplied by selected runtime")
	}
	p.chosen = false
	if p.bad {
		return behavior.Proposal{Commands: []behavior.Command{{Kind: command.DraftPawn, MapSet: true, Map: 99, Pawn: 1}}}, nil
	}
	return behavior.Proposal{Commands: []behavior.Command{wallFrame(0, 6, 6)}}, nil
}

// A second independently named native receiver makes a module ambiguous;
// an ordinary native non-receiver provider must NOT disable its one Guest.
type w0cSecondRecordedReceiver struct{ *w0cRecordedInputProvider }

func (p *w0cSecondRecordedReceiver) Manifest() behavior.Manifest {
	m := p.w0cRecordedInputProvider.Manifest()
	m.ID = "test.recorded.second"
	return m
}

func TestW0CRecordedModInputTargetsOnlyOneSelectedNativeRuntimeAtK(t *testing.T) {
	g := game.New(game.Config{Seed: 17, Width: 32, Height: 32})
	provider := &w0cRecordedInputProvider{}
	runner, err := attachProviders(g, provider)
	if err != nil {
		t.Fatal(err)
	}
	if !runner.RecordedModInputRecipient("test") || runner.RecordedModInputRecipient("foreign") || runner.RecordedModInputRecipient("") {
		t.Fatal("Native Runner scoped module missing/foreign duplicate receiver")
	}
	// A module legitimately contains multiple native providers. Exactly
	// one explicitly registered receiver is unambiguous and must work;
	// otherwise the S1 selected Guest would be unreachable.
	mixed, err := Attach(game.New(game.Config{Seed: 18, Width: 32, Height: 32}), Sources{}, nil, testModule(
		&w0cRecordedInputProvider{}, testProvider{id: "test.other"}))
	if err != nil {
		t.Fatal(err)
	}
	if !mixed.RecordedModInputRecipient("test") {
		t.Fatal("one selected sandbox receiver wrongly disabled by unrelated native providers")
	}
	// Two independently registered handlers are ambiguous even when their
	// module ID is the same; refuse instead of selecting the first provider.
	ambiguous, err := Attach(game.New(game.Config{Seed: 18, Width: 32, Height: 32}), Sources{}, nil, testModule(
		&w0cRecordedInputProvider{}, &w0cSecondRecordedReceiver{&w0cRecordedInputProvider{}}))
	if err != nil {
		t.Fatal(err)
	}
	if ambiguous.RecordedModInputRecipient("test") ||
		ambiguous.DeliverRecordedModInput("test", uint64(ambiguous.g.Tick()), func() error { return nil }) == nil {
		t.Fatal("ambiguous selected module delivered an arbitrary runtime input")
	}

	g.Step(3)
	k := uint64(g.Tick())
	baseline := mustStore(t, runner)
	// Runtime input can NEVER be delivered before authoritative original K,
	// to another module, or without the runtime staging callback.
	stageCalls := 0
	stage := func() error { stageCalls++; provider.chosen = true; return nil }
	if err := runner.DeliverRecordedModInput("foreign", k, stage); err == nil || stageCalls != 0 {
		t.Fatal("foreign sandbox triggered original recorded runtime input")
	}
	if err := runner.DeliverRecordedModInput("test", k+1, stage); err == nil || stageCalls != 0 {
		t.Fatal("future K triggered original sandbox input")
	}
	if err := runner.DeliverRecordedModInput("test", k, nil); err == nil || stageCalls != 0 {
		t.Fatal("missing stage callback was accepted")
	}
	reject := errors.New("unapproved runtime input")
	if err := runner.DeliverRecordedModInput("test", k, func() error { stageCalls++; return reject }); !errors.Is(err, reject) || provider.callbacks != 0 {
		t.Fatal("runtime rejection invoked selected Native provider")
	}
	if err := runner.DeliverRecordedModInput("test", k, stage); err != nil {
		t.Fatalf("valid signed sandbox stage did not enter Native typed gate %v", err)
	}
	if provider.callbacks != 1 || stageCalls != 2 || uint64(g.Tick()) != k {
		t.Fatal("original Native event invoked wrong amount or advanced native tick")
	}
	if len(g.World().Frames) != 0 {
		t.Fatal("recorded mod input bypassed native next-step typed command queue")
	}
	g.Step(1)
	if len(g.World().Frames) != 1 || g.World().Frames[0].X != 6 || g.World().Frames[0].Y != 6 {
		t.Fatalf("Native typed gate did not apply wall Frame on K+1: %+v", g.World().Frames)
	}
	original := g.StateHash()
	replayProvider := &w0cRecordedInputProvider{}
	fresh, loaded, err := loadProviders(baseline, replayProvider)
	if err != nil {
		t.Fatal(err)
	}
	if uint64(fresh.Tick()) != k {
		t.Fatalf("fresh original saved Game tick=%d want%d", fresh.Tick(), k)
	}
	// The APP-owned persistent recorded input bytes are not in Game.Save or
	// Headless. Simulate the embedder replaying exactly its one K entry with
	// no worker: runtime callback consumes selected input and native gate.
	replayStageCalls := 0
	if err := loaded.DeliverRecordedModInput("test", k, func() error { replayStageCalls++; replayProvider.chosen = true; return nil }); err != nil {
		t.Fatal(err)
	}
	fresh.Step(1)
	if fresh.StateHash() != original || replayStageCalls != 1 || replayProvider.callbacks != 1 {
		t.Fatalf("same original K native typed-command replay mismatched: live=%x replay=%x stages=%d", original, fresh.StateHash(), replayStageCalls)
	}
	t.Logf("W0C_NATIVE_K_RECORDED_INPUT_ONE_SANDBOX_TYPED_GATE_SAVE_REOPEN_REPLAY_PASS K=%d staged=%d appliedFrames=%d fullStateHash=%x noGoPlannerInCore=true", k, stageCalls, len(g.World().Frames), original)
}

func TestW0CRecordedModInputPreservesNativeTypedCommandRefusal(t *testing.T) {
	g := game.New(game.Config{Seed: 1, Width: 32, Height: 32})
	p := &w0cRecordedInputProvider{bad: true}
	r, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	k := uint64(g.Tick())
	before := g.StateHash()
	beforeSequence := r.EventSequence()
	var receipts []CommandReceiptObservation
	r.ObserveCommandReceipts(func(rc CommandReceiptObservation) { receipts = append(receipts, rc) })
	if err := r.DeliverRecordedModInput("test", k, func() error { p.chosen = true; return nil }); err == nil || !strings.Contains(err.Error(), "capability denied") {
		t.Fatalf("invalid typed native command not rejected with original gate reason: %v", err)
	}
	if p.callbacks != 1 || len(r.pending) != 0 || r.EventSequence() != beforeSequence+1 {
		t.Fatalf("invalid native target changed callbacks/queue or lost refusal ordinal: callbacks=%d pending=%d seq=%d->%d", p.callbacks, len(r.pending), beforeSequence, r.EventSequence())
	}
	if len(receipts) != 1 || receipts[0].Provider != p.Manifest().ID || receipts[0].Receipt.Applied || receipts[0].Receipt.Reason != "capability_denied" {
		t.Fatalf("wrong original refusal receipt: %+v", receipts)
	}
	physical := g.StateHash() // the delivery count is in the runner's part
	if physical != before {
		t.Fatal("invalid native target mutated state besides its refusal delivery ordinal")
	}
	g.Step(1)
	if len(g.World().Frames) != 0 {
		t.Fatalf("refused Native command reached Game: %+v", g.World().Frames)
	}
	t.Logf("W0C_NATIVE_TYPED_GATE_REJECT_BAD_MAP true noS1HostOrFeedInGame=true")
}
