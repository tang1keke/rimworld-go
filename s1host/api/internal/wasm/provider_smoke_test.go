// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"fmt"
	"testing"

	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/pkg/behavior"
)

type c0SelectedReadView struct{ behavior.ReadView }

func (c0SelectedReadView) Tick() uint64                  { return 12000 }
func (c0SelectedReadView) PawnIDs(mapID uint32) []uint64 { return nil }
func (c0SelectedReadView) Pawn(mapID uint32, id uint64) (behavior.Pawn, bool) {
	return behavior.Pawn{}, false
}

// Signed LEB i32.const operands; the test must emit real pointers above 127.
func c0Const(n int64) []byte {
	out := []byte{wasmtest.OpI32Const}
	for {
		b := byte(n & 0x7f)
		n >>= 7
		if (n == 0 && b&0x40 == 0) || (n == -1 && b&0x40 != 0) {
			return append(out, b)
		}
		out = append(out, b|0x80)
	}
}

func (c0SelectedReadView) Map(id uint32) (behavior.MapInfo, bool) {
	if id != 0 {
		return behavior.MapInfo{}, false
	}
	return behavior.MapInfo{ID: 0, Width: 32, Height: 32}, true
}

// The fixture links the exact six typed rimworld imports. All its calls are
// dispatched on Silva's rewritten fuel/stack-bounded runtime, not fuel_v1.
func selectedMiniGuest() []byte {
	var b wasmtest.Builder
	b.Memory(1, 2)
	i := wasmtest.I32
	sig := []byte{i, i}
	for _, name := range []string{
		"context_batch", "query_batch", "emit_batch", "event_batch", "state_read", "state_write",
	} {
		b.Import("rimworld", name, sig, []byte{i})
	}
	b.Data(0, []byte{0xa1, 0x00, 0x01, 0x00}) // 4-byte opaque state stub
	// 0 commands: the native game command gate still owns final authorization.
	b.Data(1024, []byte{'R', 'G', 'O', 'C', 0, 0, 0, 0})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc,
		b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	// Exercise all four tick-scoped imports, not merely module linking.
	// The other two state imports execute on save-copy/fresh load below.
	var run []byte
	for j, pair := range [][2]int64{{2048, 64}, {256, 256}, {1024, 8}, {512, 64}} {
		run = append(run, c0Const(pair[0])...)
		run = append(run, c0Const(pair[1])...)
		run = append(run, wasmtest.OpCall, byte(j), wasmtest.OpDrop)
	}
	run = append(run, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc,
		b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	// Save and load use the selected provider's CBOR blob import window.
	b.Export("rgo_export", wasmtest.KindFunc,
		b.Func(nil, []byte{i}, nil,
			wasmtest.OpI32Const, 0, wasmtest.OpI32Const, 4,
			wasmtest.OpCall, 5, wasmtest.OpDrop,
			wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_import", wasmtest.KindFunc,
		b.Func(nil, []byte{i}, nil,
			wasmtest.OpI32Const, 0, wasmtest.OpI32Const, 32,
			wasmtest.OpCall, 4, wasmtest.OpDrop,
			wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	return b.Bytes()
}

func TestSelectedProviderSingleSilvaRuntimeSixImportsAndCopyState(t *testing.T) {
	code := selectedMiniGuest()
	spec := Spec{Namespace: "s1", ProviderID: "s1.colony_ai", StateVersion: 1,
		FuelPerCall: 1000000, MemoryPages: 2}
	for _, eng := range []Engine{Compiler, Interpreter} {
		t.Run(fmt.Sprint(eng), func(t *testing.T) {
			makeHost := func() *Host {
				h := newRuntimeHost([]Plugin{{ID: "s1", Files: []File{{Path: "scripts/s1.colony_ai.wasm", Wasm: code}}}},
					Options{Engine: eng}, spec)
				t.Cleanup(func() { _ = h.Close() })
				if len(h.unsent) > 0 {
					t.Fatalf("silva host loader refused selected module: %+v", h.unsent)
				}
				return h
			}
			h := makeHost()
			saved, err := h.Save("s1", "scripts/s1.colony_ai.wasm")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(saved[blobHeader:], []byte{0xa1, 0, 1, 0}) {
				t.Fatalf("opaque CBOR bytes changed: %x", saved)
			}
			p, err := h.OnDue(behavior.DueContext{Tick: 12000, MapID: 0, View: c0SelectedReadView{}})
			if err != nil || len(p.Commands) != 0 {
				t.Fatalf("selected due: %+v %v", p, err)
			}
			before := h.Stats()
			state, err := h.Save("s1", "scripts/s1.colony_ai.wasm")
			if err != nil {
				t.Fatal(err)
			}
			if after := h.Stats(); fmt.Sprint(before) != fmt.Sprint(after) {
				t.Fatalf("save mutated live execution stats: before %+v after %+v", before, after)
			}
			fresh := makeHost()
			if err := fresh.Load("s1", "scripts/s1.colony_ai.wasm", state); err != nil {
				t.Fatal(err)
			}
			got, err := fresh.Save("s1", "scripts/s1.colony_ai.wasm")
			if err != nil || !bytes.Equal(got, state) {
				t.Fatalf("fresh VM state mismatch: %x vs %x error=%v", got, state, err)
			}
			if _, err := fresh.OnDue(behavior.DueContext{Tick: 12000, MapID: 0, View: c0SelectedReadView{}}); err != nil {
				t.Fatalf("loaded guest cannot run: %v", err)
			}
		})
	}
}
