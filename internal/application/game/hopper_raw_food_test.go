// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"testing"

	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// hopperYard is a hauler, a hopper at 9,5 and a default stockpile at
// 16..22, 1..10, which the hopper outranks.
func hopperYard(t *testing.T) (*Game, entity.EntityID) {
	t.Helper()
	g := New(Config{Seed: 1, Width: 24, Height: 12})
	ada, err := g.SpawnNamedPawn(1, 1, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	onlyWork(g, ada, work.Haul)
	buildNow(t, g, construction.Hopper, item.Steel, construction.South, 9, 5)
	g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: 16, Y: 1, X2: 22, Y2: 10})
	g.Step(1)
	return g, ada
}

// TestHaulersKeepGoodsOutOfHoppers (wiki: Hopper): of a loose stack of raw
// food and one of steel, cloth or hay, only the food goes to the hopper.
func TestHaulersKeepGoodsOutOfHoppers(t *testing.T) {
	t.Parallel()
	for _, k := range []item.Kind{item.Steel, item.Cloth, item.Hay} {
		t.Run(k.String(), func(t *testing.T) {
			t.Parallel()
			g, ada := hopperYard(t)
			goods, err := g.SpawnStack(k, 5, 5, 5)
			if err != nil {
				t.Fatal(err)
			}
			runFed(g, 60, ada)
			if st := mustStack(g, goods); st.Carrier != 0 || st.X < 16 || st.Qty != 5 {
				t.Errorf("%s lies at %d,%d (%+v), want the stockpile", k, st.X, st.Y, st)
			}
			food, err := g.SpawnStack(item.Potatoes, 20, 5, 5)
			if err != nil {
				t.Fatal(err)
			}
			runFed(g, 60, ada)
			if st := mustStack(g, food); st.Carrier != 0 || st.X != 9 || st.Y != 5 {
				t.Errorf("potatoes lie at %d,%d, want the hopper", st.X, st.Y)
			}
		})
	}
}

// TestOlderHopperIsClearedOfGoods: a save whose hopper filter lists goods
// loads with the same state hash; the steel lying in the hopper is hauled out
// once, whole, and stays out, and the hopper is then filled with food.
func TestOlderHopperIsClearedOfGoods(t *testing.T) {
	t.Parallel()
	g, ada := hopperYard(t)
	z, ok := g.storageAt(9, 5)
	if !ok || z.Kind != zone.KindHopper {
		t.Fatalf("no hopper zone: %+v", z)
	}
	goods, _ := zone.Resolve("Raw resources")
	textiles, _ := zone.Resolve("Manufactured")
	g.zones.Update(z.ID, func(z *zone.Zone) { z.Filter = z.Filter.Or(goods).Or(textiles) })
	steel, err := g.SpawnStack(item.Steel, 40, 9, 5)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := g.Save(&buf, "older"); err != nil {
		t.Fatal(err)
	}
	h, _, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if h.StateHash() != g.StateHash() {
		t.Error("loading changed the state hash")
	}
	trips, carried := 0, false
	for range 24000 {
		h.SetNeeds(ada, needs.Full, needs.Full)
		h.Step(1)
		now := mustStack(h, steel).Carrier != 0
		if now && !carried {
			trips++
		}
		carried = now
	}
	if st := mustStack(h, steel); trips != 1 || st.Qty != 40 || st.X < 16 {
		t.Fatalf("steel carried %d times, now %d at %d,%d; want one trip to the stockpile", trips, st.Qty, st.X, st.Y)
	}
	food, err := h.SpawnStack(item.Potatoes, 20, 5, 5)
	if err != nil {
		t.Fatal(err)
	}
	runFed(h, 60, ada)
	if st := mustStack(h, food); st.X != 9 || st.Y != 5 {
		t.Errorf("potatoes lie at %d,%d, want the cleared hopper", st.X, st.Y)
	}
}
