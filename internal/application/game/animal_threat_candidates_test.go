// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/sim/entity"
)

func threatAnimal(t testing.TB, g *Game, species animal.Species, x, y int) entity.EntityID {
	t.Helper()
	id, err := g.spawnAnimal(species, x, y)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPredatorCandidatesStayCurrent(t *testing.T) {
	t.Parallel()
	g := feedField(40, 30)
	near := threatAnimal(t, g, animal.TimberWolf, 11, 10)
	far := threatAnimal(t, g, animal.TimberWolf, 14, 10)
	threatAnimal(t, g, animal.Cow, 10, 10)
	keep := func(id entity.EntityID, _ Position) bool {
		a := g.animals.Ref(id)
		return a != nil && !a.Tame && animal.DefOf(a.Species).Predator
	}
	check := func(want entity.EntityID) {
		t.Helper()
		got, p, ok := g.nearestWhere(10, 10, 8, ckPredator, keep)
		ref, rp, rok := g.nearestWhere(10, 10, 8, ckAnimal, keep)
		if got != want || got != ref || p != rp || ok != rok {
			t.Fatalf("candidate %d %v %v; scan %d %v %v; want %d", got, p, ok, ref, rp, rok, want)
		}
	}
	check(near)
	g.animals.Ref(near).Tame = true
	check(far)
	g.animals.Ref(near).Tame = false
	check(near)
	g.positions.Set(near, Position{X: 12, Y: 10})
	check(near)
	g.removeAnimal(near)
	check(far)
	newNear := threatAnimal(t, g, animal.TimberWolf, 10, 11)
	check(newNear)
	g.removeAnimal(far)
	g.removeAnimal(newNear)
	check(0)
}

func TestLiveThreatCandidatesTrackIntentAndPackRelations(t *testing.T) {
	t.Parallel()
	g := feedField(40, 30)
	pawn, err := g.SpawnNamedPawn(10, 10, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	cow := threatAnimal(t, g, animal.Cow, 12, 10)
	wolf := threatAnimal(t, g, animal.TimberWolf, 13, 10)
	check := func(want bool) {
		t.Helper()
		if got := g.combat.Strikes.Threatened(uint64(g.Tick())); got != want {
			t.Fatalf("threatened %v, want %v", got, want)
		}
	}
	check(false)
	a := g.animals.Ref(wolf)
	a.Mode, a.Target = animal.Attack, pawn
	check(true)
	near := combatRosters{g}.Near(10, 10, 8, combat.AttackingAnimals, nil)
	if len(near) != 1 || near[0].ID != wolf {
		t.Fatalf("attack candidates %+v", near)
	}
	a.Mode, a.Target = animal.Wander, 0
	check(false)
	a.Tame, a.Manhunter = true, uint64(g.Tick())+10
	check(true)
	a.Manhunter = 0
	check(false)
	g.ng.factions = []faction.Faction{{Relation: faction.Hostile}}
	g.worldS().visitGroups = []visit.Group{{ID: 1, Faction: 1, Members: []visit.Member{{ID: cow, Role: visit.RolePackAnimal}}}}
	check(true)
	g.animals.Ref(cow).Downed = true
	check(false)
	g.animals.Ref(cow).Downed = false
	g.ng.factions[0].Relation = faction.Neutral
	check(false)
	g.ng.factions[0].Relation = faction.Hostile
	g.worldS().visitGroups[0].Members[0].Departed = true
	check(false)
}

func BenchmarkDensePredatorSight(b *testing.B) {
	g := feedField(64, 64)
	for i := 0; i < 1000; i++ {
		threatAnimal(b, g, animal.Cow, 24+i%16, 24+(i/16)%16)
	}
	threatAnimal(b, g, animal.TimberWolf, 35, 35)
	keep := func(id entity.EntityID, _ Position) bool {
		a := g.animals.Ref(id)
		return a != nil && !a.Tame && animal.DefOf(a.Species).Predator
	}
	for _, tc := range []struct {
		name string
		kind uint8
	}{{"allAnimals", ckAnimal}, {"predatorGrid", ckPredator}} {
		b.Run(tc.name, func(b *testing.B) {
			g.nearestWhere(32, 32, 12, tc.kind, keep)
			b.ReportAllocs()
			for b.Loop() {
				g.nearestWhere(32, 32, 12, tc.kind, keep)
			}
		})
	}
}
