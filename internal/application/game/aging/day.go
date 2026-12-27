// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package aging

import (
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/pawngen"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
)

// Role is what a person is to the colony.
type Role uint8

const (
	// Record is everyone the colony does not hold: raiders, visitors and
	// off-map kin. They keep the age they were made with.
	Record Role = iota
	Colonist
	// Held is the colony's prisoner.
	Held
	// Taken is a colonist others hold: it ages and ails, and the colony
	// hears nothing of it.
	Taken
)

// Roster is who the game tracks one by one, wherever they are, and how a
// day changes them.
type Roster interface {
	// Lives hands over everyone in a fixed order: the open maps in map
	// order, each bound as the current map while its colonists, then its
	// raiders and prisoners pass, ascending; then the stash, people and
	// animals, ascending.
	Lives(person func(entity.EntityID), beast func(entity.EntityID, *animal.State))
	Role(id entity.EntityID) Role
	// Asleep reports id in a stasis casket or the ship's.
	Asleep(id entity.EntityID) bool
	// AgeRate returns id's biological ageing rate in permille (0..10000).
	AgeRate(id entity.EntityID) int32
	SetBio(id entity.EntityID, p pawngen.Pawn)
	RebuildStats(id entity.EntityID)
}

// Day is the one owner of daily age: it acts on the hour, once for the whole
// colony, and gives each colonist and prisoner, at home, downed, travelling,
// held or asleep, each biological day of the calendar (every day by default,
// 60 a year on a longer one) at its own hour (id % 24), so changing place
// never skips or repeats one. Each has it on their own map, in Lives' order:
// a birthday's message, and the job a collapse drops, belong there. An animal
// asleep in a casket has its birth moved on a calendar day, exact to the day:
// no save keeps when it lay down.
func Day(h Host, now uint64, policy ...clock.CalendarPolicy) {
	if now%clock.TicksPerHour != 0 {
		return
	}
	person := clock.Policy(policy...).BiologicalDayDue(now)
	hour := func(id entity.EntityID) bool {
		return (now+clock.TicksPerDay-uint64(id%24)*clock.TicksPerHour)%clock.TicksPerDay == 0
	}
	h.Lives(func(id entity.EntityID) {
		if person && hour(id) && h.Role(id) != Record {
			LiveDay(h, id, now)
		}
	}, func(id entity.EntityID, a *animal.State) {
		if a.Born != 0 && hour(id) && h.Asleep(id) {
			if age := int64(now - a.Born); age > 0 {
				a.Born = animal.BornAt(now, uint64(max(age-clock.TicksPerDay, 0)))
			}
		}
	})
}

// LiveDay is one biological day of id: in stasis only its chronological age
// moves (wiki: Cryptosleep casket), awake it ages at its biological age rate
// stat, and a crossed birthday rebuilds its stats (the age bands, which only
// someone with a colonist's stats has) and rolls the age conditions.
func LiveDay(h Host, id entity.EntityID, now uint64) {
	if v, ok := h.Vital(id); !ok || v.Status == health.Dead {
		return
	}
	p := h.Bio(id)
	if h.Asleep(id) {
		p.StasisDays++
		h.SetBio(id, p)
		return
	}
	rate := pawngen.BiologicalAgeRate(h.AgeRate(id))
	if rate == 0 {
		return
	}
	birthday := p.AdvanceBiologicalDay(rate)
	h.SetBio(id, p)
	if birthday > 0 {
		h.RebuildStats(id)
		Birthday(h, id, now)
	}
}

// colonists counts the living colonists, at home, travelling or asleep.
func colonists(h Host) int {
	n := 0
	h.Lives(func(id entity.EntityID) {
		if v, ok := h.Vital(id); ok && v.Status != health.Dead && h.Role(id) == Colonist {
			n++
		}
	}, func(entity.EntityID, *animal.State) {})
	return n
}
