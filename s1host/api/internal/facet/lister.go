// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/lister"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/sim/entity"
)

// listerSources is the current map's stores and verdicts as the listers read
// them. The herds need the pens up to date: iterate inside S1ReadPens.
func listerSources(g *game.Game) lister.Sources {
	m := game.S1CurrentMap(g)
	return lister.Sources{
		Rosters: lister.Rosters{Pawns: game.S1MapPawnIDs(m), RaiderList: game.S1MapRaiderIDs(m), Animals: game.S1MapAnimalIDs(m), Buildings: game.S1MapBldgIDs(m), FrameIDs: game.S1MapFrameIDs(m), Items: game.S1MapItemIDs(m)},
		Stores: lister.Stores{
			Need: game.S1Need(g), Recreat: game.S1Joy(g), Vital: game.S1Vital(g), Bldgs: game.S1MapBldgs(m), Frame: game.S1MapFrames(m), StackAt: game.S1MapStacks(m), Plants: game.S1MapPlants(m), Zones: game.S1MapZones(m), Mines: game.S1MapMines(m),
			Positions: game.S1MapPositions(m), JobAt: game.S1MapJobs(m), Width: game.S1MapGrid(m).Width(), Now: uint64(game.S1Clock(g).Now()),
		},
		Verdicts: lister.Verdicts{
			Animal: game.S1MapAnimals(m).Get, AnimalFoe: func(id entity.EntityID, _ animal.State, now uint64) bool {
				return combat.S1StrikesFoeID(game.S1MapCombat(m).Strikes, id, now)
			}, Fogged: func(a0 int, a1 int) bool { return game.S1Fogged(g, a0, a1) }, Colonist: func(a0 entity.EntityID) bool { return game.S1Colonist(g, a0) }, Visitor: func(a0 entity.EntityID) bool { return game.S1Visitor(g, a0) }, Drafted: func(a0 entity.EntityID) bool { return game.S1Drafted(g, a0) }, Breaking: func(a0 entity.EntityID) bool { return game.S1Breaking(g, a0) }, NeedsTending: func(a0 entity.EntityID) bool { return game.S1NeedsTending(g, a0) },
			IsRaider: func(a0 entity.EntityID) bool { return game.S1IsRaider(g, a0) }, Standing: func(a0 entity.EntityID) bool { return game.S1StandingRaider(g, a0) }, RaiderHidden: func(id entity.EntityID) bool { return raiderHidden(g, id) },
			PenMarkers: func() []entity.EntityID { return penMarkerIDs(m) }, PenOK: func(m entity.EntityID) bool { return game.S1PenRegion(g, m) != nil }, Herds: func() map[entity.EntityID][]entity.EntityID { return game.S1PenHerds(g) },
		},
	}
}

// penMarkerIDs are the standing pen markers of a map, ascending.
func penMarkerIDs(m *game.S1MapState) []entity.EntityID {
	var ids []entity.EntityID
	for _, id := range game.S1MapBldgIDs(m) {
		if b := game.S1MapBldgs(m).Ref(id); b != nil && b.Kind == construction.PenMarker {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
