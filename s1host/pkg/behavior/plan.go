// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// PlanProbe is what a build planner reads of the engine to size power,
// drills, pumps and scanners: the native functions its siting rules ran
// against, answering with the same values at the same time.
type PlanProbe interface {
	PowerPlanProbe
	// DeepOre is the deep ore deposits found, in cell order.
	DeepOre(mapID uint32) []DeepDeposit
	// PumpRadius is the dried radius in whole cells of moisture pump id now.
	PumpRadius(mapID uint32, id uint64) int
	// PumpCells is one PumpFlag set per cell, row-major.
	PumpCells(mapID uint32) []uint8
	// CombatSite freezes a 64x64 arena from (originX, originY) on the home
	// map: one bit per cell, bit x of row y, in Move (cells pawns cannot
	// stand on) and Sight (natural rock, walls and shut doors); false when
	// the origin leaves the map.
	CombatSite(mapID uint32, originX, originY int) (CombatSite, bool)
	// HasPlanet reports a world planet with the colony's tile on it.
	HasPlanet(mapID uint32) bool
}

// PowerPlanProbe isolates projected net loads and generator output.
type PowerPlanProbe interface {
	// ElectricNet is the power net a building of kind build facing facing at
	// (x, y) would join, on the map as it stands: the capacity of every
	// device on it that is on (a generator's potential output, wind and sun
	// as they are now) and the demand (consumers' draw, batteries' leak,
	// the candidate's own). False: the kind is locked, a solar flare is on,
	// or nothing connects it.
	ElectricNet(mapID uint32, build, facing string, x, y int) (ElectricNet, bool)
	// GeneratorOutput is the potential output of generator id, or when id
	// is 0 or gone of the candidate build facing facing at (x, y): Peak
	// keeps solar's and wind's clear-sky and clear-band losses, Stable is
	// what holds through the night (0 for solar and wind).
	GeneratorOutput(mapID uint32, id uint64, build, facing string, x, y int) (GeneratorOutput, bool)
	// PlannedPower sizes the net that building target (0: none) is on with
	// the parts laid at (x, y) added: false when target is on no net.
	PlannedPower(mapID uint32, target uint64, parts []PlannedPart, x, y int) (PowerBudget, bool)
}

// PumpFlag bits of PumpCells.
const (
	// PumpMoving: river water still flowing on the cell.
	PumpMoving uint8 = 1 << iota
	// PumpOcean: ocean, which a pump never dries.
	PumpOcean
	// PumpDryable: the cell's terrain is one a pump dries.
	PumpDryable
)

// PumpRadius10 is a moisture pump's full radius in tenths of a cell.
const PumpRadius10 = 69

// CombatSite is CombatSite's answer: 64 rows of 64 bits.
type CombatSite struct{ Move, Sight [64]uint64 }

// ElectricNet is ElectricNet's answer.
type ElectricNet struct{ Capacity, Demand int }

// GeneratorOutput is GeneratorOutput's answer, in W.
type GeneratorOutput struct{ Peak, Stable int }

// PlannedPart is a building a plan would lay: Build and Facing names, the
// cell offset from the plan's anchor.
type PlannedPart struct {
	Build, Facing string
	X, Y          int
}

// PowerBudget sizes one net: Load is the draw of every consumer on it that
// is on plus batteries' leak, NightLoad the same without sun lamps; Capacity
// the generators' peak and StableOutput what holds overnight; BatteryCapWh
// the storage connected to it.
type PowerBudget struct {
	Load, Capacity                        int
	NightLoad, StableOutput, BatteryCapWh int
}

// DeepDeposit is a found deep ore deposit: Left units of Ore at (X, Y).
type DeepDeposit struct {
	X, Y, Left int
	Ore        string
}
