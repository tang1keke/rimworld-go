// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
)

// Fogged reports an unexplored tile of a map.
func Fogged(m *game.S1MapState, x, y int) bool {
	g := game.S1MapGrid(m)
	return fogAt(game.S1MapFog(m), g.Width(), g.Height(), x, y)
}

// FreeNutrition is what stack id of the current map gives to eat, as far as it
// is fresh, not claimed and within reach from home.
func FreeNutrition(g *game.Game, id entity.EntityID) int {
	_, n := freeKindStackNutrition(game.S1CurrentMap(g), id, miningHomeBFS(g).Reachable)
	return n
}
