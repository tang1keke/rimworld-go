// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/internal/application/game/tradeview"

// Generic construction and plan facts. These are detached, read-only
// descriptions of native building mechanics; providers still propose
// ordinary typed commands through the shared command gate.

const (
	// ManageBuilding authorizes generic construction, roof, power and door
	// controls whose mechanics remain owned by the simulation.
	ManageBuilding Capability = "command.building"
	// ManageResearch authorizes native research selection.
	ManageResearch Capability = "command.research"
	// ManageExpeditions authorizes the native caravan, site, quest and
	// letter commands (expeditions.go).
	ManageExpeditions Capability = "command.expeditions"
	// ManageTrade authorizes the native trade and comms commands.
	ManageTrade Capability = "command.trade"
	// ControlJobs authorizes forced jobs (Prioritize, queued or not) and
	// the harvest and cut marks, the same orders a player gives a colonist.
	ControlJobs Capability = "command.jobs"
	// ManageIncidents authorizes FireIncident: a vanilla incident (raid,
	// trader caravan, visitors, party...) happens now, as the storyteller's.
	ManageIncidents Capability = "command.incident"
	// ManageGatherings authorizes only an unguarded native party request.
	// Other incident effects and protected arrivals still require their
	// original capabilities. Native admission is never bypassed.
	ManageGatherings Capability = "command.gatherings"
	// ManageFood authorizes the food restriction policies.
	ManageFood Capability = "command.food"
	// RenamePawns authorizes RenamePawn: the player's rename dialog.
	RenamePawns Capability = "command.rename"
	// ControlPawnFate authorizes the pawn-fate commands: SetFatalGuard
	// (averts a death), StashPawn, HealPawn, TendPawn and AddMoodMemory.
	ControlPawnFate Capability = "command.pawnfate"
	// EditPawnBio grants explicit biography edits, not pawn fate or health.
	EditPawnBio Capability = "command.edit_pawn_bio"
)

// MaterialCost is one secondary construction material and its required count.
type MaterialCost struct {
	Kind  string
	Count int
}

// ArchitectOption is one kind the colony owner may designate (the core
// Architect catalog, construction.ArchitectDefs): its category, every
// material the core allows (default first), the research that still locks it
// ("" when open) and its footprint size. A locked kind stays listed so a UI
// can show the gate; placement still refuses it.
type ArchitectOption struct {
	Kind, Category string
	Stuffs         []string
	Research       string
	W, H           int
}

// ConstructionMaterial is the native material/research contract for one
// building and one primary material option.
type ConstructionMaterial struct {
	Build, Stuff, Research string
	Cost, Components       int
	// Work is the labour (ticks) building Build in Stuff takes.
	Work         int
	Extra        []MaterialCost
	Buildable    bool
	ResearchDone bool
}

// Ground is the native per-cell construction context. Room preserves the
// engine's room-grid values: -1 outdoors, -2 wall, otherwise a room id.
type Ground struct {
	Terrain                                                              string
	Fogged, Roofed, Walkable, Rock, Water, InHome                        bool
	RoofSupported, RoofPlanBuild, RoofPlanRemove, RoofNoAuto, Smoothable bool
	Room                                                                 int
	Zone                                                                 string
	ZoneID                                                               uint64
	// TerrainWalkable: the terrain itself can be walked (not rock wall or
	// deep water), or a bridge spans it.
	TerrainWalkable bool
	// Fertility is the soil's growth rate in percent (0 nothing grows; a
	// hydroponics basin 280). SeasonGrowable: the cell's room or the day's
	// mean temperature lets crops grow. Growable: a crop could be sown here
	// once any plant is gone (fertile, walkable, in season, lit, nothing
	// built on it).
	Fertility                int
	SeasonGrowable, Growable bool
}

// Footprint is a building's native footprint and optional interaction spot.
type Footprint struct {
	Cells   []Cell
	Spot    Cell
	HasSpot bool
}

// PowerFit describes the live connected network after accounting for the
// proposed building's footprint and demand.
type PowerFit struct {
	Connected        bool
	Capacity, Demand int
	// OperatingDemand replaces only the proposed consumer's current idle
	// demand with its native active draw. Existing committed demand is
	// unchanged. This distinguishes a powered turret at rest from one
	// that can actually operate without a brownout.
	OperatingDemand int `json:",omitempty" cbor:",omitempty"`
}

// LightOutput is a source's live output or its static radius/strength.
type LightOutput struct {
	On       bool
	Radius   int
	Strength float64
}

// Probe exposes read-only native facts to any trusted provider, grouped by
// what they describe. Methods with a map argument query that map without
// changing simulation state or the user's selected map.
type Probe interface {
	MapProbe
	MaterialProbe
	PowerProbe
	ColonyProbe
	StockProbe
	MiningProbe
	TradeProbe
	SiteProbe
}

// MapProbe groups cell facts and grid snapshots.
type MapProbe interface {
	GroundProbe
	GridProbe
}

// GroundProbe is the per-cell construction context and movement.
type GroundProbe interface {
	Ground(mapID uint32, x, y int) (Ground, bool)
	CanPlace(mapID uint32, build, stuff, facing string, x, y int) (bool, string)
	Footprint(build, facing string, x, y int) Footprint
	SeatCells(build, facing string, x, y int) []Cell
	SightLine(mapID uint32, x1, y1, x2, y2 int) bool
	Path(mapID uint32, pawn uint64, x, y int) ([]Cell, bool)
}

// GridProbe is the map's per-cell grids, row-major.
type GridProbe interface {
	WalkGrid(mapID uint32) []bool
	// TerrainGrid is the plain native walkability (g.grid.Walkable), without
	// the colonist door and flap rules WalkGrid applies.
	TerrainGrid(mapID uint32) []bool
	RoomGrid(mapID uint32) []int32
}

// MaterialProbe is what buildings are made of and where goods may go.
type MaterialProbe interface {
	Material(build, stuff string) (ConstructionMaterial, bool)
	Materials(build string) []ConstructionMaterial
	// Architect is the whole catalog the colony owner may designate, in
	// category order, minus what the scenario forbids.
	Architect() []ArchitectOption
	// FreeMaterial is the quantity of kind that is free (carried by no one,
	// not forbidden, unreserved) and reachable from home.
	FreeMaterial(mapID uint32, kind string) int
	BuildInfo(build string) BuildInfo
	// ItemValue is the silver value of item kind (0: unknown), what the
	// theft cap prices a stolen item at (at least 1).
	ItemValue(kind string) int
	// Replaces reports whether building kind want may be placed over a
	// standing have (a door over a wall, a floor over a floor, the same
	// piece in another material).
	Replaces(have, want string) bool
	StorageAllows(mapID uint32, zone uint64, kind string) bool
}

// PowerProbe is electricity, light and climate.
type PowerProbe interface {
	PowerFit(mapID uint32, build, facing string, x, y int) PowerFit
	PowerGenerating(mapID uint32) bool
	Shining(mapID uint32, building uint64) LightOutput
	LightStats(build string) LightOutput
	Temperature(mapID uint32, x, y int) int
	// DailyMeanForecast is the daily mean outdoor temperature (tenths of a
	// degree C) of today and the next days-1 days.
	DailyMeanForecast(mapID uint32, days int) []int
	// BuildingPower is one completed building's live electrical facts
	// (false: not electrical, off grid or gone).
	BuildingPower(mapID uint32, id uint64) (BuildingPower, bool)
	ReachableFromHome(mapID uint32) []Cell
}

// TacticalReachProbe is an optional facet of Probe: TacticalProbe without each
// pawn's Sight and Cover masks (nil; PawnCellAt then reports no line of sight
// and no cover), which are the costliest part of the probe. Everything else
// is the TacticalProbe value for the same observation.
type TacticalReachProbe interface {
	TacticalReach(mapID uint32) (TacticalProbe, bool)
}

// ColonyProbe is combat, pawn, haul and food facts on map mapID.
type ColonyProbe interface {
	// TacticalProbe is the map's tile, per-pawn area/reach/sight, claim and
	// power facts (tactical.go).
	TacticalProbe(mapID uint32) (TacticalProbe, bool)
	// PawnFacts is one humanlike colonist's work, need, health, diet and
	// reservation facts (pawn_read.go).
	PawnFacts(mapID uint32, pawn uint64) (PawnFacts, bool)
	// HaulFacts is the stacks and storage a hauler can use (haul_read.go).
	// Pawn 0 returns map-wide free, uncarried, unforbidden, home-reachable
	// stock with reservation-aware quantities and no pawn-specific claims.
	HaulFacts(mapID uint32, pawn uint64) (HaulRead, bool)
	// FoodReserve and ForageCandidates are the colony's visible food and the
	// plants a forager could take (food_read.go).
	FoodReserve(mapID uint32) (FoodReserve, bool)
	ForageCandidates(mapID uint32) ([]ForageCandidate, bool)
	// Gatherings is the party can-start test and the running party or
	// wedding (gathering.go).
	Gatherings(mapID uint32) (GatheringFacts, bool)
	// PendingFoodCuts counts the plants marked for cutting that yield food
	// (crop zones included) and the colony can walk to from home.
	PendingFoodCuts(mapID uint32) int
	// BedDemand is the on-map residents (alive, not stashed, positioned) plus
	// those of protected that stand on no map.
	BedDemand(mapID uint32, protected []uint64) int
}

// MiningProbe is the mining and expedition projections.
type MiningProbe interface {
	// Mining is the native roof, claim, reach and stock projection for the
	// pawns named (mining.go); MiningProjectDemand the material a placed
	// project needs.
	Mining(mapID uint32, pawns []uint64) (MiningProjection, bool)
	MiningProjectDemand(mapID uint32, x, y int, parts []ProjectPart) ([]MiningMaterialDemand, error)
	// RouteEstimate is the native caravan route estimate of member to
	// destination (expeditions.go).
	RouteEstimate(member uint64, destination int) RouteEstimate
}

// TradeProbe is trade and radio.
type TradeProbe interface {
	// TradeComms is the live market, visitor, inventory, orbital and
	// session facts (trade_read.go); TradePreview and CommsPreview are one
	// negotiator's or operator's priced session view.
	TradeComms() TradeCommsReadModel
	TradePreview(negotiator, trader uint64) (tradeview.Trade, bool)
	// TradeQuote prices offer (the ProposeTrade encoding, trade.EncodeOffer)
	// for negotiator with trader (0: the orbital ship), as a gift or not.
	TradeQuote(negotiator, trader uint64, offer string, gift bool) (TradeQuote, bool)
	CommsPreview(operator, console uint64) (tradeview.Comms, bool)
}

// BuildInfo is the static native definition of a building kind.
type BuildInfo struct {
	Name, Layer, PowerRole, RecipeBench, DefaultStuff string
	Sleeps, Table, Door, Bench, WallHung, BlocksMove  bool
	Toggle, Light                                     bool
	Sleepers, Seats, Draw, Work, WalkPct, FuelWood    int
}

// BuildingPower is one completed building's current power facts.
type BuildingPower struct {
	Role               string
	Net                uint64
	On, Want           bool
	Output, Draw, Use  int
	Charge, CapacityWh int64
	LinkNext           uint64
	Toggle             bool
	// Thermostat is a heater's or cooler's target temperature (tenths of a
	// degree C; HasThermostat false for anything else).
	Thermostat    int
	HasThermostat bool
}

// PowerNet is one live native power network.
type PowerNet struct {
	ID                 uint64
	Generation, Demand int
	Stored, CapacityWh int64
	Brownout           bool
}

// SiteProbe is the facts about graves, zones and the ways out of a sealed
// place.
type SiteProbe interface {
	PrisonProbe
	PlanProbe
	// GraveTakes reports grave building grave accepts corpse stack stack
	// (its filter and special filters, as burial uses them); false when
	// either is gone or grave is not a grave or sarcophagus.
	GraveTakes(mapID uint32, grave, stack uint64) bool
	// BurialDestination reads the SAME original graveFor filter/priority/
	// vacancy/reservation/worker reach selection as native assignBury.
	// It returns the selected grave and standing tile for this worker/corpse,
	// without creating a Bury job or claiming either entity. Not a command
	// permission or a promise that a later tick will keep the same slot.
	BurialDestination(mapID uint32, worker, corpse uint64) (grave uint64, x, y int, ok bool)
	// ZoneRefusal is why a zone of kind ("stockpile", "dump", "grow", "pen")
	// cannot claim tile (x, y), "" when it can.
	ZoneRefusal(mapID uint32, kind string, x, y int) string
	// ExitRoute plans pawn's way to (x, y) through the blocks (walls and
	// doors the caller allows to be taken down, each at its work): the
	// pawn's native path query on a cardinal split-tile grid, so every
	// block a route needs pays its own work. ok is false with no route, an
	// unknown pawn or one off the map.
	ExitRoute(mapID uint32, pawn uint64, x, y int, blocks []ExitBlock) (ExitRoute, bool)
}

// ExitBlock is one wall or door a route may go through: its building ID, its
// cell and the work it takes to remove.
type ExitBlock struct {
	ID   uint64
	X, Y int
	Work int
}

// ExitRoute is the blocks a route crosses, in route order, and its cost in
// path-cost units.
type ExitRoute struct {
	Blocks []uint64
	Cost   int
}
