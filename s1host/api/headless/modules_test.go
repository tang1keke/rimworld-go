// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"rimworld-go/api/headless"
	"rimworld-go/pkg/modapi"
)

// hours notes each hour in its state and tells the player.
type hours struct{}

func (hours) Manifest() modapi.Manifest {
	return modapi.Manifest{ID: "mini.hours", EveryTicks: 1 << 30, StateVersion: 1,
		Events:       []modapi.EventKind{modapi.HourTick},
		Capabilities: []modapi.Capability{modapi.ReadWorld, modapi.ProposeCommands, modapi.SubscribeEvents, modapi.PostMessages}}
}
func (hours) Propose(modapi.ReadView, []byte) (modapi.Proposal, error) { return modapi.Proposal{}, nil }
func (hours) OnEvents(_ modapi.ReadView, state []byte, _ []modapi.Event) (modapi.Proposal, error) {
	return modapi.Proposal{Commands: []modapi.Command{{Kind: modapi.ScriptMessage, Mode: modapi.ScriptNote, Name: "mini saw hour", MapSet: true}},
		State: append(slices.Clone(state), 'h')}, nil
}

// A session with a module goes on from a checkpoint as if nothing had happened,
// and does not pretend that the core's save alone holds it.
func TestModulesGoOnFromACheckpoint(t *testing.T) {
	mods := []modapi.Module{{ID: "mini", Name: "Mini", Release: "1.0", Game: []string{"0.1"}, Version: 1, Providers: []modapi.Provider{hours{}}}}
	s, err := headless.New(headless.Config{Seed: 5, Width: 16, Height: 10, Modules: mods})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Step(6000); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(&bytes.Buffer{}, "x"); !errors.Is(err, headless.ErrModuleSave) {
		t.Fatalf("a save that loses the modules: %v", err)
	}
	c, err := s.Checkpoint("x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := headless.Resume(c, nil, nil); err == nil {
		t.Fatal("a checkpoint went on without its module")
	}
	r, err := headless.Resume(c, mods, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.World()
	for _, x := range []*headless.Session{s, r} {
		if err := x.Step(6000); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := s.ProviderState("mini.hours")
	b, _ := r.ProviderState("mini.hours")
	if len(a) < 4 || !bytes.Equal(a, b) || s.StateHash() != r.StateHash() || len(s.Failures())+len(r.Failures()) != 0 {
		t.Fatalf("states %q and %q, hashes %x and %x, failures %v %v", a, b, s.StateHash(), r.StateHash(), s.Failures(), r.Failures())
	}
}
