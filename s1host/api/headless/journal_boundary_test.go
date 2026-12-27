// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva
package headless

import (
	"reflect"
	"slices"
	"testing"
)

func TestHeadlessJournalContainsOnlyNativeCommandsAndProviderState(t *testing.T) {
	typ := reflect.TypeOf(JournalEntry{})
	names := make([]string, 0, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		names = append(names, typ.Field(i).Name)
	}
	want := []string{"Tick", "Now", "Command", "Provider", "State"}
	if !slices.Equal(names, want) {
		t.Fatalf("Game Journal accepted application-owned input or lost native commands: %v", names)
	}
	ses := reflect.TypeOf(Session{})
	for i := 0; i < ses.NumField(); i++ {
		f := ses.Field(i)
		if f.Name == "external" || f.Name == "feed" || f.Name == "externalSinks" {
			t.Fatalf("Headless retains application-owned external channel %s", f.Name)
		}
	}
	s, err := New(Config{Seed: 5, Width: 24, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Step(3); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyNow(ModCommand("unknown", 9, nil)); err == nil {
		t.Fatal("native invalid command unexpectedly applied")
	}
	j := s.Journal()
	if len(j) != 1 || !j[0].Now || j[0].Tick != s.Tick() {
		t.Fatalf("native refusal not recorded: %+v", j)
	}
	fresh, err := New(Config{Seed: 5, Width: 24, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if err := fresh.Replay(j); err != nil {
		t.Fatal(err)
	}
	if fresh.StateHash() != s.StateHash() {
		t.Fatalf("native refusal Replay lost Game.StateHash: %x vs %x", fresh.StateHash(), s.StateHash())
	}
}
