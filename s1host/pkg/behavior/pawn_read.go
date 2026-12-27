// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/internal/domain/sim/command"

// PawnFacts is a detached, value-only snapshot of native state for one
// humanlike pawn on the active map. It contains no policy decisions and no
// mutable game/domain objects; every slice is an owned copy.
type PawnFacts struct {
	ID   uint64
	Map  uint64
	Name string
	X, Y int
	Tick uint64

	// CanTalk: it can speak (the talking capacity); Asleep: sleeping now.
	CanTalk, Asleep bool
	Colonist        bool
	// Visitor: a visiting party member or guest on this map; Alive: not dead.
	Visitor, Alive bool
	// HomeVisible identifies membership in the actual visible, living local
	// home resident roster. Absent HomeVisibleKnown is a legacy/unknown fact.
	HomeVisibleKnown bool `json:",omitempty" cbor:",omitempty"`
	HomeVisible      bool `json:",omitempty" cbor:",omitempty"`
	Drafted          bool
	Breaking         bool
	Break            string
	QueuedOrderCount int
	OrderDue         bool
	// FatalGuardKnown distinguishes actual native guard mode (including Off)
	// from a source that has not supplied it. This is not owner authorization.
	FatalGuardKnown   bool
	FatalGuardMode    uint8
	BioKnown          bool     `json:",omitempty" cbor:",omitempty"`
	AgeDays           int      `json:",omitempty" cbor:",omitempty"`
	BiologicalAgeRate int32    `json:",omitempty" cbor:",omitempty"`
	TraitKeys         []string `json:",omitempty" cbor:",omitempty"`
	// Wielded is the weapon kind the pawn holds ("" fists).
	Wielded string

	Needs           PawnNeedsFacts
	Job             PawnJobFacts
	Work            []PawnWorkFact  // in native work.Order tie-break order
	Skills          []PawnSkillFact // every skill, in native order
	Thoughts        []PawnThoughtFact
	BreakThresholds PawnBreakThresholds
	Schedule        PawnScheduleFacts
	Health          PawnHealthFacts
	Care            PawnCareFacts
	Diet            PawnDietFacts
	Pack            PawnPackFacts
	Social          PawnSocialFacts
	// SpeechNeedBands are the need bands a pawn's speech reads: "hungry",
	// "tired", "low_mood", then "injured"; "comfortable" when none.
	SpeechNeedBands []string
	Drugs           PawnDrugFacts

	// Reservations are every current native claim held by this pawn, in
	// reservation-table order. Count is zero for a whole-entity claim and
	// positive for a count claim; Tile selects X,Y instead of Target.
	Reservations []PawnReservationFact
}

// PawnDrugFacts is the drug policy the colonist follows (Policy the native
// preset number, PolicyLabel its name) and what drugs are doing to it now:
// Effects are the active alcohol, high, addiction, craving, withdrawal,
// protection and painkiller lines, with Pct their strength.
type PawnThoughtFact struct {
	Kind           uint8
	Label          string
	Value          int
	RemainingTicks uint64
}

type PawnBreakThresholds struct {
	Minor, Major, Extreme int
}

type PawnDrugFacts struct {
	Policy      uint8
	PolicyLabel string
	Effects     []DrugEffect
}

// DrugEffect is one active drug line: Kind "alcohol", "high", "addiction",
// "craving", "withdrawal", "protected" or "painkiller".
type DrugEffect struct {
	Kind, Label string
	Pct         int
}

// PawnNeedsFacts preserves the native hunger/rest meters and their native
// latches. Hunger and Rest are 0..10000; comfort, beauty and outdoors are
// percentages, while Recreation is the native recreation meter.
type PawnNeedsFacts struct {
	Hunger, Rest int
	HungerBand   uint8
	Seeking      bool
	Hungry       bool
	// NeedsComfort: the pawn suffers exposure where it stands.
	NeedsComfort bool
	Tired        bool
	Exhausted    bool
	Starving     bool

	// PasteReady: a nutrient paste dispenser the pawn can reach could make
	// it a meal now and its diet allows paste.
	PasteReady bool

	Recreation int
	Mood       int
	Comfort    int
	Beauty     int
	Outdoors   int
}

// PawnJobFacts is the current native job record. Path excludes the start
// cell and includes its destination; PathIndex is the native cursor into it.
// Route and Pickups retain their native order and cursors.
type PawnJobFacts struct {
	Kind, State, Failure string
	// KindID is the native job kind number (job.Kind). Source says who
	// started the job: "forced" (a player order following the replaced job),
	// "queued" (a player order that waited in the order queue), "ai" (the
	// colonist's own work) or "" with no job.
	KindID uint8
	Source string
	Active bool
	Forced bool
	// Idle: the job is a free-time behaviour any real work may replace
	// (job.Kind.IsIdle).
	Idle bool
	// Eating includes native Eat and DispensePaste jobs.
	Eating bool
	// A bill job (Kind "work at bench" or an ingredient gathering for one):
	// BillBench is the bench's id, BillRecipe the recipe's name, BillIndex
	// its place in the bench's bills (zero values for any other job).
	// HaulKind is the item kind of the stack a haul or gathering job picks up.
	BillBench  uint64
	BillRecipe string
	HaulKind   string

	Target, Carry, Destination uint64
	TargetX, TargetY           int
	DestinationX, DestinationY int
	WorkLeft                   int
	Count                      int
	BillIndex                  int

	Path           []PawnCell
	PathIndex      int
	Route          []uint64
	RouteIndex     int
	SpareX, SpareY int
	HasSpare       bool
	// Pickups is the native alternating stack-ID / quantity sequence.
	Pickups     []uint64
	PickupIndex int

	TargetReservation          PawnEntityReservation
	DestinationReservation     PawnEntityReservation
	TargetTileReservation      PawnTileReservation
	DestinationTileReservation PawnTileReservation
	SpareTileReservation       PawnTileReservation
}

// PawnCell is a map tile coordinate.
type PawnCell struct {
	X, Y int
}

// PawnEntityReservation is the native reservation state for one entity.
// Total is its stack quantity, or one for a non-stack entity. Free is the
// quantity nobody has claimed; FreeForPawn is what this pawn may still
// claim (including its own existing claim).
type PawnEntityReservation struct {
	Owner       uint64
	Held        bool
	Total       int
	Free        int
	FreeForPawn int
}

// PawnTileReservation is the exclusive native claim on one tile.
type PawnTileReservation struct {
	X, Y  int
	Owner uint64
	Held  bool
}

// PawnReservationFact is one claim held by the pawn. Count is zero for a
// whole-entity claim, positive for a count claim, and ignored for a tile.
type PawnReservationFact struct {
	Owner  uint64
	Target uint64
	Tile   bool
	X, Y   int
	Count  int
}

// PawnSkillFact is one skill: Skill its key ("shooting"), Level 0..20,
// Passion 0 none, 1 minor, 2 major.
type PawnSkillFact struct {
	Skill          string
	Level, Passion int
}

// PawnWorkFact describes one native work column. Type is the stable native
// work.Type value; entries are ordered by work.Order, the native tie-break.
type PawnWorkFact struct {
	// Work is the column as the command catalog names it (command.WorkMine,
	// ...): the value SetWorkPriority takes. Type is the native work.Type.
	Work       command.WorkType
	Type       uint8
	Order      int
	Priority   uint8
	Configured bool
	Enabled    bool
	Incapable  bool
}

// PawnScheduleFacts is the pawn's full 24-hour schedule and current block.
type PawnScheduleFacts struct {
	Hour    int
	Current string
	Hours   [24]string
}

// PawnHealthFacts contains native vitality and body-condition facts.
// Capacity and malnutrition values are permille; HitPoints is 0..100.
type PawnHealthFacts struct {
	Status, Cause         string
	HitPoints             int
	Injury                int
	HasBody               bool
	Standing              bool
	ConsciousnessPermille int32
	MovingPermille        int32
	ManipulationPermille  int32
	PainPermille          int32
	MalnutritionPermille  int32
	Bleeding              bool
	BleedPerDayPermille   int32
	BleedDeathHours       int
	InfectionPercent      int
	InfectionLosing       bool
	UntendedHours         int
	Wounded               bool
	// Native exposure severities (permille) and ambient/comfort band
	// temperatures (tenths Celsius), never inferred from outdoor climate.
	Hypothermia, Heatstroke int
	AirTemperature          int
	ComfortMin, ComfortMax  int
	// Missing are the body parts that are gone; MissingUncovered counts those
	// with no prosthetic or implant standing in (the native count).
	Missing          []PawnMissingPart
	MissingUncovered int
	// Replaceable are the missing parts a replacement could be fitted on
	// now (PawnMissingPart.Part order). A humanlike body is materialized
	// on first injury/heal/tend, so its known absence also proves an empty
	// replacement census for an uninjured pawn. Legacy absent knownness
	// does not establish this fact; HasBody retains its original meaning.
	Replaceable      []int
	ReplaceableKnown bool `json:",omitempty" cbor:",omitempty"`
}

// PawnMissingPart is a body part that is gone: Part its native index, Label
// its name.
type PawnMissingPart struct {
	Part  int
	Label string
}

// PawnCareFacts is the native care/rest/feeding state, not a care policy
// chosen by an external provider. Retry times are absolute native ticks.
type PawnCareFacts struct {
	CareLevel       uint8
	CareLabel       string
	SelfTendAllowed bool
	RestWhenHurt    bool
	Resting         bool
	BedRest         bool
	NeedsBedRest    bool
	NeedsTending    bool
	Tended          bool
	// Native Doctor.TendedUntil is the actual current patient's last
	// successful tending expiry K (0: no tend recorded). A W15
	// command.result or patient job start alone is never this effect.
	// This is read from the original saved care ledger, not predicted.
	TendedUntil  uint64
	OnMedicalBed bool
	CarriedBy    uint64
	Carrying     uint64
	HeldBed      uint64 // the medical bed-rest bed
	// SleptAtBedID is the bed the pawn last slept in (0: the ground or
	// none); not HeldBed, which is bed rest.
	SleptAtBedID uint64
	RestRetryAt  uint64
	Helpless     bool
	FeedRetryAt  uint64
	// Authoritative reservation-table claim on this pawn as a patient.
	PatientReservationOwner uint64
	PatientReserved         bool
	// Patient-only necessary condition for ordinary Native AssignPatient.
	// Known false is a safe nomination veto; eligible is NOT a sufficient
	// admission witness. Old wire records omit both fields (unknown).
	PatientAssignmentKnown    bool `json:",omitempty" cbor:",omitempty"`
	PatientAssignmentEligible bool `json:",omitempty" cbor:",omitempty"`
}

// PawnDietFacts is the assigned native food policy and its allowed food
// filter names. It deliberately contains no urgency/desperation decision.
type PawnDietFacts struct {
	PolicyID     int
	PolicyName   string
	AllowedFoods []string
	// Allows says, for every edible item kind (by key), whether the pawn's
	// policy lets it eat it (the category paths in AllowedFoods resolved).
	Allows map[string]bool
	// DesperateAllows is the same for the desperate picker (a starving
	// pawn's: cannibalism where the pawn is one, the colony's eaters
	// counted), the one that decides what it eats when it must.
	DesperateAllows map[string]bool
}

// PawnPackFacts is the pawn's off-map carried pack and native capacity.
type PawnPackFacts struct {
	Items         []PawnPackItem
	MassGrams     int
	CapacityGrams int
	// RoomGrams is the native Gear.Room result; it is 1<<30 when the
	// colony setting does not enforce pack capacity.
	RoomGrams int
}

// PawnPackItem is one ordered entry in the pawn's native pack.
type PawnPackItem struct {
	ID               uint32
	Kind             string
	Quantity         int
	Unload           bool
	MassGrams        int
	NutritionPerItem int
	FreshTicks       int
	Rotten           bool
	Dried            bool
	PoisonPermille   int
	// IsMeal: eaten as it is (a prepared meal), what a spare meal is.
	IsMeal bool
}

// PawnSocialFacts is how the pawn stands with the colony's people: the
// colonist it holds in the highest opinion (Partner, 0 when none is on the
// map), that opinion in centi-points and the native relation between them
// (the other's word for them: "lover", "husband", "mother", ...; "" for none).
type PawnSocialFacts struct {
	Partner  uint64
	Opinion  int
	Relation string
	// Interactions is the pawn's social log (oldest first, the native
	// journal's retention): who it talked to, how, and when.
	Interactions []PawnInteraction
	// Last is the latest entry of the bounded per-pawn lookback the bubble
	// shows (HasLast: there is one with a known kind); LastStage the
	// native speech relation stage with the other party ("spouse", "lover",
	// "close", "friend", "neutral", "strained" or "hostile"; "" with none).
	Last      PawnInteraction
	HasLast   bool
	LastStage string
	// Opinions is the pawn's opinion of every other colonist on the map, in
	// id order (centi-points), with the relations between them.
	Opinions []PawnOpinion
}

// PawnOpinion is how one pawn stands with another colonist: Opinion in
// centi-points and Relations the native words for the relations ("lover",
// "brother", ...; the other's word for the pawn), strongest first as the
// native relation list orders them. It is empty for strangers.
type PawnOpinion struct {
	Other     uint64
	Opinion   int
	Relations []string
	// Pair is the couple state with Other: "", "lover", "fiance" or
	// "spouse". Friend and Rival are this pawn's flags toward Other,
	// OtherFriend and OtherRival Other's toward this pawn, OtherOpinion
	// Other's opinion of this pawn (centi-points).
	Pair          string
	Friend, Rival bool
	OtherFriend   bool
	OtherRival    bool
	OtherOpinion  int
}

// PawnInteraction is one logged social interaction: Kind "chitchat",
// "deep_talk", "slight", "insult", "kind_words", "romance", "breakup" or
// "proposal"; With is the other pawn; Initiator whether this pawn began it.
type PawnInteraction struct {
	Tick      uint64
	With      uint64
	Kind      string
	Initiator bool
	// KindID and TopicID are the journal's codes, Topic the topic's text
	// ("" when the kind has none) and Weighty whether the kind has
	// consequences (slights, insults, romance, breakups, proposals).
	KindID, TopicID uint8
	Topic           string
	Weighty         bool
}
