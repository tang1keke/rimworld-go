package wasm

import (
	"testing"

	"rimworld-go/api/internal/scripting"
)

// A reply can race ahead of the off-thread worker's Drain. Host-owned
// outbound and waiting share the same immutable byte allocation, so after
// a successful K consume no stale outbound reference may keep that 1MiB
// allocation alive while PayloadBytes falsely says zero.
func TestW15GenericReplyArrivingBeforeWorkerDrainReleasesAllHostBytes(t *testing.T) {
	code := w15LargeGuest(t, w15Payload(204035))
	h := w15OpenLarge(t, w15LargeSpec("third.party.feed", 0), code, false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	waiting := h.PendingExternal()
	if len(waiting) != 1 || h.ExternalMemoryUsage().ReservedBytes != 204035+(1<<20) {
		t.Fatalf("real original selected request not buffered: %+v", h.ExternalMemoryUsage())
	}
	// Deliberately do NOT DrainExternalRequests().
	req := waiting[0]
	e := scripting.ExternalInbound{Tick: s.Tick(), ModuleID: req.ModuleID, FeedName: req.FeedName,
		OwnerID: req.OwnerID, SessionID: req.SessionID, RequestID: req.RequestID, Sequence: req.Sequence,
		InboundBytes: w15Payload(204035)}
	if err := h.StageExternalInbound(e, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	got := h.ExternalMemoryUsage()
	if got.PayloadBytes != 0 || got.ReservedBytes != 0 || len(h.PendingExternal()) != 0 ||
		len(h.DrainExternalRequests()) != 0 {
		t.Fatalf("reply-before-drain retained/resent already accepted original source: %+v", got)
	}
	t.Log("W15_EARLY_REPLY resolvedBeforeDrain=true noStaleOutboundReferences=true reserved=0")
}
