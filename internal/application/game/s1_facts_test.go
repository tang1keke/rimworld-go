// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/trade"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// s1Accounts hears on whose account the stacks change.
type s1Accounts struct {
	recordingS1Host
	by     entity.EntityID
	source string
	all    []string // every source that was named
	// changed is what was written while an account was open, per source.
	changed map[string]int
}

func (h *s1Accounts) Working(id entity.EntityID, source string) {
	h.by, h.source = id, source
	if source != "" {
		h.all = append(h.all, source)
	}
}

func s1Listen(g *Game) *s1Accounts {
	h := &s1Accounts{changed: map[string]int{}}
	UseS1Host(g, h)
	g.stacks.Observe(func(id entity.EntityID, _, _ *item.Stack) {
		if h.by != 0 {
			j, _ := g.jobs.Get(h.by)
			h.changed[h.source+"/"+j.Kind.String()]++
		}
	})
	return h
}

func (h *s1Accounts) of(k S1FactKind) (out []S1Fact) {
	for _, f := range h.facts {
		if f.Kind == k {
			out = append(out, f)
		}
	}
	return out
}

func TestS1HarmTellsTheSettledBlow(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 42, Width: 32, Height: 20})
	pawn, _ := g.SpawnNamedPawn(8, 10, "Ada")
	raider := spawnRaiderAt(t, g, 12, 10, 1)
	h := s1Listen(g)
	g.hurt(pawn, health.DownedInjury+10, raider)
	g.hurt(pawn, 0, raider)
	g.hurt(pawn, health.MaxHP+10, raider)
	g.hurt(pawn, 5, raider) // a dead body takes no blow
	blows := h.of(S1FactHarm)
	if len(blows) != 2 {
		t.Fatalf("%+v", blows)
	}
	a, b := blows[0], blows[1]
	if a.Actor != raider || a.Target != pawn || a.Name != "pawn" || !a.Downed || a.Killed || a.Count != health.DownedInjury+10 || a.Left != health.MaxHP-a.Count || a.X != 8 || a.Y != 10 {
		t.Fatalf("first %+v", a)
	}
	if b.Downed || !b.Killed || b.Left != 0 || b.Reason != health.CauseInjury.String() {
		t.Fatalf("second %+v", b)
	}
	died := slices.IndexFunc(h.facts, func(f S1Fact) bool { return f.Kind == S1FactPawnDied })
	if died < 0 || h.facts[died+1].Kind != S1FactHarm {
		t.Fatal("the death belongs before the blow that brought it")
	}
}

func TestS1AnimalKilledAndItsCarcass(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 4, Width: 32, Height: 20})
	pawn, _ := g.SpawnNamedPawn(8, 10, "Ada")
	deer, err := g.SpawnAnimal("deer", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	h := s1Listen(g)
	g.hurt(deer, 5, pawn)
	g.hurt(deer, 100000, pawn)
	blows, bodies := h.of(S1FactHarm), h.of(S1FactCarcass)
	if len(blows) != 2 || blows[0].Killed || blows[0].Name != "animal" || blows[0].Left != animal.DefOf(animal.Deer).MaxHP-5 || !blows[1].Killed || blows[1].Left != 0 {
		t.Fatalf("%+v", blows)
	}
	if len(bodies) != 1 || bodies[0].Actor != pawn || bodies[0].Target != deer || bodies[0].Tame || bodies[0].X != 10 || bodies[0].Y != 10 {
		t.Fatalf("%+v", bodies)
	}
	if st, ok := g.stacks.Get(bodies[0].Other); !ok || st.Kind != item.CorpseAnimal {
		t.Fatalf("carcass %+v", st)
	}
}

func TestS1DestroyedIsToldBeforeTheBuildingGoes(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 9, Width: 32, Height: 24})
	h := s1Listen(g)
	stood := 0
	h.onFact = func(f S1Fact) {
		if f.Kind == S1FactDestroyed && g.bldgs.Has(f.Target) {
			stood++
		}
	}
	at := func(x int) entity.EntityID {
		if !g.BuildNow("bed", "wood", "south", x, 9) {
			t.Fatal("no bed")
		}
		return g.layerBldgAt(x, 9, construction.DefOf(construction.Bed).Layer)
	}
	smashed, burnt, cleared := at(9), at(13), at(17)
	g.damageBuilding(smashed, 100000)
	g.burnBuilding(burnt, 100000)
	g.removeBuilding(cleared)
	got := h.of(S1FactDestroyed)
	if len(got) != 2 || stood != 2 || got[0].Target != smashed || got[0].Reason != "damage" || got[1].Target != burnt || got[1].Reason != "fire" ||
		got[0].Building.Kind != construction.Bed || got[0].Building.Stuff != item.Wood || got[0].X != 9 {
		t.Fatalf("%d stood, %+v", stood, got)
	}
	fid := g.layerFrameAt(9, 9, construction.DefOf(construction.Bed).Layer)
	if fr, _ := g.frames.Get(fid); !fr.Rebuild {
		t.Fatal("no frame to rebuild: the host would miss it")
	}

	c := eventGridGame(t, 2, 1, 0)
	short := s1Listen(c.g)
	c.charge(1100)
	if !c.g.FireIncident("short_circuit") {
		t.Fatal("no short circuit")
	}
	gone := c.removed(c.visible)
	if got := short.of(S1FactDestroyed); len(gone) != 1 || len(got) != 1 || got[0].Target != gone[0] || got[0].Reason != "short_circuit" {
		t.Fatalf("%v gone, %+v", gone, got)
	}
}

func TestS1TreatedNamesBoth(t *testing.T) {
	t.Parallel()
	g, doc, patient := careScene(t)
	h := s1Listen(g)
	if !runCare(g, 400, func() bool { return len(h.of(S1FactTreated)) != 0 }, doc) {
		t.Fatal("nobody was treated")
	}
	if f := h.of(S1FactTreated)[0]; f.Actor != doc || f.Target != patient {
		t.Fatalf("%+v", f)
	}
}

func TestS1WorkTradeAndMealsAreAccounted(t *testing.T) {
	t.Parallel()
	g, worker, bushes := sweepScene(t, 23, 6)
	h := s1Listen(g)
	g.jobs.Set(worker, job.Record{Kind: job.Harvest, Target: bushes[0], State: job.Do, WorkLeft: 1})
	g.Step(1)
	if h.changed["/"+job.Harvest.String()] == 0 || h.by != 0 {
		t.Fatalf("harvest %v, still open for %d", h.changed, h.by)
	}

	g, caravan := caravanGame(t)
	neg := openCaravanTrade(t, g, caravan)
	tradeYard(t, g, neg, 900, 10)
	h = s1Listen(g)
	buy := caravan.Stock.Lines[0]
	offer := []trade.Delta{{Kind: buy.Kind, Qty: 1}, {Kind: item.Components, Qty: -4}}
	if buy.Kind > item.Components {
		offer[0], offer[1] = offer[1], offer[0]
	}
	propose := func(o []trade.Delta) {
		g.Enqueue(command.Command{Kind: command.ProposeTrade, Name: trade.EncodeOffer(o)})
		g.ApplyPending()
	}
	propose([]trade.Delta{{Kind: item.Components, Qty: -1000000}})
	if len(h.all) != 0 {
		t.Fatalf("a refused offer moves nothing: %v", h.all)
	}
	propose(offer)
	n := 0
	for k, c := range h.changed {
		if len(k) > 6 && k[:6] == "trade/" {
			n += c
		}
	}
	if !slices.Equal(h.all, []string{"trade"}) || n < 2 || h.by != 0 {
		t.Fatalf("%v wrote %v, still open for %d", h.all, h.changed, h.by)
	}

	g = New(Config{Seed: 4, Width: 32, Height: 20})
	bareGround(g)
	cow, err := g.SpawnAnimal("cow", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	stack(t, g, item.Hay, 20, 10, 11)
	hay := g.itemAt(10, 11)
	h = s1Listen(g)
	a, _ := g.animals.Get(cow)
	a.Tame, a.Food, a.Mode, a.FeedLeft = true, 1000, animal.Feed, 1
	a.Feed = animal.FeedTarget{Kind: animal.FeedItem, ID: hay, X: 10, Y: 11}
	g.eat(cow, &a, a.Feed, uint64(g.clock.Now()))
	if st, _ := g.stacks.Get(hay); st.Qty >= 20 || !slices.Equal(h.all, []string{"animal_eating"}) || h.by != 0 {
		t.Fatalf("%d hay left, %v", st.Qty, h.all)
	}
}
