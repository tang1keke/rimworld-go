// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"
	"testing"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/projectile"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/weather"
	"rimworld-go/pkg/behavior"
)

// The tests of this file set a scene, read the row and then let the core play
// it: what the row says is what the core does or refuses.

// openGrass is a colony on open grass with nothing in the way.
func openGrass(t *testing.T, w, h int) colony {
	c := newColony(t, w, h)
	c.g.SetGround(0, 0, w-1, h-1, "grass", "", "")
	c.g.SetWeather(weather.Clear, 0)
	return c
}

func (c colony) build(kind, stuff string, x, y int) entity.EntityID {
	c.Helper()
	if !c.g.BuildNow(kind, stuff, "south", x, y) {
		c.Fatalf("no %s at %d, %d", kind, x, y)
	}
	ids := game.S1MapBldgIDs(c.m)
	return ids[len(ids)-1]
}

// room walls in the cells from (x, y) to (x2, y2), with a door in the south.
func (c colony) room(x, y, x2, y2 int) {
	for i := x - 1; i <= x2+1; i++ {
		for j := y - 1; j <= y2+1; j++ {
			switch {
			case i == x && j == y2+1:
				c.build("door", "wood", i, j)
			case i < x || i > x2 || j < y || j > y2:
				c.build("wall", "wood", i, j)
			}
		}
	}
}

// does steps until somebody takes a job of this kind.
func (c colony) does(kind job.Kind, ticks int) bool {
	for range ticks / 10 {
		c.g.Step(10)
		for _, id := range game.S1MapPawnIDs(c.m) {
			if j, _ := game.S1MapJobs(c.m).Get(id); j.Kind == kind {
				return true
			}
		}
	}
	return false
}

func TestPrisonBedCountsOnlyInAPrison(t *testing.T) {
	for name, walled := range map[string]bool{"in the open": false, "in a room": true} {
		t.Run(name, func(t *testing.T) {
			c := openGrass(t, 40, 30)
			captor, captive := c.pawn(8, 20), c.g.DevJoinOffer(11, 20)
			for range 40 {
				if v, _ := game.S1Vital(c.g).Get(captive); v.Status != health.Alive {
					break
				}
				c.g.Injure(captive, 5)
			}
			if v, _ := game.S1Vital(c.g).Get(captive); v.Status != health.Downed {
				t.Fatalf("the stranger is %v", v.Status)
			}
			if walled {
				c.room(20, 10, 23, 13)
			}
			bed := c.build("bed", "wood", 21, 11)
			c.do(command.Command{Kind: command.SetBedForPrisoners, Target: uint64(bed), Enabled: true})

			rows, ok := BehaviorPrisonCapturePlans(c.g, []behavior.TradeOrderPair{{Pawn: uint64(captor), Target: uint64(captive)}})
			if !ok || !rows[0].Known {
				t.Fatalf("no row: %+v", rows)
			}
			row := rows[0]
			care := game.S1Care(c.g)
			var free bool
			readBehaviorConstructionRooms(c.g, func() { free = coreview.PrisonBedPresence(care)(captive) })
			c.do(command.Command{Kind: command.Prioritize, Pawn: uint64(captor), Target: uint64(captive), Order: command.OrderCapture, X: 11, Y: 20})
			goes := c.does(job.Capture, 60)
			if goes != walled || (row.ForcedReason == "") != goes || row.BedFound != goes || free != goes {
				t.Errorf("walled %v, the core goes %v, the row %+v, bed %v", walled, goes, row, free)
			}
		})
	}
}

func TestForbiddenBenchGivesNoWork(t *testing.T) {
	for name, forbidden := range map[string]bool{"open": false, "forbidden": true} {
		t.Run(name, func(t *testing.T) {
			c := openGrass(t, 32, 24)
			pawn := c.pawn(8, 8)
			bench := c.build("workbench", "wood", 12, 8)
			c.stack(item.Wood, 60, 10, 10, nil)
			c.do(command.Command{Kind: command.AddBill, X: 12, Y: 8, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1})
			c.do(command.Command{Kind: command.SetForbidden, Target: uint64(bench), Enabled: forbidden})
			ready := coreview.BillReady(game.S1Craft(c.g).Shop, func(id, bench entity.EntityID) bool { return workFoodBillPostponedRead(c.g, id, bench) })(pawn, work.Mask(0).Set(work.Craft, true))
			if works := c.does(job.Bill, 2000); works == forbidden || ready != works {
				t.Errorf("forbidden %v: ready %v, somebody works %v", forbidden, ready, works)
			}
		})
	}
}

// TestHearthsWantWhatHaulersBring: the core fills a forbidden hearth too.
func TestHearthsWantWhatHaulersBring(t *testing.T) {
	for name, tc := range map[string]struct {
		cmd  command.Kind
		full bool
	}{
		"empty": {}, "forbidden": {cmd: command.SetForbidden}, "to be taken down": {cmd: command.DesignateDeconstruct}, "full": {full: true},
	} {
		t.Run(name, func(t *testing.T) {
			c := openGrass(t, 32, 24)
			pawn := c.pawn(8, 8)
			c.g.SetWork(pawn, work.Construct, false)
			fire := c.build("campfire", "wood", 12, 8)
			spec, _ := industry.FuelSpec(construction.Campfire)
			game.S1Fuel(c.g)[fire] = 0
			if tc.full {
				game.S1Fuel(c.g)[fire] = spec.CapTicks
			}
			c.stack(item.Wood, 60, 10, 10, nil)
			if tc.cmd != 0 {
				c.do(command.Command{Kind: tc.cmd, Target: uint64(fire), Enabled: true, X: 12, Y: 8, X2: 12, Y2: 8})
			}
			b, _ := game.S1MapBldgs(c.m).Get(fire)
			row, ok := behaviorRefillDemand(c.g, fire, b)
			if !ok {
				t.Fatal("no row")
			}
			if filled := c.does(job.Refuel, 1500); row.Wanted != filled {
				t.Errorf("wanted %v, somebody fills it %v (%+v)", row.Wanted, filled, b)
			}
		})
	}
}

// TestSomeoneLyingInTheLineOfFireLowersTheChance: the one whom the core would
// let stop the shot is the one the row counts.
func TestSomeoneLyingInTheLineOfFireLowersTheChance(t *testing.T) {
	chance := func(lying bool) (behavior.CombatAttackFact, int) {
		c := openGrass(t, 48, 20)
		shooter := c.pawn(5, 10)
		c.g.Arm(shooter, item.Rifle)
		c.g.Raid(1)
		target := game.S1MapRaiderIDs(c.m)[0]
		game.S1MapPositions(c.m).Set(target, game.Position{X: 25, Y: 10})
		stops := 0
		if lying {
			other := c.g.DevJoinOffer(17, 10)
			for range 40 {
				if v, _ := game.S1Vital(c.g).Get(other); v.Status != health.Alive {
					break
				}
				c.g.Injure(other, 5)
			}
			shots := game.S1MapCombat(c.m).Shots
			v, downed, ok := combat.S1Interceptor(shots, 17, 10, shooter, 0)
			if !ok || !downed || v != other {
				t.Fatalf("in the way: %d, lying %v, %v", v, downed, ok)
			}
			sh := projectile.Shot{Owner: shooter, Target: target, Aimed: true}
			sh.Launch(5, 10, 25, 10, 1000)
			stops = combat.S1InterceptChance(shots, &sh, 17, 10, v, downed)
		}
		c.do(command.Command{Kind: command.DraftPawn, Pawn: uint64(shooter), Enabled: true})
		rows, ok := ReadCombatPairs(c.g, []behavior.CombatPairRequest{{Pawn: uint64(shooter), Target: uint64(target)}}, nil)
		if !ok || !rows[0].Known || !rows[0].Outgoing.HitKnown {
			t.Fatalf("no odds: %+v", rows)
		}
		return rows[0].Outgoing, stops
	}
	free, _ := chance(false)
	row, stops := chance(true)
	if want := free.HitMinPermille * (1000 - stops) / 1000; stops == 0 || want == 0 || row.HitMinPermille != want {
		t.Errorf("%d permille, with nobody there %d, one who stops %d: want %d", row.HitMinPermille, free.HitMinPermille, stops, want)
	}
}

// TestFieldNearAShipIsSown: residents sow in the blight of a crashed ship, so
// the row calls the cell growable, as the core does.
func TestFieldNearAShipIsSown(t *testing.T) {
	c := openGrass(t, 120, 120)
	if !game.S1MapRaid(c.m).Ships.Crash(0, uint64(c.g.Tick())) {
		t.Fatal("no room for the ship")
	}
	ids := game.S1MapBldgIDs(c.m)
	ship, _ := game.S1MapBldgs(c.m).Get(ids[len(ids)-1])
	x, y := ship.X-3, ship.Y
	if ship.Kind != construction.ShipPart {
		t.Fatalf("a %v fell", ship.Kind)
	}
	c.pawn(x-3, y)
	c.do(command.Command{Kind: command.DesignateGrowZone, X: x, Y: y, X2: x, Y2: y})
	game.S1MapPlants(c.m).All(func(_ entity.EntityID, p plant.Plant) {
		if p.X == x && p.Y == y {
			t.Fatal("a plant stands there")
		}
	})
	_, _, growable := BehaviorSoilFacts(c.g, x, y)
	if sown := c.does(job.Sow, 1500); !growable || growable != sown {
		t.Errorf("growable %v, somebody sows %v", growable, sown)
	}
}

func TestJoinOfferIsShownWhileItCanBeTaken(t *testing.T) {
	offers := func(c colony) (ids []uint64) {
		for _, open := range game.S1OpenLetters(c.g) {
			l := coreview.BehaviorLetter(open)
			if l.JoinPawnID != 0 {
				ids = append(ids, l.ID)
			}
		}
		return ids
	}
	for name, dies := range map[string]bool{"here": false, "dead": true} {
		t.Run(name, func(t *testing.T) {
			c := openGrass(t, 32, 24)
			c.pawn(8, 8)
			guest := c.g.DevJoinOffer(12, 8)
			letter := offers(c)
			if len(letter) != 1 {
				t.Fatalf("offers %v", letter)
			}
			if dies {
				c.g.Injure(guest, 10000)
			}
			shown := len(offers(c)) == 1
			c.do(command.Command{Kind: command.AcceptLetter, Target: letter[0]})
			joined := slices.Contains(game.S1MapPawnIDs(c.m), guest)
			if shown != joined || shown == dies {
				t.Errorf("shown %v, joined %v", shown, joined)
			}
		})
	}
}

func TestDamageIsReadyWhenSomebodyMendsIt(t *testing.T) {
	for name, change := range map[string]func(c colony, wall entity.EntityID){
		"at home": func(colony, entity.EntityID) {},
		"outside": func(c colony, _ entity.EntityID) { clearHome(c) },
		"to be taken down": func(c colony, _ entity.EntityID) {
			c.do(command.Command{Kind: command.DesignateDeconstruct, X: 12, Y: 8, X2: 12, Y2: 8})
		},
		"raid": func(c colony, _ entity.EntityID) { c.g.Raid(1) },
	} {
		t.Run(name, func(t *testing.T) {
			c := openGrass(t, 32, 24)
			c.pawn(8, 8)
			wall := c.build("wall", "wood", 12, 8)
			for i := range game.S1HomeStateCells(game.S1MapHomeArea(c.m)) {
				game.S1HomeStateCells(game.S1MapHomeArea(c.m))[i] = 1
			}
			game.S1MapBldgs(c.m).Ref(wall).Damage = 20
			change(c, wall)
			_, ready := BehaviorBuildingRepairFacts(c.g, uint64(wall))
			if mends := c.does(job.Repair, 300); ready != mends || ready != (name == "at home") {
				t.Errorf("ready %v, somebody mends it %v", ready, mends)
			}
		})
	}
}

func clearHome(c colony) {
	for i := range game.S1HomeStateCells(game.S1MapHomeArea(c.m)) {
		game.S1HomeStateCells(game.S1MapHomeArea(c.m))[i] = 0
	}
}
