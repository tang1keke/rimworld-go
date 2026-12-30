// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/pkg/event"

// tickInterest caches what a module needs from the Go host's OnTick hook.
// Pure scheduled modules need the first restore callback, but do not need
// an idle tick callback or a native ReadView until one of their slots is due.
type tickInterest uint8

const (
	tickRestore tickInterest = 1 << iota
	tickFacts
)

func (r *Registry) noteTickInterest(m Manifest) {
	var want tickInterest
	if len(m.Cadences) > 0 {
		want |= tickRestore
	}
	for _, k := range m.Events {
		if k.fromFactQueue() {
			want |= tickFacts
			break
		}
	}
	if want&tickFacts == 0 {
		for _, c := range m.Cadences {
			for _, k := range c.WakeOn {
				if k.fromFactQueue() {
					want |= tickFacts
					break
				}
			}
		}
	}
	if want == 0 {
		return
	}
	if r.tickInterest == nil {
		r.tickInterest = make(map[string]tickInterest)
	}
	r.tickInterest[""] |= want
	// Module selectors are dotted manifest-ID prefixes, including namespaced
	// module IDs (not necessarily just the first segment).
	for i := range m.ID {
		if m.ID[i] == '.' {
			r.tickInterest[m.ID[:i]] |= want
		}
	}
}

// TickInterest is O(1) for every idle tick; registration, not the tick loop,
// pays for inspecting manifest events and cadence WakeOn lists.
func (r *Registry) TickInterest(module string) (restored, factDelivery bool) {
	v := r.tickInterest[module]
	return v&tickRestore != 0, v&tickFacts != 0
}

// fromFactQueue reports the kinds that come out of the fact queue at the end of
// a tick, all of them: IsProducerFact, which guests are built with, leaves some
// out, and a provider of only those would never be told.
func (k EventKind) fromFactQueue() bool {
	return k.IsProducerFact() || event.IsFact(event.Kind(k))
}

// IsProducerFact reports which kinds are emitted by the native store fact queue. Hook-only
// subscriptions (time, player.command, incident, receipts) do not justify
// creating a fact observer or a per-tick native ReadView.
func (k EventKind) IsProducerFact() bool {
	switch k {
	case ObservationChanged, PawnSpawned, PawnDespawned, PawnDowned, PawnPackChanged, PawnBodyHealthChanged, PawnCapacityChanged, NeedBandChanged, AnimalThreatChanged, AnimalCarcassCreated, PawnMentalThreatChanged, RaidersArrived, RaidGroupStarted, RaidGroupEnded,
		RaidersFled, RaidersLeft, BuildingAdded, BuildingRemoved, BuildingChanged, BuildingRebuildCreated,
		FrameAdded, FrameRemoved, FrameChanged, ItemAdded, ItemRemoved, ItemChanged,
		EventKind(event.KindItemProduced), EventKind(event.KindItemConsumed), ItemStored,
		PlantAdded, PlantRemoved, PlantChanged, ZoneAdded, ZoneRemoved, ZoneChanged,
		DesignationAdded, DesignationRemoved, ResearchDone, PawnJobStarted, PawnJobEnded, PawnOrderProgress, PawnOrderSupplyDelivered, PawnTreated,
		FireStarted, FireExtinguished:
		return true
	}
	return false
}

// ObservationInvalidationOnly reports native writer notifications whose entire
// meaning is the changed physical value. The consumer must acquire the
// declared family before evaluating it. Lifecycle, control and receipt events
// are deliberately not included.
func (k EventKind) ObservationInvalidationOnly(mutation *event.ItemMutation) bool {
	switch k {
	case ObservationChanged, PawnPackChanged, PawnBodyHealthChanged, PawnCapacityChanged:
		return true
	case ItemChanged:
		return mutation != nil && mutation.Fields != 0 && mutation.PhysicalOnly
	}
	return false
}
