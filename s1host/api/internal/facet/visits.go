// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// behaviorVisitRelations lists the home colonists id lately dealt with.
func behaviorVisitRelations(g *game.Game, id entity.EntityID) (out []behavior.VisitRelation) {
	latest := game.S1LastTalks(g, id)
	for _, other := range game.S1HomeColonists(g) {
		if tick, ok := latest[other]; ok {
			out = append(out, behavior.VisitRelation{Other: uint64(other), Opinion: int(game.S1Opinion(g, id, other)),
				OtherOpinion: int(game.S1Opinion(g, other, id)), LastInteractionTick: tick})
		}
	}
	return out
}
