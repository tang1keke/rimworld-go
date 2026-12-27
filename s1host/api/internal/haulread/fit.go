// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package haulread works out stock, storage room and material demand from what
// the readers hand it. Most of it is written by portmod; the files without its
// header are not.
package haulread

import (
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
)

// zoneBase counts the room of a cell as the core does when it looks for a
// place: by kind alone. Whether two stacks merge shows only on arrival.
func zoneBase(st item.Stack, taking []zone.Zone, stackLimit int, width, height int, home []uint8, h StorageZones, _ item.MealRule) ZoneBase {
	var base ZoneBase
	for _, z := range taking {
		base.filterAccepted = true
		for _, cell := range h.Cells(z.ID) {
			x, y := cell[0], cell[1]
			c := zoneCell{zone: z.ID, priority: z.Priority, slots: z.Slots(), x: x, y: y, limit: h.Capacity(st.Kind, x, y)}
			var held haul.Cell
			var first item.Stack
			h.VisitStacks(x, y, func(current item.Stack) {
				held.Add(current.Kind == st.Kind, current.Qty)
				c.occupied++
				c.count += current.Qty
				if c.occupied == 1 {
					first = current
				}
			})
			c.room = held.Room(c.limit, c.slots)
			top := held.Room(c.limit, 0) > 0 // no free slot counted: room on a stack of the kind
			c.owner, c.reserved = h.Reserved(x, y)
			c.homeReach = ReachableAdjacent(width, height, x, y, home)
			switch {
			case c.slots > 1:
				c.accepts = top || c.occupied < c.slots && !h.Blocked(x, y, true)
			case c.occupied > 0:
				c.accepts = top && (z.Kind != zone.KindHopper || first.Qty*2 <= zone.KindHopper.StackCap(stackLimit))
			default:
				c.accepts = !h.Blocked(x, y, z.Kind.Building())
			}
			c.walkable = h.Walkable(x, y)
			base.cells = append(base.cells, c)
		}
	}
	return base
}

// MissingFrameMaterials is what a frame still lacks, per material slot.
func MissingFrameMaterials(fr construction.Frame) (out FrameMaterialNeeds) {
	if fr.Reinstall != 0 || !fr.Kind.Valid() {
		return out
	}
	if missing := fr.Need - fr.Wood; missing > 0 && construction.StuffOK(fr.Kind, fr.Stuff) {
		out[0].Material, out[0].Count = fr.Stuff, missing
	}
	if missing := fr.CompNeed - fr.Comp; missing > 0 {
		out[1].Material, out[1].Count = item.Components, missing
	}
	for i, extra := range construction.DefOf(fr.Kind).Extra {
		if missing := fr.ExtraNeed(i) - fr.ExtraGot[i]; missing > 0 {
			out[i+2].Material, out[i+2].Count = extra.Item, missing
		}
	}
	return out
}
