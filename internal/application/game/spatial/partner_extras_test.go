// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package spatial

import (
	"rimworld-go/internal/domain/sim/entity"
	"slices"
	"testing"
)

func TestPartnerExtrasKeepCellsIndependent(t *testing.T) {
	var p PartnerExtras
	// A dense map of separate stacks, including one target cell with unordered IDs.
	for i := range 1000 {
		p.Add(i, entity.EntityID(10000+i))
	}
	p.Add(12, 5)
	p.Add(12, 3)
	p.Add(12, 8)
	if got := p.Promote(12); got != 3 {
		t.Fatalf("promotion: %d", got)
	}
	if cell, ok := p.Drop(5); !ok || cell != 12 {
		t.Fatalf("drop: %d %v", cell, ok)
	}
	if got := p.On(12); !slices.Equal(got, []entity.EntityID{10012, 8}) {
		t.Fatalf("target cell: %v", got)
	}
	if got := p.On(13); !slices.Equal(got, []entity.EntityID{10013}) {
		t.Fatalf("neighbor changed: %v", got)
	}
	p.Reset()
	if len(p.On(12)) != 0 {
		t.Fatal("stale occupants")
	}
	if _, ok := p.Drop(8); ok {
		t.Fatal("stale reverse index")
	}
	p.Add(900, 8)
	if c, ok := p.Drop(8); !ok || c != 900 {
		t.Fatalf("reused entity: %d %v", c, ok)
	}
}
