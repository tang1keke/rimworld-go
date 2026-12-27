// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

import "testing"

func TestPawnDownedByRaidIsStableBehaviorEvent(t *testing.T) {
	e := PawnDownedByRaid{
		Metadata: Meta{Tick: 7, Sequence: 2, Map: 1},
		PawnID:   11,
		RaiderID: 22,
		X:        9,
		Y:        4,
	}
	if e.Kind() != KindPawnDownedByRaid {
		t.Fatalf("kind=%q", e.Kind())
	}
	if !ValidKind(KindPawnDownedByRaid) {
		t.Fatal("pawn.downed_by_raid is not in the stable event API")
	}
	if got := e.Meta(); got != e.Metadata {
		t.Fatalf("metadata=%+v", got)
	}
}
