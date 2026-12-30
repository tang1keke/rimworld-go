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
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// buildingGroups are facets 4, 5, 81 and 84: buildings, construction, configuration and details.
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
	bldgConstMask    = nativeObsBuildingIdentity | nativeObsBuildingPosition | nativeObsBuildingDesignation | nativeObsBuildingOwnership
	bldgAllMask      = modapi.ObservationFamilyMask(modapi.ObservationFacetBuildings)
	bldgDeltaMask    = bldgAllMask &^ nativeObsFacilityBills
	bldgStoreMask    = bldgConstMask | nativeObsFacilityBed
	frameDeltaMask   = nativeObsFrameIdentity | nativeObsFramePosition | nativeObsFrameMaterials | nativeObsFrameProgress | nativeObsFrameReplacement
	frameStoreMask   = nativeObsFrameIdentity | nativeObsFramePosition | nativeObsFrameProgress | nativeObsFrameReplacement
	constAllMask     = frameDeltaMask | nativeFacilityConstructionSingletonMask
	configDeltaMask  = nativeObsConfigFullBenchMask | nativeObsConfigMutations
	configAllMask    = configDeltaMask | nativeObsConfigPenMask | nativeObsConfigTroughMask
	detailStaticMask = nativeObsDetailIdentity | nativeObsDetailDefinition | nativeObsDetailFootprint
	detailAllMask    = detailStaticMask | nativeObsDetailPower
)

// Shared read-only field maps returned for non-matching single-family reads so
// gate-driven compares allocate nothing on unrelated buildings.
var (
	noDoorFields        = map[string]any{"DoorOpen": false, "DoorHeld": false}
	noGraveFields       = map[string]any{"Occupant": "", "GraveFilled": false}
	noTroughFields      = map[string]any{"TroughFill": 0, "TroughCap": 0, "TroughFilter": ""}
	noFuelFields        = map[string]any{"Burner": false, "Burning": false, "FuelPct": 0, "NoAutoRefuel": false, "NeedsFuel": false}
	noPowerFields       = map[string]any{"Electric": false, "Powered": false}
	offGridPowerFields  = map[string]any{"Electric": false, "Powered": true}
	noTempFields        = map[string]any{"Thermostat": 0, "HasThermostat": false}
	benchFalseFields    = map[string]any{"Bench": false, "Analyzer": uint64(0), "NoDefaultBills": false}
	benchTrueFields     = map[string]any{"Bench": true, "Analyzer": uint64(0), "NoDefaultBills": false}
	noDetailPowerFields = map[string]any{"PowerKnown": false, "Power": behavior.BuildingPower{}}
)

func visibleBuildingIDs(m *game.S1MapState) []uint64 {
	raw := game.S1MapBldgIDs(m)
	bldgs := game.S1MapBldgs(m)
	ids := make([]uint64, 0, len(raw))
	for _, id := range raw {
		if b := bldgs.Ref(id); b != nil && observationConstructionVisible(m, b.X, b.Y) {
			ids = append(ids, uint64(id))
		}
	}
	slices.Sort(ids)
	return ids
}

func visibleFrameIDs(m *game.S1MapState) []uint64 {
	raw := game.S1MapFrameIDs(m)
	frames := game.S1MapFrames(m)
	ids := make([]uint64, 0, len(raw))
	for _, id := range raw {
		if fr := frames.Ref(id); fr != nil && observationConstructionVisible(m, fr.X, fr.Y) {
			ids = append(ids, uint64(id))
		}
	}
	slices.Sort(ids)
	return ids
}

func isFuelOrCremator(k construction.Kind) bool {
	if _, ok := industry.FuelSpec(k); ok {
		return true
	}
	return k == construction.Pyre || k == construction.ElectricCrematorium
}

func isElectricConsumer(b construction.Building) bool {
	return power.SpecOf(b.Kind).Role == power.Consumer && !b.Hostile && !b.OffGrid
}

func hasDetailPower(b construction.Building) bool {
	return power.SpecOf(b.Kind).Role != power.None && !b.Hostile && !b.OffGrid
}

func mixKey(a, b uint64) uint64 {
	x := a*0x9e3779b97f4a7c15 ^ b*0xbf58476d1ce4e5b9
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func hashStr(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func boolBit(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// --- Facet 4: Buildings ------------------------------------------------------

type buildingsSource struct {
	compared
	at observe.Site

	// Small per-capability sets kept in sync by the Buildings store listener so
	// end-of-tick gate checks never scan walls or unrelated buildings.
	damaged     map[entity.EntityID]struct{}
	doors       map[entity.EntityID]struct{}
	burners     map[entity.EntityID]struct{}
	graves      map[entity.EntityID]struct{}
	troughs     map[entity.EntityID]struct{}
	consumers   map[entity.EntityID]struct{}
	thermostats map[entity.EntityID]struct{}
	hiTech      map[entity.EntityID]struct{}
}

func newBuildingsSource(at observe.Site, log *observe.Log) *buildingsSource {
	s := &buildingsSource{at: at}
	fog := func() uint64 { return game.S1FogStateVer(game.S1MapFog(at.M)) }
	s.compared = compared{
		facet: modapi.ObservationFacetBuildings,
		log:   log,
		ids:   func() []uint64 { return visibleBuildingIDs(at.M) },
		read:  s.readRow,
		listen: func() []func() {
			s.seedSets()
			stop := at.Buildings.Listen(false, func(id entity.EntityID, _, after *construction.Building) {
				s.trackBuilding(id, after)
				if after == nil {
					s.gone(uint64(id))
				} else {
					s.touch(uint64(id))
				}
			})
			return []func(){func() {
				stop()
				s.clearSets()
			}}
		},
		gates: []gate{
			{families: bldgStoreMask, now: func() any { return fog() }},
			{families: nativeObsFacilityBench, now: func() any {
				if len(s.hiTech) == 0 {
					return [2]uint64{fog(), 0}
				}
				return [2]uint64{fog(), game.S1MapStructVer(at.M)}
			}},
			{families: nativeObsFacilityPower, now: func() any {
				if len(s.consumers) == 0 {
					return [6]uint64{fog()}
				}
				pk := game.S1PowerStateKey(at.G, at.M)
				return [6]uint64{fog(), game.S1MapStructVer(at.M), pk[0], pk[1], pk[2], pk[3]}
			}},
			{families: nativeObsFacilityTemperature, now: func() any {
				if len(s.thermostats) == 0 {
					return [3]uint64{fog()}
				}
				tk := game.S1ThermoTargetsKey(at.M)
				return [3]uint64{fog(), tk[0], tk[1]}
			}},
			{families: nativeObsFacilityGrave, now: func() any { return s.graveKey(fog()) }},
			{families: nativeObsFacilityTrough, now: func() any { return s.troughKey(fog()) }},
			{families: nativeObsFacilityDoor, now: func() any { return s.doorKey(fog()) }},
			{families: nativeObsFacilityDurability, now: func() any { return s.durabilityKey(fog()) }},
			{families: nativeObsFacilityFuel, now: func() any { return s.fuelKey(fog()) }},
		},
	}
	return s
}

func (s *buildingsSource) seedSets() {
	s.damaged = make(map[entity.EntityID]struct{})
	s.doors = make(map[entity.EntityID]struct{})
	s.burners = make(map[entity.EntityID]struct{})
	s.graves = make(map[entity.EntityID]struct{})
	s.troughs = make(map[entity.EntityID]struct{})
	s.consumers = make(map[entity.EntityID]struct{})
	s.thermostats = make(map[entity.EntityID]struct{})
	s.hiTech = make(map[entity.EntityID]struct{})
	bldgs := game.S1MapBldgs(s.at.M)
	for _, id := range game.S1MapBldgIDs(s.at.M) {
		if b := bldgs.Ref(id); b != nil {
			s.trackBuilding(id, b)
		}
	}
}

func (s *buildingsSource) clearSets() {
	s.damaged, s.doors, s.burners, s.graves = nil, nil, nil, nil
	s.troughs, s.consumers, s.thermostats, s.hiTech = nil, nil, nil, nil
}

func setMember(m map[entity.EntityID]struct{}, id entity.EntityID, on bool) {
	if on {
		m[id] = struct{}{}
	} else {
		delete(m, id)
	}
}

func (s *buildingsSource) trackBuilding(id entity.EntityID, b *construction.Building) {
	if b == nil {
		delete(s.damaged, id)
		delete(s.doors, id)
		delete(s.burners, id)
		delete(s.graves, id)
		delete(s.troughs, id)
		delete(s.consumers, id)
		delete(s.thermostats, id)
		delete(s.hiTech, id)
		return
	}
	elec := isElectricConsumer(*b)
	setMember(s.damaged, id, b.Damage > 0)
	setMember(s.doors, id, b.Kind.IsDoor())
	setMember(s.burners, id, isFuelOrCremator(b.Kind))
	setMember(s.graves, id, b.Kind == construction.Grave || b.Kind == construction.Sarcophagus)
	setMember(s.troughs, id, b.Kind == construction.FeedingTrough)
	setMember(s.consumers, id, elec)
	setMember(s.thermostats, id, elec && power.SpecOf(b.Kind).Thermostat())
	setMember(s.hiTech, id, b.Kind == construction.ElectricResearchBench)
}

func (s *buildingsSource) graveKey(fog uint64) [2]uint64 {
	if len(s.graves) == 0 {
		return [2]uint64{fog, 0}
	}
	graves := game.S1Graves(s.at.G)
	var sum uint64
	for id := range s.graves {
		if rec, ok := graves[id]; ok {
			sum += mixKey(uint64(id), hashStr(rec.Name)|1)
		}
	}
	return [2]uint64{fog, sum}
}

func (s *buildingsSource) troughKey(fog uint64) [2]uint64 {
	if len(s.troughs) == 0 {
		return [2]uint64{fog, 0}
	}
	troughs := game.S1Troughs(s.at.G)
	var sum uint64
	for id := range s.troughs {
		fill := game.S1TroughFill(s.at.G, id)
		filter := troughs[id].Filter
		sum += mixKey(uint64(id), uint64(fill)<<8|uint64(filter))
	}
	return [2]uint64{fog, sum}
}

func (s *buildingsSource) doorKey(fog uint64) [2]uint64 {
	if len(s.doors) == 0 {
		return [2]uint64{fog, 0}
	}
	doors := game.S1MapCombat(s.at.M).Doors
	var sum uint64
	for id := range s.doors {
		bits := boolBit(doors.IsOpen(id)) | boolBit(doors.Held(id))<<1
		if bits != 0 {
			sum += mixKey(uint64(id), bits)
		}
	}
	return [2]uint64{fog, sum}
}

func (s *buildingsSource) durabilityKey(fog uint64) [2]uint64 {
	if len(s.damaged) == 0 {
		return [2]uint64{fog, 0}
	}
	var sum uint64
	for id := range s.damaged {
		_, ready := BehaviorBuildingRepairFacts(s.at.G, uint64(id))
		if ready {
			sum += mixKey(uint64(id), 1)
		}
	}
	return [2]uint64{fog, sum}
}

func (s *buildingsSource) fuelKey(fog uint64) [9]uint64 {
	if len(s.burners) == 0 {
		return [9]uint64{fog}
	}
	fuel := game.S1Fuel(s.at.G)
	tanks := game.S1MapTanks(s.at.M)
	bldgs := game.S1MapBldgs(s.at.M)
	var sum uint64
	var needPower, needWeather bool
	for id := range s.burners {
		b := bldgs.Ref(id)
		if b == nil {
			continue
		}
		var state uint64
		if spec, ok := industry.FuelSpec(b.Kind); ok {
			v := fuel[id]
			pct := 0
			if spec.CapTicks > 0 {
				pct = v * 100 / spec.CapTicks
			}
			state = uint64(pct)<<4 | boolBit(v > 0)<<1 | boolBit(v < spec.Below)
			if b.Kind == construction.FishTank {
				needPower = true
				if tanks != nil {
					state |= boolBit(tanks.WantsFeed(id))<<2 | boolBit(tanks.Stocked(id))<<3
				}
			} else if b.Kind == construction.WoodGenerator || b.Kind == construction.ChemfuelGenerator {
				needPower = true
			} else if v > 0 {
				needWeather = true
			}
		}
		if b.Kind == construction.Pyre || b.Kind == construction.ElectricCrematorium {
			state |= boolBit(game.S1Cremating(s.at.G, id)) << 12
		}
		sum += mixKey(uint64(id), state)
	}
	banked := game.S1BankedKey(s.at.G)
	var doused, roofV, structV uint64
	if needWeather {
		w := game.S1MapWeather(s.at.M)
		if w.Kind.Falling() && w.Intensity >= game.S1DousedIntensity {
			doused = 1
			roofV = game.S1RoofVer(s.at.M)
			structV = game.S1MapStructVer(s.at.M)
		}
	}
	var pk [4]uint64
	if needPower {
		pk = game.S1PowerStateKey(s.at.G, s.at.M)
		structV = game.S1MapStructVer(s.at.M)
	}
	return [9]uint64{fog, sum, banked[0], banked[1], doused | roofV<<1, structV, pk[0] ^ pk[2], pk[1], pk[3]}
}

func (s *buildingsSource) readRow(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	b, ok := game.S1MapBldgs(s.at.M).Get(entity.EntityID(id))
	if !ok || !observationConstructionVisible(s.at.M, b.X, b.Y) {
		return nil, false
	}
	switch families {
	case nativeObsFacilityDoor:
		if !b.Kind.IsDoor() {
			return noDoorFields, true
		}
	case nativeObsFacilityGrave:
		if b.Kind != construction.Grave && b.Kind != construction.Sarcophagus {
			return noGraveFields, true
		}
	case nativeObsFacilityTrough:
		if b.Kind != construction.FeedingTrough {
			return noTroughFields, true
		}
	case nativeObsFacilityFuel:
		if !isFuelOrCremator(b.Kind) {
			return noFuelFields, true
		}
	case nativeObsFacilityPower:
		if !isElectricConsumer(b) {
			if b.OffGrid {
				return offGridPowerFields, true
			}
			return noPowerFields, true
		}
	case nativeObsFacilityTemperature:
		if !isElectricConsumer(b) || !power.SpecOf(b.Kind).Thermostat() {
			return noTempFields, true
		}
	case nativeObsFacilityBench:
		if b.Kind != construction.ElectricResearchBench {
			if construction.DefOf(b.Kind).Bench {
				return benchTrueFields, true
			}
			return benchFalseFields, true
		}
	}
	var out map[string]any
	if cMask := families & bldgConstMask; cMask != 0 {
		fields, ok := observationConstructionFieldsBuildings(s.at.G, s.at.M, modapi.ObservationFacetBuildings, id, cMask)
		if !ok {
			return nil, false
		}
		out = fields
	}
	if fMask := families &^ bldgConstMask; fMask != 0 {
		fields, ok := observationFacilityFieldsBuildings(s.at.G, s.at.M, modapi.ObservationFacetBuildings, id, fMask)
		if !ok {
			return nil, false
		}
		if out == nil {
			out = fields
		} else {
			maps.Copy(out, fields)
		}
	}
	return out, true
}

func (s *buildingsSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) == 0 {
		return observe.Scope{Full: bldgAllMask, Delta: bldgDeltaMask, Rows: s.rows()}
	}
	if len(selector) == 1 && selector[0] == 1 {
		ids := visibleBillOwnerIDs(s.at.G, s.at.M)
		return observe.Scope{
			Full:  nativeObsFacilityBills,
			Binds: []observe.Bind{{Families: nativeObsFacilityBills, Value: encodeIDsBind(ids)}},
			Rows:  &billOwnerRows{at: s.at, ids: ids},
		}
	}
	return observe.Scope{}
}

func visibleBillOwnerIDs(g *game.Game, m *game.S1MapState) []entity.EntityID {
	raw := game.S1MapBldgIDs(m)
	bldgs := game.S1MapBldgs(m)
	bills := game.S1Craft(g).Bills
	var ids []entity.EntityID
	for _, id := range raw {
		b := bldgs.Ref(id)
		if b != nil && observationConstructionVisible(m, b.X, b.Y) && (construction.DefOf(b.Kind).Bench || len(bills.Of(id)) != 0) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func encodeIDsBind(ids []entity.EntityID) string {
	buf := make([]byte, 0, len(ids)*8)
	for _, id := range ids {
		buf = binary.LittleEndian.AppendUint64(buf, uint64(id))
	}
	return string(buf)
}

type billOwnerRows struct {
	at  observe.Site
	ids []entity.EntityID
}

func (r *billOwnerRows) Next(after uint64) (uint64, bool) {
	return nativeObservationNextRoster(r.ids, after)
}

func (r *billOwnerRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return asked & nativeObsFacilityBills
}

func (r *billOwnerRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	if _, ok := slices.BinarySearch(r.ids, entity.EntityID(id)); !ok {
		return nil, false
	}
	return observationFacilityFieldsBuildings(r.at.G, r.at.M, modapi.ObservationFacetBuildings, id, families&nativeObsFacilityBills)
}

// --- Facet 5: Construction ---------------------------------------------------

type constructionSource struct {
	compared
	at observe.Site
}

func newConstructionSource(at observe.Site, log *observe.Log) *constructionSource {
	s := &constructionSource{at: at}
	fog := func() uint64 { return game.S1FogStateVer(game.S1MapFog(at.M)) }
	s.compared = compared{
		facet: modapi.ObservationFacetConstruction,
		log:   log,
		ids:   func() []uint64 { return visibleFrameIDs(at.M) },
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationConstructionFieldsConstruction(at.G, at.M, modapi.ObservationFacetConstruction, id, families)
		},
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
			{families: frameStoreMask, now: func() any { return fog() }},
			{families: nativeObsFrameMaterials, now: func() any { return frameIncomingKey(at.M, fog()) }},
		},
	}
	return s
}

func frameIncomingKey(m *game.S1MapState, fog uint64) [3]uint64 {
	inc := game.S1HaulStateIncoming(game.S1MapHaul(m))
	if len(inc) == 0 {
		return [3]uint64{fog}
	}
	var count, sum uint64
	for key, n := range inc {
		if n == 0 {
			continue
		}
		id, _ := haul.SlotFrame(key)
		if id == 0 || (key != id && key != id|haul.CompSlot) {
			continue
		}
		count++
		sum += mixKey(uint64(key), uint64(n))
	}
	return [3]uint64{fog, count, sum}
}

func (s *constructionSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{
		Full:  constAllMask,
		Delta: frameDeltaMask,
		Rows:  &constructionRows{s: s, asked: asked},
	}
}

type constructionRows struct {
	s     *constructionSource
	asked modapi.FamilyMask
	ids   []uint64
}

func (r *constructionRows) Next(after uint64) (uint64, bool) {
	if r.asked&frameDeltaMask != 0 {
		if r.ids == nil {
			r.ids = visibleFrameIDs(r.s.at.M)
		}
		i, found := slices.BinarySearch(r.ids, after)
		if found {
			i++
		}
		if i < len(r.ids) {
			return r.ids[i], true
		}
	}
	if r.asked&nativeFacilityConstructionSingletonMask != 0 && after < nativeFacilityConstructionSingletonID {
		return nativeFacilityConstructionSingletonID, true
	}
	return 0, false
}

func (r *constructionRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	if id == nativeFacilityConstructionSingletonID {
		return asked & nativeFacilityConstructionSingletonMask
	}
	return asked & frameDeltaMask
}

func (r *constructionRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationConstructionFieldsConstruction(r.s.at.G, r.s.at.M, modapi.ObservationFacetConstruction, id, families)
}

// --- Facet 81: Configuration -------------------------------------------------

type configurationSource struct {
	compared
	at observe.Site
}

func newConfigurationSource(at observe.Site, log *observe.Log) *configurationSource {
	s := &configurationSource{at: at}
	s.compared = compared{
		facet: modapi.ObservationFacetConfiguration,
		log:   log,
		ids:   func() []uint64 { return configDeltaIDs(at.M) },
		has: func(id uint64) modapi.FamilyMask {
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
				was := before != nil && construction.DefOf(before.Kind).Bench
				is := after != nil && construction.DefOf(after.Kind).Bench
				switch {
				case was && !is:
					s.gone(uint64(id))
				case is:
					s.touch(uint64(id))
				}
			})}
		},
		gates: []gate{
			{families: nativeObsConfigBenchIdentity | nativeObsConfigBenchSpot},
			{families: nativeObsConfigMutations, now: func() any { return configMutationsKey(at.M) }},
		},
	}
	return s
}

func configDeltaIDs(m *game.S1MapState) []uint64 {
	raw := game.S1MapBldgIDs(m)
	bldgs := game.S1MapBldgs(m)
	ids := make([]uint64, 0, 8)
	for _, id := range raw {
		if b := bldgs.Ref(id); b != nil && construction.DefOf(b.Kind).Bench {
			ids = append(ids, uint64(id))
		}
	}
	slices.Sort(ids)
	return append(ids, nativeObsConfigMutationID)
}

func configMutationsKey(m *game.S1MapState) [4]uint64 {
	edits := game.S1MapConfigEdits(m)
	if len(edits) == 0 {
		return [4]uint64{}
	}
	last := edits[len(edits)-1]
	return [4]uint64{uint64(len(edits)), last.Owner, uint64(last.Edit.Revision), last.Edit.Tick}
}

func (s *configurationSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{
		Full:  configAllMask,
		Delta: configDeltaMask,
		Rows:  &configurationRows{at: s.at, asked: asked},
	}
}

type configurationRows struct {
	at    observe.Site
	asked modapi.FamilyMask
	ids   []uint64
}

func (r *configurationRows) Next(after uint64) (uint64, bool) {
	if r.ids == nil {
		wantBench := r.asked&nativeObsConfigFullBenchMask != 0
		wantPen := r.asked&nativeObsConfigPenMask != 0
		wantTrough := r.asked&nativeObsConfigTroughMask != 0
		if wantBench || wantPen || wantTrough {
			bldgs := game.S1MapBldgs(r.at.M)
			for _, id := range game.S1MapBldgIDs(r.at.M) {
				b := bldgs.Ref(id)
				if b == nil {
					continue
				}
				switch {
				case wantPen && b.Kind == construction.PenMarker:
					r.ids = append(r.ids, uint64(id))
				case wantTrough && b.Kind == construction.FeedingTrough:
					r.ids = append(r.ids, uint64(id))
				case wantBench && construction.DefOf(b.Kind).Bench:
					r.ids = append(r.ids, uint64(id))
				}
			}
			slices.Sort(r.ids)
		}
		if r.asked&nativeObsConfigMutations != 0 {
			r.ids = append(r.ids, nativeObsConfigMutationID)
		}
	}
	i, found := slices.BinarySearch(r.ids, after)
	if found {
		i++
	}
	if i == len(r.ids) {
		return 0, false
	}
	return r.ids[i], true
}

func (r *configurationRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	if id == nativeObsConfigMutationID {
		return asked & nativeObsConfigMutations
	}
	if b, ok := game.S1MapBldgs(r.at.M).Get(entity.EntityID(id)); ok {
		return asked & nativeObservationConfigurationKindMask(b.Kind)
	}
	return asked & nativeObsConfigFullBenchMask
}

func (r *configurationRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationWorkFoodFullFieldsConfiguration(r.at.G, r.at.M, modapi.ObservationFacetConfiguration, id, families)
}

// --- Facet 84: BuildingDetails -----------------------------------------------

type buildingDetailsSource struct {
	compared
	at       observe.Site
	powerIDs map[uint64]bool
}

func newBuildingDetailsSource(at observe.Site, log *observe.Log) *buildingDetailsSource {
	s := &buildingDetailsSource{at: at}
	fog := func() uint64 { return game.S1FogStateVer(game.S1MapFog(at.M)) }
	s.compared = compared{
		facet: modapi.ObservationFacetBuildingDetails,
		log:   log,
		ids:   func() []uint64 { return visibleBuildingIDs(at.M) },
		read:  s.readRow,
		listen: func() []func() {
			s.powerIDs = make(map[uint64]bool)
			bldgs := game.S1MapBldgs(at.M)
			for _, id := range game.S1MapBldgIDs(at.M) {
				if b := bldgs.Ref(id); b != nil && power.SpecOf(b.Kind).Role != power.None {
					s.powerIDs[uint64(id)] = true
				}
			}
			stop := at.Buildings.Listen(false, func(id entity.EntityID, _, after *construction.Building) {
				if after != nil && power.SpecOf(after.Kind).Role != power.None {
					s.powerIDs[uint64(id)] = true
				}
				if after == nil {
					s.gone(uint64(id))
				} else {
					s.touch(uint64(id))
				}
			})
			return []func(){func() {
				stop()
				s.powerIDs = nil
			}}
		},
		gates: []gate{
			{families: detailStaticMask, now: func() any { return fog() }},
		},
	}
	return s
}

func (s *buildingDetailsSource) readRow(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	b, ok := game.S1MapBldgs(s.at.M).Get(entity.EntityID(id))
	if !ok || !observationConstructionVisible(s.at.M, b.X, b.Y) {
		return nil, false
	}
	if families == nativeObsDetailPower && !hasDetailPower(b) {
		return noDetailPowerFields, true
	}
	return observationFacilityFieldsBuildingDetails(s.at.G, s.at.M, modapi.ObservationFacetBuildingDetails, id, families)
}

func (s *buildingDetailsSource) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) == 0 {
		return observe.Scope{Full: detailAllMask, Delta: detailAllMask, Rows: s.rows()}
	}
	if modapi.IsObservationBuildingPowerSelector(selector) {
		return observe.Scope{
			Full:  nativeObsDetailPower,
			Delta: nativeObsDetailPower,
			Rows:  &powerDetailRows{s: s},
		}
	}
	return observe.Scope{}
}

type powerDetailRows struct {
	s   *buildingDetailsSource
	ids []uint64
}

func (r *powerDetailRows) Next(after uint64) (uint64, bool) {
	if r.ids == nil {
		bldgs := game.S1MapBldgs(r.s.at.M)
		for _, id := range game.S1MapBldgIDs(r.s.at.M) {
			if b := bldgs.Ref(id); b != nil && power.SpecOf(b.Kind).Role != power.None && observationConstructionVisible(r.s.at.M, b.X, b.Y) {
				r.ids = append(r.ids, uint64(id))
			}
		}
		slices.Sort(r.ids)
	}
	i, found := slices.BinarySearch(r.ids, after)
	if found {
		i++
	}
	if i == len(r.ids) {
		return 0, false
	}
	return r.ids[i], true
}

func (r *powerDetailRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return asked & nativeObsDetailPower
}

func (r *powerDetailRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	b, ok := game.S1MapBldgs(r.s.at.M).Get(entity.EntityID(id))
	if !ok || power.SpecOf(b.Kind).Role == power.None || !observationConstructionVisible(r.s.at.M, b.X, b.Y) {
		return nil, false
	}
	return observationFacilityFieldsBuildingDetails(r.s.at.G, r.s.at.M, modapi.ObservationFacetBuildingDetails, id, families&nativeObsDetailPower)
}

func (r *powerDetailRows) Has(id uint64) bool {
	if r.s.powerIDs != nil {
		return r.s.powerIDs[id]
	}
	b, ok := game.S1MapBldgs(r.s.at.M).Get(entity.EntityID(id))
	return ok && power.SpecOf(b.Kind).Role != power.None
}
