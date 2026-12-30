// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/binary"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func cellYard(t *testing.T, w, h int) *watched {
	t.Helper()
	c := newColony(t, w, h)
	c.g.ClearPlants(0, 0, w-1, h-1)
	if !c.g.SetGround(0, 0, w-1, h-1, "soil", "", "") {
		t.Fatal("soil")
	}
	return watchOver(c, cellGroups()...)
}

func encodeGroundCells(cells ...[2]int) []byte {
	var b []byte
	for _, c := range cells {
		b = binary.LittleEndian.AppendUint32(b, uint32(c[0]))
		b = binary.LittleEndian.AppendUint32(b, uint32(c[1]))
	}
	return b
}

func TestCellsSceneAsOnTheOldCore(t *testing.T) {
	asOnTheOldCore(t, "cells", cellGroups(), [][2]string{
		// The new core holds a roof within a circle of 6 cells around a support, the
		// old one within a square: bit 0x10 (supported) is missing near its corners.
		{
			`106:18000000160000001a0000000c000000 51539607579 MiningRoof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQFBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
			`106:18000000160000001a0000000c000000 51539607579 MiningRoof "AAAQEBAQEBAQEBAAAAAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQFBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAAAAAQEBAQEBAQEBAAAA=="`,
		},
		{
			`106:18000000160000001a0000000c000000 94489280537 MiningRoof "ABAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="`,
			`106:18000000160000001a0000000c000000 94489280537 MiningRoof "AAAQEBAQEBAQEBAQEAAAABAQEBAQEBAQEBAAAAAAEBAQEBAQEBAQAAAAAAAAABAQEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="`,
		},
		{
			`106:18000000160000001a0000000c000000 51539607579 MiningRoof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQMBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
			`106:18000000160000001a0000000c000000 51539607579 MiningRoof "AAAQEBAQEBAQEBAAAAAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQMBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAAAAAQEBAQEBAQEBAAAA=="`,
		},
		{
			`106:0c0000000c0000000d0000000c000000 51539607565 MiningRoof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQEBAQEBAQEBAAAAAAEBAQEBAQEBAQAAAAABAQEBAQEBAQEAAAAAAQEBAQEBAQEBAAAAAAEBAQEBAQEBAQAAAAAA=="`,
			`106:0c0000000c0000000d0000000c000000 51539607565 MiningRoof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAABAQEBAQEBAAAAAAAAAQEBAQEBAQEAAAAAAAEBAQEBAQEBAAAAAAAA=="`,
		},
		{
			`106:0c0000000c0000000d0000000c000000 51539607566 MiningRoof "AAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAABAQEBAQEBAQEAAAAAAQEBAQEBAQEBAAAAAAEBAQEBAQEBAQAAAAABAQEBAQEBAQEAAAAAAQEBAQEBAQEBAAAAAAEA=="`,
			`106:0c0000000c0000000d0000000c000000 51539607566 MiningRoof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAABAAEAAAAAAAAAAAAAAAEBAQEBAAAAAAAAAAABAQEBAQEAAAAAAAAAAQEBAQEBAQAAAAAAAAEBAQEBAQEAAAAAAAAA=="`,
		},
		{
			`106:05000000140000000800000014000000 85899345926 MiningRoof "AAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQ"`,
			`106:05000000140000000800000014000000 85899345926 MiningRoof "AAAAAAAAAAAQAAAAAAAAAAAQEBAQEBAQAAAAABAQEBAQEBAQAAAAEBAQEBAQEBAQAAAAEBAQEBAQEBAQAAAAEBAQEBAQEBAQAAAQEBAQEBAQEBAQAAAAEBAQEBAQEBAQAAAAEBAQEBAQEBAQAAAAEBAQEBAQEBAQAAAAABAQEBAQEBAQAAAAAAAQEBAQEBAQAAAAAAAAAAAQAAAA"`,
		},
		{
			`106:05000000140000000800000014000000 85899345929 MiningRoof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
			`106:05000000140000000800000014000000 85899345929 MiningRoof "AAAAAAAAEAAAAAAAAAAAABAQEBAQEBAAAAAAABAQEBAQEBAQEAAAABAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQAAAAEBAQEBAQEBAQAAAAAAAQEBAQEBAQAAAAAAAAAAAAEAAAAAAAAA=="`,
		},
	})
}

func TestCellAreaFamiliesFollowTheirWrites(t *testing.T) {
	w := cellYard(t, 48, 40)
	pawn := w.pawn(6, 6)
	w.g.SetNeeds(pawn, 1<<20, 1<<20)
	w.do(command.Command{Kind: command.DesignateHome, X: 0, Y: 0, X2: 47, Y2: 39, Enabled: false})
	w.do(command.Command{Kind: command.SetHomeAuto, Enabled: false})
	w.do(command.Command{Kind: command.DesignateHome, X: 10, Y: 25, X2: 10, Y2: 25, Enabled: true})

	if !w.g.BuildNow("campfire", "wood", "south", 10, 10) {
		t.Fatal("campfire")
	}
	if !w.g.BuildNow("shelf", "wood", "south", 5, 5) || !w.g.BuildNow("shelf", "wood", "south", 9, 5) {
		t.Fatal("shelves")
	}
	if !w.g.BuildNow("grave", "wood", "south", 15, 5) {
		t.Fatal("grave")
	}
	var sa, sb, grave entity.EntityID
	for _, id := range game.S1MapBldgIDs(w.m) {
		b, _ := game.S1MapBldgs(w.m).Get(id)
		switch {
		case b.X == 5 && b.Y == 5:
			sa = id
		case b.X == 9 && b.Y == 5:
			sb = id
		case b.Kind == construction.Grave:
			grave = id
		}
	}
	gz, ok := game.S1MapZones(w.m).At(15, 5)
	if !ok || sa == 0 || sb == 0 || grave == 0 {
		t.Fatal("storage buildings missing")
	}
	zb, _ := game.S1MapZones(w.m).At(9, 5)

	areas := w.scope(modapi.ObservationFacetAreas, cellAreaAll)
	w.EndTick(0)
	clear(w.told)

	// Stockpile creation emits all 4 stockpile families and announces them.
	w.do(command.Command{Kind: command.DesignateStockpile, X: 20, Y: 15, X2: 22, Y2: 15})
	stock, ok := game.S1MapZones(w.m).At(20, 15)
	if !ok {
		t.Fatal("stockpile missing")
	}
	w.EndTick(0)
	if got := w.told[toldKey{modapi.ObservationFacetAreas, uint64(stock)}]; got != nativeObsStockpileMask {
		t.Fatalf("new stockpile told %b, want %b", got, nativeObsStockpileMask)
	}
	areas.expect("new stockpile", wantRow{entity.EntityID(stock), nativeObsStockpileMask, false})

	// Rename changes Identity only; same rename is quiet.
	w.do(command.Command{Kind: command.RenameZone, Target: uint64(stock), Name: "Main"})
	areas.expect("rename zone", wantRow{entity.EntityID(stock), nativeObsAreaStockpileIdentity, false})
	w.do(command.Command{Kind: command.RenameZone, Target: uint64(stock), Name: "Main"})
	areas.expect("same zone name")

	// Expand and shrink change Geometry and Capacity.
	w.do(command.Command{Kind: command.ExpandZone, Target: uint64(stock), X: 23, Y: 15, X2: 23, Y2: 15})
	areas.expect("expand zone", wantRow{entity.EntityID(stock), nativeObsAreaStockpileGeometry | nativeObsAreaStockpileCapacity, false})
	w.do(command.Command{Kind: command.RemoveZoneCells, Target: uint64(stock), X: 23, Y: 15, X2: 23, Y2: 15})
	areas.expect("shrink zone", wantRow{entity.EntityID(stock), nativeObsAreaStockpileGeometry | nativeObsAreaStockpileCapacity, false})

	// Priority, filter, special change Policy only.
	w.do(command.Command{Kind: command.SetZonePriority, Target: uint64(stock), Index: 0})
	areas.expect("priority", wantRow{entity.EntityID(stock), nativeObsAreaStockpilePolicy, false})
	w.do(command.Command{Kind: command.SetStockpileFilter, Target: uint64(stock), Name: "wood", Enabled: false})
	areas.expect("filter", wantRow{entity.EntityID(stock), nativeObsAreaStockpilePolicy, false})
	w.do(command.Command{Kind: command.SetStockpileSpecial, Target: uint64(stock), Index: zone.SpecialTainted, Enabled: false})
	areas.expect("special", wantRow{entity.EntityID(stock), nativeObsAreaStockpilePolicy, false})

	// Bill input & output references change Policy even though zones.Ver does not move.
	w.do(command.Command{Kind: command.SetStorageSource, X: 10, Y: 10, Index: 0, Zone: uint64(stock)})
	f := areas.expect("bill input ref", wantRow{entity.EntityID(stock), nativeObsAreaStockpilePolicy, false})
	if cfg := f[0]["Stockpiles.Config"].(map[any]any); cfg["BillReferenced"] != true {
		t.Fatalf("BillReferenced not set: %v", cfg)
	}
	w.do(command.Command{Kind: command.SetStorageSource, X: 10, Y: 10, Index: 0})
	areas.expect("bill input ref cleared", wantRow{entity.EntityID(stock), nativeObsAreaStockpilePolicy, false})

	// Linking and unlinking storage groups changes Policy on linked shelves.
	w.do(command.Command{Kind: command.LinkStorage, Target: uint64(sb), Zone: uint64(sa)})
	rows := areas.next(16)
	if len(rows) == 0 {
		t.Fatal("link storage emitted no row")
	}
	areas.agree("link storage")
	w.do(command.Command{Kind: command.ConfigureBill, X: 10, Y: 10, Index: 0, Store: uint8(recipe.StockpileZone), Zone: uint64(zb)})
	rows = areas.next(16)
	if len(rows) == 0 {
		t.Fatal("linked bill ref emitted no row")
	}
	areas.agree("linked bill ref")
	w.do(command.Command{Kind: command.UnlinkStorage, Target: uint64(sb)})
	areas.next(16)
	areas.agree("unlink storage")

	// Stack on stockpile touches ONLY that zone's Capacity; qty and forbid are quiet.
	sid := w.stack(item.Wood, 20, 20, 15, nil)
	areas.expect("stack spawned on stockpile", wantRow{entity.EntityID(stock), nativeObsAreaStockpileCapacity, false})
	w.put(sid, func(st *item.Stack) { st.Qty = 15 })
	areas.expect("stack qty is quiet")
	w.do(command.Command{Kind: command.SetForbidden, Target: uint64(sid), Enabled: true})
	areas.expect("forbid stack is quiet")
	w.put(sid, func(st *item.Stack) { st.Carrier = pawn })
	areas.expect("stack carried off stockpile", wantRow{entity.EntityID(stock), nativeObsAreaStockpileCapacity, false})
	w.put(sid, func(st *item.Stack) { st.Carrier = 0 })
	areas.expect("stack dropped on stockpile", wantRow{entity.EntityID(stock), nativeObsAreaStockpileCapacity, false})
	w.put(sid, func(st *item.Stack) { st.X = 30 })
	areas.expect("stack moved off stockpile", wantRow{entity.EntityID(stock), nativeObsAreaStockpileCapacity, false})

	// Grave burial & exhumation update the grave zone's Capacity.
	w.destroy(sid)
	areas.next(8)
	victim := w.pawn(14, 5)
	w.g.Injure(victim, 2*health.MaxHP)
	w.g.Step(1)
	for _, id := range game.S1MapItemIDs(w.m) {
		if st, ok := game.S1MapStacks(w.m).Get(id); ok {
			w.do(command.Command{Kind: command.SetForbidden, Target: uint64(id), Enabled: st.Of != victim})
		}
	}
	w.g.SetWork(pawn, work.Haul, true)
	buried := false
	for range 2000 {
		w.g.Step(1)
		if game.S1GraveFilled(w.g, grave) {
			buried = true
			break
		}
	}
	if !buried {
		t.Fatal("victim was not buried")
	}
	rows = areas.next(16)
	areas.agree("grave buried")
	var buriedRow *modapi.ChangeRow
	for i := range rows {
		if rows[i].ID == uint64(gz) {
			buriedRow = &rows[i]
		}
	}
	if buriedRow == nil || buriedRow.Families != nativeObsAreaStockpileCapacity || fieldsOf(t, *buriedRow)["Stockpiles.Stored"] != uint64(1) {
		t.Fatalf("grave buried row: %+v (all=%+v)", buriedRow, rows)
	}
	delete(game.S1Graves(w.g), grave)
	f = areas.expect("grave emptied", wantRow{entity.EntityID(gz), nativeObsAreaStockpileCapacity, false})
	if f[0]["Stockpiles.Stored"] != uint64(0) {
		t.Fatalf("emptied grave stored=%v", f[0]["Stockpiles.Stored"])
	}

	// A grave dug while the facet is followed counts too.
	if !w.g.BuildNow("grave", "wood", "south", 25, 25) {
		t.Fatal("second grave")
	}
	areas.next(16)
	dug, _ := game.S1MapZones(w.m).At(25, 25)
	ids := game.S1MapBldgIDs(w.m)
	game.S1Graves(w.g)[ids[len(ids)-1]] = game.S1Graves(w.g)[grave]
	areas.expect("body in the new grave", wantRow{entity.EntityID(dug), nativeObsAreaStockpileCapacity, false})

	// Zone deletion emits a tombstone with all stockpile families.
	w.do(command.Command{Kind: command.DeleteZone, Target: uint64(stock)})
	areas.expect("delete zone", wantRow{entity.EntityID(stock), nativeObsStockpileMask, true})

	// Anchor: symmetric home paint keeping center unchanged is quiet; moving center updates Anchor.
	w.do(command.Command{Kind: command.DesignateHome, X: 9, Y: 25, X2: 11, Y2: 25, Enabled: true})
	areas.expect("home center unchanged")
	clear(w.told)
	w.do(command.Command{Kind: command.DesignateHome, X: 18, Y: 25, X2: 20, Y2: 25, Enabled: true})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetAreas, nativeFacilityAnchorID}] != nativeObsAreaAnchor {
		t.Fatalf("anchor announcement missing: %v", w.told)
	}
	areas.expect("home center moved", wantRow{entity.EntityID(nativeFacilityAnchorID), nativeObsAreaAnchor, false})

	// Allowed areas: create, no-op paint, paint, rename, same rename, invert, delete.
	clear(w.told)
	w.do(command.Command{Kind: command.CreateArea, Name: "Work"})
	aid := w.g.Areas()[0].ID
	rowID := entity.EntityID(nativeFacilityAreaID(aid))
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetAreas, uint64(rowID)}] != cellAreaUserMask {
		t.Fatalf("area create announcement: %v", w.told)
	}
	areas.expect("area created", wantRow{rowID, cellAreaUserMask, false})

	w.do(command.Command{Kind: command.PaintArea, Index: int(aid), X: 10, Y: 20, X2: 11, Y2: 21, Enabled: true})
	areas.expect("area painted", wantRow{rowID, nativeObsAreaGeometry, false})
	w.do(command.Command{Kind: command.PaintArea, Index: int(aid), X: 10, Y: 20, X2: 11, Y2: 21, Enabled: true})
	areas.expect("no-op area paint")
	w.do(command.Command{Kind: command.RenameArea, Index: int(aid), Name: "Restricted"})
	areas.expect("area renamed", wantRow{rowID, nativeObsAreaIdentity, false})
	w.do(command.Command{Kind: command.RenameArea, Index: int(aid), Name: "Restricted"})
	areas.expect("same area rename")
	w.do(command.Command{Kind: command.InvertArea, Index: int(aid)})
	areas.expect("area inverted", wantRow{rowID, nativeObsAreaGeometry, false})
	w.do(command.Command{Kind: command.DeleteArea, Index: int(aid)})
	areas.expect("area deleted", wantRow{rowID, cellAreaUserMask, true})
}

func TestCellHomeReachAnnouncesAndTracksTopology(t *testing.T) {
	w := cellYard(t, 40, 30)
	reach := w.scope(modapi.ObservationFacetHomeReach, cellHomeReachAll)
	w.g.Step(1)
	clear(w.told)

	// Closing a pocket with walls announces ID 0 at end of tick without flooding twice.
	for _, at := range [][2]int{{32, 14}, {32, 15}, {32, 16}, {33, 14}, {33, 16}, {34, 14}, {34, 15}, {34, 16}} {
		if !w.g.BuildNow("wall", "wood", "south", at[0], at[1]) {
			t.Fatalf("wall %v", at)
		}
	}
	w.g.Step(1)
	if w.told[toldKey{modapi.ObservationFacetHomeReach, 0}] != nativeResourceHomeReach || len(w.told) != 1 {
		t.Fatalf("home reach announce: %v", w.told)
	}
	clear(w.told)
	w.g.Step(1)
	if len(w.told) != 0 {
		t.Fatalf("re-announced without new topology change: %v", w.told)
	}
	reach.expect("pocket closed", wantRow{1, nativeResourceHomeReach, false})
	w.g.Step(1)
	if len(w.told) != 0 {
		t.Fatalf("announced after read: %v", w.told)
	}

	// Friendly door does not change colonist reach.
	if !w.g.BuildNow("door", "steel", "south", 10, 10) {
		t.Fatal("door")
	}
	reach.expect("friendly door is quiet")

	// A forbidden door shuts the colony out; only the walk grid tells.
	if !w.g.BuildNow("door", "steel", "south", 12, 0) || !w.g.SetGround(12, 1, 12, 29, "rock", "granite", "") {
		t.Fatal("divided map")
	}
	reach.next(8)
	for _, on := range []bool{true, false} {
		w.do(command.Command{Kind: command.SetForbidden, Target: uint64(w.at(12, 0)), Enabled: on})
		reach.expect("door forbidden or allowed", wantRow{1, nativeResourceHomeReach, false})
	}
	w.g.SetGround(12, 1, 12, 29, "soil", "", "")
	reach.next(8)

	// Opening the pocket via terrain change restores reach.
	if !w.g.SetGround(32, 15, 32, 15, "soil", "", "") {
		t.Fatal("soil")
	}
	var wallID entity.EntityID
	for _, id := range game.S1MapBldgIDs(w.m) {
		b, _ := game.S1MapBldgs(w.m).Get(id)
		if b.X == 32 && b.Y == 15 {
			wallID = id
			break
		}
	}
	if wallID != 0 {
		game.S1MapBldgs(w.m).Delete(wallID)
		game.S1MapGrid(w.m).SetWalkable(32, 15, true)
	}
	reach.expect("pocket reopened", wantRow{1, nativeResourceHomeReach, false})

	// Animal flap closes a 1-tile opening to colonists despite base walkable grid.
	if !w.g.BuildNow("door", "wood", "south", 32, 15) {
		t.Fatal("door for animal flap")
	}
	for _, id := range game.S1MapBldgIDs(w.m) {
		if b, ok := game.S1MapBldgs(w.m).Get(id); ok && b.X == 32 && b.Y == 15 {
			b.Kind, b.Stuff = construction.AnimalFlap, item.Cloth
			game.S1MapBldgs(w.m).Set(id, b)
			w.g.SetGround(0, 0, 0, 0, "soil", "", "")
			break
		}
	}
	reach.expect("animal flap blocks colonists", wantRow{1, nativeResourceHomeReach, false})

	// Claiming a hostile door updates fenceGen without changing structVer or gridVer.
	for _, id := range game.S1MapBldgIDs(w.m) {
		if b, ok := game.S1MapBldgs(w.m).Get(id); ok && b.X == 32 && b.Y == 15 {
			b.Kind, b.Stuff, b.Hostile, b.Ancient = construction.Door, item.Steel, true, true
			game.S1MapBldgs(w.m).Set(id, b)
			w.g.SetGround(0, 0, 0, 0, "soil", "", "")
			break
		}
	}
	reach.next(8) // baseline with hostile door shut
	w.do(command.Command{Kind: command.DesignateClaim, X: 32, Y: 15, X2: 32, Y2: 15})
	reach.expect("claimed hostile door reopens pocket", wantRow{1, nativeResourceHomeReach, false})
}

func TestCellFireFamiliesFollowTheirWrites(t *testing.T) {
	w := cellYard(t, 40, 30)
	w.do(command.Command{Kind: command.DesignateHome, X: 0, Y: 0, X2: 39, Y2: 29, Enabled: false})
	w.stack(item.Wood, 30, 12, 12, nil)

	fires := w.scope(modapi.ObservationFacetFireCells, cellFireAll)
	homeOnly := w.scope(modapi.ObservationFacetFireCells, nativeObsFireHome)
	cellID := entity.EntityID(12*40 + 12 + 1)

	w.EndTick(0)
	clear(w.told)
	w.do(command.Command{Kind: command.DevStartFire, X: 12, Y: 12})
	w.EndTick(0)
	if len(w.told) != 0 {
		t.Fatalf("fire cells must not announce: %v", w.told)
	}
	f := fires.expect("fire started", wantRow{cellID, cellFireAll, false})
	if f[0]["X"] != uint64(12) || f[0]["Y"] != uint64(12) || f[0]["InHome"] != false || f[0]["Size"].(uint64) == 0 {
		t.Fatalf("fire fields: %v", f[0])
	}
	homeOnly.expect("home-only sees new fire", wantRow{cellID, nativeObsFireHome, false})

	// Painting Home elsewhere does not mark the fire.
	w.do(command.Command{Kind: command.DesignateHome, X: 2, Y: 2, X2: 4, Y2: 4, Enabled: true})
	fires.expect("home elsewhere is quiet")
	homeOnly.expect("home elsewhere is quiet on home-only")

	// Painting Home over the fire marks ONLY InHome.
	w.do(command.Command{Kind: command.DesignateHome, X: 12, Y: 12, X2: 12, Y2: 12, Enabled: true})
	f = fires.expect("home over fire", wantRow{cellID, nativeObsFireHome, false})
	if f[0]["InHome"] != true {
		t.Fatalf("InHome not updated: %v", f[0])
	}
	homeOnly.expect("home-only updated", wantRow{cellID, nativeObsFireHome, false})

	// Stepping changes fire size -> marks Size only, home-only is quiet.
	for range 200 {
		w.g.Step(1)
		rows := fires.next(8)
		if len(rows) > 0 {
			if len(rows) != 1 || rows[0].ID != uint64(cellID) || rows[0].Families != nativeObsFireSize {
				t.Fatalf("fire size change: %+v", rows)
			}
			fires.agree("fire size changed")
			homeOnly.expect("size change is quiet for home-only")
			break
		}
	}

	// Putting fire out emits tombstone on BOTH full and home-only scopes.
	who := w.pawn(11, 12)
	w.g.SetNeeds(who, 1<<20, 1<<20)
	w.g.SetWork(who, work.Firefight, true)
	for range 2000 {
		w.g.Step(1)
		if len(game.S1FireStateFires(game.S1MapFire(w.m))) == 0 {
			break
		}
	}
	if len(game.S1FireStateFires(game.S1MapFire(w.m))) != 0 {
		t.Fatal("fire was not extinguished")
	}
	fires.expect("fire out", wantRow{cellID, cellFireAll, true})
	homeOnly.expect("home-only sees fire out", wantRow{cellID, nativeObsFireHome, true})

	// A reader following only InHome still notices new fires on its own.
	t.Run("home_only_alone", func(t *testing.T) {
		w2 := cellYard(t, 40, 30)
		w2.do(command.Command{Kind: command.DesignateHome, X: 0, Y: 0, X2: 39, Y2: 29, Enabled: false})
		w2.stack(item.Wood, 30, 12, 12, nil)
		only := w2.scope(modapi.ObservationFacetFireCells, nativeObsFireHome)
		cid := entity.EntityID(12*40 + 12 + 1)
		w2.do(command.Command{Kind: command.DevStartFire, X: 12, Y: 12})
		only.expect("home-only alone sees fire start", wantRow{cid, nativeObsFireHome, false})
	})
}

func TestCellGroundFamiliesFollowTheirWrites(t *testing.T) {
	w := cellYard(t, 48, 48)
	w.do(command.Command{Kind: command.DesignateHome, X: 0, Y: 0, X2: 47, Y2: 47, Enabled: false})
	w.do(command.Command{Kind: command.SetHomeAuto, Enabled: false})
	game.S1EnsureRooms(w.g)

	sel := encodeGroundCells([2]int{12, 12}, [2]int{13, 12})
	idA := entity.EntityID(nativeFacilityCellID(12, 12))
	mask := cellGroundDeltaBase | nativeObsGroundFertility
	ground := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: sel, Families: mask})
	if ground.at.WriterFamilies != mask || ground.at.FullOnlyFamilies != 0 {
		t.Fatalf("outdoor ground should be all-delta: writer=%x full=%x", ground.at.WriterFamilies, ground.at.FullOnlyFamilies)
	}

	// Following tells nothing of what is there already.
	ground.expect("nothing happened")
	w.EndTick(0)
	if len(w.told) != 0 {
		t.Fatalf("told %d cells that did not change", len(w.told))
	}

	// Stack write marks Occupancy and announces exact cell ID.
	clear(w.told)
	sid := w.stack(item.Wood, 5, 12, 12, nil)
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetCurrentGroundFacts, uint64(idA)}] != nativeObsGroundOccupancy {
		t.Fatalf("occupancy not announced: %v", w.told)
	}
	ground.expect("stack on cell", wantRow{idA, nativeObsGroundOccupancy, false})
	w.put(sid, func(st *item.Stack) { st.Qty = 3 })
	ground.expect("stack qty quiet")
	w.put(sid, func(st *item.Stack) { st.X = 20 })
	ground.expect("stack left cell", wantRow{idA, nativeObsGroundOccupancy, false})

	// Plant spawn, growth (quiet), remove.
	pid, err := w.g.SpawnPlantSpecies("tree", 12, 12, 100)
	if err != nil {
		t.Fatal(err)
	}
	ground.expect("tree spawned", wantRow{idA, nativeObsGroundOccupancy, false})
	p, _ := game.S1MapPlants(w.m).Get(pid)
	p.Growth += 5
	game.S1MapPlants(w.m).Set(pid, p)
	ground.expect("plant growth quiet")
	w.g.ClearPlants(12, 12, 12, 12)
	ground.expect("tree removed", wantRow{idA, nativeObsGroundOccupancy, false})

	// Home paint marks Area and announces exact cell ID.
	w.take()
	clear(w.told)
	w.do(command.Command{Kind: command.DesignateHome, X: 12, Y: 12, X2: 12, Y2: 12, Enabled: true})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetCurrentGroundFacts, uint64(idA)}] != nativeObsGroundArea {
		t.Fatalf("area not announced: %v", w.told)
	}
	ground.expect("home painted", wantRow{idA, nativeObsGroundArea, false})

	// Zone create marks Area | ZoneEligibility; zone rename is quiet.
	w.do(command.Command{Kind: command.DesignateStockpile, X: 12, Y: 12, X2: 12, Y2: 12})
	zid, _ := game.S1MapZones(w.m).At(12, 12)
	ground.expect("zone created", wantRow{idA, nativeObsGroundArea | nativeObsGroundZoneEligibility, false})
	w.do(command.Command{Kind: command.RenameZone, Target: uint64(zid), Name: "Renamed"})
	ground.expect("zone rename quiet")
	w.do(command.Command{Kind: command.DeleteZone, Target: uint64(zid)})
	ground.expect("zone deleted", wantRow{idA, nativeObsGroundArea | nativeObsGroundZoneEligibility, false})

	// Non-blocking frame marks ZoneEligibility | Fertility (and does NOT announce Fertility).
	w.take()
	clear(w.told)
	w.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.TorchLamp), Stuff: uint8(item.Wood), X: 12, Y: 12})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetCurrentGroundFacts, uint64(idA)}] != nativeObsGroundZoneEligibility {
		t.Fatalf("frame announcement should only include notified families: %v", w.told)
	}
	ground.expect("torch frame", wantRow{idA, nativeObsGroundZoneEligibility | nativeObsGroundFertility, false})
	w.do(command.Command{Kind: command.DesignateCancel, X: 12, Y: 12, X2: 12, Y2: 12})
	ground.expect("torch canceled", wantRow{idA, nativeObsGroundZoneEligibility | nativeObsGroundFertility, false})

	// Bridge over shallow water changes Terrain, ZoneEligibility, Fertility.
	if !w.g.SetGround(12, 12, 12, 12, "shallow_water", "", "") {
		t.Fatal("shallow_water")
	}
	game.S1EnsureRooms(w.g)
	ground.next(8)
	ground.agree("shallow water")
	if !w.g.BuildNow("bridge", "wood", "south", 12, 12) {
		t.Fatal("bridge")
	}
	game.S1EnsureRooms(w.g)
	topology := nativeObsGroundTerrain | nativeObsGroundZoneEligibility | nativeObsGroundFertility
	ground.expect("bridge built", wantRow{idA, topology, false})

	// So does a second reader.
	other := encodeGroundCells([2]int{16, 12}, [2]int{17, 12})
	idC, idD := entity.EntityID(nativeFacilityCellID(16, 12)), entity.EntityID(nativeFacilityCellID(17, 12))
	fresh := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: other, Families: mask})
	fresh.expect("nothing happened")

	// From one growing zone to another, and a plant of another kind in the same place.
	w.do(command.Command{Kind: command.DesignateGrowZone, X: 16, Y: 12, X2: 16, Y2: 12, Build: uint8(plant.Corn)})
	from, _ := game.S1MapZones(w.m).At(16, 12)
	w.do(command.Command{Kind: command.DesignateGrowZone, X: 30, Y: 12, X2: 30, Y2: 12, Build: uint8(plant.Corn)})
	to, _ := game.S1MapZones(w.m).At(30, 12)
	fresh.next(8)
	w.do(command.Command{Kind: command.RemoveZoneCells, Target: uint64(from), X: 16, Y: 12, X2: 16, Y2: 12})
	w.do(command.Command{Kind: command.ExpandZone, Target: uint64(to), X: 16, Y: 12, X2: 16, Y2: 12})
	fresh.expect("another zone", wantRow{idC, nativeObsGroundArea | nativeObsGroundZoneEligibility, false})
	pid, err = w.g.SpawnPlantSpecies("tree", 16, 12, 100)
	if err != nil {
		t.Fatal(err)
	}
	fresh.next(8)
	p, _ = game.S1MapPlants(w.m).Get(pid)
	p.Species = plant.BerryBush
	game.S1MapPlants(w.m).Set(pid, p)
	fresh.expect("another species", wantRow{idC, nativeObsGroundOccupancy, false})

	// A bed that turns takes other ground.
	if !w.g.BuildNow("bed", "wood", "south", 17, 12) {
		t.Fatal("bed")
	}
	game.S1EnsureRooms(w.g)
	fresh.next(8)
	bed := w.at(17, 12)
	b, _ := game.S1MapBldgs(w.m).Get(bed)
	b.Facing = construction.West
	game.S1MapBldgs(w.m).Set(bed, b)
	fresh.expect("turned bed", wantRow{idD, topology, false})

	// The walk grid alone: a door forbidden, then a hostile one claimed.
	last := encodeGroundCells([2]int{20, 20}, [2]int{21, 20})
	idE := entity.EntityID(nativeFacilityCellID(20, 20))
	door := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: last, Families: cellGroundDeltaBase})
	if !w.g.BuildNow("door", "steel", "south", 20, 20) {
		t.Fatal("door")
	}
	w.do(command.Command{Kind: command.SetForbidden, Target: uint64(w.at(20, 20)), Enabled: true})
	door.next(8)
	w.do(command.Command{Kind: command.SetForbidden, Target: uint64(w.at(20, 20))})
	door.expect("door allowed", wantRow{idE, nativeObsGroundTerrain | nativeObsGroundZoneEligibility, false})
	b, _ = game.S1MapBldgs(w.m).Get(w.at(20, 20))
	b.Hostile, b.Ancient = true, true
	game.S1MapBldgs(w.m).Set(w.at(20, 20), b)
	w.g.SetGround(0, 0, 0, 0, "soil", "", "")
	door.next(8)
	w.do(command.Command{Kind: command.DesignateClaim, X: 20, Y: 20, X2: 20, Y2: 20})
	door.expect("hostile door claimed", wantRow{idE, nativeObsGroundTerrain | nativeObsGroundZoneEligibility, false})
}

// at is the building that has its corner on a cell.
func (w *watched) at(x, y int) entity.EntityID {
	w.Helper()
	for _, id := range game.S1MapBldgIDs(w.m) {
		if b := game.S1MapBldgs(w.m).Ref(id); b.X == x && b.Y == y {
			return id
		}
	}
	w.Fatalf("no building at %d,%d", x, y)
	return 0
}

func TestCellsUnknownAndRejectedSelectors(t *testing.T) {
	w := cellYard(t, 40, 30)
	// Non-empty selectors rejected for facets 8, 14, 90, 94.
	for _, f := range []modapi.FacetID{
		modapi.ObservationFacetAreas,
		modapi.ObservationFacetMasks,
		modapi.ObservationFacetHomeReach,
		modapi.ObservationFacetFireCells,
	} {
		all := modapi.ObservationFamilyMask(f)
		b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: f, Families: all, Selector: []byte{1}}}, 16)
		if b.Unknown[0] != all || len(b.Rows) != 0 || b.More {
			t.Fatalf("facet %d accepted non-empty selector: %+v", f, b)
		}
	}

	// Unallocated family bit stays Unknown while valid families still answer.
	const bogus = modapi.FamilyMask(1 << 60)
	for _, req := range []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetAreas, Families: cellAreaAll | bogus},
		{Facet: modapi.ObservationFacetMasks, Families: nativeObsMasksFull | bogus},
		{Facet: modapi.ObservationFacetHomeReach, Families: cellHomeReachAll | bogus},
		{Facet: modapi.ObservationFacetFireCells, Families: cellFireAll | bogus},
		{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: encodeGroundCells([2]int{5, 5}), Families: cellGroundAll | bogus},
	} {
		b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{req}, 16)
		if b.Unknown[0] != bogus {
			t.Fatalf("facet %d unknown=%x want %x", req.Facet, b.Unknown[0], bogus)
		}
	}

	// Bad selectors rejected for facet 106: empty, misaligned, out-of-bounds, duplicate, >ObservationFacilityMaxRows.
	wBig := cellYard(t, 80, 60)
	tooMany := make([]byte, 0, (modapi.ObservationFacilityMaxRows+1)*8)
	for i := range modapi.ObservationFacilityMaxRows + 1 {
		tooMany = binary.LittleEndian.AppendUint32(tooMany, uint32(i%80))
		tooMany = binary.LittleEndian.AppendUint32(tooMany, uint32(i/80))
	}
	for _, bad := range [][]byte{
		nil,
		{1, 2, 3},
		encodeGroundCells([2]int{80, 0}),
		encodeGroundCells([2]int{0, 60}),
		encodeGroundCells([2]int{5, 5}, [2]int{5, 5}),
		tooMany,
	} {
		b := wBig.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: bad, Families: cellGroundAll}}, 16)
		if b.Unknown[0] != cellGroundAll || len(b.Rows) != 0 || b.More {
			t.Fatalf("facet 106 accepted bad selector len=%d: %+v", len(bad), b)
		}
	}
	// A 513-cell selector is readable (<=4096) but has no notification coverage (>512).
	overAnnounce := tooMany[:513*8]
	if modapi.ObservationNotificationFamilies(modapi.ObservationFacetCurrentGroundFacts, overAnnounce) != 0 {
		t.Fatal("expected >512 cells to have no notifications")
	}
	if b := wBig.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: overAnnounce, Families: nativeObsGroundPosition}}, 1); b.Unknown[0] != 0 || len(b.Rows) != 1 || !b.More {
		t.Fatalf("513-cell selector should be readable: %+v", b)
	}
}

func TestCellsContractAndReadOnly(t *testing.T) {
	c := newColony(t, 40, 30)
	c.g.ClearPlants(0, 0, 39, 29)
	if !c.g.SetGround(0, 0, 39, 29, "soil", "", "") {
		t.Fatal("soil")
	}
	if !c.g.SetGround(15, 10, 15, 10, "rock", "granite", "steel") {
		t.Fatal("rock ore")
	}
	who := c.pawn(14, 10)
	c.g.SetWork(who, work.Mine, true)
	c.g.SetWork(who, work.PlantCut, true)
	if _, err := c.g.SpawnPlantSpecies("tree", 12, 10, plant.DefOf(plant.Tree).GrowTicks); err != nil {
		t.Fatal(err)
	}
	c.stack(item.Wood, 10, 12, 10, nil)
	c.do(command.Command{Kind: command.DesignateStockpile, X: 8, Y: 8, X2: 9, Y2: 8})
	c.do(command.Command{Kind: command.CreateArea, Name: "Work"})
	c.do(command.Command{Kind: command.PaintArea, Index: 1, X: 6, Y: 6, X2: 8, Y2: 8, Enabled: true})
	c.do(command.Command{Kind: command.DevStartFire, X: 20, Y: 10})
	// Build a pen marker inside a fenced enclosure so pens are cold when read.
	for _, at := range [][2]int{{24, 8}, {25, 8}, {26, 8}, {24, 9}, {26, 9}, {24, 10}, {25, 10}, {26, 10}} {
		if !c.g.BuildNow("fence", "wood", "south", at[0], at[1]) {
			t.Fatalf("fence %v", at)
		}
	}
	if !c.g.BuildNow("pen marker", "wood", "south", 25, 9) {
		t.Fatal("pen marker")
	}
	// Make rooms dirty AND pens cold before reading.
	if !game.S1MapRoomDirty(c.m) {
		t.Fatal("expected dirty rooms after fence build")
	}

	w := watchOver(c, cellGroups()...)
	hash := c.g.StateHash()

	// Facet 8: zone, area, and anchor rows match contract fields.
	aRows, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetAreas, Families: cellAreaAll}, 16)
	var gotZone, gotArea, gotAnchor bool
	for _, r := range aRows {
		wantFields(t, modapi.ObservationFacetAreas, r.Families, fieldsOf(t, r))
		switch {
		case r.ID == nativeFacilityAnchorID:
			gotAnchor = true
		case r.ID >= nativeFacilityAreaBase:
			gotArea = true
		default:
			gotZone = true
		}
	}
	if !gotZone || !gotArea || !gotAnchor {
		t.Fatalf("missing area row kinds: zone=%v area=%v anchor=%v", gotZone, gotArea, gotAnchor)
	}

	// Facet 14: Masks.
	mRows, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetMasks, Families: nativeObsMasksFull}, 16)
	if len(mRows) != 2 {
		t.Fatalf("expected 2 mask chunks, got %d", len(mRows))
	}
	for _, r := range mRows {
		wantFields(t, modapi.ObservationFacetMasks, r.Families, fieldsOf(t, r))
	}

	// Facet 90: HomeReach.
	hRows, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetHomeReach, Families: cellHomeReachAll}, 16)
	if len(hRows) != 1 {
		t.Fatalf("expected 1 home reach row, got %d", len(hRows))
	}
	wantFields(t, modapi.ObservationFacetHomeReach, hRows[0].Families, fieldsOf(t, hRows[0]))

	// Facet 94: FireCells.
	fRows, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetFireCells, Families: cellFireAll}, 16)
	if len(fRows) != 1 {
		t.Fatalf("expected 1 fire row, got %d", len(fRows))
	}
	wantFields(t, modapi.ObservationFacetFireCells, fRows[0].Families, fieldsOf(t, fRows[0]))

	// Facet 106: all 13 families, including non-empty WoodCutWorkers, MiningWorkers, PenProtected.
	sel := encodeGroundCells([2]int{12, 10}, [2]int{15, 10}, [2]int{25, 9})
	gRows, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: sel, Families: cellGroundAll}, 16)
	if len(gRows) != 3 {
		t.Fatalf("expected 3 ground rows, got %d", len(gRows))
	}
	for _, r := range gRows {
		wantFields(t, modapi.ObservationFacetCurrentGroundFacts, r.Families, fieldsOf(t, r))
		var fact behavior.CurrentGroundFact
		if err := cbor.Unmarshal(r.Fields, &fact); err != nil {
			t.Fatalf("unmarshal CurrentGroundFact: %v", err)
		}
		switch r.ID {
		case nativeFacilityCellID(12, 10):
			if fact.Wood.ID == 0 || !fact.WoodCutWorkers[uint64(who)] {
				t.Fatalf("expected wood and worker at 12,10: %+v", fact)
			}
		case nativeFacilityCellID(15, 10):
			if !fact.MiningSite.RockWall || fact.MiningWorkers[uint64(who)] <= 0 {
				t.Fatalf("expected mining rock and worker at 15,10: %+v", fact)
			}
		case nativeFacilityCellID(25, 9):
			if fact.PenProtected == nil || !*fact.PenProtected {
				t.Fatalf("expected PenProtected=true at 25,9: %+v", fact.PenProtected)
			}
		}
	}

	if c.g.StateHash() != hash || !game.S1MapRoomDirty(c.m) {
		t.Fatal("reading cells with dirty rooms and cold pens mutated the colony")
	}
}

func TestCellsFollowRandomTicks(t *testing.T) {
	chosen := encodeGroundCells([2]int{14, 14}, [2]int{15, 14}, [2]int{16, 14}, [2]int{14, 15})
	lanes := []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetAreas, Families: cellAreaAll},
		{Facet: modapi.ObservationFacetHomeReach, Families: cellHomeReachAll},
		{Facet: modapi.ObservationFacetFireCells, Families: cellFireAll},
		{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: chosen, Families: cellGroundDeltaBase},
		{Facet: modapi.ObservationFacetCurrentGroundFacts, Selector: encodeGroundCells([2]int{20, 20}, [2]int{21, 20}), Families: cellGroundDeltaBase | nativeObsGroundFertility},
	}
	also := func(g *game.Game, r *randx.Rand) {
		m := game.S1CurrentMap(g)
		w, h := g.Width(), g.Height()
		switch r.IntN(18) {
		case 0: // Create allowed area
			g.Enqueue(command.Command{Kind: command.CreateArea, Name: "A"})
		case 1: // Paint or rename or invert or delete an existing area
			if areas := g.Areas(); len(areas) > 0 {
				aid := int(areas[r.IntN(len(areas))].ID)
				switch r.IntN(4) {
				case 0:
					x, y := r.IntN(w-4), r.IntN(h-4)
					g.Enqueue(command.Command{Kind: command.PaintArea, Index: aid, X: x, Y: y, X2: x + 3, Y2: y + 3, Enabled: r.IntN(2) == 0})
				case 1:
					g.Enqueue(command.Command{Kind: command.RenameArea, Index: aid, Name: []string{"Alpha", "Beta", "Gamma"}[r.IntN(3)]})
				case 2:
					g.Enqueue(command.Command{Kind: command.InvertArea, Index: aid})
				case 3:
					g.Enqueue(command.Command{Kind: command.DeleteArea, Index: aid})
				}
			}
		case 2: // Paint or clear Home area (including over chosen cells and fires)
			x, y := 10+r.IntN(16), 10+r.IntN(16)
			g.Enqueue(command.Command{Kind: command.DesignateHome, X: x, Y: y, X2: x + 3, Y2: y + 3, Enabled: r.IntN(2) == 0})
		case 3: // Start fire on chosen/home neighborhood
			x, y := 12+r.IntN(12), 12+r.IntN(12)
			g.Enqueue(command.Command{Kind: command.DevStartFire, X: x, Y: y})
		case 4: // Spawn stack on a stockpile or chosen cell
			if zs := game.S1MapZones(m).Zones(); len(zs) > 0 && r.IntN(2) == 0 {
				cells := game.S1MapZones(m).Cells(zs[r.IntN(len(zs))].ID)
				if len(cells) > 0 {
					c := cells[r.IntN(len(cells))]
					_, _ = g.SpawnStack(item.Wood, 5, c[0], c[1])
				}
			} else {
				_, _ = g.SpawnStack(item.Wood, 5, 14+r.IntN(3), 14+r.IntN(2))
			}
		case 5: // Modify zone filter, priority, rename, expand, or delete
			if zs := game.S1MapZones(m).Zones(); len(zs) > 0 {
				z := zs[r.IntN(len(zs))]
				switch r.IntN(5) {
				case 0:
					g.Enqueue(command.Command{Kind: command.RenameZone, Target: uint64(z.ID), Name: []string{"S1", "S2", ""}[r.IntN(3)]})
				case 1:
					g.Enqueue(command.Command{Kind: command.SetZonePriority, Target: uint64(z.ID), Index: r.IntN(5)})
				case 2:
					g.Enqueue(command.Command{Kind: command.SetStockpileFilter, Target: uint64(z.ID), Name: "wood", Enabled: r.IntN(2) == 0})
				case 3:
					g.Enqueue(command.Command{Kind: command.ExpandZone, Target: uint64(z.ID), X: 14, Y: 14, X2: 16, Y2: 15})
				case 4:
					if len(zs) > 2 {
						g.Enqueue(command.Command{Kind: command.DeleteZone, Target: uint64(z.ID)})
					}
				}
			} else {
				g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: 14, Y: 14, X2: 16, Y2: 15})
			}
		case 6: // Toggle wall/soil near landing spot to exercise HomeReach
			lx, ly := game.S1LandingSpot(g)
			tx, ty := min(w-3, lx+3), min(h-3, ly)
			if r.IntN(2) == 0 {
				_ = g.SetGround(tx, ty, tx, ty, "rock", "granite", "")
			} else {
				_ = g.SetGround(tx, ty, tx, ty, "soil", "", "")
			}
		case 7: // Terrain or frame edit on chosen cells
			x, y := 14+r.IntN(3), 14+r.IntN(2)
			if r.IntN(2) == 0 {
				_ = g.SetGround(x, y, x, y, []string{"soil", "rich_soil", "sand"}[r.IntN(3)], "", "")
			} else {
				g.Enqueue(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.TorchLamp), Stuff: uint8(item.Wood), X: x, Y: y})
			}
		case 8: // Plant on chosen cell
			x, y := 14+r.IntN(3), 14+r.IntN(2)
			if r.IntN(2) == 0 {
				_, _ = g.SpawnPlantSpecies("berry_bush", x, y, 50)
			} else {
				g.ClearPlants(x, y, x, y)
			}
		case 9: // Outdoor cell fertility change
			x, y := 20+r.IntN(2), 20
			if r.IntN(2) == 0 {
				g.Enqueue(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.TorchLamp), Stuff: uint8(item.Wood), X: x, Y: y})
			} else {
				g.Enqueue(command.Command{Kind: command.DesignateCancel, X: x, Y: y, X2: x, Y2: y})
			}
		}
	}
	followRandomTicks(t, cellGroups, also, lanes...)
}
