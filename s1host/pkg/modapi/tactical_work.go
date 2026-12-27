// SPDX-License-Identifier: GPL-3.0-only
package modapi

import (
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/combat/weapon"
)

const (
	guardFleeRelease   = 16
	guardRaiderRelease = 18
)

// TacticalCivilianWorkCellHardBlocked identifies a positive guard refusal
// that cannot be resolved by line occlusion. Unknown threat identities or
// geometry are not evidence for moving a candidate band. A false result is
// never an admission; the complete current-cell clearance is still required.
func TacticalCivilianWorkCellHardBlocked(t TacticalThreat, x, y int) bool {
	if t.ID == 0 || t.X < 0 || t.Y < 0 || x < 0 || y < 0 {
		return false
	}
	switch t.Kind {
	case "animal":
		return t.Target != 0 && weapon.Distance(x, y, t.X, t.Y) <= guardFleeRelease
	case "pawn":
		return weapon.Distance(x, y, t.X, t.Y) <= guardRaiderRelease
	}
	return false
}

// TacticalCivilianWorkCellClear is a conservative current-cell clearance
// check, not a path or future survival guarantee. Use the original guard
// release reach (including the equality case for opportunistic foes).
// A directly targeted animal can cause native flight through a wall.
// Only witnessed solid public rock/walls can establish occlusion for an
// untargeted animal; doors, fog and other cover are not proof.
func TacticalCivilianWorkCellClear(t TacticalThreat, cells TacticalCellPlanes, width, height, x, y int, solidWall func(x, y int) bool) bool {
	if width <= 0 || height <= 0 || x < 0 || y < 0 || x >= width || y >= height ||
		t.X < 0 || t.Y < 0 || t.X >= width || t.Y >= height || t.ID == 0 {
		return false
	}
	animalReach, pawnReach := guardFleeRelease, guardRaiderRelease
	var reach int
	switch t.Kind {
	case "animal":
		reach = animalReach
	case "pawn":
		reach = pawnReach
	default:
		return false
	}
	if weapon.Distance(x, y, t.X, t.Y) > reach {
		return true
	}
	if TacticalCivilianWorkCellHardBlocked(t, x, y) || len(cells.Flags) != width*height || len(cells.CoverKind) != width*height {
		return false
	}
	return !clearLine(x, y, t.X, t.Y, func(bx, by int) bool {
		i := by*width + bx
		if cells.Flags[i]&2 != 0 {
			return false
		}
		k := cover.Kind(cells.CoverKind[i])
		// The cover Wall class also includes columns, which live Sight
		// does not necessarily block. Require exact building identity.
		return k == cover.Rock || k == cover.Wall && solidWall != nil && solidWall(bx, by)
	})
}

func clearLine(ax, ay, bx, by int, blocks func(x, y int) bool) bool {
	dx, dy := bx-ax, by-ay
	sx, sy := 1, 1
	if dx < 0 {
		dx, sx = -dx, -1
	}
	if dy < 0 {
		dy, sy = -dy, -1
	}
	err := dx - dy
	x, y := ax, ay
	for {
		if x == bx && y == by {
			return true
		}
		if !(x == ax && y == ay) && blocks(x, y) {
			return false
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
	}
}
