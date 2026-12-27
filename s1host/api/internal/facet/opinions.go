// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/pawn/social"
	"rimworld-go/internal/domain/sim/entity"
)

// PawnFactsReadContext shares between the people of one read what their
// relations and opinions are worked out from.
type PawnFactsReadContext struct {
	prepared  bool
	g         *game.Game
	colonists []entity.EntityID
	index     map[entity.EntityID]int

	// pin is the pawn whose row is being built and last the other end of
	// the previous lookup: a social row asks about the same pair repeatedly.
	pinID, lastID   entity.EntityID
	pinIdx, lastIdx int

	// Per roster member, filled on first use.
	persons      []social.Person
	personSeen   []bool
	ancestry     []social.Ancestry
	ancestrySeen []bool

	// The pair's social edge (nil: none), one per unordered roster pair.
	edges    []*game.S1Edge
	edgeSeen []bool

	// Directed pair family and romance kin, row*roster+column, as spans of
	// one shared arena: most pairs are unrelated or share a short list.
	kinSpans []kinSpan
	kinArena []social.Kind

	// Directed pair opinions, row*roster+column. Most pairs are unrelated,
	// so a dense table avoids a ten-thousand-entry map at every K.
	opinionSeen []bool
	opinions    []int32
}
