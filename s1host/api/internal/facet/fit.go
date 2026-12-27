// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package facet reads the rows of the observation contract from the core.
// Most of it is written by portmod; the files without its header are not.
package facet

import "rimworld-go/internal/application/game"

// fogAt reports an unexplored tile of a w by h map.
func fogAt(f *game.S1FogState, w, h, x, y int) bool {
	hidden := game.S1FogStateHidden(f)
	if hidden == nil || x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	i := y*w + x
	return hidden[i>>6]&(1<<(uint(i)&63)) != 0
}

// fogRectVisible reports that no tile of the inclusive rectangle, clipped to
// the map, is unexplored. It visits whole words of a row, not single tiles.
func fogRectVisible(f *game.S1FogState, w, h, x0, y0, x1, y1 int) bool {
	hidden := game.S1FogStateHidden(f)
	if hidden == nil {
		return true
	}
	x0, y0 = max(x0, 0), max(y0, 0)
	x1, y1 = min(x1, w-1), min(y1, h-1)
	if x0 > x1 || y0 > y1 {
		return true
	}
	for y := y0; y <= y1; y++ {
		for i, end := y*w+x0, y*w+x1; i <= end; {
			offset := i & 63
			n := min(end-i+1, 64-offset)
			if mask := (^uint64(0) >> uint(64-n)) << uint(offset); hidden[i>>6]&mask != 0 {
				return false
			}
			i += n
		}
	}
	return true
}

// homeIn reports whether tile i is in the Home area.
func homeIn(a *game.S1HomeState, i int) bool {
	cells := game.S1HomeStateCells(a)
	return i >= 0 && i < len(cells) && cells[i] != 0
}
