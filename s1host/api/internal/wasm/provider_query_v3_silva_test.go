// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"

	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
)

const c0V3RequestPtr = 256
const c0V3Capacity = 65536

// An actual Silva guest imports query_batch. Its linear memory, not direct
// calls to query_v3.go, carries each typed RGOQ v3 packet and response.
func c0V3Guest(importModule string, facet, cursor, limit, mapID uint32, capacity int) []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(2, 2)
	b.Import(importModule, "query_batch", []byte{i, i}, []byte{i})
	req := make([]byte, 24)
	binary.LittleEndian.PutUint32(req[:4], mapID)
	binary.LittleEndian.PutUint32(req[4:8], QueryVersionFacets)
	binary.LittleEndian.PutUint32(req[8:12], facet)
	binary.LittleEndian.PutUint32(req[12:16], cursor)
	binary.LittleEndian.PutUint32(req[16:20], limit)
	b.Data(c0V3RequestPtr, req)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	var run []byte
	run = append(run, c0Const(c0V3RequestPtr)...)
	run = append(run, c0Const(int64(capacity))...)
	run = append(run, wasmtest.OpCall, 0, wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	b.Export("rgo_export", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_import", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	return b.Bytes()
}
func c0V3Open(t *testing.T, wasm []byte) *Host {
	t.Helper()
	h, e := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "v3.test", StateVersion: 1, MemoryPages: 2, FuelPerCall: 1 << 28}, wasm)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}
func c0V3Response(t *testing.T, h *Host) (count, total, next uint32, raw []byte) {
	t.Helper()
	hdr, ok := h.mods[0].mem.Read(c0V3RequestPtr, queryV3Header)
	if !ok || string(hdr[:4]) != "RGOQ" || get32(hdr[4:8]) != QueryVersionFacets {
		t.Fatalf("no true RGOQv3 response: %x", hdr)
	}
	n := get32(hdr[36:40])
	buf, ok := h.mods[0].mem.Read(c0V3RequestPtr+queryV3Header, n)
	if !ok {
		t.Fatal("response overflowed linear memory")
	}
	return get32(hdr[32:36]), get32(hdr[24:28]), get32(hdr[28:32]), bytes.Clone(buf)
}
func TestSilvaSelectedGuestNativeQueryV3InvalidRequestsFailClosed(t *testing.T) {
	g := game.New(game.Config{Seed: 378, Width: 32, Height: 32})
	if _, e := g.SpawnNamedPawn(8, 8, "V3"); e != nil {
		t.Fatal(e)
	}
	r, e := attachModules(g)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name                        string
		facet, cursor, limit, mapID uint32
		capacity                    int
	}{
		{"unknown_facet", 0xffffffff, 0, 2, 0, c0V3Capacity},
		{"out_of_roster_cursor", QueryFacetPawns, 90, 2, 0, c0V3Capacity},
		{"out_of_scope_map", QueryFacetPawns, 0, 2, 2, c0V3Capacity},
		{"oversize_page_limit", QueryFacetPawns, 0, queryV3Limit + 1, 0, c0V3Capacity},
		{"short_response_capacity", QueryFacetPawns, 0, 2, 0, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := c0V3Open(t, c0V3Guest("rimworld", tc.facet, tc.cursor, tc.limit, tc.mapID, tc.capacity))
			before := g.StateHash()
			p, err := h.OnDue(behavior.DueContext{Tick: r.ReadView().Tick(), MapID: 0, View: r.ReadView()})
			if err == nil || len(p.Commands) != 0 {
				t.Fatalf("invalid query accepted: %+v %v", p, err)
			}
			if !h.Stats()[0].Off {
				t.Fatal("rejected import must disable only this guest")
			}
			if g.StateHash() != before {
				t.Fatal("negative query changed authoritative Game")
			}
		})
	}
}
func TestSilvaSelectedProviderRejectsForeignImportNamespace(t *testing.T) {
	for _, s := range []string{"wasi_snapshot_preview1", "env", "another_module"} {
		_, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "strict-import", StateVersion: 1}, c0V3Guest(s, QueryFacetPawns, 0, 2, 0, c0V3Capacity))
		if err == nil || !strings.Contains(err.Error(), "rimworld") {
			t.Fatalf("foreign module %s was accepted: %v", s, err)
		}
	}
}

var _ behavior.ReadView
