// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package rage

import (
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/sim/entity"
)

// A manhunter's foes (EAI-002): any standing person (a colonist, a guest
// or visitor, a raider, a prisoner) and the colony's tame animals, looked
// for through the creature index in widening rings, never a map scan. It
// prefers one it can reach on its own layer, then (an animal that breaks
// doors) one it could reach through doors, checking at most reachProbes
// candidates each (region checks); with none of those it goes for the
// nearest anyway (and breaks through to it: bash.go).
//
// Cost: a foe it cannot reach even through doors is not chased: bash.go
// marks it at once (no search), the animal waits, and on its next look it
// takes any reachable foe instead (TestUnreachableFoeIsSkipped).
//
// A hive insect roused by an intruder looks only at foes on its hive's
// ground (Fight.Guards); a struck one, or one with no hive, at the map. The
// ground is asked for only when it chooses, so it may follow a foe off it
// until its next look, which drops the foe with its path and its bash.
//
// Hysteresis: the foe is locked (Memory.Lock); it switches only when the
// foe is gone, or when, once lockTicks have passed since the lock, another
// is retargetMargin tiles closer (TestManhunterRetargetNoFlap). A rage
// with no foe in sight looks again only every animal.DecideEvery ticks.
const (
	// retargetMargin: how much closer another foe must be to switch.
	retargetMargin = 6
	// lockTicks: a foe is kept at least this long.
	lockTicks = 180
	// reachProbes: reach checks a look may spend.
	reachProbes = 6
)

// foeRings are the radii a manhunter looks within, nearest first; the
// last is the whole map.
func foeRings() [4]int { return [4]int{12, 32, 96, 1 << 14} }

// foeKinds: a manhunter's foes are people and animals.
const foeKinds = Pawns | Raiders | Animals

// isFoe keeps a foe of enraged animal s.Self: a standing person, or a
// living, standing tame animal other than itself, on the ground s.Self
// keeps to.
func isFoe(s Sight, o entity.EntityID) bool {
	if o == s.Self || o == 0 {
		return false
	}
	if s.Reach > 0 {
		if p := s.R.pos(o); weapon.Distance(p.X, p.Y, s.Post.X, s.Post.Y) > s.Reach {
			return false
		}
	}
	if a, ok := s.R.h.Animal(o); ok {
		if a.Dead() || a.Downed || a.Dormant {
			return false
		}
		if a.Tame || s.R.h.PackAnimal(o) {
			return true
		}
		if self, ok := s.R.h.Animal(s.Self); ok {
			mine, owned := faction.Creature(self.Species)
			other, foreign := faction.Creature(a.Species)
			if !foreign {
				return false
			}
			if owned {
				return faction.HiddenEnemies(mine, other)
			}
			return other == faction.MechHive // enraged wildlife threatens machines
		}
		return false
	}
	return s.R.h.StandingPawn(o)
}

// reachableFoe keeps a foe s.Self can reach, while probes last.
func reachableFoe(s Sight, o entity.EntityID) bool {
	r := s.R
	if !isFoe(s, o) || r.probes <= 0 {
		return false
	}
	r.probes--
	me, ok := r.h.Animal(s.Self)
	tame := ok && me.Tame
	return r.ReachesFoe(tame, r.pos(s.Self), r.pos(o))
}

// breachableFoe keeps a foe s.Self could reach through doors (the tame
// layer, which counts them open), while probes last.
func breachableFoe(s Sight, o entity.EntityID) bool {
	r := s.R
	if !isFoe(s, o) || r.probes <= 0 {
		return false
	}
	r.probes--
	return r.ReachesFoe(true, r.pos(s.Self), r.pos(o))
}

// pickFoe is the nearest foe s.Self at pos can reach, else (a door
// breaker) the nearest it could reach through doors, else the nearest at
// all (0: none it hunts); reach reports one of the first two.
func pickFoe(r *Rage, s Sight, pos Pos) (f entity.EntityID, reach bool) {
	s.Keep = reachableFoe
	if f = nearestFoe(r, pos, s, true); f != 0 {
		return f, true
	}
	if me, ok := r.h.Animal(s.Self); ok && !me.Tame && !animal.DefOf(me.Species).Hive {
		s.Keep = breachableFoe
		if f = nearestFoe(r, pos, s, true); f != 0 {
			return f, true
		}
	}
	s.Keep = isFoe
	return nearestFoe(r, pos, s, false), false
}

// nearestFoe is the nearest foe s keeps, ring by ring; probed stops once
// the reach probes are spent.
func nearestFoe(r *Rage, pos Pos, s Sight, probed bool) entity.EntityID {
	r.probes = reachProbes
	for _, rad := range foeRings() {
		if f, _, ok := r.h.Nearest(pos.X, pos.Y, rad, foeKinds, s); ok {
			return f
		}
		if probed && r.probes <= 0 {
			break
		}
	}
	return 0
}

// ThinkManhunter hunts the manhunter's foe (pickFoe, locked). It reports
// false once the rage has passed, or while no foe is left.
func (r *Rage) ThinkManhunter(id entity.EntityID, a *animal.State, now uint64) bool {
	if !a.Enraged(now) {
		if a.Manhunter != 0 {
			a.Manhunter, a.Target, a.Mode = 0, 0, animal.Wander
			r.m.Forget(id)
		}
		return false
	}
	look := (now+uint64(id))%animal.DecideEvery == 0
	s := Sight{R: r, Self: id, Now: now}
	held := isFoe(s, a.Target)
	if (look || !held && a.Mode == animal.Attack) && animal.DefOf(a.Species).Hive {
		s.Post.X, s.Post.Y, s.Reach = r.h.Guards(id, a.Manhunter)
		if held && !isFoe(s, a.Target) { // off its ground: the chase ends, way and bash with it
			held, a.Path, a.PathI = false, nil, 0
			r.m.Forget(id)
		}
	}
	if !held {
		a.Target = 0
		if a.Mode == animal.Attack || look { // a foe just fell: look at once; nobody about: on the decision beat
			retarget(r, s, a)
		}
	} else if look && (now >= r.m.Lock[id].Until || r.m.unreachable(id, a.Target, now)) {
		closer(r, s, a)
	}
	if a.Target == 0 {
		a.Mode = animal.Wander
		return false // nobody left standing: calm down for now
	}
	r.Chase(id, a, now)
	return true
}

// retarget locks the nearest foe (pickFoe) for animal s.Self.
func retarget(r *Rage, s Sight, a *animal.State) {
	id, now := s.Self, s.Now
	a.Target, _ = pickFoe(r, s, r.pos(id))
	if a.Target != 0 {
		a.Path, a.PathI = nil, 0
		r.m.lock(id, Lock{Foe: a.Target, Until: now + lockTicks})
		if bs, ok := r.m.Bash[id]; ok && bs.X < 0 {
			delete(r.m.Bash, id) // the unreachable mark was the old foe's
		}
	}
}

// closer switches animal s.Self to another foe retargetMargin tiles closer
// than its own, if there is one, or to any reachable one while its own is
// marked unreachable (bash.go).
func closer(r *Rage, s Sight, a *animal.State) {
	id, now := s.Self, s.Now
	pos := r.pos(id)
	f, reach := pickFoe(r, s, pos)
	if f == 0 || f == a.Target {
		return
	}
	fp, tp := r.pos(f), r.pos(a.Target)
	if reach && r.m.unreachable(id, a.Target, now) ||
		weapon.Distance(pos.X, pos.Y, fp.X, fp.Y)+retargetMargin <= weapon.Distance(pos.X, pos.Y, tp.X, tp.Y) {
		a.Target, a.Path, a.PathI = f, nil, 0
		delete(r.m.Bash, id) // a new foe: a new way to it
		r.m.lock(id, Lock{Foe: f, Until: now + lockTicks})
	}
}
