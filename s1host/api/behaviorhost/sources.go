// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"rimworld-go/api/internal/facts"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// Sources are the parts of the host that watch the game for the Runner. A nil
// Observation answers every requested family as Unknown; nil Facts means that
// no event of the fact queue is ever delivered.
type Sources struct {
	Observation Observation
	Facts       Facts
}

// Observation answers the facet reads of a ReadView. The Runner has checked
// that the view is still valid for this tick; maps are named explicitly and the
// player's viewed map must be the same after the call.
type Observation interface {
	modapi.ObservationTypedChangesReadView
	modapi.ObservationBudgetedChangesReadView
	// BeginAcquisition opens the scratch shared by all reads of one provider
	// callback. The Runner calls end when the callback returns or traps.
	BeginAcquisition() (end func())
	// Epoch is the current read generation of a map, 0 before its first read.
	Epoch(mapID uint32) uint64
}

// Facts is the queue of world facts.
type Facts interface {
	// Subscribe replaces the question which fact kinds somebody takes. Facts
	// queued before it are dropped. nil: nobody listens.
	Subscribe(wants func(event.Kind) bool)
	// Fact takes an attributed fact at the moment the core reports it.
	Fact(f game.S1Fact)
	// Working names on whose account the stacks change from here on: once for
	// each working pawn and tick, so it is not an S1Fact.
	Working(id entity.EntityID, source string)
	// BeginCommand and EndCommand enclose the application of one provider
	// command, so that the jobs it starts can carry its Provider and Request.
	BeginCommand(mapID uint32, c behavior.Command)
	EndCommand(applied bool)
	// EndTick settles tick, announces the changed observation families and
	// returns all queued facts in emit order. The slice is valid until the next
	// call.
	EndTick(tick uint64) []event.Event
	// Orders are the providers' orders that pawns still follow or wait for; a
	// save keeps them and SetOrders takes them up again.
	Orders() []facts.Order
	SetOrders([]facts.Order)
}
