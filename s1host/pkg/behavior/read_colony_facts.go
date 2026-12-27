// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// ColonyConstructionRead is an optional, on-demand facet of ReadView.
// Each result is detached; a retained ReadView follows the usual tick and
// revision validity rules.
type ColonyConstructionRead interface {
	Rooms(mapID uint32) []Room
	Frames(mapID uint32) []Frame
	PowerNets(mapID uint32) []PowerNet
	Refills(mapID uint32) []RefillDemand
}

// ColonyProductionRead provides native recipes, work demand and unlock state.
// MapWork is a native summary; scheduling decisions belong to the provider.
type ColonyProductionRead interface {
	Recipes(mapID uint32) []Recipe
	MapWork(mapID uint32) (MapWork, bool)
	Research(mapID uint32) []Research
	Locked(mapID uint32) []string
}

// ResearchBenchRead is the current native research bench roster. It is
// separate from the catalog so one physical bench is never repeated for
// every project. A compatibility ReadView may omit this optional source.
type ResearchBenchRead interface {
	ResearchBenches(mapID uint32) ([]ResearchBench, bool)
}

// HomeAnchor is the landing position and the center of the marked Home area.
// Center falls back to the landing position when Home has no marked cells.
type HomeAnchor struct {
	X, Y   int
	Center Cell
}

// ClimateRead is the original map's actual season and outdoor temperature.
// It is intentionally separate from the World (large full snapshot) and
// from Calendar, whose quadrum does not account for a southern map.
type ClimateRead struct {
	Season            string
	OutdoorTempTenths int
}

type ColonyClimateRead interface {
	Climate(mapID uint32) (ClimateRead, bool)
}

// ColonyAreaRead separates small area facts from optional map-sized masks.
// HomeMask and Areas are the only calls that return masks.
type ColonyAreaRead interface {
	Stockpiles(mapID uint32) []Stockpile
	HomeMask(mapID uint32) []uint8
	HomeAnchor(mapID uint32) (HomeAnchor, bool)
	Areas(mapID uint32) []Area
	AreaSlots(mapID uint32) int
}

// HomeCenterOf returns the original row-major Home centroid, falling back
// to the landing point for an empty mask.
func HomeCenterOf(home []uint8, width, fx, fy int) Cell {
	sx, sy, n := 0, 0, 0
	for i, c := range home {
		if c != 0 && width > 0 {
			sx, sy, n = sx+i%width, sy+i/width, n+1
		}
	}
	if n == 0 {
		return Cell{X: fx, Y: fy}
	}
	return Cell{X: sx / n, Y: sy / n}
}
