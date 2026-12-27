// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/sim/entity"
)

// scanCounter is the fake host that counts the roster scans the foe index
// replaces.
type scanCounter struct {
	*fakeHost
	animalScans, nearScans int
}

func (c *scanCounter) AnimalIDs() []entity.EntityID {
	c.animalScans++
	return c.fakeHost.AnimalIDs()
}

func (c *scanCounter) Near(x, y, r int, who Who, buf []Seen) []Seen {
	c.nearScans++
	return c.fakeHost.Near(x, y, r, who, buf)
}

// fakeFoes lists the raiders and the animals in cand (the foe
// candidates), in list order.
type fakeFoes struct {
	f    *fakeHost
	cand map[entity.EntityID]bool
}

func (o fakeFoes) FoeIDs() []entity.EntityID {
	var out []entity.EntityID
	for _, id := range o.f.animalIDs {
		if o.cand[id] {
			out = append(out, id)
		}
	}
	return out
}

// TestFoesReplaceRosterScans (C6): with Roles.Foes set, Threatened never
// ranges AnimalIDs (AutoEngage stays on Near, the creature grid), and both
// answer as the scans do; nil keeps the scans.
func TestFoesReplaceRosterScans(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		a    animal.State
		want bool
	}{
		{"calm", animal.State{Identity: animal.Identity{Species: animal.Deer}}, false},
		{"manhunter", animal.State{Identity: animal.Identity{Species: animal.Deer}, Threat: animal.Threat{Manhunter: 5000}}, true},
		{"tame manhunter", animal.State{Identity: animal.Identity{Species: animal.Deer, Tame: true}, Threat: animal.Threat{Manhunter: 5000}}, true},
		{"mechanoid", animal.State{Identity: animal.Identity{Species: animal.Harrow}}, true},
		{"dormant", animal.State{Identity: animal.Identity{Species: animal.Harrow}, Intent: animal.Intent{Dormant: true}}, false},
	} {
		for _, withFoes := range []bool{false, true} {
			f := newFake(40, 10)
			h := &scanCounter{fakeHost: f}
			r := Roles{MortarAim: f, Power: f, Flight: f, Hunts: f, Breach: f, Field: f, Supply: f, Draft: f}
			if withFoes {
				// candidates: every animal but the calm decoy 4 (callers re-check)
				r.Foes = fakeFoes{f, map[entity.EntityID]bool{3: true}}
			}
			s := New(h, r).Strikes
			f.pawn(1, 2, 5, weapon.Rifle)
			f.drafted[1] = true
			f.beast(4, 11, 5, animal.State{Identity: animal.Identity{Species: animal.Deer}}) // calm and nearer
			f.beast(3, 12, 5, c.a)
			s.AutoEngage(1)
			j := f.jobs[1]
			if c.want && (j.Kind != job.Attack || j.Target != 3) {
				t.Errorf("%s foes=%v: want an attack on 3, got %+v", c.name, withFoes, j)
			}
			if !c.want && j.Kind == job.Attack { // no attack at all, not even on the calm decoy 4
				t.Errorf("%s foes=%v: want no attack, got %+v", c.name, withFoes, j)
			}
			if got := s.Threatened(f.now); got != c.want {
				t.Errorf("%s foes=%v: threat %v, want %v", c.name, withFoes, got, c.want)
			}
			if withFoes && (h.nearScans == 0 || h.animalScans != 0) { // AutoEngage stays on the grid; only Threatened moved
				t.Errorf("%s: with Foes, Near ran %d times (want the grid) and AnimalIDs %d (want 0)", c.name, h.nearScans, h.animalScans)
			}
			if !withFoes && (h.nearScans == 0 || h.animalScans == 0) {
				t.Errorf("%s: without Foes the scans must run (Near %d, AnimalIDs %d)", c.name, h.nearScans, h.animalScans)
			}
		}
	}
}

// TestFoesRaiderEngaged: a standing raider in reach is engaged; Threatened
// sees it without the animal scan.
func TestFoesRaiderEngaged(t *testing.T) {
	t.Parallel()
	f := newFake(40, 10)
	h := &scanCounter{fakeHost: f}
	s := New(h, Roles{MortarAim: f, Power: f, Flight: f, Hunts: f, Breach: f, Field: f, Supply: f, Draft: f,
		Foes: fakeFoes{f, nil}}).Strikes
	f.pawn(1, 2, 5, weapon.Rifle)
	f.drafted[1] = true
	f.raider(7, 10, 5, weapon.Fists)
	s.AutoEngage(1)
	if f.jobs[1].Kind != job.Attack || f.jobs[1].Target != 7 {
		t.Fatalf("raider not engaged: %+v", f.jobs[1])
	}
	if !s.Threatened(f.now) || h.animalScans != 0 {
		t.Fatalf("threat via foes: AnimalIDs %d", h.animalScans)
	}
}
