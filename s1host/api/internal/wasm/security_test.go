// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"bytes"
	"context"
	"errors"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"strings"
	"testing"
)

type noPawnFacet struct {
	behavior.ReadView
	tick uint64
}

func (v noPawnFacet) Tick() uint64 { return v.tick }
func (v noPawnFacet) Map(id uint32) (behavior.MapInfo, bool) {
	if id != 1 {
		return behavior.MapInfo{}, false
	}
	return behavior.MapInfo{ID: 1, Width: 12, Height: 12}, true
}

type testAssetStore struct {
	b    []byte
	err  error
	seen string
}

func (s *testAssetStore) ReadWasmAsset(ns, version string) ([]byte, error) {
	s.seen = ns + "/" + version
	if s.err != nil {
		return nil, s.err
	}
	return bytes.Clone(s.b), nil
}
func TestPinnedAssetReaderAndVersion(t *testing.T) {
	code := runtimeStateGuest()
	spec := Spec{Namespace: "s1", ProviderID: "s1.test", StateVersion: 1, AssetVersion: "v1", MemoryPages: 2}
	store := &testAssetStore{b: code}
	h, err := Load(context.Background(), spec, store)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if store.seen != "s1/v1" {
		t.Fatalf("unexpected asset selection %q", store.seen)
	}
	store.err = errors.New("blocked")
	if _, err := Load(context.Background(), spec, store); err == nil {
		t.Fatal("asset read failure ignored")
	}
	store.err = nil
	store.b = code[:3]
	if _, err := Load(context.Background(), spec, store); err == nil {
		t.Fatal("invalid Wasm accepted")
	}
	state, err := h.Save("s1", "scripts/s1.test.wasm")
	if err != nil {
		t.Fatal(err)
	}
	spec.StateVersion = 2
	next, err := Open(context.Background(), spec, code)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err := next.Load("s1", "scripts/s1.test.wasm", state); err == nil {
		t.Fatal("incompatible state version accepted")
	}
}
func TestWASIAndUnknownImportsDenied(t *testing.T) {
	for _, ns := range []string{"wasi_snapshot_preview1", "foreign"} {
		var b wasmtest.Builder
		i := wasmtest.I32
		b.Memory(1, 2)
		b.Import(ns, "fd_write", []byte{i, i}, []byte{i})
		b.Export("memory", wasmtest.KindMemory, 0)
		b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
		b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
		for _, name := range []string{"rgo_export", "rgo_import"} {
			b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
		}
		h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "s1.test", MemoryPages: 2}, b.Bytes())
		if err == nil {
			h.Close()
			t.Fatalf("foreign import accepted: %s", ns)
		}
		if !strings.Contains(err.Error(), ns) {
			t.Fatalf("foreign import rejected for wrong reason: %v", err)
		}
	}
}

func TestGuestReadScopeBoundsAndOptionalFacets(t *testing.T) {
	h := c0V3Open(t, c0V3Guest("rimworld", QueryFacetPawns, 0, 1, 1, c0V3Capacity))
	defer h.Close()
	p, err := h.OnDue(behavior.DueContext{Tick: 32, MapID: 1, View: noPawnFacet{tick: 32}, Reason: behavior.DueInterval})
	if err == nil || len(p.Commands) != 0 {
		t.Fatalf("missing pawn facet accepted: %v %+v", err, p)
	}
}
func TestFuelNestedIndirectAndEarlyBranchesDeterministic(t *testing.T) {
	for _, budget := range []uint64{1, 1 << 20} {
		var costs []uint64
		for range 2 {
			h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "s1.test", StateVersion: 1, MemoryPages: 2}, runtimeStateGuest())
			if err != nil {
				t.Fatal(err)
			}
			h.opts.Fuel = budget
			_, err = h.OnDue(behavior.DueContext{Tick: 7, MapID: 0, View: c0SelectedReadView{}, Reason: behavior.DueInterval})
			if (err != nil) != (budget == 1) {
				t.Fatalf("fuel outcome: %v", err)
			}
			costs = append(costs, uint64(h.LastFuelUsed()))
			h.Close()
		}
		if costs[0] == 0 || costs[0] != costs[1] {
			t.Fatalf("fuel was not deterministic: %v", costs)
		}
	}
}
func TestGuestReceivesCommandResultEventReason(t *testing.T) {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	read := b.Import("rimworld", "event_batch", []byte{i, i}, []byte{i})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpI32Const, 0x80, 0x08, wasmtest.OpCall, byte(read), wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	for _, name := range []string{"rgo_export", "rgo_import"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "s1.test", MemoryPages: 2}, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	p, err := h.OnEvents(w9View{tick: 8, count: 20}, nil, []behavior.Event{{Kind: behavior.CommandResult, Tick: 8, Sequence: 123, Map: 1, Receipt: &behavior.CommandReceiptFacts{Request: 12, Reason: "fuel_exhausted"}}})
	if err != nil || len(p.Commands) != 0 {
		t.Fatalf("receipt callback: %v / %+v", err, p)
	}
	wire, ok := h.mods[0].inst.Memory().Read(0, 1024)
	if !ok || !bytes.HasPrefix(wire, []byte("RGOE")) || !bytes.Contains(wire, []byte("fuel_exhausted")) {
		t.Fatal("receipt reason not delivered")
	}
}

func TestNativeDueMapZeroAndCrossMapIsolation(t *testing.T) {
	for _, m := range []uint32{0, 1} {
		wire, err := encodeCommandBatchV2([]behavior.Command{{Kind: command.SetWorkPriority, Map: m, MapSet: true, Pawn: 1, Request: 9, Work: command.WorkHaul, Count: 1}})
		if err != nil {
			t.Fatal(err)
		}
		h, err := Open(context.Background(), atomicCallbackSpec(true), largeNativeBatchGuest(wire, false))
		if err != nil {
			t.Fatal(err)
		}
		p, err := h.OnDue(behavior.DueContext{Tick: 63, MapID: 0, View: w9View{tick: 63, count: 20}, Reason: behavior.DueInterval})
		h.Close()
		if m == 0 {
			if err != nil || len(p.Commands) != 1 || p.Commands[0].Map != 0 {
				t.Fatalf("home map: %v %+v", err, p)
			}
		} else if err == nil || len(p.Commands) != 0 {
			t.Fatalf("foreign map accepted: %v %+v", err, p)
		}
	}
}
