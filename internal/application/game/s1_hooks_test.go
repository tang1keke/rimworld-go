// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"slices"
	"testing"

	"rimworld-go/internal/application/scripting"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
)

type recordingS1Host struct {
	onEndTick func(tick uint64)
	onCommand func(mapID MapID, c command.Command)
	onFact    func(f S1Fact)
	onFatal   func(id entity.EntityID, cause health.Cause, killer entity.EntityID) bool

	ticks    []uint64
	commands []struct {
		mapID MapID
		cmd   command.Command
	}
	facts []S1Fact
}

func (h *recordingS1Host) EndTick(tick uint64) {
	h.ticks = append(h.ticks, tick)
	if h.onEndTick != nil {
		h.onEndTick(tick)
	}
}

func (h *recordingS1Host) Due([]S1Due)                     {}
func (h *recordingS1Host) Done()                           {}
func (h *recordingS1Host) Ordered(entity.EntityID, string) {}

func (h *recordingS1Host) Command(mapID MapID, c command.Command) bool {
	if c.Kind < S1CommandKindBase {
		return false
	}
	h.commands = append(h.commands, struct {
		mapID MapID
		cmd   command.Command
	}{mapID: mapID, cmd: c})
	if h.onCommand != nil {
		h.onCommand(mapID, c)
	}
	return true
}

func (h *recordingS1Host) Fact(f S1Fact) {
	h.facts = append(h.facts, f)
	if h.onFact != nil {
		h.onFact(f)
	}
}

func (h *recordingS1Host) Fatal(id entity.EntityID, cause health.Cause, killer entity.EntityID) bool {
	if h.onFatal != nil {
		return h.onFatal(id, cause, killer)
	}
	return false
}

func TestS1EndTickBeforeClockAdvanceAndMapOpenedDuringTick(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	tile, ada := plainNear(t, g), g.pawnIDs[0]
	cid := arriveAt(t, g, tile, ada)

	wired := map[uint32]bool{}
	mapWrites := map[uint32]int{}
	wireAll := func() {
		for _, m := range g.maps {
			if wired[m.id] {
				continue
			}
			wired[m.id] = true
			id := m.id
			m.jobs.Observe(func(entity.EntityID, *job.Record, *job.Record) { mapWrites[id]++ })
			m.positions.Observe(func(entity.EntityID, *Position, *Position) { mapWrites[id]++ })
			m.frames.Observe(func(entity.EntityID, *construction.Frame, *construction.Frame) { mapWrites[id]++ })
		}
	}
	wireAll()

	var endTickMapCounts []int
	h := &recordingS1Host{
		onEndTick: func(tick uint64) {
			if uint64(g.Tick()) != tick {
				t.Errorf("EndTick tick=%d, g.Tick()=%d (clock advanced early)", tick, g.Tick())
			}
			if g.mapState != g.view {
				t.Errorf("EndTick mapState=%d != view=%d", g.mapState.id, g.view.id)
			}
			endTickMapCounts = append(endTickMapCounts, len(g.maps))
			wireAll()
		},
	}
	UseS1Host(g, h)

	startTick := uint64(g.Tick())
	g.Enqueue(command.Command{Kind: command.EnterMap, Target: uint64(cid)})
	g.Step(1)

	if uint64(g.Tick()) != startTick+1 {
		t.Fatalf("post-Step(1) tick = %d, want %d", g.Tick(), startTick+1)
	}
	if !slices.Equal(h.ticks, []uint64{startTick}) {
		t.Fatalf("EndTick ticks = %v, want [%d]", h.ticks, startTick)
	}
	if len(g.maps) != 2 {
		t.Fatalf("expected 2 maps after EnterMap, got %d", len(g.maps))
	}
	if len(endTickMapCounts) != 1 || endTickMapCounts[0] != 2 {
		t.Fatalf("EndTick should run after mapsFlush opens map 1; map counts = %v", endTickMapCounts)
	}
	siteID := g.maps[1].id
	if !wired[siteID] {
		t.Fatalf("site map %d was not wired during EndTick before its next pass", siteID)
	}
	if mapWrites[siteID] != 0 {
		t.Fatalf("expected 0 observed writes on site map before its first pass, got %d", mapWrites[siteID])
	}

	// On the next tick, site map runs its first pass with observers already wired.
	// Send a MovePawn on the site map so a store write is guaranteed on that pass.
	pos, _ := g.maps[1].positions.Get(ada)
	g.Enqueue(command.Command{
		Kind:   command.MovePawn,
		Pawn:   uint64(ada),
		X:      pos.X + 1,
		Y:      pos.Y,
		Map:    siteID,
		MapSet: true,
	})
	g.Step(3)

	wantTicks := []uint64{startTick, startTick + 1, startTick + 2, startTick + 3}
	if !slices.Equal(h.ticks, wantTicks) {
		t.Fatalf("multi-map EndTick ticks = %v, want %v (must fire once per tick)", h.ticks, wantTicks)
	}
	if mapWrites[siteID] == 0 {
		t.Fatalf("expected observed store writes on site map %d during its first passes", siteID)
	}
}

func TestS1CommandRoutingAndQueueOrder(t *testing.T) {
	t.Parallel()
	if S1CommandKindBase != 200 {
		t.Fatalf("S1CommandKindBase = %d, want 200", S1CommandKindBase)
	}
	if command.ApplyToPawns >= S1CommandKindBase {
		t.Fatalf("core command.ApplyToPawns = %d reached host base %d", command.ApplyToPawns, S1CommandKindBase)
	}

	g := NewColony(Config{Seed: 11, Width: 32, Height: 32})
	ada := g.pawnIDs[0]

	// Without a host, host command kinds are harmlessly ignored.
	g.Enqueue(command.Command{Kind: S1CommandKindBase, Name: "ignored"})
	g.Step(1)

	var draftSeen []bool
	var namesSeen []string
	h := &recordingS1Host{
		onCommand: func(_ MapID, c command.Command) {
			draftSeen = append(draftSeen, g.draft[ada])
			namesSeen = append(namesSeen, c.Name)
		},
	}
	UseS1Host(g, h)

	// Queue core, host, core, host on the same tick to verify exact (Tick, Seq) order.
	g.Enqueue(command.Command{Kind: command.DraftPawn, Pawn: uint64(ada), Enabled: true})
	g.Enqueue(command.Command{Kind: S1CommandKindBase, Name: "first"})
	g.Enqueue(command.Command{Kind: command.DraftPawn, Pawn: uint64(ada), Enabled: false})
	g.Enqueue(command.Command{Kind: command.Kind(255), Name: "last"})
	g.Step(1)

	if !slices.Equal(namesSeen, []string{"first", "last"}) {
		t.Fatalf("host commands = %v, want [first last]", namesSeen)
	}
	if !slices.Equal(draftSeen, []bool{true, false}) {
		t.Fatalf("draft state at host commands = %v, want [true false] (queue order broken)", draftSeen)
	}
	if len(h.commands) != 2 || h.commands[0].mapID != 0 || h.commands[1].mapID != 0 {
		t.Fatalf("unexpected command map IDs: %+v", h.commands)
	}
}

func TestS1FatalGuardAndPawnDiedFact(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 12, Width: 32, Height: 32})
	ada := g.pawnIDs[0]
	bo := g.pawnIDs[1]

	sawDeadWrite := false
	g.vital.Observe(func(id entity.EntityID, _, after *health.Record) {
		if id == ada && after != nil && after.Status == health.Dead {
			sawDeadWrite = true
		}
	})

	avert := true
	var fatalCalls int
	h := &recordingS1Host{
		onFatal: func(id entity.EntityID, cause health.Cause, killer entity.EntityID) bool {
			fatalCalls++
			if id != ada || cause != health.CauseInjury || killer != bo {
				t.Errorf("Fatal(%d, %v, %d), want (%d, %v, %d)", id, cause, killer, ada, health.CauseInjury, bo)
			}
			return avert
		},
	}
	UseS1Host(g, h)

	g.dieBy(ada, health.CauseInjury, bo)
	if fatalCalls != 1 {
		t.Fatalf("fatalCalls = %d, want 1", fatalCalls)
	}
	if sawDeadWrite {
		t.Fatal("guarded pawn was written as health.Dead")
	}
	if v, _ := g.vital.Get(ada); v.Status != health.Alive {
		t.Fatalf("guarded pawn status = %v, want Alive", v.Status)
	}
	if len(h.facts) != 0 {
		t.Fatalf("averted death emitted facts: %+v", h.facts)
	}

	avert = false
	g.dieBy(ada, health.CauseInjury, bo)
	if fatalCalls != 2 {
		t.Fatalf("fatalCalls = %d, want 2", fatalCalls)
	}
	if !sawDeadWrite {
		t.Fatal("unguarded death did not write health.Dead")
	}
	if len(h.facts) != 1 {
		t.Fatalf("expected 1 death fact, got %+v", h.facts)
	}
	f := h.facts[0]
	if f.Kind != S1FactPawnDied || f.Target != ada || f.Actor != bo || f.Reason != health.CauseInjury.String() || f.Name != "Ada" {
		t.Fatalf("unexpected death fact: %+v", f)
	}
}

func TestS1ScriptEventAndIncidentFactsWithoutPlugins(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 13, Width: 32, Height: 32})
	h := &recordingS1Host{}
	UseS1Host(g, h)

	emitEvent(g, scripting.Event{Kind: scripting.Quadrum, Tick: 42})
	scriptIncident(g, incident.RivalRaid)

	if len(h.facts) != 2 {
		t.Fatalf("expected 2 facts, got %+v", h.facts)
	}
	if h.facts[0].Kind != S1FactScriptEvent || h.facts[0].Event.Kind != scripting.Quadrum || h.facts[0].Tick != 42 {
		t.Fatalf("unexpected script event fact: %+v", h.facts[0])
	}
	if h.facts[1].Kind != S1FactIncident || h.facts[1].Name == "" || h.facts[1].Reason != "threat" {
		t.Fatalf("unexpected incident fact: %+v", h.facts[1])
	}
}

func TestS1HostIsolatedPerGameAndNotSaved(t *testing.T) {
	t.Parallel()
	g1 := NewColony(Config{Seed: 14, Width: 32, Height: 32})
	g2 := NewColony(Config{Seed: 15, Width: 32, Height: 32})
	h1 := &recordingS1Host{}
	h2 := &recordingS1Host{}
	UseS1Host(g1, h1)
	UseS1Host(g2, h2)

	g1.Enqueue(command.Command{Kind: S1CommandKindBase, Name: "only-g1"})
	g1.Step(2)
	g2.Step(1)

	if len(h1.ticks) != 2 || len(h1.commands) != 1 || h1.commands[0].cmd.Name != "only-g1" {
		t.Fatalf("h1 saw unexpected calls: ticks=%v cmds=%+v", h1.ticks, h1.commands)
	}
	if len(h2.ticks) != 1 || len(h2.commands) != 0 {
		t.Fatalf("h2 saw g1 calls: ticks=%v cmds=%+v", h2.ticks, h2.commands)
	}

	var buf bytes.Buffer
	if err := g1.Save(&buf, "s1-host-not-saved"); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.scripts.s1 != nil {
		t.Fatal("loaded game must not carry a host before UseS1Host")
	}
	beforeH1 := len(h1.ticks)
	loaded.Step(3)
	if len(h1.ticks) != beforeH1 {
		t.Fatalf("loaded game invoked original host h1: ticks grew %d -> %d", beforeH1, len(h1.ticks))
	}

	h3 := &recordingS1Host{}
	UseS1Host(loaded, h3)
	loaded.Step(2)
	if len(h3.ticks) != 2 {
		t.Fatalf("re-attached host h3 ticks = %v, want 2", h3.ticks)
	}
}

func TestS1NoopHostMatchesStateHash5000Ticks(t *testing.T) {
	t.Parallel()
	plain := NewColony(Config{Seed: 31, Width: 48, Height: 40})
	hosted := NewColony(Config{Seed: 31, Width: 48, Height: 40})

	// Attach no-op observers to every store and a no-op S1Host.
	hosted.names.Observe(func(entity.EntityID, *string, *string) {})
	hosted.need.Observe(func(entity.EntityID, *needs.Pair, *needs.Pair) {})
	hosted.vital.Observe(func(entity.EntityID, *health.Record, *health.Record) {})
	hosted.labor.Observe(func(entity.EntityID, *work.Mask, *work.Mask) {})
	hosted.positions.Observe(func(entity.EntityID, *Position, *Position) {})
	hosted.jobs.Observe(func(entity.EntityID, *job.Record, *job.Record) {})
	hosted.stacks.Observe(func(entity.EntityID, *item.Stack, *item.Stack) {})
	hosted.frames.Observe(func(entity.EntityID, *construction.Frame, *construction.Frame) {})
	hosted.bldgs.Observe(func(entity.EntityID, *construction.Building, *construction.Building) {})
	hosted.plants.Observe(func(entity.EntityID, *plant.Wild, *plant.Wild) {})
	hosted.motion.Observe(func(entity.EntityID, *motionRec, *motionRec) {})

	h := &recordingS1Host{}
	UseS1Host(hosted, h)

	plain.Step(5000)
	hosted.Step(5000)

	if hosted.StateHash() != plain.StateHash() {
		t.Fatalf("StateHash after 5000 ticks: hosted=%x != plain=%x", hosted.StateHash(), plain.StateHash())
	}
	if len(h.ticks) != 5000 {
		t.Fatalf("EndTick count = %d, want 5000", len(h.ticks))
	}
}

func TestS1RefWriteFixesObserved(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 16, Width: 32, Height: 32})
	cx, cy := g.Width()/2, g.Height()/2

	// 1. SpawnStack of a book must mint before Set, never mutate via Ref afterwards.
	var bookWrites []item.Stack
	g.stacks.Observe(func(_ entity.EntityID, _, after *item.Stack) {
		if after != nil && after.Kind == item.Novel {
			bookWrites = append(bookWrites, *after)
		}
	})
	id, err := g.SpawnStack(item.Novel, 1, cx, cy)
	if err != nil {
		t.Fatal(err)
	}
	if len(bookWrites) != 1 || bookWrites[0].Book == 0 {
		t.Fatalf("expected 1 observed write with minted book, got %+v", bookWrites)
	}
	if got, _ := g.stacks.Get(id); got.Book != bookWrites[0].Book || got.Quality != bookWrites[0].Quality {
		t.Fatalf("stored book %+v != observed %+v", got, bookWrites[0])
	}

	// 2. DesignateBuild of a tinted carpet floor must write Tint through frames.Set.
	var lastTint uint8
	var tintSeen bool
	g.frames.Observe(func(_ entity.EntityID, _, after *construction.Frame) {
		if after != nil && after.Kind == construction.CarpetFloor {
			lastTint = after.Tint
			tintSeen = true
		}
	})
	g.Enqueue(command.Command{
		Kind:  command.DesignateBuild,
		Build: uint8(construction.CarpetFloor),
		Stuff: uint8(item.Cloth),
		X:     cx + 4,
		Y:     cy + 4,
		Index: 5,
	})
	g.Step(1)
	if !tintSeen || lastTint != 5 {
		t.Fatalf("carpet tint observer saw seen=%v tint=%d, want true and 5", tintSeen, lastTint)
	}
}
