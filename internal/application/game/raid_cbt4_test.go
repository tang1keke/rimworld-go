// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"fmt"
	"strings"
	"testing"

	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/schedule"
	raiddef "rimworld-go/internal/domain/raid"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/terrain"
)

// CBT-4 raider and colonist tactics in the whole game (unit tests:
// combat/tactics_test.go, mind/tantrum_test.go, prison/escape_test.go).

// coverRig: Ada drafted with a rifle at (40, 15), holding and not
// firing; sandbags at x 20 (rows 13-17); a rifle raider at (12, 15).
func coverRig(t *testing.T) (*Game, entity.EntityID, entity.EntityID) {
	t.Helper()
	g, ada := def4Game(t, 50, 30, 40, 15)
	g.equip[ada] = item.Rifle
	g.draft[ada] = true
	g.combat.Drafts.SetFireAtWill(ada, false)
	g.combat.Drafts.SetHold(ada, true)
	for y := 13; y <= 17; y++ {
		if !g.BuildNow("sandbags", "wood", "south", 20, y) {
			t.Fatal("sandbags")
		}
	}
	rid := turretRaider(t, g, 12, 15)
	return g, ada, rid
}

// TestRaiderSeeksCoverUnderFire: a raider shooting at an armed colonist
// first moves behind the sandbags between them.
func TestRaiderSeeksCoverUnderFire(t *testing.T) {
	t.Parallel()
	g, ada, rid := coverRig(t)
	behind := false
	for i := 0; i < 900 && !behind; i++ {
		def4Step(g, 1, 1)
		p, _ := g.positions.Get(rid)
		behind = p.X == 19 && p.Y >= 13 && p.Y <= 17
	}
	if !behind {
		p, _ := g.positions.Get(rid)
		t.Fatalf("the raider never stood behind the sandbags: at %+v, record %+v", p, g.raiders[rid])
	}
	p, _ := g.positions.Get(rid)
	ap, _ := g.positions.Get(ada)
	if c := g.combat.Sight.Cover(ap.X, ap.Y, p.X, p.Y); c <= 0 {
		t.Fatalf("its spot has cover against Ada: %d", c)
	}
}

// TestRaiderCoverDoesNotFlap: once in cover the raider holds it; it
// picks a new spot at most rarely and never steps back and forth.
func TestRaiderCoverDoesNotFlap(t *testing.T) {
	t.Parallel()
	g, ada, rid := coverRig(t)
	var spots []Position
	for i := 0; i < 2400 && g.standingPawn(ada); i++ {
		def4Step(g, 1, 1)
		if r := g.raiders[rid]; r.CoverAt != 0 && (len(spots) == 0 || spots[len(spots)-1] != (Position{X: r.CoverX, Y: r.CoverY})) && r.CoverX != 0 {
			spots = append(spots, Position{X: r.CoverX, Y: r.CoverY})
		}
	}
	if len(spots) == 0 || len(spots) > 2 {
		t.Fatalf("cover spots chosen: %v", spots)
	}
	for i := 2; i < len(spots); i++ {
		if spots[i] == spots[i-2] {
			t.Fatalf("the raider flapped between cover spots: %v", spots)
		}
	}
}

// TestRaiderPrefersArmedColonist: threat-weighted, a raider goes for the
// rifleman a little further off over the unarmed colonist nearer.
func TestRaiderPrefersArmedColonist(t *testing.T) {
	t.Parallel()
	g, ada := def4Game(t, 50, 30, 30, 15)
	bo, _ := g.SpawnNamedPawn(22, 15, "Bo")
	g.equip[ada] = item.Rifle
	for _, id := range []entity.EntityID{ada, bo} {
		g.draft[id] = true
		g.combat.Drafts.SetFireAtWill(id, false)
		g.combat.Drafts.SetHold(id, true)
	}
	rid := turretRaider(t, g, 14, 15)
	r := g.raiders[rid]
	r.Mode, r.CoverAt = raid.Assaulting, 1<<62 // no cover move: the target is the point
	g.raiders[rid] = r
	var target entity.EntityID
	for i := 0; i < 60 && target == 0; i++ {
		def4Step(g, 1, 1)
		if j, _ := g.jobs.Get(rid); j.Kind == job.Attack {
			target = j.Target
		}
	}
	if target != ada {
		t.Fatalf("the raider went for %d, not the rifleman %d (Bo %d)", target, ada, bo)
	}
}

// TestRaiderDodgesGrenade: a raider steps out of a grenade's blast
// before it lands.
func TestRaiderDodgesGrenade(t *testing.T) {
	t.Parallel()
	g, ada := def4Game(t, 50, 30, 40, 15)
	rid := turretRaider(t, g, 20, 15)
	g.combat.Shots.Lob(ada, weapon.FragGrenade, 30, 15, 20, 15, 20, 15)
	g.Step(1)
	j, _ := g.jobs.Get(rid)
	b := weapon.DefOf(weapon.FragGrenade).Blast
	if j.Kind != job.Move || b.Within(j.TX-20, j.TY-15) {
		t.Fatalf("the raider walks clear of the blast: %+v", j)
	}
}

// TestRetreatingRaiderGrabsLoot: a raider leaving picks up a stack worth
// taking on its way out, once.
func TestRetreatingRaiderGrabsLoot(t *testing.T) {
	t.Parallel()
	g, _ := def4Game(t, 50, 30, 45, 15)
	sid, _ := g.SpawnStack(item.Rifle, 1, 24, 15)
	rid := turretRaider(t, g, 20, 15)
	r := g.raiders[rid]
	r.Mode = raid.Fleeing
	g.raiders[rid] = r
	for i := 0; i < 600 && g.raiders[rid].LootQty == 0 && g.isRaider(rid); i++ {
		def4Step(g, 1, 1)
	}
	if r := g.raiders[rid]; r.Loot != item.Rifle || r.LootQty != 1 {
		t.Fatalf("the raider grabbed the rifle on the way: %+v", r)
	}
	if _, ok := g.stacks.Get(sid); ok || logHas(g, "on the way out") != 1 {
		t.Fatal("the stack is gone and the grab logged")
	}
}

// TestBurnRaidBurnsCrops: a burner sets a sown crop alight.
func TestBurnRaidBurnsCrops(t *testing.T) {
	t.Parallel()
	g, _ := def4Game(t, 40, 20, 35, 10)
	pid, err := g.SpawnCrop("corn", 20, 10, 60)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := g.plants.Get(pid)
	p.Zone = true
	g.plants.Set(pid, p)
	if !(raidTactics{g}).Crop(20, 10) || (raidTactics{g}).Crop(21, 10) {
		t.Fatal("the crop is a burner's mark")
	}
	g.raidWith([]item.Kind{item.Club}, raid.Burn)
	lit := false
	for i := 0; i < 3000 && !lit; i++ {
		def4Step(g, 1, 1)
		lit = g.fireAt(20, 10) > 0
	}
	if !lit {
		t.Fatal("the burner sets the crop alight")
	}
}

// TestSiegeResupply: a camped siege gets a pod of meals and full mortar
// racks once a day.
func TestSiegeResupply(t *testing.T) {
	t.Parallel()
	g, _ := def4Game(t, 90, 90, 45, 45)
	g.Siege(3)
	for i := 0; i < 400 && !g.raidGroups[0].Camped; i++ {
		def4Step(g, 25, 25)
	}
	grp := &g.raidGroups[0]
	if !grp.Camped || grp.Supply == 0 {
		t.Fatalf("camped with a supply date: %+v", *grp)
	}
	if grp.Supply < uint64(g.clock.Now())+clock.TicksPerDay-100 {
		t.Fatal("the first supply comes a day after camping")
	}
	grp.Supply = uint64(g.clock.Now()) + 1
	meals := func() int {
		n := 0
		for _, id := range g.itemIDs {
			if st, _ := g.stacks.Get(id); st.Kind == item.SurvivalMeal {
				n += st.Qty
			}
		}
		return n
	}
	before := meals()
	def4Step(g, 3, 1)
	if meals() != before+12 || g.raidGroups[0].Supply <= uint64(g.clock.Now()) {
		t.Fatalf("12 meals landed (%d → %d) and the next supply is set", before, meals())
	}
	for _, id := range g.itemIDs {
		if st, _ := g.stacks.Get(id); st.Kind == item.SurvivalMeal && (!st.Forbidden || !st.Unclaimed) {
			t.Fatalf("the besiegers' meals are the colony's to haul: %+v", st)
		}
	}
}

// TestPrisonBreakFightsAndFlees: an escaping prisoner is hostile,
// flees, and bashes through a door that shuts it in.
func TestPrisonBreakFightsAndFlees(t *testing.T) {
	t.Parallel()
	g, ada := def4Game(t, 40, 20, 5, 5)
	rid := turretRaider(t, g, 20, 10)
	g.makePrisoner(rid, ada)
	if !g.prison.Is(rid) || g.standingRaider(rid) {
		t.Fatal("a prisoner is no hostile")
	}
	g.prison.Drop(rid)
	(prisonEscapes{g}).Escape(rid)
	if !g.standingRaider(rid) || !g.raiders[rid].Escaping || g.raiders[rid].Mode != raid.Fleeing {
		t.Fatalf("an escapee is a fleeing hostile: %+v", g.raiders[rid])
	}
	gone := false
	for i := 0; i < 3000 && !gone; i++ {
		def4Step(g, 1, 1)
		gone = !g.isRaider(rid)
	}
	if !gone {
		t.Fatal("the escapee got away")
	}
}

// TestMechBashesShutDoor: a mechanoid shut out by walls and a door breaks
// its way in (a wall or the door on its breach route).
func TestMechBashesShutDoor(t *testing.T) {
	t.Parallel()
	g, _ := def4Game(t, 30, 30, 12, 12)
	for x := 10; x <= 14; x++ {
		for _, y := range []int{10, 14} {
			if x != 12 || y != 10 {
				g.BuildNow("wall", "wood", "south", x, y)
			}
		}
	}
	for y := 11; y <= 13; y++ {
		g.BuildNow("wall", "wood", "south", 10, y)
		g.BuildNow("wall", "wood", "south", 14, y)
	}
	g.BuildNow("door", "wood", "south", 12, 10)
	door := g.layerBldgAt(12, 10, construction.LayerObject)
	g.setForbidden(door, true) // Ada stays shut in
	g.RaidMechs(1)
	hit := false
	for i := 0; i < 6000 && !hit; i++ {
		def4Step(g, 1, 1)
		for _, id := range g.bldgIDs {
			if b, _ := g.bldgs.Get(id); (b.Kind == construction.Wall || b.Kind == construction.Door) && b.HP() < construction.MaxHP(b.Kind, b.Stuff) {
				hit = true
			}
		}
		_, ok := g.bldgs.Get(door)
		hit = hit || !ok
	}
	if !hit {
		t.Fatal("the mechanoid never bashed its way in")
	}
}

// TestMechDropPods: a mechanoid raid by drop pod falls, then lands its
// machines beside their shells; the pods survive a save.
func TestMechDropPods(t *testing.T) {
	t.Parallel()
	g, _ := def4Game(t, 50, 40, 25, 20)
	if n := g.raid.Mechs.Raid(incident.DefOf(incident.MechRaid).MinPoints, raiddef.DropPodCentre, uint64(g.clock.Now())); n == 0 {
		t.Fatal("pods planned")
	}
	falling := 0
	for _, a := range g.World().Arrivals {
		if a.Hostile && !a.Landed {
			falling++
		}
	}
	if falling == 0 || len(g.animalIDs) != 0 {
		t.Fatalf("pods fall first: %d falling, %d animals", falling, len(g.animalIDs))
	}
	g = saveLoad(t, g)
	def4Step(g, raiddef.PodFallTicks+raiddef.PodStagger+1, 1)
	mechs := 0
	for _, id := range g.animalIDs {
		if a, _ := g.animals.Get(id); animal.IsMech(a.Species) {
			mechs++
		}
	}
	if mechs != falling {
		t.Fatalf("%d mechanoids out of %d pods", mechs, falling)
	}
}

// hiveRig is a dark, roofed cave by a rock face west of the colony.
func hiveRig(t *testing.T) (*Game, entity.EntityID) {
	t.Helper()
	g, ada := def4Game(t, 60, 30, 50, 15)
	for y := 0; y < 30; y++ {
		for x := 0; x < 5; x++ {
			g.setTerrain(x, y, terrain.Rock)
		}
	}
	roofOver(g, 0, 0, 19, 29)
	g.Step(1)
	return g, ada
}

// TestHiveMoundBreedsSpreadsAndStops: an infestation in a dark, warm,
// roofed cave raises a hive mound whose swarm is its brood; it breeds and
// spreads; destroyed, it breeds no more; it survives a save.
func TestHiveMoundBreedsSpreadsAndStops(t *testing.T) {
	t.Parallel()
	g, _ := hiveRig(t)
	if !(raidNest{g}).HiveSpot(8, 10) || (raidNest{g}).HiveSpot(30, 10) {
		t.Fatal("hive spots: under the roof only")
	}
	g.HiveSwarm()
	hives := g.raid.Hives.List()
	if len(hives) != 1 || len(hives[0].Brood) == 0 {
		t.Fatalf("one hive mound with the swarm as its brood: %+v", hives)
	}
	if b, ok := g.bldgs.Get(hives[0].ID); !ok || b.Kind != construction.HiveMound || !b.Ancient {
		t.Fatal("the hive mound stands, no one's")
	}
	g = saveLoad(t, g)
	if len(g.raid.Hives.List()) != 1 {
		t.Fatal("hives are saved")
	}
	for _, id := range g.raid.Hives.List()[0].Brood {
		g.removeAnimal(id) // the swarm is gone: the hive breeds anew
	}
	def4Step(g, 4*clock.TicksPerDay, 100)
	hives = g.raid.Hives.List()
	if len(hives) < 2 {
		t.Fatalf("the hive spread within four days: %+v", hives)
	}
	bred := 0
	for _, h := range hives {
		bred += len(h.Brood)
	}
	if bred == 0 {
		t.Fatal("the hives bred new insects")
	}
	first := hives[0]
	g.removeBuilding(first.ID)
	def4Step(g, 120, 1)
	for _, h := range g.raid.Hives.List() {
		if h.ID == first.ID {
			t.Fatal("a destroyed hive is forgotten: no more insects from it")
		}
	}
}

// TestThreatResponse: an unarmed colonist flees a raider that is not even
// shooting at it; one set to ignore carries on; an armed one set to
// attack shoots the raider on sight (CBT-4, wiki: Threat response).
func TestThreatResponse(t *testing.T) {
	t.Parallel()
	g, ada := def4Game(t, 50, 30, 30, 15)
	rid := turretRaider(t, g, 20, 15)
	r := g.raiders[rid]
	r.Mode, r.RetryAt = raid.Arriving, 1<<62 // it stands about
	g.raiders[rid] = r
	g.Step(combat.FleeCalm / 60)
	if g.calm[ada] == 0 {
		t.Fatal("unarmed, Ada flees the raider in sight")
	}
	g2, bo := def4Game(t, 50, 30, 30, 15)
	g2.combat.Drafts.SetResponse(bo, combat.RespondIgnore)
	rid2 := turretRaider(t, g2, 20, 15)
	r2 := g2.raiders[rid2]
	r2.Mode, r2.RetryAt = raid.Arriving, 1<<62
	g2.raiders[rid2] = r2
	g2.Step(20)
	if g2.calm[bo] != 0 {
		t.Fatal("set to ignore, Bo carries on")
	}
	g3, cy := def4Game(t, 50, 30, 30, 15)
	g3.equip[cy] = item.Rifle
	rid3 := turretRaider(t, g3, 20, 15)
	r3 := g3.raiders[rid3]
	r3.Mode, r3.RetryAt = raid.Arriving, 1<<62
	g3.raiders[rid3] = r3
	attacked := false
	for i := 0; i < 30 && !attacked; i++ {
		g3.Step(1)
		j, _ := g3.jobs.Get(cy)
		attacked = j.Kind == job.Attack && j.Target == rid3 || g3.combat.Tactics.Covering(cy, j)
	}
	if !attacked {
		t.Fatal("armed and set to attack, Cy goes for the raider")
	}
	if g3.combat.Drafts.SetResponse(cy, combat.RespondFlee); g3.fightsBack(cy) {
		t.Fatal("set to flee, an armed colonist runs")
	}
	if v, _ := g3.vital.Get(cy); v.Status != health.Alive {
		t.Fatal("alive")
	}
}

// guardGame is an undrafted rifleman twelve tiles from a raider that only
// stands about, never turning on it, run until the rifleman attacks.
func guardGame(t *testing.T, act schedule.Activity, hunger, rest int) (g *Game, bo, rid entity.EntityID) {
	t.Helper()
	g, bo = def4Game(t, 50, 30, 30, 15)
	scheduleAll(g, act)
	g.SpawnStack(item.Food, 20, 32, 15)
	g.SetNeeds(bo, hunger, rest)
	g.equip[bo] = item.Rifle
	rid = turretRaider(t, g, 18, 15)
	r := g.raiders[rid]
	r.Mode, r.RetryAt = raid.Arriving, 1<<62
	g.raiders[rid] = r
	for range 30 {
		g.Step(1)
		if j, _ := g.jobs.Get(bo); j.Kind == job.Attack && j.Target == rid {
			return g, bo, rid
		}
	}
	t.Fatal("the rifleman never attacks the raider in reach")
	return nil, 0, 0
}

// TestGuardAttackDoesNotFlap: an armed colonist's attack on a hostile that
// is not attacking it holds between two foe scans, whatever else it would
// rather do, so its aim runs out and it fires.
func TestGuardAttackDoesNotFlap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		act          schedule.Activity
		hunger, rest int
	}{
		{"bedtime", schedule.Sleep, needs.Full, needs.Full / 2},
		{"tired", schedule.Anything, needs.Full, needs.CriticalRest},
		{"hungry", schedule.Work, needs.CriticalHunger + 100, needs.Full},
		{"at work", schedule.Work, needs.Full, needs.Full},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g, bo, rid := guardGame(t, tc.act, tc.hunger, tc.rest)
			prev, _ := g.jobs.Get(bo)
			var changes []string
			for range 40 {
				g.Step(1)
				j, _ := g.jobs.Get(bo)
				if j.Kind != prev.Kind || j.Target != prev.Target {
					changes = append(changes, fmt.Sprintf("tick %d: %v -> %v", g.clock.Now(), prev.Kind, j.Kind))
				}
				prev = j
			}
			if len(changes) != 0 {
				t.Fatalf("the attack on raider %d flapped: %s", rid, strings.Join(changes, ", "))
			}
			for i := 0; i < 300 && g.lastStrike[bo].Tick == 0; i++ {
				g.Step(1)
			}
			if g.lastStrike[bo].Tick == 0 {
				t.Fatal("the rifleman never fired")
			}
		})
	}
}

// TestGuardAttackEnds: the held attack ends on the tick its target stops
// being one, not at the next foe scan.
func TestGuardAttackEnds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		end  func(g *Game, bo, rid entity.EntityID)
	}{
		{"target dead", func(g *Game, _, rid entity.EntityID) { kill(g, rid) }},
		{"target downed", func(g *Game, _, rid entity.EntityID) {
			v, _ := g.vital.Get(rid)
			v.Status = health.Downed
			g.vital.Set(rid, v)
		}},
		{"target out of reach", func(g *Game, _, rid entity.EntityID) {
			g.positions.Set(rid, Position{X: 30 - combat.EngageRanged - combat.SwitchMargin - 1, Y: 15})
			g.invalidateCreatures()
		}},
		{"drafted", func(g *Game, bo, _ entity.EntityID) {
			g.Enqueue(command.Command{Kind: command.DraftPawn, Pawn: uint64(bo), Enabled: true})
			g.Enqueue(command.Command{Kind: command.MovePawn, Pawn: uint64(bo), X: 34, Y: 15})
		}},
	} {
		// in Work hours nothing but the guard itself ends the job
		for _, day := range []struct {
			name string
			act  schedule.Activity
			rest int
		}{{"bedtime", schedule.Sleep, needs.Full / 2}, {"at work", schedule.Work, needs.Full}} {
			t.Run("attacking, "+tc.name+", "+day.name, func(t *testing.T) {
				t.Parallel()
				g, bo, rid := guardGame(t, day.act, needs.Full, day.rest)
				g.Step(3) // between two scans
				if j, _ := g.jobs.Get(bo); j.Kind != job.Attack || j.Target != rid {
					t.Fatalf("%v: the attack should hold", j.Kind)
				}
				tc.end(g, bo, rid)
				g.Step(1)
				if j, _ := g.jobs.Get(bo); j.Kind == job.Attack {
					t.Fatalf("still attacking: %+v", j)
				}
			})
			t.Run("walking, "+tc.name+", "+day.name, func(t *testing.T) {
				t.Parallel()
				g, men, rid := guardWalkGame(t, day.act, day.rest)
				g.Step(3)
				walk, _ := g.jobs.Get(men[0])
				if walk.Kind != job.Move || walk.Target != rid || !walk.Active() {
					t.Fatalf("the walk should hold: %+v", walk)
				}
				tc.end(g, men[0], rid)
				g.Step(1)
				if j, _ := g.jobs.Get(men[0]); j.Target == rid {
					t.Fatalf("still going for it: %+v", j)
				}
				if o, taken := g.reserve.TileOwner(walk.TX, walk.TY); taken && o == men[0] {
					t.Fatal("the firing position is still claimed")
				}
			})
		}
	}
}

// TestGuardHoldEdgeDoesNotFlap: a foe pacing between the engage reach and
// the release margin past it keeps the attack on it; once lost past the
// margin, it is attacked again only back within the engage reach.
func TestGuardHoldEdgeDoesNotFlap(t *testing.T) {
	t.Parallel()
	g, bo, rid := guardGame(t, schedule.Work, needs.Full, needs.Full)
	step := func(off int) job.Record { // one tick with the raider off tiles away
		p, _ := g.positions.Get(bo)
		g.positions.Set(rid, Position{X: p.X - off, Y: p.Y})
		g.invalidateCreatures()
		g.Step(1)
		j, _ := g.jobs.Get(bo)
		return j
	}
	const release = combat.EngageRanged + combat.SwitchMargin
	for i := range 60 {
		if j := step(release - i%(combat.SwitchMargin+1)); j.Kind != job.Attack || j.Target != rid {
			t.Fatalf("tick %d: %v, want the attack held to the release margin", i, j.Kind)
		}
	}
	if j := step(release + 1); j.Kind == job.Attack {
		t.Fatal("past the release margin the attack ends")
	}
	for i := range 40 {
		if j := step(release - i%combat.SwitchMargin); j.Target == rid {
			t.Fatalf("tick %d: %v again before the raider is back in reach", i, j.Kind)
		}
	}
	for range 10 { // one scan
		if j := step(combat.EngageRanged); j.Kind == job.Attack && j.Target == rid {
			return
		}
	}
	t.Fatal("back in reach it is attacked again")
}

// TestGuardLeavesDownedManhunter: at bedtime a colonist shooting at a
// manhunter, or walking to where it can, goes to bed on the tick after the
// beast goes down and is not drawn back by a later foe scan.
func TestGuardLeavesDownedManhunter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		kind job.Kind
		x    int // the wolf's tile; the colonist stands on x 30
		wall bool
	}{{"attacking", job.Attack, 18, false}, {"walking", job.Move, 27, true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g, bo := def4Game(t, 50, 30, 30, 15)
			scheduleAll(g, schedule.Sleep)
			g.SetNeeds(bo, needs.Full, needs.Full/2)
			g.equip[bo] = item.Rifle
			for y := 13; tc.wall && y <= 17; y++ {
				if !g.BuildNow("wall", "wood", "south", 28, y) {
					t.Fatal("wall")
				}
			}
			wolf, err := g.SpawnAnimal("ridgewolf", tc.x, 15)
			if err != nil {
				t.Fatal(err)
			}
			setAnimal(g, wolf, func(a *animal.State) { a.Manhunter, a.NextDecide = 1<<40, 1<<40 })
			if tc.wall {
				holdAttacker(g, wolf, bo, tc.x, 15) // it comes for Bo: noticed through the wall
			} else {
				releaseAttacker(g, wolf, tc.x, 15) // it stands about, enraged
			}
			for i := 0; ; i++ {
				g.Step(1)
				if j, _ := g.jobs.Get(bo); j.Kind == tc.kind && j.Target == wolf {
					break
				}
				if i == 30 {
					t.Fatal("Bo never goes for the manhunter")
				}
			}
			g.Step(2) // between two scans
			if j, _ := g.jobs.Get(bo); j.Kind != tc.kind || j.Target != wolf {
				t.Fatalf("%+v: it should hold", j)
			}
			setAnimal(g, wolf, func(a *animal.State) { g.downAnimal(wolf, a, uint64(g.clock.Now())) })
			for i := range 25 { // two scans and more
				g.Step(1)
				if j, _ := g.jobs.Get(bo); j.Kind != job.Sleep {
					t.Fatalf("tick %d after it went down: %+v, want Bo off to bed", i+1, j)
				}
			}
			if a, _ := g.animals.Get(wolf); !a.Downed || a.Dead() || a.Manhunter == 0 {
				t.Fatalf("the wolf should still lie there, enraged: %+v", a)
			}
		})
	}
}

// guardWalkGame is two undrafted, fed riflemen, a wall between them
// and a raider that only stands about, run until both walk to a tile they
// can shoot it from.
func guardWalkGame(t *testing.T, act schedule.Activity, rest int) (g *Game, men [2]entity.EntityID, rid entity.EntityID) {
	t.Helper()
	g, men[0] = def4Game(t, 50, 30, 30, 15)
	bo, err := g.SpawnNamedPawn(30, 16, "Bo")
	if err != nil {
		t.Fatal(err)
	}
	men[1] = bo
	scheduleAll(g, act)
	for y := 11; y <= 19; y++ {
		if !g.BuildNow("wall", "wood", "south", 27, y) {
			t.Fatal("wall")
		}
	}
	for _, id := range men {
		g.SetNeeds(id, needs.Full, rest)
		g.equip[id] = item.Rifle
	}
	rid = turretRaider(t, g, 18, 15)
	r := g.raiders[rid]
	r.Mode, r.RetryAt = raid.Arriving, 1<<62
	g.raiders[rid] = r
	for range 30 {
		g.Step(1)
		a, _ := g.jobs.Get(men[0])
		b, _ := g.jobs.Get(men[1])
		if a.Kind == job.Move && a.Target == rid && b.Kind == job.Move && b.Target == rid {
			if a.TX == b.TX && a.TY == b.TY {
				t.Fatal("both walk to one tile")
			}
			return g, men, rid
		}
	}
	t.Fatal("the riflemen never both walk to a firing position")
	return nil, men, 0
}

// TestGuardWalkDoesNotFlap: at bedtime two colonists behind a wall walk to
// where they can shoot one raider and attack it, doing nothing else until
// each has fired.
func TestGuardWalkDoesNotFlap(t *testing.T) {
	t.Parallel()
	g, men, rid := guardWalkGame(t, schedule.Sleep, needs.Full/2)
	g = saveLoad(t, g)
	for range 600 {
		g.Step(1)
		fired := 0
		for _, id := range men {
			if g.lastStrike[id].Tick != 0 {
				fired++
				continue
			}
			if j, _ := g.jobs.Get(id); j.Kind != job.Move && j.Kind != job.Attack || j.Target != rid {
				t.Fatalf("tick %d: %d turned to %v before its shot", g.clock.Now(), id, j.Kind)
			}
		}
		if fired == len(men) {
			return
		}
	}
	t.Fatal("not both riflemen fired")
}

// TestGuardCoverStepDoesNotFlap: at bedtime a colonist steps behind the
// sandbags beside it and shoots the raider from there, doing nothing else
// in between.
func TestGuardCoverStepDoesNotFlap(t *testing.T) {
	t.Parallel()
	g, bo := def4Game(t, 50, 30, 30, 15)
	scheduleAll(g, schedule.Sleep)
	g.SetNeeds(bo, needs.Full, needs.Full/2)
	g.equip[bo] = item.Rifle
	if !g.BuildNow("sandbags", "wood", "south", 29, 14) {
		t.Fatal("sandbags")
	}
	rid := turretRaider(t, g, 18, 14)
	r := g.raiders[rid]
	r.Mode, r.RetryAt = raid.Arriving, 1<<62
	g.raiders[rid] = r
	stepped := false
	for range 400 {
		g.Step(1)
		if g.lastStrike[bo].Tick != 0 {
			if p, _ := g.positions.Get(bo); !stepped || p != (Position{X: 30, Y: 14}) {
				t.Fatalf("shot from %v (stepped %v), want from behind the sandbags", p, stepped)
			}
			return
		}
		j, _ := g.jobs.Get(bo)
		if stepped = stepped || j.Kind == job.Move; stepped && (j.Kind != job.Move && j.Kind != job.Attack || j.Target != rid) {
			t.Fatalf("tick %d: turned to %v before its shot", g.clock.Now(), j.Kind)
		}
	}
	t.Fatal("never fired")
}

// TestThreatResponseDoesNotFlap: a fleeing colonist keeps fleeing (and
// stays calm) while the raider lingers, never switching back to work and
// to flight every few ticks.
func TestThreatResponseDoesNotFlap(t *testing.T) {
	t.Parallel()
	g, ada := def4Game(t, 60, 30, 30, 15)
	rid := turretRaider(t, g, 20, 15)
	r := g.raiders[rid]
	r.Mode, r.RetryAt = raid.Arriving, 1<<62
	g.raiders[rid] = r
	switches, prev := 0, false
	for i := 0; i < 1200; i++ {
		def4Step(g, 1, 1)
		calm := g.calm[ada] > uint64(g.clock.Now())
		if calm != prev {
			switches, prev = switches+1, calm
		}
	}
	if switches > 2 {
		t.Fatalf("Ada's flight switched on and off %d times", switches)
	}
}
