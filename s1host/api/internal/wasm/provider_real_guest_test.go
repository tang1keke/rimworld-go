// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"

	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// fm01StateGuest is a deterministic, metered Wasm fixture, not a pinned
// production policy binary. It makes an actual Native FM01 query every due
// call and persists its successful-read count through the public state ABI.
func fm01StateGuest(t *testing.T) []byte {
	t.Helper()
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(20, 20)
	query := b.Import("rimworld", "query_batch", []byte{i, i}, []byte{i})
	read := b.Import("rimworld", "state_read", []byte{i, i}, []byte{i})
	write := b.Import("rimworld", "state_write", []byte{i, i}, []byte{i})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	family, ok := modapi.ObservationFieldFamily(modapi.ObservationFacetSummary, "Map.ID")
	if !ok {
		t.Fatal("Native map family missing")
	}
	q := modapi.ObservationQueryRequest{MapID: 0, Budget: 1, Reads: []modapi.FacetFamilies{{Facet: modapi.ObservationFacetSummary, Families: family}}}
	var req [128]byte
	n, err := modapi.EncodeObservationQueryRequest(req[:], q)
	if err != nil || n%4 != 0 {
		t.Fatal("FM01 fixture request", n, err)
	}
	const requestPtr = 4096
	const statePtr = 64
	// query_batch overwrites the request buffer with its reply. Rewrite the
	// exact encoded request on every actual call, without a second source.
	var run []byte
	for offset := 0; offset < n; offset += 4 {
		run = append(run, c0Const(int64(requestPtr+offset))...)
		run = append(run, c0Const(int64(int32(binary.LittleEndian.Uint32(req[offset:offset+4]))))...)
		run = append(run, wasmtest.OpI32Store, 2, 0)
	}
	run = append(run, c0Const(requestPtr)...)
	run = append(run, c0Const(int64(maxQueryBytes))...)
	run = append(run, wasmtest.OpCall, byte(query))
	run = append(run, c0Const(int64(modapi.ObservationQueryReplyHeader+1))...)
	run = append(run, wasmtest.OpI32LtS, wasmtest.OpIf, wasmtest.Empty, wasmtest.OpI32Const, 1, wasmtest.OpReturn, wasmtest.OpEnd)
	run = append(run, c0Const(statePtr)...)
	run = append(run, c0Const(statePtr)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Const, 1, wasmtest.OpI32Add, wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, fn := range []struct {
		name  string
		index uint32
	}{{"rgo_export", write}, {"rgo_import", read}} {
		body := append(c0Const(statePtr), c0Const(4)...)
		body = append(body, wasmtest.OpCall, byte(fn.index), wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
		b.Export(fn.name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, body...))
	}
	return b.Bytes()
}

func fm01SavedReadCount(t *testing.T, blob []byte) uint32 {
	t.Helper()
	if len(blob) != blobHeader+4 {
		t.Fatal("unexpected Native query state envelope", len(blob))
	}
	return binary.LittleEndian.Uint32(blob[blobHeader:])
}

func TestMeteredFM01GuestNativeReadTickAndFreshState(t *testing.T) {
	code := fm01StateGuest(t)
	spec := Spec{Namespace: "s1", ProviderID: "s1.colony_ai", StateVersion: 1, FuelPerCall: 1 << 29, MemoryPages: 20, Cadences: []behavior.Cadence{{Name: "hourly", Scope: behavior.ScopeMap, Interval: 2500}}}
	open := func() *Host {
		h, err := Open(context.Background(), spec, code)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = h.Close() })
		return h
	}
	h := open()
	s0, err := h.Save("s1", "scripts/s1.colony_ai.wasm")
	if err != nil || fm01SavedReadCount(t, s0) != 0 {
		t.Fatal("initial metered state", err)
	}
	fresh := open()
	if err := fresh.Load("s1", "scripts/s1.colony_ai.wasm", s0); err != nil {
		t.Fatal(err)
	}
	s1, err := fresh.Save("s1", "scripts/s1.colony_ai.wasm")
	if err != nil || !bytes.Equal(s0, s1) {
		t.Fatal("fresh VM initial state differs", err)
	}
	g := game.NewColony(game.Config{Seed: 121, Width: 64, Height: 64})
	runner, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	v := runner.ReadView()
	before := g.StateHash()
	p, err := h.OnDue(behavior.DueContext{Tick: v.Tick(), MapID: 0, Reason: behavior.DueInterval, Cadence: "hourly", View: v})
	if err != nil || len(p.Commands) != 0 || g.StateHash() != before {
		t.Fatal("metered Native due changed simulation or failed", p, err)
	}
	after, err := h.Save("s1", "scripts/s1.colony_ai.wasm")
	if err != nil || fm01SavedReadCount(t, after) != 1 {
		t.Fatal("actual Native read not retained", err)
	}
	again := open()
	if err = again.Load("s1", "scripts/s1.colony_ai.wasm", after); err != nil {
		t.Fatal(err)
	}
	b, err := again.Save("s1", "scripts/s1.colony_ai.wasm")
	if err != nil || !bytes.Equal(after, b) {
		t.Fatal("post-due fresh state differs", err)
	}
}
