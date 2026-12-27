// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/terrain"
)

// nestRig is hiveRig with an infestation risen: its hive and the
// colonist, who stands far from it.
func nestRig(t *testing.T) (*Game, raid.Hive, entity.EntityID) {
	t.Helper()
	g, ada := hiveRig(t)
	g.HiveSwarm()
	hives := g.raid.Hives.List()
	if len(hives) != 1 || len(hives[0].Brood) == 0 {
		t.Fatalf("one hive with a brood: %+v", hives)
	}
	if d := hiveDist(g, hives[0], ada); d < 20 {
		t.Fatalf("Ada starts %d tiles from the hive, not far", d)
	}
	return g, hives[0], ada
}

func hiveDist(g *Game, h raid.Hive, id entity.EntityID) int {
	p := g.posOf(id)
	return weapon.Distance(h.X, h.Y, p.X, p.Y)
}

// broodOut is how far the brood's farthest insect is from the hive and
// how many insects hunt.
func broodOut(g *Game, h raid.Hive) (far, hunting int) {
	for _, id := range h.Brood {
		if !g.animals.Has(id) {
			continue
		}
		far = max(far, hiveDist(g, h, id))
		if a := animalOf(g, id); a.Enraged(uint64(g.clock.Now())) {
			hunting++
		}
	}
	return far, hunting
}

// atHome fails unless every insect of the hive lies dormant within the 10
// tiles it guards.
func atHome(t *testing.T, g *Game, h raid.Hive, when string) {
	t.Helper()
	for _, id := range h.Brood {
		if a := animalOf(g, id); !a.Dormant || hiveDist(g, h, id) > 10 {
			t.Fatalf("%s: insect %d is not home asleep: dormant %v, %d tiles out", when, id, a.Dormant, hiveDist(g, h, id))
		}
	}
}

// ring puts terrain k on the 8 tiles around (x, y).
func ring(g *Game, x, y int, k terrain.Type) {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx != 0 || dy != 0 {
				g.setTerrain(x+dx, y+dy, k)
			}
		}
	}
}

// stand is a colonist kept on a tile.
type stand struct {
	id   entity.EntityID
	x, y int
}

// holdAt steps n ticks with colonist id kept at (x, y), unhurt, and
// returns the farthest an insect got from the hive.
func holdAt(g *Game, h raid.Hive, id entity.EntityID, x, y, n int) int {
	return hold(g, h, n, stand{id, x, y})
}

// hold is holdAt for several colonists.
func hold(g *Game, h raid.Hive, n int, who ...stand) int {
	far := 0
	well := make([]health.Record, len(who))
	for i, s := range who {
		well[i], _ = g.vital.Get(s.id)
	}
	for range n {
		for i, s := range who {
			g.positions.Set(s.id, Position{X: s.x, Y: s.y})
			g.vital.Set(s.id, well[i])
		}
		g.invalidateCreatures()
		def4Step(g, 1, 1)
		d, _ := broodOut(g, h)
		far = max(far, d)
	}
	return far
}

// TestHiveBroodStaysByItsHive (wiki: Infestation): with the colonists far
// away the brood keeps to its hive, in an older save whose brood was out
// hunting for good too.
func TestHiveBroodStaysByItsHive(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	p := g.posOf(ada)
	if far := holdAt(g, h, ada, p.X, p.Y, 1500); far > 10 {
		t.Fatalf("an insect went %d tiles from its hive after a colonist far away", far)
	}
	for _, id := range h.Brood {
		a := animalOf(g, id)
		a.Dormant, a.Manhunter, a.Mode, a.Target = false, raid.HiveForever, animal.Attack, ada
		g.animals.Set(id, a)
	}
	g = saveLoad(t, g)
	holdAt(g, h, ada, p.X, p.Y, 600)
	if far, hunting := broodOut(g, h); far > 10 || hunting != 0 {
		t.Fatalf("after loading an older save %d insects hunt, up to %d tiles out", hunting, far)
	}
	atHome(t, g, h, "older save")
}

// TestHiveBroodFightsIntruderNoFlap: the brood goes for a colonist within
// 10 tiles of its hive, not 11, keeps at it up to 14, lets go at 15, goes
// home and does not start again for one who stays outside 10.
func TestHiveBroodFightsIntruderNoFlap(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	holdAt(g, h, ada, h.X+11, h.Y, 200)
	atHome(t, g, h, "a colonist 11 tiles off")
	holdAt(g, h, ada, h.X+10, h.Y, 200)
	if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
		t.Fatalf("%d of %d insects hunt an intruder 10 tiles off", hunting, len(h.Brood))
	}
	if g.lastHit[ada].Tick == 0 {
		t.Fatal("no insect struck the intruder")
	}
	holdAt(g, h, ada, h.X+14, h.Y, 200)
	if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
		t.Fatalf("14 tiles off, %d of %d insects still hunt", hunting, len(h.Brood))
	}
	holdAt(g, h, ada, h.X+15, h.Y, 1500)
	atHome(t, g, h, "the intruder 15 tiles off")
	holdAt(g, h, ada, h.X+11, h.Y, 200)
	atHome(t, g, h, "the intruder back at 11 tiles")
}

// TestHiveBroodKeepsToItsGround: a colonist shut in by rock near the hive
// keeps the brood up, but it cannot get at them: it never turns on one far
// away instead.
func TestHiveBroodKeepsToItsGround(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	bo, err := g.SpawnNamedPawn(h.X+7, h.Y+2, "Bo")
	if err != nil {
		t.Fatal(err)
	}
	ring(g, h.X+7, h.Y+2, terrain.Rock)
	p := g.posOf(ada)
	far := hold(g, h, 1500, stand{ada, p.X, p.Y}, stand{bo, h.X + 7, h.Y + 2})
	if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
		t.Fatalf("%d of %d insects are up for the colonist near by", hunting, len(h.Brood))
	}
	for _, id := range h.Brood {
		if a := animalOf(g, id); a.Target == ada {
			t.Fatalf("insect %d hunts the colonist %d tiles from its hive", id, hiveDist(g, h, ada))
		}
	}
	if far > 14 {
		t.Fatalf("an insect went %d tiles from its hive", far)
	}
}

// TestHiveStruckRousesBrood: a blow on the hive or on one insect sends the
// whole brood after the colonists however far they are, until it has seen
// none for a while.
func TestHiveStruckRousesBrood(t *testing.T) {
	t.Parallel()
	for name, strike := range map[string]func(*Game, raid.Hive, entity.EntityID){
		"hive":   func(g *Game, h raid.Hive, _ entity.EntityID) { g.damageBuilding(h.ID, 5) },
		"insect": func(g *Game, h raid.Hive, ada entity.EntityID) { g.hurt(h.Brood[0], 1, ada) },
	} {
		g, h, ada := nestRig(t)
		p := g.posOf(ada)
		holdAt(g, h, ada, p.X, p.Y, 120)
		strike(g, h, ada)
		if far := holdAt(g, h, ada, p.X, p.Y, 900); far <= 14 {
			t.Fatalf("%s struck: the brood went no farther than %d tiles", name, far)
		}
		if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
			t.Fatalf("%s struck: %d of %d insects hunt", name, hunting, len(h.Brood))
		}
		kill(g, ada) // nobody left to see
		def4Step(g, 3000, 60)
		if far, hunting := broodOut(g, h); hunting != 0 || far > 10 {
			t.Fatalf("%s struck: nobody in sight, yet %d insects hunt, up to %d tiles out", name, hunting, far)
		}
		atHome(t, g, h, name+" struck, nobody left")
	}
}

// TestHiveAngerSeesAnyone: a struck brood hunts on while it sees anyone,
// not only the colonist it is after: here one hidden in rock near by,
// while the other stands in plain sight on an islet. With both hidden it
// gives up.
func TestHiveAngerSeesAnyone(t *testing.T) {
	t.Parallel()
	for _, seen := range []bool{true, false} {
		g, h, ada := nestRig(t)
		bo, err := g.SpawnNamedPawn(h.X+16, h.Y+2, "Bo")
		if err != nil {
			t.Fatal(err)
		}
		ring(g, h.X+16, h.Y+2, terrain.Rock)
		p, moat := g.posOf(ada), terrain.DeepWater
		if !seen {
			moat = terrain.Rock
		}
		ring(g, p.X, p.Y, moat)
		who := []stand{{ada, p.X, p.Y}, {bo, h.X + 16, h.Y + 2}}
		g.damageBuilding(h.ID, 5)
		hold(g, h, 300, who...)
		for _, id := range h.Brood {
			if a := animalOf(g, id); a.Target != bo {
				t.Fatalf("insect %d is after %d, not the nearer Bo", id, a.Target)
			}
		}
		hold(g, h, 900, who...)
		if _, hunting := broodOut(g, h); seen && hunting != len(h.Brood) || !seen && hunting != 0 {
			t.Fatalf("somebody in sight: %v, and %d of %d insects hunt", seen, hunting, len(h.Brood))
		}
	}
}

// TestHiveAngerCountsLateSight: a colonist who comes into sight after the
// last look within the 600 ticks keeps the struck brood hunting.
func TestHiveAngerCountsLateSight(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	p := g.posOf(ada)
	ring(g, p.X, p.Y, terrain.Rock)
	for (uint64(g.clock.Now())+uint64(h.ID))%60 != 30 { // the hive looks at 0
		holdAt(g, h, ada, p.X, p.Y, 1)
	}
	g.damageBuilding(h.ID, 5)
	holdAt(g, h, ada, p.X, p.Y, 575) // the last look was at 570
	ring(g, p.X, p.Y, terrain.Soil)
	holdAt(g, h, ada, p.X, p.Y, 120)
	if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
		t.Fatalf("%d of %d insects hunt the colonist who came into sight", hunting, len(h.Brood))
	}
}

// down lays the insects ids downed, or lets them up.
func down(g *Game, on bool, ids ...entity.EntityID) {
	for _, id := range ids {
		a := animalOf(g, id)
		a.Downed, a.NextDecide = on, uint64(g.clock.Now())
		if on {
			a.NextDecide += 60 // unhurt, it would stand up on its next decision
		}
		g.animals.Set(id, a)
	}
}

// loneBug leaves hive h one insect, which decides 5 ticks after the hive
// looks, and never strolls of its own accord.
func loneBug(t *testing.T, g *Game, h *raid.Hive) entity.EntityID {
	t.Helper()
	for _, id := range h.Brood {
		g.removeAnimal(id)
	}
	for (g.entities.Next()+1-h.ID)%60 != 55 {
	}
	bug, err := g.SpawnAnimal("hive_beetle", h.X+1, h.Y)
	if err != nil {
		t.Fatal(err)
	}
	a := animalOf(g, bug)
	a.Dormant = true
	g.animals.Set(bug, a)
	h.Brood = []entity.EntityID{bug}
	g.raid.Hives.List()[0].Brood = []entity.EntityID{bug}
	return bug
}

// sinceLook is how many ticks ago hive h looked.
func sinceLook(g *Game, h raid.Hive) uint64 { return (uint64(g.clock.Now()) + uint64(h.ID)) % 60 }

// TestHiveGroundEndsWalk: a foe that leaves the hive's ground, with no
// other there, is dropped with the path to it: not a step more that way.
func TestHiveGroundEndsWalk(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	bug := loneBug(t, g, &h)
	for i := 0; animalOf(g, bug).Target != ada || sinceLook(g, h) != 3; i++ {
		if i > 200 {
			t.Fatal("the insect never went for the intruder")
		}
		holdAt(g, h, ada, h.X+10, h.Y, 1)
		a := animalOf(g, bug)
		a.NextThink = 1 << 62 // no stroll of its own
		g.animals.Set(bug, a)
	}
	if a := animalOf(g, bug); len(a.Path)-a.PathI < 3 {
		t.Fatalf("%d steps left on its way", len(a.Path)-a.PathI)
	}
	holdAt(g, h, ada, h.X+20, h.Y, 5)
	if a := animalOf(g, bug); a.Target != 0 || !a.Enraged(uint64(g.clock.Now())) {
		t.Fatalf("off the hive's ground, still its foe: target %d, manhunter until %d", a.Target, a.Manhunter)
	}
	at := g.posOf(bug)
	holdAt(g, h, ada, h.X+20, h.Y, 45)
	if p := g.posOf(bug); p != at {
		t.Fatalf("the insect walked on from %v to %v after a foe it had dropped", at, p)
	}
}

// TestHiveGroundEndsBash: an insect bashing a wall for a foe that then
// leaves the hive's ground leaves the wall for one it can reach.
func TestHiveGroundEndsBash(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	bareGround(g)
	far := g.posOf(ada)
	bo, err := g.SpawnNamedPawn(far.X, far.Y+2, "Bo")
	if err != nil {
		t.Fatal(err)
	}
	bug := loneBug(t, g, &h)
	eaiBox(t, g, h.X+7, h.Y-1, h.X+9, h.Y+1)
	away := stand{bo, far.X, far.Y + 2}
	for i := 0; g.wl.Rage.Bash[bug].X <= 0 || sinceLook(g, h) != 3; i++ {
		if i > 1500 {
			t.Fatal("the insect never bashed the wall")
		}
		hold(g, h, 1, stand{ada, h.X + 8, h.Y}, away)
	}
	wall := g.layerBldgAt(g.wl.Rage.Bash[bug].X, g.wl.Rage.Bash[bug].Y, construction.LayerObject)
	left, near := stand{ada, h.X + 20, h.Y}, stand{bo, h.X + 3, h.Y + 6}
	hold(g, h, 5, left, near)
	b, ok := g.bldgs.Get(wall)
	if !ok {
		t.Fatal("the wall fell too soon")
	}
	if a := animalOf(g, bug); a.Target != bo {
		t.Fatalf("the insect is after %d, not Bo %d", a.Target, bo)
	}
	hold(g, h, 400, left, near)
	if now, ok := g.bldgs.Get(wall); !ok || now.HP() != b.HP() {
		t.Fatalf("the insect went on bashing the wall (stands: %v, %d HP of %d)", ok, now.HP(), b.HP())
	}
	if g.lastHit[bo].Tick == 0 {
		t.Fatal("the insect never got to Bo")
	}
}

// TestHiveDestroyedWakesDowned: an insect asleep and downed as its hive is
// destroyed hunts once it is up again.
func TestHiveDestroyedWakesDowned(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	bug := h.Brood[0]
	down(g, true, bug)
	g.damageBuilding(h.ID, 1000)
	for range 120 {
		down(g, true, bug)
		def4Step(g, 1, 1)
	}
	if a := animalOf(g, bug); !a.Downed || len(g.raid.Hives.List()) != 0 {
		t.Fatalf("downed %v, %d hives", a.Downed, len(g.raid.Hives.List()))
	}
	down(g, false, bug)
	def4Step(g, 120, 1)
	if a := animalOf(g, bug); a.Dormant || a.Target != ada || !a.Enraged(uint64(g.clock.Now())) {
		t.Fatalf("up again: dormant %v, target %d, manhunter until %d", a.Dormant, a.Target, a.Manhunter)
	}
}

// TestHiveAngerOutlastsDowned: a struck brood all lying downed at a look of
// the hive keeps its deadline: one up again before then hunts on.
func TestHiveAngerOutlastsDowned(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	p := g.posOf(ada)
	ring(g, p.X, p.Y, terrain.Rock) // nobody in sight
	g.damageBuilding(h.ID, 5)
	for range 130 { // two looks
		down(g, true, h.Brood...)
		holdAt(g, h, ada, p.X, p.Y, 1)
		for _, id := range h.Brood {
			if !animalOf(g, id).Downed {
				t.Fatalf("insect %d stood up", id)
			}
		}
	}
	bug := h.Brood[0]
	for range 120 {
		down(g, false, bug)
		down(g, true, h.Brood[1:]...)
		holdAt(g, h, ada, p.X, p.Y, 1)
	}
	if a := animalOf(g, bug); !a.Enraged(uint64(g.clock.Now())) || a.Target != ada {
		t.Fatalf("up again, the insect hunts no one: manhunter until %d at %d, target %d", a.Manhunter, g.clock.Now(), a.Target)
	}
	down(g, false, h.Brood...)
	holdAt(g, h, ada, p.X, p.Y, 1500)
	atHome(t, g, h, "nobody seen since the blow")
}

// TestHiveDestroyedRousesBrood: a hive smashed at one blow leaves no
// insect asleep; they hunt for a day, not for good.
func TestHiveDestroyedRousesBrood(t *testing.T) {
	t.Parallel()
	g, h, _ := nestRig(t)
	g.damageBuilding(h.ID, 1000)
	def4Step(g, 120, 1)
	if len(g.raid.Hives.List()) != 0 {
		t.Fatal("the hive is gone")
	}
	now := uint64(g.clock.Now())
	for _, id := range h.Brood {
		if a := animalOf(g, id); a.Dormant || !a.Enraged(now) || a.Enraged(now+clock.TicksPerDay) {
			t.Fatalf("an insect of the fallen hive: dormant %v, manhunter until %d at %d", a.Dormant, a.Manhunter, now)
		}
	}
}
