// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package live puts together what watches a running game.
package live

import (
	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/facts"
	"rimworld-go/api/internal/observe"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/event"
)

// Of is the observation engine and the fact queue of g. A game has one pair.
func Of(g *game.Game) (*observe.Engine, *facts.Hub) {
	w, queue := watch.Of(g), &event.Queue{}
	engine := observe.New(w, queue, facet.Stock(), facet.Material())
	return engine, facts.New(w, queue, engine)
}
