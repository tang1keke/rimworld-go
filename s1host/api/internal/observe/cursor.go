// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package observe

import (
	"bytes"
	"encoding/binary"

	"rimworld-go/pkg/modapi"
)

const (
	cursorsKept   = 512
	scopeBytesMax = 64 << 10
	readsMax      = 128
)

// scopeRead is one read of a request as a cursor remembers it.
type scopeRead struct {
	facet               modapi.FacetID
	asked, known, delta modapi.FamilyMask
	selector            []byte
	binds               []Bind // those of the known families
}

// scope is the exact request a cursor belongs to, with the coverage it had.
// It is never changed: cursors share it.
type scope struct {
	key   string
	reads []scopeRead
}

func newScope(reads []scopeRead) *scope {
	le, key := binary.LittleEndian, []byte(nil)
	text := func(b []byte) {
		key = append(le.AppendUint32(key, uint32(len(b))), b...)
	}
	for _, r := range reads {
		key = le.AppendUint32(key, r.facet)
		for _, m := range [3]modapi.FamilyMask{r.asked, r.known, r.delta} {
			key = le.AppendUint64(key, uint64(m))
		}
		text(r.selector)
		key = le.AppendUint32(key, uint32(len(r.binds)))
		for _, b := range r.binds {
			key = le.AppendUint64(key, uint64(b.Families))
			text([]byte(b.Value))
		}
	}
	return &scope{string(key), reads}
}

// narrowedBy reports that next asks for fewer families of the same single read,
// with the same coverage for those it keeps. Its cursor can then go on: no
// family is new to it.
func (s *scope) narrowedBy(next *scope) bool {
	if len(s.reads) != 1 || len(next.reads) != 1 {
		return false
	}
	a, b := &s.reads[0], &next.reads[0]
	if a.facet != b.facet || !bytes.Equal(a.selector, b.selector) ||
		b.asked == 0 || b.asked == a.asked || b.asked&^a.asked != 0 ||
		a.known&b.asked != b.known || a.delta&b.asked != b.delta {
		return false
	}
	kept := boundTo(a.binds, b.known)
	if len(kept) != len(b.binds) {
		return false
	}
	for i := range kept {
		// The families of a bind can be cut with the request; its value counts.
		if kept[i].Value != b.binds[i].Value {
			return false
		}
	}
	return true
}

// boundTo are the binds that concern these families.
func boundTo(binds []Bind, families modapi.FamilyMask) (out []Bind) {
	for _, b := range binds {
		if b.Families &= families; b.Families != 0 {
			out = append(out, b)
		}
	}
	return out
}

func validReads(reads []modapi.FacetFamilies) bool {
	if len(reads) == 0 || len(reads) > readsMax {
		return false
	}
	size := 0
	for i, r := range reads {
		if len(r.Selector) > scopeBytesMax-size-16 || r.Facet == 0 || r.Families == 0 {
			return false
		}
		for _, before := range reads[:i] {
			if before.Facet == r.Facet {
				return false
			}
		}
		size += 16 + len(r.Selector)
	}
	return true
}

// position is where a cursor stands. Cursors are copied and can branch.
type position struct {
	scope *scope
	// full: inside a Full read; delta: inside a Delta up to target. A Full
	// continues as a Delta from base, the revision it began at.
	full, delta  bool
	base, target uint64
	read         int    // which read of the scope
	after        uint64 // the last row ID of a Full, the last revision of a Delta
	more         bool
	// missing are the readable families a page could not deliver, per read. The
	// next read must be a Full. Never changed in place.
	missing []modapi.FamilyMask
}

func (p *position) needsFull(specs []spec) bool {
	if p.more {
		return false
	}
	for i, m := range p.missing {
		if m&specs[i].known != 0 {
			return true
		}
	}
	return false
}

func (p *position) finish(specs []spec, batch modapi.ChangeBatch) {
	p.more = batch.More
	var next []modapi.FamilyMask
	for i := range specs {
		lost := batch.Unknown[i] & specs[i].known
		if lost == 0 || p.missing != nil && lost&^p.missing[i] == 0 {
			continue
		}
		if next == nil {
			next = make([]modapi.FamilyMask, len(specs))
			copy(next, p.missing)
			p.missing = next
		}
		next[i] |= lost
	}
}

// makeRoom drops one cursor for the one about to be issued. It prefers the
// predecessor this read advanced; then, for a repeated mixed read, an older
// completed one of the same scope; then an older completed one of a scope that
// has a newer one; then the oldest.
func (t *tracker) makeRoom(cursor uint64, same, repeated bool, key string) {
	if len(t.cursors) < cursorsKept {
		return
	}
	if same {
		if _, ok := t.cursors[cursor]; ok {
			t.drop(cursor)
			return
		}
	}
	none := ^uint64(0)
	oldest, own, double := none, none, none
	newest := make(map[string]uint64)
	for at, p := range t.cursors {
		if at != cursor {
			oldest = min(oldest, at)
		}
		if repeated && p.scope.key == key && !p.more {
			own = min(own, at)
		}
		if p.more || p.missing != nil {
			continue
		}
		if before, ok := newest[p.scope.key]; ok {
			if old := min(before, at); old != cursor {
				double = min(double, old)
			}
			newest[p.scope.key] = max(before, at)
		} else {
			newest[p.scope.key] = at
		}
	}
	for _, at := range [3]uint64{own, double, oldest} {
		if at != none {
			t.drop(at)
			return
		}
	}
}
