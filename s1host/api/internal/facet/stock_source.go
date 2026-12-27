// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"cmp"
	"reflect"
	"slices"

	"rimworld-go/api/internal/haulread"
	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/store"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/reservation"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/component"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/grid"
	"rimworld-go/pkg/modapi"
)

// The three facets that have a row per stack.
const (
	stockItems  = iota // visible ones
	stockSource        // all of them, as production sees them
	stockMap           // all of them, as storage sees them
	stockFacets
)

var stockIDs = [stockFacets]modapi.FacetID{modapi.ObservationFacetItems, modapi.ObservationFacetStockSource, modapi.ObservationFacetMapStock}

// Stock is facets 3, 74 and 82.
func Stock() observe.Group {
	return observe.Group{Facets: stockIDs[:], Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		s := &stock{at: at, logs: logs}
		out := make([]observe.Source, stockFacets)
		for i := range out {
			s.all[i] = modapi.ObservationFamilyMask(stockIDs[i])
			out[i] = &stockView{s, i}
		}
		return out
	}}
}

// stockView is one of the facets of a stock.
type stockView struct {
	*stock
	which int
}

func (v *stockView) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: v.all[v.which], Delta: v.all[v.which], Rows: &stockRows{at: v.at, which: v.which}}
}

func (v *stockView) Follow(families modapi.FamilyMask) { v.follow(v.which, families) }
func (v *stockView) Refresh(modapi.FamilyMask)         { v.refresh(false) }
func (v *stockView) Announce()                         { v.refresh(true) }

// stockRows reads the stacks of the map in ascending order.
type stockRows struct {
	at    observe.Site
	which int
	ids   []entity.EntityID
	home  []uint8 // the reach plane, once a row asked for it
}

func (r *stockRows) Next(after uint64) (uint64, bool) {
	if r.ids == nil {
		if r.ids = game.S1MapItemIDs(r.at.M); !slices.IsSorted(r.ids) {
			r.ids = slices.Sorted(slices.Values(r.ids))
		}
	}
	i, found := slices.BinarySearch(r.ids, entity.EntityID(after))
	if found {
		i++
	}
	if i == len(r.ids) {
		return 0, false
	}
	return uint64(r.ids[i]), true
}

func (r *stockRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask { return asked }

func (r *stockRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	switch r.which {
	case stockItems:
		return observationItemFields(r.at.G, r.at.M, id, families)
	case stockSource:
		return observationWorkFoodFieldsStockSource(r.at.G, r.at.M, modapi.ObservationFacetStockSource, id, families)
	}
	if r.home == nil && families&nativeObsMapStockAccess != 0 {
		r.home = miningHomeBFS(r.at.G).Reachable
	}
	return observationMapStockFields(r.at.G, r.at.M, id, families, r.home)
}

// stock notices the changes of all stacks of a map. What a stack holds itself
// is compared at its write. What hangs on something else (its cell, claims,
// fog, zones, the way home) is kept per stack as last told, in links, and
// compared again when that something moved or the stack was written.
type stock struct {
	at       observe.Site
	logs     []*observe.Log
	all      [stockFacets]modapi.FamilyMask
	followed [stockFacets]modapi.FamilyMask

	stop           []func()
	rows           *component.Store[stockRow] // nil while nobody follows
	writes         uint64
	dirty          []entity.EntityID
	cells          [][2]int
	bodies         []entity.EntityID
	urgent         []entity.EntityID
	zones, fog     uint64
	claims         uint64
	home           homeSpot
	told, compared homeKey
	reach          []uint8      // the plane from home at compared
	protos         [2]zone.Zone // the defaults of a new stockpile and dump
}

type stockRow struct {
	links stockLinks
	// written orders the stacks to compare again; fresh: its whole row was just
	// told.
	written           uint64
	dirty, fresh      bool
	visible, counted  bool
	body, bodyIsKnown bool
}

// stockLinks are the values of a row that change without a write of the stack.
type stockLinks struct {
	zone                              uint64
	piece, slot                       uint8
	stored, stockDefault, dumpDefault bool
	free, held                        int
	fogged, homeReach                 bool
	originKnown, resident             bool
}

// homeKey is what the reach plane from home is worked out from.
type homeKey struct {
	grid              *grid.Grid
	walkable, structs uint64
	x, y              int
}

func (s *stock) homeNow() homeKey {
	g := game.S1MapGrid(s.at.M)
	x, y := s.home.at(s.at)
	return homeKey{g, g.Version(), game.S1MapStructVer(s.at.M), x, y}
}

// homeSpot keeps the home of a map, the bed of the first resident who has one,
// until a building, the roster or the landing spot changes.
type homeSpot struct {
	known        bool
	buildings    uint64
	pawns        []entity.EntityID
	landX, landY int
	x, y         int
}

func (h *homeSpot) at(s observe.Site) (x, y int) {
	ver, pawns := game.S1MapBldgs(s.M).Ver(), game.S1MapPawnIDs(s.M)
	lx, ly := game.S1LandingSpot(s.G)
	if !h.known || h.buildings != ver || h.landX != lx || h.landY != ly || !slices.Equal(h.pawns, pawns) {
		h.known, h.buildings, h.landX, h.landY = true, ver, lx, ly
		h.pawns = append(h.pawns[:0], pawns...)
		h.x, h.y = game.S1Home(s.G)
	}
	return h.x, h.y
}

func (s *stock) follow(which int, families modapi.FamilyMask) {
	s.followed[which] = families
	if s.followed == ([stockFacets]modapi.FamilyMask{}) {
		for _, stop := range s.stop {
			stop()
		}
		*s = stock{at: s.at, logs: s.logs, all: s.all}
		return
	}
	if s.rows != nil {
		return
	}
	s.rows = component.NewStore[stockRow]()
	s.stop = []func(){s.at.Stacks.Listen(false, s.write), s.at.Jobs.Listen(false, s.job)}
	_, s.protos[0] = game.S1StockpileProto(0)
	_, s.protos[1] = game.S1StockpileProto(game.StockpileVariantDump)
	s.zones, s.fog = game.S1MapZones(s.at.M).Ver(), game.S1FogStateVer(game.S1MapFog(s.at.M))
	s.claims = game.S1MapReserve(s.at.M).Ver()
	s.urgent = slices.Clone(s.urgentNow())
	home := s.homeNow()
	s.told, s.compared = home, home
	s.reach = miningHomeBFS(s.at.G).Reachable
	stacks := game.S1MapStacks(s.at.M)
	for _, id := range game.S1MapItemIDs(s.at.M) {
		if st := stacks.Ref(id); st != nil {
			row := stockRow{visible: observationItemVisible(s.at.M, st), counted: st.Qty > 0}
			row.links = s.read(id, st, stockLinks{}, s.reach)
			s.setBody(id, st, &row)
			s.rows.Set(id, row)
		}
	}
}

func (s *stock) urgentNow() []entity.EntityID {
	return game.S1HaulStateStore(game.S1MapHaul(s.at.M)).Urgent.IDs()
}

func (s *stock) mark(which int, id entity.EntityID, families modapi.FamilyMask) {
	if families &= s.followed[which]; families != 0 {
		s.logs[which].Mark(uint64(id), families)
	}
}

func (s *stock) setBody(id entity.EntityID, st *item.Stack, row *stockRow) {
	row.body = game.S1IsBody(st.Kind) && st.Of != 0
	if row.body && !row.bodyIsKnown {
		row.bodyIsKnown = true
		s.bodies = append(s.bodies, id)
	}
}

// member tells that a row came or went and reports whether that was so.
func (s *stock) member(which int, id entity.EntityID, was, is bool) bool {
	switch {
	case was && !is:
		if s.followed[which] != 0 {
			s.logs[which].Remove(uint64(id), s.followed[which])
		}
	case is && !was:
		s.mark(which, id, s.all[which])
	}
	return was != is
}

func (s *stock) write(id entity.EntityID, before, after *item.Stack) {
	row, _ := s.rows.Get(id)
	s.moved(before, after)
	if after == nil {
		s.member(stockItems, id, row.visible, false)
		s.member(stockSource, id, row.counted, false)
		s.member(stockMap, id, row.counted, false)
		s.rows.Delete(id)
		return
	}
	row.fresh = row.fresh || before == nil
	s.setBody(id, after, &row)
	visible, counted := observationItemVisible(s.at.M, after), after.Qty > 0
	if !s.member(stockItems, id, row.visible, visible) && visible {
		s.mark(stockItems, id, itemChange(before, after))
	}
	if !s.member(stockSource, id, row.counted, counted) && counted {
		s.mark(stockSource, id, sourceChange(before, after))
	}
	if !s.member(stockMap, id, row.counted, counted) && counted {
		s.mark(stockMap, id, mapStockChange(before, after))
	}
	row.visible, row.counted = visible, counted
	s.touch(id, &row)
	s.rows.Set(id, row)
}

// touch puts a row on the list to compare, behind all others.
func (s *stock) touch(id entity.EntityID, row *stockRow) {
	s.writes++
	row.written = s.writes
	if !row.dirty {
		row.dirty = true
		s.dirty = append(s.dirty, id)
	}
}

func (s *stock) recheck(id entity.EntityID) {
	if row, ok := s.rows.Get(id); ok && !row.dirty {
		s.touch(id, &row)
		s.rows.Set(id, row)
	}
}

// moved notes the cells whose stacks lie in another order now.
func (s *stock) moved(before, after *item.Stack) {
	was, is := before != nil && before.Carrier == 0, after != nil && after.Carrier == 0
	if was && is && before.X == after.X && before.Y == after.Y {
		return
	}
	if was {
		s.cells = append(s.cells, [2]int{before.X, before.Y})
	}
	if is {
		s.cells = append(s.cells, [2]int{after.X, after.Y})
	}
}

func itemChange(old, now *item.Stack) (m modapi.FamilyMask) {
	if old.Kind != now.Kind {
		m |= nativeObsItemIdentity | nativeObsItemWeaponStats
		if old.Kind.Nutrition() != now.Kind.Nutrition() {
			m |= nativeObsItemFood
		}
	}
	if old.X != now.X || old.Y != now.Y || old.Carrier != now.Carrier {
		m |= nativeObsItemPosition
	}
	if old.Qty != now.Qty {
		m |= nativeObsItemQuantity
	}
	if marksDiffer(old, now) {
		m |= nativeObsItemDesignation
	}
	if old.Kind != now.Kind || old.Of != now.Of || old.DiedAt != now.DiedAt {
		m |= nativeObsFacilityItemCorpse
	}
	if nativeObservationItemDecay(*old) != nativeObservationItemDecay(*now) {
		m |= nativeObsItemDecay
	}
	if nativeObservationItemCondition(*old) != nativeObservationItemCondition(*now) {
		m |= nativeObsItemCondition
	}
	return m
}

func sourceChange(old, now *item.Stack) (m modapi.FamilyMask) {
	if old.Kind != now.Kind || old.StuffOfStack() != now.StuffOfStack() {
		m |= nativeObsStockSourceIdentity
	}
	if old.X != now.X || old.Y != now.Y || old.Carrier != now.Carrier {
		m |= nativeObsStockSourcePosition
	}
	if old.Qty != now.Qty {
		m |= nativeObsStockSourceQuantity
	}
	if marksDiffer(old, now) {
		m |= nativeObsStockSourceDesignation
	}
	if old.Rotten() != now.Rotten() {
		m |= nativeObsStockSourceDecay
	}
	return m
}

func mapStockChange(old, now *item.Stack) (m modapi.FamilyMask) {
	if old.Kind != now.Kind {
		m |= nativeObsMapStockIdentity
	}
	if old.X != now.X || old.Y != now.Y || old.Carrier != now.Carrier {
		m |= nativeObsMapStockPosition
	}
	if old.Qty != now.Qty || (old.Carrier == 0) != (now.Carrier == 0) {
		m |= nativeObsMapStockQuantity
	}
	if nativeObservationStockClassification(*old) != nativeObservationStockClassification(*now) {
		m |= nativeObsMapStockClassification
	}
	if marksDiffer(old, now) {
		m |= nativeObsMapStockDesignation
	}
	if game.S1LeftFound(old) != game.S1LeftFound(now) {
		m |= nativeObsMapStockStorage
	}
	return m
}

func marksDiffer(a, b *item.Stack) bool {
	return a.Forbidden != b.Forbidden || a.Unclaimed != b.Unclaimed || a.HaulMarked != b.HaulMarked
}

// job looks at the stacks of a haul into storage: they count as held.
func (s *stock) job(id entity.EntityID, before, after *job.Record) {
	was, is := nativeStorageHaulJob(before), nativeStorageHaulJob(after)
	if !was && !is || was && is && before.Target == after.Target && before.Carry == after.Carry && slices.Equal(before.Pickups, after.Pickups) {
		return
	}
	for _, r := range [2]*job.Record{before, after} {
		if r != nil && r.Carry != 0 {
			s.recheck(r.Carry)
		}
	}
	for _, target := range reservation.S1TableOwnedEnt(game.S1MapReserve(s.at.M))[id] {
		s.recheck(target)
	}
}

// read works out the links of a stack. reach is the plane from home, nil where
// it is not known now; the last answer then stays.
func (s *stock) read(id entity.EntityID, st *item.Stack, last stockLinks, reach []uint8) stockLinks {
	g, m := s.at.G, s.at.M
	out := stockLinks{homeReach: last.homeReach, fogged: !observationItemVisible(m, st)}
	if st.Carrier == 0 {
		out.zone, out.stored = nativeStackStorageZone(g, *st)
		if _, ok := store.ProfileKind(zone.ProfileAt(game.S1MapZones(m), st.X, st.Y)); ok {
			out.piece, out.slot = game.S1HaulStateStore(game.S1MapHaul(m)).Buildings.Slot(game.S1MapZones(m), (*game.S1NewHaulHostG(g)), id, *st)
		}
	}
	out.stockDefault, out.dumpDefault = s.protos[0].AllowsStack(*st), s.protos[1].AllowsStack(*st)
	out.free = game.S1MapReserve(m).Free(id, st.Qty)
	out.held = stockHaulHeld(m, id, *st)
	if reach != nil {
		grid := game.S1MapGrid(m)
		out.homeReach = st.Carrier == 0 && haulread.ReachableCell(grid.Width(), grid.Height(), st.X, st.Y, reach)
	}
	if game.S1IsBody(st.Kind) && st.Of != 0 {
		out.originKnown, out.resident = nativeCorpseOrigin(g, m, st.Of)
	}
	return out
}

func stockHaulHeld(m *game.S1MapState, id entity.EntityID, st item.Stack) int {
	res := game.S1MapReserve(m)
	if res == nil {
		return 0
	}
	if st.Carrier != 0 {
		r, known := game.S1MapJobs(m).Get(st.Carrier)
		if known && nativeStorageHaulJob(&r) && r.Carry == id {
			return st.Qty
		}
		return 0
	}
	if _, whole := reservation.S1TableEntityOwner(res)[id]; whole {
		return 0
	}
	n := 0
	for _, p := range reservation.S1TableCounts(res)[id] {
		count := reservation.S1PartN(&p)
		if count <= 0 {
			continue
		}
		r, ok := game.S1MapJobs(m).Get(reservation.S1PartOwner(&p))
		if !ok || !nativeStorageHaulJob(&r) {
			continue
		}
		matched := r.Target == id
		for i := 0; !matched && i+1 < len(r.Pickups); i += 2 {
			matched = r.Pickups[i] == id
		}
		if matched {
			n += count
		}
	}
	return n
}

// refresh compares what hangs on more than the stack. At the end of a tick,
// atTick, a changed way home is only announced: finding the rows floods the map.
func (s *stock) refresh(atTick bool) {
	if s.rows == nil {
		return
	}
	m := s.at.M
	if v := game.S1FogStateVer(game.S1MapFog(m)); v != s.fog {
		s.fog = v
		s.recheckAll()
	}
	if v := game.S1MapZones(m).Ver(); v != s.zones {
		s.zones = v
		s.recheckAll()
	}
	if reserve := game.S1MapReserve(m); reserve.Ver() != s.claims {
		if reserve.ChangedSince(s.claims, func(target entity.EntityID, _, _ int) bool { s.recheck(target); return false }) {
			s.recheckAll()
		}
		s.claims = reserve.Ver()
	}
	if now := s.urgentNow(); !slices.Equal(now, s.urgent) {
		for _, pair := range [2][2][]entity.EntityID{{s.urgent, now}, {now, s.urgent}} {
			for _, id := range pair[0] {
				if _, both := slices.BinarySearch(pair[1], id); !both {
					if row, ok := s.rows.Get(id); ok && row.visible {
						s.mark(stockItems, id, nativeObsItemDesignation)
					}
				}
			}
		}
		s.urgent = append(s.urgent[:0], now...)
	}
	for _, c := range s.cells {
		for _, id := range (*game.S1NewHaulHostG(s.at.G)).LooseAt(c[0], c[1]) {
			s.recheck(id)
		}
	}
	s.cells = s.cells[:0]
	s.bodies = slices.DeleteFunc(s.bodies, func(id entity.EntityID) bool {
		row, ok := s.rows.Get(id)
		if !ok {
			return true
		}
		if !row.body {
			row.bodyIsKnown = false
			s.rows.Set(id, row)
			return true
		}
		if st := game.S1MapStacks(m).Ref(id); st != nil {
			if known, resident := nativeCorpseOrigin(s.at.G, m, st.Of); known != row.links.originKnown || resident != row.links.resident {
				s.recheck(id)
			}
		}
		return false
	})

	home := s.homeNow()
	if atTick && home != s.told && s.followed[stockMap]&nativeObsMapStockAccess != 0 {
		s.logs[stockMap].Announce(nativeObsMapStockAccess)
		s.told = home
	}
	if home == s.compared {
		s.compareDirty(s.reach)
		return
	}
	if atTick {
		s.compareDirty(nil)
		return
	}
	s.reach = miningHomeBFS(s.at.G).Reachable
	s.compareDirty(s.reach)
	s.compareHome(home == s.told)
	s.told, s.compared = home, home
}

func (s *stock) recheckAll() {
	for _, id := range game.S1MapItemIDs(s.at.M) {
		s.recheck(id)
	}
}

func (s *stock) compareDirty(reach []uint8) {
	if len(s.dirty) == 0 {
		return
	}
	order := func(id entity.EntityID) uint64 {
		row, _ := s.rows.Get(id)
		return row.written
	}
	slices.SortFunc(s.dirty, func(a, b entity.EntityID) int { return cmp.Compare(order(a), order(b)) })
	stacks := game.S1MapStacks(s.at.M)
	for _, id := range s.dirty {
		row, ok := s.rows.Get(id)
		st := stacks.Ref(id)
		if !ok || !row.dirty || st == nil {
			continue // gone, or listed twice
		}
		was, now := row.links, s.read(id, st, row.links, reach)
		visible := !now.fogged
		appeared := s.member(stockItems, id, row.visible, visible)
		if !row.fresh {
			s.compare(id, st, was, now, visible && !appeared, row.counted)
		}
		row.links, row.visible, row.dirty, row.fresh = now, visible, false, false
		s.rows.Set(id, row)
	}
	s.dirty = s.dirty[:0]
}

// compare marks the families whose linked values differ.
func (s *stock) compare(id entity.EntityID, st *item.Stack, was, now stockLinks, visible, counted bool) {
	storage := was.zone != now.zone || was.piece != now.piece || was.slot != now.slot || was.stored != now.stored
	if visible {
		var m modapi.FamilyMask
		if storage || was.stockDefault != now.stockDefault || was.dumpDefault != now.dumpDefault {
			m |= nativeObsFacilityItemStorage
		}
		if was.free != now.free {
			m |= nativeObsItemQuantity
		}
		if was.originKnown != now.originKnown || was.resident != now.resident {
			m |= nativeObsFacilityItemCorpse
		}
		s.mark(stockItems, id, m)
	}
	if !counted {
		return
	}
	var source, stock modapi.FamilyMask
	if storage {
		source |= nativeObsFacilityStockSourceStorage
	}
	if was.stored != now.stored {
		stock |= nativeObsMapStockStorage
	}
	if was.free != now.free {
		source |= nativeObsStockSourceQuantity
		if st.Carrier == 0 {
			stock |= nativeObsMapStockQuantity
		}
	}
	if was.held != now.held {
		source |= nativeObsStockSourceQuantity
	}
	if was.fogged != now.fogged {
		source |= nativeObsStockSourcePosition
		stock |= nativeObsMapStockPosition
	}
	if was.homeReach != now.homeReach {
		stock |= nativeObsMapStockAccess
	}
	s.mark(stockSource, id, source)
	s.mark(stockMap, id, stock)
}

// compareHome looks at every stack after the way from home changed.
func (s *stock) compareHome(announced bool) {
	grid := game.S1MapGrid(s.at.M)
	for _, id := range game.S1MapItemIDs(s.at.M) {
		row, ok := s.rows.Get(id)
		st := game.S1MapStacks(s.at.M).Ref(id)
		if !ok || st == nil {
			continue
		}
		now := st.Carrier == 0 && haulread.ReachableCell(grid.Width(), grid.Height(), st.X, st.Y, s.reach)
		if now == row.links.homeReach {
			continue
		}
		row.links.homeReach = now
		s.rows.Set(id, row)
		if m := s.followed[stockMap] & nativeObsMapStockAccess; m != 0 && row.counted {
			if announced {
				s.logs[stockMap].MarkAnnounced(uint64(id), m)
			} else {
				s.logs[stockMap].Mark(uint64(id), m)
			}
		}
	}
}

// Material is facet 98: one row with the free stock and the wants of frames.
func Material() observe.Group {
	return observe.Group{Facets: []modapi.FacetID{modapi.ObservationFacetMaterialFacts}, Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		return []observe.Source{&material{at: at, log: logs[0]}}
	}}
}

// material compares its values at the read: the shares under way to a frame
// have no version of their own.
type material struct {
	at    observe.Site
	log   *observe.Log
	last  map[string]any
	empty bool
}

const materialRow uint64 = 1

func (m *material) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	delta := nativeObsFacilityFrameDemand | nativeObsFacilityFrameMaterial
	return observe.Scope{Full: delta | nativeObsFacilityMaterialStock, Delta: delta, Rows: materialRows{m.at}}
}

func (m *material) Follow(families modapi.FamilyMask) {
	m.last, m.empty = nil, false
	if families != 0 {
		m.last, _ = observationFacilityMaterialFields(m.at.G, m.at.M, families)
		m.empty = len(game.S1MapFrameIDs(m.at.M)) == 0
	}
}

func (m *material) Refresh(families modapi.FamilyMask) {
	empty := len(game.S1MapFrameIDs(m.at.M)) == 0
	if empty && m.empty {
		return
	}
	now, _ := observationFacilityMaterialFields(m.at.G, m.at.M, families)
	var changed modapi.FamilyMask
	for path, v := range now {
		if !reflect.DeepEqual(v, m.last[path]) {
			changed |= nativeObservationFamily(modapi.ObservationFacetMaterialFacts, path)
			m.last[path] = v
		}
	}
	m.empty = empty
	m.log.Mark(materialRow, changed)
}

type materialRows struct{ at observe.Site }

func (materialRows) Next(after uint64) (uint64, bool) { return materialRow, after < materialRow }

func (materialRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask { return asked }

func (r materialRows) Read(_ uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationFacilityMaterialFields(r.at.G, r.at.M, families)
}
