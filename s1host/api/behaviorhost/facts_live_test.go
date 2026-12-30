// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"bytes"
	"maps"
	"slices"
	"testing"

	"rimworld-go/api/internal/live"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
)

// The tests of this file run a provider on the facts and the observation of a
// real game.

// hearer is a provider that takes some kinds of events and keeps them.
type hearer struct {
	id      string
	kinds   []behavior.EventKind
	putsOff bool // asks to be told again
	events  []behavior.Event
}

func (p *hearer) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: p.id, StateVersion: 1, EveryTicks: 1 << 20, Events: p.kinds,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.SubscribeEvents}}
}
func (p *hearer) Propose(behavior.ReadView, []byte) (behavior.Proposal, error) {
	return behavior.Proposal{}, nil
}
func (p *hearer) OnEvents(_ behavior.ReadView, _ []byte, es []behavior.Event) (behavior.Proposal, error) {
	p.events = append(p.events, es...)
	if p.putsOff {
		return behavior.Proposal{DeferFrom: es[0].Sequence}, nil
	}
	return behavior.Proposal{}, nil
}

func (p *hearer) of(k behavior.EventKind) (out []behavior.Event) {
	for _, e := range p.events {
		if e.Kind == k {
			out = append(out, e)
		}
	}
	return out
}

func attachLive(t *testing.T, g *game.Game, saved *Saved, ps ...behavior.Provider) *Runner {
	t.Helper()
	seen, told := live.Of(g)
	h, err := Attach(g, Sources{Observation: seen, Facts: told}, saved, testModule(ps...))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// again is h's game and runner after a save and a load.
func again(t *testing.T, h *Runner, ps ...behavior.Provider) *Runner {
	t.Helper()
	s := mustStore(t, h)
	g, _, err := game.Load(bytes.NewReader(s.core))
	if err != nil {
		t.Fatal(err)
	}
	return attachLive(t, g, &s.held, ps...)
}

func deferred(t *testing.T, h *Runner, k behavior.EventKind) (out []behavior.Event) {
	t.Helper()
	states, err := h.ExportStates()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		for _, e := range s.Deferred {
			if e.Kind == k {
				out = append(out, e)
			}
		}
	}
	return out
}

func grassland(seed uint64, w, h int) *game.Game {
	g := game.New(game.Config{Seed: seed, Width: w, Height: h})
	g.ClearPlants(0, 0, w-1, h-1)
	return g
}

func person(t *testing.T, g *game.Game, x, y int, name string) entity.EntityID {
	t.Helper()
	id, err := g.SpawnNamedPawn(x, y, name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLiveFactsBeginAfterTheBaseline(t *testing.T) {
	g := grassland(5, 32, 20)
	ada := person(t, g, 5, 5, "Ada")
	p := &hearer{id: "test.facts", kinds: []behavior.EventKind{behavior.PawnSpawned, behavior.NeedBandChanged, behavior.BuildingAdded, behavior.BuildingRemoved}}
	h := attachLive(t, g, nil, p)
	g.Step(3)
	if len(p.of(behavior.PawnSpawned)) != 0 {
		t.Fatal("told of somebody who was there before")
	}
	bo := person(t, g, 7, 5, "Bo")
	g.SetNeeds(ada, needs.Full, needs.CriticalRest-100)
	g.Step(1)
	if s := p.of(behavior.PawnSpawned); len(s) != 1 || s[0].Subject != uint64(bo) {
		t.Fatalf("spawned %+v", s)
	}
	tired := slices.DeleteFunc(p.of(behavior.NeedBandChanged), func(e behavior.Event) bool { return e.Subject != uint64(ada) || e.Change.Kind != "rest" })
	if len(tired) != 1 || tired[0].Change.Band != 2 || tired[0].Change.From != 0 {
		t.Fatalf("rest %+v", tired)
	}
	if !g.BuildNow("bed", "wood", "south", 9, 9) {
		t.Fatal("no bed")
	}
	m := game.S1CurrentMap(g)
	bed := game.S1MapBldgIDs(m)[0]
	game.S1MapBldgs(m).Delete(bed)
	p.events = nil
	g.Step(1)
	if len(p.events) != 2 || p.events[0].Kind != behavior.BuildingAdded || p.events[1].Kind != behavior.BuildingRemoved || p.events[1].Subject != uint64(bed) {
		t.Fatalf("built and gone in one tick: %+v", p.events)
	}
	if f := h.Failures(); len(f) != 0 {
		t.Fatal(f)
	}
}

func TestLiveFactsReplayABusyColony(t *testing.T) {
	g := game.New(game.Config{Seed: 11, Width: 48, Height: 32})
	person(t, g, 20, 12, "Ada")
	p := &hearer{id: "test.cover", kinds: []behavior.EventKind{behavior.BuildingAdded, behavior.BuildingRemoved, behavior.FrameAdded, behavior.FrameRemoved,
		behavior.ItemAdded, behavior.ItemRemoved, behavior.PlantAdded, behavior.PlantRemoved}}
	attachLive(t, g, nil, p)
	m := game.S1CurrentMap(g)
	now := func() map[string]bool {
		out := map[string]bool{}
		for kind, ids := range map[string][]entity.EntityID{"building": game.S1MapBldgIDs(m), "frame": game.S1MapFrameIDs(m), "item": game.S1MapItemIDs(m), "plant": game.S1MapPlantIDs(m)} {
			for _, id := range ids {
				out[kind+string(rune(id))] = true
			}
		}
		return out
	}
	world := now()
	for x := 9; x < 18; x += 3 {
		g.BuildNow("bed", "wood", "south", x, 9)
	}
	g.SpawnStack(item.Wood, 200, 14, 13)
	g.Enqueue(command.Command{Kind: command.DesignateBuild, X: 10, Y: 14, X2: 13, Y2: 14, Build: uint8(construction.Wall), Stuff: uint8(item.Wood)})
	g.Enqueue(command.Command{Kind: command.DesignateDeconstruct, Enabled: true, X: 9, Y: 9, X2: 12, Y2: 10})
	g.Enqueue(command.Command{Kind: command.DesignateCut, X: 0, Y: 0, X2: 47, Y2: 31})
	g.Step(6000)
	gone := 0
	for _, e := range p.events {
		kind, verb, _ := bytes.Cut([]byte(e.Kind), []byte("."))
		k, add := string(kind)+string(rune(e.Subject)), string(verb) == "added"
		if world[k] == add {
			t.Fatalf("tick %d: %s of %d, but that is so already", e.Tick, e.Kind, e.Subject)
		}
		if world[k] = add; !add {
			delete(world, k)
			gone++
		}
	}
	if have := now(); !maps.Equal(world, have) {
		t.Fatalf("%d things from the facts, %d in the world", len(world), len(have))
	}
	if gone < 5 {
		t.Fatalf("only %d things went", gone)
	}
}

func TestLiveFactIsNotKeptForLater(t *testing.T) {
	g := grassland(5, 32, 20)
	p := &hearer{id: "test.defer", kinds: []behavior.EventKind{behavior.PawnSpawned}, putsOff: true}
	h := attachLive(t, g, nil, p)
	person(t, g, 5, 5, "Ada")
	person(t, g, 6, 5, "Bo")
	g.Step(3)
	if len(p.events) == 0 {
		t.Fatal("nobody was told")
	}
	if kept := deferred(t, h, behavior.PawnSpawned); len(kept) != 0 {
		t.Fatalf("a fact outlives its tick: %+v", kept)
	}
}

func TestLiveFactsOfDamageDeathAndIncident(t *testing.T) {
	g := grassland(7, 24, 16)
	id := person(t, g, 4, 5, "Ada")
	p := &hearer{id: "test.hurt", kinds: []behavior.EventKind{behavior.PawnDied, behavior.EventKind(event.KindDamageResolved), behavior.EventKind(event.KindIncidentStarted)}}
	h := attachLive(t, g, nil, p)
	g.InjureCut(id, 10)
	if !g.FireIncident("eclipse") || g.FireIncident("eclipse") {
		t.Fatal("the incident starts once")
	}
	g.Step(1)
	hurt, began := p.of(behavior.EventKind(event.KindDamageResolved)), p.of(behavior.EventKind(event.KindIncidentStarted))
	if len(hurt) != 1 || hurt[0].Damage == nil || hurt[0].Damage.Amount != 10 || hurt[0].Damage.TargetKind != "pawn" || hurt[0].Damage.HealthLeft <= 0 || hurt[0].Damage.Killed || hurt[0].Damage.Cause == "" {
		t.Fatalf("damage %+v", hurt)
	}
	if len(began) != 1 || began[0].Name != "eclipse" || began[0].Category != "fired" {
		t.Fatalf("incident %+v", began)
	}
	g.InjureCut(id, 500)
	g.Step(2)
	if died := p.of(behavior.PawnDied); len(died) != 1 || died[0].Subject != uint64(id) {
		t.Fatalf("died %+v", died)
	}
	if f := h.Failures(); len(f) != 0 {
		t.Fatal(f)
	}
}

func TestLiveBuildingFacts(t *testing.T) {
	g := grassland(9, 32, 24)
	built, gone := behavior.EventKind(event.KindBuildingConstructed), behavior.BuildingDestroyed
	p := &hearer{id: "test.built", kinds: []behavior.EventKind{built, gone}}
	attachLive(t, g, nil, p)
	if !g.BuildNow("bed", "wood", "south", 9, 9) {
		t.Fatal("no bed")
	}
	g.Step(1)
	if b := p.of(built); len(b) != 1 || b[0].Subject == 0 || b[0].Change.Kind != "bed" || b[0].Category != "wood" || b[0].Change.X != 9 || b[0].Change.Y != 9 {
		t.Fatalf("built %+v", b)
	}
	g.Enqueue(command.Command{Kind: command.DevStartFire, X: 9, Y: 9})
	for i := 0; i < 100 && len(p.of(gone)) == 0; i++ {
		g.Step(100)
	}
	d := p.of(gone)
	if len(d) != 1 || d[0].Subject != p.of(built)[0].Subject || d[0].Name != "bed" || d[0].Category != "fire" || d[0].Destroyed == nil ||
		d[0].Destroyed.Build != "bed" || d[0].Destroyed.Stuff != "wood" || d[0].Destroyed.Facing != "south" || len(d[0].Destroyed.Cells) != 2 {
		t.Fatalf("destroyed %+v", d)
	}
}

func TestLiveTreatmentOutlivesASave(t *testing.T) {
	g := grassland(1, 20, 12)
	patient, doctor := person(t, g, 14, 6, "Pat"), person(t, g, 4, 6, "Doc")
	if !g.BuildNow("bed", "wood", "south", 2, 2) {
		t.Fatal("no bed")
	}
	bed := game.S1MapBldgIDs(game.S1CurrentMap(g))[0]
	p := &hearer{id: "test.treatment", kinds: []behavior.EventKind{behavior.PawnTreated}, putsOff: true}
	h := attachLive(t, g, nil, p)
	if why := h.ApplyNow(behavior.Command{Kind: command.SetBedMedical, MapSet: true, Target: uint64(bed), Enabled: true}); why != "" {
		t.Fatal(why)
	}
	g.Injure(patient, health.DownedInjury+10)
	for i := 0; i < 400 && len(p.events) == 0; i++ {
		g.Step(10)
	}
	first := deferred(t, h, behavior.PawnTreated)
	if len(first) != 1 || first[0].Treatment == nil || first[0].Treatment.Patient != uint64(patient) || first[0].Treatment.Doctor != uint64(doctor) || first[0].Treatment.MedicalBed != uint64(bed) {
		t.Fatalf("treated %+v", first)
	}
	h = again(t, h, &hearer{id: "test.treatment", kinds: p.kinds})
	kept := deferred(t, h, behavior.PawnTreated)
	if len(kept) != 1 || *kept[0].Treatment != *first[0].Treatment || kept[0].Tick != first[0].Tick || kept[0].Sequence != first[0].Sequence {
		t.Fatalf("after a load %+v", kept)
	}
}

// Two saves lie between an order and what its provider makes of the arrival,
// and nobody else hears of it.
func TestLiveOrderProgressIsPrivateAndOutlivesSaves(t *testing.T) {
	g := grassland(5, 32, 20)
	id := person(t, g, 5, 5, "Ada")
	kinds := []behavior.EventKind{behavior.PawnOrderProgress}
	p, other := &hearer{id: "test.order", kinds: kinds}, &hearer{id: "test.other", kinds: kinds}
	h := attachLive(t, g, nil, p, other)
	if why := h.ApplyNow(behavior.Command{Kind: command.MovePawn, Pawn: uint64(id), X: 8, Y: 5, MapSet: true, Provider: p.id, Request: 77}); why != "" {
		t.Fatal(why)
	}
	g.Step(1)
	if len(p.events) != 1 || p.events[0].OrderProgress.Stage != "started" {
		t.Fatalf("started %+v", p.events)
	}
	p, other = &hearer{id: p.id, kinds: kinds, putsOff: true}, &hearer{id: other.id, kinds: kinds}
	h = again(t, h, p, other)
	h.g.Step(1000)
	if len(p.events) == 0 || len(other.events) != 0 {
		t.Fatalf("told %+v, the other one %+v", p.events, other.events)
	}
	h = again(t, h, &hearer{id: p.id, kinds: kinds}, &hearer{id: other.id, kinds: kinds})
	kept := deferred(t, h, behavior.PawnOrderProgress)
	if len(kept) != 1 {
		t.Fatalf("kept %+v", kept)
	}
	if f := kept[0].OrderProgress; f.Stage != "completed" || f.Request != 77 || !f.PositionKnown || f.X != 8 || f.Y != 5 || f.Source != "forced" {
		t.Fatalf("arrived %+v", f)
	}
}

func TestLiveSupplyDeliveryIsPrivateAndOutlivesASave(t *testing.T) {
	g := grassland(1, 30, 20)
	id := person(t, g, 5, 5, "Carrier")
	if _, err := g.SpawnStack(item.Wood, 100, 6, 5); err != nil {
		t.Fatal(err)
	}
	g.Enqueue(command.Command{Kind: command.DesignateBuild, X: 8, Y: 5, X2: 8, Y2: 5, Build: uint8(construction.Wall), Stuff: uint8(item.Wood)})
	g.ApplyPending()
	kinds := []behavior.EventKind{behavior.PawnOrderSupplyDelivered}
	p, other := &hearer{id: "test.supply", kinds: kinds, putsOff: true}, &hearer{id: "test.other", kinds: kinds}
	h := attachLive(t, g, nil, p, other)
	if why := h.ApplyNow(behavior.Command{Kind: command.Prioritize, Pawn: uint64(id), Order: command.OrderSupply, X: 8, Y: 5, Provider: p.id, Request: 31, MapSet: true}); why != "" {
		t.Fatal(why)
	}
	g.Step(1000)
	first := deferred(t, h, behavior.PawnOrderSupplyDelivered)
	if len(first) != 1 || len(other.events) != 0 || first[0].OrderProgress.Request != 31 || first[0].OrderProgress.DeliveredFrame == 0 || first[0].OrderProgress.DeliveredCount <= 0 {
		t.Fatalf("delivered %+v, the other one %+v", first, other.events)
	}
	h = again(t, h, &hearer{id: p.id, kinds: kinds}, &hearer{id: other.id, kinds: kinds})
	if kept := deferred(t, h, behavior.PawnOrderSupplyDelivered); len(kept) != 1 || *kept[0].OrderProgress != *first[0].OrderProgress {
		t.Fatalf("after a load %+v", kept)
	}
}
