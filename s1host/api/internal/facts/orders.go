// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts

import (
	"maps"
	"slices"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
)

// Order is an order of a provider that a pawn follows or that waits in its
// queue. The core does not know who gave an order, so the host remembers it as
// long as the core keeps the order itself.
type Order struct {
	Provider string
	Request  uint64
	Pawn     uint64
	Kind     command.Kind
	Order    command.Order
	Target   uint64
	X, Y     int
	Layer    uint8
	Count    int
	// Followed: the pawn is at it, it does not wait.
	Followed bool
}

// is reports that the core's order c may be o. Name and Target may differ: the
// core fills them in when it takes the order.
func (o *Order) is(c command.Command) bool {
	return o.Kind == c.Kind && o.Order == c.Order && o.X == c.X && o.Y == c.Y && o.Layer == c.Layer && o.Count == c.Count
}

type orders struct {
	open  map[entity.EntityID]*book
	begun Order
}

// book is what one pawn was told to do.
type book struct {
	waiting []Order
	now     *Order
	// start is an ordered job that just began: the core says which order it
	// belongs to only after it has written the job.
	start *job.Record
	// arrived is a walk that has ended: the pawn takes the last step after its
	// job is written.
	arrived *job.Record
}

func (o *orders) any() bool { return len(o.open) != 0 }

// Orders are the open orders, to be saved beside the game.
func (h *Hub) Orders() []Order {
	var out []Order
	for _, id := range slices.Sorted(maps.Keys(h.orders.open)) {
		b := h.orders.open[id]
		if b.now != nil {
			out = append(out, *b.now)
			out[len(out)-1].Followed = true
		}
		out = append(out, b.waiting...)
	}
	return out
}

// SetOrders takes up the orders of a loaded game.
func (h *Hub) SetOrders(all []Order) {
	h.orders.open = nil
	for _, o := range all {
		b := h.orders.book(entity.EntityID(o.Pawn))
		if o.Followed {
			b.now = &o
		} else {
			b.waiting = append(b.waiting, o)
		}
	}
	h.hearJobs()
}

// hearJobs follows the jobs for the sake of the orders alone.
func (h *Hub) hearJobs() {
	h.world.Sync()
	for _, p := range h.maps {
		p.hearJobs()
	}
}

func (o *orders) book(id entity.EntityID) *book {
	b := o.open[id]
	if b == nil {
		if o.open == nil {
			o.open = map[entity.EntityID]*book{}
		}
		b = &book{}
		o.open[id] = b
	}
	return b
}

// BeginCommand says that the core now carries out command c of a provider.
func (h *Hub) BeginCommand(_ uint32, c behavior.Command) {
	h.orders.begun = Order{}
	if (c.Kind == command.MovePawn || c.Kind == command.Prioritize) && c.Provider != "" && c.Request != 0 && c.Pawn != 0 {
		h.orders.begun = Order{Provider: c.Provider, Request: c.Request, Pawn: c.Pawn, Kind: c.Kind, Order: c.Order, Target: c.Target, X: c.X, Y: c.Y, Layer: c.Layer, Count: c.Count}
	}
}

// EndCommand says that the command is done, or was refused.
func (h *Hub) EndCommand(applied bool) {
	o := h.orders.begun
	h.orders.begun = Order{}
	p := h.here()
	if !applied || o.Provider == "" || p == nil {
		return
	}
	id := entity.EntityID(o.Pawn)
	b := h.orders.book(id)
	waits, known := 0, 0
	game.S1WaitingOrders(p.G, id, func(c command.Command) {
		if o.is(c) {
			waits++
		}
	})
	for i := range b.waiting {
		w := &b.waiting[i]
		if o.is(command.Command{Kind: w.Kind, Order: w.Order, X: w.X, Y: w.Y, Layer: w.Layer, Count: w.Count}) {
			known++
		}
	}
	defer h.hearJobs()
	if waits > known {
		b.waiting = append(b.waiting, o)
		return
	}
	j, _ := game.S1MapJobs(p.M).Get(id)
	switch {
	case !j.Forced:
	case j.Active():
		b.now, b.start = &o, nil
		h.orders.tell(p, &o, &j, "started", "")
	case j.State == job.Complete:
		b.start = nil
		h.orders.tell(p, &o, &j, "completed", "")
	case j.State == job.Fail:
		b.start = nil
		h.orders.tell(p, &o, &j, "failed", j.Fail.String())
		b.waiting = append(b.waiting, o) // the core may try a blocked one again
	}
}

// job follows the job of a pawn that has orders.
func (o *orders) job(p *place, id entity.EntityID, before, after *job.Record) {
	b := o.open[id]
	if b == nil {
		return
	}
	o.catchUp(p, id, b)
	if b.now != nil && before != nil && before.Forced && before.Active() {
		switch {
		case after == nil || after.Kind != before.Kind || !after.Forced:
			o.tell(p, b.now, before, "failed", "interrupted")
			b.waiting = append(b.waiting, *b.now) // it may wait behind the one that came between
			b.now = nil
		case after.State == job.Complete && after.Kind == job.Move:
			r := *after
			b.arrived = &r
		case after.State == job.Complete:
			if o.oneMoreLeg(p, id, b) {
				b.waiting = append(b.waiting, *b.now)
			} else {
				o.tell(p, b.now, after, "completed", "")
			}
			b.now = nil
		case after.State == job.Fail:
			o.tell(p, b.now, after, "failed", after.Fail.String())
			b.waiting = append(b.waiting, *b.now)
			b.now = nil
		}
	}
	if o.begun.Provider == "" && len(b.waiting) != 0 && after != nil && after.Forced && after.Active() && (before == nil || !before.Forced || !before.Active()) {
		r := *after
		b.start = &r
	}
}

// oneMoreLeg reports that the core split the followed order and the rest of it
// waits.
func (o *orders) oneMoreLeg(p *place, id entity.EntityID, b *book) (more bool) {
	if b.now.Kind != command.Prioritize || b.now.Order != command.OrderHaulMulti {
		return false
	}
	game.S1WaitingOrders(p.G, id, func(c command.Command) { more = more || b.now.is(c) })
	return more
}

// catchUp tells what the last job write could not know yet.
func (o *orders) catchUp(p *place, id entity.EntityID, b *book) {
	if b.arrived != nil {
		if b.now != nil {
			o.tell(p, b.now, b.arrived, "completed", "")
		}
		b.now, b.arrived = nil, nil
	}
	if b.start == nil {
		return
	}
	j := b.start
	b.start = nil
	c, ok := game.S1FollowedOrder(p.M, id)
	if !ok {
		return
	}
	for i := range b.waiting {
		if b.waiting[i].is(c) {
			found := b.waiting[i]
			b.waiting = slices.Delete(b.waiting, i, i+1)
			b.now = &found
			o.tell(p, &found, j, "started", "")
			return
		}
	}
}

// settleOrders finishes the orders of a tick and forgets those the core no
// longer keeps.
func (h *Hub) settleOrders() {
	if len(h.orders.open) == 0 {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(h.orders.open)) {
		b := h.orders.open[id]
		var p *place
		for _, m := range h.world.Maps() {
			if game.S1MapJobs(m.M).Has(id) {
				p = h.maps[m]
			}
		}
		if p == nil {
			delete(h.orders.open, id)
			continue
		}
		h.orders.catchUp(p, id, b)
		if b.now != nil {
			if j := game.S1MapJobs(p.M).Ref(id); !j.Forced || !j.Active() {
				b.now = nil
			}
		}
		if len(b.waiting) != 0 {
			var kept []Order
			game.S1WaitingOrders(p.G, id, func(c command.Command) {
				if i := slices.IndexFunc(b.waiting, func(o Order) bool { return o.is(c) }); i >= 0 {
					kept = append(kept, b.waiting[i])
					b.waiting = slices.Delete(b.waiting, i, i+1)
				}
			})
			b.waiting = kept
		}
		if b.now == nil && len(b.waiting) == 0 {
			delete(h.orders.open, id)
		}
	}
}

// fact is the common part of what is told of an order.
func (o *Order) fact(p *place, j *job.Record, stage, reason string) event.OrderProgressFacts {
	at, known := game.S1MapPositions(p.M).Get(entity.EntityID(o.Pawn))
	return event.OrderProgressFacts{
		Provider: o.Provider, Request: o.Request, Pawn: o.Pawn, CommandKind: uint8(o.Kind), CommandOrder: uint8(o.Order),
		CommandTarget: o.Target, CommandX: o.X, CommandY: o.Y, Job: j.Kind.String(), Source: "forced", Stage: stage, Reason: reason,
		Target: uint64(j.Target), Dest: uint64(j.Dest), TX: j.TX, TY: j.TY, DestX: j.DestX, DestY: j.DestY, X: at.X, Y: at.Y, PositionKnown: known,
	}
}

func (o *orders) tell(p *place, by *Order, j *job.Record, stage, reason string) {
	if !p.h.queue.Wants(event.KindOrderProgress) || !j.Forced {
		return
	}
	if by.Kind == command.MovePawn {
		if j.Kind != job.Move || j.TX != by.X || j.TY != by.Y {
			return
		}
	} else if j.Kind == job.None || j.Kind == job.Move {
		return
	}
	p.h.queue.OrderProgress(event.OrderProgress{Metadata: p.meta(), Progress: by.fact(p, j, stage, reason)})
}

func (o *orders) followed(id entity.EntityID, kind command.Order) *Order {
	if b := o.open[id]; b != nil && b.now != nil && b.now.Kind == command.Prioritize && b.now.Order == kind {
		return b.now
	}
	return nil
}

// supplied tells the material that reached the very frame an order names. A
// haul that only served the next frame of its way is not that.
func (o *orders) supplied(p *place, frame entity.EntityID, before, after *construction.Frame) {
	id := p.h.acct.pawn
	by := o.followed(id, command.OrderSupply)
	if by == nil || p.h.acct.place != p {
		return
	}
	j := game.S1MapJobs(p.M).Ref(id)
	if j == nil || !j.Forced || j.Kind != job.Haul || len(j.Route) == 0 {
		return
	}
	if first, _ := haul.SlotFrame(j.Route[0]); first != frame {
		return
	}
	for _, key := range haul.Keys(frame) {
		was, _ := haul.SlotOf(frame, *before, key)
		is, ok := haul.SlotOf(frame, *after, key)
		if !ok || is.Have <= was.Have {
			continue
		}
		f := by.fact(p, j, "delivered", "")
		f.DeliveredFrame, f.DeliveredStack = uint64(frame), uint64(j.Carry)
		f.DeliveredKind = game.S1SkillStateContent(game.S1Sk(p.G)).Items.Name(is.Kind)
		f.DeliveredCount, f.DeliveredBefore, f.DeliveredAfter = is.Have-was.Have, was.Have, is.Have
		p.h.queue.OrderSupplyDelivered(event.OrderSupplyDelivered{Metadata: p.meta(), Progress: f})
	}
}

// ate tells the meal somebody was sent to. The pawn may have taken its portion
// off the stack and carried it to a table.
func (o *orders) ate(p *place, id entity.EntityID, j *job.Record, count, nutrition int) {
	by := o.followed(id, command.OrderEat)
	if by == nil || !j.Forced || by.Target == 0 || nutrition <= 0 || !p.h.queue.Wants(event.KindOrderProgress) ||
		uint64(j.Target) != by.Target && (j.Count != 1 || j.Carry != j.Target) {
		return
	}
	f := by.fact(p, j, "consumed", "")
	f.ConsumedStack, f.ConsumedCount, f.ConsumedNutrition = uint64(j.Target), count, nutrition
	p.h.queue.OrderProgress(event.OrderProgress{Metadata: p.meta(), Progress: f})
}
