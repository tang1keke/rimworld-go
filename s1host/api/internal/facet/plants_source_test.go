// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/binary"
	"maps"
	"slices"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/orders"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/inventory"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func plantYard(t *testing.T) *watched {
	t.Helper()
	c := newColony(t, 48, 40)
	c.g.ClearPlants(0, 0, 47, 39)
	if !c.g.SetGround(0, 0, 47, 39, "soil", "", "") {
		t.Fatal("soil")
	}
	return watchOver(c, plantGroups()...)
}

func (w *watched) plantScopes() (forage, visible, wood *scope) {
	w.Helper()
	of := func(f modapi.FacetID) *scope { return w.scope(f, modapi.ObservationFamilyMask(f)) }
	return of(modapi.ObservationFacetFoodForage), of(modapi.ObservationFacetVisiblePlants), of(modapi.ObservationFacetWoodCut)
}

func encodeWoodCells(cells ...[2]int) []byte {
	b := []byte{2}
	for _, c := range cells {
		b = binary.LittleEndian.AppendUint32(b, uint32(c[0]))
		b = binary.LittleEndian.AppendUint32(b, uint32(c[1]))
	}
	return b
}

func TestPlantGrowthIsQuietUntilAFieldChanges(t *testing.T) {
	w := plantYard(t)
	w.pawn(6, 6)
	tree := w.spawnPlant("tree", 10, 10, 0, nil)
	bush := w.spawnPlant("berry_bush", 12, 10, 0, nil)
	corn := w.spawnPlant("corn", 14, 10, 0, func(p *plant.Plant) { p.Zone = true })

	forage := w.scope(modapi.ObservationFacetFoodForage, nativeObsForageCandMask)
	visible := w.scope(modapi.ObservationFacetVisiblePlants, nativeObsVisibleAll)
	wood := w.scope(modapi.ObservationFacetWoodCut, nativeObsWoodMask)

	// Sub-threshold growth with light/life writes produces zero changes.
	bushMax := plant.DefOf(plant.BerryBush).GrowTicks
	w.editPlant(bush, func(p *plant.Plant) { p.Growth = bushMax * 64 / 100; p.Light++; p.Life++ })
	cornMax := plant.DefOf(plant.Corn).GrowTicks
	w.editPlant(corn, func(p *plant.Plant) { p.Growth = cornMax - 1; p.Light++; p.Life++ })
	forage.expect("below 65% harvestable now")
	visible.expect("below ripe")
	wood.expect("non-wood growth")

	// Crossing 65% flips HarvestableNow on FoodForage, not Harvestable on VisiblePlants.
	w.editPlant(bush, func(p *plant.Plant) { p.Growth = (bushMax*plant.HarvestMinPct + 99) / 100 })
	f := forage.expect("65% berry bush", wantRow{bush, nativeObsForageGrowth, false})
	if f[0]["Candidates.Harvestable"] != true {
		t.Fatalf("%v", f[0])
	}
	visible.expect("still not ripe on VisiblePlants")

	// Reaching ripe flips Harvestable on VisiblePlants; FoodForage already HarvestableNow.
	w.editPlant(bush, func(p *plant.Plant) { p.Growth = bushMax })
	f = visible.expect("ripe berry bush", wantRow{bush, nativeObsVisiblePlantGrowth, false})
	if f[0]["Harvestable"] != true {
		t.Fatalf("%v", f[0])
	}
	forage.expect("already harvestable now")

	// Reaching ripe on sown corn flips VisiblePlants only (not wild forage, not wood).
	w.editPlant(corn, func(p *plant.Plant) { p.Growth = cornMax })
	visible.expect("ripe corn", wantRow{corn, nativeObsVisiblePlantGrowth, false})
	forage.expect("sown corn is not wild forage")

	// Tree reaching ChopWoodPct flips Choppable (and WoodYield) on WoodCut only.
	treeMax := plant.DefOf(plant.Tree).GrowTicks
	chopAt := (treeMax*orders.ChopWoodPct + 99) / 100
	w.editPlant(tree, func(p *plant.Plant) { p.Growth = chopAt - 1 })
	wood.next(8) // WoodYield changed
	wood.agree("below choppable")
	w.editPlant(tree, func(p *plant.Plant) { p.Growth = chopAt })
	rows := wood.next(8)
	if len(rows) != 1 || rows[0].ID != uint64(tree) || rows[0].Families&nativeObsWoodGrowth == 0 {
		t.Fatalf("choppable threshold: %+v", rows)
	}
	wood.agree("at choppable")
	visible.expect("tree growth never flips Harvestable")

	// Blight transitions: 0 -> 1 changes disease, 1 -> 2 is quiet, 2 -> 0 changes disease.
	w.editPlant(corn, func(p *plant.Plant) { p.Blight = plant.BlightStart })
	f = visible.expect("blight onset", wantRow{corn, nativeObsVisiblePlantDisease, false})
	if f[0]["Blighted"] != true {
		t.Fatalf("%v", f[0])
	}
	w.editPlant(corn, func(p *plant.Plant) { p.Blight++ })
	visible.expect("blight severity step is quiet")
	w.editPlant(corn, func(p *plant.Plant) { p.Blight = 0 })
	f = visible.expect("blight cleared", wantRow{corn, nativeObsVisiblePlantDisease, false})
	if f[0]["Blighted"] != false {
		t.Fatalf("%v", f[0])
	}

	// Removing the bush removes it from VisiblePlants and FoodForage, not WoodCut.
	w.g.ClearPlants(12, 10, 12, 10)
	visible.expect("bush gone", wantRow{bush, nativeObsVisibleAll, true})
	forage.expect("bush gone", wantRow{bush, nativeObsForageCandMask, true})
	wood.expect("bush was not wood")
}

func TestPlantRosterExactPagesAndInterleavedWriters(t *testing.T) {
	c := foggedColony(t, 40)
	c.g.ClearPlants(0, 0, c.g.Width()-1, c.g.Height()-1)
	ox, oy := c.openBox(10, 4)
	if !c.g.SetGround(ox, oy, ox+9, oy+3, "soil", "", "") {
		t.Fatal("soil")
	}
	for y := oy; y < oy+4; y++ {
		for x := ox; x < ox+10; x++ {
			c.setFogBit(x, y, false)
		}
	}
	a := c.spawnPlant("berry_bush", ox+1, oy+1, 100, nil)
	b := c.spawnPlant("tree", ox+2, oy+1, 100, nil)
	h1 := c.spawnPlant("berry_bush", ox+3, oy+1, 100, nil)
	d := c.spawnPlant("tree", ox+4, oy+1, 100, nil)
	e := c.spawnPlant("berry_bush", ox+5, oy+1, 100, nil)
	h2 := c.spawnPlant("tree", ox+6, oy+1, 100, nil)
	c.setFogBit(ox+3, oy+1, true)
	c.setFogBit(ox+6, oy+1, true)

	w := watchOver(c, plantGroups()...)
	checkExact := func(read modapi.FacetFamilies, want []entity.EntityID) modapi.ChangeBatch {
		t.Helper()
		var batch modapi.ChangeBatch
		var got []entity.EntityID
		pages := 0
		for {
			next := w.e.ChangesSince(0, batch.Epoch, batch.To, []modapi.FacetFamilies{read}, 1)
			pages++
			if next.Epoch == 0 || next.Unknown[0] != 0 || len(next.Rows) > 1 || (pages > 1 && next.From != batch.To) || (next.More && len(next.Rows) != 1) {
				t.Fatalf("bad page %d facet %d: %+v", pages, read.Facet, next)
			}
			for _, r := range next.Rows {
				got = append(got, entity.EntityID(r.ID))
			}
			batch = next
			if !batch.More {
				break
			}
		}
		if !slices.Equal(got, want) || pages != max(1, len(want)) {
			t.Fatalf("facet %d got %v want %v pages %d", read.Facet, got, want, pages)
		}
		return batch
	}

	visRead := modapi.FacetFamilies{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll}
	woodRead := modapi.FacetFamilies{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask}
	checkExact(visRead, []entity.EntityID{a, b, d, e})
	woodAt := checkExact(woodRead, []entity.EntityID{b, d})

	// Replacing a tree with a berry bush tombstones WoodCut.
	c.editPlant(b, func(p *plant.Plant) { p.Species = plant.BerryBush })
	delta := w.e.ChangesSince(0, woodAt.Epoch, woodAt.To, []modapi.FacetFamilies{woodRead}, 1)
	if delta.More || len(delta.Rows) != 1 || delta.Rows[0].ID != uint64(b) || !delta.Rows[0].Tombstone {
		t.Fatalf("species replacement: %+v", delta)
	}

	// Interleaved writers during a 1-row-per-page Full must reconcile to fresh Full.
	s := &scope{w: w, read: visRead, rows: map[uint64]map[string]cbor.RawMessage{}}
	first := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{visRead}, 1)
	if !first.More || len(first.Rows) != 1 || first.Rows[0].ID != uint64(a) {
		t.Fatalf("first page: %+v", first)
	}
	s.at = first
	s.rows[first.Rows[0].ID] = raw(t, first.Rows[0])
	// Mutate behind and ahead of cursor while Full is in progress.
	c.g.ClearPlants(ox+1, oy+1, ox+1, oy+1) // remove a
	c.editPlant(d, func(p *plant.Plant) { p.Cut = true })
	added := c.spawnPlant("tree", ox+7, oy+1, 100, nil)
	s.next(1)
	s.agree("interleaved full")
	if s.rows[uint64(a)] != nil || s.rows[uint64(added)] == nil || s.rows[uint64(h1)] != nil || s.rows[uint64(h2)] != nil {
		t.Fatalf("unexpected interleaved state: keys=%v", slices.Sorted(maps.Keys(s.rows)))
	}
}

func TestSelectedWoodDomainsAndBoundaries(t *testing.T) {
	w := plantYard(t)
	worker := w.pawn(8, 8)
	lx, ly := game.S1LandingSpot(w.g)
	grow := plant.DefOf(plant.Tree).GrowTicks

	immature := w.spawnPlant("tree", lx+1, ly, 10, nil)
	mature := w.spawnPlant("tree", lx+2, ly, grow, nil)
	far := w.spawnPlant("tree", 2, 2, grow, nil)
	marked := w.spawnPlant("tree", 3, 2, 10, func(p *plant.Plant) { p.Cut = true })
	shrub := w.spawnPlant("shrub", lx+3, ly, plant.DefOf(plant.Shrub).GrowTicks, nil)

	unselected := w.scope(modapi.ObservationFacetWoodCut, nativeObsWoodMask)
	materials := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: []byte{1}})
	local := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: binary.LittleEndian.AppendUint32([]byte{3}, 6)})
	visDesig := w.scope(modapi.ObservationFacetVisiblePlants, nativeObsVisiblePlantDesignation)

	// Unselected includes shrub and immature tree; [1] includes mature, far, marked; [3] excludes far.
	if len(unselected.rows) != 5 || len(materials.rows) != 3 || len(local.rows) != 2 {
		t.Fatalf("initial counts: all=%d mat=%d local=%d", len(unselected.rows), len(materials.rows), len(local.rows))
	}
	if materials.rows[uint64(shrub)] != nil || materials.rows[uint64(immature)] != nil {
		t.Fatal("shrub or immature tree leaked into material wood")
	}
	if local.rows[uint64(far)] != nil || local.rows[uint64(marked)] == nil || local.rows[uint64(mature)] == nil {
		t.Fatal("wrong local material wood membership")
	}

	// Unmarking marked immature tree removes it from [1] and [3] without losing it in unselected 99.
	w.editPlant(marked, func(p *plant.Plant) { p.Cut = false })
	unselected.expect("unmarked still in unselected", wantRow{marked, nativeObsWoodDesignation, false})
	visDesig.expect("unmarked in visible plants", wantRow{marked, nativeObsVisiblePlantDesignation, false})
	materials.expect("unmarked removed from material", wantRow{marked, nativeObsWoodMask, true})
	local.expect("unmarked removed from local", wantRow{marked, nativeObsWoodMask, true})

	// Flipping Sown (Zone) on far mature tree adds/removes it from [3], does not dirty [1] or full 99, and announces.
	w.EndTick(0)
	clear(w.told)
	w.editPlant(far, func(p *plant.Plant) { p.Zone = true })
	w.EndTick(0)
	if want := (map[toldKey]modapi.FamilyMask{{modapi.ObservationFacetWoodCut, uint64(far)}: nativeObsWoodMask}); !maps.Equal(w.told, want) {
		t.Fatalf("told %v, want %v", w.told, want)
	}
	unselected.expect("sown changes no WoodCut field")
	materials.expect("sown changes no material WoodCut field")
	local.expect("sown far tree enters local", wantRow{far, nativeObsWoodMask, false})
	w.editPlant(far, func(p *plant.Plant) { p.Zone = false })
	local.expect("unsown far tree leaves local", wantRow{far, nativeObsWoodMask, true})

	// Claim on mature tree updates WoodCut (all, [1], [3]) with Designation only, NOT VisiblePlants.
	if !game.S1MapReserve(w.m).TryEntity(worker, mature) {
		t.Fatal("claim failed")
	}
	f := unselected.expect("claimed", wantRow{mature, nativeObsWoodDesignation, false})
	if f[0]["ClaimOwner"] != uint64(worker) {
		t.Fatalf("%v", f[0])
	}
	materials.expect("claimed material", wantRow{mature, nativeObsWoodDesignation, false})
	local.expect("claimed local", wantRow{mature, nativeObsWoodDesignation, false})
	visDesig.expect("claim does not touch VisiblePlants")

	game.S1MapReserve(w.m).ReleaseOwner(worker)
	f = unselected.expect("released", wantRow{mature, nativeObsWoodDesignation, false})
	if f[0]["ClaimOwner"] != uint64(0) {
		t.Fatalf("%v", f[0])
	}
	materials.expect("released material", wantRow{mature, nativeObsWoodDesignation, false})
	local.expect("released local", wantRow{mature, nativeObsWoodDesignation, false})

	// Footprint [2]+cells selector: Full-only, continues past unrelated write, restarts on selected write.
	fpRead := []modapi.FacetFamilies{{
		Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask,
		Selector: encodeWoodCells([2]int{lx + 1, ly}, [2]int{lx + 2, ly}, [2]int{lx + 4, ly}),
	}}
	p1 := w.e.ChangesSince(0, 0, 0, fpRead, 1)
	if !p1.More || len(p1.Rows) != 1 || p1.Rows[0].ID != uint64(immature) || p1.FullOnlyFamilies != nativeObsWoodMask || p1.WriterFamilies != 0 {
		t.Fatalf("footprint page 1: %+v", p1)
	}
	w.editPlant(far, func(p *plant.Plant) { p.Cut = true })
	p2 := w.e.ChangesSince(0, p1.Epoch, p1.To, fpRead, 1)
	if p2.From != p1.To || p2.More || len(p2.Rows) != 1 || p2.Rows[0].ID != uint64(mature) {
		t.Fatalf("unrelated write broke footprint continuation: %+v", p2)
	}
	// Fresh refresh is Full-only.
	fresh := w.e.ChangesSince(0, p2.Epoch, p2.To, fpRead, 16)
	if fresh.From != 0 || fresh.More || len(fresh.Rows) != 2 {
		t.Fatalf("footprint refresh: %+v", fresh)
	}
	// Selected plant write behind cursor restarts partial Full.
	p1 = w.e.ChangesSince(0, 0, 0, fpRead, 1)
	w.editPlant(immature, func(p *plant.Plant) { p.Cut = true })
	restarted := w.e.ChangesSince(0, p1.Epoch, p1.To, fpRead, 1)
	if restarted.From != 0 || !restarted.More || len(restarted.Rows) != 1 || restarted.Rows[0].ID != uint64(immature) {
		t.Fatalf("selected write did not restart footprint: %+v", restarted)
	}

	// Invalid selectors return Unknown == mask.
	for _, bad := range [][]byte{
		encodeWoodCells([2]int{10, 10}, [2]int{10, 10}),
		encodeWoodCells([2]int{99, 10}),
		{2},
		{3},
		binary.LittleEndian.AppendUint32([]byte{3}, 513),
		{9},
	} {
		n := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: bad}}, 1)
		if n.More || len(n.Rows) != 0 || n.Unknown[0] != nativeObsWoodMask {
			t.Fatalf("bad selector %x claimed coverage: %+v", bad, n)
		}
	}
}

func TestCultivationAndChosenPlantScopes(t *testing.T) {
	w := plantYard(t)
	hx, hy := game.S1Home(w.g)

	berry := w.spawnPlant("berry_bush", 44, 36, 10, nil)
	med := w.spawnPlant("healroot", 45, 36, 10, nil)
	inside := w.spawnPlant("tree", hx+10, hy, 10, nil)
	outside := w.spawnPlant("tree", 2, 2, 10, nil)
	sown := w.spawnPlant("cotton", 42, 36, 10, func(p *plant.Plant) { p.Zone = true })
	wildCotton := w.spawnPlant("cotton", 43, 36, 10, nil)

	all := w.scope(modapi.ObservationFacetVisiblePlants, nativeObsVisibleAll)
	cult := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll, Selector: modapi.ObservationCultivationPlantSelector()})
	chosen := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll, Selector: modapi.ObservationHarvestPlantSelector([]uint64{uint64(berry)})})

	if len(all.rows) != 6 || len(cult.rows) != 3 || len(chosen.rows) != 1 {
		t.Fatalf("counts all=%d cult=%d chosen=%d", len(all.rows), len(cult.rows), len(chosen.rows))
	}
	if cult.rows[uint64(med)] == nil || cult.rows[uint64(inside)] == nil || cult.rows[uint64(sown)] == nil {
		t.Fatal("missing expected cultivation members")
	}
	if cult.rows[uint64(berry)] != nil || cult.rows[uint64(outside)] != nil || cult.rows[uint64(wildCotton)] != nil {
		t.Fatal("unexpected plant in cultivation scope")
	}

	// Painting a grow zone over wild berry transfers it into cultivation without tombstoning full/chosen.
	w.do(command.Command{Kind: command.DesignateGrowZone, X: 44, Y: 36, X2: 44, Y2: 36, Build: uint8(plant.Potato)})
	all.expect("grow zone on berry", wantRow{berry, nativeObsVisiblePlantZone, false})
	chosen.expect("chosen sees zone change", wantRow{berry, nativeObsVisiblePlantZone, false})
	cult.expect("berry entered cultivation", wantRow{berry, nativeObsVisibleAll, false})

	zid := observationGrowZoneID(w.m, 44, 36)
	w.do(command.Command{Kind: command.DeleteZone, Target: uint64(zid)})
	all.expect("zone deleted", wantRow{berry, nativeObsVisiblePlantZone, false})
	chosen.expect("chosen zone deleted", wantRow{berry, nativeObsVisiblePlantZone, false})
	cult.expect("berry left cultivation", wantRow{berry, nativeObsVisibleAll, true})

	// Out-of-scope write on wildCotton yields 0 rows on cultivation and chosen.
	w.EndTick(0)
	clear(w.told)
	w.editPlant(wildCotton, func(p *plant.Plant) { p.Designated = true })
	w.EndTick(0)
	if len(w.told) != 0 {
		t.Fatalf("a plant that no crop reader sees woke them: %v", w.told)
	}
	cult.expect("unrelated wildCotton")
	chosen.expect("unrelated wildCotton")
	all.expect("wildCotton designated", wantRow{wildCotton, nativeObsVisiblePlantDesignation, false})

	// Removing chosen target emits exact tombstone on chosen without starting over.
	w.g.ClearPlants(44, 36, 44, 36)
	chosen.expect("chosen removed", wantRow{berry, nativeObsVisibleAll, true})
	all.expect("berry removed", wantRow{berry, nativeObsVisibleAll, true})

	// Building a bed for a colonist moves home and rebinds cultivation's local wood.
	p := w.pawn(4, 4)
	if !w.g.BuildNow("bed", "wood", "south", 4, 4) {
		t.Fatal("bed")
	}
	bedID := game.S1MapBldgIDs(w.m)[0]
	b, _ := game.S1MapBldgs(w.m).Get(bedID)
	game.S1MapBldgs(w.m).Set(bedID, construction.ClaimBed(b, uint64(p)))
	nhx, nhy := game.S1Home(w.g)
	if nhx == hx && nhy == hy {
		t.Fatal("home did not move to claimed bed")
	}
	w.EndTick(0)
	if w.told[toldKey{modapi.ObservationFacetVisiblePlants, 0}] != nativeObsVisibleAll {
		t.Fatalf("the moved home was not told: %v", w.told)
	}
	cult.next(16)
	if !cult.over {
		t.Fatal("another home is the same selection")
	}
	cult.agree("home moved")
	if cult.rows[uint64(outside)] == nil {
		t.Fatal("tree near new home missing from cultivation")
	}

	// Invalid selector rejected.
	bad := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll, Selector: []byte{1}}}, 1)
	if bad.More || len(bad.Rows) != 0 || bad.Unknown[0] != nativeObsVisibleAll {
		t.Fatalf("invalid selector: %+v", bad)
	}
}

func TestForageAccessLocalMarkedAndReserve(t *testing.T) {
	c := newColony(t, 40, 14)
	if !c.g.SetGround(0, 0, 39, 13, "soil", "", "") {
		t.Fatal("soil")
	}
	if !c.g.SetGround(19, 0, 21, 13, "rock", "granite", "") {
		t.Fatal("divider")
	}
	c.g.ClearPlants(0, 0, 39, 13)
	w := watchOver(c, plantGroups()...)

	pawn := w.pawn(6, 6)
	grow := plant.DefOf(plant.BerryBush).GrowTicks
	left := w.spawnPlant("berry_bush", 8, 8, grow, nil)
	right := w.spawnPlant("berry_bush", 30, 8, grow, nil)

	// Move home to (6, 6) via claimed bed so local radius 4 covers left and excludes right.
	if !w.g.BuildNow("bed", "wood", "south", 6, 4) {
		t.Fatal("bed")
	}
	bedID := game.S1MapBldgIDs(w.m)[0]
	bed, _ := game.S1MapBldgs(w.m).Get(bedID)
	game.S1MapBldgs(w.m).Set(bedID, construction.ClaimBed(bed, uint64(pawn)))

	cand := w.scope(modapi.ObservationFacetFoodForage, nativeObsForageCandMask)
	local := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageCandMask, Selector: modapi.ObservationForageLocalMarkedSelector(4)})
	reserve := w.scope(modapi.ObservationFacetFoodForage, nativeObsForageReserve)

	if len(cand.rows) != 2 || len(local.rows) != 1 || local.rows[uint64(left)] == nil || len(reserve.rows) != 1 || reserve.rows[nativeObsForageReserveID] == nil {
		t.Fatalf("counts cand=%d local=%d reserve=%d", len(cand.rows), len(local.rows), len(reserve.rows))
	}

	// Same-component pawn motion produces zero rows and zero work.
	for _, xy := range [][2]int{{7, 6}, {8, 6}, {9, 6}} {
		game.S1MapPositions(w.m).Set(pawn, game.Position{X: xy[0], Y: xy[1]})
		at := w.e.ChangesSince(0, cand.at.Epoch, cand.at.To, []modapi.FacetFamilies{cand.read}, 8)
		if at.From != cand.at.To || at.To != cand.at.To || len(at.Rows) != 0 || at.WorkUsed != 0 {
			t.Fatalf("same-component motion did work: %+v", at)
		}
	}

	// Marking remote bush brings it into local-marked; unmarking removes it without touching full 18 membership.
	w.editPlant(right, func(p *plant.Plant) { p.Designated = true })
	cand.expect("remote marked", wantRow{right, nativeObsForageGrowth, false})
	local.expect("remote enters local", wantRow{right, nativeObsForageCandMask, false})
	w.editPlant(right, func(p *plant.Plant) { p.Designated = false })
	cand.expect("remote unmarked", wantRow{right, nativeObsForageGrowth, false})
	local.expect("remote leaves local", wantRow{right, nativeObsForageCandMask, true})

	// Moving right bush to left side updates Position and Access.
	w.editPlant(right, func(p *plant.Plant) { p.X, p.Y = 12, 8 })
	f := cand.expect("bush moved", wantRow{right, nativeObsForagePosition | nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != true {
		t.Fatalf("%v", f[0])
	}
	// Move it back across the divider.
	w.editPlant(right, func(p *plant.Plant) { p.X, p.Y = 30, 8 })
	f = cand.expect("bush moved back", wantRow{right, nativeObsForagePosition | nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != false {
		t.Fatalf("%v", f[0])
	}

	// Allowed area excludes left bush, then includes it, then deleted.
	w.do(command.Command{Kind: command.CreateArea, Name: "Safe"})
	ref := int(game.S1MapAreas(w.m).Areas[0].ID)
	w.do(command.Command{Kind: command.PaintArea, Index: ref, X: 6, Y: 6, X2: 6, Y2: 6, Enabled: true})
	w.do(command.Command{Kind: command.AssignArea, Pawn: uint64(pawn), Index: ref})
	f = cand.expect("area excludes left", wantRow{left, nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != false {
		t.Fatalf("%v", f[0])
	}
	w.do(command.Command{Kind: command.PaintArea, Index: ref, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: true})
	f = cand.expect("area includes left", wantRow{left, nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != true {
		t.Fatalf("%v", f[0])
	}
	w.do(command.Command{Kind: command.DeleteArea, Index: ref})
	cand.expect("delete area keeps left reachable")

	// Opening the divider makes right bush reachable.
	if !w.g.SetGround(19, 0, 21, 13, "soil", "", "") {
		t.Fatal("open divider")
	}
	f = cand.expect("divider opened", wantRow{right, nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != true || f[0]["Candidates.HomeReachable"] != true {
		t.Fatalf("%v", f[0])
	}

	// Reserve singleton ^0 stays quiet across plant/access edits and updates on food changes.
	reserve.expect("reserve quiet across plant edits")
	meal := w.stack(item.Meal, 10, 6, 7, nil)
	reserve.expect("meal added", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	reserve.expect("reserve idle")
	w.do(command.Command{Kind: command.SetForbidden, Target: uint64(meal), Enabled: true})
	reserve.expect("meal forbidden", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	w.do(command.Command{Kind: command.SetForbidden, Target: uint64(meal), Enabled: false})
	reserve.expect("meal allowed", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	if !game.S1MapReserve(w.m).TryCount(pawn, meal, 2, 10) {
		t.Fatal("claim")
	}
	reserve.expect("meal claimed", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	game.S1MapJobs(w.m).Set(pawn, job.Record{Kind: job.Haul, Target: meal, State: job.Do})
	reserve.expect("haul holds meal", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	game.S1MapJobs(w.m).Set(pawn, job.Record{})
	reserve.expect("haul ended", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	game.S1MapReserve(w.m).ReleaseOwner(pawn)
	reserve.expect("claim released", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})

	var pack inventory.Pack
	pack.Add(item.Stack{Kind: item.Meal, Qty: 3})
	if game.S1SenseOf(w.g).Packs == nil {
		game.S1SenseOf(w.g).Packs = map[entity.EntityID]inventory.Pack{}
	}
	game.S1SenseOf(w.g).Packs[pawn] = pack
	reserve.expect("pack meal", wantRow{entity.EntityID(nativeObsForageReserveID), nativeObsForageReserve, false})
	if want := BehaviorFoodReserve(w.g); want.Nutrition <= 0 {
		t.Fatalf("unexpected reserve %+v", want)
	}

	// Local-marked selector rejects Reserve family as Unknown.
	bad := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{
		Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageReserve,
		Selector: modapi.ObservationForageLocalMarkedSelector(4),
	}}, 1)
	if bad.Unknown[0] != nativeObsForageReserve || len(bad.Rows) != 0 {
		t.Fatalf("local selector accepted reserve: %+v", bad)
	}
}

func TestForageAccessIsAnnouncedAtTickAndFoundAtTheRead(t *testing.T) {
	w := plantYard(t)
	hx, hy := game.S1Home(w.g)
	w.pawn(hx, hy)
	bush := w.spawnPlant("berry_bush", hx+3, hy, plant.DefOf(plant.BerryBush).GrowTicks, nil)
	access := w.scope(modapi.ObservationFacetFoodForage, nativeObsForageAccess)
	w.g.Step(1)
	clear(w.told)

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			game.S1MapGrid(w.m).SetWalkable(hx+3+dx, hy+dy, false)
		}
	}
	w.g.Step(1)
	if w.told[toldKey{modapi.ObservationFacetFoodForage, 0}] != nativeObsForageAccess || len(w.told) != 1 {
		t.Fatalf("told %v", w.told)
	}
	clear(w.told)
	w.g.Step(1)
	if len(w.told) != 0 {
		t.Fatalf("announced again before read: %v", w.told)
	}
	f := access.expect("walls closed", wantRow{bush, nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != false || f[0]["Candidates.HomeReachable"] != false {
		t.Fatalf("%v", f[0])
	}
	w.g.Step(1)
	if len(w.told) != 0 {
		t.Fatalf("announced again after read: %v", w.told)
	}
}

func TestLocalForageReadersHearOfTheWay(t *testing.T) {
	w := plantYard(t)
	hx, hy := game.S1Home(w.g)
	w.pawn(hx, hy)
	bush := w.spawnPlant("berry_bush", hx+3, hy, plant.DefOf(plant.BerryBush).GrowTicks, nil)
	local := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageAccess, Selector: modapi.ObservationForageLocalMarkedSelector(6)})
	w.g.Step(1)
	clear(w.told)
	for _, d := range [][2]int{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {0, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}} {
		game.S1MapGrid(w.m).SetWalkable(hx+3+d[0], hy+d[1], false)
	}
	w.g.Step(1)
	if w.told[toldKey{modapi.ObservationFacetFoodForage, 0}] != nativeObsForageAccess {
		t.Fatalf("told %v", w.told)
	}
	local.expect("walls closed", wantRow{bush, nativeObsForageAccess, false})
}

func TestAnAnimalFlapShutsTheWayToTheForage(t *testing.T) {
	c := newColony(t, 40, 14)
	c.g.ClearPlants(0, 0, 39, 13)
	if !c.g.SetGround(0, 0, 39, 13, "soil", "", "") || !c.g.SetGround(20, 0, 20, 13, "rock", "granite", "") || !c.g.SetGround(20, 6, 20, 6, "soil", "", "") {
		t.Fatal("ground")
	}
	w := watchOver(c, plantGroups()...)
	pawn := w.pawn(6, 6)
	bush := w.spawnPlant("berry_bush", 30, 6, 10, nil)
	access := w.scope(modapi.ObservationFacetFoodForage, nativeObsForageAccess)
	cloth, _ := game.StuffID("cloth")
	w.stack(item.Cloth, 75, 18, 6, nil)
	w.do(command.Command{Kind: command.DesignateBuild, Build: uint8(construction.AnimalFlap), Stuff: cloth, X: 20, Y: 6})
	for range 5000 {
		if len(game.S1MapBldgIDs(w.m)) != 0 {
			break
		}
		w.g.Step(1)
	}
	if len(game.S1MapBldgIDs(w.m)) == 0 {
		t.Fatal("nobody built the flap")
	}
	game.S1MapPositions(w.m).Set(pawn, game.Position{X: 6, Y: 6}) // it may have built it from the other side
	f := access.expect("a flap in the only gap", wantRow{bush, nativeObsForageAccess, false})
	if f[0]["Candidates.Reachable"] != false {
		t.Fatalf("%v", f[0])
	}
}

func TestAWildPlantThatIsSownStaysInSight(t *testing.T) {
	w := plantYard(t)
	bush := w.spawnPlant("berry_bush", 10, 10, 10, nil)
	forage := w.scope(modapi.ObservationFacetFoodForage, nativeObsForageCandMask)
	visible := w.scope(modapi.ObservationFacetVisiblePlants, nativeObsVisibleAll)
	w.editPlant(bush, func(p *plant.Plant) { p.Zone = true })
	f := visible.expect("sown", wantRow{bush, nativeObsVisiblePlantZone, false})
	if f[0]["Sown"] != true {
		t.Fatalf("%v", f[0])
	}
	forage.expect("a crop is no forage", wantRow{bush, nativeObsForageCandMask, true})
}

func TestMoreClaimsThanTheCoreRemembers(t *testing.T) {
	w := plantYard(t)
	worker := w.pawn(8, 8)
	tree := w.spawnPlant("tree", 10, 10, 10, nil)
	wood := w.scope(modapi.ObservationFacetWoodCut, nativeObsWoodMask)
	reserve := game.S1MapReserve(w.m)
	if !reserve.TryEntity(worker, tree) {
		t.Fatal("claim")
	}
	for i := range 300 {
		reserve.TryEntity(worker, entity.EntityID(1_000_000+i))
	}
	wood.expect("an old claim", wantRow{tree, nativeObsWoodDesignation, false})
}

func TestWoodReadersHearOnlyOfTheirTrees(t *testing.T) {
	w := plantYard(t)
	lx, ly := game.S1LandingSpot(w.g)
	grow := plant.DefOf(plant.Tree).GrowTicks
	tree := w.spawnPlant("tree", lx+1, ly, 10, nil)
	berry := w.spawnPlant("berry_bush", lx+2, ly, 10, nil)
	far := w.spawnPlant("tree", 2, 2, grow, nil)
	material := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: []byte{1}})
	local := w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: binary.LittleEndian.AppendUint32([]byte{3}, 8)})
	step := func(what string, id entity.EntityID, edit func(*plant.Plant), inMaterial, inLocal []wantRow) {
		t.Helper()
		w.EndTick(0)
		clear(w.told)
		w.editPlant(id, edit)
		w.EndTick(0)
		want := map[toldKey]modapi.FamilyMask{}
		if len(inMaterial)+len(inLocal) != 0 {
			want[toldKey{modapi.ObservationFacetWoodCut, uint64(id)}] = nativeObsWoodMask
		}
		if !maps.Equal(w.told, want) {
			t.Fatalf("%s: told %v, want %v", what, w.told, want)
		}
		material.expect(what, inMaterial...)
		local.expect(what, inLocal...)
	}
	in, out := []wantRow{{tree, nativeObsWoodMask, false}}, []wantRow{{tree, nativeObsWoodMask, true}}
	step("a berry bush is marked", berry, func(p *plant.Plant) { p.Designated = true }, nil, nil)
	step("a young tree grows", tree, func(p *plant.Plant) { p.Growth = grow / 5 }, nil, nil)
	step("it is marked", tree, func(p *plant.Plant) { p.Cut = true }, in, in)
	step("and unmarked", tree, func(p *plant.Plant) { p.Cut = false }, out, out)
	step("it is grown", tree, func(p *plant.Plant) { p.Growth = grow }, in, in)
	step("a far tree is sown", far, func(p *plant.Plant) { p.Zone = true }, nil, []wantRow{{far, nativeObsWoodMask, false}})
}

func TestARemovedTreeBehindTheFirstPageIsToldAfterTheLast(t *testing.T) {
	w := plantYard(t)
	var trees []entity.EntityID
	for x := 10; x < 14; x++ {
		trees = append(trees, w.spawnPlant("tree", x, 10, plant.DefOf(plant.Tree).GrowTicks, nil))
	}
	read := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: []byte{1}}}
	page := func(from modapi.ChangeBatch, more bool, want ...wantRow) modapi.ChangeBatch {
		t.Helper()
		b := w.e.ChangesSince(0, from.Epoch, from.To, read, 2)
		var got []wantRow
		for _, r := range b.Rows {
			got = append(got, wantRow{entity.EntityID(r.ID), r.Families, r.Tombstone})
		}
		if b.From != from.To || b.More != more || !slices.Equal(got, want) {
			t.Fatalf("page %+v", b)
		}
		return b
	}
	first := page(modapi.ChangeBatch{}, true, wantRow{trees[0], nativeObsWoodMask, false}, wantRow{trees[1], nativeObsWoodMask, false})
	w.g.ClearPlants(11, 10, 11, 10)
	second := page(first, true, wantRow{trees[2], nativeObsWoodMask, false}, wantRow{trees[3], nativeObsWoodMask, false})
	page(second, false, wantRow{trees[1], nativeObsWoodMask, true})
}

func TestInterleavedForageWritesAreOneRowEach(t *testing.T) {
	for name, selector := range map[string][]byte{"all": nil, "local": modapi.ObservationForageLocalMarkedSelector(16)} {
		t.Run(name, func(t *testing.T) {
			w := plantYard(t)
			hx, hy := game.S1Home(w.g)
			w.pawn(hx, hy)
			var ids []entity.EntityID
			for i := range 5 {
				ids = append(ids, w.spawnPlant("berry_bush", hx+2+i, hy+2, plant.DefOf(plant.BerryBush).GrowTicks, nil))
			}
			read := modapi.FacetFamilies{Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageCandMask, Selector: selector}
			s := w.lane(read)
			move := func(p *plant.Plant) { p.Y = hy + 3 }
			mark := func(p *plant.Plant) { p.Designated = true }
			w.editPlant(ids[0], move)
			w.editPlant(ids[1], mark)
			w.editPlant(ids[0], mark)
			w.editPlant(ids[2], move)
			w.editPlant(ids[3], move)
			pos := nativeObsForagePosition | nativeObsForageAccess
			page := func(more bool, want ...wantRow) {
				t.Helper()
				b := w.e.ChangesSince(0, s.at.Epoch, s.at.To, []modapi.FacetFamilies{read}, 2)
				var got []wantRow
				for _, r := range b.Rows {
					got = append(got, wantRow{entity.EntityID(r.ID), r.Families, r.Tombstone})
				}
				if b.From != s.at.To || b.More != more || !slices.Equal(got, want) {
					t.Fatalf("from %d, more %v, rows %+v, want %+v", b.From, b.More, got, want)
				}
				s.at = b
			}
			page(true, wantRow{ids[1], nativeObsForageGrowth, false}, wantRow{ids[0], pos | nativeObsForageGrowth, false})
			w.editPlant(ids[4], func(p *plant.Plant) { move(p); mark(p) })
			page(true, wantRow{ids[2], pos, false}, wantRow{ids[3], pos, false})
			page(false, wantRow{ids[4], pos | nativeObsForageGrowth, false})

			// A field over a wild plant takes it off the forage, without it it is back.
			w.do(command.Command{Kind: command.DesignateGrowZone, X: hx + 2, Y: hy + 3, X2: hx + 2, Y2: hy + 3, Build: uint8(plant.Potato)})
			page(false, wantRow{ids[0], nativeObsForageCandMask, true})
			w.do(command.Command{Kind: command.DeleteZone, Target: uint64(observationGrowZoneID(w.m, hx+2, hy+3))})
			page(false, wantRow{ids[0], nativeObsForageCandMask, false})
		})
	}
}

var (
	nativeObsForageCandMask = plantFamilies[plantForage]
	nativeObsVisibleAll     = plantFamilies[plantVisible]
)

var plantLanes = []modapi.FacetFamilies{
	{Facet: modapi.ObservationFacetFoodForage, Families: modapi.ObservationFamilyMask(modapi.ObservationFacetFoodForage)},
	{Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageCandMask, Selector: modapi.ObservationForageLocalMarkedSelector(12)},
	{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll},
	{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll, Selector: modapi.ObservationCultivationPlantSelector()},
	{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask},
	{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: []byte{1}},
	{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: binary.LittleEndian.AppendUint32([]byte{3}, 16)},
}

func alsoPlants(g *game.Game, r *randx.Rand) {
	m := game.S1CurrentMap(g)
	hx, hy := game.S1Home(g)
	x, y := max(1, min(g.Width()-2, hx+r.IntN(25)-12)), max(1, min(g.Height()-2, hy+r.IntN(25)-12))
	switch r.IntN(12) {
	case 0:
		g.Enqueue(command.Command{Kind: command.DesignateGrowZone, X: x, Y: y, X2: min(g.Width()-2, x+2), Y2: min(g.Height()-2, y+2), Build: uint8([]plant.Species{plant.Rice, plant.Corn, plant.Healroot}[r.IntN(3)])})
	case 1:
		sp := []string{"tree", "berry_bush", "healroot", "rice", "shrub", "cotton"}[r.IntN(6)]
		g.SpawnPlantSpecies(sp, x, y, r.IntN(1+plant.DefOf(plant.Tree).GrowTicks))
	case 2:
		g.FireIncident("crop_blight")
	case 3:
		if ids := game.S1MapPlantIDs(m); len(ids) > 0 {
			id := ids[r.IntN(len(ids))]
			if p, ok := game.S1MapPlants(m).Get(id); ok {
				p.Growth = plant.DefOf(p.Species).GrowTicks
				game.S1MapPlants(m).Set(id, p)
			}
		}
	case 4:
		if pawns := game.S1MapPawnIDs(m); len(pawns) > 0 {
			p := pawns[r.IntN(len(pawns))]
			if r.IntN(2) == 0 {
				g.Enqueue(command.Command{Kind: command.AssignArea, Pawn: uint64(p), Index: command.AreaHome})
			} else {
				g.Enqueue(command.Command{Kind: command.AssignArea, Pawn: uint64(p), Index: command.AreaUnrestricted})
			}
		}
	case 5:
		g.Enqueue(command.Command{Kind: command.DesignateHome, X: x, Y: y, X2: min(g.Width()-2, x+4), Y2: min(g.Height()-2, y+4), Enabled: r.IntN(2) == 0})
	case 6:
		if pawns := game.S1MapPawnIDs(m); len(pawns) > 0 && r.IntN(4) == 0 {
			g.Injure(pawns[r.IntN(len(pawns))], health.MaxHP/3)
		}
	}
}

func TestPlantsFollowsRandomTicks(t *testing.T) {
	followRandomTicks(t, plantGroups, alsoPlants, plantLanes...)
}

func TestPlantsSceneAsOnTheOldCore(t *testing.T) {
	asOnTheOldCore(t, "plants", plantGroups(), nil)
}

// BenchmarkPlantsTick is a tick of a busy colony with many plants without a
// host, with one that nobody asks anything, with the three plant lanes
// following, and with those lanes reading every 60 ticks.
func BenchmarkPlantsTick(b *testing.B) {
	lanes := []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetFoodForage, Families: nativeObsForageCandMask},
		{Facet: modapi.ObservationFacetVisiblePlants, Families: nativeObsVisibleAll, Selector: modapi.ObservationCultivationPlantSelector()},
		{Facet: modapi.ObservationFacetWoodCut, Families: nativeObsWoodMask, Selector: []byte{1}},
	}
	for _, mode := range []string{"no host", "nothing followed", "plants followed", "plants read each 60"} {
		b.Run(mode, func(b *testing.B) {
			g, err := scene.Busy()
			if err != nil {
				b.Fatal(err)
			}
			m := game.S1CurrentMap(g)
			species := []string{"tree", "berry_bush", "rice", "shrub", "pine"}
			for y := 2; y < 118; y += 3 {
				for x := 2; x < 118; x += 3 {
					_, _ = g.SpawnPlantSpecies(species[(x+y)%len(species)], x, y, (x*31+y*17)%plant.DefOf(plant.Tree).GrowTicks)
				}
			}
			var w *watched
			var scopes []*scope
			if mode != "no host" {
				t := &testing.T{}
				w = watchOver(colony{t, g, m}, plantGroups()...)
				if mode != "nothing followed" {
					for _, l := range lanes {
						scopes = append(scopes, w.lane(l))
					}
				}
			}
			g.Step(300)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if mode == "plants read each 60" && i%60 == 0 {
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

// BenchmarkPlantsEndOfTick is what the host does at the end of a tick in which
// many plants grow incrementally and a few are cut-marked or claimed.
func BenchmarkPlantsEndOfTick(b *testing.B) {
	g := game.New(game.Config{Seed: 5, Width: 120, Height: 120})
	g.ClearPlants(0, 0, 119, 119)
	g.SetGround(0, 0, 119, 119, "soil", "", "")
	m := game.S1CurrentMap(g)
	w := watchOver(colony{&testing.T{}, g, m}, plantGroups()...)
	var trees, bushes []entity.EntityID
	for i := range 2000 {
		x, y := 2+i%116, 2+i/116
		if i%2 == 0 {
			id, err := g.SpawnPlantSpecies("tree", x, y, 100)
			if err != nil {
				b.Fatal(err)
			}
			trees = append(trees, id)
		} else {
			id, err := g.SpawnPlantSpecies("berry_bush", x, y, 100)
			if err != nil {
				b.Fatal(err)
			}
			bushes = append(bushes, id)
		}
	}
	w.plantScopes()
	ps, reserve := game.S1MapPlants(m), game.S1MapReserve(m)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		for j := range 200 {
			id := bushes[(i+j)%len(bushes)]
			p, _ := ps.Get(id)
			p.Growth++
			ps.Set(id, p)
		}
		reserve.ReleaseOwner(77)
		reserve.TryEntity(77, trees[i%len(trees)])
		w.e.Announce()
		w.q.Reset()
	}
}
