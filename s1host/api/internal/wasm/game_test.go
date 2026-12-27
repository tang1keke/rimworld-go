// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"bytes"
	"context"
	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"testing"
)

func runtimeStateGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	read := b.Import("rimworld", "state_read", []byte{i, i}, []byte{i})
	write := b.Import("rimworld", "state_write", []byte{i, i}, []byte{i})
	contextBatch := b.Import("rimworld", "context_batch", []byte{i, i}, []byte{i})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := []byte{wasmtest.OpLocalGet, 2, wasmtest.OpI32Const, byte(callDue), wasmtest.OpI32Eq, wasmtest.OpIf, wasmtest.Empty}
	// DueRestored rebuilds transient scheduling state; it is not another
	// elapsed interval. This guest has no transient schedule to rebuild.
	run = append(run, c0Const(128)...)
	run = append(run, c0Const(512)...)
	run = append(run, wasmtest.OpCall, byte(contextBatch), wasmtest.OpDrop)
	run = append(run, c0Const(128+12)...)
	run = append(run, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Const, byte(behavior.DueRestored), wasmtest.OpI32Eq, wasmtest.OpIf, wasmtest.Empty,
		wasmtest.OpI32Const, 0, wasmtest.OpReturn, wasmtest.OpEnd, wasmtest.OpEnd)
	run = append(run, wasmtest.OpI32Const, 0, wasmtest.OpI32Const, 0, wasmtest.OpI32Load, 2, 0, wasmtest.OpI32Const, 1, wasmtest.OpI32Add, wasmtest.OpI32Store, 2, 0, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, s := range []struct {
		name string
		fn   uint32
	}{{"rgo_export", write}, {"rgo_import", read}} {
		b.Export(s.name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpI32Const, 4, wasmtest.OpCall, byte(s.fn), wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestNativeGameSaveHashAndFreshVM(t *testing.T) {
	b := runtimeStateGuest()
	spec := Spec{Namespace: "guestmod", ProviderID: "guestmod.native", StateVersion: 1, MemoryPages: 2, FuelPerCall: 1000000, EveryTicks: 1, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	makeHost := func() *Host {
		h, err := Open(context.Background(), spec, b)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { h.Close() })
		return h
	}
	h := makeHost()
	g, r, err := newColonyWithModules(game.Config{Seed: 4242, Width: 40, Height: 30}, h.Module())
	if err != nil {
		t.Fatal(err)
	}
	game.UseModState(g, externalW15ModStateSource{h})
	g.Step(4)
	if len(r.Failures()) != 0 {
		t.Fatal("selected callback failed", r.Failures())
	}
	before := g.StateHash()
	var saved bytes.Buffer
	if err := g.Save(&saved, "wasm-native"); err != nil {
		t.Fatal(err)
	}
	fresh := makeHost()
	loaded, rr, _, err := loadWithModules(g, saved, fresh.Module())
	if err != nil {
		t.Fatal(err)
	}
	blobs, notes := game.TakeLoadedModState(loaded)
	if len(notes) != 0 || len(blobs) != 1 {
		t.Fatal("saved guest missing", notes)
	}
	if err := fresh.Load(blobs[0].Plugin, blobs[0].File, blobs[0].Data); err != nil {
		t.Fatal(err)
	}
	game.UseModState(loaded, externalW15ModStateSource{fresh})
	if loaded.StateHash() != before {
		t.Fatal("Native restore diverged")
	}
	for range 3 {
		g.Step(1)
		loaded.Step(1)
		if g.StateHash() != loaded.StateHash() {
			t.Fatal("native tick hash diverged")
		}
	}
	a, err := h.Save(spec.Namespace, "scripts/"+spec.ProviderID+".wasm")
	if err != nil {
		t.Fatal(err)
	}
	bb, err := fresh.Save(spec.Namespace, "scripts/"+spec.ProviderID+".wasm")
	if err != nil || !bytes.Equal(a, bb) || len(rr.Failures()) != 0 {
		t.Fatal("fresh Guest state or callback diverged", err)
	}
}

func TestNativeGameStepSurvivesFuelExhaustionAndContinues(t *testing.T) {
	b := runtimeStateGuest()
	spec := Spec{Namespace: "guestmod", ProviderID: "guestmod.native", StateVersion: 1, MemoryPages: 2, FuelPerCall: 1000000, EveryTicks: 1, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	h, err := Open(context.Background(), spec, b)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	g, r, err := newColonyWithModules(game.Config{Seed: 6, Width: 40, Height: 30}, h.Module())
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1)
	if len(r.Failures()) != 0 || h.Stats()[0].Off {
		t.Fatal("initial selected callback failed")
	}
	start := g.Tick()
	h.opts.Fuel = 1
	g.Step(1)
	if !h.Stats()[0].Off || len(r.Failures()) == 0 {
		t.Fatal("native scheduler did not report exhausted selected callback")
	}
	h.opts.Fuel = 1000000
	g.Step(4)
	if g.Tick() != start+5 {
		t.Fatal("native game stopped after controlled fuel trap")
	}
	blob, err := h.SaveOff(spec.Namespace, "scripts/"+spec.ProviderID+".wasm")
	if err != nil || !IsOffBlob(blob) {
		t.Fatal("disabled state not persisted", err)
	}
}

func TestNativeTwoMapsSiteCloseAndReload(t *testing.T) {
	b := runtimeStateGuest()

	spec := Spec{Namespace: "guestmod", ProviderID: "guestmod.native", StateVersion: 1, MemoryPages: 2, FuelPerCall: 1000000, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	spec.Cadences = []behavior.Cadence{{Name: "bothmaps", Scope: behavior.ScopeMap, Interval: 1}}
	h, err := Open(context.Background(), spec, b)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	g, r, err := newColonyWithModules(game.Config{Seed: 100, Width: 40, Height: 30}, h.Module())
	if err != nil {
		t.Fatal(err)
	}
	game.UseModState(g, externalW15ModStateSource{h})
	site, ok := game.DevOpenMap(g, -1)
	if !ok {
		t.Fatal("failed to open second native site map")
	}
	g.Step(2)
	if f := r.Failures(); len(f) != 0 {
		t.Fatalf("second-map provider failure: %+v", f)
	}
	r.Enqueue(behavior.Command{Kind: command.AbandonMap, Target: uint64(site), Map: uint32(site), MapSet: true})
	g.Step(1)
	if facet.MapOpen(g, site) {
		t.Fatal("abandoned site remains open")
	}
	if f := r.Failures(); len(f) != 0 {
		t.Fatalf("post-close provider failure: %+v", f)
	}
	var buf bytes.Buffer
	before := g.StateHash()
	if err := g.Save(&buf, "two-map-close"); err != nil {
		t.Fatal(err)
	}
	h2, err := Open(context.Background(), spec, b)
	if err != nil {
		t.Fatal(err)
	}
	defer h2.Close()
	again, _, _, err := loadWithModules(g, buf, h2.Module())
	if err != nil {
		t.Fatal(err)
	}
	blobs, notes := game.TakeLoadedModState(again)
	if len(blobs) != 1 || len(notes) != 0 {
		t.Fatal("saved map guest missing", notes)
	}
	if err := h2.Load(blobs[0].Plugin, blobs[0].File, blobs[0].Data); err != nil {
		t.Fatal(err)
	}
	game.UseModState(again, externalW15ModStateSource{h2})
	if got := again.StateHash(); got != before {
		t.Fatalf("closed-map reload StateHash %x vs %x", got, before)
	}
	g.Step(2)
	again.Step(2)
	if a, b := g.StateHash(), again.StateHash(); a != b {
		t.Fatalf("site-close save resumed differently: %x vs %x", a, b)
	}
}
