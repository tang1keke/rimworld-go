// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package watch hands the writes of the core's stores to the parts of the host
// that want them. A store has one observer; here several can listen, and it is
// only observed while somebody does.
package watch

import (
	"slices"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/component"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
)

// Write is called after a store took a value: before is nil for a new entry,
// after for a removed one. Neither may be kept, nor the store written.
type Write[T any] func(id entity.EntityID, before, after *T)

type listener[T any] struct{ fn Write[T] }

// Tap is one store and who listens to it.
type Tap[T any] struct {
	store     *component.Store[T]
	listeners []*listener[T]
}

// Listen adds fn behind the ones already there, or with first before them.
func (t *Tap[T]) Listen(first bool, fn Write[T]) (stop func()) {
	l := &listener[T]{fn}
	at := len(t.listeners)
	if first {
		at = 0
	}
	t.listeners = slices.Insert(slices.Clone(t.listeners), at, l)
	if len(t.listeners) == 1 {
		t.store.Observe(t.write)
	}
	return func() {
		i := slices.Index(t.listeners, l)
		if i < 0 {
			return
		}
		t.listeners = slices.Delete(slices.Clone(t.listeners), i, i+1)
		if len(t.listeners) == 0 {
			t.store.Observe(nil)
		}
	}
}

func (t *Tap[T]) write(id entity.EntityID, before, after *T) {
	for _, l := range t.listeners {
		l.fn(id, before, after)
	}
}

// Map is an open map and its stores.
type Map struct {
	G         *game.Game
	M         *game.S1MapState
	ID        uint32
	Jobs      Tap[job.Record]
	Stacks    Tap[item.Stack]
	Frames    Tap[construction.Frame]
	Buildings Tap[construction.Building]
	Plants    Tap[plant.Plant]
}

// World is a game's open maps and the stores all of them share.
type World struct {
	G      *game.Game
	Needs  Tap[needs.Pair]
	Vitals Tap[health.Record]

	maps           []*Map
	opened, closed []func(*Map)

	inCommands bool
	queued     map[entity.EntityID]bool
	beforeCmds map[entity.EntityID]command.Command
}

// Of watches g. Every game has its own.
func Of(g *game.Game) *World {
	w := &World{G: g}
	w.Needs.store, w.Vitals.store = game.S1Need(g), game.S1Vital(g)
	w.Sync()
	return w
}

// OnMaps calls opened for every open map, now and later, and closed for each
// that goes.
func (w *World) OnMaps(opened, closed func(*Map)) {
	w.Sync()
	w.opened, w.closed = append(w.opened, opened), append(w.closed, closed)
	for _, m := range w.maps {
		opened(m)
	}
}

// Sync follows the maps the game opened and closed. A map that came back
// under its old number is another one.
func (w *World) Sync() {
	open := game.S1Maps(w.G)
	if slices.EqualFunc(w.maps, open, func(m *Map, s *game.S1MapState) bool { return m.M == s }) {
		return
	}
	was := w.maps
	w.maps = make([]*Map, 0, len(open))
	var added []*Map
	for _, s := range open {
		i := slices.IndexFunc(was, func(m *Map) bool { return m.M == s })
		if i >= 0 {
			w.maps = append(w.maps, was[i])
			continue
		}
		m := &Map{G: w.G, M: s, ID: game.S1MapId(s)}
		m.Jobs.store, m.Stacks.store = game.S1MapJobs(s), game.S1MapStacks(s)
		m.Frames.store, m.Buildings.store = game.S1MapFrames(s), game.S1MapBldgs(s)
		m.Plants.store = game.S1MapPlants(s)
		w.maps, added = append(w.maps, m), append(added, m)
	}
	for _, m := range was {
		if !slices.Contains(w.maps, m) {
			for _, fn := range w.closed {
				fn(m)
			}
		}
	}
	for _, m := range added {
		for _, fn := range w.opened {
			fn(m)
		}
	}
}

// Map is the open map of that number, nil without one.
func (w *World) Map(id uint32) *Map {
	w.Sync()
	for _, m := range w.maps {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// Maps are the open maps in the core's order.
func (w *World) Maps() []*Map { return w.maps }

// BeginCommands marks the start of a command phase. Any order that starts
// before EndCommands was given now (forced), not popped from the queue.
func (w *World) BeginCommands() {
	if w == nil {
		return
	}
	w.PruneQueuedOrders()
	w.inCommands = true
	if len(w.queued) == 0 {
		return
	}
	if w.beforeCmds == nil {
		w.beforeCmds = make(map[entity.EntityID]command.Command, len(w.queued))
	} else {
		clear(w.beforeCmds)
	}
	for id := range w.queued {
		if c, ok := w.followedOrder(id); ok {
			w.beforeCmds[id] = c
		}
	}
}

// EndCommands marks the end of a command phase and clears queued marks for any
// pawn whose tracked order ended or was replaced by a plain command.
func (w *World) EndCommands() {
	if w == nil {
		return
	}
	w.inCommands = false
	for id, prev := range w.beforeCmds {
		if cur, ok := w.followedOrder(id); !ok || cur != prev {
			delete(w.queued, id)
		}
	}
	clear(w.beforeCmds)
}

// Ordered records whether an order that just started for id came from a
// command given now (forced) or from the pawn's order queue (queued).
func (w *World) Ordered(id entity.EntityID, why string) {
	if w == nil || why != "" {
		return
	}
	if w.inCommands {
		delete(w.queued, id)
		return
	}
	if w.queued == nil {
		w.queued = make(map[entity.EntityID]bool)
	}
	w.queued[id] = true
}

// ClearQueuedOrder drops the queued mark for id (e.g. when a direct command
// replaces a queued order without going through Ordered).
func (w *World) ClearQueuedOrder(id entity.EntityID) {
	if w != nil {
		delete(w.queued, id)
	}
}

// PruneQueuedOrders drops marks for pawns the core no longer tracks an order for.
func (w *World) PruneQueuedOrders() {
	if w == nil {
		return
	}
	for id := range w.queued {
		if _, ok := w.followedOrder(id); !ok {
			delete(w.queued, id)
		}
	}
}

// QueuedOrder reports whether pawn id's currently tracked order started from
// the order queue.
func (w *World) QueuedOrder(id entity.EntityID) bool {
	if w == nil || !w.queued[id] {
		return false
	}
	if _, ok := w.followedOrder(id); !ok {
		delete(w.queued, id)
		return false
	}
	return true
}

func (w *World) followedOrder(id entity.EntityID) (command.Command, bool) {
	if w == nil || w.G == nil {
		return command.Command{}, false
	}
	if cur := game.S1CurrentMap(w.G); cur != nil {
		if c, ok := game.S1FollowedOrder(cur, id); ok {
			return c, true
		}
	}
	for _, m := range game.S1Maps(w.G) {
		if c, ok := game.S1FollowedOrder(m, id); ok {
			return c, true
		}
	}
	return command.Command{}, false
}

// On runs fn with m as the game's current map.
func (m *Map) On(fn func()) {
	was := game.S1CurrentMap(m.G)
	if was == m.M {
		fn()
		return
	}
	game.S1SetMap(m.G, m.M)
	defer game.S1SetMap(m.G, was)
	fn()
}
