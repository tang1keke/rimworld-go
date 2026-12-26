// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package worldpawn

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/entity"
)

// drugHost is a colony whose stashed creatures are all alive and mothballed;
// it counts the drug hours. Anything else asked of it panics.
type drugHost struct {
	Host
	owner  map[entity.EntityID]Owner
	asleep entity.EntityID
	ticked []entity.EntityID
}

func (h *drugHost) Stashed() []entity.EntityID                  { return []entity.EntityID{1, 2, 3, 4} }
func (h *drugHost) OwnerOf(id entity.EntityID) Owner            { return h.owner[id] }
func (h *drugHost) Pod(entity.EntityID) bool                    { return false }
func (h *drugHost) Asleep(id entity.EntityID) bool              { return id == h.asleep }
func (h *drugHost) Prepare()                                    {}
func (h *drugHost) Vital(entity.EntityID) (health.Record, bool) { return health.Record{}, true }
func (h *drugHost) TickDrugs(id entity.EntityID, _ uint64)      { h.ticked = append(h.ticked, id) }

// TestDrugHourOwners: the drug hour runs for a caravan member and a mothballed
// pawn, not for a sleeper in stasis, a beast or one that left the planet.
func TestDrugHourOwners(t *testing.T) {
	t.Parallel()
	h := &drugHost{owner: map[entity.EntityID]Owner{1: World, 2: World, 3: Road, 4: Nobody}, asleep: 2}
	m := Mothballed{1: true, 2: true}
	Step(h, &m, 1)
	if slices.Sort(h.ticked); !slices.Equal(h.ticked, []entity.EntityID{1, 3}) {
		t.Fatalf("drug hours for %v, want 1 (mothballed) and 3 (on the road)", h.ticked)
	}
}
