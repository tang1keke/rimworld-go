// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import "rimworld-go/internal/domain/sim/entity"

// S1PeopleIDs are the registered people in ascending ID order.
func S1PeopleIDs(g *Game) []entity.EntityID {
	if g.people == nil {
		return nil
	}
	return g.people.ids
}
