// SPDX-License-Identifier: GPL-3.0-only

package modapi

import "rimworld-go/internal/domain/building/construction"

// StaticBuildingFootprint uses the original immutable Native definition,
// including its rotated interaction spot. No Game, placement test, path
// result or building existence is implied. Consumers must join the actual
// observed building identity, geometry and exact current source.
func StaticBuildingFootprint(build, facing string, x, y int) (Footprint, bool) {
	k, ok := construction.Parse(build)
	f, valid := FacingID(facing)
	if !ok || !valid {
		return Footprint{}, false
	}
	cells, spot, has := construction.Footprint(k, construction.Facing(f), x, y)
	out := Footprint{HasSpot: has, Spot: Cell{X: spot[0], Y: spot[1]}, Cells: make([]Cell, len(cells))}
	for i, c := range cells {
		out.Cells[i] = Cell{X: c[0], Y: c[1]}
	}
	return out, true
}

// StaticBuildingFloorBarrier is the Native prohibition on laying a floor
// after a solid object or its construction frame already occupies the cell.
// It is used only to order the existing accepted blueprint parts.
func StaticBuildingFloorBarrier(build string) bool {
	kind, known := construction.Parse(build)
	return known && kind.FloorBarrier()
}

// StaticBuildingLayer identifies the immutable Native construction layer.
// Same-tile floor, foundation, conduit and object plans have independent
// placement ownership; this metadata never grants a build command.
func StaticBuildingLayer(build string) (uint8, bool) {
	kind, ok := construction.Parse(build)
	if !ok {
		return 0, false
	}
	return uint8(construction.DefOf(kind).Layer), true
}
