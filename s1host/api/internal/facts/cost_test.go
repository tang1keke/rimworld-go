// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts_test

import (
	"testing"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// laneKinds are the facts the lanes of the product take.
var laneKinds = map[event.Kind]bool{
	event.KindPawnSpawned: true, event.KindPawnDespawned: true, event.KindPawnDied: true, event.KindPawnDowned: true, event.KindPawnTreated: true,
	event.KindPawnPackChanged: true, event.KindPawnBodyHealthChanged: true, event.KindPawnCapacityChanged: true, event.KindNeedBandChanged: true,
	event.KindJobStarted: true, event.KindJobEnded: true, event.KindOrderProgress: true, event.KindOrderSupplyDelivered: true,
	event.KindAnimalCarcassCreated: true, event.KindAnimalThreatChanged: true, event.KindPawnMentalThreatChanged: true,
	event.KindBuildingAdded: true, event.KindBuildingChanged: true, event.KindBuildingRemoved: true, event.KindBuildingDestroyed: true, event.KindBuildingRebuildCreated: true,
	event.KindFrameAdded: true, event.KindFrameChanged: true, event.KindFrameRemoved: true,
	event.KindItemAdded: true, event.KindItemChanged: true, event.KindItemRemoved: true, event.KindItemStored: true, event.KindItemProduced: true,
	event.KindPlantAdded: true, event.KindPlantChanged: true, event.KindPlantRemoved: true,
	event.KindZoneAdded: true, event.KindZoneChanged: true, event.KindZoneRemoved: true, event.KindDesignationAdded: true, event.KindDesignationRemoved: true,
	event.KindFireStarted: true, event.KindFireExtinguished: true, event.KindRaidersArrived: true, event.KindRaidersFled: true, event.KindRaidersLeft: true,
	event.KindRaidGroupStarted: true, event.KindRaidGroupEnded: true, event.KindResearchCompleted: true, event.KindObservationChanged: true,
}

// BenchmarkFactTick is a tick of a busy colony without a host, with one nobody
// takes facts from, with the facts the lanes take, and with the stock facets
// followed as well. Compare them with each other.
func BenchmarkFactTick(b *testing.B) {
	for _, mode := range []string{"no host", "nobody listens", "lanes listen", "lanes listen and follow"} {
		b.Run(mode, func(b *testing.B) {
			g, err := scene.Busy()
			if err != nil {
				b.Fatal(err)
			}
			if mode != "no host" {
				c := listen(&testing.T{}, g, func(k event.Kind) bool { return laneKinds[k] })
				if mode == "nobody listens" {
					c.hub.Subscribe(nil)
				}
				if mode == "lanes listen and follow" {
					for _, f := range []modapi.FacetID{modapi.ObservationFacetItems, modapi.ObservationFacetStockSource, modapi.ObservationFacetMapStock, modapi.ObservationFacetMaterialFacts} {
						c.seen.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: f, Families: modapi.ObservationFamilyMask(f)}}, 1<<16)
					}
				}
				defer game.UseS1Host(g, nil)
			}
			g.Step(300)
			b.ReportAllocs()
			b.ResetTimer()
			g.Step(b.N)
		})
	}
}
