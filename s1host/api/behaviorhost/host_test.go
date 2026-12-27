// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"reflect"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"testing"
)

type testProvider struct {
	id   string
	deny bool
}

func (p testProvider) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: p.id,
		EveryTicks: 500, StateVersion: 1, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames}}
}

// wallFrame is the typed command that blueprints a wood wall on map m.
func wallFrame(m uint32, x, y int) behavior.Command {
	return behavior.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood),
		Facing: uint8(construction.South), X: x, Y: y, Map: m, MapSet: true}
}

func (p testProvider) Propose(w behavior.ReadView, state []byte) (behavior.Proposal, error) {
	if len(state) > 0 {
		return behavior.Proposal{}, nil
	}
	cmds := []behavior.Command{wallFrame(0, 5, 4)}
	if p.deny {
		cmds = append(cmds, behavior.Command{Kind: command.SetHaulMark, Map: 0, MapSet: true, Target: 123, Enabled: true})
	}
	return behavior.Proposal{Commands: cmds, State: []byte("submitted")}, nil
}

type scriptedProvider struct {
	manifest behavior.Manifest
	propose  func(behavior.ReadView, []byte) (behavior.Proposal, error)
}

func (p scriptedProvider) Manifest() behavior.Manifest { return p.manifest }
func (p scriptedProvider) Propose(w behavior.ReadView, data []byte) (behavior.Proposal, error) {
	return p.propose(w, data)
}

func TestBehaviorMultiMapSnapshotAndNativeTarget(t *testing.T) {
	g := game.New(game.Config{Seed: 3, Width: 24, Height: 16})
	id, ok := game.DevOpenMap(g, 5)
	if !ok {
		t.Fatal("could not open site map")
	}
	g.ViewMap(id)
	startTick := uint64(g.Tick())
	var seen int
	p := scriptedProvider{manifest: behavior.Manifest{ID: "test.multimap", EveryTicks: 500,
		StateVersion: 1, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames}},
		propose: func(w behavior.ReadView, _ []byte) (behavior.Proposal, error) {
			seen++
			if w.Tick() != startTick || len(w.MapIDs()) != 2 {
				t.Fatalf("wrong multi-map tick/count: tick=%d maps=%d", w.Tick(), len(w.MapIDs()))
			}
			home, okHome := w.Map(0)
			site, okSite := w.Map(uint32(id))
			if !okHome || !okSite || home.ID != 0 || site.ID != uint32(id) || site.Width != 60 {
				t.Fatalf("wrong multi-map identities: home=%+v site=%+v", home, site)
			}
			return behavior.Proposal{Commands: []behavior.Command{wallFrame(uint32(id), 5, 4)}}, nil
		}}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	if seen != 1 || len(h.Failures()) != 0 || g.ViewedMap() != id {
		t.Fatalf("behavior or selected map changed: seen=%d failures=%v viewed=%d", seen, h.Failures(), g.ViewedMap())
	}
	if frames := g.World().Frames; len(frames) != 1 || frames[0].Kind != "wall" {
		t.Fatalf("site map frame missing: %+v", frames)
	}
	g.ViewMap(0)
	if frames := g.World().Frames; len(frames) != 0 {
		t.Fatalf("native command affected home map: %+v", frames)
	}
}

func TestBehaviorReattachKeepsLiveState(t *testing.T) {
	g := game.New(game.Config{Seed: 1, Width: 16, Height: 10})
	p := testProvider{id: "test.live"}
	first, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1)
	if got := first.Export(); len(got) != 1 || string(got[0].Data) != "submitted" {
		t.Fatalf("initial provider did not advance: %+v", got)
	}
	missing, err := attachProviders(g)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(missing.Missing(), []string{"test.live"}) {
		t.Fatalf("detached state missing: %v", missing.Missing())
	}
	restored, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	if got := restored.Export(); len(got) != 1 || string(got[0].Data) != "submitted" {
		t.Fatalf("reattach reverted live provider state: %+v", got)
	}
}

func TestBehaviorNativeFrameSaveReplay(t *testing.T) {
	p := testProvider{id: "test.native_frame"}
	g := game.New(game.Config{Seed: 1, Width: 16, Height: 10})
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.SpawnNamedPawn(2, 2, "Builder"); err != nil {
		t.Fatal(err)
	}
	if _, err = g.SpawnStack(item.Wood, 100, 3, 3); err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	world := g.World()
	if len(world.Frames) != 1 {
		t.Fatalf("native command did not create frame: frames=%v failures=%v", world.Frames, h.Failures())
	}
	if world.Frames[0].Kind != "wall" || world.Frames[0].Stuff != "wood" || world.Frames[0].Wood != 0 {
		t.Fatalf("invalid native frame: %+v", world.Frames[0])
	}
	if got := h.Export(); len(got) != 1 || string(got[0].Data) != "submitted" {
		t.Fatalf("provider state not committed: %+v", got)
	}
	restored, r, err := loadProviders(mustStore(t, h), p)
	if err != nil {
		t.Fatal(err)
	}
	if g.StateHash() != restored.StateHash() {
		t.Fatalf("save/load mismatch: %x != %x", g.StateHash(), restored.StateHash())
	}
	if !reflect.DeepEqual(h.Export(), r.Export()) {
		t.Fatalf("provider state changed: %+v %+v", h.Export(), r.Export())
	}
	for i := 0; i < 20; i++ {
		g.Step(50)
		restored.Step(50)
		if g.StateHash() != restored.StateHash() {
			t.Fatalf("replay diverged after %d ticks", (i+1)*50)
		}
	}
}

func TestRunnerSharesTheReadViewAcrossOnTickModules(t *testing.T) {
	g := game.New(game.Config{Seed: 1, Width: 24, Height: 16})
	var views []behavior.ReadView
	provider := func(id string) modapi.Provider {
		return scriptedProvider{
			manifest: behavior.Manifest{ID: id, EveryTicks: 1, StateVersion: 1,
				Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}},
			propose: func(w behavior.ReadView, _ []byte) (behavior.Proposal, error) {
				views = append(views, w)
				return behavior.Proposal{}, nil
			},
		}
	}
	h, err := Attach(g, Sources{}, nil,
		modapi.Module{ID: "test", Version: 1, Providers: []modapi.Provider{provider("test.first")}},
		modapi.Module{ID: "other", Version: 1, Providers: []modapi.Provider{provider("other.second")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1)
	if len(views) != 2 || views[0] == nil || views[0] != views[1] || views[0] != behavior.ReadView(h.onTickRead) {
		t.Fatalf("the modules did not share one view in the tick: %v", views)
	}
	// The clock moved after the dispatch. A view that a provider kept belongs to
	// its tick and answers nothing now.
	if len(views[0].MapIDs()) != 0 {
		t.Fatal("a view of the last tick still reads the game")
	}
	tick := uint64(g.Tick())
	cached := h.readForTick(tick)
	if cached == views[0] || h.readForTick(tick) != cached {
		t.Fatal("the next tick needs one view of its own")
	}
	if (moduleHost{h, "test"}).Wants(scripting.OnIncident) {
		t.Fatal("provider unexpectedly subscribed to incident events")
	}
	if h.readForTick(tick) == cached {
		t.Fatal("an event outside of the tick did not make the view out of date")
	}
}

func TestBehaviorAtomicDeniedAndMissingSurviveResave(t *testing.T) {
	g := game.New(game.Config{Seed: 1, Width: 16, Height: 10})
	h, err := attachProviders(g, testProvider{id: "test.denied", deny: true})
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	if len(h.Failures()) != 1 || h.Failures()[0].ID != "test.denied" {
		t.Fatalf("no denied proposal diagnostic: %+v", h.Failures())
	}
	if len(g.World().Frames) != 0 || len(h.Export()[0].Data) != 0 {
		t.Fatal("partial command or state committed")
	}
	p := testProvider{id: "test.saved"}
	fresh := game.New(game.Config{Seed: 1, Width: 16, Height: 10})
	h, err = attachProviders(fresh, p)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Step(1)
	saved, err := h.store()
	if err != nil {
		t.Fatal(err)
	}
	absent, r, err := loadProviders(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Export(); len(got) != 1 || got[0].ID != "test.saved" || !reflect.DeepEqual(r.Missing(), []string{"test.saved"}) {
		t.Fatalf("state without its provider lost on load: %+v, missing %v", got, r.Missing())
	}
	absent.Step(1)
	recovered, r1, err := loadProviders(mustStore(t, r))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r1.Export(), r.Export()) {
		t.Fatal("provider save state was dropped")
	}
	r2, err := attachProviders(recovered, p)
	if err != nil {
		t.Fatal(err)
	}
	if got := r2.Export(); len(r2.Missing()) != 0 || len(got) != 1 || string(got[0].Data) != "submitted" {
		t.Fatalf("provider could not be restored: %v %+v", r2.Missing(), got)
	}
}
