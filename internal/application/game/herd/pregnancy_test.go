// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package herd

import (
	"testing"

	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/sim/entity"
)

// Only the host roles used by advancePregnancy are overridden. Calls to
// any other role fail, so a committed birth cannot silently be lost.
type pregnancyHost struct {
	LifeHost
	roll, rolls, notices, births int
}

func (h *pregnancyHost) Roll(n int) int                                 { h.rolls++; return min(h.roll, n-1) }
func (h *pregnancyHost) Position(entity.EntityID) (pathing.Point, bool) { return pathing.Point{}, true }
func (h *pregnancyHost) Message(int, int, string, ...any)               { h.notices++ }
func (h *pregnancyHost) BirthSpot(int, int) (int, int, bool)            { h.births++; return 0, 0, false }

func TestPregnancyLossOnlyUnderPersistentRisk(t *testing.T) {
	t.Parallel()
	const id entity.EntityID = 7
	now := uint64(miscarriageEvery*2) - uint64(id)
	for _, tc := range []struct {
		name                       string
		change                     func(*animal.State)
		roll, wantRoll, wantNotice int
		lost                       bool
	}{
		{"healthy", func(a *animal.State) {}, 0, 0, 0, false},
		{"recent hunger", func(a *animal.State) { a.Food = 0; a.Starving = now - 1 }, 0, 0, 0, false},
		{"recovered", func(a *animal.State) { a.Starving = now - animal.StarveEvery }, 0, 0, 0, false},
		{"starved", func(a *animal.State) { a.Food = 0; a.Starving = now - animal.StarveEvery }, 0, 1, 1, true},
		{"injured", func(a *animal.State) { a.Injury = animal.DefOf(a.Species).MaxHP - 1 }, 0, 1, 1, true},
		{"roll survives", func(a *animal.State) { a.Injury = animal.DefOf(a.Species).MaxHP - 1 }, 1, 1, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &pregnancyHost{roll: tc.roll}
			l := Life{H: h}
			a := animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true}, Vitals: animal.Vitals{Food: animal.Full}, Reproduction: animal.Reproduction{Pregnant: now + 10000}}
			tc.change(&a)
			l.advancePregnancy(id, &a, now)
			if (a.Pregnant == 0) != tc.lost || h.rolls != tc.wantRoll || h.notices != tc.wantNotice || h.births != 0 {
				t.Fatalf("mother %+v host %+v", a, h)
			}
		})
	}
}
func TestCommittedLitterSurvivesPregnancyRisk(t *testing.T) {
	t.Parallel()
	const id entity.EntityID = 7
	now := uint64(miscarriageEvery*2) - uint64(id)
	h := &pregnancyHost{}
	l := Life{H: h}
	a := animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true}, Vitals: animal.Vitals{Food: 0, Starving: 1}, Reproduction: animal.Reproduction{Pregnant: now - 1, Mated: 2}}
	l.advancePregnancy(id, &a, now)
	if a.Mated != 2 || a.Pregnant != now-1 || h.rolls != 0 || h.notices != 0 || h.births != 1 {
		t.Fatalf("committed litter %+v host %+v", a, h)
	}
}

// original tuning: one staggered risk interval, with a surviving roll.
func TestPregnancyRiskUsesScheduledChecks(t *testing.T) {
	t.Parallel()
	const id entity.EntityID = 7
	h := &pregnancyHost{roll: 1}
	l := Life{H: h}
	start := uint64(miscarriageEvery*2) - uint64(id)
	a := animal.State{
		Identity:     animal.Identity{Species: animal.Goat, Tame: true},
		Vitals:       animal.Vitals{Food: animal.Full, Injury: animal.DefOf(animal.Goat).MaxHP - 1},
		Reproduction: animal.Reproduction{Pregnant: start + 3*miscarriageEvery},
	}
	due := a.Pregnant
	for now := start - 1; now < start+miscarriageEvery; now++ {
		l.advancePregnancy(id, &a, now)
		if a.Pregnant != due || h.notices != 0 || h.births != 0 {
			t.Fatalf("risk changed a surviving pregnancy at tick %d: %+v", now, a)
		}
	}
	if h.rolls != 1 {
		t.Fatalf("got %d risk rolls in one interval, want 1", h.rolls)
	}
}

// A mother starving when her litter falls due stays at risk: the paused
// due tick must not skip the scheduled loss checks.
func TestStarvedMotherAtDueTickStillRisksLoss(t *testing.T) {
	t.Parallel()
	const id entity.EntityID = 7
	due := uint64(miscarriageEvery*2) - uint64(id) - 5
	h := &pregnancyHost{}
	l := Life{H: h}
	a := animal.State{
		Identity:     animal.Identity{Species: animal.Goat, Tame: true},
		Vitals:       animal.Vitals{Food: 0, Starving: due - animal.StarveEvery},
		Reproduction: animal.Reproduction{Pregnant: due},
	}
	for now := due; now < due+miscarriageEvery && a.Pregnant != 0; now++ {
		l.advancePregnancy(id, &a, now)
	}
	if a.Pregnant != 0 || h.rolls != 1 || h.notices != 1 || h.births != 0 {
		t.Fatalf("starved at due tick: mother %+v host %+v", a, h)
	}
}
