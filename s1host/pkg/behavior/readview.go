// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// MapInfo is the small, value-only description of an open map.
type MapInfo struct {
	ID            uint32
	Tile          int
	Kind, Biome   string
	Width, Height int
	// Residents counts map-owned non-raider pawn records, including dead
	// and prisoner records; it is independent of the alive colony census.
	Residents int
	Threat    bool
}

// ReadView is the provider's short-lived observation of native state.
// A provider can ask for optional domain readers with a type assertion
// (PawnReadView, BuildingReadView, ColonyReadView, and so on).
// Returned slices, maps and nested values belong to the caller. Retained
// views become invalid after a tick, map change, or authoritative mutation.
//
// Item and visitor reads remain on this contract for existing providers.
// New domain-specific consumers should depend on the narrow readers below.
type ReadView interface {
	Tick() uint64
	MapIDs() []uint32
	Map(id uint32) (MapInfo, bool)
	Probe() Probe
	ItemIDs(mapID uint32) []uint64
	Item(mapID uint32, id uint64) (Item, bool)
	VisitGroups(mapID uint32) []VisitGroup
}

// PawnReadView reads native pawns scoped to a map.
type PawnReadView interface {
	PawnIDs(mapID uint32) []uint64
	Pawn(mapID uint32, id uint64) (Pawn, bool)
}

// BuildingReadView reads native buildings scoped to a map.
type BuildingReadView interface {
	BuildingIDs(mapID uint32) []uint64
	Building(mapID uint32, id uint64) (Building, bool)
}

// ItemReadView reads native items scoped to a map.
type ItemReadView interface {
	ItemIDs(mapID uint32) []uint64
	Item(mapID uint32, id uint64) (Item, bool)
}

// VisitReadView reads visitors on the given map.
type VisitReadView interface {
	VisitGroups(mapID uint32) []VisitGroup
}

// ColonyReadView reads colony-wide, non-entity facts.
type ColonyReadView interface {
	Calendar() Calendar
	Wealth() int
	Seed() uint64
	// Colonists counts living non-prisoner colony members, deduplicated
	// across on-map and world-map records.
	Colonists() int
	ApparelPolicies() []ApparelPolicy
}

// WorldReadView reads pawns and expeditions outside the active map.
type WorldReadView interface {
	WorldPawns() []WorldPawn
	Expeditions() Expeditions
}

// EntityBatchReadView resolves multiple IDs with one native map selection per
// call. Results follow input order and omit IDs absent from that map.
// Every returned entity is detached, including nested mutable values.
type EntityBatchReadView interface {
	Pawns(mapID uint32, ids []uint64) []Pawn
	Buildings(mapID uint32, ids []uint64) []Building
	Items(mapID uint32, ids []uint64) []Item
}
