// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package observe answers "what changed since cursor K" for the facets of the
// observation contract. It knows revisions, cursors, pages and the encoding;
// what a row is and how a change of it is noticed belongs to a Source.
//
// A row is exact when it is read: before an answer the sources of the asked
// facets catch up, and only then is the revision fixed that the answer reaches.
// A notification only says that it is worth reading again.
package observe

import (
	"rimworld-go/api/internal/watch"
	"rimworld-go/pkg/modapi"
)

// Group is facets that watch the same things on a map.
type Group struct {
	Facets []modapi.FacetID
	// Open makes one Source per facet, in the order of Facets, when one of
	// them is first read on a map.
	Open func(at Site, logs []*Log) []Source
}

// Source is one facet on one map. It is only called with that map current.
type Source interface {
	// Scope resolves a selector; the zero Scope answers nothing. Its Rows live
	// for one page.
	Scope(selector []byte, asked modapi.FamilyMask) Scope
	// Follow names the families somebody needs to hear changes of from now on.
	// What only the others needed can be forgotten; none means nobody is left.
	// The changes of those it keeps following were just written to the log.
	Follow(families modapi.FamilyMask)
	// Refresh writes the changes of these followed families to the log that
	// are not in it yet.
	Refresh(families modapi.FamilyMask)
}

// Announcer is a Source with a cheaper answer at the end of a tick than
// Refresh: where finding the rows is expensive it calls Log.Announce and finds
// them at the next read. It answers for all facets of its group.
type Announcer interface {
	Announce()
}

// Scope is what one selector can answer.
type Scope struct {
	// Full are the families that can be read, Delta those of them whose changes
	// reach the log. The rest is read anew each time.
	Full, Delta modapi.FamilyMask
	// Binds is what else the answer hangs on: when one changes, a cursor that
	// holds one of its families starts over.
	Binds []Bind
	Rows  Rows
	// Log is where the changes of a selection are written that rows can leave
	// while the facet still has them: there, that is an end. Nil: the facet's.
	Log *Log
}

// Bind ties families to a value outside their rows.
type Bind struct {
	Families modapi.FamilyMask
	Value    string
}

// Rows reads the rows of a Scope.
type Rows interface {
	// Next is the first row ID above after, in ascending order.
	Next(after uint64) (id uint64, ok bool)
	// Families are those of the asked ones that a row with this ID has.
	Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask
	// Read is the row as it is now, false when there is none. A field that
	// cannot be read is left out, and its family becomes Unknown.
	Read(id uint64, families modapi.FamilyMask) (fields map[string]any, ok bool)
}

// Subset is Rows that leave out rows of the facet.
type Subset interface {
	Has(id uint64) bool
}

// Site is the map a Source works on.
type Site struct {
	*watch.Map
	engine *Engine
}

// Share is the value of key for all reads of one provider callback, made on
// first use. Outside a callback, and after anything changed, it is made anew.
func (s Site) Share(key any, build func() any) any {
	return s.engine.share(s.Map, key, build)
}
