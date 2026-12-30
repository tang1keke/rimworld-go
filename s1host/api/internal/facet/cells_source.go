// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"slices"

	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/room"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// cellGroups are the zones and areas, the masks, the reach from home, the fires
// and chosen cells: facets 8, 14, 90, 94 and 106.
func cellGroups() []observe.Group {
	one := func(id modapi.FacetID, open func(observe.Site, *observe.Log) observe.Source) observe.Group {
		return observe.Group{Facets: []modapi.FacetID{id}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
			return []observe.Source{open(at, logs[0])}
		}}
	}
	return []observe.Group{
		one(modapi.ObservationFacetAreas, newAreaSource),
		one(modapi.ObservationFacetMasks, newMaskSource),
		one(modapi.ObservationFacetHomeReach, newHomeReachSource),
		one(modapi.ObservationFacetFireCells, newFireSource),
		one(modapi.ObservationFacetCurrentGroundFacts, newGroundSource),
	}
}

var (
	cellAreaAll      = modapi.ObservationFamilyMask(modapi.ObservationFacetAreas)
	cellAreaUserMask = nativeObsAreaIdentity | nativeObsAreaGeometry
	cellHomeReachAll = modapi.ObservationFamilyMask(modapi.ObservationFacetHomeReach)
	cellFireAll      = modapi.ObservationFamilyMask(modapi.ObservationFacetFireCells)
	cellGroundAll    = modapi.ObservationFamilyMask(modapi.ObservationFacetCurrentGroundFacts)
	// Fertility joins them where the sky is the only light and warmth.
	cellGroundDeltaBase = nativeObsGroundPosition | nativeObsGroundTerrain | nativeObsGroundArea |
		nativeObsGroundOccupancy | nativeObsGroundZoneEligibility
)

// areaSource is facet 8. Its rows are the zones, the allowed areas and the
// middle of the home area.
type areaSource struct {
	compared
	at observe.Site
	// q makes the names and the zones that bills use only once for all rows of a
	// page or a comparison.
	q nativeFacilityAreaSelection

	stored []uint64 // zones where a stack came or went
	graves outside
	refs   []uint64
	home   uint32 // its version
	areas  int    // as many had a row at the last look
}

func newAreaSource(at observe.Site, log *observe.Log) observe.Source {
	s := &areaSource{at: at}
	s.graves = outside{
		of: func(b *construction.Building) bool {
			return b.Kind == construction.Grave || b.Kind == construction.Sarcophagus
		},
		value: func(id entity.EntityID, _ *construction.Building) outsideValue {
			return outsideValue{a: game.S1GraveFilled(at.G, id)}
		},
	}
	s.compared = compared{
		facet: modapi.ObservationFacetAreas,
		log:   log,
		ids:   func() []uint64 { return nativeFacilityAreaIDs(at.M, s.followed) },
		has:   func(id uint64) modapi.FamilyMask { return nativeFacilityAreaRowMask(id) },
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return s.q.fields(at.G, at.M, id, families)
		},
		listen: s.listen,
		gates: []gate{
			{families: nativeObsStockpileMask, now: func() any { return game.S1MapZones(at.M).Ver() }},
			{families: nativeObsAreaStockpilePolicy, rows: s.usedByBills},
			{families: nativeObsAreaStockpileCapacity, rows: s.filled},
			{families: nativeObsAreaAnchor, rows: s.anchorMoved},
			{families: cellAreaUserMask, rows: s.areasChanged},
		},
	}
	return s
}

func (s *areaSource) listen() []func() {
	s.graves.ids, s.graves.last = nil, nil
	for _, id := range game.S1MapBldgIDs(s.at.M) {
		s.graves.track(id, game.S1MapBldgs(s.at.M).Ref(id))
	}
	return []func(){
		s.at.Buildings.Listen(false, func(id entity.EntityID, _, after *construction.Building) { s.graves.track(id, after) }),
		s.at.Stacks.Listen(false, func(_ entity.EntityID, before, after *item.Stack) {
			if s.followed&nativeObsAreaStockpileCapacity != 0 {
				stackMoved(before, after, func(x, y int) {
					if id, ok := game.S1MapZones(s.at.M).At(x, y); ok {
						s.stored = append(s.stored, uint64(id))
					}
				})
			}
		}),
	}
}

// stackMoved calls at with the cells where a stack no longer lies and where one
// came to lie.
func stackMoved(before, after *item.Stack, at func(x, y int)) {
	was, is := before != nil && before.Carrier == 0, after != nil && after.Carrier == 0
	if was && is && before.X == after.X && before.Y == after.Y {
		return
	}
	if was {
		at(before.X, before.Y)
	}
	if is {
		at(after.X, after.Y)
	}
}

func (s *areaSource) filled() []uint64 {
	ids := slices.Clone(s.stored)
	s.stored = s.stored[:0]
	for _, id := range s.graves.changed(s.at.G, s.at.M) {
		b := game.S1MapBldgs(s.at.M).Ref(entity.EntityID(id))
		if z, ok := game.S1MapZones(s.at.M).At(b.X, b.Y); ok {
			ids = append(ids, uint64(z))
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// usedByBills are all zones once the bills take from or bring to other ones.
func (s *areaSource) usedByBills() []uint64 {
	refs := storageReferenceIDs(s.at.G)
	if slices.Equal(refs, s.refs) {
		return nil
	}
	s.refs = refs
	return nativeFacilityAreaIDs(s.at.M, nativeObsAreaStockpilePolicy)
}

// anchorMoved is the anchor once the home area changed. Without one the anchor
// is the landing spot, which stays.
func (s *areaSource) anchorMoved() []uint64 {
	now := game.S1HomeStateVer(game.S1MapHomeArea(s.at.M))
	if now == s.home {
		return nil
	}
	s.home = now
	return []uint64{nativeFacilityAnchorID}
}

// areasChanged compares the allowed areas with their rows: they have no version.
func (s *areaSource) areasChanged() (ids []uint64) {
	n := 0
	if set := game.S1MapAreas(s.at.M); set != nil {
		n = len(set.Areas)
		for i := range set.Areas {
			a := &set.Areas[i]
			row := s.kept[nativeFacilityAreaID(a.ID)]
			name, named := row["Areas.Name"]
			mask, drawn := row["Areas.Mask"]
			if row == nil || named && name != a.Name || drawn && !slices.Equal(mask.([]uint64), a.Bits) {
				ids = append(ids, nativeFacilityAreaID(a.ID))
			}
		}
	}
	if n != s.areas || len(ids) != 0 {
		s.areas = n
		for id := range s.kept {
			if id >= nativeFacilityAreaBase && id != nativeFacilityAnchorID {
				ids = append(ids, id) // it may be gone
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
	}
	return ids
}

func (s *areaSource) Follow(families modapi.FamilyMask) {
	s.q = nativeFacilityAreaSelection{m: s.at.M, mask: cellAreaAll}
	s.compared.Follow(families)
}

func (s *areaSource) Refresh(families modapi.FamilyMask) {
	s.q = nativeFacilityAreaSelection{m: s.at.M, mask: cellAreaAll}
	s.compared.Refresh(families)
}

func (s *areaSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: cellAreaAll, Delta: cellAreaAll, Rows: &mixedRows{
		list: func() []uint64 { return nativeFacilityAreaIDs(s.at.M, asked) },
		of:   nativeFacilityAreaRowMask,
		read: s.read,
	}}
}

// newMaskSource is facet 14, in blocks of 16x16 cells.
func newMaskSource(at observe.Site, _ *observe.Log) observe.Source {
	return current(func(selector []byte, _ modapi.FamilyMask) observe.Scope {
		if len(selector) != 0 {
			return observe.Scope{}
		}
		blocks := func(n int) int { return (n + nativeObservationMasksChunk - 1) / nativeObservationMasksChunk }
		n := blocks(game.S1MapGrid(at.M).Width()) * blocks(game.S1MapGrid(at.M).Height())
		return observe.Scope{Full: nativeObsMasksFull, Rows: picked{n, func(i int, families modapi.FamilyMask) (map[string]any, bool) {
			return observationMaskFields(at.G, at.M, uint64(i+1), families)
		}}}
	})
}

// homeReachSource is facet 90. Finding out who can be reached means to flood the
// map, so the end of a tick only tells that it may have changed.
type homeReachSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask

	told, read groundWalk // at the last announcement, at the last flood
	bits       []byte
}

// groundWalk moves with the terrain and with where colonists can walk: a fence
// index is made anew after every change of terrain and buildings.
type groundWalk struct{ grid, fences uint64 }

func walkOf(at observe.Site) groundWalk {
	return groundWalk{game.S1MapGrid(at.M).Version(), game.S1FenceIndexGen(game.S1Fences(at.G))}
}

func newHomeReachSource(at observe.Site, log *observe.Log) observe.Source {
	return &homeReachSource{at: at, log: log}
}

func (s *homeReachSource) Follow(families modapi.FamilyMask) {
	if families&^s.followed&nativeResourceHomeReach != 0 {
		s.read = walkOf(s.at)
		s.told, s.bits = s.read, nativeResourceHomeBitsFlood(s.at.G)
	}
	s.followed = families
}

func (s *homeReachSource) Announce() {
	if now := walkOf(s.at); now != s.told && s.followed&nativeResourceHomeReach != 0 {
		s.told = now
		s.log.Announce(nativeResourceHomeReach)
	}
}

func (s *homeReachSource) Refresh(modapi.FamilyMask) {
	now := walkOf(s.at)
	if now == s.read || s.followed&nativeResourceHomeReach == 0 {
		return
	}
	announced := now == s.told
	s.read, s.told = now, now
	bits := nativeResourceHomeBitsFlood(s.at.G)
	if bytes.Equal(bits, s.bits) {
		return
	}
	s.bits = bits
	if announced {
		s.log.MarkAnnounced(1, nativeResourceHomeReach)
	} else {
		s.log.Mark(1, nativeResourceHomeReach)
	}
}

func (s *homeReachSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: cellHomeReachAll, Delta: cellHomeReachAll, Rows: picked{1, func(_ int, families modapi.FamilyMask) (map[string]any, bool) {
		fields := make(map[string]any)
		if families&nativeResourceHomeBounds != 0 {
			fields["Width"], fields["Height"] = game.S1MapGrid(s.at.M).Width(), game.S1MapGrid(s.at.M).Height()
		}
		if families&nativeResourceHomeReach != 0 {
			fields["Bits"] = s.bits // Refresh or Follow just made them
		}
		return fields, true
	}}}
}

// fireSource is facet 94: a row for each burning cell.
type fireSource struct{ compared }

func newFireSource(at observe.Site, log *observe.Log) observe.Source {
	burning := func() uint64 { return game.S1FireStateVer(game.S1MapFire(at.M)) }
	return &fireSource{compared{
		facet: modapi.ObservationFacetFireCells,
		log:   log,
		ids: func() (ids []uint64) {
			for _, f := range game.S1FireStateFires(game.S1MapFire(at.M)) {
				if f.Size > 0 {
					ids = append(ids, uint64(f.Y*game.S1MapGrid(at.M).Width()+f.X+1))
				}
			}
			slices.Sort(ids)
			return slices.Compact(ids)
		},
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationFireFields(at.M, id, families)
		},
		gates: []gate{
			{families: nativeObsFirePosition | nativeObsFireSize, now: func() any { return burning() }},
			{families: nativeObsFireHome, now: func() any {
				return [2]uint64{burning(), uint64(game.S1HomeStateVer(game.S1MapHomeArea(at.M)))}
			}},
		},
	}}
}

func (s *fireSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: cellFireAll, Delta: cellFireAll, Rows: s.rows()}
}

// groundSource is facet 106: chosen cells. There are many small selections and
// nobody says when one is dropped, so changes are written for every cell of the
// map and each selection picks its own.
type groundSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask
	stop     []func()

	plane  []groundCell
	ver    groundVersions
	season bool // things grow outdoors
}

// groundCell is what the families of a cell hang on, but for what stands and
// lies on it: that is told by its writes.
type groundCell struct {
	terrain      terrain.Type
	walkable     bool // for colonists
	fogged, home bool
	zone         zone.ID
	hydroponic   bool // its crop
}

func (was groundCell) changed(now groundCell) (families modapi.FamilyMask) {
	if was.terrain != now.terrain || was.walkable != now.walkable {
		families |= nativeObsGroundTerrain | nativeObsGroundZoneEligibility | nativeObsGroundFertility
	}
	if was.fogged != now.fogged {
		families |= nativeObsGroundTerrain | nativeObsGroundZoneEligibility | nativeObsGroundOccupancy
	}
	if was.home != now.home {
		families |= nativeObsGroundArea
	}
	if was.zone != now.zone {
		families |= nativeObsGroundArea | nativeObsGroundZoneEligibility
	}
	if was.hydroponic != now.hydroponic {
		families |= nativeObsGroundFertility
	}
	return families
}

type groundVersions struct {
	walk       groundWalk
	fog, zones uint64
	home       uint32
}

func newGroundSource(at observe.Site, log *observe.Log) observe.Source {
	return &groundSource{at: at, log: log}
}

func (s *groundSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		for _, stop := range s.stop {
			stop()
		}
		*s = groundSource{at: s.at, log: s.log}
		return
	}
	if s.plane == nil {
		s.stop = []func(){
			s.at.Stacks.Listen(false, func(_ entity.EntityID, before, after *item.Stack) {
				stackMoved(before, after, func(x, y int) { s.mark(x, y, nativeObsGroundOccupancy) })
			}),
			s.at.Plants.Listen(false, s.plantWrite),
			s.at.Buildings.Listen(false, func(_ entity.EntityID, before, after *construction.Building) {
				var was, is *groundPlan
				if before != nil {
					was = &groundPlan{before.Kind, before.Facing, before.X, before.Y}
				}
				if after != nil {
					is = &groundPlan{after.Kind, after.Facing, after.X, after.Y}
				}
				s.replaced(was, is, nativeObsGroundTerrain|nativeObsGroundZoneEligibility|nativeObsGroundFertility)
			}),
			s.at.Frames.Listen(false, func(_ entity.EntityID, before, after *construction.Frame) {
				var was, is *groundPlan
				if before != nil {
					was = &groundPlan{before.Kind, before.Facing, before.X, before.Y}
				}
				if after != nil {
					is = &groundPlan{after.Kind, after.Facing, after.X, after.Y}
				}
				s.replaced(was, is, nativeObsGroundZoneEligibility|nativeObsGroundFertility)
			}),
		}
		s.plane = make([]groundCell, game.S1MapGrid(s.at.M).Width()*game.S1MapGrid(s.at.M).Height())
		s.look(true) // nothing is followed yet, so this marks nothing
		s.season = cellOutdoorSowSeason(s.at.G, s.at.M)
	}
	s.followed = families
}

func (s *groundSource) mark(x, y int, families modapi.FamilyMask) {
	s.log.Mark(nativeFacilityCellID(x, y), families&s.followed)
}

func (s *groundSource) plantWrite(_ entity.EntityID, before, after *plant.Plant) {
	if before != nil && after != nil && before.Species == after.Species && before.X == after.X && before.Y == after.Y {
		return
	}
	for _, p := range [...]*plant.Plant{before, after} {
		if p != nil {
			s.mark(p.X, p.Y, nativeObsGroundOccupancy)
		}
	}
}

// groundPlan is the ground a building or a frame takes.
type groundPlan struct {
	kind   construction.Kind
	facing construction.Facing
	x, y   int
}

func (s *groundSource) replaced(was, is *groundPlan, families modapi.FamilyMask) {
	if was != nil && is != nil && *was == *is {
		return
	}
	for _, p := range [...]*groundPlan{was, is} {
		if p == nil {
			continue
		}
		cells, _, _ := construction.Footprint(p.kind, p.facing, p.x, p.y)
		for _, c := range cells {
			if game.S1MapGrid(s.at.M).InBounds(c[0], c[1]) {
				s.mark(c[0], c[1], families)
			}
		}
	}
}

func (s *groundSource) Refresh(modapi.FamilyMask) {
	if s.followed == 0 {
		return
	}
	s.look(false)
	if s.followed&nativeObsGroundFertility != 0 {
		if now := cellOutdoorSowSeason(s.at.G, s.at.M); now != s.season {
			s.season = now
			s.log.Lose(nativeObsGroundFertility)
		}
	}
}

// look compares the plane with the map where a version moved, or all of it.
func (s *groundSource) look(all bool) {
	m := s.at.M
	w, h := game.S1MapGrid(m).Width(), game.S1MapGrid(m).Height()
	terr, zones := game.S1MapTerr(m), game.S1MapZones(m)
	fog, home := game.S1MapFog(m), game.S1MapHomeArea(m)
	now := groundVersions{walkOf(s.at), game.S1FogStateVer(fog), zones.Ver(), game.S1HomeStateVer(home)}
	was := s.ver
	s.ver = now
	// changed writes c, what cell i is now.
	changed := func(i, x, y int, c groundCell) {
		families := s.plane[i].changed(c)
		s.plane[i] = c
		s.mark(x, y, families)
	}
	if all || now.walk != was.walk {
		walk := game.S1ColonistGrid(s.at.G)
		for y, i := 0, 0; y < h; y++ {
			for x := 0; x < w; x, i = x+1, i+1 {
				c := &s.plane[i]
				if t, on := terr.Cells[i], walk.Walkable(x, y); t != c.terrain || on != c.walkable {
					next := *c
					next.terrain, next.walkable = t, on
					changed(i, x, y, next)
				}
			}
		}
	}
	if all || now.fog != was.fog || now.home != was.home {
		for y, i := 0, 0; y < h; y++ {
			for x := 0; x < w; x, i = x+1, i+1 {
				c := &s.plane[i]
				if fogged, home := fogAt(fog, w, h, x, y), homeIn(home, i); fogged != c.fogged || home != c.home {
					next := *c
					next.fogged, next.home = fogged, home
					changed(i, x, y, next)
				}
			}
		}
	}
	if all || now.zones != was.zones {
		var last zone.Zone
		hydroponic := false
		for y, i := 0, 0; y < h; y++ {
			for x := 0; x < w; x, i = x+1, i+1 {
				id, _ := zones.At(x, y)
				if id != last.ID {
					last, _ = zones.Zone(id)
					hydroponic = last.Kind == zone.KindGrow && plant.Hydroponic(plant.Species(last.Crop))
				}
				if c := &s.plane[i]; id != c.zone || hydroponic != c.hydroponic {
					next := *c
					next.zone, next.hydroponic = id, hydroponic
					changed(i, x, y, next)
				}
			}
		}
	}
}

func cellOutdoorSowSeason(g *game.Game, m *game.S1MapState) bool {
	mean := game.S1MapClimate(m).DailyMean(game.S1Clock(g).Now())
	return mean > game.S1SowMinTemp && mean < game.S1SowMaxTemp
}

func (s *groundSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	q := decodeNativeFacilityGround(s.at.M, selector)
	if q == nil {
		return observe.Scope{}
	}
	scope := observe.Scope{Full: cellGroundAll, Delta: cellGroundDeltaBase, Rows: groundRows{q, s.at}}
	if asked&nativeObsGroundFertility != 0 {
		// Under a roof or in a room, warmth and lamps decide what grows.
		outdoor := "0"
		if s.outdoors(q.cells) {
			outdoor = "1"
			scope.Delta |= nativeObsGroundFertility
		}
		scope.Binds = []observe.Bind{{Families: nativeObsGroundFertility, Value: outdoor}}
	}
	return scope
}

func (s *groundSource) outdoors(cells []behavior.Cell) bool {
	rooms, roofs, w := game.S1MapRoomGrid(s.at.M), game.S1MapRoofs(s.at.M), game.S1MapGrid(s.at.M).Width()
	if game.S1MapRoomDirty(s.at.M) || rooms == nil {
		return false
	}
	return !slices.ContainsFunc(cells, func(c behavior.Cell) bool {
		i := c.Y*w + c.X
		return rooms[i] != room.Outdoors || len(roofs) != 0 && roofs[i].Roofed()
	})
}

type groundRows struct {
	*nativeFacilityGroundSelection
	at observe.Site
}

func (r groundRows) Next(after uint64) (uint64, bool) { return r.next(after) }

func (groundRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask { return asked }

func (r groundRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return r.fields(r.at.G, r.at.M, id, families)
}

func (r groundRows) Has(id uint64) bool {
	_, ok := slices.BinarySearch(r.ids, id)
	return ok
}
