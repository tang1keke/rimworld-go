// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import "rimworld-go/internal/domain/pawn/body"

// Live points at the independently owned components of one active animal.
// State is the detached form.
type Live struct {
	*Identity
	*Vitals
	*Intent
	*Motion
	*Threat
	*Feeding
	*Handling
	*Reproduction
	*Medical
}

// State is a detached copy of the animal.
func (a *Live) State() State {
	return State{
		Identity: *a.Identity, Vitals: *a.Vitals, Intent: *a.Intent,
		Motion: *a.Motion, Threat: *a.Threat, Feeding: *a.Feeding,
		Handling: *a.Handling, Reproduction: *a.Reproduction,
		Medical: *a.Medical,
	}
}

// AssignState writes s into the animal's groups in place.
func (a *Live) AssignState(s State) {
	*a.Identity, *a.Vitals, *a.Intent = s.Identity, s.Vitals, s.Intent
	*a.Motion, *a.Threat, *a.Feeding = s.Motion, s.Threat, s.Feeding
	*a.Handling, *a.Reproduction = s.Handling, s.Reproduction
	*a.Medical = s.Medical
}

func (a *Live) Enraged(now uint64) bool { return a.Manhunter != 0 && now < a.Manhunter }

func (a *Live) HP() int {
	return max(0, DefOf(a.Species).MaxHP-a.Injury)
}

func (a *Live) Dead() bool { return a.HP() <= 0 }

func (a *Live) Moving() int32 {
	if a.Body == nil {
		return 1000
	}
	return a.Body.Capacity(body.Moving)
}

func (a *Live) bloodLoss() int32 {
	if a.Body == nil {
		return 0
	}
	return a.Body.BloodLoss
}

func (a *Live) DownsNow() bool {
	if a.Downed || a.Dead() || IsMech(a.Species) {
		return false
	}
	return a.Injury*100 >= DefOf(a.Species).MaxHP*DownInjuryPct ||
		a.bloodLoss() >= DownBloodLoss || a.Moving() < DownMoving ||
		a.Body != nil && a.Body.Capacity(body.Consciousness) < DownConsciousness
}

func (a *Live) StandsUp() bool {
	return a.Downed && a.Injury*100 <= DefOf(a.Species).MaxHP*UpInjuryPct &&
		a.bloodLoss() < UpBloodLoss && a.Moving() >= UpMoving &&
		(a.Body == nil || a.Body.Capacity(body.Consciousness) >= UpConsciousness)
}

func (a *Live) Hungry() bool {
	d := DefOf(a.Species)
	return d.Predator && (a.Hunger >= d.HungerTicks || a.HasSex && a.Food < FeedStart)
}

func (a *Live) Step() int {
	d := DefOf(a.Species)
	st := d.StepTicks
	if a.Mode == Flee && d.FleeStep > 0 {
		st = d.FleeStep
	}
	return a.slowedByBody(st)
}

func (a *Live) slowedByBody(st int) int {
	if a.Body != nil {
		if m := a.Moving(); m < 1000 {
			st = (st*1000 + int(max(m, DownMoving)) - 1) / int(max(m, DownMoving))
		}
	}
	return st
}

func (a *Live) StepCost(diagonal bool) int {
	st := a.Step()
	if diagonal {
		return (st*1414 + 500) / 1000
	}
	return st
}

func (a *Live) GaitAt(now uint64) Gait {
	switch {
	case a.Mode == Flee || a.Mode == Attack || a.Mode == Hunt || a.Enraged(now):
		return GaitRun
	case a.Errand || a.Leaving || a.Mode == Feed || a.Mode == Rest || a.Mode == Leave:
		return GaitWalk
	}
	return GaitAmble
}

func (a *Live) StepAt(g Gait) int {
	d := DefOf(a.Species)
	st := d.StepTicks
	switch g {
	case GaitNone:
		return a.Step()
	case GaitAmble:
		st = (st*ambleMilli + 500) / 1000
	case GaitRun:
		if a.Mode == Flee && d.FleeStep > 0 {
			st = d.FleeStep
		}
	}
	return a.slowedByBody(st)
}

func (a *Live) StepCostAt(g Gait, diagonal bool) int {
	st := a.StepAt(g)
	if diagonal {
		return (st*1414 + 500) / 1000
	}
	return st
}

func (a *Live) Normalise(id uint64) {
	state := a.State()
	state.Normalise(id)
	*a.Identity, *a.Vitals = state.Identity, state.Vitals
}

func (a *Live) SnapshotRef() *State {
	if a == nil {
		return nil
	}
	state := a.State()
	return &state
}
