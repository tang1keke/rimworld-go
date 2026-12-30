// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless_test

import (
	"testing"

	"rimworld-go/api/headless"
	"rimworld-go/pkg/modapi"
)

// keeper reads the items of the home map once and then only what is told.
type keeper struct {
	at    modapi.ChangeBatch
	rows  int
	heard map[modapi.EventKind]int
}

func (*keeper) Manifest() modapi.Manifest {
	return modapi.Manifest{ID: "mini.keeper", EveryTicks: 10, StateVersion: 1,
		Events:       []modapi.EventKind{modapi.ObservationChanged, modapi.PawnJobStarted},
		Capabilities: []modapi.Capability{modapi.ReadWorld, modapi.ProposeCommands, modapi.SubscribeEvents}}
}
func (k *keeper) Propose(v modapi.ReadView, _ []byte) (modapi.Proposal, error) {
	const facet = modapi.ObservationFacetItems
	k.at = v.(modapi.ObservationChangesReadView).ChangesSince(0, k.at.Epoch, k.at.To, []modapi.FacetFamilies{{Facet: facet, Families: modapi.ObservationFamilyMask(facet)}}, 128)
	k.rows += len(k.at.Rows)
	return modapi.Proposal{}, nil
}
func (k *keeper) OnEvents(_ modapi.ReadView, _ []byte, es []modapi.Event) (modapi.Proposal, error) {
	for _, e := range es {
		k.heard[e.Kind]++
	}
	return modapi.Proposal{}, nil
}

// The modules of a session read the observation of its game and hear its facts,
// in a new session as in one that goes on from a checkpoint.
func TestModulesObserveTheirSession(t *testing.T) {
	mods := func(k *keeper) []modapi.Module {
		return []modapi.Module{{ID: "mini", Name: "Mini", Release: "1.0", Game: []string{"0.1"}, Version: 1, Providers: []modapi.Provider{k}}}
	}
	check := func(when string, s *headless.Session, k *keeper) {
		t.Helper()
		for y := 2; y < 60; y += 10 { // something to do
			s.Submit(headless.Command{Kind: modapi.DesignateCut, X: 0, Y: y, X2: 59, Y2: y + 9})
		}
		if err := s.Step(3000); err != nil {
			t.Fatal(err)
		}
		if k.at.Epoch == 0 || k.at.Unknown[0] != 0 || k.rows == 0 || k.heard[modapi.ObservationChanged] == 0 || k.heard[modapi.PawnJobStarted] == 0 {
			t.Fatalf("%s: epoch %d, unknown %v, %d rows, heard %v", when, k.at.Epoch, k.at.Unknown, k.rows, k.heard)
		}
		if f := s.Failures(); len(f) != 0 {
			t.Fatal(f)
		}
	}
	k := &keeper{heard: map[modapi.EventKind]int{}}
	s, err := headless.New(headless.Config{Seed: 5, Width: 60, Height: 60, Colony: true, Modules: mods(k)})
	if err != nil {
		t.Fatal(err)
	}
	check("new", s, k)
	c, err := s.Checkpoint("x")
	if err != nil {
		t.Fatal(err)
	}
	k = &keeper{heard: map[modapi.EventKind]int{}}
	if s, err = headless.Resume(c, mods(k), nil); err != nil {
		t.Fatal(err)
	}
	check("again", s, k)
}
