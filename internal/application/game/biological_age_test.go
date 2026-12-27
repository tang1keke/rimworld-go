// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"os"
	"testing"

	"rimworld-go/internal/application/game/aging"
	"rimworld-go/internal/application/game/travel"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/pawngen"
	"rimworld-go/internal/domain/pawn/stat"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/vault"
	"rimworld-go/pkg/msgfmt"
	"rimworld-go/pkg/randx"
)

// Biological and chronological age (#91).

// agesOf is id's biological and stasis days.
func agesOf(g *Game, id entity.EntityID) [2]int32 {
	p, _ := g.personBio(id)
	return [2]int32{p.AgeDays, p.StasisDays}
}

// asleepInCasket is a colony of one, Ada, asleep in a stasis casket.
func asleepInCasket(t *testing.T) (g *Game, ada, casket entity.EntityID) {
	t.Helper()
	g = New(Config{Seed: 1, Width: 20, Height: 12})
	ada, _ = g.SpawnNamedPawn(2, 2, "Ada")
	casket = buildNow(t, g, construction.StasisCasket, item.Steel, construction.South, 8, 4)
	g.Enqueue(command.Command{Kind: command.EnterCasket, Pawn: uint64(ada), Target: uint64(casket)})
	for i := 0; i < 600 && !g.isStashed(ada); i++ {
		g.Step(1)
	}
	if !g.isStashed(ada) {
		t.Fatal("Ada did not lie down")
	}
	return g, ada, casket
}

func TestStasisAgesChronologicallyOnly(t *testing.T) {
	t.Parallel()
	g, ada, casket := asleepInCasket(t)
	was := agesOf(g, ada)
	g.Step(2 * clock.TicksPerDay)
	if got, want := agesOf(g, ada), [2]int32{was[0], was[1] + 2}; got != want {
		t.Fatalf("two days in stasis: ages %v, want %v", got, want)
	}
	g.Enqueue(command.Command{Kind: command.EjectCasket, Target: uint64(casket)})
	g.Step(1)
	g.SetNeeds(ada, needs.Full, needs.Full)
	g.Step(clock.TicksPerDay)
	if got, want := agesOf(g, ada), [2]int32{was[0] + 1, was[1] + 2}; got != want {
		t.Fatalf("a day awake: ages %v, want %v", got, want)
	}
}

// TestShipStasisSuspends: the ship's casket is a stasis casket too. Hunger,
// blood loss and biological age wait, and care resumes on waking.
func TestShipStasisSuspends(t *testing.T) {
	t.Parallel()
	g, ada, casket, _ := shipColony(t)
	g.Enqueue(command.Command{Kind: command.BoardShip, Pawn: uint64(ada), Target: uint64(casket)})
	for i := 0; i < 3000 && !g.isStashed(ada); i++ {
		if i%500 == 0 {
			g.SetNeeds(ada, needs.Full, needs.Full)
		}
		g.Step(1)
	}
	v, _ := g.vital.Get(ada)
	b := g.ensureBody(ada, &v)
	b.BloodLoss = 100
	n, _ := g.need.Get(ada)
	was := agesOf(g, ada)
	g.Step(clock.TicksPerDay)
	after, _ := g.need.Get(ada)
	if got, want := agesOf(g, ada), [2]int32{was[0], was[1] + 1}; got != want || after.Hunger != n.Hunger || b.BloodLoss != 100 {
		t.Fatalf("ages %v want %v, hunger %d -> %d, blood loss %d", got, want, n.Hunger, after.Hunger, b.BloodLoss)
	}
	g.Enqueue(command.Command{Kind: command.LeaveShip, Target: uint64(casket)})
	g.Step(1)
	if g.isStashed(ada) || !g.indexedPatient(ada) {
		t.Fatal("the woken colonist's illness is not back in care")
	}
}

// TestSleepingPrisonerAgesChronologically: a prisoner's bio is the people
// registry's, not the skill state's.
func TestSleepingPrisonerAgesChronologically(t *testing.T) {
	t.Parallel()
	g, ada, _ := asleepInCasket(t)
	bio := g.sk.bios[ada]
	p := g.personOf(ada)
	p.Bio, p.HasBio = bio, true
	delete(g.sk.bios, ada)
	g.Step(clock.TicksPerDay)
	if got, want := agesOf(g, ada), [2]int32{bio.AgeDays, bio.StasisDays + 1}; got != want {
		t.Fatalf("ages %v, want %v", got, want)
	}
}

// TestMothballedPawnAgesWhateverItsID: the slow off-map cadence keeps
// every pawn's daily hour, not only those that fall on its interval.
func TestMothballedPawnAgesWhateverItsID(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 4, Width: 30, Height: 20})
	var ids []entity.EntityID
	for i := range 7 {
		id, _ := g.SpawnNamedPawn(3+2*i, 10, "Away")
		g.ensurePerson(id)
		ids = append(ids, id)
	}
	was := map[entity.EntityID][2]int32{}
	for _, id := range ids {
		if !g.stashPawn(id, 1) {
			t.Fatal("stash failed")
		}
		g.setWhere(id, whereOffMap)
		was[id] = agesOf(g, id)
	}
	g.Step(3 * clock.TicksPerDay)
	for _, id := range ids {
		if !g.worldSt.worldPawnMothballed[id] {
			t.Fatalf("pawn %d is not mothballed", id)
		}
		if got, want := agesOf(g, id), [2]int32{was[id][0] + 3, 0}; got != want {
			t.Errorf("pawn %d: ages %v, want %v", id, got, want)
		}
	}
}

func TestAncientSleepersAreOlderThanTheirBodies(t *testing.T) {
	t.Parallel()
	g, pawns, _, _ := openOne(t, vault.Grateful)
	h, _, raiders, _ := openOne(t, vault.Hostile)
	check := func(g *Game, ids []entity.EntityID) {
		if len(ids) != 4 {
			t.Fatalf("%d sleepers, want 4", len(ids))
		}
		for _, id := range ids {
			p, _ := g.personBio(id)
			if gap := p.ChronoYears() - p.AgeYears(); gap < 30 || gap > 400 || p.AgeYears() > 68 {
				t.Errorf("sleeper %d is %d (%d)", id, p.AgeYears(), p.ChronoYears())
			}
			for _, v := range g.Snapshot() {
				if v.ID == id && (v.AgeYears != p.AgeYears() || v.ChronoYears != p.ChronoYears()) {
					t.Errorf("sleeper %d shows %d (%d), is %d (%d)", id, v.AgeYears, v.ChronoYears, p.AgeYears(), p.ChronoYears())
				}
			}
		}
	}
	check(g, pawns)
	check(h, raiders)
}

// TestStasisSetsKinApartByBirth: a parent made for a colonist who slept
// two decades is older than its child by birth; one who slept centuries
// has nobody left alive.
func TestStasisSetsKinApartByBirth(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 6, Width: 20, Height: 12})
	id, _ := g.SpawnNamedPawn(4, 4, "Ada")
	sleep := func(years int32) []relPlan {
		p := g.sk.bios[id]
		p.AgeDays, p.StasisDays = 20*pawngen.DaysPerYear, years*pawngen.DaysPerYear
		g.sk.bios[id] = p
		return g.relPlans(id)
	}
	plans := sleep(20)
	if len(plans) == 0 {
		t.Fatal("no parent for a colonist born 40 years ago")
	}
	for _, pl := range plans {
		if pl.age < 40+relativeParentGap {
			t.Errorf("a parent of %d for a child born 40 years ago", pl.age)
		}
	}
	if plans := sleep(300); len(plans) != 0 {
		t.Fatalf("living kin for a colonist born 320 years ago: %+v", plans)
	}
}

func TestOldAgeSlowsImmunity(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 16, Height: 12})
	id, _ := g.SpawnNamedPawn(4, 4, "Pat")
	g.SetNeeds(id, needs.Full, needs.Full)
	for _, c := range []struct {
		years int
		want  int32
	}{{30, 1000}, {52, 1000}, {64, 950}, {80, 900}, {120, 500}} {
		setAge(g, id, c.years)
		if got := g.immunityGain(id); got != c.want {
			t.Errorf("immunity gain at %d: %d, want %d", c.years, got, c.want)
		}
	}
	// centuries in stasis do not count
	p := g.sk.bios[id]
	p.AgeDays, p.StasisDays = 30*pawngen.DaysPerYear, 300*pawngen.DaysPerYear
	g.sk.bios[id] = p
	if got := g.immunityGain(id); got != 1000 {
		t.Errorf("immunity gain of a 30-year-old body born 330 years ago: %d", got)
	}
}

// oldHeartAttacks counts who of n colonists aged years, with whole hearts,
// has a heart attack within days daily rolls; edit prepares them.
func oldHeartAttacks(t *testing.T, n, years, days int, edit func(*Game, entity.EntityID)) int {
	t.Helper()
	g, ids := agingColony(t, 9, n, years)
	for _, id := range ids {
		if edit != nil {
			edit(g, id)
		}
	}
	for d := 1; d <= days; d++ {
		g.rollAging(uint64(d) * clock.TicksPerDay)
	}
	hit := 0
	for _, id := range ids {
		for _, c := range agingConds(g, id) {
			if c.Kind == body.CondHeartAttack {
				hit++
			}
		}
	}
	return hit
}

func TestOldAgeBringsHeartAttacks(t *testing.T) {
	t.Parallel()
	const days = 1500 // five times the mean at 80
	if n := oldHeartAttacks(t, 8, 82, days, nil); n < 6 {
		t.Errorf("%d of eight 82-year-olds had a heart attack", n)
	}
	if n := oldHeartAttacks(t, 8, 45, days, nil); n != 0 {
		t.Errorf("%d heart attacks at 45", n)
	}
	if n := oldHeartAttacks(t, 1, 82, days, nil); n != 0 {
		t.Error("a colony of one was not spared")
	}
	slept := func(g *Game, id entity.EntityID) {
		p := g.sk.bios[id]
		p.AgeDays, p.StasisDays = 30*pawngen.DaysPerYear, 300*pawngen.DaysPerYear
		g.sk.bios[id] = p
	}
	if n := oldHeartAttacks(t, 8, 30, days, slept); n != 0 {
		t.Errorf("%d heart attacks from years in stasis", n)
	}
}

// TestStasisSurvivesSave: both ages and the running sleep come back, and
// the loaded colony goes on exactly as the saved one.
func TestStasisSurvivesSave(t *testing.T) {
	t.Parallel()
	g, ada, _ := asleepInCasket(t)
	g.Step(clock.TicksPerDay)
	if agesOf(g, ada)[1] != 1 {
		t.Fatalf("ages %v", agesOf(g, ada))
	}
	h := saveLoad(t, g)
	if agesOf(h, ada) != agesOf(g, ada) || h.StateHash() != g.StateHash() {
		t.Fatalf("loaded ages %v, saved %v", agesOf(h, ada), agesOf(g, ada))
	}
	g.Step(clock.TicksPerDay + 100)
	h.Step(clock.TicksPerDay + 100)
	if agesOf(g, ada)[1] != 2 || h.StateHash() != g.StateHash() {
		t.Fatalf("diverged after the load: ages %v and %v", agesOf(g, ada), agesOf(h, ada))
	}
}

func TestStasisIsDeterministic(t *testing.T) {
	t.Parallel()
	run := func() uint64 {
		g, _, _ := asleepInCasket(t)
		old, _ := g.SpawnNamedPawn(12, 8, "Old")
		setAge(g, old, 85)
		for range 3 {
			g.SetNeeds(old, needs.Full, needs.Full)
			g.Step(clock.TicksPerDay / 2)
		}
		return g.StateHash()
	}
	if a, b := run(), run(); a != b {
		t.Fatalf("same seed: %x and %x", a, b)
	}
}

// TestOldSavesReadEqualAges: a save from before the two ages means nobody
// slept: everyone is as old as their body.
func TestOldSavesReadEqualAges(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"testdata/premotion_v1.sav", ng1V2Fixture, saveV12Fixture,
		"testdata/upstream-v20-ff100.sav", "testdata/historical-v20-offmap-construction.sav"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		g, _, err := Load(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if len(g.sk.bios) == 0 {
			t.Fatalf("%s: nobody to check", path)
		}
		for id := range g.sk.bios {
			if p, _ := g.personBio(id); p.StasisDays != 0 || p.AgeDays <= 0 || p.ChronoYears() != p.AgeYears() {
				t.Errorf("%s: pawn %d is %d+%d days old", path, id, p.AgeDays, p.StasisDays)
			}
		}
	}
}

// ageDays runs the age owner over n days from the colony's next hour,
// calling move before each hour.
func ageDays(g *Game, n int, move func(hour int)) {
	start := (uint64(g.clock.Now())/clock.TicksPerHour + 1) * clock.TicksPerHour
	for h := range 24 * n {
		if move != nil {
			move(h)
		}
		aging.Day(agingHost{g}, start+uint64(h)*clock.TicksPerHour, g.clock.Calendar())
	}
}

// TestEveryoneHeldAgesOnceADay: colonists up or down, travelling, kidnapped
// or in a pod and prisoners at home or away age a day a day, whoever moves
// about included; raiders, visitors and off-map kin keep their age.
func TestEveryoneHeldAgesOnceADay(t *testing.T) {
	t.Parallel()
	g, up, downed, held, _ := prisonGame(t)
	g.makePrisoner(held, up)
	v, _ := g.vital.Get(downed)
	v.Status = health.Downed
	g.vital.Set(downed, v)
	colonist := func(x int) entity.EntityID {
		id, err := g.SpawnNamedPawn(x, 12, "Pat")
		if err != nil {
			t.Fatal(err)
		}
		g.ensurePerson(id)
		return id
	}
	away := func(id entity.EntityID, w where) entity.EntityID {
		if !g.stashPawn(id, 99) {
			t.Fatal("stash failed")
		}
		g.setWhere(id, w)
		return id
	}
	travelling, pod, taken := away(colonist(10), whereCaravan), away(colonist(11), whereColony), away(colonist(12), whereKidnapped)
	mover := colonist(13)
	heldAway := spawnRaiderAt(t, g, 14, 6, 0)
	g.makePrisoner(heldAway, up)
	away(heldAway, wherePrisoner)
	raider, visitor := spawnRaiderAt(t, g, 16, 6, 0), colonist(17)
	bio := g.sk.bios[visitor]
	g.setWhere(visitor, whereVisitor)
	kin := g.entities.Next()
	g.peopleReg().add(&person{ID: kin, Bio: bio, HasBio: true, Where: whereOffMap})

	want := map[entity.EntityID]int32{up: 3, downed: 3, held: 3, travelling: 3, pod: 3, taken: 3, mover: 3, heldAway: 3, raider: 0, visitor: 0, kin: 0}
	was := map[entity.EntityID][2]int32{}
	for id := range want {
		was[id] = agesOf(g, id)
	}
	ageDays(g, 3, func(hour int) {
		if hour%5 != 4 {
			return
		}
		if g.isStashed(mover) {
			if !g.unstashPawn(mover, 13, 12) {
				t.Fatal("unstash failed")
			}
		} else if !g.stashPawn(mover, 99) {
			t.Fatal("stash failed")
		}
	})
	for id, days := range want {
		if got := agesOf(g, id); got != [2]int32{was[id][0] + days, was[id][1]} {
			t.Errorf("person %d (held %v, stashed %v): ages %v from %v, want %d days", id, g.prison.Is(id), g.isStashed(id), got, was[id], days)
		}
	}
}

// TestCaravanMemberAgesInPlay: the running game ages a traveller as it ages
// whoever stayed home.
func TestCaravanMemberAgesInPlay(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	a, home := g.pawnIDs[0], g.pawnIDs[1]
	formCaravan(t, g, nearDest(t, g), a)
	wasA, wasHome := agesOf(g, a), agesOf(g, home)
	g.Step(clock.TicksPerDay)
	if got := agesOf(g, a); got[0] != wasA[0]+1 || agesOf(g, home)[0] != wasHome[0]+1 {
		t.Fatalf("a day on the road: %v from %v, at home %v from %v", got, wasA, agesOf(g, home), wasHome)
	}
}

// TestTwoMapsAgeOnce: a second open map runs its own pass of the needs
// phase, and nobody ages twice for it.
func TestTwoMapsAgeOnce(t *testing.T) {
	t.Parallel()
	g, other, _, _, _, _ := twoMaps(t)
	home := g.pawnIDs[0]
	was := [2]int32{agesOf(g, home)[0], agesOf(g, other)[0]}
	g.Step(clock.TicksPerDay)
	if got := [2]int32{agesOf(g, home)[0], agesOf(g, other)[0]}; got != [2]int32{was[0] + 1, was[1] + 1} {
		t.Fatalf("a day on two maps: %v from %v", got, was)
	}
}

// TestBirthdayHappensOnItsOwnMap: a birthday on the second map posts its
// message there, and the collapse it brings on drops that map's job, load
// and claims.
func TestBirthdayHappensOnItsOwnMap(t *testing.T) {
	t.Parallel()
	g, bo, _, stack, _, _ := twoMaps(t)
	m := g.maps[1]
	p := g.sk.bios[bo]
	p.AgeDays = 40*pawngen.DaysPerYear - 1
	g.sk.bios[bo] = p
	g.mapState = m
	pos, _ := g.positions.Get(bo)
	st, _ := g.stacks.Get(stack)
	st.Carrier = bo
	g.stacks.Set(stack, st)
	g.reserve.ReleaseOwner(bo)
	if !g.reserve.TryEntity(bo, stack) || !g.reserve.TryTile(bo, 9, 7) {
		t.Fatal("fixture: claims")
	}
	g.jobs.Set(bo, job.Record{Kind: job.Haul, State: job.Do, Target: stack, Carry: stack, TX: 9, TY: 7})
	v, _ := g.vital.Get(bo)
	b := g.ensureBody(bo, &v)
	b.BloodLoss, b.BloodStage = 700, body.BloodStage(700, 0)
	if !g.downsNow(bo, v, b) || v.Status != health.Alive {
		t.Fatal("fixture: the blood loss should bring Bo down at the next check, the birthday's")
	}
	g.mapState = g.maps[0]
	g.stream(streamMedical)
	g.streams.m[streamMedical] = asthmaSuccessRoll(t)
	g.messages = nil
	ageDays(g, 1, nil)
	if g.mapState != g.maps[0] {
		t.Fatal("the pass left another map current")
	}
	if v, _ := g.vital.Get(bo); v.Status != health.Downed {
		t.Fatalf("fixture: the birthday did not bring Bo down: %+v", v)
	}
	found := false
	for _, msg := range g.messages {
		if msg.Msg.Format == msgfmt.Of("%s has developed asthma.", "x").Format {
			found = true
			if msg.Map != MapID(m.id) || msg.X != pos.X || msg.Y != pos.Y {
				t.Errorf("message on map %d at (%d, %d), want map %d (%d, %d)", msg.Map, msg.X, msg.Y, m.id, pos.X, pos.Y)
			}
		}
	}
	if !found {
		t.Errorf("no message: %+v", g.messages)
	}
	if j, _ := m.jobs.Get(bo); j.Active() || j.Carry != 0 {
		t.Errorf("job left behind: %+v", j)
	}
	if st, _ := m.stacks.Get(stack); st.Carrier != 0 || st.X != pos.X || st.Y != pos.Y {
		t.Errorf("load left in hand: %+v", st)
	}
	if o, held := m.reserve.EntityOwner(stack); held {
		t.Errorf("stack still claimed by %d", o)
	}
	if o, held := m.reserve.TileOwner(9, 7); held {
		t.Errorf("tile still claimed by %d", o)
	}
}

// TestNewsFromOffTheMap: a traveller's new condition is told without a
// place to jump to; a kidnapped colonist's is not told, but is there.
func TestNewsFromOffTheMap(t *testing.T) {
	t.Parallel()
	for w, told := range map[where]bool{whereCaravan: true, whereKidnapped: false} {
		g, ids := agingColony(t, 5, 1, 60)
		id := ids[0]
		if !g.stashPawn(id, 1) {
			t.Fatal("stash failed")
		}
		g.setWhere(id, w)
		g.messages = nil
		g.developAging(id, body.CondBadBack, int(body.Spine), 1)
		g.developAging(id, body.CondCarcinoma, int(body.Stomach), 1)
		if n := len(agingConds(g, id)); n != 2 {
			t.Fatalf("%d conditions, want 2", n)
		}
		if want := map[bool]int{true: 2}[told]; len(g.messages) != want {
			t.Errorf("place %d: %d messages, want %d: %+v", w, len(g.messages), want, g.messages)
		}
		for _, m := range g.messages {
			if m.X != 0 || m.Y != 0 || m.Focus != 0 {
				t.Errorf("a place off the map: %+v", m)
			}
		}
	}
}

// TestBirthdayAnywhere: the birthday's stat bands and condition rolls reach
// people off the map and prisoners too.
func TestBirthdayAnywhere(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(*Game, entity.EntityID){
		"home":      func(*Game, entity.EntityID) {},
		"kidnapped": func(g *Game, id entity.EntityID) { g.stashPawn(id, 1); g.setWhere(id, whereKidnapped) },
		"caravan":   func(g *Game, id entity.EntityID) { g.stashPawn(id, 1); g.setWhere(id, whereCaravan) },
		"prisoner":  func(g *Game, id entity.EntityID) { g.makePrisoner(id, id) },
	} {
		g, ids := agingColony(t, 45, 1, 50)
		id := ids[0]
		g.ensurePerson(id)
		p := g.sk.bios[id]
		p.AgeDays--
		g.sk.bios[id] = p
		g.rebuildStats(id)
		prepare(g, id)
		g.stream(streamMedical)
		g.streams.m[streamMedical] = asthmaSuccessRoll(t)
		ageDays(g, 1, nil)
		if agesOf(g, id)[0] != 50*pawngen.DaysPerYear || g.statOf(id, stat.WorkSpeed) >= 1000 {
			t.Errorf("%s: %v days old, work speed %d", name, agesOf(g, id), g.statOf(id, stat.WorkSpeed))
		}
		if b := g.bodies[id]; b == nil || !asthmaOn(b, body.LungL) {
			t.Errorf("%s: no birthday roll", name)
		}
	}
}

// TestCapturedRaiderBirthday: a prisoner who never was a colonist has the
// birthday's condition rolls too, on its registry bio.
func TestCapturedRaiderBirthday(t *testing.T) {
	t.Parallel()
	g, ada, _, rid, _ := prisonGame(t)
	g.makePrisoner(rid, ada)
	p := g.personOf(rid)
	p.Bio.AgeDays = 40*pawngen.DaysPerYear - 1
	g.stream(streamMedical)
	g.streams.m[streamMedical] = asthmaSuccessRoll(t)
	ageDays(g, 1, nil)
	if p.Bio.AgeDays != 40*pawngen.DaysPerYear || !asthmaOn(g.bodies[rid], body.LungL) {
		t.Fatalf("%d days old, body %+v", p.Bio.AgeDays, g.bodies[rid])
	}
}

// TestStasisStopsAnimalsAgeing: a tame animal comes out of a stasis or a
// ship casket as old as it went in; one that only travels ages.
func TestStasisStopsAnimalsAgeing(t *testing.T) {
	t.Parallel()
	for name, sleeps := range map[string]func(*Game, entity.EntityID, entity.EntityID){
		"stasis casket": func(g *Game, a, casket entity.EntityID) {
			g.worldSt.ax9 = travel.Import(&travel.Save{Caskets: []travel.Pair{{Casket: casket, Sleeper: a}}})
		},
		"ship casket": func(g *Game, a, casket entity.EntityID) { shipOf(g).LayIn(shipHost{g}, a, casket) },
		"travelling":  nil,
	} {
		g, _, shipCasket, _ := shipColony(t)
		casket := shipCasket
		if name == "stasis casket" {
			casket = buildNow(t, g, construction.StasisCasket, item.Steel, construction.South, 22, 12)
		}
		id, err := g.SpawnAnimal("donkey", 5, 14)
		if err != nil {
			t.Fatal(err)
		}
		now := uint64(g.clock.Now())
		a := g.animals.Ref(id)
		a.Tame, a.Born = true, animal.BornAt(now, 10*clock.TicksPerDay+clock.TicksPerDay/2)
		if name == "ship casket" {
			sleeps(g, id, casket)
		} else if !g.stashPawn(id, casket) {
			t.Fatal("stash failed")
		} else if sleeps != nil {
			sleeps(g, id, casket)
		}
		if asleep := (agingHost{g}).Asleep(id); !g.isStashed(id) || asleep != (sleeps != nil) {
			t.Fatalf("%s: stashed %v asleep %v", name, g.isStashed(id), asleep)
		}
		const days = 30
		ageDays(g, days, nil)
		if !g.unstashPawn(id, 5, 14) {
			t.Fatal("unstash failed")
		}
		out, _ := g.animals.Get(id)
		want := 10
		if sleeps == nil {
			want += days
		}
		if got := animal.AgeDays(out.Born, now+days*clock.TicksPerDay, out.Species); got != want {
			t.Errorf("%s: %d days old after %d days, want %d", name, got, days, want)
		}
	}
}

// TestViewsCarryBothAges: the read models the UI draws are filled from the
// person's two ages.
func TestViewsCarryBothAges(t *testing.T) {
	t.Parallel()
	g, ids := agingColony(t, 1, 1, 31)
	sleptYears(g, ids[0], 31, 300)
	if v := g.Snapshot()[0]; v.AgeYears != 31 || v.ChronoYears != 331 {
		t.Errorf("pawn view %d (%d)", v.AgeYears, v.ChronoYears)
	}
	if v, ok := g.Bio(ids[0]); !ok || v.AgeYears != 31 || v.ChronoYears != 331 {
		t.Errorf("bio view %d (%d)", v.AgeYears, v.ChronoYears)
	}
}

// sleptYears makes id years old after slept years in stasis.
func sleptYears(g *Game, id entity.EntityID, years, slept int32) {
	p := g.sk.bios[id]
	p.AgeDays, p.StasisDays = years*pawngen.DaysPerYear, slept*pawngen.DaysPerYear
	g.sk.bios[id] = p
	g.rebuildStats(id)
}

// TestRulesReadTheBiologicalAge: centuries in stasis change nothing about
// the body, romance, the threat a person counts for or birthday onsets.
func TestRulesReadTheBiologicalAge(t *testing.T) {
	t.Parallel()
	g, ids := agingColony(t, 2, 4, 15)
	for _, id := range ids {
		sleptYears(g, id, 15, 0)
	}
	weight, move := threatCensusOf(g, true).PawnWeight, g.statOf(ids[0], stat.MoveSpeed)
	for _, id := range ids {
		sleptYears(g, id, 15, 300)
	}
	if got := threatCensusOf(g, true).PawnWeight; got != weight {
		t.Errorf("threat weight %v, awake %v", got, weight)
	}
	if got := g.statOf(ids[0], stat.MoveSpeed); got != move {
		t.Errorf("move speed %d, awake %d", got, move)
	}
	if got := g.socialPerson(ids[0]).AgeYears; got != 15 {
		t.Errorf("romance reads %d years", got)
	}
	rollDays(g, 5*clock.DaysPerYear)
	for _, id := range ids {
		for _, c := range agingConds(g, id) {
			if c.Kind != body.CondAsthma {
				t.Errorf("a body of 20 developed %+v", c)
			}
		}
	}
}

// TestColonistsAwayCount: the one colonist at home is not alone while
// another travels or stands on another map.
func TestColonistsAwayCount(t *testing.T) {
	t.Parallel()
	if n := oldHeartAttacks(t, 2, 82, 1500, func(g *Game, id entity.EntityID) {
		if id == g.pawnIDs[len(g.pawnIDs)-1] && len(g.pawnIDs) == 2 {
			g.stashPawn(id, 1)
		}
	}); n == 0 {
		t.Error("spared though a second colonist is away")
	}
	g, other, _, _, _, _ := twoMaps(t)
	for _, id := range g.pawnIDs {
		setAge(g, id, 82)
	}
	home := g.pawnIDs
	if len(home) != 1 || home[0] == other {
		t.Fatalf("fixture: home %v, other map %d", home, other)
	}
	for d := 1; d <= 1500; d++ {
		g.rollAging(uint64(d) * clock.TicksPerDay)
	}
	if len(agingConds(g, home[0])) == 0 {
		t.Error("spared though a second colonist is on another map")
	}
}

// TestOldAgeDrawsApart: old age's daily chance takes nothing from the
// medical stream, so other outcomes do not depend on who is old.
func TestOldAgeDrawsApart(t *testing.T) {
	t.Parallel()
	next := func(years int) int {
		g, _ := agingColony(t, 7, 6, years)
		for d := 1; d <= 5; d++ {
			g.rollAging(uint64(d) * clock.TicksPerDay)
		}
		return g.stream(streamMedical).IntN(1 << 30)
	}
	if a, b := next(30), next(56); a != b {
		t.Fatalf("the medical stream moved: %d and %d", a, b)
	}
}

// TestOldAgeKeepsTheArteryDraw: with a blocked artery and dementia, the
// day old age strikes still takes the two draws it always took.
func TestOldAgeKeepsTheArteryDraw(t *testing.T) {
	t.Parallel()
	g, ids := agingColony(t, 9, 2, 82)
	id := ids[0]
	setAge(g, ids[1], 30)
	v, _ := g.vital.Get(id)
	b := g.ensureBody(id, &v)
	g.stream(streamMedical)
	for d := uint64(1); d <= 3000; d++ {
		b.Conds = []body.Condition{{Kind: body.CondArteryBlockage, Part: body.Heart, Sev: 100},
			{Kind: body.CondDementia, Part: body.Brain, Sev: 1}}
		delete(g.breaks, id)
		v.Status = health.Alive
		g.vital.Set(id, v)
		r := randx.New(d)
		g.streams.m[streamMedical] = r
		want := r.Clone()
		artery := want.IntN(int(b.HeartAttackMTB())) == 0
		want.IntN(mentalbreak.DementiaWanderDays)
		g.rollAging(d * clock.TicksPerDay)
		_, struck := b.Cond(body.CondHeartAttack)
		if got := r.Clone().IntN(1 << 30); got != want.IntN(1<<30) {
			t.Fatalf("day %d (struck %v, by the artery %v): the medical stream moved", d, struck, artery)
		}
		if struck && !artery {
			return // old age's own attack, seen
		}
	}
	t.Fatal("old age never struck")
}

// TestFallenShipCasketReturnsThePatient: a sleeper whose ship casket is
// destroyed is back in care at once.
func TestFallenShipCasketReturnsThePatient(t *testing.T) {
	t.Parallel()
	g, ada, casket, _ := shipColony(t)
	v, _ := g.vital.Get(ada)
	g.ensureBody(ada, &v).BloodLoss = 100
	if !shipOf(g).LayIn(shipHost{g}, ada, casket) {
		t.Fatal("not laid in")
	}
	g.clearPatient(ada)
	g.removeBuilding(casket)
	shipOf(g).Prune(shipHost{g})
	if g.isStashed(ada) || !g.indexedPatient(ada) {
		t.Fatalf("stashed %v, in care %v", g.isStashed(ada), g.indexedPatient(ada))
	}
}
