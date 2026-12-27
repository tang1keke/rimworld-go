// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

// Queue is a simulation's event queue (ADR 0003): systems emit, the tick
// driver drains once the tick's systems have run. Each family of events is
// stored in its own reused column and one spine records the global emit
// order, so an emit allocates nothing once the columns have grown to the
// busiest tick. Sequence numbers are 1-based and restart at every Reset.
//
// The zero Queue is ready; it must not be copied once used and is owned by
// one simulation (no package variable).
type Queue struct {
	// Clock stamps each event with the tick it is emitted in.
	Clock func() uint64
	// Want, when set, says whether anyone takes a kind; an unwanted kind is
	// not stored.
	Want func(Kind) bool

	spine []slot
	seq   uint64

	spawned            []PawnSpawned
	died               []PawnDied
	lives              []PawnLife
	bands              []NeedBandChanged
	started            []JobStarted
	ended              []JobEnded
	completed          []JobCompleted
	failed             []JobFailed
	orders             []OrderProgress
	supplyDelivered    []OrderSupplyDelivered
	things             []Thing
	zones              []Zone
	marks              []Designation
	fires              []Fire
	raiders            []Raiders
	groups             []RaidGroup
	research           []ResearchCompleted
	incidentStarts     []IncidentStarted
	incidentEnds       []IncidentResolved
	days               []NewDay
	quadrums           []NewQuadrum
	years              []NewYear
	semantic           semanticFacts
	observations       []ObservationChanged
	observationBatches map[observationBatchKey]int
	observationRows    map[observationRowKey]observationRowLocation
}

// semanticFacts keeps completed native effects together in the single queue.
type semanticFacts struct {
	raidDown      []PawnDownedByRaid
	treated       []PawnTreated
	damage        []DamageResolved
	animalThreats []AnimalThreatChanged
	carcasses     []AnimalCarcassCreated
	mentalThreats []PawnMentalThreatChanged
	constructed   []BuildingConstructed
	destroyed     []BuildingDestroyed
	rebuilds      []BuildingRebuildCreated
	relations     []RelationshipChanged
	goodwill      []FactionGoodwillChanged
	produced      []ItemProduced
	consumed      []ItemConsumed
	stored        []ItemStored
	caravanIn     []CaravanEntered
	caravanOut    []CaravanLeft
	journeys      []CaravanJourney
}

type family uint8

const (
	famSpawned family = iota
	famDied
	famLife
	famBand
	famStarted
	famEnded
	famCompleted
	famFailed
	famThing
	famZone
	famMark
	famFire
	famRaiders
	famRaidGroup
	famResearch
	famIncidentStart
	famIncidentEnd
	famDay
	famQuadrum
	famYear
	famRaidDown
	famDamage
	famAnimalThreat
	famConstructed
	famDestroyed
	famRelationship
	famGoodwill
	famProduced
	famConsumed
	famStored
	famCaravanIn
	famCaravanOut
	famMentalThreat
	famOrderProgress
	famCarcassCreated
	famSupplyDelivered
	famRebuildCreated
	famCaravanJourney
	famPawnTreated
	famObservationChanged
)

// This index exists only while the original event queue is pending. It
// is cleared with the queue and never retains values or cursor state.
type observationBatchKey struct {
	mapID uint32
	tick  uint64
}
type observationRowKey struct {
	observationBatchKey
	facet uint32
	id    uint64
}
type observationRowLocation struct{ batch, row int }

// The complete-event ABI has a fixed 64 KiB cap. Each actual row is at
// most 85 JSON bytes (three unsigned integers and their keys). Bound
// this fact well below the existing cap, including metadata. Larger
// writes retain every exact row in additional ordinary FIFO facts.
const maxObservationChangesPerFact = 256

type slot struct {
	fam family
	idx int32
}

// Wants reports a kind is taken.
func (q *Queue) Wants(k Kind) bool { return q.Want == nil || q.Want(k) }

// Len is the number of events queued.
func (q *Queue) Len() int { return len(q.spine) }

func put[T any](q *Queue, col *[]T, f family, e T) {
	*col = append(*col, e)
	q.spine = append(q.spine, slot{f, int32(len(*col) - 1)})
}

func (q *Queue) meta(m Meta) Meta {
	q.seq++
	m.Sequence = q.seq
	if q.Clock != nil {
		m.Tick = q.Clock()
	}
	return m
}

// Each emit method stamps the event's Tick and Sequence and queues it when
// its kind is wanted.

func (q *Queue) PawnSpawned(e PawnSpawned) {
	if q.Wants(KindPawnSpawned) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.spawned, famSpawned, e)
	}
}

func (q *Queue) PawnDied(e PawnDied) {
	if q.Wants(KindPawnDied) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.died, famDied, e)
	}
}

func (q *Queue) PawnTreated(e PawnTreated) {
	if q.Wants(KindPawnTreated) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.treated, famPawnTreated, e)
	}
}

func (q *Queue) PawnDownedByRaid(e PawnDownedByRaid) {
	if q.Wants(KindPawnDownedByRaid) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.raidDown, famRaidDown, e)
	}
}

func (q *Queue) AnimalThreatChanged(e AnimalThreatChanged) {
	if q.Wants(KindAnimalThreatChanged) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.animalThreats, famAnimalThreat, e)
	}
}

func (q *Queue) AnimalCarcassCreated(e AnimalCarcassCreated) {
	if q.Wants(KindAnimalCarcassCreated) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.carcasses, famCarcassCreated, e)
	}
}

func (q *Queue) PawnMentalThreatChanged(e PawnMentalThreatChanged) {
	if q.Wants(KindPawnMentalThreatChanged) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.mentalThreats, famMentalThreat, e)
	}
}

func (q *Queue) DamageResolved(e DamageResolved) {
	if q.Wants(KindDamageResolved) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.damage, famDamage, e)
	}
}

func (q *Queue) BuildingConstructed(e BuildingConstructed) {
	if q.Wants(KindBuildingConstructed) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.constructed, famConstructed, e)
	}
}

func (q *Queue) BuildingDestroyed(e BuildingDestroyed) {
	if q.Wants(KindBuildingDestroyed) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.destroyed, famDestroyed, e)
	}
}

func (q *Queue) BuildingRebuildCreated(e BuildingRebuildCreated) {
	if q.Wants(KindBuildingRebuildCreated) {
		e.Destroyed.Metadata = q.meta(e.Destroyed.Metadata)
		put(q, &q.semantic.rebuilds, famRebuildCreated, e)
	}
}

func (q *Queue) RelationshipChanged(e RelationshipChanged) {
	if q.Wants(KindRelationshipChanged) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.relations, famRelationship, e)
	}
}

func (q *Queue) FactionGoodwillChanged(e FactionGoodwillChanged) {
	if q.Wants(KindFactionGoodwillChanged) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.goodwill, famGoodwill, e)
	}
}

func (q *Queue) ItemProduced(e ItemProduced) {
	if q.Wants(KindItemProduced) && e.Count > 0 {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.produced, famProduced, e)
	}
}

func (q *Queue) ItemStored(e ItemStored) {
	if q.Wants(KindItemStored) && e.ItemID != 0 && e.Count > 0 {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.stored, famStored, e)
	}
}

func (q *Queue) ItemConsumed(e ItemConsumed) {
	if q.Wants(KindItemConsumed) && e.Count > 0 {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.consumed, famConsumed, e)
	}
}

func (q *Queue) CaravanJourney(e CaravanJourney) {
	if q.Wants(KindCaravanJourney) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.journeys, famCaravanJourney, e)
	}
}

func (q *Queue) CaravanEntered(e CaravanEntered) {
	if q.Wants(KindCaravanEntered) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.caravanIn, famCaravanIn, e)
	}
}

func (q *Queue) CaravanLeft(e CaravanLeft) {
	if q.Wants(KindCaravanLeft) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.semantic.caravanOut, famCaravanOut, e)
	}
}

func (q *Queue) PawnLife(e PawnLife) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.lives, famLife, e)
	}
}

func (q *Queue) NeedBandChanged(e NeedBandChanged) {
	if q.Wants(KindNeedBandChanged) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.bands, famBand, e)
	}
}

func (q *Queue) JobStarted(e JobStarted) {
	if q.Wants(KindJobStarted) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.started, famStarted, e)
	}
}

func (q *Queue) JobEnded(e JobEnded) {
	if q.Wants(KindJobEnded) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.ended, famEnded, e)
	}
}

// OrderProgress uses the existing ordered native delivery queue. Unlike
// ordinary world facts, the provider's notification may be deferred.
func (q *Queue) OrderProgress(e OrderProgress) {
	if q.Wants(KindOrderProgress) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.orders, famOrderProgress, e)
	}
}

func (q *Queue) OrderSupplyDelivered(e OrderSupplyDelivered) {
	if q.Wants(KindOrderSupplyDelivered) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.supplyDelivered, famSupplyDelivered, e)
	}
}

func (q *Queue) JobCompleted(e JobCompleted) {
	if q.Wants(KindJobCompleted) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.completed, famCompleted, e)
	}
}

func (q *Queue) JobFailed(e JobFailed) {
	if q.Wants(KindJobFailed) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.failed, famFailed, e)
	}
}

func (q *Queue) Thing(e Thing) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.things, famThing, e)
	}
}

func (q *Queue) Zone(e Zone) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.zones, famZone, e)
	}
}

func (q *Queue) Designation(e Designation) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.marks, famMark, e)
	}
}

func (q *Queue) Fire(e Fire) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.fires, famFire, e)
	}
}

func (q *Queue) Raiders(e Raiders) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.raiders, famRaiders, e)
	}
}

func (q *Queue) RaidGroup(e RaidGroup) {
	if q.Wants(e.Verb) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.groups, famRaidGroup, e)
	}
}

func (q *Queue) ResearchCompleted(e ResearchCompleted) {
	if q.Wants(KindResearchCompleted) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.research, famResearch, e)
	}
}

func (q *Queue) IncidentStarted(e IncidentStarted) {
	if q.Wants(KindIncidentStarted) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.incidentStarts, famIncidentStart, e)
	}
}

func (q *Queue) IncidentResolved(e IncidentResolved) {
	if q.Wants(KindIncidentResolved) {
		e.Metadata = q.meta(e.Metadata)
		put(q, &q.incidentEnds, famIncidentEnd, e)
	}
}

func (q *Queue) NewDay(e NewDay) {
	if q.Wants(KindNewDay) {
		e.CalendarDate.Metadata = q.meta(e.CalendarDate.Metadata)
		put(q, &q.days, famDay, e)
	}
}

func (q *Queue) NewQuadrum(e NewQuadrum) {
	if q.Wants(KindNewQuadrum) {
		e.CalendarDate.Metadata = q.meta(e.CalendarDate.Metadata)
		put(q, &q.quadrums, famQuadrum, e)
	}
}

func (q *Queue) NewYear(e NewYear) {
	if q.Wants(KindNewYear) {
		e.CalendarDate.Metadata = q.meta(e.CalendarDate.Metadata)
		put(q, &q.years, famYear, e)
	}
}

// ObservationWrite compacts only invalidations (not semantic facts) by
// actual map, tick and row. A normal compound write has one fact;
// large writes retain the same exact rows in bounded FIFO chunks.
func (q *Queue) ObservationWrite(mapID uint32, change ObservationChange) {
	if change.Facet == 0 || change.Families == 0 || !q.Wants(KindObservationChanged) {
		return
	}
	key := observationBatchKey{mapID: mapID}
	if q.Clock != nil {
		key.tick = q.Clock()
	}
	row := observationRowKey{key, change.Facet, change.ID}
	if loc, ok := q.observationRows[row]; ok {
		q.observations[loc.batch].Changes[loc.row].Families |= change.Families
		return
	}
	at, ok := q.observationBatches[key]
	if !ok || len(q.observations[at].Changes) >= maxObservationChangesPerFact {
		if q.observationBatches == nil {
			q.observationBatches = make(map[observationBatchKey]int)
			q.observationRows = make(map[observationRowKey]observationRowLocation)
		}
		at = len(q.observations)
		q.observationBatches[key] = at
		put(q, &q.observations, famObservationChanged, ObservationChanged{Metadata: q.meta(Meta{Map: mapID})})
	}
	b := &q.observations[at]
	q.observationRows[row] = observationRowLocation{at, len(b.Changes)}
	b.Changes = append(b.Changes, change)
}

// Each calls fn with every queued event in emit order.
func (q *Queue) Each(fn func(Event)) {
	for _, s := range q.spine {
		switch s.fam {
		case famObservationChanged:
			fn(q.observations[s.idx])
		case famSpawned:
			fn(q.spawned[s.idx])
		case famDied:
			fn(q.died[s.idx])
		case famPawnTreated:
			fn(q.semantic.treated[s.idx])
		case famRaidDown:
			fn(q.semantic.raidDown[s.idx])
		case famDamage:
			fn(q.semantic.damage[s.idx])
		case famAnimalThreat:
			fn(q.semantic.animalThreats[s.idx])
		case famCarcassCreated:
			fn(q.semantic.carcasses[s.idx])
		case famMentalThreat:
			fn(q.semantic.mentalThreats[s.idx])
		case famConstructed:
			fn(q.semantic.constructed[s.idx])
		case famDestroyed:
			fn(q.semantic.destroyed[s.idx])
		case famRebuildCreated:
			fn(q.semantic.rebuilds[s.idx])
		case famRelationship:
			fn(q.semantic.relations[s.idx])
		case famGoodwill:
			fn(q.semantic.goodwill[s.idx])
		case famProduced:
			fn(q.semantic.produced[s.idx])
		case famStored:
			fn(q.semantic.stored[s.idx])
		case famConsumed:
			fn(q.semantic.consumed[s.idx])
		case famCaravanJourney:
			fn(q.semantic.journeys[s.idx])
		case famCaravanIn:
			fn(q.semantic.caravanIn[s.idx])
		case famCaravanOut:
			fn(q.semantic.caravanOut[s.idx])
		case famLife:
			fn(q.lives[s.idx])
		case famBand:
			fn(q.bands[s.idx])
		case famStarted:
			fn(q.started[s.idx])
		case famEnded:
			fn(q.ended[s.idx])
		case famOrderProgress:
			fn(q.orders[s.idx])
		case famSupplyDelivered:
			fn(q.supplyDelivered[s.idx])
		case famCompleted:
			fn(q.completed[s.idx])
		case famFailed:
			fn(q.failed[s.idx])
		case famThing:
			fn(q.things[s.idx])
		case famZone:
			fn(q.zones[s.idx])
		case famMark:
			fn(q.marks[s.idx])
		case famFire:
			fn(q.fires[s.idx])
		case famRaiders:
			fn(q.raiders[s.idx])
		case famRaidGroup:
			fn(q.groups[s.idx])
		case famResearch:
			fn(q.research[s.idx])
		case famIncidentStart:
			fn(q.incidentStarts[s.idx])
		case famIncidentEnd:
			fn(q.incidentEnds[s.idx])
		case famDay:
			fn(q.days[s.idx])
		case famQuadrum:
			fn(q.quadrums[s.idx])
		case famYear:
			fn(q.years[s.idx])
		}
	}
}

// Reset empties the queue for the next tick, keeping the columns' storage.
func (q *Queue) Reset() {
	// Every column is reached through the spine. A previously reset,
	// empty queue has no per-tick columns or sequence to clear again.
	if len(q.spine) == 0 && q.seq == 0 {
		return
	}
	q.spine, q.seq = q.spine[:0], 0
	// Take may still be delivering the detached event slice. Do not
	// overwrite its row backing arrays with a subsequent writer.
	clear(q.observations)
	q.observations = q.observations[:0]
	clear(q.observationBatches)
	clear(q.observationRows)
	q.spawned, q.died, q.lives, q.bands, q.started = q.spawned[:0], q.died[:0], q.lives[:0], q.bands[:0], q.started[:0]
	q.ended, q.completed, q.failed = q.ended[:0], q.completed[:0], q.failed[:0]
	clear(q.orders)
	q.orders = q.orders[:0]
	clear(q.supplyDelivered)
	q.supplyDelivered = q.supplyDelivered[:0]
	q.things, q.zones, q.marks = q.things[:0], q.zones[:0], q.marks[:0]
	q.fires, q.raiders, q.groups, q.research = q.fires[:0], q.raiders[:0], q.groups[:0], q.research[:0]
	q.incidentStarts, q.incidentEnds = q.incidentStarts[:0], q.incidentEnds[:0]
	q.days, q.quadrums, q.years = q.days[:0], q.quadrums[:0], q.years[:0]
	q.semantic.treated = q.semantic.treated[:0]
	q.semantic.raidDown, q.semantic.damage = q.semantic.raidDown[:0], q.semantic.damage[:0]
	q.semantic.animalThreats = q.semantic.animalThreats[:0]
	clear(q.semantic.carcasses)
	q.semantic.carcasses = q.semantic.carcasses[:0]
	q.semantic.mentalThreats = q.semantic.mentalThreats[:0]
	q.semantic.rebuilds = q.semantic.rebuilds[:0]
	q.semantic.constructed, q.semantic.destroyed, q.semantic.relations = q.semantic.constructed[:0], q.semantic.destroyed[:0], q.semantic.relations[:0]
	q.semantic.stored = q.semantic.stored[:0]
	q.semantic.goodwill, q.semantic.produced, q.semantic.consumed = q.semantic.goodwill[:0], q.semantic.produced[:0], q.semantic.consumed[:0]
	clear(q.semantic.journeys)
	q.semantic.journeys = q.semantic.journeys[:0]
	q.semantic.caravanIn, q.semantic.caravanOut = q.semantic.caravanIn[:0], q.semantic.caravanOut[:0]
}
