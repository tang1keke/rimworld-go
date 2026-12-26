// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"testing"

	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/terrain"
)

// Creatures standing where a blocking building goes up step out of it.

// foundOnlyAt fails unless spatial queries find id at its cell, off
// (oldX, oldY), on ground it can walk.
func foundOnlyAt(t *testing.T, g *Game, id entity.EntityID, oldX, oldY int) Position {
	t.Helper()
	p := g.posOf(id)
	if p == (Position{X: oldX, Y: oldY}) || !g.queryFor(id).Walkable(p.X, p.Y) {
		t.Fatalf("%d is at %+v: still in the building or on ground it can't walk", id, p)
	}
	at := func(x, y int) (ids []entity.EntityID) {
		g.within(x, y, 0, ckAll, func(id entity.EntityID, _ Position) { ids = append(ids, id) })
		return ids
	}
	if !slices.Contains(at(p.X, p.Y), id) || slices.Contains(at(oldX, oldY), id) {
		t.Fatalf("queries at the new cell %+v find %v, at the old one %v", p, at(p.X, p.Y), at(oldX, oldY))
	}
	return p
}

// A colonist builds a wall over a cow too hurt to walk off: it is moved
// beside the wall and, back on its feet, walks away.
func TestWallCompletionMovesAnimalOut(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 24, Height: 14})
	bareGround(g)
	bob := builder(t, g, 4, 6)
	for k := work.Type(0); k < work.NumTypes; k++ {
		g.setPriority(bob, k, 0)
	}
	g.setPriority(bob, work.Construct, 1)
	g.setPriority(bob, work.Haul, 1)
	g.SpawnStack(item.Wood, 20, 5, 6)
	cow := tameAt(t, g, "cow", "Bess", 10, 6)
	bruiseDown(t, g, cow)
	applyNow(g, command.Command{Kind: command.DesignateWall, X: 10, Y: 6})
	for i := 0; g.grid.Walkable(10, 6); i++ {
		if i == 5000 {
			t.Fatal("the wall was never built")
		}
		g.SetNeeds(bob, needs.Full, needs.Full)
		g.Step(1)
	}
	p := foundOnlyAt(t, g, cow, 10, 6)
	if max(p.X-10, 10-p.X, p.Y-6, 6-p.Y) != 1 {
		t.Fatalf("moved to %+v, want a neighbour of the wall", p)
	}

	setAnimal(g, cow, func(a *animal.State) { a.Injury, a.Downed = 0, false })
	a := animalOf(g, cow)
	g.animalGoTo(cow, &a, 18, 6)
	g.animals.Set(cow, a)
	if n := len(a.Path); n == 0 || a.Path[n-1].X != 18 || a.Path[n-1].Y != 6 {
		t.Fatalf("no path away from the wall: %+v", a.Path)
	}
	g.Step(600)
	if q := g.posOf(cow); q == p {
		t.Fatalf("the cow never left %+v", q)
	}
}

// Two walls finished in one tick push a creature two cells, more than the
// creature index's one-tile slack: queries still find it.
func TestEjectedTwiceInATickIsFound(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 24, Height: 20})
	bareGround(g)
	ada, err := g.SpawnNamedPawn(16, 6, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	dog := tameAt(t, g, "husky", "Rex", 16, 6)
	g.within(16, 6, 0, ckAll, func(entity.EntityID, Position) {}) // the index is built this tick
	for y := 6; y < 10; y++ {
		buildNow(t, g, construction.Wall, item.Wood, construction.South, 16, y)
		foundOnlyAt(t, g, ada, 16, y)
		foundOnlyAt(t, g, dog, 16, y)
	}
}

// An animal walking when it is pushed out drops its old path: the next
// step of it would cross the building.
func TestEjectedAnimalDropsItsPath(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 24, Height: 14})
	bareGround(g)
	deer, _ := g.SpawnAnimal("deer", 10, 6)
	a := animalOf(g, deer)
	g.animalGoTo(deer, &a, 10, 1) // away from the side it is pushed to
	g.animals.Set(deer, a)
	if len(a.Path) == 0 {
		t.Fatal("no path to drop")
	}
	buildNow(t, g, construction.Wall, item.Wood, construction.South, 10, 6)
	last := foundOnlyAt(t, g, deer, 10, 6)
	for range 1200 {
		g.Step(1)
		p := g.posOf(deer)
		if max(p.X-last.X, last.X-p.X, p.Y-last.Y, last.Y-p.Y) > 1 {
			t.Fatalf("jumped %+v -> %+v", last, p)
		}
		last = p
	}
}

// northbound steps g until walker id is about to step north, and returns
// its cell: what goes up there pushes it south, back along its way.
func northbound(t *testing.T, g *Game, id entity.EntityID) Position {
	t.Helper()
	for range 3000 {
		p, j := g.posOf(id), g.jobs.Ref(id)
		if j.State == job.Goto && j.PathI+1 < len(j.Path) && j.Path[j.PathI].Y < p.Y {
			return p
		}
		g.Step(1)
	}
	t.Fatalf("%d never walked north", id)
	return Position{}
}

// walksOn steps g until done, failing when id moves more than one cell a
// tick or stands on blocked ground.
func walksOn(t *testing.T, g *Game, id entity.EntityID, done func() bool) {
	t.Helper()
	last := g.posOf(id)
	for range 3000 {
		if done() {
			return
		}
		g.Step(1)
		p := g.posOf(id)
		if max(p.X-last.X, last.X-p.X, p.Y-last.Y, last.Y-p.Y) > 1 || !g.grid.Walkable(p.X, p.Y) {
			t.Fatalf("%d went %+v -> %+v", id, last, p)
		}
		last = p
	}
	t.Fatalf("%d never got there: at %+v, %+v", id, last, *g.jobs.Ref(id))
}

// A raider moved out of a new wall walks on round it.
func TestEjectedRaiderGoesOn(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 30, Height: 24})
	bareGround(g)
	bob := builder(t, g, 10, 2)
	g.setDraft(bob, true)
	g.raidGroups = append(g.raidGroups, raid.Group{Size: 1})
	raider := spawnRaider(g, 0, 0, item.Club, 10, 20)
	at := northbound(t, g, raider)
	buildNow(t, g, construction.Wall, item.Wood, construction.South, at.X, at.Y)
	foundOnlyAt(t, g, raider, at.X, at.Y)
	walksOn(t, g, raider, func() bool { return g.posOf(raider).Y < at.Y })
}

// A visitor moved out of a new wall walks on round it to where it was going.
func TestEjectedVisitorGoesOn(t *testing.T) {
	t.Parallel()
	g, _, guest, _ := guestScene(t)
	p := g.posOf(guest)
	fillTerrain(g, p.X-2, p.Y-3, p.X+2, p.Y+2, terrain.Soil)
	if !g.startJob(guest, job.Record{Kind: job.Visit, TX: p.X, TY: p.Y - 3, WorkLeft: 600}) {
		t.Fatal("the visitor can't stroll")
	}
	at := northbound(t, g, guest)
	buildNow(t, g, construction.Wall, item.Wood, construction.South, at.X, at.Y)
	foundOnlyAt(t, g, guest, at.X, at.Y)
	walksOn(t, g, guest, func() bool { return g.posOf(guest) == Position{X: p.X, Y: p.Y - 3} })
}

// Every kind of creature on one cell gets out, though moving the first
// drops the creature index the rest were found with.
func TestAllKindsOnOneCellAreEjected(t *testing.T) {
	t.Parallel()
	g, _, guest, _ := guestScene(t)
	fillTerrain(g, 14, 4, 18, 8, terrain.Soil)
	ada, err := g.SpawnNamedPawn(16, 6, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	dog := tameAt(t, g, "husky", "Rex", 16, 6)
	raider := spawnRaiderAt(t, g, 16, 6, 1)
	g.positions.Set(guest, Position{X: 16, Y: 6})
	g.invalidateCreatures()
	buildNow(t, g, construction.Wall, item.Wood, construction.South, 16, 6)
	for _, id := range []entity.EntityID{ada, dog, raider, guest} {
		foundOnlyAt(t, g, id, 16, 6)
	}
}

// Livestock stay in their pen while it has a free cell, whatever the size
// of the building and even in the corner beside the fence.
func TestEjectedLivestockStayInPen(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind         construction.Kind
		stuff        item.Kind
		x, y, ax, ay int
	}{
		{construction.FeedingTrough, item.Wood, 21, 11, 21, 11},
		{construction.SolarPanel, item.Steel, 21, 9, 21, 11},
		{construction.SolarPanel, item.Steel, 21, 8, 22, 9},
		{construction.SolarPanel, item.Steel, 25, 5, 27, 5},
	} {
		g, pen := penWorld(t)
		cow := tameAt(t, g, "cow", "Bess", c.ax, c.ay)
		cells, _, _ := construction.Footprint(c.kind, construction.South, c.x, c.y)
		if !covers(cells, c.ax, c.ay) {
			t.Fatalf("%s at %d,%d does not cover the cow: %v", c.kind, c.x, c.y, cells)
		}
		buildNow(t, g, c.kind, c.stuff, construction.South, c.x, c.y)
		p := foundOnlyAt(t, g, cow, c.ax, c.ay)
		if m, _ := g.homePen(cow, g.animals.Ref(cow).SnapshotRef(), p); m != pen {
			t.Errorf("%s over the cow at %d,%d: pushed out of the pen to %+v", c.kind, c.ax, c.ay, p)
		}
	}
}

// The other ways a cell turns solid: a building moved there, a finished
// piece set down.
func TestMovedAndPlacedBuildingsEjectAnimals(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 24, Height: 14})
	bareGround(g)
	bid := built(t, g, "campfire", "south", 3, 3)
	builder(t, g, 5, 4)
	cow := tameAt(t, g, "cow", "Bess", 10, 6)
	bruiseDown(t, g, cow)
	moveCmd(g, bid, construction.South, 10, 6)
	finishMove(t, g, bid)
	p := foundOnlyAt(t, g, cow, 10, 6)
	if g.placeGenerated(construction.Building{Kind: construction.SmallSculpture, Stuff: item.Wood, X: p.X, Y: p.Y}) == 0 {
		t.Fatal("no sculpture placed")
	}
	foundOnlyAt(t, g, cow, p.X, p.Y)
}

// A bridge taken away can move those on it several cells at once.
func TestCreaturesOffLostBridgeAreFound(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 40, Height: 10})
	bareGround(g)
	fillTerrain(g, 10, 0, 22, 9, terrain.DeepWater)
	bridgeNow(t, g, 16, 5)
	dog := tameAt(t, g, "husky", "Rex", 16, 5)
	raider := spawnRaiderAt(t, g, 16, 5, 1)
	g.within(16, 5, 0, ckAll, func(entity.EntityID, Position) {})
	g.removeBuilding(g.bridgeAt(16, 5))
	foundOnlyAt(t, g, dog, 16, 5)
	foundOnlyAt(t, g, raider, 16, 5)
}

// People pushed out keep off an animal flap, though it is the first cell
// they would step to; a tame dog may take it.
func TestEjectedPeopleKeepOffFlaps(t *testing.T) {
	t.Parallel()
	g, doc, guest, _ := guestScene(t)
	fillTerrain(g, 14, 5, 18, 9, terrain.Soil)
	placeBuilt(t, g, construction.AnimalFlap, construction.South, 16, 8)
	dog := tameAt(t, g, "husky", "Rex", 16, 7)
	g.setVisitorStay(guest, uint64(g.clock.Now()))
	r := g.raiders[guest]
	if !r.Leaving {
		t.Fatal("fixture: a visitor walks as a leaving raider")
	}
	g.positions.Set(doc, Position{X: 16, Y: 7})
	g.positions.Set(guest, Position{X: 16, Y: 7})
	g.invalidateCreatures()
	buildNow(t, g, construction.Wall, item.Wood, construction.South, 16, 7)
	for _, id := range []entity.EntityID{doc, guest} {
		if p := foundOnlyAt(t, g, id, 16, 7); p != (Position{X: 17, Y: 7}) {
			t.Errorf("%d went to %+v, want the open ground beside the wall", id, p)
		}
	}
	if p := foundOnlyAt(t, g, dog, 16, 7); p != (Position{X: 16, Y: 8}) {
		t.Errorf("the dog went to %+v, want the flap", p)
	}
}

// Off a lost bridge everyone looks for ground of their own: the nearest
// cell holds a door, a flap or a fence, open ground is one cell further.
func TestOffLostBridgeToOwnGround(t *testing.T) {
	t.Parallel()
	const colonist, visitor, raider = "colonist", "visitor", "raider"
	for _, c := range []struct {
		kind construction.Kind
		who  string // or a tame animal's species
		on   bool   // may stand on the piece
	}{
		{construction.Door, raider, false},
		{construction.Door, colonist, true},
		{construction.Door, visitor, true},
		{construction.AnimalFlap, colonist, false},
		{construction.AnimalFlap, visitor, false},
		{construction.AnimalFlap, "husky", true},
		{construction.Fence, "cow", false},
		{construction.Fence, colonist, true},
	} {
		t.Run(c.who+" by a "+c.kind.String(), func(t *testing.T) {
			g, doc, guest, _ := guestScene(t)
			fillTerrain(g, 20, 0, 32, 13, terrain.Soil)
			fillTerrain(g, 24, 0, 28, 13, terrain.DeepWater)
			fillTerrain(g, 24, 6, 24, 6, terrain.Soil)
			placeBuilt(t, g, c.kind, construction.South, 24, 6)
			bridgeNow(t, g, 26, 6)
			id := doc
			switch c.who {
			case colonist:
			case visitor:
				id = guest
			case raider:
				id = spawnRaiderAt(t, g, 26, 6, 1)
			default:
				id = tameAt(t, g, c.who, "Rex", 26, 6)
			}
			g.positions.Set(id, Position{X: 26, Y: 6})
			g.invalidateCreatures()
			g.removeBuilding(g.bridgeAt(26, 6))
			p := foundOnlyAt(t, g, id, 26, 6)
			if on := p == (Position{X: 24, Y: 6}); on != c.on || !g.dryWalkable(p.X, p.Y) {
				t.Errorf("went to %+v; may stand on it: %v", p, c.on)
			}
		})
	}
}
