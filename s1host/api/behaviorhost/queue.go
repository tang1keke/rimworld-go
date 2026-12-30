// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// ReasonUnsupported refuses a command, or an option of one, that no owner takes
// yet. The core would ignore it without a word.
const ReasonUnsupported = "unsupported_command"

// commandLog remembers what the core's queue has no room for: who sent a
// command, under which request, and its payload. The queue itself is the
// core's, so host and core commands keep one order.
type commandLog struct {
	queued   map[uint64]behavior.Command // by number in the core's queue
	due      []game.S1Due                // of the running command phase, not reached yet
	applying bool                        // the core is applying a command on the host's behalf
	ordered  string                      // how the last order in it started
	direct   bool                        // outside a tick
}

func restoreCommands(saved []SavedCommand) (commandLog, error) {
	l := commandLog{queued: make(map[uint64]behavior.Command, len(saved))}
	for _, c := range saved {
		if _, twice := l.queued[c.Seq]; twice || c.Seq == 0 {
			return l, fmt.Errorf("restore commands: number %d is not unique", c.Seq)
		}
		l.queued[c.Seq] = c.Command
	}
	return l, nil
}

func (l *commandLog) saveCommands() []SavedCommand {
	var out []SavedCommand
	for _, seq := range l.numbers(func(behavior.Command) bool { return true }) {
		out = append(out, SavedCommand{seq, l.queued[seq]})
	}
	return out
}

// numbers lists the queued commands that keep names, in queue order. Commands
// enter the queue for the next phase, so their numbers are their order.
func (l *commandLog) numbers(keep func(behavior.Command) bool) []uint64 {
	var out []uint64
	for seq, c := range l.queued {
		if keep(c) {
			out = append(out, seq)
		}
	}
	slices.Sort(out)
	return out
}

// Enqueue queues c for the next command phase.
func (h *Runner) Enqueue(c behavior.Command) {
	if seq := game.S1Push(h.g, coreCommand(c)); seq != 0 {
		h.queued[seq] = c
	}
}

// coreCommand is the part of c that the core knows.
func coreCommand(c behavior.Command) command.Command {
	return command.Command{Kind: c.Kind, Pawn: c.Pawn, X: c.X, Y: c.Y, X2: c.X2, Y2: c.Y2, Work: c.Work, Enabled: c.Enabled,
		Build: c.Build, Facing: c.Facing, Order: c.Order, Layer: c.Layer, Stuff: c.Stuff, Recipe: c.Recipe, Index: c.Index,
		Mode: c.Mode, Count: c.Count, Queue: c.Queue, Target: c.Target, Name: c.Name, Store: c.Store, Zone: c.Zone,
		Radius: c.Radius, SkillMin: c.SkillMin, SkillMax: c.SkillMax, Worker: c.Worker, UnpauseAt: c.UnpauseAt,
		Map: c.Map, MapSet: c.MapSet}
}

// ApplyPending applies the queue now, without a tick.
func (h *Runner) ApplyPending() {
	h.direct = true
	defer func() { h.direct = false }()
	h.g.ApplyPending()
}

// Due implements game.S1Host.
func (h *Runner) Due(cs []game.S1Due) {
	h.due = cs
	h.world.BeginCommands()
}

// Done implements game.S1Host.
func (h *Runner) Done() {
	h.settleClosed()
	h.due = nil
	h.world.EndCommands()
}

// settleClosed answers the commands before the next open one whose map is gone.
func (h *Runner) settleClosed() {
	for len(h.due) > 0 && h.due[0].Closed {
		seq := h.due[0].Seq
		h.due = h.due[1:]
		if c, own := h.take(seq); own {
			h.answerClosed(c)
		}
	}
}

func (h *Runner) take(seq uint64) (behavior.Command, bool) {
	c, own := h.queued[seq]
	delete(h.queued, seq)
	return c, own
}

// Command implements game.S1Host: a command that came through this host is
// applied here, one the core queued itself stays the core's.
func (h *Runner) Command(_ game.MapID, c command.Command) bool {
	if h.applying {
		return false
	}
	h.settleClosed()
	if len(h.due) == 0 {
		return false
	}
	// One command for several pawns makes the core apply one for each. Those
	// were never queued, so they must not take the place of the next in line.
	next := h.due[0].Command
	next.Tick, next.Seq = c.Tick, c.Seq
	if next != c {
		return false
	}
	seq := h.due[0].Seq
	h.due = h.due[1:]
	sent, own := h.take(seq)
	if own {
		h.apply(sent, !h.direct)
	}
	return own
}

// Ordered implements game.S1Host.
func (h *Runner) Ordered(id entity.EntityID, why string) {
	if h.applying {
		h.ordered = why
	}
	h.world.Ordered(id, why)
}

// QueuedOrder reports whether pawn id's currently tracked order started from
// the order queue rather than a direct command.
func (h *Runner) QueuedOrder(id entity.EntityID) bool {
	return h.world.QueuedOrder(id)
}

// ApplyNow applies c at the current tick, in front of anything queued, and
// returns why it was refused.
func (h *Runner) ApplyNow(c behavior.Command) string { return h.ApplyNowReceipt(c).Reason }

// ApplyNowReceipt is ApplyNow with the whole result, which the provider of c is
// told as well.
func (h *Runner) ApplyNowReceipt(c behavior.Command) (out behavior.CommandReceiptFacts) {
	id := h.g.ViewedMap()
	if c.MapSet {
		id = game.MapID(c.Map)
	}
	if !game.S1Direct(h.g, id, func() { out = h.apply(c, false) }) {
		return h.answerClosed(c)
	}
	return out
}

func (h *Runner) answerClosed(c behavior.Command) behavior.CommandReceiptFacts {
	h.tellPlayerCommand(c, !h.direct && h.due != nil)
	return h.answer(c, "map_closed", 0)
}

// apply applies c on the current map and tells its provider what became of it.
func (h *Runner) apply(c behavior.Command, tickBatch bool) behavior.CommandReceiptFacts {
	h.tellPlayerCommand(c, tickBatch)
	reason := unsupported(c)
	if reason == "" {
		reason = facet.CommandRefusal(h.g, c)
	}
	if reason == "" && c.Kind == behavior.ModCommand {
		id := game.S1CurrentMap(h.g)
		if err := h.ValidateModCommand(c.Module, c.Name, c.ModKind, []byte(c.Payload)); err != nil {
			reason = err.Error()
		}
		game.S1SetMap(h.g, id)
	}
	held := 0
	if c.Kind == command.RecoverCargoToCaravan {
		held = h.stackQty(c.Target)
	}
	var created uint64
	if reason == "" {
		objects := facet.CreationSource(h.g)
		before := behavior.BeforeCommand(c, h.wants(scripting.OnCommandResult), objects)
		f := h.src.Facts
		if c.Provider == "" {
			f = nil
		}
		if f != nil {
			f.BeginCommand(game.S1MapId(game.S1CurrentMap(h.g)), c)
		}
		if reason = h.applyOwner(c); reason == "" {
			created = behavior.CreatedByCommand(c, before, objects)
			reason = behavior.CreationRefused(c, created)
		}
		if f != nil {
			f.EndCommand(reason == "")
		}
		if reason == "" {
			h.tellPlayerEdit(c, tickBatch)
		}
	}
	if c.Kind == command.RecoverCargoToCaravan {
		h.tellCargoRecovery(c, reason, held-h.stackQty(c.Target))
	}
	return h.answer(c, reason, created)
}

// applyOwner hands c to the module or to the core.
func (h *Runner) applyOwner(c behavior.Command) string {
	if c.Kind == behavior.ModCommand {
		err := h.ApplyModCommand(c.Module, c.Name, c.ModKind, []byte(c.Payload))
		if err == nil {
			return ""
		}
		game.S1Notice(h.g, fmt.Sprintf("Module %s dropped a command: %v", c.Module, err))
		return err.Error()
	}
	h.applying, h.ordered = true, ""
	defer func() { h.applying = false }()
	direct := h.due == nil
	if direct {
		h.world.BeginCommands()
		defer h.world.EndCommands()
	}
	reason := cmp.Or(game.S1Apply(h.g, coreCommand(c)), h.ordered)
	if reason == "" && !c.Queue && (c.Kind == command.MovePawn || c.Kind == command.Prioritize || c.Kind == command.EmergencyTend) {
		h.world.ClearQueuedOrder(entity.EntityID(c.Pawn))
	}
	return reason
}

// unsupported is ReasonUnsupported for what the plan leaves to later slices:
// the host's own kinds (22, 23), guarded forms (24) and options the core has
// not got.
func unsupported(c behavior.Command) string {
	bad := c.Kind >= game.S1CommandKindBase && c.Kind != behavior.ModCommand
	switch c.Kind {
	case command.Prioritize:
		bad = c.Mode > command.PrioritizeInterrupt ||
			c.Target != 0 && (c.Order == command.OrderEat || c.Order == command.OrderBuild || c.Order == command.OrderSupply) ||
			c.Order == command.OrderSupply && c.Name != "" || c.Order == command.OrderHaul && c.Count > 0
	case command.DesignateBuild:
		bad = c.Mode != 0 || c.Enabled
	case command.DesignateDeconstruct, command.DeleteZone, command.AssignBedOwner, command.ProposeTrade:
		bad = c.Mode != 0
	case command.AddBill, command.RemoveBill:
		bad = c.Name != "" || c.Target != 0
	case command.SetPenSettings:
		bad = c.Provider != "" && c.Provider != "script" // the check that no animal is stranded comes with slice 17
	case command.CaravanReturn, command.DismissVisitorGroup:
		bad = c.Provider != "" && c.Enabled
	}
	if bad {
		return ReasonUnsupported
	}
	return ""
}

// answer tells only the provider that sent c.
func (h *Runner) answer(c behavior.Command, reason string, created uint64) behavior.CommandReceiptFacts {
	out := behavior.CommandReceiptFacts{Request: c.Request, Kind: c.Kind, Applied: reason == "", Reason: reason, Created: created}
	if c.Provider != "" && c.Provider != "script" && h.wants(scripting.OnCommandResult) {
		h.fire(scripting.Event{Hook: scripting.OnCommandResult, Tick: uint64(h.g.Tick()), Receipt: scripting.CommandReceipt{
			Provider: c.Provider, Request: c.Request, Kind: c.Kind, Applied: out.Applied, Reason: reason, Created: created}})
	}
	return out
}

func (h *Runner) stackQty(id uint64) int {
	st, _ := game.S1MapStacks(game.S1CurrentMap(h.g)).Get(entity.EntityID(id))
	return st.Qty
}

// tellCargoRecovery reports a recovery to everybody who listens to incident
// results; when it worked, the reason holds what was moved.
func (h *Runner) tellCargoRecovery(c behavior.Command, reason string, moved int) {
	info := reason
	if reason == "" {
		info = fmt.Sprintf(`{"caravan_id":%d,"package_id":%d,"source_root":%q,"quantity":%d}`, c.Zone, c.Target, c.Name, moved)
	}
	h.fire(scripting.Event{Hook: scripting.OnIncidentResult, Tick: uint64(h.g.Tick()), Result: scripting.IncidentResult{
		Key: "native_cargo_recovery_result", Request: c.Request, Fired: reason == "", Reason: info, Letter: c.Zone, Pawns: []uint64{c.Target}}})
}

// tellPlayerCommand reports a player's command before anything can refuse it.
func (h *Runner) tellPlayerCommand(c behavior.Command, tickBatch bool) {
	if c.Provider != "" || !h.wants(scripting.OnPlayerCommand) {
		return
	}
	id := c.Map
	if !c.MapSet {
		id = uint32(h.g.ViewedMap())
	}
	var targets []uint64
	for _, t := range [...]uint64{c.Pawn, c.Target, c.Worker, c.Zone} {
		if t != 0 && !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	h.fire(scripting.Event{Hook: scripting.OnPlayerCommand, Tick: uint64(h.g.Tick()), TickBatch: tickBatch,
		PlayerCommand: scripting.PlayerCommand{Kind: c.Kind, Map: id, Targets: targets, Command: c}})
}

// tellPlayerEdit reports an applied player command of a PlayerEditKind, whether
// it changed anything or not.
func (h *Runner) tellPlayerEdit(c behavior.Command, tickBatch bool) {
	if c.Provider != "" || !behavior.PlayerEditKind(c.Kind) || !h.wants(scripting.OnPlayerEdit) {
		return
	}
	e := scripting.PlayerEdit{Map: game.S1MapId(game.S1CurrentMap(h.g)), Pawn: c.Pawn, Index: c.Index, Work: c.Work, Value: c.Count, Command: c}
	switch c.Kind {
	case command.SetWorkPriority:
		if _, ok := work.FromCommand(c.Work); !ok {
			return
		}
	case command.SetSchedule:
		if a := schedule.Activity(c.Mode); c.Index < 0 || c.Index >= len(schedule.Grid{}) || a > schedule.Sleep {
			return
		}
		e.Schedule, e.Work, e.Value = true, command.WorkNone, int(c.Mode)
	}
	h.fire(scripting.Event{Hook: scripting.OnPlayerEdit, Tick: uint64(h.g.Tick()), TickBatch: tickBatch, Edit: e})
}

// ApplyModCommand hands a command to the module's provider that handles
// commands; what it answers with passes the gate and is queued.
func (h *Runner) ApplyModCommand(module, provider string, kind uint16, payload []byte) error {
	if err := h.rejectionError(); err != nil {
		return err
	}
	if _, ok := h.modules.modules[module]; !ok {
		return fmt.Errorf("module is not selected")
	}
	before := len(h.pending)
	err := h.registry.HandleModCommand(module, provider, uint64(h.g.Tick()), kind, payload, h.read, h.submit)
	if fault := h.flushRejected(); fault != nil {
		err = errors.Join(err, fault)
	}
	h.queuePending(before)
	return err
}

// CancelPendingProviderCommands takes the queued commands of exactly one
// provider, or of the given requests of it, out of the queue and then tells it
// so. All are gone before the first receipt. A receipt cannot make the provider
// queue new work here; that is not a lasting ban.
func (h *Runner) CancelPendingProviderCommands(provider string, requests ...uint64) []behavior.Command {
	if h == nil || provider == "" || provider == "script" || h.cancelingProvider != "" || h.rejectionFault != nil {
		return nil
	}
	h.cancelingProvider = provider
	defer func() { h.cancelingProvider = "" }()
	out := h.unqueue(func(c behavior.Command) bool {
		return c.Provider == provider && (len(requests) == 0 || slices.Contains(requests, c.Request))
	})
	for _, c := range out {
		h.answer(c, "provider_canceled", 0)
	}
	return out
}

func (h *Runner) unqueue(match func(behavior.Command) bool) []behavior.Command {
	seqs := h.numbers(match)
	if len(seqs) == 0 {
		return nil
	}
	game.S1Unqueue(h.g, func(seq uint64) bool { _, in := slices.BinarySearch(seqs, seq); return in })
	out := make([]behavior.Command, len(seqs))
	for i, seq := range seqs {
		out[i], _ = h.take(seq)
	}
	return out
}

// ApplyPendingProviderRequests applies the named queued requests of provider
// now, in queue order. Either all of them are waiting or nothing is touched.
func (h *Runner) ApplyPendingProviderRequests(provider string, requests []uint64) error {
	if provider == "" || provider == "script" || len(requests) == 0 {
		return fmt.Errorf("invalid provider request selection")
	}
	for i, id := range requests {
		if id == 0 || slices.Contains(requests[:i], id) {
			return fmt.Errorf("invalid provider request %d", id)
		}
	}
	match := func(c behavior.Command) bool { return c.Provider == provider && slices.Contains(requests, c.Request) }
	seen := map[uint64]bool{}
	for _, seq := range h.numbers(match) {
		id := h.queued[seq].Request
		if seen[id] {
			return fmt.Errorf("duplicate pending provider request %d", id)
		}
		seen[id] = true
	}
	if len(seen) != len(requests) {
		return fmt.Errorf("provider requests missing from native queue")
	}
	for _, c := range h.unqueue(match) {
		if reason := h.ApplyNow(c); reason != "" {
			return fmt.Errorf("provider request %d refused: %s", c.Request, reason)
		}
	}
	return nil
}
