// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts

import (
	"rimworld-go/api/internal/facet"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/application/game/store"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
)

func (p *place) meta() event.Meta { return event.Meta{Map: p.ID} }

func (p *place) thing(verb event.Kind, id entity.EntityID, what string, x, y int) {
	p.h.queue.Thing(event.Thing{Metadata: p.meta(), Verb: verb, ID: uint64(id), What: what, X: x, Y: y})
}

// mark reports a mark of kind on target going on or off.
func (p *place) mark(target uint64, kind behavior.DesignationKind, x, y int, was, now bool) {
	verb := event.KindDesignationAdded
	switch {
	case was == now:
		return
	case was:
		verb = event.KindDesignationRemoved
	}
	p.h.queue.Designation(event.Designation{Metadata: p.meta(), Verb: verb, TargetID: target, What: string(kind), X: x, Y: y})
}

// jobKey is the key of the real job a record holds, "" for none or a free-time
// behaviour: a pawn with no job is idle.
func jobKey(r *job.Record) string {
	if r == nil || r.State == job.Idle || r.Kind == job.None || r.Kind.IsIdle() {
		return ""
	}
	return r.Kind.String()
}

// heldJob is jobKey without a record that only keeps a failure for the retry:
// that job has ended, or it never began.
func heldJob(r *job.Record) string {
	if r != nil && r.State == job.Fail {
		return ""
	}
	return jobKey(r)
}

// otherAssignment recognizes a new job of the same kind. Path and work left are
// progress of the old one.
func otherAssignment(was, now *job.Record) bool {
	if !now.Active() {
		return false
	}
	return !was.Active() || was.Target != now.Target || was.TX != now.TX || was.TY != now.TY ||
		was.Dest != now.Dest || was.DestX != now.DestX || was.DestY != now.DestY ||
		was.BillIndex != now.BillIndex || was.Forced != now.Forced
}

func (p *place) job(id entity.EntityID, before, after *job.Record) {
	h := p.h
	if h.wants.work && h.acct.pawn == id && h.acct.place == p {
		h.settleAccount()
	}
	if h.wants.jobs {
		p.jobOutcome(id, before, after)
	}
	h.orders.job(p, id, before, after)
	was, now := heldJob(before), heldJob(after)
	if was == now && (was == "" || !otherAssignment(before, after)) {
		return
	}
	if h.wants.pawns {
		p.seen.busy = append(p.seen.busy, id)
	}
	if !h.wants.jobs {
		return
	}
	if was != "" {
		h.queue.JobEnded(event.JobEnded{Metadata: p.meta(), PawnID: uint64(id), Job: was, Idle: now == ""})
	}
	if now != "" {
		h.queue.JobStarted(event.JobStarted{Metadata: p.meta(), PawnID: uint64(id), Job: now})
	}
}

// jobOutcome reports the first change of a job into Complete or Fail.
func (p *place) jobOutcome(id entity.EntityID, before, after *job.Record) {
	if before == nil || jobKey(after) == "" || before.Kind != after.Kind || before.State == after.State {
		return
	}
	switch after.State {
	case job.Complete:
		p.h.queue.JobCompleted(event.JobCompleted{Metadata: p.meta(), PawnID: uint64(id), Job: after.Kind.String(), TargetID: uint64(after.Target)})
	case job.Fail:
		p.h.queue.JobFailed(event.JobFailed{Metadata: p.meta(), PawnID: uint64(id), Job: after.Kind.String(), TargetID: uint64(after.Target), FailReason: after.Fail.String()})
	}
}

func (p *place) stack(id entity.EntityID, before, after *item.Stack) {
	h := p.h
	if h.wants.work && h.acct.pawn != 0 && h.acct.place == p {
		h.acct.note(id, before, after)
	}
	if h.wants.items {
		p.itemFact(id, before, after)
	}
	if h.wants.marks {
		at := after
		if at == nil {
			at = before
		}
		p.mark(uint64(id), behavior.DesignationHaul, at.X, at.Y, before != nil && before.HaulMarked, after != nil && after.HaulMarked)
	}
}

func (p *place) itemFact(id entity.EntityID, before, after *item.Stack) {
	verb := event.KindItemChanged
	switch {
	case before == nil:
		verb = event.KindItemAdded
	case after == nil:
		verb = event.KindItemRemoved
	}
	if !p.h.queue.Wants(verb) {
		return
	}
	m := p.itemMutation(before, after)
	if verb == event.KindItemChanged && before.Kind == after.Kind && before.Qty == after.Qty {
		if m.Fields == 0 {
			return
		}
		m.PhysicalOnly = true
	}
	at := after
	if at == nil {
		at = before
	}
	unchanged := p.itemUnchanged(before, after)
	if m.PhysicalOnly {
		if m.Fields&event.ItemMutationCapacity != 0 {
			unchanged |= event.ItemCapacityWakeOnly
		}
	} else {
		m.Fields |= event.ItemMutationStock
		if p.noBills() {
			unchanged |= event.ItemBillDomainEmpty
		}
	}
	p.h.queue.Thing(event.Thing{Metadata: p.meta(), Verb: verb, ID: uint64(id), What: at.Kind.String(), X: at.X, Y: at.Y, ItemUnchanged: unchanged, ItemMutation: &m})
}

// looseCell numbers the cell a stack lies on, 0 for a carried or missing one.
func looseCell(st *item.Stack) uint64 {
	if st == nil || st.Carrier != 0 || st.X < 0 || st.Y < 0 {
		return 0
	}
	return (uint64(uint32(st.Y))<<32 | uint64(uint32(st.X))) + 1
}

func (p *place) itemMutation(before, after *item.Stack) event.ItemMutation {
	var m event.ItemMutation
	from, to := looseCell(before), looseCell(after)
	if from != to {
		m.Fields |= event.ItemMutationGround
		m.BeforeCell, m.AfterCell = from, to
	}
	amount := before != nil && after != nil && (before.Qty != after.Qty || before.Kind != after.Kind)
	if from != to || amount {
		// A top-up or a move within a zone changes which cells still take
		// something while the number of occupied slots stays.
		if was, now := p.capacityZone(before), p.capacityZone(after); was != now || was != 0 {
			m.Fields |= event.ItemMutationCapacity
		}
	}
	if (before == nil || after == nil || before.X != after.X || before.Y != after.Y) && p.sees(before) != p.sees(after) {
		m.Fields |= event.ItemMutationMembership
	}
	if before == nil || after == nil {
		m.Fields |= event.ItemMutationPosition | event.ItemMutationStorage | event.ItemMutationDesignation
		return m
	}
	if before.X != after.X || before.Y != after.Y || before.Carrier != after.Carrier {
		m.Fields |= event.ItemMutationPosition
	}
	if before.Forbidden != after.Forbidden || before.Unclaimed != after.Unclaimed || before.HaulMarked != after.HaulMarked {
		m.Fields |= event.ItemMutationDesignation
	}
	if p.storageChanged(before, after) {
		m.Fields |= event.ItemMutationStorage
	}
	return m
}

func (p *place) sees(st *item.Stack) bool { return st != nil && !facet.Fogged(p.M, st.X, st.Y) }

// capacityZone is the storage zone a loose stack takes a slot of, but no grave.
func (p *place) capacityZone(st *item.Stack) zone.ID {
	if st == nil || st.Carrier != 0 {
		return 0
	}
	zones := game.S1MapZones(p.M)
	if id, ok := zones.At(st.X, st.Y); ok {
		if z, ok := zones.Zone(id); ok && z.Kind.Settings() && z.Kind != zone.KindGrave {
			return id
		}
	}
	return 0
}

// storageChanged reports that a written stack is stored otherwise than before:
// in another zone, allowed there or not, in another slot of a shelf, or taken by
// another of the default stockpiles.
func (p *place) storageChanged(before, after *item.Stack) bool {
	moved := looseCell(before) != looseCell(after)
	policy := before.Kind != after.Kind || before.Rotten() != after.Rotten() || before.Tainted() != after.Tainted() ||
		before.Quality != after.Quality || before.Wear != after.Wear || before.Stuff != after.Stuff
	if !moved && !policy {
		return false
	}
	wasZone, wasIn := p.admission(before)
	isZone, isIn := p.admission(after)
	if wasZone != isZone || wasIn != isIn || moved && (p.slotCell(before) || p.slotCell(after)) {
		return true
	}
	if policy {
		_, stock := game.S1StockpileProto(0)
		_, dump := game.S1StockpileProto(game.StockpileVariantDump)
		return stock.AllowsStack(*before) != stock.AllowsStack(*after) || dump.AllowsStack(*before) != dump.AllowsStack(*after)
	}
	return false
}

func (p *place) admission(st *item.Stack) (zone.ID, bool) {
	if st.Carrier != 0 {
		return 0, false
	}
	zones := game.S1MapZones(p.M)
	if id, ok := zones.At(st.X, st.Y); ok {
		if z, ok := zones.Zone(id); ok && z.Kind.Storage() {
			return id, z.AllowsStack(*st)
		}
	}
	return 0, false
}

// slotCell reports that a stack lies in a piece of furniture with slots.
func (p *place) slotCell(st *item.Stack) bool {
	if st.Carrier != 0 {
		return false
	}
	_, ok := store.ProfileKind(zone.ProfileAt(game.S1MapZones(p.M), st.X, st.Y))
	return ok
}

// itemUnchanged names what of graves, stockpiles, fires and troughs this write
// cannot have touched. A carried corpse can go into a grave without taking a
// slot, so corpses rule out nothing.
func (p *place) itemUnchanged(before, after *item.Stack) (out event.ItemUnchangedFacts) {
	either := func(f func(item.Kind) bool) bool {
		return before != nil && f(before.Kind) || after != nil && f(after.Kind)
	}
	if either(item.Kind.IsCorpse) {
		return 0
	}
	out = event.ItemGraveInputsUnchanged
	if p.capacityZone(before) == p.capacityZone(after) {
		out |= event.ItemStockpileSlotsUnchanged
	}
	if !either(func(k item.Kind) bool { return industry.FuelTicks(k) > 0 }) {
		out |= event.ItemFuelInputsUnchanged
	}
	if !either(func(k item.Kind) bool {
		return k.IsFood() || animal.PlantFeed(k) || k == item.Straw || k == item.Hay || k == item.Kibble || k == item.Meat || k == item.Fish
	}) {
		out |= event.ItemTroughInputsUnchanged
	}
	return out
}

// benches keeps whether some bench stands in sight, until a building or the fog
// changes.
type benches struct {
	known          bool
	buildings, fog uint64
	any            bool
}

// noBills reports that no building in sight can have a bill.
func (p *place) noBills() bool {
	store, fog := game.S1MapBldgs(p.M), game.S1FogStateVer(game.S1MapFog(p.M))
	c := &p.benches
	if c.known && c.any && c.buildings == store.Ver() && c.fog == fog {
		return false
	}
	*c = benches{known: true, buildings: store.Ver(), fog: fog}
	bills := game.S1Craft(p.G).Bills
	for _, id := range game.S1MapBldgIDs(p.M) {
		b := store.Ref(id)
		if b != nil && (construction.DefOf(b.Kind).Bench || len(bills.Of(id)) != 0) && !facet.Fogged(p.M, b.X, b.Y) {
			c.any = true
			break
		}
	}
	return !c.any
}

func (p *place) frameWrite(id entity.EntityID, before, after *construction.Frame) {
	h := p.h
	if before != nil && after != nil && h.orders.any() {
		h.orders.supplied(p, id, before, after)
	}
	switch {
	case after == nil:
		p.built, p.frame = id, *before
		p.thing(event.KindFrameRemoved, id, before.Kind.String(), before.X, before.Y)
	case before == nil:
		p.thing(event.KindFrameAdded, id, after.Kind.String(), after.X, after.Y)
	case before.Kind.String() != after.Kind.String() || before.Stuff != after.Stuff || before.Facing != after.Facing || before.X != after.X || before.Y != after.Y:
		p.thing(event.KindFrameChanged, id, after.Kind.String(), after.X, after.Y)
	}
	if after != nil && after.Rebuild && (before == nil || !before.Rebuild) {
		p.rebuild(id, after)
	}
}

func (p *place) building(id entity.EntityID, before, after *construction.Building) {
	switch {
	case after == nil:
		p.thing(event.KindBuildingRemoved, id, before.Kind.String(), before.X, before.Y)
		p.mark(uint64(id), behavior.DesignationDeconstruct, before.X, before.Y, before.Deconstruct, false)
		return
	case before == nil:
		p.thing(event.KindBuildingAdded, id, after.Kind.String(), after.X, after.Y)
		if fr := &p.frame; p.built == id && fr.Reinstall == 0 {
			p.built = 0
			p.h.queue.BuildingConstructed(event.BuildingConstructed{Metadata: p.meta(), BuildingID: uint64(id), BuildingKind: fr.Kind.String(), Stuff: fr.Stuff.String(), X: fr.X, Y: fr.Y})
		}
	case before.Kind.String() != after.Kind.String() || before.Stuff != after.Stuff || before.Facing != after.Facing || before.X != after.X || before.Y != after.Y || before.Forbidden != after.Forbidden:
		p.thing(event.KindBuildingChanged, id, after.Kind.String(), after.X, after.Y)
	}
	p.mark(uint64(id), behavior.DesignationDeconstruct, after.X, after.Y, before != nil && before.Deconstruct, after.Deconstruct)
}

func (p *place) plant(id entity.EntityID, before, after *plant.Plant) {
	at := after
	switch {
	case after == nil:
		at = before
		p.thing(event.KindPlantRemoved, id, before.Species.String(), before.X, before.Y)
	case before == nil:
		p.thing(event.KindPlantAdded, id, after.Species.String(), after.X, after.Y)
	default:
		sameSite := before.Species.String() == after.Species.String() && before.X == after.X && before.Y == after.Y
		if !sameSite || before.Cut != after.Cut || before.Designated != after.Designated {
			p.h.queue.Thing(event.Thing{Metadata: p.meta(), Verb: event.KindPlantChanged, ID: uint64(id), What: after.Species.String(), X: after.X, Y: after.Y, PlantSiteUnchanged: sameSite})
		}
	}
	p.mark(uint64(id), behavior.DesignationHarvest, at.X, at.Y, before != nil && before.Designated, after != nil && after.Designated)
	p.mark(uint64(id), behavior.DesignationCut, at.X, at.Y, before != nil && before.Cut, after != nil && after.Cut)
}

// RestBand is 0 rested, 1 tired, 2 exhausted.
func RestBand(rest int) uint8 {
	switch {
	case rest <= needs.CriticalRest:
		return 2
	case rest <= needs.WakeRest/2:
		return 1
	}
	return 0
}

// HungerBand is 0 fed .. 4 starving.
func HungerBand(hunger int) uint8 { return uint8(needs.FightBand(hunger)) }

func (h *Hub) band(id entity.EntityID, need string, now, was uint8) {
	if now != was {
		h.queue.NeedBandChanged(event.NeedBandChanged{Metadata: event.Meta{Map: h.current()}, PawnID: uint64(id), Need: need, Band: now, From: was})
	}
}

func (h *Hub) need(id entity.EntityID, before, after *needs.Pair) {
	if before == nil || after == nil {
		return
	}
	if before.Hunger != after.Hunger {
		h.band(id, "hunger", HungerBand(after.Hunger), HungerBand(before.Hunger))
	}
	if before.Rest != after.Rest {
		h.band(id, "rest", RestBand(after.Rest), RestBand(before.Rest))
	}
}

func (h *Hub) vital(id entity.EntityID, before, after *health.Record) {
	at := event.Meta{Map: h.current()}
	switch {
	case before == nil:
		h.queue.PawnSpawned(event.PawnSpawned{Metadata: at, PawnID: uint64(id)})
	case after == nil:
		h.queue.PawnLife(event.PawnLife{Metadata: at, Verb: event.KindPawnDespawned, PawnID: uint64(id)})
	case before.Status != health.Downed && after.Status == health.Downed:
		h.queue.PawnLife(event.PawnLife{Metadata: at, Verb: event.KindPawnDowned, PawnID: uint64(id)})
	}
	if before != nil && after != nil && before.Status == health.Downed && after.Status == health.Alive {
		h.rose = id
	}
	if h.wants.body && after != nil {
		h.settled.hurt = append(h.settled.hurt, id)
	}
}
