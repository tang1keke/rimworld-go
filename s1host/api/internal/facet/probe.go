// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/api/internal/combatread"
	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/region"
	"rimworld-go/pkg/behavior"
)

// tacticalProbeHost reads the map for the tactical masks. It lives as long as
// one read: what it has worked out holds until then.
type tacticalProbeHost struct {
	g      *game.Game
	key    combatread.CellKey
	labels *[region.Layers][]int32 // each layer's component labels
	cells  *combatread.CellCache
	sight  *combatread.SightCache
}

func tacticalAccessSourceHost(g *game.Game) tacticalProbeHost {
	m := game.S1CurrentMap(g)
	grid := game.S1MapGrid(m)
	return tacticalProbeHost{g: g, key: combatread.CellKey{Map: game.S1MapId(m), Width: grid.Width(), Height: grid.Height()},
		labels: new([region.Layers][]int32), cells: new(combatread.CellCache), sight: new(combatread.SightCache)}
}

// tacticalProbeSourceHost also reads roofs and rooms, so they are brought up
// to date first: call it inside S1ReadRooms.
func tacticalProbeSourceHost(g *game.Game) tacticalProbeHost {
	game.S1EnsureRooms(g)
	return tacticalAccessSourceHost(g)
}

func (h tacticalProbeHost) snapshot() *coreview.SightSnapshot {
	return h.cells.Snapshot(h.key, func() *coreview.SightSnapshot {
		return coreview.CombatSightSnapshot(game.S1MapCombat(game.S1CurrentMap(h.g)).Sight, h.key.Width, h.key.Height)
	})
}

// Cells are the tactical cells of the map, row by row.
func (h tacticalProbeHost) Cells(w, ht int) []behavior.TacticalCell {
	return h.cells.Cells(h.key, func() []behavior.TacticalCell {
		snap, out := h.snapshot(), make([]behavior.TacticalCell, 0, w*ht)
		for i := range w * ht {
			out = append(out, h.cellAt(i%w, i/w, snap))
		}
		return out
	})
}

func (h tacticalProbeHost) packedCellsShared(w, ht int) behavior.TacticalCellPlanes {
	return h.cells.PackedShared(h.key, func() behavior.TacticalCellPlanes {
		out := behavior.NewTacticalCellPlanes(w * ht)
		out.RoomWalk = make([]byte, (w*ht+7)/8)
		coreview.SightFillCoverKinds(game.S1MapCombat(game.S1CurrentMap(h.g)).Sight, w, ht, out.CoverKind)
		for i := range w * ht {
			out.SetCell(i, h.cellGeometry(i%w, i/w, out.CoverKind[i]))
		}
		h.fillFirePlane(out.Fire, w, ht)
		return out
	})
}

func (h tacticalProbeHost) SightMasks(id entity.EntityID, x, y int) ([]bool, []uint16) {
	pool := game.S1RegionStatePaths(game.S1MapRegs(game.S1Maps(h.g)[0])).Pool()
	return h.sight.Masks(h.snapshot(), id, x, y, h.key.Width, h.key.Height, pool)
}
