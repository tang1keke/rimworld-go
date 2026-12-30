// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless_test

import (
	"errors"
	"slices"
	"testing"

	"rimworld-go/api/headless"
	"rimworld-go/pkg/modapi"
)

// echo answers module command 7 with a message and refuses any other.
type echo struct{ hours }

func (echo) Manifest() modapi.Manifest {
	m := hours{}.Manifest()
	m.ID = "mini.projects.planner"
	return m
}

func (echo) HandleCommand(_ modapi.ReadView, state []byte, kind uint16, payload []byte) (modapi.Proposal, error) {
	if kind != 7 {
		return modapi.Proposal{}, errors.New("unknown kind")
	}
	return modapi.Proposal{State: append(slices.Clone(state), payload...)}, nil
}

func echoMods() []modapi.Module {
	return []modapi.Module{{ID: "mini", Name: "Mini", Release: "1.0", Game: []string{"0.1"}, Version: 1,
		Providers: []modapi.Provider{echo{}}}}
}

func TestApplyNowRunsAtTheCurrentTickAndReplaysFromItsJournal(t *testing.T) {
	cfg := headless.Config{Seed: 5, Width: 16, Height: 10, Modules: echoMods()}
	a, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Step(4); err != nil {
		t.Fatal(err)
	}
	tick := a.Tick()
	if err := a.ApplyNow(headless.ModCommand("mini", 7, []byte("x"))); err != nil {
		t.Fatalf("applied command refused: %v", err)
	}
	if a.Tick() != tick {
		t.Fatalf("ApplyNow moved time: %d -> %d", tick, a.Tick())
	}
	if err := a.ApplyNow(headless.ModCommand("mini", 9, nil)); err == nil || err.Error() != "unknown kind" {
		t.Fatalf("handler refusal not returned: %v", err)
	}
	a.Submit(headless.ModCommand("mini", 7, []byte("y")))
	if err := a.Step(5); err != nil {
		t.Fatal(err)
	}
	j := a.Journal()
	if len(j) != 3 || !j[0].Now || j[0].Tick != tick || j[2].Now {
		t.Fatalf("journal %+v", j)
	}
	b, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Replay(j); err != nil {
		t.Fatal(err)
	}
	if err := b.Step(int(a.Tick() - b.Tick())); err != nil {
		t.Fatal(err)
	}
	if b.StateHash() != a.StateHash() || len(b.Journal()) != len(j) {
		t.Fatal("replay from the journal diverged")
	}
}

func TestReadViewCarriesTheSessionCalendarAndTotals(t *testing.T) {
	s, err := headless.New(headless.Config{Seed: 5, Width: 16, Height: 10, Calendar: headless.CalendarPolicy{DaysPerQuadrum: 60, Revision: 1}, Modules: echoMods()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	view := s.ReadView().(interface {
		Calendar() modapi.Calendar
		Seed() uint64
	})
	c := view.Calendar()
	if c.QuadrumDays != 60 || c.TicksPerDay == 0 || c.TicksPerQuadrum != 60*c.TicksPerDay || c.TicksPerYear != 4*c.TicksPerQuadrum {
		t.Fatalf("calendar %+v", c)
	}
	if view.Seed() != 5 {
		t.Fatalf("seed %d", view.Seed())
	}
}

func TestProviderStateReadsTheStateUpdatedByAProviderCommand(t *testing.T) {
	s, err := headless.New(headless.Config{Seed: 5, Width: 16, Height: 10, Modules: echoMods()})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := s.ProviderState("mini.projects.planner"); !ok || len(got) != 0 {
		t.Fatalf("initial provider state %q %v", got, ok)
	}
	if _, ok := s.ProviderState("mini"); ok {
		t.Fatal("a module ID is not a provider ID")
	}
	if err := s.ApplyNow(headless.ModCommand("mini", 7, []byte("handled"))); err != nil {
		t.Fatal(err)
	}
	got, ok := s.ProviderState("mini.projects.planner")
	if !ok || string(got) != "handled" {
		t.Fatalf("provider-owned state %q %v", got, ok)
	}
	got[0] = 'X'
	if again, _ := s.ProviderState("mini.projects.planner"); string(again) != "handled" {
		t.Fatalf("provider state aliases its caller: %q", again)
	}
}

func TestColonyStartNamesSetTheStartRosterAndProviderStateReplays(t *testing.T) {
	cfg := headless.Config{Seed: 5, Width: 64, Height: 64, Colony: true, StartNames: []string{"Kotone", "Misuzu"}, Modules: echoMods()}
	s, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ps := s.Residents()
	if len(ps) != 2 || ps[0].Name != "Kotone" || ps[1].Name != "Misuzu" {
		t.Fatalf("start colonists %+v", ps)
	}
	input := []byte("abc")
	if err := s.SetProviderState("mini.projects.planner", input); err != nil {
		t.Fatal(err)
	}
	input[0] = 'X'
	got, ok := s.ProviderState("mini.projects.planner")
	if !ok || string(got) != "abc" {
		t.Fatalf("provider state %q %v", got, ok)
	}
	got[0] = 'X'
	if again, _ := s.ProviderState("mini.projects.planner"); string(again) != "abc" {
		t.Fatalf("provider state aliases its reader: %q", again)
	}
	journal := s.Journal()
	if len(journal) != 1 || journal[0].Provider != "mini.projects.planner" || string(journal[0].State) != "abc" {
		t.Fatalf("provider set journal %+v", journal)
	}
	journal[0].State[0] = 'X'
	if again := s.Journal(); len(again) != 1 || string(again[0].State) != "abc" {
		t.Fatalf("journal state aliases its reader: %+v", again)
	}
	if err := s.SetProviderState("nope", nil); err == nil {
		t.Fatal("an unknown provider is refused")
	}
	if err := s.SetProviderState("mini.projects.planner", make([]byte, (1<<20)+1)); err == nil {
		t.Fatal("provider state over 1 MiB is refused")
	}
	if got := len(s.Journal()); got != 1 {
		t.Fatalf("refused provider sets changed the journal: %d entries", got)
	}
	b, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Replay(s.Journal()); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.ProviderState("mini.projects.planner"); string(got) != "abc" {
		t.Fatal("replay sets the provider state")
	}
	bad, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := bad.Replay([]headless.JournalEntry{{Tick: bad.Tick(), Provider: "nope"}}); err == nil {
		t.Fatal("replay silently ignored an unknown provider state")
	}
}
