// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package craft

import (
	"slices"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/entity"
)

// s1Asks is a host that notes the job a worker would get and gives none.
type s1Asks struct {
	Host
	postponed func(id, bench entity.EntityID) bool
	found     bool
}

func (h *s1Asks) StartJob(entity.EntityID, job.Record) bool {
	h.found = true
	return false
}
func (h *s1Asks) Postponed(id, bench entity.EntityID) bool  { return h.postponed(id, bench) }
func (h *s1Asks) Postpone(entity.EntityID, entity.EntityID) {}
func (h *s1Asks) StackFirst(entity.EntityID, int, int, []entity.EntityID) bool {
	return false
}

// Bench ends the search once a job is found.
func (h *s1Asks) Bench(id entity.EntityID) (construction.Building, bool) {
	if h.found {
		return construction.Building{}, false
	}
	return h.Host.Bench(id)
}

// S1BillReady answers whether a worker with work types m would get a bill now,
// by the search that hands them out. The answer is good for one tick: the
// function holds on to the shop. postponed says whether a worker has put a bench
// off: the core's own list drops old entries as it is asked.
func S1BillReady(s *Shop, postponed func(id, bench entity.EntityID) bool) func(id entity.EntityID, m work.Mask) bool {
	h := &s1Asks{Host: s.h, postponed: postponed}
	bills := *s.bills
	bills.list = make(map[entity.EntityID][]recipe.Bill, len(s.bills.list))
	var benches []entity.EntityID
	for id, rows := range s.bills.list {
		if len(rows) > 0 {
			bills.list[id] = slices.Clone(rows)
			benches = append(benches, id)
		}
	}
	slices.Sort(benches)
	r := *s
	r.h, r.bills, r.buf = h, &bills, planBuf{}
	r.p.h, r.p.bills = h, &bills
	return func(id entity.EntityID, m work.Mask) bool {
		h.found = false
		for _, bid := range benches {
			copy(bills.list[bid], s.bills.list[bid]) // the search puts a bill without ingredients off
			if r.assignBench(id, m, bid, -1, false, nil); h.found {
				return true
			}
		}
		return false
	}
}

// s1Stock is a host with only some of the stacks.
type s1Stock struct {
	Host
	ids []entity.EntityID
}

func (h s1Stock) ItemIDs() []entity.EntityID { return h.ids }

// S1RecipeReady reports whether id could work recipe key at a bench of kind
// placed with its work spot at spot, from the free stacks on the cells within
// accepts. can are the works it does.
func S1RecipeReady(s *Shop, id entity.EntityID, kind construction.Kind, key string, can work.Mask, spot [2]int, within func(x, y int) bool) bool {
	rid, ok := s.bills.book.IDOf(key)
	if !ok {
		return false
	}
	d, bl := s.bills.book.DefOf(rid), recipe.Bill{Recipe: rid}
	if !s.validRecipe(kind, d) || !can.Enabled(d.WorkType()) || !s.workerOK(id, bl, d) {
		return false
	}
	var ids []entity.EntityID
	for _, sid := range s.h.ItemIDs() {
		if st, ok := s.h.Stack(sid); ok && within(st.X, st.Y) {
			ids = append(ids, sid)
		}
	}
	p := s.p
	p.h = s1Stock{s.h, ids}
	_, ok = p.plan(0, bl, d, spot, &planBuf{}) // 0: what others hold is not free, nor what id holds for another job
	return ok
}
