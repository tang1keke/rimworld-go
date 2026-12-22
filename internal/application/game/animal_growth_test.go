// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/travel"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// kids is a field with n tame goats short ticks from adulthood.
func kids(t *testing.T, n int, short uint64) (*Game, []entity.EntityID) {
	t.Helper()
	g := feedField(30, 20)
	adult := uint64(animal.LifeOf(animal.Goat).AdultDays) * clock.TicksPerDay
	advance(g, adult+2*clock.TicksPerDay)
	var ids []entity.EntityID
	for i := range n {
		id := spawnSexed(t, g, "goat", 6+3*i, 10, true, true, "Kid")
		setAnimal(g, id, func(a *animal.State) {
			a.Born, a.Rest, a.NextThink = animal.BornAt(uint64(g.Tick()), adult-short), animal.Full, 1<<40
		})
		ids = append(ids, id)
	}
	return g, ids
}

func starve(g *Game, id entity.EntityID) { setAnimal(g, id, func(a *animal.State) { a.Food = 0 }) }

// wiki: Animals (FOOD-3): a starving young animal stops growing. Its age
// goes on, a save keeps the delay, and food restarts growth.
func TestHungerDelaysMaturityAcrossSave(t *testing.T) {
	t.Parallel()
	g, ids := kids(t, 3, 2)
	fed, kid, old := ids[0], ids[1], ids[2]
	keepFed(g, fed)
	starve(g, kid)
	setAnimal(g, old, func(a *animal.State) { a.Born, a.Food = 0, 0 })
	g.Step(4)
	if v := viewOf(g, fed); !v.Adult || animalOf(g, fed).GrowthLost != 0 {
		t.Fatalf("a fed animal's growth changed: %+v", v)
	}
	if v := viewOf(g, old); !v.Adult || animalOf(g, old).GrowthLost != 0 {
		t.Fatalf("an adult of unknown age changed: %+v", v)
	}
	v := viewOf(g, kid)
	if v.Adult || v.Scale >= 1 || v.Product != "" || v.AgeDays != animal.LifeOf(animal.Goat).AdultDays {
		t.Fatalf("a starving juvenile of adult age: %+v", v)
	}
	h := saveLoad(t, g)
	if animalOf(h, kid).GrowthLost != animalOf(g, kid).GrowthLost || viewOf(h, kid).Adult {
		t.Fatalf("reload lost the delay: %+v", viewOf(h, kid))
	}
	keepFed(h, kid)
	h.Step(3)
	if v := viewOf(h, kid); !v.Adult || v.Scale != 1 || v.Product == "" {
		t.Fatalf("food did not finish growth: %+v", v)
	}
}

// A species without needs is never hungry.
func TestNeedsFreeSpeciesKeepGrowing(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	advance(g, 10*clock.TicksPerDay)
	id, err := g.SpawnAnimal("glimmerstag", 12, 10)
	if err != nil {
		t.Fatal(err)
	}
	setAnimal(g, id, func(a *animal.State) { a.Born, a.Food = animal.BornAt(uint64(g.Tick()), clock.TicksPerDay), 0 })
	g.Step(8)
	if a := animalOf(g, id); a.GrowthLost != 0 {
		t.Fatalf("lost %d quarter ticks of growth", a.GrowthLost)
	}
}

// Auto-slaughter counts a delayed juvenile as young, and still culls by
// age: hunger does not make the older of two adults the younger.
func TestAutoSlaughterReadsGrowthForStageAndAgeForOrder(t *testing.T) {
	t.Parallel()
	g, ids := kids(t, 3, 0)
	delayed, older, younger := ids[0], ids[1], ids[2]
	setAnimal(g, delayed, func(a *animal.State) { a.GrowthLost = 4 * clock.TicksPerDay })
	setAnimal(g, older, func(a *animal.State) {
		a.Born -= 2 * clock.TicksPerDay
		a.GrowthLost = 4 * clock.TicksPerDay
		a.GrowthLost += 2 * clock.TicksPerDay // grown a day and a half less than its age
	})
	for _, id := range ids {
		keepFed(g, id)
	}
	if v := viewOf(g, delayed); v.Adult || v.CullCategory != 4 {
		t.Fatalf("delayed juvenile: %+v", v)
	}
	applyNow(g, command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: -1, X: -1, Y: 1, X2: -1, Y2: -1})
	g.herdOf().Auto.Check()
	if animalOf(g, delayed).Designated || animalOf(g, younger).Designated || !animalOf(g, older).Designated {
		t.Fatal("one adult over the cap: the older one goes, the delayed juvenile is not an adult")
	}
}

// Off the map no needs run, so nothing is missed: an animal keeps the growth
// it had lost and grows with its age, as a pregnancy does.
func TestGrowthOffTheMap(t *testing.T) {
	t.Parallel()
	hold := func(b travel.Beast) travel.Hold { return travel.Hold{Animals: []travel.Beast{b}} }
	for _, c := range []struct {
		name string
		save func(travel.Beast) *travel.Save // nil: the stash
		read func(*travel.Save) animal.State
	}{
		{"stash", nil, nil},
		{"pod", func(b travel.Beast) *travel.Save {
			return &travel.Save{Holds: []travel.PodHold{{Pod: 99, Hold: hold(b)}}}
		}, func(s *travel.Save) animal.State { return s.Holds[0].Hold.Animals[0].State }},
		{"caravan", func(b travel.Beast) *travel.Save {
			return &travel.Save{Cargo: []travel.CaravanCargo{{Caravan: 99, Hold: hold(b)}}}
		}, func(s *travel.Save) animal.State { return s.Cargo[0].Hold.Animals[0].State }},
		{"flight", func(b travel.Beast) *travel.Save {
			return &travel.Save{Flights: []travel.Flight{{ID: 99, Arrive: 1 << 60, Load: hold(b)}}}
		}, func(s *travel.Save) animal.State { return s.Flights[0].Load.Animals[0].State }},
		{"rope", func(b travel.Beast) *travel.Save {
			return &travel.Save{Roped: []travel.RopedBeast{{Hauler: 99, Beast: b}}}
		}, func(s *travel.Save) animal.State { return s.Roped[0].Beast.State }},
	} {
		t.Run(c.name, func(t *testing.T) {
			g, ids := kids(t, 1, 2)
			id := ids[0]
			starve(g, id)
			g.Step(4)
			before := animalOf(g, id)
			if c.save == nil {
				if !g.stashPawn(id, 99) {
					t.Fatal("cannot stash the animal")
				}
			} else {
				g.removeAnimal(id)
				g.worldS().ax9 = travel.Import(c.save(travel.Beast{ID: id, State: before}))
			}
			h := saveLoad(t, g)
			var a animal.State
			if c.save == nil {
				a = *h.worldSt.stashed[0].Beast
			} else {
				a = c.read(h.worldSt.ax9.Export())
			}
			now, cal := uint64(h.Tick()), h.clock.Calendar()
			if a.GrowthLost != before.GrowthLost || a.GrowthLost == 0 || a.Grown(now, cal) || !a.Grown(now+2, cal) {
				t.Fatalf("lost %d, was %d; grown now %v, two ticks on %v", a.GrowthLost, before.GrowthLost, a.Grown(now, cal), a.Grown(now+2, cal))
			}
		})
	}
}

// An animal of adult age that hunger kept small is treated as one of its
// growth: every rule that reads a life stage or size gives both the same.
func TestDelayedJuvenileIsTreatedAsItsGrowth(t *testing.T) {
	t.Parallel()
	g := feedField(40, 20)
	advance(g, 100*clock.TicksPerDay)
	pair := func(s string, x int) (delayed, young entity.EntityID) {
		const growth = 2 * clock.TicksPerDay
		delayed, young = spawnSexed(t, g, s, x, 10, true, true, "Delayed"), spawnSexed(t, g, s, x+3, 10, true, true, "Young")
		now := uint64(g.Tick())
		setAnimal(g, delayed, func(a *animal.State) {
			a.Born, a.GrowthLost = animal.BornAt(now, 50*clock.TicksPerDay), 4*(50*clock.TicksPerDay-growth)
		})
		setAnimal(g, young, func(a *animal.State) { a.Born = animal.BornAt(now, growth) })
		for _, id := range []entity.EntityID{delayed, young} {
			setAnimal(g, id, func(a *animal.State) { a.Food, a.Rest, a.NextThink = animal.Full, animal.Full, 1<<40 })
		}
		return delayed, young
	}
	same := func(what string, delayed, young int) {
		t.Helper()
		if delayed != young {
			t.Errorf("%s: %d for the delayed animal, %d for the young one", what, delayed, young)
		}
	}
	goat, kid := pair("goat", 6)
	dog, pup := pair("husky", 20)
	now, cal := uint64(g.Tick()), g.clock.Calendar()

	v, w := viewOf(g, goat), viewOf(g, kid)
	if v.Adult || v.Stage != w.Stage || v.Scale != w.Scale || v.CullCategory != w.CullCategory || v.AgeDays != 50 || w.AgeDays != 2 {
		t.Errorf("view: %+v and %+v", v, w)
	}
	same("butcher yield", animal.CorpseYieldOf(animalOf(g, goat), now, true, cal), animal.CorpseYieldOf(animalOf(g, kid), now, true, cal))
	demand := func(id entity.EntityID) int { _, d, _ := g.penFood(0, nil, []entity.EntityID{id}); return d }
	same("pen demand", demand(goat), demand(kid))
	a, b := animalOf(g, goat), animalOf(g, kid)
	same("meal", g.meal(&a, now, 500), g.meal(&b, now, 500))

	trough := penTrough(t, g)
	bite := func(id entity.EntityID, f animal.FeedTarget) int {
		a := animalOf(g, id)
		a.Food = 0
		g.eat(id, &a, f, now)
		return a.Food
	}
	fromTrough := func(id entity.EntityID) int {
		tr := g.troughs[trough]
		tr.Food = map[item.Kind]int{item.Hay: 1}
		g.troughs[trough] = tr
		return bite(id, animal.FeedTarget{Kind: animal.FeedTrough, ID: trough, X: 18, Y: 8})
	}
	same("trough", fromTrough(goat), fromTrough(kid))
	fromCarcass := func(id entity.EntityID) int {
		c := g.dropCorpseAs(animal.Hare, 30, 10, false, false, 10)
		defer g.deleteItem(c)
		st, _ := g.stacks.Get(c)
		return bite(id, animal.FeedTarget{Kind: animal.FeedCarcass, ID: c, X: st.X, Y: st.Y})
	}
	if fromCarcass(dog) == 0 {
		t.Error("the dog ate nothing")
	}
	same("carcass", fromCarcass(dog), fromCarcass(pup))

	if g.grown(animalOf(g, goat), now) {
		t.Error("the delayed animal is grown")
	}
	g.Step(500) // milk fills every 250 ticks
	if p := animalOf(g, goat).Product; p != 0 {
		t.Errorf("the delayed animal gives milk: %d", p)
	}
	same("hunger", animalOf(g, goat).Food, animalOf(g, kid).Food)
	same("dog hunger", animalOf(g, dog).Food, animalOf(g, pup).Food)
}

// A pack mate eats its share of a held carcass by growth too.
func TestPackMealReadsGrowth(t *testing.T) {
	t.Parallel()
	const growth = 2 * clock.TicksPerDay
	share := func(age, lost uint64) int {
		g := alGame(30, 20)
		advance(g, 100*clock.TicksPerDay)
		c := g.dropCorpse(animal.Cow, 12, 10)
		first, mate := alWolf(t, g, 11, 10), alWolf(t, g, 13, 10)
		setAnimal(g, mate, func(a *animal.State) { a.Born, a.GrowthLost = animal.BornAt(uint64(g.Tick()), age), lost })
		alHold(g, first, c)
		alHold(g, mate, c)
		setAnimal(g, first, func(a *animal.State) { a.Food = animal.Full - 1 })
		a := animalOf(g, first)
		g.eat(first, &a, a.Feed, uint64(g.Tick()))
		st, ok := g.stacks.Get(c)
		if !ok {
			t.Fatal("the carcass is gone")
		}
		return animal.StackNutrition(st)
	}
	delayed, young := share(50*clock.TicksPerDay, 4*(50*clock.TicksPerDay-growth)), share(growth, 0)
	if delayed != young || young == share(50*clock.TicksPerDay, 0) {
		t.Fatalf("left after the delayed mate %d, after the young one %d", delayed, young)
	}
}
