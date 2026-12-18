// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package perf_test

import (
	"runtime"
	"testing"
	"time"

	"rimworld-go/internal/testkit/perfgate"
)

// Budgets, fixed from the baselines recorded in the run report before any
// assertion ran, never raised after a failing run. Allocation guards are
// ceil(baseline x 1.5) of the worst of the race and non-race baselines.
const (
	// allocsPerTick100: baseline 8.27 (9.27 under -race) mallocs per tick.
	allocsPerTick100 = 14.0
	// frameAllocs100/500/1000: baselines 367 (race), 546 and 552 mallocs per
	// frame (Step(1) plus World() with the view cache on).
	frameAllocs100  = 551.0
	frameAllocs500  = 820.0
	frameAllocs1000 = 828.0
	// scalingRatio: per-colonist allocs/frame at 100 colonists over those at
	// 50 (design: per-colonist cost must not grow with the colony).
	scalingRatio = 1.25

	// tickBudget100 is MASTER_SPEC.md 1476-1490: 100 colonists under 2 ms
	// mean per tick. Baseline 0.72 ms per frame, so well within target.
	tickBudget100 = 2.0 // ms
	// frameBudget is GAME_ARCHITECTURE_GAP_ANALYSIS.md:25: a 60 Hz frame.
	// 500c baseline p99 2.1 to 3.0 ms; 1000c best-window p99 8.2 to 13.5 ms,
	// the top of that range being above 0.8 x target (thin margin), and the
	// per-window mean grows with sim time (see the report).
	frameBudget = 16.67 // ms

	// The 1000c frame cost grows with sim time, so the best window (always
	// window 0) is not the sustained cost. These guards are fixed from the
	// six recorded runs (final windows after a 300 tick settle, load 10-12):
	// last-window mean 9.9, 10.4, 10.7, 12.3, 12.9, 14.0 ms and last/first
	// mean ratios 3.1, 3.2, 3.3, 3.7, 3.9, 4.1. Each guard is ceil(1.5 x
	// worst): 14.0 x 1.5 = 21 ms, 4.1 x 1.5 = 6.2 -> 6. They are regression
	// guards, not the spec: the 16.67 ms frame is met only in window 0
	// (AC-3 is [-]; growth finding open).
	lastMeanGuard1000 = 21.0 // ms
	growthGuard1000   = 6.0  // last-window mean over first-window mean
)

// TestColonyCI is the default-CI colony scale check. It builds 50 and 100
// colonists once each and runs the allocation budgets from the saved bytes.
// Every run is counted, not timed, so the budgets hold under -race.
func TestColonyCI(t *testing.T) {
	_, data100 := buildSaved(t, 100)
	t.Run("colony100-allocs", func(t *testing.T) {
		got := allocsPerTick(t, data100, 100)
		t.Logf("100 colonists: %.2f allocs/tick (budget %.1f)", got, allocsPerTick100)
		if got > allocsPerTick100 {
			t.Fatalf("allocs/tick = %.2f, budget %.1f", got, allocsPerTick100)
		}
	})
	t.Run("frame-scaling", func(t *testing.T) {
		_, data50 := buildSaved(t, 50)
		t.Log("allocation scaling only: allocs per frame per colonist at 100 vs 50; says nothing about frame time at any colony size")
		for _, procs := range []int{0, 2} {
			if procs > 0 {
				prev := runtime.GOMAXPROCS(procs)
				defer runtime.GOMAXPROCS(prev)
			}
			a50 := allocsPerFrame(t, data50, 20)
			a100 := allocsPerFrame(t, data100, 20)
			t.Logf("GOMAXPROCS=%d: %.1f allocs/frame at 50c, %.1f at 100c", runtime.GOMAXPROCS(0), a50, a100)
			if a100 > frameAllocs100 {
				t.Errorf("100c allocs/frame = %.1f, budget %.1f", a100, frameAllocs100)
			}
			if per100, per50 := a100/100, a50/50; per100 > scalingRatio*per50 {
				t.Errorf("per-colonist allocs/frame %.2f at 100c exceeds %.2f x %.2f at 50c", per100, scalingRatio, per50)
			}
		}
	})
}

// TestColony100Budget asserts the 100 colonist mean tick time (opt-in).
func TestColony100Budget(t *testing.T) {
	perfgate.Timing(t)
	g, _ := buildSaved(t, 100)
	best := time.Duration(1<<63 - 1)
	for w := range 3 {
		t0 := time.Now()
		g.Step(500)
		d := time.Since(t0) / 500
		t.Logf("window %d: %.3f ms/tick", w, ms(d))
		best = min(best, d)
	}
	t.Logf("best window %.3f ms/tick (spec %.1f ms)", ms(best), tickBudget100)
	if ms(best) > tickBudget100 {
		t.Fatalf("100c mean tick %.3f ms exceeds %.1f ms", ms(best), tickBudget100)
	}
}

// TestColony500FrameBudget is AC-2: 500 colonists (heavy; opt-in).
func TestColony500FrameBudget(t *testing.T) {
	frameBudgetTest(t, 500, frameAllocs500)
}

// TestColony1000FrameBudget is AC-3: 1,000 colonists (heavy; opt-in).
func TestColony1000FrameBudget(t *testing.T) {
	frameBudgetTest(t, 1000, frameAllocs1000)
}

func frameBudgetTest(t *testing.T, n int, allocBudget float64) {
	perfgate.Scale(t)
	g, data := buildSaved(t, n)
	got := allocsPerFrame(t, data, 20)
	t.Logf("%d colonists: %.1f allocs/frame (budget %.1f)", n, got, allocBudget)
	if got > allocBudget {
		t.Errorf("allocs/frame = %.1f, budget %.1f", got, allocBudget)
	}
	t.Run("timing", func(t *testing.T) {
		perfgate.Timing(t)
		mean, p99, first, last := bestWindow(t, g, 3, 300)
		t.Logf("%d colonists: best window mean %.3f ms (MASTER_SPEC: 8 ms at 500c, 16 ms at 1,000c; not asserted), p99 %.3f ms (budget %.2f)",
			n, ms(mean), ms(p99), frameBudget)
		if n < 1000 && ms(p99) > frameBudget {
			t.Errorf("best-window p99 frame %.3f ms exceeds %.2f ms", ms(p99), frameBudget)
		}
		if n >= 1000 {
			// Per the lead's ruling the bare 16.67 ms is logged, not asserted:
			// the best-window p99 ranged 7.8 to 23.4 ms across loaded runs.
			t.Logf("spec gap (not asserted): best-window p99 %.3f ms vs %.2f ms", ms(p99), frameBudget)
			t.Logf("sustained: last-window mean %.3f ms (guard %.1f), last/first %.2f (guard %.1f); spec %.2f ms is met only in the first window (finding: frame cost grows with sim time)",
				ms(last), lastMeanGuard1000, float64(last)/float64(first), growthGuard1000, frameBudget)
			if ms(last) > lastMeanGuard1000 {
				t.Errorf("last-window mean %.3f ms exceeds guard %.1f ms", ms(last), lastMeanGuard1000)
			}
			if r := float64(last) / float64(first); r > growthGuard1000 {
				t.Errorf("last/first window mean %.2f exceeds guard %.1f", r, growthGuard1000)
			}
		}
	})
}
