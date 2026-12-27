// SPDX-License-Identifier: GPL-3.0-only

package behavior

// NativeSiteGround is ONLY the four actual original Ground fields the
// existing QueryV3 building-site verification consumes. It is NOT a full
// Ground/soil/season source, placement permission, path grant or Planner
// completeness claim. The original native map probe supplies exact values.
type NativeSiteGround struct {
	Fogged, TerrainWalkable bool
	ZoneID                  uint64
	Room                    int
}

// NativeSiteGroundReadView is an optional scoped, read-only probe for the
// original verified building-site source. It avoids calculating unrelated
// GrowingSeason/Soil facts that would rebuild cold saved rooms; no forged
// partial Ground row ever becomes public. A missing source fails closed.
type NativeSiteGroundReadView interface {
	NativeSiteGround(mapID uint32, x, y int) (NativeSiteGround, bool)
	// NativeGroundFirstLooseItem is the EXACT item id a native Prioritize
	// OrderEquip/OrderHaul at X,Y will choose (ground.First). An empty
	// authoritative cell returns id=0, ok=true; a foreign, stale or
	// out-of-bounds map returns ok=false. It does not create a job or
	// grant manual/actor authority.
	NativeGroundFirstLooseItem(mapID uint32, x, y int) (id uint64, ok bool)
}

// StackFirstLooseFact is the exact coordinate order target at the physical
// cell of a selected visible loose stack. A carried/hidden/missing stack
// is unavailable, not a witnessed empty ground cell.
type StackFirstLooseFact struct {
	Stack, FirstLoose uint64
	Known             bool
}

// StackFirstLooseProbe batches the existing original first-loose ground
// rule for selected stack identities, without a second full source.
type StackFirstLooseProbe interface {
	StackFirstLoose(mapID uint32, stacks []uint64) ([]StackFirstLooseFact, bool)
}
