// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"strings"
	"testing"

	"rimworld-go/internal/application/game/maps"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/pawn/skill"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/caravan"
)

// roadHours runs the world and medical phases for hours whole hours (the
// map stands still; the caravan's members are off it).
func roadHours(g *Game, hours int) {
	for h := 0; h < hours; h++ {
		medHour(g) // the medical phase's hourly slot (cadence.OffMedical)
		now := uint64(g.clock.Now())
		g.clock.Advance(int(clock.TicksPerHour - now%clock.TicksPerHour))
		runPhase(g, PhaseWorld) // the road's hour
	}
}

// setMedicine sets id's Medicine level.
func setMedicine(g *Game, id entity.EntityID, lvl int) {
	(*g.sk.skills[id])[skill.Medicine].Level = uint8(lvl)
}

func TestCaravanMemberCatchesFlu(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	g.ng.setup.Difficulty.DiseaseFreq = 100
	away := g.pawnIDs[0]
	formCaravan(t, g, nearDest(t, g), away)
	if !slices.Contains(g.diseaseCandidates(body.CondFlu), away) {
		t.Fatal("a caravan member is no flu candidate")
	}
	for _, id := range g.homeColonists() { // everyone at home already has it
		g.GiveDisease(id, uint8(body.CondFlu))
	}
	if cands := g.diseaseCandidates(body.CondFlu); !slices.Equal(cands, []entity.EntityID{away}) {
		t.Fatalf("candidates %v, want only the caravan member %d", cands, away)
	}
	if !g.diseaseOutbreak(incident.Flu, uint64(g.clock.Now())) {
		t.Fatal("no outbreak")
	}
	flu, ok := g.bodies[away].Cond(body.CondFlu)
	if !ok || !g.indexedPatient(away) {
		t.Fatalf("the caravan member did not catch it (patient %v)", g.indexedPatient(away))
	}
	letter := ""
	for _, l := range g.letters.List() {
		if l.Title == "Flu" {
			letter = l.Text
		}
	}
	if !strings.Contains(letter, "away with the caravan to") {
		t.Fatalf("the letter does not name the caravan: %q", letter)
	}
	sev := flu.Sev
	roadHours(g, 6)
	if flu, _ = g.bodies[away].Cond(body.CondFlu); flu.Sev <= sev {
		t.Fatalf("the flu did not step on the road: %d → %d", sev, flu.Sev)
	}
	if v := g.WorldMap(); len(v.Caravans) != 1 || len(v.Caravans[0].Health) != 1 || !strings.Contains(v.Caravans[0].Health[0], "flu") {
		t.Fatalf("caravan view %+v", v.Caravans)
	}
}

func TestCaravanMemberDiesAwayCleanly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		cause health.Cause
		hurt  func(g *Game, id entity.EntityID)
	}{
		{"flu", health.CauseDisease, func(g *Game, id entity.EntityID) {
			g.GiveDisease(id, uint8(body.CondFlu))
			c, _ := g.bodies[id].Cond(body.CondFlu)
			c.Sev, c.Stage = 999, 2
		}},
		{"blood loss", health.CauseBloodLoss, func(g *Game, id entity.EntityID) {
			v, _ := g.vital.Get(id)
			b := g.ensureBody(id, &v)
			b.Wounds = append(b.Wounds, body.Wound{Part: body.Torso, Kind: body.Cut, Dmg: 10})
			b.BloodLoss = body.BloodLossDeath - 1
			g.bodyChanged(id, b, &v)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := worldGame(t)
			a, b := g.pawnIDs[0], g.pawnIDs[1]
			c := formCaravan(t, g, nearDest(t, g), a, b)
			cid := entity.EntityID(c.C.ID)
			for _, id := range []entity.EntityID{a, b} {
				setMedicine(g, id, 0) // no medic: nothing tends it
			}
			tc.hurt(g, a)
			roadHours(g, 1)
			v, _ := g.vital.Get(a)
			if v.Status != health.Dead || v.Cause != tc.cause {
				t.Fatalf("member is %v (%v), want dead of %v", v.Status, v.Cause, tc.cause)
			}
			if g.isStashed(a) || g.indexedPatient(a) {
				t.Fatalf("dead member still stashed %v / a patient %v", g.isStashed(a), g.indexedPatient(a))
			}
			if cv := fleetOf(g).At(cid); cv == nil || slices.Contains(cv.C.Members, uint64(a)) || !slices.Contains(cv.C.Members, uint64(b)) {
				t.Fatalf("caravan members after the death: %+v", cv)
			}
			if p := g.personOf(a); p.Where != whereDead {
				t.Fatalf("registry where %d", p.Where)
			}
			if _, st, ok := g.bodyOf(a); ok {
				t.Fatalf("a corpse appeared on the map: %+v", st)
			}
			road := false
			for _, l := range g.letters.List() {
				road = road || l.Title == "Death on the road"
			}
			if !road {
				t.Fatal("no letter for the death on the road")
			}
		})
	}
}

func TestCaravanMedicTends(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	medic, patient := g.pawnIDs[0], g.pawnIDs[1]
	formCaravan(t, g, nearDest(t, g), medic, patient)
	setMedicine(g, medic, 10)
	setMedicine(g, patient, 0)
	g.GiveDisease(patient, uint8(body.CondFlu))
	v, _ := g.vital.Get(patient)
	pb := g.ensureBody(patient, &v)
	pb.Wounds = append(pb.Wounds, body.Wound{Part: body.ArmL, Kind: body.Cut, Dmg: 3})
	g.bodyChanged(patient, pb, &v)
	if pb.BleedPerDay() == 0 {
		t.Fatal("fixture: the cut does not bleed")
	}
	if got := fleetOf(g).Medic(fleetOf(g).Of(medic), patient); got != medic {
		t.Fatalf("medic %d, want %d", got, medic)
	}
	roadHours(g, 1)
	flu, _ := pb.Cond(body.CondFlu)
	now := uint64(g.clock.Now())
	if flu.TendQ <= 0 || flu.TendUntil <= now || pb.BleedPerDay() != 0 {
		t.Fatalf("not tended on the road: flu %+v, bleeding %d", *flu, pb.BleedPerDay())
	}
	sum := flu.TendSum
	roadHours(g, 2) // inside the 12-hour window: no second tend
	if flu, _ = pb.Cond(body.CondFlu); flu.TendSum != sum {
		t.Fatalf("tended again inside its window: %d → %d", sum, flu.TendSum)
	}
	roadHours(g, 12)
	if flu, _ = pb.Cond(body.CondFlu); flu.TendSum <= sum {
		t.Fatal("no new tend once the window ran out")
	}

	// a caravan with no one who knows medicine tends nothing
	g2 := worldGame(t)
	a, b := g2.pawnIDs[0], g2.pawnIDs[1]
	formCaravan(t, g2, nearDest(t, g2), a, b)
	setMedicine(g2, a, 0)
	setMedicine(g2, b, 0)
	g2.GiveDisease(b, uint8(body.CondFlu))
	roadHours(g2, 2)
	if f, _ := g2.bodies[b].Cond(body.CondFlu); f.TendQ != 0 {
		t.Fatalf("tended with no medic: %+v", *f)
	}
}

// packedMedics sends two colonists off with two doses each of herbal and
// industrial medicine, picked up from the home map; the first has Medicine
// 6, the second 0. It returns them and the caravan's id.
func packedMedics(t *testing.T, g *Game) (medic, patient entity.EntityID, cid uint64) {
	t.Helper()
	medic, patient = g.pawnIDs[0], g.pawnIDs[1]
	setMedicine(g, medic, 6)
	setMedicine(g, patient, 0)
	hx, hy := g.home()
	herbal, err := g.SpawnStack(item.HerbalMedicine, 2, hx, hy)
	if err != nil {
		t.Fatal(err)
	}
	industrial, err := g.SpawnStack(item.IndustrialMedicine, 2, hx+1, hy)
	if err != nil {
		t.Fatal(err)
	}
	g.Enqueue(command.Command{Kind: command.FormCaravan, Count: nearDest(t, g),
		Name: entityStr(medic) + "," + entityStr(patient) + "," + entityStr(herbal) + ":2," + entityStr(industrial) + ":2"})
	for i := 0; i < 600; i++ {
		g.Step(60)
		if c := fleetOf(g).Of(medic); c != nil && c.C.State != caravan.Forming {
			goods := travelOf(g).Goods(c.C.ID)
			if cargoQty(goods, item.HerbalMedicine) != 2 || cargoQty(goods, item.IndustrialMedicine) != 2 {
				t.Fatalf("fixture: medicine not packed: %+v", goods)
			}
			return medic, patient, c.C.ID
		}
	}
	t.Fatal("the caravan never set out")
	return 0, 0, 0
}

// The road medic uses the caravan's medicine as a doctor at home does: the
// tier the patient's state asks for, never above its care level, one dose a
// tend. wiki: Caravan (Sustenance), Doctoring (care levels, tend quality).
func TestCaravanMedicUsesAllowedMedicine(t *testing.T) {
	t.Parallel()
	base := worldGame(t)
	_, patient, cid := packedMedics(t, base)
	base.Infect(patient, 15)
	if !base.bodies[patient].TendDue(uint64(base.clock.Now())) {
		t.Fatal("fixture: no tend due")
	}
	quality := map[medcare.Policy]int32{}
	for _, tc := range []struct {
		pol                medcare.Policy
		herbal, industrial int // doses left after one tend
	}{
		{medcare.NoCare, 2, 2},
		{medcare.NoMeds, 2, 2},
		{medcare.HerbalMax, 1, 2},
		{medcare.IndustrialMax, 2, 1},
		{medcare.Best, 2, 1},
	} {
		g := saveAndLoad(t, base) // the same medical stream: the quality differs by the dose alone
		g.Enqueue(command.Command{Kind: command.SetMedicalCare, Pawn: uint64(patient), Mode: uint8(tc.pol)})
		left := func(g *Game) [2]int {
			goods := travelOf(g).Goods(cid)
			return [2]int{cargoQty(goods, item.HerbalMedicine), cargoQty(goods, item.IndustrialMedicine)}
		}
		want := [2]int{tc.herbal, tc.industrial}
		g.Step(clock.TicksPerHour)
		c, ok := g.worstInfection(patient)
		if !ok || g.care.Level(patient) != tc.pol {
			t.Fatalf("%s: fixture: infected %v, care level %s", tc.pol.Label(), ok, g.care.Level(patient).Label())
		}
		if got := left(g); got != want {
			t.Errorf("%s: herbal and industrial left %v, want %v", tc.pol.Label(), got, want)
		}
		quality[tc.pol] = c.TendQ
		van := fleetOf(g).At(entity.EntityID(cid)).C
		maps.RefreshPace(fleetOf(g), entity.EntityID(cid))
		if now := fleetOf(g).At(entity.EntityID(cid)).C; van.Load != now.Load {
			t.Errorf("%s: load %d permille after the tend, %d by its goods", tc.pol.Label(), van.Load, now.Load)
		}
		g = saveAndLoad(t, g)
		g.Step(clock.TicksPerHour) // inside the tend window: no second dose
		if got := left(g); got != want {
			t.Errorf("%s: left %v an hour later, want %v", tc.pol.Label(), got, want)
		}
	}
	if quality[medcare.NoCare] != 0 || quality[medcare.NoMeds] <= 0 ||
		quality[medcare.HerbalMax] <= quality[medcare.NoMeds] || quality[medcare.IndustrialMax] <= quality[medcare.HerbalMax] {
		t.Errorf("tend quality by care level %v, want it to rise with the medicine", quality)
	}
}

// The best medic may not tend itself: the caravan's other medic does.
// wiki: Caravan (Sustenance): doctors tend others, themselves only with
// self-tend on.
func TestCaravanOtherMedicTendsTheBestOne(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	best, other := g.pawnIDs[0], g.pawnIDs[1]
	formCaravan(t, g, nearDest(t, g), best, other)
	setMedicine(g, best, 10)
	setMedicine(g, other, 6)
	g.Enqueue(command.Command{Kind: command.SetSelfTend, Pawn: uint64(best), Enabled: false})
	g.GiveDisease(best, uint8(body.CondFlu))
	alone := saveAndLoad(t, g)
	setMedicine(alone, other, 0)

	g.Step(clock.TicksPerHour)
	if flu, ok := g.bodies[best].Cond(body.CondFlu); !ok || flu.TendQ <= 0 {
		t.Errorf("the other medic did not tend the best one: %+v", flu)
	}
	// nobody else knows medicine: self-tend off still holds
	alone.Step(clock.TicksPerHour)
	if flu, ok := alone.bodies[best].Cond(body.CondFlu); !ok || flu.TendQ != 0 {
		t.Errorf("tended itself with self-tend off: %+v", flu)
	}
}

func TestCaravanChronicAgingUsesTheMedicalPatientOwner(t *testing.T) {
	g := worldGame(t)
	away := g.pawnIDs[0]
	g.developAging(away, body.CondArteryBlockage, int(body.Heart), uint64(g.clock.Now()))
	before, ok := g.bodies[away].Cond(body.CondArteryBlockage)
	if !ok || !g.indexedPatient(away) {
		t.Fatal("initial chronic patient was not indexed")
	}
	initial := before.Sev
	formCaravan(t, g, nearDest(t, g), away)
	if !g.isStashed(away) || !g.indexedPatient(away) {
		t.Fatal("caravan stashing discarded the chronic medical patient")
	}
	g.stepAgingConds(uint64(g.clock.Now()) + 120*clock.TicksPerDay)
	after, ok := g.bodies[away].Cond(body.CondArteryBlockage)
	if !ok || after.Sev <= initial {
		t.Fatalf("caravan member's aging did not progress: before=%d after=%+v", initial, after)
	}
}
