// W15 generic ExternalFeed 1MiB contract and Host aggregate accounting.
// Real x86 tests run one and the same metered Silva guest/typed Native gate,
// with third.party.feed and s1.planner deliberately using identical ports.
package wasm

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"rimworld-go/api/internal/scripting"
)

// The guest performs a 64KiB receive probe, then -N exact-size retry on
// the SAME authoritative tick, without dropping the pending input. It
// sends the requested original byte string without modifying it in Core.

func TestW15GenericOneMiBLiveSilvaSendReceiveNoSpecialName(t *testing.T) {
	cases := []struct {
		name    string
		bytes   int
		decl    uint32
		allowed bool
	}{
		{"third.party.feed", 204035, 0, true},
		{"s1.planner", 204035, 0, true},
		{"third.party.feed", 271333, 0, true}, // W7 reported 100-pawn upper source size equivalent
		{"s1.planner", 380425, 0, true},       // W0 actual two-pawn selected smoke payload length
		{"third.party.feed", 1 << 20, 0, true},
		{"s1.planner", 1 << 20, 0, true},
		{"third.party.feed", (1 << 20) + 1, 0, false},
		{"s1.planner", (1 << 20) + 1, 0, false},
		{"third.party.feed", (64 << 10) + 1, 64 << 10, false},
		{"s1.planner", (64 << 10) + 1, 64 << 10, false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s/%d/%d", tc.name, tc.bytes, tc.decl), func(t *testing.T) {
			original := w15Payload(tc.bytes)
			guest := w15LargeGuest(t, original)
			h := w15OpenLarge(t, w15LargeSpec(tc.name, tc.decl), guest, false)
			s := externalReplayNew(t, h)
			if err := s.Step(1); err != nil {
				t.Fatal(err)
			}
			sent := h.DrainExternalRequests()
			if !tc.allowed {
				if len(sent) != 0 || h.LastExternalRejection() == nil || h.Stats()[0].Off {
					t.Fatalf("oversize/more-restrictive cap bypassed: sent=%d err=%v off=%v", len(sent), h.LastExternalRejection(), h.Stats()[0].Off)
				}
				if usage := h.ExternalMemoryUsage(); usage.PayloadBytes != 0 || usage.ReservedBytes != 0 {
					t.Fatalf("rejected bytes were retained by Host: %+v", usage)
				}
				return
			}
			if len(sent) != 1 || !bytes.Equal(sent[0].OutboundBytes, original) {
				t.Fatalf("selected generic Guest did not transmit exact bytes: sent=%d reject=%v", len(sent), h.LastExternalRejection())
			}
			if usage := h.ExternalMemoryUsage(); usage.PayloadBytes != uint64(tc.bytes) ||
				usage.ReservedBytes != uint64(tc.bytes)+1<<20 {
				t.Fatalf("host actual+future budget wrong: %+v", usage)
			}
			if err := s.Step(1); err != nil {
				t.Fatal(err)
			}
			// Reply is a completely different byte string, never truncated.
			response := bytes.Clone(original)
			for i := range response {
				response[i] ^= 0x55
			}
			k := s.Tick()

			if err := h.StageExternalInbound(w15InputFrom(sent[0], k, response), false); err != nil {
				t.Fatal(err)
			}
			if cp, err := h.ExternalCheckpoint(); err != nil || len(cp.Incoming) != 1 || !bytes.Equal(cp.Incoming[0].InboundBytes, response) {
				t.Fatal("runtime lost exact opaque 1MiB reply", err)
			}
			if err := s.Step(1); err != nil {
				t.Fatal(err)
			}
			// One 64KiB probe returned -N, then the Guest retried the exact
			// N-byte capacity inside the SAME call/tick.
			data, ok := h.mods[0].mem.Read(16384, uint32(len(response)))
			if !ok || !bytes.Equal(data, response) {
				t.Fatalf("64KiB probe -> exact -N retry truncated %d-byte incoming payload", tc.bytes)
			}
			if usage := h.ExternalMemoryUsage(); usage.PayloadBytes != 0 || usage.ReservedBytes != 0 ||
				usage.PeakReservedBytes > maxExternalHostBytes {
				t.Fatalf("successful incoming was not fully consumed/released: %+v", usage)
			}
			for range 3 {
				if err := s.Step(1); err != nil {
					t.Fatal(err)
				}
			}
			if !hasExternalMessage(s) || len(h.PendingExternal()) != 0 {
				t.Fatalf("1MiB Native typed gate did not apply: failures=%v", s.Failures())
			}
			t.Logf("W15_LARGE actualLiveBytes=%d feed=%s arrivedK=%d nativeApplied=true peakReserved=%d remaining=0", tc.bytes, tc.name, k, h.ExternalMemoryUsage().PeakReservedBytes)
		})
	}
}

// A genuinely metered Wasm callback issues 12 distinct 1MiB sends, using
// one original 1MiB buffer and changing only the first word between calls.
// With a max reply reservation, exactly 8 can be admitted at 2MiB each.

func TestW15GenericHost16MiBActualFloodCheckpointRevocationAndReopen(t *testing.T) {
	name := "third.party.feed" // must not rely on any S1 literal
	payload := w15Payload(1 << 20)
	code := w15FloodGuest(t, 12, payload, false)
	spec := w15LargeSpec(name, 0)
	h := w15OpenLarge(t, spec, code, false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	outgoing := h.DrainExternalRequests()
	if len(outgoing) != 8 || h.LastExternalRejection() == nil {
		t.Fatalf("16MiB budget failed on 12 simultaneous 1MiB sends: admitted=%d reject=%v", len(outgoing), h.LastExternalRejection())
	}
	usage := h.ExternalMemoryUsage()
	if usage.PayloadBytes != 8<<20 || usage.PendingReplyBytes != 8<<20 ||
		usage.ReservedBytes != 16<<20 || usage.PeakReservedBytes != 16<<20 {
		t.Fatalf("Host retained more/fewer actual+inbound reserved bytes: %+v", usage)
	}
	cp, err := h.ExternalCheckpoint()
	if err != nil || len(cp.Pending) != 8 {
		t.Fatalf("boundary checkpoint lost pending: %+v %v", cp, err)
	}
	// A late reply consumes the previously reserved 1MiB allowance,
	// and increases actual held bytes without increasing reserved total.
	reply := w15Payload(1 << 20)
	if err := h.StageExternalInbound(w15InputFrom(outgoing[0], s.Tick(), reply), false); err != nil {
		t.Fatal(err)
	}
	usage = h.ExternalMemoryUsage()
	if usage.PayloadBytes != 9<<20 || usage.PendingReplyBytes != 7<<20 ||
		usage.ReservedBytes != 16<<20 {
		t.Fatalf("first actual full-size inbound was lost or over-allocated: %+v", usage)
	}
	cp, err = h.ExternalCheckpoint()
	if err != nil || len(cp.Incoming) != 1 || !bytes.Equal(cp.Incoming[0].InboundBytes, reply) {
		t.Fatalf("Host checkpoint lost original reply %v %+v", err, cp)
	}
	// Fresh host still needs a NEW grant; no implicit reauthorization.
	unapproved, err := Open(context.Background(), spec, code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unapproved.Close() })
	if err := unapproved.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err := unapproved.RestoreExternalCheckpoint(cp); err == nil {
		t.Fatal("fresh Host restored 16MiB without explicit grant/registration")
	}
	if usage := unapproved.ExternalMemoryUsage(); usage.ReservedBytes != 0 {
		t.Fatalf("failed restore partially mutated pending ledger: %+v", usage)
	}
	if err := unapproved.RegisterExternalFeed(name); err != nil {
		t.Fatal(err)
	}
	if err := unapproved.ApproveExternalFeed(name); err != nil {
		t.Fatal(err)
	}
	if err := unapproved.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if usage := unapproved.ExternalMemoryUsage(); usage.ReservedBytes != 16<<20 || usage.PayloadBytes != 9<<20 {
		t.Fatalf("fresh authorized Host lost shared request/reply bound: %+v", usage)
	}
	if len(unapproved.DrainExternalRequests()) != 7 {
		t.Fatal("ready inbound should not start duplicate work on checkpoint restore")
	}
	if err := unapproved.RevokeExternalFeed(name); err != nil {
		t.Fatal(err)
	}
	if usage := unapproved.ExternalMemoryUsage(); usage.ReservedBytes != 0 || usage.PayloadBytes != 0 {
		t.Fatalf("revoke retained a single pending or inbound byte: %+v", usage)
	}
	// All eight different request IDs may be returned on the SAME K
	// in strict sequence without overflowing the already-reserved budget.
	for i := 1; i < len(outgoing); i++ {
		if err := h.StageExternalInbound(w15InputFrom(outgoing[i], s.Tick(), reply), false); err != nil {
			t.Fatalf("repeated same-K accepted inbound %d refused: %v", i+1, err)
		}
	}
	if use := h.ExternalMemoryUsage(); use.BufferedInbound != 8 || use.PayloadBytes != 16<<20 ||
		use.PendingReplyBytes != 0 || use.ReservedBytes != 16<<20 {
		t.Fatalf("eight distinct K arrivals lost or exceeded Host max: %+v", use)
	}
	if c, err := h.ExternalCheckpoint(); err != nil || len(c.Incoming) != 8 {
		t.Fatalf("same-K 8 arrived replies were not checkpointed intact %d %v", len(c.Incoming), err)
	}
	if err := h.StageExternalInbound(w15InputFrom(outgoing[7], s.Tick(), reply), false); err == nil {
		t.Fatal("duplicate last K input accepted")
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if usage := h.ExternalMemoryUsage(); usage.ReservedBytes != 0 || usage.PayloadBytes != 0 {
		t.Fatalf("closed Host leaked original pending data: %+v", usage)
	}
	t.Logf("W15_BUDGET maxHost=%d originalRequests=12 accepted=8 denied=4 peakActual=%d peakReserved=%d afterRevoke=0 afterClose=0", maxExternalHostBytes, 9<<20, 16<<20)
}

func TestW15GenericHostTransactionalRollbackAndCheckpointOversizeDeny(t *testing.T) {
	name := "third.party.feed"
	payload := w15Payload(1 << 20)
	trap := w15FloodGuest(t, 4, payload, true)
	h := w15OpenLarge(t, w15LargeSpec(name, 0), trap, false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if !h.Stats()[0].Off || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("trap after speculative large send published a worker request")
	}
	if use := h.ExternalMemoryUsage(); use.ReservedBytes != 0 || use.PayloadBytes != 0 ||
		use.PeakReservedBytes == 0 || use.PeakReservedBytes > maxExternalHostBytes {
		t.Fatalf("speculative 1MiB staging was not rolled back on trap: %+v", use)
	}
	// Every restored request is bounded AND the aggregate is bounded.
	good := w15OpenLarge(t, w15LargeSpec(name, 0), w15FloodGuest(t, 1, payload, false), false)
	gs := externalReplayNew(t, good)
	if err := gs.Step(1); err != nil {
		t.Fatal(err)
	}
	cp, err := good.ExternalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	huge := cp
	huge.Pending = append([]scripting.ExternalPendingCheckpoint(nil), cp.Pending...)
	for i := 2; i <= 9; i++ {
		next := cp.Pending[0]
		next.Request.RequestID = uint64(i)
		next.Request.Sequence = uint64(i)
		huge.Pending = append(huge.Pending, next)
	}
	huge.NextRequestID = 9
	if err := good.RestoreExternalCheckpoint(huge); err == nil {
		t.Fatal("active Host accepted untrusted checkpoint overwrite")
	}
	fresh := w15OpenLarge(t, w15LargeSpec(name, 0), w15FloodGuest(t, 1, payload, false), false)
	if err := fresh.RestoreExternalCheckpoint(huge); err == nil {
		t.Fatal("checkpoint with 9 x 2MiB admitted beyond 16MiB")
	}
	if use := fresh.ExternalMemoryUsage(); use.ReservedBytes != 0 || use.PendingRequests != 0 {
		t.Fatalf("failed 18MiB restore mutated fresh host: %+v", use)
	}
	if err := fresh.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if use := fresh.ExternalMemoryUsage(); use.ReservedBytes != 2<<20 {
		t.Fatalf("valid 1MiB checkpoint after failed restore not accepted: %+v", use)
	}
}
