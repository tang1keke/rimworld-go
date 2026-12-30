// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/api/internal/facts"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/randx"
)

// world is what the facts are about, as sets of names.
type world map[string]map[string]bool

var parts = []string{"item", "frame", "building", "plant", "zone", "fire", "raider", "mark", "job", "band", "pawn", "research"}

func newWorld() world {
	w := world{}
	for _, p := range parts {
		w[p] = map[string]bool{}
	}
	return w
}

func jobOf(r job.Record) string {
	if r.State == job.Idle || r.State == job.Fail || r.Kind == job.None || r.Kind.IsIdle() {
		return ""
	}
	return r.Kind.String()
}

// now reads the world itself.
func (c *told) now() world {
	w, g := newWorld(), c.g
	m := game.S1CurrentMap(g)
	width := game.S1MapGrid(m).Width()
	put := func(part, form string, args ...any) { w[part][fmt.Sprintf(form, args...)] = true }
	mark := func(on bool, kind string, target uint64) {
		if on {
			put("mark", "%s %d", kind, target)
		}
	}
	game.S1MapStacks(m).All(func(id entity.EntityID, s item.Stack) {
		put("item", "%d", id)
		mark(s.HaulMarked, "haul", uint64(id))
	})
	for _, id := range game.S1MapFrameIDs(m) {
		put("frame", "%d", id)
	}
	for _, id := range game.S1MapBldgIDs(m) {
		b, _ := game.S1MapBldgs(m).Get(id)
		put("building", "%d", id)
		mark(b.Deconstruct, "deconstruct", uint64(id))
	}
	for _, id := range game.S1MapPlantIDs(m) {
		p, _ := game.S1MapPlants(m).Get(id)
		put("plant", "%d", id)
		mark(p.Designated, "harvest", uint64(id))
		mark(p.Cut, "cut", uint64(id))
	}
	for _, z := range game.S1MapZones(m).Zones() {
		put("zone", "%d", z.ID)
	}
	for _, f := range game.S1FireStateFires(game.S1MapFire(m)) {
		put("fire", "%d,%d", f.X, f.Y)
	}
	for _, id := range game.S1MapRaiderIDs(m) {
		put("raider", "%d", id)
	}
	for k := range game.S1MapMines(m) {
		mark(true, "mine", uint64(k[1]*width+k[0]))
	}
	for k := range game.S1MapSmooths(m) {
		mark(true, "smooth", uint64(k[1]*width+k[0]))
	}
	game.S1MapAnimals(m).All(func(id entity.EntityID, a animal.State) {
		mark(a.Designated, "hunt", uint64(id))
		mark(a.TameMark, "tame", uint64(id))
	})
	game.S1MapJobs(m).All(func(id entity.EntityID, r job.Record) {
		if k := jobOf(r); k != "" {
			put("job", "%d %s", id, k)
		}
	})
	game.S1Vital(g).All(func(id entity.EntityID, v health.Record) {
		if game.S1IsStashed(g, id) {
			return
		}
		put("pawn", "%d", id)
		if n, ok := game.S1Need(g).Get(id); ok {
			put("band", "%d hunger %d", id, facts.HungerBand(n.Hunger))
			put("band", "%d rest %d", id, facts.RestBand(n.Rest))
		}
	})
	lab := game.S1Lab(g)
	for _, d := range game.S1SkillStateContent(game.S1Sk(g)).Research.All() {
		if lab.Done(d.Project) {
			put("research", "%s", d.Name)
		}
	}
	return w
}

// apply plays the facts onto w. One that contradicts it fails the test.
func (c *told) apply(w world, all []event.Event) {
	c.Helper()
	flip := func(e event.Event, on bool, part, form string, args ...any) {
		k := fmt.Sprintf(form, args...)
		if w[part][k] == on {
			c.Fatalf("tick %d: %s: %s %s is so already", e.Meta().Tick, e.Kind(), part, k)
		}
		if on {
			w[part][k] = true
		} else {
			delete(w[part], k)
		}
	}
	for _, e := range all {
		switch v := e.(type) {
		case event.Thing:
			part := map[event.Kind]string{event.KindItemAdded: "item", event.KindItemRemoved: "item", event.KindFrameAdded: "frame", event.KindFrameRemoved: "frame",
				event.KindBuildingAdded: "building", event.KindBuildingRemoved: "building", event.KindPlantAdded: "plant", event.KindPlantRemoved: "plant"}[v.Verb]
			if part != "" {
				flip(e, slices.Contains([]event.Kind{event.KindItemAdded, event.KindFrameAdded, event.KindBuildingAdded, event.KindPlantAdded}, v.Verb), part, "%d", v.ID)
			}
		case event.Zone:
			if v.Verb != event.KindZoneChanged {
				flip(e, v.Verb == event.KindZoneAdded, "zone", "%d", v.ZoneID)
			}
		case event.Fire:
			flip(e, v.Verb == event.KindFireStarted, "fire", "%d,%d", v.X, v.Y)
		case event.Raiders:
			if v.Verb != event.KindRaidersFled {
				flip(e, v.Verb == event.KindRaidersArrived, "raider", "%d", v.RaiderID)
			}
		case event.Designation:
			flip(e, v.Verb == event.KindDesignationAdded, "mark", "%s %d", v.What, v.TargetID)
		case event.JobStarted:
			flip(e, true, "job", "%d %s", v.PawnID, v.Job)
		case event.JobEnded:
			flip(e, false, "job", "%d %s", v.PawnID, v.Job)
		case event.NeedBandChanged:
			if v.Need != "recreation" {
				flip(e, false, "band", "%d %s %d", v.PawnID, v.Need, v.From)
				flip(e, true, "band", "%d %s %d", v.PawnID, v.Need, v.Band)
			}
		case event.PawnSpawned:
			flip(e, true, "pawn", "%d", v.PawnID)
		case event.PawnLife:
			if v.Verb == event.KindPawnDespawned {
				flip(e, false, "pawn", "%d", v.PawnID)
			}
		case event.ResearchCompleted:
			flip(e, true, "research", "%s", v.Name)
		}
	}
}

// agree compares w with the world now. The bands of a new pawn are taken over:
// only their changes are told.
func (c *told) agree(w world, when string) {
	c.Helper()
	now := c.now()
	known := map[string]bool{}
	for k := range w["band"] {
		var id, need string
		fmt.Sscan(k, &id, &need)
		known[id+need] = true
	}
	for k := range now["band"] {
		var id, need string
		if fmt.Sscan(k, &id, &need); !known[id+need] {
			w["band"][k] = true
		}
	}
	for k := range w["band"] {
		var id string
		if fmt.Sscan(k, &id); !now["pawn"][id] {
			delete(w["band"], k)
		}
	}
	for _, part := range parts {
		if maps.Equal(w[part], now[part]) {
			continue
		}
		for k := range w[part] {
			if !now[part][k] {
				c.Errorf("%s: %s %s is no more, nobody was told", when, part, k)
			}
		}
		for k := range now[part] {
			if !w[part][k] {
				c.Errorf("%s: %s %s is new, nobody was told", when, part, k)
			}
		}
		c.FailNow()
	}
}

// blowsInOrder checks that a blow is told right after what it did: somebody
// downed by a raider, somebody dead.
func blowsInOrder(t *testing.T, all []event.Event) {
	t.Helper()
	blow := func(from int, target uint64) (event.DamageResolved, bool) {
		for _, e := range all[from:] {
			if b, ok := e.(event.DamageResolved); ok && b.TargetID == target {
				return b, true
			}
		}
		return event.DamageResolved{}, false
	}
	for i, e := range all {
		switch v := e.(type) {
		case event.PawnDownedByRaid:
			if b, ok := all[min(i+1, len(all)-1)].(event.DamageResolved); !ok || b.TargetID != v.PawnID || b.SourceID != v.RaiderID || b.Killed {
				t.Fatalf("%+v is followed by %+v", v, b)
			}
		case event.PawnDied:
			if v.Cause == health.CauseInjury.String() && v.KillerID != 0 {
				if b, ok := blow(i, v.PawnID); !ok || !b.Killed || b.SourceID != v.KillerID {
					t.Fatalf("%+v is followed by %+v", v, b)
				}
			}
		}
	}
}

// prepare lays out what the random commands do not find by themselves: found
// goods to mark, a ripe field and a fire.
func prepare(g *game.Game) {
	x, y := game.S1Home(g)
	stacks := game.S1MapStacks(game.S1CurrentMap(g))
	for i := range 12 {
		if id, err := g.SpawnStack(item.Steel, 5, x-6+i, y+6); err == nil {
			st, _ := stacks.Get(id)
			st.Unclaimed = true
			stacks.Set(id, st)
		}
		g.SpawnCrop("potato", x-6+i, y+8, 100)
	}
	g.Enqueue(command.Command{Kind: command.DesignateHaul, Enabled: true, X: x - 6, Y: y + 6, X2: x + 5, Y2: y + 6})
	g.Enqueue(command.Command{Kind: command.DesignateHarvest, X: x - 6, Y: y + 8, X2: x + 5, Y2: y + 8})
	g.Enqueue(command.Command{Kind: command.DevStartFire, X: x + 9, Y: y + 9})
}

// Whatever a colony does over many ticks, the facts told give the world as it
// is, and listening changes nothing.
func TestFactsGiveTheWorldAfterRandomTicks(t *testing.T) {
	for name, start := range map[string]func() *game.Game{
		"landed": func() *game.Game { return scene.Landed(11, 80) },
		"legacy": func() *game.Game {
			g, err := game.S1NewColony(game.Config{Seed: 5, Width: 60, Height: 60}, []string{"Ada", "Bo", "Cy", "Dee"})
			if err != nil {
				t.Fatal(err)
			}
			return g
		},
	} {
		t.Run(name, func(t *testing.T) {
			g, plain := start(), start()
			c := listen(t, g, nil)
			w := c.now()
			r, same := randx.New(77), randx.New(77)
			count, seq, last := map[event.Kind]int{}, uint64(0), uint64(0)
			for tick := 0; tick < 6000; {
				n := 1 + r.IntN(12)
				same.IntN(12)
				for _, s := range [2]struct {
					g *game.Game
					r *randx.Rand
				}{{g, r}, {plain, same}} {
					if s.r.IntN(2) == 0 {
						s.g.Enqueue(scene.AnyCommand(s.g, s.r))
					}
					if s.r.IntN(5) == 0 {
						scene.AnyEvent(s.g, s.r)
					}
					switch {
					case tick < 2000 && tick+n >= 2000:
						s.g.RaidArmed(item.Club, item.Club, item.Club)
					case tick == 0:
						prepare(s.g)
					case tick < 1000 && tick+n >= 1000:
						s.g.AddResearch(game.S1SkillStateContent(game.S1Sk(s.g)).Research.All()[0].Name, 1<<20)
					}
					s.g.Step(n)
				}
				tick += n
				for _, e := range c.facts {
					m := e.Meta()
					if m.Tick != last {
						last, seq = m.Tick, 0
					}
					if seq++; m.Sequence != seq {
						t.Fatalf("tick %d: %s has sequence %d, want %d", m.Tick, e.Kind(), m.Sequence, seq)
					}
					count[e.Kind()]++
					if d, ok := e.(event.Designation); ok && d.Verb == event.KindDesignationAdded {
						count[event.Kind("mark "+d.What)]++
					}
				}
				blowsInOrder(t, c.facts)
				c.apply(w, c.facts)
				c.facts = nil
				c.agree(w, fmt.Sprint("tick ", tick))
			}
			for id, r := range game.S1MapRaiders(game.S1CurrentMap(g)) {
				if r.Mode == raid.Fleeing && count[event.KindRaidersFled] == 0 {
					t.Errorf("raider %d flees and nobody was told", id)
				}
			}
			if g.StateHash() != plain.StateHash() {
				t.Error("listening changed the colony")
			}
			for _, k := range slices.Sorted(maps.Keys(count)) {
				t.Log(k, count[k])
			}
			for _, k := range []event.Kind{event.KindFireStarted, event.KindFireExtinguished, event.KindRaidGroupStarted, event.KindRaidersArrived,
				event.KindDamageResolved, event.KindPawnDownedByRaid, event.KindPawnDied, event.KindItemConsumed, event.KindJobCompleted, event.KindResearchCompleted,
				event.KindZoneChanged, event.KindBuildingConstructed, event.KindPawnBodyHealthChanged, event.KindPawnCapacityChanged,
				"mark mine", "mark haul", "mark cut", "mark harvest", "mark hunt", "mark deconstruct"} {
				if count[k] == 0 {
					t.Errorf("the scene has no %s", k)
				}
			}
		})
	}
}
