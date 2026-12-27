// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package event defines the immutable semantic events emitted by the native
// simulation. Events contain stable IDs and values only; they never expose
// entity stores, pointers, or mutable game state.
package event

// Kind identifies a semantic transition in the simulation.
type Kind string

const (
	KindPawnSpawned             Kind = "pawn.spawned"
	KindPawnDied                Kind = "pawn.died"
	KindPawnTreated             Kind = "pawn.treated"
	KindPawnDownedByRaid        Kind = "pawn.downed_by_raid"
	KindDamageResolved          Kind = "damage.resolved"
	KindAnimalThreatChanged     Kind = "animal.threat_changed"
	KindAnimalCarcassCreated    Kind = "animal.carcass_created"
	KindPawnMentalThreatChanged Kind = "pawn.mental_threat_changed"
	KindJobStarted              Kind = "job.started"
	KindOrderProgress           Kind = "pawn.order_progress"
	KindOrderSupplyDelivered    Kind = "pawn.order_supply_delivered"
	KindJobCompleted            Kind = "job.completed"
	KindJobFailed               Kind = "job.failed"
	KindBuildingConstructed     Kind = "building.constructed"
	KindBuildingDestroyed       Kind = "building.destroyed"
	KindBuildingRebuildCreated  Kind = "building.rebuild_created"
	KindItemProduced            Kind = "item.produced"
	KindItemConsumed            Kind = "item.consumed"
	KindItemStored              Kind = "item.stored"
	KindResearchCompleted       Kind = "research.completed"
	KindIncidentStarted         Kind = "incident.started"
	KindIncidentResolved        Kind = "incident.resolved"
	KindRelationshipChanged     Kind = "relationship.changed"
	KindNewDay                  Kind = "calendar.new_day"
	KindNewQuadrum              Kind = "calendar.new_quadrum"
	KindNewYear                 Kind = "calendar.new_year"
	KindCaravanJourney          Kind = "caravan.journey"
	KindCaravanEntered          Kind = "caravan.entered"
	KindCaravanLeft             Kind = "caravan.left"
	KindFactionGoodwillChanged  Kind = "faction.goodwill_changed"
)

// Meta provides deterministic event ordering. Sequence is 1-based and local
// to one simulation tick; Map is zero for world-level events.
type Meta struct {
	Tick     uint64
	Sequence uint64
	Map      uint32
}

// Event is a typed semantic event with immutable metadata.
type Event interface {
	Kind() Kind
	Meta() Meta
}

// ValidKind reports whether kind is part of the stable behavior event API.
func ValidKind(kind Kind) bool {
	switch kind {
	case KindPawnSpawned, KindPawnDied, KindPawnTreated, KindPawnDownedByRaid, KindDamageResolved, KindAnimalThreatChanged, KindAnimalCarcassCreated, KindPawnMentalThreatChanged,
		KindJobStarted, KindJobCompleted, KindJobFailed, KindOrderProgress, KindOrderSupplyDelivered,
		KindBuildingConstructed, KindBuildingDestroyed, KindBuildingRebuildCreated,
		KindItemProduced, KindItemConsumed, KindItemStored, KindResearchCompleted,
		KindIncidentStarted, KindIncidentResolved, KindRelationshipChanged,
		KindNewDay, KindNewQuadrum, KindNewYear,
		KindCaravanJourney, KindCaravanEntered, KindCaravanLeft, KindFactionGoodwillChanged:
		return true
	default:
		return validWorldKind(kind)
	}
}

type PawnSpawned struct {
	Metadata Meta
	PawnID   uint64
	Name     string
	Faction  string
	X, Y     int
	Colonist bool
}

func (PawnSpawned) Kind() Kind   { return KindPawnSpawned }
func (e PawnSpawned) Meta() Meta { return e.Metadata }

type PawnDied struct {
	Metadata Meta
	PawnID   uint64
	Name     string
	Cause    string
	KillerID uint64
}

func (PawnDied) Kind() Kind   { return KindPawnDied }
func (e PawnDied) Meta() Meta { return e.Metadata }

// PawnTreatmentFacts records a completed native tend, with the actual
// treatment place captured immediately before the body's tend mutation.
// MedicalBed is zero unless the patient occupied a real medical sleeping
// cell at that instant. A later bed assignment is not evidence.
type PawnTreatmentFacts struct {
	Patient, Doctor, MedicalBed uint64
	X, Y, BedX, BedY            int
}

type PawnTreated struct {
	Metadata  Meta
	Treatment PawnTreatmentFacts
}

func (PawnTreated) Kind() Kind   { return KindPawnTreated }
func (e PawnTreated) Meta() Meta { return e.Metadata }

type PawnDownedByRaid struct {
	Metadata Meta
	PawnID   uint64
	RaiderID uint64
	X, Y     int
}

func (PawnDownedByRaid) Kind() Kind   { return KindPawnDownedByRaid }
func (e PawnDownedByRaid) Meta() Meta { return e.Metadata }

// AnimalThreatChanged reports a native wild animal acquiring, changing or
// releasing its attack target among the colony's pawns.
type AnimalThreatChanged struct {
	Metadata                           Meta
	AnimalID, PreviousTarget, TargetID uint64
}

func (AnimalThreatChanged) Kind() Kind   { return KindAnimalThreatChanged }
func (e AnimalThreatChanged) Meta() Meta { return e.Metadata }

// AnimalCarcassFacts records the native one-unit carcass creation. The
// target ID is the actual stack that received the unit (including merges).
// It is historical evidence, not an assertion of current availability.
type AnimalCarcassFacts struct {
	AnimalID, KillerID, CarcassID                uint64
	Species, MeatKind                            string
	X, Y, Quantity, YieldPermille, MeatPotential int
	Tame, Edible                                 bool
}

type AnimalCarcassCreated struct {
	Metadata Meta
	Carcass  AnimalCarcassFacts
}

func (AnimalCarcassCreated) Kind() Kind   { return KindAnimalCarcassCreated }
func (e AnimalCarcassCreated) Meta() Meta { return e.Metadata }

// PawnMentalThreatChanged is emitted by the existing native mind
// lifecycle when a public resident starts or ends a hostile break.
// TargetID is the known initial target; a berserker need not have one
// yet. An event is not a current authorization to attack that pawn.
type PawnMentalThreatChanged struct {
	Metadata         Meta
	PawnID, TargetID uint64
	Break            string
	Active           bool
}

func (PawnMentalThreatChanged) Kind() Kind   { return KindPawnMentalThreatChanged }
func (e PawnMentalThreatChanged) Meta() Meta { return e.Metadata }

type DamageResolved struct {
	Metadata   Meta
	SourceID   uint64
	TargetID   uint64
	TargetKind string
	Amount     int
	HealthLeft int
	Killed     bool
	Cause      string
}

func (DamageResolved) Kind() Kind   { return KindDamageResolved }
func (e DamageResolved) Meta() Meta { return e.Metadata }

// OrderProgressFacts is a private provider notification of a native
// tracked forced order. It reports the command identity, the actual job
// and the physical position at the owner transition, not an inferred result.
type OrderProgressFacts struct {
	Provider                                       string
	Request, Pawn, CommandTarget, Target, Dest     uint64
	Job, Source, Stage, Reason                     string
	CommandKind, CommandOrder                      uint8
	CommandX, CommandY, TX, TY, DestX, DestY, X, Y int
	PositionKnown                                  bool
	// Only OrderSupplyDelivered sets these actual physical slot facts.
	// Optional zero fields keep prior order events and saves unchanged.
	DeliveredFrame  uint64 `json:",omitempty" cbor:",omitempty"`
	DeliveredStack  uint64 `json:",omitempty" cbor:",omitempty"`
	DeliveredKind   string `json:",omitempty" cbor:",omitempty"`
	DeliveredCount  int    `json:",omitempty" cbor:",omitempty"`
	DeliveredBefore int    `json:",omitempty" cbor:",omitempty"`
	DeliveredAfter  int    `json:",omitempty" cbor:",omitempty"`
	// Set only by the actual doEat owner for a positive bound forced meal.
	ConsumedStack     uint64 `json:",omitempty" cbor:",omitempty"`
	ConsumedCount     int    `json:",omitempty" cbor:",omitempty"`
	ConsumedNutrition int    `json:",omitempty" cbor:",omitempty"`
}

type OrderProgress struct {
	Metadata Meta
	Progress OrderProgressFacts
}

func (OrderProgress) Kind() Kind   { return KindOrderProgress }
func (e OrderProgress) Meta() Meta { return e.Metadata }

// OrderSupplyDelivered is separately subscribed provider-private evidence
// of actual material received by the original clicked frame. A later
// completed haul is not equivalent: a route may have skipped that frame.
type OrderSupplyDelivered struct {
	Metadata Meta
	Progress OrderProgressFacts
}

func (OrderSupplyDelivered) Kind() Kind   { return KindOrderSupplyDelivered }
func (e OrderSupplyDelivered) Meta() Meta { return e.Metadata }

type JobStarted struct {
	Metadata Meta
	PawnID   uint64
	Job      string
	TargetID uint64
}

func (JobStarted) Kind() Kind   { return KindJobStarted }
func (e JobStarted) Meta() Meta { return e.Metadata }

type JobCompleted struct {
	Metadata Meta
	PawnID   uint64
	Job      string
	TargetID uint64
}

func (JobCompleted) Kind() Kind   { return KindJobCompleted }
func (e JobCompleted) Meta() Meta { return e.Metadata }

type JobFailed struct {
	Metadata   Meta
	PawnID     uint64
	Job        string
	TargetID   uint64
	FailReason string
}

func (JobFailed) Kind() Kind   { return KindJobFailed }
func (e JobFailed) Meta() Meta { return e.Metadata }

type BuildingConstructed struct {
	Metadata     Meta
	BuildingID   uint64
	BuildingKind string
	Stuff        string
	X, Y         int
}

func (BuildingConstructed) Kind() Kind   { return KindBuildingConstructed }
func (e BuildingConstructed) Meta() Meta { return e.Metadata }

type BuildingDestroyed struct {
	Metadata               Meta
	BuildingID             uint64
	BuildingKind, Stuff    string
	Facing, Cause          string
	KindID, FacingID       uint8
	X, Y                   int
	Hostile, Ancient, Ruin bool
	Foundation             bool
}

func (BuildingDestroyed) Kind() Kind   { return KindBuildingDestroyed }
func (e BuildingDestroyed) Meta() Meta { return e.Metadata }

type ItemProduced struct {
	Metadata             Meta
	ItemID               uint64
	ItemKind             string
	Count                int
	ActorID              uint64
	Source               string
	X, Y                 int
	HarvestPlantID       uint64
	HarvestFreeNutrition int // actual fresh, free and home-reachable output at the drop boundary
}

func (ItemProduced) Kind() Kind   { return KindItemProduced }
func (e ItemProduced) Meta() Meta { return e.Metadata }

type ItemConsumed struct {
	Metadata Meta
	ItemID   uint64
	ItemKind string
	Count    int
	ActorID  uint64
	Source   string
}

func (ItemConsumed) Kind() Kind   { return KindItemConsumed }
func (e ItemConsumed) Meta() Meta { return e.Metadata }

type ResearchCompleted struct {
	Metadata Meta
	ID       string
	Name     string
}

func (ResearchCompleted) Kind() Kind   { return KindResearchCompleted }
func (e ResearchCompleted) Meta() Meta { return e.Metadata }

type IncidentStarted struct {
	Metadata Meta
	ID       string
	Name     string
	Outcome  string
}

func (IncidentStarted) Kind() Kind   { return KindIncidentStarted }
func (e IncidentStarted) Meta() Meta { return e.Metadata }

type IncidentResolved struct {
	Metadata Meta
	ID       string
	Name     string
	Outcome  string
}

func (IncidentResolved) Kind() Kind   { return KindIncidentResolved }
func (e IncidentResolved) Meta() Meta { return e.Metadata }

type RelationshipChanged struct {
	Metadata Meta
	FirstID  uint64
	SecondID uint64
	Relation string
	Before   int
	After    int
}

func (RelationshipChanged) Kind() Kind   { return KindRelationshipChanged }
func (e RelationshipChanged) Meta() Meta { return e.Metadata }

type CalendarDate struct {
	Metadata Meta
	Day      int
	Quadrum  int
	Year     int
}
type NewDay struct{ CalendarDate }

func (NewDay) Kind() Kind   { return KindNewDay }
func (e NewDay) Meta() Meta { return e.Metadata }

type NewQuadrum struct{ CalendarDate }

func (NewQuadrum) Kind() Kind   { return KindNewQuadrum }
func (e NewQuadrum) Meta() Meta { return e.Metadata }

type NewYear struct{ CalendarDate }

func (NewYear) Kind() Kind   { return KindNewYear }
func (e NewYear) Meta() Meta { return e.Metadata }

type CaravanEntered struct {
	Metadata    Meta
	CaravanID   uint64
	FactionID   string
	CaravanKind string
	X, Y        int
}

func (CaravanEntered) Kind() Kind   { return KindCaravanEntered }
func (e CaravanEntered) Meta() Meta { return e.Metadata }

type CaravanLeft struct {
	Metadata    Meta
	CaravanID   uint64
	FactionID   string
	CaravanKind string
	Reason      string
}

func (CaravanLeft) Kind() Kind   { return KindCaravanLeft }
func (e CaravanLeft) Meta() Meta { return e.Metadata }

type FactionGoodwillChanged struct {
	Metadata  Meta
	FactionID string
	Before    int
	After     int
	Delta     int
	Reason    string
}

func (FactionGoodwillChanged) Kind() Kind   { return KindFactionGoodwillChanged }
func (e FactionGoodwillChanged) Meta() Meta { return e.Metadata }

// BuildingRebuildCreated is the actual successor allocated by native damage
// restoration, not a coordinate match or the earlier destruction event.
type BuildingRebuildCreated struct {
	Destroyed BuildingDestroyed
	FrameID   uint64
	FrameKind string
	X, Y      int
}

func (BuildingRebuildCreated) Kind() Kind   { return KindBuildingRebuildCreated }
func (e BuildingRebuildCreated) Meta() Meta { return e.Destroyed.Metadata }

// ItemStored witnesses the entire original stack entering compatible storage.
// ItemID remains the original identity even if its physical stack was merged.
type ItemStored struct {
	Metadata        Meta
	ItemID, ActorID uint64
	ItemKind        string
	Count, X, Y     int
}

func (ItemStored) Kind() Kind   { return KindItemStored }
func (e ItemStored) Meta() Meta { return e.Metadata }
