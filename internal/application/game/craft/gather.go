// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package craft

import (
	"cmp"
	"slices"

	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/gameplay"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
)

// IngredientRetry is how long a bill whose ingredients could not be found
// waits before it searches again (PRD-1: the retry cooldown, so a bill
// with nothing to gather never rescans every tick; original tuning — the
// wiki publishes none).
const IngredientRetry = 500

// spoilHorizon is how close to rotting, in whole hours, a stack must be for a
// bill to take it ahead of nearer ones (CSE-033, 3 days, ours).
const spoilHorizon = 3 * clock.HoursPerDay

// notSpoiling is pick.spoil for a stack that keeps past spoilHorizon.
const notSpoiling = spoilHorizon

// pick is one stack an ingredient search takes from: how many (take),
// and, while planning, what is left of it (left), how far it lies from
// the bench's work spot (d) and how soon it spoils (spoil, CSE-033).
type pick struct {
	id    entity.EntityID
	kind  item.Kind
	x, y  int
	take  int
	left  int
	d     int
	spoil int
	st    item.Stack
}

// planner searches the colony's stacks for a bill's ingredients.
type planner struct {
	h     Host
	bills *Bills // its book: the run's recipes, smelting plugin items too (PLG-026)
}

// book is the run's recipe book (zero: core).
func (p planner) book() recipe.Book {
	if p.bills == nil {
		return recipe.Book{}
	}
	return p.bills.book
}

// planBuf is an ingredient search's scratch: the candidate stacks and the
// picks, kept between searches so the tick path reuses them.
type planBuf struct{ cands, picks []pick }

// fits reports a stack the single-stack search found that bill bl may
// still use: not a forbidden kind, inside the bill's radius of spot and
// in its ingredient source, if it names one (RES-1).
func (p planner) fits(bl recipe.Bill, st item.Stack, spot [2]int) bool {
	// FOOD-3: a rotten body only burns (wiki: Corpse)
	return bl.AllowsStack(st) && (!st.Rotten() || bl.Recipe == recipe.Cremate) && (bl.Radius <= 0 || pathing.Dist(spot[0], spot[1], st.X, st.Y) <= bl.Radius) &&
		(bl.Source == 0 || p.h.InSource(bl.Source, st.X, st.Y))
}

// usable is how much of a stack pawn id may gather for bill bl (0: none):
// lying free, not forbidden or spoilt (a rotten body still burns),
// allowed by the bill, inside its radius and source; the part other
// pawns haven't claimed (RES-1: two crafters share a stack).
func (p planner) usable(id, sid entity.EntityID, st item.Stack, bl recipe.Bill, spot [2]int) int {
	if st.Carrier != 0 || st.Forbidden || st.Qty <= 0 || st.Rotten() && st.Kind != item.CorpseHuman {
		return 0
	}
	if !p.fits(bl, st, spot) {
		return 0
	}
	return p.h.Claims().FreeFor(id, sid, st.Qty)
}

// minds reports the bill's search should put what spoils first: the rule,
// and never for a doctor's recipe (CSE-033).
func (p planner) minds(d recipe.Def) bool {
	return d.Skill != work.Doctor && p.h.Rule(gameplay.SpoilingIngredients)
}

// spoilHours is how many whole hours st keeps, under spoilHorizon, else
// notSpoiling (what never rots too).
func spoilHours(st item.Stack) int {
	if st.Shelf() == 0 {
		return notSpoiling
	}
	return min(st.FreshTicks()/clock.TicksPerHour, notSpoiling)
}

// plan gathers d's ingredients for pawn id (0: anyone) from the stacks
// nearest the work spot, ties by id, and with the rule on (CSE-033) those
// about to spoil before those: each ingredient from as many stacks
// as it takes, except one that takes up to Max from a single stack (a
// drying batch). The picks come grouped by kind (one carried load per
// run), in buf until the next search; ok is false when an ingredient
// can't be had.
func (p planner) plan(id entity.EntityID, bl recipe.Bill, d recipe.Def, spot [2]int, buf *planBuf) ([]pick, bool) {
	cands, out := buf.cands[:0], buf.picks[:0]
	defer func() { buf.cands, buf.picks = cands[:0], out[:0] }()
	var inBuf [4]recipe.Input
	ins := d.AppendInputs(inBuf[:0])
	minds, rb := p.minds(d), p.book()
	for _, sid := range p.h.ItemIDs() {
		st, ok := p.h.Stack(sid)
		if !ok || !acceptedBy(rb, ins, st) {
			continue
		}
		left := p.usable(id, sid, st, bl, spot)
		if left <= 0 {
			continue
		}
		spoil := notSpoiling
		if minds {
			spoil = spoilHours(st)
		}
		cands = append(cands, pick{id: sid, kind: st.Kind, x: st.X, y: st.Y, left: left,
			d: pathing.Dist(spot[0], spot[1], st.X, st.Y), spoil: spoil, st: st})
	}
	slices.SortFunc(cands, func(a, b pick) int {
		if c := cmp.Compare(a.spoil, b.spoil); c != 0 {
			return c
		}
		if c := cmp.Compare(a.d, b.d); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})
	for _, in := range ins {
		var ok bool
		if out, ok = takeFor(rb, in, cands, out); !ok {
			return out, false
		}
	}
	return groupByKind(out), true
}

// acceptedBy reports a stack one of ins takes in the run of book rb.
func acceptedBy(rb recipe.Book, ins []recipe.Input, st item.Stack) bool {
	for _, in := range ins {
		if rb.TakesStack(in, st) {
			return true
		}
	}
	return false
}

// takeFor picks input in's quantity from cands (nearest first), lowering
// what is left of each so the next input doesn't count it twice.
func takeFor(rb recipe.Book, in recipe.Input, cands, out []pick) ([]pick, bool) {
	only := item.Kind(0)
	if in.Stuff != 0 { // PRD-2: one material only, the nearest there is enough of
		var ok bool
		if only, ok = enoughOf(rb, in, cands); !ok {
			return out, false
		}
	}
	need := in.Qty
	for i := range cands {
		c := &cands[i]
		if c.left <= 0 || !rb.TakesStack(in, c.st) || only != 0 && c.kind != only {
			continue
		}
		if in.Max > 0 { // one stack, up to Max of it
			if c.left < in.Qty || c.left != c.st.Qty {
				continue
			}
			c.take, c.left = in.Take(c.left), 0
			return append(out, *c), true
		}
		take := min(in.Items(c.st, need), c.left) // FOOD-4: food by nutrition (Weight)
		c.left -= take
		need = max(0, need-take*in.Weight(c.st))
		pk := *c
		pk.take = take
		out = append(out, pk)
		if need == 0 {
			return out, true
		}
	}
	return out, false
}

// enoughOf is the material, nearest first, the candidates hold at least
// in.Qty of (a stuffed product is made of one material).
func enoughOf(rb recipe.Book, in recipe.Input, cands []pick) (item.Kind, bool) {
	var have [256]int
	for _, c := range cands {
		if c.left > 0 && rb.TakesStack(in, c.st) {
			have[c.kind] += c.left
		}
	}
	for _, c := range cands {
		if c.left > 0 && have[c.kind] >= in.Qty && rb.TakesStack(in, c.st) {
			return c.kind, true
		}
	}
	return 0, false
}

// groupByKind orders picks so each kind's run is consecutive (kinds by
// first appearance), keeping the nearest-first order inside a run, and
// folds two picks of one stack (two inputs taking the same kind) into one.
func groupByKind(ps []pick) []pick {
	var buf [8]item.Kind
	kinds := buf[:0]
	for _, p := range ps {
		if !slices.Contains(kinds, p.kind) {
			kinds = append(kinds, p.kind)
		}
	}
	if len(kinds) > 1 {
		slices.SortStableFunc(ps, func(a, b pick) int {
			return cmp.Compare(slices.Index(kinds, a.kind), slices.Index(kinds, b.kind))
		})
	}
	out := ps[:0]
	for _, p := range ps {
		if i := slices.IndexFunc(out, func(o pick) bool { return o.id == p.id }); i >= 0 {
			out[i].take += p.take
			continue
		}
		out = append(out, p)
	}
	return out
}

// Nearest is the nearest free stack pawn id may take (id 0: anyone) that
// feeds in on its own, ties by id (0 when none): bills, and the game's
// refuelling, surgery and medicine fetches.
func (s *Shop) Nearest(id entity.EntityID, in recipe.Input) (entity.EntityID, item.Stack) {
	return s.p.nearest(id, in)
}

// nearest is Nearest: loose, and enough of it unclaimed by other pawns
// (RES-1).
func (p planner) nearest(id entity.EntityID, in recipe.Input) (entity.EntityID, item.Stack) {
	px, py, _ := p.h.Pos(id)
	var best entity.EntityID
	var bst item.Stack
	bestD, rb := 1<<30, p.book()
	for _, iid := range p.h.ItemIDs() {
		st, ok := p.h.Stack(iid)
		if !ok || st.Qty < in.Qty || !p.loose(rb, in, st) {
			continue
		}
		if p.h.Claims().FreeFor(id, iid, st.Qty) < in.Qty {
			continue
		}
		if d := pathing.Dist(px, py, st.X, st.Y); d < bestD || d == bestD && iid < best {
			best, bst, bestD = iid, st, d
		}
	}
	return best, bst
}

// Load is the free stack that gives pawn id most of a load of n of kind k,
// ties by distance, then id, its cell and how many it gives (0 when none):
// goods for caravans and transport pods may lie in several smaller stacks
// (wiki: Caravan, Transport pod; the order is original tuning, for the
// fewest trips). A stack another pawn has claimed any of is left alone:
// a loader claims its stack whole. So is one id may not go to or cannot
// reach, or it would hide the smaller ones behind it; that is asked last,
// only of a stack better than the best so far.
func (s *Shop) Load(id entity.EntityID, k item.Kind, n int) (best entity.EntityID, x, y, give int) {
	p := s.p
	px, py, _ := p.h.Pos(id)
	bestD, in, rb := 0, recipe.Input{Kind: k}, p.book()
	for _, iid := range p.h.ItemIDs() {
		st, ok := p.h.Stack(iid)
		if !ok || !p.loose(rb, in, st) || st.Qty <= 0 {
			continue
		}
		g, d := min(n, st.Qty), pathing.Dist(px, py, st.X, st.Y)
		if g < give || g == give && (d > bestD || d == bestD && iid > best) || p.h.Claims().FreeFor(id, iid, st.Qty) < st.Qty {
			continue
		}
		if !p.h.Allowed(id, st.X, st.Y) || !p.h.Reachable(id, st.X, st.Y) {
			continue
		}
		best, x, y, give, bestD = iid, st.X, st.Y, g, d
	}
	return best, x, y, give
}

// loose reports a stack lying free that in takes: not carried, forbidden
// or rotten (a rotten body still burns on a pyre).
func (p planner) loose(rb recipe.Book, in recipe.Input, st item.Stack) bool {
	return st.Carrier == 0 && !st.Forbidden && rb.TakesStack(in, st) && (!st.Rotten() || st.Kind == item.CorpseHuman)
}

// available reports whether bill bl at a bench with work spot spot can
// have its ingredients now (the read model's "waiting for ingredients").
// It allocates nothing for a single-input recipe: the read model asks
// for every bill on every view build.
func (p planner) available(bl recipe.Bill, d recipe.Def, spot [2]int) bool {
	if len(d.Inputs) > 0 {
		var buf planBuf
		_, ok := p.plan(0, bl, d, spot, &buf)
		return ok
	}
	in := d.Input
	if sid, st := p.nearest(0, in); sid != 0 && p.fits(bl, st, spot) {
		return true
	}
	n := 0
	var have [256]int // PRD-2: a stuffed input counts each material on its own
	rb := p.book()
	for _, sid := range p.h.ItemIDs() {
		st, ok := p.h.Stack(sid)
		if !ok || !rb.TakesStack(in, st) {
			continue
		}
		free := p.usable(0, sid, st, bl, spot)
		if free <= 0 {
			continue
		}
		if in.Max > 0 { // one stack, up to Max of it
			if free >= in.Qty && free == st.Qty {
				return true
			}
			continue
		}
		if in.Stuff != 0 {
			if have[st.Kind] += free; have[st.Kind] >= in.Qty {
				return true
			}
			continue
		}
		if n += free * in.Weight(st); n >= in.Qty { // FOOD-4: food by nutrition
			return true
		}
	}
	return false
}
