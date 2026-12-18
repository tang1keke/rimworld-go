// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scenario

import (
	"testing"
)

const crowdW, crowdH = 120, 120

var testCrowd = Crowd{Stacks: 300, Plants: 200}

func TestBuildCrowdedCounts(t *testing.T) {
	plain, pn, err := Build(1, crowdW, crowdH, MinColonists)
	if err != nil {
		t.Fatal(err)
	}
	g, n, err := BuildCrowded(1, crowdW, crowdH, MinColonists, testCrowd)
	if err != nil {
		t.Fatal(err)
	}
	if n.Stacks != pn.Stacks+testCrowd.Stacks {
		t.Errorf("Counts.Stacks = %d, want %d", n.Stacks, pn.Stacks+testCrowd.Stacks)
	}
	if got := len(g.World().Items) - len(plain.World().Items); got != testCrowd.Stacks {
		t.Errorf("items added = %d, want %d", got, testCrowd.Stacks)
	}
	if got := len(g.World().Plants) - len(plain.World().Plants); got != testCrowd.Plants {
		t.Errorf("plants added = %d, want %d", got, testCrowd.Plants)
	}
}

func TestBuildCrowdedDeterministic(t *testing.T) {
	hash := func() uint64 {
		g, _, err := BuildCrowded(1, crowdW, crowdH, MinColonists, testCrowd)
		if err != nil {
			t.Fatal(err)
		}
		g.Step(10)
		return g.StateHash()
	}
	if a, b := hash(), hash(); a != b {
		t.Fatalf("same args, hashes %x and %x", a, b)
	}
}

func TestBuildCrowdedZeroIsBuild(t *testing.T) {
	plain, _, err := Build(1, crowdW, crowdH, MinColonists)
	if err != nil {
		t.Fatal(err)
	}
	crowded, _, err := BuildCrowded(1, crowdW, crowdH, MinColonists, Crowd{})
	if err != nil {
		t.Fatal(err)
	}
	plain.Step(10)
	crowded.Step(10)
	if a, b := plain.StateHash(), crowded.StateHash(); a != b {
		t.Fatalf("Crowd{} hash %x, Build hash %x", b, a)
	}
}

func TestBuildCrowdedErrors(t *testing.T) {
	cases := []struct {
		name  string
		w, h  int
		cols  int
		crowd Crowd
	}{
		{"negative stacks", crowdW, crowdH, MinColonists, Crowd{Stacks: -1}},
		{"negative plants", crowdW, crowdH, MinColonists, Crowd{Plants: -1}},
		{"too many stacks", crowdW, crowdH, MinColonists, Crowd{Stacks: crowdW * crowdH}},
		{"too many plants", crowdW, crowdH, MinColonists, Crowd{Plants: crowdW * crowdH}},
		{"bad colonists", crowdW, crowdH, 0, Crowd{Stacks: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if g, _, err := BuildCrowded(1, c.w, c.h, c.cols, c.crowd); err == nil || g != nil {
				t.Fatalf("got game %v, err %v; want an error", g != nil, err)
			}
		})
	}
}

// TestBuildCrowdedIdle: the crowd stacks are forbidden from the first tick,
// so after 300 ticks every one still lies where it was placed.
func TestBuildCrowdedIdle(t *testing.T) {
	g, _, err := BuildCrowded(1, crowdW, crowdH, MinColonists, testCrowd)
	if err != nil {
		t.Fatal(err)
	}
	site := siteRect(crowdW/2, crowdH/2)
	type spot struct{ x, y int }
	before := map[uint64]spot{}
	for _, it := range g.World().Items {
		if !site.contains(it.X, it.Y) {
			before[uint64(it.ID)] = spot{it.X, it.Y}
		}
	}
	if len(before) != testCrowd.Stacks {
		t.Fatalf("crowd stacks outside the site = %d, want %d", len(before), testCrowd.Stacks)
	}
	g.Step(300)
	seen := 0
	for _, it := range g.World().Items {
		want, ok := before[uint64(it.ID)]
		if !ok {
			continue
		}
		seen++
		if (spot{it.X, it.Y}) != want || it.Carried || !it.Forbidden {
			t.Fatalf("crowd stack %d moved or was released: %+v, placed at %v", it.ID, it, want)
		}
	}
	if seen != len(before) {
		t.Fatalf("%d of %d crowd stacks left", len(before)-seen, len(before))
	}
}
