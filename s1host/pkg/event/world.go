// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

// The facts of the world's own state: a store, a layer or a roster changed,
// reported at the write that changed it. Each family is one plain value type
// holding its kind in Verb, so a column of one family holds every kind of it.
const (
	KindObservationChanged    Kind = "observation.changed"
	KindPawnDespawned         Kind = "pawn.despawned"
	KindPawnDowned            Kind = "pawn.downed"
	KindPawnPackChanged       Kind = "pawn.pack_changed"
	KindPawnBodyHealthChanged Kind = "pawn.body_health_changed"
	KindPawnCapacityChanged   Kind = "pawn.capacity_changed"
	KindNeedBandChanged       Kind = "need.band_changed"
	KindJobEnded              Kind = "job.ended"
	KindBuildingAdded         Kind = "building.added"
	KindBuildingRemoved       Kind = "building.removed"
	KindBuildingChanged       Kind = "building.changed"
	KindFrameAdded            Kind = "frame.added"
	KindFrameRemoved          Kind = "frame.removed"
	KindFrameChanged          Kind = "frame.changed"
	KindItemAdded             Kind = "item.added"
	KindItemRemoved           Kind = "item.removed"
	KindItemChanged           Kind = "item.changed"
	KindPlantAdded            Kind = "plant.added"
	KindPlantRemoved          Kind = "plant.removed"
	KindPlantChanged          Kind = "plant.changed"
	KindZoneAdded             Kind = "zone.added"
	KindZoneRemoved           Kind = "zone.removed"
	KindZoneChanged           Kind = "zone.changed"
	KindDesignationAdded      Kind = "designation.added"
	KindDesignationRemoved    Kind = "designation.removed"
	KindFireStarted           Kind = "fire.started"
	KindFireExtinguished      Kind = "fire.extinguished"
	KindRaidersArrived        Kind = "raiders.arrived"
	KindRaidersFled           Kind = "raiders.fled"
	KindRaidersLeft           Kind = "raiders.left"
	KindRaidGroupStarted      Kind = "raid.group_started"
	KindRaidGroupEnded        Kind = "raid.group_ended"
)

func validWorldKind(kind Kind) bool {
	switch kind {
	case KindObservationChanged, KindPawnDespawned, KindPawnDowned, KindPawnPackChanged, KindPawnBodyHealthChanged, KindPawnCapacityChanged, KindNeedBandChanged, KindJobEnded,
		KindBuildingAdded, KindBuildingRemoved, KindBuildingChanged,
		KindFrameAdded, KindFrameRemoved, KindFrameChanged,
		KindItemAdded, KindItemRemoved, KindItemChanged,
		KindPlantAdded, KindPlantRemoved, KindPlantChanged,
		KindZoneAdded, KindZoneRemoved, KindZoneChanged,
		KindDesignationAdded, KindDesignationRemoved,
		KindFireStarted, KindFireExtinguished,
		KindRaidersArrived, KindRaidersFled, KindRaidersLeft,
		KindRaidGroupStarted, KindRaidGroupEnded:
		return true
	}
	return false
}

// ObservationChange identifies the actual public row/families written by
// Native. ID zero means continuity for those families was fenced without
// enumerable changed IDs. This is invalidation, not a value or a receipt.
type ObservationChange struct {
	Facet    uint32
	ID       uint64
	Families uint64
}

// ObservationChanged is one map's compacted invalidations in the existing
// fact drain. Every row is produced by the same writer that owns its Native
// observation journal. Repeated writes coalesce; semantic facts retain
// their independent order and meaning.
type ObservationChanged struct {
	Metadata Meta
	Changes  []ObservationChange
}

func (ObservationChanged) Kind() Kind   { return KindObservationChanged }
func (e ObservationChanged) Meta() Meta { return e.Metadata }

// PawnLife is a pawn leaving the map's records (KindPawnDespawned) or going
// down (KindPawnDowned), or its ordered pack entries actually changing
// (KindPawnPackChanged), or an actual body-owned health/capacity family changing.
type PawnLife struct {
	Metadata Meta
	Verb     Kind
	PawnID   uint64
}

func (e PawnLife) Kind() Kind { return e.Verb }
func (e PawnLife) Meta() Meta { return e.Metadata }

// NeedBandChanged is a pawn's need ("hunger", "rest", "recreation") entering Band from From
// (0 fine, 1 low, 2 critical; hunger up to 4 starving).
type NeedBandChanged struct {
	Metadata Meta
	PawnID   uint64
	Need     string
	Band     uint8
	From     uint8
}

func (NeedBandChanged) Kind() Kind   { return KindNeedBandChanged }
func (e NeedBandChanged) Meta() Meta { return e.Metadata }

// JobEnded is a pawn's real job ending (done, failed or dropped); Idle: it has
// no job now, as opposed to the next one starting at once.
type JobEnded struct {
	Metadata Meta
	PawnID   uint64
	Job      string
	Idle     bool
}

func (JobEnded) Kind() Kind   { return KindJobEnded }
func (e JobEnded) Meta() Meta { return e.Metadata }

// ItemUnchangedFacts is positive evidence about one physical stack event.
// Zero (including old recordings and a Touch without a previous value)
// means no exclusion has been established. These are inputs of the native
// storage and facility owners, not a claim that an entire facility is current.
type ItemUnchangedFacts uint8

const (
	ItemStockpileSlotsUnchanged ItemUnchangedFacts = 1 << iota
	ItemFuelInputsUnchanged
	ItemTroughInputsUnchanged
	ItemGraveInputsUnchanged
	ItemBillDomainEmpty
	// A pure physical capacity change can move occupied cells without
	// changing aggregate occupied slots. Other legacy stock-event wakes
	// are not asserted; typed position and ground inputs remain separate.
	ItemCapacityWakeOnly
)

// ItemMutation records actual stack input changes at the owning write.
// Zero-valued cells mean no loose stack on that side of the transition.
// Nil mutation metadata is an older or unknown event and is not narrowed.
type ItemMutationFields uint8

const (
	ItemMutationPosition ItemMutationFields = 1 << iota
	ItemMutationStorage
	ItemMutationDesignation
	ItemMutationCapacity
	ItemMutationGround
	ItemMutationMembership
	ItemMutationStock
	ItemMutationUrgent
)

type ItemMutation struct {
	Fields     ItemMutationFields
	BeforeCell uint64 `json:",omitempty" cbor:",omitempty"`
	AfterCell  uint64 `json:",omitempty" cbor:",omitempty"`
	// PhysicalOnly distinguishes actual additional physical-input notifications
	// from quantity/kind/lifecycle notifications in the original event stream.
	PhysicalOnly bool `json:",omitempty" cbor:",omitempty"`
}

// Thing is a building, frame, item stack or plant (Verb says which and what
// happened to it) of type What at the cell X, Y. A change is a stored field
// that matters to a reader (kind, quantity, growth stage), not every write.
type Thing struct {
	Metadata Meta
	Verb     Kind
	ID       uint64
	What     string
	X, Y     int
	// PlantSiteUnchanged is a positive fact from a by-value plant replacement.
	// False includes unknown prior values, arrivals, removals and site changes.
	PlantSiteUnchanged bool
	ItemUnchanged      ItemUnchangedFacts
	ItemMutation       *ItemMutation
}

func (e Thing) Kind() Kind { return e.Verb }
func (e Thing) Meta() Meta { return e.Metadata }

// Fire is a fire lit (KindFireStarted) or gone out (KindFireExtinguished) on X, Y.
type Fire struct {
	Metadata Meta
	Verb     Kind
	X, Y     int
}

func (e Fire) Kind() Kind { return e.Verb }
func (e Fire) Meta() Meta { return e.Metadata }

// Zone is a zone added, removed or changed (settings or size); What is its kind.
type Zone struct {
	Metadata Meta
	Verb     Kind
	ZoneID   uint64
	What     string
}

func (e Zone) Kind() Kind { return e.Verb }
func (e Zone) Meta() Meta { return e.Metadata }

// Designation is a player's mark put on (KindDesignationAdded) or taken off
// (KindDesignationRemoved) TargetID: What is "mine" or "smooth" (the target is
// the cell index y*width+x, X, Y its cell), "deconstruct" (a building),
// "harvest" or "cut" (a plant), "hunt" or "tame" (an animal) or "haul" (an
// item stack).
type Designation struct {
	Metadata Meta
	Verb     Kind
	TargetID uint64
	What     string
	X, Y     int
}

func (e Designation) Kind() Kind { return e.Verb }
func (e Designation) Meta() Meta { return e.Metadata }

// Raiders is a raider joining the map's roster of raiders, prisoners and
// visitors (KindRaidersArrived), turning to flee (KindRaidersFled) or leaving
// the roster (KindRaidersLeft: gone home, died and was removed, recruited).
type Raiders struct {
	Metadata Meta
	Verb     Kind
	RaiderID uint64
}

func (e Raiders) Kind() Kind { return e.Verb }
func (e Raiders) Meta() Meta { return e.Metadata }

// RaidGroup is a raid lord's lifecycle: a group with active raiders
// started or the group was resolved. GroupID is the 1-based group index
// within its map, as in the combat journal; Size is its spawned size.
type RaidGroup struct {
	Metadata Meta
	Verb     Kind
	GroupID  uint64
	Plan     string
	Size     int
	Faction  int
}

func (e RaidGroup) Kind() Kind { return e.Verb }
func (e RaidGroup) Meta() Meta { return e.Metadata }

// IsFact reports a state or calendar transition emitted at its source.
// A semantic fact is delivered within its tick, never saved as a provider's
// deferred event; higher-level notifications keep their separate contracts.
func IsFact(kind Kind) bool {
	switch kind {
	case KindPawnSpawned, KindPawnDied, KindPawnDownedByRaid, KindDamageResolved, KindAnimalThreatChanged, KindPawnMentalThreatChanged, KindJobStarted, KindJobCompleted, KindJobFailed, KindBuildingConstructed, KindBuildingDestroyed, KindRelationshipChanged, KindFactionGoodwillChanged, KindItemProduced, KindItemConsumed, KindItemStored,
		KindResearchCompleted, KindIncidentStarted, KindIncidentResolved, KindCaravanJourney, KindCaravanEntered, KindCaravanLeft,
		KindNewDay, KindNewQuadrum, KindNewYear:
		return true
	}
	return validWorldKind(kind)
}
