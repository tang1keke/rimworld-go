// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "testing"

func TestTacticalProbeReadsNativeValueFacts(t *testing.T) {
	probe := TacticalProbe{
		Width:  2,
		Height: 1,
		Cells: []TacticalCell{
			{X: 0, Y: 0, Walkable: true, Roofed: true, Fire: 2, CoverKind: 3},
			{X: 1, Y: 0, Fogged: true},
		},
		Pawns: []TacticalPawnProbe{{
			Pawn:      7,
			Area:      []bool{true, false},
			Reachable: []bool{true, true},
			Sight:     []bool{true, false},
			Cover:     []uint16{0, 550},
		}},
		Reservations: []TacticalReservation{
			{Owner: 7, Target: 40, Count: 3},
			{Owner: 9, Target: 40, Count: 4},
			{Owner: 9, Target: 41},
			{Owner: 9, Tile: true, X: 1, Y: 0},
		},
		Power: []TacticalPowerState{{Building: 12, Powered: true}},
	}

	cell, ok := probe.CellAt(0, 0)
	if !ok || !cell.Walkable || !cell.Roofed || cell.Fire != 2 || cell.CoverKind != 3 {
		t.Fatalf("CellAt(0,0) = %+v, %v", cell, ok)
	}
	if _, ok := probe.CellAt(2, 0); ok {
		t.Fatal("CellAt accepted an out-of-bounds cell")
	}
	pawnCell, ok := probe.PawnCellAt(7, 1, 0)
	if !ok || pawnCell.InArea || !pawnCell.Reachable || pawnCell.LineOfSight || pawnCell.Cover != 550 {
		t.Fatalf("PawnCellAt(7,1,0) = %+v, %v", pawnCell, ok)
	}
	if owner, ok := probe.EntityOwner(40); !ok || owner != 7 {
		t.Fatalf("EntityOwner(40) = %d, %v; want lowest count owner 7", owner, ok)
	}
	if owner, ok := probe.EntityOwner(41); !ok || owner != 9 {
		t.Fatalf("EntityOwner(41) = %d, %v; want whole owner 9", owner, ok)
	}
	if owner, ok := probe.TileOwner(1, 0); !ok || owner != 9 {
		t.Fatalf("TileOwner(1,0) = %d, %v; want 9", owner, ok)
	}
	if got := probe.FreeFor(7, 40, 10); got != 6 {
		t.Fatalf("FreeFor(owner 7, target 40, total 10) = %d, want 6", got)
	}
	if got := probe.FreeFor(9, 40, 10); got != 7 {
		t.Fatalf("FreeFor(owner 9, target 40, total 10) = %d, want 7", got)
	}
	if got := probe.FreeFor(0, 40, 10); got != 3 {
		t.Fatalf("FreeFor(owner 0, target 40, total 10) = %d, want 3", got)
	}
	if got := probe.FreeFor(7, 41, 10); got != 0 {
		t.Fatalf("FreeFor against a whole claim = %d, want 0", got)
	}
	if !probe.BuildingPowered(12) || probe.BuildingPowered(13) {
		t.Fatal("BuildingPowered did not preserve the native building state")
	}
}

func TestTacticalSnapshotsCloneAllOwnedSlices(t *testing.T) {
	tactical := Tactical{
		Fighters:   []TacticalFighter{{ID: 1}},
		Threats:    []TacticalThreat{{ID: 2}},
		RaidGroups: []TacticalRaidGroup{{ID: 3}},
		Weapons:    []TacticalWeapon{{ID: 4}},
	}
	tacticalCopy := tactical.Clone()
	tacticalCopy.Fighters[0].ID = 10
	tacticalCopy.Threats[0].ID = 20
	tacticalCopy.RaidGroups[0].ID = 30
	tacticalCopy.Weapons[0].ID = 40
	if tactical.Fighters[0].ID != 1 || tactical.Threats[0].ID != 2 || tactical.RaidGroups[0].ID != 3 || tactical.Weapons[0].ID != 4 {
		t.Fatal("Tactical.Clone shared a mutable backing array")
	}

	probe := TacticalProbe{
		Cells:        []TacticalCell{{X: 0, Y: 0}},
		Pawns:        []TacticalPawnProbe{{Pawn: 1, Area: []bool{true}, Reachable: []bool{true}, Sight: []bool{true}, Cover: []uint16{100}}},
		Reservations: []TacticalReservation{{Owner: 1, Target: 2}},
		Power:        []TacticalPowerState{{Building: 3, Powered: true}},
	}
	probeCopy := probe.Clone()
	probeCopy.Cells[0].X = 9
	probeCopy.Pawns[0].Area[0] = false
	probeCopy.Pawns[0].Reachable[0] = false
	probeCopy.Pawns[0].Sight[0] = false
	probeCopy.Pawns[0].Cover[0] = 900
	probeCopy.Reservations[0].Owner = 9
	probeCopy.Power[0].Powered = false
	if probe.Cells[0].X != 0 || !probe.Pawns[0].Area[0] || !probe.Pawns[0].Reachable[0] || !probe.Pawns[0].Sight[0] || probe.Pawns[0].Cover[0] != 100 || probe.Reservations[0].Owner != 1 || !probe.Power[0].Powered {
		t.Fatal("TacticalProbe.Clone shared mutable backing arrays")
	}
}
