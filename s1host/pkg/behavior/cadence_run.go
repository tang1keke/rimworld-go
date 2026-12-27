// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"fmt"
	"slices"

	"rimworld-go/internal/domain/sim/command"
)

// The Provider interface (behavior.go) is all Register needs; a provider
// with EveryTicks is also a Proposer, one with Cadences a DueHandler.

// cadenceKinds are the entity kinds a ScopeEntity cadence can run for: the
// ones the ReadView lists by id.
var cadenceKinds = []string{"building", "item", "pawn"}

// checkCadences is Register's validation of a manifest's schedule: what a
// provider asks to be called on, and the handlers and capabilities that
// needs.
func checkCadences(p Provider, m Manifest, caps map[Capability]bool) error {
	if m.EveryTicks != 0 {
		if _, ok := p.(Proposer); !ok {
			return fmt.Errorf("behavior %s: EveryTicks needs Propose", m.ID)
		}
	}
	if m.EveryTicks == 0 && len(m.Cadences) == 0 {
		return fmt.Errorf("behavior %s: needs EveryTicks or Cadences", m.ID)
	}
	if len(m.Cadences) == 0 {
		return nil
	}
	if _, ok := p.(DueHandler); !ok {
		return fmt.Errorf("behavior %s: cadences listed but no DueHandler", m.ID)
	}
	names := map[string]bool{}
	for _, c := range m.Cadences {
		if c.Name == "" || names[c.Name] || (c.Interval == 0) != (c.EventOnly || c.DeadlineOnly) || (c.EventOnly && c.DeadlineOnly) {
			return fmt.Errorf("behavior %s: cadence %q needs a unique name and either a periodic interval, event-only WakeOn, or deadline-only mode", m.ID, c.Name)
		}
		if c.EventOnly && (len(c.WakeOn) == 0 || c.Offset != 0 || c.Stagger) {
			return fmt.Errorf("behavior %s: event-only cadence %q requires WakeOn and forbids offset/stagger", m.ID, c.Name)
		}
		if c.DeadlineOnly && (len(c.WakeOn) != 0 || c.Offset != 0 || c.Stagger) {
			return fmt.Errorf("behavior %s: deadline-only cadence %q forbids wake/offset/stagger", m.ID, c.Name)
		}
		names[c.Name] = true
		switch c.Scope {
		case ScopeMap, ScopePawn:
			if c.Kind != "" {
				return fmt.Errorf("behavior %s: cadence %s: Kind is for ScopeEntity", m.ID, c.Name)
			}
		case ScopeEntity:
			if !slices.Contains(cadenceKinds, c.Kind) {
				return fmt.Errorf("behavior %s: cadence %s: unknown entity kind %q", m.ID, c.Name, c.Kind)
			}
		default:
			return fmt.Errorf("behavior %s: cadence %s: unknown scope %d", m.ID, c.Name, c.Scope)
		}
		if len(c.WakeOn) > 0 && !caps[SubscribeEvents] {
			return fmt.Errorf("behavior %s: cadence %s: WakeOn needs the %s capability", m.ID, c.Name, SubscribeEvents)
		}
		seen := map[EventKind]bool{}
		for _, k := range c.WakeOn {
			if k == PawnOrderProgress || k == PawnOrderSupplyDelivered || k == AnimalCarcassCreated || k == BuildingRebuildCreated || k == PawnTreated {
				return fmt.Errorf("behavior %s: %s is an Events-only notification", m.ID, k)
			}
			if !validEvent(k) || seen[k] {
				return fmt.Errorf("behavior %s: cadence %s: unknown or duplicated wake event %q", m.ID, c.Name, k)
			}
			seen[k] = true
		}
	}
	return nil
}

// wakes reports provider e has a cadence woken by kind.
func (e registered) wakes(kind EventKind) bool {
	for _, c := range e.manifest.Cadences {
		if slices.Contains(c.WakeOn, kind) {
			return true
		}
	}
	return false
}

func invokeDue(p DueHandler, ctx DueContext) (out Proposal, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	if err := beginCallback(p); err != nil {
		return Proposal{}, err
	}
	return p.OnDue(ctx)
}

// Slot is one call a provider asks the game's scheduler (game/sched) to
// make: its Propose every Manifest.EveryTicks ticks, or one of its
// cadences. The registry only describes the calls and makes them; when one
// is due is the scheduler's (the host turns each Slot into a sched.System
// and cadence.Due/Each stagger the entities).
type Slot struct {
	// Provider is the manifest ID.
	Provider string
	// Propose marks the Propose call: Cadence is then {Scope: ScopeMap,
	// Interval: EveryTicks} and carries no name.
	Propose bool
	Cadence Cadence
}

// Slots lists the calls of the providers under module + "." (all when
// module is empty), in registration order and, within a provider, Propose
// first and then the cadences in order.
func (r *Registry) Slots(module string) []Slot {
	var out []Slot
	for _, e := range r.providers {
		if !inModule(e.manifest.ID, module) {
			continue
		}
		id := e.manifest.ID
		if e.manifest.EveryTicks != 0 {
			out = append(out, Slot{Provider: id, Propose: true, Cadence: Cadence{Scope: ScopeMap, Interval: e.manifest.EveryTicks}})
		}
		for _, c := range e.manifest.Cadences {
			if !c.EventOnly && !c.DeadlineOnly { // An on-demand cadence has no periodic slot.
				out = append(out, Slot{Provider: id, Cadence: c})
			}
		}
	}
	return out
}

// beginCall starts the failure list of tick afresh when it is the first
// call of the tick: modules called one after another within a tick add to it.
func (r *Registry) beginCall(tick uint64) {
	if tick != r.failuresTick || len(r.failures) == 0 {
		r.failures, r.failuresTick = nil, tick
	}
}

func (r *Registry) provider(id string) (registered, bool) {
	for _, e := range r.providers {
		if e.manifest.ID == id {
			return e, true
		}
	}
	return registered{}, false
}

// Propose makes provider id's Propose call (its deferred events first, for
// a subscriber): one proposal through the one gate.
func (r *Registry) Propose(id string, tick uint64, view ReadView, submit func(string, []command.Command) error) {
	e, ok := r.provider(id)
	if !ok {
		return
	}
	r.beginCall(tick)
	if _, ok := e.provider.(EventSubscriber); ok {
		r.redeliver(e, tick, view, submit)
	}
	proposal, err := propose(e.provider.(Proposer), view, r.stateArg(e))
	r.commit(e, tick, proposal, err, submit)
}

// Due makes provider id's OnDue call for its cadence name, once, for the
// map and entity the scheduler found due (EntityID 0 for ScopeMap): one
// proposal through the one gate.
func (r *Registry) Due(id, name string, tick uint64, mapID uint32, entity uint64, view ReadView, submit func(string, []command.Command) error) {
	e, ok := r.provider(id)
	if !ok {
		return
	}
	valid := false
	for _, c := range e.manifest.Cadences {
		if c.Name == name && !c.EventOnly && !c.DeadlineOnly {
			valid = true
			break
		}
	}
	key := wakeIdentity{id, name, mapID, entity}
	if !valid || !r.woken.claim(tick, key, DueInterval) {
		return
	}
	r.beginCall(tick)
	ctx := DueContext{Tick: tick, Cadence: name, MapID: mapID, EntityID: entity, Reason: DueInterval, View: view, State: r.stateArg(e)}
	proposal, err := invokeDue(e.provider.(DueHandler), ctx)
	err = r.commit(e, tick, proposal, err, submit)
	r.woken.finish(tick, key, err)
}

// wake calls provider e's OnDue for the cadences ev wakes, once each, with
// the event's map and subject.
func (r *Registry) wake(e registered, ev Event, view ReadView, submit func(string, []command.Command) error) {
	h := e.provider.(DueHandler)
	// This is a delivery contract, not another cadence or event queue.
	exact, ok := e.provider.(interface{ PreserveWakeEvents() bool })
	preserve := ok && exact.PreserveWakeEvents()
	for _, c := range e.manifest.Cadences {
		if !slices.Contains(c.WakeOn, ev.Kind) {
			continue
		}
		entity := ev.Subject
		if c.Scope == ScopeMap {
			entity = 0
		} else if entity == 0 {
			continue // global facts cannot identify a pawn or entity
		}
		// An event created just before this tick may retain its original
		// source Tick. Deduplicate against the *dispatch* tick while keeping
		// the source timestamp in DueContext.Event.
		dispatch := ev.Tick
		if view != nil {
			dispatch = max(dispatch, view.Tick())
		}
		key := wakeIdentity{e.manifest.ID, c.Name, ev.Map, entity}
		if !r.woken.claimEvent(dispatch, key, DueEvent, preserve) {
			continue
		}
		cloned := cloneEvent(ev)
		ctx := DueContext{Tick: ev.Tick, Cadence: c.Name, MapID: ev.Map, EntityID: entity, Reason: DueEvent, Event: &cloned, View: view, State: r.stateArg(e)}
		proposal, err := invokeDue(h, ctx)
		err = r.commit(e, ev.Tick, proposal, err, submit)
		r.woken.finish(dispatch, key, err)
	}
}

// RestoreDue calls every cadence of the providers under module + "." (all
// when module is empty) once with DueRestored, in registration and cadence
// order, for the host to run right after a load or a registration over
// restored state and before the first tick. MapID and EntityID are 0.
func (r *Registry) RestoreDue(module string, tick uint64, query func() ReadView, submit func(string, []command.Command) error) {
	var view ReadView
	for _, e := range r.providers {
		if !inModule(e.manifest.ID, module) || len(e.manifest.Cadences) == 0 {
			continue
		}
		if view == nil {
			view = query()
			dispatch := tick
			if view != nil {
				dispatch = max(dispatch, view.Tick())
			}
			r.beginCall(dispatch)
		}
		h := e.provider.(DueHandler)
		for _, c := range e.manifest.Cadences {
			ctx := DueContext{Tick: tick, Cadence: c.Name, Reason: DueRestored, View: view, State: r.stateArg(e)}
			proposal, err := invokeDue(h, ctx)
			r.commit(e, tick, proposal, err, submit)
		}
	}
}
