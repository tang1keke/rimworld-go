// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"os"
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
)

func TestRottenCarcassCannotFeed(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	id := hungryTame(t, g, "husky", 11, 10, "Dog")
	corpse := g.dropCorpse(animal.Hare, 12, 10)
	st, _ := g.stacks.Get(corpse)
	st.Rot = st.Shelf()
	g.putStack(corpse, st)
	a := animalOf(g, id)
	before := a.Food
	g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedCarcass, ID: corpse, X: 12, Y: 10}, uint64(g.Tick()))
	if a.Food != before {
		t.Fatal("rotten carcass fed an animal")
	}
	if got, ok := g.stacks.Get(corpse); !ok || got.Qty != st.Qty {
		t.Fatal("rotten carcass was consumed")
	}
}

func TestLegacyCarcassAndPartialMealRoundTrip(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/historical-v21-feeding.sav")
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != 21 {
		t.Fatalf("fixture version %d", info.Version)
	}
	c, old := alCarcass(t, g, animal.Cow, 12, 10)
	before := animal.StackNutrition(old)
	if old.Yield != 500 || before != animal.CarcassFood(animal.Cow)/2 {
		t.Fatalf("legacy body: %+v nutrition %d", old, before)
	}
	id := hungryTame(t, g, "husky", 11, 10, "Dog")
	a := animalOf(g, id)
	a.Food = animal.Full - 1000
	g.eat(id, &a, animal.FeedTarget{Kind: animal.FeedCarcass, ID: c, X: 12, Y: 10}, uint64(g.Tick()))
	st, ok := g.stacks.Get(c)
	if !ok || a.Food != animal.Full || st.Yield != old.Yield || animal.StackNutrition(st) >= before {
		t.Fatalf("partial meal: food %d body %+v", a.Food, st)
	}
	// wiki: Husky, Saturation (FOOD-3): a full adult bar is 0.86
	// nutrition, so a tenth of it is exactly 860 units.
	if spent := before - animal.StackNutrition(st); spent != 860 {
		t.Fatalf("nutrition debit %d, want 860", spent)
	}
	wasMeat, wasLeather := animal.Butcher(old)
	meat, leather := animal.Butcher(st)
	if meat.Qty >= wasMeat.Qty || leather > wasLeather {
		t.Fatalf("butcher output after the meal: %d/%d, before %d/%d", meat.Qty, leather, wasMeat.Qty, wasLeather)
	}
	var buf bytes.Buffer
	if err := g.Save(&buf, "partial carcass"); err != nil {
		t.Fatal(err)
	}
	h, _, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	_, after := alCarcass(t, h, animal.Cow, 12, 10)
	if animal.StackNutrition(after) != animal.StackNutrition(st) || after.Yield != st.Yield || after.Eaten != st.Eaten {
		t.Fatalf("reload changed body %+v -> %+v", st, after)
	}
}

func TestPackMealConservesCarcassNutrition(t *testing.T) {
	t.Parallel()
	g := alGame(30, 20)
	c := g.dropCorpse(animal.Cow, 12, 10)
	first, second := alWolf(t, g, 11, 10), alWolf(t, g, 13, 10)
	alHold(g, first, c)
	alHold(g, second, c)
	old, _ := g.stacks.Get(c)
	available := animal.StackNutrition(old)
	a, b := animalOf(g, first), animalOf(g, second)
	g.eat(first, &a, a.Feed, uint64(g.Tick()))
	afterB := animalOf(g, second)
	st, ok := g.stacks.Get(c)
	if !ok || a.Food != animal.Full || afterB.Food != animal.Full || st.Yield != old.Yield || animal.StackNutrition(st) >= available {
		t.Fatalf("shared meal: %d %d, body %+v", a.Food, afterB.Food, st)
	}
	debit := func(s animal.State, gain int) int {
		days := animal.AgeDays(s.Born, uint64(g.Tick()), s.Species, g.clock.Calendar())
		for n := 1; n <= available; n++ {
			if animal.MealAt(s.Species, days, n) >= gain {
				return n
			}
		}
		return available + 1
	}
	// Independently find each minimum sufficient integer meal; all remaining raw nutrition must be physical.
	want := debit(a, animal.Full-2000) + debit(b, afterB.Food-b.Food)
	if spent := available - animal.StackNutrition(st); spent != want {
		t.Fatalf("shared debit %d does not conserve both meals", spent)
	}
}

func TestTameCarcassChoiceUsesRemainingNutrition(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	dog := hungryTame(t, g, "husky", 11, 10, "Dog")
	nearEmpty := g.dropCorpseAs(animal.Hare, 10, 10, false, false, 10)
	whole := g.dropCorpse(animal.Hare, 12, 10)
	if nearEmpty == 0 || whole == 0 || nearEmpty >= whole {
		t.Fatalf("test requires the partial carcass to have the lower ID: %d, %d", nearEmpty, whole)
	}
	partial, _ := g.stacks.Get(nearEmpty)
	full, _ := g.stacks.Get(whole)
	if animal.StackNutrition(partial) <= 0 || animal.StackNutrition(partial) >= animal.StackNutrition(full) {
		t.Fatalf("carcass nutrition must differ: partial %+v, whole %+v", partial, full)
	}
	chosen := firstFeed(g, dog, 2*animal.DecideEvery)
	if chosen.Feed.Kind != animal.FeedCarcass || chosen.Feed.ID != whole {
		t.Fatalf("equal-distance carcasses must prefer more remaining food: %+v", chosen.Feed)
	}
}

// Taking one body off a stack for a bench keeps what was eaten of it.
func TestCarriedCarcassKeepsEaten(t *testing.T) {
	t.Parallel()
	g := feedField(30, 20)
	id := g.dropCorpse(animal.Cow, 12, 10)
	st, _ := g.stacks.Get(id)
	st.Qty, st.Eaten = 2, 5000
	g.putStack(id, st)
	st, _ = g.stacks.Get(craftStock{g}.Carry(7, id, 1))
	if st.Qty != 1 || st.Eaten != 5000 {
		t.Fatalf("carried %+v", st)
	}
}

// TestCarcassScrapsAreLeftAlone: a meal can leave less than one unit of an
// animal's food bar on a carcass. It is no food for that animal, which
// would otherwise eat at it for nothing until it rots.
func TestCarcassScrapsAreLeftAlone(t *testing.T) {
	t.Parallel()
	for _, tame := range []bool{false, true} {
		g := feedField(30, 20)
		id, err := g.SpawnAnimal("grizzly_bear", 11, 10)
		if err != nil {
			t.Fatal(err)
		}
		setAnimal(g, id, func(a *animal.State) { a.Tame, a.Food = tame, 2000 })
		near, far := g.dropCorpse(animal.Cow, 12, 10), g.dropCorpse(animal.Hare, 16, 10)
		scraps, _ := g.stacks.Get(near)
		scraps.Eaten = uint32(animal.StackNutrition(scraps) - 1)
		g.putStack(near, scraps)
		a := animalOf(g, id)
		if n := animal.StackNutrition(scraps); n != 1 || g.meal(&a, uint64(g.Tick()), n) != 0 {
			t.Fatalf("tame %v: %d nutrition left feeds the animal", tame, n)
		}
		if g.feedThere(id, &a, animal.FeedTarget{Kind: animal.FeedCarcass, ID: near, X: 12, Y: 10}) {
			t.Errorf("tame %v: the scraps count as food", tame)
		}
		if got := firstFeed(g, id, 2*animal.DecideEvery); got.Feed.ID != far {
			t.Errorf("tame %v: feeds on %+v, want the hare %d", tame, got.Feed, far)
		}
		g.takeItems(far, item.Stack{Kind: item.CorpseAnimal, Qty: 1}, 1)
		if got := firstFeed(g, id, 2*animal.DecideEvery); got.Feed.ID == near {
			t.Errorf("tame %v: picks the scraps when nothing else is there", tame)
		}
	}
}
