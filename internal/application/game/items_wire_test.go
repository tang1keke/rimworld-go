// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
)

// TestEdibleCorpseIsCorpsesCategory: hasEdible reads the Corpses list
// for corpses, so every edible corpse must lie in it.
func TestEdibleCorpseIsCorpsesCategory(t *testing.T) {
	t.Parallel()
	want := haul.CategoryOf(item.CorpseAnimal)
	if want != item.CategoryRank("Corpses") {
		t.Fatalf("CorpseAnimal rank %d", want)
	}
	for k := item.Kind(0); int(k) < item.NumKinds; k++ {
		if animal.EdibleCorpse(item.Stack{Kind: k}) && haul.CategoryOf(k) != want {
			t.Fatalf("%v edible but rank %d", k, haul.CategoryOf(k))
		}
	}
}

// TestKindChangeMovesGround: a putStack that changes only the kind
// advances the ground generation.
func TestKindChangeMovesGround(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 3, Width: 40, Height: 40})
	id, _ := g.SpawnStack(item.Wood, 5, 3, 3)
	st, _ := g.stacks.Get(id)
	before := g.idx.ground.Gen()
	g.putStack(id, st)
	if g.idx.ground.Gen() != before {
		t.Fatal("an unchanged put moved the generation")
	}
	st.Kind = item.Bones
	g.putStack(id, st)
	if g.idx.ground.Gen() == before {
		t.Fatal("a kind change did not move the generation")
	}
}
