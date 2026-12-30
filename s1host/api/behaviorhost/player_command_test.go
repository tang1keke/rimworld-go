// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"reflect"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

type playerCommandProvider struct {
	events []behavior.Event
}

func (*playerCommandProvider) Manifest() behavior.Manifest {
	return behavior.Manifest{
		ID: "test.player-command", EveryTicks: 500, StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.SubscribeEvents},
		Events:       []behavior.EventKind{behavior.PlayerCommand},
	}
}

func (*playerCommandProvider) Propose(behavior.ReadView, []byte) (behavior.Proposal, error) {
	return behavior.Proposal{}, nil
}

func (p *playerCommandProvider) OnEvents(_ behavior.ReadView, _ []byte, events []behavior.Event) (behavior.Proposal, error) {
	p.events = append(p.events, events...)
	return behavior.Proposal{}, nil
}

func TestPlayerCommandEventReachesGoProviderBeforeRefusal(t *testing.T) {
	g := game.New(game.Config{Seed: 1, Width: 24, Height: 16})
	pawn, err := g.SpawnNamedPawn(8, 8, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	provider := &playerCommandProvider{}
	h, err := attachProviders(g, provider)
	if err != nil {
		t.Fatal(err)
	}

	g.ForceBreak(pawn, mentalbreak.Tantrum)
	original := behavior.Command{Kind: command.DraftPawn, Pawn: uint64(pawn), MapSet: true, Map: 0, Enabled: true}
	if reason := h.ApplyNow(original); reason != "mental_break" {
		t.Fatalf("draft refusal = %q, want mental_break", reason)
	}
	if len(provider.events) != 1 {
		t.Fatalf("provider events = %+v, want one pre-apply command event", provider.events)
	}
	event := provider.events[0]
	if event.Kind != behavior.PlayerCommand || event.PlayerCommand == nil ||
		event.PlayerCommand.Kind != command.DraftPawn || event.PlayerCommand.Map != 0 ||
		event.PlayerCommand.Command != original ||
		len(event.PlayerCommand.Targets) != 1 || event.PlayerCommand.Targets[0] != uint64(pawn) {
		t.Fatalf("provider player-command event = %+v", event)
	}
}

func TestEventOfPlayerCommandCopiesTargetsAndIsExportedByModAPI(t *testing.T) {
	targets := []uint64{17, 23}
	original := behavior.Command{Kind: command.SetAnimalMaster, Pawn: 17, Target: 23, MapSet: true, Map: 4, Name: "Ada"}
	got, ok := eventOf(scripting.Event{
		Hook:          scripting.OnPlayerCommand,
		TickBatch:     true,
		PlayerCommand: scripting.PlayerCommand{Kind: command.SetAnimalMaster, Map: 4, Targets: targets, Command: original},
	})
	if !ok || !got.TickBatch || got.Kind != behavior.PlayerCommand || got.PlayerCommand == nil {
		t.Fatalf("eventOf player command = %+v, ok=%v", got, ok)
	}
	targets[0] = 99
	if got.PlayerCommand.Targets[0] != 17 || got.PlayerCommand.Targets[1] != 23 {
		t.Fatalf("event adapter shares target storage: %+v", got.PlayerCommand)
	}
	if modapi.PlayerCommand != behavior.PlayerCommand {
		t.Fatalf("modapi event kind = %q, want %q", modapi.PlayerCommand, behavior.PlayerCommand)
	}
	var publicFacts modapi.PlayerCommandFacts = *got.PlayerCommand
	if publicFacts.Kind != command.SetAnimalMaster || publicFacts.Command != original || publicFacts.Map != 4 {
		t.Fatalf("modapi facts = %+v", publicFacts)
	}
}

func TestPlayerEventsKeepEffectiveMapAtGoBoundary(t *testing.T) {
	c := behavior.Command{Kind: command.SetWorkEnabled, Pawn: 41, Work: command.WorkHaul, Enabled: true}
	for _, tc := range []struct {
		ev   scripting.Event
		kind behavior.EventKind
	}{
		{scripting.Event{Hook: scripting.OnPlayerCommand, PlayerCommand: scripting.PlayerCommand{Map: 7, Kind: c.Kind, Command: c}}, behavior.PlayerCommand},
		{scripting.Event{Hook: scripting.OnPlayerEdit, Edit: scripting.PlayerEdit{Map: 7, Pawn: c.Pawn, Command: c}}, behavior.PlayerEdit},
	} {
		ev, ok := eventOf(tc.ev)
		if !ok || ev.Map != 7 || ev.Kind != tc.kind {
			t.Fatalf("effective map lost in Go event: %+v", ev)
		}
		if tc.kind == behavior.PlayerEdit && (ev.Edit == nil || ev.Edit.Map != 7) ||
			tc.kind == behavior.PlayerCommand && (ev.PlayerCommand == nil || ev.PlayerCommand.Map != 7) {
			t.Fatalf("effective map missing from facts: %+v", ev)
		}
	}
}

// A completed player command leaves no deferred event behind. The live
// native registry and the reconstructed native registry must nevertheless
// assign exactly the same ordinal to the next real command.
func TestPlayerCommandCompletedDeliverySaveReplay(t *testing.T) {
	g := game.New(game.Config{Seed: 1, Width: 24, Height: 16})
	pawn, err := g.SpawnNamedPawn(8, 8, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	p := &playerCommandProvider{}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	draft := behavior.Command{Kind: command.DraftPawn, Pawn: uint64(pawn), MapSet: true, Map: 0, Enabled: true}
	if why := h.ApplyNow(draft); why != "" {
		t.Fatal(why)
	}
	if len(p.events) != 1 || p.events[0].Sequence == 0 || h.EventSequence() != p.events[0].Sequence {
		t.Fatalf("first live command: %+v watermark=%d", p.events, h.EventSequence())
	}
	st, err := h.ExportStates()
	if err != nil || len(st) != 1 || len(st[0].Deferred) != 0 {
		t.Fatalf("fixture requires a completed event: %+v %v", st, err)
	}
	// Load warms derived room indexes; compare the same native state.
	g.World()
	replayP := &playerCommandProvider{}
	replay, replayH, err := loadProviders(mustStore(t, h), replayP)
	if err != nil {
		t.Fatal(err)
	}
	if replayH.EventSequence() != h.EventSequence() || replay.StateHash() != g.StateHash() {
		t.Fatalf("checkpoint ordinal/hash differs: live=%d replay=%d", h.EventSequence(), replayH.EventSequence())
	}
	// Attaching a new trusted host to the same game must preserve the live
	// registry watermark too; this is not a fresh simulation.
	newP := &playerCommandProvider{}
	replayH, err = attachProviders(replay, newP)
	if err != nil {
		t.Fatal(err)
	}
	draft.Enabled = false
	for _, cur := range []*Runner{h, replayH} {
		if why := cur.ApplyNow(draft); why != "" {
			t.Fatal(why)
		}
	}
	if len(newP.events) != 1 || len(p.events) != 2 || !reflect.DeepEqual(newP.events[0], p.events[1]) {
		t.Fatalf("actual player command after restore differs: live=%+v replay=%+v", p.events, newP.events)
	}
	if g.StateHash() != replay.StateHash() {
		t.Fatal("post-command native state differs")
	}
}
