// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasmhost_test

import (
	"context"
	"os"
	"testing"

	"github.com/zeebo/xxh3"
	"rimworld-go/api/headless"
	"rimworld-go/api/wasmhost"
	"rimworld-go/pkg/modapi"
)

// The planner that the product ships, with its product manifest. It is built
// outside of this repository: S1_GUEST names the file.
func TestRealGuestLoadsAndAnswersAnEvent(t *testing.T) {
	file := os.Getenv("S1_GUEST")
	if file == "" {
		t.Skip("S1_GUEST is not set")
	}
	code, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	fleet, err := wasmhost.OpenFleet(context.Background(), nil, []wasmhost.Guest{{Spec: realGuestSpec(code), Bytes: code}})
	if err != nil {
		t.Fatal(err)
	}
	defer fleet.Close()
	h := fleet.Hosts[0]
	for _, err := range []error{h.BindExternalColony("owner", "session"), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := headless.New(headless.Config{Seed: 7, Width: 64, Height: 64, Colony: true, Modules: fleet.Modules})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Step(3); err != nil {
		t.Fatal(err)
	}
	before := h.Stats()[0]
	if before.Off || before.Calls == 0 || len(s.Failures()) != 0 {
		t.Fatalf("after three ticks: %+v, failures %v, problems %v", before, s.Failures(), h.Problems())
	}
	column, _ := headless.WorkColumn(0)
	if err := s.ApplyNow(headless.Command{Kind: headless.SetWorkPriority, Pawn: uint64(s.Residents()[0].ID), Work: column, Count: 2}); err != nil {
		t.Fatal(err)
	}
	after := h.Stats()[0]
	if after.Off || after.Calls <= before.Calls || after.Fuel <= before.Fuel || len(s.Failures()) != 0 {
		t.Fatalf("the player's command: %+v then %+v, failures %v, problems %v", before, after, s.Failures(), h.Problems())
	}
	if err := s.Step(20); err != nil {
		t.Fatal(err)
	}
	if st := h.Stats()[0]; st.Off || len(s.Failures()) != 0 {
		t.Fatalf("after twenty more ticks: %+v, failures %v, problems %v", st, s.Failures(), h.Problems())
	}
	t.Logf("%d bytes, %d calls, %d fuel, %d requests to the planner", len(code), h.Stats()[0].Calls, h.Stats()[0].Fuel, len(h.DrainExternalRequests()))
}

func realGuestSpec(code []byte) wasmhost.Spec {
	return wasmhost.Spec{Namespace: "s1", ProviderID: "s1.colony_ai", ABIVersion: wasmhost.ABI, StateVersion: 4,
		AssetVersion: "test", AssetSize: len(code), AssetXXH3: xxh3.Hash(code),
		FuelPerCall: 1 << 32, MemoryPages: 8192, ModCommands: true, AtomicProviderCallbacks: true,
		Limits: wasmhost.Options{MaxPages: 8192, MaxBody: 1 << 20, MaxWeight: 4 << 20, StackBudget: 64 << 20,
			MaxExternalBytes: 16 << 20, MaxExternalPendingBytes: 64 << 20, MaxStateBytes: 16 << 20, ContextStateLimit: true, StateSizeProbe: true,
			ObservationPageRows: 4096, ObservationPageBytes: 8 << 20, ObservationWorkPerTick: 4096,
			ObservationReplyBytesPerTick: 32 << 20, ObservationImportsPerTick: 128, ScopedObservationWake: true},
		ExternalFeeds: []wasmhost.ExternalFeedDeclaration{{Name: "s1.planner", MaxBytes: 16 << 20}},
		Capabilities: []modapi.Capability{modapi.ReadWorld, modapi.ProposeCommands, modapi.SubscribeEvents, modapi.PlaceFrames,
			modapi.ControlJobs, modapi.ManageWorkPriorities, modapi.ControlTactics, modapi.ManageBuilding, modapi.ConfigureBills,
			modapi.ConfigureHaul, modapi.DesignateMines, modapi.ManageCrops, modapi.ManageAnimals},
		Cadences: []modapi.Cadence{{Name: "observation", Scope: modapi.ScopeMap, Interval: 1}},
		Events: []modapi.EventKind{modapi.CommandResult, modapi.PlayerEdit, modapi.PlayerCommand, modapi.ObservationChanged,
			modapi.PawnDowned, modapi.IncidentFired}}
}
