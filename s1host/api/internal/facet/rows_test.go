// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"maps"
	"slices"
	"testing"

	"rimworld-go/api/internal/observe"
	"rimworld-go/pkg/modapi"
)

// The rows of facet 94 stand in for any: its three families have small fields.
const (
	fireX    = "X"
	fireSize = "Size"
	fireHome = "InHome"
)

var fireAll = nativeObsFirePosition | nativeObsFireSize | nativeObsFireHome

type toyFacet struct {
	compared
	fires map[uint64]map[string]any
	ver   int
	stops int
}

func (f *toyFacet) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	return observe.Scope{Full: fireAll, Delta: fireAll, Rows: f.rows()}
}

func (f *toyFacet) set(id uint64, x, size int, home bool) {
	f.fires[id] = map[string]any{fireX: x, "Y": 0, fireSize: size, fireHome: home}
}

// toy is a facet whose position is told by touches, whose home bit by a version
// and whose size by nothing.
func toy(t *testing.T) (*watched, *toyFacet) {
	f := &toyFacet{fires: map[uint64]map[string]any{}}
	g := observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetFireCells}, Open: func(_ observe.Site, logs []*observe.Log) []observe.Source {
		f.compared = compared{
			facet: modapi.ObservationFacetFireCells, log: logs[0],
			ids: func() []uint64 { return slices.Sorted(maps.Keys(f.fires)) },
			read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
				row, ok := f.fires[id]
				out := map[string]any{}
				for path, v := range row {
					if nativeObservationFamily(modapi.ObservationFacetFireCells, path)&families != 0 {
						out[path] = v
					}
				}
				return out, ok
			},
			gates:  []gate{{families: nativeObsFirePosition}, {families: nativeObsFireHome, now: func() any { return f.ver }}},
			listen: func() []func() { return []func(){func() { f.stops++ }} },
		}
		return []observe.Source{f}
	}}
	return watchOver(newColony(t, 20, 20), g), f
}

func TestComparedRowsTellWhatChanged(t *testing.T) {
	w, f := toy(t)
	f.set(3, 1, 10, false)
	f.set(5, 2, 10, false)
	s := w.scope(modapi.ObservationFacetFireCells, fireAll)
	s.agree("start")
	s.expect("nothing")

	f.set(5, 2, 11, false)
	s.expect("a value without a gate", wantRow{5, nativeObsFireSize, false})
	f.set(3, 1, 10, true)
	f.ver++
	s.expect("a version", wantRow{3, nativeObsFireHome, false})
	f.set(5, 7, 11, false)
	f.set(3, 7, 10, true)
	f.touch(3)
	f.touch(5)
	f.touch(3)
	s.expect("touched rows, the last one last", wantRow{5, nativeObsFirePosition, false}, wantRow{3, nativeObsFirePosition, false})
	s.agree("after touches")

	f.gone(3)
	f.touch(3)
	s.expect("gone and back", wantRow{3, fireAll, true}, wantRow{3, fireAll, false})
	delete(f.fires, 3)
	f.set(9, 4, 1, false)
	s.expect("a roster that changed by itself", wantRow{9, fireAll, false}, wantRow{3, fireAll, true})

	delete(f.fires[9], fireSize)
	at := w.e.ChangesSince(0, s.at.Epoch, s.at.To, []modapi.FacetFamilies{s.read}, 128)
	if len(at.Rows) != 0 || at.Unknown[0] != nativeObsFireSize {
		t.Fatalf("a value that cannot be read: unknown %b, rows %v", at.Unknown[0], at.Rows)
	}
}

// A gate that names rows compares with what it saw last. While nobody follows
// its family it sees nothing, so it has to look again when somebody comes.
func TestRowGateLooksAgainForANewReader(t *testing.T) {
	w, f := toy(t)
	f.set(3, 1, 10, false)
	s := w.scope(modapi.ObservationFacetFireCells, fireAll)
	last := false
	f.gates[1] = gate{families: nativeObsFireHome, rows: func() []uint64 {
		if home := f.fires[3][fireHome].(bool); home != last {
			last = home
			return []uint64{3}
		}
		return nil
	}}
	f.set(3, 1, 10, true)
	s.expect("a named row", wantRow{3, nativeObsFireHome, false})

	f.Follow(nativeObsFirePosition)
	f.set(3, 1, 10, false)
	f.Follow(fireAll)
	f.set(3, 1, 10, true)
	f.Refresh(nativeObsFireHome)
	if f.kept[3][fireHome] != true {
		t.Fatal("the row went back to its old value unseen")
	}
}

func TestComparedRowsAreForgottenWithTheirLastReader(t *testing.T) {
	w, f := toy(t)
	f.set(3, 1, 10, false)
	w.scope(modapi.ObservationFacetFireCells, fireAll)
	f.Follow(nativeObsFireHome)
	if len(f.kept[3]) != 1 {
		t.Fatalf("kept %v for a reader of the home bit", f.kept[3])
	}
	f.Follow(0)
	f.touch(3)
	if f.kept != nil || len(f.touched) != 0 || f.stops != 1 {
		t.Fatalf("kept %v, touched %v, stopped %d times", f.kept, f.touched, f.stops)
	}
}

func TestPickedRowsStandInTheOrderOfTheSelector(t *testing.T) {
	p := picked{3, func(i int, _ modapi.FamilyMask) (map[string]any, bool) { return map[string]any{"i": i}, i != 1 }}
	var got []uint64
	for id, ok := p.Next(0); ok; id, ok = p.Next(id) {
		if fields, ok := p.Read(id, 1); ok {
			got = append(got, id)
			if fields["i"] != int(id-1) {
				t.Fatalf("row %d reads entry %v", id, fields["i"])
			}
		}
	}
	if !slices.Equal(got, []uint64{1, 3}) {
		t.Fatal(got)
	}
	for _, id := range []uint64{0, 4, ^uint64(0)} {
		if _, ok := p.Read(id, 1); ok {
			t.Fatalf("row %d is read", id)
		}
	}
}
