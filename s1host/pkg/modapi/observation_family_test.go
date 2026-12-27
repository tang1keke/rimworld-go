package modapi

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"rimworld-go/internal/application/game/behavior"
)

func TestObservationFamilyCatalog(t *testing.T) {
	wantIDs := []FacetID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 15, 16, 17, 18, 19, 20, 21, 64, 65, 66, 67, 68, 70, 71, 72, 73, 74, 75, 76, 77, 80, 81, 82, 83, 84, 85, 86, 87, 88, 89, 90, 91, 92, 93, 94, 95, 96, 97, 98, 99, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 115, 116, 117, 118, 119, 120, 121}
	if got := ObservationFacetIDs(); !slices.Equal(got, wantIDs) {
		t.Fatalf("facet ID drift: got %v, want %v", got, wantIDs)
	}
	for _, facet := range wantIDs {
		var all FamilyMask
		paths := make(map[string]FamilyMask)
		names := make(map[string]bool)
		for _, family := range ObservationFamilies(facet) {
			if family.Mask == 0 || family.Mask&(family.Mask-1) != 0 || family.Mask <= all || len(family.Fields) == 0 || family.Name == "" || names[family.Name] {
				t.Fatalf("facet %d: invalid family %#v", facet, family)
			}
			all |= family.Mask
			names[family.Name] = true
			for _, path := range family.Fields {
				if path == "" {
					t.Fatalf("facet %d: empty path", facet)
				}
				for prev := range paths {
					if prev == path || strings.HasPrefix(prev, path+".") || strings.HasPrefix(path, prev+".") {
						t.Fatalf("facet %d: overlapping fields %s and %s", facet, prev, path)
					}
				}
				paths[path] = family.Mask
				if got, ok := ObservationFieldFamily(facet, path); !ok || got != family.Mask {
					t.Fatalf("facet %d field %s: lookup = %d, %v", facet, path, got, ok)
				}
				if got, size, ok := ObservationFieldFamilySize(facet, path); !ok || got != family.Mask || size != len(family.Fields) {
					t.Fatalf("facet %d field %s: shape = %d/%d, %v", facet, path, got, size, ok)
				}
			}
			if got, ok := ObservationFamilyFields(facet, family.Mask); !ok || !slices.Equal(got, family.Fields) {
				t.Fatalf("facet %d family %s: expansion = %v, %v", facet, family.Name, got, ok)
			}
		}
		if ObservationFamilyMask(facet) != all {
			t.Fatalf("facet %d: all-mask mismatch", facet)
		}
		if got, ok := ObservationFamilyFields(facet, all); !ok || len(got) != len(paths) {
			t.Fatalf("facet %d: incomplete expansion", facet)
		}
		if _, ok := ObservationFamilyFields(facet, 0); ok {
			t.Fatalf("facet %d: zero mask expanded implicitly", facet)
		}
		if _, ok := ObservationFamilyFields(facet, all|FamilyMask(1)<<63); ok && all&(FamilyMask(1)<<63) == 0 {
			t.Fatalf("facet %d: unknown bit accepted", facet)
		}
	}
	for _, facet := range []FacetID{0, 13, 69, 78, 79, 122, ^FacetID(0)} {
		if ObservationFamilies(facet) != nil || ObservationFamilyMask(facet) != 0 {
			t.Fatalf("unsupported facet %d is not known-empty", facet)
		}
		if _, ok := ObservationFamilyFields(facet, 1); ok {
			t.Fatalf("unsupported facet %d expanded", facet)
		}
	}
}

func TestObservationFamilyIsolation(t *testing.T) {
	facet := ObservationFacetPawns
	pos, ok := ObservationFieldFamily(facet, "Pawn.X")
	if !ok || pos != FamilyMask(1)<<1 {
		t.Fatal("pawn position bit drift")
	}
	fields, ok := ObservationFamilyFields(facet, pos)
	if !ok || !slices.Equal(fields, []string{"Pawn.X", "Pawn.Y", "Facts.X", "Facts.Y"}) {
		t.Fatalf("position must not read other families: %v", fields)
	}
	for _, path := range []string{"Pawn", "Facts", "Facts.Health", "Facts.NoSuchField", "pawn.X", "Facts.Skills.Level"} {
		if _, ok := ObservationFieldFamily(facet, path); ok {
			t.Fatalf("path %q accepted implicitly", path)
		}
	}
	families := ObservationFamilies(facet)
	families[1].Fields[0] = "corrupted"
	families[1].Mask = 0
	fields[0] = "corrupted"
	if got, ok := ObservationFieldFamily(facet, "Pawn.X"); !ok || got != pos {
		t.Fatal("returned descriptor or field slice aliases catalog")
	}
	for _, tc := range []struct {
		facet FacetID
		a, b  string
	}{
		{ObservationFacetVisiblePlants, "BlightKnown", "Blighted"},
		{ObservationFacetBuildings, "BedSpotKnown", "BedSpot"},
		{ObservationFacetPawns, "Facts.Health.ReplaceableKnown", "Facts.Health.Replaceable"},
		{ObservationFacetPawnOperational, "Operational.HomeVisibleKnown", "Operational.HomeVisible"},
		{ObservationFacetPawnClinical, "Facts.DoctorWorkKnown", "Facts.DoctorWork"},
		{ObservationFacetTacticalAccess, "Masks", "Pawns.WorkSpotReachable"},
		{ObservationFacetCurrentPlacementFacts, "Rows.PowerFitKnown", "Rows.PowerFit"},
	} {
		a, aok := ObservationFieldFamily(tc.facet, tc.a)
		b, bok := ObservationFieldFamily(tc.facet, tc.b)
		if !aok || !bok || a != b {
			t.Fatalf("facet %d: dependent fields %s and %s split", tc.facet, tc.a, tc.b)
		}
	}
	if _, ok := ObservationFieldFamily(ObservationFacetPlacementFacts, "Rows.PowerFit"); ok {
		t.Fatal("legacy selected placement does not publish current power fit")
	}
	if _, ok := ObservationFieldFamily(ObservationFacetPawnOperational, "Operational.Social"); ok {
		t.Fatal("operational scope must not silently read social")
	}
}

// Check the actual exported Core row types, not a separately invented field
// model. A catalog path may explicitly be an atomic object or collection;
// only split paths are traversed. Embedded public fields are flattened as
// in the existing CBOR payload. Page-only metadata is excluded explicitly.
func assertObservationShape(t *testing.T, facet FacetID, typ reflect.Type, excluded ...string) {
	t.Helper()
	all, ok := ObservationFamilyFields(facet, ObservationFamilyMask(facet))
	if !ok {
		t.Fatalf("facet %d: no fields", facet)
	}
	seen := make(map[string]bool)
	var visit func(reflect.Type, string)
	visit = func(typ reflect.Type, prefix string) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct {
			t.Fatalf("facet %d: cannot descend into %s (%v)", facet, prefix, typ)
		}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			if f.Anonymous {
				visit(f.Type, prefix)
				continue
			}
			path := prefix + f.Name
			if slices.Contains(excluded, path) {
				continue
			}
			if slices.Contains(all, path) {
				seen[path] = true
				continue
			}
			if slices.ContainsFunc(all, func(p string) bool { return strings.HasPrefix(p, path+".") }) {
				visit(f.Type, path+".")
				continue
			}
			t.Errorf("facet %d: public field omitted: %s", facet, path)
		}
	}
	visit(typ, "")
	for _, path := range all {
		if !seen[path] {
			t.Errorf("facet %d: nonexistent or misplaced field: %s", facet, path)
		}
	}
}

func TestObservationFamilyCoreRowShapes(t *testing.T) {
	type pawnEntry struct {
		Pawn         behavior.Pawn
		FactsPresent bool
		Facts        behavior.PawnFacts
	}
	type operationalEntry struct {
		Pawn        behavior.Pawn
		Operational struct {
			behavior.PawnOperationalFacts
			// Additional observation-only physical projection. The legacy
			// composite API does not duplicate this list.
			PackItems []behavior.PawnPackItem
		}
	}
	type adapterEntry struct {
		Pawn         behavior.PawnAdapterPublicV1
		FactsPresent bool
		Facts        behavior.PawnAdapterSelectedFactsV1
	}
	type construction struct {
		Rooms     []behavior.Room
		Frames    []behavior.Frame
		PowerNets []behavior.PowerNet
		Refills   []behavior.RefillDemand
	}
	type production struct {
		Recipes         []behavior.Recipe
		Work            behavior.MapWork
		Research        []behavior.Research
		Locked          []string
		ResearchBenches *[]behavior.ResearchBench
	}
	type research struct {
		Research        []behavior.Research
		Locked          []string
		ResearchBenches *[]behavior.ResearchBench
	}
	type ecology struct {
		Plants    []behavior.Plant
		GrowZones []behavior.GrowZone
		Pots      []behavior.Pot
		Animals   []behavior.Animal
		Pens      []behavior.Pen
		Diets     []behavior.DietPolicy
	}
	type ecologyAuxAnimal struct {
		behavior.Animal
		RopeHandler uint64
		Leading     bool
	}
	type ecologyAux struct {
		HuntAnimal    *ObservationHuntAnimal
		LivestockTask *ObservationLivestockTask
		Animals       []ecologyAuxAnimal
		GrowZones     []behavior.GrowZone
		Pots          []behavior.Pot
		Pens          []behavior.Pen
		Diets         []behavior.DietPolicy
	}
	type summary struct {
		Map             behavior.MapInfo
		MapIDs          []uint32
		Calendar        behavior.Calendar
		Wealth          int
		Seed            uint64
		Colonists       int
		ApparelPolicies []behavior.ApparelPolicy
		FoodReserve     behavior.FoodReserve
		Gatherings      *behavior.GatheringFacts
	}
	type areas struct {
		Stockpiles []behavior.Stockpile
		Anchor     behavior.HomeAnchor
		Areas      []behavior.Area
		AreaSlots  int
	}
	// PF9 includes a dedicated Native pursuit row, not another
	// field of the legacy behavior.Tactical snapshot.
	type nativeTactical struct {
		behavior.Tactical
		Pursuits []behavior.TacticalPursuitFact
	}
	type tactical struct {
		Tactical          nativeTactical
		Raiders           []behavior.RaiderFact
		Raids             behavior.RaidFacts
		RaiderIDs         []uint64
		StandingRaiderIDs []uint64
	}
	type visits struct {
		Groups      []behavior.VisitGroup
		WorldPawns  []behavior.WorldPawn
		Expeditions behavior.Expeditions
	}
	type environment struct {
		Situation   behavior.SituationFacts
		Fire        []behavior.Cell
		Hostile     []behavior.Cell
		OutdoorTemp int
	}
	type forage struct {
		Reserve    behavior.FoodReserve
		Candidates []behavior.ForageCandidate
	}
	type medical struct {
		Patients  []behavior.MedicalPatient
		Beds      []behavior.MedicalBed
		Medicines []behavior.NativeStack
		Diets     []behavior.DietPolicy
	}
	type gear struct {
		Pawns  []behavior.GearPawn
		Stacks []behavior.GearStack
	}
	type livestockObservationAnimal struct {
		behavior.LivestockAnimal
		ManagedTame, ManagedMark bool
	}
	type managedLivestockAnimal struct {
		ID           uint64
		Species      string
		Tame, Marked bool
	}
	type livestock struct {
		ManagedAnimals   []managedLivestockAnimal
		Animals          []livestockObservationAnimal
		Feed             []behavior.LivestockFeed
		Caps             []behavior.AnimalCap
		BestHandlerSkill int
	}
	type opportunity struct {
		ScopedSubset bool
		FullEligible int
		Reserve      behavior.FoodReserve
		Candidates   []behavior.ForageCandidate
	}
	type pawnHaul struct {
		Pawn                                            uint64
		PackCapacityGrams, PackUsedGrams, PackRoomGrams int
		Stacks                                          []behavior.HaulStack
	}
	for _, tc := range []struct {
		facet    FacetID
		shape    any
		excluded []string
	}{
		{ObservationFacetSummary, summary{}, nil},
		{ObservationFacetPawns, pawnEntry{}, nil},
		{ObservationFacetItems, behavior.Item{}, nil},
		{ObservationFacetBuildings, behavior.Building{}, nil},
		{ObservationFacetConstruction, construction{}, nil},
		{ObservationFacetProduction, production{}, nil},
		{ObservationFacetEcology, ecology{}, nil},
		{ObservationFacetAreas, areas{}, nil},
		{ObservationFacetTactical, tactical{}, nil},
		{ObservationFacetVisitsWorld, visits{}, nil},
		{ObservationFacetEnvironment, environment{}, nil},
		{ObservationFacetQuests, behavior.Quest{}, nil},
		{ObservationFacetMasks, behavior.NativeMaskChunk{}, nil},
		{ObservationFacetMapWork, behavior.MapWork{}, nil},
		{ObservationFacetPawnSurvival, behavior.PawnSurvivalRow{}, nil},
		{ObservationFacetResearch, research{}, nil},
		{ObservationFacetFoodForage, forage{}, nil},
		{ObservationFacetFoodStock, behavior.HaulStack{}, nil},
		{ObservationFacetFoodEaters, behavior.FoodEaterFact{}, nil},
		{ObservationFacetMedicalFacts, medical{}, nil},
		{ObservationFacetGearFacts, gear{}, nil},
		{ObservationFacetTradeState, behavior.TradeCommsReadModel{}, nil},
		{ObservationFacetStockFacts, behavior.NativeStack{}, nil},
		{ObservationFacetLivestock, livestock{}, nil},
		{ObservationFacetPawnHaul, pawnHaul{}, nil},
		{ObservationFacetStockSource, behavior.NativeStack{}, nil},
		{ObservationFacetFoodOpportunity, opportunity{}, nil},
		{ObservationFacetPawnAdapter, adapterEntry{}, nil},
		{ObservationFacetVisiblePlants, behavior.Plant{}, nil},
		{ObservationFacetTacticalReach, behavior.TacticalReachPage{}, []string{"Map", "Tick", "SourceKnown", "AuxiliaryIncluded"}},
		{ObservationFacetConfiguration, Configuration{}, []string{"Map", "Tick"}},
		{ObservationFacetMapStock, behavior.HaulStack{}, nil},
		{ObservationFacetEcologyAux, ecologyAux{}, nil},
		// PF85 is the legacy ground projection. The two optional
		// selected-work fields are fully checked by PF106 below.
		{ObservationFacetGroundFacts, behavior.GroundFact{}, []string{"WorkPawns", "TileReserved"}},
		{ObservationFacetPatientMeals, behavior.MealWitness{}, nil},
		{ObservationFacetRecreationJobs, behavior.RecreationJobFact{}, nil},
		{ObservationFacetFireCells, behavior.NativeFireCell{}, nil},
		{ObservationFacetTacticalCells, behavior.NativeTacticalCellChunk{}, nil},
		{ObservationFacetTacticalAccess, behavior.TacticalAccessPage{}, []string{"Map", "Tick", "SourceKnown", "AuxiliaryIncluded"}},
		{ObservationFacetMiningSites, behavior.MiningSitesPage{}, []string{"Map", "Tick", "SourceKnown", "AuxiliaryIncluded"}},
		{ObservationFacetMaterialFacts, behavior.MaterialFacts{}, []string{"Map", "Tick", "SourceKnown"}},
		{ObservationFacetWoodCut, behavior.WoodCutFact{}, nil},
		{ObservationFacetPawnOperational, operationalEntry{}, nil},
		{ObservationFacetPawnOpinions, behavior.PawnOpinionWitness{}, nil},
		{ObservationFacetPawnPaths, behavior.PawnPathWitness{}, []string{"Timing", "AfterUndraftGuardClearance", "ProspectiveReach", "ProspectiveClearance"}},
		{ObservationFacetTradeOrderReadiness, behavior.TradeOrderReadiness{}, nil},
		{ObservationFacetTradeQuote, behavior.TradeQuoteResult{}, nil},
		{ObservationFacetPowerPlanBudget, behavior.PowerPlanWitness{}, nil},
		{ObservationFacetHuntTargetReadiness, behavior.HuntTargetWitness{}, nil},
		{ObservationFacetCurrentGroundFacts, behavior.CurrentGroundFact{}, nil},
		{ObservationFacetProspectivePawnPaths, behavior.PawnPathWitness{}, []string{"Timing", "AfterUndraftGuardClearance"}},
		{ObservationFacetExitAccess, behavior.ExitAccessWitness{}, nil},
		{ObservationFacetLightRooms, behavior.LightRoomWitness{}, nil},
		{ObservationFacetLightSamples, behavior.LightSampleWitness{}, nil},
		{ObservationFacetCommsPreview, behavior.CommsPreviewWitness{}, nil},
		{ObservationFacetPrisonCapture, behavior.PrisonCaptureWitness{}, nil},
		{ObservationFacetPrisonCurrent, behavior.PrisonCurrentFacts{}, nil},
		{ObservationFacetConstructionOptions, behavior.ConstructionOptionsWitness{}, nil},
		{ObservationFacetBedDemand, behavior.BedDemandWitness{}, nil},
		{ObservationFacetGuestCare, behavior.GuestCareWitness{}, nil},
		{ObservationFacetCombatPairs, behavior.CombatPairWitness{}, nil},
		{ObservationFacetTimedPawnPaths, behavior.PawnPathWitness{}, []string{"ProspectiveReach", "ProspectiveClearance"}},
		{ObservationFacetPawnSight, behavior.PawnSightWitness{}, nil},
		{ObservationFacetPawnClinical, behavior.PawnClinicalRow{}, nil},
	} {
		assertObservationShape(t, tc.facet, reflect.TypeOf(tc.shape), tc.excluded...)
	}
}
