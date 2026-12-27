// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
)

// The real selected v3 Guest has a finite saved ordered-input prefix.
// Fill it with real controls and then generate a burst from Native's
// actual PawnSpawned producer. No fabricated RGOE or Host ledger entry.
func TestActualSelectedGuestNativeEventPressureFence(t *testing.T) {
	asset, err := os.ReadFile("testdata/w15-atomic-callback.wasm")
	if os.IsNotExist(err) {
		t.Skip("matched selected candidate not installed")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, wake := range []bool{false, true} {
		t.Run(fmt.Sprintf("wake=%t", wake), func(t *testing.T) {
			spec := Spec{
				Namespace: "s1", ProviderID: "s1.colony_ai", StateVersion: 1,
				AtomicProviderCallbacks: true, ModCommands: true,
				MemoryPages: 256, FuelPerCall: 1 << 32,
				Capabilities:  []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.SubscribeEvents},
				ExternalFeeds: []scripting.ExternalFeedDeclaration{{Name: "s1.planner", MaxBytes: 1 << 20}},
				Cadences:      []behavior.Cadence{{Name: "observation_dispatch", Scope: behavior.ScopeMap, Interval: 18}},
				Events:        []behavior.EventKind{behavior.PawnSpawned},
			}
			if wake {
				spec.Cadences = append(spec.Cadences, behavior.Cadence{Name: "hourly", Scope: behavior.ScopeMap, Interval: 2500, WakeOn: spec.Events})
			}
			h, err := Open(context.Background(), spec, asset)
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			for _, e := range []error{h.BindExternalColony("owner", "session"), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
				if e != nil {
					t.Fatal(e)
				}
			}
			g := game.New(game.Config{Seed: 7, Width: 80, Height: 80})
			if _, err = g.SpawnNamedPawn(5, 5, "baseline"); err != nil {
				t.Fatal(err)
			}
			r, err := attachModules(g, h.Module())
			if err != nil {
				t.Fatal(err)
			}

			control := func(i, padding int) {
				t.Helper()
				payload := fmt.Sprintf(`{"enabled":true,"n":%d,"padding":"%s"}`, i, strings.Repeat("x", padding))
				if err := r.ApplyModCommand("s1", "s1.colony_ai", 1, []byte(payload)); err != nil {
					t.Fatal("control fixture", i, err)
				}
			}
			for i := range 15 {
				control(i, 0)
			}
			control(15, 28000)
			control(16, 28000)
			before, err := h.ExternalCheckpoint()
			if err != nil || len(before.Pending) != 15 {
				t.Fatalf("pressure fixture pending=%d err=%v", len(before.Pending), err)
			}
			state, err := h.Save("s1", "scripts/s1.colony_ai.wasm")
			if err != nil || len(state) < 56<<10 {
				t.Fatalf("pressure fixture bytes=%d err=%v", len(state), err)
			}
			firstK := uint64(g.Tick())
			spawned := 0
			for y := 8; y < 60 && spawned < 100; y++ {
				for x := 8; x < 60 && spawned < 100; x++ {
					if _, e := g.SpawnNamedPawn(x, y, fmt.Sprintf("native-%d", spawned)); e == nil {
						spawned++
					}
				}
			}
			if spawned != 100 {
				t.Fatal("native spawn fixture", spawned)
			}
			g.Step(1)
			failures := r.Failures()
			if len(failures) == 0 || !strings.Contains(failures[0].Cause, "57") {
				t.Fatalf("real native event pressure not reached: %v", failures)
			}
			fault := h.ExternalFeedError()
			if fault == nil {
				t.Fatalf("native event refused at K%d but Host remains checkpointable, failures=%d", firstK, len(failures))
			}
			if !strings.Contains(fault.Error(), "original event") {
				t.Fatal("missing event refusal cause", fault)
			}
			if _, err = h.ExternalCheckpoint(); err == nil {
				t.Fatal("incomplete event prefix checkpointed")
			}
			if _, err = h.Save("s1", "scripts/s1.colony_ai.wasm"); err == nil {
				t.Fatal("incomplete Guest prefix saved")
			}
			if _, err = h.SaveOff("s1", "scripts/s1.colony_ai.wasm"); err == nil {
				t.Fatal("incomplete event prefix saved as disabled file")
			}
			if err = h.Load("s1", "scripts/s1.colony_ai.wasm", state); err == nil {
				t.Fatal("recovery must use a new Host and prior joined atom")
			}
			// All pre-existing transport requests remain intact and none can
			// be published as a successful batch after loss of an original event.
			if !reflect.DeepEqual(h.PendingExternal(), func() []scripting.ExternalRequest {
				out := make([]scripting.ExternalRequest, len(before.Pending))
				for i, p := range before.Pending {
					out[i] = p.Request
				}
				return out
			}()) {
				t.Fatal("prior request ledger changed")
			}
			if len(h.DrainExternalRequests()) != 0 {
				t.Fatal("published after event refusal")
			}

			n := h.Stats()[0].Calls
			req := before.Pending[0].Request
			if err = h.StageExternalInbound(scripting.ExternalInbound{Tick: uint64(g.Tick()), ModuleID: req.ModuleID, FeedName: req.FeedName, OwnerID: req.OwnerID, SessionID: req.SessionID, RequestID: req.RequestID, Sequence: req.Sequence, InboundBytes: []byte{1}}, false); err == nil {
				t.Fatal("accepted inbound on lost event prefix")
			}
			if _, err = h.OnExternalArrival(r.ReadView()); err == nil {
				t.Fatal("later ACK-only call escaped fence")
			}
			g.Step(1)
			if h.Stats()[0].Calls != n {
				t.Fatal("later callbacks executed after irreversible event refusal")
			}
			if err = r.ApplyModCommand("s1", "s1.colony_ai", 1, []byte(`{"enabled":false}`)); err == nil {
				t.Fatal("later control escaped fence")
			}
			if h.Stats()[0].Calls != n {
				t.Fatal("later control executed")
			}
			t.Logf("NATIVE_EVENT_PRESSURE_FENCED wake=%t K=%d real_spawned=%d failed_callbacks=%d prior_pending=%d cause=%v", wake, firstK, spawned, len(failures), len(before.Pending), fault)
		})
	}
}

// A status-zero event can also be rejected by the Native proposal gate.
// The Guest undo is still required, but this is not a caller-owned RGOM.
func TestAtomicSelectedEventGateRefusalFences(t *testing.T) {
	h, r, v, _ := openAtomicCallback(t, true, false, false)

	h.spec.Events = []behavior.EventKind{behavior.PawnSpawned}
	h.spec.Capabilities = append(h.spec.Capabilities, behavior.SubscribeEvents)
	// Register the event subscription in the Registry that owns this call.
	r = behavior.NewRegistry()
	if err := r.Register(h); err != nil {
		t.Fatal(err)
	}
	r.Deliver(behavior.Event{Kind: behavior.PawnSpawned, Tick: v.Tick(), Map: 0, Subject: 1}, func() behavior.ReadView { return v }, func(string, []behavior.Command) error { return fmt.Errorf("actual typed gate refused") })
	if len(r.Failures()) != 1 {
		t.Fatalf("expected gate refusal: %v", r.Failures())
	}
	if atomicLiveCount(h) != 0 {
		t.Fatal("successful Wasm body was not undone")
	}
	if err := h.ExternalFeedError(); err == nil || !strings.Contains(err.Error(), "original event") {
		t.Fatalf("event gate refusal left Host live: %v", err)
	}
	if len(h.PendingExternal()) != 0 || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("event proposal escaped native gate")
	}
}
