// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"

	"rimworld-go/internal/application/game/dossierview"
	"rimworld-go/internal/application/game/orders"
	"rimworld-go/internal/application/game/quest"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/pawn/schedule"
	qd "rimworld-go/internal/domain/quest"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// S1Push queues c like Enqueue and returns the sequence number it got (0: a
// command of kind None is not queued).
func S1Push(g *Game, c command.Command) uint64 {
	last := g.cmds.Last()
	if g.Enqueue(c); g.cmds.Last() == last {
		return 0
	}
	return g.cmds.Last()
}

// S1Unqueue takes the commands that drop names out of the queue. The others
// keep their order and their envelopes.
func S1Unqueue(g *Game, drop func(seq uint64) bool) {
	var kept []command.Command
	for _, c := range g.cmds.Items() {
		if !drop(c.Seq) {
			kept = append(kept, c)
		}
	}
	g.cmds.Restore(kept, g.cmds.Last())
	g.viewGen++
}

// S1ScriptItem reports that the run's content has item key.
func S1ScriptItem(g *Game, key string) bool {
	_, ok := scriptKind(g, key)
	return ok
}

// S1Direct runs do, a direct command, with map id current and the list of its
// recent configuration edits empty; false: the map is not open.
func S1Direct(g *Game, id MapID, do func()) bool {
	m := mapByID(g, uint32(id))
	if m == nil {
		return false
	}
	cur := g.mapState
	g.mapState, m.configEdits = m, m.configEdits[:0]
	defer func() { g.mapState = cur }()
	do()
	return true
}

// S1Notice posts text to the player at the colony's home.
func S1Notice(g *Game, text string) {
	x, y := g.home()
	g.message(x, y, "%s", text)
}

// S1Apply applies c on the current map the way the command phase does and
// returns why its owner refused it, "" when it was applied. The core drops
// most of these reasons; here its owners are asked for them. Orders that go
// through the order queue report theirs to S1Host.Ordered.
func S1Apply(g *Game, c command.Command) string {
	pawn, target := entity.EntityID(c.Pawn), entity.EntityID(c.Target)
	g.viewGen++
	switch c.Kind {
	case command.Capture:
		return g.care.StartCapture(pawn, target, false)
	case command.Arrest:
		return g.care.StartArrest(pawn, target, false)
	case command.SetFoodPolicy, command.EditFoodPolicy:
		return s1Refused(!g.sk.diet.Apply(c, dietEaters{g}), "invalid_policy")
	case command.SetApparelPolicy, command.EditApparelPolicy:
		return s1Refused(!outfitBook(g).Apply(c, outfitWearers{g}), "invalid_policy")
	case command.AcceptQuest, command.DismissQuest, command.RestoreQuest, command.FulfilRequest,
		command.Negotiate, command.SetRewardPref, command.DevOfferQuest:
		return s1Quest(g, c)
	case command.MovePawn, command.Prioritize, command.EmergencyTend:
		return s1Order(g, pawn, c)
	case command.DropGear:
		if c.Queue {
			return s1Order(g, pawn, c)
		}
	case command.DesignateTame, command.DesignateHunt, command.DesignateSlaughter, command.Undesignate:
		if target != 0 && (c.Kind != command.Undesignate || c.Order == command.OrderTame) {
			return s1MarkAnimal(g, target, c)
		}
	case command.ThrowGrenade, command.PopSmokepop:
		if _, beast := g.animals.Get(pawn); beast || g.standingRaider(pawn) || !g.positions.Has(pawn) {
			return ReasonIncapable
		}
		if c.Kind == command.PopSmokepop {
			return s1Refused(!g.combat.Gear.Pop(pawn), ReasonIncapable)
		}
		return s1Refused(!g.combat.Drafts.Throw(pawn, c.X, c.Y), ReasonIncapable)
	case command.RecoverCargoToCaravan:
		before, _ := g.stacks.Get(target)
		g.applyOne(c)
		after, _ := g.stacks.Get(target)
		return s1Refused(before.Qty == after.Qty, "cargo_source_missing_or_stale")
	}
	why := s1Before(g, c)
	g.applyOne(c)
	return why
}

func s1Refused(refused bool, why string) string {
	if refused {
		return why
	}
	return ""
}

// s1Before is why the core will silently leave c without effect.
func s1Before(g *Game, c command.Command) string {
	pawn := entity.EntityID(c.Pawn)
	switch c.Kind {
	case command.SetWorkEnabled, command.SetWorkPriority:
		t, ok := work.FromCommand(c.Work)
		if !ok {
			return "invalid_work"
		}
		if !g.labor.Has(pawn) {
			return "unknown_pawn"
		}
		on := c.Enabled
		if c.Kind == command.SetWorkPriority {
			on = c.Count > 0
		}
		return s1Refused(on && g.incapableWork(pawn).Enabled(t), "incapable")
	case command.SetSchedule:
		a := schedule.Activity(c.Mode)
		return s1Refused(c.Index < 0 || c.Index >= len(g.sched) || a < schedule.Anything || a > schedule.Sleep, "bad_schedule")
	case command.RenamePawn:
		if p, ok := g.personBio(pawn); ok {
			_, ok = dossierview.RenamePerson(p, c.Name)
			return s1Refused(!ok, "bad_name")
		}
	case command.AcceptLetter:
		now := uint64(g.clock.Now())
		l, ok := g.letters.Get(c.Target)
		switch {
		case ok && l.Until != 0 && l.Until <= now:
			return "letter_expired"
		case !ok || l.Join == 0 && l.Wanderer == 0 || l.Wanderer == 0 && (!g.visitor(l.Join) || !g.alive(l.Join)):
			return "join_unavailable"
		}
	}
	return ""
}

// s1Quest is questCommand with its refusal returned.
func s1Quest(g *Game, c command.Command) string {
	q, id := questOf(g), qd.ID(c.Index)
	if q == nil {
		return "quest_unavailable"
	}
	var cmd quest.Cmd
	switch c.Kind {
	case command.AcceptQuest:
		cmd = quest.Accept(id, c.Count)
	case command.DismissQuest:
		cmd = quest.Dismiss(id)
	case command.RestoreQuest:
		cmd = quest.Restore(id)
	case command.FulfilRequest:
		cmd = quest.Fulfil(id, uint64(c.Target))
	case command.Negotiate:
		cmd = quest.Negotiate(id, uint64(c.Target))
	case command.SetRewardPref:
		cmd = quest.SetPref(c.Index, c.Enabled)
	default:
		cmd = quest.OfferKind(qd.KindID(c.Index))
	}
	if err := q.Apply(cmd); err != nil {
		g.worldNote("The quest order was refused: %v.", err)
		return err.Error()
	}
	return ""
}

// s1Order applies an order of a colonist. A queued, interrupting or native
// order answers through execOrder; a plain one is judged by the same checks
// before the core applies it, because it does so without a word.
func s1Order(g *Game, id entity.EntityID, c command.Command) string {
	plain := c.Kind == command.MovePawn || c.Kind == command.Prioritize
	switch _, breaking := g.breaks[id]; {
	case g.fogRefuses(c):
		return "fogged"
	case !g.alive(id) || plain && (!slices.Contains(g.pawnIDs, id) || !g.onMap(id)):
		return ReasonGone
	case plain && breaking:
		return "mental_break"
	case c.Queue && (g.followingOrder(id) || len(g.orderQueue[id]) > 0) && len(g.orderQueue[id]) >= MaxQueuedOrders:
		g.applyOne(c)
		return "order_queue_full"
	case c.Kind == command.Prioritize && c.Order == command.OrderDoBill:
		if probe := c; !g.craft.Bills.BindOrder(&probe) {
			return ReasonGone
		}
	}
	if c.Queue || c.Kind == command.Prioritize && (c.Order.NativeOrder() || c.Mode == command.PrioritizeInterrupt) {
		g.applyOne(c)
		return ""
	}
	why := ""
	switch {
	case c.Kind == command.EmergencyTend:
		why = g.care.Doctor.CanEmergencyTend(id, entity.EntityID(c.Target))
	case c.Kind == command.MovePawn && !g.grid.Walkable(c.X, c.Y):
		why = ReasonBlocked
	case c.Kind == command.MovePawn && !g.reachable(id, c.X, c.Y):
		why = ReasonUnreachable
	case c.Kind == command.Prioritize && c.Order.TargetsPawn():
		if s1Command(g, c) {
			return ""
		}
		delete(g.orderQueue, id)
		why = g.care.Force(id, c.Order, entity.EntityID(c.Target))
		g.followPlainOrder(id, c)
		return why
	case c.Kind == command.Prioritize:
		_, why = g.forcedJob(id, c.Order, c.X, c.Y, construction.Layer(c.Layer))
	}
	g.applyOne(c)
	if j, _ := g.jobs.Get(id); why == "" && j.State == job.Fail {
		return j.Fail.String()
	}
	return why
}

// s1MarkAnimal marks or unmarks the one animal a command names, under the
// rules of the rectangle form.
func s1MarkAnimal(g *Game, id entity.EntityID, c command.Command) string {
	a, ok := g.animals.Get(id)
	p, placed := g.positions.Get(id)
	if !ok || !placed || a.Dead() || g.fogged(p.X, p.Y) {
		return "invalid_target"
	}
	switch {
	case c.Kind == command.Undesignate:
		a.TameMark = false
	case c.Kind == command.DesignateTame && !a.Tame && animal.DefOf(a.Species).TameChance != 0 && !foreignPackAnimal(g, id):
		a.TameMark = true
	case c.Kind == command.DesignateHunt, c.Kind == command.DesignateSlaughter && orders.Slaughterable(a):
		a.Designated = true
	default:
		return "invalid_target"
	}
	g.animals.Set(id, a)
	return ""
}

// S1LastTalks is when id last did something with each other person that is still
// in its social log, a bounded one.
func S1LastTalks(g *Game, id entity.EntityID) map[entity.EntityID]uint64 {
	out := map[entity.EntityID]uint64{}
	if g.soc == nil {
		return out
	}
	for _, e := range g.soc.logs[id] {
		other := e.A
		if other == id {
			other = e.B
		}
		if other != 0 && other != id {
			out[other] = max(out[other], e.Tick)
		}
	}
	return out
}

// S1Seed is the seed of the world's random streams.
func S1Seed(g *Game) uint64 { return g.streams.seed }
