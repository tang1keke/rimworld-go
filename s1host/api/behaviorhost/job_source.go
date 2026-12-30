// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// orderSources knows whose followed order was given for the order queue. The
// core keeps the order but not that. It is not saved: after a load every order
// counts as given directly.
type orderSources struct {
	queued map[entity.EntityID]bool
	// now is the command the core is applying, nil while it plays on. An order
	// that starts then has come up in the queue.
	now *command.Command
	was bool // the order that now replaces was a queued one
}

// begin is called when the core starts to apply c.
func (s *orderSources) begin(c command.Command) {
	s.now, s.was = &c, false
	switch c.Kind {
	case command.MovePawn, command.Prioritize, command.EmergencyTend:
		if id := entity.EntityID(c.Pawn); !c.Queue {
			s.was = s.queued[id]
			delete(s.queued, id)
		}
	}
}

func (s *orderSources) end() { s.now = nil }

// ordered is told how an order of pawn id started.
func (s *orderSources) ordered(id entity.EntityID, why string) {
	starts, stays := why == "" && (s.now == nil || s.now.Queue), why != "" && s.now != nil && s.was
	if !starts && !stays {
		return
	}
	if s.queued == nil {
		s.queued = make(map[entity.EntityID]bool)
	}
	s.queued[id] = true
}

// QueuedOrder reports that the order pawn id follows was given for its queue.
func (h *Runner) QueuedOrder(id entity.EntityID) bool {
	_, follows := game.S1FollowedOrder(game.S1CurrentMap(h.g), id)
	return follows && h.orders.queued[id]
}
