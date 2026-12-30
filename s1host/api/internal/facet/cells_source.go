// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"reflect"
	"slices"

	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/grid"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/room"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// cellGroups are facets 8, 14, 90, 94 and 106: areas, masks, the reach from home, fires and chosen cells.
func cellGroups() []observe.Group {
	return []observe.Group{
		cellAreas(),
		cellMasks(),
		cellHomeReach(),
		cellFireCells(),
		cellGroundFacts(),
	}
}

// --- Facet 8: Areas ---

var (
	cellAreaAll      = nativeObsStockpileMask | nativeObsAreaAnchor | nativeObsAreaIdentity | nativeObsAreaGeometry
	cellAreaUserMask = nativeObsAreaIdentity | nativeObsAreaGeometry
)

func cellAreas() observe.Group {
	return observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetAreas}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		return []observe.Source{&cellAreaSource{at: at, log: logs[0]}}
	}}
}

type cellAreaRows struct {
	g *game.Game
	q *nativeFacilityAreaSelection
}

func (r *cellAreaRows) Next(after uint64) (uint64, bool) { return r.q.next(after) }
func (r *cellAreaRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return asked & nativeFacilityAreaRowMask(id)
}
func (r *cellAreaRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return r.q.fields(r.g, r.q.m, id, families)
}

type cellAreaAnchorKey struct {
	homeVer uint32
	homeLen int
	x, y    int
}

type cellKeptArea struct {
	id   uint16
	name string
	bits []uint64
}

type cellGraveTrack struct {
	shelf  entity.EntityID
	filled bool
}

type cellAreaSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask
	stop     []func()

	zonesPtr     *zone.Map
	zonesVer     uint64
	bldgsVer     uint64
	refs         []uint64
	keptZones    map[uint64]map[string]any
	graves       map[zone.ID]cellGraveTrack
	touchedZones []zone.ID

	anchorKey cellAreaAnchorKey
	anchorVal behavior.HomeAnchor

	keptAreas []cellKeptArea
}

func (s *cellAreaSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	q := &nativeFacilityAreaSelection{m: s.at.M, mask: asked & cellAreaAll}
	return observe.Scope{Full: cellAreaAll, Delta: cellAreaAll, Rows: &cellAreaRows{g: s.at.G, q: q}}
}

func (s *cellAreaSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		for _, stop := range s.stop {
			stop()
		}
		*s = cellAreaSource{at: s.at, log: s.log}
		return
	}
	added, dropped := families&^s.followed, s.followed&^families
	s.followed = families

	if s.followed&nativeObsAreaStockpileCapacity != 0 && len(s.stop) == 0 {
		s.stop = []func(){s.at.Stacks.Listen(false, s.stackWrite)}
	} else if s.followed&nativeObsAreaStockpileCapacity == 0 && len(s.stop) != 0 {
		for _, stop := range s.stop {
			stop()
		}
		s.stop = nil
		s.touchedZones = nil
		s.graves = nil
	}

	if dropped&nativeObsStockpileMask != 0 {
		if s.followed&nativeObsStockpileMask == 0 {
			s.keptZones, s.zonesPtr, s.refs, s.graves, s.touchedZones = nil, nil, nil, nil, nil
		} else {
			for _, row := range s.keptZones {
				for path := range row {
					if nativeObservationFamily(modapi.ObservationFacetAreas, path)&dropped != 0 {
						delete(row, path)
					}
				}
			}
			if s.followed&nativeObsAreaStockpilePolicy == 0 {
				s.refs = nil
			}
		}
	}
	if dropped&cellAreaUserMask != 0 && s.followed&cellAreaUserMask == 0 {
		s.keptAreas = nil
	}

	if added&nativeObsStockpileMask != 0 {
		s.snapshotZones(added & nativeObsStockpileMask)
	}
	if added&nativeObsAreaAnchor != 0 {
		s.anchorKey = s.anchorKeyNow()
		s.anchorVal = s.anchorNow()
	}
	if added&cellAreaUserMask != 0 && s.keptAreas == nil {
		s.keptAreas = s.snapshotAreas()
	}
}

func (s *cellAreaSource) stackWrite(_ entity.EntityID, before, after *item.Stack) {
	was := before != nil && before.Carrier == 0
	is := after != nil && after.Carrier == 0
	if was && is && before.X == after.X && before.Y == after.Y {
		return
	}
	zs := game.S1MapZones(s.at.M)
	if was {
		if zid, ok := zs.At(before.X, before.Y); ok {
			s.touchedZones = append(s.touchedZones, zid)
		}
	}
	if is {
		if zid, ok := zs.At(after.X, after.Y); ok {
			s.touchedZones = append(s.touchedZones, zid)
		}
	}
}

func (s *cellAreaSource) anchorKeyNow() cellAreaAnchorKey {
	h := game.S1MapHomeArea(s.at.M)
	x, y := game.S1LandingSpot(s.at.G)
	return cellAreaAnchorKey{
		homeVer: game.S1HomeStateVer(h),
		homeLen: len(game.S1HomeStateCells(h)),
		x:       x,
		y:       y,
	}
}

func (s *cellAreaSource) anchorNow() behavior.HomeAnchor {
	x, y := game.S1LandingSpot(s.at.G)
	home := game.S1HomeStateCells(game.S1MapHomeArea(s.at.M))
	w, h := game.S1MapGrid(s.at.M).Width(), game.S1MapGrid(s.at.M).Height()
	if len(home) != w*h {
		home = nil
	}
	return behavior.HomeAnchor{X: x, Y: y, Center: behavior.HomeCenterOf(home, w, x, y)}
}

func (s *cellAreaSource) snapshotAreas() []cellKeptArea {
	set := game.S1MapAreas(s.at.M)
	if set == nil || len(set.Areas) == 0 {
		return []cellKeptArea{}
	}
	out := make([]cellKeptArea, len(set.Areas))
	for i, a := range set.Areas {
		out[i] = cellKeptArea{id: a.ID, name: a.Name, bits: slices.Clone(a.Bits)}
	}
	return out
}

func (s *cellAreaSource) snapshotZones(mask modapi.FamilyMask) {
	zs := game.S1MapZones(s.at.M)
	s.zonesPtr = zs
	s.zonesVer = zs.Ver()
	s.bldgsVer = game.S1MapBldgs(s.at.M).Ver()
	if s.keptZones == nil {
		s.keptZones = make(map[uint64]map[string]any)
	}
	if s.followed&nativeObsAreaStockpilePolicy != 0 {
		s.refs = storageReferenceIDs(s.at.G)
	}
	q := &nativeFacilityAreaSelection{m: s.at.M, mask: mask, references: s.refs, loaded: s.followed&nativeObsAreaStockpilePolicy != 0}
	for _, z := range zs.Zones() {
		id := uint64(z.ID)
		if fields, ok := q.fields(s.at.G, s.at.M, id, mask); ok {
			row := s.keptZones[id]
			if row == nil {
				row = make(map[string]any, len(fields))
				s.keptZones[id] = row
			}
			for k, v := range fields {
				row[k] = v
			}
		}
	}
	if s.followed&nativeObsAreaStockpileCapacity != 0 {
		s.syncGraves(zs)
	}
}

func (s *cellAreaSource) syncGraves(zs *zone.Map) {
	clear(s.graves)
	for _, z := range zs.Zones() {
		if z.Kind != zone.KindGrave {
			continue
		}
		shelf := game.S1HaulStateStore(game.S1MapHaul(s.at.M)).Buildings.Of(zs, *game.S1NewHaulHostG(s.at.G), z)
		if s.graves == nil {
			s.graves = make(map[zone.ID]cellGraveTrack)
		}
		s.graves[z.ID] = cellGraveTrack{shelf: shelf, filled: game.S1GraveFilled(s.at.G, shelf)}
	}
}

func (s *cellAreaSource) Refresh(_ modapi.FamilyMask) {
	if s.followed == 0 {
		return
	}
	if s.followed&nativeObsStockpileMask != 0 {
		s.refreshZones()
	}
	if s.followed&nativeObsAreaAnchor != 0 {
		if k := s.anchorKeyNow(); k != s.anchorKey {
			s.anchorKey = k
			if now := s.anchorNow(); now != s.anchorVal {
				s.anchorVal = now
				s.log.Mark(nativeFacilityAnchorID, nativeObsAreaAnchor)
			}
		}
	}
	if s.followed&cellAreaUserMask != 0 {
		s.refreshAreas()
	}
}

func (s *cellAreaSource) refreshZones() {
	m := s.at.M
	zs := game.S1MapZones(m)
	followed := s.followed & nativeObsStockpileMask
	if zs != s.zonesPtr {
		s.log.Lose(followed)
		s.keptZones = make(map[uint64]map[string]any)
		s.touchedZones = s.touchedZones[:0]
		s.snapshotZones(followed)
		return
	}
	zonesMoved := zs.Ver() != s.zonesVer
	bldgsMoved := game.S1MapBldgs(m).Ver() != s.bldgsVer
	if zonesMoved || bldgsMoved {
		s.zonesVer, s.bldgsVer = zs.Ver(), game.S1MapBldgs(m).Ver()
		s.touchedZones = s.touchedZones[:0]
		if followed&nativeObsAreaStockpilePolicy != 0 {
			s.refs = storageReferenceIDs(s.at.G)
		}
		q := &nativeFacilityAreaSelection{m: m, mask: followed, references: s.refs, loaded: followed&nativeObsAreaStockpilePolicy != 0}
		live := make(map[uint64]bool, len(zs.Zones()))
		for _, z := range zs.Zones() {
			id := uint64(z.ID)
			live[id] = true
			s.compareZone(q, id, followed)
		}
		var gone []uint64
		for id := range s.keptZones {
			if !live[id] {
				gone = append(gone, id)
			}
		}
		slices.Sort(gone)
		for _, id := range gone {
			delete(s.keptZones, id)
			s.log.Remove(id, followed)
		}
		if followed&nativeObsAreaStockpileCapacity != 0 {
			s.syncGraves(zs)
		}
		return
	}
	if followed&nativeObsAreaStockpilePolicy != 0 {
		refs := storageReferenceIDs(s.at.G)
		if !slices.Equal(refs, s.refs) {
			s.refs = refs
			q := &nativeFacilityAreaSelection{m: m, mask: nativeObsAreaStockpilePolicy, references: refs, loaded: true}
			for _, z := range zs.Zones() {
				if z.Kind.Settings() {
					s.compareZone(q, uint64(z.ID), nativeObsAreaStockpilePolicy)
				}
			}
		}
	}
	if followed&nativeObsAreaStockpileCapacity != 0 {
		for zid, gt := range s.graves {
			if filled := game.S1GraveFilled(s.at.G, gt.shelf); filled != gt.filled {
				gt.filled = filled
				s.graves[zid] = gt
				s.touchedZones = append(s.touchedZones, zid)
			}
		}
		if len(s.touchedZones) > 0 {
			q := &nativeFacilityAreaSelection{m: m, mask: nativeObsAreaStockpileCapacity}
			last := make(map[zone.ID]int, len(s.touchedZones))
			for i, zid := range s.touchedZones {
				last[zid] = i
			}
			for i, zid := range s.touchedZones {
				if last[zid] == i {
					s.compareZone(q, uint64(zid), nativeObsAreaStockpileCapacity)
				}
			}
			s.touchedZones = s.touchedZones[:0]
		}
	}
}

func (s *cellAreaSource) compareZone(q *nativeFacilityAreaSelection, id uint64, mask modapi.FamilyMask) {
	row := s.keptZones[id]
	if row == nil {
		mask = s.followed & nativeObsStockpileMask
	}
	now, ok := q.fields(s.at.G, s.at.M, id, mask)
	if !ok {
		if row != nil {
			delete(s.keptZones, id)
			s.log.Remove(id, s.followed&nativeObsStockpileMask)
		}
		return
	}
	if row == nil {
		s.keptZones[id] = now
		s.log.Mark(id, mask)
		return
	}
	var changed modapi.FamilyMask
	for path, v := range now {
		if was, had := row[path]; !had || !reflect.DeepEqual(was, v) {
			changed |= nativeObservationFamily(modapi.ObservationFacetAreas, path)
			row[path] = v
		}
	}
	for path := range row {
		if _, has := now[path]; !has {
			if f := nativeObservationFamily(modapi.ObservationFacetAreas, path); f&mask != 0 {
				changed |= f
				delete(row, path)
			}
		}
	}
	s.log.Mark(id, changed)
}

func (s *cellAreaSource) refreshAreas() {
	set := game.S1MapAreas(s.at.M)
	var live []cellKeptArea
	var n int
	if set != nil {
		n = len(set.Areas)
	}
	if n == 0 && len(s.keptAreas) == 0 {
		return
	}
	if n == len(s.keptAreas) {
		same := true
		for i := range n {
			a := &set.Areas[i]
			k := &s.keptAreas[i]
			if a.ID != k.id || a.Name != k.name || !slices.Equal(a.Bits, k.bits) {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	followed := s.followed & cellAreaUserMask
	byID := make(map[uint16]cellKeptArea, len(s.keptAreas))
	for _, k := range s.keptAreas {
		byID[k.id] = k
	}
	seen := make(map[uint16]bool, n)
	if n > 0 {
		live = make([]cellKeptArea, n)
		for i := range n {
			a := &set.Areas[i]
			seen[a.ID] = true
			old, existed := byID[a.ID]
			if !existed {
				live[i] = cellKeptArea{id: a.ID, name: a.Name, bits: slices.Clone(a.Bits)}
				s.log.Mark(nativeFacilityAreaID(a.ID), followed)
				continue
			}
			var changed modapi.FamilyMask
			if old.name != a.Name {
				changed |= nativeObsAreaIdentity
			}
			bits := old.bits
			if !slices.Equal(old.bits, a.Bits) {
				changed |= nativeObsAreaGeometry
				bits = slices.Clone(a.Bits)
			}
			live[i] = cellKeptArea{id: a.ID, name: a.Name, bits: bits}
			s.log.Mark(nativeFacilityAreaID(a.ID), changed&followed)
		}
	}
	for _, old := range s.keptAreas {
		if !seen[old.id] {
			s.log.Remove(nativeFacilityAreaID(old.id), followed)
		}
	}
	s.keptAreas = live
}

// --- Facet 14: Masks ---

func cellMasks() observe.Group {
	return observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetMasks}, Open: func(at observe.Site, _ []*observe.Log) []observe.Source {
		return []observe.Source{current(func(selector []byte, _ modapi.FamilyMask) observe.Scope {
			if len(selector) != 0 || at.M == nil || game.S1MapGrid(at.M) == nil {
				return observe.Scope{}
			}
			w, h := game.S1MapGrid(at.M).Width(), game.S1MapGrid(at.M).Height()
			full := nativeObsMasksFull
			if cells := game.S1HomeStateCells(game.S1MapHomeArea(at.M)); len(cells) != 0 && len(cells) != w*h {
				full &^= nativeObsMasksHome
			}
			cols := (w + nativeObservationMasksChunk - 1) / nativeObservationMasksChunk
			rows := (h + nativeObservationMasksChunk - 1) / nativeObservationMasksChunk
			return observe.Scope{Full: full, Rows: picked{n: cols * rows, read: func(i int, families modapi.FamilyMask) (map[string]any, bool) {
				return observationResourceDomainFieldsMasks(at.G, at.M, modapi.ObservationFacetMasks, uint64(i+1), families)
			}}}
		})}
	}}
}

// --- Facet 90: HomeReach ---

var cellHomeReachAll = nativeResourceHomeBounds | nativeResourceHomeReach

func cellHomeReach() observe.Group {
	return observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetHomeReach}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		return []observe.Source{&cellHomeReachSource{at: at, log: logs[0]}}
	}}
}

type cellHomeReachKey struct {
	grid                           *grid.Grid
	gridVer, structVer, fenceGen   uint64
	x, y                           int
}

type cellHomeReachSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask

	w, h           int
	told, compared cellHomeReachKey
	bits           []byte
	announced      bool
}

func (s *cellHomeReachSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: cellHomeReachAll, Delta: cellHomeReachAll, Rows: picked{n: 1, read: func(_ int, families modapi.FamilyMask) (map[string]any, bool) {
		return observationResourceDomainFieldsHomeReach(s.at.G, s.at.M, modapi.ObservationFacetHomeReach, 1, families)
	}}}
}

func (s *cellHomeReachSource) keyNow() cellHomeReachKey {
	gr := game.S1MapGrid(s.at.M)
	x, y := game.S1LandingSpot(s.at.G)
	return cellHomeReachKey{
		grid:      gr,
		gridVer:   gr.Version(),
		structVer: game.S1MapStructVer(s.at.M),
		fenceGen:  game.S1FenceIndexGen(game.S1Fences(s.at.G)),
		x:         x,
		y:         y,
	}
}

func (s *cellHomeReachSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		*s = cellHomeReachSource{at: s.at, log: s.log}
		return
	}
	added := families &^ s.followed
	s.followed = families
	if added&nativeResourceHomeBounds != 0 {
		gr := game.S1MapGrid(s.at.M)
		s.w, s.h = gr.Width(), gr.Height()
	}
	if added&nativeResourceHomeReach != 0 {
		k := s.keyNow()
		s.told, s.compared, s.announced = k, k, false
		s.bits = nativeResourceHomeBitsFlood(s.at.G)
	}
}

func (s *cellHomeReachSource) Announce()                   { s.sync(true) }
func (s *cellHomeReachSource) Refresh(_ modapi.FamilyMask) { s.sync(false) }

func (s *cellHomeReachSource) sync(atTick bool) {
	if s.followed == 0 {
		return
	}
	if s.followed&nativeResourceHomeBounds != 0 {
		gr := game.S1MapGrid(s.at.M)
		if w, h := gr.Width(), gr.Height(); w != s.w || h != s.h {
			s.w, s.h = w, h
			s.log.Mark(1, nativeResourceHomeBounds)
		}
	}
	if s.followed&nativeResourceHomeReach == 0 {
		return
	}
	k := s.keyNow()
	if atTick {
		if k != s.told {
			s.log.Announce(nativeResourceHomeReach)
			s.told, s.announced = k, true
		}
		return
	}
	if k == s.compared {
		return
	}
	now := nativeResourceHomeBitsFlood(s.at.G)
	if !bytes.Equal(s.bits, now) {
		s.bits = now
		if s.announced && k == s.told {
			s.log.MarkAnnounced(1, nativeResourceHomeReach)
		} else {
			s.log.Mark(1, nativeResourceHomeReach)
		}
	}
	s.told, s.compared, s.announced = k, k, false
}

// --- Facet 94: FireCells ---

var cellFireAll = nativeObsFirePosition | nativeObsFireSize | nativeObsFireHome

func cellFireCells() observe.Group {
	return observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetFireCells}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		return []observe.Source{&cellFireSource{compared{
			facet: modapi.ObservationFacetFireCells, log: logs[0],
			ids: func() []uint64 {
				fires := game.S1FireStateFires(game.S1MapFire(at.M))
				if len(fires) == 0 {
					return nil
				}
				w := game.S1MapGrid(at.M).Width()
				ids := make([]uint64, 0, len(fires))
				for _, f := range fires {
					if f.Size > 0 {
						ids = append(ids, uint64(f.Y*w+f.X+1))
					}
				}
				if !slices.IsSorted(ids) {
					slices.Sort(ids)
				}
				return slices.Compact(ids)
			},
			read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
				return observationFireFields(at.M, id, families)
			},
			gates: []gate{
				{families: nativeObsFirePosition | nativeObsFireSize, now: func() any {
					return game.S1FireStateVer(game.S1MapFire(at.M))
				}},
				{families: nativeObsFireHome, now: func() any {
					h := game.S1MapHomeArea(at.M)
					return [3]uint64{
						game.S1FireStateVer(game.S1MapFire(at.M)),
						uint64(game.S1HomeStateVer(h)),
						uint64(len(game.S1HomeStateCells(h))),
					}
				}},
			},
		}}}
	}}
}

type cellFireSource struct{ compared }

func (f *cellFireSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: cellFireAll, Delta: cellFireAll, Rows: f.rows()}
}

// --- Facet 106: CurrentGroundFacts ---

var (
	cellGroundWork   = nativeObservationFamily(modapi.ObservationFacetCurrentGroundFacts, "WorkPawns")
	cellGroundWood   = nativeObservationFamily(modapi.ObservationFacetCurrentGroundFacts, "Wood")
	cellGroundMining = nativeObservationFamily(modapi.ObservationFacetCurrentGroundFacts, "MiningSite")

	cellGroundAll = nativeObsGroundPosition | nativeObsGroundTerrain | nativeObsGroundRoof | nativeObsGroundRoom |
		nativeObsGroundArea | nativeObsGroundFertility | nativeObsGroundTemperature | nativeObsGroundOccupancy |
		nativeObsGroundZoneEligibility | nativeObsGroundPenMembership | cellGroundWork | cellGroundWood | cellGroundMining

	cellGroundDeltaBase = nativeObsGroundPosition | nativeObsGroundTerrain | nativeObsGroundArea |
		nativeObsGroundOccupancy | nativeObsGroundZoneEligibility
)

func cellGroundFacts() observe.Group {
	return observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetCurrentGroundFacts}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		return []observe.Source{&cellGroundSource{at: at, log: logs[0]}}
	}}
}

type cellGroundRows struct {
	g *game.Game
	m *game.S1MapState
	q *nativeFacilityGroundSelection
}

func (r *cellGroundRows) Next(after uint64) (uint64, bool) { return r.q.next(after) }
func (r *cellGroundRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return asked
}
func (r *cellGroundRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return r.q.fields(r.g, r.m, id, families)
}
func (r *cellGroundRows) Has(id uint64) bool {
	_, ok := slices.BinarySearch(r.q.ids, id)
	return ok
}

type cellGroundPlaneEntry struct {
	terr     terrain.Type
	zoneKind zone.Kind
	flags    uint8
	zoneID   zone.ID
}

const (
	cellFlagWalkable uint8 = 1 << iota
	cellFlagFogged
	cellFlagInHome
	cellFlagHydroCrop
)

type cellGroundTopoKey struct {
	grid                         *grid.Grid
	gridVer, structVer, fenceGen uint64
}

type cellGroundFogKey struct {
	ver uint64
	n   int
}

type cellGroundHomeKey struct {
	ver uint32
	n   int
}

type cellGroundZoneKey struct {
	src *zone.Map
	ver uint64
}

type cellGroundSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask
	stop     []func()

	w, h          int
	plane         []cellGroundPlaneEntry
	topo          cellGroundTopoKey
	fog           cellGroundFogKey
	home          cellGroundHomeKey
	zones         cellGroundZoneKey
	outdoorSeason bool
}

func (s *cellGroundSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	q := decodeNativeFacilityGround(s.at.M, selector)
	if q == nil {
		return observe.Scope{}
	}
	delta := cellGroundDeltaBase
	var binds []observe.Bind
	if asked&nativeObsGroundFertility != 0 {
		val := "0"
		if s.isOutdoor(q.cells) {
			delta |= nativeObsGroundFertility
			val = "1"
		}
		binds = []observe.Bind{{Families: nativeObsGroundFertility, Value: val}}
	}
	return observe.Scope{
		Full:  cellGroundAll,
		Delta: delta,
		Binds: binds,
		Rows:  &cellGroundRows{g: s.at.G, m: s.at.M, q: q},
	}
}

func (s *cellGroundSource) isOutdoor(cells []behavior.Cell) bool {
	m := s.at.M
	gr := game.S1MapGrid(m)
	if gr == nil || game.S1MapRoomDirty(m) {
		return false
	}
	w, h := gr.Width(), gr.Height()
	rg := game.S1MapRoomGrid(m)
	roofs := game.S1MapRoofs(m)
	if len(rg) != w*h || (len(roofs) != 0 && len(roofs) != w*h) {
		return false
	}
	for _, c := range cells {
		if rg[c.Y*w+c.X] != room.Outdoors || game.S1RoofAt(s.at.G, c.X, c.Y).Roofed() {
			return false
		}
	}
	return true
}

func cellOutdoorSowSeason(g *game.Game, m *game.S1MapState) bool {
	mean := game.S1MapClimate(m).DailyMean(game.S1Clock(g).Now())
	return mean > game.S1SowMinTemp && mean < game.S1SowMaxTemp
}

func (s *cellGroundSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		for _, stop := range s.stop {
			stop()
		}
		*s = cellGroundSource{at: s.at, log: s.log}
		return
	}
	added := families &^ s.followed
	s.followed = families
	if s.plane == nil {
		s.stop = []func(){
			s.at.Stacks.Listen(false, s.stackWrite),
			s.at.Plants.Listen(false, s.plantWrite),
			s.at.Buildings.Listen(false, s.bldgWrite),
			s.at.Frames.Listen(false, s.frameWrite),
		}
		s.initPlane()
	}
	if added&nativeObsGroundFertility != 0 {
		s.outdoorSeason = cellOutdoorSowSeason(s.at.G, s.at.M)
	}
}

func (s *cellGroundSource) topoNow() cellGroundTopoKey {
	gr := game.S1MapGrid(s.at.M)
	return cellGroundTopoKey{
		grid:      gr,
		gridVer:   gr.Version(),
		structVer: game.S1MapStructVer(s.at.M),
		fenceGen:  game.S1FenceIndexGen(game.S1Fences(s.at.G)),
	}
}

func (s *cellGroundSource) fogNow() cellGroundFogKey {
	f := game.S1MapFog(s.at.M)
	return cellGroundFogKey{ver: game.S1FogStateVer(f), n: len(game.S1FogStateHidden(f))}
}

func (s *cellGroundSource) homeNow() cellGroundHomeKey {
	h := game.S1MapHomeArea(s.at.M)
	return cellGroundHomeKey{ver: game.S1HomeStateVer(h), n: len(game.S1HomeStateCells(h))}
}

func (s *cellGroundSource) zoneNow() cellGroundZoneKey {
	zs := game.S1MapZones(s.at.M)
	return cellGroundZoneKey{src: zs, ver: zs.Ver()}
}

func (s *cellGroundSource) initPlane() {
	m := s.at.M
	gr := game.S1MapGrid(m)
	if gr == nil {
		return
	}
	w, h := gr.Width(), gr.Height()
	s.w, s.h = w, h
	s.plane = make([]cellGroundPlaneEntry, w*h)
	s.topo = s.topoNow()
	s.fog = s.fogNow()
	s.home = s.homeNow()
	s.zones = s.zoneNow()
	s.outdoorSeason = cellOutdoorSowSeason(s.at.G, m)

	terr := game.S1MapTerr(m)
	walk := game.S1ColonistGrid(s.at.G)
	fog := game.S1MapFog(m)
	homeArea := game.S1MapHomeArea(m)
	zs := s.zones.src
	zmeta := cellZoneMeta(zs)
	for i := range s.plane {
		x, y := i%w, i/w
		var flags uint8
		if walk.Walkable(x, y) {
			flags |= cellFlagWalkable
		}
		if fogAt(fog, w, h, x, y) {
			flags |= cellFlagFogged
		}
		if homeIn(homeArea, i) {
			flags |= cellFlagInHome
		}
		zid, _ := zs.At(x, y)
		zm := zmeta[zid]
		if zm.hydro {
			flags |= cellFlagHydroCrop
		}
		s.plane[i] = cellGroundPlaneEntry{terr: terr.Cells[i], zoneKind: zm.kind, flags: flags, zoneID: zid}
	}
}

type cellZoneInfo struct {
	kind  zone.Kind
	hydro bool
}

func cellZoneMeta(zs *zone.Map) map[zone.ID]cellZoneInfo {
	zones := zs.Zones()
	if len(zones) == 0 {
		return nil
	}
	out := make(map[zone.ID]cellZoneInfo, len(zones))
	for _, z := range zones {
		out[z.ID] = cellZoneInfo{
			kind:  z.Kind,
			hydro: z.Kind == zone.KindGrow && plant.Hydroponic(plant.Species(z.Crop)),
		}
	}
	return out
}

func (s *cellGroundSource) markCell(x, y int, families modapi.FamilyMask) {
	families &= s.followed
	if families == 0 || !game.S1MapGrid(s.at.M).InBounds(x, y) {
		return
	}
	s.log.Mark(nativeFacilityCellID(x, y), families)
}

func (s *cellGroundSource) markFootprint(k construction.Kind, f construction.Facing, x, y int, families modapi.FamilyMask) {
	if families&s.followed == 0 {
		return
	}
	cells, _, _ := construction.Footprint(k, f, x, y)
	for _, c := range cells {
		s.markCell(c[0], c[1], families)
	}
}

func (s *cellGroundSource) stackWrite(_ entity.EntityID, before, after *item.Stack) {
	was := before != nil && before.Carrier == 0
	is := after != nil && after.Carrier == 0
	if was && is && before.X == after.X && before.Y == after.Y {
		return
	}
	if was {
		s.markCell(before.X, before.Y, nativeObsGroundOccupancy)
	}
	if is {
		s.markCell(after.X, after.Y, nativeObsGroundOccupancy)
	}
}

func (s *cellGroundSource) plantWrite(_ entity.EntityID, before, after *plant.Plant) {
	if before != nil && after != nil && before.X == after.X && before.Y == after.Y && plantBlocksPlacement(*before) == plantBlocksPlacement(*after) {
		return
	}
	if before != nil {
		s.markCell(before.X, before.Y, nativeObsGroundOccupancy)
	}
	if after != nil {
		s.markCell(after.X, after.Y, nativeObsGroundOccupancy)
	}
}

func (s *cellGroundSource) bldgWrite(_ entity.EntityID, before, after *construction.Building) {
	if before != nil && after != nil && before.Kind == after.Kind && before.X == after.X && before.Y == after.Y && before.Facing == after.Facing && before.Hostile == after.Hostile {
		return
	}
	mask := nativeObsGroundTerrain | nativeObsGroundZoneEligibility | nativeObsGroundFertility
	if before != nil && after != nil && before.Kind == after.Kind && before.X == after.X && before.Y == after.Y && before.Facing == after.Facing {
		s.markFootprint(after.Kind, after.Facing, after.X, after.Y, mask)
		return
	}
	if before != nil {
		s.markFootprint(before.Kind, before.Facing, before.X, before.Y, mask)
	}
	if after != nil {
		s.markFootprint(after.Kind, after.Facing, after.X, after.Y, mask)
	}
}

func (s *cellGroundSource) frameWrite(_ entity.EntityID, before, after *construction.Frame) {
	if before != nil && after != nil && before.Kind == after.Kind && before.X == after.X && before.Y == after.Y && before.Facing == after.Facing {
		return
	}
	mask := nativeObsGroundZoneEligibility | nativeObsGroundFertility
	if before != nil {
		s.markFootprint(before.Kind, before.Facing, before.X, before.Y, mask)
	}
	if after != nil {
		s.markFootprint(after.Kind, after.Facing, after.X, after.Y, mask)
	}
}

func (s *cellGroundSource) Refresh(_ modapi.FamilyMask) {
	if s.plane == nil {
		return
	}
	m := s.at.M
	w, h := s.w, s.h

	if topo := s.topoNow(); topo != s.topo {
		s.topo = topo
		terr := game.S1MapTerr(m)
		walk := game.S1ColonistGrid(s.at.G)
		mask := nativeObsGroundTerrain | nativeObsGroundZoneEligibility | nativeObsGroundFertility
		for i := range s.plane {
			x, y := i%w, i/w
			t := terr.Cells[i]
			wk := walk.Walkable(x, y)
			wasWk := s.plane[i].flags&cellFlagWalkable != 0
			if t != s.plane[i].terr || wk != wasWk {
				s.plane[i].terr = t
				if wk {
					s.plane[i].flags |= cellFlagWalkable
				} else {
					s.plane[i].flags &^= cellFlagWalkable
				}
				s.markCell(x, y, mask)
			}
		}
	}

	if fk := s.fogNow(); fk != s.fog {
		s.fog = fk
		fog := game.S1MapFog(m)
		mask := nativeObsGroundTerrain | nativeObsGroundOccupancy | nativeObsGroundZoneEligibility
		for i := range s.plane {
			x, y := i%w, i/w
			fg := fogAt(fog, w, h, x, y)
			wasFg := s.plane[i].flags&cellFlagFogged != 0
			if fg != wasFg {
				if fg {
					s.plane[i].flags |= cellFlagFogged
				} else {
					s.plane[i].flags &^= cellFlagFogged
				}
				s.markCell(x, y, mask)
			}
		}
	}

	if hk := s.homeNow(); hk != s.home {
		s.home = hk
		homeArea := game.S1MapHomeArea(m)
		for i := range s.plane {
			ih := homeIn(homeArea, i)
			wasIh := s.plane[i].flags&cellFlagInHome != 0
			if ih != wasIh {
				if ih {
					s.plane[i].flags |= cellFlagInHome
				} else {
					s.plane[i].flags &^= cellFlagInHome
				}
				s.markCell(i%w, i/w, nativeObsGroundArea)
			}
		}
	}

	if zk := s.zoneNow(); zk != s.zones {
		s.zones = zk
		zs := zk.src
		zmeta := cellZoneMeta(zs)
		for i := range s.plane {
			x, y := i%w, i/w
			zid, _ := zs.At(x, y)
			zm := zmeta[zid]
			wasHydro := s.plane[i].flags&cellFlagHydroCrop != 0
			if zid != s.plane[i].zoneID || zm.kind != s.plane[i].zoneKind {
				s.plane[i].zoneID = zid
				s.plane[i].zoneKind = zm.kind
				if zm.hydro {
					s.plane[i].flags |= cellFlagHydroCrop
				} else {
					s.plane[i].flags &^= cellFlagHydroCrop
				}
				mask := nativeObsGroundArea | nativeObsGroundZoneEligibility
				if wasHydro != zm.hydro {
					if basin, _ := game.S1BasinAt(s.at.G, x, y); basin {
						mask |= nativeObsGroundFertility
					}
				}
				s.markCell(x, y, mask)
			} else if zm.hydro != wasHydro {
				if zm.hydro {
					s.plane[i].flags |= cellFlagHydroCrop
				} else {
					s.plane[i].flags &^= cellFlagHydroCrop
				}
				if basin, _ := game.S1BasinAt(s.at.G, x, y); basin {
					s.markCell(x, y, nativeObsGroundFertility)
				}
			}
		}
	}

	if s.followed&nativeObsGroundFertility != 0 {
		if season := cellOutdoorSowSeason(s.at.G, m); season != s.outdoorSeason {
			s.outdoorSeason = season
			s.log.Lose(nativeObsGroundFertility)
		}
	}
}
