// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/api/internal/observe"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

// watched is a colony with a host that announces and keeps what it told.
type watched struct {
	colony
	HomeReaches
	e    *observe.Engine
	q    event.Queue
	told map[toldKey]modapi.FamilyMask
}

type toldKey struct {
	facet modapi.FacetID
	id    uint64
}

func watchOver(c colony, groups ...observe.Group) *watched {
	w := &watched{colony: c, HomeReaches: HomeReaches{}, told: make(map[toldKey]modapi.FamilyMask)}
	w.q.Clock = func() uint64 { return uint64(c.g.Tick()) }
	w.e = observe.New(watch.Of(c.g), &w.q, groups...)
	game.UseS1Host(c.g, w)
	return w
}

func (w *watched) Command(game.MapID, command.Command) bool { return false }
func (w *watched) Due([]game.S1Due)                         {}
func (w *watched) Done()                                    {}
func (w *watched) Ordered(entity.EntityID, string)          {}
func (w *watched) Fact(game.S1Fact)                         {}
func (w *watched) EndTick(uint64)                           { w.e.Announce(); w.take() }
func (w *watched) Fatal(entity.EntityID, health.Cause, entity.EntityID) bool {
	return false
}

func (w *watched) take() {
	w.q.Each(func(e event.Event) {
		for _, c := range e.(event.ObservationChanged).Changes {
			w.told[toldKey{c.Facet, c.ID}] |= modapi.FamilyMask(c.Families)
		}
	})
	w.q.Reset()
}

// scope is one lane's cursor on one facet and the rows it built from the pages.
type scope struct {
	w    *watched
	read modapi.FacetFamilies
	at   modapi.ChangeBatch
	over bool // the last read started over; its later pages do not say so
	rows map[uint64]map[string]cbor.RawMessage
}

func (w *watched) scope(facet modapi.FacetID, families modapi.FamilyMask) *scope {
	w.Helper()
	return w.lane(modapi.FacetFamilies{Facet: facet, Families: families})
}

func (w *watched) lane(read modapi.FacetFamilies) *scope {
	w.Helper()
	s := &scope{w: w, read: read, rows: map[uint64]map[string]cbor.RawMessage{}}
	s.next(128)
	return s
}

// next reads what is new and returns its rows.
func (s *scope) next(budget uint32) []modapi.ChangeRow {
	s.w.Helper()
	rows, end, from := s.w.pages(s.at, s.read, budget)
	if s.over = from == 0; s.over {
		clear(s.rows)
	}
	for _, r := range rows {
		if r.Tombstone {
			delete(s.rows, r.ID)
			continue
		}
		if s.rows[r.ID] == nil {
			s.rows[r.ID] = map[string]cbor.RawMessage{}
		}
		maps.Copy(s.rows[r.ID], raw(s.w.T, r))
	}
	s.at = end
	return rows
}

func (w *watched) pages(at modapi.ChangeBatch, read modapi.FacetFamilies, budget uint32) (rows []modapi.ChangeRow, end modapi.ChangeBatch, from uint64) {
	w.Helper()
	for page := 0; ; page++ {
		n := w.e.ChangesSince(0, at.Epoch, at.To, []modapi.FacetFamilies{read}, budget)
		if n.Epoch == 0 || n.Unknown[0] != 0 {
			w.Fatalf("facet %d: epoch %d, unknown %b", read.Facet, n.Epoch, n.Unknown)
		}
		if page == 0 {
			from = n.From
		} else if n.From != at.To {
			w.Fatalf("facet %d: page %d starts over", read.Facet, page)
		}
		rows, at = append(rows, n.Rows...), n
		if !n.More {
			return rows, at, from
		}
	}
}

func raw(t *testing.T, r modapi.ChangeRow) map[string]cbor.RawMessage {
	t.Helper()
	out := map[string]cbor.RawMessage{}
	if err := cbor.Unmarshal(r.Fields, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func fieldsOf(t *testing.T, r modapi.ChangeRow) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := cbor.Unmarshal(r.Fields, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// agree compares the rows built from changes with a read from the start.
func (s *scope) agree(when string) {
	s.w.Helper()
	full, _, _ := s.w.pages(modapi.ChangeBatch{}, s.read, 128)
	seen, last := 0, uint64(0)
	for _, r := range full {
		if r.ID <= last {
			s.w.Fatalf("%s: facet %d lists row %d after %d", when, r.Facet, r.ID, last)
		}
		last = r.ID
		have, want := s.rows[r.ID], raw(s.w.T, r)
		if len(have) != len(want) {
			s.w.Fatalf("%s: facet %d row %d has %d fields, a full read %d", when, r.Facet, r.ID, len(have), len(want))
		}
		for path, v := range want {
			if !bytes.Equal(have[path], v) {
				s.w.Fatalf("%s: facet %d row %d %s: from changes %x, now %x", when, r.Facet, r.ID, path, have[path], v)
			}
		}
		seen++
	}
	if seen != len(s.rows) {
		s.w.Fatalf("%s: facet %d: %d rows from changes, %d now", when, s.read.Facet, len(s.rows), seen)
	}
}

// announced checks that every notified family in rows was told before.
func (w *watched) announced(when string, selector []byte, rows []modapi.ChangeRow) {
	w.Helper()
	for _, r := range rows {
		told := w.told[toldKey{r.Facet, r.ID}] | w.told[toldKey{r.Facet, 0}]
		if r.Facet == modapi.ObservationFacetBuildings {
			// A door opens with the clock, which moves after the end of the tick. A
			// read in between comes first; the news follows at the end of the next.
			told |= nativeObsFacilityDoor
		}
		if missed := r.Families & modapi.ObservationNotificationFamilies(r.Facet, selector) &^ told; missed != 0 {
			w.Fatalf("%s: facet %d row %d changed families %b that nobody was told of", when, r.Facet, r.ID, missed)
		}
	}
}

func landed(t *testing.T, seed uint64) colony {
	g := scene.Landed(seed, 80)
	return colony{t, g, game.S1CurrentMap(g)}
}

// followRandomTicks is the shared test of a facet group: over many random
// ticks the rows built from changes stay those of a read from the start, every
// notified family is announced by the end of its tick, and reading changes
// nothing. A lane reads only families whose changes reach the log. also, if
// given, does what the group needs and no common command or event does.
func followRandomTicks(t *testing.T, groups func() []observe.Group, also func(*game.Game, *randx.Rand), lanes ...modapi.FacetFamilies) {
	for name, start := range map[string]func(t *testing.T) colony{
		"landed": func(t *testing.T) colony { return landed(t, 11) },
		"legacy": func(t *testing.T) colony {
			g, err := game.S1NewColony(game.Config{Seed: 5, Width: 60, Height: 60}, []string{"Ada", "Bo", "Cy", "Dee"})
			if err != nil {
				t.Fatal(err)
			}
			return colony{t, g, game.S1CurrentMap(g)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, plain := watchOver(start(t), groups()...), start(t)
			var scopes []*scope
			for _, l := range lanes {
				scopes = append(scopes, w.lane(l))
			}
			r, same := randx.New(77), randx.New(77)
			changes := map[string]int{}
			for tick := 0; tick < 5000; {
				n := 1 + r.IntN(12)
				same.IntN(12)
				for _, c := range [2]struct {
					colony
					r *randx.Rand
				}{{w.colony, r}, {plain, same}} {
					if c.r.IntN(2) == 0 {
						c.g.Enqueue(scene.AnyCommand(c.g, c.r))
					}
					if c.r.IntN(5) == 0 {
						scene.AnyEvent(c.g, c.r)
					}
					if also != nil {
						also(c.g, c.r)
					}
					c.g.Step(n)
				}
				tick += n
				when, budget := fmt.Sprint("tick ", tick), uint32(1+tick%128)
				for i, s := range scopes {
					if tick%7 == 0 && i != 0 {
						continue // a lane that is not due
					}
					rows := s.next(budget)
					lane := fmt.Sprintf("%d:%x", s.read.Facet, s.read.Selector)
					if s.over {
						changes[lane+" starts over"]++
						rows = nil
					}
					w.announced(when, s.read.Selector, rows)
					for _, row := range rows {
						for _, f := range modapi.ObservationFamilies(row.Facet) {
							if row.Tombstone {
								changes[lane+" gone"]++
								break
							}
							if row.Families&f.Mask != 0 {
								changes[lane+" "+f.Name]++
							}
						}
					}
					s.agree(when)
				}
				if tick%7 != 0 {
					clear(w.told)
				}
			}
			if w.g.StateHash() != plain.g.StateHash() {
				t.Fatal("the reads changed the colony")
			}
			t.Log("changed rows:")
			for _, k := range slices.Sorted(maps.Keys(changes)) {
				t.Log(k, changes[k])
			}
		})
	}
}

// stockLanes read all of the stock facets but the free stock, which has no log.
var stockLanes = []modapi.FacetFamilies{
	{Facet: modapi.ObservationFacetItems, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetItems)},
	{Facet: modapi.ObservationFacetStockSource, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetStockSource)},
	{Facet: modapi.ObservationFacetMapStock, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetMapStock)},
	{Facet: modapi.ObservationFacetMaterialFacts, Families: materialWants},
}

func TestStockFollowsRandomTicks(t *testing.T) {
	followRandomTicks(t, stockGroups, nil, stockLanes...)
}
