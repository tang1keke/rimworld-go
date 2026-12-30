// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/historyjournal"
	"rimworld-go/api/internal/lister"
	"rimworld-go/api/internal/nativeview"
	"rimworld-go/api/internal/raidindex"
	"rimworld-go/api/internal/workfacts"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/animalview"
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// behaviorJobSource says who started pawn id's job j.
func behaviorJobSource(g *game.Game, id entity.EntityID, j job.Record) string {
	queued := false
	if h, ok := game.S1HostOf(g).(interface {
		QueuedOrder(entity.EntityID) bool
	}); ok {
		queued = h.QueuedOrder(id)
	}
	return behavior.JobSource(j.Kind != job.None && j.State != job.Idle, j.Forced, queued)
}

func (h rosterSocial) Events(id entity.EntityID) []historyjournal.SocialEntry {
	s := game.S1Soc(h.g)
	if s == nil {
		return nil
	}
	logs := game.S1SocialStateLogs(s)[id]
	if len(logs) == 0 {
		return nil
	}
	out := make([]historyjournal.SocialEntry, len(logs))
	for i, e := range logs {
		out[i] = historyjournal.SocialEntry{
			Tick: e.Tick, Kind: historyjournal.Kind(e.Kind), A: e.A, B: e.B, Topic: e.Topic,
		}
	}
	return out
}

func (h rosterSocial) LastEvent(id entity.EntityID) (historyjournal.SocialEntry, bool) {
	s := game.S1Soc(h.g)
	if s == nil {
		return historyjournal.SocialEntry{}, false
	}
	logs := game.S1SocialStateLogs(s)[id]
	if len(logs) == 0 {
		return historyjournal.SocialEntry{}, false
	}
	e := logs[len(logs)-1]
	return historyjournal.SocialEntry{
		Tick: e.Tick, Kind: historyjournal.Kind(e.Kind), A: e.A, B: e.B, Topic: e.Topic,
	}, true
}

func observationTacticalAnimalView(g *game.Game, id entity.EntityID, mask modapi.FamilyMask) (game.AnimalView, bool) {
	m := game.S1CurrentMap(g)
	if !observationAnimalListed(m, id) {
		return game.AnimalView{}, false
	}
	a, ok := game.S1MapAnimals(m).Get(id)
	if !ok || a.Dead() {
		return game.AnimalView{}, false
	}
	pos, ok := game.S1MapPositions(m).Get(id)
	if !ok || game.S1Fogged(g, pos.X, pos.Y) {
		return game.AnimalView{}, false
	}
	now := uint64(game.S1Clock(g).Now())
	if !combat.S1StrikesFoeID(game.S1MapCombat(m).Strikes, id, now) {
		return game.AnimalView{}, false
	}
	av := animalview.Live(id, a, pos.X, pos.Y, animalview.Female(id, a), true, game.S1RageOf(g).ChaseTarget(a), now)
	av.Downed = a.Downed
	av.Sleeping = game.S1LyingDown(a)
	av.Mech = animal.IsMech(a.Species)
	if mask&(1<<12) != 0 {
		game.S1FillAnimalNeeds(g, &av, a)
		if line := game.S1ChargeLine(g, a); line != "" {
			av.State = line
		}
	}
	game.S1FillDormantView(&av, a)
	return av, true
}

// behaviorPenViews maps the core's mapview.PenView rows into the contract type
// inside S1ReadPens so cold pen state is never committed by a read.
func behaviorPenViews(g *game.Game) []behavior.PenView {
	var out []behavior.PenView
	game.S1ReadPens(g, func() {
		rows := game.S1PenViews(g)
		if len(rows) == 0 {
			return
		}
		out = make([]behavior.PenView, len(rows))
		for i, p := range rows {
			var troughs []entity.EntityID
			if c := game.S1PenRegion(g, p.ID); c != nil {
				troughs = slices.Clone(game.S1PenTroughs(g, p.ID, c))
			}
			out[i] = behavior.PenView{
				ID:           p.ID,
				X:            p.X,
				Y:            p.Y,
				Name:         p.Name,
				Enclosed:     p.Enclosed,
				Bits:         slices.Clone(p.Bits),
				Settings:     behaviorPenSettings(p.Settings),
				Animals:      p.Animals,
				Troughs:      troughs,
				GrazePerDay:  p.GrazePerDay,
				DemandPerDay: p.DemandPerDay,
				TroughStock:  p.TroughStock,
			}
		}
	})
	return out
}

// itemTotals sums visible loose stacks into host-owned counters.
type itemTotals struct {
	Food, Wood, Stone, Steel, Silver, Gold int
	Nutrition                              int
	FoodBy                                 [256]int
	FoodHas                                [256]bool
}

func (t *itemTotals) Add(st item.Stack) {
	if st.Carrier != 0 {
		return
	}
	switch {
	case st.Kind.IsFood():
		t.Food += st.Qty
		t.FoodBy[st.Kind] += st.Qty
		t.FoodHas[st.Kind] = true
		t.Nutrition += coreview.GroundFoodNutrition(st)
	case st.Kind == item.Wood:
		t.Wood += st.Qty
	case item.IsStoneBlocks(st.Kind) || st.Kind == item.Stone:
		t.Stone += st.Qty
	case st.Kind == item.Steel:
		t.Steel += st.Qty
	case st.Kind == item.Silver:
		t.Silver += st.Qty
	case st.Kind == item.Gold:
		t.Gold += st.Qty
	}
}

type nativeWorkEntities struct{ g *game.Game }

func (h nativeWorkEntities) BehaviorReadFrames() []game.FrameView {
	return game.S1FrameViews(h.g)
}

func (h nativeWorkEntities) BehaviorReadBuildings() []game.BuildingView {
	if h.g == nil || game.S1CurrentMap(h.g) == nil {
		return nil
	}
	var out []game.BuildingView
	readBehaviorConstructionRooms(h.g, func() { out = game.S1BuildingViews(h.g) })
	return out
}

func (h nativeWorkEntities) BehaviorReadPlants() []game.PlantView {
	return game.S1PlantViews(h.g)
}

func (h nativeWorkEntities) BehaviorReadAnimals() []game.AnimalView {
	return game.S1AnimalViews(h.g)
}

// NativeRead binds the current map's native owners to a request-scoped port.
func NativeRead(g *game.Game) nativeview.Owner {
	return nativeview.Owner{
		IDs:           func() lister.Sources { return listerSources(g) },
		PensOf:        func() []behavior.PenView { return behaviorPenViews(g) },
		ZonesOf:       func() []game.ZoneView { return game.S1ZoneViews(g) },
		RoomsOf:       func() []game.RoomView { return behaviorRoomViewsReadOnly(g) },
		LandingOf:     func() [2]int { x, y := game.S1LandingSpot(g); return [2]int{x, y} },
		HomeOf:        func() []uint8 { var v game.WorldView; game.S1FillHomeView(g, &v); return v.Home },
		ResearchOf:    func() ([]game.ResearchView, map[string]string) { return game.S1Lab(g).Lists(game.S1ViewCacheOn(game.S1MapViews(game.S1CurrentMap(g)))) },
		PowerNetsOf:   func() []game.PowerNetView { return behaviorPowerNetsReadOnly(g) },
		FiresOf:       func() []game.FireView { var v game.WorldView; game.S1FillFireView(g, &v); return v.Fires },
		SnowOf:        func() []uint8 { return game.S1SnowOf(g).View().Snow },
		SnowClearOf:   func() []uint8 { return game.S1SnowOf(g).View().Clear },
		OutdoorTempOf: func() int { return int(game.S1MapClimate(game.S1CurrentMap(g)).Outdoor(game.S1Clock(g).Now())) },
		TerrainOf:     func() ([]terrain.Type, int) { t := game.S1MapTerr(game.S1CurrentMap(g)); return t.Cells, t.W },
		StoneAt:       func(x, y int) geology.Stone { return game.S1StoneAt(g, x, y) },
		OreAt:         func(x, y int) geology.Ore { return game.S1MapGeo(game.S1CurrentMap(g)).OreAt(x, y) },
		Fogged:        func(x, y int) bool { return game.S1Fogged(g, x, y) },
		MineAt:        func(x, y int) bool { return game.S1MapMines(game.S1CurrentMap(g))[[2]int{x, y}] },
		WorkEntities:  nativeWorkEntities{g},
		MinesOf:       func() [][2]int { return game.S1MineList(g) },
		Lists: nativeview.Listers{
			Buildings: func() []game.BuildingView {
				m := game.S1CurrentMap(g)
				return workfacts.Buildings(game.S1MapBldgs(m), game.S1Craft(g).Bills.AppendViews, func(x, y int) bool { return game.S1Fogged(g, x, y) })
			},
			Plants: func() []game.PlantView {
				m := game.S1CurrentMap(g)
				return workfacts.Plants(game.S1MapPlants(m), func(x, y int) bool { return game.S1Fogged(g, x, y) })
			},
			WorkAnimals: func() []game.AnimalView {
				strikes := game.S1MapCombat(game.S1CurrentMap(g)).Strikes
				return animalViewsOf(g, func(id entity.EntityID, a animal.State, n uint64) bool {
					return combat.S1StrikesFoeID(strikes, id, n) || a.Designated || a.TameMark || game.S1NeedsVet(g, id, &a, n)
				})
			},
			ThreatAnimals: func() []game.AnimalView {
				strikes := game.S1MapCombat(game.S1CurrentMap(g)).Strikes
				return animalViewsOf(g, func(id entity.EntityID, _ animal.State, n uint64) bool {
					return combat.S1StrikesFoeID(strikes, id, n)
				})
			},
			HostileAnimal: func() bool {
				m := game.S1CurrentMap(g)
				strikes := game.S1MapCombat(m).Strikes
				for range lister.ThreatAnimalIDs(game.S1MapAnimalIDs(m), uint64(game.S1Clock(g).Now()), game.S1MapAnimals(m).Get, func(id entity.EntityID, _ animal.State, n uint64) bool { return combat.S1StrikesFoeID(strikes, id, n) }, game.S1MapPositions(m), func(x, y int) bool { return game.S1Fogged(g, x, y) }) {
					return true
				}
				return false
			},
			HostileBuilding: func() bool {
				return workfacts.HostileBuilding(game.S1MapBldgs(game.S1CurrentMap(g)), func(x, y int) bool { return game.S1Fogged(g, x, y) })
			},
			HostileRaider: func() bool {
				m := game.S1CurrentMap(g)
				return raidindex.Any(game.S1MapRaiderIDs(m), func(id entity.EntityID) bool {
					return !game.S1Prison(g).Is(id) && !game.S1MapRaiders(m)[id].Leaving
				})
			},
		},
		GrassCutCount: func() int { return len(game.S1GrassStateCut(game.S1MapGrass(game.S1CurrentMap(g)))) },
		FoodNutrition: func() int {
			var totals itemTotals
			m := game.S1CurrentMap(g)
			for _, id := range game.S1MapItemIDs(m) {
				if st, ok := game.S1MapStacks(m).Get(id); ok && !game.S1Fogged(g, st.X, st.Y) {
					totals.Add(st)
				}
			}
			return totals.Nutrition
		},
		DietDays: func(nutrition int) int {
			v := game.WorldView{FoodDays: nutrition}
			game.S1FillDietView(g, &v)
			return v.FoodDays
		},
		ArrivalCount: func() int { return len(game.S1MapRaid(game.S1CurrentMap(g)).Pods.Views(nil)) },
	}
}
