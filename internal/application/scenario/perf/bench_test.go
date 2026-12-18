// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package perf_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"rimworld-go/internal/testkit/perfgate"
)

// BenchmarkColony steps frames (Step(1) then World(), view cache on) of a
// settled colony. 500 and 1,000 colonists need RIMWORLD_SCALE=1. It reports
// ms/tick, allocs/tick and frame-p99-ms.
func BenchmarkColony(b *testing.B) {
	for _, n := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("c=%d", n), func(b *testing.B) {
			if n > 100 {
				perfgate.Scale(b)
			}
			g, _ := buildSaved(b, n)
			g.SetViewCache(true)
			frames := make([]time.Duration, 0, 1<<16)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				t0 := time.Now()
				g.Step(1)
				_ = g.World()
				frames = append(frames, time.Since(t0))
			}
			b.StopTimer()
			slices.Sort(frames)
			b.ReportMetric(float64(b.Elapsed().Microseconds())/1000/float64(len(frames)), "ms/tick")
			b.ReportMetric(ms(frames[(len(frames)*99+99)/100-1]), "frame-p99-ms")
		})
	}
}
