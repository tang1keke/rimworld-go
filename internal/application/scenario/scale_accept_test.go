// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scenario_test

import (
	"bytes"
	"runtime"
	"testing"
	"time"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/scenario"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/testkit/perfgate"
)

// settleTicks is the CI settle: an un-warmed fixture runs this long before
// anything is measured.
const settleTicks = 300

// memDelta runs f and returns the mallocs and bytes allocated while it ran.
func memDelta(f func()) (mallocs, bytes uint64) {
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	f()
	runtime.ReadMemStats(&m1)
	return m1.Mallocs - m0.Mallocs, m1.TotalAlloc - m0.TotalAlloc
}

// allocsPerTick is the mean mallocs a tick makes over n ticks.
func allocsPerTick(g *game.Game, n int) float64 {
	m, _ := memDelta(func() { g.Step(n) })
	return float64(m) / float64(n)
}

// warmAllocsPerTick is allocsPerTick over 200 ticks that follow 600 more
// (the three windows the baselines were measured after, so the count does
// not depend on whether the timing windows ran).
func warmAllocsPerTick(g *game.Game) float64 {
	g.Step(600)
	return allocsPerTick(g, 200)
}

// quietWorld is the mean mallocs and bytes, and the fastest time, of one
// World() read on a quiet night tick over runs ticks, view cache on (the
// renderer's setting).
func quietWorld(g *game.Game, runs int) (mallocs, bytes uint64, fastest time.Duration) {
	g.SkipTo(int(g.Tick())/clock.TicksPerDay+2, 22) // night: the plants rest
	g.SetViewCache(true)
	g.Step(60)
	_ = g.World()
	fastest = time.Duration(1 << 62)
	for range runs {
		g.Step(1)
		var d time.Duration
		m, b := memDelta(func() { d = timed(func() { _ = g.World() }) })
		mallocs += m
		bytes += b
		fastest = min(fastest, d)
	}
	return mallocs / uint64(runs), bytes / uint64(runs), fastest
}

// tickWindow is the fastest mean time per tick over three windows of n ticks
// (one stray stall is the machine, not the tick).
func tickWindow(g *game.Game, n int) time.Duration {
	best := time.Duration(1 << 62)
	for range 3 {
		best = min(best, timed(func() { g.Step(n) })/time.Duration(n))
	}
	return best
}

// fastest is the least time of three runs of f.
func fastest(f func()) time.Duration {
	best := time.Duration(1 << 62)
	for range 3 {
		best = min(best, timed(f))
	}
	return best
}

func saveBytes(tb testing.TB, g *game.Game) []byte {
	tb.Helper()
	var buf bytes.Buffer
	if err := g.Save(&buf, "accept"); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func loadBytes(tb testing.TB, data []byte) *game.Game {
	tb.Helper()
	g, _, err := game.Load(bytes.NewReader(data))
	if err != nil {
		tb.Fatal(err)
	}
	return g
}

// roundTrip saves g, loads it and requires an equal StateHash; it returns
// the save bytes.
func roundTrip(tb testing.TB, g *game.Game) []byte {
	tb.Helper()
	data := saveBytes(tb, g)
	if a, b := g.StateHash(), loadBytes(tb, data).StateHash(); a != b {
		tb.Fatalf("save/load round trip: hash %x became %x", a, b)
	}
	return data
}

// heapAfterGC is the live heap in bytes after two collections.
func heapAfterGC() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// timed returns how long f took.
func timed(f func()) time.Duration {
	t0 := time.Now()
	f()
	return time.Since(t0)
}

// CI budgets for AC-4, on a 250² colony of 20 with Crowd{10000, 10000}.
// Measured 2026-11-30, vm.loadavg 10.5 (allocation counts do not depend on
// load), fewest of 3 runs per build, each under -race and without:
//
//   - allocs a tick over 200 ticks after 300 settle: 3.1 race / 2.0 plain,
//     the same with and without the crowd. The design ratio (crowded <=
//     1.10 x plain + 50) is met by far and is asserted as it is;
//   - save bytes: 280192 crowded (123657 plain), x1.25 = 350240;
//   - quiet-tick World() (view cache on): max 185 allocs and 91913 B (race),
//     x1.25 = 232 allocs and 114892 B.
const (
	ciCrowdStacks    = 10000
	ciCrowdPlants    = 10000
	ciCrowdRatio     = 1.10
	ciCrowdSlack     = 50
	ciCrowdSaveBytes = 350240
	ciWorldAllocs    = 232
	ciWorldBytes     = 114892
)

// TestCrowdTickCostFlat (AC-4, CI): 20k idle forbidden stacks and wild
// plants add (almost) nothing to a tick's allocations or to the quiet-tick
// view, the save stays within budget and its round trip is equal.
func TestCrowdTickCostFlat(t *testing.T) {
	plain, _, err := scenario.Build(1, 250, 250, scenario.DefaultColonists)
	if err != nil {
		t.Fatal(err)
	}
	crowded, _, err := scenario.BuildCrowded(1, 250, 250, scenario.DefaultColonists,
		scenario.Crowd{Stacks: ciCrowdStacks, Plants: ciCrowdPlants})
	if err != nil {
		t.Fatal(err)
	}
	plain.Step(settleTicks)
	crowded.Step(settleTicks)
	a, c := allocsPerTick(plain, 200), allocsPerTick(crowded, 200)
	t.Logf("allocs/tick: plain %.2f, crowded %.2f", a, c)
	if limit := ciCrowdRatio*a + ciCrowdSlack; c > limit {
		t.Errorf("crowded tick allocs %.2f, over %.2f (%.2f x plain %.2f + %d)", c, limit, ciCrowdRatio, a, ciCrowdSlack)
	}
	data := roundTrip(t, crowded)
	t.Logf("save bytes: %d", len(data))
	if len(data) > ciCrowdSaveBytes {
		t.Errorf("save is %d B, budget %d", len(data), ciCrowdSaveBytes)
	}
	wa, wb, _ := quietWorld(crowded, 20)
	t.Logf("quiet World(): %d allocs, %d B", wa, wb)
	if wa > ciWorldAllocs || wb > ciWorldBytes {
		t.Errorf("quiet World() %d allocs, %d B; budget %d, %d", wa, wb, ciWorldAllocs, ciWorldBytes)
	}
}

// Opt-in budgets for AC-4 at 100,000 entities (500² map, 20 colonists,
// Crowd{50000, 50000}, TicksPerHour settle; the thirds of the settle differ by
// 13%, under the 20% rule). Measured 2026-11-30, vm.loadavg 10.8-13.7 (the
// machine was shared; a quiet one only runs faster), best of 3 windows:
//
//   - tick 144.8 us (min of 3 windows of 200 ticks) x1.5 = 218 us;
//   - save 60.7 ms, load 63.4 ms (fastest of 3) x1.5 = 92 ms, 96 ms;
//   - first World() after a quiet tick 7.33 ms x1.5 = 11 ms;
//   - allocs a tick 1.55 race / 0.44 plain, x1.25 of the larger = 2;
//   - save bytes 1198466 (the same race and plain) x1.25 = 1498083;
//   - quiet World(): 185 allocs, 146934 B (race) x1.25 = 232, 183668.
const (
	crowd100kStacks    = 50000
	crowd100kPlants    = 50000
	crowd100kTick      = 218 * time.Microsecond
	crowd100kSave      = 92 * time.Millisecond
	crowd100kLoad      = 96 * time.Millisecond
	crowd100kWorld     = 11 * time.Millisecond
	crowd100kAllocs    = 2
	crowd100kSaveBytes = 1498083
	crowd100kWAllocs   = 232
	crowd100kWBytes    = 183668
)

func crowd100k(tb testing.TB) *game.Game {
	tb.Helper()
	g, _, err := scenario.BuildCrowded(1, 500, 500, scenario.DefaultColonists,
		scenario.Crowd{Stacks: crowd100kStacks, Plants: crowd100kPlants})
	if err != nil {
		tb.Fatal(err)
	}
	g.Step(clock.TicksPerHour)
	return g
}

func within(t *testing.T, what string, got, budget time.Duration) {
	t.Helper()
	t.Logf("%s %v (budget %v)", what, got, budget)
	if got > budget {
		t.Errorf("%s %v, budget %v", what, got, budget)
	}
}

// TestCrowd100kBudget (AC-4, opt-in): allocations and sizes under
// RIMWORLD_SCALE=1; wall-clock budgets also need RIMWORLD_TIMING=1.
func TestCrowd100kBudget(t *testing.T) {
	perfgate.Scale(t)
	g := crowd100k(t)
	var worldFastest time.Duration
	timingRan := false
	t.Run("timing", func(t *testing.T) {
		perfgate.Timing(t)
		timingRan = true
		within(t, "tick", tickWindow(g, 200), crowd100kTick)
		var data []byte
		within(t, "save", fastest(func() { data = saveBytes(t, g) }), crowd100kSave)
		within(t, "load", fastest(func() { loadBytes(t, data) }), crowd100kLoad)
	})
	a := warmAllocsPerTick(g)
	t.Logf("allocs/tick %.2f (budget %d)", a, crowd100kAllocs)
	if a > crowd100kAllocs {
		t.Errorf("allocs a tick %.2f, budget %d", a, crowd100kAllocs)
	}
	data := roundTrip(t, g)
	t.Logf("save bytes %d (budget %d)", len(data), crowd100kSaveBytes)
	if len(data) > crowd100kSaveBytes {
		t.Errorf("save is %d B, budget %d", len(data), crowd100kSaveBytes)
	}
	var wa, wb uint64
	wa, wb, worldFastest = quietWorld(g, 20)
	t.Logf("quiet World(): %d allocs, %d B", wa, wb)
	if wa > crowd100kWAllocs || wb > crowd100kWBytes {
		t.Errorf("quiet World() %d allocs, %d B; budget %d, %d", wa, wb, crowd100kWAllocs, crowd100kWBytes)
	}
	if timingRan {
		within(t, "World()", worldFastest, crowd100kWorld)
	}
}

// BenchmarkCrowd100k reports the cost of a tick, a save, a load and a quiet
// view at 100,000 idle entities. Opt-in: RIMWORLD_SCALE=1.
func BenchmarkCrowd100k(b *testing.B) {
	perfgate.Scale(b)
	g := crowd100k(b)
	b.Run("tick", func(b *testing.B) {
		for b.Loop() {
			g.Step(1)
		}
		b.ReportMetric(b.Elapsed().Seconds()*1e3/float64(b.N), "ms/tick")
	})
	data := saveBytes(b, g)
	b.Run("save", func(b *testing.B) {
		for b.Loop() {
			saveBytes(b, g)
		}
		b.ReportMetric(float64(len(data))/(1<<20), "save-MiB")
	})
	b.Run("load", func(b *testing.B) {
		for b.Loop() {
			loadBytes(b, data)
		}
	})
	b.Run("view", func(b *testing.B) {
		g.SetViewCache(true)
		var spent time.Duration
		for b.Loop() {
			b.StopTimer()
			g.Step(1)
			b.StartTimer()
			spent += timed(func() { _ = g.World() })
		}
		b.ReportMetric(spent.Seconds()*1e3/float64(b.N), "world-ms")
	})
}

// AC-5 budgets for a generated 1024² map (NewColony, no crowd; the three
// colonists of the start kit), TicksPerHour settle (thirds differ by 3%).
// Measured 2026-11-30, vm.loadavg 10.8-12.4, best of 3:
//
//   - generation 159.9 ms (fastest of 3 builds) x1.5 = 240 ms;
//   - tick 205.8 us (min of 3 windows of 200) x1.5 = 309 us;
//   - save 49.5 ms, load 114.1 ms (fastest of 3) x1.5 = 75 ms, 172 ms;
//   - allocs a tick 2.62 race / 1.67 plain, x1.25 of the larger = 4;
//   - save bytes 1314528 (race; 1303938 plain) x1.25 = 1643160;
//   - heap after GC, after the settle, from before the build: 153.9 MiB
//     (153.0 race) x1.25 = 193 MiB; not asserted under -race.
const (
	map1024Side      = 1024
	map1024Gen       = 240 * time.Millisecond
	map1024Tick      = 309 * time.Microsecond
	map1024Save      = 75 * time.Millisecond
	map1024Load      = 172 * time.Millisecond
	map1024Allocs    = 4
	map1024SaveBytes = 1643160
	map1024HeapMiB   = 193
)

func newMap1024() *game.Game {
	return game.NewColony(game.Config{Seed: 1, Width: map1024Side, Height: map1024Side})
}

// TestMap1024 (AC-5, opt-in): generation, tick, save/load and memory of a
// 1024² map. Wall-clock budgets also need RIMWORLD_TIMING=1; the heap
// budget is not asserted under -race.
func TestMap1024(t *testing.T) {
	perfgate.Scale(t)
	h0 := heapAfterGC()
	g := newMap1024()
	g.Step(clock.TicksPerHour)
	if !perfgate.Race {
		heap := float64(heapAfterGC()-h0) / (1 << 20)
		t.Logf("heap %.1f MiB (budget %d)", heap, map1024HeapMiB)
		if heap > map1024HeapMiB {
			t.Errorf("heap %.1f MiB, budget %d", heap, map1024HeapMiB)
		}
	}
	a := warmAllocsPerTick(g)
	t.Logf("allocs/tick %.2f (budget %d)", a, map1024Allocs)
	if a > map1024Allocs {
		t.Errorf("allocs a tick %.2f, budget %d", a, map1024Allocs)
	}
	data := roundTrip(t, g)
	t.Logf("save bytes %d (budget %d)", len(data), map1024SaveBytes)
	if len(data) > map1024SaveBytes {
		t.Errorf("save is %d B, budget %d", len(data), map1024SaveBytes)
	}
	t.Run("timing", func(t *testing.T) {
		perfgate.Timing(t)
		within(t, "generation", fastest(func() { _ = newMap1024() }), map1024Gen)
		within(t, "tick", tickWindow(g, 200), map1024Tick)
		within(t, "save", fastest(func() { saveBytes(t, g) }), map1024Save)
		within(t, "load", fastest(func() { loadBytes(t, data) }), map1024Load)
	})
	runtime.KeepAlive(g)
}

// BenchmarkMap1024 reports generation, tick, save and load of a 1024² map,
// and its heap. Opt-in: RIMWORLD_SCALE=1.
func BenchmarkMap1024(b *testing.B) {
	perfgate.Scale(b)
	var g *game.Game
	b.Run("generate", func(b *testing.B) {
		h0 := heapAfterGC()
		for b.Loop() {
			g = newMap1024()
		}
		b.ReportMetric(float64(heapAfterGC()-h0)/(1<<20), "heap-MiB")
	})
	g.Step(clock.TicksPerHour)
	b.Run("tick", func(b *testing.B) {
		for b.Loop() {
			g.Step(1)
		}
	})
	data := saveBytes(b, g)
	b.Run("save", func(b *testing.B) {
		for b.Loop() {
			saveBytes(b, g)
		}
		b.ReportMetric(float64(len(data))/(1<<20), "save-MiB")
	})
	b.Run("load", func(b *testing.B) {
		for b.Loop() {
			loadBytes(b, data)
		}
	})
}

// mapCost is a map's memory and save size per cell.
type mapCost struct{ heapPerCell, savePerCell float64 }

func measureMap(t *testing.T, side int) mapCost {
	t.Helper()
	h0 := heapAfterGC()
	g := game.NewColony(game.Config{Seed: 1, Width: side, Height: side})
	heap := heapAfterGC() - h0
	g.Step(settleTicks)
	data := roundTrip(t, g)
	runtime.KeepAlive(g)
	cells := float64(side * side)
	return mapCost{float64(heap) / cells, float64(len(data)) / cells}
}

// mapScalingRatio is the design ratio: a map twice as wide may cost at most
// 1.25 x as much per cell. Measured 2026-11-30 (vm.loadavg 10.5): heap
// 97.6 B/cell at 256 and 97.2 at 512; save 1.59 B/cell at 256 (104539 B)
// and 1.27 at 512 (331851 B): met, asserted as it is.
const mapScalingRatio = 1.25

// TestMapScalingPerCell (AC-5, CI proxy): 1024² never runs in default CI
// (its heap is about 154 MiB, far over a runner's share), so a 256² and a
// 512² map stand for it: heap and save bytes per cell must not grow past
// 1.25 x, and the round trip at each size gives an equal hash.
func TestMapScalingPerCell(t *testing.T) {
	small, large := measureMap(t, 256), measureMap(t, 512)
	t.Logf("256: %.1f heap B/cell, %.2f save B/cell; 512: %.1f, %.2f",
		small.heapPerCell, small.savePerCell, large.heapPerCell, large.savePerCell)
	if large.heapPerCell > mapScalingRatio*small.heapPerCell {
		t.Errorf("heap per cell %.1f at 512, over %.2f x %.1f at 256", large.heapPerCell, mapScalingRatio, small.heapPerCell)
	}
	if large.savePerCell > mapScalingRatio*small.savePerCell {
		t.Errorf("save per cell %.2f at 512, over %.2f x %.2f at 256", large.savePerCell, mapScalingRatio, small.savePerCell)
	}
}
