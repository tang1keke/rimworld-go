// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/postpone"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/gameplay"
	"slices"

	"rimworld-go/internal/application/game/crops"
	"rimworld-go/internal/application/game/diet"
	"rimworld-go/internal/application/game/furnish"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/trait"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
)

// SowWork is the labour to sow one cell of a growing zone.
const SowWork = 20

// CropID is the command value (Command.Build) for a crop name.
func CropID(name string) (uint8, bool) { return crops.ID(name) }

// ZoneSpeciesID is the DesignateGrowZone command value (Command.Build) for
// any species a growing zone can sow: crops and trees.
func ZoneSpeciesID(name string) (uint8, bool) { return crops.ZoneID(name) }

func (g *Game) addGrowZone(x1, y1, x2, y2 int, crop uint8) {
	s := plant.Species(crop)
	if !plant.DefOf(s).ZoneSowable() {
		s = plant.Potato
	}
	// plants on cells no zone holds yet: once painted, the ripe ones get
	// their harvest mark (a plant already in a zone keeps the mark, or the
	// cancel, it has)
	minX, minY, maxX, maxY := zone.Normalize(x1, y1, x2, y2)
	fresh := g.unzonedPlantsIn(minX, minY, maxX, maxY) // zone_cmds.go
	g.paintZone(zone.KindGrow, zone.Zone{Crop: uint8(s)}, x1, y1, x2, y2)
	for _, id := range fresh {
		g.markRipeHarvest(id)
	}
}

// sowable reports whether a zone cell can be sown now: empty, fit for
// sowing and not in a zone whose sowing the player turned off (PLAY-020).
// The work giver, forced orders, the order menu and an under-way sow all
// ask it.
func (g *Game) sowable(x, y int) bool {
	if z, in := g.zoneAt(x, y); in && z.NoSow {
		return false
	}
	return g.sowableIgnoringPlant(x, y) && g.plantAt(x, y) == 0
}

// sowableIgnoringPlant is sowable for a cell that may still hold a plant:
// the season, soil, light, walkability and buildings allow sowing once the
// plant is gone (assignZoneClear cuts only on such cells).
func (g *Game) sowableIgnoringPlant(x, y int) bool {
	if basin, _ := g.basinAt(x, y); basin { // FOOD-2: a hydroponic crop on any ground (wiki: Hydroponics basin)
		z, in := g.zoneAt(x, y)
		return in && plant.Hydroponic(plant.Species(z.Crop)) && g.growingSeason(x, y) && g.layerFrameAt(x, y, construction.LayerObject) == 0
	}
	if g.terr.At(x, y).Fertility() <= 0 || !g.grid.Walkable(x, y) || !g.growingSeason(x, y) || !sowLit(g, x, y) {
		return false
	}
	return !g.occupiedAt(x, y) && g.layerBldgAt(x, y, construction.LayerFloor) == 0 &&
		g.layerFrameAt(x, y, construction.LayerObject) == 0 && g.layerFrameAt(x, y, construction.LayerFloor) == 0
}

// zoneAt is the grow zone on tile (x, y).
func (g *Game) zoneAt(x, y int) (zone.Zone, bool) { return g.zoneOf(zone.KindGrow, x, y) }

// wrongForZone: plant p stands where zone z wants its own crop: it was not
// sown by a growing zone (wild plants, ground plants, bushes, trees), or it
// is a crop of another species.
func wrongForZone(p plant.Plant, z zone.Zone) bool {
	return !p.Zone || p.Species != plant.Species(z.Crop)
}

// wildPlant: harvesting plant p is Plant cut work, not Grow (HRV-003): no
// growing zone sowed it and none covers its cell.
func wildPlant(g *Game, p plant.Plant) bool {
	_, in := g.zoneAt(p.X, p.Y)
	return !p.Zone && !in
}

// plantYield is id's Plant Harvest Yield in permille (HRV-005, HRV-008).
func (g *Game) plantYield(id entity.EntityID) int {
	k := keyOf(g.bodies[id]) // body.go: Manipulation and Sight, permille
	return plant.HarvestYieldPermil(int(g.skillOf(id, skPlants).Level), int(k[1])/10, int(k[2])/10)
}

// assignZoneClear sends grower id to cut the nearest plant that stands in
// the way of a growing zone (PLAY-017): a wrong plant (wrongForZone) on a
// cell that could otherwise be sown now. A ripe one is left to the harvest
// (its mark, see markRipeHarvest); one another pawn has reserved, or this
// pawn has put off, is passed over. It is the ordinary cut job, so doCut is
// unchanged and the next assignSow sows the emptied cell. A zone whose
// cutting the player turned off (NoCut) keeps its wrong plants, and their
// cells stay unsown.
func (g *Game) assignZoneClear(id entity.EntityID) bool {
	pos, _ := g.positions.Get(id)
	var tried []entity.EntityID
	for range workTries { // SIM-027: the next nearest plant when one can't be started
		var best entity.EntityID
		bestD := 1 << 30
		g.zones.Each(func(z zone.Zone) bool {
			if z.Kind != zone.KindGrow || z.NoCut {
				return true
			}
			g.zones.EachCell(z.ID, func(x, y int) bool {
				d := pathing.Dist(pos.X, pos.Y, x, y)
				if d >= bestD {
					return true
				}
				pid := g.plantAt(x, y)
				if pid == 0 {
					return true
				}
				p := g.plants.Ref(pid) // read only: nothing below changes the store
				if p == nil || !wrongForZone(*p, z) || p.Harvestable() || !g.sowableIgnoringPlant(x, y) {
					return true
				}
				if _, taken := g.reserve.EntityOwner(pid); taken || slices.Contains(tried, pid) ||
					g.postponedFor(id, job.Cut, pid, 0, 0) {
					return true
				}
				best, bestD = pid, d
				return true
			})
			return true
		})
		if best == 0 {
			return false
		}
		p, _ := g.plants.Get(best)
		if !g.reachable(id, p.X, p.Y) {
			g.postpone(postpone.Key{Pawn: id, Kind: job.Cut, Target: best}, job.Unreachable)
			tried = append(tried, best)
			continue
		}
		if g.startJob(id, job.Record{Kind: job.Cut, Target: best, TX: p.X, TY: p.Y, WorkLeft: plant.DefOf(p.Species).CutWork}) {
			return true
		}
		tried = append(tried, best)
	}
	return false
}

// sowWorkOf is the labour to sow one cell of zone z: its species' own.
func sowWorkOf(z zone.Zone) int {
	if w := plant.DefOf(plant.Species(z.Crop)).SowWork; w > 0 {
		return w
	}
	return SowWork
}

func (g *Game) assignSow(id entity.EntityID) bool {
	if g.assignZoneChop(id) {
		return true // grown zone trees are felled before their cells are resown
	}
	if g.assignZoneClear(id) {
		return true // wrong plants are cut before their cells are sown
	}
	pos, _ := g.positions.Get(id)
	if bid, x, y, work, ok := furnish.NewPots(furnishHost{restBedding{g}}).ToSow(pos.X, pos.Y); ok && g.areaAllows(id, x, y) &&
		!g.postponedFor(id, job.Sow, bid, x, y) && g.reachable(id, x, y) && g.startJob(id, job.Record{Kind: job.Sow, Target: bid, TX: x, TY: y, WorkLeft: work}) {
		return true // A2: a plant pot waiting for its plant (game/furnish)
	}
	var tried [][2]int
	for range workTries { // SIM-027: the next nearest cell when one can't be started
		bestD := 1 << 30
		var bx, by int
		found := false
		g.zones.Each(func(z zone.Zone) bool {
			if z.Kind != zone.KindGrow || z.NoSow || int(g.skillOf(id, skPlants).Level) < plant.DefOf(plant.Species(z.Crop)).MinSkill {
				return true // PLAY-020: sowing turned off; FOOD-2: the crop needs more Plants skill (wiki)
			}
			g.zones.EachCell(z.ID, func(x, y int) bool {
				d := pathing.Dist(pos.X, pos.Y, x, y)
				if d >= bestD || !g.sowable(x, y) {
					return true
				}
				if slices.Contains(tried, [2]int{x, y}) || g.postponedFor(id, job.Sow, 0, x, y) {
					return true
				}
				if _, taken := g.reserve.TileOwner(x, y); !taken {
					bestD, bx, by, found = d, x, y, true
				}
				return true
			})
			return true
		})
		if !found {
			return false
		}
		work := SowWork
		if z, ok := g.zoneAt(bx, by); ok {
			work = sowWorkOf(z)
		}
		if g.startJob(id, job.Record{Kind: job.Sow, TX: bx, TY: by, WorkLeft: work}) {
			return true
		}
		tried = append(tried, [2]int{bx, by})
	}
	return false
}

func (g *Game) doSow(id entity.EntityID, j job.Record) {
	z, ok := g.zoneAt(j.TX, j.TY)
	pots, b := furnish.NewPots(furnishHost{restBedding{g}}), g.bldgs.Ref(j.Target)
	if pot := j.Target != 0; pot && (b == nil || !furnish.Waiting(*b)) || !pot && (!ok || !g.sowable(j.TX, j.TY)) { // A2: or a pot
		j.State, j.Fail = job.Fail, job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	u := g.workProgress(id, skPlants, true) // skills.go
	if u == 0 {
		g.jobs.Set(id, j)
		return
	}
	j.WorkLeft -= u
	if j.WorkLeft > 0 {
		g.jobs.Set(id, j)
		return
	}
	if j.Target != 0 {
		pots.Sow(j.Target) // A2: the pot's plant sprouts
	} else {
		g.clearGrass(j.TX, j.TY) // grass.go: sowing clears it
		if pid, err := g.spawnPlant(plant.Species(z.Crop), j.TX, j.TY, 0); err == nil {
			p, _ := g.plants.Get(pid)
			p.Zone = true
			g.setPlant(pid, p)
			g.notePlantMark(pid) // jobindex.go
		}
	}
	j.State = job.Complete
	g.jobs.Set(id, j)
}

// markRipeHarvest gives plant id its harvest mark when it is ripe on a
// growing-zone cell (PLAY-017): zone crops are harvested through the
// mark, so the overlay shows and "Cancel harvest" holds until the next
// ripening.
func (g *Game) markRipeHarvest(id entity.EntityID) {
	p, ok := g.plants.Get(id)
	if !ok || p.Designated || !p.Harvestable() {
		return
	}
	if _, in := g.zoneAt(p.X, p.Y); !in {
		return
	}
	p.Designated = true
	g.setPlant(id, p)
	g.notePlantMark(id) // jobindex.go
}

// bestFood is the free food stack pawn id would fetch for eater (itself or
// whom it feeds), its tile and optimality (game/diet, FOOD-4: the eater's
// policy, taste and distance; a malnourished eater takes anything).
func (g *Game) bestFood(id, eater entity.EntityID) (best entity.EntityID, bx, by, score int) {
	pos, _ := g.positions.Get(id)
	pick := g.sk.diet.Picker(thoughtsOf(g), eater, body.Malnutrition(g.bodies[eater]) > 0, cannibal(g, eater)).Under(dietEaters{g})
	for _, iid := range g.itemIDs {
		st := g.stacks.Ref(iid) // read only: nothing below changes the store
		if st == nil || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden && !g.breaking(id) || !pick.Takes(st) ||
			g.reserve.FreeFor(id, iid, st.Qty) <= 0 || !g.inArea(id, st.X, st.Y) {
			continue // RES-1: every portion claimed by other eaters; areas.go: outside the allowed area; a break ignores forbidding (STK-AL)
		}
		if s := pick.Score(st, pathing.Dist(pos.X, pos.Y, st.X, st.Y)); best == 0 || s > score || s == score && iid < best {
			// A preferred but unreachable stack must not shadow edible food
			// the pawn can actually fetch. Otherwise startJob fails repeatedly
			// while the read-only food witness correctly finds reachable food.
			if _, reachable := g.pathTo(id, st.X, st.Y); !reachable {
				continue
			}
			best, bx, by, score = iid, st.X, st.Y, s
		}
	}
	return best, bx, by, score
}

// mealFor is what pawn id fetches for eater and its tile: the best food
// stack, or a paste dispenser (paste, its spot) the eater's policy allows
// whose meal scores higher (STO-2).
func mealFor(g *Game, id, eater entity.EntityID) (food entity.EntityID, x, y int, paste bool) {
	best, bx, by, score := g.bestFood(id, eater)
	pick, meal := g.sk.diet.Picker(thoughtsOf(g), eater, body.Malnutrition(g.bodies[eater]) > 0, cannibal(g, eater)).Under(dietEaters{g}), item.Stack{Kind: item.NutrientPasteMeal}
	if !pick.Allows(meal.Kind) || best != 0 && pick.Score(&meal, 0) <= score {
		return best, bx, by, false // even at the door paste would lose
	}
	pos, _ := g.positions.Get(id)
	if bid, sx, sy, ok := g.haul.store.Paste.Find(haulHost{g}, haulHost{g}, haulHost{g}, id); ok && (best == 0 || pick.Score(&meal, pathing.Dist(pos.X, pos.Y, sx, sy)) > score) {
		return bid, sx, sy, true
	}
	return best, bx, by, false
}

// cannibal reports person id has the Cannibal trait (FOOD-4).
func cannibal(g *Game, id entity.EntityID) bool {
	bio, ok := g.personBio(id)
	return ok && slices.Contains(bio.Traits, trait.Cannibal)
}

// dietEaters is diet.Eaters: colonists, prisoners and tame animals.
type dietEaters struct{ g *Game }

func (h dietEaters) Rules() gameplay.Settings { return senseOf(h.g).Rules }

func (h dietEaters) Eater(id entity.EntityID) (bool, bool) {
	a, beast := h.g.animals.Get(id)
	v, ok := h.g.vital.Get(id)
	return beast, beast && a.Tame && !animal.StateDead(a) || !beast && ok && v.Status != health.Dead && (h.g.colonist(id) && !h.g.visitor(id) || h.g.prison.Is(id))
}

// fillDietView fills the food policies and turns the nutrition item_view.go
// left in w.FoodDays into days for colonists and prisoners (FOOD-4).
func fillDietView(g *Game, w *WorldView) {
	for _, p := range g.sk.diet.Named() {
		w.FoodPolicies = append(w.FoodPolicies, FoodPolicyView{ID: p.ID, Name: p.Name, Allowed: p.Allowed})
	}
	eaters := 0
	g.need.All(func(id entity.EntityID, _ needs.Pair) {
		if a, ok := (dietEaters{g}).Eater(id); ok && !a {
			eaters++
		}
	})
	w.FoodDays = diet.Days(w.FoodDays, eaters)
}

// claimJobTarget claims job rec's target for pawn id (RES-1): the part of
// a stack it takes (the portions it eats, a planned haul load, a bill's
// first ingredient) as a count claim, capped by what is unclaimed;
// anything else whole. A tend also claims its dose of medicine.
func claimJobTarget(g *Game, id entity.EntityID, rec job.Record) bool {
	if med := g.stacks.Ref(rec.Dest); med != nil && (rec.Kind == job.Tend || rec.Kind == job.EmergencyTend) && !g.reserve.TryCount(id, rec.Dest, 1, med.Qty) {
		return false // the one dose a tend fetches
	}
	st, n := g.stacks.Ref(rec.Target), 0
	switch {
	case st == nil:
	case rec.Kind == job.Eat:
		nd, _ := g.need.Get(id)
		if n = portionsFor(nd.Hunger, *st); rec.Count == bingeEat {
			n = portionsFor(0, *st) // a binge eats a whole stomach (FOOD-6)
		}
	case rec.Kind == job.HaulIngredients && len(rec.Route) > 1:
		n = int(rec.Route[1])
	case rec.Kind == job.Bill || rec.Kind.Hauls() && (rec.Dest == 0 || len(rec.Route) > 0): // FOOD-4: a hopper fill too
		n = rec.Count
	}
	if n <= 0 {
		return g.reserve.TryEntity(id, rec.Target)
	}
	return g.reserve.TryCount(id, rec.Target, min(n, g.reserve.FreeFor(id, rec.Target, st.Qty)), st.Qty)
}

// CropView describes a sowable crop for the UI (game/crops).
type CropView = crops.View

// Crops lists the sowable crops, fastest first.
func Crops() []CropView { return crops.All() }

// ZoneSpecies lists what a growing zone can sow: the crops, then trees.
func ZoneSpecies() []CropView { return crops.ZoneSpecies() }
