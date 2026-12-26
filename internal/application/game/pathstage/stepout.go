// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pathstage

import (
	"slices"

	"rimworld-go/internal/domain/ai/pathing"
)

// StepOut is where a creature on (x, y) ends up when a building closes over
// cells (a footprint holding (x, y)): the first cell open in q reached
// through the footprint alone, so never past another wall or a fence.
// Straight steps go first; a diagonal one, which may cut a corner, counts
// only when they lead nowhere. Walls are impassable (wiki: Wall); which
// cell it is, in a fixed order, is original tuning.
func StepOut(q pathing.Query, x, y int, cells [][2]int) (int, int, bool) {
	dirs := [8][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}, {1, 1}, {-1, 1}, {1, -1}, {-1, -1}}
	for _, n := range [2]int{4, 8} {
		queue := [][2]int{{x, y}}
		for i := 0; i < len(queue); i++ {
			for _, d := range dirs[:n] {
				c := [2]int{queue[i][0] + d[0], queue[i][1] + d[1]}
				if q.Walkable(c[0], c[1]) {
					return c[0], c[1], true
				}
				if slices.Contains(cells, c) && !slices.Contains(queue, c) {
					queue = append(queue, c)
				}
			}
		}
	}
	return 0, 0, false
}
