// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package behavior defines the stable, value-only boundary for trusted Go
// behavior providers. The simulation, not providers, owns commands and jobs.
// A provider answers with the typed commands of the command catalog; there
// is no second vocabulary. Untrusted code must use a future sandboxed
// Starlark/WASM adapter.
package behavior

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/command"
)

// Capability is an explicit permission granted to a provider at registration.
type Capability string

const (
	ReadWorld             Capability = "world.read"
	ProposeCommands       Capability = "command.propose"
	PlaceFrames           Capability = "command.place_frame"
	SwapMaterials         Capability = "command.swap_material"
	DesignateMines        Capability = "command.mine"
	DesignateDeconstructs Capability = "command.deconstruct"
	ConfigureBills        Capability = "command.bill"
	ConfigureHaul         Capability = "command.haul"
	ControlTactics        Capability = "command.tactical"
	ManageCrops           Capability = "command.crops"
	ManageInfrastructure  Capability = "command.infrastructure"
	SubscribeEvents       Capability = "event.subscribe"
	PostMessages          Capability = "command.message"
	SpawnItemsCap         Capability = "command.spawn"
	ControlMedical        Capability = "command.medical"
	ManageWorkPriorities  Capability = "command.work_priority"
	ManagePots            Capability = "command.pots"
	ManageAnimals         Capability = "command.animals"
	ManageApparel         Capability = "command.apparel"
	// ManagePrisoners gates SetPrisonerMode and SetBedForPrisoners.
	ManagePrisoners     Capability = "command.prisoners"
	ManageMedical       Capability = "command.medical_care"
	ManageAreas         Capability = "command.areas"
	ManageSchedules     Capability = "command.schedule"
	ManageMining        Capability = "command.mining_cancel"
	ValidateModCommands Capability = "command.validate_mod"
)

// ModCommandRuntime is the runtime's side of a ModCommand: its module's
// CommandHandler provider answers with intents that pass the proposal gate.
type ModCommandRuntime interface {
	ApplyModCommand(module, provider string, kind uint16, payload []byte) error
}

// ModCommandValidator is the optional pre-apply validation port. A veto is
// returned before any command handler can change provider or game state.
type ModCommandValidator interface {
	ValidateModCommand(module, provider string, kind uint16, payload []byte) error
}

// CommandHandler is a provider that takes its module's ModCommands: the
// journaled command's own kind and payload, applied at its tick (also those
// an older save queued). Like Propose it gets a detached world and a copy of
// its state and answers with a Proposal: native intents that pass the same
// capability gate, and the state it replaces only after every intent passed.
// Deterministic: a replay of the journal calls it the same way.
type CommandHandler interface {
	HandleCommand(w ReadView, state []byte, kind uint16, payload []byte) (Proposal, error)
}

// CommandValidator is an optional pure pre-apply check for ModCommands.
// Its provider must declare ValidateModCommands; inputs are detached copies.
// Validation may inspect the authoritative snapshot but cannot mutate it.
type CommandValidator interface {
	ValidateCommand(w ReadView, state []byte, kind uint16, payload []byte) error
}

type Manifest struct {
	ID           string
	Capabilities []Capability
	EveryTicks   uint64
	StateVersion uint32
	// Events lists the event kinds the provider's EventSubscriber takes;
	// it needs the SubscribeEvents capability. EveryTicks still gates
	// Propose only.
	Events []EventKind
	// Cadences are the provider's OnDue schedules (a DueHandler). With
	// them EveryTicks may be 0: the core calls the provider only when a
	// cadence is due or a WakeOn event names an entity, never every tick.
	Cadences []Cadence
}

// Provider is what a module registers: its manifest. It runs on the game
// writer in registration order (the mod load order, then provider ID). A
// provider with Manifest.EveryTicks is also a Proposer; one with Cadences
// implements DueHandler (cadence.go); one listing Events, EventSubscriber.
type Provider interface {
	Manifest() Manifest
}

// Proposer is called every Manifest.EveryTicks ticks. Propose receives a
// tick-scoped ReadView and a copy of its state (nil for a StateHolder).
// Return nil State to retain previous bytes; non-nil bytes replace them only
// after *all* proposed intents pass validation and are queued.
type Proposer interface {
	Provider
	Propose(ReadView, []byte) (Proposal, error)
}

// Migrator is optional. A provider with an older saved StateVersion must
// implement it, or registration fails rather than silently dropping state.
type Migrator interface {
	Migrate(from uint32, data []byte) ([]byte, error)
}

// Proposal is what a provider asks for: typed commands, the same
// command.Command values the native UI enqueues, plus its new state.
type Proposal struct {
	Commands []command.Command
	State    []byte
	// Deadlines atomically arm, replace or cancel one-shot absolute ticks
	// when this proposal passes the same command/state gate.
	Deadlines []Deadline
	// DeferFrom, set only by an event callback, is the Sequence of the
	// first delivered event the provider did not accept (0: all accepted).
	// That event and every later one of the batch are kept, saved with the
	// provider's state, and redelivered first at its next delivery or due
	// tick, when its bounded state may have room again.
	DeferFrom uint64
}

// StoredState is append-only save data; unknown providers survive load/save.
// Data is opaque to the core. Use canonical encoding inside each provider.
type StoredState struct {
	ID      string
	Version uint32
	Data    []byte
	// Deferred are the events the provider deferred (Proposal.DeferFrom),
	// oldest first; append-only save data like the rest.
	Deferred []Event
}

type Failure struct {
	ID    string
	Tick  uint64
	Cause string
}

type Pawn struct {
	ID                       uint64
	Name                     string
	X, Y                     int
	Alive, Colonist, Drafted bool
	HasBed                   bool // native BED-3 slot availability for this on-map resident
	Prisoner                 bool
	// Slave, PrisonMode and NextVisit: a prisoner's state; SuppressionLow: a
	// slave's suppression is at or below the level that asks for a visit.
	Slave, SuppressionLow bool
	PrisonMode            uint8
	NextVisit             uint64
	// NoTorsoClothing and NoLegClothing: the wardrobe holds nothing on the
	// skin torso / skin legs layer (Apparel and Worn list the layers above).
	NoTorsoClothing, NoLegClothing bool
	// Area is its allowed area ref (0 unrestricted, an Area.ID, or
	// command.AreaHome).
	Area                                     int
	Job                                      string
	Native                                   ResidentWork // native job, skills, priority, sleep and readiness
	CanConstruct, CanMine, CanHaul, CanCraft bool
	// CookReady and CraftReady: the pawn could start a cook / craft bill
	// now (a bench with fuel or power and ingredients it can gather), read
	// without starting or postponing anything; false when the column is off.
	CookReady, CraftReady bool
	// Apparel worn over everyday clothes, which entries the player forced,
	// and the apparel policy (id) the colonist follows.
	Apparel       []string
	ApparelForced []bool
	ApparelPolicy uint32
	Medical       PawnMedical
	// Doctor facts: DoctorReady when the pawn could take a tend or rescue
	// job now (the Doctor column is on and capable, standing, not drafted,
	// not breaking, not resting); Idle when it holds no forced or active
	// non-idle job; MedicineSkill its Medicine level.
	DoctorReady, Idle bool
	MedicineSkill     int
	// Recreation and Mood are needs (percent, mood 0..100); Schedule the 24
	// hourly activities ("anything", "work", "recreation", "sleep").
	Recreation, Mood int
	Schedule         []string
	// WeaponForced: the player ordered the wielded weapon taken. Worn are
	// the garments worn over everyday clothes, aligned with Apparel.
	WeaponForced bool
	Worn         []WornApparel
	// State is what the providers' hunger and rest decisions keep asking
	// PawnFacts for, straight from the need store and the care and order
	// tables, so a read of the Pawn is all they need.
	State PawnState
}

// PawnState are a pawn's need levels (as PawnNeedsFacts: Hunger and Rest 0
// empty up to needs.Full satisfied, HungerBand the saturation band) with the
// flags derived from them, whether it keeps to its bed because it is hurt
// (PawnCareFacts.Resting) and how many player orders wait in its queue
// (PawnFacts.QueuedOrderCount). Drafted, Alive, NeedsTending (Medical),
// Breaking and OrderDue (Native) are on the Pawn itself.
type PawnState struct {
	Hunger, Rest                                int
	HungerBand                                  uint8
	Seeking, Hungry, Tired, Exhausted, Starving bool
	Resting                                     bool
	QueuedOrders                                int
}

// PawnMedical is a pawn's medical state: Status "alive", "downed" or
// "dead"; Health hit points left (percent); Infection severity (0 none);
// Wounded an open untended wound; InfectionLosing an infection that will
// kill before immunity wins; UntendedHours the oldest untended wound's
// wait; Bleeding with BleedDeathHours left; CareLevel the care policy
// (medcare.Policy); Disease the diseases ("" none); BedRest whether the
// colonist rests in bed when hurt.
type PawnMedical struct {
	Status                           string
	Health, Infection, UntendedHours int
	Wounded, InfectionLosing         bool
	Bleeding                         bool
	BleedDeathHours                  int
	CareLevel                        uint8
	Disease                          string
	// Clinical facts. NeedsTending: a wound or illness is due a tend.
	// NeedsBedRest: the pawn must lie in bed. Injury is the vital injury
	// level, BleedPerDay the bleeding rate, TendedUntil the tick the last
	// tend holds until, Operations the queued procedures. Surgeries are the
	// procedures the body admits; Helpless: must be fed by hand; Meals the
	// free prepared meals the pawn could reach; FoodPolicy the policy in
	// effect and FoodAssigned whether it was assigned rather than defaulted.
	// Prisoner: held in a cell.
	NeedsTending, NeedsBedRest bool
	Injury, BleedPerDay        int
	TendedUntil                uint64
	Operations                 int
	Surgeries                  []Surgery
	Helpless                   bool
	Meals                      int
	FoodPolicy                 int
	FoodAssigned, Prisoner     bool
}

// Surgery is a procedure a patient's body admits for a condition: Growing for
// a progressing one, Blocked the reason an order would be refused ("" when it
// would queue). Operation and Part are the order's kind and body part.
type Surgery struct {
	Operation, Part int
	Condition       string
	Growing         bool
	Blocked         string
}

// DietPolicy is a food policy with the food kinds it allows.
type DietPolicy struct {
	ID    int
	Name  string
	Allow []string
}

// ApparelPolicy is one apparel policy: allowed garment kinds, allowed
// materials, the hit-point and quality ranges and whether tainted
// garments are refused.
type ApparelPolicy struct {
	ID                     uint32
	Name                   string
	Allowed, Stuffs        []string
	HPMin, HPMax           int
	QualityMin, QualityMax uint8
	NoTainted, Default     bool
}
type Building struct {
	NoDefaultBills bool `json:",omitempty" cbor:",omitempty"`
	// DoorOpen: a door open now (Build says which kinds are doors).
	DoorOpen bool
	// HP and MaxHP are its hit points now and when whole.
	HP, MaxHP int
	// RepairWork is the original building Damage (remaining repair work),
	// not MaxHP-HP guessed from a public percentage. RepairReady means the
	// original global assignRepair target gates are open before a particular
	// worker's area, postponement and job eligibility are considered.
	RepairWork  int
	RepairReady bool
	// DeconstructWork is the labour to take it down: what is left when it is
	// marked, else the kind's full deconstruction (not BuildInfo.Work).
	DeconstructWork int
	// Analyzer is the multi-analyzer a hi-tech research bench is linked to
	// (building id, 0 none).
	Analyzer                   uint64
	ID                         uint64
	Build, Stuff, Facing       string
	X, Y                       int
	Deconstruct, Ruin, Hostile bool
	// Bench: a workbench with Bills. Burner: it burns fuel (FuelPct left,
	// Burning when lit); Electric: it needs power (Powered when running).
	Bench, Burner, Burning, Electric, Powered bool
	// Bed: a sleeping place; Medical: kept for the sick and injured.
	Bed, Medical bool
	// BedSpotKnown attests the native footprint interaction spot (nil
	// when the actual bed has no spot); old source rows omit the fields.
	BedSpotKnown bool  `json:",omitempty" cbor:",omitempty"`
	BedSpot      *Cell `json:",omitempty" cbor:",omitempty"`
	// Cells is the footprint; Forbidden: nobody uses it. Sleepers, ForPrisoners
	// and Claimed describe a bed: how many sleep in it, whether it is kept
	// for prisoners and whether someone owns it.
	// Ancient: an intact vault piece. Claimant and Claimant2 are the pawns
	// that own the bed; Occupant who lies in a grave (GraveFilled: it holds
	// one); Uninstall: marked to be crated.
	Ancient                          bool
	Claimant, Claimant2              uint64
	Occupant                         string
	GraveFilled, Uninstall           bool
	Cells                            []Cell
	Forbidden, ForPrisoners, Claimed bool
	Sleepers                         int
	// Feeding trough: TroughFill items of TroughCap, filter "plants", "meat" or "any".
	TroughFill, TroughCap int
	TroughFilter          string
	// Thermostat is a heater's or cooler's target temperature (tenths of a
	// degree C; HasThermostat false for anything else); DoorHeld a door held
	// open; NeedsFuel a burner the native hauler rule would refuel now;
	// NoAutoRefuel a burner haulers leave alone.
	Thermostat    int
	HasThermostat bool
	DoorHeld      bool
	NeedsFuel     bool
	NoAutoRefuel  bool
	FuelPct       int
	Bills         []Bill
}

// BillSettings is a bill's complete configuration (ConfigureBill rewrites
// all of it): Store 0 best stockpile, 1 floor, 2 stockpile Zone; Radius the
// ingredient search radius (0 unlimited); SkillMin..SkillMax the allowed
// skill range; Worker the only colonist allowed (0 anyone); UnpauseAt the
// "until you have" resume level (0 default); Stuff the material the bill
// is pinned to ("" any).
type BillSettings struct {
	Store              uint8
	Zone               uint64
	Radius             int
	SkillMin, SkillMax uint8
	Worker             uint64
	UnpauseAt          int
	Stuff              string
}

// Bill is one bench bill as the native owner holds it. Mode is "count",
// "forever" or "until_have"; Waiting: an until-have bill resting at its
// target until stock falls to ResumeAt; Status the native line.
type Bill struct {
	Guard             *recipe.IngredientGuard `json:",omitempty" cbor:",omitempty"`
	Recipe, Mode      string
	Target, Done      int
	Suspended         bool
	Waiting           bool
	ResumeAt          int
	Status            string
	Settings          BillSettings
	IngredientAllowed map[string]bool // every kind the recipe takes
	// ActiveWorker holds the actual bench claim and is executing this exact
	// bill row. This is an admitted run, not free ingredients or future output.
	ActiveWorker uint64 `json:",omitempty" cbor:",omitempty"`
}

// Recipe is a recipe the run knows: what it makes, where it runs, whether
// research still locks it, and the free stock of its output.
type Recipe struct {
	// ID is the recipe id AddBill's Recipe field takes.
	ID           uint8
	Name, Output string
	Benches      []string
	Locked       bool
	Stock        int
	// MinSkill is the skill level the recipe's worker needs; OutputFood: what
	// it makes can be eaten.
	MinSkill   int
	OutputFood bool
	// Inputs are the ingredients with their alternatives; OutQty how many
	// items one run makes and OutputNutrition one of them nutrition (native
	// units, 0 inedible). Work is the work column that runs it (SetWorkPriority's
	// Work), Learn the skill key it trains and WorkTicks its work amount.
	// Product describes the output when it is a garment or a weapon.
	Inputs          []RecipeInput
	OutQty          int
	OutputNutrition int
	Work            command.WorkType
	Learn           string
	WorkTicks       int
	Product         RecipeProduct
	// Fits are the body parts (PawnMissingPart.Part) the output fits as a
	// replacement (a prosthetic or bionic; empty otherwise). ExtraKind and
	// ExtraQty are the by-product of one run; ExtraBurnedOn the benches that
	// burn it as fuel (a cremation's wood on the funeral pyre only).
	Fits          []int
	ExtraKind     string
	ExtraQty      int
	ExtraBurnedOn []string
}
type Frame struct {
	NoDefaultBills bool `json:",omitempty" cbor:",omitempty"`
	// Layer is the original construction.DefOf(frame.Kind).Layer enum.
	// Object layer zero is a real known value, not missing metadata.
	LayerKnown                bool  `json:",omitempty" cbor:",omitempty"`
	Layer                     uint8 `json:",omitempty" cbor:",omitempty"`
	ID                        uint64
	Build, Stuff              string
	X, Y                      int
	Need, Delivered, WorkLeft int
	// Incoming is primary material already booked by native haul shares,
	// distinct from physically Delivered. Components are separate.
	Incoming                                                  int
	ComponentsNeeded, ComponentsDelivered, ComponentsIncoming int
	Cells                                                     []Cell // the footprint
	Facing                                                    string
	Rebuild                                                   bool // the blueprint of a lost building
	// Swaps is the building an in-place material swap frame converts (it
	// stands until the frame is built); Replaces the one that must come down
	// first (a door over a wall). 0: none.
	Swaps, Replaces uint64
}

// Plant is one plant: Harvestable now, Designated for harvest, Cut marked
// for cutting; Species its native key.
type Plant struct {
	ID                           uint64
	Species                      string
	X, Y                         int
	Harvestable, Designated, Cut bool
	// ZoneID is the grow zone (Map.GrowZones) the plant stands in, 0 none.
	ZoneID uint16
	// Sown: a grow zone sowed it (a wild plant is not).
	Sown bool
	// BlightKnown distinguishes older projections without native disease
	// facts from a known healthy plant. Blighted is the native Blight>0.
	BlightKnown bool `json:",omitempty" cbor:",omitempty"`
	Blighted    bool `json:",omitempty" cbor:",omitempty"`
}

// ItemStorageFacts is the original fresh-zone filter admission and the
// physical identity of a human corpse/bones. An unknown origin is neither
// proof of a colonist nor permission to dispose of a stranger.
type ItemStorageFacts struct {
	DefaultStorageKnown      bool   `json:",omitempty" cbor:",omitempty"`
	DefaultStockpileAccepted bool   `json:",omitempty" cbor:",omitempty"`
	DefaultDumpAccepted      bool   `json:",omitempty" cbor:",omitempty"`
	CorpsePawn               uint64 `json:",omitempty" cbor:",omitempty"`
	CorpseOriginKnown        bool   `json:",omitempty" cbor:",omitempty"`
	CorpseColonist           bool   `json:",omitempty" cbor:",omitempty"`
}

type Item struct {
	ItemStorageFacts
	ID                               uint64
	Kind                             string
	Count, X, Y                      int
	Forbidden, Unclaimed, HaulMarked bool
	// FreeCount/ReservedCount are the original count claims on this stack.
	// Reserved is true even when only part is claimed. A carried stack may
	// be unreserved but is not loose, obtainable food.
	FreeCount, ReservedCount int
	// StorageZone is the actual native storage zone owning this cell
	// (0 if none, a nonstorage zone or carried), even if its filter
	// rejects the stack. The piece and slot are the
	// original ItemView NST storage-furniture placement.
	StorageZone               uint64
	StoragePiece, StorageSlot uint8
	// Carried: in a pawn's hands. Rotten: spoiled. Urgent: marked to haul
	// before other hauling. Stored: the native storage zone at the item's
	// physical cell admits this exact stack, even without storage furniture.
	// StoragePiece separately retains the original NST furniture slot.
	// FreshDays: how long it keeps at room temperature (-1 never spoils).
	Carried, Rotten, Urgent, Stored bool
	// Carrier is the pawn holding it (0 nobody). DiedAt is the tick a corpse
	// stack's creature died (0 for anything else).
	Carrier uint64
	DiedAt  uint64
	// IsAnimalCorpse: an animal's carcass.
	IsAnimalCorpse bool
	FreshDays      float64
	// Food: it can be eaten; Nutrition is one unit's nutrition (native
	// units); Reserved: part or all of it is claimed by a pawn's job.
	Food      bool
	Nutrition int
	Reserved  bool
	// Condition is the made item's or food's hit points, quality, material
	// and taint (nil for a kind with no condition).
	Condition *ItemCondition
	// WeaponStats is the native definition of this item kind; nil means a nonweapon.
	WeaponStats *TacticalWeaponStats
	// RotElapsed and RotShelf are the native rot clock in full-speed rot
	// ticks: spoiled at RotElapsed >= RotShelf; RotShelf is 0 for a stack that
	// never spoils (dried, or a kind without a shelf life). RotPermille is
	// the progress, 0..1000 (1000 spoiled; 0 for a never-spoiling stack).
	RotElapsed, RotShelf, RotPermille int
}

// StorageConfig is the original native settings of a storage zone. A nil
// Config on Stockpile is unknown (old sources or a non-storage zone),
// not unrestricted or unreferenced. The existing Cells list is the complete
// native footprint. BillReferenced includes suspended and completed bills
// and linked destinations, without disclosing any hidden bench identity.
type StorageConfig struct {
	Special                       zone.Special
	DefaultSettings, CustomFilter bool
	Group, Building               uint64
	Profile                       string
	BillReferenced                bool
}

type Stockpile struct {
	Config   *StorageConfig `json:"Config,omitempty" cbor:"Config,omitempty"`
	ID       uint64
	Kind     string
	Priority int
	Cells    [][2]int
	// Name is the player's name ("" default); Allowed the allowed filter
	// nodes (compact); Stored stacks of Capacity.
	Name             string
	Allowed          []string
	Stored, Capacity int
}
type Rock struct {
	X, Y       int
	Stone, Ore string
	MineMarked bool
	// Smoothed: a worked rock wall (rock_smooth), which mining no longer takes.
	Smoothed bool
	// Visible: the cell is explored (not fogged), so it can be marked.
	Visible bool
}
type Room struct {
	ID, Cells                    int
	Role                         string
	Roofed                       float64
	Temp, Beauty, Impressiveness int
}
type Research struct {
	// ID is the actual run-local project identifier used by SetResearch.
	// Zero is a valid project; BenchTier is the original native enum.
	ID, BenchTier             uint8
	Name                      string
	Done, Available, Selected bool
	// Unlocks are what finishing it opens, in words ("drying rack").
	Unlocks []string
}

// ResearchBench is the native current bench and original standing work
// spot, not a promise that a particular actor may reach or use it.
// Bits in CompatibleTiers are native CanWork tier verdicts, including
// the powered linked analyzer. UsableTiers also includes bench power.
type ResearchBench struct {
	ID                                                                 uint64
	Kind                                                               string
	Cell, WorkSpot                                                     Cell
	HasWorkSpot, WorkSpotWalkable, Deconstruct, RequiresPower, Powered bool
	Analyzer                                                           uint64
	AnalyzerPowered                                                    bool
	CompatibleTiers, UsableTiers                                       uint8
	ReservationOwner, WorkSpotOwner                                    uint64
}

type ProjectPart struct {
	Kind, Stuff, Facing string
	X, Y                int
}

type MaterialReserve struct {
	Kind  string
	Count int
}

type InfrastructureDecision struct {
	Facility               string
	Parts                  []ProjectPart
	KeepMaterials          []MaterialReserve
	RequireStablePower     bool
	RequireSameRoofedRoom  bool
	RequireGrowLight       bool
	AvoidAdjacentGrowZones bool
	SearchRadius           int
}

type CropOperation string

const (
	CropPressure       CropOperation = "pressure"
	CropDrop           CropOperation = "drop"
	CropRecord         CropOperation = "record"
	CropResume         CropOperation = "resume"
	CropFinish         CropOperation = "finish"
	CropPause          CropOperation = "pause"
	CropSwitch         CropOperation = "switch"
	CropFoodPlot       CropOperation = "food_plot"
	CropSecondaryPlot  CropOperation = "secondary_plot"
	CropHydroponicPlot CropOperation = "hydroponic_plot"
)

type CropDecision struct {
	At        uint64
	Operation CropOperation
	Zone      uint16
	X, Y      int
	X2, Y2    int
	Species   uint8
	Purpose   string
	Planted   bool
	Shortage  bool
}

type CropSite struct {
	X1, Y1, X2, Y2 int
}

// AnimalTraining is one training skill row of a tame animal.
type AnimalTraining struct {
	Skill                int
	Label                string
	Allowed, On, Learned bool
}

// Animal is a living animal on the map as the colony sees it. Designated:
// marked for hunting or slaughter; Master the colonist it obeys (0 none);
// Pen the pen it is kept in ("" loose).
type AnimalHarvestFacts struct {
	HarvestKnown        bool   `json:",omitempty" cbor:",omitempty"`
	Edible              bool   `json:",omitempty" cbor:",omitempty"`
	MeatKind            string `json:",omitempty" cbor:",omitempty"`
	MeatPotential       int    `json:",omitempty" cbor:",omitempty"`
	CorpseYieldPermille int    `json:",omitempty" cbor:",omitempty"`
	Predator, Explosive bool   `json:",omitempty" cbor:",omitempty"`
}

type Animal struct {
	AnimalHarvestFacts
	ID                                                            uint64
	Species, Stage, Pen                                           string
	X, Y                                                          int
	Female, Adult, Tame, TameMark, Designated, Hostile, Manhunter bool
	Downed, Pregnant, Penned                                      bool
	Food, Health, Wildness, MinHandling                           int
	Master                                                        uint64
	// NeedsVet: a doctor would tend this tame animal now.
	NeedsVet bool
	Training []AnimalTraining
	// Diet is the native diet ("herbivore", "carnivore", ...); Bond the
	// colonist it is bonded to (0 none; tame animals only).
	Diet string
	Bond uint64
	// TameFoodAvailable: free food a handler may bring to tame it lies on
	// the map; TameChancePermille the chance the colony's best handler tames
	// it now (native formula: 0 for a tame animal, one the best handler's
	// Animals level cannot try, or a species that is never tamed).
	TameFoodAvailable  bool
	TameChancePermille int
	// HomeDistance is the cell distance (Chebyshev) to the nearest Home
	// area cell: 0 inside it, -1 when the map has no Home area.
	HomeDistance int
	// Area is its allowed area ref (0 unrestricted, an Area.ID, or
	// command.AreaHome); AreaBound: allowed areas bind it (tame, alive, not
	// penned livestock); Mode its native behaviour ("wandering", "attacking",
	// "fleeing", ...).
	Area      int
	AreaBound bool
	Mode      string
	// TargetID is the native current creature target (0: none). Together
	// with Mode it distinguishes a hunt/attack from idle wildlife.
	TargetID uint64
	// PenTarget is the native pen marker it belongs in (0 none; meaningful
	// for penned-roster species); HomeReachable: its cell can be walked to
	// from the home landing cell; Fogged: its cell is hidden.
	PenTarget     uint64
	HomeReachable bool
	Fogged        bool
	// Leaving, Dormant, Mech and Revenge (percent a wild one turns on whoever
	// hurts it) as the native animal state has them.
	Leaving, Dormant, Mech bool
	Revenge                int
}

// AnimalTaming is the native taming facts of one wild animal (see Animal).
type AnimalTaming struct {
	FoodAvailable  bool
	ChancePermille int
}

// PenSpecies is one species' acceptance in a pen.
type PenSpecies struct {
	Key                 string
	Allow, Male, Female bool
}

// PenConfig is a pen marker's configuration: accepted species and the plant
// species marked for cutting inside.
type PenConfig struct {
	Species []PenSpecies
	AutoCut []string
}

// AnimalCaps caps the tame animals of one species: adult males, adult
// females and young (-1: no cap).
type AnimalCaps struct{ Males, Females, Young int }

// Pen is an animal pen: its marker, whether it is enclosed, the animals in
// it, per-day nutrition grown, demanded and stocked in troughs, and its
// settings.
type Pen struct {
	Marker   uint64
	X, Y     int
	Name     string
	Enclosed bool
	// Cells are the enclosed pen's cells (row-major; none while open) and
	// Troughs the feeding troughs (building ids) serving it.
	Cells                                           []Cell
	Troughs                                         []uint64
	Animals, GrazePerDay, DemandPerDay, TroughStock int
	// TroughContents is what the pen's troughs hold, by who eats it.
	TroughContents TroughContents
	Settings       PenConfig
}

// Pot is a plant pot with the environment a plant choice may depend on:
// Season, air temperature (tenths of a degree C) and growing light
// (permille) at its cell. Plant is "" for an empty pot.
type Pot struct {
	ID     uint64
	X, Y   int
	Plant  string
	Season string
	Air    int
	Light  int
}

type Map struct {
	ID uint32
	// Biome is the map's setting key.
	Biome         string
	Width, Height int
	Pawns         []Pawn
	Residents     int
	// Areas are the allowed areas, AreaSlots how many the colony may have.
	Areas      []Area
	AreaSlots  int
	Buildings  []Building
	Frames     []Frame
	Items      []Item
	Stockpiles []Stockpile
	Rocks      []Rock
	Rooms      []Room
	Research   []Research
	Recipes    []Recipe
	Diets      []DietPolicy
	// Snow is the snow depth per cell and SnowClear 1 per cell in the snow
	// clearing area (row-major, Width wide); nil when the map has none.
	Snow, SnowClear []uint8
	// Home is 1 per cell inside the Home area (row-major, Width wide);
	// HomeAuto: the area expands automatically.
	Home     []uint8
	HomeAuto bool
	Animals  []Animal
	Pens     []Pen
	// Raiders are the strangers the map tracks (prison.go).
	Raiders     []RaiderFact
	VisitGroups []VisitGroup
	Pots        []Pot
	CropSites   []CropSite
	// Plants are every plant on the map, wild or sown.
	Plants []Plant
	// GrowZones are the map's grow zones (food_read.go).
	GrowZones []GrowZone
	// Work, Recreation, Situation and Tactical are the native facts of the
	// colony's work, rest, environment and combat (worklife.go, tactical.go).
	Work MapWork
	// DailyMeanTempTenths is today's mean outdoor temperature (tenths of a
	// degree C); Refills the buildings asking to be refilled; Inventory what
	// lies on the map, by item kind.
	DailyMeanTempTenths int
	// OutdoorTemp is the outdoor temperature now (tenths of a degree C).
	OutdoorTemp  int
	Refills      []RefillDemand
	Inventory    []InventoryRow
	Recreation   RecreationFacts
	Situation    SituationFacts
	Tactical     Tactical
	PowerNets    []PowerNet
	Locked       []string
	HomeFire     bool
	Powered      bool
	HomeX, HomeY int
	// HomeCenter is the middle of the Home area (the landing spot while
	// there is none); FireCells are the burning cells; HostileCells those
	// held by hostile pawns and hostile buildings.
	HomeCenter              Cell
	FireCells, HostileCells []Cell
	// The first API slice has no pathing-region query: intentionally absent.
	ColonistRegions []int32
}

// ColonistRegionsAt reads a movement component without exposing writable
// storage; -1 indicates blocked or out of bounds.
func (m Map) ColonistRegionsAt(x, y int) int32 {
	if uint(x) >= uint(m.Width) || uint(y) >= uint(m.Height) || len(m.ColonistRegions) != m.Width*m.Height {
		return -1
	}
	return m.ColonistRegions[y*m.Width+x]
}

// World is the explicitly requested standalone value snapshot. Everything on it is
// detached; Probe answers on-demand questions about the native rules (too
// large or too specific to copy into every snapshot) from the same tick.
type World struct {
	Tick uint64
	Maps []Map
	// ApparelPolicies are the colony's apparel policies (not per map).
	ApparelPolicies []ApparelPolicy
	// Expeditions are the colony's caravans, settlements, quests and
	// letters (not per map).
	Expeditions Expeditions
	// Calendar, Wealth and Seed: the native date, the colony wealth and the
	// world seed at this tick.
	Calendar Calendar
	Wealth   int
	Seed     uint64
	// Colonists is every colonist of the colony, on a map or off it; each
	// Map.Residents counts the living ones standing on that map.
	Colonists int
	// WorldPawns are the known people not standing on any map.
	WorldPawns []WorldPawn
	Probe      Probe
}

// WorldPawn is a person off the map. State is "off_map" (remembered; may be
// brought back by a visitor group naming it), "caravan", "kidnapped",
// "escaped", "dead" or another native place; Stashed pawns are kept by the
// world-pawn pass at Map, X, Y (Holder: who carries them, 0 none).
type WorldPawn struct {
	// Colonist identifies a colony member, including caravan and
	// kidnapped residents, without making a S1 protected-resident policy.
	Colonist, Prisoner bool
	Native             ResidentWork
	ID                 uint64
	Name               string
	Alive              bool
	State              string
	Faction            int
	Stashed            bool
	Holder             uint64
	CaravanID          uint64 // confirmed membership, distinct from Holder (kidnapper or casket)
	// Actual native fatal guard for a retained resident body. Remembered
	// identity without a body does not attest GuardOff or a protected state.
	FatalGuardKnown   bool
	FatalGuardMode    uint8
	BioKnown          bool     `json:",omitempty" cbor:",omitempty"`
	AgeDays           int      `json:",omitempty" cbor:",omitempty"`
	BiologicalAgeRate int32    `json:",omitempty" cbor:",omitempty"`
	TraitKeys         []string `json:",omitempty" cbor:",omitempty"`
	Map               uint32
	X, Y              int
	// Health is the body of a stashed colonist (nil for anyone else): what a
	// module that sent it away needs to heal it and decide its return.
	Health *WorldPawnHealth
}

// Clone prevents a provider from modifying another provider's view.
func (v World) Clone() World {
	out := World{Tick: v.Tick, Calendar: v.Calendar, Wealth: v.Wealth, Seed: v.Seed, Colonists: v.Colonists,
		Maps: make([]Map, len(v.Maps)), ApparelPolicies: slices.Clone(v.ApparelPolicies), WorldPawns: slices.Clone(v.WorldPawns),
		Expeditions: v.Expeditions.Clone(), Probe: v.Probe}
	for i := range out.WorldPawns {
		out.WorldPawns[i] = out.WorldPawns[i].Clone()
	}
	for i := range out.ApparelPolicies {
		out.ApparelPolicies[i].Allowed = slices.Clone(out.ApparelPolicies[i].Allowed)
		out.ApparelPolicies[i].Stuffs = slices.Clone(out.ApparelPolicies[i].Stuffs)
	}
	for i, m := range v.Maps {
		m.Areas = slices.Clone(m.Areas)
		for j := range m.Areas {
			m.Areas[j].Mask = slices.Clone(m.Areas[j].Mask)
		}
		m.Pawns = slices.Clone(m.Pawns)
		m.VisitGroups = make([]VisitGroup, len(v.Maps[i].VisitGroups))
		for j, vg := range v.Maps[i].VisitGroups {
			m.VisitGroups[j] = vg.Clone()
		}
		for j := range m.Pawns {
			m.Pawns[j].Native = m.Pawns[j].Native.Clone()
			m.Pawns[j].Apparel = slices.Clone(m.Pawns[j].Apparel)
			m.Pawns[j].ApparelForced = slices.Clone(m.Pawns[j].ApparelForced)
			m.Pawns[j].Schedule = slices.Clone(m.Pawns[j].Schedule)
			m.Pawns[j].Worn = slices.Clone(m.Pawns[j].Worn)
			m.Pawns[j].Medical.Surgeries = slices.Clone(m.Pawns[j].Medical.Surgeries)
		}
		m.FireCells, m.HostileCells = slices.Clone(m.FireCells), slices.Clone(m.HostileCells)
		m.Buildings = slices.Clone(m.Buildings)
		for j := range m.Buildings {
			m.Buildings[j].Cells = slices.Clone(m.Buildings[j].Cells)
			m.Buildings[j].Bills = slices.Clone(m.Buildings[j].Bills)
			for k := range m.Buildings[j].Bills {
				m.Buildings[j].Bills[k].IngredientAllowed = maps.Clone(m.Buildings[j].Bills[k].IngredientAllowed)
				if guard := m.Buildings[j].Bills[k].Guard; guard != nil {
					c := *guard
					m.Buildings[j].Bills[k].Guard = &c
				}
			}
		}
		m.Snow, m.SnowClear, m.Home = slices.Clone(m.Snow), slices.Clone(m.SnowClear), slices.Clone(m.Home)
		m.Animals = slices.Clone(m.Animals)
		for j := range m.Animals {
			m.Animals[j].Training = slices.Clone(m.Animals[j].Training)
		}
		m.Pens = slices.Clone(m.Pens)
		for j := range m.Pens {
			m.Pens[j].Cells, m.Pens[j].Troughs = slices.Clone(m.Pens[j].Cells), slices.Clone(m.Pens[j].Troughs)
			m.Pens[j].Settings.Species = slices.Clone(m.Pens[j].Settings.Species)
			m.Pens[j].Settings.AutoCut = slices.Clone(m.Pens[j].Settings.AutoCut)
		}
		m.Diets = slices.Clone(m.Diets)
		for j := range m.Diets {
			m.Diets[j].Allow = slices.Clone(m.Diets[j].Allow)
		}
		m.Recipes = slices.Clone(m.Recipes)
		for j := range m.Recipes {
			m.Recipes[j].Benches = slices.Clone(m.Recipes[j].Benches)
			m.Recipes[j].Inputs = slices.Clone(m.Recipes[j].Inputs)
			for k := range m.Recipes[j].Inputs {
				m.Recipes[j].Inputs[k].Kinds = slices.Clone(m.Recipes[j].Inputs[k].Kinds)
			}
			if a := m.Recipes[j].Product.Apparel; a != nil {
				c := *a
				m.Recipes[j].Product.Apparel = &c
			}
			if w := m.Recipes[j].Product.Weapon; w != nil {
				c := *w
				m.Recipes[j].Product.Weapon = &c
			}
		}
		m.Frames = slices.Clone(m.Frames)
		for j := range m.Frames {
			m.Frames[j].Cells = slices.Clone(m.Frames[j].Cells)
		}
		m.Items = slices.Clone(m.Items)
		for j := range m.Items {
			if c := m.Items[j].Condition; c != nil {
				cc := *c
				m.Items[j].Condition = &cc
			}
		}
		m.Inventory = slices.Clone(m.Inventory)
		m.Refills = slices.Clone(m.Refills)
		for j := range m.Refills {
			m.Refills[j].Fuels = slices.Clone(m.Refills[j].Fuels)
		}
		m.Stockpiles = slices.Clone(m.Stockpiles)
		for j := range m.Stockpiles {
			m.Stockpiles[j].Cells = slices.Clone(m.Stockpiles[j].Cells)
			m.Stockpiles[j].Allowed = slices.Clone(m.Stockpiles[j].Allowed)
			if c := m.Stockpiles[j].Config; c != nil {
				cc := *c
				m.Stockpiles[j].Config = &cc
			}
		}
		m.Rocks = slices.Clone(m.Rocks)
		// Room.Cells is a scalar count; cloning Rooms detaches each value.
		m.Rooms = slices.Clone(m.Rooms)
		m.Research = slices.Clone(m.Research)
		for j := range m.Research {
			m.Research[j].Unlocks = slices.Clone(m.Research[j].Unlocks)
		}
		m.Pots = slices.Clone(m.Pots)
		m.CropSites = slices.Clone(m.CropSites)
		m.Plants = slices.Clone(m.Plants)
		m.GrowZones = slices.Clone(m.GrowZones)
		for j := range m.GrowZones {
			m.GrowZones[j].Cells = slices.Clone(m.GrowZones[j].Cells)
		}
		m.ColonistRegions = slices.Clone(m.ColonistRegions)
		m = m.CloneWorklifeFacts()
		m.Recreation = m.Recreation.Clone()
		m.Situation = m.Situation.Clone()
		m.Tactical = m.Tactical.Clone()
		m.PowerNets = slices.Clone(m.PowerNets)
		out.Maps[i] = m
	}
	return out
}

type registered struct {
	provider Provider
	manifest Manifest
	caps     map[Capability]bool
	holder   StateHolder // the provider's live-state interface, when it has one (state_holder.go)
	tx       StateTx     // its commit/rollback hook, when it has one (state_holder.go)
}

type Registry struct {
	providers []registered
	states    map[string]StoredState
	failures  []Failure
	// failuresTick is the due tick failures belong to: modules stepped one
	// after another within a tick add to it, a later tick starts afresh.
	failuresTick uint64
	// eventSeq numbers each event delivery in order, including completed
	// and unobserved deliveries. The native save retains its watermark.
	eventSeq uint64
	// Woken cadences suppress a same-tick interval call for the same map/entity.
	woken wakeLedger
	// Deadline queues are populated only by accepted one-shot proposals.
	deadlines       map[string]*deadlineQueue
	deadlineModules map[string]string
	// Registration-time module interest avoids scanning manifests each tick.
	tickInterest map[string]tickInterest
	// OnReject, when set, is told of every command a refused proposal held:
	// the provider and why the gate refused it ("capability_denied",
	// "too_many_commands", "state_too_large" or "gate_refused").
	OnReject func(provider string, c command.Command, reason string)
}

func NewRegistry() *Registry { return &Registry{states: make(map[string]StoredState)} }

// CloneStates detaches both the entry slice and each provider-owned byte blob.
func CloneStates(in []StoredState) []StoredState {
	out := slices.Clone(in)
	for i := range out {
		out[i].Data = slices.Clone(in[i].Data)
		out[i].Deferred = cloneEvents(in[i].Deferred)
	}
	return out
}

func validID(s string) bool {
	if len(s) < 3 || len(s) > 128 || !strings.Contains(s, ".") {
		return false
	}
	for _, segment := range strings.Split(s, ".") {
		if segment == "" {
			return false
		}
		for _, r := range segment {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
				continue
			}
			return false
		}
	}
	return true
}

// capabilitiesOf lists the capabilities that each permit command kind k;
// holding any one of them lets a provider propose it. A kind in no list
// (dev commands, ModCommand, ...) is never a provider's to propose.
func capabilitiesOf(k command.Kind) []Capability {
	switch k {
	case command.DesignateBuild:
		return []Capability{PlaceFrames, SwapMaterials}
	case command.DesignateMine:
		return []Capability{DesignateMines}
	case command.DesignateDeconstruct:
		return []Capability{DesignateDeconstructs}
	case command.SetBill, command.AddBill, command.ConfigureBill, command.SetBillIngredient, command.RemoveBill, command.ReorderBill, command.SetStorageSource:
		return []Capability{ConfigureBills}
	case command.SetSchedule:
		return []Capability{ManageSchedules}
	case command.AssignBedOwner: // native bed owner change, never providerless
		return []Capability{ManageBuilding}
	case command.Undesignate:
		return []Capability{ManageMining}
	case command.DesignateSnowClear, command.DesignateHome, command.SetHomeAuto,
		command.PaintArea, command.CreateArea, command.DeleteArea, command.InvertArea, command.RenameArea, command.AssignArea:
		return []Capability{ManageAreas}
	case command.SetMedicalCare, command.SetDefaultCare, command.SetSelfTend, command.EmergencyTend, command.SetBedMedical, command.SetPawnBedRest:
		return []Capability{ManageMedical}
	case command.Capture, command.Arrest, command.ReleasePrisoner, command.SetPrisonerMode, command.SetBedForPrisoners:
		return []Capability{ManagePrisoners}
	case command.SetApparelPolicy, command.EditApparelPolicy, command.ClearForcedApparel, command.MarkUnload:
		return []Capability{ManageApparel}
	case command.DesignateHunt, command.DesignateTame, command.DesignateSlaughter, command.ReleaseAnimal, command.SetTraining, command.SetAnimalMaster,
		command.SetTroughFilter, command.DesignatePen, command.SetPenSettings, command.SetAutoSlaughter:
		return []Capability{ManageAnimals}
	case command.SetZoneSow, command.SetZoneCut, command.SetZoneCrop, command.DesignateGrowZone:
		return []Capability{ManageCrops}
	case command.DeleteZone, command.DesignateDeleteZone, command.RenameZone, command.ExpandZone, command.RemoveZoneCells,
		command.SetStockpileSpecial, command.PasteStockpile:
		return []Capability{ConfigureHaul}
	case command.SetHaulMark, command.DesignateStockpile, command.SetZonePriority, command.BehaviorStorage, command.SetStockpileFilter, command.SetForbidden, command.HaulUrgently:
		return []Capability{ConfigureHaul}
	case command.DraftPawn, command.MovePawn, command.AttackPawn, command.RetreatRaidGroup, command.SetTurretHold, command.SetMortarTarget, command.ClearMortarTarget:
		return []Capability{ControlTactics}
	case command.BehaviorCrops:
		return []Capability{ManageCrops}
	case command.BehaviorInfrastructure:
		return []Capability{ManageInfrastructure}
	case command.BehaviorAssignPatient:
		return []Capability{ControlMedical}
	case command.SetWorkPriority:
		return []Capability{ManageWorkPriorities}
	case command.SetPotPlant:
		return []Capability{ManagePots}
	case command.DesignateSmooth, command.CancelFrame, command.DesignateRoof, command.DesignateRemoveRoof,
		command.DesignateClearRoofArea, command.DesignateClearNoRoofArea, command.SetThermostat,
		command.SetDoorHoldOpen, command.SetPowerWanted, command.ReconnectPower, command.DesignateCancel, command.DesignateClaim:
		return []Capability{ManageBuilding}
	case command.SetResearch:
		return []Capability{ManageResearch}
	case command.FormCaravan, command.CaravanReturn, command.RecoverCargoToCaravan, command.CaravanTravel, command.CaravanReform,
		command.EnterMap, command.AttackSettlement, command.SettleHere, command.AbandonMap,
		command.EncounterAnswer, command.AcceptQuest, command.DismissQuest, command.RestoreQuest,
		command.FulfilRequest, command.Negotiate, command.SetRewardPref,
		command.AnswerLetter, command.AcceptLetter, command.DismissLetter, command.DismissVisitorGroup:
		return []Capability{ManageExpeditions}
	case command.ProposeTrade, command.CloseTrade, command.CommsCallTrader, command.CommsGift,
		command.CommsRequestCaravan, command.CommsRequestAid, command.CloseComms:
		return []Capability{ManageTrade}
	case command.FireIncident, command.DamageBuilding, command.InjurePawn, command.PostChoiceLetter,
		command.SetRaidStealCap, command.SetRaidDamageCap:
		return []Capability{ManageIncidents}
	case command.ReturnStashedPawn: // an incident's rescue and the pawn-fate return are the same command
		return []Capability{ManageIncidents, ControlPawnFate}
	case command.SetBiologicalAge, command.SetPawnTrait:
		return []Capability{EditPawnBio}
	case command.SetFatalGuard, command.StashPawn, command.HealPawn, command.TendPawn, command.AddMoodMemory, command.RemovePawnConditions:
		return []Capability{ControlPawnFate}
	case command.OfferJoin:
		return []Capability{ManageExpeditions}
	case command.AddOperation, command.ReorderOperation, command.RemoveOperation, command.SetDrugPolicy:
		return []Capability{ManageMedical}
	case command.SetFoodPolicy, command.EditFoodPolicy:
		return []Capability{ManageFood}
	case command.RenamePawn:
		return []Capability{RenamePawns}
	case command.SetFireAtWill, command.SetHoldPosition, command.PopSmokepop, command.SetThreatResponse:
		return []Capability{ControlTactics}
	case command.Prioritize, command.DesignateHarvest, command.DesignateCut:
		return []Capability{ControlJobs}
	case command.ScriptMessage:
		return []Capability{PostMessages}
	case command.ScriptSpawn:
		return []Capability{SpawnItemsCap}
	}
	return nil
}

// permits reports whether the provider holds a capability for command c.
func (e registered) permits(c command.Command) bool { return Permits(e.caps, c) }

// Permits is the one capability gate of every runtime, Go provider or
// Starlark script: whether caps hold a capability for command c.
// Undesignate requires the capability for the specific mark; Prioritize with
// OrderTrade or OrderUseComms opens trade or comms (ManageTrade), any other
// Prioritize is a forced job (ControlJobs).
func Permits(caps map[Capability]bool, c command.Command) bool {
	switch {
	case c.Kind == command.Undesignate && c.Order == command.OrderDeconstruct:
		return caps[DesignateDeconstructs]
	case c.Kind == command.Undesignate && c.Order == command.OrderTame:
		return caps[ManageAnimals]
	case c.Kind == command.Undesignate && c.Order != command.OrderMine:
		return false
	case c.Kind == command.Prioritize && (c.Order == command.OrderTrade || c.Order == command.OrderUseComms):
		return caps[ManageTrade] || caps[ControlJobs]
	case c.Kind == command.FireIncident && c.Mode != command.GuardOff: // the arrivals' fatal guard is a pawn-fate power too
		return caps[ManageIncidents] && caps[ControlPawnFate]
	case c.Kind == command.FireIncident && c.Name == "party" && c.Payload == "":
		return caps[ManageIncidents] || caps[ManageGatherings]
	}
	for _, k := range capabilitiesOf(c.Kind) {
		if caps[k] {
			return true
		}
	}
	return false
}

func allowedCapability(c Capability) bool {
	switch c {
	case ReadWorld, ProposeCommands, PlaceFrames, SwapMaterials, DesignateMines, DesignateDeconstructs, ConfigureBills, ConfigureHaul, ControlTactics, ManageCrops, ManageInfrastructure, SubscribeEvents, PostMessages, SpawnItemsCap, ControlMedical, ManageWorkPriorities, ManagePots, ManageAnimals, ManageApparel, ManagePrisoners, ManageMedical, ManageAreas, ManageSchedules, ManageMining, ManageBuilding, ManageResearch, ManageExpeditions, ManageTrade, ControlJobs, ManageIncidents, ManageGatherings, ManageFood, RenamePawns, ControlPawnFate, EditPawnBio, ValidateModCommands:
		return true
	}
	return false
}

func (r *Registry) Register(p Provider) error {
	if p == nil || reflect.ValueOf(p).Kind() == reflect.Ptr && reflect.ValueOf(p).IsNil() {
		return fmt.Errorf("behavior: nil provider")
	}
	m := p.Manifest()
	if !validID(m.ID) || m.StateVersion == 0 {
		return fmt.Errorf("behavior: invalid manifest for %q", m.ID)
	}
	caps := make(map[Capability]bool, len(m.Capabilities))
	for _, c := range m.Capabilities {
		if !allowedCapability(c) || caps[c] {
			return fmt.Errorf("behavior %s: unsupported or duplicated capability %q", m.ID, c)
		}
		caps[c] = true
	}
	if !caps[ReadWorld] || !caps[ProposeCommands] {
		return fmt.Errorf("behavior %s: read and command capabilities are required", m.ID)
	}
	_, validates := p.(CommandValidator)
	if validates != caps[ValidateModCommands] {
		return fmt.Errorf("behavior %s: validator and %s capability must be declared together", m.ID, ValidateModCommands)
	}
	if validates {
		if _, ok := p.(CommandHandler); !ok {
			return fmt.Errorf("behavior %s: validator requires CommandHandler", m.ID)
		}
	}
	if err := checkEvents(p, m, caps); err != nil {
		return err
	}
	if err := checkCadences(p, m, caps); err != nil {
		return err
	}
	for _, e := range r.providers {
		if e.manifest.ID == m.ID {
			return fmt.Errorf("behavior: duplicate provider %s", m.ID)
		}
	}
	if r.states == nil {
		r.states = make(map[string]StoredState)
	}
	st, saved := r.states[m.ID]
	if saved {
		if st.Version > m.StateVersion {
			return fmt.Errorf("behavior %s: state version %d is newer than %d", m.ID, st.Version, m.StateVersion)
		}
		if st.Version < m.StateVersion {
			mig, ok := p.(Migrator)
			if !ok {
				return fmt.Errorf("behavior %s: missing migration %d -> %d", m.ID, st.Version, m.StateVersion)
			}
			data, err := mig.Migrate(st.Version, slices.Clone(st.Data))
			if err != nil {
				return fmt.Errorf("behavior %s: migrate: %w", m.ID, err)
			}
			st.Version, st.Data = m.StateVersion, slices.Clone(data)
		}
	} else {
		st = StoredState{ID: m.ID, Version: m.StateVersion}
	}
	holder, _ := p.(StateHolder)
	if holder != nil && saved {
		if err := restoreInto(holder, st.Data); err != nil {
			return fmt.Errorf("behavior %s: restore state: %w", m.ID, err)
		}
	}
	r.states[m.ID] = st
	tx, _ := p.(StateTx)
	r.providers = append(r.providers, registered{provider: p, manifest: m, caps: caps, holder: holder, tx: tx})
	r.noteTickInterest(m)
	return nil
}

func (r *Registry) Restore(values []StoredState) error {
	return r.RestoreAt(values, 0)
}

// RestoreAt restores the native delivery watermark, not a provider-supplied
// event ordinal. Zero is the legacy save format: infer only the existing
// deferred-event floor. An explicit watermark cannot precede deferred work.
func (r *Registry) RestoreAt(values []StoredState, sequence uint64) error {
	if len(r.providers) != 0 {
		return fmt.Errorf("behavior: restore before register")
	}
	states := make(map[string]StoredState, len(values))
	var deferredFloor uint64
	for _, s := range values {
		if !validID(s.ID) || s.Version == 0 {
			return fmt.Errorf("behavior: invalid saved ID or state version %q", s.ID)
		}
		if _, seen := states[s.ID]; seen {
			return fmt.Errorf("behavior: duplicated saved state %s", s.ID)
		}
		var prev uint64
		for _, e := range s.Deferred {
			if !ValidEvent(e) || e.Sequence == 0 || e.Sequence <= prev {
				return fmt.Errorf("behavior: invalid deferred event for %s", s.ID)
			}
			prev = e.Sequence
			deferredFloor = max(deferredFloor, prev)
		}
		s.Data = slices.Clone(s.Data)
		s.Deferred = cloneEvents(s.Deferred)
		states[s.ID] = s
	}
	if sequence != 0 && sequence < deferredFloor {
		return fmt.Errorf("behavior: delivery watermark %d precedes deferred event %d", sequence, deferredFloor)
	}
	r.eventSeq = max(sequence, deferredFloor)
	r.states = states
	return nil
}

// EventSequence is the last durable-order native delivery ordinal, including
// events no longer in a deferred queue. Enrollment-dependent observation
// invalidations are not assigned durable ordinals.
func (r *Registry) EventSequence() uint64 { return r.eventSeq }

// exportRaw is every provider's saved bytes as the registry holds them (a
// StateHolder's are stale: ExportStates takes them live).
func (r *Registry) exportRaw() []StoredState {
	var result []StoredState
	for _, s := range r.states {
		s.Data = slices.Clone(s.Data)
		s.Deferred = cloneEvents(s.Deferred)
		result = append(result, s)
	}
	slices.SortFunc(result, func(a, b StoredState) int { return strings.Compare(a.ID, b.ID) })
	return result
}

// State is provider id's current state (a copy; false: it is not running).
func (r *Registry) State(id string) ([]byte, bool) {
	if r == nil {
		return nil, false
	}
	for _, p := range r.providers {
		if p.manifest.ID == id {
			s, ok := r.states[id]
			if !ok {
				return nil, false
			}
			if p.holder != nil {
				data, err := snapshotOf(p.holder)
				if err != nil {
					r.failures = append(r.failures, Failure{ID: id, Cause: "snapshot state: " + err.Error()})
					return nil, false
				}
				return slices.Clone(data), true
			}
			return slices.Clone(s.Data), true
		}
	}
	return nil, false
}

// SetState replaces provider id's state bytes (its version and deferred
// events stay); false when the provider is not running or data exceeds the
// provider state limit.
func (r *Registry) SetState(id string, data []byte) bool {
	if r == nil || len(data) > MaxStateBytes {
		return false
	}
	for _, p := range r.providers {
		if p.manifest.ID == id {
			if p.holder != nil && restoreInto(p.holder, data) != nil {
				return false
			}
			s := r.states[id]
			s.ID, s.Data = id, slices.Clone(data)
			if s.Version == 0 {
				s.Version = p.manifest.StateVersion
			}
			r.states[id] = s
			return true
		}
	}
	return false
}

func (r *Registry) Missing() []string {
	var out []string
	for _, s := range r.exportRaw() {
		found := false
		for _, p := range r.providers {
			if p.manifest.ID == s.ID {
				found = true
				break
			}
		}
		if !found {
			out = append(out, s.ID)
		}
	}
	return out
}

func (r *Registry) Failures() []Failure { return slices.Clone(r.failures) }

// NotifyMapClosed passes the authoritative map lifecycle through the same
// provider registry. Providers without map-scoped caches need no callback;
// the single game/behaviorhost owner continues closing native lister indexes.
func (r *Registry) NotifyMapClosed(mapID uint32) {
	for _, e := range r.providers {
		if observer, ok := e.provider.(interface{ MapClosed(uint32) }); ok {
			observer.MapClosed(mapID)
		}
	}
}

func propose(p Proposer, v ReadView, state []byte) (out Proposal, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	if err := beginCallback(p); err != nil {
		return Proposal{}, err
	}
	return p.Propose(v, state)
}

// commit is the one gate every proposal passes, Propose's or an event's:
// capabilities, atomic submission, then the state swap. A provider's
// proposal may carry any number of commands (a joiner's whole profile, a
// brush of frames); only the state size is bounded.
func (r *Registry) commit(e registered, tick uint64, proposal Proposal, err error, submit func(string, []command.Command) error) error {
	return r.commitUpTo(e, tick, proposal, err, submit, unlimitedCommands)
}

// MaxPlayerCommands is the cap of a proposal answering a player's ModCommand
// (a brush placing up to a thousand frames in one apply); MaxStateBytes the
// provider state a proposal may store.
const (
	MaxPlayerCommands = 1100
	MaxStateBytes     = 1 << 20
)

// unlimitedCommands is commitUpTo's limit for a provider's own proposal.
const unlimitedCommands = -1

// RejectionReason is an optional error marker for deterministic sandbox
// adapter failures. It changes only the existing command.result receipt
// reason, NEVER the native command-validation or commit decision.
// The registry accepts a closed vocabulary to avoid arbitrary guest strings.
type RejectionReason interface{ RejectionReason() string }

func (r *Registry) commitUpTo(e registered, tick uint64, proposal Proposal, err error, submit func(string, []command.Command) error, limit int) error {
	reason := "gate_refused"
	if err != nil {
		if category, ok := err.(RejectionReason); ok {
			switch category.RejectionReason() {
			case "fuel_exhausted", "guest_trap", "invalid_wasm_call", "invalid_wasm_command":
				reason = category.RejectionReason()
			}
		}
	}
	if err == nil && limit != unlimitedCommands && len(proposal.Commands) > limit {
		err, reason = fmt.Errorf("too many commands: %d", len(proposal.Commands)), "too_many_commands"
	}
	if err == nil {
		err = r.checkDeadlines(e, proposal.Deadlines)
	}
	if err == nil && e.holder != nil && proposal.State != nil {
		err, reason = fmt.Errorf("a StateHolder keeps its state live and returns no state bytes"), "state_from_holder"
	}
	if err == nil && len(proposal.State) > MaxStateBytes {
		err, reason = fmt.Errorf("provider state exceeds 1 MiB"), "state_too_large"
	}
	if err == nil {
		for _, c := range proposal.Commands {
			if !e.permits(c) {
				err, reason = fmt.Errorf("capability denied: command kind %d", c.Kind), "capability_denied"
				break
			}
		}
	}
	// Keep the one native capability/size/deadline/submit gate. A live
	// adapter may settle its already staged effects around this exact
	// atomic submit; it cannot authorize or rewrite a typed command.
	if tx, ok := e.provider.(CallbackTransaction); ok {
		finishErr := tx.FinishCallback(err == nil, func() error {
			if len(proposal.Commands) == 0 {
				return nil
			}
			return submit(e.manifest.ID, proposal.Commands)
		})
		if finishErr != nil {
			if err == nil {
				err = finishErr
			} else {
				err = fmt.Errorf("%w; callback rollback: %v", err, finishErr)
			}
		}
	} else if err == nil && len(proposal.Commands) > 0 {
		err = submit(e.manifest.ID, proposal.Commands)
	}
	if err != nil {
		if r.OnReject != nil {
			for _, c := range proposal.Commands {
				r.OnReject(e.manifest.ID, c, reason)
			}
		}
		r.failures = append(r.failures, Failure{ID: e.manifest.ID, Tick: tick, Cause: err.Error()})
		if e.tx != nil {
			e.tx.RollbackState() // a refused or failed call leaves the live state as it was, as the byte path does
		}
		return err
	}
	if proposal.State != nil {
		old := r.states[e.manifest.ID]
		old.Data = slices.Clone(proposal.State)
		r.states[e.manifest.ID] = old
	}
	if e.tx != nil {
		e.tx.CommitState()
	}
	r.applyDeadlines(e.manifest.ID, proposal.Deadlines)
	return nil
}

// ValidateModCommand calls the matching handler's opt-in, capability-gated
// validator immediately before the authoritative command is dispatched.
// A provider without a validator keeps the existing atomic HandleCommand gate.
func (r *Registry) ValidateModCommand(module, provider string, kind uint16, payload []byte, query func() ReadView) error {
	for _, e := range r.providers {
		if _, ok := e.provider.(CommandHandler); !ok || !inModule(e.manifest.ID, module) || provider != "" && e.manifest.ID != provider {
			continue
		}
		if !e.caps[ValidateModCommands] {
			return nil
		}
		v := e.provider.(CommandValidator) // Register requires the paired capability and interface.
		return validateCommand(v, query(), r.stateArg(e), kind, slices.Clone(payload))
	}
	return nil // absent handlers keep the existing owner rejection path
}

func validateCommand(v CommandValidator, w ReadView, state []byte, kind uint16, payload []byte) (err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("validator panic: %v", x)
		}
	}()
	return v.ValidateCommand(w, state, kind, payload)
}

// HandleModCommand runs a ModCommand through the first CommandHandler of
// module's providers (the one whose ID is provider when that is not empty): the commands it answers with pass commit's gate like
// a proposal's.
func (r *Registry) HandleModCommand(module, provider string, tick uint64, kind uint16, payload []byte, query func() ReadView, submit func(string, []command.Command) error) error {
	for _, e := range r.providers {
		h, ok := e.provider.(CommandHandler)
		if !ok || !inModule(e.manifest.ID, module) || provider != "" && e.manifest.ID != provider {
			continue
		}
		r.beginCall(tick)
		proposal, err := handleCommand(h, query(), r.stateArg(e), kind, payload)
		return r.commitUpTo(e, tick, proposal, err, submit, MaxPlayerCommands)
	}
	return fmt.Errorf("module %q has no provider %q that handles commands", module, provider)
}

func handleCommand(h CommandHandler, w ReadView, state []byte, kind uint16, payload []byte) (out Proposal, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	if err := beginCallback(h); err != nil {
		return Proposal{}, err
	}
	return h.HandleCommand(w, state, kind, slices.Clone(payload))
}

func inModule(id, module string) bool { return module == "" || strings.HasPrefix(id, module+".") }
