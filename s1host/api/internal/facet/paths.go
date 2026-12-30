// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/haulread"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/room"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// behaviorPawnPaths are the ways the core would take for each request, with
// what the guard and a public observer can say about them. Nothing is told
// about unexplored ground.
func behaviorPawnPaths(g *game.Game, reqs []behavior.PawnPathRequest, prospectiveReach int, timed, roomFacts, guardFacts bool) ([]behavior.PawnPathWitness, bool) {
	if g == nil || game.S1CurrentMap(g) == nil {
		return nil, false
	}
	for _, req := range reqs {
		d := req.Destination
		if req.Pawn == 0 || !game.S1MapGrid(game.S1CurrentMap(g)).InBounds(d.X, d.Y) {
			return nil, false
		}
	}
	// The native Guard already selects its actual nearby foes. A current
	// route needs only to check the visibility of those identities, not
	// materialize the whole public threat roster on every selected page.
	visible := func(id entity.EntityID) bool {
		return publicPathFoe(g, id, timed)
	}
	// The prospective lookahead is different: every public foe can
	// contribute to path clearance. Build its original complete roster
	// once, and only if the native Guard actually needs that lookahead.
	var public []entity.EntityID
	var publicLoaded bool
	prospective := func() []entity.EntityID {
		if !publicLoaded {
			for id := range listerSources(g).ThreatAnimals() {
				public = append(public, id)
			}
			for _, id := range game.S1MapRaiderIDs(game.S1CurrentMap(g)) {
				if visible(id) {
					public = append(public, id)
				}
			}
			for _, id := range game.S1MapPawnIDs(game.S1CurrentMap(g)) {
				if localMentalThreat(g, id) {
					public = append(public, id)
				}
			}
			slices.Sort(public)
			public = slices.Compact(public)
			publicLoaded = true
		}
		return public
	}
	out := make([]behavior.PawnPathWitness, 0, len(reqs))
	// Non-timed paths and Guard clearance depend on movement/sight,
	// not temperature, filth or auto-roof. For an explicitly requested
	// destination room use the same canonical physical room partition.
	// A cold partition belongs only to this synchronous page. Do not
	// construct a complete detached simulation or retain another cache.
	var roomLabels []int
	destinationRoom := func(x, y int) int {
		if timed || !game.S1MapRoomDirty(game.S1CurrentMap(g)) && game.S1MapRoomGrid(game.S1CurrentMap(g)) != nil {
			return game.S1RoomAt(g, x, y)
		}
		if roomLabels == nil {
			roomLabels, _ = room.Detect(game.S1MapGrid(game.S1CurrentMap(g)).Width(), game.S1MapGrid(game.S1CurrentMap(g)).Height(), func(a0 int, a1 int) bool { return game.S1IsBoundary(g, a0, a1) })
		}
		return roomLabels[y*game.S1MapGrid(game.S1CurrentMap(g)).Width()+x]
	}
	read := func() {
		regions := !game.S1NoRegions(g)
		for _, req := range reqs {
			id := entity.EntityID(req.Pawn)
			if !visibleHomeResident(g, id) || !game.S1Colonist(g, id) || !game.S1StandingPawn(g, id) || game.S1Care(g).Carry.Carrier(id) != 0 || game.S1Fogged(g, req.Destination.X, req.Destination.Y) {
				out = append(out, behavior.PawnPathWitness{Pawn: req.Pawn, Destination: req.Destination, ProspectiveReach: prospectiveReach})
				continue
			}
			pos, _ := game.S1MapPositions(game.S1CurrentMap(g)).Get(id)
			var path []pathing.Point
			found := true
			if pos.X != req.Destination.X || pos.Y != req.Destination.Y {
				path, found = game.S1PathToVia(g, id, req.Destination.X, req.Destination.Y, regions)
			}
			// A failed route search over the native map is not a proof of
			// public disconnection when any of that map is unexplored.
			// Keep the old pinned facets unchanged.
			if timed && !found && hasUnexploredRouteTerrain(g) {
				out = append(out, behavior.PawnPathWitness{Pawn: req.Pawn, Destination: req.Destination, ProspectiveReach: prospectiveReach})
				continue
			}
			row := behavior.PawnPathWitness{Pawn: req.Pawn, From: behavior.Cell{X: pos.X, Y: pos.Y}, Destination: req.Destination, Known: true, Found: found, ProspectiveReach: prospectiveReach}
			if roomFacts {
				roomID := destinationRoom(req.Destination.X, req.Destination.Y)
				row.DestinationRoomKnown, row.DestinationRoom = true, roomID
				row.DestinationRoomWalkable = roomID >= 0 && game.S1ColonistGrid(g).Walkable(req.Destination.X, req.Destination.Y)
			}
			if found {
				row.Path = make([]behavior.Cell, len(path))
				prev := pos
				for i, p := range path {
					next := game.Position{X: p.X, Y: p.Y}
					if game.S1Fogged(g, p.X, p.Y) || timed && !publicRouteStep(g, prev, next) {
						row = behavior.PawnPathWitness{Pawn: req.Pawn, Destination: req.Destination, ProspectiveReach: prospectiveReach}
						break
					}
					row.Path[i] = behavior.Cell{X: p.X, Y: p.Y}
					prev = next
				}
				if timed && row.Known {
					row.Timing = (combatEvidenceRead{g}).observedRouteTiming(id, row, false, true)
				}
				// Search state is scratch, but A* reconstructs each
				// result into its own freshly allocated path. The
				// synchronous Guard readers do not modify that path.
				if row.Known && (guardFacts || prospectiveReach > 0) && !game.S1Breaking(g, id) {
					// For the timed source, completeness depends solely on the
					// public search region, never hidden enemy presence or the
					// result of a native sight line crossing unexplored cells.
					// Preserve legacy route facets and retain public route/timing
					// evidence even if the local threat clearance is unknown.
					publicRegion := func(reach int) bool {
						return !timed || fogRectVisible(game.S1MapFog(game.S1CurrentMap(g)), g.Width(), g.Height(), pos.X-reach, pos.Y-reach, pos.X+reach, pos.Y+reach)
					}
					if guardFacts && publicRegion(coreview.FlightObservationReach) {
						if timed && game.S1Drafted(g, id) && game.S1RestrictedRef(g, id) == 0 {
							if c, ok := coreview.GuardPreviewRouteClearanceAfterUndraft(game.S1MapCombat(game.S1CurrentMap(g)).Guard, id, path, visible); ok {
								row.AfterUndraftGuardClearance = pawnPathClearance(c)
							}
						}
						preview := func(a0 entity.EntityID, a1 []pathing.Point, a2 func(entity.EntityID) bool) (coreview.RouteClearance, bool) {
							return coreview.CombatGuardPreviewRouteClearance(game.S1MapCombat(game.S1CurrentMap(g)).Guard, a0, a1, a2)
						}
						if timed {
							preview = func(a0 entity.EntityID, a1 []pathing.Point, a2 func(entity.EntityID) bool) (coreview.RouteClearance, bool) {
								return coreview.GuardPreviewTimedRouteClearance(game.S1MapCombat(game.S1CurrentMap(g)).Guard, a0, a1, a2)
							}
						}
						if c, ok := preview(id, path, visible); ok {
							row.GuardClearance = pawnPathClearance(c)
						}
					}
					if prospectiveReach > 0 && publicRegion(prospectiveReach) {
						if c, ok := coreview.GuardPreviewProspectiveRouteClearance(game.S1MapCombat(game.S1CurrentMap(g)).Guard, id, path, prospectiveReach, prospective); ok {
							row.ProspectiveClearance = pawnPathClearance(c)
						}
					}
				}
			}
			out = append(out, row)
		}
	}
	// Timing uses physical roof/weather slowdown, so preserve the original
	// detached simulation for that explicitly current source. Ordinary
	// route and clearance reads never need the whole room shadow.
	if timed && (game.S1MapRoomDirty(game.S1CurrentMap(g)) || game.S1MapRoomGrid(game.S1CurrentMap(g)) == nil) {
		game.S1ReadRooms(g, read)
	} else {
		read()
	}
	return out, true
}

// observationTacticalGeometryFields reads terrain, roof, cover and indoor walk
// planes for one 16x16 tactical chunk without mutating core state.
func observationTacticalGeometryFields(g *game.Game, m *game.S1MapState, id uint64, mask modapi.FamilyMask) (map[string]any, bool) {
	return pathsTacticalGeometryFields(g, m, id, mask, nil)
}

func pathsTacticalGeometryFields(g *game.Game, m *game.S1MapState, id uint64, mask modapi.FamilyMask, snap *coreview.SightSnapshot) (map[string]any, bool) {
	if m == nil || game.S1MapGrid(m) == nil || mask == 0 || mask&^nativeObsTacticalGeometry != 0 {
		return nil, false
	}
	x, y, w, h, ok := nativeObservationTacticalChunkRect(m, id)
	if !ok {
		return nil, false
	}
	previous := game.S1CurrentMap(g)
	game.S1SetMap(g, m)
	defer func() { game.S1SetMap(g, previous) }()
	if mask == nativeObsTacticalRoof {
		plane := make([]byte, w*h)
		read := func() {
			game.S1EnsureRooms(g)
			for j := range h {
				for i := range w {
					plane[j*w+i] = uint8(game.S1RoofAt(g, x+i, y+j))
				}
			}
		}
		if game.S1MapRoomDirty(m) || game.S1MapRoomGrid(m) == nil {
			game.S1ReadRooms(g, read)
		} else {
			read()
		}
		return map[string]any{"Cells.Roof": plane}, true
	}
	var coverPlane []byte
	if mask&nativeObsTacticalCover != 0 {
		coverPlane = make([]byte, w*h)
		for j := range h {
			for i := range w {
				if snap != nil {
					coverPlane[j*w+i] = uint8(snap.CoverAt(x+i, y+j))
				} else {
					coverPlane[j*w+i] = uint8(game.S1CoverAt(g, x+i, y+j))
				}
			}
		}
		if mask == nativeObsTacticalCover {
			return map[string]any{"Cells.CoverKind": coverPlane}, true
		}
	}
	var cells behavior.TacticalCellPlanes
	read := func() {
		host := tacticalProbeSourceHost(g)
		cells = behavior.NewTacticalCellPlanes(w * h)
		if mask&nativeObsTacticalRoom != 0 {
			cells.RoomWalk = make([]byte, (w*h+7)/8)
		}
		for j := range h {
			for i := range w {
				var kind uint8
				if coverPlane != nil {
					kind = coverPlane[j*w+i]
				}
				cells.SetCell(j*w+i, host.cellGeometry(x+i, y+j, kind))
			}
		}
	}
	if game.S1MapRoomDirty(m) || game.S1MapRoomGrid(m) == nil {
		game.S1ReadRooms(g, read)
	} else {
		read()
	}
	f := make(map[string]any)
	if mask&nativeObsTacticalTerrain != 0 {
		f["Cells.Flags"] = cells.Flags
	}
	if mask&nativeObsTacticalRoof != 0 {
		f["Cells.Roof"] = cells.Roof
	}
	if mask&nativeObsTacticalCover != 0 {
		f["Cells.CoverKind"] = cells.CoverKind
	}
	if mask&nativeObsTacticalRoom != 0 {
		f["Cells.RoomWalk"] = cells.RoomWalk
	}
	return f, true
}

// observationResourceDomainFieldsMiningSites reads one mining site cell or the
// aggregate row (^0) for facet 97.
func observationResourceDomainFieldsMiningSites(g *game.Game, m *game.S1MapState, facet modapi.FacetID, id uint64, mask modapi.FamilyMask) (map[string]any, bool) {
	return pathsMiningSiteFields(g, m, id, mask, nil)
}

func pathsMiningSiteFields(g *game.Game, m *game.S1MapState, id uint64, mask modapi.FamilyMask, home *haulread.HomeReachCache) (map[string]any, bool) {
	if m == nil {
		return nil, false
	}
	mask = nativeObservationResourceDomainRowMask(nativeResourceMiningFacet, id, mask)
	if mask == 0 {
		return nil, false
	}
	previous := game.S1CurrentMap(g)
	game.S1SetMap(g, m)
	defer func() { game.S1SetMap(g, previous) }()
	fields := make(map[string]any)
	if id == nativeResourceAuxID {
		if mask&nativeResourceMineAnchor != 0 {
			x, y := game.S1Home(g)
			fields["HomeX"], fields["HomeY"] = x, y
		}
		if mask&(nativeResourceMineOre|nativeResourceMineWorkers) != 0 {
			ores := behaviorMiningOreYields(g)
			if mask&nativeResourceMineOre != 0 {
				fields["OreYields"] = ores
			}
			if mask&nativeResourceMineWorkers != 0 {
				fields["Workers"] = nativeResourceMiningWorkers(g, ores)
			}
		}
		return fields, len(fields) != 0
	}
	w := game.S1MapGrid(m).Width()
	if id == 0 || id > uint64(w*game.S1MapGrid(m).Height()) {
		return nil, false
	}
	i := int(id - 1)
	x, y := i%w, i/w
	if !nativeResourceMiningPresent(m, x, y) {
		return nil, false
	}
	r := nativeResourceMineInput(g, home, x, y, mask).row(x, y)
	if mask&nativeResourceMinePosition != 0 {
		fields["Rows.X"], fields["Rows.Y"] = r.X, r.Y
	}
	if mask&nativeResourceMineRock != 0 {
		fields["Rows.Stone"], fields["Rows.Ore"], fields["Rows.RockWall"], fields["Rows.RoofFlags"], fields["Rows.Smoothed"], fields["Rows.Visible"] = r.Stone, r.Ore, r.RockWall, r.RoofFlags, r.Smoothed, r.Visible
	}
	if mask&nativeResourceMineDesignation != 0 {
		fields["Rows.MineMarked"], fields["Rows.ClaimOwner"] = r.MineMarked, r.ClaimOwner
	}
	if mask&nativeResourceMineAccess != 0 {
		fields["Rows.HomeDistance"] = r.HomeDistance
	}
	if mask&nativeResourceMineYield != 0 {
		fields["Rows.WorkTicks"], fields["Rows.ChunkKind"], fields["Rows.ChunkCount"], fields["Rows.ChunkChanceDenominator"] = r.WorkTicks, r.ChunkKind, r.ChunkCount, r.ChunkChanceDenominator
	}
	return fields, len(fields) != 0
}
