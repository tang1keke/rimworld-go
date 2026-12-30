// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package observe

import (
	"bytes"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// The fake facet borrows the families of the items: the first four are
// followed, food is read anew each time, condition cannot be read.
const (
	fakeID modapi.FacetID    = modapi.ObservationFacetItems
	first  modapi.FamilyMask = 1 << 0
	second modapi.FamilyMask = 1 << 1
	third  modapi.FamilyMask = 1 << 2
	stable                   = first | second | third | 1<<3
	anew   modapi.FamilyMask = 1 << 6
	broken modapi.FamilyMask = 1 << 8
	apart  modapi.FamilyMask = 1 << 63 // no family of the facet
)

type fakeRow map[modapi.FamilyMask]any

// fake is a source over a map of rows. With late it tells changes only when it
// is asked, as a source without a hook at the write does.
type fake struct {
	log     *Log
	late    bool
	rows    map[uint64]fakeRow
	told    map[uint64]fakeRow
	follows modapi.FamilyMask
	even    string // the value the even selector is bound to
}

func (f *fake) Scope(selector []byte, _ modapi.FamilyMask) Scope {
	s := Scope{Full: stable | anew | broken, Delta: stable, Rows: fakeRows{f}}
	switch {
	case len(selector) == 1 && selector[0] == 2:
		s.Rows = evenRows{fakeRows{f}}
		s.Binds = []Bind{{second | third, f.even}}
	case len(selector) != 0:
		return Scope{}
	}
	return s
}

func (f *fake) Follow(families modapi.FamilyMask) {
	f.follows, f.told = families, nil
	if f.late && families != 0 {
		f.told = make(map[uint64]fakeRow)
		for id, r := range f.rows {
			f.told[id] = maps.Clone(r)
		}
	}
}

func (f *fake) Refresh(modapi.FamilyMask) {
	if !f.late {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(f.told)) {
		if f.rows[id] == nil {
			f.log.Remove(id, f.follows)
			delete(f.told, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(f.rows)) {
		var m modapi.FamilyMask
		for family, v := range f.rows[id] {
			if was, ok := f.told[id][family]; !ok || was != v {
				m |= family
			}
		}
		f.log.Mark(id, m&f.follows)
		f.told[id] = maps.Clone(f.rows[id])
	}
}

func (f *fake) set(id uint64, family modapi.FamilyMask, v any) {
	fresh := f.rows[id] == nil
	if fresh {
		f.rows[id] = fakeRow{first: 0, second: 0, third: 0, 1 << 3: 0, anew: 0}
	}
	f.rows[id][family] = v
	switch {
	case f.late || f.follows == 0:
	case fresh:
		f.log.Mark(id, f.follows)
	default:
		f.log.Mark(id, family&f.follows)
	}
}

func (f *fake) remove(id uint64) {
	delete(f.rows, id)
	if !f.late && f.follows != 0 {
		f.log.Remove(id, f.follows)
	}
}

type fakeRows struct{ *fake }

func (r fakeRows) Next(after uint64) (next uint64, ok bool) {
	for id := range r.rows {
		if id > after && (!ok || id < next) {
			next, ok = id, true
		}
	}
	return next, ok
}

func (r fakeRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask { return asked }

func (r fakeRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	row := r.rows[id]
	if row == nil {
		return nil, false
	}
	out := make(map[string]any)
	for _, f := range modapi.ObservationFamilies(fakeID) {
		if v, ok := row[f.Mask]; ok && f.Mask&families != 0 {
			for _, path := range f.Fields {
				out[path] = v
			}
		}
	}
	return out, true
}

type evenRows struct{ fakeRows }

func (r evenRows) Has(id uint64) bool { return id%2 == 0 }

func (r evenRows) Next(after uint64) (uint64, bool) {
	id, ok := r.fakeRows.Next(after)
	for ok && !r.Has(id) {
		id, ok = r.fakeRows.Next(id)
	}
	return id, ok
}

type bench struct {
	*testing.T
	g     *game.Game
	world *watch.World
	e     *Engine
	q     *event.Queue
	late  bool
	fakes map[uint32]*fake // per map
}

func newBench(t *testing.T, late bool, rows ...uint64) *bench {
	t.Helper()
	g := game.New(game.Config{Seed: 1, Width: 16, Height: 16})
	b := &bench{T: t, g: g, world: watch.Of(g), q: &event.Queue{}, late: late, fakes: make(map[uint32]*fake)}
	b.e = New(b.world, b.q, Group{Facets: []modapi.FacetID{fakeID}, Open: func(at Site, logs []*Log) []Source {
		f := b.fake(at.ID)
		f.log = logs[0]
		return []Source{f}
	}})
	for _, id := range rows {
		b.fake(0).set(id, first, int(id))
	}
	return b
}

func (b *bench) fake(m uint32) *fake {
	if b.fakes[m] == nil {
		b.fakes[m] = &fake{late: b.late, rows: make(map[uint64]fakeRow)}
	}
	return b.fakes[m]
}

func ask(families modapi.FamilyMask, selector ...byte) []modapi.FacetFamilies {
	return []modapi.FacetFamilies{{Facet: fakeID, Families: families, Selector: selector}}
}

func (b *bench) read(from modapi.ChangeBatch, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	return b.e.ChangesSince(0, from.Epoch, from.To, reads, budget)
}

// all reads pages until nothing is left.
func (b *bench) all(from modapi.ChangeBatch, reads []modapi.FacetFamilies, budget uint32) ([]modapi.ChangeRow, modapi.ChangeBatch) {
	b.Helper()
	var rows []modapi.ChangeRow
	for i := range 10000 {
		n := b.read(from, reads, budget)
		if n.Epoch == 0 || len(n.Rows) > int(budget) || n.WorkUsed > budget || i > 0 && (n.From != from.To || n.Epoch != from.Epoch) {
			b.Fatalf("page %d does not go on from %d: %+v", i, from.To, n)
		}
		rows, from = append(rows, n.Rows...), n
		if !n.More {
			return rows, n
		}
	}
	b.Fatal("the pages do not end")
	return nil, from
}

func values(t *testing.T, r modapi.ChangeRow) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := cbor.Unmarshal(r.Fields, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func ids(rows []modapi.ChangeRow) (out []uint64) {
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

// both runs a test for a source that tells at the write and one that compares.
func both(t *testing.T, test func(t *testing.T, late bool)) {
	for name, late := range map[string]bool{"at the write": false, "at the read": true} {
		t.Run(name, func(t *testing.T) { test(t, late) })
	}
}

func TestPagesCutAtEveryRow(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		var wantFull, wantDelta []modapi.ChangeRow
		for budget := uint32(7); budget > 0; budget-- {
			b := newBench(t, late, 9, 2, 40, 7, 5)
			full, at := b.all(modapi.ChangeBatch{}, ask(stable), budget)
			if !slices.Equal(ids(full), []uint64{2, 5, 7, 9, 40}) {
				t.Fatalf("a full read lists %v", ids(full))
			}
			f := b.fake(0)
			f.set(5, second, 1)
			f.remove(7)
			f.set(9, third, 2)
			f.set(60, first, 3)
			delta, end := b.all(at, ask(stable), budget)
			if len(delta) != 4 {
				t.Fatalf("budget %d: %d changed rows: %+v", budget, len(delta), delta)
			}
			if budget == 7 {
				wantFull, wantDelta = full, delta
			}
			if !reflect.DeepEqual(full, wantFull) || !reflect.DeepEqual(delta, wantDelta) {
				t.Fatalf("budget %d gives other rows", budget)
			}
			if again := b.read(end, ask(stable), 1); again.To != end.To || again.From != end.To || again.More || len(again.Rows) != 0 || again.WorkUsed != 0 {
				t.Fatalf("nothing happened, but %+v", again)
			}
		}
	})
}

func TestChangesBetweenPagesAreNotLost(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late, 1, 2, 3)
		page := b.read(modapi.ChangeBatch{}, ask(first), 1)
		if !page.More || !slices.Equal(ids(page.Rows), []uint64{1}) {
			t.Fatalf("%+v", page)
		}
		f := b.fake(0)
		f.remove(1)
		f.set(2, first, 22)
		f.set(4, first, 44)
		mirror := map[uint64]any{1: values(t, page.Rows[0])["ID"]}
		rows, end := b.all(page, ask(first), 1)
		for _, r := range rows {
			if r.Tombstone {
				delete(mirror, r.ID)
				continue
			}
			mirror[r.ID] = values(t, r)["ID"]
		}
		if want := (map[uint64]any{2: uint64(22), 3: uint64(3), 4: uint64(44)}); !maps.Equal(mirror, want) {
			t.Fatalf("mirror %v, want %v", mirror, want)
		}
		// What comes while a delta is under way waits for the next window.
		f.set(2, first, 5)
		f.set(3, first, 5)
		half := b.read(end, ask(first), 1)
		f.set(2, first, 6)
		if !half.More || !slices.Equal(ids(half.Rows), []uint64{2}) {
			t.Fatalf("%+v", half)
		}
		rest, _ := b.all(half, ask(first), 1)
		if !slices.Equal(ids(rest), []uint64{3, 2}) || values(t, rest[1])["ID"] != uint64(6) {
			t.Fatalf("the rest is %+v", rest)
		}
	})
}

func TestARowThatWentAndCameBackIsTwoRows(t *testing.T) {
	for _, budget := range []uint32{1, 8} {
		b := newBench(t, false, 1, 2)
		_, at := b.all(modapi.ChangeBatch{}, ask(stable), 8)
		f := b.fake(0)
		f.set(1, first, 5)
		f.remove(1)
		f.set(2, second, 1)
		f.set(1, first, 7)
		f.set(1, third, 8)
		rows, _ := b.all(at, ask(stable), budget)
		if !slices.Equal(ids(rows), []uint64{1, 2, 1}) || !rows[0].Tombstone || rows[2].Tombstone ||
			rows[0].Families != stable || rows[2].Families != stable || rows[1].Families != second {
			t.Fatalf("budget %d: %+v", budget, rows)
		}
	}
	// A source without a hook at the write sees the same row changed. The
	// receiver ends with the same values.
	b := newBench(t, true, 1)
	_, at := b.all(modapi.ChangeBatch{}, ask(stable), 8)
	b.fake(0).remove(1)
	b.fake(0).set(1, first, 7)
	if rows, _ := b.all(at, ask(stable), 8); len(rows) != 1 || rows[0].Tombstone || rows[0].Families != first {
		t.Fatalf("%+v", rows)
	}
}

func TestLostHistoryStartsOver(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late, 1, 2)
		_, narrow := b.all(modapi.ChangeBatch{}, ask(second), 8)
		_, wide := b.all(modapi.ChangeBatch{}, ask(first), 8)
		for i := range history + 1 {
			b.fake(0).set(1, first, 100+i)
			if late {
				b.e.trackers[b.world.Map(0)].byID[fakeID].source.Refresh(stable)
			}
		}
		rows, end := b.all(wide, ask(first), 8)
		if end.From != 0 || end.Epoch != wide.Epoch || len(rows) != 2 || values(t, rows[0])["ID"] != uint64(100+history) {
			t.Fatalf("no full read after a lost history: %+v", end)
		}
		// The other family lost nothing.
		b.fake(0).set(2, second, 9)
		rows, end = b.all(narrow, ask(second), 8)
		if end.From == 0 || !slices.Equal(ids(rows), []uint64{2}) {
			t.Fatalf("a family nobody asked for ended this cursor: %+v", end)
		}
	})
}

func TestUnaskedFamiliesCostNoBudget(t *testing.T) {
	b := newBench(t, false, 1)
	_, at := b.all(modapi.ChangeBatch{}, ask(first|second), 8)
	_, only := b.all(modapi.ChangeBatch{}, ask(second), 8)
	for i := range 512 {
		b.fake(0).set(1, first, i+2)
	}
	b.fake(0).set(1, second, 1)
	n := b.read(only, ask(second), 1)
	if n.More || n.From != only.To || len(n.Rows) != 1 || n.Rows[0].Families != second {
		t.Fatalf("%+v", n)
	}
	if n = b.read(at, ask(first|second), 1); n.More || len(n.Rows) != 1 || n.Rows[0].Families != first|second {
		t.Fatalf("the writes of a row are not one: %+v", n)
	}
}

func TestANarrowerReadGoesOn(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late, 1, 2)
		page := b.read(modapi.ChangeBatch{}, ask(first|second), 1)
		// Both halves go on from the same cursor.
		one, two := b.read(page, ask(first), 1), b.read(page, ask(second), 1)
		for _, n := range []modapi.ChangeBatch{one, two} {
			if n.From != page.To || n.More || !slices.Equal(ids(n.Rows), []uint64{2}) {
				t.Fatalf("%+v", n)
			}
		}
		b.fake(0).set(1, first, 8)
		b.fake(0).set(2, second, 8)
		one2, two2 := b.read(one, ask(first), 1), b.read(two, ask(second), 1)
		if one2.From != one.To || !slices.Equal(ids(one2.Rows), []uint64{1}) || two2.From != two.To || !slices.Equal(ids(two2.Rows), []uint64{2}) {
			t.Fatalf("%+v, %+v", one2, two2)
		}
		if wide := b.read(one2, ask(first|second), 1); wide.From != 0 || !wide.More {
			t.Fatalf("a family was added without a full read: %+v", wide)
		}
		if other := b.read(two2, ask(second, 2), 1); other.From != 0 {
			t.Fatalf("a cursor went on with another selector: %+v", other)
		}
	})
}

func TestANarrowerReadRestartsAWindowUnderWay(t *testing.T) {
	b := newBench(t, false, 1, 2)
	_, at := b.all(modapi.ChangeBatch{}, ask(first|second), 8)
	b.fake(0).set(1, second, 1)
	b.fake(0).set(2, second, 1)
	b.fake(0).set(1, first, 5)
	half := b.read(at, ask(first|second), 1)
	if !half.More || !slices.Equal(ids(half.Rows), []uint64{2}) {
		t.Fatalf("%+v", half)
	}
	if rows, _ := b.all(half, ask(second), 1); !slices.Equal(ids(rows), []uint64{1, 2}) {
		t.Fatalf("lost a row whose place hung on the other family: %v", ids(rows))
	}
}

func TestAnIdleReadKeepsTheWiderCursor(t *testing.T) {
	b := newBench(t, false, 1)
	_, at := b.all(modapi.ChangeBatch{}, ask(first|second), 8)
	b.fake(0).set(1, second, 1)
	for _, read := range []func(uint32, uint64, uint64, []modapi.FacetFamilies, uint32) modapi.ChangeBatch{b.e.ChangesSince, b.e.ChangesSinceTyped} {
		if n := read(0, at.Epoch, at.To, ask(first), 1); n.From != at.To || n.To != at.To || n.More || len(n.Rows) != 0 || n.WorkUsed != 0 {
			t.Fatalf("%+v", n)
		}
	}
	if n := b.read(at, ask(first|second), 1); n.From != at.To || len(n.Rows) != 1 || n.Rows[0].Families != second {
		t.Fatalf("the wider cursor lost a change: %+v", n)
	}
}

func TestABoundSelectorStartsOverForItsFamilies(t *testing.T) {
	b := newBench(t, false, 1, 2, 4)
	rows, at := b.all(modapi.ChangeBatch{}, ask(first|second, 2), 1)
	if !slices.Equal(ids(rows), []uint64{2, 4}) {
		t.Fatalf("%v", ids(rows))
	}
	b.fake(0).set(1, second, 1)
	if n := b.read(at, ask(first|second, 2), 1); n.More || len(n.Rows) != 0 {
		t.Fatalf("a row outside the selection: %+v", n)
	}
	b.fake(0).even = "other"
	if n := b.read(at, ask(first, 2), 8); n.From != at.To {
		t.Fatalf("the bind does not concern this family: %+v", n)
	}
	if n := b.read(at, ask(first|second, 2), 8); n.From != 0 {
		t.Fatalf("went on under another bind: %+v", n)
	}
}

func TestUnknownIsNotEmpty(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late)
		n := b.read(modapi.ChangeBatch{}, ask(first|apart), 1)
		if n.Epoch == 0 || n.More || len(n.Rows) != 0 || n.Unknown[0] != apart || n.WriterFamilies != first {
			t.Fatalf("an empty facet: %+v", n)
		}
		b.fake(0).set(1, first, 1)
		if n = b.read(n, ask(first|apart), 1); n.From == 0 || len(n.Rows) != 1 || n.Unknown[0] != apart {
			t.Fatalf("a family without a reader ends the cursor: %+v", n)
		}
		n = b.read(modapi.ChangeBatch{}, ask(first|broken), 1)
		if n.Unknown[0] != broken || len(n.Rows) != 1 || n.Rows[0].Families != first || n.FullOnlyFamilies != broken {
			t.Fatalf("an unreadable family: %+v", n)
		}
		// Bad requests answer nothing at all.
		for _, reads := range [][]modapi.FacetFamilies{nil, append(ask(first), ask(first)...), ask(0), {{Facet: 5, Families: 1}}} {
			n := b.e.ChangesSince(0, 0, 0, reads, 1)
			if len(n.Rows) != 0 || len(n.Unknown) != len(reads) || len(reads) != 0 && n.Unknown[0] != reads[0].Families {
				t.Fatalf("%+v answers %+v", reads, n)
			}
		}
		if n := b.e.ChangesSince(0, 0, 0, ask(first), modapi.ObservationQueryMaxRows+1); n.Epoch != 0 {
			t.Fatalf("a budget above the limit: %+v", n)
		}
	})
}

func TestARowThatCouldNotBeReadIsReadInFull(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late, 1, 2)
		b.fake(0).set(1, second, make(chan int)) // no form for it
		reads := ask(first | second)
		bad := b.read(modapi.ChangeBatch{}, reads, 1)
		if !bad.More || bad.Unknown[0]&second == 0 {
			t.Fatalf("%+v", bad)
		}
		bad = b.read(bad, reads, 1)
		if bad.More || bad.From == 0 || len(bad.Rows) != 1 {
			t.Fatalf("the rest of the pages must still come: %+v", bad)
		}
		b.fake(0).set(1, second, 3)
		good := b.read(bad, reads, 8)
		if good.From != 0 || good.Unknown[0] != 0 || len(good.Rows) != 2 {
			t.Fatalf("a gap was taken for an old value: %+v", good)
		}
		if n := b.read(good, reads, 8); n.From != good.To || n.To != good.To {
			t.Fatalf("%+v", n)
		}
	})
}

func TestALostFamilyLeavesItsSiblingsAlone(t *testing.T) {
	specs := []spec{{known: first | second}}
	var p position
	p.finish(specs, modapi.ChangeBatch{More: true, Unknown: []modapi.FamilyMask{first | apart}})
	if p.needsFull(specs) {
		t.Fatal("an unfinished read goes on")
	}
	q := p
	q.finish(specs, modapi.ChangeBatch{Unknown: []modapi.FamilyMask{second}})
	p.finish(specs, modapi.ChangeBatch{Unknown: []modapi.FamilyMask{0}})
	if !p.needsFull([]spec{{known: first}}) || p.needsFull([]spec{{known: second}}) || p.needsFull([]spec{{known: apart}}) {
		t.Fatal("the loss is not that of the one family")
	}
	if !q.needsFull([]spec{{known: second}}) {
		t.Fatal("the branch lost its own")
	}
}

func TestMixedReadKeepsWhatCanGoOn(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late, 1, 2, 3)
		mixed := ask(first | anew)
		page := b.read(modapi.ChangeBatch{}, mixed, 1)
		if page.WriterFamilies != first || page.FullOnlyFamilies != anew {
			t.Fatalf("%+v", page)
		}
		b.fake(0).set(1, first, 77)
		rows, end := b.all(page, mixed, 1)
		if len(rows) != 3 || rows[2].ID != 1 || rows[2].Families != first {
			t.Fatalf("the change behind the page is missing: %+v", rows)
		}
		if n := b.read(end, ask(first), 8); n.From != end.To || len(n.Rows) != 0 || n.FullOnlyFamilies != 0 {
			t.Fatalf("the followed half does not go on: %+v", n)
		}
		if n := b.read(end, mixed, 1); n.From != 0 || !n.More {
			t.Fatalf("what is read anew needs a full read: %+v", n)
		}
	})
}

func TestCursorsAreBounded(t *testing.T) {
	b := newBench(t, false, 1)
	_, quiet := b.all(modapi.ChangeBatch{}, ask(second), 8)
	tr := b.e.trackers[b.world.Map(0)]
	_, hot := b.all(modapi.ChangeBatch{}, ask(first), 8)
	started := hot.To
	for i := range cursorsKept - 2 {
		b.fake(0).set(1, first, 10+i)
		n := b.read(hot, ask(first), 8)
		if n.From != hot.To || len(n.Rows) != 1 {
			t.Fatalf("%+v", n)
		}
		hot = n
	}
	if len(tr.cursors) != cursorsKept {
		t.Fatalf("%d cursors", len(tr.cursors))
	}
	// A new scope takes the place of an old position of the busy one.
	b.all(modapi.ChangeBatch{}, ask(third), 8)
	if _, ok := tr.cursors[started]; ok || len(tr.cursors) != cursorsKept {
		t.Fatalf("the oldest busy cursor stayed, %d cursors", len(tr.cursors))
	}
	b.fake(0).set(1, second, 1)
	if n := b.read(quiet, ask(second), 8); n.From != quiet.To || len(n.Rows) != 1 {
		t.Fatalf("the quiet cursor is gone: %+v", n)
	}
	b.fake(0).set(1, first, 1)
	if n := b.read(hot, ask(first), 8); n.From != hot.To {
		t.Fatalf("the newest busy cursor is gone: %+v", n)
	}
}

func TestThe513thScopeDropsTheOldest(t *testing.T) {
	b := newBench(t, false, 1)
	read := func(i int, from modapi.ChangeBatch) modapi.ChangeBatch {
		// Unreadable bits make scopes that differ and still go on.
		return b.read(from, ask(first|modapi.FamilyMask(i+1)<<20), 8)
	}
	oldest := read(0, modapi.ChangeBatch{})
	var last modapi.ChangeBatch
	for i := 1; i <= cursorsKept; i++ {
		last = read(i, modapi.ChangeBatch{})
	}
	if n := len(b.e.trackers[b.world.Map(0)].cursors); n != cursorsKept {
		t.Fatalf("%d cursors", n)
	}
	if n := read(cursorsKept, last); n.To != last.To {
		t.Fatalf("the newest is gone: %+v", n)
	}
	if n := read(0, oldest); n.From != 0 || len(n.Rows) != 1 {
		t.Fatalf("a dropped cursor went on: %+v", n)
	}
}

func TestReadingAnewTakesNoCursor(t *testing.T) {
	b := newBench(t, false, 1, 2, 3)
	_, quiet := b.all(modapi.ChangeBatch{}, ask(first), 8)
	tr := b.e.trackers[b.world.Map(0)]
	last := quiet.To
	for range cursorsKept + 50 {
		n := b.read(modapi.ChangeBatch{}, ask(anew), 8)
		if n.More || n.To <= last || len(n.Rows) != 3 || len(tr.cursors) != 1 {
			t.Fatalf("%d cursors after %+v", len(tr.cursors), n)
		}
		last = n.To
	}
	page := b.read(modapi.ChangeBatch{}, ask(anew), 1)
	if !page.More || len(tr.cursors) != 2 {
		t.Fatalf("%d cursors", len(tr.cursors))
	}
	if rows, _ := b.all(page, ask(anew), 1); !slices.Equal(ids(rows), []uint64{2, 3}) || len(tr.cursors) != 1 {
		t.Fatalf("%v, %d cursors", ids(rows), len(tr.cursors))
	}
	// A mixed read repeated from the start gives up its own old positions.
	for range cursorsKept + 50 {
		b.read(modapi.ChangeBatch{}, ask(first|anew), 8)
	}
	b.fake(0).set(1, first, 5)
	if n := b.read(quiet, ask(first), 8); n.From != quiet.To || len(n.Rows) != 1 {
		t.Fatalf("the quiet cursor is gone: %+v", n)
	}
}

func TestEpochs(t *testing.T) {
	b := newBench(t, false, 1)
	if b.e.Epoch(0) != 0 {
		t.Fatal("an epoch before the first read")
	}
	_, at := b.all(modapi.ChangeBatch{}, ask(first), 8)
	if b.e.Epoch(0) != at.Epoch || at.Epoch == 0 {
		t.Fatalf("epoch %d, read %d", b.e.Epoch(0), at.Epoch)
	}
	if n := b.e.ChangesSince(0, at.Epoch+1, at.To, ask(first), 8); n.From != 0 || n.Epoch != at.Epoch || len(n.Rows) != 1 {
		t.Fatalf("a cursor of another epoch: %+v", n)
	}
	if n := b.e.ChangesSince(99, at.Epoch, at.To, ask(first), 8); n.Epoch != 0 || n.Unknown[0] != first {
		t.Fatalf("a map that is not there: %+v", n)
	}
	// The same game loaded again has none of the old cursors.
	var saved bytes.Buffer
	if err := b.g.Save(&saved, "epochs"); err != nil {
		t.Fatal(err)
	}
	g, _, err := game.Load(&saved)
	if err != nil {
		t.Fatal(err)
	}
	loaded := newBench(t, false, 1)
	loaded.g, loaded.world = g, watch.Of(g)
	loaded.e = New(loaded.world, nil, *b.e.groups[fakeID])
	if n := loaded.e.ChangesSince(0, at.Epoch, at.To, ask(first), 8); n.From != 0 || n.Epoch == at.Epoch {
		t.Fatalf("a loaded game took an old cursor: %+v", n)
	}

	// Another map has its own epoch and rows.
	second, ok := game.DevOpenMap(b.g, -1)
	if !ok {
		t.Fatal("no second map")
	}
	viewed := game.S1CurrentMap(b.g)
	b.fake(uint32(second)).set(8, first, 8)
	other := b.e.ChangesSince(uint32(second), at.Epoch, at.To, ask(first), 8)
	if other.From != 0 || other.Epoch == at.Epoch || !slices.Equal(ids(other.Rows), []uint64{8}) {
		t.Fatalf("%+v", other)
	}
	b.fake(uint32(second)).set(8, first, 9)
	if n := b.read(at, ask(first), 8); n.To != at.To {
		t.Fatalf("a write on another map: %+v", n)
	}
	if game.S1CurrentMap(b.g) != viewed {
		t.Fatal("a read changed the current map")
	}
}

func TestARowTooLargeForThePage(t *testing.T) {
	const small, large = modapi.ObservationQueryMaxBytes, modapi.ObservationQueryMaxTrustedBytes
	for _, typed := range []bool{false, true} {
		t.Run(fmt.Sprint("typed ", typed), func(t *testing.T) {
			b := newBench(t, false, 1)
			b.fake(0).set(1, first, strings.Repeat("x", small))
			read := func(from modapi.ChangeBatch, size, ceiling uint32) modapi.ChangeBatch {
				return b.e.ChangesSinceBudgeted(modapi.ObservationQueryRequest{Epoch: from.Epoch, Cursor: from.To, Reads: ask(first), Budget: 1}, size, ceiling, typed)
			}
			full := read(modapi.ChangeBatch{}, large, large)
			if full.More || len(full.Rows) != 1 || full.Unknown[0] != 0 {
				t.Fatal("the large page did not take it")
			}
			b.fake(0).set(1, first, strings.Repeat("y", small))
			for name, from := range map[string]modapi.ChangeBatch{"full": {}, "delta": full} {
				put := read(from, small, large)
				if !put.More || len(put.Rows) != 0 || put.Unknown[0] != 0 || put.WorkUsed != 1 || put.From != from.To || put.To == from.To {
					t.Fatalf("%s: not put off: more %v, rows %d, unknown %v, from %d", name, put.More, len(put.Rows), put.Unknown, put.From)
				}
				got := read(put, large, large)
				if got.More || len(got.Rows) != 1 || got.From != put.To {
					t.Fatalf("%s: more %v, rows %d, from %d", name, got.More, len(got.Rows), got.From)
				}
			}
			if n := read(modapi.ChangeBatch{}, small, small); n.More || len(n.Rows) != 0 || n.Unknown[0] != first {
				t.Fatalf("no page can hold it: more %v, rows %d, unknown %v", n.More, len(n.Rows), n.Unknown)
			}
			if n := read(modapi.ChangeBatch{}, large, small); n.Epoch != 0 {
				t.Fatal("a page above its ceiling")
			}
		})
	}
}

func TestLargePagesHoldTheSameRows(t *testing.T) {
	b := newBench(t, false)
	for id := range uint64(4300) {
		b.fake(0).set(id+1, first, int(id))
	}
	q := modapi.ObservationQueryRequest{Reads: ask(first), Budget: modapi.ObservationQueryMaxTrustedRows}
	const large = modapi.ObservationQueryMaxTrustedBytes
	one := b.e.ChangesSinceBudgeted(q, large, large, false)
	q.Epoch, q.Cursor = one.Epoch, one.To
	two := b.e.ChangesSinceBudgeted(q, large, large, false)
	if len(one.Rows) != 4096 || !one.More || one.WorkUsed != 4096 || len(two.Rows) != 204 || two.More || two.From != one.To {
		t.Fatalf("%d rows, then %d", len(one.Rows), len(two.Rows))
	}
	small, _ := b.all(modapi.ChangeBatch{}, ask(first), modapi.ObservationQueryMaxRows)
	if !reflect.DeepEqual(append(one.Rows, two.Rows...), small) {
		t.Fatal("small pages give other rows")
	}
}

func TestBothFormsHoldTheSameFields(t *testing.T) {
	b := newBench(t, false, 1)
	b.fake(0).set(1, second, []string(nil))
	b.fake(0).set(1, third, map[string]int{"b": 1, "a": -300})
	reads := ask(stable | anew)
	wire, typed := b.e.ChangesSince(0, 0, 0, reads, 8), b.e.ChangesSinceTyped(0, 0, 0, reads, 8)
	if len(wire.Rows) != 1 || len(typed.Rows) != 1 || wire.Rows[0].Values != nil || typed.Rows[0].Fields != nil {
		t.Fatalf("%+v, %+v", wire, typed)
	}
	fields := map[string]any{}
	typed.Rows[0].Values.Range(func(path string, v any) bool { fields[path] = v; return true })
	opts := cbor.CoreDetEncOptions()
	opts.NilContainers = cbor.NilContainerAsEmpty
	mode, err := opts.EncMode()
	if err != nil {
		t.Fatal(err)
	}
	want, err := mode.Marshal(fields)
	if err != nil || !bytes.Equal(want, wire.Rows[0].Fields) {
		t.Fatalf("encoded %x\nwant %x (%v)", wire.Rows[0].Fields, want, err)
	}
}

func TestTheSourceIsAskedOnlyWhileSomebodyFollows(t *testing.T) {
	b := newBench(t, false, 1)
	f := b.fake(0)
	b.read(modapi.ChangeBatch{}, ask(anew), 8)
	if f.follows&^modapi.ObservationNotificationFamilies(fakeID, nil) != 0 {
		t.Fatalf("follows %b for a read without a cursor", f.follows)
	}
	// Decay is followed for a cursor only; it is never announced.
	decay := modapi.FamilyMask(1 << 5)
	b.e.groups[fakeID].Open = func(_ Site, logs []*Log) []Source { f.log = logs[0]; return []Source{decaySource{f}} }
	delete(b.e.trackers, b.world.Map(0))
	b.read(modapi.ChangeBatch{}, ask(decay), 8)
	if f.follows != decay {
		t.Fatalf("follows %b", f.follows)
	}
	tr := b.e.trackers[b.world.Map(0)]
	for at := range tr.cursors {
		tr.drop(at)
	}
	b.read(modapi.ChangeBatch{}, ask(anew), 8)
	if f.follows&decay != 0 {
		t.Fatalf("still follows %b without a cursor", f.follows)
	}
}

// oddSource has a selection of the rows that hold an odd number, with a log of
// its own.
type oddSource struct {
	*fake
	odd *Log
}

func (o oddSource) Scope(selector []byte, _ modapi.FamilyMask) Scope {
	s := Scope{Full: stable, Delta: stable, Rows: fakeRows{o.fake}}
	if len(selector) != 0 {
		s.Rows, s.Log = oddRows{fakeRows{o.fake}}, o.odd
	}
	return s
}

type oddRows struct{ fakeRows }

func (r oddRows) odd(id uint64) bool { return r.rows[id] != nil && r.rows[id][first].(int)%2 == 1 }

func (r oddRows) Next(after uint64) (uint64, bool) {
	id, ok := r.fakeRows.Next(after)
	for ok && !r.odd(id) {
		id, ok = r.fakeRows.Next(id)
	}
	return id, ok
}

func TestARowThatLeavesASelectionHasNotLeftTheFacet(t *testing.T) {
	b := newBench(t, false, 1, 2)
	f := b.fake(0)
	var odd *Log
	b.e.groups[fakeID].Open = func(_ Site, logs []*Log) []Source {
		f.log, odd = logs[0], logs[0].Selection()
		return []Source{oddSource{f, odd}}
	}
	f.rows = map[uint64]fakeRow{1: {first: 1}, 2: {first: 2}}
	whole, chosen := ask(first), ask(first, 9)
	_, all := b.all(modapi.ChangeBatch{}, whole, 9)
	rows, sel := b.all(modapi.ChangeBatch{}, chosen, 9)
	if !slices.Equal(ids(rows), []uint64{1}) {
		t.Fatalf("selected %v", ids(rows))
	}
	f.rows[1][first] = 4
	f.log.Mark(1, first)
	odd.Remove(1, first)
	if rows, _ = b.all(sel, chosen, 9); len(rows) != 1 || !rows[0].Tombstone || rows[0].ID != 1 {
		t.Fatalf("the selection says %+v", rows)
	}
	if rows, _ = b.all(all, whole, 9); len(rows) != 1 || rows[0].Tombstone || rows[0].ID != 1 {
		t.Fatalf("the facet says %+v", rows)
	}
	b.read(sel, chosen, 9)
	f.log.Mark(2, first)
	if next := b.read(sel, chosen, 9); next.From != sel.To {
		t.Fatalf("a row outside the selection starts it over: %+v", next)
	}
}

type decaySource struct{ *fake }

func (d decaySource) Scope(s []byte, asked modapi.FamilyMask) Scope {
	sc := d.fake.Scope(s, asked)
	sc.Full, sc.Delta = sc.Full|1<<5, 1<<5
	return sc
}

func TestAnnouncements(t *testing.T) {
	both(t, func(t *testing.T, late bool) {
		b := newBench(t, late, 1, 2)
		take := func() (out []event.ObservationChange) {
			b.q.Each(func(e event.Event) { out = append(out, e.(event.ObservationChanged).Changes...) })
			b.q.Reset()
			return out
		}
		b.fake(0).set(1, first, 5)
		b.e.Announce()
		if got := take(); got != nil {
			t.Fatalf("told before anyone read: %v", got)
		}
		_, at := b.all(modapi.ChangeBatch{}, ask(first), 8)
		if got := take(); got != nil {
			t.Fatalf("a first read tells of itself: %v", got)
		}
		b.fake(0).set(1, first, 6)
		b.fake(0).set(1, second, 6)
		b.fake(0).set(2, first, 6)
		b.e.Announce()
		want := []event.ObservationChange{{Facet: fakeID, ID: 1, Families: uint64(first)}, {Facet: fakeID, ID: 2, Families: uint64(first)}}
		if got := take(); !slices.Equal(got, want) {
			t.Fatalf("told %v, want %v", got, want)
		}
		if n := b.read(at, ask(first), 8); len(n.Rows) != 2 {
			t.Fatalf("%+v", n)
		}
		if got := take(); got != nil {
			t.Fatalf("a read tells again: %v", got)
		}
		// Whoever waits for the news need not have a cursor any more.
		tr := b.e.trackers[b.world.Map(0)]
		for at := range tr.cursors {
			tr.drop(at)
		}
		b.read(modapi.ChangeBatch{}, ask(anew), 8)
		b.fake(0).set(1, first, 7)
		b.e.Announce()
		if got := take(); len(got) != 1 || got[0].Families != uint64(first) {
			t.Fatalf("without a cursor: %v", got)
		}
		b.q.Want = func(event.Kind) bool { return false }
		b.fake(0).set(1, first, 8)
		b.e.Announce()
		if got := take(); got != nil {
			t.Fatalf("nobody listens, but %v", got)
		}
	})
}

func TestSharedForOneCallback(t *testing.T) {
	b := newBench(t, false, 1)
	b.read(modapi.ChangeBatch{}, ask(first), 8)
	at, made := b.e.trackers[b.world.Map(0)].site, 0
	get := func() { at.Share("key", func() any { made++; return made }) }
	get()
	get()
	if made != 2 {
		t.Fatalf("made %d times without a callback", made)
	}
	end := b.e.BeginAcquisition()
	get()
	get()
	if made != 3 {
		t.Fatalf("made %d times", made)
	}
	b.fake(0).set(1, first, 9)
	get()
	b.g.Step(1)
	get()
	if made != 5 {
		t.Fatalf("kept over a change, made %d times", made)
	}
	end()
	get()
	if made != 6 || b.e.shared != nil {
		t.Fatal("kept after the callback")
	}
}
