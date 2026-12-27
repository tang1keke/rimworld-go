// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"os"
	"testing"

	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/pawngen"
	"rimworld-go/internal/domain/pawn/stat"
	"rimworld-go/internal/domain/pawn/stat/statmod"
	"rimworld-go/internal/domain/pawn/trait"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
)

type ageRateTraitSet struct {
	book                           trait.Book
	ageless, slow, fast, hi, under trait.ID
}

func makeAgeRateTraits(t *testing.T) ageRateTraitSet {
	t.Helper()
	core := trait.Core()
	defs := core.All()
	keys := core.Keys()
	add := func(key, label string, mods ...stat.Mod) trait.ID {
		defs = append(defs, trait.Def{Key: key, Label: label, Mods: mods})
		keys = append(keys, "test."+key)
		return trait.ID(len(defs))
	}
	var out ageRateTraitSet
	out.ageless = add("ageless", "Ageless", stat.Mod{Stat: stat.BiologicalAgeRate, Add: -1000})
	out.slow = add("slow_age", "Slow ageing", stat.Mod{Stat: stat.BiologicalAgeRate, Mul: 500})
	out.fast = add("fast_age", "Fast ageing", stat.Mod{Stat: stat.BiologicalAgeRate, Mul: 2500})
	out.hi = add("hi_age", "Extreme ageing", stat.Mod{Stat: stat.BiologicalAgeRate, Add: 25000})
	out.under = add("under_age", "Frozen ageing", stat.Mod{Stat: stat.BiologicalAgeRate, Add: -5000})
	out.book = trait.NewBook(defs, keys)
	return out
}

func giveAgeBio(g *Game, id entity.EntityID, ageDays int32, rem uint16, ts []trait.ID, cs []pawngen.Condition) {
	p, ok := g.sk.bios[id]
	if !ok {
		p = legacyBio(id, g.nameOf(id))
	}
	p.AgeDays = ageDays
	p.StasisDays = 0
	p.AgeRemainder = rem
	p.Traits = ts
	p.Conditions = cs
	g.giveBio(id, p)
}

// TestBiologicalAgeRateOverManyDays verifies rates 0, 500, 1000 and 2500 over
// 121 calendar days with no rounding loss.
func TestBiologicalAgeRateOverManyDays(t *testing.T) {
	t.Parallel()
	tr := makeAgeRateTraits(t)
	g := New(Config{Seed: 11, Width: 24, Height: 12, Content: Content{Traits: tr.book}})
	const start = 30 * pawngen.DaysPerYear
	const days = 121

	cases := []struct {
		name     string
		traits   []trait.ID
		wantDays int32
		wantRem  uint16
	}{
		{"zero", []trait.ID{tr.ageless}, start, 0},
		{"half", []trait.ID{tr.slow}, start + 60, 500},
		{"normal", nil, start + 121, 0},
		{"fast", []trait.ID{tr.fast}, start + 302, 500},
	}
	ids := make([]entity.EntityID, len(cases))
	for i, tc := range cases {
		id, err := g.SpawnNamedPawn(3+2*i, 6, tc.name)
		if err != nil {
			t.Fatal(err)
		}
		giveAgeBio(g, id, start, 0, tc.traits, nil)
		ids[i] = id
	}

	ageDays(g, days, nil)

	for i, tc := range cases {
		p, _ := g.personBio(ids[i])
		if p.AgeDays != tc.wantDays || p.AgeRemainder != tc.wantRem {
			t.Errorf("%s: got AgeDays=%d AgeRemainder=%d, want %d and %d",
				tc.name, p.AgeDays, p.AgeRemainder, tc.wantDays, tc.wantRem)
		}
	}
}

// TestBiologicalAgeRateBirthdayAndConditionsOnce verifies:
//   - rate 0 stops ageing and rolls no age condition on any day;
//   - rate 500 fires birthday conditions and age stat rebuild once when crossing
//     and does not re-fire while lingering on the birthday day;
//   - rate 2500 fires birthday asthma and age stat rebuild once even when
//     jumping past the exact multiple of DaysPerYear.
func TestBiologicalAgeRateBirthdayAndConditionsOnce(t *testing.T) {
	t.Parallel()
	tr := makeAgeRateTraits(t)

	t.Run("zero_rolls_nothing", func(t *testing.T) {
		t.Parallel()
		g := New(Config{Seed: 12, Width: 20, Height: 12, Content: Content{Traits: tr.book}})
		id, _ := g.SpawnNamedPawn(4, 6, "Still")
		giveAgeBio(g, id, 80*pawngen.DaysPerYear-1, 0, []trait.ID{tr.ageless}, nil)
		g.stream(streamMedical)
		g.streams.m[streamMedical] = asthmaSuccessRoll(t)
		beforeDraw := g.streams.m[streamMedical].Clone().IntN(1 << 30)
		ageDays(g, 180, nil)
		p, _ := g.personBio(id)
		if p.AgeDays != 80*pawngen.DaysPerYear-1 || p.AgeRemainder != 0 {
			t.Fatalf("aged at rate 0: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
		if len(agingConds(g, id)) != 0 {
			t.Fatalf("rate 0 developed age conditions: %+v", agingConds(g, id))
		}
		if afterDraw := g.streams.m[streamMedical].Clone().IntN(1 << 30); afterDraw != beforeDraw {
			t.Fatalf("rate 0 consumed medical stream: %d -> %d", beforeDraw, afterDraw)
		}
	})

	t.Run("half_rate_birthday_once", func(t *testing.T) {
		t.Parallel()
		g := New(Config{Seed: 13, Width: 20, Height: 12, Content: Content{Traits: tr.book}})
		id, _ := g.SpawnNamedPawn(4, 6, "Slow")
		giveAgeBio(g, id, 50*pawngen.DaysPerYear-1, 0, []trait.ID{tr.slow}, nil)
		g.stream(streamMedical)
		g.streams.m[streamMedical] = asthmaSuccessRoll(t)

		// Day 1: remainder 0 -> 500, no birthday yet.
		ageDays(g, 1, nil)
		p, _ := g.personBio(id)
		if p.AgeDays != 50*pawngen.DaysPerYear-1 || p.AgeRemainder != 500 {
			t.Fatalf("day 1: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
		if g.bodies[id] != nil && asthmaOn(g.bodies[id], body.LungL) {
			t.Fatal("day 1 rolled birthday before crossing")
		}

		// Day 2: remainder 500 + 500 -> crosses 50*60, rebuilds stats, rolls asthma once.
		ageDays(g, 1, nil)
		p, _ = g.personBio(id)
		if p.AgeDays != 50*pawngen.DaysPerYear || p.AgeRemainder != 0 {
			t.Fatalf("day 2: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
		if g.statOf(id, stat.WorkSpeed) >= 1000 {
			t.Fatalf("age 50 work speed band not rebuilt: %d", g.statOf(id, stat.WorkSpeed))
		}
		if !asthmaOn(g.bodies[id], body.LungL) || !asthmaOn(g.bodies[id], body.LungR) {
			t.Fatalf("day 2 did not roll birthday asthma: %+v", g.bodies[id])
		}

		// Day 3: still on AgeDays == 50*60 with remainder 500; must not roll a second birthday.
		afterCrossDraw := g.streams.m[streamMedical].Clone().IntN(1 << 30)
		ageDays(g, 1, nil)
		p, _ = g.personBio(id)
		if p.AgeDays != 50*pawngen.DaysPerYear || p.AgeRemainder != 500 {
			t.Fatalf("day 3: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
		if got := g.streams.m[streamMedical].Clone().IntN(1 << 30); got != afterCrossDraw {
			t.Fatalf("day 3 rolled birthday a second time: stream %d -> %d", afterCrossDraw, got)
		}
	})

	t.Run("fast_rate_skips_exact_multiple_and_rolls_once", func(t *testing.T) {
		t.Parallel()
		g := New(Config{Seed: 14, Width: 20, Height: 12, Content: Content{Traits: tr.book}})
		id, _ := g.SpawnNamedPawn(4, 6, "Fast")
		giveAgeBio(g, id, 50*pawngen.DaysPerYear-1, 0, []trait.ID{tr.fast}, nil)
		g.stream(streamMedical)
		g.streams.m[streamMedical] = asthmaSuccessRoll(t)

		ageDays(g, 1, nil)
		p, _ := g.personBio(id)
		if p.AgeDays != 50*pawngen.DaysPerYear+1 || p.AgeRemainder != 500 {
			t.Fatalf("fast crossing: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
		if g.statOf(id, stat.WorkSpeed) >= 1000 {
			t.Fatalf("fast crossing did not rebuild age 50 stat band: %d", g.statOf(id, stat.WorkSpeed))
		}
		if !asthmaOn(g.bodies[id], body.LungL) || !asthmaOn(g.bodies[id], body.LungR) {
			t.Fatalf("fast crossing missed birthday asthma: %+v", g.bodies[id])
		}
		afterCrossDraw := g.streams.m[streamMedical].Clone().IntN(1 << 30)
		ageDays(g, 1, nil)
		if got := g.streams.m[streamMedical].Clone().IntN(1 << 30); got != afterCrossDraw {
			t.Fatalf("non-birthday day after fast crossing rolled conditions: stream %d -> %d", afterCrossDraw, got)
		}
	})
}

// TestBiologicalAgeRateChangeKeepsRemainder checks that changing the stat
// takes effect immediately while the stored fractional day is preserved.
func TestBiologicalAgeRateChangeKeepsRemainder(t *testing.T) {
	t.Parallel()
	tr := makeAgeRateTraits(t)
	g := New(Config{Seed: 15, Width: 20, Height: 12, Content: Content{Traits: tr.book}})
	id, _ := g.SpawnNamedPawn(4, 6, "Shift")
	const start = 30 * pawngen.DaysPerYear
	giveAgeBio(g, id, start, 0, []trait.ID{tr.slow}, nil)

	ageDays(g, 1, nil)
	if p, _ := g.personBio(id); p.AgeDays != start || p.AgeRemainder != 500 {
		t.Fatalf("after 1 day at 500: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}

	// Switch to rate 0: remainder stays 500 and age freezes.
	p, _ := g.personBio(id)
	p.Traits = []trait.ID{tr.ageless}
	g.giveBio(id, p)
	ageDays(g, 4, nil)
	if p, _ = g.personBio(id); p.AgeDays != start || p.AgeRemainder != 500 {
		t.Fatalf("after 4 days at 0: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}

	// Switch to rate 2500: 500 + 2500 = 3000 -> +3 days, remainder 0 immediately.
	p.Traits = []trait.ID{tr.fast}
	g.giveBio(id, p)
	ageDays(g, 1, nil)
	if p, _ = g.personBio(id); p.AgeDays != start+3 || p.AgeRemainder != 0 {
		t.Fatalf("after 1 day at 2500: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
}

// TestBiologicalAgeRateRemainderSurvivesSaveLoad verifies saving and loading
// mid-part preserves AgeRemainder, StateHash and subsequent ageing, and older
// saves decode AgeRemainder as 0.
func TestBiologicalAgeRateRemainderSurvivesSaveLoad(t *testing.T) {
	t.Parallel()
	tr := makeAgeRateTraits(t)
	content := Content{Traits: tr.book}
	g := New(Config{Seed: 16, Width: 20, Height: 12, Content: content})
	id, _ := g.SpawnNamedPawn(4, 6, "Mid")
	const start = 30 * pawngen.DaysPerYear
	giveAgeBio(g, id, start, 0, []trait.ID{tr.slow}, nil)

	// Also give a registered visitor a partial remainder to verify People21 persistence.
	vis := spawnGuest(t, g, 8, 6)
	vp := g.personOf(vis)
	vp.Bio.AgeDays = start
	vp.Bio.AgeRemainder = 750

	g.SetNeeds(id, needs.Full, needs.Full)
	g.Step(clock.TicksPerDay)
	if p, _ := g.personBio(id); p.AgeDays != start || p.AgeRemainder != 500 {
		t.Fatalf("before save: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}

	var buf bytes.Buffer
	if err := g.Save(&buf, "midpart"); err != nil {
		t.Fatal(err)
	}
	h, _, err := LoadContent(bytes.NewReader(buf.Bytes()), content)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := h.personBio(id); p.AgeDays != start || p.AgeRemainder != 500 {
		t.Fatalf("after load: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if vp2, ok := h.personBio(vis); !ok || vp2.AgeRemainder != 750 {
		t.Fatalf("visitor remainder after load: ok=%v rem=%d", ok, vp2.AgeRemainder)
	}
	if h.StateHash() != g.StateHash() {
		t.Fatalf("hash mismatch across mid-part save/load: %x vs %x", h.StateHash(), g.StateHash())
	}

	g.SetNeeds(id, needs.Full, needs.Full)
	h.SetNeeds(id, needs.Full, needs.Full)
	g.Step(clock.TicksPerDay)
	h.Step(clock.TicksPerDay)
	if p, _ := h.personBio(id); p.AgeDays != start+1 || p.AgeRemainder != 0 {
		t.Fatalf("after second day post-load: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if h.StateHash() != g.StateHash() {
		t.Fatalf("diverged after load: %x vs %x", h.StateHash(), g.StateHash())
	}

	// Older saves without AgeRemainder load as 0.
	for _, path := range []string{saveV12Fixture, "testdata/upstream-v20-ff100.sav"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		old, _, err := Load(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for pid := range old.sk.bios {
			if p, _ := old.personBio(pid); p.AgeRemainder != 0 {
				t.Errorf("%s: pawn %d loaded AgeRemainder %d, want 0", path, pid, p.AgeRemainder)
			}
		}
	}
}

// TestBiologicalAgeRateModifiersAndDossier checks both plugin stat_mods and
// traits through the normal stat layer, clamping at 0..10000, captured raider
// prisoners without skill bios, and the Dossier read model.
func TestBiologicalAgeRateModifiersAndDossier(t *testing.T) {
	t.Parallel()
	tr := makeAgeRateTraits(t)
	sm := statmod.Book{Defs: []statmod.Def{
		{Key: "m.half", Stat: stat.BiologicalAgeRate, Mul: 500, When: statmod.Cond{Trait: "core.steady"}},
		{Key: "m.stop", Stat: stat.BiologicalAgeRate, Add: -1000, When: statmod.Cond{Condition: pawngen.Nearsighted.Key()}},
	}}
	g := New(Config{Seed: 17, Width: 24, Height: 12, Content: Content{Traits: tr.book, StatMods: sm}})

	const start = 30 * pawngen.DaysPerYear
	steady, _ := g.SpawnNamedPawn(3, 6, "Steady")
	giveAgeBio(g, steady, start, 0, []trait.ID{trait.Steady}, nil)
	near, _ := g.SpawnNamedPawn(5, 6, "Near")
	giveAgeBio(g, near, start, 0, nil, []pawngen.Condition{pawngen.Nearsighted})
	over, _ := g.SpawnNamedPawn(7, 6, "Over")
	giveAgeBio(g, over, start, 0, []trait.ID{tr.hi}, nil)
	under, _ := g.SpawnNamedPawn(9, 6, "Under")
	giveAgeBio(g, under, start, 0, []trait.ID{tr.under}, nil)

	// Captured raider (no g.sk.bios entry): uses personBio + traits + stat_mods.
	rid := spawnRaiderAt(t, g, 12, 6, 0)
	g.makePrisoner(rid, steady)
	rp := g.personOf(rid)
	rp.Bio.AgeDays = start
	rp.Bio.AgeRemainder = 0
	rp.Bio.Traits = []trait.ID{trait.Steady}
	rp.Bio.Conditions = nil

	wantRate := map[entity.EntityID]int32{
		steady: 500,
		near:   0,
		over:   pawngen.MaxBiologicalAgeRate,
		under:  0,
		rid:    500,
	}
	for id, want := range wantRate {
		if got := (agingHost{g}).AgeRate(id); got != want {
			t.Errorf("pawn %d AgeRate = %d, want %d", id, got, want)
		}
		if c, ok := g.Dossier(id); !ok || c.Stats[stat.BiologicalAgeRate] != want {
			t.Errorf("pawn %d Dossier stat = %d (ok=%v), want %d", id, c.Stats[stat.BiologicalAgeRate], ok, want)
		}
	}

	ageDays(g, 3, nil)
	if p, _ := g.personBio(steady); p.AgeDays != start+1 || p.AgeRemainder != 500 {
		t.Errorf("steady stat_mod: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if p, _ := g.personBio(near); p.AgeDays != start || p.AgeRemainder != 0 {
		t.Errorf("nearsighted stat_mod: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if p, _ := g.personBio(over); p.AgeDays != start+30 || p.AgeRemainder != 0 {
		t.Errorf("upper clamp (10000): days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if p, _ := g.personBio(under); p.AgeDays != start || p.AgeRemainder != 0 {
		t.Errorf("lower clamp (0): days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
	if p, _ := g.personBio(rid); p.AgeDays != start+1 || p.AgeRemainder != 500 {
		t.Errorf("captured raider with stat_mod: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
	}
}

// TestBiologicalAgeRateAcrossCaravanStashMapsAndStasis checks caravans,
// stashed/mothballed colonists, a second open map, and stasis caskets.
func TestBiologicalAgeRateAcrossCaravanStashMapsAndStasis(t *testing.T) {
	t.Parallel()
	tr := makeAgeRateTraits(t)

	t.Run("caravan", func(t *testing.T) {
		t.Parallel()
		g := worldGame(t)
		g.sk.content.Traits = tr.book
		const start = 30 * pawngen.DaysPerYear
		slow, fast := g.pawnIDs[0], g.pawnIDs[1]
		giveAgeBio(g, slow, start, 0, []trait.ID{tr.slow}, nil)
		giveAgeBio(g, fast, start, 0, []trait.ID{tr.fast}, nil)

		formCaravan(t, g, nearDest(t, g), slow, fast)
		beforeSlow, _ := g.personBio(slow)
		beforeFast, _ := g.personBio(fast)
		g.Step(clock.TicksPerDay)
		afterSlow, _ := g.personBio(slow)
		afterFast, _ := g.personBio(fast)
		if int32(afterSlow.AgeDays)*1000+int32(afterSlow.AgeRemainder) != int32(beforeSlow.AgeDays)*1000+int32(beforeSlow.AgeRemainder)+500 {
			t.Errorf("caravan slow member: before=(%d,%d) after=(%d,%d)",
				beforeSlow.AgeDays, beforeSlow.AgeRemainder, afterSlow.AgeDays, afterSlow.AgeRemainder)
		}
		if int32(afterFast.AgeDays)*1000+int32(afterFast.AgeRemainder) != int32(beforeFast.AgeDays)*1000+int32(beforeFast.AgeRemainder)+2500 {
			t.Errorf("caravan fast member: before=(%d,%d) after=(%d,%d)",
				beforeFast.AgeDays, beforeFast.AgeRemainder, afterFast.AgeDays, afterFast.AgeRemainder)
		}
		// One more biological day completes the carried fractional parts.
		ageDays(g, 1, nil)
		finalSlow, _ := g.personBio(slow)
		finalFast, _ := g.personBio(fast)
		if int32(finalSlow.AgeDays)*1000+int32(finalSlow.AgeRemainder) != int32(beforeSlow.AgeDays)*1000+int32(beforeSlow.AgeRemainder)+1000 {
			t.Errorf("caravan slow member day 2: before=(%d,%d) final=(%d,%d)",
				beforeSlow.AgeDays, beforeSlow.AgeRemainder, finalSlow.AgeDays, finalSlow.AgeRemainder)
		}
		if int32(finalFast.AgeDays)*1000+int32(finalFast.AgeRemainder) != int32(beforeFast.AgeDays)*1000+int32(beforeFast.AgeRemainder)+5000 {
			t.Errorf("caravan fast member day 2: before=(%d,%d) final=(%d,%d)",
				beforeFast.AgeDays, beforeFast.AgeRemainder, finalFast.AgeDays, finalFast.AgeRemainder)
		}
	})

	t.Run("stashed_mothballed", func(t *testing.T) {
		t.Parallel()
		g := New(Config{Seed: 4, Width: 30, Height: 20, Content: Content{Traits: tr.book}})
		const start = 30 * pawngen.DaysPerYear
		stashed, _ := g.SpawnNamedPawn(4, 10, "Away")
		giveAgeBio(g, stashed, start, 0, []trait.ID{tr.fast}, nil)
		g.ensurePerson(stashed)
		if !g.stashPawn(stashed, 1) {
			t.Fatal("stash failed")
		}
		g.setWhere(stashed, whereOffMap)

		g.Step(3 * clock.TicksPerDay)
		if !g.worldSt.worldPawnMothballed[stashed] {
			t.Fatal("stashed pawn did not mothball")
		}
		if p, _ := g.personBio(stashed); p.AgeDays != start+7 || p.AgeRemainder != 500 {
			t.Errorf("mothballed stashed pawn at 2500 over 3 days: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
	})

	t.Run("other_map", func(t *testing.T) {
		t.Parallel()
		g, other, _, _, _, _ := twoMaps(t)
		g.sk.content.Traits = tr.book
		const start = 30 * pawngen.DaysPerYear
		giveAgeBio(g, other, start, 0, []trait.ID{tr.slow}, nil)
		g.Step(3 * clock.TicksPerDay)
		if p, _ := g.personBio(other); p.AgeDays != start+1 || p.AgeRemainder != 500 {
			t.Errorf("other-map colonist at 500 over 3 days: days=%d rem=%d", p.AgeDays, p.AgeRemainder)
		}
	})

	t.Run("stasis_unchanged", func(t *testing.T) {
		t.Parallel()
		g, ada, _ := asleepInCasket(t)
		g.sk.content.Traits = tr.book
		const start = 30 * pawngen.DaysPerYear
		giveAgeBio(g, ada, start, 500, []trait.ID{tr.fast}, nil)
		g.Step(3 * clock.TicksPerDay)
		p, _ := g.personBio(ada)
		if p.AgeDays != start || p.AgeRemainder != 500 || p.StasisDays != 3 {
			t.Errorf("in stasis with rate 2500: days=%d rem=%d stasis=%d", p.AgeDays, p.AgeRemainder, p.StasisDays)
		}
	})
}
