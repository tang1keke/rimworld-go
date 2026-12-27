// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// TacticalReadView is an optional ReadView facet for native combat and raid
// facts. Every result is detached from simulation state.
type TacticalReadView interface {
	Tactical(mapID uint32) (Tactical, bool)
	Raiders(mapID uint32) ([]RaiderFact, bool)
}

// EnvironmentReadView is an optional map-scoped facet for native fire,
// danger and climate facts. Snow masks are row-major (y*width+x).
type EnvironmentReadView interface {
	Situation(mapID uint32) (SituationFacts, bool)
	FireCells(mapID uint32) ([]Cell, bool)
	HostileCells(mapID uint32) ([]Cell, bool)
	Snow(mapID uint32) ([]uint8, bool)
	SnowClear(mapID uint32) ([]uint8, bool)
	OutdoorTemp(mapID uint32) (int, bool)
}

// RockReadView provides the current map's native rock walls on demand.
type RockReadView interface {
	Rocks(mapID uint32) ([]Rock, bool)
}

// TacticalNativeFacts is the private game-root seam for independent native
// environment reads. The host invokes each getter only when requested.
type TacticalNativeFacts interface {
	Fires() []FireFact
	Snow() []uint8
	SnowClear() []uint8
	OutdoorTemp() int
	Rocks() []Rock
}
