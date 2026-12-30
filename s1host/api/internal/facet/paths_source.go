// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"fmt"
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/haulread"
	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/roof"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// pathGroups are the tactical planes, the rock to mine, what two people think of
// each other, and ways: facets 95, 97, 101, 102, 108 and 109.
func pathGroups() []observe.Group {
	return []observe.Group{
		single(modapi.ObservationFacetTacticalCells, newTacticalCellSource),
		single(modapi.ObservationFacetMiningSites, func(at observe.Site, log *observe.Log) observe.Source {
			return &miningSource{at: at, log: log}
		}),
		single(modapi.ObservationFacetPawnOpinions, newOpinionSource),
		single(modapi.ObservationFacetPawnPaths, newWaySource(modapi.ObservationFacetPawnPaths)),
		single(modapi.ObservationFacetProspectivePawnPaths, newWaySource(modapi.ObservationFacetProspectivePawnPaths)),
		single(modapi.ObservationFacetExitAccess, newExitSource),
	}
}

// tacticalCellSource is facet 95: planes in blocks of 16x16 cells. What stands
// for cover is read anew each time.
type tacticalCellSource struct {
	compared
	at    observe.Site
	walk  groundWalk // when the rows were last compared
	roofs []roof.Cell
}

func newTacticalCellSource(at observe.Site, log *observe.Log) observe.Source {
	s := &tacticalCellSource{at: at}
	s.compared = compared{
		facet: modapi.ObservationFacetTacticalCells,
		log:   log,
		ids:   s.blocks,
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationTacticalFieldsReadTacticalCells(at.G, at.M, modapi.ObservationFacetTacticalCells, nil, id, families, nil)
		},
		gates: []gate{
			{families: nativeObsTacticalBounds},
			{families: nativeObsTacticalFire, now: func() any { return game.S1FireStateVer(game.S1MapFire(at.M)) }},
			{families: nativeObsTacticalTerrain | nativeObsTacticalRoom | nativeObsTacticalRoof, now: func() any { return walkOf(at) }},
			{families: nativeObsTacticalTerrain | nativeObsTacticalRoof, rows: s.roofed},
		},
	}
	return s
}

func (s *tacticalCellSource) columns() int {
	return (game.S1MapGrid(s.at.M).Width() + nativeObservationTacticalChunk - 1) / nativeObservationTacticalChunk
}

func (s *tacticalCellSource) blocks() []uint64 {
	rows := (game.S1MapGrid(s.at.M).Height() + nativeObservationTacticalChunk - 1) / nativeObservationTacticalChunk
	ids := make([]uint64, s.columns()*rows)
	for i := range ids {
		ids[i] = uint64(i + 1)
	}
	return ids
}

// roofed are the blocks with another roof or another plan for one. The version
// of the roofs does not count the plans.
func (s *tacticalCellSource) roofed() (ids []uint64) {
	now := game.S1MapRoofs(s.at.M)
	if slices.Equal(s.roofs, now) {
		return nil
	}
	if len(s.roofs) != len(now) {
		s.roofs = slices.Clone(now)
		return s.blocks()
	}
	w := game.S1MapGrid(s.at.M).Width()
	for i, c := range now {
		if c != s.roofs[i] {
			ids = append(ids, uint64(i/w/nativeObservationTacticalChunk*s.columns()+i%w/nativeObservationTacticalChunk+1))
		}
	}
	copy(s.roofs, now)
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (s *tacticalCellSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		s.compared.Follow(0)
		return
	}
	s.walk = walkOf(s.at)
	game.S1ReadRooms(s.at.G, func() { s.compared.Follow(families) })
}

// Refresh builds the rooms once for all blocks. Where they are still to be
// built after a change, each block would otherwise build them for itself.
func (s *tacticalCellSource) Refresh(families modapi.FamilyMask) {
	if now := walkOf(s.at); now != s.walk {
		s.walk = now
		game.S1ReadRooms(s.at.G, func() { s.compared.Refresh(families) })
		return
	}
	s.compared.Refresh(families)
}

func (s *tacticalCellSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	full := nativeObsTacticalBounds | nativeObsTacticalFire | nativeObsTacticalGeometry
	var sight *coreview.SightSnapshot
	return observe.Scope{Full: full, Delta: full &^ nativeObsTacticalCover, Rows: picked{len(s.blocks()), func(i int, families modapi.FamilyMask) (map[string]any, bool) {
		fields := make(map[string]any)
		if families&nativeObsTacticalCover != 0 {
			if sight == nil {
				sight = s.at.Share(tacticalSight{}, func() any {
					return coreview.CombatSightSnapshot(game.S1MapCombat(s.at.M).Sight, game.S1MapGrid(s.at.M).Width(), game.S1MapGrid(s.at.M).Height())
				}).(*coreview.SightSnapshot)
			}
			cover, ok := tacticalGeometryFields(s.at.G, s.at.M, uint64(i+1), nativeObsTacticalCover, sight)
			if !ok {
				return nil, false
			}
			fields = cover
		}
		// The other planes were compared just now.
		for path, v := range s.kept[uint64(i+1)] {
			if nativeObservationFamily(s.facet, path)&families != 0 {
				fields[path] = v
			}
		}
		return fields, true
	}}}
}

type tacticalSight struct{}

// miningSource is facet 97: a row for each rock that is ore or in sight and for
// each cell marked to be mined, and one with the home, what ore yields and the
// workers. A selection is a radius around the home, with all marks outside it.
type miningSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask
	radii    []*miningRadius

	home  homeSpot
	x, y  int    // of the home
	moves uint64 // of the home

	walk          groundWalk
	roofs         []roof.Cell
	marks, claims uint64
	yield         int
	cells         []miningCell
	ids           []uint64 // of the cells that are there, nil when not known
}

type miningCell struct {
	there bool
	nativeMiningSiteInput
}

func (was miningCell) changed(now miningCell) (families modapi.FamilyMask) {
	rock := was.terrain != now.terrain || was.stone != now.stone || was.ore != now.ore
	if rock || was.visible != now.visible || was.roof != now.roof {
		families |= nativeResourceMineRock
	}
	if was.marked != now.marked || was.claim != now.claim {
		families |= nativeResourceMineDesignation
	}
	if rock || was.work != now.work {
		families |= nativeResourceMineYield
	}
	if was.distance != now.distance {
		families |= nativeResourceMineAccess
	}
	return families
}

type miningRadius struct {
	log    *observe.Log
	radius int
}

// inside says whether a cell is a row of a radius; a nil one is the whole map.
func (s *miningSource) inside(r *miningRadius, i int, c miningCell) bool {
	if !c.there || r == nil || c.marked {
		return c.there
	}
	w := game.S1MapGrid(s.at.M).Width()
	dx, dy := i%w-s.x, i/w-s.y
	return max(dx, -dx)+max(dy, -dy) <= r.radius
}

// tell writes to the log of the whole map and to those of the radii.
func (s *miningSource) tell(write func(log *observe.Log, r *miningRadius)) {
	write(s.log, nil)
	for _, r := range s.radii {
		write(r.log, r)
	}
}

func (s *miningSource) markAux(families modapi.FamilyMask) {
	s.tell(func(log *observe.Log, _ *miningRadius) { log.Mark(nativeResourceAuxID, families&s.followed) })
}

// check compares a cell with what it was.
func (s *miningSource) check(i int, families modapi.FamilyMask, home *haulread.HomeReachCache) {
	w := game.S1MapGrid(s.at.M).Width()
	was, now := s.cells[i], miningCell{there: nativeResourceMiningPresent(s.at.M, i%w, i/w)}
	if now.there {
		now.nativeMiningSiteInput = nativeResourceMineInput(s.at.G, home, i%w, i/w, families)
	}
	if now == was {
		return
	}
	s.cells[i] = now
	if was.there != now.there {
		s.ids = nil
	}
	changed := was.changed(now)
	s.tell(func(log *observe.Log, r *miningRadius) {
		switch before, after := s.inside(r, i, was), s.inside(r, i, now); {
		case before && after:
			log.Mark(uint64(i+1), changed&s.followed)
		case after:
			log.Mark(uint64(i+1), nativeResourceMineRows&s.followed)
		case before:
			log.Remove(uint64(i+1), nativeResourceMineRows&s.followed)
		}
	})
}

// find looks for the home. The radii are bound to it.
func (s *miningSource) find() {
	if x, y := s.home.at(s.at); x != s.x || y != s.y {
		s.x, s.y = x, y
		s.moves++
		s.markAux(nativeResourceMineAnchor)
	}
}

func (s *miningSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		*s = miningSource{at: s.at, log: s.log, moves: s.moves + 1}
		return
	}
	if s.cells == nil || families&^s.followed&nativeResourceMineAccess != 0 {
		if s.cells == nil {
			s.cells = make([]miningCell, len(game.S1MapTerr(s.at.M).Cells))
		}
		s.look(families, true) // not told: nobody follows the new families yet
	}
	s.followed = families
}

func (s *miningSource) Refresh(modapi.FamilyMask) {
	if s.followed != 0 {
		s.look(s.followed, false)
	}
}

// look compares all cells, or those that can have changed.
func (s *miningSource) look(families modapi.FamilyMask, all bool) {
	g, m := s.at.G, s.at.M
	x, y := s.x, s.y
	s.find()
	if yield := game.S1DiffYield(g, game.DiffMine, 10000); yield != s.yield {
		s.yield = yield
		s.markAux(nativeResourceMineOre)
	}
	walk := walkOf(s.at)
	all = all || walk != s.walk || x != s.x || y != s.y
	s.walk = walk
	if roofs := game.S1MapRoofs(m); !slices.Equal(roofs, s.roofs) { // no version counts the plans
		s.roofs = append(s.roofs[:0], roofs...)
		all = true
	}
	var touched []uint64
	if ver := game.S1MapMinesVer(m); ver != s.marks {
		s.marks = ver
		if !all {
			touched = s.marksMoved()
		}
	}
	w := game.S1MapGrid(m).Width()
	if claims := game.S1MapReserve(m); claims != nil && claims.Ver() != s.claims {
		// It is asked in any case: a history that is too short needs all cells.
		all = claims.ChangedSince(s.claims, func(target entity.EntityID, x, y int) bool {
			if target == 0 {
				touched = append(touched, uint64(y*w+x+1))
			}
			return false
		}) || all
		s.claims = claims.Ver()
	}

	families = families&nativeResourceMineRows | nativeResourceMineDesignation // a mark makes a row
	var home *haulread.HomeReachCache
	if (all || len(touched) != 0) && families&nativeResourceMineAccess != 0 {
		home = miningHomeBFS(g)
	}
	if all {
		for i := range s.cells {
			s.check(i, families, home)
		}
		return
	}
	slices.Sort(touched)
	for _, id := range slices.Compact(touched) {
		s.check(int(id-1), families, home)
	}
}

// marksMoved are the cells with a new mark or without their old one.
func (s *miningSource) marksMoved() (ids []uint64) {
	w, marks := game.S1MapGrid(s.at.M).Width(), game.S1MapMines(s.at.M)
	for _, id := range s.there() {
		if i := int(id - 1); s.cells[i].marked && !marks[[2]int{i % w, i / w}] {
			ids = append(ids, id)
		}
	}
	for _, at := range game.S1MineList(s.at.G) {
		if i := at[1]*w + at[0]; !s.cells[i].marked {
			ids = append(ids, uint64(i+1))
		}
	}
	return ids
}

func (s *miningSource) there() []uint64 {
	if s.ids == nil {
		s.ids = []uint64{}
		for i := range s.cells {
			if s.cells[i].there {
				s.ids = append(s.ids, uint64(i+1))
			}
		}
	}
	return s.ids
}

func (s *miningSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	scope := observe.Scope{
		Full:  nativeResourceMineRows | nativeResourceMineAux,
		Delta: nativeResourceMineRows | nativeResourceMineOre | nativeResourceMineAnchor,
	}
	rows := &miningRows{s: s, asked: asked}
	scope.Rows = rows
	if len(selector) == 0 {
		return scope
	}
	q := nativeMiningSelection(s.at.M, selector)
	if q == nil {
		return observe.Scope{}
	}
	s.find()
	i := slices.IndexFunc(s.radii, func(r *miningRadius) bool { return r.radius == q.radius })
	if i < 0 {
		i = len(s.radii)
		s.radii = append(s.radii, &miningRadius{s.log.Selection(), q.radius})
	}
	rows.radius, scope.Log = s.radii[i], s.radii[i].log
	scope.Binds = []observe.Bind{{Families: scope.Full, Value: fmt.Sprint(s.moves)}}
	return scope
}

type miningRows struct {
	s      *miningSource
	radius *miningRadius
	asked  modapi.FamilyMask
}

func (r *miningRows) Next(after uint64) (uint64, bool) {
	if after == nativeResourceAuxID {
		return 0, false
	}
	if r.asked&nativeResourceMineRows != 0 {
		for id, ok := nextID(r.s.there(), after); ok; id, ok = nextID(r.s.there(), id) {
			if r.s.inside(r.radius, int(id-1), r.s.cells[id-1]) {
				return id, true
			}
		}
	}
	return nativeResourceAuxID, r.asked&nativeResourceMineAux != 0
}

func (r *miningRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return nativeObservationResourceDomainRowMask(nativeResourceMiningFacet, id, asked)
}

func (r *miningRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationResourceDomainFieldsMiningSites(r.s.at.G, r.s.at.M, nativeResourceMiningFacet, id, families)
}

func newOpinionSource(at observe.Site, _ *observe.Log) observe.Source {
	return current(func(selector []byte, _ modapi.FamilyMask) observe.Scope {
		q, full := nativeObservationDirect(at.M, modapi.ObservationFacetPawnOpinions, selector)
		if q == nil {
			return observe.Scope{}
		}
		return observe.Scope{Full: full, Rows: picked{len(q.pairs), func(i int, families modapi.FamilyMask) (map[string]any, bool) {
			pair := behavior.PawnOpinionPair{Pawn: q.pairs[i].Pawn, Other: q.pairs[i].Target}
			fields, ok := observationPawnOpinionFields(at.G, at.M, pair, families)
			if !ok {
				return map[string]any{}, true // the families that are left out are unknown
			}
			return fields, true
		}}}
	})
}

// asked leaves of fields those of the families.
func asked(facet modapi.FacetID, families modapi.FamilyMask, fields map[string]any) map[string]any {
	for path := range fields {
		if nativeObservationFamily(facet, path)&families == 0 {
			delete(fields, path)
		}
	}
	return fields
}

// newWaySource is facets 102 and 108. All requests of a selector are answered
// together, for one page: they share what the core works out for a search.
func newWaySource(facet modapi.FacetID) func(observe.Site, *observe.Log) observe.Source {
	room, guard := nativeObservationFamily(facet, "DestinationRoom"), nativeObservationFamily(facet, "GuardClearance")
	return func(at observe.Site, _ *observe.Log) observe.Source {
		return current(func(selector []byte, families modapi.FamilyMask) observe.Scope {
			q, full := nativeObservationDirect(at.M, facet, selector)
			if q == nil {
				return observe.Scope{}
			}
			reach := 0
			if families&nativeObservationFamily(facet, "ProspectiveClearance") != 0 {
				reach = q.reach
			}
			var ways []behavior.PawnPathWitness
			return observe.Scope{Full: full, Rows: picked{len(q.paths), func(i int, families modapi.FamilyMask) (map[string]any, bool) {
				if ways == nil {
					var ok bool
					if ways, ok = behaviorPawnPaths(at.G, q.paths, reach, false, families&room != 0, families&guard != 0); !ok {
						return nil, false
					}
				}
				r := ways[i]
				return asked(facet, families, map[string]any{
					"Pawn": r.Pawn, "From": r.From, "Destination": r.Destination,
					"Known": r.Known, "Found": r.Found, "Path": r.Path,
					"DestinationRoomKnown": r.DestinationRoomKnown, "DestinationRoom": r.DestinationRoom, "DestinationRoomWalkable": r.DestinationRoomWalkable,
					"GuardClearance":   r.GuardClearance,
					"ProspectiveReach": r.ProspectiveReach, "ProspectiveClearance": r.ProspectiveClearance,
				}), true
			}}}
		})
	}
}

// newExitSource is facet 109. What was asked for is all that stays the same.
func newExitSource(at observe.Site, _ *observe.Log) observe.Source {
	facet := modapi.ObservationFacetExitAccess
	return current(func(selector []byte, _ modapi.FamilyMask) observe.Scope {
		q := decodeNativeFacilityProbe(at.M, facet, selector)
		if q == nil {
			return observe.Scope{}
		}
		var ways []behavior.ExitAccessWitness
		return observe.Scope{Full: modapi.ObservationFamilyMask(facet), Delta: nativeObsExitSelection, Rows: picked{len(q.exit.Requests), func(i int, families modapi.FamilyMask) (map[string]any, bool) {
			r := q.exit.Requests[i]
			fields := map[string]any{"Pawn": r.Pawn, "Destination": r.Destination, "BlockIDs": q.exit.BlockIDs}
			if families&^nativeObsExitSelection != 0 {
				if ways == nil {
					var ok bool
					if ways, ok = BehaviorExitAccess(at.G, q.exit); !ok {
						return nil, false
					}
				}
				w := ways[i]
				fields["Known"], fields["InArea"], fields["Reachable"], fields["PathFound"], fields["Path"] = w.Known, w.InArea, w.Reachable, w.PathFound, w.Path
				fields["ObstructionKnown"], fields["ObstructionFound"], fields["Route"], fields["Obstacles"] = w.ObstructionKnown, w.ObstructionFound, w.Route, w.Obstacles
			}
			return asked(facet, families, fields), true
		}}}
	})
}
