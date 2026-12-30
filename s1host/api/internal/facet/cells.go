// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/orders"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/roof"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

func (q *nativeFacilityGroundSelection) load(g *game.Game, m *game.S1MapState, i int, mask modapi.FamilyMask) bool {
	if i < 0 || i >= len(q.cells) {
		return false
	}
	entry := q.rows[i]
	mask &^= entry.loaded
	if mask == 0 {
		return true
	}
	previous := game.S1CurrentMap(g)
	game.S1SetMap(g, m)
	defer func() { game.S1SetMap(g, previous) }()
	c := q.cells[i]
	r := &entry.value
	r.Cell = c
	x, y := c.X, c.Y
	if mask&nativeObsGroundOccupancy != 0 {
		if ids := game.S1IndexesGround(game.S1MapIdx(m)).Loose(*game.S1NewHaulHostG(g), x, y); len(ids) > 0 {
			r.FirstLoose = uint64(ids[0])
		}
		if !game.S1Fogged(g, x, y) {
			blocked := false
			r.Plant = uint64(game.S1PlantAtIndexed(g, x, y))
			if p, ok := game.S1MapPlants(m).Get(entity.EntityID(r.Plant)); ok {
				blocked = plantBlocksPlacement(p)
			}
			r.PlantBlocksPlacement = &blocked
		}
	}
	if mask&nativeObsGroundArea != 0 {
		r.Ground.InHome = game.S1InHome(g, y*game.S1MapGrid(m).Width()+x)
		if id, ok := game.S1MapZones(m).At(x, y); ok {
			if z, ok := game.S1MapZones(m).Zone(id); ok {
				r.Ground.Zone, r.Ground.ZoneID = coreview.ZoneKindName(z.Kind), uint64(id)
			}
		}
	}
	if mask&nativeObservationFamily(modapi.ObservationFacetCurrentGroundFacts, "Wood") != 0 {
		r.Wood = behavior.WoodCutFact{}
		r.WoodCutWorkers = make(map[uint64]bool)
		r.GrowCutAllowed = !game.S1Fogged(g, x, y)
		if r.GrowCutAllowed {
			if id, ok := game.S1MapZones(m).At(x, y); ok {
				if z, ok := game.S1MapZones(m).Zone(id); ok && z.Kind == zone.KindGrow {
					r.GrowCutAllowed = !z.NoCut
				}
			}
			id := game.S1PlantAtIndexed(g, x, y)
			if p, ok := game.S1MapPlants(m).Get(id); ok && observationPlantVisible(m, &p) && isWoodCensusPlant(p) {
				var owner entity.EntityID
				if game.S1MapReserve(m) != nil {
					owner, _ = game.S1MapReserve(m).EntityOwner(id)
				}
				r.Wood = behavior.WoodCutFact{
					ID: uint64(id), Species: p.Species.String(), X: p.X, Y: p.Y,
					Tree: orders.Tree(p), Mature: p.Ripe(), Choppable: orders.Choppable(p),
					Cut: p.Cut, ClaimOwner: uint64(owner), WoodYield: p.WoodYield(), CutWork: plant.DefOf(p.Species).CutWork,
				}
				for _, pawn := range game.S1MapPawnIDs(m) {
					if !game.S1StandingPawn(g, pawn) || !game.S1Colonist(g, pawn) || game.S1Visitor(g, pawn) || game.S1Prison(g).Is(pawn) ||
						game.S1Draft(g)[pawn] || game.S1Breaking(g, pawn) || game.S1OrderDue(g, pawn) || len(game.S1OrderQueue(g)[pawn]) != 0 {
						continue
					}
					j, _ := game.S1MapJobs(m).Get(pawn)
					source := behaviorJobSource(g, pawn, j)
					if j.Forced || source == "forced" || source == "queued" {
						continue
					}
					for _, fact := range behaviorPawnWorkFacts(g, pawn) {
						if fact.Work == modapi.WorkPlantCut && !fact.Incapable {
							r.WoodCutWorkers[uint64(pawn)] = fact.Enabled && fact.Priority > 0
							break
						}
					}
				}
			}
		}
	}
	if mask&nativeObservationFamily(modapi.ObservationFacetCurrentGroundFacts, "MiningSite") != 0 {
		q.readRooms(g, m, func() {
			home := miningHomeBFS(g)
			r.MiningSite = nativeResourceMineInput(g, home, x, y, nativeResourceMineRows).row(x, y)
			r.MiningHome = [2]int{home.HomeX, home.HomeY}
			r.MiningWorkers = make(map[uint64]int)
			r.MiningRoofSafe = minePreservesRoofSupport(g, x, y)
			r.MiningRoof = make([]uint8, 0, 169)
			w, h := game.S1MapGrid(m).Width(), game.S1MapGrid(m).Height()
			for cy := max(0, y-6); cy <= min(h-1, y+6); cy++ {
				for cx := max(0, x-6); cx <= min(w-1, x+6); cx++ {
					r.MiningRoof = append(r.MiningRoof, uint8(game.S1RoofAt(g, cx, cy)))
				}
			}
			if !r.MiningSite.Visible || !r.MiningSite.RockWall || r.MiningSite.Smoothed {
				return
			}
			ore := game.S1MapGeo(m).OreAt(x, y)
			for _, pawn := range game.S1MapPawnIDs(m) {
				if !game.S1StandingPawn(g, pawn) || !game.S1Colonist(g, pawn) || game.S1Visitor(g, pawn) || game.S1Prison(g).Is(pawn) ||
					game.S1Draft(g)[pawn] || game.S1Breaking(g, pawn) || game.S1OrderDue(g, pawn) || len(game.S1OrderQueue(g)[pawn]) != 0 ||
					!game.S1AreaAllows(g, pawn, x, y) {
					continue
				}
				j, _ := game.S1MapJobs(m).Get(pawn)
				source := behaviorJobSource(g, pawn, j)
				if j.Forced || source == "forced" || source == "queued" {
					continue
				}
				for _, fact := range behaviorPawnWorkFacts(g, pawn) {
					if fact.Work != modapi.WorkMine || fact.Incapable || !fact.Enabled || fact.Priority <= 0 {
						continue
					}
					if _, _, reachable := game.S1ReachableSpot(g, pawn, x, y); !reachable {
						break
					}
					n := 0
					if ore == geology.NoOre {
						if game.S1MiningYieldPermil(g, pawn) > 0 {
							n = r.MiningSite.ChunkCount
						}
					} else {
						n = miningYieldAmount(g, pawn, game.S1DiffYield(g, game.DiffMine, game.OreYield[ore]))
					}
					if n > 0 {
						r.MiningWorkers[uint64(pawn)] = n
					}
					break
				}
			}
		})
	}
	if mask&nativeObsGroundPenMembership != 0 {
		protected, ok := false, true
		game.S1ReadPens(g, func() {
			for _, id := range game.S1PenMarkers(g) {
				pen := game.S1PenRegion(g, id)
				if pen == nil {
					ok = false
					return
				}
				if (game.S1PenCacheX(pen) == x && game.S1PenCacheY(pen) == y) || game.S1InPenCells(g, pen, x, y) {
					protected = true
					break
				}
			}
		})
		if !ok {
			return false
		}
		r.PenProtected = &protected
	}
	if mask&nativeObservationFamily(modapi.ObservationFacetCurrentGroundFacts, "WorkPawns") != 0 {
		q.readRooms(g, m, func() {
			r.WorkPawns = make([]uint64, 0)
			forEachNativeAccessPawn(g, func(id entity.EntityID) {
				if game.S1InArea(g, id, x, y) && game.S1Reachable(g, id, x, y) {
					r.WorkPawns = append(r.WorkPawns, uint64(id))
				}
			})
			reserved := false
			if game.S1MapReserve(m) != nil {
				_, reserved = game.S1MapReserve(m).TileOwner(x, y)
			}
			r.TileReserved = &reserved
		})
	}
	if mask&nativeObsGroundTerrain != 0 {
		t := game.S1MapTerr(m).At(x, y)
		r.Ground.Terrain, r.Ground.Walkable = t.String(), game.S1ColonistGrid(g).Walkable(x, y)
		r.Ground.Rock, r.Ground.Water = terrain.IsRockWall(t), terrain.IsWater(t)
		r.Ground.TerrainWalkable, r.Ground.Fogged = BehaviorTerrainWalkable(g, x, y), game.S1Fogged(g, x, y)
		r.Ground.Smoothable = t == terrain.Rock || t == terrain.Stone
	}
	if mask&nativeObsGroundZoneEligibility != 0 {
		r.GrowRefusal, r.StockpileRefusal = g.ZoneRefusal("grow", x, y), g.ZoneRefusal("stockpile", x, y)
		r.DumpRefusal, r.PenRefusal = g.ZoneRefusal("dump", x, y), g.ZoneRefusal("pen", x, y)
	}
	roomMask := mask & (nativeObsGroundRoof | nativeObsGroundRoom | nativeObsGroundFertility | nativeObsGroundTemperature)
	if roomMask != 0 {
		q.readRooms(g, m, func() {
			if mask&nativeObsGroundRoof != 0 {
				rc := game.S1RoofAt(g, x, y)
				r.Ground.Roofed, r.Ground.RoofSupported = rc.Roofed(), rc.Has(roof.Supported)
				r.Ground.RoofPlanBuild, r.Ground.RoofPlanRemove, r.Ground.RoofNoAuto = rc.Has(roof.PlanBuild), rc.Has(roof.PlanRemove), rc.Has(roof.NoAuto)
			}
			if mask&nativeObsGroundRoom != 0 {
				r.Ground.Room = game.S1RoomAt(g, x, y)
			}
			if mask&nativeObsGroundFertility != 0 {
				r.Ground.Fertility, r.Ground.SeasonGrowable, r.Ground.Growable = BehaviorSoilFacts(g, x, y)
			}
			if mask&nativeObsGroundTemperature != 0 {
				r.Temperature = g.TemperatureAt(x, y)
			}
		})
	}
	entry.loaded |= mask
	if q.rows == nil {
		q.rows = make(map[int]nativeFacilityGroundRow)
	}
	q.rows[i] = entry
	return true
}
