// SPDX-License-Identifier: GPL-3.0-only

package behavior

// GroundFact is the original per-cell physical observation, not placement
// permission. Refusals are the exact native zone rule at that cell.
type GroundFact struct {
	Cell        Cell
	Ground      Ground
	Temperature int
	FirstLoose  uint64
	// Plant is the first visible native plant on this cell. Fogged cells
	// do not establish absence, even when Plant is zero.
	Plant uint64
	// Exact native placement-tree rule on the first visible plant.
	// A present false is observed non-obstruction; nil is historical
	// or unobservable ground, never evidence that a tree is absent.
	PlantBlocksPlacement                                   *bool `json:",omitempty" cbor:",omitempty"`
	GrowRefusal, StockpileRefusal, DumpRefusal, PenRefusal string
	// Selected Native work access; absent when the family was not requested.
	WorkPawns    []uint64 `json:",omitempty" cbor:",omitempty"`
	TileReserved *bool    `json:",omitempty" cbor:",omitempty"`
}

// CurrentGroundFact is the selected PF106 row. The legacy PF85 ground
// projection does not expose prospective pen protection.
type CurrentGroundFact struct {
	GroundFact
	// Exact Native pen marker or enclosed pen membership. Nil means not read.
	PenProtected *bool `json:",omitempty" cbor:",omitempty"`
	// Wood is the actual visible plant at the selected cell, or zero if absent.
	Wood           WoodCutFact
	GrowCutAllowed bool
	// Keys are currently eligible native plant-cut workers; the value
	// reports whether their actual work column is enabled at positive priority.
	WoodCutWorkers map[uint64]bool
	// Exact selected rock and current enabled, reachable native miners.
	MiningSite     MiningSiteFact
	MiningHome     [2]int
	MiningWorkers  map[uint64]int
	MiningRoof     []uint8
	MiningRoofSafe bool
}

// GroundFactsProbe returns exact requested cells in request order. All
// cells must belong to the current map observation.
type GroundFactsProbe interface {
	GroundFacts(mapID uint32, cells []Cell) ([]GroundFact, bool)
}
