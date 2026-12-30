// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package observe

import (
	"slices"

	"rimworld-go/pkg/diag"
	"rimworld-go/pkg/modapi"
)

// spec is one read of a request, resolved for this call.
type spec struct {
	id           modapi.FacetID
	known, delta modapi.FamilyMask
	rows         Rows
	has          func(uint64) bool // nil: every row of the facet
	facet        *facet            // nil: no source
	log          *Log
}

// ChangesSince reads with the ordinary page limits.
func (e *Engine) ChangesSince(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	const size = modapi.ObservationQueryMaxBytes
	return e.changes(modapi.ObservationQueryRequest{MapID: mapID, Epoch: epoch, Cursor: cursor, Reads: reads, Budget: budget}, page{modapi.ObservationQueryMaxRows, size, size, false})
}

// ChangesSinceTyped is ChangesSince with detached values instead of encoded
// fields.
func (e *Engine) ChangesSinceTyped(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	const size = modapi.ObservationQueryMaxBytes
	return e.changes(modapi.ObservationQueryRequest{MapID: mapID, Epoch: epoch, Cursor: cursor, Reads: reads, Budget: budget}, page{modapi.ObservationQueryMaxRows, size, size, true})
}

// ChangesSinceBudgeted reads a page of the size the host granted. pageCeiling
// is its largest page: a row that fits that one is put off, not given up.
func (e *Engine) ChangesSinceBudgeted(q modapi.ObservationQueryRequest, pageBytes, pageCeiling uint32, typed bool) modapi.ChangeBatch {
	if pageBytes < modapi.ObservationQueryMaxBytes || pageBytes > pageCeiling || pageCeiling > modapi.ObservationQueryMaxTrustedBytes {
		pageBytes, q.Budget = modapi.ObservationQueryMaxBytes, 0
	}
	return e.changes(q, page{modapi.ObservationQueryMaxTrustedRows, pageBytes, pageCeiling, typed})
}

type page struct {
	maxRows, bytes, ceiling uint32
	typed                   bool
}

func (e *Engine) changes(q modapi.ObservationQueryRequest, pg page) modapi.ChangeBatch {
	batch := modapi.ChangeBatch{MapID: q.MapID, Unknown: make([]modapi.FamilyMask, len(q.Reads))}
	for i, r := range q.Reads {
		batch.Unknown[i] = r.Families
	}
	if q.Budget == 0 || q.Budget > pg.maxRows || !validReads(q.Reads) {
		return batch
	}
	if m := e.world.Map(q.MapID); m != nil {
		m.On(func() { e.tracker(m).changes(q, pg, &batch) })
	}
	return batch
}

// resolve finds the sources of the reads and brings them up to date.
func (t *tracker) resolve(reads []modapi.FacetFamilies) ([]spec, *scope) {
	specs, kept := make([]spec, len(reads)), make([]scopeRead, len(reads))
	for i, r := range reads {
		s := &specs[i]
		s.id = r.Facet
		kept[i] = scopeRead{facet: r.Facet, asked: r.Families, selector: r.Selector}
		if s.facet = t.facet(r.Facet); s.facet == nil {
			continue
		}
		sc := s.facet.source.Scope(r.Selector, r.Families)
		if sc.Delta&^sc.Full != 0 {
			panic("observe: a scope follows families it cannot read")
		}
		s.known, s.delta, s.rows = sc.Full&r.Families, sc.Delta&r.Families, sc.Rows
		if s.log = sc.Log; s.log == nil {
			s.log = s.facet.log
		}
		if sub, ok := sc.Rows.(Subset); ok {
			s.has = sub.Has
		}
		kept[i].known, kept[i].delta, kept[i].binds = s.known, s.delta, boundTo(sc.Binds, s.known)
	}
	for i := range specs {
		if s := &specs[i]; s.facet != nil {
			// Whoever has read an announced family hears of it from now on, also
			// after its cursor is gone: it waits for the news, it does not ask.
			s.log.tell |= s.known & modapi.ObservationNotificationFamilies(s.id, reads[i].Selector)
			s.facet.told |= s.log.tell
			s.facet.follow(s.delta)
		}
	}
	for i := range specs {
		if s := &specs[i]; s.delta != 0 {
			s.facet.source.Refresh(s.delta)
		}
	}
	return specs, newScope(kept)
}

func (t *tracker) changes(q modapi.ObservationQueryRequest, pg page, batch *modapi.ChangeBatch) {
	specs, asked := t.resolve(q.Reads)
	defer func() {
		for i := range specs {
			if specs[i].facet != nil {
				specs[i].facet.follow(0)
			}
		}
	}()
	batch.Epoch = t.epoch
	fullOnly, anyDelta := false, false
	for i := range specs {
		batch.Unknown[i] &^= specs[i].known
		fullOnly = fullOnly || specs[i].known&^specs[i].delta != 0
		anyDelta = anyDelta || specs[i].delta != 0
	}
	if len(specs) == 1 {
		batch.FullOnlyFamilies, batch.WriterFamilies = specs[0].known&^specs[0].delta, specs[0].delta
	}

	p, same, why := t.start(q, asked, specs, fullOnly)
	if why != "" {
		if diag.Enabled {
			diag.Event("observation.full_reset", "map", q.MapID, "epoch", q.Epoch, "cursor", q.Cursor,
				"result_epoch", t.epoch, "scope_count", len(specs), "reason", why)
		}
		p = position{scope: asked, full: true, base: t.revision}
	} else {
		batch.From = q.Cursor
		if !fullOnly && !p.full && !p.delta && !p.more && !t.newer(p.base, specs) {
			// Nothing new: the old cursor stays good, also for reading other
			// families together with these.
			batch.To = q.Cursor
			return
		}
	}

	w := &pageWriter{t: t, pg: pg, batch: batch, budget: q.Budget}
	w.room, w.most = pageRoom(pg.bytes, q.Reads, *batch, pg.typed), pageRoom(pg.ceiling, q.Reads, *batch, pg.typed)
	if p.full {
		w.full(&p, specs)
	} else {
		w.delta(&p, specs)
	}
	batch.WorkUsed = q.Budget - w.budget
	batch.More = p.full || p.delta || t.pending(p.base, specs)
	if !batch.More {
		p.base = t.revision
	}
	t.issued++
	batch.To = t.issued

	if fullOnly && !anyDelta {
		// Nothing here can be continued later; only an unfinished read needs its
		// cursor.
		if same && batch.From != 0 {
			t.drop(q.Cursor)
		}
		if !batch.More {
			return
		}
	}
	if len(specs) == 1 {
		batch.WriterFamilies &^= batch.Unknown[0]
	}
	p.finish(specs, *batch)
	t.makeRoom(q.Cursor, same, fullOnly && q.Cursor == 0, asked.key)
	t.keep(batch.To, p)
}

// start finds where the read goes on. why says what makes it a new Full.
func (t *tracker) start(q modapi.ObservationQueryRequest, asked *scope, specs []spec, fullOnly bool) (p position, same bool, why string) {
	p, ok := t.cursors[q.Cursor]
	switch {
	case q.Cursor == 0:
		return p, false, "zero_cursor"
	case q.Epoch != t.epoch:
		return p, false, "epoch_changed"
	case !ok:
		return p, false, "cursor_missing"
	}
	switch {
	case p.scope.key == asked.key:
		same = true
	case p.scope.narrowedBy(asked):
		if p.delta {
			// The order of what is left can hang on a family that is gone. Start
			// this window over; what was read before it stays read.
			p.after, p.read = p.base, 0
		}
		p.scope = asked
	default:
		return p, false, "scope_binding_changed"
	}
	switch {
	case p.needsFull(specs):
		why = "coverage_recovered"
	case !kept(p, specs):
		why = "history_or_membership_lost"
	case fullOnly && !p.full && !p.more:
		why = "current_only"
	}
	return p, same, why
}

// kept reports that the logs still hold everything after the cursor.
func kept(p position, specs []spec) bool {
	for i := range specs {
		floor := p.base
		if p.delta && i < p.read {
			floor = p.target
		}
		if s := &specs[i]; s.delta != 0 && floor < newest(&s.log.lost, s.delta) {
			return false
		}
	}
	return true
}

func (t *tracker) newer(rev uint64, specs []spec) bool {
	return slices.ContainsFunc(specs, func(s spec) bool {
		return s.delta != 0 && newest(&s.log.latest, s.delta) > rev
	})
}

func (t *tracker) pending(rev uint64, specs []spec) bool {
	return slices.ContainsFunc(specs, func(s spec) bool {
		return s.delta != 0 && s.log.pending(rev, s.delta, s.has)
	})
}

// pageWriter fills one page.
type pageWriter struct {
	t      *tracker
	pg     page
	batch  *modapi.ChangeBatch
	budget uint32
	// room is what this page still takes, most what the largest page would.
	room, most int
}

func (w *pageWriter) full(p *position, specs []spec) {
	for ; p.read < len(specs); p.read, p.after = p.read+1, 0 {
		s := &specs[p.read]
		if s.known == 0 {
			continue
		}
		for {
			id, ok := s.rows.Next(p.after)
			if !ok {
				break
			}
			if w.budget == 0 {
				return
			}
			w.budget--
			if !w.row(s, p.read, write{id: id, families: s.known}) {
				return
			}
			p.after = id
		}
	}
	p.full, p.read, p.after = false, 0, 0
}

func (w *pageWriter) delta(p *position, specs []spec) {
	if !p.delta {
		p.delta, p.target, p.after = true, w.t.revision, p.base
	}
	for ; p.read < len(specs); p.read, p.after = p.read+1, p.base {
		s := &specs[p.read]
		if s.delta == 0 || newest(&s.log.latest, s.delta) <= p.after {
			continue
		}
		for _, c := range s.log.changed(p.base, p.after, p.target, s.delta, s.has) {
			if w.budget == 0 {
				return
			}
			w.budget--
			if !w.row(s, p.read, c) {
				return
			}
			p.after = c.revision
		}
	}
	p.base, p.delta, p.read, p.after = p.target, false, 0, 0
}

// row adds one row and reports false when it must wait for the next page.
func (w *pageWriter) row(s *spec, read int, c write) bool {
	families := s.rows.Families(c.id, c.families)
	if families == 0 {
		return true
	}
	row := modapi.ChangeRow{Facet: s.id, ID: c.id, Families: families, Tombstone: c.gone}
	if !c.gone {
		fields, ok := s.rows.Read(c.id, families)
		if !ok {
			return true // gone since; its end is a later entry
		}
		var err error
		row.Families, row.Fields, row.Values, err = w.t.engine.encode(s.id, families, fields, w.pg.typed)
		if err != nil {
			row.Families = 0
		}
		w.batch.Unknown[read] |= families &^ row.Families
		if row.Families == 0 {
			return true
		}
	}
	n, had := len(w.batch.Rows), cap(w.batch.Rows)
	rows := append(w.batch.Rows, row)
	size := uint64(len(row.Fields)) + 96
	if w.pg.typed {
		size = retained(row, cap(rows)-had)
	}
	if size <= uint64(w.room) {
		w.room -= int(size)
		w.batch.Rows = rows
		if diag.Enabled {
			diag.Add(diag.CounterRows, 1)
		}
		return true
	}
	if n < had {
		rows[n] = modapi.ChangeRow{}
	}
	if n != 0 || size <= uint64(w.most) {
		return false
	}
	// No page can hold it, and a row is not cut in two.
	w.batch.Unknown[read] |= row.Families
	return true
}

// pageRoom is what a page has left for rows. An encoded page reserves its head,
// a typed one counts the memory its receiver keeps.
func pageRoom(size uint32, reads []modapi.FacetFamilies, batch modapi.ChangeBatch, typed bool) int {
	if !typed {
		return int(size) - modapi.ObservationQueryReplyHeader - 4096
	}
	over := uint64(120) + uint64(cap(reads))*40 + uint64(cap(batch.Unknown))*8
	for _, r := range reads[:cap(reads)] {
		over += uint64(cap(r.Selector))
	}
	return int(uint64(size) - min(over, uint64(size)))
}

func retained(row modapi.ChangeRow, grown int) uint64 {
	size, over := row.Values.RetainedBytes(), uint64(cap(row.Fields))+uint64(grown)*64
	if size > ^uint64(0)-over {
		return ^uint64(0)
	}
	return size + over
}
