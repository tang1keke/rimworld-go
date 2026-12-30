// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/binary"
	"math"
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/travel"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

var (
	// Caravans need travel/read.CaravanFacts (slice 22); leave it out of Full.
	worldAggregateFull = nativeObsWorldVisits | nativeObsWorldSettlements | nativeObsWorldSites | nativeObsWorldQuests | nativeObsWorldLetters
	worldFull          = nativeObsWorldPawnMask | worldAggregateFull
	worldStashStable   = modapi.ObservationWorldStashStableFamilies()

	// Caravans, orbital, session (Trade) and requests stay open until slice 22.
	tradeStateFull = nativeObsWorldTradeInventory | nativeObsWorldTradeComms
)

// worldGroups are facets 10, 67, 68, 73, 103 and 112: visits, trade and caravans.
func worldGroups() []observe.Group { return []observe.Group{World()} }

// World is facets 10, 67, 68, 73, 103 and 112.
func World() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{
			modapi.ObservationFacetVisitsWorld,
			modapi.ObservationFacetTradeState,
			modapi.ObservationFacetTradeQuote,
			modapi.ObservationFacetCaravanRoute,
			modapi.ObservationFacetTradeOrderReadiness,
			modapi.ObservationFacetCommsPreview,
		},
		Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
			return []observe.Source{
				openVisitsWorld(at, logs[0]),
				openTradeState(at, logs[1]),
				tradeQuoteSource(at),
				worldSelectionSource(at, modapi.ObservationFacetCaravanRoute, nativeObsWorldSelected|nativeObsWorldComputed),
				worldSelectionSource(at, modapi.ObservationFacetTradeOrderReadiness, nativeObsWorldSelected|nativeObsWorldComputed|nativeObsWorldTradeRoute|nativeObsWorldTradePreview),
				worldSelectionSource(at, modapi.ObservationFacetCommsPreview, nativeObsWorldSelected|nativeObsWorldComputed),
			}
		},
	}
}

// visitsWorld is facet 10: off-map people and the aggregate world row (^0).
type visitsWorld struct {
	compared
	at observe.Site
}

func openVisitsWorld(at observe.Site, log *observe.Log) *visitsWorld {
	w := &visitsWorld{at: at}
	w.compared = compared{
		facet: modapi.ObservationFacetVisitsWorld,
		log:   log,
		ids: func() []uint64 {
			var out []uint64
			if w.followed&nativeObsWorldPawnMask != 0 {
				for _, id := range game.S1PeopleIDs(at.G) {
					if observationWorldPawnPresent(at.G, id) {
						out = append(out, uint64(id))
					}
				}
			}
			if w.followed&worldAggregateFull != 0 {
				out = append(out, nativeObsWorldAggregateID)
			}
			return out
		},
		has: func(id uint64) modapi.FamilyMask {
			if id == nativeObsWorldAggregateID {
				return worldAggregateFull
			}
			return nativeObsWorldPawnMask
		},
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationWorldFields(at.G, at.M, id, families)
		},
		gates: []gate{
			// A quest's OfferLetterID comes from the letter stack, so a letter
			// removal can change Quests even without a quest mutation.
			{families: nativeObsWorldQuests, now: func() any {
				return [2]uint64{worldQuestsVersion(at.G), game.S1Letters(at.G).Version()}
			}},
			{families: nativeObsWorldLetters, now: func() any {
				return worldLettersGate(at.G)
			}},
		},
	}
	return w
}

func (w *visitsWorld) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	switch {
	case len(selector) == 0:
		return observe.Scope{
			Full:  worldFull,
			Delta: worldFull,
			Rows:  &worldRows{at: w.at, mask: asked & worldFull},
		}
	case modapi.IsObservationWorldStashSelector(selector):
		ids := worldStashIDs(w.at.G, w.at.ID)
		return observe.Scope{
			Full:  nativeObsWorldPawnMask,
			Binds: []observe.Bind{{Families: nativeObsWorldPawnMask, Value: encodeWorldIDs(ids)}},
			Rows:  &worldStashRows{at: w.at, ids: ids},
		}
	case modapi.IsObservationWorldStashStableSelector(selector):
		ids := worldStashIDs(w.at.G, w.at.ID)
		return observe.Scope{
			Full:  worldStashStable,
			Delta: worldStashStable,
			Binds: []observe.Bind{{Families: worldStashStable, Value: encodeWorldIDs(ids)}},
			Rows:  &worldStashRows{at: w.at, ids: ids},
		}
	}
	if id, ok := modapi.DecodeObservationWorldPersonSelector(selector); ok {
		return observe.Scope{
			Full:  nativeObsWorldPawnPresence,
			Delta: nativeObsWorldPawnPresence,
			Rows:  worldPersonRows{at: w.at, id: id},
		}
	}
	return observe.Scope{}
}

// worldRows enumerates off-map people and the ^0 aggregate row for facet 10,
// skipping row kinds that none of the asked families touch.
type worldRows struct {
	at   observe.Site
	mask modapi.FamilyMask
}

func (r *worldRows) Next(after uint64) (uint64, bool) {
	if after == nativeObsWorldAggregateID {
		return 0, false
	}
	if r.mask&nativeObsWorldPawnMask != 0 {
		ids := game.S1PeopleIDs(r.at.G)
		i, found := slices.BinarySearch(ids, entity.EntityID(after))
		if found {
			i++
		}
		for _, id := range ids[i:] {
			if observationWorldPawnPresent(r.at.G, id) {
				return uint64(id), true
			}
		}
	}
	if r.mask&worldAggregateFull != 0 {
		return nativeObsWorldAggregateID, true
	}
	return 0, false
}

func (r *worldRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return nativeObservationWorldRowMask(id, asked) & worldFull
}

func (r *worldRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationWorldFields(r.at.G, r.at.M, id, families)
}

// worldStashRows enumerates off-map people stashed on one map.
type worldStashRows struct {
	at  observe.Site
	ids []uint64
}

func (r *worldStashRows) Has(id uint64) bool {
	_, ok := slices.BinarySearch(r.ids, id)
	return ok
}

func (r *worldStashRows) Next(after uint64) (uint64, bool) {
	i, found := slices.BinarySearch(r.ids, after)
	if found {
		i++
	}
	if i == len(r.ids) {
		return 0, false
	}
	return r.ids[i], true
}

func (r *worldStashRows) Families(_ uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return asked & nativeObsWorldPawnMask
}

func (r *worldStashRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	if !observationWorldStashPresent(r.at.G, r.at.ID, entity.EntityID(id)) {
		return nil, false
	}
	return observationWorldPawnFields(r.at.G, id, families&nativeObsWorldPawnMask)
}

// worldPersonRows restricts facet 10 to a single person's presence.
type worldPersonRows struct {
	at observe.Site
	id uint64
}

func (r worldPersonRows) Has(id uint64) bool { return id == r.id }

func (r worldPersonRows) Next(after uint64) (uint64, bool) {
	if after < r.id && observationWorldPawnPresent(r.at.G, entity.EntityID(r.id)) {
		return r.id, true
	}
	return 0, false
}

func (r worldPersonRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	if id != r.id {
		return 0
	}
	return asked & nativeObsWorldPawnPresence
}

func (r worldPersonRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	if id != r.id {
		return nil, false
	}
	return observationWorldPawnFields(r.at.G, id, families&nativeObsWorldPawnPresence)
}

func observationWorldStashPresent(g *game.Game, mapID uint32, id entity.EntityID) bool {
	ws := game.S1WorldSt(g)
	if ws == nil {
		return false
	}
	stashed := game.S1WorldStateStashed(ws)
	i, ok := slices.BinarySearchFunc(stashed, id, game.S1StashCmp)
	return ok && stashed[i].Map == mapID && observationWorldPawnPresent(g, id)
}

func worldStashIDs(g *game.Game, mapID uint32) []uint64 {
	ws := game.S1WorldSt(g)
	if ws == nil {
		return nil
	}
	var out []uint64
	for _, rec := range game.S1WorldStateStashed(ws) {
		if rec.Map == mapID && observationWorldPawnPresent(g, rec.ID) {
			out = append(out, uint64(rec.ID))
		}
	}
	return out
}

func encodeWorldIDs(ids []uint64) string {
	if len(ids) == 0 {
		return ""
	}
	buf := make([]byte, 0, len(ids)*8)
	for _, id := range ids {
		buf = binary.LittleEndian.AppendUint64(buf, id)
	}
	return string(buf)
}

func worldQuestsVersion(g *game.Game) uint64 {
	ws := game.S1WorldSt(g)
	if ws == nil {
		return 0
	}
	q := game.S1WorldStateQuests(ws)
	if q == nil {
		return 0
	}
	return q.Version()
}

// worldLettersGate moves on any letter-stack write, and also when an expiring
// join/wanderer offer drops out of S1OpenLetters without a stack write.
func worldLettersGate(g *game.Game) [2]uint64 {
	st := game.S1Letters(g)
	ver := st.Version()
	list := st.List()
	hasOffer := false
	for _, l := range list {
		if l.Join != 0 || l.Wanderer != 0 {
			hasOffer = true
			break
		}
	}
	if !hasOffer {
		return [2]uint64{ver, 0}
	}
	var open uint64
	j := 0
	for _, l := range game.S1OpenLetters(g) {
		for j < len(list) && list[j].ID != l.ID {
			j++
		}
		if j < len(list) {
			open |= 1 << j
			j++
		}
	}
	return [2]uint64{ver, open}
}

// observationWorldFields projects facet 10 for one off-map person or ^0.
func observationWorldFields(g *game.Game, m *game.S1MapState, id uint64, mask modapi.FamilyMask) (map[string]any, bool) {
	mask = nativeObservationWorldRowMask(id, mask) & worldFull
	if m == nil || mask == 0 {
		return nil, false
	}
	if current := game.S1CurrentMap(g); current != m {
		game.S1SetMap(g, m)
		defer game.S1SetMap(g, current)
	}
	if id != nativeObsWorldAggregateID {
		return observationWorldPawnFields(g, id, mask)
	}
	fields := make(map[string]any)
	if mask&nativeObsWorldVisits != 0 {
		fields["Groups"] = behaviorVisitGroupsForMap(g, game.S1MapId(m))
	}
	if mask&nativeObsWorldLetters != 0 {
		var out []behavior.Letter
		for _, l := range game.S1OpenLetters(g) {
			out = append(out, coreview.BehaviorLetter(l))
		}
		fields["Expeditions.Letters"] = out
	}
	if mask&nativeObsWorldSettlements != 0 {
		factions := game.S1Ng1StateFactions(game.S1Ng(g))
		var out []behavior.Settlement
		for _, site := range g.WorldSites() {
			ref := travel.SettlementFaction(factions, site.Tile)
			besieged := ref > 0 && ref <= len(factions) && factions[ref-1].Besieged
			out = append(out, behavior.Settlement{Tile: site.Tile, Name: site.Name, Faction: site.Faction, Relation: site.Relation, Visitable: site.Visitable, Besieged: besieged})
		}
		fields["Expeditions.Settlements"] = out
	}
	if mask&nativeObsWorldQuests != 0 {
		var out []behavior.Quest
		queries := WorldQuestSources(g).Queries()
		for qid := range queries.QuestIDs() {
			n, _ := queries.Quest(qid)
			out = append(out, n)
		}
		fields["Expeditions.Quests"] = out
	}
	if mask&nativeObsWorldSites != 0 {
		var sites []behavior.SiteMap
		var requests []behavior.MapRequest
		if ws := game.S1WorldSt(g); ws != nil {
			atlas := game.S1WorldStateAtlas(ws)
			for _, site := range atlas.Maps {
				sites = append(sites, coreview.BehaviorSiteMap(site))
			}
			for _, req := range atlas.Queue {
				requests = append(requests, coreview.BehaviorMapRequest(req))
			}
		}
		fields["Expeditions.SiteMaps"], fields["Expeditions.MapRequests"] = sites, requests
	}
	return fields, true
}

// tradeState is facet 67: singleton row 1 for trade inventory and radio comms.
type tradeState struct{ compared }

func openTradeState(at observe.Site, log *observe.Log) *tradeState {
	return &tradeState{compared{
		facet: modapi.ObservationFacetTradeState,
		log:   log,
		ids:   func() []uint64 { return []uint64{1} },
		read: func(_ uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationTradeStateFields(at.G, at.M, families)
		},
	}}
}

func (s *tradeState) Scope(selector []byte, _ modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	return observe.Scope{Full: tradeStateFull, Delta: tradeStateFull, Rows: s.rows()}
}

// observationTradeStateFields projects the readable families of facet 67.
func observationTradeStateFields(g *game.Game, m *game.S1MapState, mask modapi.FamilyMask) (map[string]any, bool) {
	mask &= tradeStateFull
	if m == nil || mask == 0 {
		return nil, false
	}
	if current := game.S1CurrentMap(g); current != m {
		game.S1SetMap(g, m)
		defer game.S1SetMap(g, current)
	}
	fields := make(map[string]any)
	if mask&nativeObsWorldTradeInventory != 0 {
		goods := tradeReadGoods(g)
		fields["Inventory"] = tradeInventoryFromGoods(g, goods(false), goods(true))
	}
	if mask&nativeObsWorldTradeComms != 0 {
		v, open := behaviorCommsViewOK(g.CommsView())
		fields["Comms"], fields["CommsOpen"] = v, open
		fields["RadioConsoleIDsKnown"], fields["RadioConsoleIDs"] = true, tradeRadioConsoleIDs(g)
		fields["RadioFacilitiesKnown"], fields["RadioFacilities"] = true, tradeRadioFacilities(g)
	}
	return fields, true
}

// tradeQuoteSource is facet 68: home-map TQ01 trade quote queries.
func tradeQuoteSource(at observe.Site) current {
	return func(selector []byte, _ modapi.FamilyMask) observe.Scope {
		if at.ID != 0 {
			return observe.Scope{}
		}
		reqs, ok := nativeObservationQuoteRequests(selector)
		if !ok {
			return observe.Scope{}
		}
		return observe.Scope{
			Full:  nativeObsQuoteSelection | nativeObsQuoteComputed,
			Delta: nativeObsQuoteSelection,
			Rows: picked{len(reqs), func(i int, families modapi.FamilyMask) (map[string]any, bool) {
				fields, _ := observationTradeQuoteFields(at.G, at.M, reqs[i], families)
				return fields, true
			}},
		}
	}
}

func nativeObservationQuoteRequests(input []byte) ([]behavior.TradeQuoteRequest, bool) {
	if len(input) < 13 || len(input) > behavior.TradeQuoteChannelMax ||
		binary.LittleEndian.Uint64(input[:8]) != 0 || string(input[8:12]) != "TQ01" ||
		input[12] == 0 || input[12] > behavior.TradeQuoteSelectionMax {
		return nil, false
	}
	count := int(input[12])
	input = input[13:]
	requests := make([]behavior.TradeQuoteRequest, 0, count)
	for range count {
		if len(input) < 2 {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint16(input[:2]))
		input = input[2:]
		if n < 18 || n > len(input) || input[16] > 1 {
			return nil, false
		}
		requests = append(requests, behavior.TradeQuoteRequest{
			Buyer:  binary.LittleEndian.Uint64(input[:8]),
			Trader: binary.LittleEndian.Uint64(input[8:16]),
			Gift:   input[16] == 1, Offer: string(input[17:n]),
		})
		input = input[n:]
	}
	return requests, len(input) == 0 && behavior.ValidTradeQuoteRequests(requests)
}

// worldSelectionSource is facets 73, 103 and 112: home-map selector queries.
func worldSelectionSource(at observe.Site, facet modapi.FacetID, full modapi.FamilyMask) current {
	return func(selector []byte, _ modapi.FamilyMask) observe.Scope {
		sel, delta := nativeObservationWorldSelection(at.M, facet, selector)
		if sel == nil {
			return observe.Scope{}
		}
		n := len(sel.pairs)
		if facet == modapi.ObservationFacetCaravanRoute {
			n = 1
		}
		return observe.Scope{
			Full:  full,
			Delta: delta,
			Rows: picked{n, func(i int, families modapi.FamilyMask) (map[string]any, bool) {
				fields, _ := sel.fields(at.G, at.M, uint64(i+1), families)
				return fields, true
			}},
		}
	}
}

func nativeObservationWorldSelection(m *game.S1MapState, facet modapi.FacetID, selector []byte) (*nativeWorldSelection, modapi.FamilyMask) {
	if m == nil || game.S1MapId(m) != 0 {
		return nil, 0
	}
	q := &nativeWorldSelection{facet: facet}
	switch facet {
	case modapi.ObservationFacetCaravanRoute:
		if len(selector) != 16 {
			return nil, 0
		}
		member, destination := binary.LittleEndian.Uint64(selector), binary.LittleEndian.Uint64(selector[8:])
		if member == 0 || destination > math.MaxInt32 {
			return nil, 0
		}
		q.member, q.destination = member, int(destination)
		return q, nativeObsWorldSelected
	case modapi.ObservationFacetCommsPreview, modapi.ObservationFacetTradeOrderReadiness:
		if len(selector) == 0 || len(selector)%16 != 0 || len(selector)/16 > 32 {
			return nil, 0
		}
		for len(selector) != 0 {
			q.pairs = append(q.pairs, behavior.TradeOrderPair{Pawn: binary.LittleEndian.Uint64(selector), Target: binary.LittleEndian.Uint64(selector[8:])})
			selector = selector[16:]
		}
		if !validSocialPairs(q.pairs) {
			return nil, 0
		}
		if facet == modapi.ObservationFacetCommsPreview {
			return q, nativeObsWorldSelected
		}
		// Order is derived from the live target and absent when unknown, so
		// selection is not constant across ticks for TradeOrderReadiness.
		return q, 0
	}
	return nil, 0
}
