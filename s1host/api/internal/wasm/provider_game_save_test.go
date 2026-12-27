// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"context"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/modstate"
	"rimworld-go/pkg/behavior"
)

const c0GameBlobPath = "scripts/s1.colony_ai.wasm"

type c0GuestSaveSource struct{ h *Host }

func (s c0GuestSaveSource) SaveBlobs() []modstate.Blob {
	var b []byte
	var err error
	if s.h.Stats()[0].Off {
		b, err = s.h.SaveOff("s1", c0GameBlobPath)
	} else {
		b, err = s.h.Save("s1", c0GameBlobPath)
	}
	if err != nil {
		panic(err)
	}
	return []modstate.Blob{{Plugin: "s1", File: c0GameBlobPath, Data: b}}
}
func c0GuestOpen(t *testing.T, code []byte) *Host {
	t.Helper()
	h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "s1.colony_ai", StateVersion: 1, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}, FuelPerCall: 1 << 29, MemoryPages: 20, EveryTicks: 1}, code)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

func TestMeteredFM01GameSaveReloadTickHashAndOff(t *testing.T) {
	guest := fm01StateGuest(t)

	t.Run("running", func(t *testing.T) {
		h := c0GuestOpen(t, guest)
		g, runner, err := newColonyWithModules(game.Config{Seed: 190, Width: 64, Height: 64}, h.Module())
		if err != nil {
			t.Fatal(err)
		}
		game.UseModState(g, c0GuestSaveSource{h})
		g.Step(8)
		if len(runner.Failures()) > 0 {
			t.Fatalf("source native due failed: %+v", runner.Failures())
		}
		before := g.StateHash()
		preStats := h.Stats()
		beforeGuest, e := h.Save("s1", c0GameBlobPath)
		if e != nil || fm01SavedReadCount(t, beforeGuest) == 0 {
			t.Fatal("running Native query state absent", e)
		}
		if preStats[0].Calls == 0 {
			t.Fatal("actual scheduled Native query never ran")
		}
		var buf bytes.Buffer
		if err := g.Save(&buf, "c0-continuity"); err != nil {
			t.Fatal(err)
		}
		if after := g.StateHash(); after != before {
			t.Fatalf("Save mutated game native hash %x -> %x", before, after)
		}
		if got := h.Stats(); got[0].Calls != preStats[0].Calls || got[0].Fuel != preStats[0].Fuel {
			t.Fatalf("save changed live guest calls/fuel %+v -> %+v", preStats, got)
		}
		fresh := c0GuestOpen(t, guest)
		loaded, rr, _, err := loadWithModules(g, buf, fresh.Module())
		if err != nil {
			t.Fatalf("game LoadWithModules: %v", err)
		}
		blobs, notes := game.TakeLoadedModState(loaded)
		if len(notes) > 0 || len(blobs) != 1 || blobs[0].Plugin != "s1" || blobs[0].File != c0GameBlobPath {
			t.Fatalf("missing true saved guest state %+v %+v", blobs, notes)
		}
		if err := fresh.Load("s1", c0GameBlobPath, blobs[0].Data); err != nil {
			t.Fatalf("fresh VM rgo_import: %v", err)
		}
		game.UseModState(loaded, c0GuestSaveSource{fresh})
		if got := loaded.StateHash(); got != before {
			t.Fatalf("native hash immediately after reload %x != %x", got, before)
		}
		for tick := range 25 {
			g.Step(1)
			loaded.Step(1)
			a, b := g.StateHash(), loaded.StateHash()
			if a != b {
				t.Fatalf("tick %d native continuous/reloaded %x != %x", tick, a, b)
			}
		}
		if len(rr.Failures()) > 0 {
			t.Fatalf("loaded native runner failed: %+v", rr.Failures())
		}
		a, e := h.Save("s1", c0GameBlobPath)
		if e != nil {
			t.Fatal(e)
		}
		b, e := fresh.Save("s1", c0GameBlobPath)
		if e != nil || !bytes.Equal(a, b) || fm01SavedReadCount(t, a) <= fm01SavedReadCount(t, beforeGuest) {
			t.Fatal("actual metered query state did not advance equally after reload", e)
		}

	})
	t.Run("off", func(t *testing.T) {
		h := c0GuestOpen(t, guest)
		g, rr, err := newColonyWithModules(game.Config{Seed: 191, Width: 64, Height: 64}, h.Module())
		if err != nil {
			t.Fatal(err)
		}
		g.Step(8) // Normalize the newborn colony before any Save/Load checkpoint.
		// Deliberate deterministic runtime failure AFTER successful init and bind.
		h.opts.Fuel = 2
		v := rr.ReadView()
		if _, err := h.OnDue(behavior.DueContext{Tick: v.Tick(), MapID: 0, Cadence: "hourly", Reason: behavior.DueInterval, View: v}); err == nil {
			t.Fatal("insufficient per-call fuel accepted")
		}
		h.opts.Fuel = 1 << 29
		if s := h.Stats(); !s[0].Off {
			t.Fatalf("guest did not transition OFF: %+v", s)
		}
		game.UseModState(g, c0GuestSaveSource{h})
		before := g.StateHash()
		var out bytes.Buffer
		if err := g.Save(&out, "c0-off"); err != nil {
			t.Fatal(err)
		}
		fresh := c0GuestOpen(t, guest)
		loaded, _, _, err := loadWithModules(g, out, fresh.Module())
		if err != nil {
			t.Fatal(err)
		}
		blobs, notes := game.TakeLoadedModState(loaded)
		if len(notes) != 0 || len(blobs) != 1 || !IsOffBlob(blobs[0].Data) {
			t.Fatalf("wrong OFF marker %+v %+v", blobs, notes)
		}
		if err := fresh.LoadOff("s1", c0GameBlobPath, blobs[0].Data); err != nil {
			t.Fatal(err)
		}
		game.UseModState(loaded, c0GuestSaveSource{fresh})
		if !fresh.Stats()[0].Off {
			t.Fatalf("OFF marker not restored")
		}
		if got := loaded.StateHash(); got != before {
			t.Fatalf("OFF reload hash=%x want=%x", got, before)
		}
		for i := range 25 {
			g.Step(1)
			loaded.Step(1)
			a, b := g.StateHash(), loaded.StateHash()
			if a != b {
				t.Fatalf("OFF guest after load tick %d: %x != %x", i, a, b)
			}
		}

	})
}
