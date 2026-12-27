// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package facts tells the providers what happened in the world. A fact comes
// from one of three places: the write of a store, a call of the core that names
// who did it (game.S1Fact), or, for what the core keeps outside its stores, a
// comparison at the end of the tick. The first two keep the order in which
// things happened; the compared ones follow behind them.
package facts

import (
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/scripting"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/event"
)

// Announcer puts the changed observation rows of a tick into the queue.
type Announcer interface{ Announce() }

// Hub is the queue of the facts of one game and everything that fills it.
type Hub struct {
	world  *watch.World
	queue  *event.Queue
	engine Announcer
	batch  []event.Event

	wants    wants
	stopGame []func()
	maps     map[*watch.Map]*place
	settled  settled

	acct   account
	orders orders
	lost   loss
	// rose got up last in this tick: a treatment is told after it helped.
	rose entity.EntityID
}

// loss is the building that damage took last. The core lays the frame to
// rebuild it right after.
type loss struct {
	mapID uint32
	id    entity.EntityID
	b     construction.Building
}

// place is one map and what was last told about it.
type place struct {
	*watch.Map
	h    *Hub
	stop []func()
	// hears: the jobs are listened to.
	hears bool
	seen  seen
	// built is the frame that went last: a building that comes under its
	// number was built from it.
	built   entity.EntityID
	frame   construction.Frame
	benches benches
}

// New is the hub of w's game. queue is the one engine announces into.
func New(w *watch.World, queue *event.Queue, engine Announcer) *Hub {
	h := &Hub{world: w, queue: queue, engine: engine, maps: map[*watch.Map]*place{}}
	queue.Clock = func() uint64 { return uint64(w.G.Tick()) }
	queue.Want = func(event.Kind) bool { return false }
	w.OnMaps(func(m *watch.Map) {
		p := &place{Map: m, h: h}
		h.maps[m] = p
		p.listen()
		p.look()
	}, func(m *watch.Map) {
		h.maps[m].deaf()
		delete(h.maps, m)
	})
	return h
}

// Subscribe replaces the question which kinds somebody takes and drops what is
// queued. nil: nobody listens.
func (h *Hub) Subscribe(want func(event.Kind) bool) {
	h.queue.Reset()
	h.batch = nil
	h.acct = account{}
	h.lost = loss{}
	if want == nil {
		want = func(event.Kind) bool { return false }
	}
	h.queue.Want = want
	h.wants = wantsOf(want)
	h.world.Sync()
	h.listen()
}

// listen hears the stores that a wanted fact comes from, and no other.
func (h *Hub) listen() {
	for _, stop := range h.stopGame {
		stop()
	}
	h.stopGame = nil
	if h.wants.needs {
		h.stopGame = append(h.stopGame, h.world.Needs.Listen(true, h.need))
	}
	if h.wants.life || h.wants.body || h.wants.treated {
		h.stopGame = append(h.stopGame, h.world.Vitals.Listen(true, h.vital))
	}
	for _, m := range h.world.Maps() {
		p := h.maps[m]
		p.deaf()
		p.listen()
		p.look()
	}
	h.look()
}

func (p *place) deaf() {
	for _, stop := range p.stop {
		stop()
	}
	p.stop, p.hears = nil, false
}

func (p *place) hearJobs() {
	if !p.hears {
		p.hears = true
		p.stop = append(p.stop, p.Jobs.Listen(true, p.job))
	}
}

func (p *place) listen() {
	w := p.h.wants
	if w.jobs || w.work || w.pawns || p.h.orders.any() {
		p.hearJobs()
	}
	if w.items || w.work || w.marks {
		p.stop = append(p.stop, p.Stacks.Listen(true, p.stack))
	}
	if w.frames {
		p.stop = append(p.stop, p.Frames.Listen(true, p.frameWrite))
	}
	if w.buildings || w.marks {
		p.stop = append(p.stop, p.Buildings.Listen(true, p.building))
	}
	if w.plants || w.marks {
		p.stop = append(p.stop, p.Plants.Listen(true, p.plant))
	}
}

// current is the number of the map the core works on.
func (h *Hub) current() uint32 { return game.S1MapId(game.S1CurrentMap(h.world.G)) }

// here is the place of the map the core works on, nil for one that is being
// opened.
func (h *Hub) here() *place { return h.maps[h.world.Map(h.current())] }

// EndTick finishes tick: it looks for the facts no store told, announces the
// changed observation rows and returns everything in order. The slice is valid
// until the next call.
func (h *Hub) EndTick(tick uint64) []event.Event {
	h.world.Sync()
	h.settleAccount()
	h.settleOrders()
	h.rose = 0
	if h.wants.settled {
		h.settle(tick)
	}
	h.engine.Announce()
	h.batch = h.batch[:0]
	if h.queue.Len() > 0 {
		h.queue.Each(func(e event.Event) { h.batch = append(h.batch, e) })
		h.queue.Reset()
	}
	return h.batch
}

// Fact takes a fact of the core at the moment it reports it.
func (h *Hub) Fact(f game.S1Fact) {
	at := event.Meta{Map: uint32(f.Map)}
	switch f.Kind {
	case game.S1FactPawnDied:
		h.queue.PawnDied(event.PawnDied{Metadata: at, PawnID: uint64(f.Target), Name: f.Name, Cause: f.Reason, KillerID: uint64(f.Actor)})
	case game.S1FactIncident:
		h.incidentStarted(f.Name)
	case game.S1FactScriptEvent:
		switch f.Event.Kind {
		case scripting.ResearchDone:
			if h.wants.research {
				h.settleResearch()
			}
		case scripting.MapGenerated:
			h.world.Sync()
		}
	case game.S1FactHarm:
		h.harmed(at, f)
	case game.S1FactDestroyed:
		h.destroyed(at, f)
	case game.S1FactTreated:
		h.treated(at, f)
	case game.S1FactCarcass:
		h.carcass(at, f)
	}
}

// wants says which work some provider gives a reason for.
type wants struct {
	jobs, work, items, frames, buildings, plants, marks bool
	life, body, needs, treated                          bool
	pawns, recreation, health, capacity, pack           bool

	settled                                     bool
	zones, fires, raiders, groups, animals      bool
	breaks, relations, goodwill, incidents, day bool
	caravans, research                          bool
}

func wantsOf(want func(event.Kind) bool) (w wants) {
	any := func(kinds ...event.Kind) bool {
		for _, k := range kinds {
			if want(k) {
				return true
			}
		}
		return false
	}
	w.jobs = any(event.KindJobStarted, event.KindJobEnded, event.KindJobCompleted, event.KindJobFailed)
	w.work = any(event.KindItemProduced, event.KindItemConsumed, event.KindItemStored, event.KindOrderProgress, event.KindOrderSupplyDelivered)
	w.items = any(event.KindItemAdded, event.KindItemChanged, event.KindItemRemoved)
	w.marks = any(event.KindDesignationAdded, event.KindDesignationRemoved)
	w.frames = any(event.KindFrameAdded, event.KindFrameChanged, event.KindFrameRemoved,
		event.KindBuildingConstructed, event.KindBuildingRebuildCreated, event.KindOrderSupplyDelivered)
	w.buildings = any(event.KindBuildingAdded, event.KindBuildingChanged, event.KindBuildingRemoved, event.KindBuildingConstructed)
	w.plants = any(event.KindPlantAdded, event.KindPlantChanged, event.KindPlantRemoved)
	w.life = any(event.KindPawnSpawned, event.KindPawnDespawned, event.KindPawnDowned)
	w.recreation = want(event.KindNeedBandChanged)
	w.needs = w.recreation
	w.health, w.capacity = want(event.KindPawnBodyHealthChanged), want(event.KindPawnCapacityChanged)
	w.body = w.health || w.capacity
	w.treated = want(event.KindPawnTreated)
	w.pack = want(event.KindPawnPackChanged)
	w.pawns = w.recreation || w.pack || w.body
	w.zones = any(event.KindZoneAdded, event.KindZoneChanged, event.KindZoneRemoved)
	w.fires = any(event.KindFireStarted, event.KindFireExtinguished)
	w.raiders = any(event.KindRaidersArrived, event.KindRaidersFled, event.KindRaidersLeft)
	w.groups = any(event.KindRaidGroupStarted, event.KindRaidGroupEnded)
	w.animals = want(event.KindAnimalThreatChanged)
	w.breaks = want(event.KindPawnMentalThreatChanged)
	w.relations = want(event.KindRelationshipChanged)
	w.goodwill = want(event.KindFactionGoodwillChanged)
	w.incidents = want(event.KindIncidentResolved)
	w.day = any(event.KindNewDay, event.KindNewQuadrum, event.KindNewYear)
	w.caravans = any(event.KindCaravanEntered, event.KindCaravanLeft)
	w.research = want(event.KindResearchCompleted)
	w.settled = w.marks || w.life || w.items || w.pawns || w.zones || w.fires || w.raiders || w.groups || w.animals ||
		w.breaks || w.relations || w.goodwill || w.incidents || w.day || w.caravans || w.research
	return w
}
