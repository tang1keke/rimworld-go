// SPDX-License-Identifier: GPL-3.0-only
package wasm

import (
	"bytes"
	"context"
	"encoding/binary"
	"runtime"
	"strings"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/pkg/behavior"
)

func explicitBudgetSpec() Spec {
	return Spec{
		Namespace: "guestmod", ProviderID: "guestmod.budget", StateVersion: 1,
		EveryTicks: 1, FuelPerCall: 1 << 29,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		Limits: Options{MaxPages: 4096, MaxBody: 1 << 20, MaxWeight: 4 << 20, StackBudget: 64 << 20,
			MaxStateBytes: 16 << 20, MaxExternalBytes: 64 << 20, MaxExternalPendingBytes: 512 << 20, StateSizeProbe: true},
	}
}

const budgetBlobPath = "scripts/guestmod.budget.wasm"

// Real selected guest, no cap-sized data segment or alternate execution
// runtime. A small marker at each end verifies full-sized state/transport.
func budgetGuest(stateBytes, payloadBytes, nops int, maxPages uint32, probe ...bool) []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	size := max(stateBytes, payloadBytes)
	minPages := uint32((size + 4096 + 65535) / 65536)
	b.Memory(max(1, minPages), maxPages)
	read := b.Import("rimworld", "state_read", []byte{i, i}, []byte{i})
	write := b.Import("rimworld", "state_write", []byte{i, i}, []byte{i})
	var send, recv uint32
	if payloadBytes > 0 {
		send = b.Import("rimworld", "external_send", []byte{i, i}, []byte{i})
		recv = b.Import("rimworld", "external_recv", []byte{i, i}, []byte{i})
	}
	b.Data(4096, []byte{0x49})
	if size > 1 {
		b.Data(uint32(4096+size-1), []byte{0x83})
	}
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := bytes.Repeat([]byte{0x01}, nops) // nop, checked and metered
	if payloadBytes > 0 {
		run = append(run, c0Const(128)...)
		run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Eqz, wasmtest.OpIf, wasmtest.Empty)
		run = append(run, c0Const(4096)...)
		run = append(run, c0Const(int64(payloadBytes))...)
		run = append(run, wasmtest.OpCall, byte(send), wasmtest.OpDrop)
		run = append(run, c0Const(128)...)
		run = append(run, c0Const(1)...)
		run = append(run, wasmtest.OpI32Store, 2, 0, wasmtest.OpEnd)
		run = append(run, c0Const(4096)...)
		run = append(run, c0Const(int64(payloadBytes))...)
		run = append(run, wasmtest.OpCall, byte(recv), wasmtest.OpDrop)
	}
	run = append(run, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, f := range []struct {
		name string
		idx  uint32
	}{{"rgo_export", write}, {"rgo_import", read}} {
		var code, locals []byte
		if f.name == "rgo_import" && len(probe) > 0 && probe[0] {
			// Actual dynamic read: no buffer sized to the configured maximum.
			locals = []byte{i}
			code = append(c0Const(0), c0Const(0)...)
			code = append(code, wasmtest.OpCall, byte(read), wasmtest.OpLocalSet, 0)
			code = append(code, wasmtest.OpLocalGet, 0, wasmtest.OpIf, wasmtest.Empty)
			code = append(code, c0Const(4096)...)
			code = append(code, wasmtest.OpLocalGet, 0, wasmtest.OpCall, byte(read), wasmtest.OpDrop, wasmtest.OpEnd)
		} else {
			code = append(c0Const(4096), c0Const(int64(stateBytes))...)
			code = append(code, wasmtest.OpCall, byte(f.idx), wasmtest.OpDrop)
		}
		code = append(code, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
		b.Export(f.name, wasmtest.KindFunc, b.Func(nil, []byte{i}, locals, code...))
	}
	return b.Bytes()
}

func budgetOpen(t *testing.T, spec Spec, code []byte) *Host {
	t.Helper()
	h, err := Open(context.Background(), spec, code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func TestTrustedBudgetsBodyMemoryAndDefaults(t *testing.T) {
	// A module name (even the application's name) is not a budget grant.
	for _, name := range []string{"guestmod", "s1"} {
		spec := explicitBudgetSpec()
		spec.Namespace = name
		spec.ProviderID = name + ".budget"
		spec.Limits = Options{}
		h, err := Open(context.Background(), spec, budgetGuest(8, 0, 70<<10, 2))
		if err == nil {
			h.Close()
			t.Fatalf("%s accepted oversized body by identity", name)
		}
		if !strings.Contains(err.Error(), "body") {
			t.Fatalf("wrong rejection: %v", err)
		}
		h, err = Open(context.Background(), spec, budgetGuest(8, 0, 0, 4096))
		if err == nil {
			h.Close()
			t.Fatal("ordinary memory maximum enlarged")
		}
		spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 64 << 20}}
		if h, err = Open(context.Background(), spec, budgetGuest(8, 0, 0, 2)); err == nil {
			h.Close()
			t.Fatal("self-declared feed elevated host cap")
		}
	}
	for _, engine := range []Engine{Compiler, Interpreter} {
		spec := explicitBudgetSpec()
		spec.Limits.Engine = engine
		h := budgetOpen(t, spec, budgetGuest(8, 0, 70<<10, 4096))
		if h.mods[0].mem.Size() != 65536 {
			t.Fatal("host limit eagerly allocated memory")
		}
		s := externalReplayNew(t, h)
		if err := s.Step(2); err != nil {
			t.Fatal(err)
		}
		if len(s.Failures()) != 0 || h.Stats()[0].Off {
			t.Fatalf("larger real body did not execute: %+v", s.Failures())
		}
		if h.Stats()[0].Fuel == 0 {
			t.Fatal("larger body was not metered")
		}
	}
	bad := explicitBudgetSpec()
	bad.Limits.MaxExternalBytes = 1 << 31
	if h, err := Open(context.Background(), bad, budgetGuest(8, 0, 0, 2)); err == nil {
		h.Close()
		t.Fatal("unrepresentable signed receive length accepted")
	}
}

func TestTrustedBudgetsExternalPayloadAndPending(t *testing.T) {
	const n = 64 << 20
	spec := explicitBudgetSpec()
	spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: n}}
	h := w15OpenLarge(t, spec, budgetGuest(8, n, 0, 4096), false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	sent := h.DrainExternalRequests()
	if len(sent) != 1 || len(sent[0].OutboundBytes) != n || sent[0].OutboundBytes[0] != 0x49 || sent[0].OutboundBytes[n-1] != 0x83 {
		t.Fatalf("large real send failed: %d %v", len(sent), h.LastExternalRejection())
	}
	if got := h.ExternalMemoryUsage(); got.PayloadBytes != n || got.ReservedBytes != 2*n {
		t.Fatalf("incorrect real reservation %+v", got)
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	// Real exact 64 MiB inbound, not a truncated payload or synthetic queue.
	reply := sent[0].OutboundBytes
	reply[0], reply[n-1] = 0x24, 0x71
	if err := h.StageExternalInbound(w15InputFrom(sent[0], s.Tick(), reply), false); err != nil {
		t.Fatal(err)
	}
	// Keep a reference to the consumed queue slot so the test also checks
	// that an accounted release actually detaches its payload from the old
	// backing array. Stage must own its own immutable bytes.
	queued := h.external.inbound
	staged := queued[0].InboundBytes
	reply[0] ^= 0xff
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	mem, ok := h.mods[0].mem.Read(4096, n)
	if !ok || !bytes.Equal(mem, staged) || mem[0] == reply[0] || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("large real receive not consumed exactly or inbound aliases caller")
	}
	if !h.mods[0].mem.Write(4096, []byte{0x17}) || staged[0] != 0x24 {
		t.Fatal("guest memory aliases immutable Host inbound")
	}
	allocated := after.TotalAlloc - before.TotalAlloc
	t.Logf("REAL_RECV_STEP_ALLOC_BYTES=%d for payload=%d", allocated, n)
	if allocated >= n {
		t.Errorf("receive copied another full-size payload: allocated=%d", allocated)
	}
	if queued[0].InboundBytes != nil || h.external.inbound != nil {
		t.Error("released inbound remains referenced by consumed queue storage")
	}
	if got := h.Stats()[0].External; got.SendBytes != n || got.RecvBytes != n || got.RecvDenied != 0 {
		t.Fatalf("large import accounting %+v", got)
	}
	t.Logf("EXPLICIT_EXTERNAL_BYTES=%d real send/receive PASS", n)

	// Nine actual distinct sends with tiny actual bytes, 64MiB reply
	// reservations each. Eight reservations + payload exceed 512MiB;
	// seven succeed without allocating a cap-sized reply buffer.
	flood := w15OpenLarge(t, spec, w15FloodGuest(t, 9, []byte{0, 0, 0, 0}, false), false)
	fs := externalReplayNew(t, flood)
	if err := fs.Step(1); err != nil {
		t.Fatal(err)
	}
	cp, err := flood.ExternalCheckpoint()
	if err != nil || len(cp.Pending) != 7 {
		t.Fatalf("pending cap not enforced: %d %v", len(cp.Pending), err)
	}
	usage := flood.ExternalMemoryUsage()
	if usage.PayloadBytes != 28 || usage.ReservedBytes != 7*n+28 || usage.PendingRequests != 7 {
		t.Fatalf("pending bytes not demand driven %+v", usage)
	}
	smaller := spec
	smaller.Limits.MaxExternalPendingBytes = 16 << 20
	low := w15OpenLarge(t, smaller, w15FloodGuest(t, 9, []byte{0, 0, 0, 0}, false), false)
	if err = low.RestoreExternalCheckpoint(cp); err == nil || low.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("checkpoint bypassed current pending budget")
	}
	resumed := w15OpenLarge(t, spec, w15FloodGuest(t, 9, []byte{0, 0, 0, 0}, false), false)
	if err = resumed.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if resumed.ExternalMemoryUsage().ReservedBytes != usage.ReservedBytes {
		t.Fatal("restored reservation mismatch")
	}
	// Host admission still requires explicit registration+grant.
	ungranted := budgetOpen(t, spec, w15FloodGuest(t, 1, []byte{0, 0, 0, 0}, false))
	if err = ungranted.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	if err = externalReplayNew(t, ungranted).Step(1); err != nil {
		t.Fatal(err)
	}
	if len(ungranted.DrainExternalRequests()) != 0 || ungranted.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("budget granted a feed")
	}
	t.Logf("EXPLICIT_PENDING_RESERVED=%d actual=%d pending=%d PASS", usage.ReservedBytes, usage.PayloadBytes, usage.PendingRequests)
}

func TestTrustedBudgetsExactBodyBoundary(t *testing.T) {
	spec := explicitBudgetSpec()
	h := budgetOpen(t, spec, budgetGuest(8, 0, (1<<20)-3, 4096))
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if len(s.Failures()) != 0 || h.Stats()[0].Off {
		t.Fatalf("1MiB body execution failed: %v", s.Failures())
	}
	h2, err := Open(context.Background(), spec, budgetGuest(8, 0, (1<<20)-2, 4096))
	if err == nil {
		h2.Close()
		t.Fatal("body one byte over explicit cap accepted")
	}
	if !strings.Contains(err.Error(), "body") {
		t.Fatalf("wrong boundary failure: %v", err)
	}
	t.Log("EXPLICIT_BODY_BYTES=1048576 compiled and metered PASS")
}

func TestTrustedBudgetsExactStateSizeProbe(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 8, 65537} {
		spec := explicitBudgetSpec()
		code := budgetGuest(n, 0, 0, 4096, true)
		h := budgetOpen(t, spec, code)
		if n > 0 && !h.mods[0].mem.Write(4096, []byte{0x73}) {
			t.Fatal("fixture memory")
		}
		want, err := h.Save("guestmod", budgetBlobPath)
		if err != nil || len(want) != n+blobHeader {
			t.Fatalf("short exact export n=%d err=%v", n, err)
		}
		fresh := budgetOpen(t, spec, code)
		if err = fresh.Load("guestmod", budgetBlobPath, want); err != nil {
			t.Fatalf("dynamic import n=%d: %v", n, err)
		}
		got, err := fresh.Save("guestmod", budgetBlobPath)
		if err != nil || !bytes.Equal(want, got) {
			t.Fatalf("dynamic roundtrip n=%d", n)
		}
	}
	spec := explicitBudgetSpec()
	spec.Limits.StateSizeProbe = false
	h := budgetOpen(t, spec, budgetGuest(8, 0, 0, 4096, true))
	blob, err := h.Save("guestmod", budgetBlobPath)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.Load("guestmod", budgetBlobPath, blob); err == nil {
		t.Fatal("ordinary guest unexpectedly enabled size probe")
	}
}

func contextStateLimitGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	ctx := b.Import("rimworld", "context_batch", []byte{i, i}, []byte{i})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := c0Const(0)
	run = append(run, c0Const(128)...)
	run = append(run, c0Const(512)...)
	run = append(run, wasmtest.OpCall, byte(ctx), wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestContextStateLimitUsesActualNormalizedBudget(t *testing.T) {
	for _, tc := range []struct {
		limit  uint32
		expose bool
	}{
		{0, false}, {0, true}, {16 << 20, true},
	} {
		spec := Spec{Namespace: "guestmod", ProviderID: "guestmod.budget", MemoryPages: 2, StateVersion: 1, FuelPerCall: 1000000,
			Limits: Options{MaxStateBytes: tc.limit, ContextStateLimit: tc.expose}}
		h := budgetOpen(t, spec, contextStateLimitGuest())
		const cadence = "observation"
		_, err := h.OnDue(behavior.DueContext{Tick: 7, MapID: 0, Cadence: cadence, Reason: behavior.DueInterval, View: w9View{tick: 7, count: 1}})
		if err != nil {
			t.Fatal(err)
		}
		ret, ok := h.mods[0].mem.Read(0, 4)
		if !ok {
			t.Fatal("context result absent")
		}
		n := binary.LittleEndian.Uint32(ret)
		end := uint32(48 + len(cadence))
		expected := end
		if tc.expose {
			expected += 4
		}
		if n != expected {
			t.Fatalf("context result len=%d want %d", n, expected)
		}
		wire, ok := h.mods[0].mem.Read(128, n)
		if !ok || string(wire[:4]) != "RGOD" || binary.LittleEndian.Uint32(wire[44:48]) != uint32(len(cadence)) || string(wire[48:end]) != cadence {
			t.Fatal("existing RGOD context framing changed")
		}
		if tc.expose {
			want := tc.limit
			if want == 0 {
				want = MaxState
			}
			if got := binary.LittleEndian.Uint32(wire[end:]); got != want || got != h.opts.MaxStateBytes {
				t.Fatalf("advertised state budget %d want %d", got, want)
			}
		}
	}
}
