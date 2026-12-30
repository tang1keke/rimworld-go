// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"slices"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/observe"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// The edits of the last batch name the command as its provider sent it, however
// it was given; one that the core queued itself has no provider.
func TestConfigurationEditsNameTheirSender(t *testing.T) {
	g, h, err := newWithModules(game.Config{Seed: 7, Width: 32, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	g.ClearPlants(0, 0, 31, 23)
	g.SetGround(0, 0, 31, 23, "grass", "", "")
	if !g.BuildNow("workbench", "wood", "south", 10, 10) {
		t.Fatal("no bench")
	}
	mutations, _ := modapi.ObservationFieldFamily(modapi.ObservationFacetConfiguration, "Mutations")
	e := observe.New(watch.Of(g), &event.Queue{}, facet.Buildings())
	read := func() (out []behavior.Command) {
		t.Helper()
		page := e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetConfiguration, Families: mutations}}, 16)
		var row struct{ Mutations []behavior.ConfigMutation }
		if len(page.Rows) != 1 {
			t.Fatalf("%d rows", len(page.Rows))
		}
		if err := cbor.Unmarshal(page.Rows[0].Fields, &row); err != nil {
			t.Fatal(err)
		}
		for _, m := range row.Mutations {
			out = append(out, m.Command)
		}
		return out
	}
	bill := func(provider string, request uint64) behavior.Command {
		return behavior.Command{Kind: command.AddBill, X: 10, Y: 10, Recipe: uint8(recipe.Club), Mode: uint8(recipe.DoCount), Count: 1,
			Provider: provider, Request: request}
	}

	h.Enqueue(bill("test.a", 7))
	g.Enqueue(coreCommand(bill("", 0)))
	h.Enqueue(bill("test.b", 8))
	g.Step(1)
	if got, want := read(), []behavior.Command{bill("test.a", 7), bill("", 0), bill("test.b", 8)}; !slices.Equal(got, want) {
		t.Fatalf("queued: %+v, want %+v", got, want)
	}
	if why := h.ApplyNow(bill("test.c", 9)); why != "" {
		t.Fatal(why)
	}
	if got, want := read(), []behavior.Command{bill("test.c", 9)}; !slices.Equal(got, want) {
		t.Fatalf("applied now: %+v, want %+v", got, want)
	}
	if len(h.edits) != 1 {
		t.Errorf("%d edits remembered, the core lists one", len(h.edits))
	}
}
