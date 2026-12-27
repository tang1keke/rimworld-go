// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"testing"

	"rimworld-go/internal/application/game/care"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/craft"
	"rimworld-go/internal/application/game/letters"
	"rimworld-go/internal/application/game/recreate"
	"rimworld-go/internal/application/game/sense"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// TestS1AsksLeaveTheGameAlone plays a raided colony twice, once with every
// question asked between the steps: both must stay the same game.
func TestS1AsksLeaveTheGameAlone(t *testing.T) {
	t.Parallel()
	start := func() *Game {
		g := NewColony(Config{Seed: 11, Width: 64, Height: 64})
		x, y := g.landingSpot()
		for i, piece := range []string{"chess table", "horseshoe pin", "pen marker"} {
			px, py, ok := g.combat.Tiles.OpenNear(x-6+6*i, y+5, 5, func(px, py int) bool {
				return g.grid.Walkable(px, py) && g.grid.Walkable(px+1, py) && g.grid.Walkable(px, py+1) && g.grid.Walkable(px+1, py+1)
			})
			if !ok || !g.BuildNow(piece, "wood", "south", px, py) {
				t.Fatalf("no %s", piece)
			}
		}
		g.Step(600)
		g.Raid(3)
		return g
	}
	g, twin := start(), start()
	nobody := func(entity.EntityID, entity.EntityID) bool { return false }
	for range 60 {
		before := g.StateHash()
		ready := craft.S1BillReady(g.craft.Shop, nobody)
		S1ReadPens(g, func() { g.penHerds() })
		S1OpenLetters(g)
		combat.S1ReadStrikes(g.combat.Strikes)
		for _, id := range append(append([]entity.EntityID(nil), g.pawnIDs...), g.raiderIDs...) {
			pos, _ := g.positions.Get(id)
			j, _ := g.jobs.Get(id)
			ready(id, ^work.Mask(0))
			S1MoveSpeed(g, id)
			S1AgeRate(g, id)
			S1BreakKind(g, id)
			S1CoverAt(g, pos.X+1, pos.Y)
			S1QueuesOperation(g, id, body.Operation{Kind: body.Euthanize, Part: body.Torso})
			care.S1FeedingDue(g.care.Feed, id)
			care.S1WaitsForDoctor(g.care.Doctor, id)
			care.S1CaptureWhy(g.care, g.pawnIDs[0], id, true)
			care.S1CaptureWhy(g.care, 0, id, false)
			recreate.S1Choices(recView(g), id)
			sense.S1CanStroll(wanderOf(g), id)
			for _, foe := range g.raiderIDs {
				at, _ := g.positions.Get(foe)
				combat.S1Flight(g.combat.Guard, id, j, pos.X, pos.Y, combat.Seen{ID: foe, X: at.X, Y: at.Y}, false, uint64(g.clock.Now()))
			}
		}
		if g.StateHash() != before {
			t.Fatalf("tick %d: a question changed the game", g.Tick())
		}
		g.Step(7)
		twin.Step(7)
		if g.StateHash() != twin.StateHash() {
			t.Fatalf("tick %d: the asked game went another way", g.Tick())
		}
	}
}

// TestS1OpenLettersAreTheOffersThatCanBeTaken compares the list with what
// accepting does.
func TestS1OpenLettersAreTheOffersThatCanBeTaken(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(g *Game, l *letters.Letter)
		open   bool
	}{
		"here":     {func(*Game, *letters.Letter) {}, true},
		"later":    {func(g *Game, l *letters.Letter) { l.Until = uint64(g.clock.Now()) + 1 }, true},
		"lapsed":   {func(g *Game, l *letters.Letter) { l.Until = uint64(g.clock.Now()) }, false},
		"dead":     {func(g *Game, l *letters.Letter) { g.Injure(l.Join, 1000) }, false},
		"has left": {func(g *Game, l *letters.Letter) { g.removeRaider(l.Join) }, false},
		"no offer": {func(_ *Game, l *letters.Letter) { l.Join = 0 }, true},
	} {
		t.Run(name, func(t *testing.T) {
			g := NewColony(Config{Seed: 3, Width: 48, Height: 48})
			x, y := g.landingSpot()
			g.DevJoinOffer(x+2, y)
			g.letters.EditLast(func(l *letters.Letter) { tc.change(g, l) })
			all := g.letters.List()
			last := all[len(all)-1]
			open := S1OpenLetters(g)
			if got := len(open) == len(all); got != tc.open {
				t.Fatalf("open %v, want %v", got, tc.open)
			}
			if last.Join == 0 {
				return
			}
			g.acceptLetter(last.ID)
			if joined := slices.Contains(g.pawnIDs, last.Join); joined != tc.open {
				t.Errorf("shown as open %v, accepting it joined %v", tc.open, joined)
			}
		})
	}
}

// TestS1ReadPensSavesNothing: the first look after a marker was set gives it
// its settings, but only for the read.
func TestS1ReadPensSavesNothing(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 3, Width: 48, Height: 48})
	x, y := g.landingSpot()
	if !g.BuildNow("pen marker", "wood", "south", x+4, y+4) {
		t.Fatal("no marker")
	}
	before, pens := g.StateHash(), len(g.pens)
	inside := 0
	S1ReadPens(g, func() {
		g.penMarkers()
		inside = len(g.pens)
	})
	if inside != pens+1 {
		t.Errorf("%d pens while reading, %d before", inside, pens)
	}
	if len(g.pens) != pens || g.pen.synced || g.StateHash() != before {
		t.Error("the read wrote the settings")
	}
}

// TestS1ReadAreaBypassRestoresPathFree checks that a forced-job path read
// temporarily lifts the pawn's area restriction and puts pathFree back.
func TestS1ReadAreaBypassRestoresPathFree(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 3, Width: 32, Height: 32})
	id := g.pawnIDs[0]
	g.Enqueue(command.Command{Kind: command.CreateArea})
	g.Enqueue(command.Command{Kind: command.AssignArea, Pawn: uint64(id), Index: 1})
	g.ApplyPending()

	before := g.StateHash()
	var active bool
	S1ReadAreaBypass(g, id, job.Record{Kind: job.Trade, Forced: true}, func() {
		active = g.areaPathFree(id)
	})
	if !active {
		t.Fatal("area bypass was not active during read")
	}
	if g.worldSt.pathFree != 0 || g.StateHash() != before {
		t.Fatalf("pathFree=%d or state hash changed", g.worldSt.pathFree)
	}
}
