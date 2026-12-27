// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "iter"

// Design note. RimWorld invalidates derived state at the writer, not by
// polling: Thing.SpawnSetup registers the thing with the map's listers
// (map.spawnedThings, RegionListersUpdater.RegisterInRegions; Thing.cs) and
// every mutator calls MapDrawer.MapMeshDirty(cell, flags), which only ORs a
// dirty flag into the cell's 17x17 section; the consumer regenerates a
// section when its flags are set and then clears them (TryUpdateSection;
// Verse/MapDrawer.cs, josh-m/RW-Decompile). The counters here are that
// scheme with one monotonic number per store instead of flags: owners move
// them at the mutation, a consumer compares and rebuilds on a difference.
//
// StructureVersions are one map's structure counters. Each only ever grows
// and moves when what a planner builds on changes, never when nothing did, so
// a provider that cached something derived from a store may keep it while the
// counter it was built at is unchanged. They are per map and per run: compare
// them for equality with the value you stored, never across maps, saves or
// loads.
//
//   - Buildings moves whenever the stored building record is written: an
//     arrival or removal, and any change to the record's own fields. The
//     covered fields are Kind, Stuff, Facing, X, Y, Claimant, Claimant2,
//     Deconstruct, Uninstall, WorkLeft, Damage, ForPrisoners, Medical, Ruin,
//     Ancient, Hostile, OffGrid, Occupant, CasketGroup, Forbidden, Quality,
//     Tint, Plant, Growth and NoAutoRefuel. (A plant pot's Growth is written
//     as it grows, so Buildings moves while a pot grows.) Every write to
//     those fields goes through a store Set; a test replays a busy colony
//     tick by tick and fails if any record changes without the counter
//     moving. State that lives beside the record is NOT covered: bills
//     (craft), power and thermostat state, door held open or open, fuel
//     level, whether a refill is wanted, drying and trough contents, grave
//     contents, who sleeps in a bed (their own pawn state), room
//     membership, temperature and light. Read those for themselves.
//   - Frames moves whenever a blueprint or construction site is written: an
//     arrival or removal, delivered material, work left, Rebuild, Reinstall,
//     Replaces, Swaps, Tint and the other record fields; the same test
//     covers them. Fog does not move it.
//   - Items moves on an arrival, a removal or a changed record (quantity,
//     position, carrier, marks), not on spoilage or incubation.
//   - Plants move on an arrival, a removal, a harvest or cut mark and the
//     moment a plant ripens, wilts or dies; not on growth.
//   - Zones move on any zone, grow-zone or pen edit.
//   - Terrain moves with the terrain and with buildings (the native structure
//     version used by the draw and path caches).
//   - Mines move with every mine designation change; Fires with the fire layer.
//   - Fog moves when the explored area changes. The facts a provider reads
//     hide what stands in fog, so a cache of any visible set must also key on it.
type StructureVersions struct {
	Buildings, Frames, Plants, Zones, Items, Terrain, Mines, Fires, Fog uint64
}

// StructureReadView is an optional facet of ReadView.
type StructureReadView interface {
	// Structure reports mapID's counters; false for an unknown map or a
	// view that is no longer current.
	Structure(mapID uint32) (StructureVersions, bool)
}

// RaiderIndexReadView is an optional facet: the map's raider index, so a
// provider can tell whether raiders are present, and which entities they are,
// without building a Tactical snapshot.
type RaiderIndexReadView interface {
	// RaiderIDs are the entity ids the map tracks as raiders, in the core's
	// own order: every raider still on its books, standing or not, minus the
	// ones standing in unexplored fog (as Raiders hides them). Read Pawn,
	// Raiders or Tactical for what state one is in. False for an unknown map
	// or a view that is no longer current.
	RaiderIDs(mapID uint32) ([]uint64, bool)
	// StandingRaiderIDs are those of RaiderIDs the core counts as standing
	// raiders (alive, hostile, not held): the cheap "is a raid on" test,
	// without Raiders' per-raider prison and care queries.
	StandingRaiderIDs(mapID uint32) ([]uint64, bool)
}

// RaidFacts are the raid part of Tactical: the threats that belong to a raid
// group and every raid group, exactly as Tactical lists them.
type RaidFacts struct {
	Threats []TacticalThreat
	Groups  []TacticalRaidGroup
}

// RaidReadView is an optional facet: RaidFacts without Tactical's animals,
// loose weapons and fighters, so a per-tick review of a raid reads what the
// raid is and nothing more.
type RaidReadView interface {
	// Raids reports mapID's raid facts; false for an unknown map or a view
	// that is no longer current.
	Raids(mapID uint32) (RaidFacts, bool)
}

// MapSummaryReadView is an optional facet: a map summary a provider
// otherwise gets by building the full work summary.
type MapSummaryReadView interface {
	// ThreatActive is exactly MapWork(mapID).ThreatActive, without building
	// the work summary's inputs.
	ThreatActive(mapID uint32) (bool, bool)
}

// EntitySeqReadView is an optional facet for providers that scan a map's
// entities: each yields values one at a time in the order of PawnIDs,
// BuildingIDs and ItemIDs (deterministic), building a value only when the
// scan reaches it, so a scan that stops early or skips entries pays for the
// ones it reads. Every yielded value is detached (the same value Pawn,
// Building and Item return) and may be retained. An unknown map or a view
// that is no longer current yields nothing.
type EntitySeqReadView interface {
	PawnSeq(mapID uint32) iter.Seq[Pawn]
	// BuildingSeq yields the map's buildings, only those of the given kinds
	// (as Building.Kind spells them) when any are named.
	BuildingSeq(mapID uint32, kinds ...string) iter.Seq[Building]
	ItemSeq(mapID uint32) iter.Seq[Item]
}
