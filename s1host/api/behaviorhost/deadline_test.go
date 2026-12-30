// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"encoding/binary"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

type gameDeadlineProvider struct {
	at      uint64
	allMaps bool
	seen    []behavior.DueContext
	restore int
	calls   int
}

func (*gameDeadlineProvider) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: "test.timer", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		Cadences:     []behavior.Cadence{{Name: "review", Scope: behavior.ScopeMap, DeadlineOnly: true}}}
}
func (p *gameDeadlineProvider) OnDue(c behavior.DueContext) (behavior.Proposal, error) {
	if c.Reason == behavior.DueRestored {
		p.restore++
		out := behavior.Proposal{}
		if p.allMaps {
			for _, id := range c.View.MapIDs() {
				out.Deadlines = append(out.Deadlines, behavior.Deadline{Cadence: "review", MapID: id, At: p.at})
			}
		} else {
			out.Deadlines = []behavior.Deadline{{Cadence: "review", MapID: 0, At: p.at}}
		}
		return out, nil
	}
	p.seen = append(p.seen, c)
	p.calls++
	p.at = c.Tick + 15
	return behavior.Proposal{Deadlines: []behavior.Deadline{{Cadence: "review", MapID: c.MapID, At: p.at}}}, nil
}
func (p *gameDeadlineProvider) SnapshotState() ([]byte, error) {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint64(data, p.at)
	return data, nil
}
func (p *gameDeadlineProvider) RestoreState(data []byte) error {
	if len(data) == 8 {
		p.at = binary.LittleEndian.Uint64(data)
	}
	return nil
}

func TestDeadlineRealGameIdle1000TicksHasZeroCallbacksAndViews(t *testing.T) {
	g := game.New(game.Config{Seed: 155, Width: 32, Height: 22})
	start := uint64(g.Tick())
	p := &gameDeadlineProvider{at: start + 2000}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1) // DueRestored constructs a single reservation
	if p.restore != 1 || p.calls != 0 {
		t.Fatalf("restore calls=%d deadlines=%d", p.restore, p.calls)
	}
	h.invalidateTickProbe()
	g.Step(1000)
	if p.calls != 0 || h.onTickRead != nil {
		t.Fatalf("1000 quiet ticks read/called provider: calls=%d read=%v", p.calls, h.onTickRead)
	}
	if uint64(g.Tick()) != start+1001 {
		t.Fatalf("tick=%d", g.Tick())
	}
	g.Step(999) // tick 2000 has not been executed
	if p.calls != 0 {
		t.Fatalf("deadline fired early at %d", g.Tick())
	}
	g.Step(1)
	if p.calls != 1 || p.seen[0].Reason != behavior.DueDeadline || p.seen[0].Tick != start+2000 || p.seen[0].ScheduledAt != start+2000 {
		t.Fatalf("first absolute call=%+v tick=%d", p.seen, g.Tick())
	}
	g.Step(14)
	if p.calls != 1 {
		t.Fatalf("rearmed deadline fired early: %+v", p.seen)
	}
	g.Step(1)
	if p.calls != 2 || p.seen[1].Tick != start+2015 {
		t.Fatalf("rearmed call=%+v", p.seen)
	}
}

func TestDeadlineRealGameStateHolderSaveRestoreAndOverdue(t *testing.T) {
	g := game.New(game.Config{Seed: 156, Width: 32, Height: 22})
	start := uint64(g.Tick())
	p := &gameDeadlineProvider{at: start + 27}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(10)
	q := &gameDeadlineProvider{}
	loaded, l, err := loadProviders(mustStore(t, h), q)
	if err != nil {
		t.Fatal(err)
	}
	if q.at != start+27 {
		t.Fatalf("holder state was not restored: %d", q.at)
	}
	g.Step(17)
	loaded.Step(17)
	if q.calls != 0 || p.calls != 0 {
		t.Fatal("restored deadline fired early")
	}
	g.Step(1)
	loaded.Step(1)
	if q.calls != 1 || q.seen[0].Tick != start+27 || p.calls != 1 || q.at != p.at || g.StateHash() != loaded.StateHash() {
		t.Fatalf("restored timer divergence: restored=%+v original=%+v", q.seen, p.seen)
	}
	q2 := &gameDeadlineProvider{}
	restarted, _, err := loadProviders(mustStore(t, l), q2)
	if err != nil {
		t.Fatal(err)
	}
	if q2.at != start+42 {
		t.Fatalf("checkpoint lost rearmed tick: %d", q2.at)
	}
	restarted.Step(14)
	if q2.calls != 0 {
		t.Fatal("restarted timer fired early")
	}
	restarted.Step(1)
	if q2.calls != 1 || q2.seen[0].Tick != start+42 {
		t.Fatalf("restart deadline=%+v", q2.seen)
	}
}

func TestDeadlineRealGameUnloadAndMapCloseDiscardStaleTimers(t *testing.T) {
	g := game.New(game.Config{Seed: 157, Width: 32, Height: 22})
	site, ok := game.DevOpenMap(g, 5)
	if !ok {
		t.Fatal("second map did not open")
	}
	start := uint64(g.Tick())
	p := &gameDeadlineProvider{at: start + 40, allMaps: true}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	if !h.registry.HasDeadline("test", start+40) {
		t.Fatal("deadline not armed")
	}
	h.Enqueue(behavior.Command{Kind: command.AbandonMap, Target: uint64(site), Map: uint32(site), MapSet: true})
	g.Step(2)
	g.Step(36)
	g.Step(1)
	if p.calls != 1 || p.seen[0].MapID != 0 {
		t.Fatalf("retired map's timer fired: %+v", p.seen)
	}
	if _, err := attachProviders(g); err != nil {
		t.Fatal(err)
	}
	g.Step(40)
	if p.calls != 1 {
		t.Fatalf("unloaded module received callbacks: %+v", p.seen)
	}
}

type cadenceTestView struct{ behavior.ReadView }

func (v *cadenceTestView) MapIDs() []uint32 { return []uint32{1, 2} }
func (v *cadenceTestView) PawnIDs(mapID uint32) []uint64 {
	if mapID == 1 {
		return []uint64{9}
	}
	return nil
}
func (v *cadenceTestView) BuildingIDs(mapID uint32) []uint64 {
	if mapID == 1 {
		return []uint64{30}
	}
	return nil
}
func (v *cadenceTestView) Pawn(uint32, uint64) (behavior.Pawn, bool) {
	return behavior.Pawn{Alive: true, Colonist: true}, true
}
func (v *cadenceTestView) Building(uint32, uint64) (behavior.Building, bool) {
	return behavior.Building{}, true
}

func TestDeadlineFiltersRetiredMapAndSubject(t *testing.T) {
	v := &cadenceTestView{}
	mapCd := behavior.Cadence{Scope: behavior.ScopeMap}
	pawnCd := behavior.Cadence{Scope: behavior.ScopePawn}
	bldgCd := behavior.Cadence{Scope: behavior.ScopeEntity, Kind: "building"}
	for _, tc := range []struct {
		cd      behavior.Cadence
		mapID   uint32
		subject uint64
		ok      bool
	}{
		{mapCd, 1, 0, true}, {mapCd, 99, 0, false},
		{pawnCd, 1, 9, true}, {pawnCd, 1, 10, false}, {pawnCd, 2, 9, false},
		{bldgCd, 1, 30, true}, {bldgCd, 1, 31, false},
	} {
		if got := validDeadline(v, tc.cd, tc.mapID, tc.subject); got != tc.ok {
			t.Errorf("scope=%d map=%d subject=%d: got %v want %v", tc.cd.Scope, tc.mapID, tc.subject, got, tc.ok)
		}
	}
}

var _ behavior.StateHolder = (*gameDeadlineProvider)(nil)

func TestDeadlineQuietAndUnloadedHaveNoAllocationOverhead(t *testing.T) {
	create := func(mode string) (*game.Game, *Runner, *gameDeadlineProvider) {
		g := game.New(game.Config{Seed: 159, Width: 32, Height: 22})
		var h *Runner
		var p *gameDeadlineProvider
		var err error
		switch mode {
		case "armed-idle":
			p = &gameDeadlineProvider{at: uint64(g.Tick()) + 9000}
			h, err = attachProviders(g, p)
		case "unloaded":
			h, err = attachProviders(g)
		}
		if err != nil {
			t.Fatal(err)
		}
		g.Step(8)
		if h != nil {
			h.invalidateTickProbe()
		}
		return g, h, p
	}
	var baseline float64
	for _, mode := range []string{"no-module", "unloaded", "armed-idle"} {
		g, h, p := create(mode)
		allocs := testing.AllocsPerRun(60, func() { g.Step(1) })
		if mode == "no-module" {
			baseline = allocs
		} else if allocs > baseline {
			t.Errorf("%s: allocations/step=%g, native baseline=%g", mode, allocs, baseline)
		}
		if p != nil && (p.calls != 0 || h.onTickRead != nil) {
			t.Fatalf("%s allocated a view or invoked OnDue: calls=%d read=%v", mode, p.calls, h.onTickRead)
		}
		t.Logf("%s: actual Game idle allocations/step=%.2f", mode, allocs)
	}
}

type deniedGameDeadline struct {
	at       uint64
	calls    int
	receipts []behavior.Event
}

func (p *deniedGameDeadline) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: "test.denied", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.SubscribeEvents},
		Events:       []behavior.EventKind{behavior.CommandResult},
		Cadences:     []behavior.Cadence{{Name: "clock", Scope: behavior.ScopeMap, DeadlineOnly: true}}}
}
func (p *deniedGameDeadline) OnDue(c behavior.DueContext) (behavior.Proposal, error) {
	if c.Reason == behavior.DueRestored {
		return behavior.Proposal{Deadlines: []behavior.Deadline{{Cadence: "clock", MapID: 0, At: p.at}}}, nil
	}
	p.calls++
	return behavior.Proposal{State: []byte("must-not-commit"), Commands: []behavior.Command{{
		Kind: command.ScriptMessage, Mode: command.ScriptNote, Name: "must-not-land", Request: 77,
	}}}, nil
}
func (p *deniedGameDeadline) OnEvents(_ behavior.ReadView, _ []byte, events []behavior.Event) (behavior.Proposal, error) {
	p.receipts = append(p.receipts, events...)
	return behavior.Proposal{}, nil
}

func TestDeadlineRealGameDeniedCommandReceiptAndAtomicTimerRetry(t *testing.T) {
	g := game.New(game.Config{Seed: 160, Width: 32, Height: 22})
	p := &deniedGameDeadline{at: uint64(g.Tick()) + 1}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	if p.calls != 1 || len(p.receipts) != 1 || p.receipts[0].Receipt == nil ||
		p.receipts[0].Receipt.Reason != "capability_denied" || p.receipts[0].Receipt.Applied ||
		p.receipts[0].Receipt.Request != 77 || len(h.Failures()) != 1 {
		t.Fatalf("real Game rejected deadline not atomic: calls=%d receipts=%+v failures=%+v", p.calls, p.receipts, h.Failures())
	}
	if got := h.registry.Export(); len(got) != 1 || len(got[0].Data) != 0 {
		t.Fatalf("refused deadline changed provider state: %+v", got)
	}
	if !h.registry.HasDeadline("test", uint64(g.Tick())) {
		t.Fatal("refused deadline lost next-tick retry")
	}
	for _, message := range g.World().Messages {
		if message.Text == "must-not-land" {
			t.Fatal("refused deadline applied command")
		}
	}
}
