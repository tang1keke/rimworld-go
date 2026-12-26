// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package drug

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/mood"
	"rimworld-go/internal/domain/pawn/trait"
)

// hours ticks s hour by hour from hour from (exclusive) to hour to.
func hours(s *State, from, to int) {
	for h := from + 1; h <= to; h++ {
		s.Tick(1, uint64(h)*hr)
	}
}

// roll always draws n.
func roll(n int) func(int) int { return func(int) int { return n } }

// TestHardDrugNumbers pins every number of the three to its wiki page: Flake,
// Yayo, Go-juice, Psychite and Overdose (random overdose).
func TestHardDrugNumbers(t *testing.T) {
	t.Parallel()
	for _, want := range []Def{
		{Kind: item.AshFlake, Short: "ash flake", UseTicks: 650, Joy: 700, RestBoost: 200, HighHours: 6, HighMaxHours: 8,
			AddictChance: 50, FlatRisk: true, ToleranceGain: 40, ToleranceDecayDay: 15, NeedFallDay: 500, RecoverDay: 333, Relapse: 300,
			WithdrawFight: 3000, OverdoseMin: 180, OverdoseMax: 350, MajorOverdose: 15, Recreational: true,
			HighMood: mood.AshFlakeHigh, WithdrawMood: mood.RefinedLeafWithdrawal},
		{Kind: item.Silverdust, Short: "silverdust", UseTicks: 150, Joy: 800, RestBoost: 400, HighHours: 12, HighMaxHours: 16,
			AddictChance: 10, FlatRisk: true, ToleranceGain: 40, ToleranceDecayDay: 15, NeedFallDay: 500, RecoverDay: 333, Relapse: 200,
			WithdrawFight: 3000, OverdoseMin: 180, OverdoseMax: 350, MajorOverdose: 10, Recreational: true,
			HighMood: mood.SilverdustHigh, WithdrawMood: mood.RefinedLeafWithdrawal},
		{Kind: item.BattleTonic, Short: "battle tonic", UseTicks: 80, Joy: 400, RestBoost: 400, HighHours: 16, HighMaxHours: 32,
			AddictChance: 26, FlatRisk: true, NeedFallDay: 333, RecoverDay: 450, Relapse: 200,
			WithdrawFight: 1000, OverdoseMin: 180, OverdoseMax: 350, MajorOverdose: 5, Recreational: true,
			HighMood: mood.BattleTonicHigh, WithdrawMood: mood.BattleTonicWithdrawal},
	} {
		if got, _ := DefOf(want.Kind); got != want {
			t.Errorf("%s:\n got %+v\nwant %+v", want.Short, got, want)
		}
	}
	for k, v := range map[mood.Kind]int{mood.AshFlakeHigh: 35, mood.SilverdustHigh: 35, mood.BattleTonicHigh: 5,
		mood.RefinedLeafWithdrawal: -35, mood.BattleTonicWithdrawal: -22} {
		if d := mood.Core().DefOf(k); d.Value != v || d.Duration != 0 {
			t.Errorf("%s: %+v, want mood %d while it lasts", d.Label, d, v)
		}
	}
	for _, d := range All() {
		if want := 120; !Hard(d.Kind) && UseTicks(d.Kind) != want {
			t.Errorf("%s: %d ticks to take, want %d as before", d.Short, UseTicks(d.Kind), want)
		}
	}
}

// TestTookHard: any dose of a hard drug counts, however long ago, and none of
// an older drug.
func TestTookHard(t *testing.T) {
	t.Parallel()
	const now = 100 * 24 * 2500
	for _, c := range []struct {
		k    item.Kind
		ago  uint64
		want bool
	}{{item.SparkTablet, 1, false}, {item.ProphylTablet, 1, false}, {item.Silverdust, 0, true}, {item.AshFlake, 24 * hr, true}, {item.BattleTonic, 90 * 24 * hr, true}} {
		var s State
		s.Ingest(c.k, never, now-c.ago)
		if s.TookHard(now) != c.want {
			t.Errorf("%s %d ticks ago: %v, want %v", c.k, c.ago, !c.want, c.want)
		}
	}
	if (*State)(nil).TookHard(now) {
		t.Error("no state, no dose")
	}
}

// TestOnce: one drug hour a tick, whichever pass comes first.
func TestOnce(t *testing.T) {
	t.Parallel()
	var s State
	for now := range uint64(3) {
		if !s.Once(now) || s.Once(now) {
			t.Fatalf("tick %d: the hour is taken once", now)
		}
	}
}

// TestHardDrugChanceIgnoresTolerance: a leaf drug hooks at its flat chance
// whatever the tolerance, a spark tablet's chance still rises with it.
func TestHardDrugChanceIgnoresTolerance(t *testing.T) {
	t.Parallel()
	for k, chance := range map[item.Kind]int{item.AshFlake: 50, item.Silverdust: 10, item.BattleTonic: 26} {
		for _, tol := range []int32{0, 1000} {
			s := State{Tolerance: []int32{0, 0, tol, 0, 0, tol, 0, tol}}
			s.Ingest(k, roll(chance), 1)
			if s.Addicted(k) {
				t.Fatalf("%s, tolerance %d: hooked at a roll of %d", k, tol, chance)
			}
			s.Ingest(k, roll(chance-1), 1)
			if !s.Addicted(k) {
				t.Fatalf("%s, tolerance %d: not hooked at a roll of %d", k, tol, chance-1)
			}
		}
	}
}

// TestHardDrugHighLength: a dose's high lasts its wiki hours, a quarter of
// them at full tolerance, and doses add up to the longest high only.
func TestHardDrugHighLength(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		k          item.Kind
		tol        int32
		doses      int
		want, sevs uint64 // hours x100, severity
	}{
		{item.AshFlake, 0, 1, 600, 750},
		{item.Silverdust, 0, 1, 1200, 750},
		{item.BattleTonic, 0, 1, 1600, 500},
		{item.AshFlake, 1000, 1, 150, 187},
		{item.Silverdust, 500, 1, 750, 468},
		{item.AshFlake, 0, 3, 800, 1000},
		{item.BattleTonic, 0, 2, 3200, 1000},
	} {
		s := State{Tolerance: []int32{0, 0, 0, 0, 0, c.tol}}
		const now = 1000
		for range c.doses {
			s.Ingest(c.k, never, now)
		}
		h := s.Highs[0]
		if len(s.Highs) != 1 || (h.Until-now)*100/hr != c.want || uint64(h.Severity) != c.sevs {
			t.Errorf("%s, tolerance %d, %d doses: %d hundredths of an hour at %d, want %d at %d",
				c.k, c.tol, c.doses, (h.Until-now)*100/hr, h.Severity, c.want, c.sevs)
		}
	}
	var s State
	s.Ingest(item.AshFlake, never, 0)
	hours(&s, 0, 5)
	if s.HighOn(item.AshFlake) != 125 || s.HighOn(item.Silverdust) != 0 {
		t.Fatalf("an hour left: severity %d", s.HighOn(item.AshFlake))
	}
	hours(&s, 5, 6)
	if s.HighOn(item.AshFlake) != 0 || len(s.Thoughts()) != 0 {
		t.Fatalf("worn off after six hours: %+v", s.Highs)
	}
}

// TestLeafDrugsShareDependence: ash flake and silverdust build one tolerance
// and one addiction and relieve each other; battle tonic stands apart.
func TestLeafDrugsShareDependence(t *testing.T) {
	t.Parallel()
	var s State
	s.Ingest(item.Silverdust, always, 1)
	s.Ingest(item.AshFlake, always, 2)
	if len(s.Addictions) != 1 || s.ToleranceOf(item.AshFlake) != 80 || s.ToleranceOf(item.Silverdust) != 80 {
		t.Fatalf("%+v: one addiction, tolerance 80", s)
	}
	if s.LastDoseOf(item.Silverdust) != 1 || s.LastDoseOf(item.AshFlake) != 2 || !s.Addicted(item.Silverdust) || s.Addicted(item.BattleTonic) {
		t.Fatalf("%+v: each drug keeps its last dose", s)
	}
	s.Addictions[0].Need, s.Addictions[0].Seeking = 100, true
	c, _ := s.Craving()
	for k, want := range map[item.Kind]bool{item.AshFlake: true, item.Silverdust: true, item.BattleTonic: false, item.SparkTablet: false, item.Wood: false} {
		if Relieves(k, c) != want || SocialDrinking.Allows(k, false, &s, nil, 3) != want {
			t.Errorf("%s for a refined leaf craving: want %v", k, want)
		}
	}
	if l := s.Lines(); l[len(l)-1].Label != "craving refined leaf" {
		t.Fatalf("lines %+v", l)
	}
	s.Ingest(item.BattleTonic, always, 3)
	if len(s.Addictions) != 2 || s.ToleranceOf(item.BattleTonic) != 0 {
		t.Fatalf("%+v: battle tonic hooks by itself and builds no tolerance", s)
	}
}

// TestToleranceDecayPerDrug: a leaf drug's tolerance falls 1.5 % a day, a
// spark tablet's still 1 % an hour, however the hours are stepped.
func TestToleranceDecayPerDrug(t *testing.T) {
	t.Parallel()
	step := State{Tolerance: []int32{0, 0, 500, 0, 0, 500}}
	jump := State{Tolerance: slices.Clone(step.Tolerance)}
	hours(&step, 0, 24)
	jump.Tick(24, 24*hr)
	for _, s := range []State{step, jump} {
		if s.ToleranceOf(item.AshFlake) != 485 || s.ToleranceOf(item.SparkTablet) != 260 {
			t.Fatalf("after a day: %v, want leaf 485 and spark 260", s.Tolerance)
		}
	}
}

// TestHardDrugNeedAndRecovery: from a full need, withdrawal sets in after two
// days for the leaf drugs and three for battle tonic, and an addiction left
// alone heals in about 15 and 11 days (wiki: Psychite, Go-juice).
func TestHardDrugNeedAndRecovery(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		k               item.Kind
		withdraw, clean int // hours
	}{
		{item.AshFlake, 48, 360}, {item.Silverdust, 48, 360}, {item.BattleTonic, 73, 267},
	} {
		var s State
		s.Ingest(c.k, always, 0)
		withdraw, clean := 0, 0
		for h := 1; clean == 0 && h < 1000; h++ {
			hours(&s, h-1, h)
			if withdraw == 0 && s.Withdrawing(c.k) {
				withdraw = h
			}
			if !s.Addicted(c.k) {
				clean = h
			}
		}
		if withdraw != c.withdraw || clean < c.clean || clean > c.clean+2 {
			t.Errorf("%s: withdrawal after %d h, clean after %d h; want %d and about %d", c.k, withdraw, clean, c.withdraw, c.clean)
		}
	}
}

// TestDoseSetsRecoveryBack: a dose fills the need by 90 % (less under
// tolerance), ends the withdrawal and undoes part of the healing.
func TestDoseSetsRecoveryBack(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		k         item.Kind
		tol       int32
		need, sev int32
	}{
		{item.AshFlake, 0, 900, 600}, {item.Silverdust, 0, 900, 500}, {item.BattleTonic, 0, 900, 500}, {item.AshFlake, 1000, 225, 600},
	} {
		s := State{Tolerance: []int32{0, 0, 0, 0, 0, c.tol},
			Addictions: []Addiction{{Drug: dependence(c.k), Severity: 300, Withdrawal: true, Seeking: true}}}
		s.Ingest(c.k, never, 5)
		if a := s.Addictions[0]; a.Need != c.need || a.Severity != c.sev || a.Withdrawal || a.Seeking || a.CleanSince != 5 {
			t.Errorf("%s, tolerance %d: %+v, want need %d severity %d", c.k, c.tol, a, c.need, c.sev)
		}
	}
}

// TestHardDrugThoughtsAndFights: each hard drug has its own high and
// withdrawal thought; refined leaf withdrawal triples social fights, battle
// tonic withdrawal does not touch them.
func TestHardDrugThoughtsAndFights(t *testing.T) {
	t.Parallel()
	var s State
	for _, k := range []item.Kind{item.AshleafTea, item.SparkTablet, item.AshFlake, item.Silverdust, item.BattleTonic} {
		s.Ingest(k, never, 0)
	}
	if got, want := s.Thoughts(), []mood.Kind{mood.HighOnDrug, mood.AshFlakeHigh, mood.SilverdustHigh, mood.BattleTonicHigh}; !slices.Equal(got, want) {
		t.Fatalf("highs %v, want %v", got, want)
	}
	for _, c := range []struct {
		k     item.Kind
		m     mood.Kind
		fight int32
	}{
		{item.Silverdust, mood.RefinedLeafWithdrawal, 3000}, {item.BattleTonic, mood.BattleTonicWithdrawal, 1000},
	} {
		var u State
		u.Ingest(c.k, always, 0)
		hours(&u, 0, 80)
		if th := u.Thoughts(); !slices.Equal(th, []mood.Kind{c.m}) || u.FightMultiplier() != c.fight {
			t.Errorf("%s withdrawal: thoughts %v, fights %d, want %v and %d", c.k, th, u.FightMultiplier(), c.m, c.fight)
		}
	}
}

// TestHardDrugsNeedUnrestricted: only the unrestricted policy hands out a
// hard drug for fun; the default and mood lift never do, whatever the trait.
func TestHardDrugsNeedUnrestricted(t *testing.T) {
	t.Parallel()
	for _, k := range []item.Kind{item.AshFlake, item.Silverdust, item.BattleTonic} {
		for p, want := range map[Preset]bool{NoDrugs: false, SocialDrinking: false, MoodLift: false, Unrestricted: true} {
			if got := p.Allows(k, true, &State{}, []trait.ID{trait.Hedonist}, 0); got != want {
				t.Errorf("%s under %s: %v, want %v", k, p.Label(), got, want)
			}
		}
	}
}
