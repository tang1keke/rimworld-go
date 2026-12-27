// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package coreview

import (
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/domain/combat/cover"
)

// FillChunkCover marks the loose chunks of stone in dst, a plane of w by h
// cells. s is a sight for reading.
func FillChunkCover[T ~uint8](s *combat.Sight, w, h int, dst []T) {
	f := combat.S1SightF(s)
	if f == nil || w <= 0 || h <= 0 {
		return
	}
	mark := func(x, y int) {
		if x >= 0 && y >= 0 && x < w && y < h {
			dst[y*w+x] = T(cover.Chunk)
		}
	}
	if combat.S1SightChunkOK(s) {
		for c := range combat.S1SightChunks(s) {
			mark(c[0], c[1])
		}
		return
	}
	for _, c := range f.AppendChunks(nil) {
		mark(c[0], c[1])
	}
}

// SightSnapshot is an immutable, row-major view of shot blockers and cover
// kinds. It belongs to one tactical projection; it is not retained across
// changes to the map, door states, plants, or loose chunks.
type SightSnapshot struct {
	width, height int
	blocked       []bool
	kinds         []cover.Kind
	outside       cover.Kind // what the core sees beyond the edge of the map
	nearCover     []bool     // a tile around this one gives cover (else Cover is 0 without the angle maths)
}

// Snapshot reads each map tile's shot blocker and cover kind once. The
// original Sight remains authoritative for live combat between projections.
func CombatSightSnapshot(s *combat.Sight, width, height int) *SightSnapshot {
	s = combat.S1ReadSight(s)
	snap := &SightSnapshot{
		width:     width,
		height:    height,
		blocked:   make([]bool, width*height),
		kinds:     make([]cover.Kind, width*height),
		outside:   s.CoverAt(-1, -1),
		nearCover: make([]bool, width*height),
	}
	FillChunkCover(s, width, height, snap.kinds)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*width + x
			snap.blocked[i], snap.kinds[i] = SightSnapshotCell(s, x, y, snap.kinds[i])
		}
	}
	snap.fillNearCover()
	return snap
}

// fillNearCover marks precisely the eight-neighbor union of all real
// cover cells. A contiguous row run touches its two adjacent rows once;
// the run itself is also covered except for a solitary cover cell.
// The new snapshot owns the initially empty destination.
func (snap *SightSnapshot) fillNearCover() {
	w, h := snap.width, snap.height
	if cover.Permille(snap.outside) != 0 {
		for x := range w {
			snap.nearCover[x], snap.nearCover[(h-1)*w+x] = true, true
		}
		for y := range h {
			snap.nearCover[y*w], snap.nearCover[y*w+w-1] = true, true
		}
	}
	for y := range h {
		base := y * w
		row := snap.kinds[base : base+w]
		for x := 0; x < w; {
			if cover.Permille(row[x]) == 0 {
				x++
				continue
			}
			start := x
			x++
			for x < w && cover.Permille(row[x]) != 0 {
				x++
			}
			left, right := max(0, start-1), min(w, x+1)
			if y > 0 {
				MarkCovered(snap.nearCover[base-w+left : base-w+right])
			}
			if y+1 < h {
				MarkCovered(snap.nearCover[base+w+left : base+w+right])
			}
			if x-start > 1 {
				MarkCovered(snap.nearCover[base+left : base+right])
			} else {
				if start > 0 {
					snap.nearCover[base+start-1] = true
				}
				if x < w {
					snap.nearCover[base+x] = true
				}
			}
		}
	}
}

// CoverAt implements cover.Grid.
func (snap *SightSnapshot) CoverAt(x, y int) cover.Kind {
	if x < 0 || y < 0 || x >= snap.width || y >= snap.height {
		return snap.outside
	}
	return snap.kinds[y*snap.width+x]
}
