// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"fmt"
	"maps"
	"slices"

	"github.com/zeebo/xxh3"

	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/orders"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/component"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/region"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// The three facets that have a row per plant.
const (
	plantForage  = iota // wild food, and one row with the food reserve
	plantVisible        // all in sight
	plantWood           // those in sight that give wood
	plantFacets
)

var (
	plantIDs = [plantFacets]modapi.FacetID{modapi.ObservationFacetFoodForage, modapi.ObservationFacetVisiblePlants, modapi.ObservationFacetWoodCut}
	// plantFamilies are those of a plant's row.
	plantFamilies = [plantFacets]modapi.FamilyMask{nativeObsForageMask | nativeObsForageAccess, nativeObsVisiblePlantMask | nativeObsVisiblePlantZone, nativeObsWoodMask}
)

// The selections that a plant enters and leaves while it stays in its facet.
const (
	pickCrops     = iota // of plantVisible: crops, and trees around the home
	pickForage           // of plantForage: around the home, and marked ones
	pickMaterial         // of plantWood: what can be felled for wood
	pickLocalWood        // of plantWood: of that, around the landing spot
	plantPicks
	pickNone = -1
)

var pickFacet = [plantPicks]int{plantVisible, plantForage, plantWood, plantWood}

// plantGroups are facets 18, 77 and 99: forage, visible plants and wood.
func plantGroups() []observe.Group {
	return []observe.Group{{Facets: plantIDs[:], Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
		s := &plants{at: at, logs: logs}
		for i := range s.picks {
			s.picks[i].log = logs[pickFacet[i]].Selection()
		}
		out := make([]observe.Source, plantFacets)
		for i := range out {
			out[i] = &plantView{s, i}
		}
		return out
	}}}
}

// plantView is one of the facets of the plants.
type plantView struct {
	*plants
	which int
}

func (v *plantView) Follow(families modapi.FamilyMask)  { v.follow(v.which, families) }
func (v *plantView) Refresh(families modapi.FamilyMask) { v.refresh(v.which, families) }

// Announce finds everything but the ways to the forage, which need floods.
func (v *plantView) Announce() {
	v.sync()
	if v.followed[plantForage]&nativeObsForageAccess != 0 {
		v.access.announce(v.plants)
	}
}

func (v *plantView) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	all := plantFamilies[v.which]
	if len(selector) == 0 {
		if v.which == plantForage {
			all |= nativeObsForageReserve
		}
		return observe.Scope{Full: all, Delta: all, Rows: &plantRows{plants: v.plants, which: v.which, pick: pickNone, asked: asked}}
	}
	switch v.which {
	case plantForage:
		if radius, ok := modapi.DecodeObservationForageLocalMarkedSelector(selector); ok {
			return v.picked(pickForage, radius)
		}
	case plantVisible:
		if nativeCultivationSelected(plantIDs[v.which], selector) {
			return v.picked(pickCrops, 0)
		}
		if ids, ok := modapi.DecodeObservationHarvestPlantSelector(selector); ok {
			return observe.Scope{Full: all, Delta: all, Rows: chosenPlants{&plantRows{plants: v.plants, which: v.which, pick: pickNone, ids: ids}}}
		}
	case plantWood:
		if len(selector) == 1 && selector[0] == 1 {
			return v.picked(pickMaterial, 0)
		}
		if radius, ok := nativeLocalWoodRadius(selector); ok {
			return v.picked(pickLocalWood, radius)
		}
		if selector[0] == 2 {
			if cells := decodeNativeFacilityGround(v.at.M, selector[1:]); cells != nil {
				rows := v.woodOn(cells.ids)
				return observe.Scope{Full: all, Rows: rows, Binds: []observe.Bind{{Families: all, Value: rows.values()}}}
			}
		}
	}
	return observe.Scope{}
}

// plants notices the changes of the plants of a map. Whatever was written or
// moved, a plant's row before is compared with its row now.
type plants struct {
	at       observe.Site
	logs     []*observe.Log
	followed [plantFacets]modapi.FamilyMask
	picks    [plantPicks]plantPick

	stop               []func()
	rows               *component.Store[plantRow] // nil while nobody follows
	fog, zones, claims uint64
	home               homeSpot
	access             forageAccess
	reserve            behavior.FoodReserve
}

// plantRow is what a plant's rows hang on besides the plant itself.
type plantRow struct {
	in    [plantFacets]bool
	picks [plantPicks]bool
	zone  uint16
	claim entity.EntityID
}

// plantPick is a selection that somebody asked for. As in the old core there is
// one of each kind: another radius or home makes it another selection.
type plantPick struct {
	log          *observe.Log
	on           bool
	x, y, radius int
	bound        uint64
}

func (s *plants) anchor(pick int) (x, y int) {
	switch pick {
	case pickCrops, pickForage:
		return s.home.at(s.at)
	case pickLocalWood:
		return game.S1LandingSpot(s.at.G)
	}
	return 0, 0
}

func (s *plants) picked(pick, radius int) observe.Scope {
	x, y := s.anchor(pick)
	if p := &s.picks[pick]; !p.on || p.radius != radius || p.x != x || p.y != y {
		s.bind(pick, x, y, radius)
	}
	which := pickFacet[pick]
	all := plantFamilies[which]
	return observe.Scope{Full: all, Delta: all, Log: s.picks[pick].log, Binds: []observe.Bind{{Families: all, Value: fmt.Sprint(s.picks[pick].bound)}},
		Rows: &plantRows{plants: s, which: which, pick: pick}}
}

// bind makes the plants around x, y the members of a selection. Its readers
// start over.
func (s *plants) bind(pick, x, y, radius int) {
	p := &s.picks[pick]
	moved := p.on && (p.x != x || p.y != y)
	p.on, p.x, p.y, p.radius = true, x, y, radius
	p.bound++
	if s.rows != nil {
		for _, id := range game.S1MapPlantIDs(s.at.M) {
			if row, ok := s.rows.Get(id); ok {
				row.picks[pick] = s.has(pick, game.S1MapPlants(s.at.M).Ref(id), &row)
				s.rows.Set(id, row)
			}
		}
	}
	if moved {
		p.log.Announce(plantFamilies[pickFacet[pick]])
	}
}

// has reports that a plant with this row belongs to a selection.
func (s *plants) has(pick int, p *plant.Plant, row *plantRow) bool {
	at := &s.picks[pick]
	if !at.on || !row.in[pickFacet[pick]] {
		return false
	}
	dx, dy := max(p.X-at.x, at.x-p.X), max(p.Y-at.y, at.y-p.Y)
	switch pick {
	case pickCrops:
		return nativeCultivationCrop(s.at.M, *p) || nativeCultivationLocalWood(*p, at.x, at.y)
	case pickForage:
		return p.Designated || max(dx, dy) <= at.radius
	case pickMaterial:
		return nativeMaterialWood(*p)
	default:
		return nativeMaterialWood(*p) && (p.Cut || p.Zone || dx+dy <= at.radius)
	}
}

// look works out the row of a plant as it is now.
func (s *plants) look(id entity.EntityID, p *plant.Plant) (row plantRow) {
	m := s.at.M
	if p == nil || !observationPlantVisible(m, p) {
		return plantRow{}
	}
	row.zone = observationGrowZoneID(m, p.X, p.Y)
	row.in[plantVisible] = true
	row.in[plantForage] = observationForageEligible(m, p, true, row.zone)
	if row.in[plantWood] = isWoodCensusPlant(*p); row.in[plantWood] {
		row.claim, _ = game.S1MapReserve(m).EntityOwner(id)
	}
	for i := range row.picks {
		row.picks[i] = s.has(i, p, &row)
	}
	return row
}

func (s *plants) follow(which int, families modapi.FamilyMask) {
	was := s.followed[plantForage]
	s.followed[which] = families
	if s.followed == ([plantFacets]modapi.FamilyMask{}) {
		for _, stop := range s.stop {
			stop()
		}
		*s = plants{at: s.at, logs: s.logs, picks: s.picks}
		return
	}
	if s.rows == nil {
		s.rows = component.NewStore[plantRow]()
		s.stop = []func(){s.at.Plants.Listen(false, s.write)}
		s.fog, s.zones = game.S1FogStateVer(game.S1MapFog(s.at.M)), game.S1MapZones(s.at.M).Ver()
		s.claims = game.S1MapReserve(s.at.M).Ver()
		for _, id := range game.S1MapPlantIDs(s.at.M) {
			s.rows.Set(id, s.look(id, game.S1MapPlants(s.at.M).Ref(id)))
		}
	}
	now := s.followed[plantForage]
	if now&nativeObsForageReserve != 0 && was&nativeObsForageReserve == 0 {
		s.reserve = BehaviorFoodReserve(s.at.G)
	}
	switch is := now&nativeObsForageAccess != 0; {
	case !is:
		s.access = forageAccess{}
	case was&nativeObsForageAccess == 0:
		s.access = forageAccess{known: make(map[entity.EntityID]nativeWorkFoodForageAccess)}
		s.access.refresh(s)
	}
}

// samePlant is true for what most writes are, a step of growth that no row shows.
func samePlant(a, b *plant.Plant) bool {
	return a.Species == b.Species && a.X == b.X && a.Y == b.Y && a.Zone == b.Zone && a.Cut == b.Cut && a.Designated == b.Designated &&
		(a.Blight > 0) == (b.Blight > 0) && (a.Growth == b.Growth || a.Percent() == b.Percent() && a.Ripe() == b.Ripe())
}

func (s *plants) write(id entity.EntityID, before, after *plant.Plant) {
	if before != nil && after != nil && samePlant(before, after) {
		return
	}
	s.compare(id, before, after)
}

// compare tells what differs between the row last told of a plant, when it was
// before, and its row now. A nil after is a plant that is gone.
func (s *plants) compare(id entity.EntityID, before, after *plant.Plant) {
	was, _ := s.rows.Get(id)
	now := s.look(id, after)
	if after == nil {
		s.rows.Delete(id)
	} else if was != now || before == nil {
		s.rows.Set(id, now)
	}
	for which := range plantIDs {
		var changed modapi.FamilyMask
		if was.in[which] && now.in[which] && before != nil {
			changed = plantChange(which, before, after)
			switch {
			case which == plantVisible && was.zone != now.zone:
				changed |= nativeObsVisiblePlantZone
			case which == plantWood && was.claim != now.claim:
				changed |= nativeObsWoodDesignation
			}
		}
		s.tell(s.logs[which], which, id, was.in[which], now.in[which], changed)
		for pick, of := range pickFacet {
			if of == which {
				s.tell(s.picks[pick].log, which, id, was.picks[pick], now.picks[pick], changed)
			}
		}
	}
	s.access.moved(id, was.in[plantForage], now.in[plantForage], before != nil && after != nil && (before.X != after.X || before.Y != after.Y))
}

func (s *plants) tell(log *observe.Log, which int, id entity.EntityID, was, is bool, changed modapi.FamilyMask) {
	switch {
	case was && !is:
		log.Remove(uint64(id), plantFamilies[which]&s.followed[which])
	case is && !was:
		log.Mark(uint64(id), plantFamilies[which]&s.followed[which])
	case is:
		log.Mark(uint64(id), changed&s.followed[which])
	}
}

// plantChange is the families of a facet in which two states of a plant differ.
func plantChange(which int, old, now *plant.Plant) (m modapi.FamilyMask) {
	kind, moved := old.Species != now.Species, old.X != now.X || old.Y != now.Y
	set := func(differ bool, family modapi.FamilyMask) {
		if differ {
			m |= family
		}
	}
	switch which {
	case plantForage:
		set(kind, nativeObsForageIdentity)
		set(moved, nativeObsForagePosition|nativeObsForageAccess)
		set(old.HarvestableNow() != now.HarvestableNow() || old.Designated != now.Designated, nativeObsForageGrowth)
	case plantVisible:
		set(kind, nativeObsVisiblePlantIdentity)
		set(moved, nativeObsVisiblePlantPosition)
		set(old.Harvestable() != now.Harvestable(), nativeObsVisiblePlantGrowth)
		set(old.Designated != now.Designated || old.Cut != now.Cut, nativeObsVisiblePlantDesignation)
		set((old.Blight > 0) != (now.Blight > 0), nativeObsVisiblePlantDisease)
		set(old.Zone != now.Zone, nativeObsVisiblePlantZone)
	case plantWood:
		set(kind, nativeObsWoodIdentity)
		set(moved, nativeObsWoodPosition)
		set(old.Ripe() != now.Ripe() || orders.Choppable(*old) != orders.Choppable(*now), nativeObsWoodGrowth)
		set(old.Cut != now.Cut, nativeObsWoodDesignation)
		set(old.WoodYield() != now.WoodYield() || plant.DefOf(old.Species).CutWork != plant.DefOf(now.Species).CutWork, nativeObsWoodYield)
	}
	return m
}

func (s *plants) refresh(which int, families modapi.FamilyMask) {
	s.sync()
	if which != plantForage {
		return
	}
	if families&nativeObsForageAccess != 0 {
		s.access.refresh(s)
	}
	if families&nativeObsForageReserve != 0 {
		if now := BehaviorFoodReserve(s.at.G); !s.reserve.Equal(now) {
			s.reserve = now
			s.logs[plantForage].Mark(nativeObsForageReserveID, nativeObsForageReserve)
		}
	}
}

// sync looks at what a row hangs on outside its plant.
func (s *plants) sync() {
	if s.rows == nil {
		return
	}
	m, all := s.at.M, false
	if v := game.S1FogStateVer(game.S1MapFog(m)); v != s.fog {
		s.fog, all = v, true
	}
	if v := game.S1MapZones(m).Ver(); v != s.zones {
		s.zones, all = v, true
	}
	if reserve := game.S1MapReserve(m); reserve.Ver() != s.claims {
		again := func(id entity.EntityID) {
			if p := game.S1MapPlants(m).Ref(id); p != nil {
				s.compare(id, p, p)
			}
		}
		if reserve.ChangedSince(s.claims, func(id entity.EntityID, _, _ int) bool { again(id); return false }) {
			all = true
		}
		s.claims = reserve.Ver()
	}
	if all {
		for _, id := range game.S1MapPlantIDs(m) {
			p := game.S1MapPlants(m).Ref(id)
			s.compare(id, p, p)
		}
	}
	for i := range s.picks {
		if x, y := s.anchor(i); s.picks[i].on && (s.picks[i].x != x || s.picks[i].y != y) {
			s.bind(i, x, y, s.picks[i].radius)
		}
	}
}

// forageAccess is who can get to each forage plant. Working that out floods the
// map: at the end of a tick a possible change is only announced.
type forageAccess struct {
	known     map[entity.EntityID]nativeWorkFoodForageAccess // nil while nobody follows
	fresh     []entity.EntityID                              // new rows, told but not known
	from      accessFrom
	announced bool
}

// accessFrom is what the ways are worked out from.
type accessFrom struct {
	home   homeKey
	noMaps bool // no regions: the ways are searched
	movers []forageMover
	areas  []forageArea
}

// forageMover is where a person starts: in a region, or in a cell that has none.
type forageMover struct {
	id    entity.EntityID
	layer region.Layer
	label int32
	x, y  int
	area  int
}

type forageArea struct {
	ref  int
	home uint32 // the version of the home area
	bits []uint64
}

func (s *plants) accessPlace() (homeKey, bool) {
	g := game.S1MapGrid(s.at.M)
	x, y := s.home.at(s.at)
	return homeKey{g, g.Version(), game.S1MapStructVer(s.at.M), x, y}, game.S1NoRegions(s.at.G)
}

// people compares who goes, from where and into which areas with from, and
// with keep takes it over.
func (a *accessFrom) people(s *plants, keep bool) (same bool) {
	g, m := s.at.G, s.at.M
	var regions *region.Map
	if !a.noMaps {
		regions = game.S1RegionsNow(g)
	}
	pawns := forageReachPawns(g)
	same = len(pawns) == len(a.movers)
	var movers []forageMover
	var refs []int
	for i, p := range pawns {
		mover := forageMover{id: p.ID, layer: p.Layer, label: -1, area: game.S1AreaRef(g, p.ID)}
		if regions != nil {
			mover.label = regions.Label(p.Layer, p.X, p.Y)
		}
		if mover.label < 0 {
			mover.x, mover.y = p.X, p.Y
		}
		same = same && a.movers[i] == mover
		if keep {
			movers = append(movers, mover)
		}
		if mover.area != 0 && !slices.Contains(refs, mover.area) {
			refs = append(refs, mover.area)
		}
	}
	same = same && len(refs) == len(a.areas)
	var areas []forageArea
	for i, ref := range refs {
		now := forageArea{ref: ref}
		if ref == command.AreaHome {
			now.home = game.S1HomeStateVer(game.S1MapHomeArea(m))
		} else if set := game.S1MapAreas(m); set.Index(uint16(ref)) >= 0 {
			now.bits = set.Areas[set.Index(uint16(ref))].Bits
		}
		same = same && a.areas[i].ref == ref && a.areas[i].home == now.home && slices.Equal(a.areas[i].bits, now.bits)
		if keep {
			now.bits = slices.Clone(now.bits)
			areas = append(areas, now)
		}
	}
	if keep {
		a.movers, a.areas = movers, areas
	}
	return same
}

func (a *forageAccess) announce(s *plants) {
	if a.announced {
		return // and not read since
	}
	home, noMaps := s.accessPlace()
	if home == a.from.home && noMaps == a.from.noMaps && a.from.people(s, false) {
		return
	}
	a.announced = true
	s.logs[plantForage].Announce(nativeObsForageAccess)
	s.picks[pickForage].log.Announce(nativeObsForageAccess)
}

// moved keeps the list of rows whose access is told but not known.
func (a *forageAccess) moved(id entity.EntityID, was, is, elsewhere bool) {
	if a.known == nil || is && was && !elsewhere {
		return
	}
	delete(a.known, id)
	if is {
		a.fresh = append(a.fresh, id)
	}
}

func (a *forageAccess) refresh(s *plants) {
	home, noMaps := s.accessPlace()
	same := home == a.from.home && noMaps == a.from.noMaps
	a.from.home, a.from.noMaps = home, noMaps
	ids := a.fresh
	if !a.from.people(s, true) || !same {
		ids = nil
		for _, id := range game.S1MapPlantIDs(s.at.M) {
			if row, _ := s.rows.Get(id); row.in[plantForage] {
				ids = append(ids, id)
			}
		}
	}
	for _, now := range observationWorkFoodForageAccessRows(s.at.G, s.at.M, ids) {
		was, known := a.known[now.id]
		a.known[now.id] = now
		if !known || was.reachable == now.reachable && was.home == now.home && slices.Equal(was.pawns, now.pawns) {
			continue
		}
		mark := (*observe.Log).Mark
		if a.announced {
			mark = (*observe.Log).MarkAnnounced
		}
		mark(s.logs[plantForage], uint64(now.id), nativeObsForageAccess)
		if row, _ := s.rows.Get(now.id); row.picks[pickForage] {
			mark(s.picks[pickForage].log, uint64(now.id), nativeObsForageAccess)
		}
	}
	a.fresh, a.announced = a.fresh[:0], false
}

// plantRows reads the plants of a facet or of a selection in ascending order,
// and behind the forage the food reserve.
type plantRows struct {
	*plants
	which, pick int
	asked       modapi.FamilyMask
	ids         []uint64
	ways        map[entity.EntityID]nativeWorkFoodForageAccess
}

func (r *plantRows) belongs(id uint64) bool {
	row := r.look(entity.EntityID(id), game.S1MapPlants(r.at.M).Ref(entity.EntityID(id)))
	return row.in[r.which] && (r.pick == pickNone || row.picks[r.pick])
}

func (r *plantRows) Next(after uint64) (uint64, bool) {
	if after == nativeObsForageReserveID {
		return 0, false
	}
	if r.ids == nil {
		r.ids = make([]uint64, 0, len(game.S1MapPlantIDs(r.at.M)))
		for _, id := range game.S1MapPlantIDs(r.at.M) {
			r.ids = append(r.ids, uint64(id))
		}
		slices.Sort(r.ids)
	}
	if r.which != plantForage || r.pick != pickNone || r.asked&plantFamilies[plantForage] != 0 {
		i, found := slices.BinarySearch(r.ids, after)
		if found {
			i++
		}
		for ; i < len(r.ids); i++ {
			if r.belongs(r.ids[i]) {
				return r.ids[i], true
			}
		}
	}
	return nativeObsForageReserveID, r.which == plantForage && r.asked&nativeObsForageReserve != 0
}

func (r *plantRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	if r.which == plantForage && id == nativeObsForageReserveID {
		return asked & nativeObsForageReserve
	}
	return asked & plantFamilies[r.which]
}

func (r *plantRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	g, m, facet := r.at.G, r.at.M, plantIDs[r.which]
	if r.which == plantForage && id == nativeObsForageReserveID {
		return observationWorkFoodFullFieldsFoodForage(g, m, facet, id, families)
	}
	if !r.belongs(id) {
		return nil, false
	}
	switch r.which {
	case plantVisible:
		return observationWorkFoodFieldsVisiblePlants(g, m, facet, id, families)
	case plantWood:
		return observationWoodCutFields(m, id, families)
	}
	fields, ok := observationWorkFoodFieldsFoodForage(g, m, facet, id, families)
	if ok && families&nativeObsForageAccess != 0 {
		way, known := r.way(entity.EntityID(id))
		if !known {
			return nil, false
		}
		maps.Copy(fields, way.fields())
	}
	return fields, ok
}

type forageWays struct{}

// way is found for all forage at once: one flood serves the page.
func (r *plantRows) way(id entity.EntityID) (nativeWorkFoodForageAccess, bool) {
	if r.ways == nil {
		r.ways = r.at.Share(forageWays{}, func() any {
			ways := make(map[entity.EntityID]nativeWorkFoodForageAccess)
			for _, w := range observationWorkFoodForageAccessRows(r.at.G, r.at.M, game.S1MapPlantIDs(r.at.M)) {
				ways[w.id] = w
			}
			return ways
		}).(map[entity.EntityID]nativeWorkFoodForageAccess)
	}
	w, ok := r.ways[id]
	return w, ok
}

// chosenPlants are the ones that a selector names.
type chosenPlants struct{ *plantRows }

func (r chosenPlants) Has(id uint64) bool {
	_, ok := slices.BinarySearch(r.ids, id)
	return ok
}

// woodOn are the plants with wood on the chosen cells, ascending.
func (s *plants) woodOn(cells []uint64) *plantRows {
	r := &plantRows{plants: s, which: plantWood, pick: pickNone, ids: []uint64{}}
	for _, id := range game.S1MapPlantIDs(s.at.M) {
		p := game.S1MapPlants(s.at.M).Ref(id)
		if _, chosen := slices.BinarySearch(cells, nativeFacilityCellID(p.X, p.Y)); chosen && r.belongs(uint64(id)) {
			r.ids = append(r.ids, uint64(id))
		}
	}
	slices.Sort(r.ids)
	return r
}

// values stands for all that the rows hold: nobody follows them, so a page
// that was begun starts over when one changed.
func (r *plantRows) values() string {
	var h xxh3.Hasher
	for _, id := range r.ids {
		fields, _ := r.Read(id, nativeObsWoodMask)
		fmt.Fprint(&h, id, fields)
	}
	return fmt.Sprintf("%d:%x", len(r.ids), h.Sum64())
}
