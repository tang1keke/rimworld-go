// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/pkg/behavior"
)

// BehaviorCalendar is today in the world's calendar, and that calendar.
func BehaviorCalendar(g *game.Game) behavior.Calendar {
	d, c := g.Date(), game.S1MapOf(g).Calendar()
	return behavior.Calendar{Year: d.Year, Quadrum: d.Quadrum, Day: d.Day, Hour: d.Hour,
		QuadrumDays: c.QuadrumDays(), QuadrumsPerYear: clock.QuadrumsPerYear,
		TicksPerHour: clock.TicksPerHour, TicksPerDay: clock.TicksPerDay,
		TicksPerQuadrum: clock.TicksPerDay * c.QuadrumDays(), TicksPerYear: clock.TicksPerDay * c.YearDays()}
}

func Seed(g *game.Game) uint64 { return game.S1Seed(g) }
