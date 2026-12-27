// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package care

import (
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// S1FeedingDue reports that id waits to be fed. The core drops a retry that
// has run out as it looks; here the copy does.
func S1FeedingDue(f *Feeding, id entity.EntityID) bool {
	if f.m == nil {
		return false
	}
	r := *f
	r.retry = nil
	if t, ok := f.retry[id]; ok {
		r.retry = map[entity.EntityID]uint64{id: t}
	}
	return r.due(id)
}

// s1Asks is a host on which nobody is told, stopped or sent anywhere.
type s1Asks struct{ Host }

func (s1Asks) Message(int, int, string, ...any)          {}
func (s1Asks) Interrupt(entity.EntityID, job.FailReason) {}
func (s1Asks) StartJob(entity.EntityID, job.Record) bool { return true }

// S1CaptureWhy is why a capture of target by by (0: whoever is nearest and
// able) would not start, "" when it would. An order also passes the checks of
// the menu.
func S1CaptureWhy(c *Care, by, target entity.EntityID, order bool) string {
	if order {
		if _, why := c.judge(by, command.OrderCapture, target); why != "" {
			return why
		}
	}
	r := *c
	r.h = s1Asks{c.h}
	return r.StartCapture(by, target, order)
}

// S1WaitsForDoctor reports that a doctor has a reason to go to id: to tend it
// where it lies or to carry it to a bed.
func S1WaitsForDoctor(d *Doctor, id entity.EntityID) bool {
	v, ok := d.h.Vital(id)
	return ok && v.Status != health.Dead && (d.tendable(id, true) || d.tendable(id, false) || d.Rescuable(id))
}
