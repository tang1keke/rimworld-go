// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"fmt"
	"slices"

	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/event"
)

// EventKind is a stable, append-only event identifier. Events are
// observations delivered at the moment the simulation owner reports them,
// in one order for every executor (Starlark and Go): they are not a second
// history, letter or event-log stream.
type EventKind string

// The kinds the common core reports today (the scripting hooks).
const (
	HourTick EventKind = "time.hour" // each in-game hour, at its first tick
	DayTick  EventKind = "time.day"  // each in-game day at 00:00, before that hour's time.hour
	PawnDied EventKind = "pawn.died" // a pawn died; Name is its last known name
	// PawnRecruited: a prisoner was recruited and joined the colony; Subject
	// is the pawn id, Name its name.
	PawnRecruited EventKind = "pawn.recruited"
	// PawnCaptured: a stranger or an arrested colonist became a prisoner at
	// the end of the carry; Subject is the pawn id, Name its name.
	PawnCaptured EventKind = "pawn.captured"
	// ItemStolen: a raider of a group under a theft cap took a stack; Stolen
	// says what. BuildingDamaged: a building damage cap judged a blow;
	// Damaged says what it let through.
	ItemStolen      EventKind = "item.stolen"
	BuildingDamaged EventKind = "building.damaged"
	IncidentFired   EventKind = "incident.fired" // Name is the incident key, Category "nature" or "threat"
	// BuildingDestroyed: a building was actually lost (smashed down, burned
	// down, a short-circuited conduit), not deconstructed or moved. Map and
	// Subject name the map and the building; Destroyed describes it. It is
	// delivered before the building leaves the map.
	BuildingDestroyed      EventKind = "building.destroyed"
	BuildingRebuildCreated           = EventKind(event.KindBuildingRebuildCreated)
	// IncidentResult: a FireIncident command was applied. Name is the key,
	// Subject the request id (the command's Index), Fired whether it
	// happened; Category is the incident's category when it did, else the
	// reason ("unknown_incident", "bad_payload", "does_not_fit", "no_room",
	// "not_fired").
	IncidentResult EventKind = "incident.result"
	// PlayerEdit: a player (not a provider) applied a command of a
	// PlayerEditKind (bills, zones, pens, troughs, animals, areas, schedule,
	// work priority), changed or not; Edit carries the command.
	PlayerEdit EventKind = "player.edit"
	// CommandResult: a command the provider queued was applied or refused;
	// delivered to that provider only. Receipt says which and why.
	CommandResult EventKind = "command.result"
	// PawnOrderProgress is a retained, provider-private Events-only notification.
	PawnOrderProgress        = EventKind(event.KindOrderProgress)
	CaravanJourney           = EventKind(event.KindCaravanJourney)
	PawnOrderSupplyDelivered = EventKind(event.KindOrderSupplyDelivered)
	PawnTreated              = EventKind(event.KindPawnTreated)
	ItemStored               = EventKind(event.KindItemStored)
	// PlayerCommand is a player's unmodified command before native refusal
	// gates or dispatch, including its effective map and requested values.
	PlayerCommand EventKind = "player.command"
	// PawnFatalAverted: a SetFatalGuard turned a colonist's death away; the
	// pawn lies downed (or was sent off the map). Fate carries the facts.
	PawnFatalAverted EventKind = "pawn.fatal_averted"
	// The world facts, past tense, delivered where the owner changed the thing
	// and in the order it did (ADR 0003): Subject is the entity id (the zone
	// id; the cell index y*width+x of a mine or smooth designation; the raider
	// for RaidersArrived/Fled/Left, which are its joining the raiders' roster,
	// turning to flee, leaving it; 0 for ResearchDone and fires), Map its map,
	// Change what it is (Kind: DesignationKind for designations, the research
	// key, the zone kind). "changed" kinds report a change of a stored field
	// that matters to a reader (a building's kind, a stack's quantity, a
	// plant's growth stage, a zone's settings or size), not every write.
	// The kinds are the event package's: one list of kinds for both executors.
	ObservationChanged      = EventKind(event.KindObservationChanged)
	PawnSpawned             = EventKind(event.KindPawnSpawned)
	PawnDespawned           = EventKind(event.KindPawnDespawned)
	PawnDowned              = EventKind(event.KindPawnDowned)
	PawnPackChanged         = EventKind(event.KindPawnPackChanged)
	PawnBodyHealthChanged   = EventKind(event.KindPawnBodyHealthChanged)
	PawnCapacityChanged     = EventKind(event.KindPawnCapacityChanged)
	NeedBandChanged         = EventKind(event.KindNeedBandChanged)
	AnimalThreatChanged     = EventKind(event.KindAnimalThreatChanged)
	AnimalCarcassCreated    = EventKind(event.KindAnimalCarcassCreated)
	PawnMentalThreatChanged = EventKind(event.KindPawnMentalThreatChanged)
	RaidersArrived          = EventKind(event.KindRaidersArrived)
	RaidersFled             = EventKind(event.KindRaidersFled)
	RaidersLeft             = EventKind(event.KindRaidersLeft)
	RaidGroupStarted        = EventKind(event.KindRaidGroupStarted)
	RaidGroupEnded          = EventKind(event.KindRaidGroupEnded)
	BuildingAdded           = EventKind(event.KindBuildingAdded)
	BuildingRemoved         = EventKind(event.KindBuildingRemoved)
	BuildingChanged         = EventKind(event.KindBuildingChanged)
	FrameAdded              = EventKind(event.KindFrameAdded)
	FrameRemoved            = EventKind(event.KindFrameRemoved)
	FrameChanged            = EventKind(event.KindFrameChanged)
	ItemAdded               = EventKind(event.KindItemAdded)
	ItemRemoved             = EventKind(event.KindItemRemoved)
	ItemChanged             = EventKind(event.KindItemChanged)
	PlantAdded              = EventKind(event.KindPlantAdded)
	PlantRemoved            = EventKind(event.KindPlantRemoved)
	PlantChanged            = EventKind(event.KindPlantChanged)
	ZoneAdded               = EventKind(event.KindZoneAdded)
	ZoneRemoved             = EventKind(event.KindZoneRemoved)
	ZoneChanged             = EventKind(event.KindZoneChanged)
	DesignationAdded        = EventKind(event.KindDesignationAdded)
	DesignationRemoved      = EventKind(event.KindDesignationRemoved)
	ResearchDone            = EventKind(event.KindResearchCompleted)
	// PawnJobStarted / PawnJobEnded: a pawn (Subject) took up, or finished or
	// dropped, a job; Change.Kind is the job kind's key. PawnJobEnded is also
	// the pawn becoming idle (Change.Idle, no job now). FireStarted /
	// FireExtinguished: a fire began or went out at Change.X, Change.Y.
	PawnJobStarted   = EventKind(event.KindJobStarted)
	PawnJobEnded     = EventKind(event.KindJobEnded)
	FireStarted      = EventKind(event.KindFireStarted)
	FireExtinguished = EventKind(event.KindFireExtinguished)
	// PawnKidnapped: raiders carried a colonist off the map. The pawn is
	// stashed with its captors; Fate carries where it stood and who took it.
	PawnKidnapped EventKind = "pawn.kidnapped"
)

// Cell is one map cell.
type Cell struct{ X, Y int }

// PlayerEditFacts is a player's schedule or work-priority command by value:
// Schedule is true for SetSchedule (Index the hour, Value the activity
// number, Pawn 0 everyone); otherwise Work is the column (SetWorkPriority's
// Work) and Value the priority the player asked for.
//
// Command is the player's command by value, whatever its kind (bills,
// zones, pens, troughs, animals, schedule, priority: PlayerEditKind); its
// own fields say what the player asked.
type PlayerEditFacts struct {
	Schedule bool
	Map      uint32
	Pawn     uint64
	Index    int
	Work     command.WorkType
	Value    int
	Command  command.Command
}

// PlayerCommandFacts records the original request before any refusal or
// dispatch. Map is the selected map for commands without an explicit map;
// Command retains the exact input, including MapSet. Targets are unique
// nonzero IDs in Pawn, Target, Worker, Zone order.
type PlayerCommandFacts struct {
	Kind    command.Kind
	Map     uint32
	Targets []uint64
	Command command.Command
}

// PlayerEditKind reports a command kind whose player-origin application is
// reported as a player.edit event.
func PlayerEditKind(k command.Kind) bool {
	switch k {
	case command.SetSchedule, command.SetWorkPriority, command.SetWorkEnabled,
		command.DesignateMine, command.DesignateSmooth, command.Undesignate, command.DesignateCancel,
		command.DesignatePlan, command.MoveBuilding, command.CancelFrame,
		command.DesignateBuild, command.DesignateDeconstruct, command.DesignateRoof, command.DesignateRemoveRoof,
		command.DesignateCut, command.DesignateHarvest, command.DesignateHunt, command.DesignateChopWood,
		command.AddBill, command.SetBill, command.RemoveBill, command.ConfigureBill, command.SetBillIngredient, command.ReorderBill, command.SetStorageSource,
		command.DesignateGrowZone, command.DesignateStockpile, command.DesignatePen, command.DesignateDeleteZone,
		command.SetZoneSow, command.SetZoneCut, command.SetZoneHidden, command.RenameZone, command.SetZoneCrop,
		command.ExpandZone, command.RemoveZoneCells, command.DeleteZone, command.SetZonePriority,
		command.SetPenSettings, command.SetTroughFilter,
		command.DesignateTame, command.DesignateSlaughter, command.ReleaseAnimal, command.SetAnimalMaster, command.SetTraining,
		command.SetAnimalFollow, command.GiftAnimal, command.SetAutoSlaughter,
		command.PaintArea, command.CreateArea, command.DeleteArea, command.InvertArea, command.RenameArea, command.AssignArea,
		command.SetStockpileFilter, command.SetStockpileSpecial, command.PasteStockpile, command.LinkStorage, command.UnlinkStorage, command.DesignateSnowClear,
		command.MarkUnload, command.DropGear, command.DropWeapon, command.SetApparelForced, command.ClearForcedApparel,
		command.SetApparelPolicy, command.EditApparelPolicy, command.SetFoodPolicy, command.EditFoodPolicy,
		command.SetBedMedical, command.SetPawnBedRest, command.SetBedForPrisoners, command.AssignBedOwner,
		command.SetPrisonerMode, command.SetPowerWanted, command.SetThermostat, command.SetPotPlant,
		command.SetAutoRefuel, command.SetResearch, command.SetName, command.SetTankStock,
		command.AddOperation, command.RemoveOperation, command.ReorderOperation, command.SetMedicalCare,
		command.SetDefaultCare, command.SetSelfTend, command.EmergencyTend, command.SetDrugPolicy,
		command.SetFireAtWill, command.SetHoldPosition, command.SetDoorHoldOpen, command.SetTurretHold,
		command.SetThreatResponse, command.SetScannerTarget, command.SetBenchClean,
		command.HaulUrgently, command.SetHaulMark, command.DesignateHaul, command.SetForbidden, command.DesignateForbid,
		command.DesignateHome, command.SetHomeAuto:
		return true
	}
	return false
}

// CommandReceiptFacts is what became of one command the provider queued:
// Request is the id the command carried (Command.Request), Kind its kind.
// Applied: its owner took it. Otherwise Reason says who refused: the
// proposal gate, pre-apply validation, or authoritative owner. Applied
// means the request was accepted by its owner. Created is a real new ID.
type CommandReceiptFacts struct {
	Request uint64
	Kind    command.Kind
	Applied bool
	Reason  string
	// Created is the ID of an object genuinely created by this command;
	// existing objects, refused commands and ordinary edits return zero.
	Created uint64
}

// ItemTransactionFacts describes a completed resource transaction. ItemID is
// zero only for aggregate outputs with no single authoritative stack ID.
type ItemTransactionFacts struct {
	ItemID, ActorID      uint64
	Kind, Source         string
	Count                int
	HarvestPlantID       uint64 `json:",omitempty" cbor:",omitempty"`
	HarvestFreeNutrition int    `json:",omitempty" cbor:",omitempty"`
}

// GoodwillFacts reports final goodwill, never the requested (possibly clamped) delta.
type GoodwillFacts struct {
	FactionID            string
	Before, After, Delta int
	Reason               string
}

// RelationshipFacts reports a romance PairKind change (0..5), or a directed
// friend/rival flag change (0/1). Opinion points and cooldowns are not facts.
type RelationshipFacts struct {
	First, Second uint64
	Relation      string
	Before, After int
}

// BuildingDestroyedFacts is the immutable native description of a building
// that was actually destroyed. Subscribers decide what, if anything, to do.
type BuildingDestroyedFacts struct {
	Build, Stuff, Facing string
	X, Y                 int
	Cells                []Cell
	Hostile, Ancient     bool
	Ruin, Foundation     bool
}

func validEvent(k EventKind) bool {
	switch k {
	case HourTick, DayTick, PawnDied, PawnRecruited, PawnCaptured, ItemStolen, BuildingDamaged, IncidentFired, BuildingDestroyed, IncidentResult, PlayerEdit, CommandResult, PlayerCommand, PawnFatalAverted, PawnKidnapped:
		return true
	}
	// The domain event package owns all canonical semantic kinds.
	return event.ValidKind(event.Kind(k))
}

// ValidEvent reports a known event kind: what a restored deferred event must be.
func ValidEvent(e Event) bool { return validEvent(e.Kind) }

// Event contains only values. Tick is the simulation tick it happened at.
type OrderProgressFacts event.OrderProgressFacts
type AnimalCarcassFacts event.AnimalCarcassFacts
type CaravanJourneyFacts event.CaravanJourneyFacts
type PawnTreatmentFacts event.PawnTreatmentFacts

type Event struct {
	// TickBatch is Native evidence that this player command/edit is from
	// the Step command phase and the same-K behavior pass follows it.
	TickBatch bool `json:"TickBatch,omitempty" cbor:"TickBatch,omitempty"`
	// Sequence numbers durable-order deliveries (set by the registry;
	// deferred events keep theirs, see Proposal.DeferFrom). ObservationChanged
	// is an enrollment-dependent invalidation with Sequence zero; its order
	// is the native fact queue, not the saved gameplay delivery watermark.
	Sequence uint64
	Kind     EventKind
	Tick     uint64
	Name     string   // PawnDied: the colonist; IncidentFired: the key
	Category string   // IncidentFired: the category; IncidentResult: the category or the reason
	Fired    bool     // IncidentResult only
	Letter   uint64   // IncidentResult of an offer_join: the joiner letter
	Pawns    []uint64 // IncidentResult of a visitor group: who arrived, in payload order
	// BuildingDestroyed and IncidentResult (the request id) only.
	Map       uint32
	Subject   uint64
	Destroyed *BuildingDestroyedFacts
	// RelationshipChanged: ordered participants and stable relationship standing.
	Relationship *RelationshipFacts
	// ItemProduced and ItemConsumed report resource changes; ItemStored reports an exact relocation.
	Item *ItemTransactionFacts
	// FactionGoodwillChanged: actual clamped change of a stable faction ID.
	Goodwill *GoodwillFacts
	// PlayerEdit only.
	Edit *PlayerEditFacts
	// PlayerCommand only: the player-issued command before it is applied.
	PlayerCommand *PlayerCommandFacts
	// CommandResult only (Name is the provider's ID, Subject the request).
	Receipt       *CommandReceiptFacts
	Carcass       *AnimalCarcassFacts  `json:"Carcass,omitempty" cbor:"Carcass,omitempty"`
	Journey       *CaravanJourneyFacts `json:"Journey,omitempty" cbor:"Journey,omitempty"`
	OrderProgress *OrderProgressFacts  `json:"OrderProgress,omitempty" cbor:"OrderProgress,omitempty"`
	Treatment     *PawnTreatmentFacts  `json:"Treatment,omitempty" cbor:"Treatment,omitempty"`
	// ItemStolen, BuildingDamaged and native resolved damage.
	Stolen  *ItemStolenFacts
	Damaged *BuildingDamagedFacts
	Damage  *DamageFacts
	// PawnFatalAverted, PawnKidnapped and native PawnDied facts.
	Fate *PawnFateFacts
	// The world facts (PawnSpawned ... ResearchDone) only.
	Change *ChangeFacts
	// ObservationChanges carries only writer invalidations; no values,
	// policy, or proof that the consumer holds a current view.
	ObservationChanges []event.ObservationChange `json:",omitempty" cbor:",omitempty"`
}

// ChangeFacts describes a world fact (PawnSpawned ... ResearchDone): what the
// entity Event.Subject on Event.Map is. Kind is the building, item, plant,
// zone or designation kind key, the research key, or the need key
// (NeedBandChanged, with Band the band it entered and From the band it left:
// 0 fine, 1 low, 2 critical). X, Y is the cell when it has one. Standing is
// RaidersArrived/Fled/Left's raiders still on the map after the fact.
type ChangeFacts struct {
	Kind     string
	X, Y     int
	Band     uint8
	From     uint8
	Standing int
	// PlantChanged only: Native verified the old and new species and cell
	// are equal. Absent/false is not proof that path or occupancy is unchanged.
	PlantSiteUnchanged bool `json:",omitempty" cbor:",omitempty"`
	// ItemAdded/Removed/Changed only: actual unchanged input facts.
	ItemUnchanged event.ItemUnchangedFacts `json:",omitempty" cbor:",omitempty"`
	ItemMutation  *event.ItemMutation      `json:",omitempty" cbor:",omitempty"`
	// AnimalThreatChanged: previous and current pawn attacked by Subject (0 = none).
	// PawnMentalThreatChanged: Target is the known initial target, Kind the
	// actual native break, Category in Event is started/ended.
	PreviousTarget uint64 `json:",omitempty"`
	Target         uint64 `json:",omitempty"`
	// Idle, on PawnJobEnded: the pawn has no job now (it became idle), as
	// opposed to a job ending into the next one.
	Idle bool
}

// ItemStolenFacts is a capped raid group's theft: raider Pawn of raid group
// Group took Qty of Kind, worth Value silver (qty times max(price, 1)).
type ItemStolenFacts struct {
	Map        uint32
	Group      int
	Pawn       uint64
	Kind       string
	Qty, Value int
}

// PawnFateFacts is what befell a colony pawn (PawnFatalAverted,
// PawnKidnapped): Cause the lethal cause that was turned away, Killer who
// dealt the last blow, Mode the SetFatalGuard mode that acted, Faction who
// kidnapped it (1 + the faction index, 0 unattributed), X, Y its last cell
// on Map. OnMap false: it was already off the map. Stashed: it was sent off
// the map by the guard. VitalLost: a vital part is missing, so only a
// HealPawn with HealParts mends it.
type PawnFateFacts struct {
	Pawn, Killer              uint64
	Map                       uint32
	X, Y                      int
	Cause                     string
	Mode                      uint8
	Faction                   int
	OnMap, Stashed, VitalLost bool
}

// BuildingDamagedFacts is a blow a damage cap judged: Dealt hit points went
// through of the HP the building had; Group is the raid group whose cap it
// is. Dealt 0: the cap refused it.
type BuildingDamagedFacts struct {
	Map       uint32
	Group     int
	Building  uint64
	Dealt, HP int
}

// DamageFacts is the result of a resolved creature blow, after its final
// health and death status are known. Source 0 denotes unattributed damage.
type DamageFacts struct {
	Source, Target     uint64
	TargetKind         string
	Amount, HealthLeft int
	Killed             bool
	Cause              string
}

func cloneEvent(e Event) Event {
	e.ObservationChanges = slices.Clone(e.ObservationChanges)
	e.Pawns = slices.Clone(e.Pawns)
	if e.PlayerCommand != nil {
		f := *e.PlayerCommand
		f.Targets = slices.Clone(f.Targets)
		e.PlayerCommand = &f
	}
	if e.Destroyed != nil {
		f := *e.Destroyed
		f.Cells = slices.Clone(f.Cells)
		e.Destroyed = &f
	}
	if e.Edit != nil {
		f := *e.Edit
		e.Edit = &f
	}
	if e.Treatment != nil {
		f := *e.Treatment
		e.Treatment = &f
	}
	if e.Carcass != nil {
		f := *e.Carcass
		e.Carcass = &f
	}
	if e.Journey != nil {
		f := *e.Journey
		f.RestoredMembers = slices.Clone(f.RestoredMembers)
		f.RestoredAnimals = slices.Clone(f.RestoredAnimals)
		f.FailedMembers = slices.Clone(f.FailedMembers)
		f.FailedAnimals = slices.Clone(f.FailedAnimals)
		f.LeftBehind = slices.Clone(f.LeftBehind)
		f.Delivered = slices.Clone(f.Delivered)
		f.LostCargo = slices.Clone(f.LostCargo)
		e.Journey = &f
	}
	if e.OrderProgress != nil {
		f := *e.OrderProgress
		e.OrderProgress = &f
	}
	if e.Receipt != nil {
		f := *e.Receipt
		e.Receipt = &f
	}
	if e.Stolen != nil {
		f := *e.Stolen
		e.Stolen = &f
	}
	if e.Damaged != nil {
		f := *e.Damaged
		e.Damaged = &f
	}
	if e.Damage != nil {
		f := *e.Damage
		e.Damage = &f
	}
	if e.Change != nil {
		f := *e.Change
		if f.ItemMutation != nil {
			m := *f.ItemMutation
			f.ItemMutation = &m
		}
		e.Change = &f
	}
	if e.Fate != nil {
		f := *e.Fate
		e.Fate = &f
	}
	return e
}

func cloneEvents(events []Event) []Event {
	if len(events) == 0 {
		return nil
	}
	out := make([]Event, len(events))
	for i := range events {
		out[i] = cloneEvent(events[i])
	}
	return out
}

// EventSubscriber is optional. OnEvents gets the events of the kinds its
// Manifest lists, a scoped ReadView and a copy of its state, and answers
// like Propose: intents go through the same native gate, a non-nil State
// replaces the previous bytes only after every intent passed.
type EventSubscriber interface {
	OnEvents(ReadView, []byte, []Event) (Proposal, error)
}

func checkEvents(p Provider, m Manifest, caps map[Capability]bool) error {
	if len(m.Events) == 0 {
		return nil
	}
	if !caps[SubscribeEvents] {
		return fmt.Errorf("behavior %s: events need the %s capability", m.ID, SubscribeEvents)
	}
	if _, ok := p.(EventSubscriber); !ok {
		return fmt.Errorf("behavior %s: events listed but no EventSubscriber", m.ID)
	}
	seen := map[EventKind]bool{}
	for _, k := range m.Events {
		if !validEvent(k) || seen[k] {
			return fmt.Errorf("behavior %s: unknown or duplicated event %q", m.ID, k)
		}
		seen[k] = true
	}
	return nil
}

func invokeEvents(p EventSubscriber, v ReadView, state []byte, ev []Event) (out Proposal, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	if err := beginCallback(p); err != nil {
		return Proposal{}, err
	}
	return p.OnEvents(v, state, ev)
}

// Deliver gives ev to every provider subscribed to its kind, in
// registration order, building the view at most once and only when
// someone is subscribed.
func (r *Registry) Deliver(ev Event, query func() ReadView, submit func(string, []command.Command) error) {
	r.DeliverModule("", ev, query, submit)
}

// Subscribed reports a provider under module + "." takes events of kind.
func (r *Registry) Subscribed(module string, kind EventKind) bool {
	for _, e := range r.providers {
		if inModule(e.manifest.ID, module) && (slices.Contains(e.manifest.Events, kind) || e.wakes(kind)) {
			return true
		}
	}
	return false
}

// HasDeliveryTarget reports whether processing a kind for this module will
// invoke a subscribed provider, a wake-on-event cadence, or the provider's
// deferred event batch. It matches deliver's eligibility predicate, rather
// than merely checking explicit subscriptions. The dispatch still runs for
// unobserved modules to preserve event sequencing and command behavior.
func (r *Registry) HasDeliveryTarget(module string, kind EventKind) bool {
	for _, e := range r.providers {
		if inModule(e.manifest.ID, module) &&
			(slices.Contains(e.manifest.Events, kind) || e.wakes(kind) ||
				kind != ObservationChanged && len(r.states[e.manifest.ID].Deferred) > 0) {
			return true
		}
	}
	return false
}

// HasModule reports a provider is registered under module + ".".
func (r *Registry) HasModule(module string) bool {
	for _, e := range r.providers {
		if inModule(e.manifest.ID, module) {
			return true
		}
	}
	return false
}

// DeliverModule is Deliver for the providers under module + "." (all when
// module is empty). A subscriber gets the events it deferred earlier first,
// then ev, as one batch in sequence order.
func (r *Registry) DeliverModule(module string, ev Event, query func() ReadView, submit func(string, []command.Command) error) {
	r.deliver(func(id string) bool { return inModule(id, module) }, ev, query, submit)
}

// DeliverTo is Deliver for the one provider id (a command receipt goes to
// the provider that queued the command and to nobody else).
func (r *Registry) DeliverTo(id string, ev Event, query func() ReadView, submit func(string, []command.Command) error) {
	r.deliver(func(x string) bool { return x == id }, ev, query, submit)
}

func (r *Registry) deliver(match func(string) bool, ev Event, query func() ReadView, submit func(string, []command.Command) error) {
	var view ReadView
	built := false
	// A writer invalidation exists only while its observation source is
	// enrolled. Recovery deliberately does not enroll that source. Do
	// not consume a durable semantic event ordinal or redeliver retained
	// gameplay events merely because an observation reader was present.
	observation := ev.Kind == ObservationChanged
	if observation {
		ev.Sequence = 0
	} else {
		r.eventSeq++
		ev.Sequence = r.eventSeq
	}
	for _, e := range r.providers {
		wakes := e.wakes(ev.Kind)
		// When both paths name the same event, WakeOn is its sole owner.
		// Deferred OnEvents still drain but this event is never doubled.
		subscribed := slices.Contains(e.manifest.Events, ev.Kind) && !wakes
		deferred := !observation && len(r.states[e.manifest.ID].Deferred) > 0
		if !match(e.manifest.ID) || !subscribed && !wakes && !deferred {
			continue
		}
		if !built {
			view, built = query(), true
			dispatch := ev.Tick
			if view != nil {
				dispatch = max(dispatch, view.Tick())
			}
			r.beginCall(dispatch)
		}
		if observation && subscribed {
			// This fact has no durable identity and cannot be deferred.
			// Keep the existing atomic proposal gate without touching the
			// provider's retained semantic event batch.
			proposal, err := invokeEvents(e.provider.(EventSubscriber), view, r.stateArg(e), []Event{cloneEvent(ev)})
			if err == nil && proposal.DeferFrom != 0 {
				err = fmt.Errorf("observation invalidation cannot be deferred")
			}
			if err := r.commit(e, ev.Tick, proposal, err, submit); err != nil {
				// The gate already recorded and rolled back the failed proposal.
				// Leave retained semantic events untouched.
				continue
			}
		} else if subscribed || deferred {
			batch := cloneEvents(r.states[e.manifest.ID].Deferred)
			if subscribed {
				batch = append(batch, cloneEvent(ev))
			}
			r.deliverBatch(e, ev.Tick, view, batch, submit)
		}
		if wakes {
			r.wake(e, ev, view, submit)
		}
	}
}

// redeliver gives the provider its deferred events again; a due tick does it
// for a provider whose state may have room again.
func (r *Registry) redeliver(e registered, tick uint64, view ReadView, submit func(string, []command.Command) error) {
	if batch := r.states[e.manifest.ID].Deferred; len(batch) > 0 {
		r.deliverBatch(e, tick, view, cloneEvents(batch), submit)
	}
}

// deliverBatch calls OnEvents and commits its proposal through the one gate.
// DeferFrom keeps the batch's suffix from that sequence for later; a failed
// delivery drops the batch, as a failed Propose drops its proposal.
func (r *Registry) deliverBatch(e registered, tick uint64, view ReadView, batch []Event, submit func(string, []command.Command) error) {
	id := e.manifest.ID
	proposal, err := invokeEvents(e.provider.(EventSubscriber), view, r.stateArg(e), cloneEvents(batch))
	if err == nil && proposal.DeferFrom != 0 &&
		(proposal.DeferFrom < batch[0].Sequence || proposal.DeferFrom > batch[len(batch)-1].Sequence) {
		err = fmt.Errorf("deferred event %d outside the delivered batch", proposal.DeferFrom)
	}
	err = r.commit(e, tick, proposal, err, submit)
	st := r.states[id]
	st.Deferred = nil
	if err == nil && proposal.DeferFrom != 0 {
		i := slices.IndexFunc(batch, func(x Event) bool { return x.Sequence >= proposal.DeferFrom })
		// a fact is delivered within its tick, never kept (ADR 0003): the provider re-reads the world
		st.Deferred = slices.DeleteFunc(cloneEvents(batch[i:]), func(x Event) bool { return event.IsFact(event.Kind(x.Kind)) })
	}
	r.states[id] = st
}
