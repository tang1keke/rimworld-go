// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/saveutil"
	"slices"

	"rimworld-go/internal/application/game/forage"
	"rimworld-go/internal/application/game/herd"
	"rimworld-go/internal/application/game/rage"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/explosion"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
)

// Wildlife draws species by habitat/season and fills their ecosystem
// weight budget deterministically. Incidents add rare animals separately.

// wildlifeState is the saved wildlife event state.
type wildlifeState struct {
	// LegendaryYear is 1 + the year a legendary last wandered in (0: never).
	LegendaryYear int
	// Bursts are explosive deaths of the last hour (presentation).
	Bursts []burstStamp
	// LastHerd is the last herd id given out (SIM-024: herds bed down,
	// leave and migrate together); CropRaids the crops wild animals ate
	// in the last hour (animal_needs.go).
	LastHerd  uint32
	CropRaids []cropRaid
	// Population (population.go, SIM-025): Count is the wild count of the
	// in-game hour CountHour-1 (0: not counted yet); PopSettle the tick
	// before which no arrival or departure follows the last one; Departs
	// the herds walking off an overfull map; Gnaw the timbergnaws of the
	// current gnawing event (incidents.go).
	Count     int
	Preds     int // predator share of the ecosystem weight budget
	CountHour uint64
	// WeightSchema marks the in-memory budget cache as computed.
	// Loading invalidates historical cached counts and costs.
	WeightSchema bool
	PopSettle    uint64
	Departs      []departure
	Gnaw         gnawEvent
	Forage       forage.Memory // FEED-001: tame animals' feeding memory (animal_needs.go)
	// Herd (FOOD-3) is the herd's saved settings (auto-slaughter caps);
	// herd the component over it (handling.go herdOf: built on first
	// use, never saved).
	Herd herd.Settings
	// Rage is the rage brain's memory (EAI-0, game/rage: doors bashed, foes
	// locked, herd calls); saved.
	Rage rage.Memory
	herd *herd.Herd
	rage *rage.Rage // the fight-or-flight brain (handling.go rageOf: built on first use, never saved)

	// idx and food are the per-tick creature and food indexes
	// (animal_index.go): derived, never saved.
	idx  creatureIndex
	food foodIndex
	ids  []entity.EntityID // phaseAnimals' scratch copy of animalIDs
}

type burstStamp struct {
	X, Y    int
	Tick    uint64
	Species animal.Species
	Turret  bool // a destroyed sentry turret's blast (turret.go, PLAY-024)
	Blast   explosion.Kind
	Radius  int // DEF-2: an explosion's kind and radius (tenths of a tile)
}

const (
	// startPredatorMax caps a starting predator herd so a new colony
	// meets a pair, not a whole pack.
	startPredatorMax = 2
	// burstDamage is a burst's damage at an adjacent tile; diagonal
	// neighbours take burstFalloff less (Euclidean 1.41 of 1.5 tiles).
	burstDamage  = 15
	burstFalloff = 5
	burstKeep    = clock.TicksPerHour
	// The legendary visit: from legendaryFromDay, a legendaryChance
	// percent roll once a day at legendaryHour, at most once a year.
	legendaryFromDay = 20
	legendaryHour    = 10
	legendaryChance  = 2
)

// pickSpecies supplies the map's current biome and native random stream.
func (g *Game) pickSpecies(keep func(animal.Species) bool) (animal.Species, bool) {
	return animal.PickWildSpecies(g.biome, g.season(uint64(g.clock.Now())), g.hasSetup(), g.rng.IntN, keep)
}

func anySpecies(animal.Species) bool { return true }

func isPredator(s animal.Species) bool { return animal.DefOf(s).Predator }

// herdSizeOf draws a herd size for s.
func (g *Game) herdSizeOf(s animal.Species) int {
	r := animal.RosterOf(s)
	return r.HerdMin + g.rng.IntN(r.HerdMax-r.HerdMin+1)
}

// spawnHerd places n wild animals of s around (x, y) as one herd: each
// with a random sex, an age from 0.2 to 0.8 of its lifespan (at least one
// grown), and food and rest between 60 and 100 percent.
func (g *Game) spawnHerd(s animal.Species, x, y, n int) []entity.EntityID {
	return g.spawnHerdIn(nil, s, x, y, n)
}

// spawnHerdIn is spawnHerd with its members kept on open habitat cells
// (wildlife_habitat.go) when h is set; h nil is the legacy placement.
func (g *Game) spawnHerdIn(h *habitat, s animal.Species, x, y, n int) []entity.EntityID {
	var out []entity.EntityID
	g.wl.LastHerd++
	herd := g.wl.LastHerd
	life := animal.LifeOf(s)
	now := uint64(g.clock.Now())
	for i := 0; i < n; i++ {
		for try := 0; try < 12; try++ {
			hx, hy := x+g.rng.IntN(5)-2, y+g.rng.IntN(5)-2
			if h != nil && !h.Open(hx, hy) {
				continue
			}
			id, err := g.spawnAnimal(s, hx, hy)
			if err != nil {
				continue
			}
			a, _ := g.animals.Get(id)
			lo, hi := life.LifeDays*2/10, life.LifeDays*8/10
			days := lo + g.rng.IntN(max(hi-lo, 0)+1)
			if i == 0 {
				days = max(days, life.AdultDays) // a herd has a grown leader
			}
			a.Born = animal.BornAt(now, g.clock.Calendar().CalendarDays(uint64(days))*clock.TicksPerDay)
			a.Female = g.rng.IntN(2) == 0
			a.Food = animal.Full * (60 + g.rng.IntN(41)) / 100
			a.Rest = animal.Full * (60 + g.rng.IntN(41)) / 100
			a.Herd = herd
			g.animals.Set(id, a)
			out = append(out, id)
			break
		}
	}
	return out
}

// spawnWildlife places 4-6 season-weighted herds away from the start
// site, at least one of prey and, when the season has any, one of
// predators (kept to a pair, farther out, placed right after the first
// herd), then more herds until the map
// holds about startCapPct of its capacity; no herd takes the count past
// that target except the first.
func (g *Game) spawnWildlife() {
	g.wild = true
	var hab *habitat
	if g.hasSetup() {
		hab = g.newHabitat() // wildlife_habitat.go: Setup games place by habitat
	}
	animal.StartEcosystem(g.wildlifeCap(), g.rng.IntN, g.pickSpecies, func(s animal.Species, room int) int {
		w := animal.EcosystemWeight(s)
		size, r := min(g.herdSizeOf(s), max(1, room/w)), wildStartRadius
		if isPredator(s) {
			size, r = min(size, startPredatorMax), wolfStartRadius
		}
		var x, y int
		var ok bool
		if hab != nil {
			x, y, ok = hab.Pick(s)
		} else {
			x, y, ok = g.randomTileAway(r)
		}
		if !ok {
			return 0
		}
		return len(g.spawnHerdIn(hab, s, x, y, size)) * w
	})
}

// migrate is the wildlife's upkeep: a legendary may wander in
// (legendaryVisit) and, every hour, the population is checked against the
// map's capacity (population.go). It replaced the dawn top-up that
// brought a prey herd in whenever fewer than six grazers were left.
func (g *Game) migrate(now uint64) {
	if !g.wild {
		return
	}
	if g.legendaryDue(now) {
		g.legendaryVisit(now, g.rng.IntN(100))
	}
	if now%uint64(clock.TicksPerHour) == 0 {
		g.populationHour(now)
	}
}

// mapEdgeTile is a random walkable tile one in from a map edge.
func (g *Game) mapEdgeTile() (int, int, bool) {
	w, h := g.grid.Width(), g.grid.Height()
	for try := 0; try < 40; try++ {
		var x, y int
		switch g.rng.IntN(4) {
		case 0:
			x, y = g.rng.IntN(w), 1
		case 1:
			x, y = g.rng.IntN(w), h-2
		case 2:
			x, y = 1, g.rng.IntN(h)
		default:
			x, y = w-2, g.rng.IntN(h)
		}
		if g.dryWalkable(x, y) {
			return x, y, true
		}
	}
	return 0, 0, false
}

// legendaryDue: the once-a-day moment a legendary may arrive.
func (g *Game) legendaryDue(now uint64) bool {
	day := int(now / clock.TicksPerDay)
	return g.wild && day >= legendaryFromDay && now%uint64(clock.TicksPerDay) == uint64(legendaryHour*clock.TicksPerHour) &&
		g.wl.LegendaryYear != day/g.clock.Calendar().YearDays()+1
}

// legendaryVisit brings a glimmerstag in at a map edge when roll (a
// percent) is under legendaryChance; at most once a year.
func (g *Game) legendaryVisit(now uint64, roll int) {
	if !g.legendaryDue(now) || roll >= legendaryChance {
		return
	}
	x, y, ok := g.mapEdgeTile()
	if !ok {
		return
	}
	if _, err := g.spawnAnimal(animal.Glimmerstag, x, y); err != nil {
		return
	}
	g.wl.LegendaryYear = int(now/clock.TicksPerDay)/g.clock.Calendar().YearDays() + 1
	g.message(x, y, "A glimmerstag wanders in.")
}

// chebyshev is the king-move distance between a and b.
func chebyshev(a, b Position) int { return weapon.Distance(a.X, a.Y, b.X, b.Y) }

// burst: an explosive animal dying at pos hurts every creature within 1.5
// tiles (15 beside it, 10 diagonally) and leaves a stamp for the renderer;
// its cell and the burnable cells around it catch fire (fire.go).
func (g *Game) burst(s animal.Species, pos Position) {
	now := uint64(g.clock.Now())
	g.wl.Bursts = append(g.wl.Bursts, burstStamp{X: pos.X, Y: pos.Y, Tick: now, Species: s})
	g.message(pos.X, pos.Y, "The %s burst into flames!", s.Label())
	g.igniteBurst(pos.X, pos.Y) // fire.go (PLAY-015)
	var hit []entity.EntityID
	g.within(pos.X, pos.Y, 1, ckAll, func(id entity.EntityID, _ Position) { hit = append(hit, id) })
	for _, id := range hit {
		p, ok := g.positions.Get(id)
		if !ok {
			continue // a chained burst already took it
		}
		dmg := burstDamage
		if p.X != pos.X && p.Y != pos.Y {
			dmg -= burstFalloff
		}
		g.hurt(id, dmg, 0) // a dead or removed one is skipped by hurt
	}
}

// pruneBursts forgets bursts older than an hour.
func (g *Game) pruneBursts(now uint64) {
	kept := g.wl.Bursts[:0]
	for _, b := range g.wl.Bursts {
		if now-b.Tick <= burstKeep {
			kept = append(kept, b)
		}
	}
	g.wl.Bursts = kept
}

// fillWildlifeView copies the recent bursts into the view.
func (g *Game) fillWildlifeView(w *WorldView) {
	g.herdOf().Auto.Each(func(k string, c herd.Caps) { // FOOD-3: auto-slaughter caps
		w.AutoSlaughter = append(w.AutoSlaughter, AutoSlaughterView{
			Species: k, MaxMales: c.Males, MaxFemales: c.Females, MaxYoung: c.Young,
			Detailed: c.Detailed, MaxTotal: c.Total, MaxYoungMales: c.YoungMales, MaxYoungFemales: c.YoungFemales,
			AllowPregnant: c.AllowPregnant, AllowBonded: c.AllowBonded,
		})
	})
	if len(g.wl.Bursts) == 0 {
		return
	}
	w.Bursts = make([]BurstView, len(g.wl.Bursts))
	for i, b := range g.wl.Bursts {
		w.Bursts[i] = BurstView{X: b.X, Y: b.Y, Tick: b.Tick, Species: b.Species.String(), Turret: b.Turret, Blast: b.Blast.String(), Radius: b.Radius}
		if b.Turret || b.Blast != 0 {
			w.Bursts[i].Species = ""
		}
	}
}

// dropCorpse leaves the colony's own carcass of s at (x, y)
// (dropCorpseAs).
func (g *Game) dropCorpse(s animal.Species, x, y int) entity.EntityID {
	return g.dropCorpseAs(s, x, y, false, false, 0)
}

// dropCorpseAs leaves a carcass of s at (x, y), stacking with its
// species, and returns the stack it lies in (0: none). An unclaimed
// carcass (the colony had no hand in the death: PLAY-017) waits for a
// haul mark, and stacks only with other unclaimed ones; forbid forbids it
// (game/allow). yield is its butcher yield (item.Stack.Yield, FOOD-3: 0 a
// whole adult).
func (g *Game) dropCorpseAs(s animal.Species, x, y int, unclaimed, forbid bool, yield int) entity.EntityID {
	sid, err := g.SpawnStack(item.CorpseAnimal, 1, x, y)
	if err != nil {
		return 0
	}
	st, _ := g.stacks.Get(sid)
	// a mechanoid's wreck never rots (Dried: it keeps; DEF-4)
	st.Animal, st.Unclaimed, st.Dried, st.Yield, st.Forbidden = uint8(s), unclaimed, animal.IsMech(s), uint16(yield), forbid
	g.mergeOrSet(sid, st)
	if _, ok := g.stacks.Get(sid); ok {
		return sid
	}
	for _, id := range g.itemIDs { // merged into the carcasses already there
		if o, ok := g.stacks.Get(id); ok && o.Carrier == 0 && o.X == x && o.Y == y && o.Kind == item.CorpseAnimal && o.Animal == uint8(s) &&
			o.Unclaimed == unclaimed && o.Forbidden == forbid && !o.HaulMarked && o.Yield == uint16(yield) {
			return id
		}
	}
	return 0
}

// colonyKill reports a death the colony caused (PLAY-017): by is one of
// its colonists or tame animals, or (by 0) a spike trap sprang on at this
// tick (defense.go springTrap leaves its trace just before the hit).
func (g *Game) colonyKill(by entity.EntityID, at Position) bool {
	if by == 0 {
		if n := len(g.traces); n > 0 {
			t := g.traces[n-1]
			return t.Attacker == 0 && t.Melee && t.Hit && t.Tick == uint64(g.clock.Now()) &&
				t.FromX == at.X && t.FromY == at.Y && t.ToX == at.X && t.ToY == at.Y
		}
		return false
	}
	if k := g.animals.Ref(by); k != nil {
		return k.Tame
	}
	return slices.Contains(g.pawnIDs, by) // colonists, never raiders, prisoners or visitors
}

// afterLoadAnimals converts an older save: dustbuck and ridgewolf
// corpses become deer and timber wolf corpses, and their butcher bills
// one butcher-animal bill per bench.
func (g *Game) afterLoadAnimals() {
	for _, id := range g.animalIDs { // SIM-024: fed, rested, sexed
		if a, ok := g.animals.Get(id); ok && (!a.HasSex || a.Hunger != 0) {
			animal.NormaliseState(&a, uint64(id))
			g.animals.Set(id, a)
		}
	}
	for _, id := range g.itemIDs {
		if st, ok := g.stacks.Get(id); ok {
			if c, conv := item.ConvertLegacy(st); conv {
				g.putStack(id, c)
			}
		}
	}
	g.craft.Bills.UpgradeLegacy() // craft/bills.go
}

// saved detaches the persisted wildlife memory, omitting runtime hosts and
// indexes (Gob has always ignored those unexported fields).
func (w wildlifeState) saved(own bool) wildlifeState {
	w.herd, w.rage, w.idx, w.food, w.ids = nil, nil, creatureIndex{}, foodIndex{}, nil
	w.Bursts, w.CropRaids = saveutil.OwnSlice(own, w.Bursts), saveutil.OwnSlice(own, w.CropRaids)
	w.Departs = saveutil.OwnElements(own, w.Departs, func(d departure) departure {
		d.IDs, d.Last = slices.Clone(d.IDs), slices.Clone(d.Last)
		return d
	})
	w.Gnaw.IDs, w.Gnaw.Chew = saveutil.OwnSlice(own, w.Gnaw.IDs), saveutil.OwnSlice(own, w.Gnaw.Chew)
	w.Forage, w.Herd, w.Rage = saveutil.OwnForage(own, w.Forage), saveutil.OwnHerd(own, w.Herd), saveutil.OwnRage(own, w.Rage)
	return w
}
