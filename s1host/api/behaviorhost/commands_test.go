// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"strings"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/pkg/behavior"
)

func gateRunner(t *testing.T) *Runner {
	t.Helper()
	g := game.New(game.Config{Seed: 5, Width: 32, Height: 24})
	r, err := attachProviders(g, testProvider{id: "test.gate"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSubmitAcceptsTypedCommandsUnchanged(t *testing.T) {
	r := gateRunner(t)
	infra, err := behavior.InfrastructureCommand(0, 7, behavior.InfrastructureDecision{
		Facility: "generic.test", SearchRadius: 8,
		Parts: []behavior.ProjectPart{{Kind: construction.DefOf(construction.Wall).Name, Stuff: item.Wood.String(), Facing: construction.South.String()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if infra.Kind != behavior.BehaviorInfrastructure || !infra.Enabled || !strings.Contains(infra.Name, `"facility":"generic.test"`) {
		t.Fatalf("infrastructure command=%+v", infra)
	}
	crop := behavior.CropsCommand(0, behavior.CropDecision{Operation: behavior.CropFoodPlot, X: 2, Y: 2, X2: 4, Y2: 4, Species: uint8(plant.Rice)})
	if crop.Kind != behavior.BehaviorCrops || crop.Build != uint8(plant.Rice) || crop.Name != string(behavior.CropFoodPlot) {
		t.Fatalf("crop command=%+v", crop)
	}
	tactical := []behavior.Command{
		{Kind: command.DraftPawn, Pawn: 1, Enabled: true, MapSet: true},
		{Kind: command.SetTurretHold, Target: 100, Enabled: true, MapSet: true},
	}
	in := append([]behavior.Command{infra, crop}, tactical...)
	if err := r.submit("test.gate", in); err != nil {
		t.Fatal(err)
	}
	if len(r.pending) != len(in) {
		t.Fatalf("pending %d, want %d", len(r.pending), len(in))
	}
	for i := range in {
		want := in[i]
		want.Provider = "test.gate" // the gate names the provider that queued it
		if r.pending[i] != want {
			t.Fatalf("command %d rewritten: %+v != %+v", i, r.pending[i], want)
		}
	}
}

func TestSubmitRefusesWhatNoOwnerCouldRepair(t *testing.T) {
	r := gateRunner(t)
	for name, c := range map[string]behavior.Command{
		"no map set":    {Kind: command.DraftPawn},
		"unknown map":   {Kind: command.DraftPawn, Map: 99, MapSet: true},
		"empty message": {Kind: command.ScriptMessage, Mode: command.ScriptNote, Name: " ", MapSet: true},
		"unknown item":  {Kind: command.ScriptSpawn, Name: "core.nope", Count: 1, MapSet: true},
		"huge spawn":    {Kind: command.ScriptSpawn, Name: "core.wood", Count: 100000, MapSet: true},
	} {
		before := len(r.pending)
		if err := r.submit("test.gate", []behavior.Command{c}); err == nil || len(r.pending) != before {
			t.Errorf("%s: accepted (err=%v)", name, err)
		}
	}
	if err := r.submit("test.gate", []behavior.Command{wallFrame(0, 1, 1), wallFrame(0, 1, 1)}); err == nil {
		t.Error("repeated placement accepted")
	}
	ok := []behavior.Command{
		{Kind: command.ScriptMessage, Mode: command.ScriptNote, Name: "hi", MapSet: true},
		{Kind: command.ScriptMessage, Mode: command.ScriptLetter, Name: "T\nbody", MapSet: true},
		{Kind: command.ScriptSpawn, Name: "core.wood", Count: 5, MapSet: true},
	}
	if err := r.submit("test.gate", ok); err != nil {
		t.Fatal(err)
	}
}

func TestSubmitLetsAFloorShareACellWithAnObject(t *testing.T) {
	r := gateRunner(t)
	floor := wallFrame(0, 3, 3)
	floor.Build = uint8(construction.Floor)
	bed := wallFrame(0, 3, 3)
	bed.Build = uint8(construction.Bed)
	if err := r.submit("test.gate", []behavior.Command{floor, bed}); err != nil {
		t.Fatalf("floor plus bed on one cell refused: %v", err)
	}
	other := wallFrame(0, 4, 4)
	other.Build = uint8(construction.Floor)
	if err := r.submit("test.gate", []behavior.Command{other, other}); err == nil {
		t.Error("two floors on one cell accepted")
	}
	wall := wallFrame(0, 5, 5)
	bed2 := wall
	bed2.Build = uint8(construction.Bed)
	if err := r.submit("test.gate", []behavior.Command{wall, bed2}); err == nil {
		t.Error("wall and bed (both objects) on one cell accepted")
	}
}

func TestSubmitRefusesAFloorUnderAnObjectThatCoversFloors(t *testing.T) {
	r := gateRunner(t)
	for _, kind := range []construction.Kind{construction.Wall, construction.Cooler, construction.Vent, construction.Fence} {
		floor := wallFrame(0, 6, 6)
		floor.Build = uint8(construction.Floor)
		obj := wallFrame(0, 6, 6)
		obj.Build = uint8(kind)
		for name, order := range map[string][]behavior.Command{"floor first": {floor, obj}, "object first": {obj, floor}} {
			if err := r.submit("test.gate", order); err == nil {
				t.Errorf("%s: floor under %s accepted", name, construction.DefOf(kind).Name)
			}
		}
	}
	if len(r.pending) != 0 {
		t.Fatalf("a refused proposal left commands behind: %d", len(r.pending))
	}
	for _, kind := range []construction.Kind{construction.Bed, construction.Table, construction.Door, construction.Lamp} {
		floor := wallFrame(0, 7, 7)
		floor.Build = uint8(construction.Floor)
		obj := wallFrame(0, 7, 7)
		obj.Build = uint8(kind)
		if err := r.submit("test.gate", []behavior.Command{floor, obj}); err != nil {
			t.Errorf("floor under %s refused: %v", construction.DefOf(kind).Name, err)
		}
	}
}

func TestFloorAndBedProposalBecomesTwoFramesOnApply(t *testing.T) {
	g := game.New(game.Config{Seed: 5, Width: 32, Height: 24})
	p := scriptedProvider{manifest: behavior.Manifest{ID: "test.floorbed", EveryTicks: 500, StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.PlaceFrames}},
		propose: func(behavior.ReadView, []byte) (behavior.Proposal, error) {
			floor := wallFrame(0, 8, 8)
			floor.Build = uint8(construction.Floor)
			bed := wallFrame(0, 8, 8)
			bed.Build = uint8(construction.Bed)
			return behavior.Proposal{Commands: []behavior.Command{floor, bed}}, nil
		}}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	kinds := map[string]bool{}
	for _, f := range g.World().Frames {
		if f.X == 8 && f.Y == 8 {
			kinds[f.Kind] = true
		}
	}
	if !kinds["floor"] || !kinds["bed"] || len(h.Failures()) != 0 {
		t.Fatalf("floor+bed on one cell: frames=%v failures=%v", g.World().Frames, h.Failures())
	}
}
