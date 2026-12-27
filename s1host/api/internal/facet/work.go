// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/haulread"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/care"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// HomeReaches keeps the distances from home per map, for the host that owns
// the game: most rows of a facet ask for them.
type HomeReaches map[uint32]*haulread.HomeReachCache

// HomeReach is the cache of one map.
func (r HomeReaches) HomeReach(id uint32) *haulread.HomeReachCache {
	c := r[id]
	if c == nil {
		c = &haulread.HomeReachCache{}
		r[id] = c
	}
	return c
}

// miningHomeBFS is the way from home over the current map. A game whose host
// keeps no HomeReaches pays for a flood each time.
func miningHomeBFS(g *game.Game) *haulread.HomeReachCache {
	c := &haulread.HomeReachCache{}
	m := game.S1CurrentMap(g)
	if h, ok := game.S1HostOf(g).(interface {
		HomeReach(id uint32) *haulread.HomeReachCache
	}); ok {
		c = h.HomeReach(game.S1MapId(m))
	}
	x, y := game.S1Home(g)
	return c.Get(game.S1MapGrid(m), game.S1MapStructVer(m), x, y)
}

// behaviorNativeMapWorkSupply is the hauling and building work of the map.
func behaviorNativeMapWorkSupply(g *game.Game) (out behavior.NativeMapWork) {
	m := game.S1CurrentMap(g)
	reserve := game.S1MapReserve(m)
	for _, fid := range game.S1MapFrameIDs(m) {
		fr := game.S1MapFrames(m).Ref(fid)
		if fr == nil || game.S1Fogged(g, fr.X, fr.Y) || !fr.Ready() || game.S1ReplacedStanding(g, *fr) != 0 || game.S1CrateFrame(g, *fr) {
			continue
		}
		if _, taken := reserve.EntityOwner(fid); !taken {
			out.FramesReady = true
			break
		}
	}
	supply := haulread.Supply(mapSupplyHost{g})
	out.LooseCount, out.FrameMaterialMissing = supply.LooseCount, supply.FrameMaterialMissing
	if !supply.CanSupply {
		return out
	}
	game.S1OnPostponedCopy(g, func() {
		out.FrameSupply = slices.ContainsFunc(game.S1MapPawnIDs(m), func(id entity.EntityID) bool { return canDeliver(g, id) })
	})
	return out
}

// canDeliver reports that id is free to bring material to a frame and has a
// plan for it inside its area.
func canDeliver(g *game.Game, id entity.EntityID) bool {
	if !game.S1StandingPawn(g, id) || game.S1Drafted(g, id) || game.S1Breaking(g, id) || game.S1Asleep(g, id) {
		return false
	}
	pr := game.S1PrioOf(g, id)
	if pr[work.Construct] == 0 && pr[work.Haul] == 0 {
		return false
	}
	pos, ok := game.S1MapPositions(game.S1CurrentMap(g)).Get(id)
	if !ok {
		return false
	}
	rec, shares, planned := game.S1PlanDelivery(g, id, pos)
	return planned && len(shares) > 0 && game.S1AreaAllows(g, id, rec.TX, rec.TY) && game.S1Reachable(g, id, rec.TX, rec.TY)
}

// nativeMapWorkCareAt is the feeding, tending and warden work one person of
// map m makes at tick now. There are no slaves until their branch is in.
func nativeMapWorkCareAt(g *game.Game, m *game.S1MapState, id entity.EntityID, now uint64) (out behavior.NativeMapWork) {
	if m == nil || id == 0 {
		return
	}
	prev := game.S1CurrentMap(g)
	game.S1SetMap(g, m)
	defer func() { game.S1SetMap(g, prev) }()
	tend := game.S1Care(g)
	feed := func() {
		if care.S1FeedingDue(tend.Feed, id) {
			out.FeedDue++
		}
	}
	if _, resident := slices.BinarySearch(game.S1MapPawnIDs(m), id); resident {
		feed()
	}
	if _, stranger := slices.BinarySearch(game.S1MapRaiderIDs(m), id); !stranger {
		return
	}
	if game.S1Visitor(g, id) {
		feed()
	}
	prison := game.S1Prison(g)
	if prison.Is(id) && game.S1NeedsTending(g, id) {
		out.PrisonerDoctorDue++
	}
	if coreview.PrisonDueAt(prison, id, now) {
		out.WardenDue++
		return
	}
	if !tend.PrisonBeds.Lying(id) || tend.Carry.Carrier(id) != 0 || tend.BeingCaptured(id) {
		return
	}
	if _, held := game.S1MapReserve(m).EntityOwner(id); held {
		return
	}
	if pos, ok := game.S1MapPositions(m).Get(id); ok {
		if _, found := prisonBedFor(g, id, pos); found {
			out.WardenDue++
		}
	}
	return
}
