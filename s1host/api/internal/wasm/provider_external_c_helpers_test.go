// SPDX-License-Identifier: GPL-3.0-only
// C temporary cross-owner QA foundation: helper-only stable Wasm generators.
// All obsolete Core Game external-journal assertions are quarantined by
// their legacy_* test build tag; the NEW tests exercise runtime imports.
package wasm

import (
	"context"
	"strings"
	"testing"

	"rimworld-go/api/headless"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// A THIRD-PARTY generic, single selected Guest with no S1 code or native
// planner. The real (metered) Silva module calls the two new imports,
// receives opaque data, then passes a real command packet through the
// existing typed Registry capability/next-tick gate.
func externalDummyGuest(t *testing.T) []byte {
	return externalDummyGuestWithWasmPointers(t, 256, 64)
}
func externalDummyGuestWithWasmPointers(t *testing.T, sendPtr, recvCap int64) []byte {
	t.Helper()
	encoded, err := encodeCommandBatchV2([]behavior.Command{{
		Kind: command.ScriptMessage, Request: 1, MapSet: true, Map: 0,
		Mode: command.ScriptNote, Name: "external-feed-accepted",
	}})
	if err != nil {
		t.Fatal(err)
	}
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	recv := b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	emit := b.Import("rimworld", "emit_batch", []byte{i, i}, []byte{i})
	read := b.Import("rimworld", "state_read", []byte{i, i}, []byte{i})
	write := b.Import("rimworld", "state_write", []byte{i, i}, []byte{i})
	b.Data(256, []byte("ask"))
	b.Data(1024, encoded)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))

	// The eight state bytes at address 128 persist the two flags across
	// fresh VM. One request, one response, one typed native command.
	var run []byte
	run = append(run, c0Const(128)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(sendPtr)...)
	run = append(run, c0Const(3)...)
	run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpDrop)
	run = append(run, c0Const(128)...)
	run = append(run, c0Const(1)...)
	run = append(run, wasmtest.OpI32Store, 2, 0, wasmtest.OpEnd)
	run = append(run, c0Const(132)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(512)...)
	run = append(run, c0Const(recvCap)...)
	run = append(run, wasmtest.OpCall, byte(recv))
	run = append(run, c0Const(0)...)
	run = append(run, 0x4a, wasmtest.OpIf, wasmtest.Empty) // received length > 0
	run = append(run, c0Const(1024)...)
	run = append(run, c0Const(int64(len(encoded)))...)
	run = append(run, wasmtest.OpCall, byte(emit), wasmtest.OpDrop)
	run = append(run, c0Const(132)...)
	run = append(run, c0Const(1)...)
	run = append(run, wasmtest.OpI32Store, 2, 0)
	run = append(run, wasmtest.OpEnd, wasmtest.OpEnd)
	run = append(run, c0Const(0)...)
	run = append(run, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	export := append(c0Const(128), c0Const(8)...)
	export = append(export, wasmtest.OpCall, byte(write), wasmtest.OpDrop)
	export = append(export, c0Const(0)...)
	export = append(export, wasmtest.OpEnd)
	b.Export("rgo_export", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, export...))
	load := append(c0Const(128), c0Const(8)...)
	load = append(load, wasmtest.OpCall, byte(read), wasmtest.OpDrop)
	load = append(load, c0Const(0)...)
	load = append(load, wasmtest.OpEnd)
	b.Export("rgo_import", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, load...))
	return b.Bytes()
}
func externalDemoSpec() Spec {
	return Spec{
		Namespace: "guestmod", ProviderID: "guestmod.external", StateVersion: 1,
		EveryTicks: 1, FuelPerCall: 1000000, MemoryPages: 2,
		ExternalFeeds: []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 256}},
		Capabilities:  []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PostMessages},
	}
}
func openExternalDummy(t *testing.T, code []byte, replay bool) *Host {
	t.Helper()
	h, err := Open(context.Background(), externalDemoSpec(), code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if replay {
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
	return h
}
func externalReplayNew(t *testing.T, h *Host) *headless.Session {
	t.Helper()
	s, err := headless.New(headless.Config{Seed: 301, Width: 32, Height: 32, Modules: []modapi.Module{h.Module()}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func hasExternalMessage(s *headless.Session) bool {
	for _, m := range s.World().Messages {
		if strings.Contains(m.Text, "external-feed-accepted") {
			return true
		}
	}
	return false
}

// The guest performs a 64KiB receive probe, then -N exact-size retry on
// the SAME authoritative tick, without dropping the pending input. It
// sends the requested original byte string without modifying it in Core.
func w15LargeGuest(t *testing.T, payload []byte) []byte {
	t.Helper()
	const sendPtr = 4096
	const recvPtr = 16384
	const emitPtr = 1300000
	encoded, err := encodeCommandBatchV2([]behavior.Command{{
		Kind: command.ScriptMessage, Request: 1, MapSet: true, Map: 0,
		Mode: command.ScriptNote, Name: "external-feed-accepted",
	}})
	if err != nil {
		t.Fatal(err)
	}
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(32, 32)
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	recv := b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	emit := b.Import("rimworld", "emit_batch", []byte{i, i}, []byte{i})
	read := b.Import("rimworld", "state_read", []byte{i, i}, []byte{i})
	write := b.Import("rimworld", "state_write", []byte{i, i}, []byte{i})
	b.Data(sendPtr, payload)
	b.Data(emitPtr, encoded)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := make([]byte, 0, 240)
	// One original outgoing payload; repeated ticks never resend it.
	run = append(run, c0Const(128)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(sendPtr)...)
	run = append(run, c0Const(int64(len(payload)))...)
	run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpDrop)
	run = append(run, c0Const(128)...)
	run = append(run, c0Const(1)...)
	run = append(run, wasmtest.OpI32Store, 2, 0, wasmtest.OpEnd)
	// Exact -N retry; one additional i32 scratch local #6.
	run = append(run, c0Const(132)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(recvPtr)...)
	run = append(run, c0Const(64<<10)...)
	run = append(run, wasmtest.OpCall, byte(recv), wasmtest.OpLocalSet, 6)
	run = append(run, wasmtest.OpLocalGet, 6)
	run = append(run, c0Const(0)...)
	run = append(run, wasmtest.OpI32LtS, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(recvPtr)...)
	run = append(run, c0Const(0)...)
	run = append(run, wasmtest.OpLocalGet, 6, wasmtest.OpI32Sub)
	run = append(run, wasmtest.OpCall, byte(recv), wasmtest.OpLocalSet, 6)
	run = append(run, wasmtest.OpEnd)
	run = append(run, wasmtest.OpLocalGet, 6)
	run = append(run, c0Const(0)...)
	run = append(run, 0x4a, wasmtest.OpIf, wasmtest.Empty)
	run = append(run, c0Const(emitPtr)...)
	run = append(run, c0Const(int64(len(encoded)))...)
	run = append(run, wasmtest.OpCall, byte(emit), wasmtest.OpDrop)
	run = append(run, c0Const(132)...)
	run = append(run, c0Const(1)...)
	run = append(run, wasmtest.OpI32Store, 2, 0)
	run = append(run, wasmtest.OpEnd, wasmtest.OpEnd)
	run = append(run, c0Const(0)...)
	run = append(run, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, []byte{i}, run...))
	exp := append(c0Const(128), c0Const(8)...)
	exp = append(exp, wasmtest.OpCall, byte(write), wasmtest.OpDrop)
	exp = append(exp, c0Const(0)...)
	exp = append(exp, wasmtest.OpEnd)
	b.Export("rgo_export", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, exp...))
	load := append(c0Const(128), c0Const(8)...)
	load = append(load, wasmtest.OpCall, byte(read), wasmtest.OpDrop)
	load = append(load, c0Const(0)...)
	load = append(load, wasmtest.OpEnd)
	b.Export("rgo_import", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, load...))
	return b.Bytes()
}

func w15LargeSpec(name string, cap uint32) Spec {
	return Spec{
		Namespace: "guestmod", ProviderID: "guestmod.external", StateVersion: 1,
		EveryTicks: 1, FuelPerCall: 12000000, MemoryPages: 32,
		ExternalFeeds: []scripting.ExternalFeedDeclaration{{Name: name, MaxBytes: cap}},
		Capabilities:  []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PostMessages},
	}
}
func w15OpenLarge(t *testing.T, spec Spec, code []byte, replay bool) *Host {
	t.Helper()
	h, err := Open(context.Background(), spec, code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	name := spec.ExternalFeeds[0].Name
	if replay {
		if err := h.EnableExternalReplay("ownerA", "sessionA"); err != nil {
			t.Fatal(err)
		}
		if err := h.ApproveExternalReplayFeed(name); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := h.RegisterExternalFeed(name); err != nil {
			t.Fatal(err)
		}
		if err := h.ApproveExternalFeed(name); err != nil {
			t.Fatal(err)
		}
	}
	return h
}
func w15InputFrom(req scripting.ExternalRequest, at uint64, payload []byte) scripting.ExternalInbound {
	return scripting.ExternalInbound{
		Tick: at, ModuleID: req.ModuleID, FeedName: req.FeedName,
		OwnerID: req.OwnerID, SessionID: req.SessionID,
		RequestID: req.RequestID, Sequence: req.Sequence, InboundBytes: payload,
	}
}
func w15Payload(n int) []byte {
	p := make([]byte, n)
	for i := range p {
		p[i] = byte((i*13 + 7) & 255)
	}
	return p
}

// C's runtime-owned helper issues a bounded number of real metered sends, using
// one original 1MiB buffer and changing only the first word between calls.
// With a max reply reservation, exactly 8 can be admitted at 2MiB each.
func w15FloodGuest(t *testing.T, num int, payload []byte, trap bool) []byte {
	t.Helper()
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(32, 32)
	send := b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
	b.Data(4096, payload)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := make([]byte, 0, num*32+8)
	for j := range num {
		run = append(run, c0Const(4096)...)
		run = append(run, c0Const(int64(j+1))...)
		run = append(run, wasmtest.OpI32Store, 2, 0)
		run = append(run, c0Const(4096)...)
		run = append(run, c0Const(int64(len(payload)))...)
		run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpDrop)
	}
	if trap {
		run = append(run, wasmtest.OpUnreachable)
	}
	run = append(run, c0Const(0)...)
	run = append(run, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	b.Export("rgo_export", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_import", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	return b.Bytes()
}
