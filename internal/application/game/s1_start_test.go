// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"testing"

	"rimworld-go/internal/application/game/pathstage"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/internal/domain/world/temperature"
	"rimworld-go/internal/platform/pool"
	"rimworld-go/pkg/randx"
)

func buildTestSetupGame(t *testing.T, dayZero bool, p pathstage.Pool) *Game {
	t.Helper()
	cal := clock.CalendarPolicy{DaysPerQuadrum: 60, Revision: 1}
	cl := temperature.Climate{YearMean: 160, Amplitude: 110, DaySwing: 40, PeakDay: 60, Calendar: cal}
	def, ok := scenario.Builtin("broken_hull")
	if !ok {
		t.Fatal("missing broken_hull scenario")
	}
	def.People = 2
	const seed uint64 = 17
	setup := &Setup{
		Scenario:    def,
		Storyteller: "steady",
		Preset:      difficulty.Settled,
		Difficulty:  difficulty.Of(difficulty.Settled),
		Site: site.Site{
			Biome:   biome.TemperateForest,
			Climate: cl,
			Stones:  []geology.Stone{geology.Granite, geology.Marble},
		},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(seed)),
		MapSize:  80,
		Season:   SeasonSpring,
		Seed:     seed,
	}
	setup.Colonists = NewCandidatePool(seed, def.Apply()).Selected()
	b := NewColonyBuilder(Config{
		Setup:          setup,
		Seed:           seed,
		Width:          80,
		Height:         80,
		Calendar:       cal,
		Climate:        &cl,
		Pool:           p,
		StartAtDayZero: dayZero,
	})
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	g := b.Game()
	if g == nil {
		t.Fatal("colony not built")
	}
	return g
}

func TestS1StartAtDayZeroStamps(t *testing.T) {
	t.Parallel()
	cal := clock.CalendarPolicy{DaysPerQuadrum: 60, Revision: 1}

	// Without StartAtDayZero, PeakDay 60 on a 60-day quadrum starts Spring on day 210.
	normal := buildTestSetupGame(t, false, nil)
	if normal.ng.startDay != 210 {
		t.Fatalf("default spring startDay = %d, want 210", normal.ng.startDay)
	}

	g := buildTestSetupGame(t, true, nil)
	now := uint64(clock.StartingMorning())
	if g.ng.startDay != 0 || uint64(g.clock.Now()) != now {
		t.Fatalf("day-zero startDay=%d tick=%d, want 0 and %d", g.ng.startDay, g.clock.Now(), now)
	}
	if len(g.ng.pods) == 0 {
		t.Fatal("expected arrival pods")
	}
	for i, pod := range g.ng.pods {
		if pod.Tick < now+podFall || pod.Tick > now+podFall+podStagger {
			t.Fatalf("pod %d Tick = %d, want in [%d, %d]", i, pod.Tick, now+podFall, now+podFall+podStagger)
		}
	}
	// Steady storyteller first threat is day 6+; relative to day 0, far below day 210.
	if g.nextThreat < 6*clock.TicksPerDay || g.nextThreat >= 30*clock.TicksPerDay {
		t.Fatalf("nextThreat = %d (day %d), want from day 0 on", g.nextThreat, g.nextThreat/clock.TicksPerDay)
	}
	if len(g.animalIDs) == 0 {
		t.Fatal("expected wild animals on the map")
	}
	for _, id := range g.animalIDs {
		a, ok := g.animals.Get(id)
		if !ok {
			t.Fatalf("missing animal %d", id)
		}
		if a.NextThink < now || a.NextThink >= now+300 {
			t.Fatalf("animal %d NextThink = %d, want in [%d, %d)", id, a.NextThink, now, now+300)
		}
		life := animal.LifeOf(a.Species)
		age := animal.AgeDays(a.Born, now, a.Species, cal)
		lo, hi := life.LifeDays*2/10-1, life.LifeDays*8/10+1
		if age < lo || age > hi {
			t.Fatalf("animal %d (%v) age = %d days at day 0, want in [%d, %d]", id, a.Species, age, lo, hi)
		}
	}

	g.Step(600)
	var buf bytes.Buffer
	if err := g.Save(&buf, "dayzero"); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.StateHash() != g.StateHash() {
		t.Fatalf("loaded hash %x != %x", loaded.StateHash(), g.StateHash())
	}
	g.Step(300)
	loaded.Step(300)
	if loaded.StateHash() != g.StateHash() {
		t.Fatalf("post-load hash %x != %x", loaded.StateHash(), g.StateHash())
	}
}

type countingPool struct {
	*pool.Pool
	runs int
}

func (c *countingPool) Run(n int, task func(lane, i int)) {
	c.runs++
	c.Pool.Run(n, task)
}

func seedSecondMapHerd(t *testing.T, g *Game, id MapID) {
	t.Helper()
	cur := g.mapState
	m := mapByID(g, uint32(id))
	if m == nil {
		t.Fatalf("map %d not found", id)
	}
	g.mapState = m
	bareGround(g)
	fenceRing(t, g, 10, 10, 21, 21)
	for i := range 30 {
		x, y := 11+i%10, 11+i/10*2
		aid := wildAt(t, g, x, y)
		a, _ := g.animals.Get(aid)
		g.animalGoTo(aid, &a, 31-x, 31-y)
		g.animals.Set(aid, a)
	}
	g.mapState = cur
}

func TestS1PoolReachesLaterOpenedMap(t *testing.T) {
	t.Parallel()

	// Case 1: after New (via Config.Pool on ColonyBuilder), a map opened later runs on the pool.
	runAfterNew := func(p pathstage.Pool) (uint64, pathstage.Pool) {
		b := NewColonyBuilder(Config{Seed: 21, Width: 64, Height: 64, Pool: p})
		if _, _, done := b.Step(1); !done {
			t.Fatal("legacy builder did not finish")
		}
		g := b.Game()
		mid, ok := DevOpenMap(g, -1)
		if !ok {
			t.Fatal("DevOpenMap failed")
		}
		seedSecondMapHerd(t, g, mid)
		g.Step(60)
		return g.StateHash(), mapByID(g, uint32(mid)).regs.paths.Pool()
	}
	wantNew, _ := runAfterNew(nil)
	cpNew := &countingPool{Pool: pool.New(pool.Options{Lanes: 4, MinTasks: 1})}
	defer cpNew.Close()
	gotNew, gotPoolNew := runAfterNew(cpNew)
	if gotNew != wantNew {
		t.Fatalf("after-New second map hash %x != serial %x", gotNew, wantNew)
	}
	if gotPoolNew != pathstage.Pool(cpNew) {
		t.Fatalf("after-New second map pool = %v, want %v", gotPoolNew, cpNew)
	}
	if cpNew.runs == 0 {
		t.Fatal("after-New counting pool never ran")
	}

	// Case 2: after Load + S1Map.SetPool, a map opened later runs on the pool.
	base := NewColony(Config{Seed: 22, Width: 64, Height: 64})
	base.Step(10)
	var save bytes.Buffer
	if err := base.Save(&save, "pool"); err != nil {
		t.Fatal(err)
	}
	runAfterLoad := func(p pathstage.Pool) (uint64, pathstage.Pool) {
		g, _, err := Load(bytes.NewReader(save.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if p != nil {
			S1MapOf(g).SetPool(p)
		}
		mid, ok := DevOpenMap(g, -1)
		if !ok {
			t.Fatal("DevOpenMap failed after Load")
		}
		seedSecondMapHerd(t, g, mid)
		g.Step(60)
		return g.StateHash(), mapByID(g, uint32(mid)).regs.paths.Pool()
	}
	wantLoad, _ := runAfterLoad(nil)
	cpLoad := &countingPool{Pool: pool.New(pool.Options{Lanes: 4, MinTasks: 1})}
	defer cpLoad.Close()
	gotLoad, gotPoolLoad := runAfterLoad(cpLoad)
	if gotLoad != wantLoad {
		t.Fatalf("after-Load second map hash %x != serial %x", gotLoad, wantLoad)
	}
	if gotPoolLoad != pathstage.Pool(cpLoad) {
		t.Fatalf("after-Load second map pool = %v, want %v", gotPoolLoad, cpLoad)
	}
	if cpLoad.runs == 0 {
		t.Fatal("after-Load counting pool never ran")
	}
}
