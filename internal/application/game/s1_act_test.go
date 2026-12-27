// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"testing"

	"rimworld-go/internal/application/commands"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// S1Apply asks some owners itself. Whatever it answers, it must leave the game
// as the command phase leaves it.
func TestS1ApplyLeavesTheGameAsTheCommandPhaseDoes(t *testing.T) {
	t.Parallel()
	build := func() *Game { return NewColony(Config{Seed: 11, Width: 48, Height: 48}) }
	probe := build()
	ada, bob := uint64(probe.pawnIDs[0]), uint64(probe.pawnIDs[1])
	pos, _ := probe.positions.Get(entity.EntityID(ada))
	x, y := pos.X, pos.Y
	free := func() (int, int) {
		for dx := 1; dx < 6; dx++ {
			if probe.grid.Walkable(x+dx, y) && probe.reachable(entity.EntityID(ada), x+dx, y) {
				return x + dx, y
			}
		}
		t.Fatal("no free cell")
		return 0, 0
	}
	fx, fy := free()
	cases := []struct {
		name string
		c    command.Command
		why  string // "?": any refusal
	}{
		{"move", command.Command{Kind: command.MovePawn, Pawn: ada, X: fx, Y: fy}, ""},
		{"move off the map", command.Command{Kind: command.MovePawn, Pawn: ada, X: -4, Y: 2}, "?"},
		{"move queued", command.Command{Kind: command.MovePawn, Pawn: ada, X: fx, Y: fy, Queue: true}, ""},
		{"move nobody", command.Command{Kind: command.MovePawn, Pawn: 99999, X: fx, Y: fy}, ReasonGone},
		{"build nothing", command.Command{Kind: command.Prioritize, Order: command.OrderBuild, Pawn: ada, X: fx, Y: fy}, ReasonGone},
		{"interrupt with nothing", command.Command{Kind: command.Prioritize, Order: command.OrderBuild, Mode: command.PrioritizeInterrupt, Pawn: ada, X: fx, Y: fy}, ""},
		{"rescue the healthy", command.Command{Kind: command.Prioritize, Order: command.OrderRescue, Pawn: ada, Target: bob}, "?"},
		{"bill at no bench", command.Command{Kind: command.Prioritize, Order: command.OrderDoBill, Pawn: ada, X: fx, Y: fy, Index: -1}, ReasonGone},
		{"tend undrafted", command.Command{Kind: command.EmergencyTend, Pawn: ada, Target: bob}, "?"},
		{"capture a colonist", command.Command{Kind: command.Capture, Pawn: ada, Target: bob}, "?"},
		{"arrest without a bed", command.Command{Kind: command.Arrest, Pawn: ada, Target: bob}, "?"},
		{"food policy", command.Command{Kind: command.SetFoodPolicy, Pawn: ada, Index: 1}, ""},
		{"no food policy", command.Command{Kind: command.SetFoodPolicy, Pawn: ada, Index: 777}, "invalid_policy"},
		{"no apparel policy", command.Command{Kind: command.SetApparelPolicy, Pawn: ada, Index: 777}, "invalid_policy"},
		{"quest", command.Command{Kind: command.AcceptQuest, Index: 5}, "?"},
		{"bad hour", command.Command{Kind: command.SetSchedule, Pawn: ada, Index: 30, Mode: 1}, "bad_schedule"},
		{"schedule", command.Command{Kind: command.SetSchedule, Pawn: ada, Index: 3, Mode: 1}, ""},
		{"work of nobody", command.Command{Kind: command.SetWorkPriority, Pawn: 99999, Work: command.WorkHaul, Count: 1}, "unknown_pawn"},
		{"work", command.Command{Kind: command.SetWorkPriority, Pawn: ada, Work: command.WorkHaul, Count: 1}, ""},
		{"bad name", command.Command{Kind: command.RenamePawn, Pawn: ada, Name: command.RenameName("", "A", "B")}, "bad_name"},
		{"no letter", command.Command{Kind: command.AcceptLetter, Target: 4711}, "join_unavailable"},
		{"smoke without a belt", command.Command{Kind: command.PopSmokepop, Pawn: ada}, ReasonIncapable},
		{"throw nothing", command.Command{Kind: command.ThrowGrenade, Pawn: ada, X: fx, Y: fy}, ReasonIncapable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, b := build(), build()
			a.Enqueue(tc.c)
			a.ApplyPending()
			S1Push(b, command.Command{Kind: command.SetZoneOverlay}) // the queue's counter is part of the state
			b.cmds.Take(uint64(b.clock.Now()), func(command.Command) commands.Route { return commands.Apply })
			why := S1Apply(b, tc.c)
			if tc.why == "?" && why == "" || tc.why != "?" && why != tc.why {
				t.Errorf("reason %q, want %q", why, tc.why)
			}
			if a.StateHash() != b.StateHash() {
				t.Errorf("state differs from the command phase")
			}
		})
	}
}

type orderHost struct {
	recordingS1Host
	due  [][]S1Due
	done int
	told []string
}

func (h *orderHost) Due(cs []S1Due)                      { h.due = append(h.due, slices.Clone(cs)) }
func (h *orderHost) Done()                               { h.done++ }
func (h *orderHost) Ordered(_ entity.EntityID, w string) { h.told = append(h.told, w) }

// The phase names what it takes with the envelopes, closed maps among them, and
// an order that goes through the queue tells how it started.
func TestS1DueNamesTheCommandsOfThePhase(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 11, Width: 48, Height: 48})
	h := &orderHost{}
	UseS1Host(g, h)
	ada := uint64(g.pawnIDs[0])
	first := S1Push(g, command.Command{Kind: command.DraftPawn, Pawn: ada, Enabled: true, MapSet: true})
	closed := S1Push(g, command.Command{Kind: command.DraftPawn, Pawn: ada, Map: 77, MapSet: true})
	S1Push(g, command.Command{Kind: command.DraftPawn, Pawn: ada, Tick: uint64(g.Tick()) + 50})
	last := S1Push(g, command.Command{Kind: command.Prioritize, Order: command.OrderBuild, Mode: command.PrioritizeInterrupt, Pawn: ada, X: 3, Y: 3})
	g.ApplyPending()
	if len(h.due) != 1 || h.done != 1 {
		t.Fatalf("%d announcements, %d ends", len(h.due), h.done)
	}
	var seqs []uint64
	for _, d := range h.due[0] {
		if seqs = append(seqs, d.Seq); d.Closed != (d.Seq == closed) {
			t.Errorf("command %d: closed %v", d.Seq, d.Closed)
		}
	}
	if !slices.Equal(seqs, []uint64{first, closed, last}) {
		t.Errorf("due %v, want %d %d %d", seqs, first, closed, last)
	}
	if len(h.told) == 0 || h.told[len(h.told)-1] == "" {
		t.Errorf("a refused order told %q", h.told)
	}
	g.ApplyPending()
	if len(h.due) != 1 {
		t.Error("a phase with nothing due was announced")
	}
}

func TestS1UnqueueKeepsTheOthers(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 16, Height: 16})
	var seqs []uint64
	for i := range 4 {
		seqs = append(seqs, S1Push(g, command.Command{Kind: command.DesignateWall, X: i}))
	}
	S1Unqueue(g, func(s uint64) bool { return s == seqs[1] || s == seqs[2] })
	left := g.cmds.Items()
	if len(left) != 2 || left[0].Seq != seqs[0] || left[1].Seq != seqs[3] || g.cmds.Last() != seqs[3] {
		t.Fatalf("left %+v", left)
	}
	if S1Push(g, command.Command{}) != 0 {
		t.Error("a command of no kind got a number")
	}
}
