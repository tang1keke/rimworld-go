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
