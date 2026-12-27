// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/power"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// BehaviorPowerGenerating reports that a connected producer gives power now.
func BehaviorPowerGenerating(g *game.Game) (generating bool) {
	readBehaviorConstructionRooms(g, func() {
		c := game.S1PowerGraph(g)
		ids, specs := game.S1PowerCacheIds(c), game.S1PowerCacheSpecs(c)
		for _, i := range game.S1PowerCacheOrder(c) {
			if specs[i].Role == power.Producer && game.S1LiveOutput(g, ids[i]) > 0 {
				generating = true
				return
			}
		}
	})
	return
}

func behaviorBuildingPower(g *game.Game, id uint64, s power.Spec) behavior.BuildingPower {
	bid := entity.EntityID(id)
	graph := game.S1PowerCacheGraph(game.S1PowerGraph(g))
	out := behavior.BuildingPower{
		Role: s.Role.String(), Net: graph.Net(id), On: game.S1PowerOn(g, bid), Want: game.S1PowerWantOn(g, bid),
		Draw: s.Draw, CapacityWh: int64(s.CapWh), Toggle: s.Toggle,
	}
	if s.Thermostat() {
		out.Thermostat, out.HasThermostat = game.S1ThermoTarget(g, bid), true
	}
	switch s.Role {
	case power.Producer:
		out.Output = game.S1LiveOutput(g, bid)
	case power.Consumer:
		if game.S1Powered(g, bid) {
			out.Use = game.S1PowerWant(g, bid, s)
		}
	case power.Storage:
		if st := game.S1MapPw(game.S1CurrentMap(g)); st != nil {
			out.Charge = game.S1PowerStateCharge(st)[bid] / power.WTicksPerWh
		}
	}
	if link, ok := graph.Link(id); ok {
		out.LinkNext = link.Next
	}
	return out
}

type powerGenHost struct{ g *game.Game }

// planHost answers powerplan from the map as it stands.
type planHost struct{ powerGenHost }

func (h planHost) Graph() ([]power.Node, []entity.EntityID, []power.Spec) {
	c := game.S1PowerGraph(h.g)
	return game.S1PowerCacheNodes(c), game.S1PowerCacheIds(c), game.S1PowerCacheSpecs(c)
}

func (h planHost) Device(id entity.EntityID) (bool, int) {
	return game.S1PowerOn(h.g, id), game.S1GenOutput(h.g, id)
}

func (h planHost) Building(id entity.EntityID) (construction.Building, bool) {
	return game.S1MapBldgs(game.S1CurrentMap(h.g)).Get(id)
}

func (h planHost) Dims() (int, int, uint64) {
	return h.g.Width(), h.g.Height(), uint64(game.S1Entities(h.g).Peek()) + 1
}

func (h planHost) Blocked(k construction.Kind) bool {
	return game.S1BuildLocked(h.g, k) || game.S1SolarFlare(h.g)
}

func (h planHost) UnderSky(x, y int) bool { return game.S1UnderSky(h.g, x, y) }

func (h planHost) WindClear(id entity.EntityID, b construction.Building) int {
	m := game.S1CurrentMap(h.g)
	return game.S1BridgeStateInd(game.S1MapBr(m)).WindClear(*game.S1NewIndustryHostG(h.g), game.S1MapBldgs(m), id, b)
}

func (h planHost) Mill(id entity.EntityID, b construction.Building) int {
	m := game.S1BridgeStateInd(game.S1MapBr(game.S1CurrentMap(h.g))).Mill(*game.S1NewIndustryHostG(h.g))
	return industry.S1MillOutput(m, id, b)
}

type planFitHost struct{ planHost }

func (h planFitHost) LiveOutput(id entity.EntityID) int { return game.S1LiveOutput(h.g, id) }
func (h planFitHost) On(id entity.EntityID) bool        { return game.S1PowerOn(h.g, id) }
func (h planFitHost) Want(id entity.EntityID, s power.Spec) int {
	return game.S1PowerWant(h.g, id, s)
}
