package modapi

// Facet IDs preserve the existing public query facet numbers. Shared (13)
// is an opaque extension, and NativeChanges (78) / OriginalSixRows (79)
// are legacy transport envelopes, not observations. Those IDs have no field catalog.
// Other unassigned IDs are likewise unsupported.
//
// These constants describe data, not grants, subscriptions or writer coverage.
const (
	ObservationFacetSummary               FacetID = 1
	ObservationFacetPawns                 FacetID = 2
	ObservationFacetItems                 FacetID = 3
	ObservationFacetBuildings             FacetID = 4
	ObservationFacetConstruction          FacetID = 5
	ObservationFacetProduction            FacetID = 6
	ObservationFacetEcology               FacetID = 7
	ObservationFacetAreas                 FacetID = 8
	ObservationFacetTactical              FacetID = 9
	ObservationFacetVisitsWorld           FacetID = 10
	ObservationFacetEnvironment           FacetID = 11
	ObservationFacetQuests                FacetID = 12
	ObservationFacetMasks                 FacetID = 14
	ObservationFacetMapWork               FacetID = 15
	ObservationFacetPawnSurvival          FacetID = 16
	ObservationFacetResearch              FacetID = 17
	ObservationFacetFoodForage            FacetID = 18
	ObservationFacetFoodStock             FacetID = 19
	ObservationFacetBuildingSites         FacetID = 20
	ObservationFacetSafetyFire            FacetID = 21
	ObservationFacetFoodEaters            FacetID = 64
	ObservationFacetMedicalFacts          FacetID = 65
	ObservationFacetGearFacts             FacetID = 66
	ObservationFacetTradeState            FacetID = 67
	ObservationFacetTradeQuote            FacetID = 68
	ObservationFacetStockFacts            FacetID = 70
	ObservationFacetLivestock             FacetID = 71
	ObservationFacetPawnHaul              FacetID = 72
	ObservationFacetCaravanRoute          FacetID = 73
	ObservationFacetStockSource           FacetID = 74
	ObservationFacetFoodOpportunity       FacetID = 75
	ObservationFacetPawnAdapter           FacetID = 76
	ObservationFacetVisiblePlants         FacetID = 77
	ObservationFacetTacticalReach         FacetID = 80
	ObservationFacetConfiguration         FacetID = 81
	ObservationFacetMapStock              FacetID = 82
	ObservationFacetEcologyAux            FacetID = 83
	ObservationFacetBuildingDetails       FacetID = 84
	ObservationFacetGroundFacts           FacetID = 85
	ObservationFacetPatientMeals          FacetID = 86
	ObservationFacetStorageDestinations   FacetID = 87
	ObservationFacetBurialDestinations    FacetID = 88
	ObservationFacetClimate               FacetID = 89
	ObservationFacetHomeReach             FacetID = 90
	ObservationFacetPlacementFacts        FacetID = 91
	ObservationFacetSightFacts            FacetID = 92
	ObservationFacetRecreationJobs        FacetID = 93
	ObservationFacetFireCells             FacetID = 94
	ObservationFacetTacticalCells         FacetID = 95
	ObservationFacetTacticalAccess        FacetID = 96
	ObservationFacetMiningSites           FacetID = 97
	ObservationFacetMaterialFacts         FacetID = 98
	ObservationFacetWoodCut               FacetID = 99
	ObservationFacetPawnOperational       FacetID = 100
	ObservationFacetPawnOpinions          FacetID = 101
	ObservationFacetPawnPaths             FacetID = 102
	ObservationFacetTradeOrderReadiness   FacetID = 103
	ObservationFacetPowerPlanBudget       FacetID = 104
	ObservationFacetHuntTargetReadiness   FacetID = 105
	ObservationFacetCurrentGroundFacts    FacetID = 106
	ObservationFacetCurrentPlacementFacts FacetID = 107
	ObservationFacetProspectivePawnPaths  FacetID = 108
	ObservationFacetExitAccess            FacetID = 109
	ObservationFacetLightRooms            FacetID = 110
	ObservationFacetLightSamples          FacetID = 111
	ObservationFacetCommsPreview          FacetID = 112
	ObservationFacetPrisonCapture         FacetID = 113
	ObservationFacetPrisonCurrent         FacetID = 114
	ObservationFacetConstructionOptions   FacetID = 115
	ObservationFacetBedDemand             FacetID = 116
	ObservationFacetGuestCare             FacetID = 117
	ObservationFacetCombatPairs           FacetID = 118
	ObservationFacetTimedPawnPaths        FacetID = 119
	ObservationFacetPawnSight             FacetID = 120
	ObservationFacetPawnClinical          FacetID = 121
)

// Paths use the existing public typed payload shape, not a legacy page
// wrapper. For aggregate facets a leading collection field (e.g. Frames)
// identifies the row's component. For the selected scalar-row facets the
// row itself is the root. Page-only Map/Tick/SourceKnown/Total/AuxiliaryIncluded
// are transport metadata; a typed fact's own ID, Map, Tick or known flag is
// retained as a field when it is part of that row. Selected variants remain
// separate facets; a selected subset never asserts a complete census.
//
// Bit assignments are explicit, stable and append-only per facet. Collections
// grouped as atomic values are independently requested only at that path.
// A producer cannot read other paths under the guise of returning one family.
var observationFamilies = map[FacetID][]ObservationFamily{
	ObservationFacetSummary: {
		observationFamily(0, "map", "Map.ID", "Map.Tile", "Map.Kind", "Map.Biome", "Map.Width", "Map.Height", "MapIDs"),
		observationFamily(1, "population", "Map.Residents", "Colonists"),
		observationFamily(2, "threat", "Map.Threat"),
		observationFamily(3, "calendar", "Calendar"),
		observationFamily(4, "wealth", "Wealth"),
		observationFamily(5, "seed", "Seed"),
		observationFamily(6, "apparel_policy", "ApparelPolicies"),
		observationFamily(7, "food_reserve", "FoodReserve"),
		observationFamily(8, "gatherings", "Gatherings"),
	},
	ObservationFacetPawns: {
		observationFamily(0, "identity", "Pawn.ID", "Pawn.Name", "Facts.ID", "Facts.Map", "Facts.Name"),
		observationFamily(1, "position", "Pawn.X", "Pawn.Y", "Facts.X", "Facts.Y"),
		observationFamily(2, "membership", "Pawn.Alive", "Pawn.Colonist", "Pawn.Prisoner", "Pawn.Slave", "Facts.Colonist", "Facts.Visitor", "Facts.Alive", "Facts.HomeVisibleKnown", "Facts.HomeVisible"),
		observationFamily(3, "draft", "Pawn.Drafted", "Facts.Drafted"),
		observationFamily(4, "prison", "Pawn.SuppressionLow", "Pawn.PrisonMode", "Pawn.NextVisit"),
		observationFamily(5, "bed", "Pawn.HasBed"),
		observationFamily(6, "apparel", "Pawn.NoTorsoClothing", "Pawn.NoLegClothing", "Pawn.Apparel", "Pawn.ApparelForced", "Pawn.ApparelPolicy", "Pawn.Worn"),
		observationFamily(7, "area", "Pawn.Area"),
		observationFamily(8, "job", "Pawn.Job", "Pawn.Native.Job", "Pawn.Native.JobState", "Pawn.Native.JobActive", "Pawn.Native.OrderDue", "Pawn.State.QueuedOrders", "Facts.Job.Kind", "Facts.Job.State", "Facts.Job.Failure", "Facts.Job.KindID", "Facts.Job.Source", "Facts.Job.Active", "Facts.Job.Forced", "Facts.Job.Idle", "Facts.Job.Eating", "Facts.Job.BillBench", "Facts.Job.BillRecipe", "Facts.Job.HaulKind", "Facts.Job.Target", "Facts.Job.Carry", "Facts.Job.Destination", "Facts.Job.TargetX", "Facts.Job.TargetY", "Facts.Job.DestinationX", "Facts.Job.DestinationY", "Facts.Job.WorkLeft", "Facts.Job.Count", "Facts.Job.BillIndex"),
		observationFamily(9, "work", "Pawn.Native.Work", "Pawn.CanConstruct", "Pawn.CanMine", "Pawn.CanHaul", "Pawn.CanCraft", "Pawn.CookReady", "Pawn.CraftReady", "Pawn.DoctorReady", "Pawn.Idle", "Facts.Work"),
		observationFamily(10, "skills", "Pawn.Native.Skills", "Pawn.MedicineSkill", "Facts.Skills"),
		observationFamily(11, "activity", "Pawn.Native.Asleep", "Pawn.Native.Standing", "Pawn.Native.Breaking", "Facts.CanTalk", "Facts.Asleep", "Facts.Breaking", "Facts.Break"),
		observationFamily(12, "needs", "Pawn.Native.Hungry", "Pawn.State.Hunger", "Pawn.State.Rest", "Pawn.State.HungerBand", "Pawn.State.Seeking", "Pawn.State.Hungry", "Pawn.State.Tired", "Pawn.State.Exhausted", "Pawn.State.Starving", "Facts.Needs.Hunger", "Facts.Needs.Rest", "Facts.Needs.HungerBand", "Facts.Needs.Seeking", "Facts.Needs.Hungry", "Facts.Needs.Tired", "Facts.Needs.Exhausted", "Facts.Needs.Starving"),
		observationFamily(13, "care", "Pawn.Native.Helpless", "Pawn.Native.FeedDue", "Pawn.State.Resting", "Pawn.Medical.CareLevel", "Pawn.Medical.NeedsTending", "Pawn.Medical.NeedsBedRest", "Pawn.Medical.TendedUntil", "Pawn.Medical.Helpless", "Pawn.Medical.Meals"),
		observationFamily(14, "health", "Pawn.Medical.Status", "Pawn.Medical.Health", "Pawn.Medical.Wounded", "Pawn.Medical.Disease", "Pawn.Medical.Injury", "Facts.Health.Status", "Facts.Health.Cause", "Facts.Health.HitPoints", "Facts.Health.Injury", "Facts.Health.HasBody", "Facts.Health.Standing", "Facts.Health.Wounded"),
		observationFamily(15, "surgery", "Pawn.Medical.Operations", "Pawn.Medical.Surgeries"),
		observationFamily(16, "diet", "Pawn.Medical.FoodPolicy", "Pawn.Medical.FoodAssigned", "Facts.Diet"),
		observationFamily(17, "clinical_membership", "Pawn.Medical.Prisoner"),
		observationFamily(18, "schedule", "Pawn.Schedule", "Facts.Schedule"),
		observationFamily(19, "equipment", "Pawn.WeaponForced", "Facts.Wielded"),
		observationFamily(20, "clock", "Facts.Tick"),
		observationFamily(21, "orders", "Facts.QueuedOrderCount", "Facts.OrderDue"),
		observationFamily(22, "guard", "Facts.FatalGuardKnown", "Facts.FatalGuardMode"),
		observationFamily(23, "biography", "Facts.BioKnown", "Facts.AgeDays", "Facts.BiologicalAgeRate", "Facts.TraitKeys"),
		observationFamily(24, "job_route", "Facts.Job.Path", "Facts.Job.PathIndex", "Facts.Job.Route", "Facts.Job.RouteIndex", "Facts.Job.SpareX", "Facts.Job.SpareY", "Facts.Job.HasSpare", "Facts.Job.Pickups", "Facts.Job.PickupIndex"),
		observationFamily(25, "job_claims", "Facts.Job.TargetReservation", "Facts.Job.DestinationReservation", "Facts.Job.TargetTileReservation", "Facts.Job.DestinationTileReservation", "Facts.Job.SpareTileReservation"),
		observationFamily(26, "thoughts", "Facts.Thoughts", "Facts.BreakThresholds"),
		observationFamily(27, "capacity", "Facts.Health.ConsciousnessPermille", "Facts.Health.MovingPermille", "Facts.Health.ManipulationPermille", "Facts.Health.PainPermille", "Facts.Health.MalnutritionPermille"),
		observationFamily(28, "bleeding", "Facts.Health.Bleeding", "Facts.Health.BleedPerDayPermille", "Facts.Health.BleedDeathHours", "Facts.Health.InfectionPercent", "Facts.Health.InfectionLosing", "Facts.Health.UntendedHours", "Pawn.Medical.Infection", "Pawn.Medical.UntendedHours", "Pawn.Medical.InfectionLosing", "Pawn.Medical.Bleeding", "Pawn.Medical.BleedDeathHours", "Pawn.Medical.BleedPerDay"),
		observationFamily(29, "temperature", "Facts.Health.Hypothermia", "Facts.Health.Heatstroke", "Facts.Health.AirTemperature", "Facts.Health.ComfortMin", "Facts.Health.ComfortMax"),
		observationFamily(30, "body_parts", "Facts.Health.Missing", "Facts.Health.MissingUncovered", "Facts.Health.Replaceable", "Facts.Health.ReplaceableKnown"),
		observationFamily(31, "care_policy", "Facts.Care.CareLevel", "Facts.Care.CareLabel", "Facts.Care.SelfTendAllowed", "Facts.Care.RestWhenHurt"),
		observationFamily(32, "care_state", "Facts.Care.Resting", "Facts.Care.BedRest", "Facts.Care.NeedsBedRest", "Facts.Care.NeedsTending", "Facts.Care.Tended", "Facts.Care.TendedUntil", "Facts.Care.OnMedicalBed", "Facts.Care.CarriedBy", "Facts.Care.Carrying", "Facts.Care.HeldBed", "Facts.Care.SleptAtBedID", "Facts.Care.RestRetryAt", "Facts.Care.Helpless", "Facts.Care.FeedRetryAt", "Facts.Care.PatientReservationOwner", "Facts.Care.PatientReserved", "Facts.Care.PatientAssignmentKnown", "Facts.Care.PatientAssignmentEligible"),
		observationFamily(33, "pack", "Facts.Pack"),
		observationFamily(34, "social", "Facts.Social"),
		observationFamily(35, "speech_needs", "Facts.SpeechNeedBands"),
		observationFamily(36, "drugs", "Facts.Drugs"),
		observationFamily(37, "reservations", "Facts.Reservations"),
		observationFamily(38, "facts_presence", "FactsPresent"),
		observationFamily(39, "needs_environment", "Pawn.Recreation", "Pawn.Mood", "Facts.Needs.NeedsComfort", "Facts.Needs.PasteReady", "Facts.Needs.Recreation", "Facts.Needs.Mood", "Facts.Needs.Comfort", "Facts.Needs.Beauty", "Facts.Needs.Outdoors"),
	},
	ObservationFacetItems: {
		observationFamily(0, "identity", "ID", "Kind"),
		observationFamily(1, "position", "X", "Y", "Carried", "Carrier"),
		observationFamily(2, "quantity", "Count", "FreeCount", "ReservedCount", "Reserved"),
		observationFamily(3, "designation", "Forbidden", "Unclaimed", "HaulMarked", "Urgent"),
		observationFamily(4, "storage", "StorageZone", "StoragePiece", "StorageSlot", "Stored", "DefaultStorageKnown", "DefaultStockpileAccepted", "DefaultDumpAccepted"),
		observationFamily(5, "decay", "Rotten", "FreshDays", "RotElapsed", "RotShelf", "RotPermille"),
		observationFamily(6, "food", "Food", "Nutrition"),
		observationFamily(7, "corpse", "DiedAt", "IsAnimalCorpse", "CorpsePawn", "CorpseOriginKnown", "CorpseColonist"),
		observationFamily(8, "condition", "Condition"),
		observationFamily(9, "weapon_stats", "WeaponStats"),
	},
	ObservationFacetBuildings: {
		observationFamily(0, "identity", "ID", "Build", "Stuff", "Facing"),
		observationFamily(1, "position", "X", "Y", "Cells"),
		observationFamily(2, "durability", "HP", "MaxHP", "RepairWork", "RepairReady"),
		observationFamily(3, "designation", "Deconstruct", "DeconstructWork", "Uninstall", "Forbidden"),
		observationFamily(4, "ownership", "Ruin", "Hostile", "Ancient"),
		observationFamily(5, "door", "DoorOpen", "DoorHeld"),
		observationFamily(6, "bench", "Bench", "Analyzer", "NoDefaultBills"),
		observationFamily(7, "bills", "Bills"),
		observationFamily(8, "fuel", "Burner", "Burning", "FuelPct", "NeedsFuel", "NoAutoRefuel"),
		observationFamily(9, "power", "Electric", "Powered"),
		observationFamily(10, "bed", "Bed", "Medical", "BedSpotKnown", "BedSpot", "Claimant", "Claimant2", "ForPrisoners", "Claimed", "Sleepers"),
		observationFamily(11, "grave", "Occupant", "GraveFilled"),
		observationFamily(12, "trough", "TroughFill", "TroughCap", "TroughFilter"),
		observationFamily(13, "temperature", "Thermostat", "HasThermostat"),
	},
	ObservationFacetConstruction: {
		observationFamily(0, "rooms", "Rooms"),
		observationFamily(1, "frame_identity", "Frames.ID", "Frames.Build", "Frames.Stuff", "Frames.Facing", "Frames.LayerKnown", "Frames.Layer", "Frames.NoDefaultBills"),
		observationFamily(2, "frame_position", "Frames.X", "Frames.Y", "Frames.Cells"),
		observationFamily(3, "frame_materials", "Frames.Need", "Frames.Delivered", "Frames.Incoming", "Frames.ComponentsNeeded", "Frames.ComponentsDelivered", "Frames.ComponentsIncoming"),
		observationFamily(4, "frame_progress", "Frames.WorkLeft"),
		observationFamily(5, "frame_replacement", "Frames.Rebuild", "Frames.Swaps", "Frames.Replaces"),
		observationFamily(6, "power", "PowerNets"),
		observationFamily(7, "refill", "Refills"),
	},
	ObservationFacetProduction: {
		observationFamily(0, "recipes", "Recipes"),
		observationFamily(1, "work_identity", "Work.Map", "Work.Tick"),
		observationFamily(2, "work_fire", "Work.Fires"),
		observationFamily(3, "work_care", "Work.CareNeeded", "Work.VetCareNeeded", "Work.PrisonerNeedsDoctor", "Work.PrisonerNeedsWarden"),
		observationFamily(4, "work_production", "Work.BillWork", "Work.BillWaiting", "Work.BillBenchReady"),
		observationFamily(5, "work_construction", "Work.FrameMaterialMissing", "Work.Frames", "Work.FramesReady", "Work.FrameSupply"),
		observationFamily(6, "work_threat", "Work.Threats", "Work.ThreatActive"),
		observationFamily(7, "work_storage", "Work.LooseStorage"),
		observationFamily(8, "work_cultivation", "Work.PlantCutMarked", "Work.GrowZones"),
		observationFamily(9, "work_cleaning", "Work.CleanQueue"),
		observationFamily(10, "work_food", "Work.FoodNutrition"),
		observationFamily(11, "work_beds", "Work.BedsNeeded"),
		observationFamily(12, "work_work_demand", "Work.Pending"),
		observationFamily(13, "projects", "Research"),
		observationFamily(14, "locks", "Locked"),
		observationFamily(15, "benches", "ResearchBenches"),
	},
	ObservationFacetEcology: {
		observationFamily(0, "plant_identity", "Plants.ID", "Plants.Species"),
		observationFamily(1, "plant_position", "Plants.X", "Plants.Y"),
		observationFamily(2, "plant_growth", "Plants.Harvestable"),
		observationFamily(3, "plant_designation", "Plants.Designated", "Plants.Cut"),
		observationFamily(4, "plant_zone", "Plants.ZoneID", "Plants.Sown"),
		observationFamily(5, "plant_disease", "Plants.BlightKnown", "Plants.Blighted"),
		observationFamily(6, "animal_identity", "Animals.ID", "Animals.Species", "Animals.Stage", "Animals.Female", "Animals.Adult", "Animals.Mech"),
		observationFamily(7, "animal_position", "Animals.X", "Animals.Y", "Animals.HomeDistance", "Animals.HomeReachable", "Animals.Fogged"),
		observationFamily(8, "animal_membership", "Animals.Tame", "Animals.TameMark", "Animals.Designated", "Animals.Leaving", "Animals.Dormant"),
		observationFamily(9, "animal_hostility", "Animals.Hostile", "Animals.Manhunter", "Animals.Revenge"),
		observationFamily(10, "animal_health", "Animals.Downed", "Animals.Health", "Animals.NeedsVet"),
		observationFamily(11, "animal_reproduction", "Animals.Pregnant"),
		observationFamily(12, "animal_needs", "Animals.Food"),
		observationFamily(13, "animal_taming", "Animals.Wildness", "Animals.MinHandling", "Animals.TameFoodAvailable", "Animals.TameChancePermille"),
		observationFamily(14, "animal_pen", "Animals.Pen", "Animals.Penned", "Animals.PenTarget"),
		observationFamily(15, "animal_training", "Animals.Master", "Animals.Training", "Animals.Bond"),
		observationFamily(16, "animal_diet", "Animals.Diet"),
		observationFamily(17, "animal_area", "Animals.Area", "Animals.AreaBound"),
		observationFamily(18, "animal_activity", "Animals.Mode", "Animals.TargetID"),
		observationFamily(19, "animal_harvest", "Animals.HarvestKnown", "Animals.Edible", "Animals.MeatKind", "Animals.MeatPotential", "Animals.CorpseYieldPermille", "Animals.Predator", "Animals.Explosive"),
		observationFamily(20, "grow_zones", "GrowZones"),
		observationFamily(21, "pots", "Pots"),
		observationFamily(22, "pens", "Pens"),
		observationFamily(23, "diets", "Diets"),
	},
	ObservationFacetAreas: {
		observationFamily(0, "stockpile_identity", "Stockpiles.ID", "Stockpiles.Kind", "Stockpiles.Name"),
		observationFamily(1, "stockpile_geometry", "Stockpiles.Cells"),
		observationFamily(2, "stockpile_policy", "Stockpiles.Priority", "Stockpiles.Allowed", "Stockpiles.Config"),
		observationFamily(3, "stockpile_capacity", "Stockpiles.Stored", "Stockpiles.Capacity"),
		observationFamily(4, "anchor", "Anchor"),
		observationFamily(5, "area_identity", "Areas.ID", "Areas.Name", "AreaSlots"),
		observationFamily(6, "area_geometry", "Areas.Cells", "Areas.Mask"),
	},
	ObservationFacetTactical: {
		observationFamily(0, "anchor", "Tactical.Map", "Tactical.HomeX", "Tactical.HomeY"),
		observationFamily(1, "wealth", "Tactical.Wealth"),
		observationFamily(2, "fighter_identity", "Tactical.Fighters.ID", "Tactical.Fighters.Name", "Tactical.Fighters.Alive"),
		observationFamily(3, "fighter_position", "Tactical.Fighters.X", "Tactical.Fighters.Y"),
		observationFamily(4, "fighter_state", "Tactical.Fighters.Status", "Tactical.Fighters.Health", "Tactical.Fighters.Lying", "Tactical.Fighters.MentalBreak", "Tactical.Fighters.Fleeing"),
		observationFamily(5, "fighter_orders", "Tactical.Fighters.Job", "Tactical.Fighters.Action", "Tactical.Fighters.Acting", "Tactical.Fighters.ActTarget", "Tactical.Fighters.Drafted", "Tactical.Fighters.HoldPosition", "Tactical.Fighters.FireAtWill", "Tactical.Fighters.ThreatResponse"),
		observationFamily(6, "fighter_weapon", "Tactical.Fighters.Weapon", "Tactical.Fighters.WeaponStuff", "Tactical.Fighters.Spare", "Tactical.Fighters.WeaponQuality", "Tactical.Fighters.WeaponStats", "Tactical.Fighters.AttackProfile", "Tactical.Fighters.Grenades", "Tactical.Fighters.Smokepops"),
		observationFamily(7, "fighter_flight", "Tactical.Fighters.FlightPreview", "Tactical.Fighters.AfterUndraftFlight"),
		observationFamily(8, "fighter_capacity", "Tactical.Fighters.CanViolence", "Tactical.Fighters.FightsBack", "Tactical.Fighters.WorkHaul", "Tactical.Fighters.WorkConstruct", "Tactical.Fighters.WorkGrow", "Tactical.Fighters.WorkMine", "Tactical.Fighters.WorkCook", "Tactical.Fighters.WorkHunt", "Tactical.Fighters.WorkCraft", "Tactical.Fighters.WorkDoctor", "Tactical.Fighters.WorkResearch", "Tactical.Fighters.WorkClean", "Tactical.Fighters.WorkFirefight"),
		observationFamily(9, "threat_identity", "Tactical.Threats.ID", "Tactical.Threats.Name", "Tactical.Threats.Species", "Tactical.Threats.Kind", "Tactical.Threats.Group", "Tactical.Threats.Hostile", "Tactical.Threats.Manhunter", "Tactical.Threats.Mech", "Tactical.Threats.LocalMentalBreak"),
		observationFamily(10, "threat_position", "Tactical.Threats.X", "Tactical.Threats.Y"),
		observationFamily(11, "threat_health", "Tactical.Threats.Health", "Tactical.Threats.Downed", "Tactical.Threats.Lying"),
		observationFamily(12, "threat_activity", "Tactical.Threats.Target", "Tactical.Threats.Mode", "Tactical.Threats.Weapon", "Tactical.Threats.RaidPlan", "Tactical.Threats.Job", "Tactical.Threats.Action", "Tactical.Threats.LootKind", "Tactical.Threats.LootQty", "Tactical.Threats.OrderedAttackable", "Tactical.Threats.Fleeing", "Tactical.Threats.Advancing"),
		observationFamily(13, "raid_groups", "Tactical.RaidGroups", "Raids.Groups"),
		observationFamily(14, "weapons", "Tactical.Weapons"),
		observationFamily(15, "raider_roster", "RaiderIDs", "StandingRaiderIDs", "Raiders"),
		observationFamily(16, "raid_threats", "Raids.Threats"),
		observationFamily(17, "pursuit", "Tactical.Pursuits.ID", "Tactical.Pursuits.TargetID", "Tactical.Pursuits.X", "Tactical.Pursuits.Y", "Tactical.Pursuits.Health", "Tactical.Pursuits.Mode", "Tactical.Pursuits.Fogged", "Tactical.Pursuits.Downed", "Tactical.Pursuits.TargetTame"),
	},
	ObservationFacetVisitsWorld: {
		observationFamily(0, "visits", "Groups"),
		observationFamily(1, "world_pawn_identity", "WorldPawns.ID", "WorldPawns.Name", "WorldPawns.Colonist", "WorldPawns.Prisoner", "WorldPawns.Alive", "WorldPawns.Faction"),
		observationFamily(2, "world_pawn_presence", "WorldPawns.State", "WorldPawns.Stashed", "WorldPawns.Holder", "WorldPawns.CaravanID", "WorldPawns.Map", "WorldPawns.X", "WorldPawns.Y"),
		observationFamily(3, "world_pawn_work", "WorldPawns.Native"),
		observationFamily(4, "world_pawn_guard", "WorldPawns.FatalGuardKnown", "WorldPawns.FatalGuardMode"),
		observationFamily(5, "world_pawn_biography", "WorldPawns.BioKnown", "WorldPawns.AgeDays", "WorldPawns.BiologicalAgeRate", "WorldPawns.TraitKeys"),
		observationFamily(6, "world_pawn_health", "WorldPawns.Health"),
		observationFamily(7, "caravans", "Expeditions.Caravans"),
		observationFamily(8, "settlements", "Expeditions.Settlements"),
		observationFamily(9, "sites", "Expeditions.SiteMaps", "Expeditions.MapRequests"),
		observationFamily(10, "quests", "Expeditions.Quests"),
		observationFamily(11, "letters", "Expeditions.Letters"),
	},
	ObservationFacetEnvironment: {
		observationFamily(0, "fire", "Situation.Fires", "Fire"),
		observationFamily(1, "hostile", "Hostile"),
		observationFamily(2, "temperature", "OutdoorTemp"),
	},
	ObservationFacetQuests: {
		observationFamily(0, "identity", "ID", "Kind", "Giver", "Target", "Stars", "Points"),
		observationFamily(1, "state", "State", "Reason", "Dismissed", "Chosen", "Paid"),
		observationFamily(2, "timing", "OfferedAt", "AcceptedAt", "EndedAt", "AcceptBy", "Deadline"),
		observationFamily(3, "letter", "OfferLetterID"),
		observationFamily(4, "parts", "Parts"),
		observationFamily(5, "rewards", "Rewards"),
	},
	ObservationFacetMasks: {
		observationFamily(0, "bounds", "ID", "X", "Y", "Width", "Height"),
		observationFamily(1, "snow", "Snow"),
		observationFamily(2, "snow_clear", "SnowClear"),
		observationFamily(3, "home", "Home"),
	},
	ObservationFacetMapWork: {
		observationFamily(0, "identity", "Map", "Tick"),
		observationFamily(1, "fire", "Fires"),
		observationFamily(2, "care", "CareNeeded", "VetCareNeeded", "PrisonerNeedsDoctor", "PrisonerNeedsWarden"),
		observationFamily(3, "production", "BillWork", "BillWaiting", "BillBenchReady"),
		observationFamily(4, "construction", "FrameMaterialMissing", "Frames", "FramesReady", "FrameSupply"),
		observationFamily(5, "threat", "Threats", "ThreatActive"),
		observationFamily(6, "storage", "LooseStorage"),
		observationFamily(7, "cultivation", "PlantCutMarked", "GrowZones"),
		observationFamily(8, "cleaning", "CleanQueue"),
		observationFamily(9, "food", "FoodNutrition"),
		observationFamily(10, "beds", "BedsNeeded"),
		observationFamily(11, "work_demand", "Pending"),
	},
	ObservationFacetPawnSurvival: {
		observationFamily(0, "identity", "Pawn.ID", "Pawn.Name"),
		observationFamily(1, "position", "Pawn.X", "Pawn.Y"),
		observationFamily(2, "membership", "Pawn.Alive", "Pawn.Colonist", "Pawn.Prisoner", "Pawn.HomeVisibleKnown", "Pawn.HomeVisible"),
		observationFamily(3, "draft", "Pawn.Drafted"),
		observationFamily(4, "bed", "Pawn.HasBed"),
		observationFamily(5, "apparel", "Pawn.NoTorsoClothing", "Pawn.NoLegClothing"),
		observationFamily(6, "needs", "Pawn.Recreation", "Pawn.Mood", "Pawn.State.Hunger", "Pawn.State.Rest", "Pawn.State.HungerBand", "Pawn.State.Seeking", "Pawn.State.Hungry", "Pawn.State.Tired", "Pawn.State.Exhausted", "Pawn.State.Starving", "Facts.Needs"),
		observationFamily(7, "activity", "Facts.Asleep", "Facts.Breaking"),
		observationFamily(8, "orders", "Pawn.State.QueuedOrders", "Facts.QueuedOrderCount"),
		observationFamily(9, "job", "Facts.Job"),
		observationFamily(10, "health", "Facts.Health.Status", "Facts.Health.Cause", "Facts.Health.Bleeding", "Facts.Health.InfectionLosing", "Facts.Health.BleedDeathHours"),
		observationFamily(11, "temperature", "Facts.Health.Hypothermia", "Facts.Health.Heatstroke", "Facts.Health.AirTemperature", "Facts.Health.ComfortMin", "Facts.Health.ComfortMax"),
		observationFamily(12, "care", "Pawn.State.Resting", "Facts.Care"),
		observationFamily(13, "thoughts", "Facts.Thoughts", "Facts.BreakThresholds"),
		observationFamily(14, "facts_presence", "FactsPresent"),
	},
	ObservationFacetResearch: {
		observationFamily(0, "projects", "Research"),
		observationFamily(1, "locks", "Locked"),
		observationFamily(2, "benches", "ResearchBenches"),
	},
	ObservationFacetFoodForage: {
		observationFamily(0, "reserve", "Reserve"),
		observationFamily(1, "candidate_identity", "Candidates.ID", "Candidates.Species", "Candidates.FoodKind", "Candidates.NutritionPerUnit"),
		observationFamily(2, "candidate_position", "Candidates.X", "Candidates.Y", "Candidates.Visible"),
		observationFamily(3, "candidate_growth", "Candidates.Harvestable", "Candidates.Designated"),
		observationFamily(4, "candidate_access", "Candidates.Reachable", "Candidates.HomeReachable", "Candidates.ReachablePawns"),
	},
	ObservationFacetFoodStock: {
		observationFamily(0, "identity", "ID", "Kind", "StackLimit", "MassGrams"),
		observationFamily(1, "position", "X", "Y", "Carrier", "Fogged"),
		observationFamily(2, "quantity", "Quantity", "FreeCount", "CarriedCount", "ReservedCount", "AvailableToPawn", "ReservedForPawn", "ReservedForOthers"),
		observationFamily(3, "classification", "RawPenaltyFree", "Deliverable", "IsFood", "IsMedicine", "IsCorpse", "IsAnimalCorpse"),
		observationFamily(4, "designation", "Forbidden", "Unclaimed", "HaulMarked"),
		observationFamily(5, "storage", "LeftFound", "Stored", "Storage"),
		observationFamily(6, "access", "InAllowedArea", "Reachable", "HomeReachable"),
	},
	ObservationFacetBuildingSites: {
		observationFamily(0, "site_identity", "Sites.Kind", "Sites.BuildID", "Sites.StuffID", "Sites.FacingID", "Sites.Map"),
		observationFamily(1, "site_position", "Sites.X", "Sites.Y", "Sites.RoomID", "Sites.InRoom", "Sites.Footprint"),
		observationFamily(2, "site_placement", "Sites.NativeCanPlace", "Sites.BlockedReason", "Sites.ExitSealed"),
		observationFamily(3, "site_access", "Sites.Reachable"),
		observationFamily(4, "site_research", "Sites.ResearchDone", "Sites.Research"),
		observationFamily(5, "site_ownership", "Sites.Protected", "Sites.PlayerOwned", "Sites.Claimed"),
		observationFamily(6, "site_time", "Sites.ValidatedAt"),
		observationFamily(7, "site_cost", "Sites.Cost", "Sites.BuildWork"),
		observationFamily(8, "free_material", "Free"),
	},
	ObservationFacetSafetyFire: {
		observationFamily(0, "fire_position", "Fires.X", "Fires.Y"),
		observationFamily(1, "fire_state", "Fires.InHome", "Fires.Active"),
		observationFamily(2, "pawn_position", "Positions.Pawn", "Positions.X", "Positions.Y"),
		observationFamily(3, "pawn_access", "Positions.Reachable", "Positions.InArea", "Positions.Walkable"),
		observationFamily(4, "pawn_environment", "Positions.Safe", "Positions.Roofed", "Positions.Fire", "Positions.Cover"),
	},
	ObservationFacetFoodEaters: {
		observationFamily(0, "identity", "ID", "Colonist", "Prisoner"),
		observationFamily(1, "hunger", "Hunger"),
		observationFamily(2, "presence", "MapPresent", "MapID", "Stashed", "StashMap", "Holder", "PersonRecordPresent", "PersonWhereKnown", "PersonWhere"),
	},
	ObservationFacetMedicalFacts: {
		observationFamily(0, "patient_identity", "Patients.ID"),
		observationFamily(1, "patient_diet", "Patients.FoodPolicy", "Patients.FoodAssigned"),
		observationFamily(2, "patient_care", "Patients.NeedsTending", "Patients.NeedsBedRest", "Patients.Helpless", "Patients.MonitorActive"),
		observationFamily(3, "patient_operations", "Patients.Operations"),
		observationFamily(4, "bed_identity", "Beds.ID", "Beds.X", "Beds.Y"),
		observationFamily(5, "bed_care", "Beds.Monitor", "Beds.Medical", "Beds.Sleepers", "Beds.Eligible"),
		observationFamily(6, "bed_ownership", "Beds.Forbidden", "Beds.Ancient", "Beds.Hostile", "Beds.Ruin", "Beds.Deconstruct", "Beds.Prisoners", "Beds.Claimed"),
		observationFamily(7, "medicine_identity", "Medicines.ID", "Medicines.Kind", "Medicines.Stuff"),
		observationFamily(8, "medicine_position", "Medicines.X", "Medicines.Y", "Medicines.Carrier", "Medicines.Fogged"),
		observationFamily(9, "medicine_quantity", "Medicines.Quantity", "Medicines.Free", "Medicines.Reserved"),
		observationFamily(10, "medicine_designation", "Medicines.Forbidden", "Medicines.Unclaimed", "Medicines.HaulMarked"),
		observationFamily(11, "medicine_decay", "Medicines.Rotten"),
		observationFamily(12, "medicine_storage", "Medicines.StorageZone", "Medicines.StoragePiece", "Medicines.StorageSlot", "Medicines.Stored"),
		observationFamily(13, "diet_policies", "Diets"),
	},
	ObservationFacetGearFacts: {
		observationFamily(0, "pawn_identity", "Pawns.ID"),
		observationFamily(1, "pawn_policy", "Pawns.ApparelPolicy"),
		observationFamily(2, "pawn_orders", "Pawns.OrderDue", "Pawns.WeaponForced", "Pawns.Drafted"),
		observationFamily(3, "pawn_equipment", "Pawns.Wielded", "Pawns.Pack"),
		observationFamily(4, "stack_identity", "Stacks.ID", "Stacks.Kind", "Stacks.Stuff"),
		observationFamily(5, "stack_position", "Stacks.X", "Stacks.Y", "Stacks.Carrier", "Stacks.Fogged"),
		observationFamily(6, "stack_quantity", "Stacks.Quantity", "Stacks.Free", "Stacks.Reserved"),
		observationFamily(7, "stack_designation", "Stacks.Forbidden", "Stacks.Unclaimed", "Stacks.HaulMarked"),
		observationFamily(8, "stack_decay", "Stacks.Rotten"),
		observationFamily(9, "stack_storage", "Stacks.StorageZone", "Stacks.StoragePiece", "Stacks.StorageSlot", "Stacks.Stored"),
		observationFamily(10, "stack_equip", "Stacks.Category", "Stacks.GroundFirst", "Stacks.CanEquip"),
	},
	ObservationFacetTradeState: {
		observationFamily(0, "clock", "Tick"),
		observationFamily(1, "inventory", "Inventory"),
		observationFamily(2, "caravans", "Caravans"),
		observationFamily(3, "orbital", "TradeStatus", "TradeStatusAvailable", "OrbitalInRange", "OrbitalStock", "OrbitalUntil", "OrbitalDeliveries"),
		observationFamily(4, "session", "Trade", "TradeOpen", "TradeTraderID", "TradeNegotiator"),
		observationFamily(5, "requests", "PendingCaravans", "PendingAid"),
		observationFamily(6, "comms", "Comms", "CommsOpen", "RadioConsoleIDsKnown", "RadioConsoleIDs", "RadioFacilitiesKnown", "RadioFacilities"),
	},
	ObservationFacetTradeQuote: {
		observationFamily(0, "selection", "Buyer", "Trader", "Gift", "Offer"),
		observationFamily(1, "quote", "Known", "Available", "SessionMatch", "Quote", "Basis", "ReviewBasis"),
	},
	ObservationFacetStockFacts: {
		observationFamily(0, "identity", "ID", "Kind", "Stuff"),
		observationFamily(1, "position", "X", "Y", "Carrier", "Fogged"),
		observationFamily(2, "quantity", "Quantity", "Free", "Reserved"),
		observationFamily(3, "designation", "Forbidden", "Unclaimed", "HaulMarked"),
		observationFamily(4, "decay", "Rotten"),
		observationFamily(5, "storage", "StorageZone", "StoragePiece", "StorageSlot", "Stored"),
	},
	ObservationFacetLivestock: {
		observationFamily(0, "animal_identity", "Animals.ID", "Animals.Species", "Animals.Pet"),
		observationFamily(1, "animal_presence", "Animals.Leaving", "Animals.Downed", "Animals.Pregnant"),
		observationFamily(2, "animal_taming", "Animals.Tame", "Animals.TameMarked", "Animals.MinHandling", "Animals.TameNutrition", "Animals.CanTame", "Animals.TameFeedAvailable", "BestHandlerSkill"),
		observationFamily(3, "animal_designation", "Animals.Designated"),
		observationFamily(4, "animal_pen", "Animals.RopeHandler", "Animals.PenTarget", "Animals.Leading", "Animals.Penned", "Animals.Mode"),
		observationFamily(5, "animal_needs", "Animals.Diet", "Animals.Food"),
		observationFamily(6, "animal_training", "Animals.Master", "Animals.Bond", "Animals.TrainGuard", "Animals.GuardOn", "Animals.GuardLearned", "Animals.TrainDue"),
		observationFamily(7, "animal_product", "Animals.ProductKnown", "Animals.ProductReady", "Animals.ProductKind"),
		observationFamily(8, "feed", "Feed"),
		observationFamily(9, "caps", "Caps"),
		observationFamily(10, "animal_tame_chance", "Animals.TameChancePermille"),
		observationFamily(11, "animal_owned_membership", "Animals.ManagedTame", "Animals.ManagedMark"),
		observationFamily(12, "managed_members", "ManagedAnimals.ID", "ManagedAnimals.Species", "ManagedAnimals.Tame", "ManagedAnimals.Marked"),
	},
	ObservationFacetPawnHaul: {
		observationFamily(0, "pawn", "Pawn"),
		observationFamily(1, "pack", "PackCapacityGrams", "PackUsedGrams", "PackRoomGrams"),
		observationFamily(2, "stack_identity", "Stacks.ID", "Stacks.Kind", "Stacks.StackLimit", "Stacks.MassGrams"),
		observationFamily(3, "stack_position", "Stacks.X", "Stacks.Y", "Stacks.Carrier", "Stacks.Fogged"),
		observationFamily(4, "stack_quantity", "Stacks.Quantity", "Stacks.FreeCount", "Stacks.CarriedCount", "Stacks.ReservedCount", "Stacks.AvailableToPawn", "Stacks.ReservedForPawn", "Stacks.ReservedForOthers"),
		observationFamily(5, "stack_classification", "Stacks.RawPenaltyFree", "Stacks.Deliverable", "Stacks.IsFood", "Stacks.IsMedicine", "Stacks.IsCorpse", "Stacks.IsAnimalCorpse"),
		observationFamily(6, "stack_designation", "Stacks.Forbidden", "Stacks.Unclaimed", "Stacks.HaulMarked"),
		observationFamily(7, "stack_storage", "Stacks.LeftFound", "Stacks.Stored", "Stacks.Storage"),
		observationFamily(8, "stack_access", "Stacks.InAllowedArea", "Stacks.Reachable", "Stacks.HomeReachable"),
	},
	ObservationFacetCaravanRoute: {
		observationFamily(0, "selection", "Member", "Destination"),
		observationFamily(1, "route", "Estimate"),
	},
	ObservationFacetStockSource: {
		observationFamily(0, "identity", "ID", "Kind", "Stuff"),
		observationFamily(1, "position", "X", "Y", "Carrier", "Fogged"),
		observationFamily(2, "quantity", "Quantity", "Free", "Reserved", "StorageHaulHeld"),
		observationFamily(3, "designation", "Forbidden", "Unclaimed", "HaulMarked"),
		observationFamily(4, "decay", "Rotten"),
		observationFamily(5, "storage", "StorageZone", "StoragePiece", "StorageSlot", "Stored"),
	},
	ObservationFacetFoodOpportunity: {
		observationFamily(0, "scope", "ScopedSubset", "FullEligible"),
		observationFamily(1, "reserve", "Reserve"),
		observationFamily(2, "candidate_identity", "Candidates.ID", "Candidates.Species", "Candidates.FoodKind", "Candidates.NutritionPerUnit"),
		observationFamily(3, "candidate_position", "Candidates.X", "Candidates.Y", "Candidates.Visible"),
		observationFamily(4, "candidate_growth", "Candidates.Harvestable", "Candidates.Designated"),
		observationFamily(5, "candidate_access", "Candidates.Reachable", "Candidates.HomeReachable", "Candidates.ReachablePawns"),
	},
	ObservationFacetPawnAdapter: {
		observationFamily(0, "identity", "Pawn.ID", "Facts.ID", "Facts.Map"),
		observationFamily(1, "position", "Pawn.X", "Pawn.Y"),
		observationFamily(2, "membership", "Pawn.Alive", "Pawn.Colonist", "Pawn.Prisoner", "Facts.Colonist", "Facts.Visitor", "Facts.Alive"),
		observationFamily(3, "draft", "Pawn.Drafted"),
		observationFamily(4, "bed", "Pawn.HasBed"),
		observationFamily(5, "apparel", "Pawn.NoTorsoClothing", "Pawn.NoLegClothing"),
		observationFamily(6, "needs", "Pawn.Recreation", "Pawn.Mood", "Pawn.State.Hunger", "Pawn.State.Starving", "Facts.Needs"),
		observationFamily(7, "work", "Pawn.CookReady", "Pawn.CraftReady", "Facts.Work"),
		observationFamily(8, "skills", "Facts.Skills"),
		observationFamily(9, "job", "Pawn.Job", "Facts.Job"),
		observationFamily(10, "activity", "Facts.Asleep", "Facts.Breaking"),
		observationFamily(11, "orders", "Facts.QueuedOrderCount", "Facts.OrderDue"),
		observationFamily(12, "thoughts", "Facts.Thoughts", "Facts.BreakThresholds"),
		observationFamily(13, "schedule", "Facts.Schedule"),
		observationFamily(14, "health", "Facts.Health"),
		observationFamily(15, "care", "Facts.Care"),
		observationFamily(16, "diet", "Facts.Diet"),
		observationFamily(17, "pack", "Facts.Pack"),
		observationFamily(18, "clock", "Facts.Tick"),
		observationFamily(19, "facts_presence", "FactsPresent"),
	},
	ObservationFacetVisiblePlants: {
		observationFamily(0, "identity", "ID", "Species"),
		observationFamily(1, "position", "X", "Y"),
		observationFamily(2, "growth", "Harvestable"),
		observationFamily(3, "designation", "Designated", "Cut"),
		observationFamily(4, "zone", "ZoneID", "Sown"),
		observationFamily(5, "disease", "BlightKnown", "Blighted"),
	},
	ObservationFacetTacticalReach: {
		observationFamily(0, "bounds", "Width", "Height"),
		observationFamily(1, "terrain", "Cells.Flags"),
		observationFamily(2, "roof", "Cells.Roof"),
		observationFamily(3, "cover", "Cells.CoverKind"),
		observationFamily(4, "fire", "Cells.Fire"),
		observationFamily(5, "room", "Cells.RoomWalk"),
		observationFamily(6, "raid_points", "RaidPoints"),
		observationFamily(7, "pawn_position", "Pawns.Pawn", "Pawns.X", "Pawns.Y"),
		observationFamily(8, "pawn_access", "Pawns.Area", "Pawns.Reachable"),
		observationFamily(9, "reservations", "Reservations"),
		observationFamily(10, "power", "Power"),
	},
	ObservationFacetConfiguration: {
		observationFamily(0, "bench_identity", "Benches.ID", "Benches.Kind", "Benches.X", "Benches.Y"),
		observationFamily(1, "bench_workspot", "Benches.WorkSpot", "Benches.HasWorkSpot"),
		observationFamily(2, "bench_bills", "Benches.Bills", "Benches.NoDefaultBills", "Benches.InvalidGuardedRows"),
		observationFamily(3, "bench_edit", "Benches.LastEdit"),
		observationFamily(4, "pen_identity", "Pens.ID", "Pens.X", "Pens.Y", "Pens.Name"),
		observationFamily(5, "pen_geometry", "Pens.Enclosed", "Pens.Bits"),
		observationFamily(6, "pen_settings", "Pens.Settings", "Pens.LastEdit"),
		observationFamily(7, "pen_population", "Pens.Animals", "Pens.Occupants"),
		observationFamily(8, "pen_feed", "Pens.Troughs", "Pens.GrazePerDay", "Pens.DemandPerDay", "Pens.TroughStock"),
		observationFamily(9, "trough_identity", "Troughs.ID", "Troughs.Pen", "Troughs.X", "Troughs.Y"),
		observationFamily(10, "trough_filter", "Troughs.Filter", "Troughs.Initialized", "Troughs.LastEdit"),
		observationFamily(11, "mutations", "Mutations"),
	},
	ObservationFacetMapStock: {
		observationFamily(0, "identity", "ID", "Kind", "StackLimit", "MassGrams"),
		observationFamily(1, "position", "X", "Y", "Carrier", "Fogged"),
		observationFamily(2, "quantity", "Quantity", "FreeCount", "CarriedCount", "ReservedCount", "AvailableToPawn", "ReservedForPawn", "ReservedForOthers"),
		observationFamily(3, "classification", "RawPenaltyFree", "Deliverable", "IsFood", "IsMedicine", "IsCorpse", "IsAnimalCorpse"),
		observationFamily(4, "designation", "Forbidden", "Unclaimed", "HaulMarked"),
		observationFamily(5, "storage", "LeftFound", "Stored", "Storage"),
		observationFamily(6, "access", "InAllowedArea", "Reachable", "HomeReachable"),
	},
	ObservationFacetEcologyAux: {
		observationFamily(0, "animal_identity", "Animals.ID", "Animals.Species", "Animals.Stage", "Animals.Female", "Animals.Adult", "Animals.Mech"),
		observationFamily(1, "animal_position", "Animals.X", "Animals.Y", "Animals.HomeDistance", "Animals.HomeReachable", "Animals.Fogged"),
		observationFamily(2, "animal_membership", "Animals.Tame", "Animals.TameMark", "Animals.Designated", "Animals.Leaving", "Animals.Dormant"),
		observationFamily(3, "animal_hostility", "Animals.Hostile", "Animals.Manhunter", "Animals.Revenge"),
		observationFamily(4, "animal_health", "Animals.Downed", "Animals.Health", "Animals.NeedsVet"),
		observationFamily(5, "animal_reproduction", "Animals.Pregnant"),
		observationFamily(6, "animal_needs", "Animals.Food"),
		observationFamily(7, "animal_taming", "Animals.Wildness", "Animals.MinHandling", "Animals.TameFoodAvailable", "Animals.TameChancePermille"),
		observationFamily(8, "animal_pen", "Animals.Pen", "Animals.Penned", "Animals.PenTarget"),
		observationFamily(9, "animal_training", "Animals.Master", "Animals.Training", "Animals.Bond"),
		observationFamily(10, "animal_diet", "Animals.Diet"),
		observationFamily(11, "animal_area", "Animals.Area", "Animals.AreaBound"),
		observationFamily(12, "animal_activity", "Animals.Mode", "Animals.TargetID"),
		observationFamily(13, "animal_harvest", "Animals.HarvestKnown", "Animals.Edible", "Animals.MeatKind", "Animals.MeatPotential", "Animals.CorpseYieldPermille", "Animals.Predator", "Animals.Explosive"),
		observationFamily(14, "grow_zones", "GrowZones"),
		observationFamily(15, "pots", "Pots"),
		observationFamily(16, "pens", "Pens"),
		observationFamily(17, "diets", "Diets"),
		observationFamily(18, "livestock_task", "LivestockTask"),
		observationFamily(19, "animal_hunt", "HuntAnimal"),
		observationFamily(20, "livestock_work", "Animals.RopeHandler", "Animals.Leading"),
	},
	ObservationFacetBuildingDetails: {
		observationFamily(0, "identity", "ID"),
		observationFamily(1, "definition", "Info"),
		observationFamily(2, "footprint", "Footprint"),
		observationFamily(3, "power", "PowerKnown", "Power"),
	},
	ObservationFacetGroundFacts: {
		observationFamily(0, "position", "Cell"),
		observationFamily(1, "terrain", "Ground.Terrain", "Ground.Walkable", "Ground.Rock", "Ground.Water", "Ground.TerrainWalkable", "Ground.Fogged", "Ground.Smoothable"),
		observationFamily(2, "roof", "Ground.Roofed", "Ground.RoofSupported", "Ground.RoofPlanBuild", "Ground.RoofPlanRemove", "Ground.RoofNoAuto"),
		observationFamily(3, "room", "Ground.Room"),
		observationFamily(4, "area", "Ground.InHome", "Ground.Zone", "Ground.ZoneID"),
		observationFamily(5, "fertility", "Ground.Fertility", "Ground.SeasonGrowable", "Ground.Growable"),
		observationFamily(6, "temperature", "Temperature"),
		observationFamily(7, "occupancy", "FirstLoose", "Plant", "PlantBlocksPlacement"),
		observationFamily(8, "zone_eligibility", "GrowRefusal", "StockpileRefusal", "DumpRefusal", "PenRefusal"),
	},
	ObservationFacetPatientMeals: {
		observationFamily(0, "selection", "Feeder", "Patient"),
		observationFamily(1, "meal", "Source", "X", "Y", "Paste"),
		observationFamily(2, "access", "Reachable", "PatientAccessible"),
	},
	ObservationFacetStorageDestinations: {
		observationFamily(0, "selection", "Pawn", "Stack"),
		observationFamily(1, "known", "Known"),
		observationFamily(2, "loose_stack", "FirstLooseKnown", "FirstLoose"),
		observationFamily(3, "storage", "Storage"),
	},
	ObservationFacetBurialDestinations: {
		observationFamily(0, "selection", "Worker", "Corpse"),
		observationFamily(1, "destination", "Grave", "X", "Y", "Found"),
	},
	ObservationFacetClimate: {
		observationFamily(0, "climate", "Climate"),
		observationFamily(1, "daily_mean", "DailyMean"),
	},
	ObservationFacetHomeReach: {
		observationFamily(0, "bounds", "Width", "Height"),
		observationFamily(1, "reach", "Bits"),
	},
	ObservationFacetPlacementFacts: {
		observationFamily(0, "selection", "Build", "Stuff", "Facing", "Rows.Cell"),
		observationFamily(1, "definition", "Info"),
		observationFamily(2, "material", "MaterialKnown", "Material"),
		observationFamily(3, "footprint", "Rows.Footprint"),
		observationFamily(4, "placement", "Rows.Allowed", "Rows.Reason"),
	},
	ObservationFacetSightFacts: {
		observationFamily(0, "selection", "From", "To"),
		observationFamily(1, "sight", "Visible"),
	},
	ObservationFacetRecreationJobs: {
		observationFamily(0, "identity", "Pawn", "Resident", "Standing"),
		observationFamily(1, "activity", "ActiveJob", "ActiveJoy", "ActiveFacility", "ActivePerforming", "ActiveFacilityUsable", "FacilityRetryAt"),
		observationFamily(2, "facilities", "Facilities"),
		observationFamily(3, "wander", "WanderAvailable"),
	},
	ObservationFacetFireCells: {
		observationFamily(0, "position", "X", "Y"),
		observationFamily(1, "size", "Size"),
		observationFamily(2, "home", "InHome"),
	},
	ObservationFacetTacticalCells: {
		observationFamily(0, "bounds", "ID", "X", "Y", "Width", "Height"),
		observationFamily(1, "terrain", "Cells.Flags"),
		observationFamily(2, "roof", "Cells.Roof"),
		observationFamily(3, "cover", "Cells.CoverKind"),
		observationFamily(4, "fire", "Cells.Fire"),
		observationFamily(5, "room", "Cells.RoomWalk"),
	},
	ObservationFacetTacticalAccess: {
		observationFamily(0, "bounds", "Width", "Height"),
		observationFamily(1, "raid_points", "RaidPoints"),
		observationFamily(2, "pawn_position", "Pawns.Pawn", "Pawns.X", "Pawns.Y"),
		observationFamily(3, "pawn_access", "Masks", "Pawns.Area", "Pawns.Reachable", "WorkIncluded", "Pawns.WorkAllowed", "Pawns.WorkSpotReachable"),
		observationFamily(4, "reservations", "Reservations"),
		observationFamily(5, "power", "Power"),
	},
	ObservationFacetMiningSites: {
		observationFamily(0, "anchor", "HomeX", "HomeY"),
		observationFamily(1, "site_position", "Rows.X", "Rows.Y"),
		observationFamily(2, "site_rock", "Rows.Stone", "Rows.Ore", "Rows.RockWall", "Rows.RoofFlags", "Rows.Smoothed", "Rows.Visible"),
		observationFamily(3, "site_designation", "Rows.MineMarked", "Rows.ClaimOwner"),
		observationFamily(4, "site_access", "Rows.HomeDistance"),
		observationFamily(5, "site_yield", "Rows.WorkTicks", "Rows.ChunkKind", "Rows.ChunkCount", "Rows.ChunkChanceDenominator"),
		observationFamily(6, "ore_yields", "OreYields"),
		observationFamily(7, "workers", "Workers"),
	},
	ObservationFacetMaterialFacts: {
		observationFamily(0, "stock", "FreeStock"),
		observationFamily(1, "frame_demand", "FrameDemand"),
		observationFamily(2, "frame_material", "Frames"),
	},
	ObservationFacetWoodCut: {
		observationFamily(0, "identity", "ID", "Species", "Tree"),
		observationFamily(1, "position", "X", "Y"),
		observationFamily(2, "growth", "Mature", "Choppable"),
		observationFamily(3, "designation", "Cut", "ClaimOwner"),
		observationFamily(4, "yield", "WoodYield", "CutWork"),
	},
	ObservationFacetPawnOperational: {
		observationFamily(0, "identity", "Pawn.ID", "Pawn.Name", "Operational.ID", "Operational.Map", "Operational.Name"),
		observationFamily(1, "position", "Pawn.X", "Pawn.Y", "Operational.X", "Operational.Y"),
		observationFamily(2, "membership", "Pawn.Alive", "Pawn.Colonist", "Pawn.Prisoner", "Pawn.Slave", "Operational.Colonist", "Operational.Visitor", "Operational.Alive", "Operational.HomeVisibleKnown", "Operational.HomeVisible"),
		observationFamily(3, "draft", "Pawn.Drafted", "Operational.Drafted"),
		observationFamily(4, "prison", "Pawn.SuppressionLow", "Pawn.PrisonMode", "Pawn.NextVisit"),
		observationFamily(5, "bed", "Pawn.HasBed"),
		observationFamily(6, "apparel", "Pawn.NoTorsoClothing", "Pawn.NoLegClothing", "Pawn.Apparel", "Pawn.ApparelForced", "Pawn.ApparelPolicy", "Pawn.Worn"),
		observationFamily(7, "area", "Pawn.Area"),
		observationFamily(8, "job", "Pawn.Job", "Pawn.Native.Job", "Pawn.Native.JobState", "Pawn.Native.JobActive", "Operational.Job.Kind", "Operational.Job.State", "Operational.Job.Failure", "Operational.Job.KindID", "Operational.Job.Source", "Operational.Job.Active", "Operational.Job.Forced", "Operational.Job.Idle", "Operational.Job.Eating"),
		observationFamily(9, "work", "Pawn.Native.Work", "Pawn.CanConstruct", "Pawn.CanMine", "Pawn.CanHaul", "Pawn.CanCraft", "Operational.Work"),
		observationFamily(10, "skills", "Pawn.Native.Skills", "Pawn.MedicineSkill", "Operational.Skills"),
		observationFamily(11, "activity", "Pawn.Native.Asleep", "Operational.Asleep"),
		observationFamily(12, "needs", "Pawn.Native.Hungry", "Pawn.State.Hunger", "Pawn.State.Rest", "Pawn.State.HungerBand", "Pawn.State.Seeking", "Pawn.State.Hungry", "Pawn.State.Tired", "Pawn.State.Exhausted", "Pawn.State.Starving", "Operational.Needs.Hunger", "Operational.Needs.Rest", "Operational.Needs.HungerBand", "Operational.Needs.Seeking", "Operational.Needs.Hungry", "Operational.Needs.Tired", "Operational.Needs.Exhausted", "Operational.Needs.Starving"),
		observationFamily(13, "care", "Pawn.Native.Helpless", "Pawn.Native.FeedDue", "Pawn.State.Resting", "Pawn.Medical.CareLevel", "Pawn.Medical.NeedsTending", "Pawn.Medical.NeedsBedRest", "Pawn.Medical.TendedUntil", "Pawn.Medical.Helpless", "Pawn.Medical.Meals"),
		observationFamily(14, "health", "Pawn.Medical.Status", "Pawn.Medical.Health", "Pawn.Medical.Injury", "Operational.Health.Status", "Operational.Health.Cause", "Operational.Health.HitPoints", "Operational.Health.Injury", "Operational.Health.Standing", "Pawn.Native.Standing"),
		observationFamily(15, "surgery", "Pawn.Medical.Operations", "Pawn.Medical.Surgeries"),
		observationFamily(16, "diet", "Pawn.Medical.FoodPolicy", "Pawn.Medical.FoodAssigned", "Operational.Diet"),
		observationFamily(17, "clinical_membership", "Pawn.Medical.Prisoner"),
		observationFamily(18, "schedule", "Pawn.Schedule", "Operational.Schedule"),
		observationFamily(19, "equipment", "Pawn.WeaponForced", "Operational.Wielded"),
		observationFamily(20, "clock", "Operational.Tick"),
		observationFamily(21, "orders", "Operational.QueuedOrderCount", "Operational.OrderDue", "Pawn.Native.OrderDue", "Pawn.State.QueuedOrders"),
		observationFamily(22, "guard", "Operational.FatalGuardKnown", "Operational.FatalGuardMode"),
		observationFamily(23, "biography", "Operational.BioKnown", "Operational.AgeDays", "Operational.BiologicalAgeRate", "Operational.TraitKeys"),
		observationFamily(24, "job_route", "Operational.Job.Path", "Operational.Job.PathIndex", "Operational.Job.Route", "Operational.Job.RouteIndex", "Operational.Job.SpareX", "Operational.Job.SpareY", "Operational.Job.HasSpare", "Operational.Job.Pickups", "Operational.Job.PickupIndex"),
		observationFamily(25, "job_claims", "Operational.Job.TargetReservation", "Operational.Job.DestinationReservation", "Operational.Job.TargetTileReservation", "Operational.Job.DestinationTileReservation", "Operational.Job.SpareTileReservation"),
		observationFamily(26, "thoughts", "Operational.Thoughts", "Operational.BreakThresholds"),
		observationFamily(27, "capacity", "Operational.Health.ConsciousnessPermille", "Operational.Health.MovingPermille", "Operational.Health.ManipulationPermille", "Operational.Health.PainPermille", "Operational.Health.MalnutritionPermille"),
		observationFamily(28, "bleeding", "Operational.Health.Bleeding", "Operational.Health.BleedPerDayPermille", "Operational.Health.BleedDeathHours", "Operational.Health.InfectionPercent", "Operational.Health.InfectionLosing", "Operational.Health.UntendedHours", "Pawn.Medical.Infection", "Pawn.Medical.UntendedHours", "Pawn.Medical.InfectionLosing", "Pawn.Medical.Bleeding", "Pawn.Medical.BleedDeathHours", "Pawn.Medical.BleedPerDay"),
		observationFamily(29, "temperature", "Operational.Health.Hypothermia", "Operational.Health.Heatstroke", "Operational.Health.AirTemperature", "Operational.Health.ComfortMin", "Operational.Health.ComfortMax"),
		observationFamily(30, "body_parts", "Operational.Health.Missing", "Operational.Health.MissingUncovered", "Operational.Health.Replaceable", "Operational.Health.ReplaceableKnown"),
		observationFamily(31, "care_policy", "Operational.Care.CareLevel", "Operational.Care.CareLabel", "Operational.Care.SelfTendAllowed", "Operational.Care.RestWhenHurt"),
		observationFamily(32, "care_state", "Operational.Care.Resting", "Operational.Care.BedRest", "Operational.Care.NeedsBedRest", "Operational.Care.NeedsTending", "Operational.Care.Tended", "Operational.Care.TendedUntil", "Operational.Care.OnMedicalBed", "Operational.Care.CarriedBy", "Operational.Care.Carrying", "Operational.Care.HeldBed", "Operational.Care.SleptAtBedID", "Operational.Care.RestRetryAt", "Operational.Care.Helpless", "Operational.Care.FeedRetryAt", "Operational.Care.PatientReservationOwner", "Operational.Care.PatientReserved", "Operational.Care.PatientAssignmentKnown", "Operational.Care.PatientAssignmentEligible"),
		observationFamily(33, "pack", "Operational.Pack"),
		observationFamily(34, "speech_needs", "Operational.SpeechNeedBands"),
		observationFamily(35, "drugs", "Operational.Drugs"),
		observationFamily(36, "reservations", "Operational.Reservations"),
		observationFamily(37, "production_ready", "Pawn.CookReady", "Pawn.CraftReady"),
		observationFamily(38, "doctor_ready", "Pawn.DoctorReady", "Pawn.Idle"),
		observationFamily(39, "needs_environment", "Pawn.Recreation", "Pawn.Mood", "Operational.Needs.NeedsComfort", "Operational.Needs.PasteReady", "Operational.Needs.Recreation", "Operational.Needs.Mood", "Operational.Needs.Comfort", "Operational.Needs.Beauty", "Operational.Needs.Outdoors"),
		observationFamily(40, "job_assignment", "Operational.Job.Target", "Operational.Job.Carry", "Operational.Job.Destination", "Operational.Job.TargetX", "Operational.Job.TargetY", "Operational.Job.DestinationX", "Operational.Job.DestinationY", "Operational.Job.BillIndex"),
		observationFamily(41, "job_progress", "Operational.Job.WorkLeft", "Operational.Job.Count"),
		observationFamily(42, "job_context", "Operational.Job.BillBench", "Operational.Job.BillRecipe", "Operational.Job.HaulKind"),
		observationFamily(43, "body_health", "Pawn.Medical.Wounded", "Pawn.Medical.Disease", "Operational.Health.HasBody", "Operational.Health.Wounded"),
		observationFamily(44, "mental_break", "Pawn.Native.Breaking", "Operational.Breaking", "Operational.Break"),
		observationFamily(45, "speech_capacity", "Operational.CanTalk"),
		// Exact pack contents have their own physical owner; capacity and
		// room in the original composite Pack remain current-only.
		observationFamily(46, "pack_items", "Operational.PackItems"),
	},
	ObservationFacetPawnOpinions: {
		observationFamily(0, "selection", "Pawn"),
		observationFamily(1, "opinion", "Opinion"),
	},
	ObservationFacetPawnPaths: {
		observationFamily(0, "selection", "Pawn", "From", "Destination"),
		observationFamily(1, "route", "Known", "Found", "Path"),
		observationFamily(2, "room", "DestinationRoomKnown", "DestinationRoom", "DestinationRoomWalkable"),
		observationFamily(3, "clearance", "GuardClearance"),
	},
	ObservationFacetTradeOrderReadiness: {
		observationFamily(0, "selection", "Pawn", "Target", "Order"),
		observationFamily(1, "admission", "Known", "Ready", "Reason"),
		observationFamily(2, "route", "From", "TargetCell", "JobCell", "End", "Path"),
		observationFamily(3, "preview", "PreviewKnown", "PreviewAvailable"),
	},
	ObservationFacetPowerPlanBudget: {
		observationFamily(0, "selection", "ConsumerID", "ConsumerPart", "Anchor", "Parts"),
		observationFamily(1, "connectivity", "Known", "Connected"),
		observationFamily(2, "budget", "Budget"),
	},
	ObservationFacetHuntTargetReadiness: {
		observationFamily(0, "selection", "Pawn", "Animal"),
		observationFamily(1, "target", "Marked", "Wild", "ReservedBy", "TargetFacts"),
		observationFamily(2, "actor", "WorkEnabled", "WeaponEligible", "Idle", "Postponed", "AreaAllowed"),
		observationFamily(3, "route", "RouteKnown", "RouteFound", "From", "TargetCell", "End", "Path"),
		observationFamily(4, "readiness", "Known", "Ready"),
	},
	ObservationFacetCurrentGroundFacts: {
		observationFamily(0, "position", "Cell"),
		observationFamily(1, "terrain", "Ground.Terrain", "Ground.Walkable", "Ground.Rock", "Ground.Water", "Ground.TerrainWalkable", "Ground.Fogged", "Ground.Smoothable"),
		observationFamily(2, "roof", "Ground.Roofed", "Ground.RoofSupported", "Ground.RoofPlanBuild", "Ground.RoofPlanRemove", "Ground.RoofNoAuto"),
		observationFamily(3, "room", "Ground.Room"),
		observationFamily(4, "area", "Ground.InHome", "Ground.Zone", "Ground.ZoneID"),
		observationFamily(5, "fertility", "Ground.Fertility", "Ground.SeasonGrowable", "Ground.Growable"),
		observationFamily(6, "temperature", "Temperature"),
		observationFamily(7, "occupancy", "FirstLoose", "Plant", "PlantBlocksPlacement"),
		observationFamily(8, "zone_eligibility", "GrowRefusal", "StockpileRefusal", "DumpRefusal", "PenRefusal"),
		observationFamily(9, "pen_membership", "PenProtected"),
		observationFamily(10, "work_access", "WorkPawns", "TileReserved"),
		observationFamily(11, "wood", "Wood", "GrowCutAllowed", "WoodCutWorkers"),
		observationFamily(12, "mining", "MiningSite", "MiningHome", "MiningWorkers", "MiningRoof", "MiningRoofSafe"),
	},
	ObservationFacetCurrentPlacementFacts: {
		observationFamily(0, "selection", "Build", "Stuff", "Facing", "Rows.Cell"),
		observationFamily(1, "definition", "Info"),
		observationFamily(2, "material", "MaterialKnown", "Material"),
		observationFamily(3, "footprint", "Rows.Footprint"),
		observationFamily(4, "placement", "Rows.Allowed", "Rows.Reason"),
		observationFamily(5, "power", "Rows.PowerFitKnown", "Rows.PowerFit"),
		observationFamily(6, "replacement", "Rows.SwapKnown", "Rows.SwapID", "Rows.ReplaceKnown", "Rows.ReplaceID"),
		observationFamily(7, "access", "Rows.Access"),
	},
	ObservationFacetProspectivePawnPaths: {
		observationFamily(0, "selection", "Pawn", "From", "Destination"),
		observationFamily(1, "route", "Known", "Found", "Path"),
		observationFamily(2, "room", "DestinationRoomKnown", "DestinationRoom", "DestinationRoomWalkable"),
		observationFamily(3, "clearance", "GuardClearance"),
		observationFamily(4, "prospective", "ProspectiveReach", "ProspectiveClearance"),
	},
	ObservationFacetExitAccess: {
		observationFamily(0, "selection", "Pawn", "Destination", "BlockIDs"),
		observationFamily(1, "route", "Known", "InArea", "Reachable", "PathFound", "Path"),
		observationFamily(2, "obstruction", "ObstructionKnown", "ObstructionFound", "Route", "Obstacles"),
	},
	ObservationFacetLightRooms: {
		observationFamily(0, "selection", "Room"),
		observationFamily(1, "cells", "Known", "Cells"),
	},
	ObservationFacetLightSamples: {
		observationFamily(0, "selection", "Request", "Origin"),
		observationFamily(1, "light", "Known", "Output"),
		observationFamily(2, "geometry", "Cells", "Sight"),
	},
	ObservationFacetCommsPreview: {
		observationFamily(0, "selection", "Pawn", "Target"),
		observationFamily(1, "preview", "Known", "Preview"),
	},
	ObservationFacetPrisonCapture: {
		observationFamily(0, "selection", "Pawn", "Target"),
		observationFamily(1, "capture", "Known", "PlanReason", "ForcedReason"),
		observationFamily(2, "bed", "BedFound", "Bed"),
	},
	ObservationFacetPrisonCurrent: {
		observationFamily(0, "medicine", "MedicineReserve"),
		observationFamily(1, "demand", "Demand"),
	},
	ObservationFacetConstructionOptions: {
		observationFamily(0, "selection", "Build"),
		observationFamily(1, "options", "Known", "Materials", "Architect"),
	},
	ObservationFacetBedDemand: {
		observationFamily(0, "selection", "Protected"),
		observationFamily(1, "demand", "Demand"),
		observationFamily(2, "safe_sleep", "SafeSleepResidents", "ShelterDeficit", "SafeSleepDeficit"),
	},
	ObservationFacetGuestCare: {
		observationFamily(0, "selection", "Pawn", "Target"),
		observationFamily(1, "food", "Known", "Found", "X", "Y", "Free", "FoodTargetKnown", "FirstLoose"),
	},
	ObservationFacetCombatPairs: {
		observationFamily(0, "selection", "Pawn", "Target", "ApproachRequested"),
		observationFamily(1, "known", "Known"),
		observationFamily(2, "participants", "Actor", "Other"),
		observationFamily(3, "attack", "Outgoing", "Incoming"),
		observationFamily(4, "flight", "OutgoingFlight", "IncomingFlight"),
		observationFamily(5, "approach", "Support", "Contact", "SupportAttack", "ContactAttack"),
	},
	ObservationFacetTimedPawnPaths: {
		observationFamily(0, "selection", "Pawn", "From", "Destination"),
		observationFamily(1, "route", "Known", "Found", "Path"),
		observationFamily(2, "room", "DestinationRoomKnown", "DestinationRoom", "DestinationRoomWalkable"),
		observationFamily(3, "clearance", "GuardClearance"),
		observationFamily(4, "timing", "Timing"),
		observationFamily(5, "after_undraft", "AfterUndraftGuardClearance"),
	},
	ObservationFacetPawnSight: {
		observationFamily(0, "selection", "Pawn", "Target", "From", "To"),
		observationFamily(1, "sight", "Known", "Visible"),
	},
	ObservationFacetPawnClinical: {
		observationFamily(0, "identity", "Pawn.ID", "Facts.ID", "Facts.Map"),
		observationFamily(1, "position", "Pawn.X", "Pawn.Y", "Facts.X", "Facts.Y"),
		observationFamily(2, "membership", "Pawn.Alive", "Pawn.Colonist", "Pawn.Prisoner", "Facts.Alive", "Facts.Colonist", "Facts.Visitor", "Facts.HomeVisibleKnown", "Facts.HomeVisible"),
		observationFamily(3, "draft", "Pawn.Drafted", "Facts.Drafted"),
		observationFamily(4, "activity", "Facts.Asleep", "Facts.Breaking", "Facts.Break"),
		observationFamily(5, "orders", "Facts.OrderDue", "Facts.QueuedOrderCount"),
		observationFamily(6, "needs", "Facts.Needs"),
		observationFamily(7, "health", "Facts.Health.Status", "Facts.Health.Cause", "Facts.Health.HitPoints", "Facts.Health.Injury", "Facts.Health.HasBody", "Facts.Health.Standing", "Facts.Health.Wounded"),
		observationFamily(8, "capacity", "Facts.Health.ConsciousnessPermille", "Facts.Health.MovingPermille", "Facts.Health.ManipulationPermille", "Facts.Health.PainPermille", "Facts.Health.MalnutritionPermille"),
		observationFamily(9, "bleeding", "Facts.Health.Bleeding", "Facts.Health.BleedPerDayPermille", "Facts.Health.BleedDeathHours", "Facts.Health.InfectionPercent", "Facts.Health.InfectionLosing", "Facts.Health.UntendedHours"),
		observationFamily(10, "temperature", "Facts.Health.Hypothermia", "Facts.Health.Heatstroke", "Facts.Health.AirTemperature", "Facts.Health.ComfortMin", "Facts.Health.ComfortMax"),
		observationFamily(11, "body_parts", "Facts.Health.Missing", "Facts.Health.MissingUncovered", "Facts.Health.Replaceable", "Facts.Health.ReplaceableKnown"),
		observationFamily(12, "care", "Facts.Care"),
		observationFamily(13, "job", "Facts.Job"),
		observationFamily(14, "work", "Facts.DoctorWork", "Facts.DoctorWorkKnown", "Facts.HaulWork", "Facts.HaulWorkKnown"),
		observationFamily(15, "reservations", "Facts.ReservationCount", "Facts.ReservationCountKnown"),
		observationFamily(16, "skill", "Facts.MedicineSkill", "Facts.MedicineSkillKnown"),
		observationFamily(17, "schedule", "Facts.ScheduleCurrent"),
		observationFamily(18, "clock", "Facts.Tick"),
		observationFamily(19, "facts_presence", "FactsPresent"),
	},
}
