// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package forage

import (
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/world/plant"
)

// BrowseBite returns the remaining growth (zero removes the plant) and
// nutrition from the growth actually consumed. A regrowing plant is
// cropped back above its harvest stage; otherwise the remaining growth is eaten.
// original tuning: retain the 30% browse threshold and crop-death margin of 5 percentage points.
// Scale the established meal sizes by the amount of growth lost.
func BrowseBite(p plant.Plant, tame bool) (remaining, nutrition int) {
	d := plant.DefOf(p.Species)
	if p.Growth <= 0 || d.GrowTicks <= 0 || p.Bare != 0 || tame && (p.Zone || p.Designated || p.Cut) {
		return 0, 0
	}
	growth := min(p.Growth, d.GrowTicks)
	if p.Zone && d.Crop {
		if p.Percent() < animal.CropDies+5 {
			return 0, 0
		}
		bite := max(1, d.GrowTicks*animal.CropBite/100)
		remaining = max(0, growth-bite)
		if remaining*100/d.GrowTicks < animal.CropDies {
			remaining = 0
		}
		return remaining, animal.CropFood * min(bite, growth) / bite
	}
	if !d.Browse || p.Percent() < 30 {
		return 0, 0
	}
	if d.Regrows {
		stage := d.GrowTicks * d.RegrowTo / 100
		if growth > stage {
			remaining = stage
		}
	}
	return remaining, animal.BrowseFood * (growth - remaining) / d.GrowTicks
}

// TreeFood is available only while the target remains a mature living
// tree in leaf at tick now.
// original tuning: retain the 50% tree growth threshold.
func TreeFood(p plant.Plant, now uint64) int {
	if p.Zone || p.Leafless(now) || !plant.DefOf(p.Species).Trunk || p.Percent() < 50 {
		return 0
	}
	return animal.TreeFood
}
