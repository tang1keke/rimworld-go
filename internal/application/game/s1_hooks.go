// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/scripting"
	"rimworld-go/internal/domain/animal"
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
	// S1FactHarm is one finished blow: Actor dealt Count to Target, Name says
	// whether that is a pawn or an animal, Left is its health now.
	S1FactHarm
	// S1FactDestroyed is a building about to go because of Reason; taking it
	// down or moving it is none.
	S1FactDestroyed
	// S1FactTreated is a finished tend, where doctor Actor and patient Target
	// were at that moment.
	S1FactTreated
	// S1FactCarcass is the animal Target, killed by Actor at X, Y, turned into
	// stack Other.
	S1FactCarcass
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

	Other    entity.EntityID
	Left     int
	Killed   bool
	Downed   bool // the blow put it down
	Tame     bool
	Building construction.Building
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

// S1Worker is an S1Host that is told on whose account the stacks change from
// now on: pawn id doing its job, or whoever trades or eats when source names
// that; id 0 ends it.
type S1Worker interface {
	Working(id entity.EntityID, source string)
}

func s1Working(g *Game, id entity.EntityID, source string) {
	if w, ok := g.scripts.s1.(S1Worker); ok {
		w.Working(id, source)
	}
}

func s1Acting(g *Game, id entity.EntityID, source string) (done func()) {
	if g.scripts.s1 == nil {
		return s1Nothing
	}
	s1Working(g, id, source)
	return func() { s1Working(g, 0, "") }
}

func s1Nothing() {}

// s1Harm tells of one blow once health and fate are settled.
func s1Harm(g *Game, target entity.EntityID, dmg int, by entity.EntityID, cause health.Cause) (done func()) {
	h := g.scripts.s1
	if h == nil || dmg <= 0 {
		return s1Nothing
	}
	f := S1Fact{Kind: S1FactHarm, Tick: uint64(g.clock.Now()), Map: MapID(g.mapState.id), Actor: by, Target: target, Count: dmg, Reason: cause.String()}
	pos, _ := g.positions.Get(target)
	f.X, f.Y = pos.X, pos.Y
	if a, ok := g.animals.Get(target); ok {
		f.Name, f.Left = "animal", max(0, animal.DefOf(a.Species).MaxHP-a.Injury-dmg)
		return func() {
			now, ok := g.animals.Get(target)
			f.Killed = !ok || now.Dead()
			h.Fact(f)
		}
	}
	was, ok := g.vital.Get(target)
	if !ok || was.Status == health.Dead {
		return s1Nothing
	}
	return func() {
		now, _ := g.vital.Get(target)
		f.Name, f.Left = "pawn", max(0, health.MaxHP-now.Injury)
		f.Killed, f.Downed = now.Status == health.Dead, was.Status == health.Alive && now.Status == health.Downed
		h.Fact(f)
	}
}

func s1Destroyed(g *Game, id entity.EntityID, b construction.Building, why string) {
	if h := g.scripts.s1; h != nil {
		h.Fact(S1Fact{Kind: S1FactDestroyed, Tick: uint64(g.clock.Now()), Map: MapID(g.mapState.id), Target: id, X: b.X, Y: b.Y, Reason: why, Building: b})
	}
}

func s1Treated(g *Game, patient, doctor entity.EntityID) {
	if h := g.scripts.s1; h != nil {
		h.Fact(S1Fact{Kind: S1FactTreated, Tick: uint64(g.clock.Now()), Map: MapID(g.mapState.id), Actor: doctor, Target: patient})
	}
}

func s1Carcass(g *Game, id, by, carcass entity.EntityID, tame bool, at Position) {
	if h := g.scripts.s1; h != nil && carcass != 0 {
		h.Fact(S1Fact{Kind: S1FactCarcass, Tick: uint64(g.clock.Now()), Map: MapID(g.mapState.id), Actor: by, Target: id, Other: carcass, Tame: tame, X: at.X, Y: at.Y})
	}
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

func s1Shorted(g *Game, id entity.EntityID, b construction.Building) {
	s1Destroyed(g, id, b, "short_circuit")
}
