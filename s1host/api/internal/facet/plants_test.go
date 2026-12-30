// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/orders"
	"rimworld-go/internal/application/game/setupview"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

// foggedColony builds a small setup colony so the map has an active fog bitset.
func foggedColony(t *testing.T, side int) colony {
	t.Helper()
	s := &game.Setup{
		Scenario:    scenario.Builtins()[0],
		Storyteller: "steady",
		Preset:      difficulty.Seasoned,
		Difficulty:  difficulty.Of(difficulty.Seasoned),
		Site: site.Site{
			Biome:   biome.TemperateForest,
			Climate: biome.DefOf(biome.TemperateForest).Climate,
			Stones:  []geology.Stone{geology.Granite, geology.Marble},
		},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(7)),
		MapSize:  side,
		Season:   game.SeasonSpring,
		Seed:     4242,
	}
	s.Colonists = game.NewCandidatePool(s.Seed, s.Scenario.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: s})
	for i := 0; i <= setupview.BuildSteps(); i++ {
		if _, _, done := b.Step(1); done {
			g := b.Game()
			return colony{t, g, game.S1CurrentMap(g)}
		}
	}
	t.Fatal("colony builder did not finish")
	return colony{}
}

func (c colony) setFogBit(x, y int, hidden bool) {
	c.Helper()
	bits := game.S1FogStateHidden(game.S1MapFog(c.m))
	if len(bits) == 0 {
		c.Fatal("fog bitset missing")
	}
	i := y*c.g.Width() + x
	if hidden {
		bits[i>>6] |= 1 << (uint(i) & 63)
	} else {
		bits[i>>6] &^= 1 << (uint(i) & 63)
	}
}

func (c colony) openBox(w, h int) (int, int) {
	c.Helper()
	occupied := map[[2]int]bool{}
	for _, id := range game.S1MapBldgIDs(c.m) {
		b, _ := game.S1MapBldgs(c.m).Get(id)
		occupied[[2]int{b.X, b.Y}] = true
	}
	for _, id := range game.S1MapFrameIDs(c.m) {
		f, _ := game.S1MapFrames(c.m).Get(id)
		occupied[[2]int{f.X, f.Y}] = true
	}
	for y := 2; y+h < c.g.Height()-2; y++ {
		for x := 2; x+w < c.g.Width()-2; x++ {
			ok := true
			for dy := range h {
				for dx := range w {
					if occupied[[2]int{x + dx, y + dy}] {
						ok = false
						break
					}
				}
				if !ok {
					break
				}
			}
			if ok {
				return x, y
			}
		}
	}
	c.Fatalf("no open %dx%d area", w, h)
	return 0, 0
}

func (c colony) spawnPlant(species string, x, y, growth int, edit func(*plant.Plant)) entity.EntityID {
	c.Helper()
	id, err := c.g.SpawnPlantSpecies(species, x, y, growth)
	if err != nil {
		c.Fatal(err)
	}
	if edit != nil {
		p, ok := game.S1MapPlants(c.m).Get(id)
		if !ok {
			c.Fatalf("spawned plant %d missing", id)
		}
		edit(&p)
		game.S1MapPlants(c.m).Set(id, p)
	}
	return id
}

func (c colony) editPlant(id entity.EntityID, edit func(*plant.Plant)) {
	c.Helper()
	p, ok := game.S1MapPlants(c.m).Get(id)
	if !ok {
		c.Fatalf("plant %d missing", id)
	}
	edit(&p)
	game.S1MapPlants(c.m).Set(id, p)
}

func TestPlantRowsFillTheContract(t *testing.T) {
	c := foggedColony(t, 40)
	c.g.ClearPlants(0, 0, c.g.Width()-1, c.g.Height()-1)
	ox, oy := c.openBox(10, 6)
	if !c.g.SetGround(ox, oy, ox+9, oy+5, "soil", "", "") {
		t.Fatal("soil")
	}
	for y := oy; y < oy+6; y++ {
		for x := ox; x < ox+10; x++ {
			c.setFogBit(x, y, false)
		}
	}

	worker := c.pawn(ox+1, oy+1)
	c.stack(item.Meal, 4, ox+1, oy+2, nil)

	tree := c.spawnPlant("tree", ox+3, oy+1, plant.DefOf(plant.Tree).GrowTicks, func(p *plant.Plant) {
		p.Cut = true
	})
	if !game.S1MapReserve(c.m).TryEntity(worker, tree) {
		t.Fatal("tree reservation failed")
	}
	bush := c.spawnPlant("berry_bush", ox+4, oy+1, plant.DefOf(plant.BerryBush).GrowTicks, func(p *plant.Plant) {
		p.Designated = true
	})

	c.do(command.Command{Kind: command.DesignateGrowZone, X: ox + 5, Y: oy + 1, X2: ox + 6, Y2: oy + 1, Build: uint8(plant.Corn)})
	growZoneID := observationGrowZoneID(c.m, ox+5, oy+1)
	if growZoneID == 0 {
		t.Fatal("grow zone missing")
	}
	sown := c.spawnPlant("corn", ox+5, oy+1, plant.DefOf(plant.Corn).GrowTicks, func(p *plant.Plant) {
		p.Zone = true
	})
	blighted := c.spawnPlant("rice", ox+6, oy+1, plant.DefOf(plant.Rice).GrowTicks, func(p *plant.Plant) {
		p.Zone = true
		p.Blight = plant.BlightStart
	})

	fogBush := c.spawnPlant("berry_bush", ox+8, oy+1, plant.DefOf(plant.BerryBush).GrowTicks, nil)
	fogTree := c.spawnPlant("tree", ox+8, oy+2, plant.DefOf(plant.Tree).GrowTicks, nil)
	c.setFogBit(ox+8, oy+1, true)
	c.setFogBit(ox+8, oy+2, true)
	if !c.g.Fogged(ox+8, oy+1) || !c.g.Fogged(ox+8, oy+2) {
		t.Fatal("fogged cells are visible")
	}

	visibleCensus := byID(BehaviorVisiblePlantCensus(c.g), func(p behavior.Plant) uint64 { return p.ID })
	woodCensus := byID(BehaviorWoodCutCensus(c.g), func(w behavior.WoodCutFact) uint64 { return w.ID })
	if len(visibleCensus) != 4 {
		t.Fatalf("visible plant census count %d, want 4: %+v", len(visibleCensus), visibleCensus)
	}
	if len(woodCensus) != 1 || woodCensus[uint64(tree)].ID != uint64(tree) {
		t.Fatalf("wood census %+v, want only tree %d", woodCensus, tree)
	}

	// Facet 77 (VisiblePlants): every visible plant holds every contract family and matches census/selected rows.
	allVisible := modapi.ObservationFamilyMask(modapi.ObservationFacetVisiblePlants)
	for _, id := range []entity.EntityID{tree, bush, sown, blighted} {
		for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetVisiblePlants) {
			row, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), f.Mask)
			if !ok {
				t.Fatalf("visible plant %d missing family %s", id, f.Name)
			}
			wantFields(t, modapi.ObservationFacetVisiblePlants, f.Mask, row)
		}
		row, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), allVisible)
		if !ok {
			t.Fatalf("visible plant %d missing full row", id)
		}
		wantFields(t, modapi.ObservationFacetVisiblePlants, allVisible, row)
		got := as[behavior.Plant](t, row)
		if !reflect.DeepEqual(got, visibleCensus[uint64(id)]) {
			t.Errorf("visible plant %d row\n%+v != census\n%+v", id, got, visibleCensus[uint64(id)])
		}
		sel, ok := BehaviorSelectedPlantRows(c.g, []uint64{uint64(id)})
		if !ok || len(sel) != 1 || !reflect.DeepEqual(sel[0], got) {
			t.Errorf("selected plant %d = %+v, %v", id, sel, ok)
		}
	}
	if got := visibleCensus[uint64(tree)]; got.Species != "tree" || got.Harvestable || !got.Cut || got.ZoneID != 0 || got.Sown || !got.BlightKnown || got.Blighted {
		t.Errorf("wild tree row %+v", got)
	}
	if got := visibleCensus[uint64(bush)]; got.Species != "berry_bush" || !got.Harvestable || !got.Designated || got.ZoneID != 0 || got.Sown || !got.BlightKnown || got.Blighted {
		t.Errorf("berry bush row %+v", got)
	}
	if got := visibleCensus[uint64(sown)]; got.Species != "corn" || !got.Harvestable || got.ZoneID != growZoneID || !got.Sown || !got.BlightKnown || got.Blighted {
		t.Errorf("sown crop row %+v", got)
	}
	if got := visibleCensus[uint64(blighted)]; got.Species != "rice" || got.ZoneID != growZoneID || !got.Sown || !got.BlightKnown || !got.Blighted {
		t.Errorf("blighted crop row %+v", got)
	}
	for _, hidden := range []entity.EntityID{fogBush, fogTree} {
		if _, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(hidden), allVisible); ok {
			t.Errorf("fogged plant %d produced a VisiblePlants row", hidden)
		}
		if _, ok := BehaviorSelectedPlantRows(c.g, []uint64{uint64(hidden)}); ok {
			t.Errorf("fogged plant %d was selected", hidden)
		}
	}

	// Facet 18 (FoodForage): reserve singleton and candidate families.
	reserveRow, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, nativeObsForageReserveID, nativeObsForageReserve)
	if !ok {
		t.Fatal("forage reserve row missing")
	}
	wantFields(t, modapi.ObservationFacetFoodForage, nativeObsForageReserve, reserveRow)
	reserve := as[struct{ Reserve behavior.FoodReserve }](t, reserveRow).Reserve
	if want := BehaviorFoodReserve(c.g); reserve.Nutrition != want.Nutrition || reserve.Eaters != want.Eaters || !maps.Equal(reserve.FreeKindNutrition, want.FreeKindNutrition) {
		t.Errorf("forage reserve %+v, want %+v", reserve, want)
	}
	if _, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), nativeObsForageReserve); ok {
		t.Error("plant row accepted reserve family")
	}
	if _, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, nativeObsForageReserveID, nativeObsForageIdentity); ok {
		t.Error("reserve row accepted candidate family")
	}

	candAll := nativeObsForageMask | nativeObsForageAccess
	for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetFoodForage) {
		if f.Mask == nativeObsForageReserve {
			continue
		}
		row, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), f.Mask)
		if !ok {
			t.Fatalf("berry bush missing forage family %s", f.Name)
		}
		wantFields(t, modapi.ObservationFacetFoodForage, f.Mask, row)
	}
	fullForage, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), candAll)
	if !ok {
		t.Fatal("berry bush missing full forage row")
	}
	wantFields(t, modapi.ObservationFacetFoodForage, candAll, fullForage)
	baseForage, ok := observationWorkFoodFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), nativeObsForageMask)
	if !ok {
		t.Fatal("berry bush missing base forage row")
	}
	wantFields(t, modapi.ObservationFacetFoodForage, nativeObsForageMask, baseForage)
	for k, v := range baseForage {
		if !reflect.DeepEqual(fullForage[k], v) {
			t.Errorf("forage field %s: full %v != base %v", k, fullForage[k], v)
		}
	}
	if fullForage["Candidates.ID"] != uint64(bush) ||
		fullForage["Candidates.Species"] != plant.DefOf(plant.BerryBush).Name ||
		fullForage["Candidates.FoodKind"] != plant.DefOf(plant.BerryBush).Yields.String() ||
		fullForage["Candidates.NutritionPerUnit"] != plant.DefOf(plant.BerryBush).Yields.Nutrition() ||
		fullForage["Candidates.X"] != ox+4 || fullForage["Candidates.Y"] != oy+1 ||
		fullForage["Candidates.Visible"] != true ||
		fullForage["Candidates.Harvestable"] != true || fullForage["Candidates.Designated"] != true ||
		fullForage["Candidates.Reachable"] != true {
		t.Errorf("unexpected berry bush forage row: %+v", fullForage)
	}
	pawns, _ := fullForage["Candidates.ReachablePawns"].([]uint64)
	if !slices.Contains(pawns, uint64(worker)) {
		t.Errorf("worker %d missing from forage reachable pawns %v", worker, pawns)
	}
	for _, nonForage := range []entity.EntityID{tree, sown, blighted, fogBush, fogTree} {
		if _, ok := observationWorkFoodFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(nonForage), nativeObsForageMask); ok {
			t.Errorf("plant %d should not produce a base forage row", nonForage)
		}
		if _, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(nonForage), candAll); ok {
			t.Errorf("plant %d should not produce a full forage row", nonForage)
		}
	}

	// Facet 99 (WoodCut): only visible wood-bearing plants have rows, matching contract and census.
	allWood := modapi.ObservationFamilyMask(modapi.ObservationFacetWoodCut)
	for _, f := range modapi.ObservationFamilies(modapi.ObservationFacetWoodCut) {
		row, ok := observationWoodCutFields(c.m, uint64(tree), f.Mask)
		if !ok {
			t.Fatalf("tree missing wood family %s", f.Name)
		}
		wantFields(t, modapi.ObservationFacetWoodCut, f.Mask, row)
	}
	woodRow, ok := observationWoodCutFields(c.m, uint64(tree), allWood)
	if !ok {
		t.Fatal("tree missing full wood row")
	}
	wantFields(t, modapi.ObservationFacetWoodCut, allWood, woodRow)
	woodFact := as[behavior.WoodCutFact](t, woodRow)
	if !reflect.DeepEqual(woodFact, woodCensus[uint64(tree)]) {
		t.Errorf("wood row\n%+v != census\n%+v", woodFact, woodCensus[uint64(tree)])
	}
	selWood, ok := BehaviorSelectedWoodRows(c.g, []uint64{uint64(tree)})
	if !ok || len(selWood) != 1 || !reflect.DeepEqual(selWood[0], woodFact) {
		t.Errorf("selected wood %+v, %v", selWood, ok)
	}
	if !woodFact.Tree || !woodFact.Mature || !woodFact.Choppable || !woodFact.Cut ||
		woodFact.ClaimOwner != uint64(worker) || woodFact.WoodYield <= 0 || woodFact.CutWork != plant.DefOf(plant.Tree).CutWork {
		t.Errorf("wild tree wood fact %+v", woodFact)
	}
	for _, nonWood := range []entity.EntityID{bush, sown, blighted, fogBush, fogTree} {
		if _, ok := observationWoodCutFields(c.m, uint64(nonWood), allWood); ok {
			t.Errorf("plant %d should not produce a WoodCut row", nonWood)
		}
		if _, ok := BehaviorSelectedWoodRows(c.g, []uint64{uint64(nonWood)}); ok {
			t.Errorf("plant %d should not be selected as wood", nonWood)
		}
	}
}

// Scene and expected transitions from behavior_plant_census_test.go, read directly.
func TestPlantCensusGrowthZoneDesignationAndDelete(t *testing.T) {
	c := newColony(t, 20, 20)
	c.g.ClearPlants(0, 0, 19, 19)
	id := c.spawnPlant("berry_bush", 7, 7, 1, nil)
	all := modapi.ObservationFamilyMask(modapi.ObservationFacetVisiblePlants)

	read := func() behavior.Plant {
		t.Helper()
		census := BehaviorVisiblePlantCensus(c.g)
		if len(census) != 1 || census[0].ID != uint64(id) {
			t.Fatalf("census %+v", census)
		}
		sel, ok := BehaviorSelectedPlantRows(c.g, []uint64{uint64(id)})
		if !ok || !reflect.DeepEqual(sel, census) {
			t.Fatalf("selected %+v, %v != census %+v", sel, ok, census)
		}
		fields, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), all)
		if !ok {
			t.Fatal("visible plant fields missing")
		}
		wantFields(t, modapi.ObservationFacetVisiblePlants, all, fields)
		got := as[behavior.Plant](t, fields)
		if !reflect.DeepEqual(got, census[0]) {
			t.Fatalf("field row %+v != census %+v", got, census[0])
		}
		return got
	}

	old := read()
	if old.Harvestable || old.ZoneID != 0 || old.Sown || old.Cut || !old.BlightKnown || old.Blighted {
		t.Fatalf("initial row %+v", old)
	}

	// Small growth step below harvest threshold changes no exposed plant field.
	before, _ := game.S1MapPlants(c.m).Get(id)
	c.editPlant(id, func(p *plant.Plant) { p.Growth++ })
	after, _ := game.S1MapPlants(c.m).Get(id)
	if plantCensusChanged(before, after) {
		t.Fatal("unchanged growth reported census change")
	}
	if now := read(); !reflect.DeepEqual(now, old) {
		t.Fatalf("small growth changed row: %+v -> %+v", old, now)
	}

	// Reaching ripe growth flips Harvestable.
	before = after
	c.editPlant(id, func(p *plant.Plant) { p.Growth = plant.DefOf(p.Species).GrowTicks })
	after, _ = game.S1MapPlants(c.m).Get(id)
	if !plantCensusChanged(before, after) {
		t.Fatal("ripe growth did not report census change")
	}
	now := read()
	if !now.Harvestable {
		t.Fatalf("ripe plant not harvestable: %+v", now)
	}
	growthFields, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), nativeObsVisiblePlantGrowth)
	if !ok || growthFields["Harvestable"] != true {
		t.Fatalf("growth family %+v, %v", growthFields, ok)
	}

	// Designating a grow zone over the ripe wild bush sets ZoneID and marks
	// it for harvest while keeping Sown false.
	c.do(command.Command{Kind: command.DesignateGrowZone, X: 7, Y: 7, X2: 8, Y2: 8, Build: uint8(plant.BerryBush)})
	now = read()
	if now.ZoneID == 0 || now.Sown || !now.Designated {
		t.Fatalf("grow zone row %+v", now)
	}
	zoneFields, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), nativeObsVisiblePlantZone)
	if !ok || zoneFields["ZoneID"] != now.ZoneID || zoneFields["Sown"] != false {
		t.Fatalf("zone family %+v, %v", zoneFields, ok)
	}

	// Marking Cut updates designation family.
	before, _ = game.S1MapPlants(c.m).Get(id)
	c.editPlant(id, func(p *plant.Plant) { p.Cut = !p.Cut })
	after, _ = game.S1MapPlants(c.m).Get(id)
	if !plantCensusChanged(before, after) {
		t.Fatal("cut mark did not report census change")
	}
	now = read()
	if !now.Cut {
		t.Fatalf("cut mark missing: %+v", now)
	}
	desigFields, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), nativeObsVisiblePlantDesignation)
	if !ok || desigFields["Cut"] != true || desigFields["Designated"] != true {
		t.Fatalf("designation family %+v, %v", desigFields, ok)
	}

	// Deleting the plant removes it from census, selected rows and field reads.
	c.g.ClearPlants(7, 7, 7, 7)
	if len(BehaviorVisiblePlantCensus(c.g)) != 0 {
		t.Fatal("deleted plant still in census")
	}
	if _, ok := BehaviorSelectedPlantRows(c.g, []uint64{uint64(id)}); ok {
		t.Fatal("deleted plant still selectable")
	}
	if _, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), all); ok {
		t.Fatal("deleted plant still has fields")
	}
}

// Scene and expected access transitions from native_observation_forage_continuity_test.go
// (TestNativeForageActualPawnAccessOwners), called directly through the field reader.
func TestForagePawnAccessOwners(t *testing.T) {
	c := newColony(t, 40, 14)
	if !c.g.SetGround(0, 0, 39, 13, "soil", "", "") {
		t.Fatal("soil")
	}
	if !c.g.SetGround(19, 0, 21, 13, "rock", "granite", "") {
		t.Fatal("divider")
	}
	c.g.ClearPlants(0, 0, 39, 13)

	// Recruit through a join offer so the colonist has a world person record.
	pawn := c.g.DevJoinOffer(6, 6)
	var letterID uint64
	for _, open := range game.S1OpenLetters(c.g) {
		if l := coreview.BehaviorLetter(open); l.JoinPawnID == uint64(pawn) {
			letterID = l.ID
			break
		}
	}
	if letterID == 0 {
		t.Fatal("join letter missing")
	}
	bush := c.spawnPlant("berry_bush", 8, 8, plant.DefOf(plant.BerryBush).GrowTicks, nil)

	// A lane that follows sees each of these changes without starting over.
	lane := watchOver(c, plantGroups()...).lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageAccess, Selector: modapi.ObservationForageLocalMarkedSelector(16)})
	check := func(label string, wantReachable bool) {
		t.Helper()
		rows := lane.next(8)
		if lane.over || len(rows) > 1 {
			t.Fatalf("%s: over %v, rows %+v", label, lane.over, rows)
		}
		lane.agree(label)
		hash := c.g.StateHash()
		fields, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), nativeObsForageAccess)
		if !ok {
			t.Fatalf("%s: access fields missing", label)
		}
		wantFields(t, modapi.ObservationFacetFoodForage, nativeObsForageAccess, fields)
		if fields["Candidates.Reachable"] != wantReachable {
			t.Fatalf("%s: reachable %v, want %v (%+v)", label, fields["Candidates.Reachable"], wantReachable, fields)
		}
		pawns, _ := fields["Candidates.ReachablePawns"].([]uint64)
		if (len(pawns) > 0) != wantReachable {
			t.Fatalf("%s: reachable pawns %v, want reachable=%v", label, pawns, wantReachable)
		}
		if c.g.StateHash() != hash {
			t.Fatalf("%s: forage read changed StateHash", label)
		}
	}

	// Before accepting, the stranger is a visitor and cannot forage.
	check("visitor before join", false)
	c.do(command.Command{Kind: command.AcceptLetter, Target: letterID})
	check("colonist baseline", true)

	// Allowed area restrictions gate forage reach.
	c.do(command.Command{Kind: command.CreateArea, Name: "Harvest area"})
	ref := int(game.S1MapAreas(c.m).Areas[0].ID)
	c.do(command.Command{Kind: command.PaintArea, Index: ref, X: 6, Y: 6, X2: 6, Y2: 6, Enabled: true})
	c.do(command.Command{Kind: command.AssignArea, Pawn: uint64(pawn), Index: ref})
	check("area excludes bush", false)

	c.do(command.Command{Kind: command.PaintArea, Index: ref, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: true})
	check("area includes bush", true)

	c.do(command.Command{Kind: command.PaintArea, Index: ref, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: false})
	check("area unpaints bush", false)

	c.do(command.Command{Kind: command.DeleteArea, Index: ref})
	check("area deleted", true)

	// Home area assignment gates forage reach.
	c.do(command.Command{Kind: command.DesignateHome, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: false})
	c.do(command.Command{Kind: command.AssignArea, Pawn: uint64(pawn), Index: command.AreaHome})
	check("home excludes bush", false)

	c.do(command.Command{Kind: command.DesignateHome, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: true})
	check("home includes bush", true)

	c.do(command.Command{Kind: command.AssignArea, Pawn: uint64(pawn), Index: command.AreaUnrestricted})
	check("unrestricted", true)

	// Downed colonist loses forage reach; restoring vital restores it.
	vital, _ := game.S1Vital(c.g).Get(pawn)
	for range 40 {
		if v, _ := game.S1Vital(c.g).Get(pawn); v.Status != health.Alive {
			break
		}
		c.g.Injure(pawn, 5)
	}
	if v, _ := game.S1Vital(c.g).Get(pawn); v.Status != health.Downed {
		t.Fatalf("pawn status %v, want downed", v.Status)
	}
	check("downed", false)
	game.S1Vital(c.g).Set(pawn, vital)
	check("recovered", true)

	// Switching world membership to visitor removes forage reach.
	person := game.S1PersonOf(c.g, pawn)
	if person == nil {
		t.Fatal("person record missing")
	}
	person.Where = game.S1WhereVisitor
	check("visitor", false)
	person.Where = game.S1WhereColony
	check("colony again", true)

	// Stashing the pawn in a stasis casket removes forage reach; ejecting restores it.
	casket := c.build(construction.StasisCasket.String(), "steel", 6, 4)
	c.do(command.Command{Kind: command.EnterCasket, Pawn: uint64(pawn), Target: uint64(casket)})
	for i := 0; i < 600 && !game.S1IsStashed(c.g, pawn); i++ {
		c.g.Step(1)
	}
	if !game.S1IsStashed(c.g, pawn) {
		t.Fatal("pawn did not enter stasis casket")
	}
	check("stashed", false)
	c.do(command.Command{Kind: command.EjectCasket, Target: uint64(casket)})
	c.g.Step(1)
	if game.S1IsStashed(c.g, pawn) {
		t.Fatal("pawn still stashed after eject")
	}
	game.S1MapPositions(c.m).Set(pawn, game.Position{X: 6, Y: 6})
	check("returned", true)

	// Friendly door, hold-open and a non-blocking hostile door leave reach true.
	door := c.build("door", "steel", 9, 6)
	check("friendly door", true)
	c.do(command.Command{Kind: command.SetDoorHoldOpen, X: 9, Y: 6, Enabled: true})
	check("door held open", true)
	b, _ := game.S1MapBldgs(c.m).Get(door)
	b.Hostile = true
	game.S1MapBldgs(c.m).Set(door, b)
	check("hostile door", true)

	// Moving across the granite divider cuts off forage reach.
	game.S1MapPositions(c.m).Set(pawn, game.Position{X: 30, Y: 6})
	check("across divider", false)
}

// Scene and expected values from native_observation_selected_wood_test.go
// (TestNativeLocalMaterialWoodExact), called directly through the field readers.
func TestLocalMaterialWoodExactFields(t *testing.T) {
	c := newColony(t, 120, 120)
	c.g.ClearPlants(0, 0, 119, 119)
	if !c.g.SetGround(0, 0, 119, 119, "soil", "", "") {
		t.Fatal("soil")
	}
	lx, ly := game.S1LandingSpot(c.g)
	spawnTree := func(x, y int, marked, sown bool) entity.EntityID {
		return c.spawnPlant("tree", x, y, plant.DefOf(plant.Tree).GrowTicks, func(p *plant.Plant) {
			p.Cut = marked
			p.Zone = sown
		})
	}
	near := spawnTree(lx+1, ly, false, false)
	far := spawnTree(2, 2, false, false)
	marked := spawnTree(3, 2, true, false)
	sown := spawnTree(4, 2, false, true)

	// Local material wood membership matches the old selector-3 rule (radius 8).
	localWoodIDs := func() []entity.EntityID {
		var ids []entity.EntityID
		for _, w := range BehaviorWoodCutCensus(c.g) {
			vp, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, w.ID, nativeObsVisiblePlantZone)
			if !ok {
				t.Fatalf("tree %d missing VisiblePlants zone family", w.ID)
			}
			isMaterial := w.Tree && (w.Cut || w.Choppable && w.WoodYield > 0 && w.CutWork > 0)
			dist := max(w.X-lx, lx-w.X) + max(w.Y-ly, ly-w.Y)
			if isMaterial && (w.Cut || vp["Sown"] == true || dist <= 8) {
				ids = append(ids, entity.EntityID(w.ID))
			}
		}
		return ids
	}

	hash := c.g.StateHash()
	if got, want := localWoodIDs(), []entity.EntityID{near, marked, sown}; !slices.Equal(got, want) {
		t.Fatalf("local material trees %v, want %v", got, want)
	}
	if len(BehaviorWoodCutCensus(c.g)) != 4 {
		t.Fatalf("global wood census count %d, want 4", len(BehaviorWoodCutCensus(c.g)))
	}
	if c.g.StateHash() != hash {
		t.Fatal("wood census changed StateHash")
	}

	// Flipping Sown on the far tree adds it to local scope without changing any WoodCut field.
	woodBefore, ok := observationWoodCutFields(c.m, uint64(far), nativeObsWoodMask)
	if !ok {
		t.Fatal("far tree missing wood fields")
	}
	c.editPlant(far, func(p *plant.Plant) { p.Zone = true })
	woodAfter, ok := observationWoodCutFields(c.m, uint64(far), nativeObsWoodMask)
	if !ok || !reflect.DeepEqual(woodBefore, woodAfter) {
		t.Fatalf("sown flip changed wood fields: %+v -> %+v", woodBefore, woodAfter)
	}
	if got, want := localWoodIDs(), []entity.EntityID{near, far, marked, sown}; !slices.Equal(got, want) {
		t.Fatalf("after sown=true: local trees %v, want %v", got, want)
	}
	c.editPlant(far, func(p *plant.Plant) { p.Zone = false })
	if got, want := localWoodIDs(), []entity.EntityID{near, marked, sown}; !slices.Equal(got, want) {
		t.Fatalf("after sown=false: local trees %v, want %v", got, want)
	}

	// Flipping Cut updates WoodCut designation family and local membership.
	c.editPlant(far, func(p *plant.Plant) { p.Cut = true })
	desig, ok := observationWoodCutFields(c.m, uint64(far), nativeObsWoodDesignation)
	if !ok || desig["Cut"] != true {
		t.Fatalf("cut=true designation %+v, %v", desig, ok)
	}
	if got, want := localWoodIDs(), []entity.EntityID{near, far, marked, sown}; !slices.Equal(got, want) {
		t.Fatalf("after cut=true: local trees %v, want %v", got, want)
	}
	c.editPlant(far, func(p *plant.Plant) { p.Cut = false })
	if got, want := localWoodIDs(), []entity.EntityID{near, marked, sown}; !slices.Equal(got, want) {
		t.Fatalf("after cut=false: local trees %v, want %v", got, want)
	}

	// Removing the marked tree drops it from every wood reader.
	c.g.ClearPlants(3, 2, 3, 2)
	if _, ok := observationWoodCutFields(c.m, uint64(marked), nativeObsWoodMask); ok {
		t.Fatal("removed tree still has wood fields")
	}
	if got, want := localWoodIDs(), []entity.EntityID{near, sown}; !slices.Equal(got, want) {
		t.Fatalf("after removal: local trees %v, want %v", got, want)
	}
}

// Scene and expected values from native_observation_selected_wood_test.go
// (TestNativeObservationMaterialWoodAtChoppableThreshold), called directly.
func TestWoodCutAtChoppableThreshold(t *testing.T) {
	c := newColony(t, 80, 60)
	c.g.ClearPlants(0, 0, 79, 59)
	if !c.g.SetGround(0, 0, 79, 59, "soil", "", "") {
		t.Fatal("soil")
	}
	grow := plant.DefOf(plant.Tree).GrowTicks
	threshold := (grow*orders.ChopWoodPct + 99) / 100
	id := c.spawnPlant("tree", 12, 12, threshold-1, nil)

	beforeRow, ok := observationWoodCutFields(c.m, uint64(id), nativeObsWoodMask)
	if !ok {
		t.Fatal("young tree missing wood row")
	}
	wantFields(t, modapi.ObservationFacetWoodCut, nativeObsWoodMask, beforeRow)
	before := as[behavior.WoodCutFact](t, beforeRow)
	if !before.Tree || before.Mature || before.Choppable {
		t.Fatalf("below choppable threshold: %+v", before)
	}

	c.editPlant(id, func(p *plant.Plant) { p.Growth++ })
	afterRow, ok := observationWoodCutFields(c.m, uint64(id), nativeObsWoodMask)
	if !ok {
		t.Fatal("choppable tree missing wood row")
	}
	after := as[behavior.WoodCutFact](t, afterRow)
	if !after.Tree || after.Mature || !after.Choppable || after.WoodYield <= 0 || after.CutWork <= 0 {
		t.Fatalf("at choppable threshold: %+v", after)
	}
	sel, ok := BehaviorSelectedWoodRows(c.g, []uint64{uint64(id)})
	if !ok || len(sel) != 1 || !reflect.DeepEqual(sel[0], after) {
		t.Fatalf("selected wood %+v, %v != %+v", sel, ok, after)
	}
}

func TestPlantReadsLeaveColonyAndDirtyRoomsAlone(t *testing.T) {
	c := stocked(t)
	c.g.ClearPlants(0, 0, c.g.Width()-1, c.g.Height()-1)
	tree := c.spawnPlant("tree", 6, 6, plant.DefOf(plant.Tree).GrowTicks, nil)
	bush := c.spawnPlant("berry_bush", 7, 6, plant.DefOf(plant.BerryBush).GrowTicks, nil)
	c.do(command.Command{Kind: command.DesignateGrowZone, X: 8, Y: 6, X2: 9, Y2: 6, Build: uint8(plant.Corn)})
	sown := c.spawnPlant("corn", 8, 6, plant.DefOf(plant.Corn).GrowTicks, func(p *plant.Plant) { p.Zone = true })
	blighted := c.spawnPlant("rice", 9, 6, plant.DefOf(plant.Rice).GrowTicks, func(p *plant.Plant) {
		p.Zone = true
		p.Blight = plant.BlightStart
	})

	// Placing a building marks the room partition out of date.
	c.build("bed", "wood", 9, 11)
	if !game.S1MapRoomDirty(c.m) {
		t.Fatal("rooms are not dirty")
	}

	before := c.g.StateHash()
	if len(BehaviorVisiblePlantCensus(c.g)) != 4 {
		t.Fatal("visible plant census count")
	}
	if _, ok := BehaviorSelectedPlantRows(c.g, []uint64{uint64(tree), uint64(bush), uint64(sown), uint64(blighted)}); !ok {
		t.Fatal("selected plant rows")
	}
	if len(BehaviorWoodCutCensus(c.g)) != 1 {
		t.Fatal("wood census count")
	}
	if _, ok := BehaviorSelectedWoodRows(c.g, []uint64{uint64(tree)}); !ok {
		t.Fatal("selected wood rows")
	}
	allVisible := modapi.ObservationFamilyMask(modapi.ObservationFacetVisiblePlants)
	for _, id := range []entity.EntityID{tree, bush, sown, blighted} {
		if _, ok := observationWorkFoodFieldsVisiblePlants(c.g, c.m, modapi.ObservationFacetVisiblePlants, uint64(id), allVisible); !ok {
			t.Fatalf("visible plant %d fields", id)
		}
	}
	if _, ok := observationWorkFoodFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), nativeObsForageMask); !ok {
		t.Fatal("base forage fields")
	}
	if _, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, uint64(bush), nativeObsForageMask|nativeObsForageAccess); !ok {
		t.Fatal("full forage fields")
	}
	if _, ok := observationWorkFoodFullFieldsFoodForage(c.g, c.m, modapi.ObservationFacetFoodForage, nativeObsForageReserveID, nativeObsForageReserve); !ok {
		t.Fatal("forage reserve fields")
	}
	if rows := observationWorkFoodForageAccessRows(c.g, c.m, []entity.EntityID{bush}); len(rows) != 1 {
		t.Fatalf("forage access rows %+v", rows)
	}
	if _, ok := observationWoodCutFields(c.m, uint64(tree), nativeObsWoodMask); !ok {
		t.Fatal("wood cut fields")
	}

	if c.g.StateHash() != before || !game.S1MapRoomDirty(c.m) {
		t.Fatal("a plant read changed StateHash or rebuilt dirty rooms")
	}
}
