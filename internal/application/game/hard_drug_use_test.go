// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/application/game/worldpawn"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/drug"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/mood"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/recreation"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// hardDrugs are the craftable hard drugs (wiki: Flake, Yayo, Go-juice).
var hardDrugs = []item.Kind{item.AshFlake, item.Silverdust, item.BattleTonic}

// TestHardDrugsAreTaken: a bored colonist on the unrestricted policy takes a
// dose of each hard drug the drug table makes.
func TestHardDrugsAreTaken(t *testing.T) {
	t.Parallel()
	for _, k := range hardDrugs {
		t.Run(k.String(), func(t *testing.T) {
			t.Parallel()
			g, id := drugColony(t)
			doseOf(g).SetPolicy(id, uint8(drug.Unrestricted))
			g.SpawnStack(k, 3, 9, 2)
			drugStepFed(g, id, clock.TicksPerHour+1000) // they are looked for once an hour
			if n := g.stockOf(k); n != 2 {
				t.Fatalf("%s left = %d, want 2 (one dose taken)", k, n)
			}
			if g.joy[id] <= 1000 {
				t.Fatalf("joy %d: a dose is recreation", g.joy[id])
			}
		})
	}
}

// TestHardDrugsNotByDefault: a colonist on the default policy, bored beside
// all three, takes none, not even out of its pack.
func TestHardDrugsNotByDefault(t *testing.T) {
	t.Parallel()
	g, id := drugColony(t)
	for i, k := range hardDrugs {
		pile := stack(t, g, k, 2, 2+i, 4)
		packed(t, g, id, pile, 1)
	}
	for range 40 {
		g.joy[id] = 1000
		drugStepFed(g, id, 500)
	}
	for _, k := range hardDrugs {
		if n := inPlay(g, k); n != 2 {
			t.Errorf("%s left = %d, want 2", k, n)
		}
	}
	if s := g.drugs[id]; s != nil && len(s.LastDose) > 0 {
		t.Fatalf("a dose on the default policy: %+v", s)
	}
}

// TestHardDrugFromPackOrder: the Gear tab's order takes one dose out of the
// pack where the policy allows it, and is refused where it does not.
func TestHardDrugFromPackOrder(t *testing.T) {
	t.Parallel()
	for _, k := range hardDrugs {
		for policy, want := range map[drug.Preset]int{drug.Unrestricted: 1, drug.SocialDrinking: 2} {
			g, id := drugColony(t)
			doseOf(g).SetPolicy(id, uint8(policy))
			packed(t, g, id, stack(t, g, k, 2, 2, 3), 2)
			g.joy[id] = 9000 // not bored: only the order counts
			g.Enqueue(command.Command{Kind: command.ConsumeFromPack, Pawn: uint64(id), Index: int(pawn(t, g, id).Pack[0].ID)})
			g.Step(1)
			if j, _ := g.jobs.Get(id); want == 1 && (j.Kind != job.Ingest || j.WorkLeft > drug.UseTicks(k) || j.WorkLeft < drug.UseTicks(k)-1) {
				t.Errorf("%s: %+v, want a dose of %d ticks", k, j, drug.UseTicks(k))
			}
			drugStepFed(g, id, 1000)
			if n := inPlay(g, k); n != want {
				t.Errorf("%s under %s: %d left, want %d", k, policy.Label(), n, want)
			}
		}
	}
}

// TestHardDrugGift: a friend brings a patient a hard drug only where the
// patient's policy allows one, and none while its blood is full of the last.
func TestHardDrugGift(t *testing.T) {
	t.Parallel()
	g, pat, fri := giftScene(t)
	stack(t, g, item.Silverdust, 6, 9, 6)
	gift := func() bool {
		for turn := range uint64(8) {
			if k, _, _, _, ok := doseOf(g).GiftFor(fri, pat, turn); ok && k == item.Silverdust {
				return true
			}
		}
		return false
	}
	if gift() {
		t.Fatal("no hard drug for a patient on the default policy")
	}
	doseOf(g).SetPolicy(pat, uint8(drug.Unrestricted))
	if gift() {
		t.Fatal("the tea at hand comes first")
	}
	g.drugs[pat].LastDose = []uint64{1 << 62, 1 << 62, 1 << 62} // no older drug for now
	if !gift() {
		t.Fatal("silverdust for a patient whose policy allows it")
	}
	drugBody(t, g, pat).AddOverdose(200, uint64(g.clock.Now()))
	if gift() {
		t.Fatal("none on top of a dose that could bring on an overdose")
	}
}

// TestGiftAskedAgainAtTheBedside: a patient that takes an ordered dose while a
// friend is on the way with another, or whose policy changes, is not given it on
// top. The friend stays for a visit and the dose goes back in its pack, or down
// where it came from the ground.
func TestGiftAskedAgainAtTheBedside(t *testing.T) {
	t.Parallel()
	for _, fromPack := range []bool{false, true} {
		for _, why := range []string{"ordered dose", "no drugs", "nothing"} {
			g, pat, fri := giftScene(t)
			doseOf(g).SetPolicy(pat, uint8(drug.Unrestricted))
			g.drugs[pat].LastDose = []uint64{1 << 62, 1 << 62, 1 << 62} // no older drug for now
			packed(t, g, pat, stack(t, g, item.BattleTonic, 1, 7, 4), 1)
			dust := stack(t, g, item.Silverdust, 3, 9, 6)
			rec := job.Record{Kind: job.FeedPatient, Target: dust, TX: 9, TY: 6, Dest: pat}
			if fromPack {
				packed(t, g, fri, dust, 3)
				carry, ok := doseHabits{g}.Unpack(fri, item.Silverdust)
				if !ok {
					t.Fatal("setup: unpack")
				}
				rec = job.Record{Kind: job.FeedPatient, Target: carry, Carry: carry, TX: 9, TY: 4, Dest: pat}
			}
			if !g.startJob(fri, rec) {
				t.Fatal("setup: the gift starts")
			}
			switch why {
			case "ordered dose":
				g.Enqueue(command.Command{Kind: command.ConsumeFromPack, Pawn: uint64(pat), Index: int(pawn(t, g, pat).Pack[0].ID)})
			case "no drugs":
				applyNow(g, command.Command{Kind: command.SetDrugPolicy, Pawn: uint64(pat), Mode: uint8(drug.NoDrugs)})
			}
			at, _ := g.positions.Get(fri)
			way, _ := g.jobs.Get(fri)
			visited := false
			for range 600 {
				g.joy[pat], g.joy[fri] = min(g.joy[pat], recreation.Bored), min(g.joy[fri], recreation.Bored)
				if why == "ordered dose" && g.drugs[pat].LastDoseOf(item.BattleTonic) == 0 {
					g.positions.Set(fri, at) // still on the way
					g.jobs.Set(fri, way)
				}
				restFed(g, 1)
				j, _ := g.jobs.Get(fri)
				visited = visited || j.Kind == job.VisitSick && j.State == job.Do
			}
			given := g.drugs[pat].LastDoseOf(item.Silverdust) != 0
			left := 3
			if given {
				left--
			}
			if given != (why == "nothing") || !given && !visited || inPlay(g, item.Silverdust) != left {
				t.Errorf("from pack %v, %s: given %v, visited %v, %d of 3 left", fromPack, why, given, visited, inPlay(g, item.Silverdust))
			}
			if why == "ordered dose" && g.drugs[pat].LastDoseOf(item.BattleTonic) == 0 {
				t.Error("fixture: the ordered dose was not taken")
			}
			if sev := drugBody(t, g, pat).Overdose(); sev >= body.OverdoseMajorAt {
				t.Errorf("from pack %v, %s: overdose %d", fromPack, why, sev)
			}
			g.stacks.All(func(id entity.EntityID, st item.Stack) {
				if st.Kind != item.Silverdust {
					return
				}
				if j, _ := g.jobs.Get(st.Carrier); fromPack || st.Carrier != 0 && j.Carry != id {
					t.Errorf("from pack %v, %s: stack %d is loose or held by one that knows nothing of it", fromPack, why, id)
				}
			})
		}
	}
}

// drugBody is id's body.
func drugBody(t *testing.T, g *Game, id entity.EntityID) *body.Body {
	t.Helper()
	v, _ := g.vital.Get(id)
	return g.ensureBody(id, &v)
}

// TestHardDrugHighOnTheBody: battle tonic takes the edge off pain and lifts
// moving and the mood while its high lasts, and all of it goes with the high.
func TestHardDrugHighOnTheBody(t *testing.T) {
	t.Parallel()
	g, id := drugColony(t)
	b := drugPain(g, id, 40) // pain 500
	pain, moving := b.Pain(), b.Capacity(body.Moving)
	if doseOf(g).Ingest(id, item.BattleTonic) {
		t.Fatal("one dose does not kill")
	}
	if b.Pain() != pain/10 || b.Capacity(body.Moving) <= moving+500 || !hasDrugThought(g, id, mood.BattleTonicHigh) || hasDrugThought(g, id, mood.HighOnDrug) {
		t.Fatalf("on the tonic: pain %d of %d, moving %d of %d, thoughts %+v", b.Pain(), pain, b.Capacity(body.Moving), moving, g.thoughts(id))
	}
	if hv, _ := g.healthView(id); len(hv.Conditions) == 0 || len(hv.Drugs) == 0 || hv.Drugs[0].Label != "high on battle tonic" {
		t.Fatalf("the Health tab shows neither: %+v %+v", hv.Conditions, hv.Drugs)
	}
	now := uint64(g.clock.Now())
	for h := uint64(1); h <= 17; h++ {
		doseOf(g).Tick(id, now+h*clock.TicksPerHour-(now+uint64(id)*37)%clock.TicksPerHour)
	}
	if body.DrugAffected(b) || b.Pain() != pain || b.Capacity(body.Moving) != moving || hasDrugThought(g, id, mood.BattleTonicHigh) {
		t.Fatalf("after 17 h: %+v, pain %d", b.Conds, b.Pain())
	}
}

// TestHardDrugMajorOverdose: now and then a first dose is a major overdose by
// itself (wiki: flake 1.5 %), whose severity lies in 850..990.
func TestHardDrugMajorOverdose(t *testing.T) {
	t.Parallel()
	g, id := drugColony(t)
	b := drugBody(t, g, id)
	const n = 4000
	major := 0
	for range n {
		b.RemoveCond(body.CondOverdose)
		doseOf(g).Ingest(id, item.AshFlake)
		switch sev := b.Overdose(); {
		case sev >= 850 && sev <= 990:
			major++
		case sev < 180 || sev > 350:
			t.Fatalf("overdose %d after one dose", sev)
		}
	}
	if major < n*8/1000 || major > n*24/1000 {
		t.Fatalf("%d major overdoses in %d doses, want about %d", major, n, n*15/1000)
	}
}

// TestHardDrugAddictCravesEitherLeaf: an addict on the default policy seeks
// silverdust for its ash flake habit, one dose ends the craving (no flap),
// and battle tonic is left alone.
func TestHardDrugAddictCravesEitherLeaf(t *testing.T) {
	t.Parallel()
	g, id := drugColony(t)
	drugAddictOnce(g, id, item.AshFlake)
	stack(t, g, item.BattleTonic, 3, 4, 2)
	stack(t, g, item.Silverdust, 3, 9, 2)
	for range 30 {
		g.joy[id] = 9000
		if c := kindChanges(g, id, 100); c > 2 {
			t.Fatalf("job kind changed %d times in 100 ticks", c)
		}
	}
	a := g.drugs[id].Addictions[0]
	if g.stockOf(item.Silverdust) != 2 || g.stockOf(item.BattleTonic) != 3 || a.Seeking || a.Need < 800 {
		t.Fatalf("silverdust %d, tonic %d, addiction %+v", g.stockOf(item.Silverdust), g.stockOf(item.BattleTonic), a)
	}
}

// TestGiftBeforeTheOwnDose is the other order: a gift comes while the colonist
// is on its way to a dose of its own, or has it in hand. What it chose by itself
// (for fun, from a craving, on schedule) is asked about again before it goes
// down; what the player ordered is not. A refused dose stays in play.
func TestGiftBeforeTheOwnDose(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		k    item.Kind
		gift bool
		want bool
	}{
		{"fun", item.Silverdust, true, false},
		{"fun", item.Silverdust, false, true},
		{"craving", item.AshFlake, true, false},
		{"craving", item.AshFlake, false, true},
		{"schedule", item.ProphylTablet, true, false},
		{"schedule", item.ProphylTablet, false, true},
		{"order", item.Silverdust, true, true},
	} {
		for _, fromPack := range []bool{false, true} {
			if c.name == "order" && !fromPack {
				continue // the Gear tab orders from the pack only
			}
			g, id := drugColony(t)
			fri, err := g.SpawnNamedPawn(12, 6, "Fri")
			if err != nil {
				t.Fatal(err)
			}
			doseOf(g).SetPolicy(fri, uint8(drug.NoDrugs))
			doseOf(g).SetPolicy(id, uint8(drug.Unrestricted))
			g.joy[id] = 1000
			switch c.name {
			case "craving":
				drugAddictOnce(g, id, c.k)
			case "schedule", "order":
				g.joy[id] = 9000
			}
			pile := stack(t, g, c.k, 2, 9, 2)
			if fromPack {
				packed(t, g, id, pile, 2)
			}
			tonic := stack(t, g, item.BattleTonic, 1, 12, 6)
			st, _ := g.stacks.Get(tonic)
			st.Carrier = fri // the gift, in the visitor's hands
			g.stacks.Set(tonic, st)
			if c.name == "order" {
				g.Enqueue(command.Command{Kind: command.ConsumeFromPack, Pawn: uint64(id), Index: int(pawn(t, g, id).Pack[0].ID)})
			}
			own := func() bool { j, _ := g.jobs.Get(id); return j.Kind == job.Ingest && j.Active() }
			if !restFedUntil(g, 3000, func() bool {
				if c.name == "schedule" {
					g.joy[id] = 9000
				}
				return own()
			}) {
				t.Fatalf("%s, from pack %v: setup: no dose on its way", c.name, fromPack)
			}
			if j, _ := g.jobs.Get(id); j.Forced != (c.name == "order") || (j.Carry != 0) != fromPack {
				t.Fatalf("%s, from pack %v: setup: %+v", c.name, fromPack, j)
			}
			if c.gift {
				doseOf(g).Swallow(fri, id, tonic)
				b := drugBody(t, g, id)
				b.RemoveCond(body.CondOverdose)
				b.AddOverdose(380, uint64(g.clock.Now())) // whatever the dose rolled, and a little left from before
			}
			restFedUntil(g, 1500, func() bool { return !own() })
			restFed(g, 3)
			took := g.drugs[id].LastDoseOf(c.k) != 0
			left := 2
			if took {
				left--
			}
			if took != c.want || inPlay(g, c.k) != left {
				t.Errorf("%s, from pack %v, gift %v: taken %v, %d of 2 left", c.name, fromPack, c.gift, took, inPlay(g, c.k))
			}
			if sev := drugBody(t, g, id).Overdose(); !c.want && sev >= body.OverdoseMajorAt {
				t.Errorf("%s, from pack %v: overdose %d", c.name, fromPack, sev)
			}
			if fromPack && !(doseHabits{g}).PackHas(id, c.k) {
				t.Errorf("%s: the rest is not back in the pack", c.name)
			}
			g.stacks.All(func(sid entity.EntityID, st item.Stack) {
				if j, _ := g.jobs.Get(st.Carrier); st.Kind == c.k && (fromPack || st.Carrier != 0 && j.Carry != sid) {
					t.Errorf("%s, from pack %v: stack %d is loose or held by one that knows nothing of it", c.name, fromPack, sid)
				}
			})
		}
	}
}

// TestOnlyNoDrugsStopsDoses is what the overdose alert tells the player: No
// drugs stops a dose on its way, a craving and prophyl; no other policy does.
func TestOnlyNoDrugsStopsDoses(t *testing.T) {
	t.Parallel()
	for _, p := range []drug.Preset{drug.NoDrugs, drug.SocialDrinking, drug.MoodLift} {
		for _, k := range []item.Kind{item.SparkTablet, item.ProphylTablet} {
			for _, underWay := range []bool{false, true} {
				g, id := drugColony(t)
				doseOf(g).SetPolicy(id, uint8(drug.Unrestricted))
				if k == item.SparkTablet {
					drugAddictOnce(g, id, k)
				}
				stack(t, g, k, 1, 9, 2)
				ingesting := func() bool {
					g.joy[id] = 9000 // not for fun
					j, _ := g.jobs.Get(id)
					return j.Kind == job.Ingest && j.Active()
				}
				if underWay && !restFedUntil(g, 3000, ingesting) {
					t.Fatalf("setup: no %s on its way", k)
				}
				doseOf(g).SetPolicy(id, uint8(p))
				if took := restFedUntil(g, 3000, func() bool { ingesting(); return inPlay(g, k) == 0 }); took != (p != drug.NoDrugs) {
					t.Errorf("%s, %s, under way %v: taken %v", p.Label(), k, underWay, took)
				}
			}
		}
	}
}

// TestTonicRaisesNobodyWithoutSpine: a colonist down with no spine stays down
// when it is given a battle tonic, and one that loses its spine on a high falls.
func TestTonicRaisesNobodyWithoutSpine(t *testing.T) {
	t.Parallel()
	for _, tonicFirst := range []bool{false, true} {
		g, id := drugColony(t)
		b := drugBody(t, g, id)
		dose := func() {
			doseOf(g).Ingest(id, item.BattleTonic)
			b.RemoveCond(body.CondOverdose)
			if _, on := b.Cond(body.CondBattleTonicHigh); !on {
				t.Fatal("setup: no high")
			}
		}
		if tonicFirst {
			dose()
		}
		b.Missing |= 1 << body.Spine
		v, _ := g.vital.Get(id)
		g.bodyChanged(id, b, &v)
		g.updateDowned(id, b, &v)
		if !tonicFirst {
			dose()
		}
		drugStepFed(g, id, clock.TicksPerHour)
		if v, _ := g.vital.Get(id); v.Status != health.Downed || b.Capacity(body.Moving) != 0 {
			t.Errorf("tonic first %v: %v, moving %d", tonicFirst, v.Status, b.Capacity(body.Moving))
		}
	}
}

// drugAddictOnce hooks id on k with its need nearly gone.
func drugAddictOnce(g *Game, id entity.EntityID, k item.Kind) {
	s := doseOf(g).State(id)
	s.Addictions = []drug.Addiction{{Drug: k, Severity: 500, Need: 100, Seeking: true, CleanSince: 1}}
}

// TestHardDrugsLeftAloneUntilClear: bored colonists with every drug at hand on
// the unrestricted policy never take a dose of their own accord that brings
// their overdose to the major stage. A dose that is a major overdose by itself
// (850 and up, by chance) is taken out of the blood the tick it comes, so the
// outcome does not hang on the seed.
func TestHardDrugsLeftAloneUntilClear(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 1, Width: 16, Height: 8})
	scheduleAll(g, schedule.Recreation)
	for x := 2; x <= 7; x++ {
		if _, err := g.SpawnNamedPawn(x, 5, "Bo"); err != nil {
			t.Fatal(err)
		}
	}
	for i, k := range append([]item.Kind{item.SparkTablet, item.ProphylTablet, item.AshleafTea, item.Beer}, hardDrugs...) {
		stack(t, g, k, 200, 3+i, 2)
	}
	for _, p := range g.pawnIDs {
		doseOf(g).SetPolicy(p, uint8(drug.Unrestricted))
	}
	seen := map[entity.EntityID]uint64{}
	for i := range 2 * clock.TicksPerDay {
		if i%100 == 0 {
			for _, p := range g.pawnIDs {
				g.joy[p] = 1000
				g.SetNeeds(p, needs.Full, needs.Full)
			}
		}
		g.Step(1)
		for _, p := range g.pawnIDs {
			last := uint64(0)
			for _, tick := range g.drugs[p].LastDose {
				last = max(last, tick)
			}
			if last == seen[p] {
				continue
			}
			seen[p] = last
			b := drugBody(t, g, p)
			if sev := b.Overdose(); sev >= 850 {
				b.RemoveCond(body.CondOverdose)
				v, _ := g.vital.Get(p)
				g.bodyChanged(p, b, &v)
				g.updateDowned(p, b, &v)
			} else if sev >= body.OverdoseMajorAt {
				t.Fatalf("tick %d: overdose %d after a dose of its own accord", i, sev)
			}
		}
	}
	for _, p := range g.pawnIDs {
		if !g.drugs[p].TookHard(uint64(g.clock.Now())) {
			t.Errorf("fixture: %d took no hard drug in two days", p)
		}
	}
}

// TestSparkWaitsByTheBlood: who has ever taken a hard drug leaves spark alone
// by the overdose in its blood, not by the time since: a stasis casket stops
// only the first. Who never did takes it as before.
func TestSparkWaitsByTheBlood(t *testing.T) {
	t.Parallel()
	const now = 10 * clock.TicksPerDay
	for _, c := range []struct {
		name string
		hard uint64 // tick of the last hard dose (0: never)
		sev  int32
		want bool
	}{
		{"never one", 0, 345, true},
		{"just now", now - 100, 345, false},
		{"days ago, out of stasis", now - 3*clock.TicksPerDay, 345, false},
		{"days ago, blood clear enough", now - 3*clock.TicksPerDay, 100, true},
	} {
		g, id := drugColony(t)
		g.clock.Advance(now)
		stack(t, g, item.SparkTablet, 5, 3, 2)
		doseOf(g).SetPolicy(id, uint8(drug.Unrestricted))
		g.drugs[id].LastDose = []uint64{0, 0, 0, 0, 0, c.hard}
		drugBody(t, g, id).AddOverdose(c.sev, now)
		took := false
		for range 8 { // one look in eight, all at this severity
			took = took || doseOf(g).Assign(id)
			g.clock.Advance(idleRecheck)
		}
		if took != c.want {
			t.Errorf("%s: spark on top of %d: %v, want %v", c.name, c.sev, took, c.want)
		}
	}
}

// TestHardDrugsOutOfReachChangeNothing: a colony on the unrestricted policy
// with the older drugs runs bit for bit as one that could never take a
// craftable hard one, where it has none and where it has some that nobody may
// or can get to. No other policy allows them at all.
func TestHardDrugsOutOfReachChangeNothing(t *testing.T) {
	t.Parallel()
	for _, where := range []string{"none", "outside the area", "walled in"} {
		t.Run(where, func(t *testing.T) {
			t.Parallel()
			g, h := olderDrugColony(t, where), olderDrugColony(t, where)
			for hour := range 24 {
				for _, c := range []*Game{g, h} {
					for i, id := range c.pawnIDs {
						c.SetNeeds(id, needs.Full, needs.Full)
						if i < 2 { // two are ever bored
							c.joy[id] = min(c.joy[id], 2000)
						}
					}
				}
				g.Step(clock.TicksPerHour)
				maskHard(h, true)
				h.Step(clock.TicksPerHour)
				maskHard(h, false)
				if g.StateHash() != h.StateHash() {
					t.Fatalf("hour %d: a drug nobody could take changed the colony", hour)
				}
			}
			if where != "none" && inPlay(g, item.AshFlake) != 5 {
				t.Fatal("fixture: the flake was within reach")
			}
			doses := 0
			for _, s := range g.drugs {
				for _, last := range s.LastDose {
					doses += int(min(last, 1))
				}
			}
			if doses < 6 {
				t.Fatalf("fixture: only %d drugs taken by anyone", doses)
			}
		})
	}
}

// putFlake lays n doses of ash flake in the corner of a drugColony map: outside
// the area every colonist is held to, or walled in; else none.
func putFlake(t *testing.T, g *Game, where string, n int) {
	t.Helper()
	switch where {
	case "outside the area":
		g.Enqueue(command.Command{Kind: command.CreateArea})
		g.Enqueue(command.Command{Kind: command.PaintArea, Index: 1, X: 0, Y: 0, X2: 11, Y2: 7, Enabled: true})
		for _, id := range g.pawnIDs {
			g.Enqueue(command.Command{Kind: command.AssignArea, Pawn: uint64(id), Index: 1})
		}
		g.ApplyPending()
	case "walled in":
		wallRing(t, g, 12, 0, 14, 2)
	default:
		return
	}
	if n > 0 {
		stack(t, g, item.AshFlake, n, 13, 1)
	}
}

// olderDrugColony is four colonists on the unrestricted policy, two hurt,
// beside a few of each older drug, and ash flake where putFlake lays it.
func olderDrugColony(t *testing.T, where string) *Game {
	t.Helper()
	g, _ := drugColony(t)
	for x := 3; x <= 5; x++ {
		if _, err := g.SpawnNamedPawn(x, 5, "Bo"); err != nil {
			t.Fatal(err)
		}
	}
	for i, k := range []item.Kind{item.Beer, item.AshleafTea, item.SparkTablet, item.NumbrootTincture, item.ProphylTablet} {
		stack(t, g, k, 6, 3+i, 2)
	}
	for i, id := range g.pawnIDs {
		doseOf(g).State(id).Policy = drug.Unrestricted
		if i%2 == 1 {
			drugPain(g, id, 40)
		}
	}
	putFlake(t, g, where, 5)
	return g
}

// maskHard makes the craftable hard drugs (on) untakeable for every colonist
// of g, by a last dose that never lies back far enough, and takes that away
// again without a trace (off).
func maskHard(g *Game, on bool) {
	const never = uint64(1) << 62
	for _, s := range g.drugs {
		if on {
			s.LastDose = append(append([]uint64(nil), s.LastDose...), make([]uint64, 8-len(s.LastDose))...)
			s.LastDose[5], s.LastDose[6], s.LastDose[7] = never, never, never
			continue
		}
		n := 5
		for n > 0 && s.LastDose[n-1] == 0 {
			n--
		}
		if s.LastDose = s.LastDose[:n:n]; n == 0 {
			s.LastDose = nil
		}
	}
}

// TestHardLookDoesNotDelayMedicine: a hurt and ever bored colonist takes as
// much numbroot and tea in a day, and at the same ticks, whether or not there
// is ash flake that it may not or cannot get to.
func TestHardLookDoesNotDelayMedicine(t *testing.T) {
	t.Parallel()
	for _, where := range []string{"outside the area", "walled in"} {
		var took [2][4]uint64
		for flake := range 2 {
			g, id := drugColony(t)
			doseOf(g).SetPolicy(id, uint8(drug.Unrestricted))
			putFlake(t, g, where, flake)
			stack(t, g, item.NumbrootTincture, 9, 9, 2)
			stack(t, g, item.AshleafTea, 9, 8, 2)
			drugStepFed(g, id, 3*clock.TicksPerHour)
			drugPain(g, id, 40)
			for range 24 {
				g.joy[id] = min(g.joy[id], 1000)
				drugStepFed(g, id, clock.TicksPerHour)
			}
			s := g.drugs[id]
			took[flake] = [4]uint64{uint64(9 - inPlay(g, item.NumbrootTincture)), s.LastDoseOf(item.NumbrootTincture),
				uint64(9 - inPlay(g, item.AshleafTea)), s.LastDoseOf(item.AshleafTea)}
		}
		if took[0][0] == 0 || took[0][2] == 0 || took[1] != took[0] {
			t.Errorf("numbroot and tea, doses and last tick: %d, and with flake %s %d", took[0], where, took[1])
		}
	}
}

// TestLeavingTakesOneDrugHour: a colonist that leaves the map between the needs
// and the world phase of the tick its drug hour is due has one hour, not two.
func TestLeavingTakesOneDrugHour(t *testing.T) {
	t.Parallel()
	for _, at := range []where{whereCaravan, whereOffMap} {
		g := worldGame(t)
		id := g.pawnIDs[0]
		g.ensurePerson(id)
		s := doseOf(g).State(id)
		s.Addictions = []drug.Addiction{{Drug: item.AshFlake, Severity: 500, Need: 1000}}
		for (uint64(g.clock.Now())+uint64(id)*37)%clock.TicksPerHour != 0 {
			g.clock.Advance(1)
		}
		runPhase(g, PhaseNeeds)
		once := s.Addictions[0].Need
		if !g.stashPawn(id, 1) {
			t.Fatal("stash failed")
		}
		g.setWhere(id, at)
		runPhase(g, PhaseWorld)
		if s.Addictions[0].Need != once || once >= 1000 {
			t.Errorf("need %d after the needs phase, %d after the world phase", once, s.Addictions[0].Need)
		}
		g.clock.Advance(int(clock.TicksPerHour))
		runPhase(g, PhaseWorld)
		if s.Addictions[0].Need >= once {
			t.Error("the next hour is the world phase's")
		}
	}
}

// TestLeftThePlanetNoDrugHour: who left on the ship is nobody's any more.
func TestLeftThePlanetNoDrugHour(t *testing.T) {
	t.Parallel()
	g, id := freshWorldPawn(t)
	g.setWhere(id, whereEscaped)
	s := doseOf(g).State(id)
	s.Addictions = []drug.Addiction{{Drug: item.AshFlake, Severity: 500, Need: 1000}}
	g.Step(2 * clock.TicksPerHour)
	if s.Addictions[0].Need != 1000 {
		t.Fatalf("need %d", s.Addictions[0].Need)
	}
}

// TestSecondCravingWhenFirstIsMissing: with two addictions craving at once, a
// drug that is not there does not keep the colonist from the other one; where
// neither is there it waits before it looks again.
func TestSecondCravingWhenFirstIsMissing(t *testing.T) {
	t.Parallel()
	g, id := drugColony(t)
	s := doseOf(g).State(id)
	s.Addictions = []drug.Addiction{{Drug: item.AshFlake, Severity: 500, Need: 100, Seeking: true},
		{Drug: item.BattleTonic, Severity: 500, Need: 100, Seeking: true}}
	if !slices.Equal(doseOf(g).Allowed(id), []item.Kind{item.AshFlake, item.Silverdust, item.BattleTonic}) {
		t.Fatalf("allowed %v", doseOf(g).Allowed(id))
	}
	drugStepFed(g, id, 1000)
	if s.Retry <= uint64(g.clock.Now()) {
		t.Fatal("nothing to be had: it should wait before it looks again")
	}
	s.Retry = 0
	stack(t, g, item.BattleTonic, 2, 9, 2)
	drugStepFed(g, id, 1000)
	if n := inPlay(g, item.BattleTonic); n != 1 || s.Addictions[1].Seeking || !s.Addictions[0].Seeking {
		t.Fatalf("tonic %d, addictions %+v", n, s.Addictions)
	}
}

// TestDrugsWearOffOnTheRoad: a caravan member's overdose, high and addiction
// run their hours as at home, without a splash on the home map.
func TestDrugsWearOffOnTheRoad(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	away := g.pawnIDs[0]
	formCaravan(t, g, nearDest(t, g), away)
	s := doseOf(g).State(away)
	doseOf(g).Ingest(away, item.BattleTonic)
	s.Addictions = []drug.Addiction{{Drug: item.AshFlake, Severity: 500, Need: 1000}}
	b := g.bodies[away]
	b.RemoveCond(body.CondOverdose)
	b.AddOverdose(700, uint64(g.clock.Now()))
	dirt := slices.Clone(g.filth.cells)
	road := func(hours int) {
		for range hours * clock.TicksPerHour {
			g.clock.Advance(1)
			worldpawn.Step(offMapPawns{agingHost{g}}, &g.worldSt.worldPawnMothballed, uint64(g.clock.Now()))
		}
	}
	road(12)
	if sev := b.Overdose(); sev < 195 || sev > 245 {
		t.Fatalf("overdose %d after 12 h, want about 200", sev)
	}
	if n := s.Addictions[0].Need; n != 750 || s.HighOn(item.BattleTonic) == 0 {
		t.Fatalf("need %d, high %d after 12 h", n, s.HighOn(item.BattleTonic))
	}
	road(6)
	if body.DrugAffected(b) || s.HighOn(item.BattleTonic) != 0 {
		t.Fatalf("after 18 h: %+v", b.Conds)
	}
	if !slices.Equal(dirt, g.filth.cells) {
		t.Fatal("the home map got dirty")
	}
	road(31)
	if _, on := b.Cond(body.CondRefinedLeafWithdrawal); !on {
		t.Fatalf("no withdrawal after two days: %+v, %+v", s.Addictions, b.Conds)
	}
}

// TestDrugsWearOffInMothballs: a mothballed pawn's addiction runs on, and its
// withdrawal takes it off the slow cadence.
func TestDrugsWearOffInMothballs(t *testing.T) {
	t.Parallel()
	g, id := freshWorldPawn(t)
	g.Step(15001) // includes the boundary at tick 15000
	if !g.worldSt.worldPawnMothballed[id] {
		t.Fatal("not mothballed")
	}
	s := doseOf(g).State(id)
	s.Addictions = []drug.Addiction{{Drug: item.AshFlake, Severity: 500, Need: 100}}
	s.Tolerance = []int32{0, 0, 300}
	for range 12 * clock.TicksPerHour { // to the boundary at tick 45000
		g.clock.Advance(1)
		worldpawn.Step(offMapPawns{agingHost{g}}, &g.worldSt.worldPawnMothballed, uint64(g.clock.Now()))
	}
	if s.Addictions[0].Need != 0 || s.ToleranceOf(item.SparkTablet) >= 300 {
		t.Fatalf("addiction %+v, tolerance %v after 12 h", s.Addictions, s.Tolerance)
	}
	if _, on := g.bodies[id].Cond(body.CondRefinedLeafWithdrawal); !on || g.worldSt.worldPawnMothballed[id] {
		t.Fatalf("withdrawal %v, mothballed %v", on, g.worldSt.worldPawnMothballed[id])
	}
}

// TestHardDrugSaveRoundTrip: highs, addictions and withdrawals survive a save
// with their effects, and the loaded game runs on alike.
func TestHardDrugSaveRoundTrip(t *testing.T) {
	t.Parallel()
	g, id := drugColony(t)
	for _, k := range hardDrugs {
		doseOf(g).State(id).Ingest(k, func(int) int { return 0 }, uint64(g.clock.Now()))
	}
	doseOf(g).Ingest(id, item.BattleTonic)
	g.drugs[id].Addictions[0].Need = 30
	drugStepFed(g, id, 3*clock.TicksPerHour)
	if !hasDrugThought(g, id, mood.RefinedLeafWithdrawal) || len(g.bodies[id].Conds) < 4 {
		t.Fatalf("fixture: thoughts %+v, conditions %+v", g.thoughts(id), g.bodies[id].Conds)
	}
	h := saveLoad(t, g)
	if !reflect.DeepEqual(g.exportDrugs(), h.exportDrugs()) || !reflect.DeepEqual(g.bodies[id].Conds, h.bodies[id].Conds) {
		t.Fatalf("differ after load\n%+v\n%+v", g.drugs[id], h.drugs[id])
	}
	for i := range 6 {
		drugStepFed(g, id, 4*clock.TicksPerHour)
		drugStepFed(h, id, 4*clock.TicksPerHour)
		if g.StateHash() != h.StateHash() {
			t.Fatalf("step %d: the loaded game diverged", i)
		}
	}
}

// TestHardDrugDeterminism: two runs from one seed agree.
func TestHardDrugDeterminism(t *testing.T) {
	t.Parallel()
	run := func() uint64 {
		g, id := drugColony(t)
		doseOf(g).SetPolicy(id, uint8(drug.Unrestricted))
		for i, k := range hardDrugs {
			stack(t, g, k, 4, 6+i, 2)
		}
		for range 30 {
			g.joy[id] = 1000
			drugStepFed(g, id, 2*clock.TicksPerHour)
		}
		if s := g.drugs[id]; s == nil || len(s.LastDose) < 6 {
			t.Fatalf("no hard drug taken: %+v", s)
		}
		return g.StateHash()
	}
	if a, b := run(), run(); a != b {
		t.Fatalf("hashes %x != %x", a, b)
	}
}

// TestSaveBeforeHardDrugsLoads: both a v22 save (before carcass/growth and
// hard drugs) and a v23 save (growth/carcass, before hard drugs) load with
// five-long drug lists intact; the new drugs read as never taken, the older
// ones wear off by their own rules, and v23 carcass and growth fields survive.
func TestSaveBeforeHardDrugsLoads(t *testing.T) {
	t.Parallel()
	for _, ver := range []int{22, 23} {
		t.Run(fmt.Sprintf("v%d", ver), func(t *testing.T) {
			t.Parallel()
			g, id := drugColony(t)
			old := drug.State{Policy: drug.Unrestricted, Tolerance: []int32{100, 300, 400, 0, 0}, LastDose: []uint64{5, 6, 7, 8, 9},
				Highs:      []drug.High{{Drug: item.SparkTablet, Severity: 1000, Until: 5000}},
				Addictions: []drug.Addiction{{Drug: item.SparkTablet, Severity: 1000, Need: 600, CleanSince: 7}}}
			g.drugs = map[entity.EntityID]*drug.State{id: &old}
			corpse := g.dropCorpseAs(animal.Cow, 4, 4, false, false, 750)
			cst, _ := g.stacks.Get(corpse)
			if ver == 23 {
				cst.Eaten = 860
				g.putStack(corpse, cst)
			}
			calf, err := g.SpawnAnimal("cow", 5, 4)
			if err != nil {
				t.Fatal(err)
			}
			a := animalOf(g, calf)
			a.Born = uint64(g.Tick())
			if ver == 23 {
				a.GrowthLost = 1200
			}
			g.animals.Set(calf, a)
			h := loadAsVersion(t, g, ver)
			s := h.drugs[id]
			if !reflect.DeepEqual(*s, old) {
				t.Fatalf("v%d loaded %+v, saved %+v", ver, *s, old)
			}
			if got, ok := h.stacks.Get(corpse); !ok || got.Carcass != cst.Carcass {
				t.Fatalf("v%d carcass %+v, want %+v", ver, got.Carcass, cst.Carcass)
			}
			if got := animalOf(h, calf); got.GrowthLost != a.GrowthLost {
				t.Fatalf("v%d animal GrowthLost %d, want %d", ver, got.GrowthLost, a.GrowthLost)
			}
			for _, k := range hardDrugs {
				if s.ToleranceOf(k) != 0 || s.LastDoseOf(k) != 0 || s.Addicted(k) || s.HighOn(k) != 0 {
					t.Fatalf("%s already known to %+v", k, s)
				}
			}
			s.Tick(1, 2500)
			if a := s.Addictions[0]; a.Severity != 1000 || a.Need != 579 || s.ToleranceOf(item.SparkTablet) != 390 || s.Highs[0].Severity != 1000 {
				t.Fatalf("an older drug's hour changed: %+v", s)
			}
			doseOf(h).Ingest(id, item.BattleTonic)
			if s.LastDoseOf(item.BattleTonic) == 0 || s.LastDoseOf(item.ProphylTablet) != 9 {
				t.Fatalf("last doses %v", s.LastDose)
			}
			if v, _ := h.vital.Get(id); v.Status == health.Dead {
				t.Fatal("dead")
			}
		})
	}
}
