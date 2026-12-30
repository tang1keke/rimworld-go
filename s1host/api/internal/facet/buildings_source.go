// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/binary"
	"maps"
	"slices"

	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/power"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

// buildingGroups are the buildings, the frames and what is set up on them.
func buildingGroups() []observe.Group { return []observe.Group{Buildings()} }

// Buildings is facets 4, 5, 81 and 84.
func Buildings() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{
			modapi.ObservationFacetBuildings,
			modapi.ObservationFacetConstruction,
			modapi.ObservationFacetConfiguration,
			modapi.ObservationFacetBuildingDetails,
		},
		Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
			return []observe.Source{
				newBuildingsSource(at, logs[0]),
				newConstructionSource(at, logs[1]),
				newConfigurationSource(at, logs[2]),
				newBuildingDetailsSource(at, logs[3]),
			}
		},
	}
}

var (
	// The two old readers of facet 4 share its families.
	buildingRowMask   = nativeObsBuildingIdentity | nativeObsBuildingPosition | nativeObsBuildingDesignation | nativeObsBuildingOwnership
	buildingDeltaMask = modapi.ObservationFamilyMask(modapi.ObservationFacetBuildings) &^ nativeObsFacilityBills

	frameMask = nativeObsFrameIdentity | nativeObsFramePosition | nativeObsFrameMaterials | nativeObsFrameProgress | nativeObsFrameReplacement

	configDeltaMask = nativeObsConfigFullBenchMask&^nativeObsConfigBenchRows | nativeObsConfigMutations
	configMask      = nativeObsConfigFullBenchMask | nativeObsConfigMutations | nativeObsConfigPenMask | nativeObsConfigTroughMask

	detailMask = nativeObsDetailIdentity | nativeObsDetailDefinition | nativeObsDetailFootprint | nativeObsDetailPower
)

func visibleBuildingIDs(m *game.S1MapState, want func(entity.EntityID, *construction.Building) bool) []uint64 {
	roster, bldgs := game.S1MapBldgIDs(m), game.S1MapBldgs(m)
	ids := make([]uint64, 0, len(roster))
	for _, id := range roster {
		if b := bldgs.Ref(id); b != nil && (want == nil || want(id, b)) && observationConstructionVisible(m, b.X, b.Y) {
			ids = append(ids, uint64(id))
		}
	}
	slices.Sort(ids)
	return ids
}

func visibleFrameIDs(m *game.S1MapState) []uint64 {
	roster, frames := game.S1MapFrameIDs(m), game.S1MapFrames(m)
	ids := make([]uint64, 0, len(roster))
	for _, id := range roster {
		if fr := frames.Ref(id); fr != nil && observationConstructionVisible(m, fr.X, fr.Y) {
			ids = append(ids, uint64(id))
		}
	}
	slices.Sort(ids)
	return ids
}

// fogMoved is the roster of what can be seen.
func fogMoved(m *game.S1MapState) func() any {
	return func() any { return game.S1FogStateVer(game.S1MapFog(m)) }
}

func hasPowerRole(_ entity.EntityID, b *construction.Building) bool {
	return power.SpecOf(b.Kind).Role != power.None
}

// outside is a family that changes without a write of the building. value is
// what it is told from, for the buildings that can have one.
type outside struct {
	families modapi.FamilyMask
	of       func(b *construction.Building) bool
	value    func(id entity.EntityID, b *construction.Building) outsideValue
	rooms    func() bool // value needs the rooms now; nil: never
	ids      []uint64
	last     []outsideValue
}

type outsideValue struct {
	n    int
	a, b bool
	name string
}

func (o *outside) track(id entity.EntityID, b *construction.Building) {
	i, has := slices.BinarySearch(o.ids, uint64(id))
	switch can := b != nil && o.of(b); {
	case can && !has:
		o.ids, o.last = slices.Insert(o.ids, i, uint64(id)), slices.Insert(o.last, i, outsideValue{})
	case !can && has:
		o.ids, o.last = slices.Delete(o.ids, i, i+1), slices.Delete(o.last, i, i+1)
	}
}

func (o *outside) changed(g *game.Game, m *game.S1MapState) (ids []uint64) {
	if o.rooms != nil && o.rooms() {
		readBehaviorConstructionRooms(g, func() { ids = o.differ(m) })
		return ids
	}
	return o.differ(m)
}

func (o *outside) differ(m *game.S1MapState) (ids []uint64) {
	bldgs := game.S1MapBldgs(m)
	for i, id := range o.ids {
		eid := entity.EntityID(id)
		if v := o.value(eid, bldgs.Ref(eid)); v != o.last[i] {
			o.last[i] = v
			ids = append(ids, id)
		}
	}
	return ids
}

func outsideFamilies(g *game.Game, m *game.S1MapState) []outside {
	cremates := func(b *construction.Building) bool {
		return b.Kind == construction.Pyre || b.Kind == construction.ElectricCrematorium
	}
	consumer := func(b *construction.Building) bool {
		return power.SpecOf(b.Kind).Role == power.Consumer && !b.Hostile && !b.OffGrid
	}
	return []outside{
		{
			families: nativeObsFacilityDurability,
			of:       func(b *construction.Building) bool { return b.Damage > 0 },
			value: func(id entity.EntityID, _ *construction.Building) (v outsideValue) {
				_, v.a = BehaviorBuildingRepairFacts(g, uint64(id))
				return v
			},
		},
		{
			families: nativeObsFacilityBench,
			of:       func(b *construction.Building) bool { return b.Kind == construction.ElectricResearchBench },
			value: func(id entity.EntityID, _ *construction.Building) outsideValue {
				return outsideValue{n: int(game.S1Lab(g).Analyzer(id))}
			},
		},
		{
			families: nativeObsFacilityTrough,
			of:       func(b *construction.Building) bool { return b.Kind == construction.FeedingTrough },
			value: func(id entity.EntityID, _ *construction.Building) outsideValue {
				return outsideValue{n: game.S1TroughFill(g, id)<<8 | int(game.S1Troughs(g)[id].Filter)}
			},
		},
		{
			families: nativeObsFacilityGrave,
			of: func(b *construction.Building) bool {
				return b.Kind == construction.Grave || b.Kind == construction.Sarcophagus
			},
			value: func(id entity.EntityID, _ *construction.Building) outsideValue {
				rec, filled := game.S1Graves(g)[id]
				return outsideValue{a: filled, name: rec.Name}
			},
		},
		{
			families: nativeObsFacilityDoor,
			of:       func(b *construction.Building) bool { return b.Kind.IsDoor() },
			value: func(id entity.EntityID, _ *construction.Building) outsideValue {
				doors := game.S1MapCombat(m).Doors
				return outsideValue{a: doors.IsOpen(id), b: doors.Held(id)}
			},
		},
		{
			families: nativeObsFacilityFuel,
			of: func(b *construction.Building) bool {
				_, fuel := industry.FuelSpec(b.Kind)
				return fuel || cremates(b)
			},
			value: func(id entity.EntityID, b *construction.Building) (v outsideValue) {
				v.n, _ = game.S1FuelPct(g, id, *b)
				v.a = game.S1Burning(g, id, *b) || cremates(b) && game.S1Cremating(g, id)
				v.b = behaviorFuelWanted(g, id, *b)
				return v
			},
			rooms: func() bool { return game.S1MapWeather(m).Kind.Falling() }, // rain only reaches a fire outdoors
		},
		{
			families: nativeObsFacilityPower,
			of:       consumer,
			value: func(id entity.EntityID, _ *construction.Building) outsideValue {
				return outsideValue{a: game.S1Powered(g, id)}
			},
		},
		{
			families: nativeObsFacilityTemperature,
			of: func(b *construction.Building) bool {
				return consumer(b) && power.SpecOf(b.Kind).Thermostat()
			},
			value: func(id entity.EntityID, _ *construction.Building) outsideValue {
				return outsideValue{n: game.S1ThermoTarget(g, id)}
			},
		},
	}
}

type buildingsSource struct {
	compared
	at observe.Site
}

func newBuildingsSource(at observe.Site, log *observe.Log) *buildingsSource {
	s := &buildingsSource{at: at}
	apart := outsideFamilies(at.G, at.M)
	s.compared = compared{
		facet:  modapi.ObservationFacetBuildings,
		log:    log,
		ids:    func() []uint64 { return visibleBuildingIDs(at.M, nil) },
		read:   s.readRow,
		roster: fogMoved(at.M),
		listen: func() []func() {
			track := func(id entity.EntityID, b *construction.Building) {
				for i := range apart {
					apart[i].track(id, b)
				}
			}
			for i := range apart {
				apart[i].ids, apart[i].last = nil, nil
			}
			for _, id := range game.S1MapBldgIDs(at.M) {
				track(id, game.S1MapBldgs(at.M).Ref(id))
			}
			return []func(){at.Buildings.Listen(false, func(id entity.EntityID, _, after *construction.Building) {
				track(id, after)
				if after == nil {
					s.gone(uint64(id))
				} else {
					s.touch(uint64(id))
				}
			})}
		},
		gates: []gate{{families: buildingRowMask | nativeObsFacilityBed}},
	}
	for i := range apart {
		o := &apart[i]
		s.gates = append(s.gates, gate{families: o.families, rows: func() []uint64 { return o.changed(at.G, at.M) }})
	}
	return s
}

func (s *buildingsSource) readRow(id uint64, families modapi.FamilyMask) (out map[string]any, ok bool) {
	if mask := families & buildingRowMask; mask != 0 {
		if out, ok = observationConstructionFieldsBuildings(s.at.G, s.at.M, modapi.ObservationFacetBuildings, id, mask); !ok {
			return nil, false
		}
	}
	if mask := families &^ buildingRowMask; mask != 0 {
		fields, ok := observationFacilityFieldsBuildings(s.at.G, s.at.M, modapi.ObservationFacetBuildings, id, mask)
		if !ok || out == nil {
			return fields, ok
		}
		maps.Copy(out, fields)
	}
	return out, true
}

func (s *buildingsSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	switch {
	case len(selector) == 0:
		return observe.Scope{Full: buildingDeltaMask | nativeObsFacilityBills, Delta: buildingDeltaMask, Rows: s.rows()}
	case len(selector) == 1 && selector[0] == 1:
		rows := &billRows{at: s.at}
		var bind []byte
		bills := game.S1Craft(s.at.G).Bills
		for _, id := range visibleBuildingIDs(s.at.M, func(id entity.EntityID, b *construction.Building) bool {
			return construction.DefOf(b.Kind).Bench || len(bills.Of(id)) != 0
		}) {
			rows.ids = append(rows.ids, entity.EntityID(id))
			bind = binary.LittleEndian.AppendUint64(bind, id)
		}
		return observe.Scope{
			Full:  nativeObsFacilityBills,
			Binds: []observe.Bind{{Families: nativeObsFacilityBills, Value: string(bind)}},
			Rows:  rows,
		}
	}
	return observe.Scope{}
}

// billRows are the buildings that have bills or can have them.
type billRows struct {
	nativeBuildingBillSelection
	at observe.Site
}

func (r *billRows) Next(after uint64) (uint64, bool) { return r.next(after) }

func (r *billRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask { return asked }

func (r *billRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return r.fields(r.at.G, r.at.M, id, families)
}

type constructionSource struct {
	compared
	at observe.Site
}

func newConstructionSource(at observe.Site, log *observe.Log) *constructionSource {
	s := &constructionSource{at: at}
	incoming := map[entity.EntityID]int{}
	s.compared = compared{
		facet:  modapi.ObservationFacetConstruction,
		log:    log,
		ids:    func() []uint64 { return visibleFrameIDs(at.M) },
		read:   s.readRow,
		roster: fogMoved(at.M),
		listen: func() []func() {
			return []func(){at.Frames.Listen(false, func(id entity.EntityID, _, after *construction.Frame) {
				if after == nil {
					s.gone(uint64(id))
				} else {
					s.touch(uint64(id))
				}
			})}
		},
		gates: []gate{
			{families: frameMask &^ nativeObsFrameMaterials},
			{families: nativeObsFrameMaterials, rows: func() []uint64 { return framesSupplied(at.M, incoming) }},
		},
	}
	return s
}

// framesSupplied are the frames for which more or less is on the way than was,
// which it brings up to date.
func framesSupplied(m *game.S1MapState, was map[entity.EntityID]int) (ids []uint64) {
	now := game.S1HaulStateIncoming(game.S1MapHaul(m))
	if maps.Equal(now, was) {
		return nil
	}
	differ := func(key entity.EntityID) {
		if now[key] != was[key] {
			id, _ := haul.SlotFrame(key)
			ids = append(ids, uint64(id))
		}
	}
	for key := range now {
		differ(key)
	}
	for key := range was {
		if _, both := now[key]; !both {
			differ(key)
		}
	}
	clear(was)
	maps.Copy(was, now)
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (s *constructionSource) readRow(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationConstructionFieldsConstruction(s.at.G, s.at.M, modapi.ObservationFacetConstruction, id, families)
}

func (s *constructionSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	rows := &mixedRows{of: func(id uint64) modapi.FamilyMask {
		if id == nativeFacilityConstructionSingletonID {
			return nativeFacilityConstructionSingletonMask
		}
		return frameMask
	}, read: s.readRow}
	rows.list = func() (ids []uint64) {
		if asked&frameMask != 0 {
			ids = visibleFrameIDs(s.at.M)
		}
		if asked&nativeFacilityConstructionSingletonMask != 0 {
			ids = append(ids, nativeFacilityConstructionSingletonID)
		}
		return ids
	}
	return observe.Scope{Full: frameMask | nativeFacilityConstructionSingletonMask, Delta: frameMask, Rows: rows}
}

// mixedRows are rows of several kinds, each with its own families.
type mixedRows struct {
	list func() []uint64
	of   func(id uint64) modapi.FamilyMask
	read func(id uint64, families modapi.FamilyMask) (map[string]any, bool)
	ids  []uint64
}

func (r *mixedRows) Next(after uint64) (uint64, bool) {
	if r.ids == nil {
		r.ids = r.list()
	}
	return nextID(r.ids, after)
}

func (r *mixedRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return asked & r.of(id)
}

func (r *mixedRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return r.read(id, families)
}

type configurationSource struct {
	compared
	at observe.Site
}

func newConfigurationSource(at observe.Site, log *observe.Log) *configurationSource {
	s := &configurationSource{at: at}
	bench := func(b *construction.Building) bool { return b != nil && construction.DefOf(b.Kind).Bench }
	s.compared = compared{
		facet: modapi.ObservationFacetConfiguration,
		log:   log,
		ids:   func() []uint64 { return s.rowIDs(configDeltaMask) },
		has: func(id uint64) modapi.FamilyMask { // pens and troughs are only read whole
			if id == nativeObsConfigMutationID {
				return nativeObsConfigMutations
			}
			return nativeObsConfigFullBenchMask
		},
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationWorkFoodFieldsConfiguration(at.G, at.M, modapi.ObservationFacetConfiguration, id, families)
		},
		listen: func() []func() {
			return []func(){at.Buildings.Listen(false, func(id entity.EntityID, before, after *construction.Building) {
				switch {
				case bench(after):
					s.touch(uint64(id))
				case bench(before):
					s.gone(uint64(id))
				}
			})}
		},
		gates: []gate{{families: nativeObsConfigBenchIdentity | nativeObsConfigBenchSpot}},
	}
	return s
}

func (s *configurationSource) kind(id uint64) modapi.FamilyMask {
	if id == nativeObsConfigMutationID {
		return nativeObsConfigMutations
	}
	if b := game.S1MapBldgs(s.at.M).Ref(entity.EntityID(id)); b != nil {
		return nativeObservationConfigurationKindMask(b.Kind)
	}
	return nativeObsConfigFullBenchMask // it is gone, and the ends of the others are not told
}

func (s *configurationSource) rowIDs(asked modapi.FamilyMask) (ids []uint64) {
	for _, id := range game.S1MapBldgIDs(s.at.M) {
		if b := game.S1MapBldgs(s.at.M).Ref(id); b != nil && asked&nativeObservationConfigurationKindMask(b.Kind) != 0 {
			ids = append(ids, uint64(id))
		}
	}
	slices.Sort(ids)
	if asked&nativeObsConfigMutations != 0 {
		ids = append(ids, nativeObsConfigMutationID)
	}
	return ids
}

func (s *configurationSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: configMask, Delta: configDeltaMask, Rows: &mixedRows{
		list: func() []uint64 { return s.rowIDs(asked) },
		of:   s.kind,
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationWorkFoodFullFieldsConfiguration(s.at.G, s.at.M, modapi.ObservationFacetConfiguration, id, families)
		},
	}}
}

// buildingDetailsSource keeps the rows of all buildings and, for the selector,
// those of the ones with a power role.
type buildingDetailsSource struct {
	all, power compared
}

func newBuildingDetailsSource(at observe.Site, log *observe.Log) *buildingDetailsSource {
	s := &buildingDetailsSource{}
	powerIDs := func() []uint64 { return visibleBuildingIDs(at.M, hasPowerRole) }
	s.all = compared{
		facet: modapi.ObservationFacetBuildingDetails,
		log:   log,
		ids:   func() []uint64 { return visibleBuildingIDs(at.M, nil) },
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationFacilityFieldsBuildingDetails(at.G, at.M, modapi.ObservationFacetBuildingDetails, id, families)
		},
		roster: fogMoved(at.M),
		listen: func() []func() {
			return []func(){at.Buildings.Listen(false, func(id entity.EntityID, _, after *construction.Building) {
				if after == nil {
					s.all.gone(uint64(id))
				} else {
					s.all.touch(uint64(id))
				}
			})}
		},
		gates: []gate{
			{families: detailMask &^ nativeObsDetailPower},
			{families: nativeObsDetailPower, rows: powerIDs},
		},
	}
	selected := nativeFacilityDetailSelection{m: at.M, powerOnly: true}
	s.power = compared{
		facet: modapi.ObservationFacetBuildingDetails,
		log:   log.Selection(),
		ids:   powerIDs,
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return selected.fields(at.G, at.M, id, families)
		},
		listen: func() []func() {
			return []func(){at.Buildings.Listen(false, func(id entity.EntityID, _, after *construction.Building) {
				if after == nil || !hasPowerRole(id, after) {
					s.power.gone(uint64(id))
				}
			})}
		},
	}
	return s
}

func (s *buildingDetailsSource) Follow(families modapi.FamilyMask) {
	s.all.Follow(families)
	s.power.Follow(families & nativeObsDetailPower)
}

func (s *buildingDetailsSource) Refresh(families modapi.FamilyMask) {
	s.all.Refresh(families)
	s.power.Refresh(families & nativeObsDetailPower)
}

func (s *buildingDetailsSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	switch {
	case len(selector) == 0:
		return observe.Scope{Full: detailMask, Delta: detailMask, Rows: s.all.rows()}
	case modapi.IsObservationBuildingPowerSelector(selector):
		return observe.Scope{Full: nativeObsDetailPower, Delta: nativeObsDetailPower, Log: s.power.log, Rows: s.power.rows()}
	}
	return observe.Scope{}
}
