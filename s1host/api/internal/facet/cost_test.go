// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

// BenchmarkStockTick is a tick of a busy colony without a host, with one that
// nobody asks anything, with the stock lanes following, and with those lanes
// reading every 60 ticks. Compare them with each other.
func BenchmarkStockTick(b *testing.B) {
	names := make([]string, 29)
	for i := range names {
		names[i] = "P" + string(rune('A'+i))
	}
	for _, mode := range []string{"no host", "nothing followed", "stock followed", "stock read each 60"} {
		b.Run(mode, func(b *testing.B) {
			g, err := game.S1NewColony(game.Config{Seed: 5, Width: 120, Height: 120}, names)
			if err != nil {
				b.Fatal(err)
			}
			m := game.S1CurrentMap(g)
			hx, hy := game.S1Home(g)
			for i := range 500 {
				k := []item.Kind{item.Wood, item.Steel, item.Meal, item.Cloth}[i%4]
				if _, err := g.SpawnStack(k, 40, hx-20+i%40, hy+10+i/40); err != nil {
					b.Fatal(err)
				}
			}
			g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: hx - 20, Y: hy - 25, X2: hx + 20, Y2: hy - 12})
			g.Enqueue(command.Command{Kind: command.DesignateHaul, X: 0, Y: 0, X2: 119, Y2: 119, Enabled: true})
			var w *watched
			var scopes []*scope
			if mode != "no host" {
				t := &testing.T{}
				w = watchOver(colony{t, g, m}, stockGroups()...)
				if mode != "nothing followed" {
					for _, f := range []modapi.FacetID{modapi.ObservationFacetItems, modapi.ObservationFacetStockSource, modapi.ObservationFacetMapStock, modapi.ObservationFacetMaterialFacts} {
						scopes = append(scopes, w.scope(f, deltaMask(f)))
					}
				}
			}
			g.Step(300)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if mode == "stock read each 60" && i%60 == 0 {
					for _, s := range scopes {
						at := w.e.ChangesSince(0, s.at.Epoch, s.at.To, []modapi.FacetFamilies{s.read}, 128)
						for at.More {
							at = w.e.ChangesSince(0, at.Epoch, at.To, []modapi.FacetFamilies{s.read}, 128)
						}
						s.at = at
					}
				}
				g.Step(1)
			}
		})
	}
}

// BenchmarkStockEndOfTick is only what the host does at the end of a tick, in
// which some stacks were carried on, claimed and split.
func BenchmarkStockEndOfTick(b *testing.B) {
	g := game.New(game.Config{Seed: 5, Width: 120, Height: 120})
	m := game.S1CurrentMap(g)
	w := watchOver(colony{&testing.T{}, g, m}, stockGroups()...)
	var ids []entity.EntityID
	for i := range 500 {
		id, err := g.SpawnStack(item.Wood, 40, 20+i%40, 40+i/40)
		if err != nil {
			b.Fatal(err)
		}
		ids = append(ids, id)
	}
	w.stockScopes()
	stacks, reserve := game.S1MapStacks(m), game.S1MapReserve(m)
	b.ReportAllocs()
	for i := range b.N {
		for j := range 5 {
			st, _ := stacks.Get(ids[j])
			st.Carrier, st.X = 9999, 20+i%50
			stacks.Set(ids[j], st)
		}
		reserve.ReleaseOwner(77)
		reserve.TryCount(77, ids[10+i%50], 3, 40)
		w.e.Announce()
		w.q.Reset()
	}
}
