// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "iter"

// RimWorld keeps its listers current at the writer (ListerThings.Add and
// Remove on Thing.SpawnSetup and DeSpawn; Verse/ListerThings.cs) and a reader
// asks the lister for the few things it needs, then reads those things one at
// a time. These are those listers and reads on the ReadView: each lister
// yields entity ids only, never values, in a deterministic order (ascending
// id unless a lister says otherwise), and a single read returns one small
// value. A caller that scans lists ids and reads the few entities it wants;
// nothing here builds a list of values.

// NeedKind names a need a colonist lister groups by.
type NeedKind uint8

const (
	NeedHunger NeedKind = iota
	NeedRest
	NeedRecreation
)

// NeedBand is where a need stands. The bands a need has are fixed by the
// core's own thresholds:
//
//	NeedHunger: BandOK Fed, BandLow Hungry, BandCritical Ravenously hungry,
//	  BandEmpty Malnourished (the settled saturation band, hysteresis
//	  included: needs.Pair.Band).
//	NeedRest: BandOK above needs.CriticalRest, BandCritical at or below it
//	  (Tired), BandEmpty at zero (Exhausted). BandLow and BandHigh are never
//	  reported.
//	NeedRecreation: BandEmpty below recreation.Starved, BandLow below
//	  recreation.Bored, BandOK up to recreation.Entertained, BandHigh from it
//	  on. BandCritical is never reported.
type NeedBand uint8

const (
	BandOK NeedBand = iota
	BandLow
	BandCritical
	BandEmpty
	BandHigh
)

// StackCategory names a kind of item stack a lister selects.
type StackCategory string

const (
	StackFood     StackCategory = "food"     // any stack with nutrition (item.Kind.IsFood)
	StackMedicine StackCategory = "medicine" // item.Kind.IsMedicine
	StackWeapon   StackCategory = "weapon"   // item.Kind.IsWeapon
	StackCorpse   StackCategory = "corpse"   // item.Kind.IsCorpse (human and animal)
	StackMeat     StackCategory = "meat"     // item.Kind.IsMeat (butchery products; also in StackFood)
)

// DesignationKind names a kind of player mark.
type DesignationKind string

const (
	// DesignateMine marks a cell to mine; the id of a cell mark is the cell
	// index y*width + x of the map.
	DesignationMine DesignationKind = "mine"
	// The following mark an entity and list its id.
	DesignationDeconstruct DesignationKind = "deconstruct" // building
	DesignationHarvest     DesignationKind = "harvest"     // plant
	DesignationCut         DesignationKind = "cut"         // plant
	DesignationHunt        DesignationKind = "hunt"        // animal
	DesignationTame        DesignationKind = "tame"        // animal
	DesignationHaul        DesignationKind = "haul"        // item stack
	DesignationSmooth      DesignationKind = "smooth"      // cell, id as DesignationMine
)

// PawnListerReadView, StructureListerReadView and StackListerReadView are
// optional facets of ReadView: the map's listers as id iterators. An unknown
// map or a view that is no longer current yields nothing. Ids are the same
// ids Pawn, Building, Item, Plant and the animal reads take.
type PawnListerReadView interface {
	// RaiderRoster are the visible raiders (standingOnly: only those on their
	// feet, as StandingRaiderIDs), in the raider index order. (Raiders and
	// RaiderIDs are the older value and slice reads.)
	RaiderRoster(mapID uint32, standingOnly bool) iter.Seq[uint64]
	// ThreatAnimals are the hostile, manhunting and active mech animals.
	ThreatAnimals(mapID uint32) iter.Seq[uint64]
	// ColonistsByNeed are the living colonists whose need is in band, in
	// roster order.
	ColonistsByNeed(mapID uint32, need NeedKind, band NeedBand) iter.Seq[uint64]
	// Downed are the living pawns on the map that are downed
	// (PawnMedical.Status "downed"; the dead are not listed), in roster order.
	Downed(mapID uint32) iter.Seq[uint64]
	// NeedsTending are the pawns the native needsTending predicate flags
	// (injured or bleeding and not dead, downed ones included), in roster
	// order; PawnBrief.NeedsTending says the same for one pawn.
	NeedsTending(mapID uint32) iter.Seq[uint64]
}

// StructureListerReadView is the building-side listers of the same family.
type StructureListerReadView interface {
	// Beds are the map's bed buildings; medical: only the medical beds.
	Beds(mapID uint32, medical bool) iter.Seq[uint64]
	// BuildingsOf are the completed buildings of the given kinds (as
	// Building.Build spells them; all when none is named), in building order.
	BuildingsOf(mapID uint32, kinds ...string) iter.Seq[uint64]
	// FrameIDs are the construction frames (blueprints under work).
	FrameIDs(mapID uint32) iter.Seq[uint64]
	// Zones are the zones of a kind ("grow", "stockpile", ...) as ZoneView.Kind
	// spells them, in zone order.
	Zones(mapID uint32, kind string) iter.Seq[uint64]
	// PenIDs are the animal pens (Pen.Marker ids), in pen order.
	PenIDs(mapID uint32) iter.Seq[uint64]
	// PenAnimals are the animals penned in pen, in animal order.
	PenAnimals(mapID uint32, pen uint64) iter.Seq[uint64]
}

// StackListerReadView is the stack and mark listers of the same family.
type StackListerReadView interface {
	// Stacks are the loose and stored item stacks of a category, in item order.
	Stacks(mapID uint32, category StackCategory) iter.Seq[uint64]
	// Designations are the marks of a kind, in id order (cell index order for
	// DesignationMine).
	Designations(mapID uint32, kind DesignationKind) iter.Seq[uint64]
}

// PawnBrief is the few facts a per-tick gate asks of a pawn, read straight
// from the stores: nothing is built for the rest of the Pawn value.
type PawnBrief struct {
	Alive, Colonist, Drafted, Breaking bool
	X, Y                               int
	// Job is the job's name as Pawn.Job and PawnFacts.Job.Kind spell them;
	// JobActive that it is a real, running job.
	Job       string
	JobActive bool
	// Status is "alive", "downed" or "dead" (PawnMedical.Status);
	// NeedsTending the native needsTending verdict.
	Status       string
	NeedsTending bool
}

// FrameState is the live native material/work state of one visible frame.
// Incoming haul amounts and footprint cells are intentionally not part of
// this store-only fact; those remain in ColonyConstructionRead.Frames.
type FrameState struct {
	ID                                    uint64
	Build, Stuff, Facing                  string
	X, Y, Need, Delivered, WorkLeft       int
	ComponentsNeeded, ComponentsDelivered int
	Rebuild                               bool
	Swaps, Replaces                       uint64
}

// EntityReadView is the single-entity reads: one small value per id. A false
// second result is an unknown map or id, or a view that is no longer
// current. PawnFacts stays for the rare deep read.
type EntityReadView interface {
	Pawn(mapID uint32, id uint64) (Pawn, bool)
	Building(mapID uint32, id uint64) (Building, bool)
	Item(mapID uint32, id uint64) (Item, bool)
	Plant(mapID uint32, id uint64) (Plant, bool)
	// FrameState exposes one roster-owned blueprint without cloning all frames.
	FrameState(mapID uint32, id uint64) (FrameState, bool)
	// PawnBrief is the slim read of one pawn (see PawnBrief).
	PawnBrief(mapID uint32, id uint64) (PawnBrief, bool)
	// HasPawn reports that pawn id is on the map's pawn roster (colonists,
	// and the raiders Pawn would show), building nothing.
	HasPawn(mapID uint32, id uint64) bool
}
