// SPDX-License-Identifier: GPL-3.0-only
package wasm

import (
	"errors"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/pkg/behavior"
)

func TestExternalBoundaryHintTracksCommitDrainInboundAndFailure(t *testing.T) {
	h := &Host{spec: Spec{AtomicProviderCallbacks: true, Cadences: []behavior.Cadence{{Name: "observe"}}}, opts: Options{ObservationPageRows: 4096}, external: newExternalState()}
	if h.ExternalDrainNeeded() {
		t.Fatal("new empty Host")
	}
	h.commitObservationWake(observationWakeHint{at: 100, maps: []uint32{3}})
	if h.CadenceReady("observe", 99) || !h.CadenceReady("observe", 100) || !h.CadenceReady("other", 99) {
		t.Fatal("deadline cut moved")
	}
	f := &h.external
	f.mu.Lock()
	f.outbound = append(f.outbound, scripting.ExternalRequest{RequestID: 1, OutboundBytes: []byte("accepted")})
	f.notify()
	f.mu.Unlock()
	if !h.ExternalDrainNeeded() {
		t.Fatal("committed outbox invisible")
	}
	if out := h.DrainExternalRequests(); len(out) != 1 || out[0].RequestID != 1 || h.ExternalDrainNeeded() {
		t.Fatal("drain did not retire availability", out)
	}
	// A real staged inbound owns this same K even before the prior due.
	f.mu.Lock()
	f.inbound = append(f.inbound, scripting.ExternalInbound{Tick: 99, RequestID: 1})
	f.notify()
	f.mu.Unlock()
	if !h.CadenceReady("observe", 99) {
		t.Fatal("same-K inbound slept behind old deadline")
	}
	f.mu.Lock()
	f.inbound = nil
	f.notify()
	f.mu.Unlock()
	h.commitObservationWake(observationWakeHint{at: 120, maps: []uint32{3}})
	if h.CadenceReady("observe", 119) {
		t.Fatal("post-commit quiet not retained")
	}
	f.mu.Lock()
	f.failure = errors.New("synthetic original Host failure")
	f.notify()
	f.mu.Unlock()
	if !h.CadenceReady("observe", 119) || !h.ExternalDrainNeeded() {
		t.Fatal("failure hidden by quiet token")
	}
}
