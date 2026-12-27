// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"strings"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/modding"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
)

// maxFactBatch bounds a batch of observation facts in the wire's own size.
const (
	maxFactBatch  = 64 << 10
	factBatchHead = 24
)

// deliverFacts tells module's providers the facts of the tick in order.
// Observation facts of one tick go together when the module takes batches.
func (h *Runner) deliverFacts(module string, tick uint64, facts []event.Event) {
	read := func() behavior.ReadView { return h.readForTick(tick) }
	batching := h.registry.ObservationFactBatchEnabled(module)
	var batch []behavior.Event
	batchBytes := factBatchHead
	flush := func() {
		if len(batch) > 0 {
			h.registry.DeliverObservationFactBatch(module, batch, read, h.submit)
		}
		batch, batchBytes = nil, factBatchHead
	}
	defer flush()
	standing := map[uint32]int{}
	for _, f := range facts {
		e := factEvent(f)
		if batching && e.Kind == behavior.ObservationChanged {
			// A bound of the JSON form: the fixed fields and at most 100 bytes a target.
			n := 1024 + 100*len(e.ObservationChanges)
			if len(batch) != 0 && (batch[0].Tick != e.Tick || batchBytes+n > maxFactBatch) {
				flush()
			}
			if n+factBatchHead <= maxFactBatch {
				batch, batchBytes = append(batch, e), batchBytes+n
				continue
			}
		}
		flush()
		if e.OrderProgress != nil {
			if strings.HasPrefix(e.OrderProgress.Provider, module+".") {
				h.registry.DeliverTo(e.OrderProgress.Provider, e, read, h.submit)
			}
			continue
		}
		if e.Kind == behavior.RaidersArrived || e.Kind == behavior.RaidersFled || e.Kind == behavior.RaidersLeft {
			n, seen := standing[e.Map]
			if !seen {
				n = h.standingRaiders(e.Map)
				standing[e.Map] = n
			}
			e.Change.Standing = n
		}
		h.registry.DeliverModule(module, e, read, h.submit)
	}
}

// standingRaiders counts the raiders the player sees on their feet.
func (h *Runner) standingRaiders(mapID uint32) (n int) {
	h.newReadView().onMap(mapID, func() {
		m := game.S1CurrentMap(h.g)
		for _, id := range game.S1MapRaiderIDs(m) {
			if p, ok := game.S1MapPositions(m).Get(id); ok && game.S1StandingRaider(h.g, id) && !game.S1Fogged(h.g, p.X, p.Y) {
				n++
			}
		}
	})
	return n
}

// ContentOf is a catalog's content as a game takes it.
func ContentOf(cat modding.Catalog) game.Content {
	return game.Content{Backstories: cat.Backstories, Recipes: cat.Recipes, Traits: cat.Traits, Research: cat.Research,
		Incidents: cat.Incidents, Items: cat.Items, StatMods: cat.StatMods, Thoughts: cat.Thoughts, Sources: sources(cat.Defs)}
}
