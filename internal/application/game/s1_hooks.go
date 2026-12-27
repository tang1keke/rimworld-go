// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/scripting"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// S1CommandKindBase is the first command kind reserved for the host layer
// (200-255). Core command kinds stay strictly below this value.
const S1CommandKindBase command.Kind = 200

// S1FactKind identifies an attributed simulation fact delivered to S1Host.Fact.
type S1FactKind uint8

const (
	S1FactPawnDied S1FactKind = iota + 1
	S1FactIncident
	S1FactScriptEvent
)

// S1Fact carries one attributed simulation event whose cause, actor or amount
// is unavailable after the state write.
type S1Fact struct {
	Kind   S1FactKind
	Tick   uint64
	Map    MapID
	Actor  entity.EntityID
	Target entity.EntityID
	X, Y   int
	Count  int
	Name   string
	Reason string
	Event  scripting.Event
}

// S1Due is a due command; Closed means that no open map takes it.
type S1Due struct {
	command.Command
	Closed bool
}

// S1Host is the per-game host callback seam installed via UseS1Host. It is
// never saved and never shared across games.
type S1Host interface {
	// EndTick runs once per tick after every map's phases, map flush and view
	// reset, and before the clock advances.
	EndTick(tick uint64)
	// Due names the commands a map's command phase is about to take, with
	// their envelopes and in queue order, among them those whose map is closed.
	// Done ends that phase.
	Due(cs []S1Due)
	Done()
	// Command is asked about every command before the core applies it, in queue
	// order and on its map; true: the host has dealt with it. The core never
	// applies a host kind (S1CommandKindBase..255) itself.
	Command(mapID MapID, c command.Command) bool
	// Ordered tells how an order of pawn id started: why is "" when it did.
	Ordered(id entity.EntityID, why string)
	// Fact receives attributed events emitted at their owners.
	Fact(f S1Fact)
	// Fatal runs before dieBy commits death; returning true averts the death
	// before health.Dead is written.
	Fatal(id entity.EntityID, cause health.Cause, killer entity.EntityID) bool
}

// UseS1Host attaches h to g (nil detaches it). A function rather than a Game
// method so Game's method count stays unchanged.
func UseS1Host(g *Game, h S1Host) {
	if g != nil {
		g.scripts.s1 = h
	}
}

func s1EndTick(g *Game) {
	if h := g.scripts.s1; h != nil {
		h.EndTick(uint64(g.clock.Now()))
	}
}

func s1Command(g *Game, c command.Command) bool {
	h := g.scripts.s1
	return h != nil && h.Command(MapID(g.mapState.id), c) || c.Kind >= S1CommandKindBase
}

func s1Nothing() {}

// s1Due announces the commands the current map's phase takes; the result ends
// the phase.
func s1Due(g *Game) func() {
	h := g.scripts.s1
	if h == nil || g.cmds.Len() == 0 {
		return s1Nothing
	}
	var due []S1Due
	for _, c := range g.cmds.Items() {
		if m := cmdMap(g, c); c.Tick <= uint64(g.clock.Now()) && (m == nil || m == g.mapState) {
			due = append(due, S1Due{c, m == nil})
		}
	}
	if due == nil {
		return s1Nothing
	}
	h.Due(due)
	return h.Done
}

func s1Ordered(g *Game, id entity.EntityID, why *string) {
	if h := g.scripts.s1; h != nil {
		h.Ordered(id, *why)
	}
}

func s1Fatal(g *Game, id entity.EntityID, cause health.Cause, killer entity.EntityID) bool {
	if h := g.scripts.s1; h != nil {
		return h.Fatal(id, cause, killer)
	}
	return false
}

func s1PawnDied(g *Game, id entity.EntityID, cause health.Cause, killer entity.EntityID) {
	if h := g.scripts.s1; h != nil {
		h.Fact(S1Fact{
			Kind:   S1FactPawnDied,
			Tick:   uint64(g.clock.Now()),
			Map:    MapID(g.mapState.id),
			Actor:  killer,
			Target: id,
			Name:   g.name(id),
			Reason: cause.String(),
		})
	}
}

func s1Incident(g *Game, id incident.ID) {
	if h := g.scripts.s1; h != nil {
		inc := scriptIncidentOf(g.sk.content.Incidents, id)
		h.Fact(S1Fact{
			Kind:   S1FactIncident,
			Tick:   uint64(g.clock.Now()),
			Map:    MapID(g.mapState.id),
			Name:   inc.Key,
			Reason: inc.Category,
		})
	}
}

func s1ScriptEvent(g *Game, ev scripting.Event) {
	if h := g.scripts.s1; h != nil {
		tick := ev.Tick
		if tick == 0 {
			tick = uint64(g.clock.Now())
		}
		h.Fact(S1Fact{
			Kind:  S1FactScriptEvent,
			Tick:  tick,
			Map:   MapID(g.mapState.id),
			Event: ev,
		})
	}
}

func s1TintFrame(g *Game, x, y, index int) {
	id := g.layerFrameAt(x, y, construction.LayerFloor)
	if id == 0 {
		return
	}
	fr, ok := g.frames.Get(id)
	if !ok {
		return
	}
	old := fr.Tint
	construction.TintFrame(&fr, index)
	if fr.Tint != old {
		g.frames.Set(id, fr)
	}
}
