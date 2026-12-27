// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"rimworld-go/internal/application/game/cadence"
	"rimworld-go/internal/domain/sim/command"
)

// Step makes the Propose calls due at tick, the way the host's scheduler
// systems do (behaviorhost/systems.go): one per provider whose EveryTicks
// divides the tick, the view built only when one is due.
func (r *Registry) Step(tick uint64, query func() ReadView, submit func(string, []command.Command) error) {
	r.StepModule("", tick, query, submit)
}

// StepModule is Step for the providers under module + ".".
func (r *Registry) StepModule(module string, tick uint64, query func() ReadView, submit func(string, []command.Command) error) {
	var view ReadView
	for _, s := range r.Slots(module) {
		if !s.Propose || !cadence.Due(tick, s.Cadence.Interval, 0, 0) {
			continue
		}
		if view == nil {
			view = query()
		}
		r.Propose(s.Provider, tick, view, submit)
	}
}
