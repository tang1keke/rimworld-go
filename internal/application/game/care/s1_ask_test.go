// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package care

import (
	"maps"
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/entity"
)

// TestS1CaptureWhyIsWhatACaptureSays asks and then orders the capture.
func TestS1CaptureWhyIsWhatACaptureSays(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(h *fakeHost, pr *fakePrison){
		"goes": func(*fakeHost, *fakePrison) {},
		"no prison bed": func(h *fakeHost, _ *fakePrison) {
			h.bed(cellBed, construction.Building{Kind: construction.Bed, X: 8, Y: 8})
		},
		"on its feet":    func(h *fakeHost, _ *fakePrison) { h.vital[captive] = health.Record{Status: health.Alive} },
		"dead":           func(h *fakeHost, _ *fakePrison) { h.vital[captive] = health.Record{Status: health.Dead} },
		"captor is ill":  func(h *fakeHost, _ *fakePrison) { h.vital[doc] = health.Record{Status: health.Downed} },
		"someone else's": func(h *fakeHost, _ *fakePrison) { h.owners[captive] = patient },
		"not a raider":   func(_ *fakeHost, pr *fakePrison) { delete(pr.raiders, captive) },
	} {
		t.Run(name, func(t *testing.T) {
			for _, by := range []entity.EntityID{0, doc} {
				c, h, pr := prisonScene()
				change(h, pr)
				log, jobs := len(h.log), maps.Clone(h.jobs)
				said := S1CaptureWhy(c, by, captive, false)
				if len(h.log) != log || !maps.EqualFunc(h.jobs, jobs, func(a, b job.Record) bool { return a.Kind == b.Kind && a.Target == b.Target }) {
					t.Fatalf("the question acted: %v", h.log)
				}
				if why := c.StartCapture(by, captive, false); why != said {
					t.Errorf("by %d: said %q, the core %q", by, said, why)
				}
			}
		})
	}
}
