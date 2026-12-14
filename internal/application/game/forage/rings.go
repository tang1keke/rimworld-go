// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package forage

import "rimworld-go/pkg/mathx"

// Rings visits the tiles at Chebyshev distance 0..r from (px, py), ring by
// ring, each ring in a fixed order (the north and south rows west to east,
// then the west and east columns north to south), until fn says stop. It
// is the grazers' grass search order (game.nearestGrass).
func Rings(px, py, r int, fn func(x, y int) bool) {
	if fn(px, py) {
		return
	}
	for d := 1; d <= r; d++ {
		for x := px - d; x <= px+d; x++ {
			if fn(x, py-d) || fn(x, py+d) {
				return
			}
		}
		for y := py - d + 1; y <= py+d-1; y++ {
			if fn(px-d, y) || fn(px+d, y) {
				return
			}
		}
	}
}

// FullestGrass is the fullest grass tile (growth at least least) of the
// first ring within r of pos holding one and the ring after it; ties go
// to the nearer ring, then ring order (original tuning: the existing one-ring extension).
func FullestGrass(px, py, r, least int, try func(x, y int) bool, growth func(x, y int) int) (int, int, bool) {
	bx, by, best, last := 0, 0, 0, r
	Rings(px, py, r, func(x, y int) bool {
		if d := max(mathx.Abs(x-px), mathx.Abs(y-py)); d > last {
			return true
		}
		if !try(x, y) {
			return false
		}
		if v := growth(x, y); v >= least && v > best {
			if best == 0 {
				last = min(r, max(mathx.Abs(x-px), mathx.Abs(y-py))+1)
			}
			bx, by, best = x, y, v
		}
		return false
	})
	return bx, by, best > 0
}
