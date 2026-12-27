// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"container/heap"
	"fmt"
	"strings"

	"rimworld-go/internal/domain/sim/command"
)

// Deadline changes a single absolute-tick reservation for a cadence and
// subject. At is an absolute game tick, including zero. A second arm for the
// same key replaces the earlier one. Cancel removes the key only when At
// matches the currently armed tick, so a stale cancellation cannot remove a
// newer reservation. Reservations are transient: DueRestored must recreate
// them from the provider's saved state.
type Deadline struct {
	Cadence  string
	MapID    uint32
	EntityID uint64
	At       uint64
	Cancel   bool
}

type deadlineKey struct {
	provider, cadence string
	mapID             uint32
	entity            uint64
}

type deadlineEntry struct {
	key   deadlineKey
	at    uint64
	seq   uint64
	index int
}

type deadlineHeap []*deadlineEntry

func (h deadlineHeap) Len() int { return len(h) }
func (h deadlineHeap) Less(i, j int) bool {
	return h[i].at < h[j].at || h[i].at == h[j].at && h[i].seq < h[j].seq
}
func (h deadlineHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}
func (h *deadlineHeap) Push(x any) {
	e := x.(*deadlineEntry)
	e.index = len(*h)
	*h = append(*h, e)
}
func (h *deadlineHeap) Pop() any {
	old := *h
	e := old[len(old)-1]
	*h = old[:len(old)-1]
	e.index = -1
	return e
}

type deadlineQueue struct {
	byKey map[deadlineKey]*deadlineEntry
	items deadlineHeap
	next  uint64
}

func (q *deadlineQueue) arm(key deadlineKey, at uint64) {
	if e := q.byKey[key]; e != nil {
		e.at = at
		heap.Fix(&q.items, e.index)
		return
	}
	if q.byKey == nil {
		q.byKey = make(map[deadlineKey]*deadlineEntry)
	}
	q.next++
	e := &deadlineEntry{key: key, at: at, seq: q.next}
	q.byKey[key] = e
	heap.Push(&q.items, e)
}

func (q *deadlineQueue) cancel(key deadlineKey, at uint64) {
	if e := q.byKey[key]; e != nil && e.at == at {
		delete(q.byKey, key)
		heap.Remove(&q.items, e.index)
	}
}

func (q *deadlineQueue) pop() *deadlineEntry {
	e := heap.Pop(&q.items).(*deadlineEntry)
	delete(q.byKey, e.key)
	return e
}

func (r *Registry) deadlineModule(id string) string {
	if module := r.deadlineModules[id]; module != "" {
		return module
	}
	module, _, _ := strings.Cut(id, ".")
	return module
}

// BindDeadlineModule records the selected module's ownership and returns
// whether any of its providers may arm a deadline. Called once when the
// game's scheduled hosts are installed, never in the tick loop.
func (r *Registry) BindDeadlineModule(module string) bool {
	var hasCadence bool
	for _, e := range r.providers {
		if !inModule(e.manifest.ID, module) || len(e.manifest.Cadences) == 0 {
			continue
		}
		hasCadence = true
		if r.deadlineModules == nil {
			r.deadlineModules = make(map[string]string)
		}
		r.deadlineModules[e.manifest.ID] = module
	}
	return hasCadence
}

// HasDeadline is one heap-head comparison per selected module, with no
// provider callbacks, native view or allocation on a quiet tick.
func (r *Registry) HasDeadline(module string, tick uint64) bool {
	q := r.deadlines[module]
	return q != nil && len(q.items) > 0 && q.items[0].at <= tick
}

func (r *Registry) checkDeadlines(e registered, changes []Deadline) error {
	if len(changes) == 0 {
		return nil
	}
	seen := make(map[deadlineKey]bool, len(changes))
	for _, d := range changes {
		var cadence *Cadence
		for i := range e.manifest.Cadences {
			if e.manifest.Cadences[i].Name == d.Cadence {
				cadence = &e.manifest.Cadences[i]
				break
			}
		}
		if cadence == nil {
			return fmt.Errorf("behavior %s: unknown deadline cadence %q", e.manifest.ID, d.Cadence)
		}
		if cadence.Scope == ScopeMap && d.EntityID != 0 || cadence.Scope != ScopeMap && d.EntityID == 0 {
			return fmt.Errorf("behavior %s: invalid deadline subject for %q", e.manifest.ID, d.Cadence)
		}
		key := deadlineKey{e.manifest.ID, d.Cadence, d.MapID, d.EntityID}
		if seen[key] {
			return fmt.Errorf("behavior %s: duplicate deadline for %q map %d subject %d", e.manifest.ID, d.Cadence, d.MapID, d.EntityID)
		}
		seen[key] = true
	}
	return nil
}

func (r *Registry) applyDeadlines(id string, changes []Deadline) {
	if len(changes) == 0 {
		return
	}
	module := r.deadlineModule(id)
	if r.deadlines == nil {
		r.deadlines = make(map[string]*deadlineQueue)
	}
	q := r.deadlines[module]
	if q == nil {
		q = &deadlineQueue{}
		r.deadlines[module] = q
	}
	for _, d := range changes {
		key := deadlineKey{id, d.Cadence, d.MapID, d.EntityID}
		if d.Cancel {
			q.cancel(key, d.At)
		} else {
			q.arm(key, d.At)
		}
	}
}

// RunDeadlines dispatches only entries whose absolute tick has arrived.
// A rejected proposal retains its original reservation for the next eligible
// tick, and a replacement armed during the call cannot recurse in this tick.
// eligible checks live map/entity identity only when a deadline is due.
func (r *Registry) RunDeadlines(module string, tick uint64, query func() ReadView, submit func(string, []command.Command) error,
	eligible func(ReadView, Cadence, uint32, uint64) bool) {
	q := r.deadlines[module]
	if q == nil || len(q.items) == 0 || q.items[0].at > tick {
		return
	}
	var view ReadView
	attempted := make(map[deadlineKey]bool)
	var retry []*deadlineEntry
	for len(q.items) > 0 && q.items[0].at <= tick {
		d := q.pop()
		if attempted[d.key] {
			retry = append(retry, d)
			continue
		}
		attempted[d.key] = true
		e, ok := r.provider(d.key.provider)
		if !ok {
			continue
		}
		var cadence *Cadence
		for i := range e.manifest.Cadences {
			if e.manifest.Cadences[i].Name == d.key.cadence {
				cadence = &e.manifest.Cadences[i]
				break
			}
		}
		if cadence == nil {
			continue
		}
		if view == nil {
			view = query()
		}
		if eligible != nil && !eligible(view, *cadence, d.key.mapID, d.key.entity) {
			continue
		}
		key := wakeIdentity{d.key.provider, d.key.cadence, d.key.mapID, d.key.entity}
		if !r.woken.claim(tick, key, DueDeadline) {
			if r.woken.failed(tick, key) {
				retry = append(retry, d)
			}
			continue
		}
		r.beginCall(tick)
		ctx := DueContext{Tick: tick, ScheduledAt: d.at, Cadence: d.key.cadence, MapID: d.key.mapID,
			EntityID: d.key.entity, Reason: DueDeadline, View: view, State: r.stateArg(e)}
		proposal, err := invokeDue(e.provider.(DueHandler), ctx)
		err = r.commit(e, tick, proposal, err, submit)
		r.woken.finish(tick, key, err)
		if err != nil {
			retry = append(retry, d)
		}
	}
	for _, d := range retry {
		if q.byKey[d.key] == nil {
			q.arm(d.key, d.at)
		}
	}
}

// CancelMapDeadlines invalidates all timers tied to a retired map generation
// at the authoritative native close transition, including if its ID is reused.
func (r *Registry) CancelMapDeadlines(mapID uint32) {
	for _, q := range r.deadlines {
		for key, e := range q.byKey {
			if key.mapID == mapID {
				delete(q.byKey, key)
				heap.Remove(&q.items, e.index)
			}
		}
	}
}
