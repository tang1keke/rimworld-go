// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package perf_test

import (
	"runtime"
	"testing"

	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/testkit/perfgate"
)

const (
	mib = 1 << 20
	// heapSlack and heapGrowth: the CI heap may end at A x 1.10 + 4 MiB.
	heapGrowth = 1.10
	heapSlack  = 4 * mib
	// heapHours is the in-game window of TestHeapStable (at least 6 h; 10 h
	// takes about 10 s under -race), with a sample every 2 h.
	heapHours   = 10
	heapSampleH = 2
	// The long run: daily samples; days 8-10 against days 2-4.
	longDays   = 10
	longGrowth = 1.05
	longSlack  = 2 * mib
)

// heapInUse is HeapAlloc after two collections.
func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapAlloc
}

// TestHeapStable is AC-6: the smallest colony keeps a flat live heap over a
// window of in-game hours.
func TestHeapStable(t *testing.T) {
	g, _, err := scenarioBuild(110, 3)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(int(clock.TicksPerHour))
	a := heapInUse()
	t.Logf("A = %.2f MiB after warm-up; window %d h (%d ticks), sampling every %d h",
		float64(a)/mib, heapHours, heapHours*int(clock.TicksPerHour), heapSampleH)
	var last uint64
	for h := heapSampleH; h <= heapHours; h += heapSampleH {
		g.Step(heapSampleH * int(clock.TicksPerHour))
		last = heapInUse()
		t.Logf("after %d h: %.2f MiB", h, float64(last)/mib)
	}
	if limit := uint64(float64(a)*heapGrowth) + heapSlack; last > limit {
		t.Fatalf("heap %.2f MiB after %d h exceeds %.2f MiB (A x %.2f + 4 MiB)",
			float64(last)/mib, heapHours, float64(limit)/mib, heapGrowth)
	}
}

// TestHeapStableLong runs a 20 colonist colony for ten in-game days (opt-in).
func TestHeapStableLong(t *testing.T) {
	perfgate.Scale(t)
	g, _, err := scenarioBuild(120, 20)
	if err != nil {
		t.Fatal(err)
	}
	day := int(clock.TicksPerDay)
	g.Step(day) // warm one day
	var samples [longDays + 1]float64
	for d := 1; d <= longDays; d++ {
		g.Step(day)
		samples[d] = float64(heapInUse())
		t.Logf("day %d: %.2f MiB", d, samples[d]/mib)
	}
	early := (samples[2] + samples[3] + samples[4]) / 3
	late := (samples[8] + samples[9] + samples[10]) / 3
	if limit := early*longGrowth + longSlack; late > limit {
		t.Fatalf("mean heap days 8-10 %.2f MiB exceeds %.2f MiB (days 2-4 x %.2f + 2 MiB)",
			late/mib, limit/mib, longGrowth)
	}
}
