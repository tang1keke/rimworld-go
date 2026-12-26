// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package drug

import (
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/clock"
)

// The craftable hard drugs' rules (MED-15): ash flake, silverdust and battle
// tonic. The older drugs keep theirs (Def's zero fields).

const (
	// addictStart is how far a new addiction is from healed: half way.
	// wiki: Psychite, Go-juice (an addiction starts at 50 %).
	addictStart = 500
	// sateDose is the need one dose fills without tolerance.
	// wiki: Drugs (addiction need, +90 %).
	sateDose = 900
	// toleranceCut is the share of a dose's high, and of the need it fills,
	// that full tolerance takes away. wiki: Drugs (tolerance, x25 %).
	toleranceCut = 750
	// useTicks is how long a dose of any older drug takes.
	useTicks = 120
)

// Hard reports one of the craftable hard drugs.
func Hard(k item.Kind) bool {
	i := index(k)
	return i >= 0 && defs[i].MajorOverdose > 0
}

// UseTicks is how long taking a dose of drug k takes.
func UseTicks(k item.Kind) int {
	if i := index(k); i >= 0 && defs[i].UseTicks > 0 {
		return defs[i].UseTicks
	}
	return useTicks
}

// TookHard reports a hard drug taken at any time up to tick now. How long ago
// says nothing about the blood: a stasis casket stops the body, not the clock.
// s may be nil.
func (s *State) TookHard(now uint64) bool {
	if s == nil {
		return false
	}
	for i, last := range s.LastDose {
		if i < numDrugs && defs[i].MajorOverdose > 0 && last > 0 && last <= now {
			return true
		}
	}
	return false
}

// dependence is the drug whose tolerance and addiction k counts towards: ash
// flake and silverdust are both refined leaf. wiki: Psychite.
func dependence(k item.Kind) item.Kind {
	if k == item.Silverdust {
		return item.AshFlake
	}
	return k
}

// Relieves reports whether a dose of drug k relieves the craving for
// addiction a (State.Craving's kind).
func Relieves(k, a item.Kind) bool {
	return index(k) >= 0 && dependence(k) == dependence(a)
}

// habit is what an addiction to a is called: refined leaf for either leaf
// drug, else the drug's own short name.
func habit(a item.Kind) string {
	if dependence(a) == item.AshFlake {
		return "refined leaf"
	}
	d, _ := DefOf(a)
	return d.Short
}

// effect is what tolerance tol leaves of a dose (permille).
func effect(tol int32) int32 { return 1000 - tol*toleranceCut/1000 }

// addHigh is when a high that ran until until ends after a dose at now: the
// doses add up to HighMaxHours, and tolerance shortens each.
func (d Def) addHigh(until uint64, tol int32, now uint64) uint64 {
	gain := uint64(d.HighHours) * hourTicks * uint64(effect(tol)) / 1000 // #nosec G115 -- effect is 250..1000
	return min(max(until, now)+gain, now+uint64(d.HighMaxHours)*hourTicks)
}

// share is the severity (permille) of a high with left ticks to run.
func (d Def) share(left uint64) int32 {
	return int32(left * 1000 / (uint64(d.HighMaxHours) * hourTicks)) // #nosec G115 -- at most 1000
}

// sate is need after a dose under tolerance tol: full, or for a drug with its
// own need rate sateDose more.
func (d Def) sate(need, tol int32) int32 {
	if d.NeedFallDay == 0 {
		return 1000
	}
	return min(need+sateDose*effect(tol)/1000, 1000)
}

// hourOf numbers hour h of a Tick over hours hours that ends at tick now. It
// only has to run on by one from call to call; the offset, a multiple of
// spread's cycle, keeps it from going below zero.
func hourOf(hours, h int, now uint64) uint64 {
	return now/hourTicks + uint64((healCycle-1)*hours+h+1) // #nosec G115 -- not negative
}

// healCycle is the hours over which RecoverDay's tenths come out whole.
const healCycle = 10 * clock.HoursPerDay

// spread is the part of rate that falls in hour of a cycle of per hours, so
// that a whole cycle adds up to exactly rate without a saved remainder.
func spread(rate int32, per, hour uint64) int32 {
	r, h := uint64(rate), hour%per      // #nosec G115 -- a tuning rate, never negative
	return int32((h+1)*r/per - h*r/per) // #nosec G115 -- at most rate
}

// toleranceDecay is the tolerance to the drug of slot i lost in hour.
func toleranceDecay(i int, hour uint64) int32 {
	if i < numDrugs && defs[i].ToleranceDecayDay > 0 {
		return spread(defs[i].ToleranceDecayDay, clock.HoursPerDay, hour)
	}
	return toleranceDecayHour
}

// needDecay is how far the need of an addiction to k falls in hour.
func needDecay(k item.Kind, hour uint64) int32 {
	if i := index(k); i >= 0 && defs[i].NeedFallDay > 0 {
		return spread(defs[i].NeedFallDay, clock.HoursPerDay, hour)
	}
	return needDecayHour
}

// healed is how much of an addiction to k heals in hour (0: a drug that is
// recovered from by clean days).
func healed(k item.Kind, hour uint64) int32 {
	if i := index(k); i >= 0 && defs[i].RecoverDay > 0 {
		return spread(defs[i].RecoverDay, healCycle, hour)
	}
	return 0
}

// HighOn is the severity (permille) of the acting high of drug k, 0 for none.
func (s *State) HighOn(k item.Kind) int32 {
	if h := s.high(k); h != nil {
		return max(h.Severity, 1)
	}
	return 0
}

// Withdrawing reports the withdrawal of an addiction drug k counts towards.
func (s *State) Withdrawing(k item.Kind) bool {
	a := s.addiction(k)
	return a != nil && a.Withdrawal
}
