// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
)

type holderState struct {
	N     int
	Ticks []uint64
}

func (s *holderState) step(tick uint64) {
	s.N++
	s.Ticks = append(s.Ticks, tick)
	if len(s.Ticks) > 16 {
		s.Ticks = s.Ticks[1:]
	}
}

func holderManifest(id string) behavior.Manifest {
	return behavior.Manifest{ID: id, EveryTicks: 1, StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
}

// byteCounter keeps its state as bytes the host hands back every call.
type byteCounter struct{ id string }

func (p byteCounter) Manifest() behavior.Manifest { return holderManifest(p.id) }
func (p byteCounter) Propose(w behavior.ReadView, state []byte) (behavior.Proposal, error) {
	var st holderState
	if len(state) > 0 {
		if err := json.Unmarshal(state, &st); err != nil {
			return behavior.Proposal{}, err
		}
	}
	st.step(w.Tick())
	data, err := json.Marshal(st)
	return behavior.Proposal{State: data}, err
}

// liveCounter is the same logic on live state, bytes only at a boundary.
type liveCounter struct {
	id        string
	live      holderState
	seen      []int // len(state) of each Propose: a holder is handed none
	restored  int
	snapshots int
	bigState  bool
	badReturn bool
}

func (p *liveCounter) Manifest() behavior.Manifest { return holderManifest(p.id) }
func (p *liveCounter) Propose(w behavior.ReadView, state []byte) (behavior.Proposal, error) {
	p.seen = append(p.seen, len(state))
	p.live.step(w.Tick())
	if p.badReturn {
		return behavior.Proposal{State: []byte("{}")}, nil
	}
	return behavior.Proposal{}, nil
}

func (p *liveCounter) SnapshotState() ([]byte, error) {
	p.snapshots++
	if p.bigState {
		return make([]byte, behavior.MaxStateBytes+1), nil
	}
	return json.Marshal(p.live)
}

func (p *liveCounter) RestoreState(data []byte) error {
	p.restored++
	p.live = holderState{}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, &p.live)
}

func holderGame(t *testing.T, p behavior.Provider) (*game.Game, *Runner) {
	t.Helper()
	g := game.New(game.Config{Seed: 11, Width: 24, Height: 16})
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	return g, h
}

func TestStateHolderMatchesTheByteWayAtCheckpoints(t *testing.T) {
	byteGame, byteHost := holderGame(t, byteCounter{id: "test.counter"})
	live := &liveCounter{id: "test.counter"}
	liveGame, liveHost := holderGame(t, live)
	const ticks = 40
	byteGame.Step(ticks)
	liveGame.Step(ticks)
	if len(byteHost.Failures())+len(liveHost.Failures()) != 0 {
		t.Fatalf("failures: %v %v", byteHost.Failures(), liveHost.Failures())
	}
	// No state bytes were handed to the holder, and none were taken before now.
	for i, n := range live.seen {
		if n != 0 {
			t.Fatalf("Propose %d was handed %d state bytes", i, n)
		}
	}
	if live.snapshots != 0 {
		t.Fatalf("SnapshotState ran %d times before any boundary", live.snapshots)
	}
	want, err := byteHost.ExportStates()
	if err != nil {
		t.Fatal(err)
	}
	got, err := liveHost.ExportStates()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) || len(got) != 1 || len(got[0].Data) == 0 {
		t.Fatalf("export differs:\nbyte path %+v\nholder    %+v", want, got)
	}
	if byteGame.StateHash() != liveGame.StateHash() {
		t.Fatal("state hash differs between the byte path and the holder")
	}
	if a, b := fingerprint(t, byteHost), fingerprint(t, liveHost); a != b {
		t.Fatalf("save differs:\n%s\n%s", a, b)
	}
	if live.snapshots == 0 {
		t.Fatal("the save did not snapshot the holder")
	}

	// A save of the holder loads into a fresh holder and the two keep agreeing.
	again := &liveCounter{id: "test.counter"}
	loaded, loadedHost, err := loadProviders(mustStore(t, liveHost), again)
	if err != nil {
		t.Fatal(err)
	}
	if again.restored != 1 || again.live.N != ticks {
		t.Fatalf("holder restored %d times with N=%d, want once with N=%d", again.restored, again.live.N, ticks)
	}
	loaded.Step(5)
	byteGame.Step(5)
	a, _ := loadedHost.ExportStates()
	b, _ := byteHost.ExportStates()
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("after a reload the holder diverged:\n%+v\n%+v", a, b)
	}
}

func TestStateHolderOverTheCapFailsTheSaveVisibly(t *testing.T) {
	live := &liveCounter{id: "test.counter", bigState: true}
	g, h := holderGame(t, live)
	g.Step(2)
	if _, err := h.ExportStates(); err == nil {
		t.Fatal("an over-limit holder state exported")
	}
	if _, err := h.Save(); err == nil {
		t.Fatal("the save of an over-limit holder state succeeded")
	}
	if _, ok := h.ProviderState("test.counter"); ok || len(h.Failures()) == 0 {
		t.Fatal("ProviderState must fail visibly for an over-limit holder")
	}
}

func TestStateHolderRefusesProposedStateBytes(t *testing.T) {
	live := &liveCounter{id: "test.counter", badReturn: true}
	g, h := holderGame(t, live)
	g.Step(1)
	fails := h.Failures()
	if len(fails) != 1 || fmt.Sprint(fails[0].Cause) == "" {
		t.Fatalf("a holder returning state bytes was not refused: %+v", fails)
	}
}

func TestStateHolderSetProviderStateRestoresLiveState(t *testing.T) {
	live := &liveCounter{id: "test.counter"}
	g, h := holderGame(t, live)
	g.Step(3)
	if err := h.SetProviderState("test.counter", []byte(`{"N":100,"Ticks":[1]}`)); err != nil {
		t.Fatal(err)
	}
	if live.live.N != 100 {
		t.Fatalf("SetProviderState did not restore the live state: %+v", live.live)
	}
	data, ok := h.ProviderState("test.counter")
	if !ok || string(data) != `{"N":100,"Ticks":[1]}` {
		t.Fatalf("ProviderState = %q ok=%v", data, ok)
	}
}

// txCounter is the byte counter's logic on live state with commit/rollback:
// every other call it proposes a command its capabilities refuse, so the host
// must roll that call's mutation back, as the byte path never stores its state.
type txCounter struct {
	id              string
	live, before    holderState
	commits, rolled int
	refuse          func(call int) bool
	calls           int
}

func (p *txCounter) Manifest() behavior.Manifest { return holderManifest(p.id) }
func (p *txCounter) Propose(w behavior.ReadView, _ []byte) (behavior.Proposal, error) {
	p.calls++
	p.before = holderState{N: p.live.N, Ticks: append([]uint64(nil), p.live.Ticks...)}
	p.live.step(w.Tick())
	if p.refuse(p.calls) {
		return behavior.Proposal{Commands: []behavior.Command{{Kind: behavior.FireIncident, Name: "x", MapSet: true}}}, nil
	}
	return behavior.Proposal{}, nil
}
func (p *txCounter) CommitState()   { p.commits++ }
func (p *txCounter) RollbackState() { p.rolled++; p.live = p.before }
func (p *txCounter) SnapshotState() ([]byte, error) {
	return json.Marshal(p.live)
}
func (p *txCounter) RestoreState(data []byte) error {
	p.live = holderState{}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, &p.live)
}

// byteRefuser is the same logic on the byte path: state only changes when the
// proposal is accepted.
type byteRefuser struct {
	id     string
	refuse func(call int) bool
	calls  *int
}

func (p byteRefuser) Manifest() behavior.Manifest { return holderManifest(p.id) }
func (p byteRefuser) Propose(w behavior.ReadView, state []byte) (behavior.Proposal, error) {
	*p.calls++
	var st holderState
	if len(state) > 0 {
		if err := json.Unmarshal(state, &st); err != nil {
			return behavior.Proposal{}, err
		}
	}
	st.step(w.Tick())
	data, err := json.Marshal(st)
	if p.refuse(*p.calls) {
		return behavior.Proposal{State: data, Commands: []behavior.Command{{Kind: behavior.FireIncident, Name: "x", MapSet: true}}}, err
	}
	return behavior.Proposal{State: data}, err
}

func TestStateTxRollsBackRefusedCallsLikeTheBytePath(t *testing.T) {
	refuse := func(call int) bool { return call%2 == 0 } // the capability gate refuses every other call
	calls := 0
	byteGame, byteHost := holderGame(t, byteRefuser{id: "test.counter", refuse: refuse, calls: &calls})
	tx := &txCounter{id: "test.counter", refuse: refuse}
	txGame, txHost := holderGame(t, tx)
	byteGame.Step(20)
	txGame.Step(20)
	if tx.commits != 10 || tx.rolled != 10 {
		t.Fatalf("commits=%d rollbacks=%d, want 10 and 10 (exactly one per call)", tx.commits, tx.rolled)
	}
	want, err := byteHost.ExportStates()
	if err != nil {
		t.Fatal(err)
	}
	got, err := txHost.ExportStates()
	if err != nil || !reflect.DeepEqual(want, got) {
		t.Fatalf("holder with rollback differs from the byte path:\nbyte %+v\ntx   %+v (%v)", want, got, err)
	}
	if byteGame.StateHash() != txGame.StateHash() {
		t.Fatal("state hash differs after refused calls")
	}
}

// errAfterTx mutates state and then fails: the host must roll the mutation back.
type errAfterTx struct{ *txCounter }

func (p *errAfterTx) Propose(w behavior.ReadView, s []byte) (behavior.Proposal, error) {
	if _, err := p.txCounter.Propose(w, s); err != nil {
		return behavior.Proposal{}, err
	}
	return behavior.Proposal{}, fmt.Errorf("provider failed after mutating")
}

func TestStateTxRollsBackAProviderError(t *testing.T) {
	tx := &txCounter{id: "test.counter", refuse: func(int) bool { return false }}
	g, _ := holderGame(t, &errAfterTx{txCounter: tx})
	g.Step(6)
	if tx.calls != 6 || tx.rolled != 6 || tx.commits != 0 || tx.live.N != 0 {
		t.Fatalf("calls=%d rolled=%d commits=%d N=%d, want every failed call rolled back to N=0", tx.calls, tx.rolled, tx.commits, tx.live.N)
	}
}
