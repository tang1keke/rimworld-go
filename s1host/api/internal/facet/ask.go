// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/careread"
	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/rosterread"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/behavior"
)

// The functions of this file ask the core for its verdict and put it in the
// shape of the contract.

// medicalQueueReason is why op cannot join the patient's queue, "" when the
// core would take it.
func medicalQueueReason(g *game.Game, patient entity.EntityID, op body.Operation) string {
	if game.S1QueuesOperation(g, patient, op) {
		return ""
	}
	vital, ok := game.S1Vital(g).Get(patient)
	valid := game.S1IsPawn(g, patient) && ok && vital.Status != health.Dead
	admits := valid && op.Kind < body.NumOps && game.S1ViewBody(g, patient).CanOperate(op)
	if why := careread.QueueReason(valid, admits, game.S1OperationsOf(g, patient), op, game.S1MaxOperations); why != "" {
		return why
	}
	return "operation refused"
}

// behaviorFuelWanted reports that haulers would fill burner bid without an
// order (Game.assignRefuel). They fill a forbidden one too.
func behaviorFuelWanted(g *game.Game, bid entity.EntityID, b construction.Building) bool {
	spec, ok := industry.FuelSpec(b.Kind)
	if !ok || b.Deconstruct || b.NoAutoRefuel || b.Hostile || game.S1Fuel(g)[bid] >= spec.Below {
		return false
	}
	tanks := game.S1MapTanks(game.S1CurrentMap(g))
	return b.Kind != construction.FishTank || tanks != nil && tanks.WantsFeed(bid)
}

// animalHarvestFacts is what the body of a gives when it is killed now.
func animalHarvestFacts(g *game.Game, id entity.EntityID, a animal.State) behavior.AnimalHarvestFacts {
	def, clk := animal.DefOf(a.Species), game.S1Clock(g)
	yield := animal.CorpseYieldOf(a, uint64(clk.Now()), game.S1HerdOf(g).Careful(id), clk.Calendar())
	out := behavior.AnimalHarvestFacts{HarvestKnown: true, CorpseYieldPermille: yield, Predator: def.Predator, Explosive: def.Explosive}
	if animal.IsMech(a.Species) { // a wreck is taken apart, not butchered
		return out
	}
	st := item.Stack{Kind: item.CorpseAnimal, Animal: uint8(a.Species), Qty: 1, Carcass: item.Carcass{Yield: uint16(yield)}}
	meat, _ := animal.Butcher(st)
	out.MeatPotential, out.Edible = meat.Qty, animal.EdibleCorpse(st)
	if meat.Qty > 0 {
		out.MeatKind = meat.Kind.String()
	}
	return out
}

// animalViewsOf are the core's views of the animals that keep accepts.
func animalViewsOf(g *game.Game, keep func(id entity.EntityID, a animal.State, now uint64) bool) []game.AnimalView {
	now := uint64(g.Tick())
	var out []game.AnimalView
	for _, v := range game.S1AnimalViews(g) {
		if a, ok := game.S1MapAnimals(game.S1CurrentMap(g)).Get(v.ID); ok && keep(v.ID, a, now) {
			out = append(out, v)
		}
	}
	return out
}

// BehaviorSoilFacts is what the core's growers go by on cell (x, y): the
// fertility in percent (a hydroponics basin has its own), whether crops grow
// there this season, and whether one could be sown once any plant is gone.
func BehaviorSoilFacts(g *game.Game, x, y int) (fertility int, season, growable bool) {
	readBehaviorConstructionRooms(g, func() {
		fertility = game.S1MapTerr(game.S1CurrentMap(g)).At(x, y).Fertility()
		if basin, _ := game.S1BasinAt(g, x, y); basin {
			fertility = plant.HydroFertile
		}
		season, growable = game.S1GrowingSeason(g, x, y), game.S1SowableIgnoringPlant(g, x, y)
	})
	return
}

// behaviorPawnPackFactsAt is id's pack and what it still takes.
func behaviorPawnPackFactsAt(g *game.Game, id entity.EntityID, _ int32) behavior.PawnPackFacts {
	gear := game.S1SenseOf(g).Gear
	pack := gear.Pack(id)
	return rosterread.PackFacts(pack, pack.Grams(game.S1SkillStateContent(game.S1Sk(g)).Items), gear.Capacity(id), gear.Room(id))
}

// positionRoute is id's way to a new position close by, over known ground
// only. The core takes an order to a cell that another holds and then does not
// follow it, so nothing is told about such a cell. Anything else that is not
// certain is unknown as well.
func (g combatEvidenceRead) positionRoute(id entity.EntityID, p behavior.CombatParticipant, dest behavior.Cell) positionRoute {
	if !physicalTacticalActor(g.Game, id) || !p.CanViolence || !p.MovingKnown ||
		game.S1Fogged(g.Game, dest.X, dest.Y) || weapon.Distance(p.Cell.X, p.Cell.Y, dest.X, dest.Y) > combatPositionReach {
		return positionRoute{}
	}
	m := game.S1CurrentMap(g.Game)
	if owner, taken := game.S1MapReserve(m).TileOwner(dest.X, dest.Y); taken && owner != id {
		return positionRoute{}
	}
	from := p.Cell
	var path []pathing.Point
	if from != dest {
		if game.S1RestrictedRef(g.Game, id) != 0 {
			return positionRoute{}
		}
		r := combatPositionDomain
		x0, y0, x1, y1 := from.X-r, from.Y-r, from.X+r, from.Y+r
		if !fogRectVisible(game.S1MapFog(m), g.Width(), g.Height(), x0-1, y0-1, x1+1, y1+1) { // the path looks one cell further for fire
			return positionRoute{}
		}
		q := positionRouteQuery{Query: game.S1PathQuery(g.Game, id), x0: x0, y0: y0, x1: x1, y1: y1}
		var found bool
		if path, found = game.S1Searcher(g.Game).Find(q, from.X, from.Y, dest.X, dest.Y); !found {
			if x0 <= 0 && y0 <= 0 && x1 >= g.Width()-1 && y1 >= g.Height()-1 {
				return positionRoute{route: &behavior.CombatApproach{Known: true}, refusal: game.ReasonUnreachable}
			}
			return positionRoute{}
		}
		if len(path) == 0 || behavior.Cell(path[len(path)-1]) != dest || !positionRouteWithinDomain(q, from, path) {
			return positionRoute{}
		}
	}
	cells := make([]behavior.Cell, len(path))
	for i, c := range path {
		cells[i] = behavior.Cell(c)
	}
	timing := g.observedRouteTiming(id, behavior.PawnPathWitness{From: from, Path: cells}, false, true)
	if timing == nil || timing.End != dest {
		return positionRoute{}
	}
	return positionRoute{route: &behavior.CombatApproach{Known: true, Found: true, Path: cells, Timing: timing}}
}

// localMentalThreat reports a resident who has turned on the others, in sight.
func localMentalThreat(g *game.Game, id entity.EntityID) bool {
	p, ok := game.S1MapPositions(game.S1CurrentMap(g)).Get(id)
	return ok && game.S1Colonist(g, id) && game.S1StandingRaider(g, id) && !game.S1Fogged(g, p.X, p.Y)
}

// timingBlocker reports that another creature stands on a cell now. The
// core's own index moves creatures as it is brought up to date; this only
// looks who is there.
func (g combatEvidenceRead) timingBlocker(id entity.EntityID, to behavior.Cell) bool {
	at := combat.S1StrikesH(game.S1MapCombat(game.S1CurrentMap(g.Game)).Strikes).Near(to.X, to.Y, 0, combat.Everyone, nil)
	return slices.ContainsFunc(at, func(s combat.Seen) bool { return s.ID != id && game.S1Standing(g.Game, s.ID) })
}

// publicPathFoe reports a foe in sight; with timed also a resident who has
// turned on the others.
func publicPathFoe(g *game.Game, id entity.EntityID, timed bool) bool {
	m := game.S1CurrentMap(g)
	pos, ok := game.S1MapPositions(m).Get(id)
	if !ok || game.S1Fogged(g, pos.X, pos.Y) {
		return false
	}
	if game.S1MapAnimals(m).Ref(id) != nil {
		_, in := slices.BinarySearch(game.S1MapAnimalIDs(m), id)
		return in && combat.S1StrikesFoeID(game.S1MapCombat(m).Strikes, id, uint64(g.Tick()))
	}
	if _, in := slices.BinarySearch(game.S1MapRaiderIDs(m), id); in && game.S1IsRaider(g, id) && !game.S1Prison(g).Is(id) {
		return true
	}
	return timed && localMentalThreat(g, id)
}

// MentalThreat is the break of a resident who has turned on the others, whom
// it goes for, and whether an order to attack that cell would hit it.
func (h tacticalFighters) MentalThreat(id entity.EntityID) (string, entity.EntityID, bool) {
	g, m := h.g, game.S1CurrentMap(h.g)
	if !localMentalThreat(g, id) {
		return "", 0, false
	}
	p, _ := game.S1MapPositions(m).Get(id)
	target := game.S1Mind(g).Target(id)
	if pos, ok := game.S1MapPositions(m).Get(target); !ok || game.S1Fogged(g, pos.X, pos.Y) {
		target = 0
	}
	ordered := game.S1MapCombat(m).Strikes.OrderedAt(game.S1AnimalAt(g, p.X, p.Y), game.S1RaiderAt(g, p.X, p.Y), p.X, p.Y) == id
	return game.S1BreakKind(g, id).String(), target, ordered
}

// readRooms runs read with the rooms of m up to date. When the roster read
// has them already, its own copy serves again.
func (q *nativeFacilityRoomRead) readRooms(g *game.Game, m *game.S1MapState, read func()) {
	if q.shared != nil {
		q.shared.readRooms(g, m, read)
		return
	}
	readBehaviorConstructionRooms(g, read)
}

// CombatEvidenceReadContext keeps the attack odds of one tick for the next
// question of the same observation.
type CombatEvidenceReadContext struct {
	owner          *game.S1MapState
	tick, revision uint64
	observer       *coreview.AttackObserver
}

func (c *CombatEvidenceReadContext) prepare(g *game.Game) *coreview.AttackObserver {
	m, tick, revision := game.S1CurrentMap(g), uint64(g.Tick()), BehaviorReadRevision(g)
	if c != nil && c.observer != nil && c.owner == m && c.tick == tick && c.revision == revision {
		return c.observer
	}
	o := coreview.NewAttackObserver(game.S1MapCombat(m).Strikes, func(x, y int) bool { return !game.S1Fogged(g, x, y) })
	if c != nil {
		*c = CombatEvidenceReadContext{owner: m, tick: tick, revision: revision, observer: o}
	}
	return o
}
