// SPDX-License-Identifier: GPL-3.0-only

package behavior

// PlacementRelation names the actual native frame's primary in-place
// swap or replacement target. A known zero is not an unknown relation.
// It does not authorize a command or waive any of the placement rules.
type PlacementRelation struct{ SwapID, ReplaceID uint64 }
type PlacementRelationProbe interface {
	PlacementRelation(mapID uint32, build, stuff, facing string, x, y int) (PlacementRelation, bool)
}
