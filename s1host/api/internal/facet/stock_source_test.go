// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/pkg/modapi"
)

// put writes a stack the way the game does: the lists per cell follow.
func (c colony) put(id entity.EntityID, edit func(*item.Stack)) {
	c.Helper()
	st, ok := game.S1MapStacks(c.m).Get(id)
	if !ok {
		c.Fatalf("no stack %d", id)
	}
	edit(&st)
	game.S1IndexesGround(game.S1MapIdx(c.m)).Moved()
	game.S1MapStacks(c.m).Set(id, st)
}

func (c colony) destroy(id entity.EntityID) {
	game.S1IndexesGround(game.S1MapIdx(c.m)).Moved()
	game.S1MapStacks(c.m).Delete(id)
}

type wantRow struct {
	id       entity.EntityID
	families modapi.FamilyMask
	gone     bool
}

// expect reads what is new and wants exactly these rows, in this order; it
// also compares the built rows with a full read.
func (s *scope) expect(what string, want ...wantRow) []map[string]any {
	s.w.Helper()
	rows := s.next(1)
	if s.at.From == 0 {
		s.w.Fatalf("%s: facet %d started over", what, s.read.Facet)
	}
	var got []wantRow
	var fields []map[string]any
	for _, r := range rows {
		got = append(got, wantRow{entity.EntityID(r.ID), r.Families, r.Tombstone})
		if !r.Tombstone {
			fields = append(fields, fieldsOf(s.w.T, r))
		}
	}
	if !slices.Equal(got, want) {
		s.w.Fatalf("%s: facet %d changed %+v, want %+v", what, s.read.Facet, got, want)
	}
	s.agree(what)
	return fields
}

func (w *watched) stockScopes() (items, source, stock *scope) {
	w.Helper()
	of := func(f modapi.FacetID) *scope { return w.scope(f, modapi.ObservationFamilyMask(f)) }
	return of(modapi.ObservationFacetItems), of(modapi.ObservationFacetStockSource), of(modapi.ObservationFacetMapStock)
}

// yard is an empty walkable colony without fog.
func yard(t *testing.T) *watched {
	t.Helper()
	c := newColony(t, 48, 40)
	c.g.ClearPlants(0, 0, 47, 39)
	return watchOver(c, stockGroups()...)
}

func TestMovedStacksComeInTheOrderOfTheirLastMove(t *testing.T) {
	w := yard(t)
	carrier := w.pawn(10, 10)
	a, b := w.stack(item.Wood, 8, 12, 12, nil), w.stack(item.Steel, 9, 13, 12, nil)
	positions := map[*scope]modapi.FamilyMask{
		w.scope(modapi.ObservationFacetItems, nativeObsItemPosition):              nativeObsItemPosition,
		w.scope(modapi.ObservationFacetStockSource, nativeObsStockSourcePosition): nativeObsStockSourcePosition,
		w.scope(modapi.ObservationFacetMapStock, nativeObsMapStockPosition):       nativeObsMapStockPosition,
	}
	move := func(id entity.EntityID, x, y int, by entity.EntityID) {
		w.put(id, func(st *item.Stack) { st.X, st.Y, st.Carrier = x, y, by })
	}
	move(a, 14, 13, carrier)
	move(b, 15, 13, 0)
	move(a, 16, 14, carrier)
	hash := w.g.StateHash()
	for s, m := range positions {
		got := s.expect("three moves", wantRow{b, m, false}, wantRow{a, m, false})
		if got[1]["X"] != uint64(16) || got[1]["Y"] != uint64(14) || got[1]["Carrier"] != uint64(carrier) {
			t.Fatalf("%v", got[1])
		}
		wantFields(t, s.read.Facet, m, got[1])
		s.expect("nothing")
	}
	if w.g.StateHash() != hash {
		t.Fatal("a read changed the colony")
	}
}

func TestStackFamiliesFollowTheirWrites(t *testing.T) {
	w := yard(t)
	meal, coat := w.stack(item.Meal, 4, 12, 12, nil), w.stack(item.Parka, 1, 13, 13, nil)
	items, source, stock := w.stockScopes()

	w.put(meal, func(st *item.Stack) { st.Rot += 1000 })
	w.put(coat, func(st *item.Stack) { st.Wear++ })
	got := items.expect("rot and wear", wantRow{meal, nativeObsItemDecay, false}, wantRow{coat, nativeObsItemCondition, false})
	if len(got[0]) != 5 || got[0]["RotElapsed"] != uint64(1000) {
		t.Fatalf("%v", got[0])
	}
	source.expect("rot is no change until it is rotten")
	stock.expect("rot and wear do not count here")

	w.put(coat, func(*item.Stack) {})
	items.expect("the same value")

	w.put(meal, func(st *item.Stack) { st.Qty = 3 })
	items.expect("one eaten", wantRow{meal, nativeObsItemQuantity, false})
	source.expect("one eaten", wantRow{meal, nativeObsStockSourceQuantity, false})
	stock.expect("one eaten", wantRow{meal, nativeObsMapStockQuantity, false})

	w.do(command.Command{Kind: command.SetForbidden, Target: uint64(meal), Enabled: true})
	if f := items.expect("forbidden", wantRow{meal, nativeObsItemDesignation, false}); f[0]["Forbidden"] != true {
		t.Fatalf("%v", f)
	}
	source.expect("forbidden", wantRow{meal, nativeObsStockSourceDesignation, false})
	stock.expect("forbidden", wantRow{meal, nativeObsMapStockDesignation, false})

	w.do(command.Command{Kind: command.HaulUrgently, X: 12, Y: 12, X2: 12, Y2: 12, Enabled: true})
	if f := items.expect("urgent", wantRow{meal, nativeObsItemDesignation, false}); f[0]["Urgent"] != true {
		t.Fatalf("%v", f)
	}

	w.put(coat, func(st *item.Stack) { st.Kind = item.MachinePistol })
	kind := items.next(8)
	if len(kind) != 1 || kind[0].Families&(nativeObsItemIdentity|nativeObsItemWeaponStats) != nativeObsItemIdentity|nativeObsItemWeaponStats || fieldsOf(t, kind[0])["WeaponStats"] == nil {
		t.Fatalf("another kind: %+v", kind)
	}
	items.agree("another kind")
	w.put(coat, func(st *item.Stack) { st.Kind = item.CorpseAnimal })
	items.next(8)
	items.agree("a kind for the dump")
	source.next(8)
	stock.next(8)

	all := modapi.ObservationFamilyMask
	w.destroy(meal)
	items.expect("gone", wantRow{meal, all(modapi.ObservationFacetItems), true})
	source.next(8)
	source.agree("gone")
	stock.next(8)
	stock.agree("gone")
}

func TestClaimsChangeTheQuantity(t *testing.T) {
	w := yard(t)
	id := w.stack(item.Wood, 8, 12, 12, nil)
	items, source, stock := w.stockScopes()
	reserve := game.S1MapReserve(w.m)
	quantity := func(what string, free uint64) {
		t.Helper()
		f := items.expect(what, wantRow{id, nativeObsItemQuantity, false})[0]
		if f["Count"] != uint64(8) || f["FreeCount"] != free || f["ReservedCount"] != 8-free || f["Reserved"] != (free < 8) {
			t.Fatalf("%s: %v", what, f)
		}
		if f = source.expect(what, wantRow{id, nativeObsStockSourceQuantity, false})[0]; f["Free"] != free {
			t.Fatalf("%s: %v", what, f)
		}
		if f = stock.expect(what, wantRow{id, nativeObsMapStockQuantity, false})[0]; f["FreeCount"] != free || f["ReservedForOthers"] != 8-free {
			t.Fatalf("%s: %v", what, f)
		}
	}
	reserve.TryCount(100, id, 3, 8)
	quantity("claimed", 5)
	reserve.TryCount(100, id, 3, 8)
	reserve.TryCount(101, id, 6, 8)
	items.expect("the same claim and one refused")
	reserve.ReleaseOwner(100)
	quantity("released", 8)
	// More claims than the table remembers.
	for i := range 300 {
		reserve.TryTile(entity.EntityID(500+i), i%48, i/48)
	}
	reserve.TryCount(100, id, 1, 8)
	quantity("after many claims", 7)
}

func TestAHaulIntoStorageHoldsItsStack(t *testing.T) {
	w := yard(t)
	hauler := w.pawn(10, 10)
	id := w.stack(item.Wood, 8, 12, 12, nil)
	source := w.scope(modapi.ObservationFacetStockSource, nativeObsStockSourceQuantity)
	held := func(what string, want uint64) {
		t.Helper()
		if f := source.expect(what, wantRow{id, nativeObsStockSourceQuantity, false})[0]; f["StorageHaulHeld"] != want {
			t.Fatalf("%s: %v", what, f)
		}
	}
	game.S1MapReserve(w.m).TryCount(hauler, id, 5, 8)
	held("claimed", 0)
	jobs := game.S1MapJobs(w.m)
	haul := job.Record{Kind: job.Haul, State: job.Goto, Target: id}
	jobs.Set(hauler, haul)
	held("on the way", 5)
	haul.PathI++
	jobs.Set(hauler, haul)
	source.expect("a step")
	jobs.Set(hauler, job.Record{Kind: job.Haul, State: job.Goto, Target: id, Dest: 9})
	held("to a building", 0)
	haul.Carry = id
	w.put(id, func(st *item.Stack) { st.Carrier = hauler })
	jobs.Set(hauler, haul)
	held("carried", 8)
}

func TestStorageFollowsCellsZonesAndFilters(t *testing.T) {
	w := yard(t)
	wood, steel := w.stack(item.Wood, 30, 15, 12, nil), w.stack(item.Steel, 5, 16, 12, nil)
	items, source, stock := w.stockScopes()
	w.do(command.Command{Kind: command.DesignateStockpile, X: 15, Y: 12, X2: 17, Y2: 12})
	for _, id := range []entity.EntityID{wood, steel} {
		if f, _ := observationFacilityStockStorageFields(w.g, w.m, uint64(id)); f["Stored"] != true {
			t.Fatalf("not stored: %v", f)
		}
	}
	items.expect("a stockpile", wantRow{wood, nativeObsFacilityItemStorage, false}, wantRow{steel, nativeObsFacilityItemStorage, false})
	source.expect("a stockpile", wantRow{wood, nativeObsFacilityStockSourceStorage, false}, wantRow{steel, nativeObsFacilityStockSourceStorage, false})
	stock.expect("a stockpile", wantRow{wood, nativeObsMapStockStorage, false}, wantRow{steel, nativeObsMapStockStorage, false})

	zones := game.S1MapZones(w.m)
	id, _ := zones.At(15, 12)
	zones.Update(id, func(z *zone.Zone) { z.Priority = zone.PriorityImportant })
	items.expect("a priority changes no row")
	w.do(command.Command{Kind: command.SetStockpileFilter, Target: uint64(id), Name: "wood"})
	items.expect("no wood here", wantRow{wood, nativeObsFacilityItemStorage, false})
	stock.expect("no wood here", wantRow{wood, nativeObsMapStockStorage, false})
	w.do(command.Command{Kind: command.DesignateStockpile, X: 30, Y: 30, X2: 31, Y2: 30})
	items.expect("a stockpile elsewhere")
}

func TestAStackKnowsItsPlaceOnTheShelf(t *testing.T) {
	w := yard(t)
	if !w.g.BuildNow("tall shelf", "wood", "south", 17, 10) {
		t.Fatal("no shelf")
	}
	low, high := w.stack(item.Wood, 5, 17, 10, nil), w.stack(item.Steel, 7, 17, 10, nil)
	items := w.scope(modapi.ObservationFacetItems, nativeObsFacilityItemStorage)
	source := w.scope(modapi.ObservationFacetStockSource, nativeObsFacilityStockSourceStorage)
	w.put(low, func(st *item.Stack) { st.X = 25 })
	got := items.expect("the lower one left", wantRow{low, nativeObsFacilityItemStorage, false}, wantRow{high, nativeObsFacilityItemStorage, false})
	if got[1]["StorageSlot"] != uint64(0) {
		t.Fatalf("%v", got)
	}
	source.expect("the lower one left", wantRow{low, nativeObsFacilityStockSourceStorage, false}, wantRow{high, nativeObsFacilityStockSourceStorage, false})
}

func TestTheWayHomeIsAnnouncedAndFoundAtTheRead(t *testing.T) {
	w := yard(t)
	hx, hy := game.S1Home(w.g)
	id := w.stack(item.Wood, 3, hx+3, hy, nil)
	access := w.scope(modapi.ObservationFacetMapStock, nativeObsMapStockAccess)
	w.g.Step(1)
	clear(w.told)
	game.S1MapGrid(w.m).SetWalkable(hx+3, hy, false)
	w.g.Step(1)
	if w.told[toldKey{modapi.ObservationFacetMapStock, 0}] != nativeObsMapStockAccess || len(w.told) != 1 {
		t.Fatalf("told %v", w.told)
	}
	clear(w.told)
	w.g.Step(1)
	if len(w.told) != 0 {
		t.Fatalf("told again: %v", w.told)
	}
	if f := access.expect("a wall", wantRow{id, nativeObsMapStockAccess, false}); f[0]["HomeReachable"] != false {
		t.Fatalf("%v", f)
	}
	w.g.Step(1)
	if len(w.told) != 0 {
		t.Fatalf("told once more after the read: %v", w.told)
	}
}

func TestAnnouncedStockFamilies(t *testing.T) {
	w := yard(t)
	carrier := w.pawn(10, 10)
	id := w.stack(item.Meal, 8, 12, 12, func(st *item.Stack) { st.Carrier = carrier })
	w.stockScopes()
	w.take()
	told := func(what string, want [stockFacets]modapi.FamilyMask) {
		t.Helper()
		clear(w.told)
		w.EndTick(0)
		n := 0
		for i, f := range stockIDs {
			if got := w.told[toldKey{f, uint64(id)}]; got != want[i] {
				t.Fatalf("%s: facet %d told %b, want %b", what, f, got, want[i])
			}
			if want[i] != 0 {
				n++
			}
		}
		if len(w.told) != n {
			t.Fatalf("%s: also told %v", what, w.told)
		}
	}
	w.put(id, func(st *item.Stack) { st.X++ })
	told("carried on", [stockFacets]modapi.FamilyMask{nativeObsItemPosition, nativeObsStockSourcePosition, nativeObsMapStockPosition})
	w.put(id, func(st *item.Stack) { st.Qty-- })
	told("one less", [stockFacets]modapi.FamilyMask{nativeObsItemQuantity, nativeObsStockSourceQuantity, nativeObsMapStockQuantity})
	w.put(id, func(*item.Stack) {})
	told("the same", [stockFacets]modapi.FamilyMask{})
	w.put(id, func(st *item.Stack) { st.Rot++ })
	told("age alone wakes nobody", [stockFacets]modapi.FamilyMask{})
}

// closedCave is a rock wall one can reach with an unexplored open tile behind.
func closedCave(c colony) (wall, behind [2]int, ok bool) {
	grid, width, reach := game.S1MapGrid(c.m), c.g.Width(), miningHomeBFS(c.g).Reachable
	for i := range width * c.g.Height() {
		x, y := i%width, i/width
		if !terrain.IsRockWall(game.S1MapTerr(c.m).At(x, y)) || game.S1Fogged(c.g, x, y) {
			continue
		}
		open, dark := false, false
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				nx, ny := x+dx, y+dy
				if !grid.InBounds(nx, ny) || !grid.Walkable(nx, ny) {
					continue
				}
				if game.S1Fogged(c.g, nx, ny) {
					dark, behind = true, [2]int{nx, ny}
				} else if dx == 0 || dy == 0 {
					open = open || reach[ny*width+nx] != 0
				}
			}
		}
		if open && dark {
			return [2]int{x, y}, behind, true
		}
	}
	return wall, behind, false
}

func TestARevealShowsItsStacks(t *testing.T) {
	var c colony
	var wall, behind [2]int
	for seed, ok := uint64(1), false; !ok; seed++ {
		if seed > 40 {
			t.Fatal("no map with a closed cave")
		}
		c = landed(t, seed)
		wall, behind, ok = closedCave(c)
	}
	w := watchOver(c, stockGroups()...)
	id := c.stack(item.Steel, 5, behind[0], behind[1], nil)
	items, source, stock := w.stockScopes()
	if items.rows[uint64(id)] != nil || source.rows[uint64(id)] == nil || stock.rows[uint64(id)] == nil {
		t.Fatal("the hidden stack is listed in the wrong facets")
	}
	miner := game.S1MapPawnIDs(c.m)[0]
	c.do(command.Command{Kind: command.DesignateMine, X: wall[0], Y: wall[1], X2: wall[0], Y2: wall[1]})
	c.g.SetWork(miner, work.Mine, true)
	for range 80 {
		if j, _ := game.S1MapJobs(c.m).Get(miner); j.Kind != job.Mine {
			c.do(command.Command{Kind: command.Prioritize, Pawn: uint64(miner), Order: command.OrderMine, X: wall[0], Y: wall[1]})
		}
		if c.g.Step(100); !game.S1Fogged(c.g, behind[0], behind[1]) {
			break
		}
	}
	if game.S1Fogged(c.g, behind[0], behind[1]) {
		t.Fatal("nobody opened the cave")
	}
	for _, s := range []*scope{items, source, stock} {
		w.announced("a reveal", nil, s.next(128))
		s.agree("a reveal")
	}
	if items.rows[uint64(id)] == nil {
		t.Fatal("the stack did not appear")
	}
}

func TestABodyKnowsWhoseItWas(t *testing.T) {
	w := yard(t)
	who := w.pawn(10, 10)
	corpse := w.scope(modapi.ObservationFacetItems, nativeObsFacilityItemCorpse)
	w.g.Injure(who, 2*health.MaxHP)
	w.g.Step(1)
	rows := corpse.next(8)
	w.announced("a death", nil, rows)
	if !slices.ContainsFunc(rows, func(r modapi.ChangeRow) bool {
		f := fieldsOf(t, r)
		return f["CorpsePawn"] == uint64(who) && f["CorpseColonist"] == true
	}) {
		t.Fatalf("no body of %d in %+v", who, rows)
	}
	corpse.agree("a death")
}

func TestPagesOfARosterThatChangesUnderThem(t *testing.T) {
	w := yard(t)
	a, b := w.stack(item.IndustrialMedicine, 8, 12, 12, nil), w.stack(item.Wood, 8, 13, 12, nil)
	read := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetStockSource, Families: nativeObsStockSourceMask}}
	n := w.e.ChangesSince(0, 0, 0, read, 1)
	if !n.More || len(n.Rows) != 1 || n.Rows[0].ID != uint64(a) {
		t.Fatalf("%+v", n)
	}
	w.destroy(a)
	c := w.stack(item.Meal, 3, 14, 12, nil)
	last := map[uint64]bool{uint64(a): true}
	for n.More {
		n = w.e.ChangesSince(0, n.Epoch, n.To, read, 1)
		if len(n.Rows) > 1 || n.From == 0 {
			t.Fatalf("%+v", n)
		}
		for _, r := range n.Rows {
			last[r.ID] = !r.Tombstone
		}
	}
	if len(last) != 3 || last[uint64(a)] || !last[uint64(b)] || !last[uint64(c)] {
		t.Fatalf("%v", last)
	}
}

func TestReadingStockBuildsNoRooms(t *testing.T) {
	c := newColony(t, 48, 48)
	c.pawn(10, 10)
	wood := c.stack(item.Wood, 10, 16, 19, nil)
	w := watchOver(c, stockGroups()...)
	hash := c.g.StateHash()
	if !game.S1MapRoomDirty(c.m) {
		t.Fatal("the rooms are up to date")
	}
	items, _, _ := w.stockScopes()
	w.scope(modapi.ObservationFacetMaterialFacts, modapi.ObservationFamilyMask(modapi.ObservationFacetMaterialFacts))
	if len(items.rows) != 1 || items.rows[uint64(wood)] == nil {
		t.Fatalf("%v", items.rows)
	}
	items.expect("nothing")
	if c.g.StateHash() != hash || !game.S1MapRoomDirty(c.m) {
		t.Fatal("a read changed the colony")
	}
}

func TestStockOfTwoMaps(t *testing.T) {
	w := yard(t)
	items, _, _ := w.stockScopes()
	second, ok := game.DevOpenMap(w.g, -1)
	if !ok {
		t.Fatal("no second map")
	}
	read := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetMapStock, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetMapStock)}}
	at := w.e.ChangesSince(uint32(second), 0, 0, read, 128)
	for at.More {
		at = w.e.ChangesSince(uint32(second), at.Epoch, at.To, read, 128)
	}
	here := game.S1CurrentMap(w.g)
	game.S1SetMap(w.g, game.S1MapByID(w.g, uint32(second)))
	id, err := w.g.SpawnStack(item.Wood, 3, 5, 5)
	game.S1SetMap(w.g, here)
	if err != nil {
		t.Fatal(err)
	}
	items.expect("a stack on the other map")
	n := w.e.ChangesSince(uint32(second), at.Epoch, at.To, read, 128)
	if n.From != at.To || len(n.Rows) != 1 || n.Rows[0].ID != uint64(id) || game.S1CurrentMap(w.g) != here {
		t.Fatalf("%+v", n)
	}
	if n := w.e.ChangesSince(0, at.Epoch, at.To, read, 128); n.From != 0 || n.Epoch == at.Epoch {
		t.Fatalf("a cursor of the other map: %+v", n)
	}
}
