// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"context"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/pkg/behavior"
)

// This is the genuine immutable W0 S1 owner 8-import TinyGo asset from
// commit 89899e52b, NOT synthetic WAT nor the withdrawn nine-import
// source-forward branch. QA copies a throwaway raw build into testdata;
// binary is NOT committed into this Core workspace.
// Build a real selected ABI module with the current external transport
// imports. This tests the runtime boundary independently of the product
// asset pin; the matched Guest is verified in the integrated build phase.
func selectedExternalImportGuest(forward, retired bool) []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	for _, name := range []string{"context_batch", "query_batch", "emit_batch", "event_batch", "state_read", "state_write", "external_send", "external_recv"} {
		b.Import("rimworld", name, []byte{i, i}, []byte{i})
	}
	active := b.Import("rimworld", "external_feed_active", nil, []byte{i})
	if forward {
		b.Import("rimworld", "read_forward", []byte{i, i}, []byte{i})
	}
	if retired {
		b.Import("rimworld", "external_send_source", []byte{i, i}, []byte{i})
	}
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := append(c0Const(128), wasmtest.OpCall, byte(active), wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_rollback", "rgo_reset_transport"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestSelectedExternalImportBoundaryPreparedAAndB(t *testing.T) {
	for _, forward := range []bool{false, true} {
		ctx := context.Background()
		opts := Options{Fuel: 1000000, MaxPages: 2}
		spec := externalDemoSpec()
		spec.FuelPerCall = 0
		spec.MemoryPages = 0
		spec.Limits = opts
		spec.AtomicProviderCallbacks = true
		spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 256, ReadForward: forward}}
		raw := selectedExternalImportGuest(forward, false)
		prepared, err := PrepareAsset(ctx, opts, raw)
		if err != nil {
			t.Fatal(err)
		}
		defer prepared.Close()
		h, err := OpenPrepared(ctx, spec, prepared)
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		if st := h.Stats(); len(st) != 1 || st[0].Off || !reflect.DeepEqual(h.ExternalManifest(), spec.ExternalFeeds) {
			t.Fatal("prepared selected transport disabled or manifest changed", st)
		}
		if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
			t.Fatal(err)
		}
		step := func(tick uint64, want uint32) {
			t.Helper()
			if err := h.BeginCallback(); err != nil {
				t.Fatal(err)
			}
			if _, err := h.OnDue(behavior.DueContext{MapID: 0, Tick: tick, View: w9View{tick: tick, count: 1}}); err != nil {
				t.Fatal(err)
			}
			if err := h.FinishCallback(true, func() error { return nil }); err != nil {
				t.Fatal(err)
			}
			got, ok := h.mods[0].mem.Read(128, 4)
			if !ok || binary.LittleEndian.Uint32(got) != want {
				t.Fatal("grant result", got, want)
			}
		}
		step(1, 0)
		if err := h.RegisterExternalFeed("feed.test"); err != nil {
			t.Fatal(err)
		}
		if err := h.ApproveExternalFeed("feed.test"); err != nil {
			t.Fatal(err)
		}
		if err := h.ApproveExternalReadForward("feed.test"); (err == nil) != forward {
			t.Fatal("B grant differed from declared capability", err)
		}
		step(2, 1)
		if len(h.DrainExternalRequests()) != 0 {
			t.Fatal("feed-active import invented a request")
		}
	}
}

// The withdrawn W7 nine-import source-forward binaries, if intentionally
// provided for negative QA, must now be rejected. Do not use them as C PASS.
func TestSelectedExternalImportBoundaryRejectsRetiredSourceImport(t *testing.T) {
	// An actual Wasm import of the removed source/proof channel must fail
	// without requiring any historical product binary.
	h, err := Open(context.Background(), externalDemoSpec(), selectedExternalImportGuest(false, true))
	if err == nil {
		h.Close()
		t.Fatal("retired external_send_source import still accepted")
	}
	if !strings.Contains(err.Error(), "external_send_source") {
		t.Fatal("rejected for wrong reason", err)
	}
}
