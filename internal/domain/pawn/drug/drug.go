// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package drug

import (
	"slices"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/mood"
	"rimworld-go/internal/domain/sim/clock"
)

// Values follow the published RimWorld wiki by explicit user decision (ENG-003 balance override).

// numDrugs is how many drugs there are (append only: Tolerance and LastDose
// are saved in this order): beer, ashleaf tea, spark tablet; MED-07: numbroot
// tincture and prophyl tablet; MED-15: ash flake, silverdust and battle tonic.
const numDrugs = 8

// LegacyDrugs is the length of the per-drug arrays saves held before
// MED-00 (Tolerance and LastDose are slices now, so drugs can be appended).
const LegacyDrugs = 3

// Tuning (permille unless noted).
const (
	toleranceMax       = 1000
	toleranceDecayHour = 10 // per hour
	needDecayHour      = 21 // 1000 -> 0 in ~48 hours
	recoveryDays       = 10
	hangoverTicks      = clock.TicksPerDay / 2
	dayTicks           = clock.TicksPerDay
	hourTicks          = clock.TicksPerHour
)

// Def describes one drug.
type Def struct {
	Kind          item.Kind
	Short         string // short UI name
	Alcohol       int32  // alcohol severity per dose (permille)
	Joy           int32  // joy gained per dose (permille of the joy bar)
	HighHours     int    // how long the high lasts
	RestBoost     int32  // rest restored per dose (permille of the rest bar)
	AddictChance  int32  // addiction chance per dose before tolerance (permille)
	ToleranceGain int32  // tolerance added per dose (permille)
	WithdrawFight int32  // fight multiplier while in withdrawal (permille)
	Recreational  bool   // taken for joy (policies gate these)

	// Medical drugs (MED-07). Painkiller: taken when in pain; the game
	// puts its effect on the body (body.CondPainkiller). Protects: while
	// its high lasts the colonist cannot catch plague, malaria or sleeping
	// sickness (Protected). ScheduleDays: a policy that allows it has it
	// retaken every so many days. OverdoseMin..OverdoseMax is the overdose
	// severity one dose adds (permille; 0: none), rolled by the game.
	Painkiller               bool
	Protects                 bool
	ScheduleDays             int
	OverdoseMin, OverdoseMax int32

	// HighMood and WithdrawMood are the thoughts of its high and of its
	// withdrawal (recreational drugs only).
	HighMood, WithdrawMood mood.Kind

	// Craftable hard drugs (MED-15): zero keeps the older drugs' rules (a
	// fixed high, 10 ‰ tolerance an hour, a need gone in two days, recovery
	// after ten clean days, a risk that rises with tolerance).
	//
	// UseTicks is how long taking a dose takes (0: useTicks).
	//
	// HighMaxHours is the longest a high lasts: doses add up to it, each
	// shortened by tolerance (effect). ToleranceDecayDay and NeedFallDay are
	// the permille of tolerance and of the need lost a day. RecoverDay is how
	// much of the addiction heals a day (tenths of a permille) and Relapse
	// what a dose puts back (permille). FlatRisk: tolerance does not raise
	// the addiction chance. MajorOverdose is the chance (permille) that a
	// dose is a major overdose whatever came before.
	UseTicks                       int
	HighMaxHours                   int
	ToleranceDecayDay, NeedFallDay int32
	RecoverDay, Relapse            int32
	FlatRisk                       bool
	MajorOverdose                  int32
}

// Medical drug tuning (MED-07).
const (
	// PainkillerAt is the pain (permille) at which a policy has a
	// colonist take a painkiller. It is taken again only once the last
	// dose has worn off and the pain is still this high (the effect's
	// duration is the hysteresis). Original tuning (MED-07 plan).
	PainkillerAt = 400
	// ProphylDays is how long a prophyl tablet protects, and how often a
	// policy has it retaken. wiki: Penoxycyline (every 5 days).
	ProphylDays = 5
)

var defs = [numDrugs]Def{
	{Kind: item.Beer, Short: "beer", Alcohol: 150, Joy: 200, AddictChance: 10, ToleranceGain: 100, WithdrawFight: 1000, Recreational: true,
		HighMood: mood.HighOnDrug, WithdrawMood: mood.Withdrawal},
	{Kind: item.AshleafTea, Short: "ashleaf", Joy: 300, HighHours: 12, AddictChance: 30, ToleranceGain: 150, WithdrawFight: 3000, Recreational: true,
		HighMood: mood.HighOnDrug, WithdrawMood: mood.Withdrawal},
	// MED-07: the spark tablet is a hard drug, so a dose risks an
	// overdose: +180..350 severity. wiki: Overdose (hard drugs).
	{Kind: item.SparkTablet, Short: "spark", Joy: 150, HighHours: 6, RestBoost: 400, AddictChance: 60, ToleranceGain: 200, WithdrawFight: 2000, Recreational: true,
		OverdoseMin: 180, OverdoseMax: 350, HighMood: mood.HighOnDrug, WithdrawMood: mood.Withdrawal},
	// MED-07: numbroot tincture, a mild, non-addictive painkiller (pain
	// x0.5 for 12 h, body.CondPainkiller; original tuning: the wiki gives
	// no plain painkiller numbers). Prophyl tablet: protection for five
	// days, retaken on schedule, +80..140 overdose per dose. wiki:
	// Penoxycyline, Overdose.
	{Kind: item.NumbrootTincture, Short: "numbroot", Painkiller: true},
	{Kind: item.ProphylTablet, Short: "prophyl", HighHours: ProphylDays * 24, Protects: true, ScheduleDays: ProphylDays,
		OverdoseMin: 80, OverdoseMax: 140},
	// MED-15: ash flake and silverdust are the two refined leaf drugs. They
	// share tolerance, addiction and need (dependence).
	// wiki: Flake, Psychite (withdrawal, tolerance, recovery), Overdose.
	{Kind: item.AshFlake, Short: "ash flake", UseTicks: 650, Joy: 700, HighHours: 6, HighMaxHours: 8, RestBoost: 200, AddictChance: 50, FlatRisk: true,
		ToleranceGain: 40, ToleranceDecayDay: 15, NeedFallDay: 500, RecoverDay: 333, Relapse: 300, WithdrawFight: 3000, Recreational: true,
		OverdoseMin: 180, OverdoseMax: 350, MajorOverdose: 15, HighMood: mood.AshFlakeHigh, WithdrawMood: mood.RefinedLeafWithdrawal},
	// wiki: Yayo, Psychite, Overdose.
	{Kind: item.Silverdust, Short: "silverdust", UseTicks: 150, Joy: 800, HighHours: 12, HighMaxHours: 16, RestBoost: 400, AddictChance: 10, FlatRisk: true,
		ToleranceGain: 40, ToleranceDecayDay: 15, NeedFallDay: 500, RecoverDay: 333, Relapse: 200, WithdrawFight: 3000, Recreational: true,
		OverdoseMin: 180, OverdoseMax: 350, MajorOverdose: 10, HighMood: mood.SilverdustHigh, WithdrawMood: mood.RefinedLeafWithdrawal},
	// wiki: Go-juice, Overdose. It builds no tolerance and its withdrawal
	// starts no fights.
	{Kind: item.BattleTonic, Short: "battle tonic", UseTicks: 80, Joy: 400, HighHours: 16, HighMaxHours: 32, RestBoost: 400, AddictChance: 26, FlatRisk: true,
		NeedFallDay: 333, RecoverDay: 450, Relapse: 200, WithdrawFight: 1000, Recreational: true,
		OverdoseMin: 180, OverdoseMax: 350, MajorOverdose: 5, HighMood: mood.BattleTonicHigh, WithdrawMood: mood.BattleTonicWithdrawal},
}

func index(k item.Kind) int {
	switch k {
	case item.Beer:
		return 0
	case item.AshleafTea:
		return 1
	case item.SparkTablet:
		return 2
	case item.NumbrootTincture:
		return 3
	case item.ProphylTablet:
		return 4
	case item.AshFlake:
		return 5
	case item.Silverdust:
		return 6
	case item.BattleTonic:
		return 7
	}
	return -1
}

// DefOf is the definition of drug k.
func DefOf(k item.Kind) (Def, bool) {
	i := index(k)
	if i < 0 {
		return Def{}, false
	}
	return defs[i], true
}

// All lists every drug definition in a fixed order.
func All() []Def { return append([]Def(nil), defs[:]...) }

// Kinds lists every drug in All's order, without copying definitions.
func Kinds() (out [numDrugs]item.Kind) {
	for i := range defs {
		out[i] = defs[i].Kind
	}
	return out
}

// High is a drug's effect wearing off.
type High struct {
	Drug     item.Kind
	Severity int32 // permille
	Until    uint64
}

// Addiction is a dependence on a drug and its unmet need.
type Addiction struct {
	Drug       item.Kind
	Severity   int32 // permille
	Need       int32 // permille; 1000 just dosed, 0 in withdrawal
	Withdrawal bool
	Seeking    bool   // craving hysteresis flag
	CleanSince uint64 // tick of the last dose
}

// State is one colonist's drug state (saved). Tolerance and LastDose are
// per drug in definition order, grown lazily (a missing slot reads 0):
// read them through ToleranceOf and LastDoseOf.
type State struct {
	Alcohol    int32 // permille
	Highs      []High
	Addictions []Addiction
	Tolerance  []int32 // permille per drug (nil: none)
	Hangover   uint64  // tick the hangover ends (0: none)

	Doses    int32    // alcohol doses since last sober
	Peaked   bool     // alcohol reached the drunk band
	HangPend bool     // a hangover began and was not yet read
	LastDose []uint64 // tick of last dose per drug, 0 = never

	// Policy is the colonist's drug policy. The zero value is NoDrugs, so
	// whoever creates a State sets the default (SocialDrinking).
	Policy Preset
	// Retry: no autonomous drug search before this tick (the game's
	// cooldown when no allowed drug was in reach).
	Retry uint64

	// ticked is one past the tick of the last hour taken (Once): never
	// saved, for a save falls between ticks.
	ticked uint64
}

// Once takes the drug hour due at tick now; false when another pass has taken
// it already this tick (a colonist that leaves the map between the two).
func (s *State) Once(now uint64) bool {
	if s.ticked == now+1 {
		return false
	}
	s.ticked = now + 1
	return true
}

// LegacyLists are the Tolerance and LastDose slices of an older save's
// fixed-size arrays (nil when all zero; trailing zero slots dropped).
func LegacyLists(tol [LegacyDrugs]int32, last [LegacyDrugs]uint64) ([]int32, []uint64) {
	return trimZeros(tol[:]), trimZeros(last[:])
}

// trimZeros is a copy of a without its trailing zeros (nil when none are
// left).
func trimZeros[T int32 | uint64](a []T) []T {
	n := len(a)
	for n > 0 && a[n-1] == 0 {
		n--
	}
	if n == 0 {
		return nil
	}
	return append([]T(nil), a[:n]...)
}

// grow extends a with zeros so slot i exists.
func grow[T int32 | uint64](a []T, i int) []T {
	if i < len(a) {
		return a
	}
	return append(a, make([]T, i+1-len(a))...)
}

// slot is a[i], 0 when a is too short.
func slot[T int32 | uint64](a []T, i int) T {
	if i < 0 || i >= len(a) {
		return 0
	}
	return a[i]
}

// ToleranceOf is the tolerance to drug k (permille; 0 for a non-drug).
func (s *State) ToleranceOf(k item.Kind) int32 { return slot(s.Tolerance, index(dependence(k))) }

// LastDoseOf is the tick of the last dose of drug k (0: never).
func (s *State) LastDoseOf(k item.Kind) uint64 { return slot(s.LastDose, index(k)) }

// Ingest takes one dose of drug k at tick now. roll(n) returns a value in
// [0, n) from the caller's drug RNG stream.
func (s *State) Ingest(k item.Kind, roll func(int) int, now uint64) {
	i := index(k)
	if i < 0 {
		return
	}
	d := defs[i]
	if d.Alcohol > 0 {
		s.Alcohol += d.Alcohol
		s.Doses++
		if s.Alcohol >= drunkAt {
			s.Peaked = true
		}
	}
	if d.HighHours > 0 {
		h := s.high(k)
		if h == nil {
			s.Highs = append(s.Highs, High{Drug: k})
			h = &s.Highs[len(s.Highs)-1]
		}
		if d.HighMaxHours > 0 {
			h.Until = d.addHigh(h.Until, s.ToleranceOf(k), now)
			h.Severity = d.share(h.Until - now)
		} else {
			h.Severity, h.Until = 1000, now+uint64(d.HighHours)*hourTicks
		}
	}
	s.LastDose = grow(s.LastDose, i)
	s.LastDose[i] = max(now, 1)
	dep := dependence(k)
	i = index(dep)
	// Already hooked: the dose satisfies the need.
	if a := s.addiction(dep); a != nil {
		a.Need, a.Withdrawal, a.Seeking, a.CleanSince = d.sate(a.Need, slot(s.Tolerance, i)), false, false, now
		a.Severity = min(a.Severity+d.Relapse, 1000)
	} else if roll != nil && d.AddictChance > 0 {
		chance, sev := d.AddictChance, int32(1000)
		if !d.FlatRisk {
			chance = chance * (1000 + slot(s.Tolerance, i)) / 1000
		}
		if d.RecoverDay > 0 {
			sev = addictStart
		}
		if int32(roll(1000)) < chance {
			s.Addictions = append(s.Addictions, Addiction{Drug: dep, Severity: sev, Need: 1000, CleanSince: now})
		}
	}
	if d.ToleranceGain > 0 {
		s.Tolerance = grow(s.Tolerance, i)
		s.Tolerance[i] = min(s.Tolerance[i]+d.ToleranceGain, toleranceMax)
	}
}

// high is the acting high of drug k (nil: none).
func (s *State) high(k item.Kind) *High {
	for i := range s.Highs {
		if s.Highs[i].Drug == k {
			return &s.Highs[i]
		}
	}
	return nil
}

// Protected reports a protecting drug (prophyl) still acting at tick now:
// no plague, malaria or sleeping sickness can strike (MED-07).
func (s *State) Protected(now uint64) bool {
	if s == nil {
		return false
	}
	for _, h := range s.Highs {
		if d, ok := DefOf(h.Drug); ok && d.Protects && h.Until > now {
			return true
		}
	}
	return false
}

// Stoned reports the high of ashleaf tea, the smokeleaf stand-in (the
// ashleaf plant stands in for smokeleaf), still acting at tick now: the
// hunger rate rises (needs.StonedHunger, wiki: Saturation). FOOD-6.
func (s *State) Stoned(now uint64) bool {
	if s == nil {
		return false
	}
	for _, h := range s.Highs {
		if h.Drug == item.AshleafTea && h.Until > now {
			return true
		}
	}
	return false
}

func (s *State) addiction(k item.Kind) *Addiction {
	k = dependence(k)
	for i := range s.Addictions {
		if s.Addictions[i].Drug == k {
			return &s.Addictions[i]
		}
	}
	return nil
}

// Addicted reports whether the colonist is addicted to k.
func (s *State) Addicted(k item.Kind) bool { return s.addiction(k) != nil }

// Tick advances the state by hours; now is the tick at the end.
func (s *State) Tick(hours int, now uint64) {
	for h := 0; h < hours; h++ {
		s.tickAlcohol(now)
		hour := hourOf(hours, h, now)
		for i := range s.Tolerance {
			s.Tolerance[i] = max(s.Tolerance[i]-toleranceDecay(i, hour), 0)
		}
		if s.Tolerance != nil && slices.Max(s.Tolerance) == 0 {
			s.Tolerance = nil // all gone: nothing to save
		}
		for i := range s.Addictions {
			a := &s.Addictions[i]
			if a.Need > 0 {
				a.Need = max(a.Need-needDecay(a.Drug, hour), 0)
			}
			a.Severity -= healed(a.Drug, hour)
			if a.Need == 0 {
				a.Withdrawal = true
			}
			if a.Need < craveStart {
				a.Seeking = true
			} else if a.Need > craveStop {
				a.Seeking = false
			}
		}
	}
	// Expire highs; the severity of a medical one, and of one whose doses
	// add up, is the share still to run (the UI's bar).
	kept := s.Highs[:0]
	for _, h := range s.Highs {
		if h.Until > now {
			if d, ok := DefOf(h.Drug); ok && d.HighMaxHours > 0 {
				h.Severity = d.share(h.Until - now)
			} else if ok && !d.Recreational && d.HighHours > 0 {
				h.Severity = int32((h.Until - now) * 1000 / (uint64(d.HighHours) * hourTicks))
			}
			kept = append(kept, h)
		}
	}
	s.Highs = kept
	// Recovery: ten days without a dose, or the addiction healed (MED-15).
	ad := s.Addictions[:0]
	for _, a := range s.Addictions {
		if d, ok := DefOf(a.Drug); ok && d.RecoverDay > 0 {
			if a.Severity <= 0 {
				continue
			}
		} else if now >= a.CleanSince && now-a.CleanSince >= recoveryDays*dayTicks {
			continue
		}
		ad = append(ad, a)
	}
	s.Addictions = ad
}

// FightMultiplier scales social-fight chance (alcohol band x withdrawal),
// permille.
func (s *State) FightMultiplier() int32 {
	m := int32(1000)
	for _, a := range s.Addictions {
		if a.Withdrawal {
			if d, ok := DefOf(a.Drug); ok && d.WithdrawFight > m {
				m = d.WithdrawFight
			}
		}
	}
	return s.Band().FightMult() * m / 1000
}

// Thoughts are the state thoughts the drugs give (tipsy, high, withdrawal).
func (s *State) Thoughts() []mood.Kind {
	var out []mood.Kind
	if s.Band() >= Tipsy {
		out = append(out, mood.Drunk)
	}
	for _, h := range s.Highs {
		// a medical drug is no high; the older drugs share one thought
		if d, ok := DefOf(h.Drug); ok && d.Recreational && !slices.Contains(out, d.HighMood) {
			out = append(out, d.HighMood)
		}
	}
	for _, a := range s.Addictions {
		if d, ok := DefOf(a.Drug); ok && a.Withdrawal && !slices.Contains(out, d.WithdrawMood) {
			out = append(out, d.WithdrawMood)
		}
	}
	return out
}
