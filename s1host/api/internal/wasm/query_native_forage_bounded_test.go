// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"rimworld-go/api/internal/coreview"
	"rimworld-go/pkg/behavior"
	"testing"
)

func TestWave6BoundedNativeForageRankAndExactTruncation(t *testing.T) {
	native := []behavior.ForageCandidate{
		{ID: 3, X: 12, Y: 10, Harvestable: true, Visible: true, Reachable: true, HomeReachable: true, NutritionPerUnit: 400, ReachablePawns: []uint64{1}},
		{ID: 1, X: 11, Y: 10, Harvestable: true, Visible: true, Reachable: true, HomeReachable: true, NutritionPerUnit: 400, ReachablePawns: []uint64{1}},
		{ID: 2, X: 11, Y: 10, Harvestable: true, Visible: true, Reachable: true, HomeReachable: true, NutritionPerUnit: 400, ReachablePawns: []uint64{1}},
		{ID: 4, X: 10, Y: 10, Harvestable: true, Visible: true, Reachable: true, HomeReachable: true, NutritionPerUnit: 400, ReachablePawns: []uint64{1}, Designated: true},
		{ID: 5, X: 10, Y: 10, Harvestable: true, Visible: true, Reachable: true, HomeReachable: false, NutritionPerUnit: 400, ReachablePawns: []uint64{1}},
		{ID: 6, X: 10, Y: 10, Harvestable: true, Visible: true, Reachable: true, HomeReachable: true, NutritionPerUnit: 400},
	}
	got, all := coreview.BoundedOpportunities(native, behavior.HomeAnchor{X: 10, Y: 10}, 2)
	if all != 3 || len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatalf("bounded native opportunity proof total=%d rows=%+v", all, got)
	}
	if len(native) != 6 || native[0].ID != 3 {
		t.Fatal("source mutated")
	}
	full, n := coreview.BoundedOpportunities(native, behavior.HomeAnchor{X: 10, Y: 10}, 64)
	if n != 3 || len(full) != 3 || full[2].ID != 3 {
		t.Fatalf("full verified opportunity count wrong %d %+v", n, full)
	}
}
