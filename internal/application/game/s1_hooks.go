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

// S1Host is the per-game host callback seam installed via UseS1Host. It is
// never saved and never shared across games.
type S1Host interface {
	// EndTick runs once per tick after every map's phases, map flush and view
	// reset, and before the clock advances.
	EndTick(tick uint64)
	// Command applies host command kinds (S1CommandKindBase..255) in queue
	// order on the target map.
	Command(mapID MapID, c command.Command)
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
	if c.Kind < S1CommandKindBase {
		return false
	}
	if h := g.scripts.s1; h != nil {
		h.Command(MapID(g.mapState.id), c)
	}
	return true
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
