// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
)

// The host keeps its own version of some of the core's rules, because it needs
// them for the whole map at once, or because the core has no function for them.
// The tests of this file hold each against the core on random scenes.

// maze is a map with walls, doors, cover and people on random cells.
func maze(t *testing.T, seed uint64) (colony, *rand.Rand) {
	c, r := openGrass(t, 34, 26), rand.New(rand.NewPCG(seed, 1))
	for range 170 {
		x, y := r.IntN(34), r.IntN(26)
		switch r.IntN(8) {
		case 0:
			c.g.BuildNow("door", "wood", "south", x, y)
		case 1:
			c.g.BuildNow("sandbags", "wood", "south", x, y)
		case 2:
			c.stack(item.GraniteChunk, 1, x, y, nil)
		case 3:
			c.g.SpawnPlant(x, y)
		case 4:
			c.g.SpawnCrop("corn", x, y, r.IntN(100))
		default:
			c.g.BuildNow("wall", "wood", "south", x, y)
		}
	}
	for n := 0; n < 5; {
		if x, y := r.IntN(34), r.IntN(26); game.S1MapGrid(c.m).Walkable(x, y) {
			c.pawn(x, y)
			n++
		}
	}
	for i := range 2 {
		c.do(command.Command{Kind: command.CreateArea})
		x, y := r.IntN(20), r.IntN(14)
		c.do(command.Command{Kind: command.PaintArea, Index: i + 1, X: x, Y: y, X2: x + 12, Y2: y + 10, Enabled: true})
		c.do(command.Command{Kind: command.AssignArea, Pawn: uint64(game.S1MapPawnIDs(c.m)[i]), Index: i + 1})
	}
	c.do(command.Command{Kind: command.AssignArea, Pawn: uint64(game.S1MapPawnIDs(c.m)[2]), Index: command.AreaHome})
	return c, r
}

func (c colony) cells(visit func(i, x, y int)) {
	w, h := c.g.Width(), c.g.Height()
	for i := range w * h {
		visit(i, i%w, i/w)
	}
}

func TestAccessMasksAgreeWithTheCore(t *testing.T) {
	for seed := range uint64(12) {
		c, _ := maze(t, seed)
		page := tacticalAccessMasks(c.g, true, true, nil, false, nil, nil)
		if len(page.Pawns) != 5 {
			t.Fatalf("%d people", len(page.Pawns))
		}
		grid := game.S1MapGrid(c.m)
		for _, p := range page.Pawns {
			id := entity.EntityID(p.Pawn)
			ref := game.S1RestrictedRef(c.g, id)
			c.cells(func(i, x, y int) {
				spot := false
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						spot = spot || grid.Walkable(x+dx, y+dy) && game.S1Reachable(c.g, id, x+dx, y+dy)
					}
				}
				for _, m := range []struct {
					name string
					mask uint32
					want bool
				}{
					{"area", p.Area, game.S1InArea(c.g, id, x, y)},
					{"reach", p.Reachable, game.S1Reachable(c.g, id, x, y)},
					{"work area", p.WorkAllowed, ref == 0 || game.S1RefAllows(c.g, ref, x, y)},
					{"work spot", p.WorkSpotReachable, spot},
				} {
					if got := page.Masks[m.mask][i/8]>>(i%8)&1 != 0; got != m.want {
						t.Fatalf("seed %d, %s of %d at %d, %d: %v, the core %v", seed, m.name, id, x, y, got, m.want)
					}
				}
			})
		}
	}
}

func TestForageReachAgreesWithTheCore(t *testing.T) {
	for seed := range uint64(12) {
		c, _ := maze(t, seed)
		index := forageReachability(c.g)
		c.cells(func(_, x, y int) {
			var want []uint64
			for _, id := range game.S1MapPawnIDs(c.m) {
				if game.S1Reachable(c.g, id, x, y) {
					want = append(want, uint64(id))
				}
			}
			if got := index.ReachablePawns(x, y, nil); !slices.Equal(got, want) {
				t.Fatalf("seed %d at %d, %d: %v, the core %v", seed, x, y, got, want)
			}
		})
	}
}

func TestSightOfTheWholeMapAgreesWithTheCore(t *testing.T) {
	for seed := range uint64(12) {
		c, r := maze(t, seed)
		w, h := c.g.Width(), c.g.Height()
		sight := game.S1MapCombat(c.m).Sight
		snap := coreview.CombatSightSnapshot(sight, w, h)
		plane := make([]byte, w*h)
		coreview.SightFillCoverKinds(sight, w, h, plane)
		cells := tacticalAccessSourceHost(c.g).packedCellsShared(w, h)
		one := make([]cover.Kind, w*h)
		c.cells(func(i, x, y int) { one[i] = game.S1CoverAt(c.g, x, y) })
		seen := map[cover.Kind]bool{}
		c.cells(func(i, x, y int) { // from here the core looks for itself
			want := sight.CoverAt(x, y)
			seen[want] = true
			if snap.CoverAt(x, y) != want || cover.Kind(plane[i]) != want || cover.Kind(cells.CoverKind[i]) != want || one[i] != want {
				t.Fatalf("seed %d, cover at %d, %d: %v %d %d %v, the core %v", seed, x, y, snap.CoverAt(x, y), plane[i], cells.CoverKind[i], one[i], want)
			}
		})
		if len(seen) < 4 {
			t.Fatalf("only %v on the map", seen)
		}
		for range 6000 {
			ax, ay, bx, by := r.IntN(w), r.IntN(h), r.IntN(w), r.IntN(h)
			if got, want := snap.Line(ax, ay, bx, by), sight.Line(ax, ay, bx, by); got != want {
				t.Fatalf("seed %d, line %d, %d to %d, %d: %v, the core %v", seed, ax, ay, bx, by, got, want)
			}
			if got, want := snap.Cover(ax, ay, bx, by), sight.Cover(ax, ay, bx, by); got != want {
				t.Fatalf("seed %d, cover from %d, %d on %d, %d: %d, the core %d", seed, ax, ay, bx, by, got, want)
			}
		}
	}
}

func TestFilterNamesAreTheCoresNames(t *testing.T) {
	c, r := openGrass(t, 16, 12), rand.New(rand.NewPCG(1, 2))
	book := game.S1SkillStateContent(game.S1Sk(c.g)).Items
	names := coreview.NewFilterNames(book)
	var kinds []item.Kind
	for _, cat := range zone.S1CategoriesIn(book) {
		kinds = append(kinds, zone.S1CategoryKinds(&cat)...)
	}
	for range 400 {
		var f zone.Filter
		share := r.IntN(101)
		for _, cat := range zone.S1CategoriesIn(book) {
			whole := r.IntN(3) == 0
			for _, k := range zone.S1CategoryKinds(&cat) {
				if whole || r.IntN(100) < share {
					f = f.Or(zone.S1FilterOf(k))
				}
			}
		}
		if got, want := names.Names(f), f.NamesIn(book); !slices.Equal(got, want) {
			t.Fatalf("%v, the core %v", got, want)
		}
	}
	if len(kinds) == 0 {
		t.Fatal("no kinds")
	}
}

func TestStorageRoomAgreesWithTheCore(t *testing.T) {
	kinds := []item.Kind{item.Wood, item.Steel, item.Meal, item.Cloth}
	for seed := range uint64(8) {
		c, r := openGrass(t, 32, 24), rand.New(rand.NewPCG(seed, 3))
		c.do(command.Command{Kind: command.DesignateStockpile, X: 10, Y: 4, X2: 15, Y2: 7})
		c.build("shelf", "wood", 20, 10)
		c.build("shelf", "wood", 24, 10)
		for range 25 {
			x, y := 10+r.IntN(6), 4+r.IntN(4)
			if r.IntN(3) == 0 {
				x, y = 20+4*r.IntN(2), 10
			}
			c.stack(kinds[r.IntN(4)], 1+r.IntN(60), x, y, nil)
		}
		for _, k := range kinds {
			facts, ok := BehaviorStorageForKind(c.g, 0, k.String())
			if !ok || len(facts.Cells) == 0 {
				t.Fatalf("no storage for %v", k)
			}
			for _, cell := range facts.Cells {
				if want := game.S1HaulRoom(c.g, k, cell.X, cell.Y); cell.Room != want {
					t.Errorf("seed %d, %v at %d, %d: room %d, the core %d", seed, k, cell.X, cell.Y, cell.Room, want)
				}
			}
		}
	}
}

func TestTreesBlockBuildingAsInTheCore(t *testing.T) {
	c := openGrass(t, 40, 40)
	n := map[bool]int{}
	for k := range plant.Species(math.MaxUint8) {
		name := plant.DefOf(k).Name
		if name == "" {
			break
		}
		x, y := 2+int(k)%36, 2+int(k)/36
		id, err := c.g.SpawnPlantSpecies(name, x, y, 1)
		if err != nil {
			continue
		}
		p, _ := game.S1MapPlants(c.m).Get(id)
		_, why := game.S1CanPlaceStuffAt(c.g, construction.Wall, item.Wood, 0, x, y)
		blocks := plantBlocksPlacement(p)
		if n[blocks]++; blocks != (why == game.ReasonTree) {
			t.Errorf("%s: blocks %v, the core says %q", name, blocks, why)
		}
	}
	if n[true] == 0 || n[false] == 0 {
		t.Fatalf("plants %v", n)
	}
}

func TestStepsTakeAsLongAsInTheCore(t *testing.T) {
	c := openGrass(t, 24, 16)
	hurt := c.pawn(5, 5)
	c.pawn(8, 5)
	c.g.DevLosePart(hurt, "left leg")
	rates := map[int32]bool{}
	for _, id := range game.S1MapPawnIDs(c.m) {
		rate := game.S1MoveSpeed(c.g, id)
		rates[rate] = true
		for ticks := 1; ticks < 400; ticks++ {
			if got, want := scalePawnStep(ticks, rate), game.S1PaceStep(c.g, id, ticks); got != want {
				t.Fatalf("%d ticks at %d: %d, the core %d", ticks, rate, got, want)
			}
		}
	}
	if len(rates) != 2 {
		t.Fatalf("everybody walks at %v", rates)
	}
}

// TestToolsAreTheOnesTheCoreStrikesWith rolls every tool of a weapon: the list
// has what the core picks, with the same chances.
func TestToolsAreTheOnesTheCoreStrikesWith(t *testing.T) {
	c := openGrass(t, 24, 16)
	for i, k := range []item.Kind{0, item.Club, item.Rifle, item.Knife} {
		id := c.pawn(3+3*i, 5)
		if k != 0 {
			c.g.Arm(id, k)
		}
		if i == 0 {
			c.g.DevLosePart(id, "left hand")
		}
		s := game.S1MapCombat(c.m).Strikes
		wk := combat.S1StrikesH(s).Weapon(id)
		d := weapon.DefOf(wk)
		tools, n := coreview.StrikesPossibleTools(s, id, wk, wk, d, false, combat.S1StrikesGear(s).Make(id), false)
		total := 0
		for _, tool := range tools[:n] {
			total += tool.Chance
		}
		got, want := map[weapon.Tool]int{}, map[weapon.Tool]int{}
		for _, tool := range tools[:n] {
			want[tool] += tool.Chance
		}
		for at := range total {
			tool := combat.S1Tool(s, id, wk, wk, d, func(m int) int {
				if m != total {
					t.Fatalf("%v: the core rolls %d, the list adds up to %d", k, m, total)
				}
				return at
			})
			got[tool]++
		}
		if !maps.Equal(got, want) {
			t.Errorf("%v: %v, the core %v", k, want, got)
		}
	}
}

// TestFlightPreviewIsTheWayTaken: the way the row names is the way the core
// sends an unarmed resident when the foe comes.
func TestFlightPreviewIsTheWayTaken(t *testing.T) {
	ran := 0
	for seed := range uint64(12) {
		c, r := openGrass(t, 40, 40), rand.New(rand.NewPCG(seed, 4))
		id := c.pawn(15+r.IntN(10), 15+r.IntN(10))
		pos, _ := game.S1MapPositions(c.m).Get(id)
		for range 90 {
			if x, y := r.IntN(40), r.IntN(40); max(x-pos.X, pos.X-x, y-pos.Y, pos.Y-y) > 1 {
				c.g.BuildNow("wall", "wood", "south", x, y)
			}
		}
		c.g.Raid(1)
		foe := game.S1MapRaiderIDs(c.m)[0]
		for _, d := range [][2]int{{4, 0}, {-4, 0}, {0, 4}, {0, -4}} {
			if game.S1MapGrid(c.m).Walkable(pos.X+d[0], pos.Y+d[1]) {
				game.S1MapPositions(c.m).Set(foe, game.Position{X: pos.X + d[0], Y: pos.Y + d[1]})
			}
		}
		for range 40 {
			at, _ := game.S1MapPositions(c.m).Get(id)
			was, _ := game.S1MapJobs(c.m).Get(id)
			row, ok := coreview.GuardPreviewFlight(game.S1MapCombat(c.m).Guard, id, was, func(entity.EntityID) bool { return true })
			c.g.Step(1)
			now, _ := game.S1MapJobs(c.m).Get(id)
			if now.Kind != job.Move || was.Kind == job.Move && was.TX == now.TX && was.TY == now.TY {
				continue
			}
			if !ok || !row.RouteFound || row.X != now.TX || row.Y != now.TY {
				t.Fatalf("seed %d: from %v it runs to %d, %d, the row said %+v %v", seed, at, now.TX, now.TY, row, ok)
			}
			ran++
			break
		}
	}
	if ran < 6 {
		t.Fatalf("only %d ran", ran)
	}
}

func TestAnimalNeedsAreTheCoresPercentages(t *testing.T) {
	c := openGrass(t, 24, 16)
	for i, species := range []string{"deer", "rat", "hare"} {
		c.g.SpawnAnimal(species, 4+4*i, 5)
	}
	c.g.Step(3000)
	views := game.S1AnimalViews(c.g)
	if len(views) == 0 {
		t.Fatal("no animals")
	}
	for _, v := range views {
		a, _ := game.S1MapAnimals(c.m).Get(v.ID)
		if got := animalNeedPercent(a, a.Food); got != v.Food {
			t.Errorf("%v: food %d, the core %d", v.ID, got, v.Food)
		}
	}
}
