// SPDX-License-Identifier: GPL-3.0-only

package behaviorhost

import (
	"strings"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
)

type rejectedRootSubscriber struct {
	scriptedProvider
	received []behavior.Event
}

func (p *rejectedRootSubscriber) OnEvents(_ behavior.ReadView, _ []byte, events []behavior.Event) (behavior.Proposal, error) {
	for _, e := range events {
		p.received = append(p.received, e)
		if e.Receipt != nil && e.Receipt.Request == 1 {
			// A finite reactive refusal must follow the complete original
			// batch, even if the batch itself exceeds the recursion guard.
			c := wallFrame(99, 8, 8)
			c.Request = uint64(behavior.MaxPlayerCommands + 1)
			return behavior.Proposal{Commands: []behavior.Command{c}}, nil
		}
	}
	return behavior.Proposal{}, nil
}

func TestRejectedOriginalBatchDeliversEveryReceipt(t *testing.T) {
	g := game.New(game.Config{Seed: 5, Width: 32, Height: 24})
	const count = behavior.MaxPlayerCommands
	p := &rejectedRootSubscriber{scriptedProvider: scriptedProvider{manifest: behavior.Manifest{ID: "test.rejectbatch", EveryTicks: 500, StateVersion: 1,
		Events:       []behavior.EventKind{behavior.CommandResult},
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames, behavior.SubscribeEvents}},
		propose: func(behavior.ReadView, []byte) (behavior.Proposal, error) {
			cmds := make([]behavior.Command, count)
			for i := range cmds {
				cmds[i] = wallFrame(0, 8, 8)
				cmds[i].Request = uint64(i + 1)
			}
			return behavior.Proposal{Commands: cmds}, nil
		}}}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	var receipts []CommandReceiptObservation
	h.ObserveCommandReceipts(func(r CommandReceiptObservation) { receipts = append(receipts, r) })
	g.Step(2)
	if frames := g.World().Frames; len(frames) != 0 {
		t.Fatalf("refused batch applied frames: %v", frames)
	}
	if len(h.Failures()) != 2 {
		t.Fatalf("expected root and finite reactive gate failures: %v", h.Failures())
	}
	if len(receipts) != count+1 || len(p.received) != count+1 {
		t.Fatalf("refused requests lost: observer=%d subscriber=%d expected=%d", len(receipts), len(p.received), count+1)
	}
	for i, rc := range receipts {
		if rc.Provider != "test.rejectbatch" || rc.Receipt.Request != uint64(i+1) || rc.Receipt.Applied || rc.Receipt.Reason != "gate_refused" {
			t.Fatalf("wrong receipt %d: %+v", i, rc)
		}
		ev := p.received[i]
		if ev.Receipt == nil || *ev.Receipt != rc.Receipt || (i > 0 && ev.Sequence != p.received[i-1].Sequence+1) {
			t.Fatalf("wrong original subscriber receipt/sequence %d: %+v", i, ev)
		}
	}
}

// One failed receipt can generate an ordinary finite batch of its own.
// Its siblings are independent outcomes, not 1100 recursive retries.
type rejectedFanoutSubscriber struct {
	scriptedProvider
	received []behavior.Event
}

func (p *rejectedFanoutSubscriber) OnEvents(_ behavior.ReadView, _ []byte, events []behavior.Event) (behavior.Proposal, error) {
	p.received = append(p.received, events...)
	for _, e := range events {
		if e.Receipt != nil && e.Receipt.Request == 1 {
			cmds := make([]behavior.Command, behavior.MaxPlayerCommands)
			for i := range cmds {
				cmds[i] = wallFrame(99, 8, 8)
				cmds[i].Request = uint64(i + 2)
			}
			return behavior.Proposal{Commands: cmds}, nil
		}
	}
	return behavior.Proposal{}, nil
}

func TestRejectedFiniteReactiveBatchDeliversEveryReceipt(t *testing.T) {
	g := game.New(game.Config{Seed: 5, Width: 32, Height: 24})
	p := &rejectedFanoutSubscriber{scriptedProvider: scriptedProvider{
		manifest: behavior.Manifest{ID: "test.rejectfanout", EveryTicks: 500, StateVersion: 1,
			Events:       []behavior.EventKind{behavior.CommandResult},
			Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames, behavior.SubscribeEvents}},
		propose: func(behavior.ReadView, []byte) (behavior.Proposal, error) {
			c := wallFrame(99, 8, 8)
			c.Request = 1
			return behavior.Proposal{Commands: []behavior.Command{c}}, nil
		},
	}}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	var receipts []CommandReceiptObservation
	h.ObserveCommandReceipts(func(r CommandReceiptObservation) { receipts = append(receipts, r) })
	g.Step(2)
	if len(g.World().Frames) != 0 || len(h.Failures()) != 2 {
		t.Fatalf("wrong physical outcome/failures: %v", h.Failures())
	}
	want := 1 + behavior.MaxPlayerCommands
	if len(receipts) != want || len(p.received) != want {
		t.Fatalf("finite fanout lost: observer=%d subscriber=%d want=%d", len(receipts), len(p.received), want)
	}
	for i, r := range receipts {
		e := p.received[i]
		if r.Receipt.Request != uint64(i+1) || r.Receipt.Applied || r.Receipt.Reason != "gate_refused" || e.Receipt == nil || *e.Receipt != r.Receipt || (i > 0 && e.Sequence != p.received[i-1].Sequence+1) {
			t.Fatalf("bad outcome %d: observer=%+v event=%+v", i, r, e)
		}
	}
}

// A genuinely unbounded reaction is still bounded. It must not disappear
// from the existing owner failure/checkpoint contract as a successful save.
type rejectedLoopSubscriber struct {
	scriptedProvider
	calls int
}

func (p *rejectedLoopSubscriber) OnEvents(_ behavior.ReadView, _ []byte, events []behavior.Event) (behavior.Proposal, error) {
	p.calls++
	c := wallFrame(99, 8, 8)
	c.Request = events[len(events)-1].Subject + 1
	return behavior.Proposal{Commands: []behavior.Command{c}}, nil
}

func TestRejectedRecursiveExhaustionCannotCheckpoint(t *testing.T) {
	g := game.New(game.Config{Seed: 5, Width: 32, Height: 24})
	p := &rejectedLoopSubscriber{scriptedProvider: scriptedProvider{
		manifest: behavior.Manifest{ID: "test.rejectloop", EveryTicks: 1, StateVersion: 1,
			Events:       []behavior.EventKind{behavior.CommandResult},
			Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames, behavior.SubscribeEvents}},
		propose: func(behavior.ReadView, []byte) (behavior.Proposal, error) {
			c := wallFrame(99, 8, 8)
			c.Request = 1
			return behavior.Proposal{Commands: []behavior.Command{c}}, nil
		},
	}}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1)
	if p.calls != 65 || len(h.rejected) != 1 || h.rejected[0].Subject != 66 {
		t.Fatalf("recursive limit or exact unfinished suffix: callbacks=%d pending=%+v", p.calls, h.rejected)
	}
	f := h.Failures()
	if len(f) == 0 || f[len(f)-1].ID != "test.rejectloop" || !strings.Contains(f[len(f)-1].Cause, "recursive rejection delivery exhausted") {
		t.Fatalf("missing explicit terminal failure: %+v", f)
	}
	if _, err := h.ExportStates(); err == nil || !strings.Contains(err.Error(), "request 66") {
		t.Fatalf("incomplete export: %v", err)
	}
	if _, err := h.Save(); err == nil || !strings.Contains(err.Error(), "request 66") {
		t.Fatalf("incomplete save: %v", err)
	}
	staged := false
	if err := h.DeliverRecordedModInput("test", uint64(g.Tick()), func() error { staged = true; return nil }); err == nil || staged {
		t.Fatal("terminal input accepted")
	}
	g.Step(3)
	if p.calls != 65 || len(h.rejected) != 1 || h.rejected[0].Subject != 66 {
		t.Fatal("terminal owner consumed later callbacks")
	}
	if len(g.World().Frames) != 0 {
		t.Fatal("refused proposal applied")
	}
}
