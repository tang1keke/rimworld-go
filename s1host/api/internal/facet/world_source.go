// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/binary"

	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

// readable are the families of a facet that somebody can answer.
func readable(facet modapi.FacetID) modapi.FamilyMask {
	return modapi.ObservationFamilyMask(facet) &^ Unknown(facet)
}

// worldGroups are the visits, the trade and the caravans.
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
				tradeStateSource(at),
				tradeQuoteSource(at),
				worldSelectionSource(at, modapi.ObservationFacetCaravanRoute, nativeObsWorldSelected|nativeObsWorldComputed),
				worldSelectionSource(at, modapi.ObservationFacetTradeOrderReadiness, nativeObsWorldSelected|nativeObsWorldComputed|nativeObsWorldTradeRoute|nativeObsWorldTradePreview),
				worldSelectionSource(at, modapi.ObservationFacetCommsPreview, nativeObsWorldSelected|nativeObsWorldComputed),
			}
		},
	}
}

// visitsWorld is facet 10. It is read anew each time, but for the two selectors
// with changes: where one person is, and the people stashed on this map. Those
// have a log of their own, for somebody who enters or leaves the stash is not
// new or gone elsewhere.
type visitsWorld struct {
	at            observe.Site
	people, stash compared
}

func openVisitsWorld(at observe.Site, log *observe.Log) *visitsWorld {
	return &visitsWorld{
		at: at,
		people: compared{
			facet: modapi.ObservationFacetVisitsWorld,
			log:   log,
			ids: func() (ids []uint64) {
				for id, ok := observationWorldNext(at.G, nativeObsWorldPawnMask, 0); ok; id, ok = observationWorldNext(at.G, nativeObsWorldPawnMask, id) {
					ids = append(ids, id)
				}
				return ids
			},
			read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
				return observationWorldPawnFields(at.G, id, families)
			},
		},
		stash: compared{
			facet: modapi.ObservationFacetVisitsWorld,
			log:   log.Selection(),
			ids:   func() []uint64 { return worldStashIDs(at.G, at.ID) },
			read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
				if !observationWorldStashPresent(at.G, at.ID, entity.EntityID(id)) {
					return nil, false
				}
				return observationWorldPawnFields(at.G, id, families)
			},
		},
	}
}

func (w *visitsWorld) Follow(families modapi.FamilyMask) {
	w.people.Follow(families & nativeObsWorldPawnPresence)
	w.stash.Follow(families & modapi.ObservationWorldStashStableFamilies())
}

func (w *visitsWorld) Refresh(families modapi.FamilyMask) {
	w.people.Refresh(families & nativeObsWorldPawnPresence)
	w.stash.Refresh(families & modapi.ObservationWorldStashStableFamilies())
}

func (w *visitsWorld) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	switch {
	case len(selector) == 0:
		return observe.Scope{Full: readable(modapi.ObservationFacetVisitsWorld), Rows: worldRows{w.at, asked &^ Unknown(modapi.ObservationFacetVisitsWorld)}}
	case modapi.IsObservationWorldStashSelector(selector):
		var bind []byte
		for _, id := range w.stash.ids() {
			bind = binary.LittleEndian.AppendUint64(bind, id)
		}
		return observe.Scope{
			Full:  nativeObsWorldPawnMask,
			Binds: []observe.Bind{{Families: nativeObsWorldPawnMask, Value: string(bind)}},
			Rows:  w.stash.rows(),
		}
	case modapi.IsObservationWorldStashStableSelector(selector):
		stable := modapi.ObservationWorldStashStableFamilies()
		return observe.Scope{Full: stable, Delta: stable, Log: w.stash.log, Rows: w.stash.rows()}
	}
	if id, ok := modapi.DecodeObservationWorldPersonSelector(selector); ok {
		return observe.Scope{Full: nativeObsWorldPawnPresence, Delta: nativeObsWorldPawnPresence, Rows: worldPerson{w.people.rows(), id}}
	}
	return observe.Scope{}
}

// worldRows are the people who are on no map and one row of the world.
type worldRows struct {
	at    observe.Site
	asked modapi.FamilyMask
}

func (r worldRows) Next(after uint64) (uint64, bool) {
	return observationWorldNext(r.at.G, r.asked, after)
}

func (worldRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return nativeObservationWorldRowMask(id, asked)
}

func (r worldRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	return observationWorldFields(r.at.G, r.at.M, id, families)
}

// worldPerson is one of the people.
type worldPerson struct {
	observe.Rows
	id uint64
}

func (r worldPerson) Has(id uint64) bool { return id == r.id }

func (r worldPerson) Next(after uint64) (uint64, bool) {
	return r.id, after < r.id
}

func worldStashIDs(g *game.Game, mapID uint32) (ids []uint64) {
	for id, ok := observationWorldStashNext(g, mapID, 0); ok; id, ok = observationWorldStashNext(g, mapID, id) {
		ids = append(ids, id)
	}
	return ids
}

// tradeStateSource is facet 67: the goods of the map and its radio.
func tradeStateSource(at observe.Site) current {
	return func(selector []byte, _ modapi.FamilyMask) observe.Scope {
		if len(selector) != 0 {
			return observe.Scope{}
		}
		return observe.Scope{Full: readable(modapi.ObservationFacetTradeState), Rows: picked{1, func(_ int, families modapi.FamilyMask) (map[string]any, bool) {
			return observationTradeStateFields(at.G, at.M, families)
		}}}
	}
}

// tradeQuoteSource is facet 68: quotes. The reader answers on the home map only.
func tradeQuoteSource(at observe.Site) current {
	return func(selector []byte, _ modapi.FamilyMask) observe.Scope {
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

// worldSelectionSource is facets 73, 103 and 112, on the home map only.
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
