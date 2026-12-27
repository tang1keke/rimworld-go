// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// Cadence is how often the core calls a provider's OnDue handler, instead of
// the provider being asked every tick. It follows RimWorld's tick lists:
// things tick on Normal (1), Rare (250) and Long (2000) intervals, spread by
// their id (Verse/TickList.cs, Thing.IsHashIntervalTick), and a pawn's needs
// tick every 150 (Pawn_NeedsTracker).
//
// A provider lists its cadences in Manifest.Cadences and implements
// DueHandler; EveryTicks may then be 0 (the provider has no Propose call).
type Cadence struct {
	// Name tells the handler which cadence is due (DueContext.Cadence);
	// unique within the provider.
	Name string
	// Scope is what the cadence runs for: once per map, once per colonist,
	// or once per entity of Kind.
	Scope CadenceScope
	// Kind names the entities of ScopeEntity: "building", "item" or "pawn".
	// It is empty for the other scopes.
	Kind string
	// Interval is the period in ticks: IntervalTick, IntervalNeeds,
	// IntervalRare, IntervalLong, IntervalHour or IntervalDay, or any
	// positive number of ticks.
	Interval uint64
	// EventOnly schedules no periodic call. It requires Interval == 0,
	// a nonempty WakeOn list, and SubscribeEvents. DueRestored still fires.
	EventOnly bool
	// DeadlineOnly has no periodic or event wake. DueRestored installs an
	// initial absolute deadline; later accepted proposals may rearm it.
	DeadlineOnly bool
	// Offset shifts the cadence's ticks: due when (tick + Offset) % Interval == 0.
	Offset uint64
	// Stagger spreads equal intervals over the ticks by the entity's id
	// (or the map's, for ScopeMap): due when (tick + Offset + id) %
	// Interval == 0, the way the game's own per-creature cadences are
	// written ((now+id)%30 for an idle pawn; game/cadence.Due). Stateless:
	// nothing is saved. Without it every entity is due on the same tick.
	Stagger bool
	// WakeOn lists event kinds that call the handler at once with
	// DueEvent for the event's entity (needs SubscribeEvents), besides its
	// interval: a provider that "does nothing unless due or woken".
	WakeOn []EventKind
}

// CadenceScope is the unit a Cadence runs for.
type CadenceScope uint8

const (
	// ScopeMap: once per map; DueContext.MapID is set, EntityID is 0.
	ScopeMap CadenceScope = iota + 1
	// ScopePawn: once per colonist of each map; MapID and EntityID are set.
	ScopePawn
	// ScopeEntity: once per entity of Cadence.Kind of each map.
	ScopeEntity
)

// RimWorld's tick intervals (Verse/TickManager.cs, TickerType; the 150 of
// Pawn_NeedsTracker; GenDate.TicksPerHour and TicksPerDay).
const (
	IntervalTick  uint64 = 1
	IntervalNeeds uint64 = 150
	IntervalRare  uint64 = 250
	IntervalLong  uint64 = 2000
	IntervalHour  uint64 = 2500
	IntervalDay   uint64 = 60000
)

// DueReason says why OnDue was called.
type DueReason uint8

const (
	// DueInterval: the cadence's interval came round for the entity.
	DueInterval DueReason = iota + 1
	// DueEvent: an event listed in Cadence.WakeOn named the entity.
	DueEvent
	// DueRestored: the game was just loaded (or the provider just
	// registered over restored state): each cadence is called once, MapID and
	// EntityID 0, before the first tick, so a handler rebuilds whatever it
	// keeps outside its saved state.
	DueRestored
	// DueDeadline: an accepted one-shot absolute deadline became eligible.
	DueDeadline
)

// DueContext is what OnDue is called with.
type DueContext struct {
	Tick uint64
	// Cadence is the due Cadence's Name.
	Cadence string
	MapID   uint32
	// EntityID is the colonist or entity (0 for ScopeMap, or for an event
	// that names no entity).
	EntityID uint64
	Reason   DueReason
	// ScheduledAt is the originally requested tick for DueDeadline. It can
	// precede Tick after a restored or overdue request.
	ScheduledAt uint64
	// Event is the waking event (Reason DueEvent), else nil.
	Event *Event
	// View is a tick-scoped read view and State a copy of the provider's
	// state (nil for a StateHolder), as for Propose.
	View  ReadView
	State []byte
}

// DueHandler is what a provider with Manifest.Cadences implements. Its
// proposal goes through the same gate as Propose's: capabilities, atomic
// submission, then the state swap.
type DueHandler interface {
	OnDue(DueContext) (Proposal, error)
}
