// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/pawn/skill"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/geology"
	miningrules "rimworld-go/internal/domain/world/mining"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/roof"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

func pathsSaveLoad(t *testing.T, g *game.Game) *game.Game {
	t.Helper()
	var buf bytes.Buffer
	if err := g.Save(&buf, "paths-test"); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := game.Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func pathsHoldAttacker(g *game.Game, attacker, target entity.EntityID, x, y int) {
	m := game.S1CurrentMap(g)
	a, _ := game.S1MapAnimals(m).Get(attacker)
	a.Mode = animal.Attack
	a.Target = target
	a.Manhunter = 10000
	game.S1MapAnimals(m).Set(attacker, a)
	game.S1MapPositions(m).Set(attacker, game.Position{X: x, Y: y})
}

func pathsFreeTime(g *game.Game) {
	var grid schedule.Grid
	for h := range 24 {
		grid[h] = schedule.Anything
	}
	game.S1ApplyInitialSchedule(g, grid)
}

func pathsSleepAnytime(g *game.Game) {
	var grid schedule.Grid
	for h := range 24 {
		grid[h] = schedule.Sleep
	}
	game.S1ApplyInitialSchedule(g, grid)
}

func pathsFindFogBoundary(t *testing.T, g *game.Game) (wall, open, hidden [2]int) {
	t.Helper()
	for y := 2; y < g.Height()-2; y++ {
		for x := 2; x < g.Width()-2; x++ {
			if g.Fogged(x, y) || g.TerrainAt(x, y) != "rock" {
				continue
			}
			var gotOpen, gotDark bool
			var openAt, darkAt [2]int
			for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
				nx, ny := x+d[0], y+d[1]
				if g.Fogged(nx, ny) {
					gotDark, darkAt = true, [2]int{nx, ny}
				} else if g.TerrainAt(nx, ny) != "rock" {
					gotOpen, openAt = true, [2]int{nx, ny}
				}
			}
			if gotOpen && gotDark {
				return [2]int{x, y}, openAt, darkAt
			}
		}
	}
	t.Fatal("no fog boundary found")
	return
}

// Port of native_mining_candidates_test.go: TestNativeMiningCandidatesPhysicalLifecycle.
func TestNativeMiningCandidatesPhysicalLifecycle(t *testing.T) {
	check := func(w *watched) []uint64 {
		t.Helper()
		reads := []modapi.FacetFamilies{{Facet: nativeResourceMiningFacet, Families: nativeResourceMinePosition | nativeResourceMineYield}}
		var want []uint64
		for y := 0; y < w.g.Height(); y++ {
			for x := 0; x < w.g.Width(); x++ {
				if nativeResourceMiningPresent(w.m, x, y) {
					want = append(want, uint64(y*w.g.Width()+x)+1)
				}
			}
		}
		var got []uint64
		var b modapi.ChangeBatch
		for page := 1; ; page++ {
			if page > max(1, (len(want)+6)/7) {
				t.Fatal("nonmembers consumed row budget")
			}
			next := w.e.ChangesSince(0, b.Epoch, b.To, reads, 7)
			if next.From != b.To || len(next.Unknown) != 1 || next.Unknown[0] != 0 || len(next.Rows) > 7 || (next.More && len(next.Rows) != 7) {
				t.Fatalf("physical mining page: %+v", next)
			}
			for _, r := range next.Rows {
				if r.Tombstone || r.Families != reads[0].Families {
					t.Fatalf("wrong Full row: %+v", r)
				}
				got = append(got, r.ID)
			}
			b = next
			if !b.More {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("physical membership got=%d want=%d", len(got), len(want))
		}
		return got
	}

	g := scene.Landed(11, 48)
	w := watchOver(colony{t, g, game.S1CurrentMap(g)}, pathGroups()...)
	check(w)

	wall, _, hidden := pathsFindFogBoundary(t, g)
	// Place a hidden ordinary rock behind the fog wall and a hidden steel ore beside it.
	if !g.SetGround(hidden[0], hidden[1], hidden[0], hidden[1], "rock", "slate", "") {
		t.Fatal("hidden rock setup")
	}
	if !g.Fogged(hidden[0], hidden[1]) {
		t.Fatal("hidden rock was not fogged")
	}
	hiddenID := uint64(hidden[1]*g.Width()+hidden[0]) + 1
	before := check(w)
	if slices.Contains(before, hiddenID) {
		t.Fatal("fogged ordinary rock must not be listed")
	}

	// Open the wall so fog reveals hidden rock; delta must admit hiddenID.
	reads := modapi.FacetFamilies{Facet: nativeResourceMiningFacet, Families: nativeResourceMinePosition | nativeResourceMineYield}
	sc := w.lane(reads)
	if !g.SetGround(wall[0], wall[1], wall[0], wall[1], "soil", "", "") {
		t.Fatal("open wall")
	}
	if g.Fogged(hidden[0], hidden[1]) {
		t.Fatal("wall removal did not reveal hidden rock")
	}
	rows := sc.next(64)
	sawHidden := false
	for _, r := range rows {
		if r.ID == hiddenID && !r.Tombstone {
			sawHidden = true
		}
	}
	if !sawHidden {
		t.Fatalf("revealed rock %d absent in delta: %+v", hiddenID, rows)
	}
	sc.agree("revealed rock")

	want := check(w)
	loaded := pathsSaveLoad(t, g)
	lw := watchOver(colony{t, loaded, game.S1CurrentMap(loaded)}, pathGroups()...)
	if got := check(lw); !slices.Equal(got, want) {
		t.Fatal("save/load lost mining membership")
	}
}

// Port of native_observation_mining_scope_test.go: TestNativeMiningHomeScopeActualMembership.
func TestNativeMiningHomeScopeActualMembership(t *testing.T) {
	w := pathsYard(t, 120, 120)
	hx, hy := game.S1Home(w.g)
	id := func(x, y int) uint64 { return uint64(y*w.g.Width()+x) + 1 }
	localX, localY := hx+20, hy
	remoteX, remoteY := hx+21, hy
	farX, farY := hx+40, hy+40
	for _, p := range [][2]int{{localX, localY}, {remoteX, remoteY}, {farX, farY}} {
		if !w.g.SetGround(p[0], p[1], p[0], p[1], "rock", "slate", "steel") {
			t.Fatal("ore setup", p)
		}
	}
	local, remote, far := id(localX, localY), id(remoteX, remoteY), id(farX, farY)
	mark := func(x, y int, on bool) {
		t.Helper()
		if on {
			w.do(command.Command{Kind: command.DesignateMine, X: x, Y: y, X2: x, Y2: y, Enabled: true})
		} else {
			w.do(command.Command{Kind: command.Undesignate, Order: command.OrderMine, X: x, Y: y})
		}
	}
	mark(farX, farY, true)
	selector := binary.LittleEndian.AppendUint32(nil, 20)
	mask := nativeResourceMinePosition | nativeResourceMineYield | nativeResourceMineAnchor
	reads := []modapi.FacetFamilies{{Facet: nativeResourceMiningFacet, Families: mask, Selector: selector}}

	finish := func(b modapi.ChangeBatch, want ...uint64) modapi.ChangeBatch {
		t.Helper()
		var ids []uint64
		pages := 0
		for {
			pages++
			if b.Unknown[0] != 0 || len(b.Rows) != 1 || b.Rows[0].Tombstone {
				t.Fatalf("wrong actual-member page: %+v", b)
			}
			ids = append(ids, b.Rows[0].ID)
			if !b.More {
				break
			}
			if pages >= len(want) {
				t.Fatal("nonmembers consumed row budget")
			}
			from := b.To
			b = w.e.ChangesSince(0, b.Epoch, from, reads, 1)
			if b.From != from {
				t.Fatal("unexpected continuation restart", b)
			}
		}
		if !slices.Equal(ids, want) || pages != len(want) {
			t.Fatalf("actual scope %v pages=%d want %v", ids, pages, want)
		}
		return b
	}

	first := w.e.ChangesSince(0, 0, 0, reads, 1)
	if !first.More || len(first.Rows) != 1 || first.Rows[0].ID != local {
		t.Fatalf("first page: %+v", first)
	}
	// Repeating a mark cannot restart the in-progress scope.
	mark(farX, farY, true)
	b := finish(first, local, far, nativeResourceAuxID)

	// Local removal sends tombstone.
	if !w.g.SetGround(localX, localY, localX, localY, "soil", "", "") {
		t.Fatal("ore removal")
	}
	delta := w.e.ChangesSince(0, b.Epoch, b.To, reads, 1)
	if delta.From != b.To || delta.More || len(delta.Rows) != 1 || delta.Rows[0].ID != local || !delta.Rows[0].Tombstone {
		t.Fatalf("local deletion lost: %+v", delta)
	}

	// Outside unmarked ore change does not leak into scope.
	if !w.g.SetGround(remoteX, remoteY, remoteX, remoteY, "rock", "slate", "gold") {
		t.Fatal("outside ore write")
	}
	delta = w.e.ChangesSince(0, delta.Epoch, delta.To, reads, 1)
	if delta.More || len(delta.Rows) != 0 {
		t.Fatalf("outside candidate leaked: %+v", delta)
	}

	// Outside mark admits remote via Selection log as a Delta row (no Full restart).
	mark(remoteX, remoteY, true)
	prevTo := delta.To
	delta = w.e.ChangesSince(0, delta.Epoch, prevTo, reads, 1)
	if delta.From != prevTo || delta.More || len(delta.Rows) != 1 || delta.Rows[0].ID != remote || delta.Rows[0].Tombstone {
		t.Fatalf("outside admission: %+v", delta)
	}
	if delta.Rows[0].Families&(1<<63) != 0 {
		t.Fatal("private membership bit was published")
	}

	// Unmarking outside remote emits a tombstone.
	mark(remoteX, remoteY, false)
	delta = w.e.ChangesSince(0, delta.Epoch, delta.To, reads, 1)
	if delta.More || len(delta.Rows) != 1 || delta.Rows[0].ID != remote || !delta.Rows[0].Tombstone {
		t.Fatalf("outside unmark tombstone: %+v", delta)
	}

	// Moving home restarts Full via Binds.
	p := w.pawn(hx, hy)
	if !w.g.BuildNow("bed", "wood", "south", hx+2, hy) {
		t.Fatal("bed")
	}
	for _, bid := range game.S1MapBldgIDs(w.m) {
		if bldg, ok := game.S1MapBldgs(w.m).Get(bid); ok && bldg.X == hx+2 && bldg.Y == hy {
			w.do(command.Command{Kind: command.AssignBedOwner, Target: uint64(bid), Pawn: uint64(p)})
			break
		}
	}
	b = w.e.ChangesSince(0, delta.Epoch, delta.To, reads, 1)
	if b.From != 0 || !b.More {
		t.Fatalf("anchor change did not restart Full: %+v", b)
	}
	finish(b, remote, far, nativeResourceAuxID)
}

// Port of native_observation_mining_scope_test.go: TestNativeMiningScopedDeltaSkipsUnrelatedWriters.
func TestNativeMiningScopedDeltaSkipsUnrelatedWriters(t *testing.T) {
	w := pathsYard(t, 100, 100)
	hx, hy := game.S1Home(w.g)
	put := func(x, y int, ground, stone, ore string) {
		t.Helper()
		if !w.g.SetGround(x, y, x, y, ground, stone, ore) {
			t.Fatal("terrain write", x, y)
		}
	}
	id := func(x, y int) uint64 { return uint64(y*w.g.Width()+x) + 1 }
	mask := nativeResourceMinePosition | nativeResourceMineYield | nativeResourceMineAnchor
	reads := []modapi.FacetFamilies{{Facet: nativeResourceMiningFacet, Families: mask, Selector: binary.LittleEndian.AppendUint32(nil, 20)}}
	put(hx+1, hy, "rock", "slate", "steel")
	put(hx+2, hy, "rock", "slate", "steel")

	first := w.e.ChangesSince(0, 0, 0, reads, 1)
	if !first.More || len(first.Rows) != 1 || first.Rows[0].ID != id(hx+1, hy) {
		t.Fatalf("first actual member: %+v", first)
	}
	far := func(ore string) {
		t.Helper()
		for y := 90; y < 92; y++ {
			for x := 0; x < 100; x++ {
				put(x, y, "rock", "slate", ore)
			}
		}
	}
	far("steel")
	b := w.e.ChangesSince(0, first.Epoch, first.To, reads, 1)
	if b.From != first.To || !b.More || len(b.Rows) != 1 || b.Rows[0].ID != id(hx+2, hy) {
		t.Fatalf("second actual member: %+v", b)
	}
	a := w.e.ChangesSince(0, b.Epoch, b.To, reads, 1)
	if a.From != b.To || a.More || a.Unknown[0] != 0 || len(a.Rows) != 1 || a.Rows[0].ID != nativeResourceAuxID {
		t.Fatalf("outside writes made a completed Full pending: %+v", a)
	}
	far("gold")
	d := w.e.ChangesSince(0, a.Epoch, a.To, reads, 1)
	if d.From != a.To || d.More || d.Unknown[0] != 0 || len(d.Rows) != 0 {
		t.Fatalf("unrelated Delta charged a row: %+v", d)
	}
	far("steel")
	put(hx+1, hy, "soil", "", "")
	far("gold")
	d = w.e.ChangesSince(0, d.Epoch, d.To, reads, 1)
	if d.More || d.Unknown[0] != 0 || len(d.Rows) != 1 || d.Rows[0].ID != id(hx+1, hy) || !d.Rows[0].Tombstone {
		t.Fatalf("selected deletion did not advance past unrelated writes: %+v", d)
	}
	far("steel")
	put(hx+3, hy, "rock", "slate", "steel")
	d = w.e.ChangesSince(0, d.Epoch, d.To, reads, 1)
	if d.More || d.Unknown[0] != 0 || len(d.Rows) != 1 || d.Rows[0].ID != id(hx+3, hy) || d.Rows[0].Tombstone {
		t.Fatalf("selected insertion did not advance past unrelated writes: %+v", d)
	}
}

// Port of native_observation_mining_scope_test.go: TestNativeMiningSiteWriterContinuity.
func TestNativeMiningSiteWriterContinuity(t *testing.T) {
	w := pathsYard(t, 32, 24)
	hx, hy := game.S1Home(w.g)
	rx, ry := hx+4, hy
	if !w.g.SetGround(rx, ry, rx, ry, "rock", "slate", "steel") {
		t.Fatal("terrain fixture")
	}
	pawn := w.pawn(hx, hy+1)
	mask := nativeResourceMineRows | nativeResourceMineAnchor | nativeResourceMineOre
	reads := []modapi.FacetFamilies{{Facet: nativeResourceMiningFacet, Families: mask, Selector: binary.LittleEndian.AppendUint32(nil, 24)}}
	id := uint64(ry*w.g.Width()+rx) + 1
	batch := w.e.ChangesSince(0, 0, 0, reads, 16)
	if batch.More || batch.Unknown[0] != 0 || len(batch.Rows) != 2 {
		t.Fatalf("initial site and aux: %+v", batch)
	}
	next := func(want modapi.FamilyMask) {
		t.Helper()
		b := w.e.ChangesSince(0, batch.Epoch, batch.To, reads, 16)
		if b.From != batch.To || b.More || b.Unknown[0] != 0 {
			t.Fatalf("site continuation %+v", b)
		}
		if want == 0 {
			if len(b.Rows) != 0 {
				t.Fatalf("unchanged site %+v", b)
			}
		} else if len(b.Rows) != 1 || b.Rows[0].ID != id || b.Rows[0].Families != want || b.Rows[0].Tombstone {
			t.Fatalf("wrong site delta %+v", b)
		}
		batch = b
	}
	next(0)
	w.do(command.Command{Kind: command.DesignateMine, X: rx, Y: ry, X2: rx, Y2: ry, Enabled: true})
	next(nativeResourceMineDesignation)
	if !game.S1MapReserve(w.m).TryTile(pawn, rx, ry) {
		t.Fatal("tile reserve refused")
	}
	next(nativeResourceMineDesignation)
	game.S1MapReserve(w.m).ReleaseTile(rx, ry)
	next(nativeResourceMineDesignation)
	game.S1MapGrid(w.m).SetWalkable(rx-1, ry, false)
	b := w.e.ChangesSince(0, batch.Epoch, batch.To, reads, 16)
	if b.More || b.Unknown[0] != 0 || len(b.Rows) != 1 || b.Rows[0].ID != id || b.Rows[0].Families != nativeResourceMineAccess {
		t.Fatalf("grid walkability change should emit site_access delta: %+v", b)
	}
	f := fieldsOf(t, b.Rows[0])
	wantDist := uint64(nativeResourceMineInput(w.g, nil, rx, ry, nativeResourceMineAccess).distance)
	if f["Rows.HomeDistance"] != wantDist {
		t.Fatalf("native distance mismatch got=%v want=%d", f["Rows.HomeDistance"], wantDist)
	}
	batch = b
	next(0)
}

// Related to native_observation_selected_mining_test.go (whose facet 106
// CurrentGroundFacts is wired in wire13a): verifies mining worker eligibility
// and removed-rock projection through BehaviorMiningSitesReadOnly.
func TestNativeMiningWorkerEligibilityAndRemovedRock(t *testing.T) {
	w := pathsYard(t, 32, 32)
	hx, hy := game.S1Home(w.g)
	rx, ry := hx+4, hy+2
	if !w.g.SetGround(rx, ry, rx, ry, "rock", "granite", "") {
		t.Fatal("rock setup")
	}
	p := w.pawn(hx, hy)
	w.do(command.Command{Kind: command.SetWorkPriority, Pawn: uint64(p), Work: command.WorkMine, Count: 1})
	page, ok := BehaviorMiningSitesReadOnly(w.g, []behavior.Cell{{X: rx, Y: ry}})
	if !ok || len(page.Rows) != 1 || !page.Rows[0].RockWall || page.Rows[0].ChunkKind != "granite chunk" || page.Rows[0].HomeDistance < 0 || len(page.Workers) != 1 || page.Workers[0].Pawn != uint64(p) {
		t.Fatalf("mining site or worker missing: %+v", page)
	}
	if !w.g.SetGround(rx, ry, rx, ry, "soil", "", "") {
		t.Fatal("remove rock")
	}
	page, ok = BehaviorMiningSitesReadOnly(w.g, []behavior.Cell{{X: rx, Y: ry}})
	if !ok || len(page.Rows) != 1 || page.Rows[0].RockWall {
		t.Fatalf("removed rock still reported as rock wall: %+v", page)
	}
	// Facet 97 ChangesSince excludes the removed rock cell.
	b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetMiningSites, Families: nativeResourceMinePosition}}, 16)
	if b.Unknown[0] != 0 || len(b.Rows) != 0 {
		t.Fatalf("removed rock still in facet 97 census: %+v", b)
	}
}

// Port of native_mining_yield_cost_test.go: TestNativeMiningYieldWithoutUnusedMoving.
func TestNativeMiningYieldWithoutUnusedMoving(t *testing.T) {
	c := newColony(t, 64, 64)
	if !c.g.SetGround(20, 20, 29, 29, "soil", "", "") {
		t.Fatal("native worker ground")
	}
	for i := range 24 {
		c.pawn(20+i%6, 20+i/6)
	}
	for i, id := range game.S1MapPawnIDs(c.m) {
		if i%3 == 1 {
			c.g.DevLosePart(id, "left arm")
		} else if i%3 == 2 {
			c.g.DevLosePart(id, "left leg")
		}
		b := game.S1ViewBody(c.g, id)
		want := miningrules.Yield(int(game.S1SkillOf(c.g, id, skill.Mining).Level), b.Capacity(body.Manipulation), b.Capacity(body.Sight))
		if got := game.S1MiningYieldPermil(c.g, id); got != want {
			t.Fatalf("pawn %d: yield %d != %d", id, got, want)
		}
	}
	hash := c.g.StateHash()
	rows := nativeResourceMiningWorkers(c.g, behaviorMiningOreYields(c.g))
	for _, row := range rows {
		if row.YieldPermil != game.S1MiningYieldPermil(c.g, entity.EntityID(row.Pawn)) {
			t.Fatalf("worker yield differs: %+v", row)
		}
	}
	if len(rows) != len(game.S1MapPawnIDs(c.m)) || c.g.StateHash() != hash {
		t.Fatal("worker roster differs or read changed state")
	}
}

// Port of native_cold_cover_plane_test.go: TestNative100ColdCoverPlaneExactCost.
func TestNative100ColdCoverPlaneExactCost(t *testing.T) {
	c, _ := maze(t, 3)
	game.S1EnsureRooms(c.g)
	w, h := c.g.Width(), c.g.Height()
	before := c.g.StateHash()
	host := tacticalProbeSourceHost(c.g)
	sight := combat.S1ReadSight(game.S1MapCombat(c.m).Sight)
	want := behavior.NewTacticalCellPlanes(w * h)
	want.RoomWalk = make([]byte, (w*h+7)/8)
	for i := range w * h {
		want.SetCell(i, host.cellGeometryAt(i%w, i/w, sight))
	}
	host.fillFirePlane(want.Fire, w, h)
	got := host.packedCellsShared(w, h)
	if !reflect.DeepEqual(want, got) {
		t.Fatal("cold plane differs from physical geometry")
	}
	if c.g.StateHash() != before {
		t.Fatal("cold observation changed native state")
	}
	restored := pathsSaveLoad(t, c.g)
	if !reflect.DeepEqual(behaviorTacticalCellsShared(restored).Cells, got) {
		t.Fatal("reopened cold cover plane differs")
	}
}

// Port of native_roof_only_plane_test.go: TestNative100RoofOnlyTacticalPlaneProjection.
func TestNative100RoofOnlyTacticalPlaneProjection(t *testing.T) {
	w := pathsYard(t, 48, 48)
	// Room inside chunk 5 (x=16..31, y=16..31 -> cols=3, chunk=1*3+1+1=5).
	const chunk = 5
	cx, cy, cw, _, ok := nativeObservationTacticalChunkRect(w.m, chunk)
	if !ok || cx != 16 || cy != 16 || cw != 16 {
		t.Fatalf("chunk %d at %d,%d width %d", chunk, cx, cy, cw)
	}
	for x := 17; x <= 25; x++ {
		for y := 17; y <= 25; y++ {
			if x == 17 || x == 25 || y == 17 || y == 25 {
				if !w.g.BuildNow("wall", "wood", "south", x, y) {
					t.Fatalf("wall at %d,%d", x, y)
				}
			}
		}
	}
	w.g.Step(1)

	mask := nativeObsTacticalRoof | nativeObsTacticalTerrain | nativeObsTacticalCover | nativeObsTacticalRoom
	read := func(g *game.Game, families modapi.FamilyMask) map[string]any {
		t.Helper()
		hash := g.StateHash()
		fields, ok := observationTacticalGeometryFields(g, game.S1CurrentMap(g), chunk, families)
		if !ok || g.StateHash() != hash {
			t.Fatal("native geometry read not pure")
		}
		return fields
	}
	sc := w.scope(modapi.ObservationFacetTacticalCells, nativeObsTacticalRoof)
	sc.expect("quiet")

	old := read(w.g, mask)
	oldRoof := slices.Clone(old["Cells.Roof"].([]byte))
	w.do(command.Command{Kind: command.DesignateRemoveRoof, X: 18, Y: 18, X2: 18, Y2: 18})
	sc.expect("roof plan changed", wantRow{chunk, nativeObsTacticalRoof, false})

	fields := read(w.g, mask)
	only := read(w.g, nativeObsTacticalRoof)["Cells.Roof"].([]byte)
	raw := fields["Cells.Roof"].([]byte)
	if !slices.Equal(raw, only) || !slices.Equal(oldRoof, old["Cells.Roof"].([]byte)) || slices.Equal(raw, oldRoof) || !reflect.DeepEqual(old["Cells.CoverKind"], fields["Cells.CoverKind"]) || !reflect.DeepEqual(old["Cells.RoomWalk"], fields["Cells.RoomWalk"]) {
		t.Fatal("roof-only geometry or detached old page differs")
	}
	for j, v := range raw {
		if v != byte(game.S1RoofAt(w.g, cx+j%cw, cy+j/cw)) {
			t.Fatalf("roof cell %d: %d", j, v)
		}
	}
	only[0] ^= 255
	if !slices.Equal(raw, read(w.g, nativeObsTacticalRoof)["Cells.Roof"].([]byte)) {
		t.Fatal("public roof alias")
	}
	// Repeating the same roof command is a no-op.
	w.do(command.Command{Kind: command.DesignateRemoveRoof, X: 18, Y: 18, X2: 18, Y2: 18})
	sc.expect("no-op roof write")

	if !w.g.SetGround(17, 17, 17, 17, "rock", "slate", "") {
		t.Fatal("set rock")
	}
	live := read(w.g, mask)
	if !reflect.DeepEqual(live, read(pathsSaveLoad(t, w.g), mask)) {
		t.Fatal("restored native roof geometry differs")
	}
}

// Port of native_cover_read_purity_test.go: TestNativeTacticalCoverReadDoesNotWrite.
func TestNativeTacticalCoverReadDoesNotWrite(t *testing.T) {
	w := pathsYard(t, 24, 20)
	p := w.pawn(5, 10)
	w.g.Arm(p, item.Rifle)
	if _, err := w.g.SpawnAnimal("ridgewolf", 14, 10); err != nil {
		t.Fatal(err)
	}
	tree, err := w.g.SpawnPlantSpecies("tree", 13, 10, plant.DefOf(plant.Tree).GrowTicks)
	if err != nil {
		t.Fatal(err)
	}
	game.S1EnsureRooms(w.g)
	before := w.g.StateHash()
	plantVer := game.S1MapPlants(w.m).Ver()
	bldgVer := game.S1MapBldgs(w.m).Ver()
	stackVer := game.S1MapStacks(w.m).Ver()

	check := func(name string, read func()) {
		t.Helper()
		read()
		if game.S1MapPlants(w.m).Ver() != plantVer || game.S1MapBldgs(w.m).Ver() != bldgVer || game.S1MapStacks(w.m).Ver() != stackVer {
			t.Errorf("%s passive cover read wrote components", name)
		}
		if w.g.StateHash() != before {
			t.Errorf("%s changed saved state", name)
		}
	}
	check("cold tactical cells", func() {
		out := behaviorTacticalCellsShared(w.g)
		if !out.SourceKnown || out.Cells.Cell(10*24+13, 24).CoverKind != uint8(cover.Tree) {
			t.Fatal("actual tree cover missing")
		}
	})
	check("cold sight snapshot", func() {
		snap := coreview.CombatSightSnapshot(game.S1MapCombat(w.m).Sight, w.g.Width(), w.g.Height())
		if snap.CoverAt(13, 10) != cover.Tree {
			t.Fatal("actual tree cover missing")
		}
	})
	check("facet 95 cover read", func() {
		b := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTacticalCells, Families: nativeObsTacticalCover}}, 16)
		if b.Unknown[0] != 0 || len(b.Rows) == 0 {
			t.Fatalf("facet 95 cover read failed: %+v", b)
		}
		plane := fieldsOf(t, b.Rows[0])["Cells.CoverKind"].([]byte)
		if plane[10*16+13] != uint8(cover.Tree) {
			t.Fatalf("facet 95 tree cover missing: %d", plane[10*16+13])
		}
	})

	v, _ := game.S1MapPlants(w.m).Get(tree)
	v.Growth = 0
	game.S1MapPlants(w.m).Set(tree, v)
	out := behaviorTacticalCellsShared(w.g)
	if !out.SourceKnown || out.Cells.Cell(10*24+13, 24).CoverKind != uint8(cover.None) {
		t.Fatal("plant write did not remove cover")
	}
}

// Port of native_combined_local_planes_test.go: TestNative100CombinedLocalPlanesAndSight.
func TestNative100CombinedLocalPlanesAndSight(t *testing.T) {
	w := pathsYard(t, 48, 48)
	for x := 12; x <= 20; x++ {
		for y := 12; y <= 20; y++ {
			if x == 12 || x == 20 || y == 12 || y == 20 {
				if !w.g.BuildNow("wall", "wood", "south", x, y) {
					t.Fatalf("wall %d,%d", x, y)
				}
			}
		}
	}
	w.g.Step(1)
	gw, gh := w.g.Width(), w.g.Height()
	sc := w.scope(modapi.ObservationFacetTacticalCells, nativeObsTacticalBounds|nativeObsTacticalTerrain|nativeObsTacticalRoof|nativeObsTacticalFire|nativeObsTacticalRoom)

	for i := range 12 {
		x, y := 13+i%5, 13+i/5
		if i%2 == 0 {
			w.do(command.Command{Kind: command.DesignateRemoveRoof, X: x, Y: y, X2: x, Y2: y})
		} else {
			w.do(command.Command{Kind: command.DesignateRoof, X: x, Y: y, X2: x, Y2: y})
		}
		fx, fy := 5+i%4, 5+i/4
		w.do(command.Command{Kind: command.DevStartFire, X: fx, Y: fy})
		before := w.g.StateHash()
		sc.next(16)
		sc.agree("combined roof and fire")
		got := behaviorTacticalCellsShared(w.g).Cells
		snap := coreview.CombatSightSnapshot(game.S1MapCombat(w.m).Sight, gw, gh)
		for cell := range gw * gh {
			if got.CoverKind[cell] != uint8(snap.CoverAt(cell%gw, cell/gw)) {
				t.Fatalf("cover mismatch at cell %d", cell)
			}
		}
		if w.g.StateHash() != before {
			t.Fatal("read wrote owner")
		}
		got.Flags[0] ^= 255
		got.Fire[0] = -1
		if reflect.DeepEqual(behaviorTacticalCellsShared(w.g).Cells, got) {
			t.Fatal("public alias")
		}
	}
	if !w.g.SetGround(12, 12, 12, 12, "rock", "slate", "") {
		t.Fatal("rock")
	}
	sc.next(16)
	sc.agree("structure change")
	live := behaviorTacticalCellsShared(w.g).Cells
	if !reflect.DeepEqual(behaviorTacticalCellsShared(pathsSaveLoad(t, w.g)).Cells, live) {
		t.Fatal("reopened planes differ")
	}
}

// Port of behavior_pawn_paths_test.go: TestNativeSelectedPawnPathsAndClearance.
func TestNativeSelectedPawnPathsAndClearance(t *testing.T) {
	w := pathsYard(t, 40, 30)
	ada := w.pawn(15, 15)
	pathsFreeTime(w.g)
	w.g.SetNeeds(ada, needs.Full, needs.Full)
	a, err := w.g.SpawnAnimal("ridgewolf", 22, 15)
	if err != nil {
		t.Fatal(err)
	}
	b, err := w.g.SpawnAnimal("ridgewolf", 15, 22)
	if err != nil {
		t.Fatal(err)
	}
	pathsHoldAttacker(w.g, a, ada, 22, 15)
	pathsHoldAttacker(w.g, b, ada, 15, 22)
	game.S1EnsureRooms(w.g)
	reqs := []behavior.PawnPathRequest{
		{Pawn: uint64(ada), Destination: behavior.Cell{X: 9, Y: 9}},
		{Pawn: uint64(ada), Destination: behavior.Cell{X: 24, Y: 15}},
		{Pawn: uint64(ada), Destination: behavior.Cell{X: 15, Y: 15}},
	}
	before := w.g.StateHash()
	rows, ok := BehaviorPawnPaths(w.g, reqs)
	if !ok || len(rows) != len(reqs) {
		t.Fatal("missing native selected routes")
	}
	dist := func(x, y int) int { return min(weapon.Distance(x, y, 22, 15), weapon.Distance(x, y, 15, 22)) }
	for i, row := range rows {
		d := reqs[i].Destination
		path, found := BehaviorPath(w.g, uint64(ada), d.X, d.Y)
		if !row.Known || !row.Found || !found || !slices.Equal(path, row.Path) || row.From != (behavior.Cell{X: 15, Y: 15}) || row.Destination != d {
			t.Fatalf("original path mismatch: %+v versus %+v", row, path)
		}
		c := row.GuardClearance
		if c == nil || !slices.Contains(c.Foes, uint64(a)) || !slices.Contains(c.Foes, uint64(b)) {
			t.Fatalf("missing considered foes %+v", c)
		}
		here, clear, end := dist(15, 15), max(dist(15, 15), 1), dist(15, 15)
		for _, p := range path {
			end = dist(p.X, p.Y)
			clear = min(clear, end)
		}
		if c.Here != here || c.Path != clear || c.End != end || c.Good != (end >= here && clear >= here-1) {
			t.Fatalf("path clearance mismatch %+v", c)
		}
	}
	if !rows[0].GuardClearance.Good || rows[1].GuardClearance.Good || len(rows[2].Path) != 0 || w.g.StateHash() != before {
		t.Fatalf("safe/unsafe route or purity mismatch %+v", rows)
	}
	if !w.g.SetGround(14, 14, 16, 16, "rock", "granite", "") || !w.g.SetGround(15, 15, 15, 15, "soil", "", "") {
		t.Fatal("enclose")
	}
	rows, ok = BehaviorPawnPaths(w.g, reqs[:1])
	if !ok || !rows[0].Known || rows[0].Found || len(rows[0].Path) != 0 || rows[0].GuardClearance != nil {
		t.Fatalf("known enclosed no-path expected %+v %v", rows, ok)
	}
}

// Port of behavior_pawn_paths_test.go: TestNativeSelectedPawnPathsFogAndUnavailable.
func TestNativeSelectedPawnPathsFogAndUnavailable(t *testing.T) {
	g := scene.Landed(11, 48)
	_, open, hidden := pathsFindFogBoundary(t, g)
	id, err := g.SpawnNamedPawn(open[0], open[1], "Ada")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []behavior.PawnPathRequest{
		{Pawn: uint64(id), Destination: behavior.Cell{X: hidden[0], Y: hidden[1]}},
		{Pawn: 999999, Destination: behavior.Cell{X: open[0], Y: open[1]}},
	} {
		rows, ok := BehaviorPawnPaths(g, []behavior.PawnPathRequest{r})
		if !ok || len(rows) != 1 || rows[0].Known || rows[0].Found || rows[0].Pawn != r.Pawn || rows[0].Destination != r.Destination || len(rows[0].Path) != 0 || rows[0].GuardClearance != nil {
			t.Fatalf("unknown route must echo identity without values: %+v", rows)
		}
	}
	if _, ok := BehaviorPawnPaths(g, []behavior.PawnPathRequest{{Pawn: uint64(id), Destination: behavior.Cell{X: -1, Y: open[1]}}}); ok {
		t.Fatal("invalid coordinates accepted")
	}
}

// Port of behavior_pawn_paths_test.go: TestNativeProspectivePawnPathsBeforeGuardRecognition.
func TestNativeProspectivePawnPathsBeforeGuardRecognition(t *testing.T) {
	w := pathsYard(t, 64, 48)
	id := w.pawn(20, 20)
	pathsFreeTime(w.g)
	w.g.SetNeeds(id, needs.Full, needs.Full)
	a, err := w.g.SpawnAnimal("ridgewolf", 37, 20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := w.g.SpawnAnimal("ridgewolf", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	pathsHoldAttacker(w.g, a, id, 37, 20)
	pathsHoldAttacker(w.g, b, id, 1, 20)
	game.S1EnsureRooms(w.g)
	reqs := []behavior.PawnPathRequest{
		{Pawn: uint64(id), Destination: behavior.Cell{X: 20, Y: 10}},
		{Pawn: uint64(id), Destination: behavior.Cell{X: 3, Y: 20}},
	}
	before := w.g.StateHash()
	legacy, ok := BehaviorPawnPaths(w.g, reqs)
	if !ok || len(legacy) != 2 {
		t.Fatal("ordinary routes unavailable")
	}
	rows, ok := BehaviorProspectivePawnPaths(w.g, reqs, 18)
	if !ok || len(rows) != 2 {
		t.Fatal("prospective rows unavailable")
	}
	for i, r := range rows {
		if !r.Known || !r.Found || r.GuardClearance != nil || legacy[i].GuardClearance != nil ||
			legacy[i].ProspectiveReach != 0 || legacy[i].ProspectiveClearance != nil ||
			r.ProspectiveReach != 18 || !slices.Equal(r.Path, legacy[i].Path) {
			t.Fatalf("ordinary path/guard changed %+v / %+v", r, legacy[i])
		}
		c := r.ProspectiveClearance
		if c == nil || c.Threat != uint64(a) || !slices.Equal(c.Foes, []uint64{uint64(a), uint64(b)}) {
			t.Fatalf("missing early/route-adjacent threats %+v", c)
		}
	}
	if !rows[0].ProspectiveClearance.Good || rows[1].ProspectiveClearance.Good {
		t.Fatal("route-adjacent foe did not invalidate approach")
	}
	short, ok := BehaviorProspectivePawnPaths(w.g, reqs, 16)
	if !ok || short[0].ProspectiveClearance != nil || short[1].ProspectiveClearance != nil {
		t.Fatal("primary beyond requested radius disclosed")
	}
	unknown, ok := BehaviorProspectivePawnPaths(w.g, []behavior.PawnPathRequest{{Pawn: 999999, Destination: reqs[0].Destination}}, 18)
	if !ok || unknown[0].Known || unknown[0].Found || unknown[0].ProspectiveReach != 18 || unknown[0].ProspectiveClearance != nil {
		t.Fatal("unknown source fabricated")
	}
	if w.g.StateHash() != before {
		t.Fatal("prospective reads changed native state")
	}
}

// Port of behavior_pawn_paths_test.go: TestNativeObservationDirtyRoomPathPhysicalParity.
func TestNativeObservationDirtyRoomPathPhysicalParity(t *testing.T) {
	w := pathsYard(t, 64, 48)
	id := w.pawn(15, 15)
	pathsFreeTime(w.g)
	w.g.SetNeeds(id, needs.Full, needs.Full)
	wolf, err := w.g.SpawnAnimal("ridgewolf", 22, 15)
	if err != nil {
		t.Fatal(err)
	}
	pathsHoldAttacker(w.g, wolf, id, 22, 15)
	game.S1EnsureRooms(w.g)
	for y := 6; y <= 10; y++ {
		for x := 6; x <= 10; x++ {
			if x != 6 && x != 10 && y != 6 && y != 10 {
				continue
			}
			kind := "wall"
			if x == 8 && y == 10 {
				kind = "door"
			}
			if !w.g.BuildNow(kind, "wood", "south", x, y) {
				t.Fatalf("build %s at %d,%d", kind, x, y)
			}
		}
	}
	if !game.S1MapRoomDirty(w.m) {
		t.Fatal("expected dirty room rebuild")
	}
	requests := []behavior.PawnPathRequest{
		{Pawn: uint64(id), Destination: behavior.Cell{X: 8, Y: 8}},
		{Pawn: uint64(id), Destination: behavior.Cell{X: 6, Y: 6}},
		{Pawn: uint64(id), Destination: behavior.Cell{X: 24, Y: 15}},
		{Pawn: ^uint64(0), Destination: behavior.Cell{X: 15, Y: 15}},
	}
	before := w.g.StateHash()
	roofs := slices.Clone(game.S1MapRoofs(w.m))
	roomGrid := slices.Clone(game.S1MapRoomGrid(w.m))
	for _, reach := range []int{0, 18} {
		var expected []behavior.PawnPathWitness
		game.S1ReadRooms(w.g, func() {
			expected, _ = behaviorPawnPaths(w.g, requests, reach, false, true, true)
		})
		actual, ok := behaviorPawnPaths(w.g, requests, reach, false, true, true)
		if !ok || !reflect.DeepEqual(expected, actual) {
			t.Fatalf("cold room and clearance mismatch at reach %d: %v / %v", reach, actual, expected)
		}
		if !game.S1MapRoomDirty(w.m) || !slices.Equal(game.S1MapRoofs(w.m), roofs) || !slices.Equal(roomGrid, game.S1MapRoomGrid(w.m)) || w.g.StateHash() != before {
			t.Fatal("read consumed room mutation")
		}
		if actual[0].DestinationRoom < 0 || !actual[0].DestinationRoomWalkable || actual[1].DestinationRoom >= 0 || actual[2].DestinationRoom >= 0 || actual[3].Known {
			t.Fatalf("missing indoor/wall/outdoor/unknown fixture: %+v", actual)
		}
	}
}

// Port of behavior_pawn_paths_selected_test.go: TestNativeTimedPathLocalMentalThreat.
func TestNativeTimedPathLocalMentalThreat(t *testing.T) {
	w := pathsYard(t, 40, 30)
	ada := w.pawn(15, 15)
	bo := w.pawn(16, 15)
	w.g.SetNeeds(ada, needs.Full, needs.Full)
	w.g.SetNeeds(bo, needs.Full, needs.Full)
	pathsFreeTime(w.g)
	game.S1EnsureRooms(w.g)
	w.g.ForceBreak(ada, mentalbreak.MurderousRage)
	if !localMentalThreat(w.g, ada) || game.S1Mind(w.g).Target(ada) != bo {
		t.Fatal("local mental threat missing")
	}
	before := w.g.StateHash()
	req := []behavior.PawnPathRequest{{Pawn: uint64(bo), Destination: behavior.Cell{X: 24, Y: 15}}}
	// Per meaning.md, combat.Guard.NearestThreat no longer counts hostile
	// residents as Guard foes, while ProspectivePawnPaths (reach > 0) still
	// includes localMentalThreat in ProspectiveClearance.
	rows, ok := BehaviorProspectivePawnPaths(w.g, req, 18)
	if !ok || len(rows) != 1 || !rows[0].Found || rows[0].ProspectiveClearance == nil {
		t.Fatalf("prospective clearance missing: %+v", rows)
	}
	if rows[0].ProspectiveClearance.Threat != uint64(ada) || !slices.Equal(rows[0].ProspectiveClearance.Foes, []uint64{uint64(ada)}) {
		t.Fatalf("mental threat not in prospective clearance: %+v", rows[0].ProspectiveClearance)
	}
	old, ok := BehaviorPawnPaths(w.g, req)
	if !ok || len(old) != 1 || old[0].GuardClearance != nil || !slices.Equal(old[0].Path, rows[0].Path) {
		t.Fatalf("ordinary route semantics changed: %+v", old)
	}
	if w.g.StateHash() != before {
		t.Fatal("selected read invalidated saved state")
	}
}

// Port of behavior_pawn_opinions_test.go: TestNativeSelectedPawnOpinionRows & Fog.
func TestNativeSelectedPawnOpinionRowsAndFog(t *testing.T) {
	w := pathsYard(t, 24, 20)
	a := w.pawn(6, 6)
	b := w.pawn(7, 6)
	if !w.g.DevAddOpinionMemory(a, b, "insulted") || !w.g.DevSetPair(a, b, "lover") {
		t.Fatal("social setup")
	}
	pairs := []behavior.PawnOpinionPair{{Pawn: uint64(a), Other: uint64(b)}, {Pawn: uint64(b), Other: uint64(a)}}
	hash := w.g.StateHash()
	rows, ok := BehaviorPawnOpinions(w.g, pairs)
	if !ok || len(rows) != 2 {
		t.Fatal("pair unavailable")
	}
	if rows[0].Opinion.Opinion == rows[1].Opinion.Opinion || rows[0].Opinion.OtherOpinion != rows[1].Opinion.Opinion || rows[0].Opinion.Pair == "" {
		t.Fatalf("directional opinion and relationship missing: %+v", rows)
	}
	if w.g.StateHash() != hash {
		t.Fatal("opinion read modified state")
	}
	w.g.DevAddOpinionMemory(a, b, "insulted")
	next, ok := BehaviorPawnOpinions(w.g, pairs)
	if !ok || next[0].Opinion.Opinion == rows[0].Opinion.Opinion {
		t.Fatal("opinion change not observed")
	}
	for _, pair := range []behavior.PawnOpinionPair{
		{Pawn: uint64(a), Other: uint64(a)}, {Pawn: 0, Other: uint64(b)}, {Pawn: uint64(a), Other: 999999},
	} {
		if got, ok := BehaviorPawnOpinions(w.g, append(append([]behavior.PawnOpinionPair(nil), pairs...), pair)); ok || got != nil {
			t.Fatal("invalid pair accepted")
		}
	}
	v, _ := game.S1Vital(w.g).Get(b)
	v.Status = health.Dead
	game.S1Vital(w.g).Set(b, v)
	if _, ok := BehaviorPawnOpinions(w.g, pairs); ok {
		t.Fatal("dead resident accepted")
	}

	// Fog exclusion and reveal.
	fg := scene.Landed(11, 48)
	wall, open, hidden := pathsFindFogBoundary(t, fg)
	if !fg.SetGround(hidden[0], hidden[1], hidden[0], hidden[1], "soil", "", "") {
		t.Fatal("hidden soil")
	}
	if !fg.Fogged(hidden[0], hidden[1]) {
		t.Fatal("hidden cell not fogged")
	}
	vis, err := fg.SpawnNamedPawn(open[0], open[1], "Visible")
	if err != nil {
		t.Fatal(err)
	}
	hid, err := fg.SpawnNamedPawn(hidden[0], hidden[1], "Hidden")
	if err != nil {
		t.Fatal(err)
	}
	fpairs := []behavior.PawnOpinionPair{{Pawn: uint64(vis), Other: uint64(hid)}}
	if _, ok := BehaviorPawnOpinions(fg, fpairs); ok {
		t.Fatal("hidden endpoint leaked opinion")
	}
	if !fg.SetGround(wall[0], wall[1], wall[0], wall[1], "soil", "", "") || fg.Fogged(hidden[0], hidden[1]) {
		t.Fatal("reveal failed")
	}
	if got, ok := BehaviorPawnOpinions(fg, fpairs); !ok || len(got) != 1 {
		t.Fatal("revealed endpoint unavailable")
	}
}

// Port of behavior_exit_access_test.go: TestNativeExitAccessAndApprovedPhysicalRestoration.
func TestNativeExitAccessAndApprovedPhysicalRestoration(t *testing.T) {
	w := pathsYard(t, 32, 24)
	if !w.g.SetGround(15, 0, 15, 23, "rock", "granite", "") || !w.g.SetGround(15, 10, 15, 10, "soil", "", "") {
		t.Fatal("divider")
	}
	if !w.g.BuildNow("wall", "wood", "south", 15, 10) {
		t.Fatal("wall")
	}
	var wall entity.EntityID
	for _, bid := range game.S1MapBldgIDs(w.m) {
		if b, ok := game.S1MapBldgs(w.m).Get(bid); ok && b.X == 15 && b.Y == 10 {
			wall = bid
			break
		}
	}
	if wall == 0 {
		t.Fatal("missing wall")
	}
	a := w.pawn(10, 10)
	b := w.pawn(20, 10)
	w.g.SetNeeds(a, needs.Full, needs.Full)
	w.g.SetNeeds(b, needs.Full, needs.Full)
	w.g.SetWork(b, work.Construct, true)
	w.do(command.Command{Kind: command.SetWorkPriority, Pawn: uint64(b), Work: command.WorkConstruct, Count: 1})
	game.S1EnsureRooms(w.g)

	req := behavior.PawnPathRequest{Pawn: uint64(a), Destination: behavior.Cell{X: 20, Y: 12}}
	read := func(ids ...uint64) behavior.ExitAccessWitness {
		t.Helper()
		before := w.g.StateHash()
		rows, ok := BehaviorExitAccess(w.g, behavior.ExitAccessSelection{Requests: []behavior.PawnPathRequest{req}, BlockIDs: ids})
		if !ok || len(rows) != 1 || w.g.StateHash() != before {
			t.Fatalf("read missing or mutated state: %+v", rows)
		}
		return rows[0]
	}
	blocked := read()
	if !blocked.Known || !blocked.InArea || blocked.PathFound || blocked.Reachable || !blocked.ObstructionKnown || blocked.ObstructionFound {
		t.Fatalf("sealed route: %+v", blocked)
	}
	missing := read(9999999)
	if !missing.Known || missing.ObstructionKnown {
		t.Fatalf("missing selected block: %+v", missing)
	}
	ew := read(uint64(wall))
	if !ew.ObstructionKnown || !ew.ObstructionFound || len(ew.Obstacles) != 1 || ew.Obstacles[0].Block.ID != uint64(wall) || len(ew.Obstacles[0].Builders) == 0 || ew.Obstacles[0].Marked {
		t.Fatalf("actual obstruction mismatch: %+v", ew)
	}
	w.do(command.Command{Kind: command.DesignateDeconstruct, X: 15, Y: 10, X2: 15, Y2: 10, Mode: 1, Layer: uint8(construction.LayerObject)})
	if mark := read(uint64(wall)); !mark.Obstacles[0].Marked {
		t.Fatalf("deconstruct mark not observed: %+v", mark)
	}
	for range 2500 {
		if _, ok := game.S1MapBldgs(w.m).Get(wall); !ok {
			break
		}
		w.g.Step(1)
	}
	if _, ok := game.S1MapBldgs(w.m).Get(wall); ok {
		t.Fatal("worker never completed approved deconstruction")
	}
	restored := read()
	if !restored.Known || !restored.PathFound || !restored.Reachable || restored.ObstructionFound {
		t.Fatalf("physical access not restored: %+v", restored)
	}
	h := pathsSaveLoad(t, w.g)
	if !reflect.DeepEqual(w.g.Snapshot(), h.Snapshot()) || w.g.Tick() != h.Tick() {
		t.Fatal("save/load snapshot or tick differs")
	}
	rows, ok := BehaviorExitAccess(h, behavior.ExitAccessSelection{Requests: []behavior.PawnPathRequest{req}})
	if !ok || !reflect.DeepEqual(rows[0], restored) {
		t.Fatalf("restore differs: %+v", rows)
	}
}

// Port of behavior_exit_alternative_test.go: TestNativeSealedAccessUsesReachableBedAndFood.
func TestNativeSealedAccessUsesReachableBedAndFood(t *testing.T) {
	w := pathsYard(t, 32, 24)
	if !w.g.SetGround(15, 0, 15, 23, "rock", "granite", "") || !w.g.SetGround(15, 10, 15, 10, "soil", "", "") {
		t.Fatal("divider")
	}
	if !w.g.BuildNow("wall", "wood", "south", 15, 10) {
		t.Fatal("wall")
	}
	if !w.g.BuildNow("bed", "wood", "south", 20, 12) || !w.g.BuildNow("bed", "wood", "south", 21, 12) || !w.g.BuildNow("bed", "wood", "south", 9, 12) {
		t.Fatal("beds")
	}
	var wall, original, other, alternate entity.EntityID
	for _, bid := range game.S1MapBldgIDs(w.m) {
		b, ok := game.S1MapBldgs(w.m).Get(bid)
		if !ok {
			continue
		}
		switch [2]int{b.X, b.Y} {
		case [2]int{15, 10}:
			wall = bid
		case [2]int{20, 12}:
			original = bid
		case [2]int{21, 12}:
			other = bid
		case [2]int{9, 12}:
			alternate = bid
		}
	}
	a := w.pawn(10, 10)
	b := w.pawn(20, 10)
	w.g.SetNeeds(a, needs.Full, needs.Full)
	w.g.SetNeeds(b, needs.Full, needs.Full)
	pathsSleepAnytime(w.g)
	w.do(command.Command{Kind: command.AssignBedOwner, Target: uint64(original), Pawn: uint64(a)})
	w.do(command.Command{Kind: command.AssignBedOwner, Target: uint64(other), Pawn: uint64(b)})
	near := w.stack(item.Meal, 5, 10, 12, nil)
	far := w.stack(item.Meal, 5, 20, 14, nil)
	game.S1EnsureRooms(w.g)

	reqs := []behavior.PawnPathRequest{
		{Pawn: uint64(a), Destination: behavior.Cell{X: 20, Y: 12}},
		{Pawn: uint64(a), Destination: behavior.Cell{X: 9, Y: 12}},
		{Pawn: uint64(a), Destination: behavior.Cell{X: 10, Y: 12}},
		{Pawn: uint64(a), Destination: behavior.Cell{X: 20, Y: 14}},
	}
	read := func() []behavior.ExitAccessWitness {
		t.Helper()
		before := w.g.StateHash()
		rows, ok := BehaviorExitAccess(w.g, behavior.ExitAccessSelection{BlockIDs: []uint64{uint64(wall)}, Requests: reqs})
		if !ok || len(rows) != 4 || before != w.g.StateHash() {
			t.Fatalf("exit witness missing or mutated state: %+v", rows)
		}
		return rows
	}
	rows := read()
	if !rows[0].Known || rows[0].Reachable || rows[0].PathFound || !rows[0].ObstructionFound || !rows[1].Known || !rows[1].Reachable || !rows[1].PathFound || !rows[2].Known || !rows[2].Reachable || !rows[2].PathFound || !rows[3].Known || rows[3].Reachable || rows[3].PathFound {
		t.Fatalf("unexpected current access: %+v", rows)
	}
	// On core/s1, rest.Beds.SleepIn tries the owned bed first without pre-checking
	// reachability, releases it on path failure, and sleeps in place on that cycle;
	// eating wakes the pawn and the next rest claims the reachable alternate bed.
	w.g.SetNeeds(a, needs.Full, needs.CriticalRest-500)
	released := false
	for range 2500 {
		w.g.Step(1)
		oldB, _ := game.S1MapBldgs(w.m).Get(original)
		j, _ := game.S1MapJobs(w.m).Get(a)
		if construction.BedSlot(oldB, uint64(a)) < 0 && j.Kind == job.Sleep && j.State == job.Do {
			released = true
			break
		}
	}
	if !released {
		t.Fatal("resident never released unreachable bed and rested")
	}
	w.g.SetNeeds(a, needs.CriticalHunger-500, needs.Full)
	ate := false
	for range 2500 {
		w.g.Step(1)
		n, _ := game.S1Need(w.g).Get(a)
		st, present := game.S1MapStacks(w.m).Get(near)
		if (!present || st.Qty < 5) && n.Hunger > needs.CriticalHunger {
			ate = true
			break
		}
	}
	if !ate {
		t.Fatal("resident never ate reachable food")
	}
	w.g.SetNeeds(a, needs.Full, needs.CriticalRest-500)
	rested := false
	for range 2500 {
		w.g.Step(1)
		n, _ := game.S1Need(w.g).Get(a)
		j, _ := game.S1MapJobs(w.m).Get(a)
		if game.S1SleptAt(w.g)[a] == alternate && j.Kind == job.Sleep && j.State == job.Do && n.Rest > needs.CriticalRest {
			rested = true
			break
		}
	}
	if !rested {
		n, _ := game.S1Need(w.g).Get(a)
		j, _ := game.S1MapJobs(w.m).Get(a)
		t.Fatalf("resident never slept and recovered in reachable bed: need=%+v job=%+v sleptAt=%d alt=%d orig=%d", n, j, game.S1SleptAt(w.g)[a], alternate, original)
	}
	oldB, _ := game.S1MapBldgs(w.m).Get(original)
	gotB, _ := game.S1MapBldgs(w.m).Get(alternate)
	occB, _ := game.S1MapBldgs(w.m).Get(other)
	if construction.BedSlot(oldB, uint64(a)) >= 0 || construction.BedSlot(gotB, uint64(a)) < 0 || construction.BedSlot(occB, uint64(b)) < 0 {
		t.Fatalf("bed ownership lost: %+v %+v %+v", oldB, gotB, occB)
	}
	if st, ok := game.S1MapStacks(w.m).Get(far); !ok || st.Qty != 5 {
		t.Fatalf("unreachable reserve consumed %+v", st)
	}
	if j, ok := game.S1MapJobs(w.m).Get(a); ok && j.Kind == job.Deconstruct {
		t.Fatalf("unexpected demolition job %+v", j)
	}
	if wb, ok := game.S1MapBldgs(w.m).Get(wall); !ok || wb.Deconstruct {
		t.Fatalf("wall removed or marked without approval: %+v", wb)
	}
	rows = read()
	if rows[0].Reachable || rows[0].PathFound || rows[3].Reachable || rows[3].PathFound {
		t.Fatal("blocked route incorrectly reported restored")
	}
	h := pathsSaveLoad(t, w.g)
	if !reflect.DeepEqual(w.g.Snapshot(), h.Snapshot()) || w.g.Tick() != h.Tick() {
		t.Fatal("save/load snapshot or tick differs")
	}
	if wb, ok := game.S1MapBldgs(game.S1CurrentMap(h)).Get(wall); !ok || wb.Deconstruct {
		t.Fatalf("wall did not survive restore: %+v", wb)
	}
}

var _ = roof.Supported
var _ = geology.Granite
