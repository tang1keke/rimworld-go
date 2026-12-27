// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package herd

import (
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

func TestDetailedAutoSlaughterOverlappingCaps(t *testing.T) {
	f := newFake()
	h := New(f, &Settings{})
	day := uint64(clock.TicksPerDay)
	for i := range 3 {
		f.add(entity.EntityID(10+i), animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - uint64(60-i)*day}}, i, 0)
	}
	f.add(13, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - 55*day}, Reproduction: animal.Reproduction{Pregnant: 1}}, 4, 0)
	f.add(14, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - day}}, 5, 0)
	f.add(15, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - day}}, 6, 0)
	h.Auto.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: 4, X: 2, Y: -1, X2: -1, Y2: -1})
	if n := h.Auto.Check(); n != 2 {
		t.Fatalf("total and male caps marked %d, want 2", n)
	}
	for id, want := range map[entity.EntityID]bool{10: true, 11: true, 12: false, 13: false, 14: false, 15: false} {
		if got := f.animals[id].Designated; got != want {
			t.Errorf("goat %d designated=%v, want %v", id, got, want)
		}
	}
	if n := h.Auto.Check(); n != 0 {
		t.Fatalf("recheck designated %d additional animals", n)
	}
	f.now += day
	if n := h.Auto.Check(); n != 0 {
		t.Fatalf("next day's cap check repeated %d designations", n)
	}
}

func TestDetailedAutoSlaughterYoungSexCapsAndProtections(t *testing.T) {
	f := newFake()
	h := New(f, &Settings{})
	day := uint64(clock.TicksPerDay)
	for i := range 2 {
		f.add(entity.EntityID(20+i), animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - uint64(3-i)*day}}, i, 0)
		f.add(entity.EntityID(22+i), animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - uint64(3-i)*day}}, i+2, 0)
	}
	cmd := command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: -1, X: -1, Y: -1, X2: 1, Y2: 1}
	h.Auto.Apply(cmd)
	if n := h.Auto.Check(); n != 2 {
		t.Fatalf("young male/female caps marked %d, want 2", n)
	}
	for id, want := range map[entity.EntityID]bool{20: true, 21: false, 22: true, 23: false} {
		if got := f.animals[id].Designated; got != want {
			t.Errorf("young goat %d designated=%v, want %v", id, got, want)
		}
	}

	g := newFake()
	h = New(g, &Settings{})
	g.add(30, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: g.now - 40*day}, Reproduction: animal.Reproduction{Pregnant: 1}}, 0, 0)
	g.add(31, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: g.now - 35*day}, Handling: animal.Handling{Bond: 8}}, 1, 0)
	g.add(32, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: g.now - 30*day}}, 2, 0)
	cmd = command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: -1, X: -1, Y: 0, X2: -1, Y2: -1}
	h.Auto.Apply(cmd)
	if n := h.Auto.Check(); n != 1 || g.animals[30].Designated || g.animals[31].Designated || !g.animals[32].Designated {
		t.Fatalf("protected pregnant/bonded animals culled: %d %+v", n, g.animals)
	}
	cmd.Enabled, cmd.Queue = true, true
	h.Auto.Apply(cmd)
	if n := h.Auto.Check(); n != 2 || !g.animals[30].Designated || !g.animals[31].Designated {
		t.Fatalf("explicit allowances did not apply: %d %+v", n, g.animals)
	}
	cmd.Count, cmd.Y = -1, -1
	h.Auto.Apply(cmd)
	if caps, ok := h.Auto.s.Caps["goat"]; !ok || !caps.Detailed || !caps.AllowPregnant || !caps.AllowBonded || caps.Total != -1 || caps.Males != -1 || caps.Females != -1 || caps.YoungMales != -1 || caps.YoungFemales != -1 {
		t.Fatalf("unlimited detailed settings lost: %+v", h.Auto.s.Caps)
	}
	if n := h.Auto.Check(); n != 0 {
		t.Fatalf("unlimited detailed settings marked %d animals", n)
	}
	h.Auto.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "goat", X: -1, Y: -1, X2: -1})
	if len(h.Auto.s.Caps) != 0 {
		t.Fatalf("explicit reset did not remove the policy: %+v", h.Auto.s.Caps)
	}
}

// Category limits take precedence over total limits, so an older animal
// from an uncapped category stays unmarked if category culls suffice.
// original tuning: animal ages and cap values are independent test fixtures.
func TestDetailedAutoSlaughterOverlappingCapsDoNotOverCull(t *testing.T) {
	f := newFake()
	h := New(f, &Settings{})
	day := uint64(clock.TicksPerDay)
	f.add(10, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - 80*day}}, 0, 0)
	f.add(11, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - 70*day}}, 1, 0)
	f.add(12, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - 50*day}}, 2, 0)
	f.add(13, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - 40*day}}, 3, 0)
	h.Auto.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: 3, X: 0, Y: -1, X2: -1, Y2: -1})
	if got := h.Auto.Check(); got != 2 {
		t.Fatalf("redundant designations: got %d, want 2", got)
	}
	for id, want := range map[entity.EntityID]bool{10: false, 11: false, 12: true, 13: true} {
		if got := f.animals[id].Designated; got != want {
			t.Errorf("goat %d designated=%v, want %v", id, got, want)
		}
	}
	f.now += day
	if got := h.Auto.Check(); got != 0 {
		t.Fatalf("next-day check designated %d additional animals", got)
	}
}

// An unfulfilled category limit and a total limit must each consume
// remaining eligible candidates only once.
// original tuning: ages and cap values exercise an overlapping constraint.
func TestDetailedAutoSlaughterCategoryThenTotalOldest(t *testing.T) {
	f := newFake()
	h := New(f, &Settings{})
	day := uint64(clock.TicksPerDay)
	f.add(10, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - 80*day}}, 0, 0)
	f.add(11, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: true, Born: f.now - 70*day}}, 1, 0)
	f.add(12, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - 50*day}}, 2, 0)
	f.add(13, animal.State{Identity: animal.Identity{Species: animal.Goat, Tame: true, Born: f.now - 40*day}}, 3, 0)
	h.Auto.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: 1, X: 1, Y: -1, X2: -1, Y2: -1})
	if got := h.Auto.Check(); got != 3 {
		t.Fatalf("category then total designated %d, want 3", got)
	}
	for id, want := range map[entity.EntityID]bool{10: true, 11: true, 12: true, 13: false} {
		if got := f.animals[id].Designated; got != want {
			t.Errorf("goat %d designated=%v, want %v", id, got, want)
		}
	}
}

// The smallest valid cull set has enough animals to satisfy every
// independent category surplus and any remaining total surplus.
// original tuning: this is a small exhaustive combination of fake herd sizes.
func TestDetailedAutoSlaughterMinimumDesignations(t *testing.T) {
	surplus := func(count, limit int) int {
		if limit < 0 || count <= limit {
			return 0
		}
		return count - limit
	}
	day := uint64(clock.TicksPerDay)
	for mask := 0; mask < 16; mask++ {
		for packed := 0; packed < 81; packed++ {
			var cap [4]int
			x := packed
			for i := range cap {
				cap[i] = x%3 - 1
				x /= 3
			}
			for totalCap := -1; totalCap <= 3; totalCap++ {
				f := newFake()
				h := New(f, &Settings{})
				var counts [4]int
				for category := range counts {
					if mask&(1<<category) == 0 {
						continue
					}
					counts[category]++
					born := f.now - 90*day
					if category >= 2 {
						born = f.now - day
					}
					f.add(entity.EntityID(10+category), animal.State{
						Identity: animal.Identity{Species: animal.Goat, Tame: true, Female: category%2 == 1, Born: born},
					}, category, 0)
				}
				h.Auto.Apply(command.Command{
					Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1,
					Count: totalCap, X: cap[0], Y: cap[1], X2: cap[2], Y2: cap[3],
				})
				want := 0
				for i, n := range counts {
					want += surplus(n, cap[i])
				}
				if n := surplus(counts[0]+counts[1]+counts[2]+counts[3], totalCap); n > want {
					want = n
				}
				if got := h.Auto.Check(); got != want {
					t.Fatalf("mask=%04b caps=%v total=%d designated=%d, minimum=%d", mask, cap, totalCap, got, want)
				}
			}
		}
	}
}
