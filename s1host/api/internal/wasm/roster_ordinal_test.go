// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"bytes"

	"slices"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
)

// Exercise the real Game's PawnReadView (not a fabricated ordinal).
// Native RosterIDs places colony pawns before visible raiders, which is not
// generally increasing by EntityID when a raider arrives before a recruit.
func TestRealNativeGameNonMonotonicRosterSaveRestore(t *testing.T) {
	g := game.New(game.Config{Seed: 43, Width: 80, Height: 50})
	a, err := g.SpawnNamedPawn(15, 10, "A")
	if err != nil {
		t.Fatal(err)
	}
	g.RaidArmed(item.Rifle)
	b, err := g.SpawnNamedPawn(18, 10, "B")
	if err != nil {
		t.Fatal(err)
	}
	// Align derived room/map caches with a normal saved native tick.
	g.Step(1)
	runner, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	ids := runner.ReadView().(interface{ PawnIDs(uint32) []uint64 }).PawnIDs(0)
	t.Logf("native real Game roster A=%d B=%d ids=%v", a, b, ids)
	if !slices.Contains(ids, uint64(a)) || !slices.Contains(ids, uint64(b)) {
		t.Fatal("missing actual native colony pawns")
	}
	if slices.IsSorted(ids) {
		t.Fatal("expected actual nonmonotonic roster order; raider was hidden or absent")
	}
	var saved bytes.Buffer
	if err := g.Save(&saved, "nonmonotonic"); err != nil {
		t.Fatal(err)
	}
	loaded, r, _, err := loadWithModules(g, saved)
	if err != nil {
		t.Fatal(err)
	}
	after := r.ReadView().(interface{ PawnIDs(uint32) []uint64 }).PawnIDs(0)
	if !slices.Equal(ids, after) {
		t.Fatalf("native roster changed through real SaveRestore: %v -> %v", ids, after)
	}
	if aHash, bHash := g.StateHash(), loaded.StateHash(); aHash != bHash {
		t.Fatalf("real Game StateHash mismatch on load %x %x", aHash, bHash)
	}
}
