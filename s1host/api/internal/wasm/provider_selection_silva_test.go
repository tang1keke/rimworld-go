// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"context"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

type w8OriginalTrustedProvider struct{ id string }

func (n w8OriginalTrustedProvider) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: n.id, StateVersion: 1, EveryTicks: 500000,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
}

// The old native provider remains valid as a normal low-frequency source.
func (n w8OriginalTrustedProvider) Propose(_ behavior.ReadView, _ []byte) (behavior.Proposal, error) {
	return behavior.Proposal{}, nil
}

// The selected module is not an extra "s1" registration. The same one
// Silva VM replaces exactly one existing provider with its own manifest;
// neighbors, module identity and the original caller's slice remain intact.
func TestSilvaSelectedProviderPreservesNativeModuleAndRejectsDuplicateSelection(t *testing.T) {
	spec := Spec{Namespace: "s1", ProviderID: "s1.work", StateVersion: 1,
		FuelPerCall: 1000000, MemoryPages: 2,
		EveryTicks:   500000,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	open := func() *Host {
		t.Helper()
		h, err := Open(context.Background(), spec, selectedMiniGuest())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = h.Close() })
		return h
	}
	original := []modapi.Module{{ID: "s1", Name: "trusted-s1", Version: 17, Game: []string{"0.1"},
		Providers: []modapi.Provider{w8OriginalTrustedProvider{"s1.work"}, w8OriginalTrustedProvider{"s1.living"}}}}
	h := open()
	selected, err := ReplaceInSelection(original, h)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 1 || selected[0].ID != "s1" || selected[0].Version != 17 ||
		len(selected[0].Providers) != 2 || selected[0].Providers[0] != modapi.Provider(h) ||
		selected[0].Providers[1].Manifest().ID != "s1.living" {
		t.Fatalf("selected one runtime broke native module identity: %+v", selected)
	}
	if _, ok := original[0].Providers[0].(*Host); ok {
		t.Fatal("native source selection was mutated in place")
	}
	for name, mods := range map[string][]modapi.Module{
		"missing_trusted_provider": {{ID: "s1", Name: "trusted-s1", Version: 17}},
		"wrong_module":             {{ID: "foreign", Version: 17, Providers: original[0].Providers}},
		"duplicate_provider": {{ID: "s1", Version: 17, Providers: []modapi.Provider{
			w8OriginalTrustedProvider{"s1.work"}, w8OriginalTrustedProvider{"s1.living"}, w8OriginalTrustedProvider{"s1.work"}}}},
		"duplicate_selected_module": {original[0], original[0]},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := ReplaceInSelection(mods, h); err == nil || len(got) != 0 {
				t.Fatalf("untrusted auto-selection accepted %+v", got)
			}
		})
	}
	g, r, err := newColonyWithModules(game.Config{Seed: 179, Width: 40, Height: 30}, selected...)
	if err != nil {
		t.Fatalf("selected native Game: %v", err)
	}
	g.Step(2)
	if f := r.Failures(); len(f) != 0 {
		t.Fatalf("selected native runner rejected: %+v", f)
	}
	before := g.StateHash()
	var saved bytes.Buffer
	if err := g.Save(&saved, "selected-silva"); err != nil {
		t.Fatal(err)
	}
	fresh := open()
	reopen, err := ReplaceInSelection(original, fresh)
	if err != nil {
		t.Fatal(err)
	}
	loaded, rr, _, err := loadWithModules(g, saved, reopen...)
	if err != nil {
		t.Fatalf("fresh selected Game: %v", err)
	}
	if loaded.StateHash() != before {
		t.Fatalf("same selected module changed native Core StateHash %x vs %x", before, loaded.StateHash())
	}
	for i := range 20 {
		g.Step(1)
		loaded.Step(1)
		if g.StateHash() != loaded.StateHash() {
			t.Fatalf("trusted module replay differs at tick +%d", i)
		}
	}
	if len(rr.Failures()) != 0 {
		t.Fatalf("fresh native selected provider failures: %+v", rr.Failures())
	}
	if err := fresh.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ReplaceInSelection(original, fresh); err == nil {
		t.Fatal("closed Wasm VM accepted as trusted selection")
	}
}
