// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"testing"
)

func TestS1ReadRoomsLeavesTheMapAsItWas(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 5, Width: 48, Height: 48})
	g.Step(120)
	g.ensureRooms()
	x, y := g.landingSpot()
	for i := range 5 {
		for _, c := range [][2]int{{x + i, y}, {x + i, y + 4}, {x, y + i}, {x + 4, y + i}} {
			g.BuildNow("wall", "wood", "south", c[0], c[1])
		}
	}
	if !g.roomDirty {
		t.Fatal("the walls left the rooms clean")
	}
	before, grid, roofs := g.StateHash(), slices.Clone(g.roomGrid), slices.Clone(g.roofs)
	var rooms, inside int
	S1ReadRooms(g, func() {
		if g.roomDirty {
			t.Error("the rooms are not up to date")
		}
		S1ReadRooms(g, func() { rooms, inside = len(g.rooms), g.roomAt(x+2, y+2) })
	})
	if g.StateHash() != before || !g.roomDirty || !slices.Equal(g.roomGrid, grid) || !slices.Equal(g.roofs, roofs) {
		t.Fatal("reading the rooms changed the map")
	}
	twin := NewColony(Config{Seed: 5, Width: 48, Height: 48})
	twin.Step(120)
	twin.ensureRooms()
	for i := range 5 {
		for _, c := range [][2]int{{x + i, y}, {x + i, y + 4}, {x, y + i}, {x + 4, y + i}} {
			twin.BuildNow("wall", "wood", "south", c[0], c[1])
		}
	}
	g.ensureRooms()
	if len(g.rooms) != rooms || g.roomAt(x+2, y+2) != inside || inside < 0 {
		t.Fatalf("read %d rooms and room %d inside, the rebuild has %d and %d", rooms, inside, len(g.rooms), g.roomAt(x+2, y+2))
	}
	g.Step(200)
	twin.Step(200)
	if g.StateHash() != twin.StateHash() {
		t.Fatal("the game went another way after the read")
	}
}
