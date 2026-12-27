// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package coreview

import (
	"slices"

	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/sim/entity"
)

// The previews of this file say what the guard would do about a foe. The
// choice is the core's; the distances along the way are measured with its own
// functions.

// flight is where a person runs, with the way there.
type flight struct {
	path    []pathing.Point
	running bool // it is on that way already
}

// flee asks the guard what id does about primary now.
func flee(gd *combat.Guard, id entity.EntityID, x, y int, primary combat.Seen, foes []combat.Seen, calm bool, now uint64) (f flight) {
	h := combat.S1GuardH(gd)
	j, _ := h.Job(id)
	to, moves := combat.S1Flight(gd, id, j, x, y, primary, calm, now)
	f.running = calm && j.Kind == job.Move && j.State == job.Goto && !j.Forced && j.PathI < len(j.Path)
	switch {
	case moves:
	case f.running:
		f.path = j.Path[j.PathI:]
		return f
	default: // it waits, or found no way: where would it go
		var ok bool
		if to.X, to.Y, ok = combat.S1GuardFleeGoal(gd, id, x, y, primary, foes, combat.S1FlightClearance(foes, x, y)); !ok {
			return f
		}
	}
	f.path, _ = h.FlightPath(id, to.X, to.Y)
	return f
}

func (f flight) preview(primary combat.Seen, foes []combat.Seen, x, y int) FlightPreview {
	here := combat.S1FlightClearance(foes, x, y)
	p := FlightPreview{Threat: primary.ID, Running: f.running, RouteFound: len(f.path) > 0, HereClearance: here}
	if !p.RouteFound {
		return p
	}
	to := f.path[len(f.path)-1]
	p.X, p.Y, p.PathLength = to.X, to.Y, len(f.path)
	p.EndClearance = combat.S1FlightClearance(foes, to.X, to.Y)
	p.PathClearance = combat.S1FlightPathClearance(foes, f.path, max(here, 1))
	p.Good = p.EndClearance >= here && p.PathClearance >= here-1
	return p
}

// GuardPreviewFlight is the flight of id from the nearest foe. An armed person
// has one too, though it would stand and fight. Nothing is told when a foe that
// counts is out of sight.
func GuardPreviewFlight(gd *combat.Guard, id entity.EntityID, _ job.Record, visible func(entity.EntityID) bool) (FlightPreview, bool) {
	h := combat.S1GuardH(gd)
	x, y, ok := h.Pos(id)
	if !ok || combat.S1GuardTiles(gd) == nil || h.Drafted(id) || combat.S1GuardIgnores(gd, id) {
		return FlightPreview{}, false
	}
	now, armed := h.Now(), h.FightsBack(id)
	until, shaken := combat.S1GuardFl(gd).Calm(id)
	calm := shaken && now < until && !armed
	primary, foes, recognized := GuardPreviewFlightFoes(gd, id, x, y, calm, now, visible)
	if primary.ID == 0 {
		return FlightPreview{}, false
	}
	p := flee(gd, id, x, y, primary, foes, calm, now).preview(primary, foes, x, y)
	p.NativeHandles = recognized && !armed
	return p, true
}

// CombatGuardPreviewFlightAfterUndraftOwn is the flight of a drafted person if
// it were released now, the foes that count, and whether path is its way.
func CombatGuardPreviewFlightAfterUndraftOwn(gd *combat.Guard, id entity.EntityID, visible func(entity.EntityID) bool, path []pathing.Point) (FlightPreview, []combat.Seen, bool, bool) {
	h := combat.S1GuardH(gd)
	x, y, ok := h.Pos(id)
	if !ok || combat.S1GuardTiles(gd) == nil || !h.Drafted(id) || combat.S1GuardIgnores(gd, id) {
		return FlightPreview{}, nil, false, false
	}
	now := h.Now()
	if until, shaken := combat.S1GuardFl(gd).Calm(id); shaken && now < until {
		return FlightPreview{}, nil, false, false // it may wait before it runs
	}
	animalR, raiderR := combat.Reach(false, false)
	threat, tx, ty, _ := gd.NearestThreat(id, x, y, animalR, raiderR)
	if threat == 0 || !visible(threat) {
		return FlightPreview{}, nil, false, false
	}
	primary := combat.Seen{ID: threat, X: tx, Y: ty}
	foes := slices.Clone(combat.S1GuardFlightThreats(gd, id, x, y, primary, now))
	if slices.ContainsFunc(foes, func(f combat.Seen) bool { return !visible(f.ID) }) {
		return FlightPreview{}, nil, false, false
	}
	var f flight
	if gx, gy, ok := combat.S1GuardFleeGoal(gd, id, x, y, primary, foes, combat.S1FlightClearance(foes, x, y)); ok {
		f.path, _ = h.FlightPath(id, gx, gy)
	}
	p := f.preview(primary, foes, x, y)
	p.NativeHandles = true
	return p, foes, len(path) > 0 && slices.Equal(path, f.path), true
}

// CombatGuardPreviewRouteClearanceOwn measures path against the foes that id
// would run from. With timed it also says whether the core would take the same
// way to that cell, or is on it.
func CombatGuardPreviewRouteClearanceOwn(gd *combat.Guard, id entity.EntityID, path []pathing.Point, visible func(entity.EntityID) bool, timed bool) (RouteClearance, bool) {
	h := combat.S1GuardH(gd)
	x, y, ok := h.Pos(id)
	if !ok || combat.S1GuardTiles(gd) == nil || h.Drafted(id) || combat.S1GuardIgnores(gd, id) {
		return RouteClearance{}, false
	}
	now := h.Now()
	until, shaken := combat.S1GuardFl(gd).Calm(id)
	calm := shaken && now < until && !h.FightsBack(id)
	primary, foes, _ := GuardPreviewFlightFoes(gd, id, x, y, calm, now, visible)
	if primary.ID == 0 {
		return RouteClearance{}, false
	}
	out := CombatRouteClearanceOwn(x, y, primary, foes, path)
	if !timed || len(path) == 0 {
		return out, true
	}
	if f := flee(gd, id, x, y, primary, foes, calm, now); f.running {
		out.ExactFlightRoute = slices.Equal(path, f.path)
	} else {
		end := path[len(path)-1]
		way, ok := h.FlightPath(id, end.X, end.Y)
		out.ExactFlightRoute = ok && slices.Equal(path, way)
	}
	return out, true
}

// GuardPreviewProspectiveRouteClearance measures path against every foe of the
// public list, for a person who looks reach cells ahead.
func GuardPreviewProspectiveRouteClearance(gd *combat.Guard, id entity.EntityID, path []pathing.Point, reach int, public func() []entity.EntityID) (RouteClearance, bool) {
	h := combat.S1GuardH(gd)
	x, y, ok := h.Pos(id)
	if !ok || combat.S1GuardTiles(gd) == nil || combat.S1GuardSt(gd) == nil || h.Drafted(id) || combat.S1GuardIgnores(gd, id) || reach <= 0 {
		return RouteClearance{}, false
	}
	now, sight := h.Now(), combat.S1StrikesSight(combat.S1GuardSt(gd))
	var primary combat.Seen
	var foes []combat.Seen
	best := 0
	for _, fid := range public() {
		fx, fy, ok := h.Pos(fid)
		if !ok || fid == id || !combat.S1GuardPotentialFoe(gd, fid, now) {
			continue
		}
		f := combat.Seen{ID: fid, X: fx, Y: fy}
		foes = append(foes, f)
		d := weapon.Distance(x, y, fx, fy)
		if d <= reach && (primary.ID == 0 || d < best || d == best && fid < primary.ID) && sight.Line(x, y, fx, fy) {
			primary, best = f, d
		}
	}
	if primary.ID == 0 {
		return RouteClearance{}, false
	}
	return CombatRouteClearanceOwn(x, y, primary, foes, path), true
}
