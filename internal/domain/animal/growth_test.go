// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import (
	"testing"

	"rimworld-go/internal/domain/sim/clock"
)

// live runs n ticks of a at food f after now, as the game does: the clock
// moves on, then the animal misses growth.
func live(a *State, now, n uint64, f int) uint64 {
	for range n {
		now++
		a.LoseGrowth(f, now)
	}
	return now
}

// wiki: Animals (FOOD-3): growth halves when hungry, quarters when
// ravenously hungry and stops when starving.
func TestGrowthFollowsHunger(t *testing.T) {
	t.Parallel()
	const start, days = uint64(100 * clock.TicksPerDay), 8
	for _, tc := range []struct{ food, grown int }{
		{Full, 8}, {ProductFedFood, 8}, {ProductFedFood - 1, 4}, {ProductFedFood / 2, 4},
		{ProductFedFood/2 - 1, 2}, {1, 2}, {0, 0},
	} {
		a := State{Identity: Identity{Species: Goat, Born: BornAt(start, 0)}}
		now := live(&a, start, days*clock.TicksPerDay, tc.food)
		if got := a.GrowthDays(now); got != tc.grown {
			t.Errorf("food %d: grew %d days, want %d", tc.food, got, tc.grown)
		}
		if got := AgeDays(a.Born, now, a.Species); got != days {
			t.Errorf("food %d: age %d days, want %d", tc.food, got, days)
		}
	}
}

func TestGrowthLossStopsAtAdulthood(t *testing.T) {
	t.Parallel()
	const now = uint64(100 * clock.TicksPerDay)
	adult := uint64(LifeOf(Goat).AdultDays) * clock.TicksPerDay
	grown := State{Identity: Identity{Species: Goat, Born: BornAt(now, adult)}}
	if live(&grown, now-1, 500, 0); grown.GrowthLost != 0 || !grown.Grown(now) {
		t.Fatalf("an animal on its first adult tick lost growth: %d", grown.GrowthLost)
	}
	short := State{Identity: Identity{Species: Goat, Born: BornAt(now, adult-1)}}
	end := live(&short, now-1, 500, 0)
	if short.Grown(end) {
		t.Fatal("a starving animal matured")
	}
	end = live(&short, end, 2, Full)
	lost := short.GrowthLost
	if !short.Grown(end) {
		t.Fatal("food did not finish growth")
	}
	if live(&short, end, 500, 0); short.GrowthLost != lost {
		t.Fatal("a grown animal lost growth")
	}
}

// A birth older than the clock is wrapped below tick 0, and tick 0 itself
// is an adult of unknown age.
func TestGrowthAtTheEdgesOfBirth(t *testing.T) {
	t.Parallel()
	old := State{Identity: Identity{Species: Goat, Born: BornAt(10, 5*clock.TicksPerDay)}}
	now := live(&old, 10, 3*clock.TicksPerDay, 0)
	if g, a := old.GrowthDays(now), AgeDays(old.Born, now, Goat); g != 5 || a != 8 {
		t.Errorf("wrapped birth: grown %d days, age %d, want 5 and 8", g, a)
	}
	for _, start := range []uint64{0, 1, 5000} {
		born := State{Identity: Identity{Species: Goat, Born: BornAt(start, 0)}}
		born.LoseGrowth(0, start)
		if born.GrowthLost != 0 {
			t.Errorf("born at %d: lost growth before living a tick", start)
		}
		now := live(&born, start, 3*clock.TicksPerDay, 0)
		if g := born.GrowthDays(now); g != 0 {
			t.Errorf("born at %d: a starved newborn is grown %d days", start, g)
		}
	}
	legacy := State{Identity: Identity{Species: Goat}}
	if live(&legacy, 5000, 100, 0); legacy.GrowthLost != 0 || !legacy.Grown(5100) {
		t.Errorf("an adult of unknown age changed: %+v", legacy.Identity)
	}
}
