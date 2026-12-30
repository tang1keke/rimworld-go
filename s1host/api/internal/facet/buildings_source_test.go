// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/aqua"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

var buildingsLanes = []modapi.FacetFamilies{
	{Facet: modapi.ObservationFacetBuildings, Families: bldgDeltaMask},
	{Facet: modapi.ObservationFacetConstruction, Families: frameDeltaMask},
	{Facet: modapi.ObservationFacetConfiguration, Families: configDeltaMask},
	{Facet: modapi.ObservationFacetBuildingDetails, Families: detailAllMask},
	{Facet: modapi.ObservationFacetBuildingDetails, Selector: modapi.ObservationBuildingPowerSelector(), Families: nativeObsDetailPower},
}

func buildingYard(t *testing.T) *watched {
	t.Helper()
	c := openGrass(t, 48, 40)
	return watchOver(c, buildingGroups()...)
}

func TestBuildingsScene(t *testing.T) {
	got := onTheNewCore(t, "buildings", buildingGroups())
	for _, want := range []string{
		"== start",
		"== damage a wall",
		"== assign a bed",
		"== first bill",
		"== second bill",
		"== hold a door open",
		"== let the door close",
		"== trough filter",
		"== pen settings",
		"== heater thermostat",
		"== generator switched off",
		"== generator switched on",
		"== campfire fuelled",
		"== campfire burns lower",
		"== campfire burns out",
		"== grave filled",
		"== frame supplied",
		"== frame finished",
		"== wall replaced",
		"== building torn down",
		"  4 answers changes of 3f7f, only whole 80, not 0",
		"  4:01 answers changes of 0, only whole 80, not 0",
		"  5 answers changes of 3e, only whole c1, not 0",
		" 81 answers changes of 80f, only whole 7f0, not 0",
		" 84 answers changes of f, only whole 0, not 0",
		" 84:01 answers changes of 8, only whole 0, not 0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("buildings scene missing %q", want)
		}
	}
	if _, err := os.Stat("testdata/buildings_old.txt"); err == nil {
		asOnTheOldCore(t, "buildings", buildingGroups(), nil)
	}
}

func TestBuildingsFollowsRandomTicks(t *testing.T) {
	also := func(g *game.Game, r *randx.Rand) {
		if r.IntN(4) != 0 {
			return
		}
		m := game.S1CurrentMap(g)
		hx, hy := game.S1Home(g)
		x, y := hx+r.IntN(15)-7, hy+r.IntN(15)-7
		bldgs := game.S1MapBldgIDs(m)
		one := func() entity.EntityID {
			if len(bldgs) == 0 {
				return 0
			}
			return bldgs[r.IntN(len(bldgs))]
		}
		switch r.IntN(10) {
		case 0:
			kinds := []string{"wall", "door", "bed", "workbench", "campfire", "lamp", "heater", "wood-fired generator", "grave", "feeding trough", "pen marker"}
			k := kinds[r.IntN(len(kinds))]
			stuff := "wood"
			if k == "heater" || k == "wood-fired generator" {
				stuff = "steel"
			} else if k == "grave" {
				stuff = ""
			}
			if g.BuildNow(k, stuff, "south", x, y) && (k == "campfire" || k == "wood-fired generator") {
				g.FuelCampfire(x, y)
			}
		case 1:
			if id := one(); id != 0 {
				if b, ok := game.S1MapBldgs(m).Get(id); ok {
					g.DamageAt(b.X, b.Y, 15)
				}
			}
		case 2:
			if id := one(); id != 0 {
				if b, ok := game.S1MapBldgs(m).Get(id); ok {
					g.Enqueue(command.Command{Kind: command.SetDoorHoldOpen, X: b.X, Y: b.Y, Enabled: r.IntN(2) == 0})
				}
			}
		case 3:
			if id := one(); id != 0 {
				g.Enqueue(command.Command{Kind: command.SetPowerWanted, Target: uint64(id), Enabled: r.IntN(2) == 0})
			}
		case 4:
			if id := one(); id != 0 {
				g.Enqueue(command.Command{Kind: command.SetThermostat, Target: uint64(id), Count: 150 + r.IntN(100)})
			}
		case 5:
			if id := one(); id != 0 {
				if b, ok := game.S1MapBldgs(m).Get(id); ok && construction.DefOf(b.Kind).Bench {
					g.Enqueue(command.Command{Kind: command.AddBill, X: b.X, Y: b.Y, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1})
				}
			}
		case 6:
			if id := one(); id != 0 {
				g.Enqueue(command.Command{Kind: command.SetTroughFilter, Target: uint64(id), Mode: uint8(r.IntN(3))})
			}
		case 7:
			if id := one(); id != 0 {
				pawns := game.S1MapPawnIDs(m)
				var owner uint64
				if len(pawns) > 0 && r.IntN(2) == 0 {
					owner = uint64(pawns[r.IntN(len(pawns))])
				}
				g.Enqueue(command.Command{Kind: command.AssignBedOwner, Target: uint64(id), Pawn: owner})
			}
		case 8:
			if id := one(); id != 0 {
				g.Enqueue(command.Command{Kind: command.SetForbidden, Target: uint64(id), Enabled: r.IntN(2) == 0})
			}
		case 9:
			if id := one(); id != 0 {
				g.Enqueue(command.Command{Kind: command.SetPenSettings, Target: uint64(id), Name: game.EncodePenSettings(game.PenSettings{AutoCut: []string{"bramble"}})})
			}
		}
	}
	followRandomTicks(t, buildingGroups, also, buildingsLanes...)
}

func TestBuildingAndFrameWritersUpsertAndTombstone(t *testing.T) {
	w := buildingYard(t)
	s4 := w.scope(modapi.ObservationFacetBuildings, nativeObsBuildingIdentity|nativeObsBuildingPosition)
	s5 := w.scope(modapi.ObservationFacetConstruction, nativeObsFrameIdentity|nativeObsFramePosition)

	hash := w.g.StateHash()
	s4.expect("empty buildings")
	s5.expect("empty frames")
	if w.g.StateHash() != hash {
		t.Fatal("passive read mutated colony")
	}

	bid := w.build("wall", "wood", 15, 15)
	w.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 17, Y: 15})
	fid := game.S1MapFrameIDs(w.m)[0]

	s4.expect("wall created", wantRow{bid, nativeObsBuildingIdentity | nativeObsBuildingPosition, false})
	s5.expect("frame created", wantRow{fid, nativeObsFrameIdentity | nativeObsFramePosition, false})

	w.do(command.Command{Kind: command.CancelFrame, Target: uint64(fid)})
	game.S1MapBldgs(w.m).Delete(bid)

	s4.expect("wall removed", wantRow{bid, nativeObsBuildingIdentity | nativeObsBuildingPosition, true})
	s5.expect("frame cancelled", wantRow{fid, nativeObsFrameIdentity | nativeObsFramePosition, true})
}

func TestBuildingConstructionMaterialAndIncomingWriters(t *testing.T) {
	w := buildingYard(t)
	s5 := w.scope(modapi.ObservationFacetConstruction, frameDeltaMask)

	w.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Heater), Stuff: uint8(item.Steel), X: 12, Y: 12})
	fid := game.S1MapFrameIDs(w.m)[0]
	s5.expect("frame placed", wantRow{fid, frameDeltaMask, false})

	// No-op write and non-public fields (Tint, ExtraGot) emit nothing.
	fr, _ := game.S1MapFrames(w.m).Get(fid)
	game.S1MapFrames(w.m).Set(fid, fr)
	fr.Tint++
	fr.ExtraGot[0]++
	game.S1MapFrames(w.m).Set(fid, fr)
	s5.expect("tint and extra got are not public")

	// Delivered + WorkLeft delta.
	fr.Wood = 2
	fr.WorkLeft--
	game.S1MapFrames(w.m).Set(fid, fr)
	s5.expect("wood and work", wantRow{fid, nativeObsFrameMaterials | nativeObsFrameProgress, false})

	// Incoming primary & component shares (via haul state).
	pawn := w.pawn(8, 12)
	w.stack(item.Steel, 20, 8, 13, nil)
	w.stack(item.Components, 5, 8, 14, nil)
	for range 500 {
		w.g.SetNeeds(pawn, 1<<20, 1<<20)
		w.g.Step(1)
		if len(game.S1HaulStateIncoming(game.S1MapHaul(w.m))) > 0 {
			break
		}
	}
	inc := game.S1HaulStateIncoming(game.S1MapHaul(w.m))
	if inc == nil {
		t.Fatal("incoming map not initialized")
	}
	s5.next(16)
	s5.agree("after haul start")

	inc[fid] = 7
	got := s5.expect("primary incoming", wantRow{fid, nativeObsFrameMaterials, false})
	if got[0]["Frames.Incoming"] != uint64(7) {
		t.Fatalf("incoming: %v", got[0])
	}
	s5.expect("unchanged incoming")

	inc[fid|haul.CompSlot] = 2
	got = s5.expect("component incoming", wantRow{fid, nativeObsFrameMaterials, false})
	if got[0]["Frames.ComponentsIncoming"] != uint64(2) {
		t.Fatalf("comp incoming: %v", got[0])
	}

	w.do(command.Command{Kind: command.CancelFrame, Target: uint64(fid)})
	s5.expect("frame cancelled", wantRow{fid, frameDeltaMask, true})
}

func TestBuildingOutOfOrderRosterAndInterleavedWrites(t *testing.T) {
	w := buildingYard(t)
	a := w.build("wall", "wood", 12, 12)
	b := w.build("wall", "wood", 14, 12)
	// Reverse gameplay order in-place to prove facets sort independently.
	raw := game.S1MapBldgIDs(w.m)
	if len(raw) >= 2 {
		raw[0], raw[1] = raw[1], raw[0]
	}

	mask := nativeObsBuildingIdentity | nativeObsBuildingDesignation | nativeObsFacilityDurability
	s4 := w.scope(modapi.ObservationFacetBuildings, mask)
	s4.agree("sorted initial roster")

	setForbidden := func(id entity.EntityID, v bool) {
		x, _ := game.S1MapBldgs(w.m).Get(id)
		x.Forbidden = v
		game.S1MapBldgs(w.m).Set(id, x)
	}
	damage := func(id entity.EntityID, v int) {
		x, _ := game.S1MapBldgs(w.m).Get(id)
		x.Damage = v
		game.S1MapBldgs(w.m).Set(id, x)
	}
	setForbidden(a, true)
	setForbidden(b, true)
	damage(a, 5)
	damage(b, 9)
	damage(a, 7)

	got := s4.expect("interleaved writes order by last write",
		wantRow{b, nativeObsBuildingDesignation | nativeObsFacilityDurability, false},
		wantRow{a, nativeObsBuildingDesignation | nativeObsFacilityDurability, false},
	)
	if got[0]["RepairWork"] != uint64(9) || got[1]["RepairWork"] != uint64(7) {
		t.Fatalf("interleaved repair work: %+v", got)
	}
}

func TestBuildingSelectedBillDomainAndContinuation(t *testing.T) {
	w := buildingYard(t)
	var walls []entity.EntityID
	for x := 4; x < 30; x++ {
		walls = append(walls, w.build("wall", "wood", x, 5))
	}
	a := w.build("workbench", "wood", 12, 12)
	b := w.build("workbench", "wood", 24, 24)
	w.do(command.Command{Kind: command.AddBill, X: 12, Y: 12, Recipe: uint8(recipe.Club), Mode: uint8(recipe.UntilHave), Count: 1})
	legacy := walls[0]
	game.S1Craft(w.g).Bills.Set(legacy, []recipe.Bill{{Recipe: recipe.Club, Mode: recipe.UntilHave, Target: 2}})

	selected := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetBuildings, Selector: []byte{1}, Families: nativeObsFacilityBills}}
	unscoped := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetBuildings, Families: nativeObsFacilityBills}}

	all := map[uint64][]byte{}
	for p := w.e.ChangesSince(0, 0, 0, unscoped, 1); ; p = w.e.ChangesSince(0, p.Epoch, p.To, unscoped, 1) {
		for _, r := range p.Rows {
			all[r.ID] = r.Fields
		}
		if !p.More {
			break
		}
	}

	want := map[uint64]bool{uint64(a): true, uint64(b): true, uint64(legacy): true}
	seen := map[uint64]bool{}
	pages := 0
	var last modapi.ChangeBatch
	for p := w.e.ChangesSince(0, 0, 0, selected, 1); ; p = w.e.ChangesSince(0, p.Epoch, p.To, selected, 1) {
		pages++
		if p.FullOnlyFamilies != nativeObsFacilityBills || p.WriterFamilies != 0 || p.Unknown[0] != 0 {
			t.Fatalf("unexpected selected bill capabilities: %+v", p)
		}
		for _, r := range p.Rows {
			if !want[r.ID] || seen[r.ID] || r.Families != nativeObsFacilityBills || r.Tombstone || !bytes.Equal(r.Fields, all[r.ID]) {
				t.Fatalf("selected row mismatch id=%d", r.ID)
			}
			seen[r.ID] = true
		}
		last = p
		if !p.More {
			break
		}
	}
	if len(seen) != 3 || pages != 3 {
		t.Fatalf("selected=%d pages=%d", len(seen), pages)
	}

	// Finished Full-only read restarts on next call.
	start := w.e.ChangesSince(0, last.Epoch, last.To, selected, 1)
	if start.From != 0 || !start.More || len(start.Rows) != 1 || start.Rows[0].ID != uint64(legacy) {
		t.Fatalf("finished full-only read did not restart: %+v", start)
	}
	// Editing a bill on an existing owner does not restart mid-continuation.
	game.S1Craft(w.g).Bills.Set(a, []recipe.Bill{{Recipe: recipe.Club, Mode: recipe.UntilHave, Target: 3}})
	cont := w.e.ChangesSince(0, start.Epoch, start.To, selected, 1)
	if cont.From != start.To || len(cont.Rows) != 1 || cont.Rows[0].ID != uint64(a) {
		t.Fatalf("bill edit restarted continuation: %+v", cont)
	}
	// Adding a new bill owner restarts continuation.
	game.S1Craft(w.g).Bills.Set(walls[1], []recipe.Bill{{Recipe: recipe.Club, Mode: recipe.UntilHave, Target: 1}})
	restart := w.e.ChangesSince(0, cont.Epoch, cont.To, selected, 1)
	if restart.From != 0 || len(restart.Rows) != 1 || restart.Rows[0].ID != uint64(legacy) {
		t.Fatalf("owner addition did not restart cursor: %+v", restart)
	}
	// Unrelated families stay Unknown under selector [1].
	bad := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetBuildings, Selector: []byte{1}, Families: nativeObsBuildingIdentity}}, 1)
	if bad.Unknown[0] != nativeObsBuildingIdentity || len(bad.Rows) != 0 {
		t.Fatalf("selector [1] leaked identity: %+v", bad)
	}
}

func TestBuildingDetailsPowerSelectorAndLargePages(t *testing.T) {
	c := openGrass(t, 80, 80)
	w := watchOver(c, buildingGroups()...)
	var wallIDs []entity.EntityID
	for i := range 200 {
		wallIDs = append(wallIDs, w.build("wall", "wood", 1+i%40, 1+i/40))
	}
	gen := w.build("wood-fired generator", "steel", 50, 10)
	w.g.FuelCampfire(50, 10)
	lamp := w.build("lamp", "wood", 54, 10)
	w.g.Step(1)

	allDet := w.scope(modapi.ObservationFacetBuildingDetails, detailAllMask)
	powDet := w.lane(modapi.FacetFamilies{
		Facet:    modapi.ObservationFacetBuildingDetails,
		Selector: modapi.ObservationBuildingPowerSelector(),
		Families: nativeObsDetailPower,
	})
	if len(powDet.rows) != 2 || powDet.rows[uint64(gen)] == nil || powDet.rows[uint64(lamp)] == nil {
		t.Fatalf("power detail selector rows: %d", len(powDet.rows))
	}
	if len(allDet.rows) != 202 {
		t.Fatalf("all detail rows: %d", len(allDet.rows))
	}

	// Removing a wall tombstones allDet, and neither wakes nor advances powDet.
	powCursor := powDet.at.To
	game.S1MapBldgs(w.m).Delete(wallIDs[0])
	allDet.expect("wall removed", wantRow{wallIDs[0], detailAllMask, true})
	powDet.expect("wall removal ignored by power selector")
	if powDet.at.To != powCursor {
		t.Fatalf("wall removal woke power detail cursor: %d -> %d", powCursor, powDet.at.To)
	}

	// A power building losing its power role in-place sends one tombstone on
	// powDet without restarting the cursor, while allDet updates in place.
	b, _ := game.S1MapBldgs(w.m).Get(lamp)
	b.Kind = construction.Wall
	game.S1MapBldgs(w.m).Set(lamp, b)
	powDet.expect("lamp lost power role", wantRow{lamp, nativeObsDetailPower, true})
	allDet.next(16)
	allDet.agree("lamp turned into wall")

	// Removing the generator tombstones both allDet and powDet.
	game.S1MapBldgs(w.m).Delete(gen)
	allDet.expect("gen removed from all", wantRow{gen, detailAllMask, true})
	powDet.expect("gen removed from power selector", wantRow{gen, nativeObsDetailPower, true})

	// Wide budgeted page parity between CBOR and typed rows.
	reads := []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetBuildings, Families: nativeObsBuildingIdentity | nativeObsBuildingPosition},
		{Facet: modapi.ObservationFacetBuildingDetails, Families: nativeObsDetailIdentity},
	}
	q := modapi.ObservationQueryRequest{Budget: modapi.ObservationQueryMaxTrustedRows, Reads: reads}
	before := w.g.StateHash()
	wide := w.e.ChangesSinceBudgeted(q, modapi.ObservationQueryMaxTrustedBytes, modapi.ObservationQueryMaxTrustedBytes, false)
	typed := w.e.ChangesSinceBudgeted(q, modapi.ObservationQueryMaxTrustedBytes, modapi.ObservationQueryMaxTrustedBytes, true)
	if wide.More || typed.More || len(wide.Rows) != 400 || len(typed.Rows) != 400 || w.g.StateHash() != before {
		t.Fatalf("wide/typed page mismatch: wide=%d typed=%d more=%v/%v", len(wide.Rows), len(typed.Rows), wide.More, typed.More)
	}
}

func TestBuildingFogHideAndReveal(t *testing.T) {
	c := landed(t, 7)
	w := watchOver(c, buildingGroups()...)
	lx, ly := game.S1LandingSpot(c.g)
	c.g.SetGround(lx-4, ly-4, lx+4, ly+4, "grass", "", "")
	c.g.ClearPlants(lx-4, ly-4, lx+4, ly+4)
	bed := c.build("bed", "wood", lx+1, ly)
	bench := c.build("workbench", "wood", lx-3, ly+2)
	// Hide the bench cell before opening scopes: Configuration still sees it,
	// while Buildings and BuildingDetails only list visible buildings.
	c.hideCell(lx-3, ly+2)

	s4 := w.scope(modapi.ObservationFacetBuildings, bldgDeltaMask)
	s81 := w.scope(modapi.ObservationFacetConfiguration, configDeltaMask)
	s84 := w.scope(modapi.ObservationFacetBuildingDetails, detailAllMask)

	if s4.rows[uint64(bed)] == nil || s84.rows[uint64(bed)] == nil || s4.rows[uint64(bench)] != nil || s81.rows[uint64(bench)] == nil {
		t.Fatal("initial visible/fogged buildings wrong")
	}

	// Hide bed cell and touch bed via store write.
	c.hideCell(lx+1, ly)
	b, _ := game.S1MapBldgs(c.m).Get(bed)
	game.S1MapBldgs(c.m).Set(bed, b)
	s4.expect("bed hidden by fog", wantRow{bed, bldgDeltaMask, true})
	s84.expect("bed detail hidden by fog", wantRow{bed, detailAllMask, true})
	s81.expect("fogged bench stays in configuration")

	c.revealCell(lx+1, ly)
	game.S1MapBldgs(c.m).Set(bed, b)
	s4.expect("bed revealed", wantRow{bed, bldgDeltaMask, false})
	s84.expect("bed detail revealed", wantRow{bed, detailAllMask, false})
}

func TestBuildingGraveTankTroughDoorAndThermostatDeltas(t *testing.T) {
	w := buildingYard(t)
	grave := w.build("grave", "", 15, 10)
	trough := w.build("feeding trough", "wood", 18, 10)
	door := w.build("door", "wood", 21, 10)
	heater := w.build("heater", "steel", 24, 10)
	tank := w.build("fish tank", "steel", 27, 10)
	game.S1Fuel(w.g)[tank] = 0

	s4 := w.scope(modapi.ObservationFacetBuildings, bldgDeltaMask)
	w.take()
	clear(w.told)

	// Door hold open.
	w.do(command.Command{Kind: command.SetDoorHoldOpen, X: 21, Y: 10, Enabled: true})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetBuildings, uint64(door)}]&nativeObsFacilityDoor == 0 {
		t.Fatalf("door hold not announced: %v", w.told)
	}
	got := s4.expect("door held", wantRow{door, nativeObsFacilityDoor, false})
	if got[0]["DoorHeld"] != true {
		t.Fatalf("door fields: %v", got[0])
	}

	// Thermostat target.
	clear(w.told)
	w.do(command.Command{Kind: command.SetThermostat, Target: uint64(heater), Count: 185})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetBuildings, uint64(heater)}]&nativeObsFacilityTemperature == 0 {
		t.Fatalf("thermostat not announced: %v", w.told)
	}
	got = s4.expect("thermostat 185", wantRow{heater, nativeObsFacilityTemperature, false})
	if got[0]["Thermostat"] != uint64(185) || got[0]["HasThermostat"] != true {
		t.Fatalf("thermostat fields: %v", got[0])
	}

	// Trough filter.
	clear(w.told)
	w.do(command.Command{Kind: command.SetTroughFilter, Target: uint64(trough), Mode: uint8(game.TroughMeat)})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetBuildings, uint64(trough)}]&nativeObsFacilityTrough == 0 {
		t.Fatalf("trough filter not announced: %v", w.told)
	}
	got = s4.expect("trough filter meat", wantRow{trough, nativeObsFacilityTrough, false})
	if got[0]["TroughFilter"] != "meat" {
		t.Fatalf("trough fields: %v", got[0])
	}

	// Fish tank stock -> NeedsFuel delta.
	clear(w.told)
	w.do(command.Command{Kind: command.SetTankStock, Target: uint64(tank), Count: int(aqua.Tilapia)})
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetBuildings, uint64(tank)}]&nativeObsFacilityFuel == 0 {
		t.Fatalf("tank stock not announced: %v", w.told)
	}
	got = s4.expect("tank wants feed", wantRow{tank, nativeObsFacilityFuel, false})
	if got[0]["NeedsFuel"] != true {
		t.Fatalf("tank fields: %v", got[0])
	}

	// Grave filled by a real colonist burial.
	ada := w.pawn(14, 10)
	w.g.SetWork(ada, work.Haul, true)
	bo, err := w.g.SpawnNamedPawn(16, 10, "Bo")
	if err != nil {
		t.Fatal(err)
	}
	w.g.Injure(bo, 2*health.MaxHP)
	for range 2000 {
		w.g.SetNeeds(ada, 1<<20, 1<<20)
		w.g.Step(1)
		if _, filled := game.S1Graves(w.g)[grave]; filled {
			break
		}
	}
	if _, filled := game.S1Graves(w.g)[grave]; !filled {
		t.Fatal("grave not filled")
	}
	rows := s4.next(16)
	w.announced("grave filled", nil, rows)
	if !slices.ContainsFunc(rows, func(r modapi.ChangeRow) bool {
		return r.ID == uint64(grave) && r.Families&nativeObsFacilityGrave != 0
	}) {
		t.Fatalf("grave fill delta missing in %+v", rows)
	}
	s4.agree("grave filled")
}

func TestBuildingConfigurationBenchPenTroughAndMutations(t *testing.T) {
	w := buildingYard(t)
	bench := w.build("workbench", "wood", 10, 10)
	marker := w.fencePen(20, 10, 26, 16)
	trough := w.build("feeding trough", "wood", 22, 12)

	sBench := w.scope(modapi.ObservationFacetConfiguration, nativeObsConfigFullBenchMask)
	sMut := w.scope(modapi.ObservationFacetConfiguration, nativeObsConfigMutations)

	// Add, suspend, resume, remove bill.
	w.do(command.Command{Kind: command.AddBill, X: 10, Y: 10, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 2})
	sBench.expect("add bill", wantRow{bench, nativeObsConfigBenchRows | nativeObsConfigBenchEdit, false})
	sMut.expect("add bill mutation", wantRow{entity.EntityID(nativeObsConfigMutationID), nativeObsConfigMutations, false})

	w.do(command.Command{Kind: command.SetBill, X: 10, Y: 10, Index: 0, Mode: uint8(recipe.DoCount), Count: 2, Enabled: true})
	sBench.expect("suspend bill", wantRow{bench, nativeObsConfigBenchRows | nativeObsConfigBenchEdit, false})
	sMut.expect("suspend mutation", wantRow{entity.EntityID(nativeObsConfigMutationID), nativeObsConfigMutations, false})

	w.do(command.Command{Kind: command.RemoveBill, X: 10, Y: 10, Index: 0})
	sBench.expect("remove bill", wantRow{bench, nativeObsConfigBenchRows | nativeObsConfigBenchEdit, false})
	sMut.expect("remove mutation", wantRow{entity.EntityID(nativeObsConfigMutationID), nativeObsConfigMutations, false})

	// Refused edit clears the previous batch's mutations, then repeats quietly.
	w.do(command.Command{Kind: command.RemoveBill, X: 10, Y: 10, Index: 99})
	sBench.expect("refused remove")
	gotMut := sMut.expect("batch cleared on next apply", wantRow{entity.EntityID(nativeObsConfigMutationID), nativeObsConfigMutations, false})
	if len(gotMut[0]["Mutations"].([]any)) != 0 {
		t.Fatalf("refused remove recorded mutation: %v", gotMut[0])
	}
	w.do(command.Command{Kind: command.RemoveBill, X: 10, Y: 10, Index: 99})
	sBench.expect("second refused remove")
	sMut.expect("second refused remove mut")

	// Pen settings and trough filter edits record mutations and read cleanly on Full.
	verBefore := game.S1MapBldgs(w.m).Ver()
	w.do(command.Command{Kind: command.SetPenSettings, Target: uint64(marker), Name: game.EncodePenSettings(game.PenSettings{AutoCut: []string{"cactus"}})})
	w.do(command.Command{Kind: command.SetTroughFilter, Target: uint64(trough), Mode: uint8(game.TroughMeat)})
	if game.S1MapBldgs(w.m).Ver() != verBefore {
		t.Fatal("pen/trough settings bumped building store version")
	}
	sMut.expect("pen+trough mutations", wantRow{entity.EntityID(nativeObsConfigMutationID), nativeObsConfigMutations, false})

	hash := w.g.StateHash()
	full, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetConfiguration, Families: configAllMask}, 16)
	if w.g.StateHash() != hash {
		t.Fatal("full configuration read mutated colony")
	}
	if len(full) != 4 || full[3].ID != nativeObsConfigMutationID {
		t.Fatalf("expected 4 config rows (bench, pen, trough, mutations), got %d", len(full))
	}

	// Bench deletion tombstones bench scope.
	game.S1MapBldgs(w.m).Delete(bench)
	sBench.expect("bench deleted", wantRow{bench, nativeObsConfigFullBenchMask, true})
}

func TestBuildingConstructionMixedRowKindsAndPages(t *testing.T) {
	w := buildingYard(t)
	w.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 12, Y: 12})
	w.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 16, Y: 12})
	a, b := game.S1MapFrameIDs(w.m)[0], game.S1MapFrameIDs(w.m)[1]
	w.build("campfire", "wood", 20, 12)

	// Singleton-only read skips frames.
	sing := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetConstruction, Families: nativeObsFacilityRooms}}, 1)
	if sing.More || len(sing.Rows) != 1 || sing.Rows[0].ID != nativeFacilityConstructionSingletonID {
		t.Fatalf("singleton-only read: %+v", sing)
	}

	// Frame-only read skips singleton.
	frames, _, _ := w.pages(modapi.ChangeBatch{}, modapi.FacetFamilies{Facet: modapi.ObservationFacetConstruction, Families: nativeObsFrameIdentity}, 1)
	if len(frames) != 2 || frames[0].ID != uint64(a) || frames[1].ID != uint64(b) {
		t.Fatalf("frame-only read: %+v", frames)
	}

	// Mixed read with unknown bit returns frames, singleton, FullOnly, and Unknown.
	unknown := modapi.FamilyMask(1) << 63
	mixed := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetConstruction, Families: nativeObsFrameIdentity | nativeFacilityConstructionSingletonMask | unknown}}, 128)
	if mixed.More || mixed.Unknown[0] != unknown || mixed.FullOnlyFamilies != nativeFacilityConstructionSingletonMask || mixed.WriterFamilies != nativeObsFrameIdentity || len(mixed.Rows) != 3 {
		t.Fatalf("mixed construction read: %+v", mixed)
	}
	var fields map[string]cbor.RawMessage
	if err := cbor.Unmarshal(mixed.Rows[2].Fields, &fields); err != nil || len(fields) != 3 {
		t.Fatalf("singleton fields: %v %v", fields, err)
	}
	var refills []behavior.RefillDemand
	if err := cbor.Unmarshal(fields["Refills"], &refills); err != nil || len(refills) != 1 {
		t.Fatalf("singleton refills: %+v %v", refills, err)
	}
}

func TestBuildingColdPowerBatchReadPurity(t *testing.T) {
	c := openGrass(t, 64, 64)
	w := watchOver(c, buildingGroups()...)
	for i := range 6 {
		x, y := 10+i*8, 10
		c.build("solar panel", "steel", x, y)
		c.build("power conduit", "steel", x+4, y+1)
		c.build("battery", "steel", x+5, y+1)
	}
	if !game.S1MapRoomDirty(c.m) {
		t.Fatal("fixture rooms should start dirty")
	}
	before := c.g.StateHash()
	w.scope(modapi.ObservationFacetBuildings, bldgAllMask)
	w.scope(modapi.ObservationFacetConstruction, constAllMask)
	w.scope(modapi.ObservationFacetBuildingDetails, detailAllMask)
	if !game.S1MapRoomDirty(c.m) || c.g.StateHash() != before {
		t.Fatal("cold building reads mutated live roomDirty or StateHash")
	}
}

// BenchmarkBuildingsEndOfTick measures only what the host does at EndTick with
// facet 4 followed on a colony with ~500 buildings (walls plus beds, doors,
// benches, lamps, generators, campfires, heaters, graves, troughs, pens).
func BenchmarkBuildingsEndOfTick(b *testing.B) {
	buildColony := func(b *testing.B) (*watched, []entity.EntityID) {
		b.Helper()
		g := game.New(game.Config{Seed: 5, Width: 120, Height: 120})
		g.ClearPlants(0, 0, 119, 119)
		g.SetGround(0, 0, 119, 119, "grass", "", "")
		m := game.S1CurrentMap(g)
		w := watchOver(colony{&testing.T{}, g, m}, buildingGroups()...)
		var walls []entity.EntityID
		for i := range 480 {
			x, y := 10+i%40*2, 10+i/40*2
			if g.BuildNow("wall", "wood", "south", x, y) {
				walls = append(walls, game.S1MapBldgIDs(m)[len(game.S1MapBldgIDs(m))-1])
			}
		}
		g.BuildNow("door", "wood", "south", 11, 10)
		g.BuildNow("bed", "wood", "south", 11, 12)
		g.BuildNow("workbench", "wood", "south", 15, 12)
		g.BuildNow("wood-fired generator", "steel", "south", 20, 12)
		g.FuelCampfire(20, 12)
		g.BuildNow("lamp", "wood", "south", 24, 12)
		g.BuildNow("heater", "steel", "south", 28, 12)
		g.BuildNow("campfire", "wood", "south", 32, 12)
		g.FuelCampfire(32, 12)
		g.BuildNow("grave", "", "south", 36, 12)
		g.BuildNow("feeding trough", "wood", "south", 40, 12)
		g.BuildNow("pen marker", "wood", "south", 44, 12)
		g.Step(1)
		w.scope(modapi.ObservationFacetBuildings, bldgDeltaMask)
		w.q.Reset()
		return w, walls
	}

	b.Run("quiet tick 490 buildings", func(b *testing.B) {
		w, _ := buildColony(b)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			w.e.Announce()
			w.q.Reset()
		}
	})

	b.Run("one building damaged", func(b *testing.B) {
		w, walls := buildColony(b)
		bldgs := game.S1MapBldgs(w.m)
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			id := walls[i%len(walls)]
			bl, _ := bldgs.Get(id)
			bl.Damage = 1 + i%10
			bldgs.Set(id, bl)
			w.e.Announce()
			w.q.Reset()
		}
	})
}

// BenchmarkBuildingsTick compares a full tick on scene.Busy() with no host,
// nothing followed, facet 4 followed, and all building lanes read every 60 ticks.
func BenchmarkBuildingsTick(b *testing.B) {
	for _, mode := range []string{"no host", "nothing followed", "facet 4 followed", "buildings read each 60"} {
		b.Run(mode, func(b *testing.B) {
			g, err := scene.Busy()
			if err != nil {
				b.Fatal(err)
			}
			m := game.S1CurrentMap(g)
			var w *watched
			var scopes []*scope
			if mode != "no host" {
				t := &testing.T{}
				w = watchOver(colony{t, g, m}, buildingGroups()...)
				switch mode {
				case "facet 4 followed":
					scopes = append(scopes, w.lane(buildingsLanes[0]))
				case "buildings read each 60":
					for _, l := range buildingsLanes {
						scopes = append(scopes, w.lane(l))
					}
				}
			}
			g.Step(300)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if mode == "buildings read each 60" && i%60 == 0 {
					for _, s := range scopes {
						at := w.e.ChangesSince(0, s.at.Epoch, s.at.To, []modapi.FacetFamilies{s.read}, 128)
						for at.More {
							at = w.e.ChangesSince(0, at.Epoch, at.To, []modapi.FacetFamilies{s.read}, 128)
						}
						s.at = at
					}
				}
				g.Step(1)
			}
		})
	}
}
