// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/pathstage"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/world/temperature"
)

// S1Map exposes map-scoped core state to the host layer.
type S1Map struct {
	g *Game
}

// S1MapOf returns the map port for g.
func S1MapOf(g *Game) S1Map { return S1Map{g: g} }

// Residents returns the current map's pawn views.
func (m S1Map) Residents() []PawnView { return m.g.Snapshot() }

// Calendar returns the authoritative colony calendar policy.
func (m S1Map) Calendar() clock.CalendarPolicy { return m.g.clock.Calendar() }

// Climate returns the current map's outdoor temperature curve.
func (m S1Map) Climate() temperature.Climate { return m.g.climate }

// SetPool configures the path stage worker pool on every open map; maps opened
// later read map 0's pool in preplanPawnPaths and runRepaths.
func (m S1Map) SetPool(p pathstage.Pool) {
	for _, mp := range m.g.maps {
		mp.regs.paths.SetPool(p)
	}
}
