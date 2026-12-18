// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"

	"rimworld-go/internal/application/game/crowd"
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/application/game/mind"
	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/entity"
)

// Spatial indexes (40.4), proved on real game state against independent
// oracles: free functions copied from the scans the indexes replaced
// (HEAD 76566b7ed), never production code. Every test also drives the new
// API directly (crowd.Index, haul.Ground.Category), so it fails on a stub
// even where the swapped Game function would still pass through its scan.

// ---- oracles (HEAD copies) ----

// oracleRaiderAt is raids.go raiderAt at HEAD.
func oracleRaiderAt(g *Game, x, y int) entity.EntityID {
	for _, id := range g.raiderIDs {
		if p, ok := g.positions.Get(id); ok && p.X == x && p.Y == y {
			return id
		}
	}
	for _, id := range g.pawnIDs {
		if p, ok := g.positions.Get(id); ok && p.X == x && p.Y == y && mind.Hostile(g.breaks[id].kind) {
			return id
		}
	}
	return 0
}

// oracleThreatActive is incidents.go threatActive at HEAD.
func oracleThreatActive(g *Game, now uint64) bool {
	if standing, _ := g.Raiders(); standing > 0 {
		return true
	}
	for _, id := range g.animalIDs {
		if a, ok := g.animals.Get(id); ok && (animal.StateEnraged(a, now) || g.hostile(a)) {
			return true
		}
	}
	return false
}

// oracleHasEdible is tick.go hasEdible at HEAD.
func oracleHasEdible(g *Game, corpses bool) bool {
	for _, id := range g.itemIDs {
		st, ok := g.stacks.Get(id)
		if !ok || !st.Kind.IsFood() && !(corpses && animal.EdibleCorpse(st)) || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden {
			continue
		}
		if g.reserve.Free(id, st.Qty) <= 0 {
			continue
		}
		return true
	}
	return false
}

// oracleHaulCands is tick.go haulCands at HEAD, into a local slice.
func oracleHaulCands(g *Game, id entity.EntityID, k item.Kind) []entity.EntityID {
	var prio haulPrio
	var out []entity.EntityID
	for _, iid := range g.itemIDs {
		st := g.stacks.Ref(iid)
		if st == nil || st.Kind != k || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden || leftFound(st) || g.staysStored(iid, st, &prio) {
			continue
		}
		if free := g.reserve.FreeFor(id, iid, st.Qty); free > 0 && !g.postponedFor(id, job.Haul, iid, 0, 0) {
			out = append(out, iid)
		}
	}
	return out
}

// viaCategory is haulCands as W2 writes it: the category list of k's
// rank, filtered by the unchanged tests (so item-list order holds).
func viaCategory(g *Game, id entity.EntityID, k item.Kind) []entity.EntityID {
	var prio haulPrio
	var out []entity.EntityID
	g.idx.ground.Category(haulHost{g}, haul.CategoryOf(k), func(iid entity.EntityID) bool {
		st := g.stacks.Ref(iid)
		if st == nil || st.Kind != k || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden || leftFound(st) || g.staysStored(iid, st, &prio) {
			return true
		}
		if free := g.reserve.FreeFor(id, iid, st.Qty); free > 0 && !g.postponedFor(id, job.Haul, iid, 0, 0) {
			out = append(out, iid)
		}
		return true
	})
	return out
}

type crec struct {
	id   entity.EntityID
	kind uint8
	x, y int
}

// oracleList is the creatures in input (Ord) order: pawns, raiders, animals.
func oracleList(g *Game) []crec {
	var out []crec
	for k, ids := range [3][]entity.EntityID{g.pawnIDs, g.raiderIDs, g.animalIDs} {
		for _, id := range ids {
			if p, ok := g.positions.Get(id); ok {
				out = append(out, crec{id, crowd.Pawn << k, p.X, p.Y})
			}
		}
	}
	return out
}

// oracleWithin is every creature of kinds within Chebyshev r, ascending id.
func oracleWithin(g *Game, x, y, r int, kinds uint8) []entity.EntityID {
	var out []entity.EntityID
	for _, c := range oracleList(g) {
		if c.kind&kinds != 0 && weapon.Distance(x, y, c.x, c.y) <= r {
			out = append(out, c.id)
		}
	}
	slices.Sort(out)
	return out
}

// oracleNearest is the HEAD nearestWhere over the lists: least distance,
// ties to the lower id.
func oracleNearest(g *Game, x, y, r int, kinds uint8, keep func(entity.EntityID, int, int) bool) (entity.EntityID, bool) {
	var best entity.EntityID
	bestD := r + 1
	for _, c := range oracleList(g) {
		if c.kind&kinds == 0 {
			continue
		}
		d := weapon.Distance(x, y, c.x, c.y)
		if d > r || d > bestD || d == bestD && c.id > best {
			continue
		}
		if keep == nil || keep(c.id, c.x, c.y) {
			best, bestD = c.id, d
		}
	}
	return best, best != 0
}

// oracleAt is the first creature of one kind on a tile, in list order.
func oracleAt(g *Game, x, y int, kind uint8, keep func(entity.EntityID) bool) entity.EntityID {
	for _, c := range oracleList(g) {
		if c.kind == kind && c.x == x && c.y == y && (keep == nil || keep(c.id)) {
			return c.id
		}
	}
	return 0
}

// oracleInRoom is every creature of kinds in room rm, in list order.
func oracleInRoom(g *Game, rm int, kinds uint8) []entity.EntityID {
	var out []entity.EntityID
	for _, c := range oracleList(g) {
		if c.kind&kinds != 0 && g.roomAt(c.x, c.y) == rm {
			out = append(out, c.id)
		}
	}
	return out
}

// foeNow is the predicate threatActive asks of an animal.
func foeNow(g *Game, id entity.EntityID, now uint64) bool {
	a, ok := g.animals.Get(id)
	return ok && (animal.StateEnraged(a, now) || g.hostile(a))
}

// oracleFoes is the animals (animalIDs order) that are hostile now.
func oracleFoes(g *Game, now uint64) []entity.EntityID {
	var out []entity.EntityID
	for _, id := range g.animalIDs {
		if foeNow(g, id, now) {
			out = append(out, id)
		}
	}
	return out
}

// ---- fixtures ----

func ixHosts(g *Game) (crowdHost, crowdRooms, crowdFoes) {
	return crowdHost{g}, crowdRooms{g}, crowdFoes{g}
}

// crowdRaider puts a raider on (x, y) (spawnRaiderAt without a *testing.T).
func crowdRaider(tb testing.TB, g *Game, x, y int) entity.EntityID {
	tb.Helper()
	id := g.entities.Next()
	g.raiderIDs = append(g.raiderIDs, id)
	g.positions.Set(id, Position{X: x, Y: y})
	g.names.Set(id, "Krell")
	g.jobs.Set(id, job.Record{})
	g.need.Set(id, needs.NewFull())
	g.vital.Set(id, health.Record{Status: health.Alive})
	g.equip[id] = item.Rifle
	g.raiders[id] = raid.Raider{Arrived: uint64(g.clock.Now())}
	g.raiderPerson(id, 0)
	g.invalidateCreatures()
	return id
}

// crowdAnimal spawns an animal near (x, y).
func crowdAnimal(tb testing.TB, g *Game, s animal.Species, x, y int) entity.EntityID {
	tb.Helper()
	for ring := 0; ring < 100; ring++ { // the nearest walkable tile, by rings
		for dy := -ring; dy <= ring; dy++ {
			for dx := -ring; dx <= ring; dx++ {
				if max(dx, -dx, dy, -dy) != ring {
					continue
				}
				if id, err := g.SpawnAnimal(s.String(), x+dx, y+dy); err == nil {
					return id
				}
			}
		}
	}
	tb.Fatalf("no walkable tile near (%d, %d)", x, y)
	return 0
}

// crowdWorld is a 120x120 colony with two walled rooms, raiders and
// animals in a 40x40 corner (so tiles and distances tie often).
func crowdWorld(tb testing.TB, raiders, animals int) *Game {
	tb.Helper()
	g := NewColony(Config{Seed: 7, Width: 120, Height: 120})
	walledRoom(g, 10, 10, 16, 16)
	walledRoom(g, 20, 10, 24, 14)
	g.ensureRooms()
	for i := range raiders {
		crowdRaider(tb, g, 8+i%20, 8+i/20)
	}
	species := []animal.Species{animal.Deer, animal.Donkey, animal.TimberWolf}
	for i := range animals {
		crowdAnimal(tb, g, species[i%3], 5+i%30, 5+i/30)
	}
	return g
}

// shuffle moves every creature to a random tile of the 40x40 corner, with
// a third inside the two rooms.
func shuffle(g *Game, rng *rand.Rand) {
	spots := [][2]int{{12, 12}, {13, 15}, {22, 12}, {21, 13}, {16, 16}, {24, 14}}
	for _, c := range oracleList(g) {
		x, y := rng.IntN(40), rng.IntN(40)
		if rng.IntN(3) == 0 {
			s := spots[rng.IntN(len(spots))]
			x, y = s[0], s[1]
		}
		g.positions.Set(c.id, Position{X: x, Y: y})
	}
	g.invalidateCreatures()
}

func ids2(out *[]entity.EntityID) func(entity.EntityID, int, int) {
	return func(id entity.EntityID, _, _ int) { *out = append(*out, id) }
}

// ---- creatures ----

func TestCrowdMatchesScan(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 30, 90)
	h, _, _ := ixHosts(g)
	rng := rand.New(rand.NewPCG(1, 2))
	odd := func(id entity.EntityID, _, _ int) bool { return id%2 == 1 }
	for round := range 40 {
		shuffle(g, rng)
		ix := &crowd.Index{}
		for q := range 40 {
			x, y, r := rng.IntN(40), rng.IntN(40), rng.IntN(9)
			kinds := uint8(1 + rng.IntN(7))
			var got []entity.EntityID
			ix.Within(h, x, y, r, kinds, ids2(&got))
			if want := oracleWithin(g, x, y, r, kinds); !slices.Equal(got, want) {
				t.Fatalf("round %d q %d Within(%d,%d,r%d,k%d) = %v, want %v", round, q, x, y, r, kinds, got, want)
			}
			for _, keep := range []func(entity.EntityID, int, int) bool{nil, odd} {
				id, _, _, ok := ix.Nearest(h, x, y, r, kinds, keep)
				wid, wok := oracleNearest(g, x, y, r, kinds, keep)
				if id != wid || ok != wok {
					t.Fatalf("round %d q %d Nearest(%d,%d,r%d,k%d) = %d,%v want %d,%v", round, q, x, y, r, kinds, id, ok, wid, wok)
				}
			}
			for _, k := range []uint8{crowd.Pawn, crowd.Raider, crowd.Animal} {
				if id, want := ix.At(h, x, y, k, nil), oracleAt(g, x, y, k, nil); id != want {
					t.Fatalf("round %d At(%d,%d,k%d) = %d, want %d", round, x, y, k, id, want)
				}
			}
		}
	}
}

// TestCrowdBorderMove: a creature that stepped one tile across a bucket
// border since the rebuild (same tick) is still found where it stands.
func TestCrowdBorderMove(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 4, 6)
	h, _, _ := ixHosts(g)
	ix := &crowd.Index{}
	ix.Within(h, 0, 0, 1, crowd.All, func(entity.EntityID, int, int) {}) // build
	for _, c := range oracleList(g) {
		g.positions.Set(c.id, Position{X: 7, Y: 7}) // bucket (0,0)
	}
	ix = &crowd.Index{}
	ix.Within(h, 0, 0, 1, crowd.All, func(entity.EntityID, int, int) {}) // build with all at the border
	for _, c := range oracleList(g) {
		g.positions.Set(c.id, Position{X: 8, Y: 8}) // one step: bucket (1,1)
	}
	var got []entity.EntityID
	ix.Within(h, 8, 8, 0, crowd.All, ids2(&got))
	if want := oracleWithin(g, 8, 8, 0, crowd.All); len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("after a border step Within = %v, want %v", got, want)
	}
	if id, want := ix.At(h, 8, 8, crowd.Raider, nil), oracleAt(g, 8, 8, crowd.Raider, nil); id == 0 || id != want {
		t.Fatalf("At after the step = %d, want %d", id, want)
	}
}

func TestRoomListsMatchScan(t *testing.T) { // not parallel: AllocsPerRun
	g := crowdWorld(t, 20, 60)
	h, rm, _ := ixHosts(g)
	rng := rand.New(rand.NewPCG(3, 4))
	a, b := g.roomAt(12, 12), g.roomAt(22, 12)
	if a < 0 || b < 0 || a == b {
		t.Fatalf("rooms %d %d", a, b)
	}
	ix := &crowd.Index{}
	for round := range 30 {
		shuffle(g, rng) // moves creatures with no Invalidate: the room key must catch it
		for _, room := range []int{a, b} {
			for _, kinds := range []uint8{crowd.All, crowd.Pawn, crowd.Raider | crowd.Animal} {
				var got []entity.EntityID
				ix.InRoom(h, rm, room, kinds, ids2(&got))
				if want := oracleInRoom(g, room, kinds); !slices.Equal(got, want) {
					t.Fatalf("round %d room %d kinds %d: %v, want %v", round, room, kinds, got, want)
				}
			}
		}
	}
	if len(oracleInRoom(g, a, crowd.All))+len(oracleInRoom(g, b, crowd.All)) == 0 {
		t.Fatal("no creature ended up in a room: the test proves nothing")
	}
	// steady state: a repeated query allocates nothing
	if n := testing.AllocsPerRun(20, func() { ix.InRoom(h, rm, a, crowd.All, func(entity.EntityID, int, int) {}) }); n != 0 {
		t.Fatalf("InRoom allocates %v per query", n)
	}
}

func TestRaiderAtMatchesScan(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 20, 10)
	h, _, _ := ixHosts(g)
	pawns := g.pawnIDs
	// two raiders on one tile: the first in raiderIDs wins
	g.positions.Set(g.raiderIDs[3], Position{X: 20, Y: 20})
	g.positions.Set(g.raiderIDs[2], Position{X: 20, Y: 20})
	// a berserk colonist, alone on a tile, and one sharing a raider's tile
	g.breaks[pawns[0]] = breakState{kind: mentalbreak.Berserk}
	g.positions.Set(pawns[0], Position{X: 25, Y: 25})
	g.breaks[pawns[1]] = breakState{kind: mentalbreak.MurderousRage}
	g.positions.Set(pawns[1], Position{X: 20, Y: 20})
	// a calm colonist on a tile of its own is no target
	g.positions.Set(pawns[2], Position{X: 26, Y: 26})
	g.invalidateCreatures()
	ix := &crowd.Index{}
	hostilePawn := func(id entity.EntityID) bool { return mind.Hostile(g.breaks[id].kind) }
	seen := map[entity.EntityID]bool{}
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			want := oracleRaiderAt(g, x, y)
			got := ix.At(h, x, y, crowd.Raider, nil)
			if got == 0 {
				got = ix.At(h, x, y, crowd.Pawn, hostilePawn)
			}
			if got != want {
				t.Fatalf("(%d,%d): index %d, scan %d", x, y, got, want)
			}
			if g.raiderAt(x, y) != want {
				t.Fatalf("(%d,%d): raiderAt %d, scan %d", x, y, g.raiderAt(x, y), want)
			}
			seen[want] = true
		}
	}
	if oracleRaiderAt(g, 20, 20) != g.raiderIDs[2] || !seen[pawns[0]] {
		t.Fatalf("fixture: want the first raider on the shared tile and the berserk pawn found, got %d / %v", oracleRaiderAt(g, 20, 20), seen[pawns[0]])
	}
}

// ---- foes ----

// foesNow is the candidate list filtered by the threat predicate.
func foesNow(g *Game, ix *crowd.Index, now uint64) []entity.EntityID {
	h, _, f := ixHosts(g)
	var out []entity.EntityID
	for _, id := range ix.FoeIDs(h, f) {
		if foeNow(g, id, now) {
			out = append(out, id)
		}
	}
	return out
}

// checkFoes: the filtered list equals the oracle (same ids, animalIDs
// order) and threatActive agrees with its scan.
func checkFoes(t *testing.T, g *Game, ix *crowd.Index, wantAny bool, when string) {
	t.Helper()
	now := uint64(g.clock.Now())
	want := oracleFoes(g, now)
	if got := foesNow(g, ix, now); !slices.Equal(got, want) {
		t.Fatalf("%s: FoeIDs foes %v, scan %v", when, got, want)
	}
	if got, scan := g.threatActive(now), oracleThreatActive(g, now); got != scan || scan != wantAny {
		t.Fatalf("%s: threatActive %v, scan %v, want %v", when, got, scan, wantAny)
	}
}

func TestThreatActiveMatchesScan(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 0, 40)
	pawn := g.pawnIDs[0]
	ix := &crowd.Index{}
	checkFoes(t, g, ix, false, "calm map")
	// a dead animal in Attack mode on a colonist: threatActive does not
	// exclude it, so neither may the candidate list
	wolf := crowdAnimal(t, g, animal.TimberWolf, 50, 50)
	a, _ := g.animals.Get(wolf)
	a.Mode, a.Target, a.Injury = animal.Attack, pawn, 1<<20
	g.animals.Set(wolf, a)
	if !animal.StateDead(a) {
		t.Fatal("fixture: the wolf must be dead")
	}
	checkFoes(t, g, ix, oracleThreatActive(g, uint64(g.clock.Now())), "dead attacker")
	// a live one
	a.Injury = 0
	g.animals.Set(wolf, a)
	checkFoes(t, g, ix, true, "live attacker")
	if got := foesNow(g, ix, uint64(g.clock.Now())); !slices.Contains(got, wolf) {
		t.Fatalf("the attacking wolf is not among %v", got)
	}
	// it stops attacking
	a.Mode, a.Target = animal.Wander, 0
	g.animals.Set(wolf, a)
	checkFoes(t, g, ix, false, "calm again")
	// a standing raider alone makes it active
	crowdRaider(t, g, 60, 60)
	checkFoes(t, g, ix, true, "raider")
}

// TestFoesExpireWithoutWrite: a tame animal's manhunter rage runs out with
// the clock and no write; the list may still hold it, the answer must not.
func TestFoesExpireWithoutWrite(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 0, 10)
	pawn := g.pawnIDs[0]
	d := crowdAnimal(t, g, animal.Donkey, 60, 60)
	a, _ := g.animals.Get(d)
	now := uint64(g.clock.Now())
	a.Tame, a.Mode, a.Target, a.Manhunter = true, animal.Attack, pawn, now+5
	g.animals.Set(d, a)
	ix := &crowd.Index{}
	checkFoes(t, g, ix, true, "manhunter active")
	ver := g.animals.ThreatVer()
	g.clock.Advance(6)
	if g.animals.ThreatVer() != ver {
		t.Fatal("the clock moved ThreatVer")
	}
	checkFoes(t, g, ix, false, "manhunter expired")
	// a calm tame animal that was never a foe stays out of the answer
	if len(foesNow(g, ix, uint64(g.clock.Now()))) != 0 {
		t.Fatal("an expired manhunter still answers")
	}
}

// TestFoesFollowThinkLoop: an animal that turns Attack through the think
// loop's write-back (Assign, not Set) after a foe build in the same tick is
// found by the next query.
func TestFoesFollowThinkLoop(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 0, 30)
	pawn := g.pawnIDs[0]
	wolf := crowdAnimal(t, g, animal.TimberWolf, 70, 70)
	ix := &crowd.Index{}
	checkFoes(t, g, ix, false, "phaseAI build")
	s, _ := g.animals.Get(wolf)
	s.Mode, s.Target = animal.Attack, pawn
	g.animals.Assign(wolf, g.animals.Ref(wolf), s) // phaseAnimals, same tick
	checkFoes(t, g, ix, true, "after the think loop's Assign")
	if got := foesNow(g, ix, uint64(g.clock.Now())); !slices.Equal(got, []entity.EntityID{wolf}) {
		t.Fatalf("foes %v, want [%d]", got, wolf)
	}
}

// TestFoesFollowTurnHostile: a visitor's pack animal fights for a group
// that turns hostile; the answers follow with no extra write.
func TestFoesFollowTurnHostile(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 0, 10)
	guest := crowdRaider(t, g, 40, 40)
	r := g.raiders[guest]
	r.Leaving = true
	g.raiders[guest] = r
	g.setWhere(guest, whereVisitor)
	pack := crowdAnimal(t, g, animal.Donkey, 42, 40)
	g.worldS().visitGroups = append(g.worldS().visitGroups, visit.Group{ID: 1, Members: []visit.Member{
		{ID: guest, Role: visit.RoleVisitor}, {ID: pack, Role: visit.RolePackAnimal}}})
	// the pack animal attacks the visitor: hostile while it is a visitor
	s, _ := g.animals.Get(pack)
	s.Mode, s.Target = animal.Attack, guest
	g.animals.Set(pack, s)
	g.invalidateCreatures()
	ix := &crowd.Index{}
	if !g.visitor(guest) {
		t.Fatal("fixture: guest must be a visitor")
	}
	checkFoes(t, g, ix, true, "visitor under attack")
	visitTurning{g}.TurnHostile(guest, uint64(g.clock.Now()))
	if g.visitor(guest) {
		t.Fatal("TurnHostile left a visitor")
	}
	checkFoes(t, g, ix, oracleThreatActive(g, uint64(g.clock.Now())), "after TurnHostile")
	if standing, _ := g.Raiders(); standing != 1 {
		t.Fatalf("a turned visitor is a standing raider, got %d", standing)
	}
	// the pack animal departs and calms: the group member stays a candidate
	// at most; the answers still equal the scan
	s.Mode, s.Target = animal.Wander, 0
	g.animals.Set(pack, s)
	g.worldS().visitGroups[0].Members[1].Departed = true
	g.invalidateCreatures()
	checkFoes(t, g, ix, true, "pack departed, raider standing")
}

func TestFoesNearMatchesScan(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 12, 60)
	h, _, f := ixHosts(g)
	pawn := g.pawnIDs[0]
	rng := rand.New(rand.NewPCG(5, 6))
	for i := 0; i < len(g.animalIDs); i += 5 {
		s, _ := g.animals.Get(g.animalIDs[i])
		s.Mode, s.Target = animal.Attack, pawn
		g.animals.Set(g.animalIDs[i], s)
	}
	for round := range 20 {
		shuffle(g, rng)
		ix := &crowd.Index{}
		for q := range 20 {
			x, y, r := rng.IntN(40), rng.IntN(40), 1+rng.IntN(9)
			now := uint64(g.clock.Now())
			var got []entity.EntityID
			ix.NearFoes(h, f, x, y, r, crowd.Animal, func(id entity.EntityID, _, _ int) bool {
				if foeNow(g, id, now) {
					got = append(got, id)
				}
				return true
			})
			slices.Sort(got)
			var want []entity.EntityID
			for _, id := range oracleWithin(g, x, y, r, crowd.Animal) {
				if foeNow(g, id, now) {
					want = append(want, id)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("round %d q %d NearFoes animals (%d,%d,r%d) = %v, want %v", round, q, x, y, r, got, want)
			}
			var raiders []entity.EntityID
			ix.NearFoes(h, f, x, y, r, crowd.Raider, func(id entity.EntityID, _, _ int) bool { raiders = append(raiders, id); return true })
			slices.Sort(raiders)
			if wr := oracleWithin(g, x, y, r, crowd.Raider); !slices.Equal(raiders, wr) {
				t.Fatalf("round %d q %d NearFoes raiders = %v, want %v", round, q, raiders, wr)
			}
		}
	}
}

// ---- items ----

func foodKind(t testing.TB) item.Kind {
	t.Helper()
	for k := range item.Kind(item.CoreKinds) {
		if k.IsFood() && k.Category() == "Food" {
			return k
		}
	}
	t.Fatal("no food kind")
	return 0
}

// edibleVia is hasEdible as W2 writes it, over the category lists.
func edibleVia(g *Game, corpses bool) bool {
	found := false
	free := func(id entity.EntityID, ok func(item.Stack) bool) bool {
		st, has := g.stacks.Get(id)
		if !has || !ok(st) || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden || g.reserve.Free(id, st.Qty) <= 0 {
			return true
		}
		found = true
		return false
	}
	g.idx.ground.Category(haulHost{g}, item.CategoryRank("Food"), func(id entity.EntityID) bool {
		return free(id, func(st item.Stack) bool { return st.Kind.IsFood() })
	})
	if !found && corpses {
		g.idx.ground.Category(haulHost{g}, haul.CategoryOf(item.CorpseAnimal), func(id entity.EntityID) bool {
			return free(id, animal.EdibleCorpse)
		})
	}
	return found
}

func TestHasEdibleMatchesScan(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 3, Width: 60, Height: 60})
	food := foodKind(t)
	check := func(when string, want bool, wantCorpse bool) {
		t.Helper()
		for _, c := range []bool{false, true} {
			w := want
			if c {
				w = wantCorpse
			}
			if got := oracleHasEdible(g, c); got != w {
				t.Fatalf("%s: oracle(%v) = %v, want %v", when, c, got, w)
			}
			if got := g.hasEdible(c); got != w {
				t.Fatalf("%s: hasEdible(%v) = %v, want %v", when, c, got, w)
			}
			if got := edibleVia(g, c); got != w {
				t.Fatalf("%s: category lists(%v) = %v, want %v", when, c, got, w)
			}
		}
	}
	check("empty map", false, false)
	if _, err := g.SpawnStack(item.Wood, 20, 5, 5); err != nil {
		t.Fatal(err)
	}
	check("only wood", false, false)
	fid, _ := g.SpawnStack(food, 4, 6, 6)
	st, _ := g.stacks.Get(fid)
	st.Forbidden = true
	g.putStack(fid, st)
	check("forbidden food", false, false)
	st.Forbidden, st.Carrier = false, 9001
	g.putStack(fid, st)
	check("carried food", false, false)
	cid, _ := g.SpawnStack(item.CorpseAnimal, 1, 7, 7)
	check("a fresh carcass", false, true)
	cs, _ := g.stacks.Get(cid)
	cs.Rot = 1 << 30
	g.putStack(cid, cs)
	if animal.EdibleCorpse(cs) {
		t.Fatal("fixture: the carcass must be rotten")
	}
	check("a rotten carcass", false, false)
	st.Carrier = 0
	g.putStack(fid, st)
	check("free food", true, true)
	st.Qty = 0
	g.putStack(fid, st)
	check("emptied food", false, false)
	st.Qty = 3
	g.putStack(fid, st)
	check("food again", true, true)
	g.itemIDs = slices.DeleteFunc(g.itemIDs, func(id entity.EntityID) bool { return id == fid })
	g.stacks.Delete(fid)
	g.idx.ground.Moved()
	check("food gone", false, false)
}

func TestHaulCandsMatchesScanOrder(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 7, Width: 120, Height: 120})
	rng := rand.New(rand.NewPCG(7, 8))
	kinds := []item.Kind{item.Wood, item.Stone, foodKind(t), item.Components, item.Rifle, item.CorpseAnimal}
	for i := range 300 {
		k := kinds[rng.IntN(len(kinds))]
		id, err := g.SpawnStack(k, 1+rng.IntN(30), rng.IntN(120), rng.IntN(120))
		if err != nil {
			t.Fatal(err)
		}
		if i%11 == 0 { // forbidden, carried, empty
			st, _ := g.stacks.Get(id)
			switch i % 3 {
			case 0:
				st.Forbidden = true
			case 1:
				st.Carrier = g.pawnIDs[0]
			default:
				st.Qty = 0
			}
			g.putStack(id, st)
		}
	}
	for _, k := range kinds {
		want := oracleHaulCands(g, g.pawnIDs[0], k)
		if got := viaCategory(g, g.pawnIDs[0], k); !slices.Equal(got, want) {
			t.Fatalf("%v: category lists %v, scan %v", k, got, want)
		}
		haulCands(g, g.pawnIDs[0], k)
		var cands []entity.EntityID
		for _, c := range g.haul.cands {
			cands = append(cands, c.ID)
		}
		if !slices.Equal(cands, want) {
			t.Fatalf("%v: haulCands %v, scan %v", k, cands, want)
		}
	}
	// the order is item-list order: shuffle two stacks and ask again
	g.itemIDs[0], g.itemIDs[len(g.itemIDs)-1] = g.itemIDs[len(g.itemIDs)-1], g.itemIDs[0]
	g.idx.ground.Moved()
	k := kinds[0]
	if got, want := viaCategory(g, g.pawnIDs[0], k), oracleHaulCands(g, g.pawnIDs[0], k); !slices.Equal(got, want) {
		t.Fatalf("after a reorder: %v, scan %v", got, want)
	}
}

// scanCategory is the item-list scan the category lists replace.
func scanCategory(g *Game, cat int) []entity.EntityID {
	var out []entity.EntityID
	for _, id := range g.itemIDs {
		if st, ok := g.stacks.Get(id); ok && st.Carrier == 0 && item.CategoryRank(st.Kind.Category()) == cat {
			out = append(out, id)
		}
	}
	return out
}

func gatherCategory(g *Game, cat int) []entity.EntityID {
	var out []entity.EntityID
	g.idx.ground.Category(haulHost{g}, cat, func(id entity.EntityID) bool { out = append(out, id); return true })
	return out
}

func TestCategoryFollowsKindChange(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 3, Width: 40, Height: 40})
	food := foodKind(t)
	foodRank, corpseRank := haul.CategoryOf(food), haul.CategoryOf(item.CorpseHuman)
	a, _ := g.SpawnStack(item.Wood, 5, 3, 3)
	c, _ := g.SpawnStack(item.CorpseHuman, 1, 4, 4)
	check := func(when string) {
		t.Helper()
		for cat := range len(item.Categories()) + 1 {
			if got, want := gatherCategory(g, cat), scanCategory(g, cat); !slices.Equal(got, want) {
				t.Fatalf("%s: category %d = %v, scan %v", when, cat, got, want)
			}
		}
	}
	check("spawned")
	if len(gatherCategory(g, corpseRank)) != 1 {
		t.Fatal("the corpse is not in its category")
	}
	// the casket path: a corpse turns to bones in place
	st, _ := g.stacks.Get(c)
	st.Kind = item.Bones
	g.putStack(c, st)
	check("corpse to bones")
	// a change across categories
	st, _ = g.stacks.Get(a)
	st.Kind = food
	g.putStack(a, st)
	check("wood to food")
	if got := gatherCategory(g, foodRank); !slices.Contains(got, a) {
		t.Fatalf("food category %v lacks %d after the change", got, a)
	}
	// a pickup and a drop
	st.Carrier = 9001
	g.putStack(a, st)
	check("picked up")
	st.Carrier, st.X, st.Y = 0, 9, 9
	g.putStack(a, st)
	check("put down elsewhere")
}

func TestNearCategoryOffMap(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 3, Width: 40, Height: 40})
	rng := rand.New(rand.NewPCG(9, 10))
	kinds := []item.Kind{item.Wood, foodKind(t), item.Rifle}
	for range 120 {
		id := g.entities.Next()
		g.itemIDs = append(g.itemIDs, id)
		x, y := rng.IntN(60)-10, rng.IntN(60)-10 // some stacks lie off the map
		g.putStack(id, item.Stack{Kind: kinds[rng.IntN(len(kinds))], Qty: 1, X: x, Y: y})
	}
	for q := range 200 {
		cat := haul.CategoryOf(kinds[rng.IntN(len(kinds))])
		x, y, r := rng.IntN(60)-10, rng.IntN(60)-10, rng.IntN(12)
		var want, got []entity.EntityID
		for _, id := range scanCategory(g, cat) {
			if st, _ := g.stacks.Get(id); weapon.Distance(x, y, st.X, st.Y) <= r {
				want = append(want, id)
			}
		}
		g.idx.ground.NearCategory(haulHost{g}, cat, x, y, r, func(id entity.EntityID) bool { got = append(got, id); return true })
		if !slices.Equal(got, want) {
			t.Fatalf("q %d NearCategory(cat %d,(%d,%d),r%d) = %v, want %v", q, cat, x, y, r, got, want)
		}
	}
}

// ---- load ----

func TestIndexesRebuiltAfterLoad(t *testing.T) {
	t.Parallel()
	g := crowdWorld(t, 8, 30)
	pawn := g.pawnIDs[0]
	wolf := crowdAnimal(t, g, animal.TimberWolf, 50, 50)
	s, _ := g.animals.Get(wolf)
	s.Mode, s.Target = animal.Attack, pawn
	g.animals.Set(wolf, s)
	for i := range 40 {
		if _, err := g.SpawnStack([]item.Kind{item.Wood, foodKind(t), item.Rifle}[i%3], 3, 20+i%15, 20+i/15); err != nil {
			t.Fatal(err)
		}
	}
	h1, _, f1 := ixHosts(g)
	ix := &crowd.Index{}
	var before []entity.EntityID
	ix.Within(h1, 20, 20, 30, crowd.All, ids2(&before))
	if len(foesNow(g, ix, uint64(g.clock.Now()))) == 0 || len(gatherCategory(g, 0)) == 0 {
		t.Fatal("fixture: nothing to index")
	}
	_ = f1
	var buf bytes.Buffer
	if err := g.Save(&buf, "idx"); err != nil {
		t.Fatal(err)
	}
	g2, _, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	// the old index, shown the loaded game, must not answer from the old one
	h2, _, _ := ixHosts(g2)
	var after []entity.EntityID
	ix.Within(h2, 20, 20, 30, crowd.All, ids2(&after))
	if want := oracleWithin(g2, 20, 20, 30, crowd.All); !slices.Equal(after, want) || len(want) == 0 {
		t.Fatalf("stale index over a loaded game: %v, scan %v", after, want)
	}
	checkFoes(t, g2, ix, true, "loaded game, reused index")
	checkFoes(t, g2, &crowd.Index{}, true, "loaded game, fresh index")
	// the loaded game's own ground, and the old one shown the new host
	for cat := range len(item.Categories()) + 1 {
		if got, want := gatherCategory(g2, cat), scanCategory(g2, cat); !slices.Equal(got, want) {
			t.Fatalf("after Load category %d = %v, scan %v", cat, got, want)
		}
		var cross []entity.EntityID
		g.idx.ground.Category(haulHost{g2}, cat, func(id entity.EntityID) bool { cross = append(cross, id); return true })
		if want := scanCategory(g2, cat); !slices.Equal(cross, want) {
			t.Fatalf("old ground over the loaded store, category %d = %v, scan %v", cat, cross, want)
		}
	}
}
