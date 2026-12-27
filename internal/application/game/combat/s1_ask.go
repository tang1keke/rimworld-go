// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/combat/attack"
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/combat/damage"
	"rimworld-go/internal/domain/combat/projectile"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// The questions of this file run the core's own rules on a copy, with the
// parts of the host that act turned off. They change nothing that is saved.

// S1ReadSight is s for a read. The tiles of loose chunks are kept for a while;
// when they are due, the copy looks for itself and leaves the refresh, and with
// it the time of the next one, to the tick.
func S1ReadSight(s *Sight) *Sight {
	r := *s
	if now := r.g.Now(); !r.chunkOK || now >= r.chunkAt+chunkEvery || now < r.chunkAt {
		r.chunks, r.chunkB, r.chunkOK = nil, nil, false
	}
	return &r
}

// S1CoverAt is the cover on (x, y), for a read of a few cells: when the tiles
// of chunks are due, only this cell is looked at, through loose.
func S1CoverAt(s *Sight, x, y int, loose func(x, y int) bool) cover.Kind {
	r := S1ReadSight(s)
	if r.chunkOK {
		return r.CoverAt(x, y)
	}
	r.chunkAt, r.chunkOK = r.g.Now(), true
	c := r.CoverAt(x, y)
	if c == cover.None && r.f != nil && loose(x, y) {
		return cover.Chunk
	}
	return c
}

// S1ReadStrikes is s for a read: the same people and weapons, its own sight,
// its own scratch and no shots in the air.
func S1ReadStrikes(s *Strikes) *Strikes {
	r := *s
	r.sight, r.seen = S1ReadSight(s.sight), nil
	blasts := *s.blasts
	blasts.sight, blasts.st = r.sight, &r
	shots := *s.shots
	shots.st, shots.blasts, shots.live, shots.seen = &r, &blasts, nil, nil
	r.blasts, r.shots = &blasts, &shots
	return &r
}

// S1Tool is what attacker strikes with on these rolls.
func S1Tool(s *Strikes, attacker entity.EntityID, wk, hk weapon.Kind, d weapon.Def, roll func(int) int) weapon.Tool {
	return s.tool(attacker, wk, hk, d, roll)
}

// S1ShieldStops reports that id's belt would take a hit of this form now.
func S1ShieldStops(g *Gear, id entity.EntityID, form damage.Form) bool {
	if k, _ := g.belt(id); k != item.ShieldBelt {
		return false // a smoke pack would go off
	}
	r := *g
	r.set = map[entity.EntityID]Kit{id: g.set[id]}
	return r.Shield(id, damage.Hit{Form: form})
}

// s1Without is a host on whose map one creature has left its cell.
type s1Without struct {
	Host
	gone entity.EntityID
}

func (h s1Without) Near(x, y, r int, who Who, buf []Seen) []Seen {
	buf = h.Host.Near(x, y, r, who, buf)
	kept := buf[:0]
	for _, s := range buf {
		if s.ID != h.gone {
			kept = append(kept, s)
		}
	}
	return kept
}

// S1Interceptor is who stands or lies in the way of owner's shot at (x, y),
// with gone (0: nobody) no longer there.
func S1Interceptor(s *Shots, x, y int, owner, gone entity.EntityID) (v entity.EntityID, downed, ok bool) {
	r := *s
	r.h, r.seen = s1Without{s.h, gone}, nil
	return r.interceptor(x, y, owner)
}

// S1InterceptChance is the chance, permille, that v on (x, y) stops sh, as
// Shots.through works it out before it rolls.
func S1InterceptChance(s *Shots, sh *projectile.Shot, x, y int, v entity.EntityID, downed bool) int {
	c := attack.InterceptChance(s.st.bodySize(v))
	if downed {
		c = c * attack.DownedIntercept / 1000
	}
	c = c * attack.DistanceInterceptFactor(x-sh.FromX, y-sh.FromY) / 1000
	if c > 0 {
		c = c * attack.Permille(s.ffPct(sh, v)) / 100
	}
	return c
}

// s1Runs notes where a flight would go.
type s1Runs struct {
	Host
	to    pathing.Point
	moves bool
}

func (h *s1Runs) StartJob(_ entity.EntityID, rec job.Record) bool {
	h.to, h.moves = pathing.Point{X: rec.TX, Y: rec.TY}, true
	return true
}

type s1Holds struct{ Flight }

func (s1Holds) DropForFlight(entity.EntityID, job.Record) {}

// S1Flight is what id, busy with j at (x, y), does about primary now: moves
// with the cell it runs to, or no move when it keeps to what it does.
func S1Flight(gd *Guard, id entity.EntityID, j job.Record, x, y int, primary Seen, calm bool, now uint64) (to pathing.Point, moves bool) {
	h := &s1Runs{Host: gd.h}
	r := *gd
	r.h, r.fl, r.escape = h, s1Holds{gd.fl}, nil
	r.runFlight(id, j, x, y, primary, calm, now)
	return h.to, h.moves
}
