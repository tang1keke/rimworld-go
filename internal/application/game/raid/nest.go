// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package raid

import (
	"cmp"
	"slices"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/mathx"
)

// Hive mounds (CBT-4). wiki: Hive, Infestation: an infestation raises
// hives under a roof in the dark and the warm (above -17 °C), out of
// which insects come; a hive spreads, a new one rising on a roofed tile
// within 10 tiles and never right beside another, until there are 30;
// the insects stay by their hive and the whole brood turns on anyone who
// comes within 10 tiles. Destroying a hive ends its spawning (its insects
// live on). How often a hive breeds and spreads is not published:
// hiveBreedEvery, hiveSpreadEvery and hiveBrood are original tuning.
// The brood waits dormant (the animal brain leaves it be) until woken.
//
// Guarding. wiki: Infestation: a colonist within 10 tiles of the hive
// rouses its brood, which takes on only foes within hiveAggro + hiveRelease
// of it and lets go once no colonist is (hysteresis:
// TestHiveBroodFightsIntruderNoFlap). A blow on the hive or on one of its
// insects sends the brood after the colonists wherever they are, until it
// has taken no blow and seen nobody within 100 tiles for hiveAnger. Then it
// walks home and lies dormant again. The brood
// of a destroyed hive hunts for a day, then wanders like any animal. An
// insect's Manhunter deadline tells the two apart: HiveForever against an
// intruder (each look decides), a tick that passes once struck. That tick
// is one look past hiveAnger, so a look always ends the hunt, never the
// clock between two: whoever came into sight since the last look counts.

// Nest is what hive mounds need from the game (value only).
type Nest interface {
	// HiveSpot: a hive mound may rise on (x, y): dry, open ground under
	// a roof, dark, and warmer than -17 °C (wiki: Infestation).
	HiveSpot(x, y int) bool
	// InfestationWeight is the live storyteller admission and relative likelihood.
	InfestationWeight(x, y int) int
	// PlaceHive raises a hive mound on (x, y) (0: no room).
	PlaceHive(x, y int) entity.EntityID
	// PersonSeen: somebody (a colonist, a visitor, a raider) stands within
	// Chebyshev r of (x, y) in clear sight of it.
	PersonSeen(x, y, r int) bool
	// HiveStands: hive mound id still stands.
	HiveStands(id entity.EntityID) bool
}

const (
	// HiveCap: no hive spreads once there are this many (wiki: Hive).
	HiveCap = 30
	// hiveSpread: a new hive rises within this many tiles; hiveApart:
	// never within this of another (wiki: Hive, 10 and the adjacent
	// cells).
	hiveSpread = 10
	hiveApart  = 1
	// hiveAggro: the brood wakes when a colonist comes this close (wiki:
	// Infestation, 10).
	hiveAggro = 10
	// hiveSight: a struck brood hunts on while an insect sees anybody this
	// close (wiki: Infestation, 100).
	hiveSight = 100
	// hiveRelease is how far past hiveAggro a roused brood still fights;
	// hiveAnger the ticks a struck brood hunts with nobody in sight;
	// hiveHome how near its hive an insect lies down. original tuning
	hiveRelease = 4
	hiveAnger   = 600
	hiveHome    = 3
	// hiveBrood is the insects a hive keeps; hiveBreedEvery the ticks
	// between two (plus up to half again); hiveSpreadEvery the ticks
	// between spreads (plus up to a day). original tuning
	hiveBrood       = 3
	hiveBreedEvery  = clock.TicksPerDay
	hiveSpreadEvery = 3 * clock.TicksPerDay
	// hiveEvery paces each hive's look (staggered by id).
	hiveEvery = 60
	// hiveInfest is how far from the rock face an infestation looks for
	// its first hive's spot. original tuning
	hiveInfest = 6
)

// Hive is one hive mound's state (saved in MechSave). Field names are
// gob names: never rename.
type Hive struct {
	ID            entity.EntityID
	X, Y          int
	Breed, Spread uint64            // ticks the next insect comes and the next hive rises
	Brood         []entity.EntityID // its living insects, ascending
}

// Hives lists the hive mounds standing (ascending ids).
func (hv *Hives) List() []Hive { return hv.hives }

// infest raises the first hive of an infestation near (x, y) at now and
// reports it (ok false: no dark, warm, roofed spot near).
func (hv *Hives) infest(x, y int, now uint64) (int, bool) {
	if hv.n == nil || len(hv.hives) >= HiveCap {
		return 0, false
	}
	for d := 0; d <= hiveInfest; d++ {
		for dy := -d; dy <= d; dy++ {
			for dx := -d; dx <= d; dx++ {
				if max(dx, -dx, dy, -dy) != d || !hv.apart(x+dx, y+dy) || !hv.n.HiveSpot(x+dx, y+dy) {
					continue
				}
				if i, ok := hv.raise(x+dx, y+dy, now); ok {
					return i, true
				}
			}
		}
	}
	return 0, false
}

// Spots lists the cells a hive mound may rise on anywhere on the map,
// nearest home first (ties: row-major), for the storyteller's infestation
// (EAI-035). The list is cached per structure and day: grid, buildings and
// roofs unchanged, home in the same place, the same day (warmth moves with
// the weather) give the same list.
func (hv *Hives) Spots(now uint64) [][2]int {
	if hv.n == nil {
		return nil
	}
	hx, hy := hv.h.Home()
	g, gridVer, structVer := hv.h.Shape()
	day := now / clock.TicksPerDay
	c := &hv.spots
	if c.ok && c.grid == g && c.gridVer == gridVer && c.structVer == structVer && c.hx == hx && c.hy == hy && c.day == day {
		return c.list
	}
	w, h := hv.h.Size()
	var list [][2]int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if hv.n.HiveSpot(x, y) {
				list = append(list, [2]int{x, y})
			}
		}
	}
	slices.SortStableFunc(list, func(a, b [2]int) int {
		return cmp.Compare(max(mathx.Abs(a[0]-hx), mathx.Abs(a[1]-hy)), max(mathx.Abs(b[0]-hx), mathx.Abs(b[1]-hy)))
	})
	*c = spotCache{ok: true, grid: g, gridVer: gridVer, structVer: structVer, hx: hx, hy: hy, day: day, list: list}
	return list
}

// infestHome raises the first hive on the nearest spot of the whole map
// (Spots) that is still free and apart from the other hives.
func (hv *Hives) infestHome(now uint64) (int, bool) {
	if hv.n == nil || len(hv.hives) >= HiveCap {
		return 0, false
	}
	for _, p := range hv.Spots(now) {
		if !hv.apart(p[0], p[1]) || !hv.n.HiveSpot(p[0], p[1]) {
			continue
		}
		if i, ok := hv.raise(p[0], p[1], now); ok {
			return i, true
		}
	}
	return 0, false
}

// raise places a hive mound on (x, y) and records it.
func (hv *Hives) raise(x, y int, now uint64) (int, bool) {
	id := hv.n.PlaceHive(x, y)
	if id == 0 {
		return 0, false
	}
	hv.hives = append(hv.hives, Hive{ID: id, X: x, Y: y, Breed: now + hiveBreedEvery + uint64(hv.h.Roll(hiveBreedEvery/2)),
		Spread: now + hiveSpreadEvery + uint64(hv.h.Roll(clock.TicksPerDay))})
	slices.SortFunc(hv.hives, func(a, b Hive) int { return cmp.Compare(a.ID, b.ID) })
	return slices.IndexFunc(hv.hives, func(h Hive) bool { return h.ID == id }), true
}

// apart: no hive stands within hiveApart of (x, y).
func (hv *Hives) apart(x, y int) bool {
	for _, o := range hv.hives {
		if max(mathx.Abs(o.X-x), mathx.Abs(o.Y-y)) <= hiveApart {
			return false
		}
	}
	return true
}

// Step runs the hive mounds (the threat phase, once a tick): each on its
// paced look drops a destroyed hive, forgets dead insects, rouses the
// brood or sends it home, breeds and spreads.
func (hv *Hives) Step(now uint64) {
	hv.now = now
	for i := 0; i < len(hv.hives); i++ {
		if (now+uint64(hv.hives[i].ID))%hiveEvery != 0 {
			continue
		}
		hv.prune(&hv.hives[i])
		if !hv.n.HiveStands(hv.hives[i].ID) {
			hv.enrage(hv.hives[i].Brood, now, now+animal.ManhunterTicks)
			hv.hives = slices.Delete(hv.hives, i, i+1) // destroyed: no more insects from it
			i--
			continue
		}
		hv.look(&hv.hives[i], now)
	}
}

// Struck is a blow on id, a hive mound or an insect: its brood goes after
// the colonists, wherever they are.
func (hv *Hives) Struck(id entity.EntityID, now uint64) {
	for i := range hv.hives {
		if hr := &hv.hives[i]; hr.ID == id || slices.Contains(hr.Brood, id) {
			hv.prune(hr)
			hv.enrage(hr.Brood, now, now+hiveAnger+hiveEvery)
			return
		}
	}
}

// prune forgets hive hr's dead insects.
func (hv *Hives) prune(hr *Hive) {
	hr.Brood = slices.DeleteFunc(hr.Brood, func(id entity.EntityID) bool {
		_, _, ok := hv.h.Pos(id)
		return !ok || hv.w.Animal(id).Dead()
	})
}

// enrage sets the insects ids on the colony until tick until (a downed one
// hunts once it stands, so it sleeps no more either).
func (hv *Hives) enrage(ids []entity.EntityID, now, until uint64) {
	for _, id := range ids {
		a := hv.w.Animal(id)
		if !a.Downed && !a.Enraged(now) {
			rouse(&a, now)
		}
		a.Dormant, a.Manhunter = false, until
		hv.w.SetAnimal(id, a)
	}
}

// Guards is the ground insect id, enraged until tick until, keeps to:
// within r of its hive on (x, y), when an intruder roused it (r 0: the
// whole map).
func (hv *Hives) Guards(id entity.EntityID, until uint64) (x, y, r int) {
	if until == HiveForever {
		for i := range hv.hives {
			if hr := &hv.hives[i]; slices.Contains(hr.Brood, id) {
				return hr.X, hr.Y, hiveAggro + hiveRelease
			}
		}
	}
	return 0, 0, 0
}

// guard rouses hive hr's brood or sends it home. A downed insect sees
// nobody, but a struck one's deadline still counts: it hunts on if it gets
// up before then.
func (hv *Hives) guard(hr *Hive, now uint64) {
	fresh := now + hiveAnger + hiveEvery
	anger, reach := uint64(0), hiveAggro
	for _, id := range hr.Brood {
		a := hv.w.Animal(id)
		if !a.Enraged(now) {
			continue
		}
		struck := a.Manhunter != HiveForever
		if struck {
			anger = max(anger, a.Manhunter)
		}
		if a.Downed {
			continue
		}
		reach = hiveAggro + hiveRelease
		if struck && anger < fresh {
			if x, y, _ := hv.h.Pos(id); hv.n.PersonSeen(x, y, hiveSight) {
				anger = fresh
			}
		}
	}
	switch {
	case anger > now+hiveEvery: // still so on the next look
		hv.enrage(hr.Brood, now, anger)
	case hv.m.ColonistNear(hr.X, hr.Y, reach):
		hv.enrage(hr.Brood, now, HiveForever)
	default:
		for _, id := range hr.Brood {
			if a := hv.w.Animal(id); !a.Dormant {
				hv.w.SetAnimal(id, hv.settle(id, a, hr, now))
			}
		}
	}
}

// settle calms insect id (state a), walks it home to hive hr and lays it
// down there (a downed one once it stands).
func (hv *Hives) settle(id entity.EntityID, a animal.State, hr *Hive, now uint64) animal.State {
	if a.Manhunter != 0 {
		a.Manhunter, a.Path, a.PathI = now, nil, 0 // lapsed: the brain drops its foe (rage/target.go)
		return a
	}
	if a.Downed {
		return a
	}
	x, y, _ := hv.h.Pos(id)
	if weapon.Distance(x, y, hr.X, hr.Y) <= hiveHome {
		a.Dormant, a.Path, a.PathI = true, nil, 0
		return a
	}
	homeward := a.PathI < len(a.Path) && weapon.Distance(a.GoalX, a.GoalY, hr.X, hr.Y) <= hiveHome
	if !homeward && now >= a.RetryAt {
		a = hv.m.GoTo(id, a, hr.X, hr.Y)
	}
	return a
}

// look is one paced look of hive hr.
func (hv *Hives) look(hr *Hive, now uint64) {
	if hv.m != nil {
		hv.guard(hr, now)
	}
	if now >= hr.Breed {
		hr.Breed = now + hiveBreedEvery + uint64(hv.h.Roll(hiveBreedEvery/2))
		if len(hr.Brood) < hiveBrood {
			hv.breed(hr)
		}
	}
	if now >= hr.Spread {
		hr.Spread = now + hiveSpreadEvery + uint64(hv.h.Roll(clock.TicksPerDay))
		hv.spread(*hr, now)
	}
}

// breed brings one insect out beside hive hr, dormant by its hive.
func (hv *Hives) breed(hr *Hive) {
	s := [...]animal.Species{animal.HiveBeetle, animal.HiveCrawler, animal.HiveBrute}[hv.h.Roll(3)]
	id, ok := hv.SpawnNear(s, hr.X, hr.Y)
	if !ok {
		return
	}
	a := hv.w.Animal(id)
	a.Dormant = true
	hv.w.SetAnimal(id, a)
	hr.Brood = append(hr.Brood, id)
}

// spread raises a new hive on a free spot within hiveSpread of hr.
func (hv *Hives) spread(hr Hive, now uint64) {
	if len(hv.hives) >= HiveCap {
		return
	}
	for try := 0; try < 12; try++ {
		x, y := hr.X+hv.h.Roll(2*hiveSpread+1)-hiveSpread, hr.Y+hv.h.Roll(2*hiveSpread+1)-hiveSpread
		if hv.h.InBounds(x, y) && hv.apart(x, y) && hv.n.HiveSpot(x, y) {
			if _, ok := hv.raise(x, y, now); ok {
				return
			}
		}
	}
}

// adopt makes the insects of an infestation the brood of hive i.
func (hv *Hives) adopt(i int, ids []entity.EntityID) {
	hv.hives[i].Brood = append(hv.hives[i].Brood, ids...)
	slices.Sort(hv.hives[i].Brood)
}
