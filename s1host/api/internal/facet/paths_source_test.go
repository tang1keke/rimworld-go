// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/roof"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func pathsYard(t *testing.T, w, h int) *watched {
	t.Helper()
	c := newColony(t, w, h)
	c.g.ClearPlants(0, 0, w-1, h-1)
	if !c.g.SetGround(0, 0, w-1, h-1, "soil", "", "") {
		t.Fatal("soil")
	}
	return watchOver(c, pathGroups()...)
}

func encodeOpinionPairs(pairs ...[2]uint64) []byte {
	var b []byte
	for _, p := range pairs {
		b = binary.LittleEndian.AppendUint64(b, p[0])
		b = binary.LittleEndian.AppendUint64(b, p[1])
	}
	return b
}

func encodePathRequests(reach uint32, withReach bool, reqs ...behavior.PawnPathRequest) []byte {
	var b []byte
	if withReach {
		b = binary.LittleEndian.AppendUint32(b, reach)
	}
	for _, r := range reqs {
		b = binary.LittleEndian.AppendUint64(b, r.Pawn)
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Destination.X))
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Destination.Y))
	}
	return b
}

func encodeExitSelection(t *testing.T, sel behavior.ExitAccessSelection) []byte {
	t.Helper()
	mode, err := cbor.CanonicalEncOptions().EncMode()
	if err != nil {
		t.Fatal(err)
	}
	b, err := mode.Marshal(sel)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func pathsMineCellID(w, x, y int) entity.EntityID {
	return entity.EntityID(uint64(y*w+x) + 1)
}

func TestTacticalCellsFamiliesFollowTheirCauses(t *testing.T) {
	w := pathsYard(t, 32, 32)
	// Build a room completely inside chunk 2 (x=16..31, y=0..15).
	for y := 4; y <= 8; y++ {
		for x := 20; x <= 24; x++ {
			if x != 20 && x != 24 && y != 4 && y != 8 {
				continue
			}
			kind := "wall"
			if x == 20 && y == 6 {
				kind = "door"
			}
			if !w.g.BuildNow(kind, "wood", "south", x, y) {
				t.Fatalf("build %s at %d,%d", kind, x, y)
			}
		}
	}
	var doorID uint64
	for _, b := range w.g.World().Buildings {
		if b.X == 20 && b.Y == 6 {
			doorID = uint64(b.ID)
		}
	}
	if doorID == 0 {
		t.Fatal("missing door")
	}
	w.g.Step(1)

	deltaMask := nativeObsTacticalBounds | nativeObsTacticalTerrain | nativeObsTacticalRoof | nativeObsTacticalFire | nativeObsTacticalRoom
	cells := w.scope(modapi.ObservationFacetTacticalCells, deltaMask)
	cells.expect("nothing changed")

	// 1. Fire in chunk 1 (x=4, y=4).
	w.do(command.Command{Kind: command.DevStartFire, X: 4, Y: 4})
	got := cells.expect("fire started", wantRow{1, nativeObsTacticalFire, false})
	wantFields(t, modapi.ObservationFacetTacticalCells, nativeObsTacticalFire, got[0])

	// 2. Plan roof in chunk 2 (x=21..23, y=5..7).
	w.do(command.Command{Kind: command.DesignateRoof, X: 21, Y: 5, X2: 23, Y2: 7})
	got = cells.expect("roof planned", wantRow{2, nativeObsTacticalRoof, false})
	wantFields(t, modapi.ObservationFacetTacticalCells, nativeObsTacticalRoof, got[0])

	// 3. Build roof -> updates both Roof (Built flag) and Terrain (Flags.Roofed bit).
	w.g.RoofRooms()
	got = cells.expect("roof built", wantRow{2, nativeObsTacticalTerrain | nativeObsTacticalRoof, false})
	wantFields(t, modapi.ObservationFacetTacticalCells, nativeObsTacticalTerrain|nativeObsTacticalRoof, got[0])

	// 4. Forbid door at (20,6) -> door becomes unwalkable (Terrain) in chunk 2.
	w.do(command.Command{Kind: command.SetForbidden, Target: doorID, Enabled: true})
	cells.expect("door locked", wantRow{2, nativeObsTacticalTerrain, false})

	// 5. Punch wall at (20,5) -> opens room (RoomWalk + Terrain + Roof).
	w.g.DamageAt(20, 5, 10000)
	rows := cells.next(16)
	if cells.over || len(rows) == 0 {
		t.Fatalf("expected wall breach delta: over=%v rows=%+v", cells.over, rows)
	}
	foundChunk2 := false
	for _, r := range rows {
		if r.ID == 2 && r.Families&(nativeObsTacticalTerrain|nativeObsTacticalRoom) == nativeObsTacticalTerrain|nativeObsTacticalRoom {
			foundChunk2 = true
		}
	}
	if !foundChunk2 {
		t.Fatalf("wall breach missing terrain|room on chunk 2: %+v", rows)
	}
	cells.agree("wall breach")

	// 6. Cover is Full-only (read anew), and shares the sight snapshot across blocks in one acquisition.
	fullRead := modapi.FacetFamilies{Facet: modapi.ObservationFacetTacticalCells, Families: deltaMask | nativeObsTacticalCover}
	b1 := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{fullRead}, 16)
	if b1.WriterFamilies != deltaMask || b1.FullOnlyFamilies != nativeObsTacticalCover || b1.Unknown[0] != 0 {
		t.Fatalf("tactical cells split: %+v", b1)
	}
	w.stack(item.ChunkOf(geology.Granite), 1, 2, 2, nil)
	end := w.e.BeginAcquisition()
	b2 := w.e.ChangesSince(0, b1.Epoch, b1.To, []modapi.FacetFamilies{fullRead}, 16)
	end()
	if b2.From != 0 || len(b2.Rows) != 4 {
		t.Fatalf("cover read should recompute full: %+v", b2)
	}
	f := fieldsOf(t, b2.Rows[0])
	plane := f["Cells.CoverKind"].([]byte)
	if plane[2*16+2] != uint8(cover.Chunk) {
		t.Fatalf("chunk cover missing at (2,2): got %d", plane[2*16+2])
	}

	// A roof plan that comes and goes, in the block of cell 5,5.
	for _, when := range []string{"plan", "no plan", "plan again"} {
		game.S1MapRoofs(w.m)[5*32+5] ^= roof.NoAuto
		cells.expect(when, wantRow{1, nativeObsTacticalRoof, false})
	}

	// A wall holds roofs before its rooms are built, and reading builds none.
	if !w.g.BuildNow("wall", "wood", "south", 8, 24) {
		t.Fatal("wall")
	}
	built := cells.expect("wall", wantRow{3, nativeObsTacticalTerrain | nativeObsTacticalRoof, false})
	if roofs := built[0]["Cells.Roof"].([]byte); roof.Cell(roofs[8*16+8])&roof.Supported == 0 || !game.S1MapRoomDirty(w.m) {
		t.Fatal("the wall holds nothing, or the read built the rooms")
	}
	game.S1EnsureRooms(w.g)
	cells.expect("rooms built")

	// 7. Fog change on a landed colony updates Terrain and Room.
	fw := watchOver(landed(t, 11), pathGroups()...)
	fcells := fw.scope(modapi.ObservationFacetTacticalCells, deltaMask)
	fcells.expect("landed quiet")
	var wallX, wallY int
	foundFog := false
	for y := 2; y < fw.g.Height()-2 && !foundFog; y++ {
		for x := 2; x < fw.g.Width()-2 && !foundFog; x++ {
			if fw.g.Fogged(x, y) || fw.g.TerrainAt(x, y) != "rock" {
				continue
			}
			for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
				if fw.g.Fogged(x+d[0], y+d[1]) {
					wallX, wallY, foundFog = x, y, true
					break
				}
			}
		}
	}
	if !foundFog {
		t.Fatal("no fog wall on landed map")
	}
	fw.g.SetGround(wallX, wallY, wallX, wallY, "soil", "", "")
	frows := fcells.next(64)
	if fcells.over || len(frows) == 0 {
		t.Fatalf("fog reveal missing delta: over=%v rows=%+v", fcells.over, frows)
	}
	sawTerrain := false
	for _, r := range frows {
		if r.Families&nativeObsTacticalTerrain != 0 {
			sawTerrain = true
		}
	}
	if !sawTerrain {
		t.Fatalf("fog reveal did not mark terrain: %+v", frows)
	}
	fcells.agree("fog reveal")
}

func TestMiningSitesFamiliesFollowTheirCauses(t *testing.T) {
	w := watchOver(landed(t, 7), pathGroups()...)
	gw, gh := w.g.Width(), w.g.Height()
	w.g.ClearPlants(0, 0, gw-1, gh-1)
	if !w.g.SetGround(0, 0, gw-1, gh-1, "soil", "", "") {
		t.Fatal("soil")
	}
	hx, hy := game.S1Home(w.g)
	nearX, nearY := hx+4, hy
	oreX, oreY := hx+5, hy
	farX, farY := hx+30, hy
	if farX >= gw-2 {
		farX = hx - 30
	}
	if !w.g.SetGround(nearX, nearY, nearX, nearY, "rock", "granite", "") ||
		!w.g.SetGround(oreX, oreY, oreX, oreY, "rock", "slate", "steel") ||
		!w.g.SetGround(farX, farY, farX, farY, "rock", "marble", "gold") {
		t.Fatal("rocks")
	}
	// Ensure no fog over our placed cells.
	w.g.Step(1)

	deltaMask := nativeResourceMineRows | nativeResourceMineAnchor | nativeResourceMineOre
	global := w.scope(modapi.ObservationFacetMiningSites, deltaMask)
	rad10 := w.lane(modapi.FacetFamilies{
		Facet:    modapi.ObservationFacetMiningSites,
		Families: deltaMask,
		Selector: binary.LittleEndian.AppendUint32(nil, 10),
	})
	rad20 := w.lane(modapi.FacetFamilies{
		Facet:    modapi.ObservationFacetMiningSites,
		Families: nativeResourceMinePosition | nativeResourceMineYield | nativeResourceMineAnchor,
		Selector: binary.LittleEndian.AppendUint32(nil, 20),
	})
	nearID := pathsMineCellID(gw, nearX, nearY)
	oreID := pathsMineCellID(gw, oreX, oreY)
	farID := pathsMineCellID(gw, farX, farY)

	global.expect("quiet start")
	rad10.expect("quiet rad10")
	rad20.expect("quiet rad20")

	// 1. Mine designation on near rock marks site_designation on both global and rad10.
	w.do(command.Command{Kind: command.DesignateMine, X: nearX, Y: nearY, X2: nearX, Y2: nearY, Enabled: true})
	global.expect("near mine mark", wantRow{nearID, nativeResourceMineDesignation, false})
	rad10.expect("near mine mark rad10", wantRow{nearID, nativeResourceMineDesignation, false})
	rad20.expect("rad20 does not watch designation")

	// 2. Tile reservation on near rock marks site_designation only on that cell.
	pawn := game.S1MapPawnIDs(w.m)[0]
	if !game.S1MapReserve(w.m).TryTile(pawn, nearX, nearY) {
		t.Fatal("tile reserve refused")
	}
	got := global.expect("tile reserved", wantRow{nearID, nativeResourceMineDesignation, false})
	if got[0]["Rows.ClaimOwner"] != uint64(pawn) {
		t.Fatalf("claim owner %v want %d", got[0]["Rows.ClaimOwner"], pawn)
	}
	rad10.expect("tile reserved rad10", wantRow{nearID, nativeResourceMineDesignation, false})
	game.S1MapReserve(w.m).ReleaseTile(nearX, nearY)
	global.expect("tile released", wantRow{nearID, nativeResourceMineDesignation, false})
	rad10.expect("tile released rad10", wantRow{nearID, nativeResourceMineDesignation, false})

	// 3. Stone change (granite -> slate) on near rock marks site_rock | site_yield.
	if !w.g.SetGround(nearX, nearY, nearX, nearY, "rock", "slate", "") {
		t.Fatal("set slate")
	}
	global.expect("stone changed", wantRow{nearID, nativeResourceMineRock | nativeResourceMineYield, false})
	rad10.expect("stone changed rad10", wantRow{nearID, nativeResourceMineRock | nativeResourceMineYield, false})
	rad20.expect("stone changed rad20", wantRow{nearID, nativeResourceMineYield, false})

	// 4. Remove-roof plan over ore cell flips NoAuto (RoofFlags) without bumping roofx.ver or structVer.
	w.do(command.Command{Kind: command.DesignateRemoveRoof, X: oreX, Y: oreY, X2: oreX, Y2: oreY})
	global.expect("roof on ore", wantRow{oreID, nativeResourceMineRock, false})
	rad10.expect("roof on ore rad10", wantRow{oreID, nativeResourceMineRock, false})

	// 5. Blocking walkable tile changes HomeDistance (site_access).
	game.S1MapGrid(w.m).SetWalkable(hx+3, hy, false)
	grows := global.next(16)
	if global.over || len(grows) == 0 {
		t.Fatalf("grid block should emit access delta: over=%v rows=%+v", global.over, grows)
	}
	sawNearAccess := false
	for _, r := range grows {
		if r.ID == uint64(nearID) && r.Families == nativeResourceMineAccess {
			sawNearAccess = true
		}
	}
	if !sawNearAccess {
		t.Fatalf("near rock missing site_access delta: %+v", grows)
	}
	global.agree("grid block")
	rad10.next(16)
	rad10.agree("grid block rad10")
	game.S1MapGrid(w.m).SetWalkable(hx+3, hy, true)
	global.next(16)
	rad10.next(16)

	// 6. Outside far ore: marking enters rad10 & rad20 with a single Delta row (NOT starting over!).
	w.do(command.Command{Kind: command.DesignateMine, X: farX, Y: farY, X2: farX, Y2: farY, Enabled: true})
	global.expect("far marked global", wantRow{farID, nativeResourceMineDesignation, false})
	rad10.expect("far enters rad10", wantRow{farID, nativeResourceMineRows, false})
	rad20.expect("far enters rad20 without asking designation", wantRow{farID, nativeResourceMinePosition | nativeResourceMineYield, false})

	// Unmarking far ore removes it from rad10 & rad20 with a tombstone (global keeps it as ore).
	w.do(command.Command{Kind: command.Undesignate, Order: command.OrderMine, X: farX, Y: farY, X2: farX, Y2: farY})
	global.expect("far unmarked global", wantRow{farID, nativeResourceMineDesignation, false})
	rad10.expect("far leaves rad10", wantRow{farID, nativeResourceMineRows, true})
	rad20.expect("far leaves rad20", wantRow{farID, nativeResourceMinePosition | nativeResourceMineYield, true})

	// Changing far ore while unmarked does NOT wake rad10 or rad20.
	if !w.g.SetGround(farX, farY, farX, farY, "rock", "marble", "plasteel") {
		t.Fatal("far ore change")
	}
	global.expect("far ore changed global", wantRow{farID, nativeResourceMineRock | nativeResourceMineYield, false})
	rad10.expect("far unmarked quiet on rad10")
	rad20.expect("far unmarked quiet on rad20")

	// 7. Removing near rock (after unmarking it) emits a tombstone on both global and rad10.
	w.do(command.Command{Kind: command.Undesignate, Order: command.OrderMine, X: nearX, Y: nearY, X2: nearX, Y2: nearY})
	global.expect("unmark near", wantRow{nearID, nativeResourceMineDesignation, false})
	rad10.expect("unmark near rad10", wantRow{nearID, nativeResourceMineDesignation, false})
	if !w.g.SetGround(nearX, nearY, nearX, nearY, "soil", "", "") {
		t.Fatal("remove near")
	}
	global.expect("near gone", wantRow{nearID, nativeResourceMineRows, true}, wantRow{oreID, nativeResourceMineAccess, false})
	rad10.expect("near gone rad10", wantRow{nearID, nativeResourceMineRows, true}, wantRow{oreID, nativeResourceMineAccess, false})
	rad20.expect("near gone rad20", wantRow{nearID, nativeResourceMinePosition | nativeResourceMineYield, true})

	// 8. Difficulty change marks OreYields on row ^0.
	w.do(command.Command{Kind: command.SetDifficulty, Name: "grim"})
	global.expect("difficulty changed ore yields", wantRow{entity.EntityID(nativeResourceAuxID), nativeResourceMineOre, false})
	rad10.expect("difficulty changed ore yields rad10", wantRow{entity.EntityID(nativeResourceAuxID), nativeResourceMineOre, false})

	// 9. Moving home (via claiming a bed at a new spot) marks Anchor on global and restarts radius scopes!
	bx, by := hx+2, hy+2
	if !w.g.BuildNow("bed", "wood", "south", bx, by) {
		t.Fatal("bed")
	}
	var bedID entity.EntityID
	for _, b := range w.g.World().Buildings {
		if b.X == bx && b.Y == by {
			bedID = b.ID
		}
	}
	if bedID == 0 {
		t.Fatal("missing bed")
	}
	w.do(command.Command{Kind: command.AssignBedOwner, Target: uint64(bedID), Pawn: uint64(pawn)})
	grows = global.next(16)
	if global.over {
		t.Fatal("global mining should not start over on home move")
	}
	sawAnchor := false
	for _, r := range grows {
		if r.ID == nativeResourceAuxID && r.Families&nativeResourceMineAnchor != 0 {
			sawAnchor = true
		}
	}
	if !sawAnchor {
		t.Fatalf("missing anchor delta on home move: %+v", grows)
	}
	global.agree("home moved global")
	rad10.next(16)
	if !rad10.over {
		t.Fatal("radius 10 scope did not restart on home move")
	}
	rad10.agree("home moved rad10")
	rad20.next(16)
	if !rad20.over {
		t.Fatal("radius 20 scope did not restart on home move")
	}
	rad20.agree("home moved rad20")

	// The way home is worked out for those who ask for it later, and only for them.
	late := watchOver(landed(t, 7), pathGroups()...)
	lw := late.g.Width()
	late.g.ClearPlants(0, 0, lw-1, late.g.Height()-1)
	late.g.SetGround(0, 0, lw-1, late.g.Height()-1, "soil", "", "")
	lx, ly := game.S1Home(late.g)
	late.g.SetGround(lx+4, ly, lx+4, ly, "rock", "granite", "steel")
	late.g.SetGround(lx-4, ly, lx-4, ly, "rock", "granite", "")
	late.g.Step(1)
	oneID := pathsMineCellID(lw, lx+4, ly)
	early := late.scope(modapi.ObservationFacetMiningSites, nativeResourceMineRock|nativeResourceMineDesignation)
	access := late.scope(modapi.ObservationFacetMiningSites, nativeResourceMineRock|nativeResourceMineAccess)
	game.S1MapRoofs(late.m)[ly*lw+lx+4] ^= roof.NoAuto
	early.expect("roof plan", wantRow{oneID, nativeResourceMineRock, false})
	access.expect("roof plan", wantRow{oneID, nativeResourceMineRock, false})

	// More claims than the core remembers.
	digger := game.S1MapPawnIDs(late.m)[0]
	game.S1MapReserve(late.m).TryTile(digger, lx+4, ly)
	for range 600 {
		game.S1MapReserve(late.m).TryTile(digger, 1, 1)
		game.S1MapReserve(late.m).ReleaseTile(1, 1)
	}
	early.expect("claim long ago", wantRow{oneID, nativeResourceMineDesignation, false})

	// 10. Workers is Full-only (not in Delta).
	workerRead := modapi.FacetFamilies{Facet: modapi.ObservationFacetMiningSites, Families: deltaMask | nativeResourceMineWorkers}
	wb := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{workerRead}, 64)
	if wb.WriterFamilies != deltaMask || wb.FullOnlyFamilies != nativeResourceMineWorkers || wb.Unknown[0] != 0 {
		t.Fatalf("mining split: %+v", wb)
	}
}

func TestExitAccessSelectionDeltaAndRouteFull(t *testing.T) {
	w := pathsYard(t, 24, 20)
	ada := w.pawn(6, 6)
	sel := encodeExitSelection(t, behavior.ExitAccessSelection{
		Requests: []behavior.PawnPathRequest{{Pawn: uint64(ada), Destination: behavior.Cell{X: 12, Y: 6}}},
	})
	selOnly := modapi.FacetFamilies{Facet: modapi.ObservationFacetExitAccess, Families: nativeObsExitSelection, Selector: sel}
	b1 := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{selOnly}, 8)
	if b1.WriterFamilies != nativeObsExitSelection || b1.FullOnlyFamilies != 0 || b1.Unknown[0] != 0 || len(b1.Rows) != 1 {
		t.Fatalf("exit selection first: %+v", b1)
	}
	b2 := w.e.ChangesSince(0, b1.Epoch, b1.To, []modapi.FacetFamilies{selOnly}, 8)
	if b2.From != b1.To || b2.To != b1.To || len(b2.Rows) != 0 {
		t.Fatalf("exit selection continuation: %+v", b2)
	}

	allMask := nativeObsExitSelection | nativeObsExitRoute | nativeObsExitObstruction
	allRead := modapi.FacetFamilies{Facet: modapi.ObservationFacetExitAccess, Families: allMask, Selector: sel}
	a1 := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{allRead}, 8)
	if a1.WriterFamilies != nativeObsExitSelection || a1.FullOnlyFamilies != nativeObsExitRoute|nativeObsExitObstruction || a1.Unknown[0] != 0 || len(a1.Rows) != 1 {
		t.Fatalf("exit full split: %+v", a1)
	}
	a2 := w.e.ChangesSince(0, a1.Epoch, a1.To, []modapi.FacetFamilies{allRead}, 8)
	if a2.From != 0 || len(a2.Rows) != 1 {
		t.Fatalf("exit full should recompute: %+v", a2)
	}
}

func TestPathsUnknownAndInvalidSelectors(t *testing.T) {
	w := pathsYard(t, 24, 20)
	ada := w.pawn(6, 6)
	bo := w.pawn(8, 6)
	validExit := encodeExitSelection(t, behavior.ExitAccessSelection{
		Requests: []behavior.PawnPathRequest{{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 6}}},
	})

	// Unknown family bits stay unknown for every facet.
	validFor := []struct {
		facet    modapi.FacetID
		selector []byte
		badBit   modapi.FamilyMask
	}{
		{modapi.ObservationFacetTacticalCells, nil, 1 << 6},
		{modapi.ObservationFacetMiningSites, nil, 1 << 8},
		{modapi.ObservationFacetMiningSites, binary.LittleEndian.AppendUint32(nil, 10), 1 << 8},
		{modapi.ObservationFacetPawnOpinions, encodeOpinionPairs([2]uint64{uint64(ada), uint64(bo)}), 1 << 2},
		{modapi.ObservationFacetPawnPaths, encodePathRequests(0, false, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 6}}), 1 << 4},
		{modapi.ObservationFacetProspectivePawnPaths, encodePathRequests(8, true, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 6}}), 1 << 5},
		{modapi.ObservationFacetExitAccess, validExit, 1 << 3},
	}
	for _, tc := range validFor {
		all := modapi.ObservationFamilyMask(tc.facet)
		b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: tc.facet, Families: all | tc.badBit, Selector: tc.selector}}, 16)
		if b.Unknown[0] != tc.badBit {
			t.Fatalf("facet %d unknown=%b want %b", tc.facet, b.Unknown[0], tc.badBit)
		}
	}

	// Build 33-entry selectors to test max-32 limits.
	var pairs33 [][2]uint64
	var reqs33 []behavior.PawnPathRequest
	for i := range 33 {
		pairs33 = append(pairs33, [2]uint64{uint64(ada), uint64(100 + i)})
		reqs33 = append(reqs33, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: i % 20, Y: i / 20}})
	}

	// Rejected selectors return the full asked mask as Unknown and zero rows.
	rejected := []struct {
		name     string
		facet    modapi.FacetID
		selector []byte
	}{
		{"tactical_cells non-empty", modapi.ObservationFacetTacticalCells, []byte{1}},
		{"mining len 1", modapi.ObservationFacetMiningSites, []byte{1}},
		{"mining len 3", modapi.ObservationFacetMiningSites, []byte{1, 2, 3}},
		{"mining len 5", modapi.ObservationFacetMiningSites, []byte{1, 2, 3, 4, 5}},
		{"opinions empty", modapi.ObservationFacetPawnOpinions, nil},
		{"opinions short", modapi.ObservationFacetPawnOpinions, []byte{1, 2, 3}},
		{"opinions zero pawn", modapi.ObservationFacetPawnOpinions, encodeOpinionPairs([2]uint64{0, uint64(bo)})},
		{"opinions zero other", modapi.ObservationFacetPawnOpinions, encodeOpinionPairs([2]uint64{uint64(ada), 0})},
		{"opinions self pair", modapi.ObservationFacetPawnOpinions, encodeOpinionPairs([2]uint64{uint64(ada), uint64(ada)})},
		{"opinions duplicate", modapi.ObservationFacetPawnOpinions, encodeOpinionPairs([2]uint64{uint64(ada), uint64(bo)}, [2]uint64{uint64(ada), uint64(bo)})},
		{"opinions >32", modapi.ObservationFacetPawnOpinions, encodeOpinionPairs(pairs33...)},
		{"paths empty", modapi.ObservationFacetPawnPaths, nil},
		{"paths short", modapi.ObservationFacetPawnPaths, []byte{1, 2, 3}},
		{"paths zero pawn", modapi.ObservationFacetPawnPaths, encodePathRequests(0, false, behavior.PawnPathRequest{Pawn: 0, Destination: behavior.Cell{X: 1, Y: 1}})},
		{"paths duplicate", modapi.ObservationFacetPawnPaths, encodePathRequests(0, false, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 1, Y: 1}}, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 1, Y: 1}})},
		{"paths out of bounds", modapi.ObservationFacetPawnPaths, encodePathRequests(0, false, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 24, Y: 1}})},
		{"paths >32", modapi.ObservationFacetPawnPaths, encodePathRequests(0, false, reqs33...)},
		{"prospective empty", modapi.ObservationFacetProspectivePawnPaths, nil},
		{"prospective reach 0", modapi.ObservationFacetProspectivePawnPaths, encodePathRequests(0, true, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 1, Y: 1}})},
		{"prospective reach 33", modapi.ObservationFacetProspectivePawnPaths, encodePathRequests(33, true, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 1, Y: 1}})},
		{"prospective out of bounds", modapi.ObservationFacetProspectivePawnPaths, encodePathRequests(8, true, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 1, Y: 20}})},
		{"prospective >32", modapi.ObservationFacetProspectivePawnPaths, encodePathRequests(8, true, reqs33...)},
		{"exit empty", modapi.ObservationFacetExitAccess, nil},
		{"exit invalid cbor", modapi.ObservationFacetExitAccess, []byte{0xff, 0xff}},
		{"exit empty requests", modapi.ObservationFacetExitAccess, encodeExitSelection(t, behavior.ExitAccessSelection{})},
		{"exit out of bounds", modapi.ObservationFacetExitAccess, encodeExitSelection(t, behavior.ExitAccessSelection{Requests: []behavior.PawnPathRequest{{Pawn: uint64(ada), Destination: behavior.Cell{X: 99, Y: 0}}}})},
	}
	for _, tc := range rejected {
		all := modapi.ObservationFamilyMask(tc.facet)
		b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: tc.facet, Families: all, Selector: tc.selector}}, 16)
		if b.Unknown[0] != all || len(b.Rows) != 0 {
			t.Errorf("%s: unknown=%b want %b rows=%d", tc.name, b.Unknown[0], all, len(b.Rows))
		}
	}

	// Facet 101: missing/dead endpoint echoes Selection and marks Opinion Unknown;
	// Opinion-only emits 0 rows and marks Opinion Unknown.
	sel := encodeOpinionPairs([2]uint64{uint64(ada), uint64(bo)}, [2]uint64{uint64(ada), ^uint64(0)})
	mask := nativeObsPawnOpinionSelection | nativeObsPawnOpinionValue
	p1 := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetPawnOpinions, Families: mask, Selector: sel}}, 1)
	if !p1.More || p1.Unknown[0] != 0 || len(p1.Rows) != 1 || p1.Rows[0].ID != 1 || p1.Rows[0].Families != mask {
		t.Fatalf("valid opinion row: %+v", p1)
	}
	p2 := w.e.ChangesSince(0, p1.Epoch, p1.To, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetPawnOpinions, Families: mask, Selector: sel}}, 1)
	if p2.From != p1.To || p2.More || p2.Unknown[0] != nativeObsPawnOpinionValue || len(p2.Rows) != 1 || p2.Rows[0].ID != 2 || p2.Rows[0].Families != nativeObsPawnOpinionSelection {
		t.Fatalf("missing opinion row: %+v", p2)
	}
	opOnly := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetPawnOpinions, Families: nativeObsPawnOpinionValue, Selector: sel[16:]}}, 1)
	if opOnly.More || len(opOnly.Rows) != 0 || opOnly.Unknown[0] != nativeObsPawnOpinionValue {
		t.Fatalf("opinion-only absent: %+v", opOnly)
	}
	v, _ := game.S1Vital(w.g).Get(bo)
	v.Status = health.Dead
	game.S1Vital(w.g).Set(bo, v)
	deadOp := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetPawnOpinions, Families: nativeObsPawnOpinionValue, Selector: sel[:16]}}, 1)
	if len(deadOp.Rows) != 0 || deadOp.Unknown[0] != nativeObsPawnOpinionValue {
		t.Fatalf("dead pawn opinion should be unknown: %+v", deadOp)
	}
}

func TestPathsRowsFillTheContract(t *testing.T) {
	w := pathsYard(t, 24, 20)
	if !w.g.SetGround(12, 10, 12, 10, "rock", "granite", "") {
		t.Fatal("rock")
	}
	ada := w.pawn(6, 6)
	bo := w.pawn(8, 6)
	w.g.DevAddOpinionMemory(ada, bo, "insulted")
	exitSel := encodeExitSelection(t, behavior.ExitAccessSelection{
		Requests: []behavior.PawnPathRequest{{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 6}}},
	})
	pathSel := encodePathRequests(0, false, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 6}})
	prospSel := encodePathRequests(10, true, behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 6}})
	opinionSel := encodeOpinionPairs([2]uint64{uint64(ada), uint64(bo)})

	check := func(facet modapi.FacetID, sel []byte, rowID uint64, mask modapi.FamilyMask) {
		t.Helper()
		b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: facet, Families: mask, Selector: sel}}, 64)
		if b.Unknown[0] != 0 {
			t.Fatalf("facet %d unknown %b", facet, b.Unknown[0])
		}
		for _, r := range b.Rows {
			if r.ID == rowID {
				wantFields(t, facet, mask, fieldsOf(t, r))
				return
			}
		}
		t.Fatalf("facet %d row %d not found in %d rows", facet, rowID, len(b.Rows))
	}

	check(modapi.ObservationFacetTacticalCells, nil, 1, modapi.ObservationFamilyMask(modapi.ObservationFacetTacticalCells))
	check(modapi.ObservationFacetMiningSites, nil, uint64(pathsMineCellID(24, 12, 10)), nativeResourceMineRows)
	check(modapi.ObservationFacetMiningSites, nil, nativeResourceAuxID, nativeResourceMineAux)
	check(modapi.ObservationFacetPawnOpinions, opinionSel, 1, modapi.ObservationFamilyMask(modapi.ObservationFacetPawnOpinions))
	check(modapi.ObservationFacetPawnPaths, pathSel, 1, modapi.ObservationFamilyMask(modapi.ObservationFacetPawnPaths))
	check(modapi.ObservationFacetProspectivePawnPaths, prospSel, 1, modapi.ObservationFamilyMask(modapi.ObservationFacetProspectivePawnPaths))
	check(modapi.ObservationFacetExitAccess, exitSel, 1, modapi.ObservationFamilyMask(modapi.ObservationFacetExitAccess))
}

func TestPathsReadsArePureWithDirtyRoomsAndAskedTwice(t *testing.T) {
	w := pathsYard(t, 32, 24)
	if !w.g.SetGround(12, 10, 12, 10, "rock", "granite", "steel") {
		t.Fatal("rock")
	}
	ada := w.pawn(6, 10)
	bo := w.pawn(7, 10)
	w.g.DevAddOpinionMemory(ada, bo, "insulted")
	w.stack(item.ChunkOf(geology.Granite), 1, 9, 10, nil)
	if !game.S1MapReserve(w.m).TryTile(ada, 12, 10) {
		t.Fatal("reserve tile")
	}
	// Enclose a room leaving roomDirty == true.
	for y := 6; y <= 10; y++ {
		for x := 16; x <= 20; x++ {
			if x != 16 && x != 20 && y != 6 && y != 10 {
				continue
			}
			kind := "wall"
			if x == 16 && y == 8 {
				kind = "door"
			}
			if !w.g.BuildNow(kind, "wood", "south", x, y) {
				t.Fatalf("build %s", kind)
			}
		}
	}
	var wallID uint64
	for _, bid := range game.S1MapBldgIDs(w.m) {
		b, ok := game.S1MapBldgs(w.m).Get(bid)
		if !ok {
			continue
		}
		if b.X == 16 && b.Y == 7 {
			wallID = uint64(bid)
		}
		if b.X == 16 && b.Y == 8 {
			w.do(command.Command{Kind: command.SetForbidden, Target: uint64(bid), Enabled: true})
		}
	}
	if !game.S1MapRoomDirty(w.m) {
		t.Fatal("expected dirty rooms")
	}

	pathSel := encodePathRequests(0, false,
		behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 18, Y: 8}},
		behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 10}},
	)
	prospSel := encodePathRequests(12, true,
		behavior.PawnPathRequest{Pawn: uint64(ada), Destination: behavior.Cell{X: 10, Y: 10}},
	)
	exitSel := encodeExitSelection(t, behavior.ExitAccessSelection{
		Requests: []behavior.PawnPathRequest{{Pawn: uint64(ada), Destination: behavior.Cell{X: 18, Y: 8}}},
		BlockIDs: []uint64{wallID},
	})
	opinionSel := encodeOpinionPairs([2]uint64{uint64(ada), uint64(bo)})

	reads := []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetTacticalCells, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetTacticalCells)},
		{Facet: modapi.ObservationFacetMiningSites, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetMiningSites)},
		{Facet: modapi.ObservationFacetMiningSites, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetMiningSites), Selector: binary.LittleEndian.AppendUint32(nil, 10)},
		{Facet: modapi.ObservationFacetPawnOpinions, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetPawnOpinions), Selector: opinionSel},
		{Facet: modapi.ObservationFacetPawnPaths, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetPawnPaths), Selector: pathSel},
		{Facet: modapi.ObservationFacetProspectivePawnPaths, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetProspectivePawnPaths), Selector: prospSel},
		{Facet: modapi.ObservationFacetExitAccess, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetExitAccess), Selector: exitSel},
	}

	hashBefore := w.g.StateHash()
	resVerBefore := game.S1MapReserve(w.m).Ver()
	resBefore := game.S1MapReserve(w.m).Export()
	roofsBefore := slices.Clone(game.S1MapRoofs(w.m))

	readAll := func() [][]modapi.ChangeRow {
		out := make([][]modapi.ChangeRow, len(reads))
		for i, r := range reads {
			rows, _, _ := w.pages(modapi.ChangeBatch{}, r, 64)
			out[i] = rows
		}
		return out
	}
	first := readAll()
	second := readAll()

	if w.g.StateHash() != hashBefore {
		t.Fatal("reads changed StateHash")
	}
	if !game.S1MapRoomDirty(w.m) || !slices.Equal(game.S1MapRoofs(w.m), roofsBefore) {
		t.Fatal("reads committed room or roof state")
	}
	if game.S1MapReserve(w.m).Ver() != resVerBefore || !slices.Equal(game.S1MapReserve(w.m).Export(), resBefore) {
		t.Fatal("reads changed reservations")
	}
	for i := range reads {
		if len(first[i]) != len(second[i]) {
			t.Fatalf("read %d row count drifted: %d vs %d", i, len(first[i]), len(second[i]))
		}
		for j := range first[i] {
			if first[i][j].ID != second[i][j].ID || first[i][j].Families != second[i][j].Families || !bytes.Equal(first[i][j].Fields, second[i][j].Fields) {
				t.Fatalf("read %d row %d changed on second read", i, j)
			}
		}
	}
}

// TestAskingForPathsLeavesNoTrace plays two equal colonies, one of which is
// asked for ways, opinions and rock in every tick. A cache or a claim left
// behind would send somebody another way.
func TestAskingForPathsLeavesNoTrace(t *testing.T) {
	asked, alone := landed(t, 11), landed(t, 11)
	w := watchOver(asked, pathGroups()...)
	pawns := game.S1MapPawnIDs(w.m)
	x, y := game.S1LandingSpot(w.g)
	var ways []behavior.PawnPathRequest
	for i, id := range pawns {
		ways = append(ways, behavior.PawnPathRequest{Pawn: uint64(id), Destination: behavior.Cell{X: x + 6*i - 6, Y: y + 5}})
	}
	all := modapi.ObservationFamilyMask
	reads := []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetTacticalCells, Families: all(modapi.ObservationFacetTacticalCells)},
		{Facet: modapi.ObservationFacetMiningSites, Families: all(modapi.ObservationFacetMiningSites)},
		{Facet: modapi.ObservationFacetPawnPaths, Families: all(modapi.ObservationFacetPawnPaths), Selector: encodePathRequests(0, false, ways...)},
		{Facet: modapi.ObservationFacetProspectivePawnPaths, Families: all(modapi.ObservationFacetProspectivePawnPaths), Selector: encodePathRequests(12, true, ways...)},
		{Facet: modapi.ObservationFacetExitAccess, Families: all(modapi.ObservationFacetExitAccess), Selector: encodeExitSelection(t, behavior.ExitAccessSelection{Requests: ways})},
	}
	do := func(c command.Command) { asked.do(c); alone.do(c) }
	do(command.Command{Kind: command.DesignateMine, X: 0, Y: 0, X2: asked.g.Width() - 1, Y2: asked.g.Height() - 1, Enabled: true})
	for tick := range 1500 {
		if tick%100 == 50 { // rooms to be built while the next reads come
			at := x - 8 + tick/100
			for _, c := range []colony{asked, alone} {
				c.g.BuildNow("wall", "wood", "south", at, y-6)
			}
		}
		if tick%5 == 0 || tick%100 < 53 && tick%100 >= 50 {
			for _, r := range reads {
				w.pages(modapi.ChangeBatch{}, r, 128)
			}
		}
		asked.g.Step(1)
		alone.g.Step(1)
		if tick%50 == 0 && asked.g.StateHash() != alone.g.StateHash() {
			t.Fatalf("tick %d: the colony that is asked went another way", tick)
		}
	}
}

func TestPathsFollowsRandomTicks(t *testing.T) {
	tacticalDelta := nativeObsTacticalBounds | nativeObsTacticalTerrain | nativeObsTacticalRoof | nativeObsTacticalFire | nativeObsTacticalRoom
	miningDelta := nativeResourceMineRows | nativeResourceMineAnchor | nativeResourceMineOre

	also := func(g *game.Game, r *randx.Rand) {
		m := game.S1CurrentMap(g)
		w, h := g.Width(), g.Height()
		hx, hy := game.S1Home(g)
		switch r.IntN(10) {
		case 0:
			// Start a fire near home.
			x, y := max(1, min(w-2, hx+r.IntN(15)-7)), max(1, min(h-2, hy+r.IntN(15)-7))
			g.Enqueue(command.Command{Kind: command.DevStartFire, X: x, Y: y})
		case 1:
			// Plan or remove roofs near home.
			x, y := max(1, min(w-4, hx+r.IntN(15)-7)), max(1, min(h-4, hy+r.IntN(15)-7))
			kind := command.DesignateRoof
			if r.IntN(2) == 0 {
				kind = command.DesignateRemoveRoof
			}
			g.Enqueue(command.Command{Kind: kind, X: x, Y: y, X2: x + 2, Y2: y + 2})
		case 2:
			// Build roofs on supported rooms.
			g.RoofRooms()
		case 3:
			// Change a rock/ore/soil cell near or far from home.
			x, y := max(1, min(w-2, r.IntN(w))), max(1, min(h-2, r.IntN(h)))
			if r.IntN(2) == 0 {
				x, y = max(1, min(w-2, hx+r.IntN(17)-8)), max(1, min(h-2, hy+r.IntN(17)-8))
			}
			switch r.IntN(4) {
			case 0:
				g.SetGround(x, y, x, y, "rock", "granite", "")
			case 1:
				g.SetGround(x, y, x, y, "rock", "slate", "steel")
			case 2:
				g.SetGround(x, y, x, y, "rock", "marble", "gold")
			case 3:
				g.SetGround(x, y, x, y, "soil", "", "")
			}
		case 4:
			// Designate or undesignate mine marks near or far.
			x, y := max(1, min(w-2, r.IntN(w))), max(1, min(h-2, r.IntN(h)))
			if r.IntN(2) == 0 {
				g.Enqueue(command.Command{Kind: command.DesignateMine, X: x, Y: y, X2: x + 1, Y2: y + 1, Enabled: true})
			} else {
				g.Enqueue(command.Command{Kind: command.Undesignate, Order: command.OrderMine, X: x, Y: y})
			}
		case 5:
			// Toggle a tile reservation on a rock cell.
			pawns := game.S1MapPawnIDs(m)
			if len(pawns) > 0 {
				x, y := max(1, min(w-2, hx+r.IntN(17)-8)), max(1, min(h-2, hy+r.IntN(17)-8))
				if r.IntN(2) == 0 {
					game.S1MapReserve(m).TryTile(pawns[r.IntN(len(pawns))], x, y)
				} else {
					game.S1MapReserve(m).ReleaseTile(x, y)
				}
			}
		case 6:
			// Change mining difficulty (exercises OreYields on setup colony).
			presets := []string{"peaceful", "settled", "grim", "brutal"}
			g.Enqueue(command.Command{Kind: command.SetDifficulty, Name: presets[r.IntN(len(presets))]})
		case 7:
			// Assign a bed to move home (exercises Anchor and radius Binds).
			pawns := game.S1MapPawnIDs(m)
			if len(pawns) > 0 {
				x, y := max(2, min(w-3, hx+r.IntN(9)-4)), max(2, min(h-3, hy+r.IntN(9)-4))
				if g.BuildNow("bed", "wood", "south", x, y) {
					for _, bid := range game.S1MapBldgIDs(m) {
						if b, ok := game.S1MapBldgs(m).Get(bid); ok && b.X == x && b.Y == y && b.Kind == construction.Bed {
							g.Enqueue(command.Command{Kind: command.AssignBedOwner, Target: uint64(bid), Pawn: uint64(pawns[0])})
							break
						}
					}
				}
			}
		case 8:
			// Forbid or allow a door.
			for _, bid := range game.S1MapBldgIDs(m) {
				if b, ok := game.S1MapBldgs(m).Get(bid); ok && b.Kind.IsDoor() {
					g.Enqueue(command.Command{Kind: command.SetForbidden, Target: uint64(bid), Enabled: r.IntN(2) == 0})
					break
				}
			}
		case 9:
			// Enclose a small room or damage a wall near home (exercises 95 room).
			if r.IntN(3) == 0 {
				rx, ry := max(2, min(w-6, hx+r.IntN(13)-6)), max(2, min(h-6, hy+r.IntN(13)-6))
				for dy := range 3 {
					for dx := range 3 {
						if dx == 1 && dy == 1 {
							continue
						}
						kind := "wall"
						if dx == 0 && dy == 1 {
							kind = "door"
						}
						g.BuildNow(kind, "wood", "south", rx+dx, ry+dy)
					}
				}
			} else {
				x, y := max(1, min(w-2, hx+r.IntN(17)-8)), max(1, min(h-2, hy+r.IntN(17)-8))
				g.DamageAt(x, y, 500)
			}
		}
	}

	exitSel := encodeExitSelection(t, behavior.ExitAccessSelection{
		Requests: []behavior.PawnPathRequest{{Pawn: 1, Destination: behavior.Cell{X: 10, Y: 10}}},
	})
	followRandomTicks(t, pathGroups, also,
		modapi.FacetFamilies{Facet: modapi.ObservationFacetTacticalCells, Families: tacticalDelta},
		modapi.FacetFamilies{Facet: modapi.ObservationFacetMiningSites, Families: miningDelta},
		modapi.FacetFamilies{Facet: modapi.ObservationFacetMiningSites, Families: miningDelta, Selector: binary.LittleEndian.AppendUint32(nil, 16)},
		modapi.FacetFamilies{Facet: modapi.ObservationFacetExitAccess, Families: nativeObsExitSelection, Selector: exitSel},
	)
}

func TestPathsSceneAsOnTheOldCore(t *testing.T) {
	// domain/world/roof.SupportField changed from Chebyshev distance (square,
	// radius 6) in the old core to circular Euclidean distance (dx*dx+dy*dy <= 36)
	// in the new core, so roof.Supported (bit 4) differs at the corners of each
	// wall or rock's 6-tile support footprint.
	asOnTheOldCore(t, "paths", pathGroups(), [][2]string{
		// start: chunks 1, 2, 4, 5, 6 around the initial rocks and room walls.
		{
			` 95      1 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAQAAAAAAAAAAAAAAAAAAAQEAAAAAAAAAAAEBAQEBAQEBAAAAAAAAAAABAQEBAQEBAQAAAAAAAAAAAQEBAQEBAQEAAAAAAAAAAAEBAQEBAQEBAAAAAAAAAAABAQEBAQEBAQAAAAAAAAAAAQEBAQEBAQEAAAAAAAAAAAEBAQEBAQEBAAAAAAAAAAABAQEBAQEBAQAAAAAAAAAAAQEBAQEBAQEAAAAAAAAAAAEBAQEBAQEBAAAAAAAAAAABAQEBAQEBAQAAAAAAAAAAAQEBAQEBAQEA=="`,
			` 95      1 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEBAAAAAAAAAAAAAAABAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAABAQEBAQEBAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAEBAQEBAQEBAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAABAQEBAQEBAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAAAAAAAAQEBAQEA=="`,
		},
		{
			` 95      2 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAUFBQQEBAQEBAQABAQEBAQFBQUEBAQEBAQEAAQEBAQEBQUFBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQAA=="`,
			` 95      2 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEBAQEBAAAAAAAAAAABAQEBAQEBAQEBAQAAAAABAQEBAQEBAQEBAQEBAAAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAUFBQQEBAQEBAQABAQEBAQFBQUEBAQEBAQEAAQEBAQEBQUFBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEBAAAA=="`,
		},
		{
			` 95      4 Cells.Roof "AAAAAAAAAAAQEBAQEBAQEAAAAAAAAAAAAAAAAAAAEBAAAAAAAAAAAAAAAAAAABAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`,
			` 95      4 Cells.Roof "AAAAAAAAAAAAAAAAAAAQEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`,
		},
		{
			` 95      5 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAAAAQEBAQEBAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAAAAQEBAQEBAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAAAAQEBAQEBAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAAAAAAAAAAAA="`,
			` 95      5 Cells.Roof "EBAQEBAQEBAQEBAQEAAAAAAQEBAQEBAQEBAQEAAQEBAAAAAAEBAQEBAAAAAQEBAQAAAAAAAAAAAAAAAQEBAQEAAAAAAAAAAAAAAAEBAQEBAAAAAAAAAAAAAAABAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAAAAAEBAQEBAAAAAAAAAAAAAAABAQEBAQAAAAAAAAAAAAAAAQEBAQEAAAAAAAAAAAAAAAABAQEBAAAAAAAAAAAAAAAAAAEBAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`,
		},
		{
			` 95      6 Cells.Roof "EBAQEBAQEAAQEBAQEBAQABAQEBAQEBAAEBAQEBAQEAAQEBAQEBAQABAQEBAQEBAAEBAQEBAQEAAQEBAQEBAQABAQEBAQEBAAEBAQEBAQEAAQEBAQEBAQABAQEBAQEBAAEBAQEBAQEAAAAAAAAAAAAA=="`,
			` 95      6 Cells.Roof "EAAAAAAAAAAQEBAQAAAAABAQEBAQAAAAEBAQEBAQAAAQEBAQEBAAABAQEBAQEAAAEBAQEBAQEAAQEBAQEBAAABAQEBAQEAAAEBAQEBAQAAAQEBAQEAAAABAQEBAAAAAAEAAAAAAAAAAAAAAAAAAAAA=="`,
		},
		// mined cell: chunks 1, 2, 4 after mining (14,10) removes one support.
		{
			` 95      1 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAQAAAAAAAAAAAAAAAAAAAQEAAAAAAAAAAAABAQEBAQEBAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAABAQEBAQEBAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAABAQEBAQEhAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAABAQEBAQEBAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEA=="`,
			` 95      1 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAQEBAQAAAAAAAAAAAAAAAQEBAQEAAAAAAAAAAAAAAQEBAQEBAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAABAQEBAQEhAAAAAAAAAAAAAAEBAQEBAQAAAAAAAAAAAAABAQEBAQEAAAAAAAAAAAAAAQEBAQEBAAAAAAAAAAAAAAABAQEBAQAAAAAAAAAAAAAAAAEBAQEA=="`,
		},
		{
			` 95      2 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAREREQEBAQEBAQABAQEBAQEREREBAQEBAQEAAQEBAQEBERERAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQAA=="`,
			` 95      2 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEBAQEBAAAAAAAAAAABAQEBAQEBAQEBAQAAAAABAQEBAQEBAQEBAQEBAAAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAREREQEBAQEBAQABAQEBAQEREREBAQEBAQEAAQEBAQEBERERAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEBAAAA=="`,
		},
		{
			` 95      4 Cells.Roof "AAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAAAAAAAAAEBAAAAAAAAAAAAAAAAAAABAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`,
			` 95      4 Cells.Roof "AAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`,
		},
		// new wall at (7,7): chunk 1 support footprint.
		{
			` 95      1 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAQEBAQEBAQEBAQEBAQAAAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEhAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAAAAAAAAAAAAQEBAQEBAQAAAAAAAAAAAAEBAQEBAQEA=="`,
			` 95      1 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAEBAQEBAQEAAAAAAAAAAAEBAQEBAQEBAQAAAAAAAAEBAQEBAQEBAQEBAAABAAABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEhAAAAAQEBAQEBAQEBAQEBAQAAAAABAQEBAQEBAQEBAQEAAAAAAAAAAQAAAQEBAQEBAAAAAAAAAAAAAAABAQEBAQAAAAAAAAAAAAAAAAEBAQEA=="`,
		},
		// plan roof over (21..23, 9..11): chunk 2 carries circular vs square support around the room.
		{
			` 95      2 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBCRkZEQEBAQEBAQABAQEBAQkZGREBAQEBAQEAAQEBAQEJGRkRAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQAA=="`,
			` 95      2 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEBAQEBAAAAAAAAAAABAQEBAQEBAQEBAQAAAAABAQEBAQEBAQEBAQEBAAAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEBAAEBAQEBCRkZEQEBAQEBAQABAQEBAQkZGREBAQEBAQEAAQEBAQEJGRkRAQEBAQEBAAEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQEAAAEBAQEBAQEBAQEBAQEBAAAA=="`,
		},
		// fog closed: chunks 1, 2, 3, 4, 5, 6, 9 around the mountain rocks.
		{
			` 95      1 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBASEhIQEBAQEBAQEBAQEBISEhISEBAQEBAQEBAQEBISEhISEhAQEBAQEBAQEBASEhISEhIQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
			` 95      1 Cells.Roof "EBAQEBAQAAAAAAAQEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBASEhIQEBAQEBAQEBAQEBISEhISEBAQEBAQEBAQEBISEhISEhAQEBAQEBAQEBASEhISEhIQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
		},
		{
			` 95      2 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBISEhISEBAQEBAQEBAQEBISEhAQEBAQEBAQEhAQEBISEhAQEBAQEBAQEBIQEBASEhIQEBAQEBAQEBAQEBASEhIQEBAQEBAQEBAQEBAQEBIQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQAA=="`,
			` 95      2 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBISEhISEBAQEBAQEBAQEBISEhAQEBAQEBAQEhAQEBISEhAQEBAQEBAQEBIQEBASEhIQEBAQEBAQEBAQEBASEhIQEBAQEBAQEBAQEBAQEBIQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEAAQEBAQEBAQEBAQEBAQAAAAEBAQEBAQEBAQEBAQAAAAAA=="`,
		},
		{
			` 95      3 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQAAAAAAAAEBAAAAAAAAAQEAAAAAAAABAQAAAAAAAAEBAAAAAAAAAQEAAAAAAAABAQAAAAAAAAAAAAAAAAAAA="`,
			` 95      3 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEAAQEBAAABAQAAAAAAAAEAAAAAAAAAAQAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="`,
		},
		{
			` 95      4 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQABAQEBAQEBAQEBAQEBAQEAAAAAAQEBAQEBAQEBAQEBAAAAAAEhISEhIQEBAQEBAQAAAAABISEhISEBAQEBAQEBAQAAASEhISEBAQEBAQEBAQEAAAEhISEhAQEBAQEBAQEBAAABISEBAQEBAQEBAQEBAQEBASEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEhAQEBAQEBAQEA=="`,
			` 95      4 Cells.Roof "EBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEAAAAAAAEBAQEBAQEBAQEBAAAAAAABAQEBAQEBAQEBAQAAAAAAAQEBAQEBAQEBAQEBAAAAAAEhISEhIQEBAQEBAQAAAAABISEhISEBAQEBAQEAAAAAASEhISEBAQEBAQEBAAAAAAEhISEhAQEBAQEBAQAAAAABISEBAQEBAQEBAQEBAAAAASEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEhAQEBAQEBAQEA=="`,
		},
		{
			` 95      5 Cells.Roof "EBAQEBAQEBAQEBAQEBAAABAQEBAQEBAQEBAQEBAQAAAQEBAQEBAQEBAQEBAQAAAAEBAQEBAQEBAQEBAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAQEBAQEBAQEBAQAAAAAAAQEBAQEBAQEBAQEAAAAAAAEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
			` 95      5 Cells.Roof "EBAQEBAQEBAQEBAAAAAAABAQEBAQEBAQEBAAAAAAAAAQEBAQEBAQEBAAAAAAAAAAAAAAEBAQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAQEBAQAAAAAAAAAAAAAAAQEBAQEBAQEAAAAAAAAAAAEBAQEBAQEBAQEBAQEAAAABAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEA=="`,
		},
		{
			` 95      6 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEBAQAAAAAAAQEBAAAAAAABAQEAAAAAAAEBAQAAAAAAA="`,
			` 95      6 Cells.Roof "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAEBAAAAAAAAA="`,
		},
		{
			` 95      9 Cells.Roof "EBAQAAAAAAAQEBAAAAAAABAQEAAAAAAAEBAQAAAAAAAQEBAAAAAAABAQEAAAAAAAEBAQAAAAAAAQEBAAAAAAAA=="`,
			` 95      9 Cells.Roof "EBAAAAAAAAAQEAAAAAAAABAQEAAAAAAAEBAQAAAAAAAQEBAAAAAAABAQAAAAAAAAEBAAAAAAAAAQEAAAAAAAAA=="`,
		},
	})
}

var _ = roof.Supported
