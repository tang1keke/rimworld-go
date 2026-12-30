// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

func jobSourceFor(g *game.Game, h *Runner, id entity.EntityID) string {
	j, _ := game.S1MapJobs(game.S1CurrentMap(g)).Get(id)
	return behavior.JobSource(j.Kind != job.None && j.State != job.Idle, j.Forced, h.QueuedOrder(id))
}

func stepUntilAt(t *testing.T, g *game.Game, id entity.EntityID, x, y, limit int) {
	t.Helper()
	for range limit {
		if p, ok := game.S1MapPositions(game.S1CurrentMap(g)).Get(id); ok && p.X == x && p.Y == y {
			return
		}
		g.Step(1)
	}
	p, _ := game.S1MapPositions(game.S1CurrentMap(g)).Get(id)
	t.Fatalf("pawn %d at (%d, %d), want (%d, %d)", id, p.X, p.Y, x, y)
}

func TestRunnerQueuedOrderSourceLifecycle(t *testing.T) {
	g, h, err := newWithModules(game.Config{Seed: 7, Width: 32, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	ada, err := g.SpawnNamedPawn(4, 10, "Ada")
	if err != nil {
		t.Fatal(err)
	}

	// 1. An order given now is forced.
	h.Enqueue(behavior.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 8, Y: 10})
	g.Step(1)
	if got := jobSourceFor(g, h, ada); got != "forced" {
		t.Fatalf("order given now: source %q, want forced", got)
	}

	// 2. Queueing a second order behind it keeps the first order forced.
	h.Enqueue(behavior.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 18, Y: 10, Queue: true})
	g.Step(1)
	if got := jobSourceFor(g, h, ada); got != "forced" {
		t.Fatalf("with second order queued behind: source %q, want forced", got)
	}
	if n := len(game.S1OrderQueue(g)[ada]); n != 1 {
		t.Fatalf("waiting orders = %d, want 1", n)
	}

	// 3. When the first finishes and the second starts from the queue, source is queued.
	stepUntilAt(t, g, ada, 8, 10, 600)
	started := false
	for range 30 {
		j, _ := game.S1MapJobs(game.S1CurrentMap(g)).Get(ada)
		if j.Kind == job.Move && j.Active() && j.TX == 18 && j.TY == 10 {
			started = true
			break
		}
		g.Step(1)
	}
	if !started {
		t.Fatal("queued second order never started")
	}
	if got := jobSourceFor(g, h, ada); got != "queued" {
		t.Fatalf("queued order started: source %q, want queued", got)
	}

	// 5. After a save and load, the queued mark is not saved: source is forced.
	snap := mustStore(t, h)
	gLoaded, hLoaded, err := loadWithModules(snap)
	if err != nil {
		t.Fatal(err)
	}
	if got := jobSourceFor(gLoaded, hLoaded, ada); got != "forced" {
		t.Fatalf("after load: source %q, want forced", got)
	}

	// 4a. A new plain order given over a queued one turns source back to forced.
	h.Enqueue(behavior.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 4, Y: 12})
	g.Step(1)
	if got := jobSourceFor(g, h, ada); got != "forced" {
		t.Fatalf("new plain order over queued one: source %q, want forced", got)
	}

	// 4b. Queue another order, let it start, then replace via ApplyNow.
	h.Enqueue(behavior.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 20, Y: 12, Queue: true})
	g.Step(1)
	stepUntilAt(t, g, ada, 4, 12, 600)
	for range 30 {
		j, _ := game.S1MapJobs(game.S1CurrentMap(g)).Get(ada)
		if j.Kind == job.Move && j.Active() && j.TX == 20 && j.TY == 12 {
			break
		}
		g.Step(1)
	}
	if got := jobSourceFor(g, h, ada); got != "queued" {
		t.Fatalf("second queued order: source %q, want queued", got)
	}
	if why := h.ApplyNow(behavior.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 6, Y: 12}); why != "" {
		t.Fatalf("ApplyNow refused: %s", why)
	}
	if got := jobSourceFor(g, h, ada); got != "forced" {
		t.Fatalf("ApplyNow over queued order: source %q, want forced", got)
	}

	// Once the order finishes and the core drops it, the queued mark stays clear.
	h.Enqueue(behavior.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 7, Y: 12, Queue: true})
	g.Step(1)
	stepUntilAt(t, g, ada, 6, 12, 600)
	stepUntilAt(t, g, ada, 7, 12, 600)
	g.Step(2)
	if h.QueuedOrder(ada) {
		t.Fatal("queued mark remained after order finished")
	}
}
