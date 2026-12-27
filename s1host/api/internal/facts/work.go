// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts

import (
	"rimworld-go/api/internal/facet"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/care"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/event"
)

// account is what one pawn or animal does to the stacks while the core works
// for it. Moving, splitting and joining stacks cancels out per kind; what is
// left was made or used up.
type account struct {
	place   *place
	pawn    entity.EntityID
	source  string // "": what the job of the pawn says
	changes []change

	// Read at the first change, before the job's own end is written.
	job    job.Record
	crop   item.Kind // what the plant of a harvest yields
	urgent bool
}

// change is one stack and what became of its amount.
type change struct {
	id     entity.EntityID
	before item.Stack // Qty 0: it is new
	kind   item.Kind
	delta  int
	born   int // the amount it came with
	x, y   int // where it came
}

// Working says on whose account the stacks change from here on.
func (h *Hub) Working(id entity.EntityID, source string) {
	if !h.wants.work {
		return
	}
	h.settleAccount()
	h.acct.pawn, h.acct.source, h.acct.place = id, source, nil
	if id != 0 {
		h.acct.place = h.here()
	}
}

func (a *account) note(id entity.EntityID, before, after *item.Stack) {
	if len(a.changes) == 0 {
		a.open()
	}
	if before != nil {
		a.add(id, before, before.Kind, -before.Qty)
	}
	if after != nil {
		c := a.add(id, before, after.Kind, after.Qty)
		if before == nil {
			c.born, c.x, c.y = after.Qty, after.X, after.Y
		}
	}
}

func (a *account) add(id entity.EntityID, before *item.Stack, kind item.Kind, n int) *change {
	for i := range a.changes {
		if c := &a.changes[i]; c.id == id && c.kind == kind {
			c.delta += n
			return c
		}
	}
	c := change{id: id, kind: kind, delta: n}
	if before != nil {
		c.before = *before
	}
	a.changes = append(a.changes, c)
	return &a.changes[len(a.changes)-1]
}

func (a *account) open() {
	a.job, a.crop, a.urgent = job.Record{}, 0, false
	if a.source != "" {
		return
	}
	m := a.place.M
	r := game.S1MapJobs(m).Ref(a.pawn)
	if r == nil {
		return
	}
	a.job = *r
	switch r.Kind {
	case job.Harvest, job.Cut:
		if p := game.S1MapPlants(m).Ref(r.Target); p != nil {
			a.crop = plant.DefOf(p.Species).Yields
		}
	case job.Haul:
		a.urgent = game.S1HaulStateStore(game.S1MapHaul(m)).Urgent.Has(r.Target)
	}
}

// name is what the providers call the reason of a change, "" for work that
// neither makes nor uses up anything.
func (a *account) name() string {
	if a.source != "" {
		return a.source
	}
	switch a.job.Kind {
	case job.Harvest:
		return "harvest"
	case job.Cut:
		if a.job.Target != 0 {
			return "harvest"
		}
	case job.Mine:
		return "mining"
	case job.Refuel:
		return "refuel"
	case job.Surgery:
		return "surgery"
	case job.Eat:
		return "eating"
	case job.Bill:
		bills := game.S1Craft(a.place.G).Bills
		if list := bills.Of(a.job.Target); a.job.BillIndex >= 0 && a.job.BillIndex < len(list) &&
			bills.Book().DefOf(list[a.job.BillIndex].Recipe).Builds != 0 {
			return "sculpture"
		}
		return "craft"
	}
	return ""
}

// settleAccount tells what the changes so far come to and starts anew for the
// same pawn.
func (h *Hub) settleAccount() {
	a := &h.acct
	if len(a.changes) == 0 {
		return
	}
	a.place.On(func() {
		if a.urgent {
			h.tellStored(a)
		}
		if name := a.name(); name != "" {
			h.tellUsed(a, name)
			h.tellMade(a, name)
		}
	})
	clear(a.changes)
	a.changes = a.changes[:0]
}

func (a *account) total(kind item.Kind) (n int) {
	for i := range a.changes {
		if a.changes[i].kind == kind {
			n += a.changes[i].delta
		}
	}
	return n
}

// first reports that change i is the first of its kind.
func (a *account) first(i int) bool {
	for _, c := range a.changes[:i] {
		if c.kind == a.changes[i].kind {
			return false
		}
	}
	return true
}

func (h *Hub) tellUsed(a *account, name string) {
	for i := range a.changes {
		if !a.first(i) {
			continue
		}
		kind := a.changes[i].kind
		left := -a.total(kind)
		for j := i; j < len(a.changes) && left > 0; j++ {
			c := &a.changes[j]
			if c.kind != kind || c.delta >= 0 {
				continue
			}
			n := min(left, -c.delta)
			left -= n
			source := name
			if name == "surgery" && len(a.job.Route) != 0 && a.job.Route[0] == c.id {
				source = "medicine"
			}
			h.queue.ItemConsumed(event.ItemConsumed{Metadata: a.place.meta(), ItemID: uint64(c.id), ItemKind: kind.String(), Count: n, ActorID: uint64(a.pawn), Source: source})
			if name == "eating" && c.id == a.job.Target {
				h.orders.ate(a.place, a.pawn, &a.job, n, n*animal.StackNutrition(c.before))
			}
		}
	}
}

// tellMade tells every drop of new goods. One that filled a stack and spilled
// onto the next is one drop.
func (h *Hub) tellMade(a *account, name string) {
	stacks := game.S1MapStacks(a.place.M)
	for i := range a.changes {
		if !a.first(i) {
			continue
		}
		kind := a.changes[i].kind
		left := a.total(kind)
		for j := i; j < len(a.changes) && left > 0; j++ {
			c := &a.changes[j]
			if c.kind != kind || c.born == 0 {
				continue
			}
			n := c.born
			for k := j + 1; k < len(a.changes); k++ {
				if d := &a.changes[k]; d.kind == kind && d.born != 0 && d.x == c.x && d.y == c.y {
					n, d.born = n+d.born, 0
				}
			}
			n = min(n, left)
			left -= n
			e := event.ItemProduced{Metadata: a.place.meta(), ItemKind: kind.String(), Count: n, ActorID: uint64(a.pawn), Source: name, X: c.x, Y: c.y}
			if stacks.Has(c.id) {
				e.ItemID = uint64(c.id)
			}
			if name == "harvest" && kind == a.crop {
				e.HarvestPlantID = uint64(a.job.Target)
				if kind.IsFood() && h.queue.Wants(event.KindItemProduced) {
					e.HarvestFreeNutrition = a.freeNutrition(kind)
				}
			}
			h.queue.ItemProduced(e)
		}
	}
}

// freeNutrition is how much of the new food somebody can go and eat now.
func (a *account) freeNutrition(kind item.Kind) (sum int) {
	for i := range a.changes {
		if c := &a.changes[i]; c.kind == kind && c.delta > 0 {
			sum += min(facet.FreeNutrition(a.place.G, c.id), c.delta*kind.Nutrition())
		}
	}
	return sum
}

// tellStored tells that a stack to be fetched first is stored, if all of it
// lies where it is allowed. It may have joined other stacks.
func (h *Hub) tellStored(a *account) {
	if len(a.job.Pickups) != 0 {
		return
	}
	stacks := game.S1MapStacks(a.place.M)
	carried, stored := 0, 0
	var kind item.Kind
	for i := range a.changes {
		if c := &a.changes[i]; c.id == a.job.Target && c.before.Qty > 0 && c.before.Carrier == a.pawn {
			carried, kind = c.before.Qty, c.kind
		}
	}
	for i := range a.changes {
		c := &a.changes[i]
		if c.kind != kind {
			continue
		}
		st := stacks.Ref(c.id)
		if st == nil || st.Carrier != 0 || st.Forbidden || !game.S1InMatchingStockpile(a.place.G, *st) {
			continue
		}
		stored += st.Qty
		if c.before.Carrier == 0 {
			stored -= c.before.Qty
		}
	}
	if carried > 0 && stored == carried {
		h.queue.ItemStored(event.ItemStored{Metadata: a.place.meta(), ItemID: uint64(a.job.Target), ActorID: uint64(a.pawn), ItemKind: kind.String(), Count: stored, X: a.job.DestX, Y: a.job.DestY})
	}
}

func (h *Hub) harmed(at event.Meta, f game.S1Fact) {
	if f.Downed && f.Actor != 0 && game.S1Colonist(h.world.G, f.Target) && game.S1IsRaider(h.world.G, f.Actor) {
		h.queue.PawnDownedByRaid(event.PawnDownedByRaid{Metadata: at, PawnID: uint64(f.Target), RaiderID: uint64(f.Actor), X: f.X, Y: f.Y})
	}
	h.queue.DamageResolved(event.DamageResolved{Metadata: at, SourceID: uint64(f.Actor), TargetID: uint64(f.Target), TargetKind: f.Name, Amount: f.Count, HealthLeft: f.Left, Killed: f.Killed, Cause: f.Reason})
}

func destroyedBuilding(at event.Meta, id entity.EntityID, b *construction.Building, cause string) event.BuildingDestroyed {
	return event.BuildingDestroyed{
		Metadata: at, BuildingID: uint64(id), BuildingKind: b.Kind.String(), Stuff: b.Stuff.String(), Facing: b.Facing.String(), Cause: cause,
		KindID: uint8(b.Kind), FacingID: uint8(b.Facing), X: b.X, Y: b.Y, Hostile: b.Hostile, Ancient: b.Ancient, Ruin: b.Ruin,
		Foundation: construction.DefOf(b.Kind).Foundation,
	}
}

func (h *Hub) destroyed(at event.Meta, f game.S1Fact) {
	h.lost = loss{}
	if f.Reason == "damage" {
		h.lost = loss{at.Map, f.Target, f.Building}
	}
	h.queue.BuildingDestroyed(destroyedBuilding(at, f.Target, &f.Building, f.Reason))
}

// rebuild tells which frame the core laid for the building it just lost.
func (p *place) rebuild(id entity.EntityID, fr *construction.Frame) {
	l := &p.h.lost
	if l.id == 0 || l.mapID != p.ID || l.b.X != fr.X || l.b.Y != fr.Y {
		return
	}
	p.h.queue.BuildingRebuildCreated(event.BuildingRebuildCreated{Destroyed: destroyedBuilding(p.meta(), l.id, &l.b, "damage"), FrameID: uint64(id), FrameKind: fr.Kind.String(), X: fr.X, Y: fr.Y})
	*l = loss{}
}

// treated tells a tend with the bed the patient really lay in.
func (h *Hub) treated(at event.Meta, f game.S1Fact) {
	if !h.queue.Wants(event.KindPawnTreated) {
		return
	}
	g, m := h.world.G, game.S1CurrentMap(h.world.G)
	p, ok := game.S1MapPositions(m).Get(f.Target)
	d, doctor := game.S1MapPositions(m).Get(f.Actor)
	if !ok || !doctor || facet.Fogged(m, p.X, p.Y) || facet.Fogged(m, d.X, d.Y) {
		return
	}
	t := event.PawnTreatmentFacts{Patient: uint64(f.Target), Doctor: uint64(f.Actor), X: p.X, Y: p.Y}
	bed := game.S1NewCareBedsG(g).BedUnder(f.Target)
	if b := game.S1MapBldgs(m).Ref(bed); b != nil && care.IsMedicalBed(*b) && !facet.Fogged(m, b.X, b.Y) &&
		game.S1Care(g).Carry.Carrier(f.Target) == 0 && h.liesIn(m, f, p, bed, b) {
		t.MedicalBed, t.BedX, t.BedY = uint64(bed), b.X, b.Y
	}
	h.queue.PawnTreated(event.PawnTreated{Metadata: at, Treatment: t})
}

// liesIn reports that the patient occupies a place of the bed. An owner who
// passes over the bed does not; one who tends himself may stand up in it.
func (h *Hub) liesIn(m *game.S1MapState, f game.S1Fact, at game.Position, bed entity.EntityID, b *construction.Building) bool {
	slot := construction.BedSlot(*b, uint64(f.Target))
	if slot < 0 {
		return false
	}
	if x, y := construction.SleepCell(b.Kind, b.Facing, b.X, b.Y, slot); at.X != x || at.Y != y {
		return false
	}
	j, _ := game.S1MapJobs(m).Get(f.Target)
	v, _ := game.S1Vital(h.world.G).Get(f.Target)
	return v.Status == health.Downed || h.rose == f.Target || j.Kind == job.Sleep && j.State == job.Do && j.Target == bed ||
		f.Target == f.Actor && (j.Kind == job.Tend || j.Kind == job.EmergencyTend) && j.Target == f.Target && j.State == job.Do
}

func (h *Hub) carcass(at event.Meta, f game.S1Fact) {
	if !h.queue.Wants(event.KindAnimalCarcassCreated) {
		return
	}
	m := game.S1CurrentMap(h.world.G)
	st := game.S1MapStacks(m).Ref(f.Other)
	if st == nil || st.Kind != item.CorpseAnimal || st.Qty <= 0 || facet.Fogged(m, f.X, f.Y) || facet.Fogged(m, st.X, st.Y) {
		return
	}
	killer := f.Actor
	if p, ok := game.S1MapPositions(m).Get(killer); !ok || facet.Fogged(m, p.X, p.Y) {
		killer = 0
	}
	species := animal.Species(st.Animal)
	c := event.AnimalCarcassFacts{AnimalID: uint64(f.Target), KillerID: uint64(killer), CarcassID: uint64(f.Other), Species: species.String(),
		X: st.X, Y: st.Y, Quantity: 1, YieldPermille: int(st.Yield), Tame: f.Tame, Edible: animal.EdibleCorpse(*st)}
	if !animal.IsMech(species) {
		meat, _ := animal.Butcher(item.Stack{Kind: item.CorpseAnimal, Animal: st.Animal, Carcass: item.Carcass{Yield: st.Yield}, Qty: 1})
		if c.MeatPotential = meat.Qty; meat.Qty > 0 {
			c.MeatKind = meat.Kind.String()
		}
	}
	h.queue.AnimalCarcassCreated(event.AnimalCarcassCreated{Metadata: at, Carcass: c})
}
