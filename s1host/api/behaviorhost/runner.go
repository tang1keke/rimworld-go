// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"fmt"
	"slices"

	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/facts"
	"rimworld-go/api/internal/hostsave"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/sched"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// Runner runs the providers of the selected modules for one game and is that
// game's S1Host. Providers propose typed commands; the ones the gate (submit)
// accepts are queued like a player's and applied in the next tick.
type Runner struct {
	facet.HomeReaches
	commandLog
	g                 *game.Game
	world             *watch.World
	src               Sources
	registry          *behavior.Registry
	modules           *moduleRegistry
	host              scripting.Host // the modules in load order
	schedule          *sched.Schedule
	pending           []behavior.Command // of the callback in progress
	cancelingProvider string             // while its cancellation receipts are delivered
	openMaps          []*game.S1MapState
	onTickRead        *nativeReadView
	readGeneration    uint64
	rejected          []behavior.Event  // receipts of refused proposals, delivered after the call
	rejectionFault    *behavior.Failure // a delivery that never ended; only an earlier save recovers
	dueRestored       map[string]bool   // modules whose cadences got their DueRestored call
	receiptObserver   func(CommandReceiptObservation)
}

// Saved is what the runner adds to a save of the core: module identities and
// states, provider states with their event watermark, who sent the commands
// that still wait in the core's queue, and whose orders the pawns follow.
type Saved struct {
	Modules   []hostsave.TrustedModuleIdentity
	States    []hostsave.ModuleState
	Providers []behavior.StoredState
	Sequence  uint64
	Commands  []SavedCommand
	Orders    []facts.Order
}

// SavedCommand is a queued command as it was sent, by its number in the queue.
type SavedCommand struct {
	Seq     uint64
	Command behavior.Command
}

// Save returns a detached copy; it fails when a provider's state cannot be
// taken or a delivery is incomplete.
func (h *Runner) Save() (Saved, error) {
	states, err := h.ExportStates()
	if err != nil {
		return Saved{}, err
	}
	held := Saved{Modules: h.ModuleIdentities(), States: h.ExportModuleStates(), Providers: states,
		Sequence: h.EventSequence(), Commands: h.saveCommands()}
	if h.src.Facts != nil {
		held.Orders = h.src.Facts.Orders()
	}
	return held, nil
}

// Attach selects modules, given in load order, for g and restores what saved
// holds. A game that already has a runner keeps its live state: saved is then
// nil and is taken from that runner.
func Attach(g *game.Game, src Sources, saved *Saved, modules ...modapi.Module) (*Runner, error) {
	if g == nil {
		return nil, fmt.Errorf("modapi: nil game")
	}
	if saved == nil {
		saved = &Saved{}
		if old, ok := game.S1HostOf(g).(*Runner); ok {
			live, err := old.Save()
			if err != nil {
				return nil, fmt.Errorf("snapshot behavior states: %w", err)
			}
			saved = &live
		}
	}
	set, err := newModuleRegistry(modules, saved.Modules, saved.States)
	if err != nil {
		return nil, err
	}
	registry := behavior.NewRegistry()
	if err := registry.RestoreAt(saved.Providers, saved.Sequence); err != nil {
		return nil, fmt.Errorf("restore behavior states: %w", err)
	}
	for _, p := range set.providers() {
		if err := registry.Register(p); err != nil {
			return nil, fmt.Errorf("register module provider: %w", err)
		}
	}
	for _, m := range modules {
		if m.Cells != nil {
			return nil, fmt.Errorf("modapi: module %q closes cells, which this host cannot do yet", m.ID)
		}
	}
	h := &Runner{g: g, world: watch.Of(g), src: src, registry: registry, modules: set, HomeReaches: facet.HomeReaches{}}
	if h.commandLog, err = restoreCommands(saved.Commands); err != nil {
		return nil, err
	}
	registry.OnReject = h.reject
	h.host = scripting.InOrder(set.order, h.Entries()...)
	if h.schedule, err = h.newSchedule(); err != nil {
		return nil, fmt.Errorf("modapi: %w", err)
	}
	h.openMaps = slices.Clone(game.S1Maps(g))
	if src.Facts != nil {
		src.Facts.Subscribe(h.wantsFact)
		src.Facts.SetOrders(saved.Orders)
	}
	game.UseS1Host(g, h)
	return h, nil
}

func (h *Runner) wantsFact(k event.Kind) bool { return scripting.WantsFact(h.host, k) }

// PhaseBehavior is the phase of the runner's own systems, after the core's.
const PhaseBehavior = "behavior"

func (h *Runner) newSchedule() (*sched.Schedule, error) {
	first, systems := scripting.TickSystems(h.host, PhaseBehavior, h.tickHook, func() []uint32 { return nil })
	return newTail(sched.Wrap(PhaseBehavior, PhaseBehavior, func() {
		h.tickFacts()
		if scripting.Wants(first, scripting.OnTick) {
			h.tickHook(first)
		}
	}).ForColony(), systems)
}

// newTail is a schedule of one phase that runs base and then systems as listed.
func newTail(base sched.System, systems []sched.System) (*sched.Schedule, error) {
	all := append([]sched.System{base}, systems...)
	for i := range all[1:] {
		all[i] = all[i].Then(all[i+1].Name)
	}
	return sched.New([]string{base.Phase}, all)
}

// EndTick implements game.S1Host: K is the tick just played.
func (h *Runner) EndTick(tick uint64) {
	h.world.PruneQueuedOrders()
	h.releaseClosed()
	h.schedule.Pass(true, tick)
}

// tickFacts delivers the calendar hooks of tick's first moment and then the
// facts of the whole tick, to all modules before any module's own calls.
func (h *Runner) tickFacts() {
	tick := uint64(h.g.Tick())
	if tick%clock.TicksPerHour == 0 {
		if clock.DateAtPolicy(clock.Tick(tick), game.S1MapOf(h.g).Calendar()).Hour == 0 {
			h.fire(scripting.Event{Hook: scripting.OnDay, Tick: tick})
		}
		h.fire(scripting.Event{Hook: scripting.OnHour, Tick: tick})
	}
	if h.src.Facts == nil {
		return
	}
	if fs := h.src.Facts.EndTick(tick); len(fs) > 0 {
		h.fire(scripting.Event{Hook: scripting.OnFacts, Tick: tick, Facts: fs})
	}
}

func (h *Runner) tickHook(host scripting.Host) {
	h.dispatch(host, scripting.Event{Hook: scripting.OnTick, Tick: uint64(h.g.Tick())})
}

func (h *Runner) fire(ev scripting.Event) { h.dispatch(h.host, ev) }

func (h *Runner) wants(k scripting.Hook) bool { return scripting.Wants(h.host, k) }

// dispatch calls host and queues what it answers with. The modules read the
// game through a ReadView, so there is no script world here.
func (h *Runner) dispatch(host scripting.Host, ev scripting.Event) {
	if !scripting.Wants(host, ev.Hook) {
		return
	}
	for _, c := range host.Fire(ev, nil).Commands {
		h.Enqueue(c)
	}
}

// releaseClosed drops what is kept for maps that are gone. A new map may reuse
// an ID, so the maps themselves are compared.
func (h *Runner) releaseClosed() {
	now := game.S1Maps(h.g)
	if slices.Equal(h.openMaps, now) {
		return
	}
	for _, m := range h.openMaps {
		if !slices.Contains(now, m) {
			h.releaseMap(game.S1MapId(m))
		}
	}
	h.openMaps = slices.Clone(now)
}

func (h *Runner) releaseMap(id uint32) {
	delete(h.HomeReaches, id)
	h.registry.CancelMapDeadlines(id)
	h.registry.NotifyMapClosed(id)
	h.invalidateTickProbe()
}

// Fact implements game.S1Host. Incidents are told at once, everything else
// comes back from the fact queue at the end of the tick.
func (h *Runner) Fact(f game.S1Fact) {
	if h.src.Facts != nil {
		h.src.Facts.Fact(f)
	}
	if f.Kind == game.S1FactIncident {
		h.fire(scripting.Event{Hook: scripting.OnIncident, Tick: f.Tick, Incident: scripting.Incident{Key: f.Name, Category: f.Reason}})
	}
}

// Working passes on who works, see Facts.
func (h *Runner) Working(id entity.EntityID, source string) {
	if h.src.Facts != nil {
		h.src.Facts.Working(id, source)
	}
}

// Fatal implements game.S1Host. Nobody is guarded: the core has no guard and
// SetFatalGuard is refused.
func (h *Runner) Fatal(entity.EntityID, health.Cause, entity.EntityID) bool { return false }

// emit runs one call and queues what it proposed: the commands the gate
// accepted wait in pending until the call returned.
func (h *Runner) emit(run func()) {
	if h.rejectionFault != nil {
		return
	}
	before := len(h.pending)
	run()
	_ = h.flushRejected() // a terminal failure is visible to the embedding owner
	h.queuePending(before)
}

func (h *Runner) queuePending(from int) {
	for _, c := range h.pending[from:] {
		h.Enqueue(c)
	}
	h.pending = h.pending[:from]
}

// ModuleIDs includes the implicit core module followed by selected module IDs.
func (h *Runner) ModuleIDs() []string { return h.modules.ids() }

// ModuleIdentities are the selected modules, sorted by ID.
func (h *Runner) ModuleIdentities() []hostsave.TrustedModuleIdentity {
	return slices.Clone(h.modules.identities)
}

// ExportModuleStates returns detached copies of the modules' own states.
func (h *Runner) ExportModuleStates() []hostsave.ModuleState { return h.modules.exportStates() }

// ModuleState returns a detached module-owned state blob.
func (h *Runner) ModuleState(id string) ([]byte, bool) { return h.modules.state(id) }
