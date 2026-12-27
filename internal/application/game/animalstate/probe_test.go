// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animalstate

import (
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/sim/component"
	"rimworld-go/internal/domain/sim/entity"
)

// TestRegistryProbe: a probe set through the registry counts N after N
// Ref calls, a whole walk counts Len, and nil removes it.
func TestRegistryProbe(t *testing.T) {
	if !component.Probing {
		t.Skip("store probes count only in -race builds (component.Probing)")
	}
	r := New()
	for id := entity.EntityID(1); id <= 6; id++ {
		r.Set(id, animal.State{Identity: animal.Identity{Species: animal.Deer}})
	}
	p := new(component.Probe)
	r.SetProbe(p)
	const n = 9
	for i := range n {
		r.Ref(entity.EntityID(i%8 + 1)) // hits and misses
	}
	if got := p.Visits(); got != n {
		t.Fatalf("after %d Ref: visits = %d", n, got)
	}
	r.AnyLive(func(entity.EntityID, *animal.Live) bool { return false })
	if got := p.Visits(); got != n+6 {
		t.Fatalf("after a whole AnyLive: visits = %d, want %d", got, n+6)
	}
	r.SetProbe(nil)
	r.Ref(1)
	if got := p.Visits(); got != n+6 {
		t.Fatalf("removed probe still counts: %d", got)
	}
}
