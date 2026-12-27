// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package coreview

import (
	"slices"

	"rimworld-go/internal/application/game/care"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/craft"
	"rimworld-go/internal/application/game/gather"
	"rimworld-go/internal/application/game/herd"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/application/game/letters"
	"rimworld-go/internal/application/game/recreate"
	gameresearch "rimworld-go/internal/application/game/research"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/armor"
	"rimworld-go/internal/domain/combat/attack"
	"rimworld-go/internal/domain/combat/damage"
	"rimworld-go/internal/domain/combat/projectile"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// The functions of this file ask the core for its verdict and put it in the
// shape of the contract.

// NewAttackObserver reads the odds of attacks for one batch of questions.
func NewAttackObserver(s *combat.Strikes, public func(x, y int) bool) *AttackObserver {
	return &AttackObserver{strikes: *combat.S1ReadStrikes(s), public: public}
}

// ShotsDirectHitLower is the least chance, permille, that an aimed shot with
// report r reaches its target: whoever the core would let stop it on the way
// lowers it. Each roll is rounded down; misses that strike by luck do not count.
func ShotsDirectHitLower(s *combat.Shots, id, target entity.EntityID, ax, ay, tx, ty int, d weapon.Def, r attack.Report) int {
	prob := r.Total()
	if d.Speed <= 0 || prob <= 0 {
		return prob
	}
	sh := projectile.Shot{Owner: id, Target: target, Raider: combat.S1ShotsRaidersSide(s, id, false), Aimed: true}
	sh.Launch(ax, ay, tx, ty, d.Speed)
	// A target asked about elsewhere has left the cell it stands on.
	var gone entity.EntityID
	if x, y, ok := combat.S1ShotsH(s).Pos(target); ok && (x != tx || y != ty) {
		gone = target
	}
	for !sh.Arrived() {
		x, y, last := sh.Step()
		if last {
			break
		}
		if combat.S1SightBlocks(combat.S1StrikesSight(combat.S1ShotsSt(s)), x, y) {
			return 0
		}
		if attack.DistanceInterceptFactor(x-ax, y-ay) == 0 {
			continue // too close to the muzzle for a body to matter
		}
		if v, downed, ok := combat.S1Interceptor(s, x, y, id, gone); ok {
			prob = prob * (1000 - combat.S1InterceptChance(s, &sh, x, y, v, downed)) / 1000
			if prob == 0 {
				return 0
			}
		}
	}
	return prob
}

// BehaviorLetter is a letter of the core. It has no sender: letters that one
// of our mods asks for come with slice 22.
func BehaviorLetter(l letters.Letter) behavior.Letter {
	out := behavior.Letter{
		ID: l.ID, Tick: l.Tick, Until: l.Until, Kind: l.Kind,
		JoinPawnID: uint64(l.Join), WandererSeed: l.Wanderer,
		Demand: l.Demand, QuestID: l.Quest,
		Title: l.Title, TextKey: l.Msg.Format, TextArgs: l.Msg.Args(),
	}
	for _, c := range l.Choices {
		out.ChoiceKeys = append(out.ChoiceKeys, c.Key)
	}
	return out
}

// PrisonBedPresence answers whether the core has a bed for a prisoner.
func PrisonBedPresence(c *care.Care) func(entity.EntityID) bool {
	h := care.S1CareH(c)
	return func(id entity.EntityID) bool {
		x, y, ok := h.Pos(id)
		return ok && care.PrisonBedFor(c, id, x, y) != 0
	}
}

// FuelKindsOf lists what haulers bring to burner b, in the order they try.
func FuelKindsOf(b construction.Building) []item.Kind {
	k := industry.RefuelItem(b.Kind)
	if k == item.Wood {
		return []item.Kind{k, item.EmberOil}
	}
	return []item.Kind{k}
}

// TameCandidate reports that a handler of level l could tame a if it were
// marked.
func TameCandidate(a *animal.State, l int, now uint64) bool {
	m := *a
	m.TameMark = true
	return herd.Tameable(&m, l, now)
}

// GatheringsAdmission is what a party needs, term by term, and the core's word
// on whether it can start.
func GatheringsAdmission(g gather.Gatherings, now uint64) behavior.GatheringAdmission {
	h := gather.S1GatheringsH(&g)
	a := behavior.GatheringAdmission{MinGuests: gather.S1PartyMinColonists, MinMood: gather.S1PartyMinMood,
		Running: g.Running() != nil, Threat: h.ThreatActive(now), CanStart: g.PartyFits(now)}
	sum := 0
	for _, id := range gather.S1GatheringsGuests(g) {
		a.Guests = append(a.Guests, uint64(id))
		sum += h.Mood(id)
	}
	if len(a.Guests) > 0 {
		a.MeanMood = sum / len(a.Guests)
	}
	a.VenueX, a.VenueY, a.Venue = gather.S1GatheringsSpot(g, false)
	return a
}

// LabBenchTiers are the tiers of projects that bench b could do, and those it
// can do with the power it has.
func LabBenchTiers(l *gameresearch.Lab, bench entity.EntityID, b construction.Building) (compatible, usable uint8) {
	if !gameresearch.S1IsBench(b.Kind) {
		return 0, 0
	}
	for _, d := range gameresearch.S1LabBook(l).All() {
		if bit := uint8(1) << d.Bench; compatible&bit == 0 && l.CanWork(bench, b, d.Project) {
			compatible |= bit
			if gameresearch.S1Usable(l, bench, b, d.Project) {
				usable |= bit
			}
		}
	}
	return
}

// ViewOpportunities are the pieces id would go to for recreation, in its
// order, each with the cell it would take.
func ViewOpportunities(v recreate.View, id entity.EntityID) []Opportunity {
	var rows []Opportunity
	for _, j := range recreate.S1Choices(v, id) {
		if slices.ContainsFunc(rows, func(r Opportunity) bool { return r.ID == j.Dest }) {
			continue // another cell of the same piece
		}
		h := recreate.S1ViewH(&v)
		b, _ := h.Building(j.Dest)
		sp, _ := recreate.SpecOf(b.Kind)
		rows = append(rows, Opportunity{ID: j.Dest, Kind: b.Kind.String(), Joy: sp.Joy.String(), Job: j.Kind.String(), X: j.TX, Y: j.TY,
			NeedsPower: sp.Mode == recreate.Watch, Powered: h.Powered(j.Dest)})
	}
	return rows
}

// StruckBounds is what gets through the garments with the lowest and with the
// highest rolls.
func StruckBounds(worn []armor.Layer, on armor.Region, hit damage.Hit) (int, int) {
	return armor.Struck(worn, on, hit, func(int) int { return 0 }, nil).Amount,
		armor.Struck(worn, on, hit, func(n int) int { return n - 1 }, nil).Amount
}

// BillReady answers whether a person whose work is in mask has a bill to work
// on now.
func BillReady(s *craft.Shop, postponed func(id, bench entity.EntityID) bool) func(entity.EntityID, work.Mask) bool {
	return craft.S1BillReady(s, postponed)
}
