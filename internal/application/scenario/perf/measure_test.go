// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package perf_test

import (
	"bytes"
	"runtime"
	"slices"
	"testing"
	"time"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/scenario"
)

const (
	mapSide = 120 // the side the colony-count fixtures use (cli/benchmark default)
	settle  = 300 // ticks stepped after Build before anything is measured
)

// buildSaved builds a seeded colony of n colonists, steps settle ticks and
// returns the live game with its saved bytes.
func buildSaved(tb testing.TB, n int) (*game.Game, []byte) {
	tb.Helper()
	g, counts, err := scenario.Build(1, mapSide, mapSide, n)
	if err != nil {
		tb.Fatalf("Build(%d colonists): %v", n, err)
	}
	if counts.Colonists != n {
		tb.Fatalf("Build placed %d colonists, want %d", counts.Colonists, n)
	}
	g.Step(settle)
	var buf bytes.Buffer
	if err := g.Save(&buf, "perf"); err != nil {
		tb.Fatalf("Save: %v", err)
	}
	return g, buf.Bytes()
}

// scenarioBuild is scenario.Build(1, side, side, n) with no settling.
func scenarioBuild(side, n int) (*game.Game, scenario.Counts, error) {
	return scenario.Build(1, side, side, n)
}

func load(tb testing.TB, data []byte) *game.Game {
	tb.Helper()
	g, err := scenario.Load(data)
	if err != nil {
		tb.Fatalf("Load: %v", err)
	}
	return g
}

func mallocs() uint64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.Mallocs
}

// fewest returns the smallest of three measurements: each run loads the
// saved bytes afresh, so a background refill or GC can only add to a run.
func fewest(measure func() float64) float64 {
	least := measure()
	for range 2 {
		least = min(least, measure())
	}
	return least
}

// allocsPerTick is Mallocs per Step(1) over ticks ticks of a fresh load.
func allocsPerTick(tb testing.TB, data []byte, ticks int) float64 {
	return fewest(func() float64 {
		g := load(tb, data)
		runtime.GC()
		before := mallocs()
		g.Step(ticks)
		return float64(mallocs()-before) / float64(ticks)
	})
}

// allocsPerFrame is Mallocs per frame (Step(1) then World(), view cache on
// as in the renderer) over frames frames of a fresh load.
func allocsPerFrame(tb testing.TB, data []byte, frames int) float64 {
	return fewest(func() float64 {
		g := load(tb, data)
		g.SetViewCache(true)
		runtime.GC()
		before := mallocs()
		for range frames {
			g.Step(1)
			_ = g.World()
		}
		return float64(mallocs()-before) / float64(frames)
	})
}

// frameStats runs frames frames of g (Step(1) then World()) and returns the
// mean and p99 frame time.
func frameStats(g *game.Game, frames int) (mean, p99 time.Duration) {
	g.SetViewCache(true)
	times := make([]time.Duration, 0, frames)
	var total time.Duration
	for range frames {
		t0 := time.Now()
		g.Step(1)
		_ = g.World()
		d := time.Since(t0)
		times = append(times, d)
		total += d
	}
	slices.Sort(times)
	return total / time.Duration(frames), times[(frames*99+99)/100-1]
}

// bestWindow returns the window with the lowest p99 of windows consecutive
// windows of frames frames, logging every window.
func bestWindow(tb testing.TB, g *game.Game, windows, frames int) (mean, p99, firstMean, lastMean time.Duration) {
	tb.Helper()
	p99 = time.Duration(1<<63 - 1)
	for w := range windows {
		m, p := frameStats(g, frames)
		tb.Logf("window %d: mean %.3f ms/frame, p99 %.3f ms", w, ms(m), ms(p))
		if w == 0 {
			firstMean = m
		}
		lastMean = m
		if p < p99 {
			mean, p99 = m, p
		}
	}
	return mean, p99, firstMean, lastMean
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
