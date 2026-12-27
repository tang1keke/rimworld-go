// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/api/internal/haulread"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

type colony struct {
	*testing.T
	g *game.Game
	m *game.S1MapState
}

func newColony(t *testing.T, w, h int) colony {
	t.Helper()
	g := game.New(game.Config{Seed: 1, Width: w, Height: h})
	return colony{t, g, game.S1CurrentMap(g)}
}

func (c colony) pawn(x, y int) entity.EntityID {
	c.Helper()
	id, err := c.g.SpawnPawn(x, y)
	if err != nil {
		c.Fatal(err)
	}
	return id
}

func (c colony) stack(k item.Kind, qty, x, y int, edit func(*item.Stack)) entity.EntityID {
	c.Helper()
	id, err := c.g.SpawnStack(k, qty, x, y)
	if err != nil {
		c.Fatal(err)
	}
	if edit != nil {
		st, _ := game.S1MapStacks(c.m).Get(id)
		edit(&st)
		game.S1MapStacks(c.m).Set(id, st)
	}
	return id
}

func (c colony) do(cmd command.Command) {
	c.g.Enqueue(cmd)
	c.g.ApplyPending()
}

func byID[T any](rows []T, id func(T) uint64) map[uint64]T {
	out := make(map[uint64]T, len(rows))
	for _, r := range rows {
		out[id(r)] = r
	}
	return out
}

func stackID(s behavior.HaulStack) uint64 { return s.ID }

func TestMapStockCountsAndAdmission(t *testing.T) {
	c := newColony(t, 16, 11)
	hx, hy := game.S1Home(c.g)
	first, second := c.pawn(hx-1, hy), c.pawn(hx-1, hy+1)
	reserve := game.S1MapReserve(c.m)
	ready := c.stack(item.Steel, 10, hx, hy, nil)
	part := c.stack(item.Steel, 8, hx+1, hy, nil)
	if !reserve.TryCount(first, part, 3, 8) || !reserve.TryCount(second, part, 5, 8) {
		t.Fatal("count reservations failed")
	}
	whole := c.stack(item.Steel, 7, hx+2, hy, nil)
	if !reserve.TryEntity(first, whole) {
		t.Fatal("whole reservation failed")
	}
	carried := c.stack(item.Wood, 9, hx, hy+1, func(st *item.Stack) { st.Carrier = first })
	forbidden := c.stack(item.Wood, 11, hx+1, hy+1, func(st *item.Stack) { st.Forbidden = true })
	found := c.stack(item.Wood, 13, hx+2, hy+1, func(st *item.Stack) { st.Unclaimed = true })
	for y := range c.g.Height() {
		game.S1MapGrid(c.m).SetWalkable(hx+3, y, false)
	}
	isolated := c.stack(item.Wood, 19, hx+4, hy, nil)

	full := BehaviorMapStock(c.g).Stacks
	rows := byID(full, stackID)
	if len(rows) != 7 {
		t.Fatalf("%d stacks on the map: %+v", len(rows), full)
	}
	for _, st := range full {
		if st.Quantity != st.FreeCount+st.ReservedCount+st.CarriedCount {
			t.Errorf("quantity and its parts differ: %+v", st)
		}
	}
	if r := rows[uint64(ready)]; r.FreeCount != 10 || !r.HomeReachable {
		t.Errorf("ready stack %+v", r)
	}
	if r := rows[uint64(part)]; r.FreeCount != 0 || r.ReservedCount != 8 {
		t.Errorf("stack reserved in parts %+v", r)
	}
	if r := rows[uint64(whole)]; r.ReservedCount != 7 || r.FreeCount != 0 {
		t.Errorf("stack reserved whole %+v", r)
	}
	if r := rows[uint64(carried)]; r.CarriedCount != 9 || r.FreeCount != 0 || r.Carrier != uint64(first) {
		t.Errorf("carried stack %+v", r)
	}
	if !rows[uint64(forbidden)].Forbidden || !rows[uint64(found)].LeftFound || rows[uint64(isolated)].HomeReachable {
		t.Errorf("reasons to leave a stack are lost: %+v", full)
	}
	if free := BehaviorHaulFacts(c.g, 0, nil).Stacks; len(free) != 1 || free[0].ID != uint64(ready) {
		t.Errorf("free stock of the colony: %+v", free)
	}
	own := byID(BehaviorHaulFacts(c.g, first, nil).Stacks, stackID)[uint64(part)]
	if own.ReservedForPawn != 3 || own.ReservedForOthers != 5 || own.AvailableToPawn != 3 {
		t.Errorf("the pawn's own claim: %+v", own)
	}
}

func TestStorageOfAShelfAgreesWithTheCore(t *testing.T) {
	c := newColony(t, 24, 12)
	if !c.g.BuildNow("shelf", "wood", "south", 10, 6) {
		t.Fatal("no shelf")
	}
	source := c.stack(item.Wood, 20, 4, 4, nil)
	for _, k := range []item.Kind{item.Wood, item.Steel, item.Cloth} {
		c.stack(k, 10, 10, 6, nil)
	}
	facts, ok := BehaviorStorageForStack(c.g, 0, source)
	if !ok {
		t.Fatal("no such stack")
	}
	i := slices.IndexFunc(facts.Cells, func(c behavior.HaulCell) bool { return c.X == 10 && c.Y == 6 })
	if i < 0 || !facts.DestinationFound || facts.DestinationX != 10 || facts.DestinationY != 6 {
		t.Fatalf("shelf is no destination: %+v", facts)
	}
	want := game.S1HaulRoom(c.g, item.Wood, 10, 6)
	if cell := facts.Cells[i]; want == 0 || cell.Slots != 3 || cell.OccupiedStacks != 3 || cell.OccupiedCount != 30 || cell.Room != want || cell.AvailableRoom != want {
		t.Fatalf("room %+v, the core has %d", cell, want)
	}
}

func TestStorageCountsRoomClaimsAreaAndFilter(t *testing.T) {
	c := newColony(t, 40, 12)
	c.do(command.Command{Kind: command.DesignateStockpile, X: 24, Y: 2, X2: 26, Y2: 2})
	source := c.stack(item.Wood, 20, 5, 5, nil)
	limit := game.S1SkillStateContent(game.S1Sk(c.g)).Items.StackLimit(item.Wood)
	c.stack(item.Wood, 10, 24, 2, nil)
	c.stack(item.Wood, limit, 25, 2, nil)
	holder := c.pawn(5, 6)
	if !game.S1MapReserve(c.m).TryTile(holder, 26, 2) {
		t.Fatal("tile reservation failed")
	}
	all, ok := BehaviorStorageForStack(c.g, 0, source)
	if !ok || !all.FilterAccepted || len(all.Cells) != 3 {
		t.Fatalf("storage of the colony: %+v", all)
	}
	want := map[int][3]int{24: {10, limit - 10, limit - 10}, 25: {limit, 0, 0}, 26: {0, limit, 0}}
	for _, cell := range all.Cells {
		if got := [3]int{cell.OccupiedCount, cell.Room, cell.AvailableRoom}; got != want[cell.X] {
			t.Errorf("cell %d: held, room, usable %v, want %v", cell.X, got, want[cell.X])
		}
		if (cell.ReservedOwner == uint64(holder)) != (cell.X == 26) {
			t.Errorf("cell %d: owner %d", cell.X, cell.ReservedOwner)
		}
		if cell.Room != game.S1HaulRoom(c.g, item.Wood, cell.X, cell.Y) {
			t.Errorf("cell %d: the core has another room", cell.X)
		}
	}
	if all.TotalRoom != 2*limit-10 || all.UnreservedRoom != limit-10 || all.ReachableRoom != limit-10 || !all.DestinationFound {
		t.Errorf("sums: %+v", all)
	}
	kind, ok := BehaviorStorageForKind(c.g, 0, item.Wood.String())
	if !ok || kind.TotalRoom != all.TotalRoom || kind.ReachableRoom != all.ReachableRoom {
		t.Errorf("room by kind: %+v", kind)
	}
	if _, ok := BehaviorStorageForKind(c.g, 0, "no-such-item-kind"); ok {
		t.Error("unknown kind accepted")
	}

	c.do(command.Command{Kind: command.CreateArea})
	c.do(command.Command{Kind: command.PaintArea, Index: 1, X2: 10, Y2: 11, Enabled: true})
	c.do(command.Command{Kind: command.AssignArea, Pawn: uint64(holder), Index: 1})
	own, ok := BehaviorStorageForStack(c.g, holder, source)
	if !ok || own.ReachableRoom != 0 || own.DestinationFound || !own.AnyDestinationFound {
		t.Errorf("a pawn kept in another area: %+v", own)
	}

	zone, _ := game.S1MapZones(c.m).At(24, 2)
	c.do(command.Command{Kind: command.SetStockpileFilter, Target: uint64(zone), Name: "wood"})
	if off, ok := BehaviorStorageForStack(c.g, 0, source); !ok || off.FilterAccepted || len(off.Cells) != 0 || off.TotalRoom != 0 {
		t.Errorf("a stockpile without wood takes it: %+v", off)
	}
}

func TestSharedZoneFactsChangeNoAnswer(t *testing.T) {
	c := newColony(t, 40, 24)
	pawns := []entity.EntityID{c.pawn(6, 8), c.pawn(9, 8), c.pawn(12, 8)}
	c.do(command.Command{Kind: command.DesignateStockpile, X: 20, Y: 4, X2: 24, Y2: 6})
	c.do(command.Command{Kind: command.DesignateStockpile, X: 28, Y: 10, X2: 30, Y2: 12})
	for i, k := range []item.Kind{item.Wood, item.Wood, item.Steel, item.Wood, item.Steel} {
		c.stack(k, 10+i, 4+i*2, 14, nil)
	}
	c.stack(item.Wood, 30, 21, 5, nil)
	memo, cells := &haulread.ZoneMemo{}, 0
	for _, id := range pawns {
		got := BehaviorHaulFacts(c.g, id, memo)
		if !reflect.DeepEqual(got, BehaviorHaulFacts(c.g, id, nil)) {
			t.Fatalf("pawn %d: another answer with shared facts", id)
		}
		for _, st := range got.Stacks {
			cells += len(st.Storage.Cells)
		}
	}
	if cells == 0 {
		t.Fatal("no storage cell was read")
	}
}

// stocked is a colony with every state a stack can be in.
func stocked(t *testing.T) colony {
	c := newColony(t, 32, 24)
	pawn := c.pawn(8, 8)
	c.do(command.Command{Kind: command.DesignateStockpile, X: 12, Y: 10, X2: 14, Y2: 11})
	wood := c.stack(item.Wood, 10, 12, 10, nil)
	c.stack(item.Meal, 5, 8, 9, nil)
	c.stack(item.HerbalMedicine, 4, 10, 10, nil)
	c.stack(item.CorpseAnimal, 1, 11, 10, func(s *item.Stack) { s.Unclaimed = true })
	c.stack(item.Wood, 11, 11, 11, func(s *item.Stack) { s.Carrier = pawn })
	c.stack(item.Steel, 9, 12, 11, func(s *item.Stack) { s.Forbidden = true })
	c.stack(item.Wood, 4, 13, 11, func(s *item.Stack) { s.Unclaimed, s.HaulMarked = true, true })
	c.stack(item.Meal, 6, 14, 11, func(s *item.Stack) { s.Rot = 100000 })
	c.stack(item.MachinePistol, 1, 20, 12, nil)
	if !c.g.BuildNow("shelf", "wood", "south", 17, 10) {
		t.Fatal("no shelf")
	}
	c.stack(item.Wood, 5, 17, 10, nil)
	c.stack(item.Wood, 7, 17, 10, nil)
	c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 14, Y: 8})
	if !game.S1MapReserve(c.m).TryCount(pawn, wood, 2, 10) {
		t.Fatal("count claim failed")
	}
	return c
}

// as reads a row back the way the other side of the contract does.
func as[T any](t *testing.T, fields map[string]any) (out T) {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%v in %s", err, b)
	}
	return out
}

func wantFields(t *testing.T, facet modapi.FacetID, mask modapi.FamilyMask, got map[string]any) {
	t.Helper()
	want, ok := modapi.ObservationFamilyFields(facet, mask)
	if !ok {
		t.Fatalf("facet %d has no families %b", facet, mask)
	}
	names := slices.Sorted(maps.Keys(got))
	if slices.Sort(want); !slices.Equal(names, want) {
		t.Errorf("facet %d, families %b: fields %v, the contract has %v", facet, mask, names, want)
	}
}

func TestStockRowsFillTheContract(t *testing.T) {
	c := stocked(t)
	home := miningHomeBFS(c.g).Reachable
	source := byID(BehaviorProductionFacts(c.g).Stacks, func(s behavior.NativeStack) uint64 { return s.ID })
	stock := byID(BehaviorMapStock(c.g).Stacks, stackID)
	ids := game.S1MapItemIDs(c.m)
	if len(ids) != 11 || len(source) != len(ids) || len(stock) != len(ids) {
		t.Fatalf("%d stacks, %d and %d rows", len(ids), len(source), len(stock))
	}
	for _, id := range ids {
		for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetItems) {
			row, ok := observationItemFields(c.g, c.m, uint64(id), f.Mask)
			if !ok {
				t.Fatalf("stack %d has no row", id)
			}
			wantFields(t, modapi.ObservationFacetItems, f.Mask, row)
			as[behavior.Item](t, row)
		}
		all := modapi.ObservationFamilyMask(modapi.ObservationFacetMapStock)
		row, ok := observationMapStockFields(c.g, c.m, uint64(id), all, home)
		if !ok {
			t.Fatalf("stack %d has no stock row", id)
		}
		wantFields(t, modapi.ObservationFacetMapStock, all, row)
		if got := as[behavior.HaulStack](t, row); !reflect.DeepEqual(got, stock[uint64(id)]) {
			t.Errorf("stock row\n%+v, as a whole read\n%+v", got, stock[uint64(id)])
		}

		storage, _ := modapi.ObservationFieldFamily(modapi.ObservationFacetStockSource, "StorageZone")
		rest := modapi.ObservationFamilyMask(modapi.ObservationFacetStockSource) &^ storage
		row, ok = observationWorkFoodFieldsStockSource(c.g, c.m, modapi.ObservationFacetStockSource, uint64(id), rest)
		if !ok {
			t.Fatalf("stack %d has no source row", id)
		}
		more, ok := observationFacilityStockStorageFields(c.g, c.m, uint64(id))
		if !ok {
			t.Fatalf("stack %d has no storage", id)
		}
		maps.Copy(row, more)
		wantFields(t, modapi.ObservationFacetStockSource, rest|storage, row)
		delete(row, "StorageHaulHeld") // a field of the facet alone
		if got := as[behavior.NativeStack](t, row); !reflect.DeepEqual(got, source[uint64(id)]) {
			t.Errorf("source row\n%+v, as a whole read\n%+v", got, source[uint64(id)])
		}
	}
	all := modapi.ObservationFamilyMask(modapi.ObservationFacetMaterialFacts)
	row, ok := observationFacilityMaterialFields(c.g, c.m, all)
	if !ok {
		t.Fatal("no material row")
	}
	wantFields(t, modapi.ObservationFacetMaterialFacts, all, row)
	if len(as[behavior.MaterialFacts](t, row).FrameDemand) == 0 {
		t.Error("the wall wants no material")
	}
}

func TestStockReadsLeaveTheColonyAlone(t *testing.T) {
	c := stocked(t)
	home := miningHomeBFS(c.g).Reachable
	before, ver := c.g.StateHash(), game.S1MapStacks(c.m).Ver()
	if n := BehaviorMedicineReserve(c.g); n != 4 {
		t.Errorf("medicine %d", n)
	}
	if n := BehaviorColonyFoodReserve(c.g); n <= 0 {
		t.Errorf("food %d", n)
	}
	if w := BehaviorNativeMapWork(c.g); w.LooseCount == 0 || !w.FrameSupply {
		t.Errorf("work %+v", w)
	}
	for _, id := range game.S1MapItemIDs(c.m) {
		observationItemFields(c.g, c.m, uint64(id), modapi.ObservationFamilyMask(modapi.ObservationFacetItems))
		observationMapStockFields(c.g, c.m, uint64(id), modapi.ObservationFamilyMask(modapi.ObservationFacetMapStock), home)
	}
	if c.g.StateHash() != before || game.S1MapStacks(c.m).Ver() != ver {
		t.Error("a read changed the colony")
	}
}

type homeHost struct {
	game.S1Host
	HomeReaches
}

func TestHomeReachIsKeptByTheHost(t *testing.T) {
	c := newColony(t, 24, 16)
	h := homeHost{HomeReaches: HomeReaches{}}
	game.UseS1Host(c.g, h)
	first := miningHomeBFS(c.g)
	if first != miningHomeBFS(c.g) || len(h.HomeReaches) != 1 {
		t.Fatal("the way from home is worked out again")
	}
	x, y := game.S1Home(c.g)
	i := y*c.g.Width() + x + 1
	if first.Reachable[i] == 0 {
		t.Fatal("the tile next to home is out of reach")
	}
	game.S1MapGrid(c.m).SetWalkable(x+1, y, false)
	if miningHomeBFS(c.g).Reachable[i] != 0 {
		t.Fatal("a wall did not count")
	}
}
