// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasmhost_test

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/zeebo/xxh3"
	"rimworld-go/api/headless"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/api/wasmhost"
	"rimworld-go/pkg/modapi"
)

// runtimeRecoveryGuest is a real metered selected provider, not an installed
// retired S1 policy binary. The opaque worker response is already a native
// typed command batch. Only the selected Guest invokes emit_batch.
func runtimeRecoveryGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	active := b.Import("rimworld", "external_feed_active", nil, []byte{i})
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	recv := b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	emit := b.Import("rimworld", "emit_batch", []byte{i, i}, []byte{i})
	read := b.Import("rimworld", "state_read", []byte{i, i}, []byte{i})
	write := b.Import("rimworld", "state_write", []byte{i, i}, []byte{i})
	b.Data(64, []byte("ask"))
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	// Address 16 is the single outstanding-request flag; 20 is its
	// callback undo; 24 is the actual inbound byte length.
	run := []byte{wasmtest.OpI32Const, 20, wasmtest.OpI32Const, 16, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Store, 2, 0,
		wasmtest.OpCall, byte(active), wasmtest.OpIf, wasmtest.Empty,
		wasmtest.OpI32Const, 16, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty,
		wasmtest.OpI32Const, 0xc0, 0x00, wasmtest.OpI32Const, 3, wasmtest.OpCall, byte(send), wasmtest.OpI32Const, 0, 0x4a, wasmtest.OpIf, wasmtest.Empty,
		wasmtest.OpI32Const, 16, wasmtest.OpI32Const, 1, wasmtest.OpI32Store, 2, 0,
		wasmtest.OpEnd, wasmtest.OpEnd, wasmtest.OpEnd,
		wasmtest.OpI32Const, 24, wasmtest.OpI32Const, 0x80, 0x01, wasmtest.OpI32Const, 0x80, 0x04, wasmtest.OpCall, byte(recv), wasmtest.OpI32Store, 2, 0,
		wasmtest.OpI32Const, 24, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Const, 0, 0x4a, wasmtest.OpIf, wasmtest.Empty,
		wasmtest.OpI32Const, 0x80, 0x01, wasmtest.OpI32Const, 24, wasmtest.OpI32Load, 2, 0, wasmtest.OpCall, byte(emit), wasmtest.OpDrop,
		wasmtest.OpEnd, wasmtest.OpI32Const, 0, wasmtest.OpEnd}
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, x := range []struct {
		name     string
		importID uint32
	}{{"rgo_export", write}, {"rgo_import", read}} {
		b.Export(x.name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 16, wasmtest.OpI32Const, 4, wasmtest.OpCall, byte(x.importID), wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	b.Export("rgo_rollback", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil,
		wasmtest.OpI32Const, 16, wasmtest.OpI32Const, 20, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_reset_transport", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil,
		wasmtest.OpI32Const, 16, wasmtest.OpI32Const, 0, wasmtest.OpI32Store, 2, 0,
		wasmtest.OpI32Const, 20, wasmtest.OpI32Const, 0, wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	return b.Bytes()
}

// A single v2 typed message command used as the actual worker response.
// The public embedding API sees it only as opaque inbound bytes.
func runtimeRecoveryDecision(message string) []byte {
	const header, record = 32, 160
	b := make([]byte, header+record+len(message))
	copy(b, "RGOC")
	le := binary.LittleEndian
	le.PutUint32(b[4:8], ^uint32(0))
	le.PutUint32(b[8:12], 2)
	le.PutUint32(b[12:16], 1)
	le.PutUint32(b[16:20], record)
	le.PutUint32(b[20:24], header+record)
	le.PutUint32(b[24:28], uint32(len(b)))
	r := b[header : header+record]
	le.PutUint64(r[0:8], 7)
	le.PutUint32(r[40:44], uint32(modapi.ScriptMessage))
	r[119] = modapi.ScriptNote
	r[123] = 4 // explicit map zero
	le.PutUint32(r[128:132], header+record)
	le.PutUint32(r[132:136], uint32(len(message)))
	copy(b[header+record:], message)
	return b
}

func TestSelectedExternalGuestPublicNativeReceiptReplayAndFreshRestore(t *testing.T) {
	const namespace, provider, feed, owner, sessionID = "guestmod", "guestmod.external", "feed.test", "ownerA", "sessionA"
	const message = "external-recorded-native-message"
	asset := runtimeRecoveryGuest()
	spec := wasmhost.Spec{
		Namespace: namespace, ProviderID: provider, ABIVersion: wasmhost.ABI, StateVersion: 1,
		AssetVersion: "generic-metered-runtime-recovery", AssetSize: len(asset), AssetXXH3: xxh3.Hash(asset),
		EveryTicks: 1, FuelPerCall: 1000000, MemoryPages: 2, AtomicProviderCallbacks: true,
		ExternalFeeds: []wasmhost.ExternalFeedDeclaration{{Name: feed, MaxBytes: 512}},
		Capabilities:  []modapi.Capability{modapi.ReadWorld, modapi.ProposeCommands, modapi.PostMessages},
	}
	grantLive := func(h *wasmhost.Host) {
		t.Helper()
		if err := h.RegisterExternalFeed(feed); err != nil {
			t.Fatal(err)
		}
		if err := h.ApproveExternalFeed(feed); err != nil {
			t.Fatal(err)
		}
	}
	open := func(replay bool) *wasmhost.Host {
		t.Helper()
		h, err := wasmhost.Open(context.Background(), spec, asset)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = h.Close() })
		if err = h.BindExternalColony(owner, sessionID); err != nil {
			t.Fatal(err)
		}
		if replay {
			if err = h.EnableExternalReplay(owner, sessionID); err != nil {
				t.Fatal(err)
			}
			if err = h.ApproveExternalReplayFeed(feed); err != nil {
				t.Fatal(err)
			}
		} else {
			grantLive(h)
		}
		return h
	}
	newGame := func(h *wasmhost.Host) *headless.Session {
		t.Helper()
		mod := h.Module()
		if len(mod.Providers) != 1 || mod.Providers[0] != modapi.Provider(h) {
			t.Fatal("not the actual selected Wasm provider")
		}
		s, err := headless.New(headless.Config{Seed: 301, Width: 32, Height: 32, Modules: []modapi.Module{mod}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	live, replay := open(false), open(true)
	s, r := newGame(live), newGame(replay)
	var liveReceipts, replayReceipts []headless.CommandReceiptObservation
	s.ObserveCommandReceipts(func(o headless.CommandReceiptObservation) {
		if o.Provider == provider {
			liveReceipts = append(liveReceipts, o)
		}
	})
	r.ObserveCommandReceipts(func(o headless.CommandReceiptObservation) {
		if o.Provider == provider {
			replayReceipts = append(replayReceipts, o)
		}
	})
	for _, world := range []*headless.Session{s, r} {
		if err := world.Step(2); err != nil {
			t.Fatal(err)
		}
	}
	requests := live.DrainExternalRequests()
	if len(requests) != 1 || requests[0].Sequence != 1 || string(requests[0].OutboundBytes) != "ask" || len(replay.DrainExternalRequests()) != 0 {
		t.Fatal("live/replay grant did not select the actual transport", requests)
	}
	original := runtimeRecoveryDecision(message)
	recorded := wasmhost.ExternalInbound{
		Tick: s.Tick(), ModuleID: namespace, FeedName: feed, OwnerID: owner, SessionID: sessionID,
		RequestID: requests[0].RequestID, Sequence: requests[0].Sequence, InboundBytes: original,
	}
	for _, x := range []struct {
		world  *headless.Session
		host   *wasmhost.Host
		replay bool
	}{{s, live, false}, {r, replay, true}} {
		if err := x.world.DeliverRecordedModInput(namespace, recorded.Tick, func() error { return x.host.StageExternalInbound(recorded, x.replay) }); err != nil {
			t.Fatal(err)
		}
		if err := x.world.Step(2); err != nil {
			t.Fatal(err)
		}
		if len(x.world.Failures()) != 0 {
			t.Fatal("selected provider failed", x.world.Failures())
		}
		found := false
		for _, m := range x.world.World().Messages {
			if m.Text == message {
				found = true
			}
		}
		if !found {
			t.Fatal("actual Native message missing")
		}
	}
	for _, receipts := range [][]headless.CommandReceiptObservation{liveReceipts, replayReceipts} {
		if len(receipts) != 1 || !receipts[0].Receipt.Applied || receipts[0].Receipt.Kind != modapi.ScriptMessage || receipts[0].Receipt.Request != 7 {
			t.Fatal("actual Native gate receipt differs", receipts)
		}
	}
	if len(replay.DrainExternalRequests()) != 0 || len(live.PendingExternal()) != 0 {
		t.Fatal("replay produced an outbound request or left a synthetic reply")
	}
	if err := replay.FinishExternalReplay(); err != nil {
		t.Fatal(err)
	}
	cp, err := replay.ExternalCheckpoint()
	if err != nil || cp.NextRequestID != 1 || cp.AckSequence != 1 || len(cp.Pending) != 0 || len(cp.Incoming) != 0 {
		t.Fatal("replay reset changed actual transport high-water", cp, err)
	}
	saved, err := r.Checkpoint("generic-runtime-recovery")
	if err != nil {
		t.Fatal(err)
	}
	fresh := open(false)
	if err := fresh.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	next, err := headless.Resume(saved, []modapi.Module{fresh.Module()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if next.StateHash() != r.StateHash() {
		t.Fatal("actual Native/Guest state changed on fresh restore")
	}
	grantLive(replay)
	for range 3 {
		if err := r.Step(1); err != nil {
			t.Fatal(err)
		}
		if err := next.Step(1); err != nil {
			t.Fatal(err)
		}
		if next.StateHash() != r.StateHash() {
			t.Fatal("fresh selected VM diverged after recovery")
		}
	}
	for _, h := range []*wasmhost.Host{replay, fresh} {
		out := h.DrainExternalRequests()
		if len(out) != 1 || out[0].Sequence != 2 || string(out[0].OutboundBytes) != "ask" {
			t.Fatal("fresh live transport reused or skipped durable ID", out)
		}
	}
}
