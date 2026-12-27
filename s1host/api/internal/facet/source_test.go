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

	"rimworld-go/api/internal/observe"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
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

func (w *watched) Command(game.MapID, command.Command) {}
func (w *watched) Fact(game.S1Fact)                    {}
func (w *watched) EndTick(uint64)                      { w.e.Announce(); w.take() }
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
	rows map[uint64]map[string]cbor.RawMessage
}

func (w *watched) scope(facet modapi.FacetID, families modapi.FamilyMask) *scope {
	w.Helper()
	s := &scope{w: w, read: modapi.FacetFamilies{Facet: facet, Families: families}, rows: map[uint64]map[string]cbor.RawMessage{}}
	s.next(128)
	return s
}

// next reads what is new and returns its rows.
func (s *scope) next(budget uint32) []modapi.ChangeRow {
	s.w.Helper()
	rows, end, from := s.w.pages(s.at, s.read, budget)
	if from == 0 {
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
func (w *watched) announced(when string, rows []modapi.ChangeRow) {
	w.Helper()
	for _, r := range rows {
		told := w.told[toldKey{r.Facet, r.ID}] | w.told[toldKey{r.Facet, 0}]
		if missed := r.Families & modapi.ObservationNotificationFamilies(r.Facet, nil) &^ told; missed != 0 {
			w.Fatalf("%s: facet %d row %d changed families %b that nobody was told of", when, r.Facet, r.ID, missed)
		}
	}
}

// deltaMask is every family of a facet whose changes the old journal had too.
func deltaMask(facet modapi.FacetID) modapi.FamilyMask {
	if facet == modapi.ObservationFacetMaterialFacts {
		return nativeObsFacilityFrameDemand | nativeObsFacilityFrameMaterial
	}
	return modapi.ObservationFamilyMask(facet)
}

// landed is a colony of the setup path: fog, rock, people with gear.
func landed(t *testing.T, seed uint64, side int) colony {
	t.Helper()
	def, _ := scenario.Builtin("broken_hull")
	def.People, def.Arrival = 4, scenario.Standing
	setup := &game.Setup{Scenario: def, Storyteller: "steady", Preset: difficulty.Settled, Difficulty: difficulty.Of(difficulty.Settled),
		Site: site.Site{Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate, Hills: site.LargeHills, Caves: true,
			Stones: []geology.Stone{geology.Granite, geology.Marble}},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(seed)), MapSize: side, Season: game.SeasonSpring, Seed: seed}
	setup.Colonists = game.NewCandidatePool(seed, def.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: setup, Seed: seed, Width: side, Height: side})
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	return colony{t, b.Game(), game.S1CurrentMap(b.Game())}
}

// anyCommand is a command a player could give now.
func anyCommand(c colony, r *randx.Rand) command.Command {
	x, y := r.IntN(c.g.Width()), r.IntN(c.g.Height())
	if r.IntN(3) != 0 { // mostly around home
		hx, hy := game.S1Home(c.g)
		x, y = hx+r.IntN(25)-12, hy+r.IntN(25)-12
	}
	cmd := command.Command{X: x, Y: y, X2: x + r.IntN(6), Y2: y + r.IntN(6), Enabled: r.IntN(2) == 0}
	one := func(ids []entity.EntityID) uint64 {
		if len(ids) == 0 {
			return 0
		}
		return uint64(ids[r.IntN(len(ids))])
	}
	area := func() uint64 {
		zones := game.S1MapZones(c.m).Zones()
		if len(zones) == 0 {
			return 0
		}
		return uint64(zones[r.IntN(len(zones))].ID)
	}
	switch r.IntN(20) {
	case 0, 1:
		cmd.Kind, cmd.Build = command.DesignateStockpile, uint8(r.IntN(2))
	case 2:
		cmd.Kind, cmd.Target = command.RemoveZoneCells, area()
	case 3:
		cmd.Kind, cmd.Target, cmd.Name = command.SetStockpileFilter, area(), []string{"wood", "steel", "meals", "weapons", "corpses", "chunks"}[r.IntN(6)]
	case 4:
		cmd.Kind, cmd.Target = command.SetForbidden, one(game.S1MapItemIDs(c.m))
	case 5:
		cmd.Kind = command.DesignateForbid
	case 6:
		cmd.Kind = command.DesignateHaul
	case 7:
		cmd.Kind = command.HaulUrgently
	case 8, 9:
		cmd.Kind, cmd.Build, cmd.Stuff = command.DesignateBuild, uint8([]construction.Kind{construction.Wall, construction.Door, construction.Bed, construction.Shelf}[r.IntN(4)]), uint8(item.Wood)
	case 10:
		cmd.Kind, cmd.Enabled = command.DesignateDeconstruct, true
	case 11:
		cmd.Kind = command.DesignateMine
	case 12:
		cmd.Kind = command.DesignateCut
	case 13:
		cmd.Kind = command.DesignateHarvest
	case 14:
		cmd.Kind, cmd.Pawn = command.DraftPawn, one(game.S1MapPawnIDs(c.m))
	case 15:
		cmd.Kind, cmd.Pawn = command.MovePawn, one(game.S1MapPawnIDs(c.m))
	case 16:
		cmd.Kind = command.DesignateCancel
	case 17:
		cmd.Kind, cmd.X2, cmd.Y2 = command.DesignateHunt, cmd.X+20, cmd.Y+20
	case 18:
		cmd.Kind, cmd.Target = command.DeleteZone, area()
	case 19:
		cmd.Kind, cmd.Target = command.CancelFrame, one(game.S1MapFrameIDs(c.m))
	}
	return cmd
}

// anyEvent does what no command does.
func anyEvent(c colony, r *randx.Rand) {
	hx, hy := game.S1Home(c.g)
	x, y := hx+r.IntN(17)-8, hy+r.IntN(17)-8
	pawns := game.S1MapPawnIDs(c.m)
	switch r.IntN(8) {
	case 0, 1:
		kinds := []item.Kind{item.Wood, item.Steel, item.Meal, item.Berries, item.HerbalMedicine, item.Parka, item.MachinePistol, item.Cloth}
		c.g.SpawnStack(kinds[r.IntN(len(kinds))], 1+r.IntN(60), x, y)
	case 2:
		c.g.BuildNow([]string{"shelf", "tall shelf", "wall", "bed"}[r.IntN(4)], "wood", "south", x, y)
	case 3:
		c.g.SpawnAnimal("deer", x, y)
	case 4:
		if len(pawns) > 0 {
			c.g.SetNeeds(pawns[r.IntN(len(pawns))], r.IntN(400), 300+r.IntN(600))
		}
	case 5:
		if len(pawns) > 2 && r.IntN(6) == 0 {
			c.g.Injure(pawns[len(pawns)-1], health.MaxHP)
		}
	case 6:
		if len(pawns) < 6 {
			c.g.SpawnPawn(x, y)
		}
	case 7:
		if frames := game.S1MapFrameIDs(c.m); len(frames) > 0 {
			for _, id := range frames[:1+r.IntN(len(frames))] {
				if fr, ok := game.S1MapFrames(c.m).Get(id); ok {
					c.g.SpawnStack(item.Wood, 40, fr.X+1, fr.Y)
				}
			}
		}
	}
}

// followRandomTicks is the shared test of a facet group: over many random
// ticks the rows built from changes stay those of a read from the start, every
// notified family is announced by the end of its tick, and reading changes
// nothing.
func followRandomTicks(t *testing.T, groups func() []observe.Group, facets ...modapi.FacetID) {
	for name, start := range map[string]func(t *testing.T) colony{
		"landed": func(t *testing.T) colony { return landed(t, 11, 80) },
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
			for _, f := range facets {
				scopes = append(scopes, w.scope(f, deltaMask(f)))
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
						c.g.Enqueue(anyCommand(c.colony, c.r))
					}
					if c.r.IntN(5) == 0 {
						anyEvent(c.colony, c.r)
					}
					c.g.Step(n)
				}
				tick += n
				when, budget := fmt.Sprint("tick ", tick), uint32(1+tick%128)
				for _, s := range scopes {
					if tick%7 == 0 && s.read.Facet != facets[0] {
						continue // a lane that is not due
					}
					rows := s.next(budget)
					if s.at.From != 0 {
						w.announced(when, rows)
					}
					for _, row := range rows {
						for _, f := range modapi.ObservationFamilies(row.Facet) {
							if row.Tombstone {
								changes[fmt.Sprint(row.Facet, " gone")]++
								break
							}
							if row.Families&f.Mask != 0 {
								changes[fmt.Sprint(row.Facet, " ", f.Name)]++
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

func stockGroups() []observe.Group { return []observe.Group{Stock(), Material()} }

func TestStockFollowsRandomTicks(t *testing.T) {
	followRandomTicks(t, stockGroups, modapi.ObservationFacetItems, modapi.ObservationFacetStockSource,
		modapi.ObservationFacetMapStock, modapi.ObservationFacetMaterialFacts)
}
