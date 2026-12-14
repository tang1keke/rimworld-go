// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/sim/entity"
)

// AutoEngage makes an idle drafted pawn attack the nearest hostile it can
// hit from where it stands (CBT-2: any hostile, not only one attacking a
// colonist: raiders, manhunters, mechanoids, insects; found through the
// creature index within the weapon's reach, never a scan of every
// creature), or a settlement's turret in reach when no creature is nearer
// (MAP-13; a colony's own turret never is one). It also runs the pawn's
// auto-undraft timer (Drafts.idle): it is called only while the pawn
// stands idle.
func (s *Strikes) AutoEngage(id entity.EntityID) {
	h := s.h
	now := h.Now()
	if s.drafts != nil && s.drafts.idle(id, now, func() bool { return s.Threatened(now) }) {
		return // released: nothing on the map for AutoUndraft ticks (draft.go)
	}
	if !h.CanViolence(id) || s.drafts != nil && !s.drafts.FireAtWill(id) {
		return // DEF-4: fire at will off, it shoots only when ordered
	}
	px, py, _ := h.Pos(id)
	d := s.gear.Reach(id, h.Weapon(id)) // CBT-3: as made; a shield belt's wearer only clubs
	s.seen = h.Near(px, py, d.Range+1, Animals|Raiders, s.seen[:0])
	best, bestSq := entity.EntityID(0), 1<<62
	for _, c := range s.seen {
		sq := (c.X-px)*(c.X-px) + (c.Y-py)*(c.Y-py)
		if sq > bestSq || sq == bestSq && c.ID > best || !s.foeID(c.ID, now) || !s.sight.CanHit(px, py, d, c.X, c.Y) {
			continue
		}
		best, bestSq = c.ID, sq
	}
	bx, by, _ := h.Pos(best)
	if tid, tx, ty, ok := s.turrets.hostileInReach(px, py, d, s.sight); ok && (best == 0 || weapon.Distance(px, py, tx, ty)+SwitchMargin <= weapon.Distance(px, py, bx, by)) {
		best, bx, by = tid, tx, ty
	}
	if best == 0 {
		return
	}
	if s.drafts != nil && s.drafts.tac != nil && s.drafts.tac.TakeCover(id, best, px, py, d, bx, by) {
		return // CBT-4: fire at will steps into adjacent cover first
	}
	rec := job.Record{Kind: job.Attack, Target: best, TX: bx, TY: by, WorkLeft: AimTicks(s.h, id, d)}
	if s.drafts != nil && s.drafts.Holding(id) {
		rec.State = job.Do // in reach from its tile: no step towards it
		h.SetJob(id, rec)
		return
	}
	h.StartJob(id, rec)
}

// AttackVerb is the order menu's verb for an attack with a ranged weapon
// or in melee ("Shoot ", "Melee attack "; the target's name follows).
func AttackVerb(ranged bool) string {
	if ranged {
		return "Shoot "
	}
	return "Melee attack "
}

// Ordered reports whether humanlike id may be attacked on a drafted
// colonist's order: a raider on its feet, or one lying downed (CBT-2:
// only an order goes for a downed one, as in vanilla; Do keeps at it).
func (s *Strikes) Ordered(id entity.EntityID) bool { return s.h.StandingRaider(id) || s.h.Lying(id) }

// foeID reports creature id hostile to the colony: a raider on its feet
// or a hostile animal (foe).
func (s *Strikes) foeID(id entity.EntityID, now uint64) bool {
	if a, ok := s.h.Animal(id); ok {
		return s.foe(a, now) || !a.Downed && !animal.StateDead(a) && s.h.PackEnemy(0, id)
	}
	return s.h.StandingRaider(id)
}

// foe reports animal a hostile to the colony (CBT-2): alive, wild (or a
// tame manhunter, EAI-0) and awake, and attacking the colony, enraged
// (manhunter), a mechanoid or a hive insect.
func (s *Strikes) foe(a animal.State, now uint64) bool {
	if animal.StateDead(a) || a.Tame && a.Manhunter <= now || a.Dormant { // a tame manhunter is a foe (EAI-0)
		return false
	}
	_, hidden := faction.Creature(a.Species)
	return s.h.Hostile(a) || a.Manhunter > now || hidden
}

// Threatened reports a hostile anywhere on the map: a raider on its feet,
// a hostile animal or a settlement's turret that can still fire (a scan of
// the raiders and animals; the auto-undraft timer asks once in threatEvery
// ticks per pawn).
func (s *Strikes) Threatened(now uint64) bool {
	h := s.h
	for _, rid := range h.RaiderIDs() {
		if h.StandingRaider(rid) {
			return true
		}
	}
	if s.threats != nil {
		if s.threats.AnyThreatAnimal(now) {
			return true
		}
	} else {
		for _, aid := range h.AnimalIDs() {
			if s.foeID(aid, now) {
				return true
			}
		}
	}
	return s.turrets.hostileLive()
}

// LiveFoe is the same hostility rule as foe, evaluated without copying
// a calm animal's detached record.
func LiveFoe(a *animal.Live, now uint64, hostile func(animal.State) bool) bool {
	if a.Dead() || a.Tame && a.Manhunter <= now || a.Dormant {
		return false
	}
	_, hidden := faction.Creature(a.Species)
	return a.Manhunter > now || hidden || a.Mode == animal.Attack && a.Target != 0 && hostile(a.State())
}

// AttackCandidate filters current attack intent before collecting positions.
func AttackCandidate(a *animal.Live) bool {
	return a != nil && a.Mode == animal.Attack && a.Target != 0
}
