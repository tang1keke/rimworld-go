// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"reflect"

	"strings"
	"testing"
	"time"

	"rimworld-go/api/headless"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/application/game/modstate"
	"rimworld-go/pkg/behavior"

	"rimworld-go/pkg/diag"
	"rimworld-go/pkg/modapi"
)

// A THIRD-PARTY generic, single selected Guest with no S1 code or native
// planner. The real (metered) Silva module calls the two new imports,
// receives opaque data, then passes a real command packet through the
// existing typed Registry capability/next-tick gate.

func feedActiveGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	active := b.Import("rimworld", "external_feed_active", nil, []byte{i})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := c0Const(128)
	run = append(run, wasmtest.OpCall, byte(active), wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_reset_transport"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()

}

type readForwardTestView struct {
	c0SelectedReadView
	calls   int
	request modapi.ObservationQueryRequest
}

func (v *readForwardTestView) ChangesSince(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	v.calls++
	v.request = modapi.ObservationQueryRequest{MapID: mapID, Epoch: epoch, Cursor: cursor, Reads: reads, Budget: budget}
	return modapi.ChangeBatch{MapID: mapID, Epoch: epoch, From: cursor, To: cursor + 3, More: true, Rows: []modapi.ChangeRow{{Facet: reads[0].Facet, ID: 12, Families: 1, Tombstone: true}}, Unknown: []modapi.FamilyMask{2, 0}}
}

func (v *readForwardTestView) ChangesSinceTyped(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	return v.ChangesSince(mapID, epoch, cursor, reads, budget)
}

func readForwardGuest(t *testing.T, q modapi.ObservationQueryRequest, unsealed ...bool) []byte {
	t.Helper()
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	fn := b.Import("rimworld", "read_forward", []byte{i, i}, []byte{i})
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	result := b.Global(i, true, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("forward_result", wasmtest.KindGlobal, result)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	buf := make([]byte, 1024)
	n, err := modapi.EncodeObservationQueryRequest(buf, q)
	if err != nil {
		t.Fatal(err)
	}
	b.Data(128, buf[:n])
	run := append(c0Const(128), c0Const(int64(n))...)
	run = append(run, wasmtest.OpCall, byte(fn), wasmtest.OpGlobalSet, byte(result))
	if len(unsealed) == 0 || !unsealed[0] {
		b.Data(4096, []byte("E"))
		run = append(run, wasmtest.OpGlobalGet, byte(result))
		run = append(run, c0Const(int64(modapi.ObservationQueryReplyHeader))...)
		run = append(run, wasmtest.OpI32Eq, wasmtest.OpIf, wasmtest.Empty)
		run = append(run, c0Const(4096)...)
		run = append(run, c0Const(1)...)
		run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpDrop, wasmtest.OpEnd)
	}
	run = append(run, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_rollback", "rgo_reset_transport"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestReadForwardPermissionTransactionAndDetachedReceipt(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
	for _, tc := range []struct {
		name                                      string
		declare, grant, replay, rollback, foreign bool
	}{
		{name: "no-declaration", grant: true},
		{name: "no-grant", declare: true},
		{name: "replay", declare: true, grant: true, replay: true},
		{name: "foreign-map", declare: true, grant: true, foreign: true},
		{name: "atomic-rollback", declare: true, grant: true, rollback: true},
		{name: "committed", declare: true, grant: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := q
			if tc.foreign {
				request.MapID = 7
			}
			spec := externalDemoSpec()
			spec.AtomicProviderCallbacks = tc.rollback
			spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 4096, ReadForward: tc.declare}}
			h, err := Open(context.Background(), spec, readForwardGuest(t, request))
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
				t.Fatal(err)
			}
			if tc.replay {
				if err := h.EnableExternalReplay("ownerA", "sessionA"); err != nil {
					t.Fatal(err)
				}
				if err := h.ApproveExternalReplayFeed("feed.test"); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := h.RegisterExternalFeed("feed.test"); err != nil {
					t.Fatal(err)
				}
				if err := h.ApproveExternalFeed("feed.test"); err != nil {
					t.Fatal(err)
				}
			}
			if tc.grant {
				err = h.ApproveExternalReadForward("feed.test")
				if (err == nil) != (tc.declare && !tc.replay) {
					t.Fatal("unexpected B grant", err)
				}
			}
			view := &readForwardTestView{}
			if tc.rollback {
				if err := h.BeginCallback(); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := h.OnDue(behavior.DueContext{MapID: 0, View: view}); err != nil {
				t.Fatal(err)
			}
			result := int32(h.mods[0].inst.ExportedGlobal("forward_result").Get())
			allowed := tc.declare && tc.grant && !tc.replay && !tc.foreign
			if !allowed {
				if result != -1 || view.calls != 0 || len(h.DrainExternalRequests()) != 0 {
					t.Fatal("ungranted or cross-map request performed Native read")
				}
				return
			}
			if result != modapi.ObservationQueryReplyHeader || view.calls != 1 || view.request.MapID != request.MapID || view.request.Cursor != request.Cursor || view.request.Budget != request.Budget {
				t.Fatal("B did not execute exactly one common read")
			}
			raw, ok := h.mods[0].mem.Read(128, modapi.ObservationQueryReplyHeader)
			if !ok {
				t.Fatal("missing progress receipt")
			}
			progress, err := modapi.DecodeObservationQueryProgress(raw)
			if err != nil || progress.To != 93 || !progress.More || progress.Epoch != 18 {
				t.Fatal("invalid B progress", err)
			}
			if tc.rollback {
				if len(h.DrainExternalRequests()) != 0 {
					t.Fatal("speculative forward published before native gate")
				}
				if err := h.FinishCallback(false, nil); err != nil {
					t.Fatal(err)
				}
				if len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
					t.Fatal("rejected forward retained data")
				}
				return
			}
			if got := h.ExternalMemoryUsage(); got.PendingReplyBytes != 4096 || got.PendingRequests != 1 || got.PayloadBytes == 0 {
				t.Fatal("callback did not reserve exactly one response", got)
			}
			cpBefore, err := h.ExternalCheckpoint()
			if err != nil || len(cpBefore.Pending) != 1 || cpBefore.Pending[0].Request.ReadForward != nil || cpBefore.NextRequestID != 1 || cpBefore.AckSequence != 0 {
				t.Fatal("one-way read persisted pending payload", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := h.WaitExternalReply(ctx); err == nil {
				t.Fatal("callback did not wait for its actual reply", err)
			}
			out := h.DrainExternalRequests()
			if len(out) != 1 || !bytes.Equal(out[0].OutboundBytes, []byte("E")) || out[0].ReadForward == nil {
				t.Fatal("B did not deliver one detached typed message")
			}
			v := out[0].ReadForward
			if len(v.Reads) != 2 || string(v.Reads[0].Selector) != "TQ01" || len(v.Batch.Unknown) != 2 || v.Batch.Unknown[0] != 2 || !v.Batch.Rows[0].Tombstone {
				t.Fatal("typed scope/batch altered")
			}
			stats := h.Stats()[0].External
			if stats.ReadForwardCalls != 1 || stats.ReadForwardBytes != out[0].ReadForward.PayloadBytes() || stats.SendCalls != 1 || stats.ChargedFuel == 0 {
				t.Fatal("B accounting or duplicate byte send")
			}

			if err := h.CompleteExternalRequest(w15InputFrom(out[0], view.Tick(), nil)); err != nil {
				t.Fatal(err)
			}
			cp, err := h.ExternalCheckpoint()
			if err != nil || len(cp.Pending) != 0 || cp.NextRequestID != out[0].RequestID || cp.AckSequence != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 || len(h.PendingExternal()) != 0 {
				t.Fatal("one-way forward retained an ACK slot or checkpoint payload", err)
			}
			if err := h.StageExternalInbound(w15InputFrom(out[0], view.Tick(), []byte("unexpected")), false); err == nil {
				t.Fatal("retired callback accepted a duplicate reply")
			}
			v.Reads[0].Selector[0] = 'X'
			v.Batch.Unknown[0] = 0
			if err := h.RevokeExternalFeed("feed.test"); err != nil {
				t.Fatal(err)
			}
			if h.ExternalMemoryUsage().ReservedBytes != 0 {
				t.Fatal("typed payload not released on revoke")
			}
		})
	}
}

func TestReadForwardBillsSampledBytesEvenWhenCapacityRefuses(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
	var wire [1024]byte
	n, err := modapi.EncodeObservationQueryRequest(wire[:], q)
	if err != nil {
		t.Fatal(err)
	}
	// The real readForwardTestView supplies two ordered read selectors,
	// one tombstone, two Unknown masks and four selector bytes.
	decoded, err := modapi.DecodeObservationQueryRequest(wire[:n])
	if err != nil {
		t.Fatal(err)
	}
	sampled := uint64(120 + 2*40 + 64 + 2*8 + cap(decoded.Reads[0].Selector))
	for _, tc := range []struct {
		name    string
		limit   uint32
		grant   bool
		read    bool
		publish bool
	}{
		{"pre-read permission denied", 4096, false, false, false},
		{"post-read capacity denied", 256, true, true, false},
		{"accepted typed read", 4096, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := externalDemoSpec()
			spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: tc.limit, ReadForward: true}}
			h, err := Open(context.Background(), spec, readForwardGuest(t, q))
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if err = h.BindExternalColony("ownerA", "sessionA"); err != nil {
				t.Fatal(err)
			}
			if err = h.RegisterExternalFeed("feed.test"); err != nil {
				t.Fatal(err)
			}
			if err = h.ApproveExternalFeed("feed.test"); err != nil {
				t.Fatal(err)
			}
			if tc.grant {
				if err = h.ApproveExternalReadForward("feed.test"); err != nil {
					t.Fatal(err)
				}
			}
			view := &readForwardTestView{}
			if _, err = h.OnDue(behavior.DueContext{Tick: view.Tick(), MapID: 0, View: view}); err != nil {
				t.Fatal(err)
			}
			result := int32(h.mods[0].inst.ExportedGlobal("forward_result").Get())
			wantFuel := scripting.ExternalImportFuel(uint32(n))
			if tc.read {
				if view.calls != 1 {
					t.Fatal("actual native read not exercised")
				}
				wantFuel += scripting.ExternalImportWordFuel(uint32(sampled))
			} else if view.calls != 0 {
				t.Fatal("unauthorized read performed native work")
			}
			if tc.publish {
				wantFuel += scripting.ExternalImportFuel(1)
			}
			stats := h.mods[0].externalImports
			if stats.ReadForwardCalls != 1 || stats.ReadForwardAttemptBytes != uint64(n) || stats.ChargedFuel != wantFuel {
				t.Fatalf("native work fuel was not charged once: %+v want %d", stats, wantFuel)
			}
			if tc.publish {
				if result != modapi.ObservationQueryReplyHeader || stats.ReadForwardDenied != 0 || stats.ReadForwardBytes != sampled {
					t.Fatal("accepted native read accounting", stats)
				}
				out := h.DrainExternalRequests()
				if len(out) != 1 || out[0].ReadForward.PayloadBytes() != sampled {
					t.Fatal("published sample differs from charged bytes")
				}
			} else {
				if result != -1 || stats.ReadForwardDenied != 1 || stats.ReadForwardBytes != 0 || len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
					t.Fatal("refused read retained or published data", stats)
				}
				cp, err := h.ExternalCheckpoint()
				if err != nil || cp.NextRequestID != 0 || cp.AckSequence != 0 {
					t.Fatal("refused read allocated durable transport identity", cp, err)
				}
			}
		})
	}
}

func readForwardFIFOGuest(t *testing.T, q modapi.ObservationQueryRequest, envelope []byte) []byte {
	t.Helper()
	var b wasmtest.Builder
	i := wasmtest.I32
	forward := b.Import("rimworld", "read_forward", []byte{i, i}, []byte{i})
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	recv := b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	ctx := b.Import("rimworld", "context_batch", []byte{i, i}, []byte{i})
	sent := b.Global(i, true, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Memory(1, 2)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := c0Const(12)
	run = append(run, c0Const(8192)...)
	run = append(run, c0Const(512)...)
	run = append(run, wasmtest.OpCall, byte(ctx), wasmtest.OpI32Store, 2, 0)
	run = append(run, wasmtest.OpGlobalGet, byte(sent), wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty)
	for j := range 2 {
		buf := make([]byte, 1024)
		request := q
		request.Cursor += uint64(3 * j)
		n, err := modapi.EncodeObservationQueryRequest(buf, request)
		if err != nil {
			t.Fatal(err)
		}
		ptr := uint32(128 + 1024*j)
		b.Data(ptr, buf[:n])
		run = append(run, c0Const(int64(16+4*j))...)
		run = append(run, c0Const(int64(ptr))...)
		run = append(run, c0Const(int64(n))...)
		run = append(run, wasmtest.OpCall, byte(forward), wasmtest.OpI32Store, 2, 0)
	}
	b.Data(3000, envelope)
	run = append(run, c0Const(24)...)
	run = append(run, c0Const(3000)...)
	run = append(run, c0Const(int64(len(envelope)))...)
	run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpI32Store, 2, 0)
	run = append(run, wasmtest.OpI32Const, 1, wasmtest.OpGlobalSet, byte(sent), wasmtest.OpElse)
	for j := range 3 {
		run = append(run, c0Const(int64(32+4*j))...)
		run = append(run, c0Const(int64(4096+128*j))...)
		run = append(run, c0Const(128)...)
		run = append(run, wasmtest.OpCall, byte(recv), wasmtest.OpI32Store, 2, 0)
	}
	run = append(run, wasmtest.OpEnd, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_reset_transport", "rgo_rollback"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestReadForwardCallbackFIFOAndOpaqueFinalEnvelope(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
	envelope := []byte("opaque-event-only-envelope")
	for _, commit := range []bool{false, true} {
		spec := externalDemoSpec()
		spec.AtomicProviderCallbacks = true
		spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 4096, ReadForward: true}}
		h, err := Open(context.Background(), spec, readForwardFIFOGuest(t, q, envelope))
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		for _, err := range []error{h.BindExternalColony("ownerA", "sessionA"), h.RegisterExternalFeed("feed.test"), h.ApproveExternalFeed("feed.test"), h.ApproveExternalReadForward("feed.test")} {
			if err != nil {
				t.Fatal(err)
			}
		}
		view := &readForwardTestView{}
		if err := h.BeginCallback(); err != nil {
			t.Fatal(err)
		}
		if _, err := h.OnDue(behavior.DueContext{Tick: view.Tick(), MapID: 0, View: view}); err != nil {
			t.Fatal(err)
		}
		raw, ok := h.mods[0].mem.Read(16, 12)
		if !ok || binary.LittleEndian.Uint32(raw[0:4]) != modapi.ObservationQueryReplyHeader || binary.LittleEndian.Uint32(raw[4:8]) != modapi.ObservationQueryReplyHeader || binary.LittleEndian.Uint32(raw[8:12]) != 1 || view.calls != 2 {
			t.Fatal("actual metered callback failed to stage two typed reads and ordinary envelope")
		}
		if len(h.DrainExternalRequests()) != 0 {
			t.Fatal("speculative FIFO escaped native gate")
		}
		if err := h.FinishCallback(commit, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		before := h.ExternalMemoryUsage()
		if !commit {
			if len(h.DrainExternalRequests()) != 0 || before.ReservedBytes != 0 {
				t.Fatal("aborted combined callback leaked staged messages")
			}
			continue
		}
		if before.PendingReplyBytes != 4096 || before.PendingRequests != 1 {
			t.Fatal("typed read reserved a synthetic reply", before)
		}
		cp, err := h.ExternalCheckpoint()
		if err != nil || len(cp.Pending) != 1 || cp.Pending[0].Request.Sequence != 1 || cp.Pending[0].Request.ReadForward != nil || cp.NextRequestID != 1 || cp.AckSequence != 0 {
			t.Fatal("typed transient request entered checkpoint or actual ACK advanced", err)
		}
		if pending := h.PendingExternal(); len(pending) != 1 || pending[0].Sequence != 1 {
			t.Fatal("typed forward exposed as a reply wait", pending)
		}
		out := h.DrainExternalRequests()
		if len(out) != 1 || out[0].Sequence != 1 || out[0].ReadForward == nil || out[0].ReadForward.Next == nil || out[0].ReadForward.Next.Next != nil ||
			!bytes.Equal(out[0].OutboundBytes, envelope) || out[0].ReadForward.Batch.From != 90 || out[0].ReadForward.Next.Batch.From != 93 {
			t.Fatal("typed pages and envelope did not share exactly one FIFO identity")
		}
		charged := out[0].ReadForward.PayloadBytes() + uint64(len(envelope))
		if before.PayloadBytes != charged {
			t.Fatal("typed logical byte charge differed", before)
		}
		if got := h.ExternalMemoryUsage(); got.PayloadBytes != uint64(len(envelope)) || got.PendingReplyBytes != 4096 || got.PendingRequests != 1 {
			t.Fatal("typed ownership was not transferred on drain", got)
		}
		fake := w15InputFrom(out[0], view.Tick(), []byte("synthetic-completion"))
		fake.RequestID, fake.Sequence = 2, 2
		if err := h.StageExternalInbound(fake, false); err == nil {
			t.Fatal("nonexistent per-page request accepted a reply")
		}
		decision := []byte("real-decision")
		if err := h.StageExternalInbound(w15InputFrom(out[0], view.Tick(), decision), false); err != nil {
			t.Fatal("actual aggregate reply refused", err)
		}
		if err := h.BeginCallback(); err != nil {
			t.Fatal(err)
		}
		if _, err := h.OnDue(behavior.DueContext{Tick: view.Tick(), MapID: 0, View: view}); err != nil {
			t.Fatal(err)
		}
		lengths, ok := h.mods[0].mem.Read(32, 12)
		if !ok || binary.LittleEndian.Uint32(lengths[:4]) != uint32(len(decision)) || binary.LittleEndian.Uint32(lengths[4:8]) != 0 || binary.LittleEndian.Uint32(lengths[8:12]) != 0 {
			t.Fatal("unexpected synthesized Guest input", lengths)
		}
		got, ok := h.mods[0].mem.Read(4096, uint32(len(decision)))
		if !ok || !bytes.Equal(got, decision) {
			t.Fatal("original ordinary response transformed")
		}
		if err := h.FinishCallback(true, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		if view.calls != 2 || len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
			t.Fatal("ordinary reply triggered duplicate native reads or retained memory")
		}
		cp, err = h.ExternalCheckpoint()
		if err != nil || cp.NextRequestID != 1 || cp.AckSequence != 1 {
			t.Fatal("actual ordinary acknowledgement lost", err)
		}
	}
}

func TestReadForwardDiscardCountOnClose(t *testing.T) {
	if !diag.Enabled {
		t.Skip("D1 diagnostic build only")
	}
	for _, drain := range []bool{false, true} {
		q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
		spec := externalDemoSpec()
		spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 4096, ReadForward: true}}
		h, err := Open(context.Background(), spec, readForwardGuest(t, q))
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		for _, err := range []error{h.BindExternalColony("ownerA", "sessionA"), h.RegisterExternalFeed("feed.test"), h.ApproveExternalFeed("feed.test"), h.ApproveExternalReadForward("feed.test")} {
			if err != nil {
				t.Fatal(err)
			}
		}
		before := diag.SnapshotCounters()["discarded_reads"]
		view := &readForwardTestView{}
		if _, err := h.OnDue(behavior.DueContext{MapID: 0, View: view}); err != nil || view.calls != 1 {
			t.Fatal("missing B read", err)
		}
		if drain && len(h.DrainExternalRequests()) != 1 {
			t.Fatal("missing B handoff")
		}
		if err := h.Close(); err != nil {
			t.Fatal(err)
		}
		want := uint64(1)
		if drain {
			want = 0
		}
		if got := diag.SnapshotCounters()["discarded_reads"] - before; got != want {
			t.Fatalf("drain=%v discard count=%d want %d", drain, got, want)
		}
	}
}

func TestReadForwardUndrainedCallbackFIFOIsBounded(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
	var wire [1024]byte
	n, err := modapi.EncodeObservationQueryRequest(wire[:], q)
	if err != nil {
		t.Fatal(err)
	}
	for _, revoke := range []bool{false, true} {
		spec := externalDemoSpec()
		spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 4096, ReadForward: true}}
		h, err := Open(context.Background(), spec, readForwardGuest(t, q))
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		for _, err := range []error{h.BindExternalColony("ownerA", "sessionA"), h.RegisterExternalFeed("feed.test"), h.ApproveExternalFeed("feed.test"), h.ApproveExternalReadForward("feed.test")} {
			if err != nil {
				t.Fatal(err)
			}
		}
		view := &readForwardTestView{}
		for j := 0; j <= maxExternalOutstanding; j++ {
			if !h.mods[0].mem.Write(128, wire[:n]) {
				t.Fatal("query write")
			}
			if _, err := h.OnDue(behavior.DueContext{MapID: 0, View: view}); err != nil {
				t.Fatal(err)
			}
			want := int32(modapi.ObservationQueryReplyHeader)
			if j == maxExternalOutstanding {
				want = -1
			}
			if got := int32(h.mods[0].inst.ExportedGlobal("forward_result").Get()); got != want {
				t.Fatalf("call %d status=%d want=%d", j, got, want)
			}
		}
		before := h.ExternalMemoryUsage()
		if view.calls != maxExternalOutstanding || before.PendingRequests != maxExternalOutstanding || before.PendingReplyBytes != 4096*maxExternalOutstanding || h.LastExternalRejection() == nil {
			t.Fatal("callback FIFO not bounded", before)
		}
		cp, err := h.ExternalCheckpoint()
		if err != nil || len(cp.Pending) != maxExternalOutstanding || cp.NextRequestID != uint64(maxExternalOutstanding) || cp.AckSequence != 0 {
			t.Fatal("wrong callback checkpoint", err)
		}
		if revoke {
			if err := h.RevokeExternalFeed("feed.test"); err != nil {
				t.Fatal(err)
			}
			if len(h.DrainExternalRequests()) != 0 {
				t.Fatal("revoked pages escaped")
			}
		} else {
			out := h.DrainExternalRequests()
			if len(out) != maxExternalOutstanding {
				t.Fatal("lost accepted callbacks", len(out))
			}
			var charge uint64
			for j, r := range out {
				if r.Sequence != uint64(j+1) || r.RequestID != r.Sequence || r.ReadForward == nil || !bytes.Equal(r.OutboundBytes, []byte("E")) {
					t.Fatal("wrong callback identity", j)
				}
				charge += requestPayloadBytes(r)
				if err := h.CompleteExternalRequest(w15InputFrom(r, view.Tick(), nil)); err != nil {
					t.Fatal(err)
				}
			}
			if before.PayloadBytes != charge {
				t.Fatal("wrong aggregate charge", before, charge)
			}
		}
		if got := h.ExternalMemoryUsage(); got.ReservedBytes != 0 || got.PendingRequests != 0 {
			t.Fatal("callback charge leaked", got)
		}
	}
}

func TestReadForwardContextDefersWhileAggregateCannotBeAdmitted(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
	spec := externalDemoSpec()
	spec.AtomicProviderCallbacks = true
	spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 4096, ReadForward: true}}
	spec.Limits.MaxExternalPendingBytes = 8192
	spec.Limits.ObservationWorkPerTick = 128
	spec.Limits.ObservationReplyBytesPerTick = 8 << 20
	spec.Limits.ObservationImportsPerTick = 14
	h, err := Open(context.Background(), spec, readForwardFIFOGuest(t, q, []byte("actual-envelope")))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, err := range []error{h.BindExternalColony("ownerA", "sessionA"), h.RegisterExternalFeed("feed.test"), h.ApproveExternalFeed("feed.test"), h.ApproveExternalReadForward("feed.test")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	view := &readForwardTestView{}
	run := func() [3]uint32 {
		t.Helper()
		if err := h.BeginCallback(); err != nil {
			t.Fatal(err)
		}
		if _, err := h.OnDue(behavior.DueContext{Tick: view.Tick(), MapID: 0, View: view}); err != nil {
			t.Fatal(err)
		}
		if err := h.FinishCallback(true, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		n, ok := h.mods[0].mem.Read(12, 4)
		if !ok {
			t.Fatal("missing context length")
		}
		raw, ok := h.mods[0].mem.Read(8192, binary.LittleEndian.Uint32(n))
		if !ok || len(raw) < 60 || string(raw[:4]) != "RGOD" {
			t.Fatal("missing actual observation grant")
		}
		return [3]uint32{get32(raw[len(raw)-12:]), get32(raw[len(raw)-8:]), get32(raw[len(raw)-4:])}
	}
	if grant := run(); grant[0] == 0 || grant[2] == 0 || view.calls != 2 {
		t.Fatal("initial forward transaction did not acquire pages", grant, view.calls)
	}
	out := h.DrainExternalRequests()
	if len(out) != 1 {
		t.Fatal("missing admitted aggregate")
	}
	if grant := run(); grant != [3]uint32{} || view.calls != 2 {
		t.Fatal("full reply reservation advertised new physical work", grant, view.calls)
	}
	if err := h.StageExternalInbound(w15InputFrom(out[0], view.Tick(), []byte("actual-reply")), false); err != nil {
		t.Fatal(err)
	}
	run()
	if h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("reply consumption did not release admission pressure")
	}
	if grant := run(); grant[0] == 0 || grant[2] == 0 || view.calls != 2 {
		t.Fatal("released capacity failed to reopen physical grants", grant, view.calls)
	}
}

func TestReadForwardWithoutFinalEnvelopeRollsBack(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 0, Epoch: 18, Cursor: 90, Budget: 2, Reads: []modapi.FacetFamilies{{Facet: 68, Families: 3, Selector: []byte("TQ01")}, {Facet: 100, Families: 1}}}
	spec := externalDemoSpec()
	spec.AtomicProviderCallbacks = true
	spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 4096, ReadForward: true}}
	h, err := Open(context.Background(), spec, readForwardGuest(t, q, true))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, err := range []error{h.BindExternalColony("ownerA", "sessionA"), h.RegisterExternalFeed("feed.test"), h.ApproveExternalFeed("feed.test"), h.ApproveExternalReadForward("feed.test")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	view := &readForwardTestView{}
	if err := h.BeginCallback(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OnDue(behavior.DueContext{MapID: 0, View: view}); err != nil {
		t.Fatal(err)
	}
	if err := h.FinishCallback(true, func() error { return nil }); err == nil {
		t.Fatal("unsealed callback committed")
	}
	if view.calls != 1 || len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("unsealed pages escaped or leaked")
	}
	cp, err := h.ExternalCheckpoint()
	if err != nil || cp.NextRequestID != 0 || cp.AckSequence != 0 || len(cp.Pending) != 0 {
		t.Fatal("unsealed callback allocated identity", cp, err)
	}
}

func TestReplayConsumesRecordedInputWithoutOutboundRequest(t *testing.T) {
	h := openExternalDummy(t, externalDummyGuest(t), true)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if len(h.PendingExternal()) != 0 || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("replay regenerated an outbound request")
	}
	// IDs 1 and 2 belonged to unanswered live observations: replay
	// preserves recorded arrival order without inventing those requests.
	e := scripting.ExternalInbound{Tick: s.Tick(), ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA", RequestID: 3, Sequence: 3, InboundBytes: []byte("recorded")}
	bad := e
	bad.RequestID, bad.Sequence = 0, 0
	if err := h.StageExternalInbound(bad, true); err == nil {
		t.Fatal("zero replay sequence accepted")
	}
	bad = e
	bad.OwnerID = "foreign"
	if err := h.StageExternalInbound(bad, true); err == nil {
		t.Fatal("foreign replay input accepted")
	}
	if err := s.DeliverRecordedModInput(e.ModuleID, e.Tick, func() error { return h.StageExternalInbound(e, true) }); err != nil {
		t.Fatal(err)
	}
	bad = e
	bad.RequestID, bad.Sequence = 2, 2
	if err := h.StageExternalInbound(bad, true); err == nil {
		t.Fatal("out-of-order replay input accepted")
	}
	if err := h.StageExternalInbound(e, true); err == nil {
		t.Fatal("duplicate replay input accepted")
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if !hasExternalMessage(s) || h.ExternalMemoryUsage().ReservedBytes != 0 || len(h.PendingExternal()) != 0 {
		t.Fatal("recorded input failed to reach native gate or retained transport memory")
	}
}

func TestFinishExternalReplayRequiresFreshLiveGrant(t *testing.T) {
	h := openExternalDummy(t, feedActiveGuest(), true)
	if err := h.RestoreExternalCheckpoint(scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", NextRequestID: 9, AckSequence: 3}); err != nil {
		t.Fatal(err)
	}
	if err := h.FinishExternalReplay(); err != nil {
		t.Fatal(err)
	}
	cp, err := h.ExternalCheckpoint()
	if err != nil || cp.NextRequestID != 9 || cp.AckSequence != 3 {
		t.Fatal("reset rewound durable transport sequence", err)
	}
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	got, ok := h.mods[0].mem.Read(128, 4)
	if !ok || got[0] != 0 {
		t.Fatal("reset reauthorized replay grant")
	}
	if err := h.RegisterExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := h.ApproveExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	got, ok = h.mods[0].mem.Read(128, 4)
	if !ok || got[0] != 1 {
		t.Fatal("fresh live grant not visible")
	}

}

// This metered Guest exercises the Host boundary, not a planner protocol.
// The existing reset export arms one opaque request; only a fresh live grant
// permits it. The recorded input is copied unchanged through external_recv.
func recoveryBoundaryGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	active := b.Import("rimworld", "external_feed_active", nil, []byte{i})
	recv := b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	b.Data(512, []byte("resume"))
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := c0Const(0)
	run = append(run, c0Const(256)...)
	run = append(run, c0Const(64)...)
	run = append(run, wasmtest.OpCall, byte(recv), wasmtest.OpI32Store, 2, 0)
	run = append(run, wasmtest.OpCall, byte(active), wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(4)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(8)...)
	run = append(run, c0Const(512)...)
	run = append(run, c0Const(6)...)
	run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpI32Store, 2, 0)
	run = append(run, c0Const(4)...)
	run = append(run, c0Const(0)...)
	run = append(run, wasmtest.OpI32Store, 2, 0, wasmtest.OpEnd, wasmtest.OpEnd, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_rollback"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	reset := append(c0Const(4), c0Const(1)...)
	reset = append(reset, wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_reset_transport", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, reset...))
	return b.Bytes()
}

func TestRecoveryBoundaryPreservesRealInboundAndRequiresFreshGrant(t *testing.T) {
	spec := externalDemoSpec()
	spec.AtomicProviderCallbacks = true
	h, err := Open(context.Background(), spec, recoveryBoundaryGuest())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err = h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err = h.EnableExternalReplay("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err = h.RegisterExternalFeed("feed.test"); err == nil {
		t.Fatal("live registration admitted during replay")
	}
	if err = h.FinishExternalReplay(); err == nil {
		t.Fatal("ungranted replay reset admitted")
	}
	if err = h.ApproveExternalReplayFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err = h.ApproveExternalFeed("feed.test"); err == nil {
		t.Fatal("live grant admitted during replay")
	}
	cp := scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", NextRequestID: 12, AckSequence: 3}
	if err = h.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	original := []byte("original recorded input")
	e := scripting.ExternalInbound{ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA", Tick: 7, RequestID: 7, Sequence: 7, InboundBytes: original}
	if err = h.StageExternalInbound(e, true); err != nil {
		t.Fatal(err)
	}
	if err = h.FinishExternalReplay(); err == nil {
		t.Fatal("reset discarded unconsumed recorded input")
	}
	// Call the actual metered Guest and settle through the ordinary Native
	// callback transaction. Only the initial receipt bytes are journaled.
	step := func(tick uint64, want []byte) {
		t.Helper()
		if err := h.BeginCallback(); err != nil {
			t.Fatal(err)
		}
		if _, err := h.OnDue(behavior.DueContext{Tick: tick, MapID: 0, View: w9View{tick: tick, count: 1}}); err != nil {
			t.Fatal(err)
		}
		raw, ok := h.mods[0].mem.Read(0, 4)
		if !ok || binary.LittleEndian.Uint32(raw) != uint32(len(want)) {
			t.Fatalf("recv tick %d wrong size: %v", tick, raw)
		}
		if len(want) > 0 {
			raw, ok = h.mods[0].mem.Read(256, uint32(len(want)))
			if !ok || !bytes.Equal(raw, want) {
				t.Fatalf("recv tick %d changed bytes", tick)
			}
		}
		if err := h.FinishCallback(true, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	step(7, original)
	if len(h.DrainExternalRequests()) != 0 {
		t.Fatal("replay regenerated outbound")
	}
	if err = h.BeginCallback(); err != nil {
		t.Fatal(err)
	}
	if err = h.FinishExternalReplay(); err == nil {
		t.Fatal("reset during unsettled Native callback")
	}
	if err = h.FinishCallback(false, nil); err != nil {
		t.Fatal(err)
	}
	if err = h.FinishExternalReplay(); err != nil {
		t.Fatal(err)
	}
	after, err := h.ExternalCheckpoint()
	if err != nil || after.NextRequestID != 12 || after.AckSequence != 7 || len(after.Pending) != 0 || len(after.Incoming) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("reset changed durable input or allocated high-water", after, err)
	}
	reset, ok := h.mods[0].mem.Read(4, 4)
	if !ok || binary.LittleEndian.Uint32(reset) != 1 {
		t.Fatal("real Guest reset export not invoked")
	}
	step(8, nil)
	if len(h.DrainExternalRequests()) != 0 {
		t.Fatal("old replay grant leaked into live")
	}
	if err = h.RegisterExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	step(9, nil)
	if len(h.DrainExternalRequests()) != 0 {
		t.Fatal("registration alone authorized recovery")
	}
	if err = h.ApproveExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	step(10, nil)
	out := h.DrainExternalRequests()
	if len(out) != 1 || out[0].Sequence != 13 || out[0].RequestID != 13 || string(out[0].OutboundBytes) != "resume" {
		t.Fatal("fresh grant did not resume above durable high-water", out)
	}
	reply := []byte("new real decision")
	if err = h.StageExternalInbound(w15InputFrom(out[0], 11, reply), false); err != nil {
		t.Fatal(err)
	}
	step(11, reply)
	if len(h.DrainExternalRequests()) != 0 {
		t.Fatal("reset repeated after first ordinary request")
	}
	after, err = h.ExternalCheckpoint()
	if err != nil || after.NextRequestID != 13 || after.AckSequence != 13 || len(after.Pending) != 0 || len(after.Incoming) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("recovered live transport retained phantom reply", after, err)
	}
}

func TestFreshLiveGrantCannotBeReusedAsReplayGrant(t *testing.T) {
	h := openExternalDummy(t, feedActiveGuest(), false)
	if err := h.EnableExternalReplay("ownerA", "sessionA"); err == nil {
		t.Fatal("registered live Host changed to replay without fresh reconstruction")
	}
	if h.external.replay {
		t.Fatal("failed replay transition mutated live mode")
	}
	if err := h.RevokeExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := h.EnableExternalReplay("ownerA", "sessionA"); err == nil {
		t.Fatal("revoked Host reused for recovery")
	}
	if err := h.RegisterExternalFeed("feed.test"); err == nil {
		t.Fatal("revoked Host accepted new grant")
	}
}

func TestExternalCheckpointRequiresFreshIdleRecoveryBoundary(t *testing.T) {
	spec := externalDemoSpec()
	spec.AtomicProviderCallbacks = true
	for _, replay := range []bool{false, true} {
		h, err := Open(context.Background(), spec, recoveryBoundaryGuest())
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		if err = h.BindExternalColony("ownerA", "sessionA"); err != nil {
			t.Fatal(err)
		}
		if replay {
			if err = h.EnableExternalReplay("ownerA", "sessionA"); err != nil {
				t.Fatal(err)
			}
			if err = h.ApproveExternalReplayFeed("feed.test"); err != nil {
				t.Fatal(err)
			}
		}
		cp := scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", LastTick: 7}
		if err = h.BeginCallback(); err != nil {
			t.Fatal(err)
		}
		if _, err = h.ExternalCheckpoint(); err == nil {
			t.Fatal("checkpoint escaped unsettled callback")
		}
		if err = h.RestoreExternalCheckpoint(cp); err == nil {
			t.Fatal("restore during unsettled callback accepted")
		}
		if err = h.FinishCallback(false, nil); err != nil {
			t.Fatal(err)
		}
		if err = h.RestoreExternalCheckpoint(cp); err != nil {
			t.Fatal("fresh idle restore refused", err)
		}
		if err = h.RestoreExternalCheckpoint(scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", LastTick: 2}); err == nil {
			t.Fatal("zero-request restored Host rewound its tick")
		}
		if err = h.BeginCallback(); err != nil {
			t.Fatal(err)
		}
		if _, err = h.OnDue(behavior.DueContext{Tick: 8, MapID: 0, View: w9View{tick: 8, count: 1}}); err != nil {
			t.Fatal(err)
		}
		if err = h.FinishCallback(true, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		got, err := h.ExternalCheckpoint()
		if err != nil || got.LastTick != 8 || got.NextRequestID != 0 || got.AckSequence != 0 || len(got.Pending) != 0 || len(got.Incoming) != 0 {
			t.Fatal("ordinary inactive callback did not preserve actual time/high-water", got, err)
		}
		if err = h.RestoreExternalCheckpoint(cp); err == nil {
			t.Fatal("used zero-request Host accepted stale restore")
		}
		if !replay {
			if err = h.EnableExternalReplay("ownerA", "sessionA"); err == nil {
				t.Fatal("used inactive live Host entered recovery without fresh instance")
			}
		} else if err = h.FinishExternalReplay(); err != nil {
			t.Fatal("drained replay reset failed", err)
		}
		if got, err = h.ExternalCheckpoint(); err != nil || got.LastTick != 8 || got.NextRequestID != 0 || got.AckSequence != 0 {
			t.Fatal("invalid recovery attempt changed actual checkpoint", got, err)
		}
	}
}

func TestExternalCheckpointDirectLiveAndReplayWatermarks(t *testing.T) {
	// A joined checkpoint omits all unanswered observation bodies but
	// preserves both the allocated and actually accepted high-water.
	cp := scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", NextRequestID: 9, AckSequence: 3}
	for _, replay := range []bool{false, true} {
		h := openExternalDummy(t, externalDummyGuest(t), replay)
		if err := h.RestoreExternalCheckpoint(cp); err != nil {
			t.Fatal(err)
		}
		got, err := h.ExternalCheckpoint()
		want := uint64(3)

		if err != nil || got.NextRequestID != 9 || got.AckSequence != want {
			t.Fatalf("replay=%v checkpoint=%+v err=%v", replay, got, err)
		}
		if replay {
			e := scripting.ExternalInbound{ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA", RequestID: 7, Sequence: 7, InboundBytes: []byte("recorded")}
			if err := h.StageExternalInbound(e, true); err != nil {
				t.Fatal("recorded tail lost below allocated watermark", err)
			}
			continue
		}
		s := externalReplayNew(t, h)
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		out := h.DrainExternalRequests()
		if len(out) != 1 || out[0].Sequence != 10 {
			t.Fatal("live reopen reused sequence", out)
		}
		if err := h.StageExternalInbound(w15InputFrom(out[0], s.Tick(), []byte("Y-reply")), false); err != nil {
			t.Fatal("first new live response refused", err)
		}
	}

}

func TestReplayRestoreRejectsMissingUnconsumedInboundTail(t *testing.T) {
	code := externalDummyGuest(t)
	original := openExternalDummy(t, code, true)
	for _, seq := range []uint64{3, 7} {
		e := scripting.ExternalInbound{Tick: 5, ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA", RequestID: seq, Sequence: seq, InboundBytes: []byte{byte(seq)}}
		if err := original.StageExternalInbound(e, true); err != nil {
			t.Fatal(err)
		}
	}
	cp, err := original.ExternalCheckpoint()
	if err != nil || cp.AckSequence != 7 || len(cp.Incoming) != 2 {
		t.Fatal("actual replay queue checkpoint missing", cp, err)
	}
	fresh := openExternalDummy(t, code, true)
	incomplete := cp
	incomplete.Incoming = incomplete.Incoming[:1]
	if err := fresh.RestoreExternalCheckpoint(incomplete); err == nil {
		t.Fatal("restore accepted a dropped unconsumed inbound tail")
	}
	before, err := fresh.ExternalCheckpoint()
	if err != nil || before.NextRequestID != 0 || before.AckSequence != 0 || len(before.Incoming) != 0 || fresh.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("failed restore changed fresh Host", before, err)
	}
	if err := fresh.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal("valid original replay queue refused", err)
	}
	round, err := fresh.ExternalCheckpoint()
	if err != nil || round.NextRequestID != 7 || round.AckSequence != 7 || len(round.Incoming) != 2 || !bytes.Equal(round.Incoming[0].InboundBytes, cp.Incoming[0].InboundBytes) || !bytes.Equal(round.Incoming[1].InboundBytes, cp.Incoming[1].InboundBytes) {
		t.Fatal("original ordered replay bytes or high-water lost", round, err)
	}
}

func TestExternalCheckpointRestoresRealLiveFIFOAndIgnoresHistoricalObservationDisposition(t *testing.T) {
	mk := func(id uint64, ready bool) scripting.ExternalPendingCheckpoint {
		return scripting.ExternalPendingCheckpoint{Request: scripting.ExternalRequest{
			Tick: 7, ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA",
			RequestID: id, Sequence: id, OutboundBytes: []byte("original"),
		}, Ready: ready}
	}
	base := scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", LastTick: 7, NextRequestID: 4, AckSequence: 1}
	for _, tc := range []struct {
		name    string
		pending []scripting.ExternalPendingCheckpoint
		ok      bool
	}{
		{"actual FIFO", []scripting.ExternalPendingCheckpoint{mk(2, false), mk(3, false)}, true},
		{"gap between ordinary replies", []scripting.ExternalPendingCheckpoint{mk(2, false), mk(4, false)}, true},
		{"out-of-order live checkpoint", []scripting.ExternalPendingCheckpoint{mk(3, false), mk(2, false)}, false},
		{"already acknowledged unready", []scripting.ExternalPendingCheckpoint{mk(1, false), mk(2, false), mk(3, false)}, false},
		{"unacknowledged ready", []scripting.ExternalPendingCheckpoint{mk(2, true), mk(3, false)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := openExternalDummy(t, feedActiveGuest(), false)
			cp := base
			cp.Pending = tc.pending
			err := h.RestoreExternalCheckpoint(cp)
			if (err == nil) != tc.ok {
				t.Fatalf("restore %s: %v", tc.name, err)
			}
			if !tc.ok {
				if h.ExternalMemoryUsage().ReservedBytes != 0 {
					t.Fatal("invalid restore partially charged payload")
				}
				return
			}
			out := h.DrainExternalRequests()
			if len(out) != len(tc.pending) {
				t.Fatal("actual FIFO length changed", out)
			}
			for j, req := range out {
				if req.Sequence != tc.pending[j].Request.Sequence {
					t.Fatal("actual FIFO changed", out)
				}
			}
			if len(out) > 1 {
				if err := h.StageExternalInbound(w15InputFrom(out[len(out)-1], 7, []byte("too-early")), false); err == nil {
					t.Fatal("ordinary reply overtook earlier ordinary request")
				}
			}
			for _, r := range out {
				if err := h.StageExternalInbound(w15InputFrom(r, 7, []byte("reply")), false); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	// Restore ignores the historical outgoing observation bodies in replay.
	// Gaps among the recorded actual inputs are still legal.
	replay := openExternalDummy(t, feedActiveGuest(), true)
	cp := base
	cp.Pending = make([]scripting.ExternalPendingCheckpoint, maxExternalOutstanding+1)
	if err := replay.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal("replay inspected retired outbound history", err)
	}
	if len(replay.DrainExternalRequests()) != 0 || replay.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("replay retained outbound history")
	}
	if err := replay.StageExternalInbound(scripting.ExternalInbound{Tick: 7, ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA", RequestID: 3, Sequence: 3, InboundBytes: []byte("recorded")}, true); err != nil {
		t.Fatal("recorded sequence gap lost", err)
	}
}

func TestExternalCompletionWithoutDecisionRetiresOnlyOriginalRequest(t *testing.T) {
	h := openExternalDummy(t, feedActiveGuest(), false)
	cp := scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", LastTick: 7, NextRequestID: 3}
	for i := uint64(1); i <= 3; i++ {
		cp.Pending = append(cp.Pending, scripting.ExternalPendingCheckpoint{Request: scripting.ExternalRequest{Tick: 7, ModuleID: cp.ModuleID, FeedName: "feed.test", OwnerID: cp.OwnerID, SessionID: cp.SessionID, RequestID: i, Sequence: i, OutboundBytes: []byte("original")}})
	}
	if err := h.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	out := h.DrainExternalRequests()
	if len(out) != 3 {
		t.Fatal("missing original FIFO", out)
	}
	e := w15InputFrom(out[0], 7, nil)
	if err := h.StageExternalInbound(e, false); err == nil {
		t.Fatal("empty durable input accepted")
	}
	for _, bad := range []scripting.ExternalInbound{w15InputFrom(out[1], 7, nil), w15InputFrom(out[0], 6, nil), w15InputFrom(out[0], 7, []byte("not absent"))} {
		if err := h.CompleteExternalRequest(bad); err == nil {
			t.Fatal("invalid completion accepted", bad)
		}
	}
	foreign := e
	foreign.SessionID = "other"
	if err := h.CompleteExternalRequest(foreign); err == nil {
		t.Fatal("foreign completion accepted")
	}
	before := h.ExternalMemoryUsage()
	if err := h.CompleteExternalRequest(e); err != nil {
		t.Fatal(err)
	}
	if err := h.CompleteExternalRequest(e); err == nil {
		t.Fatal("duplicate completion accepted")
	}
	next, err := h.ExternalCheckpoint()
	if err != nil || next.AckSequence != 0 || next.NextRequestID != 3 || len(next.Incoming) != 0 || len(next.Pending) != 2 {
		t.Fatalf("completion manufactured inbound or lost FIFO: %+v %v", next, err)
	}
	if h.ExternalMemoryUsage().ReservedBytes >= before.ReservedBytes {
		t.Fatal("completion did not release request allowance")
	}
	if err := h.StageExternalInbound(w15InputFrom(out[1], 7, []byte("actual")), false); err != nil {
		t.Fatal(err)
	}
	if err := h.CompleteExternalRequest(w15InputFrom(out[2], 7, nil)); err != nil {
		t.Fatal(err)
	}
	next, err = h.ExternalCheckpoint()
	if err != nil || next.AckSequence != 2 || next.NextRequestID != 3 || len(next.Incoming) != 1 || len(next.Pending) != 1 {
		t.Fatalf("actual inbound watermark or bytes changed: %+v %v", next, err)
	}
	if err := h.WaitExternalReply(context.Background()); err != nil {
		t.Fatal(err)
	}
	replay := openExternalDummy(t, feedActiveGuest(), true)
	if err := replay.RestoreExternalCheckpoint(next); err != nil {
		t.Fatal(err)
	}
	if err := replay.CompleteExternalRequest(e); err == nil {
		t.Fatal("replay accepted transient completion")
	}
	if err := h.RevokeExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := h.CompleteExternalRequest(e); err == nil {
		t.Fatal("revoked completion accepted")
	}
}

func TestExternalRequestAllocatorNeverWraps(t *testing.T) {
	cp := scripting.ExternalCheckpoint{ModuleID: "guestmod", OwnerID: "ownerA", SessionID: "sessionA", NextRequestID: ^uint64(0)}
	for _, replay := range []bool{false, true} {
		h := openExternalDummy(t, feedActiveGuest(), replay)
		if err := h.RestoreExternalCheckpoint(cp); err == nil {
			t.Fatal("unrepresentable high-water accepted")
		}
	}
	h := openExternalDummy(t, externalDummyGuest(t), false)
	cp.NextRequestID = uint64(1<<31 - 1)
	if err := h.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if len(h.DrainExternalRequests()) != 0 || h.LastExternalRejection() == nil {
		t.Fatal("exhausted positive i32 request ID reused")
	}
	after, err := h.ExternalCheckpoint()
	if err != nil || after.NextRequestID != cp.NextRequestID || after.AckSequence != cp.AckSequence {
		t.Fatal("exhaustion changed sequence", err)
	}
}

func resetWithScriptReadGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	// Legacy script import must not be usable from a selected transport reset.
	read := b.Import("rimworld", "pawns", []byte{i, i}, []byte{i})
	b.Memory(1, 2)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	for _, name := range []string{"rgo_export", "rgo_import"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	b.Export("rgo_reset_transport", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpI32Const, 0, wasmtest.OpCall, byte(read), wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	return b.Bytes()
}

func TestReplayResetCannotUseLegacyScriptImport(t *testing.T) {
	h := openExternalDummy(t, resetWithScriptReadGuest(), true)
	if err := h.FinishExternalReplay(); err == nil || !strings.Contains(err.Error(), "pawns: import forbidden during callback rollback") {
		t.Fatal("reset import was not refused", err)
	}
	if h.ExternalFeedError() == nil || !h.external.replay || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("failed reset enabled live transport")
	}
}

func TestExternalFeedActivePermissionAndReplay(t *testing.T) {
	for _, tc := range []struct {
		name   string
		replay bool
		grant  bool
		revoke bool
		want   byte
	}{
		{name: "unapproved"},
		{name: "live", grant: true, want: 1},
		{name: "revoked", grant: true, revoke: true},
		{name: "replay", replay: true, grant: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := Open(context.Background(), externalDemoSpec(), feedActiveGuest())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = h.Close() })
			if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
				t.Fatal(err)
			}
			if tc.replay {
				if err := h.EnableExternalReplay("ownerA", "sessionA"); err != nil {
					t.Fatal(err)
				}
				if err := h.ApproveExternalReplayFeed("feed.test"); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := h.RegisterExternalFeed("feed.test"); err != nil {
					t.Fatal(err)
				}
				if tc.grant {
					if err := h.ApproveExternalFeed("feed.test"); err != nil {
						t.Fatal(err)
					}
				}
				if tc.revoke {
					if err := h.RevokeExternalFeed("feed.test"); err != nil {
						t.Fatal(err)
					}
				}
			}
			s := externalReplayNew(t, h)
			if err := s.Step(1); err != nil {
				t.Fatal(err)
			}
			got, ok := h.mods[0].mem.Read(128, 4)
			if !ok || got[0] != tc.want {
				t.Fatalf("feed active = %v, want %d", got, tc.want)
			}
			stats := h.mods[0].externalImports
			if stats.FeedActiveCalls == 0 || stats.ChargedFuel == 0 || stats.SendCalls != 0 || stats.RecvCalls != 0 {
				t.Fatalf("unexpected feed active import accounting: %+v", stats)
			}
			if len(h.DrainExternalRequests()) != 0 {
				t.Fatal("feed active query published a request")
			}
		})
	}
}

func receiveStatusGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	recv := b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	b.Memory(1, 2)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := c0Const(128)
	run = append(run, c0Const(256)...)
	run = append(run, c0Const(64)...)
	run = append(run, wasmtest.OpCall, byte(recv), wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_reset_transport"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestInactiveExternalReceiveDoesNotHideActualReplayOrRevokeError(t *testing.T) {
	for _, mode := range []string{"unregistered", "unapproved", "live", "replay-no-grant", "replay-empty", "replay-wrong-tick", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			h, err := Open(context.Background(), externalDemoSpec(), receiveStatusGuest())
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
				t.Fatal(err)
			}
			want := int32(0)
			if strings.HasPrefix(mode, "replay") {
				if err := h.EnableExternalReplay("ownerA", "sessionA"); err != nil {
					t.Fatal(err)
				}
				if mode == "replay-no-grant" {
					want = -1
				} else {
					if err := h.ApproveExternalReplayFeed("feed.test"); err != nil {
						t.Fatal(err)
					}
					if mode == "replay-wrong-tick" {
						if err := h.StageExternalInbound(scripting.ExternalInbound{Tick: 8, ModuleID: "guestmod", FeedName: "feed.test", OwnerID: "ownerA", SessionID: "sessionA", RequestID: 1, Sequence: 1, InboundBytes: []byte("original")}, true); err != nil {
							t.Fatal(err)
						}
						want = -1
					}
				}
			} else if mode != "unregistered" {
				if err := h.RegisterExternalFeed("feed.test"); err != nil {
					t.Fatal(err)
				}
				if mode != "unapproved" {
					if err := h.ApproveExternalFeed("feed.test"); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "revoked" {
					if err := h.RevokeExternalFeed("feed.test"); err != nil {
						t.Fatal(err)
					}
					want = -1
				}
			}
			if _, err := h.OnDue(behavior.DueContext{Tick: 7, MapID: 0, View: w9View{tick: 7, count: 1}}); err != nil {
				t.Fatal(err)
			}
			wire, ok := h.mods[0].mem.Read(128, 4)
			if !ok || int32(binary.LittleEndian.Uint32(wire)) != want {
				t.Fatalf("recv mode %s: %v want %d", mode, wire, want)
			}
			stats := h.mods[0].externalImports
			fuel := scripting.ExternalImportBaseFuel
			if want < 0 {
				fuel = scripting.ExternalImportFuel(64)
			}
			if stats.RecvCalls != 1 || (stats.RecvDenied != 0) != (want < 0) || stats.RecvBytes != 0 || stats.ChargedFuel != fuel {
				t.Fatalf("wrong inactive/denied accounting: %+v", stats)
			}
			if len(h.DrainExternalRequests()) != 0 {
				t.Fatal("receive created outbound request")
			}
		})
	}
}

func TestW15ExternalGuestLiveTicksJournalReplayAndNormalNativeCommandGate(t *testing.T) {
	code := externalDummyGuest(t)
	live := openExternalDummy(t, code, false)
	s := externalReplayNew(t, live)
	hashes := []uint64{s.StateHash()}
	for range 2 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, s.StateHash())
		if len(live.PendingExternal()) != 1 {
			t.Fatal("live step lost pending worker request")
		}
	}
	requests := live.DrainExternalRequests()
	if len(requests) != 1 || string(requests[0].OutboundBytes) != "ask" {
		t.Fatal("live send did not pass permissioned runtime")
	}
	k := s.Tick()
	e := w15InputFrom(requests[0], k, []byte("Y-reply"))
	if err := live.StageExternalInbound(e, false); err != nil {
		t.Fatal(err)
	}
	if err := live.StageExternalInbound(e, false); err == nil {
		t.Fatal("duplicate inbound accepted")
	}
	// The runtime owns a detached copy; the embedding's durable journal
	// records the exact arrival before StageExternalInbound.
	e.InboundBytes[0] = 'X'
	cp, err := live.ExternalCheckpoint()
	if err != nil || len(cp.Incoming) != 1 || string(cp.Incoming[0].InboundBytes) != "Y-reply" {
		t.Fatal("runtime aliases inbound bytes", err)
	}
	recorded := cp.Incoming[0]
	for range 4 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, s.StateHash())
	}
	if !hasExternalMessage(s) || len(live.PendingExternal()) != 0 {
		t.Fatal("native typed command was not applied")
	}
	replay := openExternalDummy(t, code, true)
	r := externalReplayNew(t, replay)
	if r.StateHash() != hashes[0] {
		t.Fatal("initial replay hash mismatch")
	}
	for step := 1; step < len(hashes); step++ {
		if r.Tick() == k {
			if err := replay.StageExternalInbound(recorded, true); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.Step(1); err != nil {
			t.Fatal(err)
		}
		if r.StateHash() != hashes[step] {
			t.Fatalf("replay state differs at tick %d", r.Tick())
		}
	}
	if !hasExternalMessage(r) || len(replay.DrainExternalRequests()) != 0 {
		t.Fatal("replay native effect missing or worker activated")
	}
	for _, msg := range s.World().Messages {
		if strings.Contains(msg.Text, "external-feed-accepted") && msg.Tick >= k {
			return
		}
	}
	t.Fatal("native command not applied after original arrival")
}

func TestW15ExternalManifestGrantIdentitySequenceAndCatchupWait(t *testing.T) {
	code := externalDummyGuest(t)
	// No default external grant. Even a valid Wasm import cannot publish.
	h, err := Open(context.Background(), externalDemoSpec(), code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err := h.ApproveExternalFeed("feed.test"); err == nil {
		t.Fatal("grant without registered provider accepted")
	}
	if err := h.RegisterExternalFeed("not-declared"); err == nil {
		t.Fatal("feed outside manifest registered")
	}
	if err := h.RegisterExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if len(h.DrainExternalRequests()) != 0 || h.LastExternalRejection() == nil {
		t.Fatal("unapproved external send was not default-denied")
	}
	if err := h.ApproveExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := h.ApproveExternalFeed("feed.test"); err == nil {
		t.Fatal("duplicate grant accepted")
	}
	// New Guest with a grant emits one pending request.
	approved := openExternalDummy(t, code, false)
	game := externalReplayNew(t, approved)
	if err := game.Step(1); err != nil {
		t.Fatal(err)
	}
	reqs := approved.DrainExternalRequests()
	if len(reqs) != 1 {
		t.Fatalf("requests=%+v", reqs)
	}
	req := reqs[0]
	e := scripting.ExternalInbound{Tick: game.Tick(), ModuleID: req.ModuleID, FeedName: req.FeedName,
		OwnerID: req.OwnerID, SessionID: req.SessionID, RequestID: req.RequestID, Sequence: req.Sequence,
		InboundBytes: []byte("valid")}
	bad := e
	bad.SessionID = "sessionB"
	if err := approved.StageExternalInbound(bad, false); err == nil {
		t.Fatal("cross-session inbound accepted")
	}
	bad = e
	bad.OwnerID = "ownerB"
	if err := approved.StageExternalInbound(bad, false); err == nil {
		t.Fatal("cross-owner inbound accepted")
	}
	bad = e
	bad.Sequence++
	if err := approved.StageExternalInbound(bad, false); err == nil {
		t.Fatal("out-of-order inbound accepted")
	}
	bad = e
	bad.InboundBytes = make([]byte, 257)
	if err := approved.StageExternalInbound(bad, false); err == nil {
		t.Fatal("overcap inbound accepted")
	}

	// The only wait primitive is explicitly invoked by an embedding
	// catch-up runtime. Live ticks above never use it.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	completed := make(chan error, 1)
	go func() { completed <- approved.WaitExternalReply(ctx) }()
	select {
	case err := <-completed:
		t.Fatalf("catch-up did not wait for outstanding answer: %v", err)
	case <-time.After(5 * time.Millisecond):
	}
	if err := approved.StageExternalInbound(e, false); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-completed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("catch-up barrier did not resume on input")
	}
	if err := approved.RevokeExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := approved.ApproveExternalFeed("feed.test"); err == nil {
		t.Fatal("revoke was silently reauthorized")
	}
	if err := approved.WaitExternalReply(context.Background()); err == nil {
		t.Fatal("revoked reply did not produce explicit cancellation")
	}
	if err := approved.StageExternalInbound(e, false); err == nil {
		t.Fatal("late reply after revoke accepted")
	}
	t.Logf("W15_NEGATIVE defaultDeny=true crossOwner=true crossSession=true outOfOrder=true oversize=true cancelled=true")
}

var _ = errors.New

// Save-time state comes from the SAME Silva Core host and is included in
// the real Core Save. In-flight feed transport is separately persisted by
// the embedding app: never smuggle its Go worker into Game.StateHash.
type externalW15ModStateSource struct{ h *Host }

func (s externalW15ModStateSource) SaveBlobs() []modstate.Blob {
	path := "scripts/" + s.h.spec.ProviderID + ".wasm"
	var blob []byte
	var err error
	if s.h.Stats()[0].Off {
		blob, err = s.h.SaveOff(s.h.spec.Namespace, path)
	} else {
		blob, err = s.h.Save(s.h.spec.Namespace, path)
	}
	if err != nil {
		panic(err)
	}
	return []modstate.Blob{{Plugin: s.h.spec.Namespace, File: path, Data: blob}}
}

func TestW15ExternalSaveLoadSameJournalTailAndSilvaModState(t *testing.T) {
	code := externalDummyGuest(t)
	live := openExternalDummy(t, code, false)
	s := externalReplayNew(t, live)
	s.AttachModState(externalW15ModStateSource{live})
	if err := s.Step(2); err != nil {
		t.Fatal(err)
	}
	oldRequests := live.DrainExternalRequests()
	if len(oldRequests) != 1 {
		t.Fatalf("expected one pending request before save: %+v", oldRequests)
	}
	cp, err := live.ExternalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if cp.NextRequestID != 1 || len(cp.Pending) != 1 || cp.Pending[0].Ready {
		t.Fatalf("checkpoint lost exact outstanding request: %+v", cp)
	}
	k := s.Tick()
	nativeBefore := s.StateHash()
	saved, err := s.Checkpoint("w15-external-pending")
	if err != nil {
		t.Fatal(err)
	}
	if s.StateHash() != nativeBefore {
		t.Fatalf("taking a checkpoint changed the state: %x, %x", nativeBefore, s.StateHash())
	}
	fresh := openExternalDummy(t, code, true)
	loaded, err := headless.Resume(saved, []modapi.Module{fresh.Module()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	stateBlobs, notes := loaded.TakeLoadedModState()
	if len(notes) != 0 || len(stateBlobs) != 1 || stateBlobs[0].Plugin != "guestmod" {
		t.Fatalf("Silva Game Save dropped guest versioned state: blobs=%+v notes=%+v", stateBlobs, notes)
	}
	if err := fresh.Load(stateBlobs[0].Plugin, stateBlobs[0].File, stateBlobs[0].Data); err != nil {
		t.Fatal(err)
	}
	loaded.AttachModState(externalW15ModStateSource{fresh})
	if err := fresh.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatalf("restore outstanding transport state: %v", err)
	}
	if loaded.Tick() != k || loaded.StateHash() != nativeBefore {
		t.Fatal("Save/Load moved current tick or native StateHash")
	}
	again, err := loaded.Checkpoint("w15-external-pending")
	if err != nil || !bytes.Equal(again.Core, saved.Core) || !reflect.DeepEqual(again.Modules, saved.Modules) {
		t.Fatalf("the restored session gives another checkpoint: %v", err)
	}
	if got := fresh.DrainExternalRequests(); len(got) != 0 {
		t.Fatal("journal replay started an external Go worker", got)
	}
	r := oldRequests[0]
	in := scripting.ExternalInbound{Tick: k, ModuleID: r.ModuleID, FeedName: r.FeedName,
		OwnerID: r.OwnerID, SessionID: r.SessionID, RequestID: r.RequestID, Sequence: r.Sequence, InboundBytes: []byte("Y-reply")}
	if err := live.StageExternalInbound(in, false); err != nil {
		t.Fatal(err)
	}
	// Replaying the exact same journal tail from a fresh Game+VM never
	// evaluates a Go planner or changes the arrival tick.
	if err := fresh.StageExternalInbound(in, true); err != nil {
		t.Fatalf("Save->fresh replay at K=%d: %v", k, err)
	}
	if cp, err := fresh.ExternalCheckpoint(); err != nil || len(cp.Incoming) != 1 || !bytes.Equal(cp.Incoming[0].InboundBytes, in.InboundBytes) {
		t.Fatal("replay lost exact inbound bytes", err)
	}
	for range 6 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		if err := loaded.Step(1); err != nil {
			t.Fatal(err)
		}
		if s.StateHash() != loaded.StateHash() {
			t.Fatalf("Save/load same-journal tick %d diverged %x/%x", s.Tick(), s.StateHash(), loaded.StateHash())
		}
	}
	if !hasExternalMessage(s) || !hasExternalMessage(loaded) {
		t.Fatal("Save/Load journal replay did not apply the Native typed command")
	}
	a, err := live.Save("guestmod", "scripts/guestmod.external.wasm")
	if err != nil {
		t.Fatal(err)
	}
	b, err := fresh.Save("guestmod", "scripts/guestmod.external.wasm")
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("Silva selected guest state diverged across same journal replay", err)
	}
	t.Logf("W15_SAVE_REPLAY requestTick=%d arrivalTick=%d recordTick=%d terminalTick=%d allTickHashPASS=true savedModStateBytes=%d plannerCallsOnReplay=0", r.Tick, k, k, s.Tick(), len(stateBlobs[0].Data))
}

func TestW15ExternalOffAfterPendingRejectsLateReplyAndPersistsOff(t *testing.T) {
	h := openExternalDummy(t, externalDummyGuest(t), false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	pending := h.PendingExternal()
	if len(pending) != 1 {
		t.Fatalf("no pending request: %+v", pending)
	}
	h.opts.Fuel = 1 // deterministic Silva out-of-fuel in NEXT normal callback
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if !h.Stats()[0].Off || h.ExternalFeedError() == nil || len(h.PendingExternal()) != 0 {
		t.Fatalf("guest disabled but outstanding feed still accepted: stats=%+v err=%v", h.Stats(), h.ExternalFeedError())
	}
	h.opts.Fuel = 1000000
	s.AttachModState(externalW15ModStateSource{h})
	before := s.StateHash()
	saved, err := s.Checkpoint("w15-off")
	if err != nil {
		t.Fatal(err)
	}
	newHost := openExternalDummy(t, externalDummyGuest(t), true)
	loaded, err := headless.Resume(saved, []modapi.Module{newHost.Module()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs, notes := loaded.TakeLoadedModState()
	if len(notes) != 0 || len(blobs) != 1 || !IsOffBlob(blobs[0].Data) {
		t.Fatalf("OFF envelope not in true save: %+v %+v", blobs, notes)
	}
	if err := newHost.LoadOff(blobs[0].Plugin, blobs[0].File, blobs[0].Data); err != nil {
		t.Fatal(err)
	}
	loaded.AttachModState(externalW15ModStateSource{newHost})
	if loaded.StateHash() != before || !newHost.Stats()[0].Off {
		t.Fatal("loaded disabled state/hash changed")
	}
	req := pending[0]
	late := scripting.ExternalInbound{Tick: loaded.Tick(), ModuleID: req.ModuleID, FeedName: req.FeedName,
		OwnerID: req.OwnerID, SessionID: req.SessionID, RequestID: req.RequestID, Sequence: req.Sequence, InboundBytes: []byte("late")}
	if err := newHost.StageExternalInbound(late, true); err == nil {
		t.Fatal("replay revived disabled Guest through pending external inbound")
	}
	for range 3 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		if err := loaded.Step(1); err != nil {
			t.Fatal(err)
		}
		if s.StateHash() != loaded.StateHash() {
			t.Fatal("OFF guest changed native replay tick hash")
		}
	}
	t.Logf("W15_OFF saveTick=%d lateReplyDenied=true newVMOff=true nativeTicksMatch=true", s.Tick())
}

func TestW15ExternalShortRecvBufferAndMaliciousOpaquePayload(t *testing.T) {
	// A reply larger than guest capacity reports the exact required size;
	// it is neither truncated nor interpreted as an untrusted native cmd.
	h := openExternalDummy(t, externalDummyGuestWithWasmPointers(t, 256, 1), false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	requests := h.DrainExternalRequests()
	if len(requests) != 1 {
		t.Fatal("missing dummy request")
	}
	req := requests[0]
	malicious := []byte{0xbf, 0x64, 0x4b, 0x69, 0x6e, 0x64, 0x1a, 0xff, 0xff, 0xff, 0xff, 0x65, 0x50, 0x61, 0x77, 0x6e, 0x1b, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	arrival := scripting.ExternalInbound{Tick: s.Tick(), ModuleID: req.ModuleID, FeedName: req.FeedName, OwnerID: req.OwnerID, SessionID: req.SessionID, RequestID: req.RequestID, Sequence: req.Sequence, InboundBytes: malicious}
	if err := h.StageExternalInbound(arrival, false); err != nil {
		t.Fatal(err)
	}
	// Do NOT accept 26 incoming bytes into a one-byte guest scratch buffer.
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if h.LastExternalRejection() == nil || !strings.Contains(h.LastExternalRejection().Error(), "short buffer") {
		t.Fatalf("short external recv did not reject explicitly: %v", h.LastExternalRejection())
	}
	if hasExternalMessage(s) {
		t.Fatal("truncated opaque bytes emitted native command")
	}
	cp, err := h.ExternalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.Pending) != 1 || !cp.Pending[0].Ready || len(cp.Incoming) != 1 || !bytes.Equal(cp.Incoming[0].InboundBytes, malicious) {
		t.Fatalf("short-buffer consumed/changed original bytes: %+v", cp)
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if h.ExternalFeedError() == nil {
		t.Fatal("unconsumed authoritative arrival was silently carried into a later tick")
	}
	t.Logf("W15_SHORT_BUFFER denied=true lostReplayTickRejected=true maliciousCBORStillOpaque=true")
}

func TestW15ExternalMaliciousInputCannotBypassNativeCapabilities(t *testing.T) {
	code := externalDummyGuest(t)
	spec := externalDemoSpec()
	// Genuine Native Registry policy: removing PostMessages must refuse the
	// Guest's typed message regardless of what hostile CBOR bytes contain.
	spec.Capabilities = []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}
	h, err := Open(context.Background(), spec, code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	if err := h.ApproveExternalFeed("feed.test"); err != nil {
		t.Fatal(err)
	}
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	requests := h.DrainExternalRequests()
	if len(requests) != 1 {
		t.Fatal("missing request")
	}
	req := requests[0]
	// A fake 'do privileged action' map is opaque, never a capability grant.
	evil := []byte{0xa2, 0x64, 0x4b, 0x69, 0x6e, 0x64, 0x19, 0xff, 0xff, 0x6c, 0x41, 0x75, 0x74, 0x68, 0x6f, 0x72, 0x69, 0x7a, 0x61, 0x74, 0x69, 0x6f, 0x6e, 0xf5}
	if err := h.StageExternalInbound(scripting.ExternalInbound{Tick: s.Tick(), ModuleID: req.ModuleID,
		FeedName: req.FeedName, OwnerID: req.OwnerID, SessionID: req.SessionID,
		RequestID: req.RequestID, Sequence: req.Sequence, InboundBytes: evil}, false); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
	}
	if hasExternalMessage(s) {
		t.Fatal("untrusted external input bypassed Native PostMessages capability")
	}
	t.Logf("W15_NATIVE_GATE untrustedCBORCannotGrantNativeCommand=true failures=%+v", s.Failures())
}

func TestW15ExternalInvalidWasmPointerShutsOffGuest(t *testing.T) {
	// 65535 + 3 exceeds the 1-page buffer used by this fixture; the host
	// rejects the exact memory range before it can enter the feed queue.
	code := externalDummyGuestWithWasmPointers(t, 65535, 64)
	h := openExternalDummy(t, code, false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if !h.Stats()[0].Off || len(h.DrainExternalRequests()) != 0 || h.ExternalFeedError() == nil {
		t.Fatalf("invalid Wasm pointer was not fatal/atomic: stats=%+v reason=%v", h.Stats(), h.ExternalFeedError())
	}
	t.Logf("W15_INVALID_PTR SilvaGuestOff=true noFeedBytesLeak=true")
}

func TestW15ExternalManifestRequiredBeforeAnyGrant(t *testing.T) {
	spec := externalDemoSpec()
	spec.ExternalFeeds = nil
	h, err := Open(context.Background(), spec, externalDummyGuest(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterExternalFeed("feed.test"); err == nil {
		t.Fatal("undeclared feed registered")
	}
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if len(h.DrainExternalRequests()) != 0 || h.LastExternalRejection() == nil {
		t.Fatal("Wasm guest sent external data without declared manifest and explicit approval")
	}
	if h.Stats()[0].Off {
		t.Fatal("missing capability should reject request, not crash a valid module")
	}
}
