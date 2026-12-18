// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package herd

import (
	"slices"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// Auto-slaughter (wiki: Animal husbandry (FOOD-3)): per species the player
// caps the tame herd by age and sex; once a day
// (CheckHour) each class over its cap has its surplus marked for
// slaughter, oldest first, with optional bonded and pregnant protections. Marked animals no longer count, and a mark is never
// lifted by the check, so a herd at its cap is left alone: the daily
// cadence and the one-way mark are the hysteresis (no mark and unmark
// flapping: TestAutoSlaughterNoFlap).
type Auto struct {
	h Host
	s *Settings
}

// Settings is the herd's saved state, kept by the game (gob): the
// auto-slaughter caps by species key (animal.Species.String()).
type Settings struct {
	Caps map[string]Caps
}

// Caps are one species' herd caps (-1: no cap).
// wiki: Animal husbandry (FOOD-3). The five caps are total, adult male,
// adult female, young male and young female; the last two flags decide
// whether pregnancy and bonding exclude a cull candidate.
type Caps struct {
	Males, Females, Young      int // legacy adult male/female and combined young caps
	Detailed                   bool
	Total                      int
	YoungMales, YoungFemales   int
	AllowPregnant, AllowBonded bool
}

// MigrateLegacyCaps preserves three-cap orders from v1-v22 saves.
// The five-cap fields were absent in those save versions.
// original tuning: -1 is the command protocol's unlimited sentinel.
func (s *Settings) MigrateLegacyCaps(version int) {
	if version >= 23 { // original tuning: development v22 saves predate the detailed caps
		return
	}
	for species, caps := range s.Caps {
		if caps.Detailed {
			continue
		}
		caps.Total, caps.YoungMales, caps.YoungFemales = -1, -1, -1
		s.Caps[species] = caps
	}
}

// CheckHour is the hour of the day the auto-slaughter check runs.
// original tuning: retain the existing daily check at 07:00.
const CheckHour = 7

// CheckTick reports tick now as the day's check tick.
func CheckTick(now uint64) bool { return now%clock.TicksPerDay == CheckHour*clock.TicksPerHour }

// Apply sets a species' caps from command.SetAutoSlaughter (Name the
// species key, X males, Y females, X2 young; -1 none, and all -1 drops
// the row); an unknown species is ignored.
func (au *Auto) Apply(c command.Command) {
	if _, ok := animal.ParseSpecies(c.Name); !ok || au.s == nil {
		return
	}
	// original tuning: mode 0 keeps the old command wire contract;
	// mode 1 carries the separate five caps and two exemption switches.
	if c.Mode > 1 {
		return
	}
	cp := Caps{Males: max(c.X, -1), Females: max(c.Y, -1), Young: max(c.X2, -1)}
	if c.Mode == 1 {
		cp = Caps{
			Males: max(c.X, -1), Females: max(c.Y, -1), Young: -1,
			Detailed: true, Total: max(c.Count, -1),
			YoungMales: max(c.X2, -1), YoungFemales: max(c.Y2, -1),
			AllowPregnant: c.Enabled, AllowBonded: c.Queue,
		}
	}
	// original tuning: the legacy empty order removes a policy. Detailed
	// settings remain editable even while every limit is unlimited.
	if !cp.Detailed && cp.Males < 0 && cp.Females < 0 && cp.Young < 0 {
		delete(au.s.Caps, c.Name)
		return
	}
	if au.s.Caps == nil {
		au.s.Caps = make(map[string]Caps)
	}
	au.s.Caps[c.Name] = cp
}

// Each calls fn for every capped species, in key order (the read model).
func (au *Auto) Each(fn func(key string, c Caps)) {
	if au.s == nil {
		return
	}
	keys := make([]string, 0, len(au.s.Caps))
	for k := range au.s.Caps {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fn(k, au.s.Caps[k])
	}
}

// class is an animal's auto-slaughter class.
type class uint8

const (
	classMale class = iota
	classFemale
	classYoung
)

// Check marks every capped species' surplus for slaughter (the daily
// check; the caller runs it at CheckTick). It returns how many it marked.
func (au *Auto) Check() int {
	if au.s == nil || len(au.s.Caps) == 0 {
		return 0
	}
	marked := 0
	au.Each(func(key string, c Caps) {
		s, _ := animal.ParseSpecies(key)
		marked += au.cull(s, c)
	})
	return marked
}

// cull marks the surplus of species s over caps c and returns how many.
func (au *Auto) cull(s animal.Species, c Caps) int {
	if c.Detailed {
		return au.cullDetailed(s, c)
	}
	return au.cullLegacy(s, c)
}

func (au *Auto) cullLegacy(s animal.Species, c Caps) int {
	h := au.h
	now := h.Now()
	var counts [3]int
	var cands [3][]entity.EntityID
	for _, id := range h.AnimalIDs() {
		a, ok := h.Animal(id)
		if !ok || a.Species != s || !a.Tame || a.Designated || animal.StateDead(a) {
			continue
		}
		k := classMale
		switch {
		case !grown(h, a, now):
			k = classYoung
		case a.Female:
			k = classFemale
		}
		counts[k]++
		if a.Bond == 0 && a.Pregnant == 0 {
			cands[k] = append(cands[k], id)
		}
	}
	marked, x, y := 0, 0, 0
	for k, cp := range [3]int{c.Males, c.Females, c.Young} {
		over := counts[k] - cp
		if cp < 0 || over <= 0 {
			continue
		}
		ids := cands[k]
		slices.SortStableFunc(ids, func(x, y entity.EntityID) int { return au.older(x, y) })
		for _, id := range ids[:min(over, len(ids))] {
			a, _ := h.Animal(id)
			a.Designated = true
			h.SetAnimal(id, a)
			if marked++; marked == 1 {
				x, y, _ = h.Pos(id)
			}
		}
	}
	if marked > 0 {
		h.Message(x, y, "Auto-slaughter (%s): %d marked for slaughter.", s.Label(), marked)
	}
	return marked
}

// older orders x before y when x is older (born earlier; Born 0, an adult
// from an older save, is oldest), ties by id. Born ticks may wrap below
// zero (animal.BornAt): ages are compared, not ticks.
func (au *Auto) older(x, y entity.EntityID) int {
	now := au.h.Now()
	ax, _ := au.h.Animal(x)
	ay, _ := au.h.Animal(y)
	dx, dy := age(ax, now), age(ay, now)
	switch {
	case dx > dy:
		return -1
	case dx < dy:
		return 1
	case x < y:
		return -1
	case x > y:
		return 1
	}
	return 0
}

// age is how long animal a has lived at now, in ticks (an adult from an
// older save, Born 0, the most).
func age(a animal.State, now uint64) uint64 {
	if a.Born == 0 {
		return 1 << 63
	}
	return now - a.Born
}

// CapCategory is the index of an animal in the five-cap population.
// wiki: Animal husbandry (FOOD-3); original tuning for array indices.
func CapCategory(adult bool, a animal.State) uint8 {
	if !a.Tame || animal.StateDead(a) {
		return 0
	}
	if adult {
		if a.Female {
			return 2
		}
		return 1
	}
	if a.Female {
		return 4
	}
	return 3
}

// Population counts living, unmarked animals and those eligible for culling.
// Index zero is the total; Marked is the number already designated.
type Population struct {
	Counts, Eligible [5]int
	Marked           int
}

func (p *Population) Add(category int, eligible, marked bool) {
	if marked {
		p.Marked++
		return
	}
	p.Counts[0]++
	p.Counts[category]++
	if eligible {
		p.Eligible[0]++
		p.Eligible[category]++
	}
}

// Plan returns the number to mark in each age/sex category and the
// additional total-only marks at index zero. The editor uses the same
// calculation as the daily check, without mutating simulation state.
// original tuning: category surpluses consume eligible animals first.
func (p Population) Plan(limits [5]int) [5]int {
	var plan [5]int
	remaining := 0
	for i := 1; i < len(plan); i++ {
		if overCap(p.Counts[i], limits[i]) {
			plan[i] = min(p.Counts[i]-limits[i], p.Eligible[i])
			remaining += plan[i]
		}
	}
	if overCap(p.Counts[0]-remaining, limits[0]) {
		plan[0] = min(p.Counts[0]-remaining-limits[0], p.Eligible[0]-remaining)
	}
	return plan
}

// cullDetailed applies the five independently enforced population caps.
// wiki: Animal husbandry (FOOD-3).
func (au *Auto) cullDetailed(s animal.Species, c Caps) int {
	h := au.h
	now := h.Now()
	limits := [5]int{c.Total, c.Males, c.Females, c.YoungMales, c.YoungFemales}
	var population Population
	type candidate struct {
		id       entity.EntityID
		category int
	}
	var eligible []candidate
	for _, id := range h.AnimalIDs() {
		a, ok := h.Animal(id)
		if !ok || a.Species != s || !a.Tame || animal.StateDead(a) {
			continue
		}
		category := int(CapCategory(grown(h, a, now), a))
		allowed := (a.Pregnant == 0 || c.AllowPregnant) && (a.Bond == 0 || c.AllowBonded)
		population.Add(category, allowed, a.Designated)
		if allowed && !a.Designated {
			eligible = append(eligible, candidate{id: id, category: category})
		}
	}
	plan := population.Plan(limits)
	if plan == ([5]int{}) {
		return 0
	}
	slices.SortStableFunc(eligible, func(a, b candidate) int { return au.older(a.id, b.id) })
	marked, x, y := 0, 0, 0
	mark := func(a candidate) bool {
		state, ok := h.Animal(a.id)
		if !ok || state.Designated {
			return false
		}
		state.Designated = true
		h.SetAnimal(a.id, state)
		marked++
		if marked == 1 {
			x, y, _ = h.Pos(a.id)
		}
		return true
	}
	for _, a := range eligible {
		if plan[a.category] > 0 && mark(a) {
			plan[a.category]--
		}
	}
	for _, a := range eligible {
		if plan[0] == 0 {
			break
		}
		if mark(a) {
			plan[0]--
		}
	}
	if marked > 0 {
		h.Message(x, y, "Auto-slaughter (%s): %d marked for slaughter.", s.Label(), marked)
	}
	return marked
}

func overCap(count, limit int) bool { return limit >= 0 && count > limit }
