package modapi

import (
	"testing"

	"rimworld-go/internal/domain/combat/cover"
)

func TestTacticalCivilianWorkCellClear(t *testing.T) {
	const n = 64
	cells := TacticalCellPlanes{Flags: make([]byte, n*n), CoverKind: make([]byte, n*n)}
	animal := TacticalThreat{ID: 1, Kind: "animal", X: 40, Y: 40, Target: 7}
	if TacticalCivilianWorkCellClear(animal, cells, n, n, 25, 25, nil) {
		t.Fatal("diagonal inside native release accepted")
	}
	if TacticalCivilianWorkCellClear(animal, cells, n, n, 24, 40, nil) ||
		!TacticalCivilianWorkCellClear(animal, cells, n, n, 23, 40, nil) {
		t.Fatal("wrong animal release boundary")
	}
	pawn := animal
	pawn.Kind = "pawn"
	if TacticalCivilianWorkCellClear(pawn, cells, n, n, 22, 40, nil) ||
		!TacticalCivilianWorkCellClear(pawn, cells, n, n, 21, 40, nil) {
		t.Fatal("wrong hostile pawn release boundary")
	}
	i := 40*n + 37
	cells.CoverKind[i] = uint8(cover.Wall)
	if TacticalCivilianWorkCellClear(animal, cells, n, n, 35, 40, nil) {
		t.Fatal("directly targeting animal triggers flight through wall")
	}
	animal.Target = 0
	if TacticalCivilianWorkCellClear(animal, cells, n, n, 35, 40, nil) {
		t.Fatal("wall-class column without exact wall proof accepted")
	}
	wall := func(x, y int) bool { return x == 37 && y == 40 }
	if !TacticalCivilianWorkCellClear(animal, cells, n, n, 35, 40, wall) {
		t.Fatal("known solid occlusion refused")
	}
	cells.CoverKind[i] = uint8(cover.Door)
	if TacticalCivilianWorkCellClear(animal, cells, n, n, 35, 40, nil) {
		t.Fatal("door falsely treated as permanent blocker")
	}
	cells.CoverKind[i] = uint8(cover.Wall)
	cells.Flags[i] = 2
	if TacticalCivilianWorkCellClear(animal, cells, n, n, 35, 40, wall) {
		t.Fatal("hidden blocker accepted")
	}
}
