// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/application/game/setupview"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func stripPrefix(fields map[string]any, prefix string) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		out[strings.TrimPrefix(k, prefix)] = v
	}
	return out
}

// fencePen builds a fenced enclosure from (x, y) to (x2, y2) with a gate on
// the south side and returns a pen marker placed inside.
func (c colony) fencePen(x, y, x2, y2 int) entity.EntityID {
	c.Helper()
	for i := x - 1; i <= x2+1; i++ {
		for j := y - 1; j <= y2+1; j++ {
			switch {
			case i == x && j == y2+1:
				c.build("fence gate", "wood", i, j)
			case i < x || i > x2 || j < y || j > y2:
				c.build("fence", "wood", i, j)
			}
		}
	}
	return c.build("pen marker", "wood", (x+x2)/2, (y+y2)/2)
}

func (c colony) tameAnimal(species string, x, y int) entity.EntityID {
	c.Helper()
	id, err := c.g.SpawnAnimal(species, x, y)
	if err != nil {
		c.Fatal(err)
	}
	a, _ := game.S1MapAnimals(c.m).Get(id)
	a.Tame = true
	game.S1MapAnimals(c.m).Set(id, a)
	return id
}

func (c colony) hideCell(x, y int) {
	c.Helper()
	hidden := game.S1FogStateHidden(game.S1MapFog(c.m))
	cell := y*c.g.Width() + x
	if cell>>6 >= len(hidden) {
		c.Fatal("fog bitmap not allocated")
	}
	hidden[cell>>6] |= 1 << (uint(cell) & 63)
}

func (c colony) revealCell(x, y int) {
	c.Helper()
	hidden := game.S1FogStateHidden(game.S1MapFog(c.m))
	cell := y*c.g.Width() + x
	hidden[cell>>6] &^= 1 << (uint(cell) & 63)
}

func readBuildingAll(t *testing.T, c colony, id entity.EntityID) map[string]any {
	t.Helper()
	cMask := nativeObsBuildingIdentity | nativeObsBuildingPosition | nativeObsBuildingDesignation | nativeObsBuildingOwnership
	fMask := modapi.ObservationFamilyMask(modapi.ObservationFacetBuildings) &^ cMask
	row, ok := observationConstructionFieldsBuildings(c.g, c.m, modapi.ObservationFacetBuildings, uint64(id), cMask)
	if !ok {
		t.Fatalf("building %d missing construction fields", id)
	}
	more, ok := observationFacilityFieldsBuildings(c.g, c.m, modapi.ObservationFacetBuildings, uint64(id), fMask)
	if !ok {
		t.Fatalf("building %d missing facility fields", id)
	}
	maps.Copy(row, more)
	wantFields(t, modapi.ObservationFacetBuildings, cMask|fMask, row)
	return row
}

func TestBuildingRowsFillTheContract(t *testing.T) {
	c := openGrass(t, 48, 36)
	pawn := c.pawn(6, 6)

	wall := c.build("wall", "wood", 10, 10)
	c.room(13, 9, 15, 11)
	bed := c.build("bed", "wood", 14, 10)
	if b := game.S1MapBldgs(c.m).Ref(bed); b != nil {
		b.Claimant = uint64(pawn)
		b.Medical = true
	}
	bench := c.build("workbench", "wood", 18, 10)
	c.do(command.Command{Kind: command.AddBill, X: 18, Y: 10, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1})
	c.do(command.Command{Kind: command.AddBill, X: 18, Y: 10, Recipe: uint8(recipe.Spear), Mode: uint8(recipe.Forever), Count: 1})

	gen := c.build("wood-fired generator", "steel", 6, 16)
	genSpec, _ := industry.FuelSpec(construction.WoodGenerator)
	game.S1Fuel(c.g)[gen] = genSpec.CapTicks
	lamp := c.build("lamp", "wood", 10, 16)

	fire := c.build("campfire", "wood", 24, 10)
	fireSpec, _ := industry.FuelSpec(construction.Campfire)
	game.S1Fuel(c.g)[fire] = fireSpec.CapTicks

	grave := c.build("grave", "", 28, 10)
	marker := c.fencePen(32, 16, 38, 22)
	trough := c.build("feeding trough", "wood", 34, 18)
	c.tameAnimal("cow", 36, 19)

	// Step once so power balances and the generator lights the lamp.
	c.g.Step(1)

	// A plain frame and a frame that replaces a wall.
	c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 10, Y: 14})
	plainFrame := game.S1MapFrameIDs(c.m)[len(game.S1MapFrameIDs(c.m))-1]

	replacedWall := c.build("wall", "wood", 12, 14)
	c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Door), Stuff: uint8(item.Wood), X: 12, Y: 14})
	replaceFrame := game.S1MapFrameIDs(c.m)[len(game.S1MapFrameIDs(c.m))-1]

	// Facet 4 (Buildings) and Facet 84 (BuildingDetails) on every piece.
	cMask4 := nativeObsBuildingIdentity | nativeObsBuildingPosition | nativeObsBuildingDesignation | nativeObsBuildingOwnership
	all84 := modapi.ObservationFamilyMask(modapi.ObservationFacetBuildingDetails)
	pieces := []entity.EntityID{wall, bed, bench, lamp, fire, grave, trough, marker}
	rows4 := make(map[entity.EntityID]behavior.Building, len(pieces))
	for _, id := range pieces {
		for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetBuildings) {
			var got map[string]any
			var ok bool
			if f.Mask&cMask4 != 0 {
				got, ok = observationConstructionFieldsBuildings(c.g, c.m, modapi.ObservationFacetBuildings, uint64(id), f.Mask)
			} else {
				got, ok = observationFacilityFieldsBuildings(c.g, c.m, modapi.ObservationFacetBuildings, uint64(id), f.Mask)
			}
			if !ok {
				t.Fatalf("facet 4 building %d family %s missing", id, f.Name)
			}
			wantFields(t, modapi.ObservationFacetBuildings, f.Mask, got)
		}
		rows4[id] = as[behavior.Building](t, readBuildingAll(t, c, id))

		for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetBuildingDetails) {
			got, ok := observationFacilityFieldsBuildingDetails(c.g, c.m, modapi.ObservationFacetBuildingDetails, uint64(id), f.Mask)
			if !ok {
				t.Fatalf("facet 84 building %d family %s missing", id, f.Name)
			}
			wantFields(t, modapi.ObservationFacetBuildingDetails, f.Mask, got)
		}
		det, ok := observationFacilityFieldsBuildingDetails(c.g, c.m, modapi.ObservationFacetBuildingDetails, uint64(id), all84)
		if !ok {
			t.Fatalf("facet 84 building %d missing", id)
		}
		wantFields(t, modapi.ObservationFacetBuildingDetails, all84, det)
		if (det["PowerKnown"] == true) != (id == lamp) {
			t.Errorf("building %d PowerKnown = %v", id, det["PowerKnown"])
		}
		if info := det["Info"].(behavior.BuildInfo); info.Name == "" {
			t.Errorf("building %d empty BuildInfo", id)
		}
		if fp := det["Footprint"].(behavior.Footprint); len(fp.Cells) == 0 {
			t.Errorf("building %d empty Footprint", id)
		}
	}

	if b := rows4[wall]; b.Build != "wall" || b.Stuff != "wood" || b.Bed || b.Bench || b.Electric || b.Burner {
		t.Errorf("wall row: %+v", b)
	}
	if b := rows4[bed]; !b.Bed || !b.Medical || !b.Claimed || b.Claimant != uint64(pawn) || !b.BedSpotKnown || b.Sleepers != 1 {
		t.Errorf("bed row: %+v", b)
	}
	if b := rows4[bench]; !b.Bench || len(b.Bills) != 2 || b.Bills[0].Recipe != "club" || b.Bills[1].Recipe != "spear" || b.Bills[0].Guard != nil {
		t.Errorf("bench row: %+v", b)
	}
	if b := rows4[lamp]; !b.Electric || !b.Powered {
		t.Errorf("lamp row: %+v", b)
	}
	if b := rows4[fire]; !b.Burner || b.FuelPct <= 0 {
		t.Errorf("campfire row: %+v", b)
	}
	if b := rows4[grave]; b.Build != "grave" || b.GraveFilled {
		t.Errorf("grave row: %+v", b)
	}
	if b := rows4[trough]; b.TroughCap != construction.TroughCapacity || b.TroughFilter != "plants" {
		t.Errorf("trough row: %+v", b)
	}
	if b := rows4[marker]; b.Build != "pen marker" {
		t.Errorf("pen marker row: %+v", b)
	}

	// Facet 5 (Construction): frames and singleton.
	frameMask := nativeObsFrameIdentity | nativeObsFramePosition | nativeObsFrameMaterials | nativeObsFrameProgress | nativeObsFrameReplacement
	if frameMask|nativeFacilityConstructionSingletonMask != modapi.ObservationFamilyMask(modapi.ObservationFacetConstruction) {
		t.Fatal("facet 5 family partition is incomplete")
	}
	for _, fid := range []entity.EntityID{plainFrame, replaceFrame} {
		for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetConstruction) {
			if f.Mask&frameMask == 0 {
				continue
			}
			got, ok := observationConstructionFieldsConstruction(c.g, c.m, modapi.ObservationFacetConstruction, uint64(fid), f.Mask)
			if !ok {
				t.Fatalf("facet 5 frame %d family %s missing", fid, f.Name)
			}
			wantFields(t, modapi.ObservationFacetConstruction, f.Mask, got)
		}
		got, ok := observationConstructionFieldsConstruction(c.g, c.m, modapi.ObservationFacetConstruction, uint64(fid), frameMask)
		if !ok {
			t.Fatalf("facet 5 frame %d missing", fid)
		}
		wantFields(t, modapi.ObservationFacetConstruction, frameMask, got)
		fr := as[behavior.Frame](t, stripPrefix(got, "Frames."))
		if !fr.LayerKnown || fr.ID != uint64(fid) {
			t.Errorf("frame %d row: %+v", fid, fr)
		}
		if fid == plainFrame && (fr.Replaces != 0 || fr.Build != "wall") {
			t.Errorf("plain frame: %+v", fr)
		}
		if fid == replaceFrame && (fr.Replaces != uint64(replacedWall) || fr.Build != "door") {
			t.Errorf("replace frame: %+v, want Replaces=%d", fr, replacedWall)
		}
	}
	sing5, ok := observationConstructionFieldsConstruction(c.g, c.m, modapi.ObservationFacetConstruction, nativeFacilityConstructionSingletonID, nativeFacilityConstructionSingletonMask)
	if !ok {
		t.Fatal("facet 5 singleton missing")
	}
	wantFields(t, modapi.ObservationFacetConstruction, nativeFacilityConstructionSingletonMask, sing5)
	if len(sing5["Rooms"].([]behavior.Room)) == 0 || len(sing5["PowerNets"].([]behavior.PowerNet)) == 0 || len(sing5["Refills"].([]behavior.RefillDemand)) == 0 {
		t.Errorf("facet 5 singleton empty: %+v", sing5)
	}

	// Facet 81 (Configuration): bench, pen marker, trough, mutations.
	if nativeObsConfigFullBenchMask|nativeObsConfigPenMask|nativeObsConfigTroughMask|nativeObsConfigMutations != modapi.ObservationFamilyMask(modapi.ObservationFacetConfiguration) {
		t.Fatal("facet 81 family partition is incomplete")
	}
	check81 := func(id uint64, mask modapi.FamilyMask) map[string]any {
		t.Helper()
		for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetConfiguration) {
			if f.Mask&mask == 0 {
				continue
			}
			got, ok := observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, id, f.Mask)
			if !ok {
				t.Fatalf("facet 81 id %d family %s missing", id, f.Name)
			}
			wantFields(t, modapi.ObservationFacetConfiguration, f.Mask, got)
		}
		got, ok := observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, id, mask)
		if !ok {
			t.Fatalf("facet 81 id %d full mask missing", id)
		}
		wantFields(t, modapi.ObservationFacetConfiguration, mask, got)
		return got
	}
	benchRow := check81(uint64(bench), nativeObsConfigFullBenchMask)
	benchCfg := as[behavior.BenchConfig](t, stripPrefix(benchRow, "Benches."))
	if benchCfg.ID != bench || len(benchCfg.Bills) != 2 || benchCfg.LastEdit.Revision == 0 || len(benchCfg.InvalidGuardedRows) != 0 || !benchCfg.HasWorkSpot {
		t.Errorf("bench config: %+v", benchCfg)
	}
	penRow := check81(uint64(marker), nativeObsConfigPenMask)
	penCfg := as[behavior.NativePenConfig](t, stripPrefix(penRow, "Pens."))
	if penCfg.ID != marker || !penCfg.Enclosed || penCfg.Name == "" || len(penCfg.Troughs) != 1 || penCfg.Troughs[0] != trough || penCfg.GrazePerDay <= 0 || penCfg.Animals != 1 || len(penCfg.Occupants) != 1 {
		t.Errorf("pen config: %+v", penCfg)
	}
	troughRow := check81(uint64(trough), nativeObsConfigTroughMask)
	troughCfg := as[behavior.TroughConfig](t, stripPrefix(troughRow, "Troughs."))
	if troughCfg.ID != trough || troughCfg.Pen != marker {
		t.Errorf("trough config: %+v", troughCfg)
	}
	check81(nativeObsConfigMutationID, nativeObsConfigMutations)
	if _, ok := observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(wall), nativeObsConfigFullBenchMask); ok {
		t.Error("wall returned configuration row")
	}
}

func TestBuildingFrameMaterialsAndCancel(t *testing.T) {
	c := openGrass(t, 48, 48)
	pawn := c.pawn(8, 12)
	c.stack(item.Steel, 20, 8, 13, nil)
	c.stack(item.Components, 5, 8, 14, nil)
	c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Heater), Stuff: uint8(item.Steel), X: 20, Y: 12})
	id := game.S1MapFrameIDs(c.m)[len(game.S1MapFrameIDs(c.m))-1]

	// Step until the hauler books an incoming share on the frame so the core
	// allocates its incoming map.
	for range 500 {
		game.S1Need(c.g).Set(pawn, needs.Pair{Hunger: needs.Full, Rest: needs.Full})
		c.g.Step(1)
		if inc := game.S1HaulStateIncoming(game.S1MapHaul(c.m)); len(inc) > 0 {
			break
		}
	}
	inc := game.S1HaulStateIncoming(game.S1MapHaul(c.m))
	if inc == nil {
		t.Fatal("hauler did not book an incoming share")
	}
	fr, _ := game.S1MapFrames(c.m).Get(id)
	fr.Wood = 2
	fr.WorkLeft--
	game.S1MapFrames(c.m).Set(id, fr)
	inc[id] = 4
	inc[id|haul.CompSlot] = 2

	fields, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(id), nativeObsFrameMaterials)
	if !ok || len(fields) != 6 || fields["Frames.Delivered"] != 2 || fields["Frames.Incoming"] != 4 || fields["Frames.ComponentsIncoming"] != 2 {
		t.Fatalf("material projection: %+v", fields)
	}
	inc[id], inc[id|haul.CompSlot] = 1, 5
	fields, ok = observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(id), nativeObsFrameMaterials)
	if !ok || fields["Frames.Incoming"] != 1 || fields["Frames.ComponentsIncoming"] != 5 {
		t.Fatalf("updated incoming projection: %+v", fields)
	}
	c.do(command.Command{Kind: command.CancelFrame, Target: uint64(id)})
	if _, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(id), nativeObsFrameIdentity); ok {
		t.Fatal("cancelled frame still projects a row")
	}
}

func TestBuildingDeconstructDurabilityBedAndFog(t *testing.T) {
	c := openGrass(t, 24, 16)
	wall := c.build("wall", "wood", 12, 12)
	b, _ := game.S1MapBldgs(c.m).Get(wall)
	b.Damage = 7
	b.Deconstruct = true
	b.WorkLeft = 3
	b.Forbidden = true
	game.S1MapBldgs(c.m).Set(wall, b)

	desig, ok := observationConstructionFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(wall), nativeObsBuildingDesignation)
	if !ok || len(desig) != 4 || desig["Deconstruct"] != true || desig["DeconstructWork"] != 3 || desig["Forbidden"] != true {
		t.Fatalf("designation fields: %+v", desig)
	}
	dur, ok := observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(wall), nativeObsFacilityDurability)
	if !ok || dur["HP"] != b.HP() || dur["MaxHP"] != construction.MaxHP(b.Kind, b.Stuff) || dur["RepairWork"] != 7 {
		t.Fatalf("durability fields: %+v", dur)
	}

	bed := c.build("bed", "wood", 3, 3)
	mask := nativeObsFacilityBed | nativeObsFacilityBench | nativeObsFacilityFuel
	bedFields, ok := observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(bed), mask)
	if !ok || bedFields["Bed"] != true || bedFields["Claimed"] != false || bedFields["Bench"] != false || bedFields["NoDefaultBills"] != false || bedFields["Burner"] != false || bedFields["Burning"] != false || bedFields["NoAutoRefuel"] != false || bedFields["NeedsFuel"] != false || bedFields["FuelPct"] != 0 {
		t.Fatalf("initial bed fields: %+v", bedFields)
	}
	bb, _ := game.S1MapBldgs(c.m).Get(bed)
	bb.Claimant = 101
	bb.Medical = true
	game.S1MapBldgs(c.m).Set(bed, bb)
	bedFields, ok = observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(bed), nativeObsFacilityBed)
	if !ok || bedFields["Claimant"] != uint64(101) || bedFields["Medical"] != true || bedFields["Claimed"] != true {
		t.Fatalf("updated bed fields: %+v", bedFields)
	}

	all84 := modapi.ObservationFamilyMask(modapi.ObservationFacetBuildingDetails)
	det, ok := observationFacilityFieldsBuildingDetails(c.g, c.m, modapi.ObservationFacetBuildingDetails, uint64(bed), all84)
	if !ok || len(det) != 5 || det["Info"].(behavior.BuildInfo).Name != "bed" || det["PowerKnown"] != false {
		t.Fatalf("detail fields: %+v", det)
	}

	// Hide a building under fog and reveal it again on a fogged setup colony.
	d, ok := scenario.Builtin("broken_hull")
	if !ok {
		t.Fatal("missing broken_hull scenario")
	}
	s := &game.Setup{
		Scenario: d, Storyteller: "steady", Preset: difficulty.Seasoned, Difficulty: difficulty.Of(difficulty.Seasoned),
		Site: site.Site{Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate,
			Stones: []geology.Stone{geology.Granite, geology.Marble}},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(7)),
		MapSize:  32, Season: game.SeasonSpring, Seed: 4242,
	}
	s.Colonists = game.NewCandidatePool(s.Seed, s.Scenario.Apply()).Selected()
	builder := game.NewColonyBuilder(game.Config{Setup: s})
	for i := 0; i <= setupview.BuildSteps(); i++ {
		if _, _, done := builder.Step(1); done {
			break
		}
	}
	fg := builder.Game()
	fc := colony{t, fg, game.S1CurrentMap(fg)}
	lx, ly := game.S1LandingSpot(fg)
	fg.SetGround(lx-2, ly-2, lx+2, ly+2, "grass", "", "")
	fbed := fc.build("bed", "wood", lx+1, ly)
	if _, ok := observationFacilityFieldsBuildingDetails(fc.g, fc.m, modapi.ObservationFacetBuildingDetails, uint64(fbed), all84); !ok {
		t.Fatal("visible bed missing facet 84 row")
	}
	fc.hideCell(lx+1, ly)
	if _, ok := observationConstructionFieldsBuildings(fc.g, fc.m, nativeObsBuildingFacet, uint64(fbed), nativeObsBuildingIdentity); ok {
		t.Fatal("fogged bed returned facet 4 row")
	}
	if _, ok := observationFacilityFieldsBuildingDetails(fc.g, fc.m, modapi.ObservationFacetBuildingDetails, uint64(fbed), all84); ok {
		t.Fatal("fogged bed returned facet 84 row")
	}
	fc.revealCell(lx+1, ly)
	if _, ok := observationFacilityFieldsBuildingDetails(fc.g, fc.m, modapi.ObservationFacetBuildingDetails, uint64(fbed), all84); !ok {
		t.Fatal("revealed bed missing facet 84 row")
	}
}

func TestBuildingPowerTopologyAndThermostat(t *testing.T) {
	c := openGrass(t, 40, 24)
	pawn := c.pawn(8, 5)
	gen := c.build("wood-fired generator", "steel", 5, 5)
	spec, _ := industry.FuelSpec(construction.WoodGenerator)
	game.S1Fuel(c.g)[gen] = spec.CapTicks
	lamp := c.build("lamp", "wood", 11, 5)
	c.g.Step(1)

	pow, ok := observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(lamp), nativeObsFacilityPower)
	if !ok || pow["Electric"] != true || pow["Powered"] != true {
		t.Fatalf("powered lamp: %+v", pow)
	}
	// Deconstructing the generator removes the power source from the net.
	c.do(command.Command{Kind: command.DesignateDeconstruct, X: 5, Y: 5, X2: 6, Y2: 6})
	for range 4000 {
		game.S1Need(c.g).Set(pawn, needs.Pair{Hunger: needs.Full, Rest: needs.Full})
		c.g.Step(1)
		if game.S1MapBldgs(c.m).Ref(gen) == nil {
			break
		}
	}
	if game.S1MapBldgs(c.m).Ref(gen) != nil {
		t.Fatal("generator was not deconstructed")
	}
	c.g.Step(1)
	pow, ok = observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(lamp), nativeObsFacilityPower)
	if !ok || pow["Electric"] != true || pow["Powered"] != false {
		t.Fatalf("unpowered lamp after generator gone: %+v", pow)
	}

	heater := c.build("heater", "steel", 3, 3)
	c.do(command.Command{Kind: command.SetThermostat, Target: uint64(heater), Count: 185})
	th, ok := observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(heater), nativeObsFacilityTemperature)
	if !ok || th["HasThermostat"] != true || th["Thermostat"] != 185 {
		t.Fatalf("heater thermostat 185: %+v", th)
	}
	c.do(command.Command{Kind: command.SetThermostat, Target: uint64(heater), Count: -50})
	th, ok = observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(heater), nativeObsFacilityTemperature)
	if !ok || th["HasThermostat"] != true || th["Thermostat"] != -50 {
		t.Fatalf("heater thermostat -50: %+v", th)
	}
}

func TestBuildingConstructionMixedRowKinds(t *testing.T) {
	c := openGrass(t, 48, 48)
	c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 12, Y: 12})
	fid := game.S1MapFrameIDs(c.m)[len(game.S1MapFrameIDs(c.m))-1]
	c.build("campfire", "wood", 16, 12)

	mask := nativeObsFrameIdentity | nativeObsFacilityRooms
	frFields, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(fid), mask)
	if !ok || frFields["Frames.ID"] != uint64(fid) || frFields["Rooms"] != nil {
		t.Fatalf("frame projected sibling fields: %+v", frFields)
	}
	singFields, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, nativeFacilityConstructionSingletonID, nativeFacilityConstructionSingletonMask)
	if !ok || len(singFields) != 3 {
		t.Fatalf("singleton fields: %+v", singFields)
	}
	refills := singFields["Refills"].([]behavior.RefillDemand)
	want := BehaviorRefills(c.g)
	if !reflect.DeepEqual(refills, want) {
		t.Fatalf("singleton refills %+v, want %+v", refills, want)
	}
}

func TestBuildingMoveAndMaterialSwap(t *testing.T) {
	t.Run("move", func(t *testing.T) {
		c := openGrass(t, 24, 16)
		pawn := c.pawn(5, 5)
		bid := c.build("butcher table", "wood", 3, 3)
		c.do(command.Command{Kind: command.MoveBuilding, Target: uint64(bid), X: 8, Y: 5, Facing: uint8(construction.South)})
		if len(game.S1MapFrameIDs(c.m)) != 1 {
			t.Fatalf("expected 1 reinstall frame, got %d", len(game.S1MapFrameIDs(c.m)))
		}
		fid := game.S1MapFrameIDs(c.m)[0]
		if _, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(fid), nativeObsFrameIdentity); !ok {
			t.Fatal("reinstall frame missing from facet 5")
		}
		for range 4000 {
			game.S1Need(c.g).Set(pawn, needs.Pair{Hunger: needs.Full, Rest: needs.Full})
			c.g.Step(1)
			if b, ok := game.S1MapBldgs(c.m).Get(bid); ok && b.X == 8 && b.Y == 5 {
				break
			}
		}
		pos, ok := observationConstructionFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(bid), nativeObsBuildingPosition)
		if !ok || len(pos) != 3 || pos["X"] != 8 || pos["Y"] != 5 {
			t.Fatalf("moved building position: %+v", pos)
		}
		if _, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(fid), nativeObsFrameIdentity); ok {
			t.Fatal("completed reinstall frame still visible")
		}
	})

	t.Run("material swap", func(t *testing.T) {
		c := openGrass(t, 24, 16)
		pawn := c.pawn(6, 6)
		bid := c.build("wall", "wood", 5, 5)
		c.stack(item.GraniteBlocks, 20, 6, 5, nil)
		c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.GraniteBlocks), X: 5, Y: 5})
		if len(game.S1MapFrameIDs(c.m)) != 1 {
			t.Fatalf("expected 1 swap frame, got %d", len(game.S1MapFrameIDs(c.m)))
		}
		fid := game.S1MapFrameIDs(c.m)[0]
		repl, ok := observationConstructionFieldsConstruction(c.g, c.m, nativeObsFrameFacet, uint64(fid), nativeObsFrameReplacement)
		if !ok || len(repl) != 3 || repl["Frames.Swaps"] != uint64(bid) {
			t.Fatalf("swap frame replacement: %+v", repl)
		}
		for range 4000 {
			game.S1Need(c.g).Set(pawn, needs.Pair{Hunger: needs.Full, Rest: needs.Full})
			c.g.Step(1)
			if b, ok := game.S1MapBldgs(c.m).Get(bid); ok && b.Stuff == item.GraniteBlocks {
				break
			}
		}
		ident, ok := observationConstructionFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(bid), nativeObsBuildingIdentity)
		if !ok || len(ident) != 4 || ident["Stuff"] != item.GraniteBlocks.String() {
			t.Fatalf("swapped wall identity: %+v", ident)
		}
		dur, ok := observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(bid), nativeObsFacilityDurability)
		b, _ := game.S1MapBldgs(c.m).Get(bid)
		if !ok || dur["MaxHP"] != construction.MaxHP(b.Kind, b.Stuff) || dur["HP"] != b.HP() {
			t.Fatalf("swapped wall durability: %+v", dur)
		}
	})
}

// Ported from TestNativeSelectedBillActiveWorkerAndRelease: verifies active
// worker tracking on a real bill run, release on draft, and completion.
func TestBuildingSelectedBillActiveWorkerAndRelease(t *testing.T) {
	c := openGrass(t, 32, 24)
	pawn := c.pawn(8, 8)
	bench := c.build("workbench", "wood", 12, 8)
	c.stack(item.Wood, 15, 10, 8, nil)
	c.do(command.Command{Kind: command.AddBill, X: 12, Y: 8, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1})

	sel := &nativeBuildingBillSelection{ids: []entity.EntityID{bench}}
	read := func() []behavior.Bill {
		t.Helper()
		before := c.g.StateHash()
		direct := BehaviorBillRows(game.S1Craft(c.g).Bills, bench)
		fields, ok := sel.fields(c.g, c.m, uint64(bench), nativeObsFacilityBills)
		if !ok || c.g.StateHash() != before {
			t.Fatalf("selected bill read failed: ok=%v", ok)
		}
		rows := fields["Bills"].([]behavior.Bill)
		if !reflect.DeepEqual(rows, direct) {
			t.Fatalf("selected bills %+v != direct %+v", rows, direct)
		}
		return rows
	}

	if rows := read(); len(rows) != 1 || rows[0].ActiveWorker != 0 || rows[0].Guard != nil {
		t.Fatalf("unstarted bill: %+v", rows)
	}
	if _, ok := sel.fields(c.g, c.m, uint64(bench)+999, nativeObsFacilityBills); ok {
		t.Fatal("unselected building returned bill row")
	}

	active := func() bool {
		j, ok := game.S1MapJobs(c.m).Get(pawn)
		return ok && j.Active() && j.Dest == bench && (j.Kind == job.Bill || j.Kind == job.HaulIngredients || j.Kind == job.PackIngredients)
	}
	for range 2500 {
		game.S1Need(c.g).Set(pawn, needs.Pair{Hunger: needs.Full, Rest: needs.Full})
		c.g.Step(1)
		if active() {
			break
		}
	}
	if !active() {
		j, _ := game.S1MapJobs(c.m).Get(pawn)
		t.Fatalf("bill work not admitted: job=%+v bills=%+v", j, read())
	}
	if rows := read(); rows[0].ActiveWorker != uint64(pawn) {
		t.Fatalf("claimed run not observed: %+v", rows)
	}

	c.do(command.Command{Kind: command.DraftPawn, Pawn: uint64(pawn), Enabled: true})
	c.g.Step(1)
	if rows := read(); rows[0].ActiveWorker != 0 {
		t.Fatalf("cancelled job retained active worker: %+v", rows)
	}

	c.do(command.Command{Kind: command.DraftPawn, Pawn: uint64(pawn), Enabled: false})
	c.g.Step(1)
	for range 6000 {
		game.S1Need(c.g).Set(pawn, needs.Pair{Hunger: needs.Full, Rest: needs.Full})
		c.g.Step(1)
		if bills := game.S1Craft(c.g).Bills.Of(bench); len(bills) > 0 && bills[0].Done == 1 {
			break
		}
	}
	if rows := read(); rows[0].Done != 1 || rows[0].ActiveWorker != 0 {
		t.Fatalf("finished bill: %+v", rows)
	}
}

// Ported from TestNativeConfigDirectOwnerWrites: verifies pen settings,
// trough filter and configuration mutation reads match live owner writes.
func TestBuildingConfigDirectWrites(t *testing.T) {
	c := openGrass(t, 40, 28)
	marker := c.fencePen(20, 6, 26, 12)
	c.tameAnimal("cow", 24, 9)
	trough := c.build("feeding trough", "wood", 22, 7)

	enc := game.EncodePenSettings(game.PenSettings{
		Species: []game.PenSpecies{{Key: "cow", Allow: false}},
		AutoCut: []string{"bramble"},
	})
	c.do(command.Command{Kind: command.SetPenSettings, Target: uint64(marker), Name: enc})

	hash := c.g.StateHash()
	mutFields, ok := observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, nativeObsConfigMutationID, nativeObsConfigMutations)
	if !ok {
		t.Fatal("missing mutations row")
	}
	muts := mutFields["Mutations"].([]behavior.ConfigMutation)
	if len(muts) != 1 || muts[0].Owner != uint64(marker) || muts[0].Edit.Kind != command.SetPenSettings {
		t.Fatalf("mutations: %+v", muts)
	}

	penFields, ok := observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(marker), nativeObsConfigPenSettings|nativeObsConfigPenPopulation)
	if !ok {
		t.Fatal("missing pen config row")
	}
	settings := penFields["Pens.Settings"].(behavior.PenSettings)
	edit := penFields["Pens.LastEdit"].(command.ConfigEdit)
	if edit.Revision == 0 || edit.Kind != command.SetPenSettings || !slices.Equal(settings.AutoCut, []string{"bramble"}) {
		t.Fatalf("pen settings=%+v edit=%+v", settings, edit)
	}
	if len(settings.Species) != 1 || settings.Species[0].Key != "cow" || settings.Species[0].Allow {
		t.Fatalf("pen species: %+v", settings.Species)
	}
	if c.g.StateHash() != hash {
		t.Fatal("pen config read changed StateHash")
	}

	c.do(command.Command{Kind: command.SetTroughFilter, Target: uint64(trough), Mode: uint8(game.TroughMeat)})
	hash = c.g.StateHash()
	trFields, ok := observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(trough), nativeObsConfigTroughMask)
	if !ok {
		t.Fatal("missing trough config row")
	}
	if trFields["Troughs.Pen"] != marker || trFields["Troughs.Filter"] != uint8(game.TroughMeat) || trFields["Troughs.Initialized"] != true {
		t.Fatalf("trough config: %+v", trFields)
	}
	if trEdit := trFields["Troughs.LastEdit"].(command.ConfigEdit); trEdit.Revision == 0 || trEdit.Kind != command.SetTroughFilter {
		t.Fatalf("trough edit: %+v", trEdit)
	}
	b4, ok := observationFacilityFieldsBuildings(c.g, c.m, nativeObsBuildingFacet, uint64(trough), nativeObsFacilityTrough)
	if !ok || b4["TroughFilter"] != "meat" {
		t.Fatalf("trough facet 4 filter: %+v", b4)
	}
	if c.g.StateHash() != hash {
		t.Fatal("trough config read changed StateHash")
	}
}

func TestBuildingReadsLeaveStateHashUnchanged(t *testing.T) {
	c := openGrass(t, 48, 36)
	c.pawn(6, 6)
	c.g.Step(20)

	// Build a room so rooms are dirty, and add a fresh enclosed pen marker
	// that has never been synced into saved pens.
	c.room(10, 10, 14, 14)
	bed := c.build("bed", "wood", 12, 12)
	bench := c.build("workbench", "wood", 18, 10)
	c.do(command.Command{Kind: command.AddBill, X: 18, Y: 10, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1})
	fire := c.build("campfire", "wood", 22, 10)
	lamp := c.build("lamp", "wood", 24, 10)
	marker := c.fencePen(28, 16, 34, 22)
	trough := c.build("feeding trough", "wood", 30, 18)
	c.tameAnimal("cow", 32, 19)
	c.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 8, Y: 20})
	fid := game.S1MapFrameIDs(c.m)[len(game.S1MapFrameIDs(c.m))-1]

	if !game.S1MapRoomDirty(c.m) {
		t.Fatal("fixture rooms are already clean")
	}
	if game.S1PenIndex(c.g, marker) >= 0 {
		t.Fatal("fixture pen marker is already in saved pens")
	}

	before := c.g.StateHash()
	pensBefore := len(game.S1MapPens(c.m))

	all4 := modapi.ObservationFamilyMask(modapi.ObservationFacetBuildings)
	cMask4 := nativeObsBuildingIdentity | nativeObsBuildingPosition | nativeObsBuildingDesignation | nativeObsBuildingOwnership
	fMask4 := all4 &^ cMask4
	all84 := modapi.ObservationFamilyMask(modapi.ObservationFacetBuildingDetails)
	for _, id := range []entity.EntityID{bed, bench, fire, lamp, marker, trough} {
		observationConstructionFieldsBuildings(c.g, c.m, modapi.ObservationFacetBuildings, uint64(id), cMask4)
		observationFacilityFieldsBuildings(c.g, c.m, modapi.ObservationFacetBuildings, uint64(id), fMask4)
		observationFacilityFieldsBuildingDetails(c.g, c.m, modapi.ObservationFacetBuildingDetails, uint64(id), all84)
		BehaviorBuildingPower(c.g, uint64(id))
		BehaviorBuildingRepairFacts(c.g, uint64(id))
	}
	BehaviorBillRows(game.S1Craft(c.g).Bills, bench)
	BehaviorRefills(c.g)
	observationConstructionFieldsConstruction(c.g, c.m, modapi.ObservationFacetConstruction, uint64(fid), nativeObsFrameIdentity|nativeObsFramePosition|nativeObsFrameMaterials|nativeObsFrameProgress|nativeObsFrameReplacement)
	observationConstructionFieldsConstruction(c.g, c.m, modapi.ObservationFacetConstruction, nativeFacilityConstructionSingletonID, nativeFacilityConstructionSingletonMask)
	observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(marker), nativeObsConfigPenMask)
	observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(trough), nativeObsConfigTroughMask)
	observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(bench), nativeObsConfigFullBenchMask)
	observationWorkFoodFullFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, nativeObsConfigMutationID, nativeObsConfigMutations)
	observationWorkFoodFieldsConfiguration(c.g, c.m, modapi.ObservationFacetConfiguration, uint64(bench), nativeObsConfigFullBenchMask)

	if c.g.StateHash() != before {
		t.Fatal("building reads changed StateHash")
	}
	if !game.S1MapRoomDirty(c.m) {
		t.Fatal("building reads cleared roomDirty")
	}
	if game.S1PenIndex(c.g, marker) >= 0 || len(game.S1MapPens(c.m)) != pensBefore {
		t.Fatal("pen config read wrote saved pen settings")
	}
}
