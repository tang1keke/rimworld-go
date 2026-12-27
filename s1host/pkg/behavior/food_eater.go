// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// FoodEaterReadView exposes exactly the living non-animal IDs counted by the
// native FoodReserve.Eaters denominator. Its list is colony-wide; mapID
// validates the selected observation scope, not membership in that map.
// Callers must not mistake an unresolved location for an on-map resident.
type FoodEaterReadView interface {
	FoodEaters(mapID uint32) ([]FoodEaterFact, bool)
}

// FoodEaterFact is one authoritative needs/diet eligibility decision.
// MapPresent and Stashed independently describe physical membership; an
// absent person record, no stash and no map position are NOT map 0.
// A legacy orphan may still be counted by the native denominator.
type FoodEaterFact struct {
	ID                  uint64
	Hunger              int
	Colonist, Prisoner  bool
	MapPresent          bool
	MapID               uint32
	Stashed             bool
	StashMap            uint32
	Holder              uint64
	PersonRecordPresent bool
	PersonWhereKnown    bool
	PersonWhere         string
}
