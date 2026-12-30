// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts

import (
	"cmp"
	"slices"
	"strconv"

	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/lister"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/mind"
	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/trade"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/inventory"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/research"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
)

// sweepEvery is within how many ticks every pawn is compared even if nothing
// pointed at it.
const sweepEvery = 60

// seen is what a map looked like at the last comparison.
type seen struct {
	zonesVer uint64
	zones    []zone.Zone
	minesVer uint64
	mines    [][2]int
	smooths  [][2]int
	beasts   []beast
	hunters  []hunter
	firesVer uint64
	fires    [][2]int
	raiders  []raider
	groups   []raidGroup
	breaks   []breakdown
	urgent   []entity.EntityID
	flare    uint64
	roster   []entity.EntityID

	pawns map[entity.EntityID]pawnState
	busy  []entity.EntityID // got another job
}

type (
	beast struct {
		id         entity.EntityID
		hunt, tame bool
	}
	hunter struct{ id, target entity.EntityID }
	raider struct {
		id   entity.EntityID
		fled bool
	}
	raidGroup struct{ begun, over bool }
	breakdown struct {
		id   entity.EntityID
		kind mentalbreak.Kind
	}
)

// settled is what the game as a whole looked like at the last comparison.
type settled struct {
	hurt      []entity.EntityID // written health
	stashed   []entity.EntityID
	caravans  []caravan
	factions  []standing
	relations map[[2]entity.EntityID]relation
	progress  *research.Progress
	climate   incident.ID
}

type caravan struct {
	group         uint64
	trader        entity.EntityID
	faction, kind string
	mapID         uint32
}

type standing struct {
	id, goodwill, events int
	last                 string
}

type relation struct {
	pair          int
	friend, rival [2]bool
}

// look takes the state of a map as told already.
func (p *place) look() {
	w := p.h.wants
	p.built, p.seen = 0, seen{}
	s := &p.seen
	if w.zones {
		zones := game.S1MapZones(p.M)
		s.zonesVer, s.zones = zones.Ver(), zones.Zones()
	}
	if w.marks {
		s.minesVer, s.mines = game.S1MapMinesVer(p.M), cellsOf(game.S1MapMines(p.M))
		s.smooths = cellsOf(game.S1MapSmooths(p.M))
	}
	if w.marks || w.animals {
		s.beasts, s.hunters = p.animals(nil, nil)
	}
	if w.fires {
		s.firesVer, s.fires = game.S1FireStateVer(game.S1MapFire(p.M)), p.fires()
	}
	if w.raiders {
		s.raiders = p.raiders(nil)
	}
	if w.groups {
		s.groups = p.groups(nil)
	}
	if w.breaks {
		s.breaks = p.breaks(nil)
	}
	if w.items {
		s.urgent = slices.Clone(p.urgent())
	}
	if w.incidents {
		s.flare = game.S1MapFlareUntil(p.M)
	}
	if w.life {
		s.roster = p.roster(nil)
	}
	if w.pawns {
		s.pawns = map[entity.EntityID]pawnState{}
		p.On(func() {
			for _, id := range p.roster(nil) {
				s.pawns[id] = p.pawnState(id, nil)
			}
		})
	}
}

func (h *Hub) look() {
	g, w := h.world.G, h.wants
	h.settled = settled{}
	s := &h.settled
	if w.life {
		s.stashed = h.stashed(nil)
	}
	if w.caravans {
		s.caravans = h.caravans(nil)
	}
	if w.goodwill {
		s.factions = h.standings(nil)
	}
	if w.relations {
		s.relations = h.relations()
	}
	if w.research {
		progress := game.S1Lab(g).Prog
		s.progress = &progress
	}
	if w.incidents {
		s.climate = game.S1MapIncidents(h.world.Maps()[0].M).Climate
	}
}

func (h *Hub) settle(tick uint64) {
	w := h.wants
	if w.day {
		h.settleCalendar(tick)
	}
	for _, m := range h.world.Maps() {
		p := h.maps[m]
		p.On(func() { p.settle(tick) })
	}
	h.settled.hurt = h.settled.hurt[:0]
	if w.life {
		h.settleStash()
	}
	if w.caravans {
		h.settleCaravans()
	}
	if w.relations {
		h.settleRelations()
	}
	if w.goodwill {
		h.settleGoodwill()
	}
	if w.research {
		h.settleResearch()
	}
	if w.incidents {
		h.settleSky(tick)
	}
}

func (p *place) settle(tick uint64) {
	w, s := p.h.wants, &p.seen
	if zones := game.S1MapZones(p.M); w.zones && zones.Ver() != s.zonesVer {
		s.zonesVer = zones.Ver()
		p.settleZones(zones.Zones())
	}
	if w.marks {
		if v := game.S1MapMinesVer(p.M); v != s.minesVer {
			s.minesVer = v
			s.mines = p.settleCells(behavior.DesignationMine, s.mines, game.S1MapMines(p.M))
		}
		// The core does not count the changes of these marks.
		if now := game.S1MapSmooths(p.M); len(now) != 0 || len(s.smooths) != 0 {
			s.smooths = p.settleCells(behavior.DesignationSmooth, s.smooths, now)
		}
	}
	if w.items {
		p.settleUrgent()
	}
	if w.fires {
		if v := game.S1FireStateVer(game.S1MapFire(p.M)); v != s.firesVer {
			s.firesVer = v
			p.settleFires()
		}
	}
	if w.raiders {
		p.settleRaiders()
	}
	if w.groups {
		p.settleGroups()
	}
	if w.marks || w.animals {
		p.settleAnimals()
	}
	if w.breaks {
		p.settleBreaks()
	}
	if w.pawns {
		p.settlePawns(tick)
	}
	if w.incidents {
		until := game.S1MapFlareUntil(p.M)
		if s.flare != 0 && until == 0 {
			p.h.incidentOver(p.ID, incident.SolarFlare)
		}
		s.flare = until
	}
}

func (p *place) settleZones(now []zone.Zone) {
	tell := func(verb event.Kind, z *zone.Zone) {
		p.h.queue.Zone(event.Zone{Metadata: p.meta(), Verb: verb, ZoneID: uint64(z.ID), What: zoneKey(z.Kind)})
	}
	merge(p.seen.zones, now, func(a, b *zone.Zone) int { return cmp.Compare(a.ID, b.ID) }, func(was, is *zone.Zone) {
		switch {
		case was == nil:
			tell(event.KindZoneAdded, is)
		case is == nil:
			tell(event.KindZoneRemoved, was)
		case *was != *is:
			tell(event.KindZoneChanged, is)
		}
	})
	p.seen.zones = now
}

func zoneKey(k zone.Kind) string {
	switch k {
	case zone.KindStockpile:
		return "stockpile"
	case zone.KindGrow:
		return "grow"
	case zone.KindPen:
		return "pen"
	case zone.KindDump:
		return "dump"
	case zone.KindShelf:
		return "shelf"
	case zone.KindHopper:
		return "hopper"
	case zone.KindGrave:
		return "grave"
	case zone.KindBookcase:
		return "bookcase"
	}
	return ""
}

// merge walks two ascending lists together: was is nil for a new entry, is for
// one that went.
func merge[T any](was, is []T, order func(a, b *T) int, fn func(was, is *T)) {
	i, j := 0, 0
	for i < len(was) || j < len(is) {
		c := 0
		switch {
		case i == len(was):
			c = 1
		case j == len(is):
			c = -1
		default:
			c = order(&was[i], &is[j])
		}
		switch {
		case c < 0:
			fn(&was[i], nil)
			i++
		case c > 0:
			fn(nil, &is[j])
			j++
		default:
			fn(&was[i], &is[j])
			i, j = i+1, j+1
		}
	}
}

func byRow(a, b [2]int) int { return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0])) }

func cellsOf(marks map[[2]int]bool) [][2]int {
	out := make([][2]int, 0, len(marks))
	for c, on := range marks {
		if on {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, byRow)
	return out
}

func (p *place) settleCells(kind behavior.DesignationKind, was [][2]int, marks map[[2]int]bool) [][2]int {
	if len(was) == len(marks) && !slices.ContainsFunc(was, func(c [2]int) bool { return !marks[c] }) {
		return was
	}
	now := cellsOf(marks)
	width := game.S1MapGrid(p.M).Width()
	merge(was, now, func(a, b *[2]int) int { return byRow(*a, *b) }, func(old, is *[2]int) {
		c := cmp.Or(is, old)
		p.mark(uint64(c[1]*width+c[0]), kind, c[0], c[1], old != nil, is != nil)
	})
	return now
}

func (p *place) urgent() []entity.EntityID {
	return game.S1HaulStateStore(game.S1MapHaul(p.M)).Urgent.IDs()
}

// settleUrgent tells which stacks are to be fetched first, or no longer.
func (p *place) settleUrgent() {
	now := p.urgent()
	if slices.Equal(p.seen.urgent, now) {
		return
	}
	was := p.seen.urgent
	p.seen.urgent = slices.Clone(now)
	for _, id := range slices.Concat(was, now) {
		if slices.Contains(was, id) == slices.Contains(now, id) {
			continue
		}
		if st := game.S1MapStacks(p.M).Ref(id); p.sees(st) {
			p.h.queue.Thing(event.Thing{Metadata: p.meta(), Verb: event.KindItemChanged, ID: uint64(id), What: st.Kind.String(), X: st.X, Y: st.Y,
				ItemMutation: &event.ItemMutation{Fields: event.ItemMutationUrgent, PhysicalOnly: true}})
		}
	}
}

func (p *place) fires() [][2]int {
	fires := game.S1FireStateFires(game.S1MapFire(p.M))
	out := make([][2]int, len(fires))
	for i, f := range fires {
		out[i] = [2]int{f.X, f.Y}
	}
	slices.SortFunc(out, byRow)
	return out
}

func (p *place) settleFires() {
	now := p.fires()
	merge(p.seen.fires, now, func(a, b *[2]int) int { return byRow(*a, *b) }, func(was, is *[2]int) {
		switch {
		case was == nil:
			p.h.queue.Fire(event.Fire{Metadata: p.meta(), Verb: event.KindFireStarted, X: is[0], Y: is[1]})
		case is == nil:
			p.h.queue.Fire(event.Fire{Metadata: p.meta(), Verb: event.KindFireExtinguished, X: was[0], Y: was[1]})
		}
	})
	p.seen.fires = now
}

func (p *place) raiders(buf []raider) []raider {
	all := game.S1MapRaiders(p.M)
	for _, id := range game.S1MapRaiderIDs(p.M) {
		buf = append(buf, raider{id, all[id].Mode == raid.Fleeing})
	}
	slices.SortFunc(buf, func(a, b raider) int { return cmp.Compare(a.id, b.id) })
	return buf
}

func (p *place) settleRaiders() {
	if len(p.seen.raiders) == 0 && len(game.S1MapRaiderIDs(p.M)) == 0 {
		return
	}
	now := p.raiders(nil)
	tell := func(verb event.Kind, id entity.EntityID) {
		p.h.queue.Raiders(event.Raiders{Metadata: p.meta(), Verb: verb, RaiderID: uint64(id)})
	}
	merge(p.seen.raiders, now, func(a, b *raider) int { return cmp.Compare(a.id, b.id) }, func(was, is *raider) {
		if is == nil {
			tell(event.KindRaidersLeft, was.id)
			return
		}
		if was == nil {
			tell(event.KindRaidersArrived, is.id)
		}
		if is.fled && (was == nil || !was.fled) {
			tell(event.KindRaidersFled, is.id)
		}
	})
	p.seen.raiders = now
}

func (p *place) groups(buf []raidGroup) []raidGroup {
	for _, g := range game.S1MapRaidGroups(p.M) {
		buf = append(buf, raidGroup{begun: g.Size > 0, over: g.Over})
	}
	return buf
}

func (p *place) settleGroups() {
	for i, g := range game.S1MapRaidGroups(p.M) {
		if i == len(p.seen.groups) {
			p.seen.groups = append(p.seen.groups, raidGroup{})
		}
		s := &p.seen.groups[i]
		tell := func(verb event.Kind) {
			p.h.queue.RaidGroup(event.RaidGroup{Metadata: p.meta(), Verb: verb, GroupID: uint64(i + 1), Plan: g.Plan.String(), Size: g.Size, Faction: g.Faction})
		}
		if !s.begun && g.Size > 0 {
			s.begun = true
			tell(event.KindRaidGroupStarted)
		}
		if g.Over && !s.over && s.begun {
			tell(event.KindRaidGroupEnded)
		}
		s.over = g.Over
	}
}

// animals lists the marked animals and those that attack one of the colony.
func (p *place) animals(beasts []beast, hunters []hunter) ([]beast, []hunter) {
	marks, threats := p.h.wants.marks, p.h.wants.animals
	game.S1MapAnimals(p.M).AnyLive(func(id entity.EntityID, a *animal.Live) bool {
		if marks && (a.Designated || a.TameMark) {
			beasts = append(beasts, beast{id, a.Designated, a.TameMark})
		}
		if threats && a.Mode == animal.Attack && a.Target != 0 {
			hunters = append(hunters, hunter{id, a.Target})
		}
		return false
	})
	slices.SortFunc(beasts, func(a, b beast) int { return cmp.Compare(a.id, b.id) })
	slices.SortFunc(hunters, func(a, b hunter) int { return cmp.Compare(a.id, b.id) })
	return beasts, hunters
}

func (p *place) settleAnimals() {
	beasts, hunters := p.animals(nil, nil)
	merge(p.seen.beasts, beasts, func(a, b *beast) int { return cmp.Compare(a.id, b.id) }, func(was, is *beast) {
		id := uint64(cmp.Or(is, was).id)
		p.mark(id, behavior.DesignationHunt, 0, 0, was != nil && was.hunt, is != nil && is.hunt)
		p.mark(id, behavior.DesignationTame, 0, 0, was != nil && was.tame, is != nil && is.tame)
	})
	merge(p.seen.hunters, hunters, func(a, b *hunter) int { return cmp.Compare(a.id, b.id) }, func(was, is *hunter) {
		id, from, to := cmp.Or(is, was).id, entity.EntityID(0), entity.EntityID(0)
		if was != nil {
			from = p.colonyTarget(was.target)
		}
		if is != nil {
			to = p.colonyTarget(is.target)
		}
		// One that is gone has no place any more; its end is told all the same.
		if pos, ok := game.S1MapPositions(p.M).Get(id); from == to || ok && facet.Fogged(p.M, pos.X, pos.Y) {
			return
		}
		p.h.queue.AnimalThreatChanged(event.AnimalThreatChanged{Metadata: p.meta(), AnimalID: uint64(id), PreviousTarget: uint64(from), TargetID: uint64(to)})
	})
	p.seen.beasts, p.seen.hunters = beasts, hunters
}

// colonyTarget is target if an attack on it is one on the colony: a person who
// is no raider, or a tame animal. Wild prey is none.
func (p *place) colonyTarget(target entity.EntityID) entity.EntityID {
	if !game.S1MapPositions(p.M).Has(target) {
		return 0
	}
	if game.S1Names(p.G).Has(target) {
		if _, raider := game.S1MapRaiders(p.M)[target]; raider {
			return 0
		}
		return target
	}
	if a := game.S1MapAnimals(p.M).Ref(target); a != nil && a.Tame && !a.Dead() {
		return target
	}
	return 0
}

func (p *place) breaks(buf []breakdown) []breakdown {
	all := game.S1Breaks(p.G)
	if len(all) == 0 {
		return buf
	}
	for _, id := range game.S1MapPawnIDs(p.M) {
		if b, ok := all[id]; ok {
			if kind := game.S1BreakStateKind(&b); mind.Hostile(kind) {
				buf = append(buf, breakdown{id, kind})
			}
		}
	}
	slices.SortFunc(buf, func(a, b breakdown) int { return cmp.Compare(a.id, b.id) })
	return buf
}

func (p *place) settleBreaks() {
	now := p.breaks(nil)
	if len(now) == 0 && len(p.seen.breaks) == 0 {
		return
	}
	merge(p.seen.breaks, now, func(a, b *breakdown) int { return cmp.Compare(a.id, b.id) }, func(was, is *breakdown) {
		if was != nil && is != nil && was.kind == is.kind {
			return
		}
		if was != nil {
			p.mentalThreat(was, false)
		}
		if is != nil {
			p.mentalThreat(is, true)
		}
	})
	p.seen.breaks = now
}

func (p *place) mentalThreat(b *breakdown, active bool) {
	at, ok := game.S1MapPositions(p.M).Get(b.id)
	if !ok || !game.S1Colonist(p.G, b.id) || facet.Fogged(p.M, at.X, at.Y) || active && !game.S1StandingRaider(p.G, b.id) {
		return
	}
	var target entity.EntityID
	if active {
		target = game.S1Mind(p.G).Target(b.id)
		if at, ok := game.S1MapPositions(p.M).Get(target); !ok || facet.Fogged(p.M, at.X, at.Y) {
			target = 0
		}
	}
	p.h.queue.PawnMentalThreatChanged(event.PawnMentalThreatChanged{Metadata: p.meta(), PawnID: uint64(b.id), TargetID: uint64(target), Break: b.kind.String(), Active: active})
}

func (p *place) roster(buf []entity.EntityID) []entity.EntityID {
	return append(append(buf, game.S1MapPawnIDs(p.M)...), game.S1MapRaiderIDs(p.M)...)
}

// pawnState is what the core keeps of a pawn without telling when it changes.
type pawnState struct {
	recreation lister.NeedBand
	hasBody    bool
	wounded    bool
	tendDue    bool
	diseases   [4]uint64 // a set of body.CondKind
	capacity   [5]int32
	pack       inventory.Pack
}

func (p *place) pawnState(id entity.EntityID, prev []inventory.Entry) (s pawnState) {
	g, w := p.G, p.h.wants
	if w.recreation {
		if joy, ok := game.S1Joy(g)[id]; ok {
			s.recreation = lister.RecreationBand(joy)
		} else {
			s.recreation = lister.BandOK
		}
	}
	if w.body {
		s.capacity = [5]int32{1000, 1000, 1000, 0, 0}
		if b := game.S1Bodies(g)[id]; b != nil {
			s.hasBody = true
			_, s.wounded = game.S1WoundView(g, id)
			s.capacity = [5]int32{b.Capacity(body.Consciousness), b.Capacity(body.Moving), b.Capacity(body.Manipulation), b.Pain(), body.Malnutrition(b)}
			for _, c := range b.Conds {
				if body.IsDisease(c.Kind) {
					s.diseases[c.Kind>>6] |= 1 << (c.Kind & 63)
				}
			}
		}
		s.tendDue = game.S1NeedsTending(g, id)
	}
	if w.pack {
		cur := game.S1Pack(g, id).Items
		if prev != nil && slices.EqualFunc(prev, cur, samePackEntry) {
			s.pack.Items = prev
		} else {
			s.pack.Items = slices.Clone(cur)
		}
	}
	return s
}

// settlePawns compares the pawns that were hurt or took another job, and all
// others in turn.
func (p *place) settlePawns(tick uint64) {
	look := func(ids []entity.EntityID, all bool) {
		for _, id := range ids {
			if all || uint64(id)%sweepEvery == tick%sweepEvery {
				p.settlePawn(id)
			}
		}
	}
	look(p.h.settled.hurt, true)
	look(p.seen.busy, true)
	p.seen.busy = p.seen.busy[:0]
	look(game.S1MapPawnIDs(p.M), false)
	look(game.S1MapRaiderIDs(p.M), false)
	if tick%sweepEvery == 0 {
		for id := range p.seen.pawns {
			if !p.listed(id) {
				delete(p.seen.pawns, id)
			}
		}
	}
}

func (p *place) listed(id entity.EntityID) bool {
	return slices.Contains(game.S1MapPawnIDs(p.M), id) || slices.Contains(game.S1MapRaiderIDs(p.M), id)
}

func (p *place) settlePawn(id entity.EntityID) {
	resident := slices.Contains(game.S1MapPawnIDs(p.M), id)
	if !resident && !slices.Contains(game.S1MapRaiderIDs(p.M), id) {
		return
	}
	was, known := p.seen.pawns[id]
	var prevPack []inventory.Entry
	if known {
		prevPack = was.pack.Items
	}
	now := p.pawnState(id, prevPack)
	p.seen.pawns[id] = now
	if !known {
		return
	}
	h := p.h
	pos, placed := game.S1MapPositions(p.M).Get(id)
	record, raids := game.S1MapRaiders(p.M)[id]
	if raids && !record.Leaving && (!placed || facet.Fogged(p.M, pos.X, pos.Y)) {
		return
	}
	present := placed && game.S1Names(p.G).Has(id) && game.S1Vital(p.G).Has(id)
	tell := func(verb event.Kind) {
		h.queue.PawnLife(event.PawnLife{Metadata: p.meta(), Verb: verb, PawnID: uint64(id)})
	}
	if h.wants.recreation && placed && resident && was.recreation != now.recreation {
		h.queue.NeedBandChanged(event.NeedBandChanged{Metadata: p.meta(), PawnID: uint64(id), Need: "recreation", Band: uint8(now.recreation), From: uint8(was.recreation)})
	}
	if h.wants.health {
		wound := was.wounded != now.wounded
		if present && (wound || was.hasBody != now.hasBody) ||
			wound && (resident || record.Leaving || game.S1Prison(p.G).Is(id)) ||
			resident && was.diseases != now.diseases || !was.tendDue && now.tendDue {
			tell(event.KindPawnBodyHealthChanged)
		}
	}
	if h.wants.capacity && present && was.capacity != now.capacity {
		tell(event.KindPawnCapacityChanged)
	}
	if h.wants.pack && present && !slices.EqualFunc(was.pack.Items, now.pack.Items, samePackEntry) {
		tell(event.KindPawnPackChanged)
	}
}

// samePackEntry compares what a provider reads of an entry of a pack. Food
// that got older is not the same: its freshness is one of the fields.
func samePackEntry(a, b inventory.Entry) bool {
	return a.ID == b.ID && a.Unload == b.Unload && a.Stack.Kind == b.Stack.Kind && a.Stack.Qty == b.Stack.Qty &&
		a.Stack.FreshTicks() == b.Stack.FreshTicks() && a.Stack.Rotten() == b.Stack.Rotten() && a.Stack.Dried == b.Stack.Dried && a.Stack.Poison == b.Stack.Poison
}

func (h *Hub) stashed(buf []entity.EntityID) []entity.EntityID {
	if w := game.S1WorldSt(h.world.G); w != nil {
		for i, all := 0, game.S1WorldStateStashed(w); i < len(all); i++ {
			if r := &all[i]; r.Beast == nil {
				buf = append(buf, game.S1StashRecID(r))
			}
		}
	}
	return buf
}

// settleStash tells who left a map for a caravan, a pod or a casket and who came
// back. Their health record stays, so its store tells nothing.
func (h *Hub) settleStash() {
	now := h.stashed(nil)
	where := func(id entity.EntityID, last bool) (uint32, bool) {
		for _, m := range h.world.Maps() {
			p := h.maps[m]
			if last && slices.Contains(p.seen.roster, id) || !last && p.listed(id) {
				return p.ID, true
			}
		}
		return 0, false
	}
	if !slices.Equal(h.settled.stashed, now) {
		merge(h.settled.stashed, now, func(a, b *entity.EntityID) int { return cmp.Compare(*a, *b) }, func(was, is *entity.EntityID) {
			switch {
			case was == nil:
				if m, ok := where(*is, true); ok {
					h.queue.PawnLife(event.PawnLife{Metadata: event.Meta{Map: m}, Verb: event.KindPawnDespawned, PawnID: uint64(*is)})
				}
			case is == nil:
				if m, ok := where(*was, false); ok {
					h.queue.PawnSpawned(event.PawnSpawned{Metadata: event.Meta{Map: m}, PawnID: uint64(*was)})
				}
			}
		})
		h.settled.stashed = now
	}
	for _, m := range h.world.Maps() {
		p := h.maps[m]
		p.seen.roster = p.roster(p.seen.roster[:0])
	}
}

func (h *Hub) caravans(buf []caravan) []caravan {
	game.S1Caravans(game.S1Trade(h.world.G), func(c *game.S1TraderCaravan) {
		e := caravan{group: c.GroupID, trader: c.Trader, faction: strconv.Itoa(c.Faction), kind: trade.DefOf(c.Kind).Key}
		for _, m := range h.world.Maps() {
			if game.S1MapPositions(m.M).Has(c.Trader) {
				e.mapID = m.ID
			}
		}
		buf = append(buf, e)
	})
	slices.SortFunc(buf, func(a, b caravan) int { return cmp.Compare(a.group, b.group) })
	return buf
}

func (h *Hub) settleCaravans() {
	any := len(h.settled.caravans) != 0
	game.S1Caravans(game.S1Trade(h.world.G), func(*game.S1TraderCaravan) { any = true })
	if !any {
		return
	}
	now := h.caravans(nil)
	merge(h.settled.caravans, now, func(a, b *caravan) int { return cmp.Compare(a.group, b.group) }, func(was, is *caravan) {
		switch {
		case was == nil:
			x, y := 0, 0
			if m := h.world.Map(is.mapID); m != nil {
				pos, _ := game.S1MapPositions(m.M).Get(is.trader)
				x, y = pos.X, pos.Y
			}
			h.queue.CaravanEntered(event.CaravanEntered{Metadata: event.Meta{Map: is.mapID}, CaravanID: is.group, FactionID: is.faction, CaravanKind: is.kind, X: x, Y: y})
		case is == nil:
			reason := "lost"
			if game.S1WentHome(h.world.G, was.trader) {
				reason = "departed"
			}
			h.queue.CaravanLeft(event.CaravanLeft{Metadata: event.Meta{Map: was.mapID}, CaravanID: was.group, FactionID: was.faction, CaravanKind: was.kind, Reason: reason})
		}
	})
	h.settled.caravans = now
}

func (h *Hub) relations() map[[2]entity.EntityID]relation {
	out := map[[2]entity.EntityID]relation{}
	for _, e := range game.S1SocialStateEdges(game.S1SocState(h.world.G)) {
		r := relation{pair: int(game.S1EdgePair(e).Kind), friend: *game.S1EdgeFriend(e), rival: *game.S1EdgeRival(e)}
		if r != (relation{}) {
			out[[2]entity.EntityID{game.S1EdgeLo(e), game.S1EdgeHi(e)}] = r
		}
	}
	return out
}

func (h *Hub) settleRelations() {
	was, now := h.settled.relations, h.relations()
	h.settled.relations = now
	var changed [][2]entity.EntityID
	for k, r := range now {
		if was[k] != r {
			changed = append(changed, k)
		}
	}
	for k := range was {
		if _, ok := now[k]; !ok {
			changed = append(changed, k)
		}
	}
	slices.SortFunc(changed, func(a, b [2]entity.EntityID) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	flag := map[bool]int{true: 1}
	for _, k := range changed {
		at := event.Meta{Map: h.current()}
		for _, m := range h.world.Maps() {
			if h.maps[m].listed(k[0]) {
				at.Map = m.ID
				break
			}
		}
		tell := func(first, second entity.EntityID, name string, before, after int) {
			if before != after {
				h.queue.RelationshipChanged(event.RelationshipChanged{Metadata: at, FirstID: uint64(first), SecondID: uint64(second), Relation: name, Before: before, After: after})
			}
		}
		a, b := was[k], now[k]
		tell(k[0], k[1], "romance", a.pair, b.pair)
		for d := range 2 {
			tell(k[d], k[1-d], "friend", flag[a.friend[d]], flag[b.friend[d]])
			tell(k[d], k[1-d], "rival", flag[a.rival[d]], flag[b.rival[d]])
		}
	}
}

func (h *Hub) standings(buf []standing) []standing {
	for _, f := range game.S1Ng1StateFactions(game.S1Ng(h.world.G)) {
		s := standing{id: f.ID, goodwill: f.Goodwill, events: len(f.Events)}
		if s.events > 0 {
			s.last = f.Events[s.events-1]
		}
		buf = append(buf, s)
	}
	return buf
}

func (h *Hub) settleGoodwill() {
	all := game.S1Ng1StateFactions(game.S1Ng(h.world.G))
	for i := range all {
		if i >= len(h.settled.factions) || h.settled.factions[i].id != all[i].ID {
			h.settled.factions = h.standings(nil) // a new list of factions is no change of heart
			return
		}
		f, s := &all[i], &h.settled.factions[i]
		if f.Goodwill == s.goodwill {
			continue
		}
		var last string
		if n := len(f.Events); n > 0 {
			last = f.Events[n-1]
		}
		reason := ""
		if len(f.Events) != s.events || last != s.last {
			reason = last
		}
		h.queue.FactionGoodwillChanged(event.FactionGoodwillChanged{FactionID: strconv.Itoa(f.ID), Before: s.goodwill, After: f.Goodwill, Delta: f.Goodwill - s.goodwill, Reason: reason})
		s.goodwill, s.events, s.last = f.Goodwill, len(f.Events), last
	}
}

func (h *Hub) settleResearch() {
	lab := game.S1Lab(h.world.G)
	if *h.settled.progress == lab.Prog {
		return
	}
	was := *h.settled.progress
	*h.settled.progress = lab.Prog
	book := game.S1SkillStateContent(game.S1Sk(h.world.G)).Research
	for _, d := range book.All() {
		if lab.Done(d.Project) && !book.Done(&was, d.Project) {
			h.queue.ResearchCompleted(event.ResearchCompleted{Metadata: event.Meta{Map: h.current()}, ID: book.Key(d.Project), Name: d.Name})
		}
	}
}

func (h *Hub) incidentStarted(key string) {
	if d, ok := game.S1SkillStateContent(game.S1Sk(h.world.G)).Incidents.ByName(key); ok {
		h.queue.IncidentStarted(event.IncidentStarted{ID: d.Key, Name: d.Name, Outcome: "fired"})
	}
}

func (h *Hub) incidentOver(mapID uint32, id incident.ID) {
	d := game.S1SkillStateContent(game.S1Sk(h.world.G)).Incidents.DefOf(id)
	h.queue.IncidentResolved(event.IncidentResolved{Metadata: event.Meta{Map: mapID}, ID: d.Key, Name: d.Name, Outcome: "expired"})
}

// settleSky ends what hangs over the first map only.
func (h *Hub) settleSky(tick uint64) {
	state := game.S1MapIncidents(h.world.Maps()[0].M)
	if was := h.settled.climate; was != 0 && was != state.Climate {
		h.incidentOver(0, was)
	}
	h.settled.climate = state.Climate
	if tick != 0 && tick == state.EclipseUntil {
		h.incidentOver(0, incident.Eclipse)
	}
	if tick != 0 && tick == state.FalloutUntil {
		h.incidentOver(0, incident.ToxicFallout)
	}
}

// settleCalendar tells a date that begins with this tick.
func (h *Hub) settleCalendar(tick uint64) {
	if tick == 0 || tick%clock.TicksPerDay != 0 {
		return
	}
	d := clock.DateAtPolicy(clock.Tick(tick), game.S1Clock(h.world.G).Calendar())
	date := event.CalendarDate{Day: d.Day, Quadrum: d.Quadrum, Year: d.Year}
	h.queue.NewDay(event.NewDay{CalendarDate: date})
	if d.Day == 0 {
		h.queue.NewQuadrum(event.NewQuadrum{CalendarDate: date})
		if d.Quadrum == 0 {
			h.queue.NewYear(event.NewYear{CalendarDate: date})
		}
	}
}
