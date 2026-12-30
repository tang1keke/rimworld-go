// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"

	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/letters"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/pawn/stat"
	"rimworld-go/internal/domain/sim/entity"
)

// S1MoveSpeed is the move speed id's next step goes by.
func S1MoveSpeed(g *Game, id entity.EntityID) (v int32) {
	s1Paced(g, id, func() {
		g.paceStep(id, 1)
		v = g.statOf(id, stat.MoveSpeed)
	})
	return v
}

// S1PaceStep is how long a step of this many ticks takes id.
func S1PaceStep(g *Game, id entity.EntityID, ticks int) (n int) {
	s1Paced(g, id, func() { n = g.paceStep(id, ticks) })
	return n
}

// s1Paced runs read. The core works a sheet out again when the armour has
// changed; a read puts the old one back.
func s1Paced(g *Game, id entity.EntityID, read func()) {
	old, had := g.sk.stats[id]
	read()
	if now := g.sk.stats[id]; now != old {
		if had {
			g.sk.stats[id] = old
		} else {
			delete(g.sk.stats, id)
		}
	}
}

// S1QueuesOperation reports that the core would take op into patient's queue.
func S1QueuesOperation(g *Game, patient entity.EntityID, op body.Operation) bool {
	saved := g.surg
	defer func() { g.surg = saved }()
	own := surgeryState{ops: map[entity.EntityID][]body.Operation{}}
	n := 0
	if saved != nil {
		own = *saved
		n = len(saved.ops[patient])
		own.ops = map[entity.EntityID][]body.Operation{patient: slices.Clone(saved.ops[patient])}
	}
	g.surg = &own
	g.cmdAddOperation(patient, int(op.Kind), uint8(op.Part), uint8(op.Item))
	return len(own.ops[patient]) > n
}

// S1AgeRate is how fast id ages, permille.
func S1AgeRate(g *Game, id entity.EntityID) int32 { return agingHost{g}.AgeRate(id) }

// S1BreakKind is the mental break id is in.
func S1BreakKind(g *Game, id entity.EntityID) mentalbreak.Kind { return g.breaks[id].kind }

// S1CoverAt is the cover that the core sees on (x, y).
func S1CoverAt(g *Game, x, y int) cover.Kind {
	return combat.S1CoverAt(g.combat.Sight, x, y, func(x, y int) bool {
		return slices.ContainsFunc(g.idx.ground.Loose(haulHost{g}, x, y), func(id entity.EntityID) bool {
			return item.IsChunk(g.stacks.Ref(id).Kind)
		})
	})
}

// S1OpenLetters are the letters without the offers that acceptLetter would
// refuse: one that has lapsed, or whose stranger is gone or dead.
func S1OpenLetters(g *Game) []letters.Letter {
	now, list := uint64(g.clock.Now()), g.letters.List()
	refused := func(l letters.Letter) bool {
		if l.Join == 0 && l.Wanderer == 0 {
			return false
		}
		v, _ := g.vital.Get(l.Join)
		return l.Until != 0 && l.Until <= now || l.Join != 0 && (!g.visitor(l.Join) || v.Status == health.Dead)
	}
	if !slices.ContainsFunc(list, refused) {
		return list
	}
	return slices.DeleteFunc(slices.Clone(list), refused)
}

// S1ReadAreaBypass runs read with the area-path bypass startJob would grant
// rec, restoring pathFree afterwards.
func S1ReadAreaBypass(g *Game, id entity.EntityID, rec job.Record, read func()) {
	if g.worldSt == nil {
		read()
		return
	}
	old := g.worldSt.pathFree
	if g.areaBypass(id, rec) {
		defer func() { g.worldSt.pathFree = old }()
	}
	read()
}
