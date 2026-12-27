// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"bytes"
	"context"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"testing"
)

// Existing s1 module identity is retained rather than re-registering an
// extra guest module. It has an unrelated neighbor provider deliberately.
type replacedNative struct{ id string }

func (p replacedNative) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: p.id, StateVersion: 2, EveryTicks: 500000,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
}
func (p replacedNative) Propose(_ behavior.ReadView, _ []byte) (behavior.Proposal, error) {
	return behavior.Proposal{}, nil
}

func TestReplaceSelectedNativeProviderAndRawStateSaveLoad(t *testing.T) {
	spec := Spec{Namespace: "s1", ProviderID: "s1.work", StateVersion: 2, MemoryPages: 2, EveryTicks: 1, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	newHost := func() *Host {
		h, err := Open(context.Background(), spec, runtimeStateGuest())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { h.Close() })
		return h
	}
	h := newHost()
	original := []modapi.Module{{ID: "s1", Version: 17, Name: "trusted-s1", Providers: []modapi.Provider{replacedNative{"s1.work"}, replacedNative{"s1.living"}}}}
	selected, err := ReplaceInSelection(original, h)
	if err != nil {
		t.Fatal(err)
	}
	if selected[0].Version != 17 || selected[0].Providers[0] != modapi.Provider(h) || selected[0].Providers[1].Manifest().ID != "s1.living" || original[0].Providers[0].Manifest().ID != "s1.work" {
		t.Fatal("selected identity changed")
	}
	g, r, err := newColonyWithModules(game.Config{Seed: 21, Width: 40, Height: 30}, selected...)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	if len(r.Failures()) != 0 {
		t.Fatal(r.Failures())
	}
	state, err := h.Save("s1", "scripts/s1.work.wasm")
	if err != nil {
		t.Fatal(err)
	}
	next := newHost()
	if err := next.Load("s1", "scripts/s1.work.wasm", state); err != nil {
		t.Fatal(err)
	}
	copied, err := next.Save("s1", "scripts/s1.work.wasm")
	if err != nil || !bytes.Equal(state, copied) {
		t.Fatalf("guest state changed: %v", err)
	}
	duplicate := original[0]
	duplicate.Providers = append(append([]modapi.Provider(nil), duplicate.Providers...), replacedNative{"s1.work"})
	if _, err := ReplaceInSelection([]modapi.Module{duplicate}, h); err == nil {
		t.Fatal("duplicate provider accepted")
	}
	if _, err := ReplaceInSelection([]modapi.Module{{ID: "s1", Version: 17}}, h); err == nil {
		t.Fatal("missing provider accepted")
	}
}
