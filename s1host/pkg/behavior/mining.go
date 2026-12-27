// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// MiningCellProjection is the native, row-major map fact needed to reason
// about mining around one cell. RoofFlags preserves the complete roof.Cell
// bitset; the named flags make the support and roof state explicit.
// ClaimOwner is the current native tile reservation owner (zero if free).
type MiningCellProjection struct {
	Ore        uint8 // geology.Ore on this cell; zero means no ore
	RoofFlags  uint8
	Roofed     bool
	Supported  bool
	Built      bool
	Planned    bool
	Natural    bool
	Thick      bool
	Claimed    bool
	ClaimOwner uint64
	// Designated is the current native Mine command mark on this tile,
	// independent of its ore contents and worker tile reservation.
	Designated bool
}

// MiningPawnAccess contains native destination-area and reachability masks
// for one pawn. Both masks are row-major and have Width*Height entries;
// 1 means true. Allowed uses areaAllows (including its adjacent-cell rule
// for non-walkable work targets), while Reachable uses reachable.
type MiningPawnAccess struct {
	Pawn        uint64
	Allowed     []uint8
	Reachable   []uint8
	YieldPermil int
	OreYields   []MiningPawnOreYield
}

// MiningOreYield is the native ore amount per tile before and after
// the storyteller difficulty scale, prior to the miner's skill multiplier.
type MiningOreYield struct {
	Ore, Item              string
	BaseCount, ScaledCount int
}

// MiningPawnOreYield is what that miner actually drops from one ore tile,
// including the live skill and body capacities and native integer rounding.
type MiningPawnOreYield struct {
	Ore   string
	Count int
}

// MiningMaterialDemand is the outstanding quantity of one native item kind.
type MiningMaterialDemand struct {
	Material   string
	Count      int
	Primary    int // main construction stuff
	Components int // component requirement
	Extra      int // additional definition materials
}

// MiningMaterialStock is the unreserved quantity of one physical item kind
// reachable from the native home anchor.
type MiningMaterialStock struct {
	Material string
	Free     int
}

// MiningProjection is a detached, read-only view of the native map facts
// used by mining consumers. It does not select miners, deposits, or targets.
type MiningProjection struct {
	Width         int
	Height        int
	HomeX         int
	HomeY         int
	HomeDistances []int
	HomeReachable []uint8
	Cells         []MiningCellProjection
	OreYields     []MiningOreYield
	PawnAccess    []MiningPawnAccess
	FreeStock     []MiningMaterialStock
	FrameDemand   []MiningMaterialDemand
}
