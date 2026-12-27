// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// CombatSiteOf reads a 64x64 tactical site through the map's live movement
// and sight blockers. The walk and cover rules remain native-owned.
func CombatSiteOf(ox, oy, width, height int, walkable, blocksSight func(int, int) bool) (site CombatSite, ok bool) {
	if ox < 0 || oy < 0 || ox > width-64 || oy > height-64 {
		return site, false
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			cx, cy := ox+x, oy+y
			if !walkable(cx, cy) {
				site.Move[y] |= 1 << uint(x)
			}
			if blocksSight(cx, cy) {
				site.Sight[y] |= 1 << uint(x)
			}
		}
	}
	return site, true
}
