// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/facet"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// nativeReadView is the read of one moment: a tick, a viewed map and a state of
// the game. Everything it returns belongs to the caller. It has the maps, the
// clock, the rosters and the goods; facets are read through ChangesSince, and
// the optional readers of behavior come with the slices that read them.
type nativeReadView struct {
	host       *Runner
	tick       uint64
	generation uint64
	revision   uint64
	selected   game.MapID
	mapInfo    []behavior.MapInfo
	mapsLoaded bool
	perMap     map[uint32]*mapRead
}

type mapRead struct {
	items       []game.ItemView
	itemsLoaded bool
	itemIndex   map[uint64]int
}

func (h *Runner) read() behavior.ReadView { return h.newReadView() }

func (h *Runner) newReadView() *nativeReadView {
	return &nativeReadView{host: h, tick: uint64(h.g.Tick()), generation: h.readGeneration,
		selected: h.g.ViewedMap(), revision: game.S1ViewGen(h.g)}
}

// readForTick is the one view all callbacks of a moment share.
func (h *Runner) readForTick(uint64) behavior.ReadView {
	if !h.onTickRead.valid() {
		h.invalidateTickProbe()
		h.onTickRead = h.newReadView()
	}
	return h.onTickRead
}

func (h *Runner) invalidateTickProbe() {
	h.onTickRead = nil
	h.readGeneration++
}

func (v *nativeReadView) valid() bool {
	return v != nil && v.generation == v.host.readGeneration && v.tick == uint64(v.host.g.Tick()) &&
		v.selected == v.host.g.ViewedMap() && v.revision == game.S1ViewGen(v.host.g)
}

func (v *nativeReadView) loadMaps() {
	if !v.valid() || v.mapsLoaded {
		return
	}
	v.mapsLoaded = true
	g := v.host.g
	for _, m := range g.Maps() {
		info := behavior.MapInfo{ID: uint32(m.ID), Kind: m.Kind, Tile: m.Tile, Residents: m.Colonists, Threat: m.Threat}
		v.onMap(info.ID, func() {
			info.Biome, info.Width, info.Height = biome.DefOf(game.S1MapBiome(game.S1CurrentMap(g))).Key, g.Width(), g.Height()
		})
		v.mapInfo = append(v.mapInfo, info)
	}
}

// onMap runs fn with the open map id current. The viewed map stays.
func (v *nativeReadView) onMap(id uint32, fn func()) bool {
	g := v.host.g
	m := game.S1MapByID(g, id)
	if m == nil {
		return false
	}
	cur := game.S1CurrentMap(g)
	game.S1SetMap(g, m)
	defer game.S1SetMap(g, cur)
	fn()
	return true
}

func (v *nativeReadView) withMap(id uint32, fn func()) bool { return v.valid() && v.onMap(id, fn) }

// Probe is nil: the on-demand readers come with the facet slices.
func (v *nativeReadView) Probe() behavior.Probe { return nil }

// PawnIDs lists the residents and strangers of a map, both rosters in order.
func (v *nativeReadView) PawnIDs(id uint32) (out []uint64) {
	v.withMap(id, func() {
		m := game.S1CurrentMap(v.host.g)
		for _, ids := range [2][]entity.EntityID{game.S1MapPawnIDs(m), game.S1MapRaiderIDs(m)} {
			for _, id := range ids {
				out = append(out, uint64(id))
			}
		}
	})
	return out
}

func (v *nativeReadView) itemValue(it game.ItemView) behavior.Item {
	g, id := v.host.g, uint64(it.ID)
	out := behavior.Item{ID: id, Kind: it.Kind, Count: it.Qty, X: it.X, Y: it.Y, Forbidden: it.Forbidden, Unclaimed: it.Unclaimed,
		HaulMarked: it.HaulMarked, Carried: it.Carried, Rotten: it.Rotten, Urgent: it.Urgent, FreshDays: it.FreshDays,
		StoragePiece: it.Store, StorageSlot: it.Slot}
	st, free, zone, stored, ok := facet.BehaviorItemStockFacts(g, id)
	if !ok {
		return out
	}
	out.Carrier = uint64(st.Carrier)
	out.ItemStorageFacts = facet.BehaviorItemStorageFacts(g, st)
	if out.IsAnimalCorpse = coreview.KindIsAnimalCorpse(st.Kind); out.IsAnimalCorpse {
		out.Kind = st.Kind.String() // the row's Kind is a display name, such as "deer corpse"
	}
	out.Food, out.Nutrition, out.Reserved = st.Kind.Nutrition() > 0, st.Kind.Nutrition(), free < st.Qty
	out.FreeCount, out.ReservedCount, out.StorageZone, out.Stored = free, st.Qty-free, zone, stored
	out.Condition, out.DiedAt = conditionOf(st), st.DiedAt
	out.RotElapsed, out.RotShelf, out.RotPermille = rotOf(st)
	return out
}

// ChangesSince reads facet changes of one map, or answers Unknown for all that
// was asked when the view is out of date or nothing observes the game.
func (v *nativeReadView) ChangesSince(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	if o := v.observation(); o != nil {
		return o.ChangesSince(mapID, epoch, cursor, reads, budget)
	}
	return unknownBatch(mapID, reads)
}

// ChangesSinceTyped is ChangesSince with Go values in the rows.
func (v *nativeReadView) ChangesSinceTyped(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	if o := v.observation(); o != nil {
		return o.ChangesSinceTyped(mapID, epoch, cursor, reads, budget)
	}
	return unknownBatch(mapID, reads)
}

// ChangesSinceBudgeted is the read of a host that was granted larger pages.
func (v *nativeReadView) ChangesSinceBudgeted(q modapi.ObservationQueryRequest, pageBytes, pageCeiling uint32, typed bool) modapi.ChangeBatch {
	if o := v.observation(); o != nil {
		return o.ChangesSinceBudgeted(q, pageBytes, pageCeiling, typed)
	}
	return unknownBatch(q.MapID, q.Reads)
}

// BeginObservationAcquisition opens the scratch of one provider callback.
func (v *nativeReadView) BeginObservationAcquisition() func() {
	if o := v.observation(); o != nil {
		return o.BeginAcquisition()
	}
	return func() {}
}

func (v *nativeReadView) observation() Observation {
	if !v.valid() {
		return nil
	}
	return v.host.src.Observation
}

func unknownBatch(mapID uint32, reads []modapi.FacetFamilies) modapi.ChangeBatch {
	out := modapi.ChangeBatch{MapID: mapID, Unknown: make([]modapi.FamilyMask, len(reads))}
	for i, r := range reads {
		out.Unknown[i] = r.Families
	}
	return out
}

var (
	_ behavior.ReadView                         = (*nativeReadView)(nil)
	_ behavior.ItemReadView                     = (*nativeReadView)(nil)
	_ modapi.ObservationTypedChangesReadView    = (*nativeReadView)(nil)
	_ modapi.ObservationBudgetedChangesReadView = (*nativeReadView)(nil)
)
