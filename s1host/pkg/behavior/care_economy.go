// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// NativeStack is a detached stack quantity. Free excludes every native
// reservation; the source ID is the one used by the typed command catalog.
// Carried, forbidden, found or spoiled stock remains visible with its
// eligibility flags. Free is solely the unreserved count, before eligibility.
type NativeStack struct {
	ID, Carrier                                      uint64
	Kind, Stuff                                      string
	X, Y                                             int
	Quantity, Free, Reserved                         int
	StorageHaulHeld                                  int `json:",omitempty" cbor:",omitempty"` // exact nonconsuming storage haul claims or carried quantity
	Forbidden, Unclaimed, HaulMarked, Rotten, Fogged bool
	// The native physical placement, not a proposed hauling destination.
	// A carried stack has no storage zone or piece. Exact count-claim
	// owners remain in the existing TacticalProbe.Reservations.
	StorageZone               uint64
	StoragePiece, StorageSlot uint8
	Stored                    bool
}

// MedicalBed is one native sleeping building. Eligible means that the
// building's kind accepts SetBedMedical; Forbidden, Ancient and the other
// flags are separate constraints for a provider's own candidate filter.
type MedicalBed struct {
	ID, Monitor                           uint64
	X, Y, Sleepers                        int
	Medical, Forbidden, Ancient, Hostile  bool
	Ruin, Deconstruct, Prisoners, Claimed bool
	Eligible                              bool
}

// MedicalOperation is one queued or available native procedure. QueueReason
// is the current AddOperation admission refusal ("" means admissible).
// WorkReason is the native doctor's reason it cannot run right now; queued
// procedures may legitimately be waiting for supplies or a surgeon.
type MedicalOperation struct {
	Kind, Part              int
	Item                    string
	Condition               string
	Growing                 bool
	Queued                  bool
	QueueReason, WorkReason string
}

// MedicalPatient preserves the actual surgery queue and diet assignment;
// a proposal does not change these fields until the native command applies.
type MedicalPatient struct {
	ID                                                  uint64
	FoodPolicy                                          int
	FoodAssigned                                        bool
	NeedsTending, NeedsBedRest, Helpless, MonitorActive bool
	Operations                                          []MedicalOperation
}

// MedicalFacts is the native on-map care/medicine inventory read.
type MedicalFacts struct {
	Beds      []MedicalBed
	Patients  []MedicalPatient
	Medicines []NativeStack
}

// GearPawn is the native order and pack ownership context for a wearer.
// Wielded and pack entries are current applied state, never AI intent.
type GearPawn struct {
	ID, ApparelPolicy               uint64
	OrderDue, WeaponForced, Drafted bool
	Wielded                         string
	Pack                            []GearPackItem
}

// GearPackItem is one applied inventory entry with its native item kind
// classification. Category informs an external keep/unload policy.
type GearPackItem struct {
	PawnPackItem
	Category string
}

// GearStack is a native equipment candidate and its actual free quantity.
// Category is apparel, weapon, medicine, drug, food or other.
// CanEquip checks native free, ground and forbidden state; each pawn's area,
// reach and outfit policy still govern actual job admission. Found equipment
// is visible too: the native dresser does not gate on Unclaimed.
type GearStack struct {
	NativeStack
	Category string
	// GroundFirst is true ONLY for the exact native ground.First item
	// selected at this cell by Prioritize OrderEquip, not merely any
	// garment sharing a tile. False for a carried stack or one behind
	// another loose stack (of any kind). Does not prove actor ownership.
	GroundFirst bool
	CanEquip    bool
}

// GearFacts pairs native gear and order facts with the map's existing
// Tactical snapshot / SightLine probe for mech and safe-fire decisions.
type GearFacts struct {
	Pawns  []GearPawn
	Stacks []GearStack
}

// LivestockAnimal is an animal's current native task, pen and training
// admission. Penned means a pen-roster species, Leading an active rope job.
// Skill and feed requirements come from native species rules. CanTame is
// eligibility before designation; TameMarked separately reports whether
// the native scheduler has permission to attempt a taming job.
type LivestockAnimal struct {
	ID, RopeHandler, PenTarget, Master, Bond uint64
	Species, Diet, Mode                      string
	MinHandling, TameNutrition, Food         int
	// TameChancePermille is the actual best-handler chance, independent of
	// retry/rage admission and feed availability. Zero is a physical result.
	TameChancePermille                                               int
	Tame, TameMarked, Designated, Leaving, Downed, Pregnant, Leading bool
	Penned, Pet, CanTame, TameFeedAvailable                          bool
	TrainGuard, GuardOn, GuardLearned                                bool
	TrainDue                                                         bool
	// ProductReady is exactly herd.Ready (native collection admission).
	// ProductKind is the species' current actual producer item, or empty.
	// Older projections do not attest readiness when ProductKnown is false.
	ProductKnown bool   `json:",omitempty" cbor:",omitempty"`
	ProductReady bool   `json:",omitempty" cbor:",omitempty"`
	ProductKind  string `json:",omitempty" cbor:",omitempty"`
}

// LivestockFeed holds unreserved, carried-by-none, unspoiled units by
// native food kind; Nutrition is the greatest native animal food value per
// unit (including hay, which has no human nutrition). A diet accepts the kind
// when its corresponding flag is true. The provider decides its
// reserve horizon from each species' TameNutrition and actual free units.
type LivestockFeed struct {
	Kind                                   string
	Free, Nutrition                        int
	Plants, Meat, Mixed, StrictMeat, Trees bool
	// PolicyDenied contains the sorted IDs of live tame animals whose
	// current native menu forbids this kind and for which no native trough
	// can accept it. Preserve the physiological diet flags and free stock:
	// another animal may eat the very same stack. Missing IDs are not a
	// negative reachability or consumption proof.
	PolicyDenied []uint64 `json:",omitempty" cbor:",omitempty"`
}

// LivestockFacts contains the applied herd state and user-set auto-slaughter
// caps. Taming is the game's native best-handler projection.
type LivestockFacts struct {
	Animals          []LivestockAnimal
	Feed             []LivestockFeed
	Caps             []AnimalCap
	BestHandlerSkill int
}

// AnimalCap is the native per-species automatic slaughter limit.
type AnimalCap struct {
	Species                         string
	Males, Females, Young           int
	Detailed                        bool
	Total, YoungMales, YoungFemales int
	AllowPregnant, AllowBonded      bool
}

// ProductionFacts contains the complete stack quantities used when checking
// per-input minimum, maximum, stuff, reservation and spoilage requirements.
// The existing Map.Recipes, Map.Buildings[].Bills and Map.Stockpiles provide
// the matching definitions, bill settings and storage capacities.
type ProductionFacts struct {
	Stacks []NativeStack
}

// CareEconomyProbe is an optional, read-only native probe for trusted Go
// providers. Consumers can type-assert World.Probe to this interface without
// changing the shared command/event host owned by the integration lead.
type CareEconomyProbe interface {
	MedicalFacts(mapID uint32) (MedicalFacts, bool)
	GearFacts(mapID uint32) (GearFacts, bool)
	LivestockFacts(mapID uint32) (LivestockFacts, bool)
	ProductionFacts(mapID uint32) (ProductionFacts, bool)
}

// NativeCarePageProbe optionally projects ordinary care pages directly from
// the original current owner, without rebuilding unrelated rows. False
// means the original full reader remains necessary (e.g. old provider).
// cursor and limit are the existing normalized RGOQ3 page parameters;
// auxiliary data is included only for cursor zero.
type NativeCarePageProbe interface {
	MedicalFactsPage(mapID, cursor, limit uint32) (MedicalFacts, uint32, bool)
	GearFactsPage(mapID, cursor, limit uint32) (GearFacts, uint32, bool)
	LivestockFactsPage(mapID, cursor, limit uint32) (LivestockFacts, uint32, bool)
}
