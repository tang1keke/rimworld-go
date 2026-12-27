// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package modapi is the one public Go Provider contract (the fork's 1.1 merged
// with the S1 consumer's 1.5). It has no version of its own: a Module carries
// the mod system's manifest version and game compatibility, resolved by the
// same modding.Resolve rules as every plugin; only a provider's saved state
// keeps its own StateVersion + Migrate. A Module is a static, trusted Go
// plugin: it enters the game through the same mod system as every plugin
// (its ID, manifest, requires/after/before/conflicts, load order and save
// record are modding's), and its providers run beside Starlark scripts
// behind the same scripting port, simulation owner, event order, scoped
// ReadView and command gate. There is no registry here: the host owns
// selection. The package does not load code or grant engine pointers.
//
// Carried from 1.1: value-only explicit snapshots and typed commands behind
// capabilities, atomic proposals, opaque 1 MiB provider state with
// StateVersion + Migrate (a provider that implements StateHolder keeps its
// state live and is asked for bytes only at save, checkpoint and hash).
// Carried from 1.5: events (EventSubscriber),
// module state migration, coded letters (Module.Letters), read-only policy
// data (Module.Policies). A provider answers with the commands of the one
// command catalog; messages, letters and spawns are the same commands a
// script's ctx.message/letter/spawn queue. Generic vanilla
// seams for any mod: AssignPatient (the doctor workflow), SetWorkPriority,
// SetPotPlant with each pot's environment in the snapshot (Map.Pots), per-pawn
// CookReady/CraftReady, the BuildingDestroyed event with its facts, and the
// pawn-fate seams (ControlPawnFate): SetFatalGuard averts a death (the pawn
// lies downed or is sent off the map; PawnFatalAverted tells the provider),
// StashPawn/ReturnStashedPawn move a pawn off and onto the map, HealPawn and
// TendPawn mend it also while stashed, AddMoodMemory gives it a thought, and
// PawnKidnapped reports a colonist carried off by raiders. 1.5 native
// actions whose rules still live in S1 colony code (food, apparel,
// animals, ...) are not part of the core contract: registration refuses
// their capabilities until the core owns them. WASM is not part of it.
package modapi

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"rimworld-go/internal/application/game/behavior"
	"rimworld-go/internal/application/game/savefmt"
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/command"
	simEvent "rimworld-go/internal/domain/sim/event"
)

// The provider contract is shared with the native behavior host.
const BuildWithoutDefaultBills = command.BuildWithoutDefaultBills

type Provider = behavior.Provider
type Manifest = behavior.Manifest
type World = behavior.World // detached value for explicit snapshots and tests
type ReadView = behavior.ReadView
type PawnReadView = behavior.PawnReadView
type FoodEaterReadView = behavior.FoodEaterReadView
type BuildingReadView = behavior.BuildingReadView
type ItemReadView = behavior.ItemReadView
type VisitReadView = behavior.VisitReadView
type ColonyReadView = behavior.ColonyReadView
type WorldReadView = behavior.WorldReadView
type EntityBatchReadView = behavior.EntityBatchReadView
type MapInfo = behavior.MapInfo
type Proposal = behavior.Proposal
type Capability = behavior.Capability
type Migrator = behavior.Migrator
type StateHolder = behavior.StateHolder
type StateTx = behavior.StateTx
type StoredState = behavior.StoredState
type CellRule = behavior.CellRule
type CellFacts = behavior.CellFacts
type CellCreature = behavior.CellCreature
type CellPawn = behavior.CellPawn
type ClosedCells = behavior.ClosedCells
type CommandHandler = behavior.CommandHandler
type CommandValidator = behavior.CommandValidator
type LegacyReader = savefmt.LegacyReader
type LegacySave = savefmt.LegacySave
type LegacyState = savefmt.LegacyState
type ProviderState = savefmt.ProviderState
type LegacyCommand = savefmt.LegacyCommand
type Failure = behavior.Failure
type Pawn = behavior.Pawn
type FoodEaterFact = behavior.FoodEaterFact
type Building = behavior.Building
type Frame = behavior.Frame
type ItemStorageFacts = behavior.ItemStorageFacts
type Item = behavior.Item
type Stockpile = behavior.Stockpile
type StorageConfig = behavior.StorageConfig
type StorageRemovalGuard = behavior.StorageRemovalGuard

const DeleteZoneGuarded = command.DeleteZoneGuarded
const AssignBedOwnerGuarded = command.AssignBedOwnerGuarded
const AssignBedOwnerGuardedUncovered = command.AssignBedOwnerGuardedUncovered

const (
	ReturnRequireHomeReach = command.ReturnRequireHomeReach
	ReturnKeepHomeArea     = command.ReturnKeepHomeArea
	ReturnSafeAir          = command.ReturnSafeAir
	ReturnAvoidThreats     = command.ReturnAvoidThreats
	ReturnNearest          = command.ReturnNearest
)

func EncodeStorageRemovalGuard(g StorageRemovalGuard) (string, error) {
	return behavior.EncodeStorageRemovalGuard(g)
}
func DecodeStorageRemovalGuard(s string) (StorageRemovalGuard, bool) {
	return behavior.DecodeStorageRemovalGuard(s)
}
func GuardedStorageRemovalCommand(g StorageRemovalGuard) (Command, error) {
	return behavior.GuardedStorageRemovalCommand(g)
}

type StorageFilterSettings = zone.Special
type Rock = behavior.Rock
type Room = behavior.Room
type Research = behavior.Research
type ResearchBench = behavior.ResearchBench
type Map = behavior.Map
type ProjectPart = behavior.ProjectPart
type MaterialReserve = behavior.MaterialReserve
type InfrastructureDecision = behavior.InfrastructureDecision
type CropOperation = behavior.CropOperation
type CropDecision = behavior.CropDecision
type CropSite = behavior.CropSite

type Event = behavior.Event
type Pot = behavior.Pot
type Bill = behavior.Bill
type IngredientGuard = recipe.IngredientGuard

func DecodeIngredientGuard(s string) (IngredientGuard, bool) { return recipe.DecodeIngredientGuard(s) }

type GuardedBillRemoval = recipe.GuardedBillRemoval

func EncodeGuardedBillRemoval(w GuardedBillRemoval) string { return recipe.EncodeGuardedBillRemoval(w) }
func DecodeGuardedBillRemoval(s string) (GuardedBillRemoval, bool) {
	return recipe.DecodeGuardedBillRemoval(s)
}

func EncodeIngredientGuard(g IngredientGuard) string { return recipe.EncodeIngredientGuard(g) }

type BillSettings = behavior.BillSettings
type Recipe = behavior.Recipe
type AnimalHarvestFacts = behavior.AnimalHarvestFacts
type Animal = behavior.Animal
type ApparelPolicy = behavior.ApparelPolicy
type PawnMedical = behavior.PawnMedical
type Surgery = behavior.Surgery
type DietPolicy = behavior.DietPolicy
type AnimalTraining = behavior.AnimalTraining
type Pen = behavior.Pen
type PenConfig = behavior.PenConfig
type PenSpecies = behavior.PenSpecies
type AnimalCaps = behavior.AnimalCaps
type Cell = behavior.Cell
type BuildingDestroyedFacts = behavior.BuildingDestroyedFacts
type PlayerEditFacts = behavior.PlayerEditFacts
type PlayerCommandFacts = behavior.PlayerCommandFacts
type CommandReceiptFacts = behavior.CommandReceiptFacts
type OrderProgressFacts = behavior.OrderProgressFacts
type AnimalCarcassFacts = behavior.AnimalCarcassFacts
type ItemTransactionFacts = behavior.ItemTransactionFacts
type CaravanJourneyFacts = behavior.CaravanJourneyFacts
type JourneyOrigin = simEvent.JourneyOrigin
type CargoDelivery = simEvent.CargoDelivery
type CargoLoss = simEvent.CargoLoss

const CaravanJourney = behavior.CaravanJourney

type PawnTreatmentFacts = behavior.PawnTreatmentFacts
type EventItemStolen = behavior.ItemStolenFacts
type EventBuildingDamaged = behavior.BuildingDamagedFacts
type EventKind = behavior.EventKind
type Cadence = behavior.Cadence
type CadenceScope = behavior.CadenceScope
type DueReason = behavior.DueReason
type DueContext = behavior.DueContext
type Deadline = behavior.Deadline
type DueHandler = behavior.DueHandler
type ChangeFacts = behavior.ChangeFacts
type ItemUnchangedFacts = simEvent.ItemUnchangedFacts
type ObservationChange = simEvent.ObservationChange

type ItemMutation = simEvent.ItemMutation
type ItemMutationFields = simEvent.ItemMutationFields

const (
	ItemMutationPosition    = simEvent.ItemMutationPosition
	ItemMutationStorage     = simEvent.ItemMutationStorage
	ItemMutationDesignation = simEvent.ItemMutationDesignation
	ItemMutationCapacity    = simEvent.ItemMutationCapacity
	ItemMutationGround      = simEvent.ItemMutationGround
	ItemMutationMembership  = simEvent.ItemMutationMembership
	ItemMutationStock       = simEvent.ItemMutationStock
	ItemMutationUrgent      = simEvent.ItemMutationUrgent
)

const (
	ItemStockpileSlotsUnchanged = simEvent.ItemStockpileSlotsUnchanged
	ItemFuelInputsUnchanged     = simEvent.ItemFuelInputsUnchanged
	ItemTroughInputsUnchanged   = simEvent.ItemTroughInputsUnchanged
	ItemGraveInputsUnchanged    = simEvent.ItemGraveInputsUnchanged
	ItemBillDomainEmpty         = simEvent.ItemBillDomainEmpty
	ItemCapacityWakeOnly        = simEvent.ItemCapacityWakeOnly
)

type EventSubscriber = behavior.EventSubscriber
type PawnFateFacts = behavior.PawnFateFacts
type WorldPawnHealth = behavior.WorldPawnHealth
type WorldPawnCondition = behavior.WorldPawnCondition
type PawnDownedByRaid = simEvent.PawnDownedByRaid

const (
	ReadWorld             = behavior.ReadWorld
	ProposeCommands       = behavior.ProposeCommands
	PlaceFrames           = behavior.PlaceFrames
	SwapMaterials         = behavior.SwapMaterials
	DesignateMines        = behavior.DesignateMines
	DesignateDeconstructs = behavior.DesignateDeconstructs
	ConfigureBills        = behavior.ConfigureBills
	ConfigureHaul         = behavior.ConfigureHaul
	ControlTactics        = behavior.ControlTactics
	ManageCrops           = behavior.ManageCrops
	ManageInfrastructure  = behavior.ManageInfrastructure
	KindPawnDownedByRaid  = simEvent.KindPawnDownedByRaid
	SubscribeEvents       = behavior.SubscribeEvents
	PostMessages          = behavior.PostMessages
	SpawnItemsCap         = behavior.SpawnItemsCap
	ControlMedical        = behavior.ControlMedical
	ManageWorkPriorities  = behavior.ManageWorkPriorities
	ManagePots            = behavior.ManagePots
	ManageAnimals         = behavior.ManageAnimals
	ManageApparel         = behavior.ManageApparel
	ManagePrisoners       = behavior.ManagePrisoners
	ManageMedical         = behavior.ManageMedical
	ManageAreas           = behavior.ManageAreas
	ManageSchedules       = behavior.ManageSchedules
	ManageMining          = behavior.ManageMining
	ValidateModCommands   = behavior.ValidateModCommands
)

// Event kinds the core reports.
const (
	HourTick               = behavior.HourTick
	DayTick                = behavior.DayTick
	PawnDied               = behavior.PawnDied
	PawnRecruited          = behavior.PawnRecruited
	PawnCaptured           = behavior.PawnCaptured
	ItemStolen             = behavior.ItemStolen
	BuildingDamaged        = behavior.BuildingDamaged
	IncidentFired          = behavior.IncidentFired
	BuildingDestroyed      = behavior.BuildingDestroyed
	BuildingRebuildCreated = behavior.BuildingRebuildCreated
	IncidentResult         = behavior.IncidentResult
	PlayerEdit             = behavior.PlayerEdit
	CommandResult          = behavior.CommandResult
	PawnFatalAverted       = behavior.PawnFatalAverted
	PawnKidnapped          = behavior.PawnKidnapped
	PlayerCommand          = behavior.PlayerCommand

	// Cadence scopes, intervals and due reasons (a provider's Manifest.Cadences).
	ScopeMap      = behavior.ScopeMap
	ScopePawn     = behavior.ScopePawn
	ScopeEntity   = behavior.ScopeEntity
	IntervalTick  = behavior.IntervalTick
	IntervalNeeds = behavior.IntervalNeeds
	IntervalRare  = behavior.IntervalRare
	IntervalLong  = behavior.IntervalLong
	IntervalHour  = behavior.IntervalHour
	IntervalDay   = behavior.IntervalDay
	DueInterval   = behavior.DueInterval
	DueEvent      = behavior.DueEvent
	DueRestored   = behavior.DueRestored
	DueDeadline   = behavior.DueDeadline

	// Facts of the world, in the past tense (ChangeFacts).
	ObservationChanged       = behavior.ObservationChanged
	PawnSpawned              = behavior.PawnSpawned
	PawnDespawned            = behavior.PawnDespawned
	PawnPackChanged          = behavior.PawnPackChanged
	PawnBodyHealthChanged    = behavior.PawnBodyHealthChanged
	PawnCapacityChanged      = behavior.PawnCapacityChanged
	PawnDowned               = behavior.PawnDowned
	NeedBandChanged          = behavior.NeedBandChanged
	AnimalThreatChanged      = behavior.AnimalThreatChanged
	AnimalCarcassCreated     = behavior.AnimalCarcassCreated
	PawnMentalThreatChanged  = behavior.PawnMentalThreatChanged
	RaidersArrived           = behavior.RaidersArrived
	RaidersFled              = behavior.RaidersFled
	RaidersLeft              = behavior.RaidersLeft
	RaidGroupStarted         = behavior.RaidGroupStarted
	RaidGroupEnded           = behavior.RaidGroupEnded
	BuildingAdded            = behavior.BuildingAdded
	BuildingRemoved          = behavior.BuildingRemoved
	BuildingChanged          = behavior.BuildingChanged
	FrameAdded               = behavior.FrameAdded
	FrameRemoved             = behavior.FrameRemoved
	FrameChanged             = behavior.FrameChanged
	ItemAdded                = behavior.ItemAdded
	ItemRemoved              = behavior.ItemRemoved
	ItemChanged              = behavior.ItemChanged
	PlantAdded               = behavior.PlantAdded
	PlantRemoved             = behavior.PlantRemoved
	PlantChanged             = behavior.PlantChanged
	ZoneAdded                = behavior.ZoneAdded
	ZoneRemoved              = behavior.ZoneRemoved
	ZoneChanged              = behavior.ZoneChanged
	DesignationAdded         = behavior.DesignationAdded
	DesignationRemoved       = behavior.DesignationRemoved
	ResearchDone             = behavior.ResearchDone
	PawnJobStarted           = behavior.PawnJobStarted
	PawnJobEnded             = behavior.PawnJobEnded
	PawnOrderProgress        = behavior.PawnOrderProgress
	PawnOrderSupplyDelivered = behavior.PawnOrderSupplyDelivered
	PawnTreated              = behavior.PawnTreated
	ItemStored               = behavior.ItemStored
	FireStarted              = behavior.FireStarted
	FireExtinguished         = behavior.FireExtinguished
)

// Command is the one typed command: the same value the native UI enqueues
// through Game.Enqueue. A provider proposes Commands (Proposal.Commands)
// for the capabilities it holds, and the owner of each command validates it
// when it is applied, exactly as for a player's. There is no second
// vocabulary. Set Map and MapSet to name the map a command acts on.
type Command = command.Command
type CommandKind = command.Kind
type WorkType = command.WorkType
type Order = command.Order

// Command kinds a provider may propose, by capability. The fields each
// kind reads are documented on the kind in the command package: the
// player's own panels set the same fields.
const (
	DesignateBuild         = command.DesignateBuild // PlaceFrames, SwapMaterials
	DesignateMine          = command.DesignateMine
	DesignateDeconstruct   = command.DesignateDeconstruct
	Undesignate            = command.Undesignate // with OrderMine: ManageMining
	SetBill                = command.SetBill
	AddBill                = command.AddBill
	ConfigureBill          = command.ConfigureBill
	SetBillIngredient      = command.SetBillIngredient
	RemoveBill             = command.RemoveBill
	ReorderBill            = command.ReorderBill
	SetStorageSource       = command.SetStorageSource // ConfigureBills: a bill's ingredient source zone
	SetSchedule            = command.SetSchedule
	DesignateSnowClear     = command.DesignateSnowClear
	DesignateHome          = command.DesignateHome
	SetHomeAuto            = command.SetHomeAuto
	SetMedicalCare         = command.SetMedicalCare
	SetDefaultCare         = command.SetDefaultCare
	SetSelfTend            = command.SetSelfTend
	EmergencyTend          = command.EmergencyTend
	AssignBedOwner         = command.AssignBedOwner // native bedroom slot ownership
	SetBedMedical          = command.SetBedMedical
	SetPawnBedRest         = command.SetPawnBedRest
	DropGear               = command.DropGear // original player action to remove worn equipment
	SetApparelPolicy       = command.SetApparelPolicy
	EditApparelPolicy      = command.EditApparelPolicy
	ClearForcedApparel     = command.ClearForcedApparel
	SetPrisonerMode        = command.SetPrisonerMode
	SetBedForPrisoners     = command.SetBedForPrisoners
	MarkUnload             = command.MarkUnload // ManageApparel: Pawn marks pack entry Index (Mode 0) to unload
	DesignateTame          = command.DesignateTame
	DesignateSlaughter     = command.DesignateSlaughter
	ReleaseAnimal          = command.ReleaseAnimal
	SetTraining            = command.SetTraining
	SetAnimalMaster        = command.SetAnimalMaster
	SetTroughFilter        = command.SetTroughFilter
	DesignatePen           = command.DesignatePen
	SetPenSettings         = command.SetPenSettings
	SetAutoSlaughter       = command.SetAutoSlaughter
	SetHaulMark            = command.SetHaulMark
	SetZonePriority        = command.SetZonePriority
	BehaviorStorage        = command.BehaviorStorage
	SetStockpileFilter     = command.SetStockpileFilter
	DesignateStockpile     = command.DesignateStockpile // ConfigureHaul: paint a storage zone (Build 1 selects the stockpile layout, see command.go)
	SetRaidStealCap        = command.SetRaidStealCap    // ManageIncidents: Target the raid group, Count items and Radius silver it may still take, Enabled false lifts
	SetRaidDamageCap       = command.SetRaidDamageCap   // ManageIncidents: Target the raid group, Count permille of a building's HP per event and per window Radius, Enabled false lifts
	DamageBuilding         = command.DamageBuilding     // ManageIncidents: Target the building id, Count the damage in hit points
	PostChoiceLetter       = command.PostChoiceLetter   // ManageIncidents: Name the ChoiceLetter JSON (ChoiceLetterCommand), Index the request id
	InjurePawn             = command.InjurePawn         // ManageIncidents: Pawn, Count damage as wound kind Mode (Enabled: on body part Index)
	ReturnStashedPawn      = command.ReturnStashedPawn  // ManageIncidents: Pawn stashed off the map returns at the walkable cell nearest X, Y
	SetBiologicalAge       = command.SetBiologicalAge
	SetPawnTrait           = command.SetPawnTrait
	RemovePawnConditions   = command.RemovePawnConditions
	DesignateModBuild      = command.DesignateModBuild
	SetFatalGuard          = command.SetFatalGuard       // ControlPawnFate: Pawn, Mode a GuardMode (GuardOff clears); a fatal blow then downs or stashes it instead
	StashPawn              = command.StashPawn           // ControlPawnFate: Pawn leaves the map as a world pawn (ReturnStashedPawn brings it back)
	HealPawn               = command.HealPawn            // ControlPawnFate: Pawn restored as the HealFlags in Mode say, also while stashed
	TendPawn               = command.TendPawn            // ControlPawnFate: doctorless tend of Pawn's open wounds at quality Count permille (0: default)
	AddMoodMemory          = command.AddMoodMemory       // ControlPawnFate: Pawn gains the mood memory labelled Name (e.g. "rescued")
	DesignateGrowZone      = command.DesignateGrowZone   // ManageCrops: the rectangle X,Y..X2,Y2, Build the plant species
	ExpandZone             = command.ExpandZone          // ConfigureHaul
	RemoveZoneCells        = command.RemoveZoneCells     // ConfigureHaul
	SetStockpileSpecial    = command.SetStockpileSpecial // ConfigureHaul
	PasteStockpile         = command.PasteStockpile      // ConfigureHaul
	SetZoneSow             = command.SetZoneSow          // ManageCrops: Target the grow zone id, Enabled allows sowing
	SetZoneCut             = command.SetZoneCut          // ManageCrops: Target the grow zone id, Enabled allows growers cutting
	SetZoneCrop            = command.SetZoneCrop         // ManageCrops: Target the grow zone id, Build the plant species
	DeleteZone             = command.DeleteZone          // ConfigureHaul: Target the zone id
	DesignateDeleteZone    = command.DesignateDeleteZone // ConfigureHaul: removes every zone's cells in the rectangle
	SetZoneHidden          = command.SetZoneHidden       // player-edit observation
	LinkStorage            = command.LinkStorage         // player-edit observation
	UnlinkStorage          = command.UnlinkStorage       // player-edit observation
	MoveBuilding           = command.MoveBuilding        // player-edit observation
	RenameZone             = command.RenameZone          // ConfigureHaul: Target the zone id, Name the name
	PaintArea              = command.PaintArea           // ManageAreas: Index the area id, Enabled paints, else clears
	CreateArea             = command.CreateArea          // ManageAreas: Name the new area
	DeleteArea             = command.DeleteArea          // ManageAreas: Index the area id
	InvertArea             = command.InvertArea          // ManageAreas: Index the area id
	RenameArea             = command.RenameArea          // ManageAreas
	AssignArea             = command.AssignArea          // ManageAreas: Pawn restricted to area Index
	SetForbidden           = command.SetForbidden
	HaulUrgently           = command.HaulUrgently
	DraftPawn              = command.DraftPawn
	MovePawn               = command.MovePawn
	AttackPawn             = command.AttackPawn
	RetreatRaidGroup       = command.RetreatRaidGroup
	SetTurretHold          = command.SetTurretHold
	SetMortarTarget        = command.SetMortarTarget
	ClearMortarTarget      = command.ClearMortarTarget
	BehaviorCrops          = command.BehaviorCrops
	BehaviorInfrastructure = command.BehaviorInfrastructure
	BehaviorAssignPatient  = command.BehaviorAssignPatient
	SetWorkPriority        = command.SetWorkPriority
	ClearOrders            = command.ClearOrders
	SetThreatResponse      = command.SetThreatResponse
	SetWorkEnabled         = command.SetWorkEnabled
	SetName                = command.SetName
	DropWeapon             = command.DropWeapon
	SetApparelForced       = command.SetApparelForced
	DesignateHaul          = command.DesignateHaul
	DesignateForbid        = command.DesignateForbid
	DesignateWall          = command.DesignateWall
	DesignateBed           = command.DesignateBed
	DesignatePlan          = command.DesignatePlan
	DesignateChopWood      = command.DesignateChopWood
	SetAnimalFollow        = command.SetAnimalFollow
	SetBenchClean          = command.SetBenchClean
	SetAutoRefuel          = command.SetAutoRefuel
	SetTankStock           = command.SetTankStock
	SetScannerTarget       = command.SetScannerTarget
	DesignateHunt          = command.DesignateHunt
	GiftAnimal             = command.GiftAnimal
	SetResearch            = command.SetResearch
	SetPotPlant            = command.SetPotPlant
	ScriptMessage          = command.ScriptMessage // PostMessages; Mode ScriptNote or ScriptLetter ("title\ntext")
	ScriptSpawn            = command.ScriptSpawn   // SpawnItemsCap
	ModCommand             = command.ModCommand    // answered by CommandHandler, never proposed
)

// Orders: Prioritize's Order, the job a colonist is told to do (the fields
// each reads are documented on the order in the command package).
const (
	OrderBuild       = command.OrderBuild
	OrderSupply      = command.OrderSupply
	OrderHarvest     = command.OrderHarvest
	OrderSleep       = command.OrderSleep
	OrderEat         = command.OrderEat
	OrderDeconstruct = command.OrderDeconstruct
	OrderHaul        = command.OrderHaul
	OrderCut         = command.OrderCut
	OrderSow         = command.OrderSow
	OrderHunt        = command.OrderHunt
	OrderAttack      = command.OrderAttack
	OrderEquip       = command.OrderEquip
	OrderTame        = command.OrderTame
	OrderSmooth      = command.OrderSmooth
)

// Orders (Prioritize's Order): the job a colonist is told to do.
const (
	OrderExtinguish       = command.OrderExtinguish
	OrderFlick            = command.OrderFlick
	OrderRescue           = command.OrderRescue
	OrderCapture          = command.OrderCapture
	OrderArrest           = command.OrderArrest
	OrderTendPatient      = command.OrderTendPatient
	OrderFeedPatient      = command.OrderFeedPatient
	OrderStrip            = command.OrderStrip
	OrderCarryToPrisonBed = command.OrderCarryToPrisonBed
	OrderUninstall        = command.OrderUninstall
	OrderSlaughter        = command.OrderSlaughter
	OrderOpen             = command.OrderOpen
	OrderRemoveFloor      = command.OrderRemoveFloor
	OrderChopWood         = command.OrderChopWood
	OrderRead             = command.OrderRead
	OrderEnterCasket      = command.OrderEnterCasket
	OrderRefuel           = command.OrderRefuel
	OrderFreePrisoner     = command.OrderFreePrisoner
	OrderOfferHelp        = command.OrderOfferHelp
	DesignateHarvest      = command.DesignateHarvest
	DesignateCut          = command.DesignateCut
)

const (
	ScriptNote    = command.ScriptNote
	ScriptLetter  = command.ScriptLetter
	OrderMine     = command.OrderMine
	OrderTrade    = command.OrderTrade
	OrderUseComms = command.OrderUseComms
)

// Work columns, for SetWorkPriority's Work field.
const (
	WorkNone      = command.WorkNone
	WorkHaul      = command.WorkHaul
	WorkConstruct = command.WorkConstruct
	WorkGrow      = command.WorkGrow
	WorkMine      = command.WorkMine
	WorkCook      = command.WorkCook
	WorkHunt      = command.WorkHunt
	WorkCraft     = command.WorkCraft
	WorkDoctor    = command.WorkDoctor
	WorkResearch  = command.WorkResearch
	WorkClean     = command.WorkClean
	WorkHandle    = command.WorkHandle
	WorkWarden    = command.WorkWarden
	WorkFirefight = command.WorkFirefight
	WorkPlantCut  = command.WorkPlantCut
	WorkPatient   = command.WorkPatient
	WorkBedRest   = command.WorkBedRest
	WorkBasic     = command.WorkBasic
	WorkSmith     = command.WorkSmith
	WorkTailor    = command.WorkTailor
)

const (
	CropPressure       = behavior.CropPressure
	CropDrop           = behavior.CropDrop
	CropRecord         = behavior.CropRecord
	CropResume         = behavior.CropResume
	CropFinish         = behavior.CropFinish
	CropPause          = behavior.CropPause
	CropSwitch         = behavior.CropSwitch
	CropFoodPlot       = behavior.CropFoodPlot
	CropSecondaryPlot  = behavior.CropSecondaryPlot
	CropHydroponicPlot = behavior.CropHydroponicPlot
)

// InfrastructureCommand and CropsCommand build the two commands whose
// payload the core defines: a multi-part native placement (its site found by
// the simulation when it is applied) and a grow-zone layout.
func InfrastructureCommand(m uint32, now uint64, d InfrastructureDecision) (Command, error) {
	return behavior.InfrastructureCommand(m, now, d)
}
func CropsCommand(m uint32, d CropDecision) Command { return behavior.CropsCommand(m, d) }

// VisitorPerson is one visitor's identity (all fields optional) for VisitorGroupCommand.
type VisitorPerson = visit.Person
type VisitorSkill = visit.Level

// FireIncidentCommand and VisitorGroupCommand build FireIncident commands;
// request is answered by the incident.result event's Subject.
func FireIncidentCommand(m uint32, key string, request int) Command {
	return behavior.FireIncidentCommand(m, key, request)
}
func VisitorGroupCommand(m uint32, request int, people []VisitorPerson) (Command, error) {
	return behavior.VisitorGroupCommand(m, request, people)
}

// StateMigrator upgrades one module-owned opaque state blob. Module Version
// is the state version recorded in saves; a version change requires a migrator.
type StateMigrator func(from uint32, data []byte) ([]byte, error)

// LetterRequest is a value snapshot handed to a letter renderer.
type LetterRequest struct {
	Subject       string
	Text          string
	Options       []string
	OfferedAt     uint64
	ExpiresAt     uint64
	VisitEnd      uint64
	DeadlineTicks uint64
}

// Choice is one answer of a letter.
type Choice struct {
	Key   string
	Label string
}

// Letter is what a renderer drafts; Kind is "info", "good", "caution" or "threat".
type Letter struct {
	Title   string
	Kind    string
	Format  string
	Args    []string
	Choices []Choice
	Until   uint64
}

// LetterCode is a coded letter template owned by a module.
type LetterCode struct {
	Code   string
	Render func(LetterRequest) (Letter, error)
}

// PolicyReader is a read-only, explicitly registered policy data source.
type PolicyReader struct {
	Key  string
	Read func() ([]byte, error)
}

// Module is a static, trusted Go plugin. ID, Name, Release, Game and the
// relation lists are the plugin.json fields of the shared mod system
// (ID: 2-48 of a-z 0-9 _, never "core"; Release "1.0"; Game "major.minor"
// versions); Version is the opaque state schema recorded in saves.
// Providers' IDs live under ID + ".".
type Module struct {
	ID        string
	Name      string
	Release   string
	Game      []string
	Requires  []string
	After     []string
	Before    []string
	Conflicts []string

	Version uint32
	// StateLimitBytes is an explicit trusted composition budget for module-
	// owned opaque bytes (not the separate Wasm file state or provider state).
	// Zero preserves the original 64 KiB cap. Not read from saved identity.
	StateLimitBytes uint32
	Providers       []Provider
	// Definitions are ordered JSON definition files loaded by the shared mod catalog.
	Definitions [][]byte
	Letters     []LetterCode
	Policies    []PolicyReader
	// Cells closes cells to the colony's own work (behavior.CellRule); at most
	// one module of a selection brings one. Not part of a save.
	Cells   *CellRule
	Migrate StateMigrator
	// Legacy reads the module's part of a save written before modules kept
	// state: sections only the module's own types can decode, and commands
	// it had queued (they return to its providers as ModCommands, see
	// CommandHandler). Nil when the module owns nothing in older saves.
	Legacy LegacyReader
}

// ModuleIdentity is the save-header identity of a selected module. Version
// identifies the module-owned state schema; this bounded contract does not
// claim a runtime hash of in-process Go code.
type ModuleIdentity struct {
	ID      string
	Version uint32
}

// ModuleIdentities validates a selection and returns canonical ID order.
// Provider implementation code is trusted; Manifest is the declared contract.
func ModuleIdentities(modules []Module) ([]ModuleIdentity, error) {
	out := make([]ModuleIdentity, 0, len(modules))
	seen := make(map[string]bool, len(modules))
	letters, policies := map[string]string{}, map[string]string{}
	cells := ""
	for _, module := range modules {
		if module.Cells != nil {
			if module.Cells.Open == nil || cells != "" {
				return nil, fmt.Errorf("modapi: module %q: closed cells without an answer, or beside module %q", module.ID, cells)
			}
			cells = module.ID
		}
		if !validModuleID(module.ID) || module.ID == "core" || module.Version == 0 {
			return nil, fmt.Errorf("modapi: invalid module ID/version %q/%d", module.ID, module.Version)
		}
		if seen[module.ID] {
			return nil, fmt.Errorf("modapi: duplicate module %q", module.ID)
		}
		seen[module.ID] = true
		providerIDs := make(map[string]bool, len(module.Providers))
		for _, provider := range module.Providers {
			if nilProvider(provider) {
				return nil, fmt.Errorf("modapi: nil provider in module %q", module.ID)
			}
			manifest, err := providerManifest(provider)
			if err != nil {
				return nil, fmt.Errorf("modapi: module %q manifest: %w", module.ID, err)
			}
			if !strings.HasPrefix(manifest.ID, module.ID+".") || providerIDs[manifest.ID] {
				return nil, fmt.Errorf("modapi: provider %q outside module %q namespace or duplicated", manifest.ID, module.ID)
			}
			providerIDs[manifest.ID] = true
		}
		for _, l := range module.Letters {
			if l.Code == "" || l.Render == nil || letters[l.Code] != "" {
				return nil, fmt.Errorf("modapi: module %q: invalid or duplicate letter code %q", module.ID, l.Code)
			}
			letters[l.Code] = module.ID
		}
		for _, p := range module.Policies {
			if p.Key == "" || p.Read == nil || policies[p.Key] != "" {
				return nil, fmt.Errorf("modapi: module %q: invalid or duplicate policy key %q", module.ID, p.Key)
			}
			policies[p.Key] = module.ID
		}
		out = append(out, ModuleIdentity{ID: module.ID, Version: module.Version})
	}
	slices.SortFunc(out, func(a, b ModuleIdentity) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// ModuleIDs returns the canonical selected IDs without the implicit core entry.
func ModuleIDs(modules []Module) ([]string, error) {
	identities, err := ModuleIdentities(modules)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(identities))
	for i, identity := range identities {
		ids[i] = identity.ID
	}
	return ids, nil
}

// validModuleID is the shared mod system's plugin id rule.
func validModuleID(id string) bool {
	if len(id) < 2 || len(id) > 48 {
		return false
	}
	for i, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '_' && i > 0:
		default:
			return false
		}
	}
	return true
}

func nilProvider(provider Provider) bool {
	if provider == nil {
		return true
	}
	value := reflect.ValueOf(provider)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func providerManifest(provider Provider) (manifest behavior.Manifest, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return provider.Manifest(), nil
}

// ChoiceLetter and ChoiceOption describe a letter whose answers a module
// defines; ChoiceLetterCommand builds the PostChoiceLetter command that posts
// it on map m. The answer (AnswerLetter, Mode the option index) or dismissal
// comes back as an incident.result named "letter_answer" with the request id.
type (
	ChoiceLetter = behavior.ChoiceLetter
	ChoiceOption = behavior.ChoiceOption
)

func ChoiceLetterCommand(m uint32, request int, l ChoiceLetter) (Command, error) {
	return behavior.ChoiceLetterCommand(m, request, l)
}
