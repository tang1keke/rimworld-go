// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/pkg/behavior"
)

// Uses the actual selected TinyGo Guest, not a test-specific source or
// projected policy. The optional fixture must be built from the matching
// Guest source. The Registry's existing atomic native submit is the only
// test refusal; actual RGOM read, resident binding/guard intent, ordered
// Host send and canonical export all run in the original Wasm VM.
func TestActualSelectedGuestLateNativeGateRollback(t *testing.T) {
	asset, err := os.ReadFile("testdata/w15-atomic-callback.wasm")
	if os.IsNotExist(err) {
		t.Skip("matched selected candidate not installed")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, atomic := range []bool{false, true} {
		t.Run(fmt.Sprintf("atomic=%t", atomic), func(t *testing.T) {
			h, err := Open(context.Background(), Spec{
				Namespace: "s1", ProviderID: "s1.colony_ai", StateVersion: 1,
				AtomicProviderCallbacks: atomic, ModCommands: true,
				MemoryPages: 256, FuelPerCall: 1 << 32, EveryTicks: 1,
				ExternalFeeds: []scripting.ExternalFeedDeclaration{{Name: "s1.planner", MaxBytes: 1 << 20}},
				Capabilities:  []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.ControlPawnFate, behavior.EditPawnBio},
			}, asset)
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			for _, e := range []error{h.BindExternalColony("owner", "session"), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
				if e != nil {
					t.Fatal(e)
				}
			}
			g, _ := twoFounders(t)

			runner, err := attachModules(g)
			if err != nil {
				t.Fatal(err)
			}
			reg := behavior.NewRegistry()
			if err = reg.Register(h); err != nil {
				t.Fatal(err)
			}
			tick := uint64(g.Tick())
			payload := fmt.Appendf(nil, `{"residents":[{"pawn":%d,"characterId":"fixture-founder"}]}`, uint64(g.Colonists()[0].ID))
			call := func(kind uint16, data []byte, submit func(string, []behavior.Command) error) error {
				return reg.HandleModCommand("s1", "s1.colony_ai", tick, kind, data, runner.ReadView, submit)
			}
			snapshot := func() []byte {
				t.Helper()
				b, e := h.Save("s1", "scripts/s1.colony_ai.wasm")
				if e != nil {
					t.Fatal("canonical selected save:", e)
				}
				return b
			}
			if err = call(1, []byte(`{"enabled":true}`), func(string, []behavior.Command) error { t.Fatal("input-only emitted command"); return nil }); err != nil {
				t.Fatal(err)
			}
			first := h.DrainExternalRequests()
			if len(first) != 1 {
				t.Fatalf("actual initial ordered input: %d", len(first))
			}
			before := snapshot()
			cp, err := h.ExternalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			deny := errors.New("native submit refused actual resident guard")
			var rejected []behavior.Command
			err = call(2, payload, func(_ string, cmds []behavior.Command) error {
				rejected = append(rejected, cmds...)
				return deny
			})
			if !errors.Is(err, deny) || len(rejected) != 1 || rejected[0].Kind != behavior.SetFatalGuard {
				t.Fatalf("fixture did not exercise real native guard: %+v err=%v", rejected, err)
			}
			after := snapshot()
			afterCP, err := h.ExternalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			leaked := h.DrainExternalRequests()
			if !atomic {
				// The very same actual Guest and Native gate without the
				// new Host seam is the reproducible pre-fix witness.
				if bytes.Equal(before, after) || len(leaked) != 1 || afterCP.NextRequestID != cp.NextRequestID+1 {
					t.Fatal("baseline failed to reproduce post-success divergence")
				}
				t.Logf("BASELINE actual refused guard left Guest %d -> %d bytes and published request %d", len(before), len(after), leaked[0].RequestID)
				return
			}
			if !bytes.Equal(before, after) || !reflect.DeepEqual(cp, afterCP) || len(leaked) != 0 || h.Stats()[0].Off {
				t.Fatalf("actual Guest/Host rollback divergence save %d -> %d staged=%d", len(before), len(after), h.ExternalMemoryUsage().StagedRequests)
			}
			var accepted []behavior.Command
			err = call(2, payload, func(_ string, cmds []behavior.Command) error { accepted = append(accepted, cmds...); return nil })
			out := h.DrainExternalRequests()
			if err != nil || !reflect.DeepEqual(rejected, accepted) || len(out) != 1 || out[0].RequestID != first[0].RequestID+1 || bytes.Equal(before, snapshot()) {
				t.Fatalf("exact actual same-K caller retry: err=%v accepted=%v requests=%d", err, accepted, len(out))
			}
			t.Logf("ACTUAL_MATCHED_CALLBACK rollback exact save=%d bytes K=%d retry_request=%d native_guard_request=%d", len(before), tick, out[0].RequestID, accepted[0].Request)
		})
	}
}
