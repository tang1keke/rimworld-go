// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"rimworld-go/api/internal/careread"
	"rimworld-go/api/internal/combatread"
	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/rosterread"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/sociallog"
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/animal/training"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/caravan"
	"rimworld-go/pkg/behavior"
)

// orderHost is a minimal S1Host backed by watch.World for testing behaviorJobSource.
type orderHost struct {
	w *watch.World
}

func (h *orderHost) Command(game.MapID, command.Command) bool                  { return false }
func (h *orderHost) Due([]game.S1Due)                                          { h.w.BeginCommands() }
func (h *orderHost) Done()                                                     { h.w.EndCommands() }
func (h *orderHost) Ordered(id entity.EntityID, why string)                    { h.w.Ordered(id, why) }
func (h *orderHost) Fact(game.S1Fact)                                          {}
func (h *orderHost) EndTick(uint64)                                            { h.w.PruneQueuedOrders() }
func (h *orderHost) Fatal(entity.EntityID, health.Cause, entity.EntityID) bool { return false }
func (h *orderHost) QueuedOrder(id entity.EntityID) bool                       { return h.w.QueuedOrder(id) }

func TestBehaviorJobSource(t *testing.T) {
	c := openGrass(t, 32, 24)
	game.UseS1Host(c.g, &orderHost{w: watch.Of(c.g)})
	ada := c.pawn(4, 10)

	if got := behaviorJobSource(c.g, ada, job.Record{}); got != "" {
		t.Fatalf("idle job source = %q, want empty", got)
	}
	if got := behaviorJobSource(c.g, ada, job.Record{Kind: job.Move, State: job.Do, Forced: false}); got != "ai" {
		t.Fatalf("ai job source = %q, want ai", got)
	}

	// Order given now -> forced.
	c.g.Enqueue(command.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 8, Y: 10})
	c.g.Step(1)
	j, _ := game.S1MapJobs(c.m).Get(ada)
	if got := behaviorJobSource(c.g, ada, j); got != "forced" {
		t.Fatalf("order given now = %q, want forced", got)
	}

	// One queued behind it -> current stays forced.
	c.g.Enqueue(command.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 18, Y: 10, Queue: true})
	c.g.Step(1)
	j, _ = game.S1MapJobs(c.m).Get(ada)
	if got := behaviorJobSource(c.g, ada, j); got != "forced" {
		t.Fatalf("while second waits = %q, want forced", got)
	}

	// Second order starts from queue -> queued.
	stepUntil(t, c.g, 800, "second queued order", func() bool {
		j, _ := game.S1MapJobs(c.m).Get(ada)
		return j.Kind == job.Move && j.Active() && j.TX == 18 && j.TY == 10
	})
	j, _ = game.S1MapJobs(c.m).Get(ada)
	if got := behaviorJobSource(c.g, ada, j); got != "queued" {
		t.Fatalf("second order started = %q, want queued", got)
	}

	// After save/load -> forced (queued mark is not saved).
	var buf bytes.Buffer
	if err := c.g.Save(&buf, "test"); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := game.Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	game.UseS1Host(loaded, &orderHost{w: watch.Of(loaded)})
	jl, _ := game.S1MapJobs(game.S1CurrentMap(loaded)).Get(ada)
	if got := behaviorJobSource(loaded, ada, jl); got != "forced" {
		t.Fatalf("after load = %q, want forced", got)
	}

	// New plain order over a queued one -> forced.
	c.g.Enqueue(command.Command{Kind: command.MovePawn, Pawn: uint64(ada), X: 4, Y: 14})
	c.g.Step(1)
	j, _ = game.S1MapJobs(c.m).Get(ada)
	if got := behaviorJobSource(c.g, ada, j); got != "forced" {
		t.Fatalf("new order over queued = %q, want forced", got)
	}
}

func TestRosterSocialEventsAndLastEvent(t *testing.T) {
	c := openGrass(t, 24, 20)
	a := c.pawn(10, 10)
	b := c.pawn(11, 10)

	h := rosterSocial{c.g}
	if evs := h.Events(a); len(evs) != 0 {
		t.Fatalf("fresh colony events = %+v, want empty", evs)
	}
	if _, ok := h.LastEvent(a); ok {
		t.Fatal("fresh colony reported a LastEvent")
	}

	// Let two adjacent colonists talk so the core writes socialState.logs.
	stepUntil(t, c.g, 2000, "social interaction", func() bool {
		return len(h.Events(a)) > 0
	})
	evs := h.Events(a)
	last, ok := h.LastEvent(a)
	if !ok {
		t.Fatal("LastEvent missing after social interaction")
	}
	if last != evs[len(evs)-1] {
		t.Fatalf("LastEvent %+v != last of Events %+v", last, evs[len(evs)-1])
	}
	if (last.A != a && last.B != a) || (last.A != b && last.B != b) {
		t.Fatalf("unexpected participants in %+v (want %d and %d)", last, a, b)
	}
	facts := rosterread.SocialFacts(h, a)
	if !facts.HasLast || len(facts.Interactions) != len(evs) {
		t.Fatalf("SocialFacts mismatch: hasLast=%v interactions=%d events=%d", facts.HasLast, len(facts.Interactions), len(evs))
	}
	if facts.Last.Kind == "" || facts.Last.Kind != coreview.SocialKindKey(uint8(last.Kind)) {
		t.Fatalf("SocialFacts last kind = %q, want %q", facts.Last.Kind, coreview.SocialKindKey(uint8(last.Kind)))
	}
	// Verify every core kind has a non-empty key and every topic index maps by name.
	for k := uint8(0); k < sociallog.Kinds; k++ {
		if key := coreview.SocialKindKey(k); key == "" || key != sociallog.Icon(k) {
			t.Fatalf("kind %d: key=%q icon=%q", k, key, sociallog.Icon(k))
		}
		for topic := uint8(0); int(topic) < sociallog.Topics(k); topic++ {
			if name := coreview.TopicName(k, topic); name == "" {
				t.Fatalf("kind %d topic %d: empty topic name", k, topic)
			}
		}
	}
}

func TestClinicSurgeries(t *testing.T) {
	c := openGrass(t, 24, 20)
	p := c.pawn(10, 10)
	if got := clinicSurgeries(c.g, p); len(got) != 0 {
		t.Fatalf("healthy pawn surgeries = %+v, want nil", got)
	}
	c.g.Injure(p, 1)
	b := game.S1Bodies(c.g)[p]
	if b == nil {
		t.Fatal("injured pawn has no body")
	}
	if !b.Develop(body.CondCarcinoma, body.Stomach, uint64(c.g.Tick())) {
		t.Fatal("could not develop carcinoma")
	}
	got := clinicSurgeries(c.g, p)
	want := careread.Carcinomas(b, game.S1AgingSalt(c.g, p), func(op body.Operation) string {
		reason, _ := game.S1OpBlocked(c.g, p, 0, game.S1ViewBody(c.g, p), op, false)
		return reason
	})
	if len(got) == 0 || !slices.Equal(got, want) {
		t.Fatalf("clinicSurgeries = %+v, want %+v", got, want)
	}
}

func TestAnimalObservationStatePreservesLegacySkills(t *testing.T) {
	c := openGrass(t, 24, 20)
	dog, err := c.g.SpawnAnimal("husky", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.S1MapAnimals(c.m)
	a, ok := reg.Get(dog)
	if !ok {
		t.Fatal("spawned husky missing")
	}
	a.Tame = true
	a.Trained = [training.LegacySkills]uint8{
		training.Obedience: 3,
		training.Guard:     2,
		training.Release:   1,
	}
	reg.Set(dog, a)
	// Enable Haul (4th skill) through the core command: stored outside animal.State.Trained.
	c.do(command.Command{Kind: command.SetTraining, Target: uint64(dog), Index: int(training.Haul), Enabled: true})

	obs := coreview.RegistryObservationState(reg, dog)
	if !obs.Present || !obs.Alive || !obs.Tame || obs.Species != animal.Husky {
		t.Fatalf("unexpected observation state: %+v", obs)
	}
	if len(obs.Trained) != training.LegacySkills {
		t.Fatalf("Trained width = %d, want %d", len(obs.Trained), training.LegacySkills)
	}
	want := [training.Haul]uint8{3, 2, 1}
	if obs.Trained != want {
		t.Fatalf("Trained = %v, want %v (Haul must not shift legacy skills)", obs.Trained, want)
	}
}

func TestNativeObservationCombatAnimalCandidatesAndPackAnimals(t *testing.T) {
	g := setupColony(t, true, 1)
	m := game.S1CurrentMap(g)
	calm, err := g.SpawnAnimal("deer", 12, 12)
	if err != nil {
		t.Fatal(err)
	}
	wolf, err := g.SpawnAnimal("timber_wolf", 14, 12)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := game.S1MapAnimals(m).Get(wolf)
	game.S1RageOf(g).Enrage(wolf, &w, 0, uint64(g.Tick()))
	game.S1MapAnimals(m).Set(wolf, w)

	if !g.FireIncident(incident.DefOf(incident.TraderCaravan).Key) {
		t.Fatal("TraderCaravan incident did not fire")
	}
	var packIDs []entity.EntityID
	if ws := game.S1WorldSt(g); ws != nil {
		for _, grp := range game.S1WorldStateVisitGroups(ws) {
			for _, mem := range grp.Members {
				if mem.Role == visit.RolePackAnimal && !mem.Departed {
					packIDs = append(packIDs, mem.ID)
				}
			}
		}
	}
	candidates := game.S1MapAnimalIDs(m)
	if !slices.Contains(candidates, calm) || !slices.Contains(candidates, wolf) {
		t.Fatalf("roster %v missing calm=%d or wolf=%d", candidates, calm, wolf)
	}
	for _, pid := range packIDs {
		if !slices.Contains(candidates, pid) {
			t.Fatalf("visitor pack animal %d missing from roster %v", pid, candidates)
		}
	}
	// Readers test every candidate with the core's foe question.
	threats := slices.Collect(NativeRead(g).IDs().ThreatAnimals())
	if !slices.Contains(threats, wolf) {
		t.Fatalf("enraged wolf %d missing from threats %v", wolf, threats)
	}
	if slices.Contains(threats, calm) {
		t.Fatalf("calm deer %d listed as threat %v", calm, threats)
	}
	for _, pid := range packIDs {
		if slices.Contains(threats, pid) {
			t.Fatalf("friendly visitor pack animal %d listed as threat %v", pid, threats)
		}
	}
}

func TestObservationTacticalAnimalView(t *testing.T) {
	c := openGrass(t, 24, 20)
	wolf, err := c.g.SpawnAnimal("timber_wolf", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := observationTacticalAnimalView(c.g, wolf, 1<<12); ok {
		t.Fatal("calm animal returned a tactical view")
	}
	reg := game.S1MapAnimals(c.m)
	a, _ := reg.Get(wolf)
	game.S1RageOf(c.g).Enrage(wolf, &a, 0, uint64(c.g.Tick()))
	a.Mode = animal.Attack
	reg.Set(wolf, a)

	av, ok := observationTacticalAnimalView(c.g, wolf, 1<<12)
	if !ok || !av.Hostile || av.Downed || av.Sleeping {
		t.Fatalf("standing enraged wolf view = %+v (ok=%v)", av, ok)
	}

	// Sleeping animal: lyingDown is true.
	a.Mode, a.Path, a.PathI = animal.Rest, nil, 0
	reg.Set(wolf, a)
	av, ok = observationTacticalAnimalView(c.g, wolf, 1<<12)
	if !ok || !av.Sleeping || av.Downed {
		t.Fatalf("sleeping enraged wolf view = %+v (ok=%v)", av, ok)
	}

	// Downed animal: both Downed and Sleeping (lyingDown) are true.
	a.Mode, a.Downed = animal.Attack, true
	reg.Set(wolf, a)
	av, ok = observationTacticalAnimalView(c.g, wolf, 1<<12)
	if !ok || !av.Downed || !av.Sleeping {
		t.Fatalf("downed enraged wolf view = %+v (ok=%v)", av, ok)
	}
}

func TestTacticalProbeHostPawns(t *testing.T) {
	c := openGrass(t, 24, 20)
	alive := c.pawn(8, 10)
	dead := c.pawn(10, 10)
	for range 60 {
		if v, _ := game.S1Vital(c.g).Get(dead); v.Status == health.Dead {
			break
		}
		c.g.Injure(dead, 10)
	}
	if v, _ := game.S1Vital(c.g).Get(dead); v.Status != health.Dead {
		t.Fatalf("dead pawn status = %v", v.Status)
	}

	host := tacticalAccessSourceHost(c.g)
	pawns := host.Pawns()
	if len(pawns) != 2 {
		t.Fatalf("Pawns() len = %d, want 2", len(pawns))
	}
	var probe behavior.TacticalProbe
	readBehaviorConstructionRooms(c.g, func() {
		probe = combatread.Probe(game.S1MapId(c.m), uint64(c.g.Tick()), c.g.Width(), c.g.Height(), 0, true, host)
	})
	if len(probe.Pawns) != 1 || probe.Pawns[0].Pawn != uint64(alive) || probe.Pawns[0].X != 8 || probe.Pawns[0].Y != 10 {
		t.Fatalf("Probe pawns = %+v, want only alive pawn %d at (8,10)", probe.Pawns, alive)
	}
}

func TestNativeReadItemTotalsNeedsVetAndPens(t *testing.T) {
	c := openGrass(t, 28, 22)
	carrier := c.pawn(4, 4)

	// 1. itemTotals sums host-owned counters across categories.
	var totals itemTotals
	totals.Add(item.Stack{Kind: item.Meal, Qty: 2})
	totals.Add(item.Stack{Kind: item.Hay, Qty: 5})
	totals.Add(item.Stack{Kind: item.Meal, Qty: 3, Forbidden: true})
	totals.Add(item.Stack{Kind: item.Meal, Qty: 4, Carrier: carrier})
	totals.Add(item.Stack{Kind: item.Wood, Qty: 10})
	totals.Add(item.Stack{Kind: item.Stone, Qty: 7})
	totals.Add(item.Stack{Kind: item.Steel, Qty: 6})
	totals.Add(item.Stack{Kind: item.Silver, Qty: 9})
	totals.Add(item.Stack{Kind: item.Gold, Qty: 3})
	if totals.Food != 10 || totals.Nutrition != 2*item.Meal.Nutrition() ||
		totals.Wood != 10 || totals.Stone != 7 || totals.Steel != 6 || totals.Silver != 9 || totals.Gold != 3 {
		t.Fatalf("itemTotals = %+v", totals)
	}

	// 2. NativeRead.FoodNutrition counts only visible, loose, allowed edible food.
	c.stack(item.Meal, 2, 6, 4, nil)
	c.stack(item.Meal, 3, 7, 4, func(st *item.Stack) { st.Forbidden = true })
	c.stack(item.Hay, 10, 8, 4, nil)
	c.stack(item.Meal, 4, 9, 4, func(st *item.Stack) { st.Carrier = carrier })
	nr := NativeRead(c.g)
	if got, want := nr.FoodNutrition(), 2*item.Meal.Nutrition(); got != want {
		t.Fatalf("FoodNutrition = %d, want %d", got, want)
	}

	// 3. WorkAnimals uses core needsVet (tame wounded only; wild wounded excluded).
	tameCow, err := c.g.SpawnAnimal("cow", 6, 8)
	if err != nil {
		t.Fatal(err)
	}
	wildCow, err := c.g.SpawnAnimal("cow", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	reg := game.S1MapAnimals(c.m)
	ta, _ := reg.Get(tameCow)
	ta.Tame, ta.Injury = true, 5
	reg.Set(tameCow, ta)
	wa, _ := reg.Get(wildCow)
	wa.Tame, wa.Injury = false, 5
	reg.Set(wildCow, wa)
	var workIDs []entity.EntityID
	for _, av := range nr.Lists.WorkAnimals() {
		workIDs = append(workIDs, av.ID)
	}
	if !slices.Contains(workIDs, tameCow) || slices.Contains(workIDs, wildCow) {
		t.Fatalf("WorkAnimals = %v, want tame=%d and not wild=%d", workIDs, tameCow, wildCow)
	}

	// 4. Pens maps mapview.PenView to behavior.PenView inside S1ReadPens without mutating cold state.
	marker := c.fencePen(15, 11, 17, 13)
	trough := c.build("feeding trough", "wood", 15, 12)
	beforeHash := c.g.StateHash()
	pens := nr.Pens()
	if c.g.StateHash() != beforeHash {
		t.Fatal("NativeRead.Pens mutated game state")
	}
	if len(pens) != 1 || pens[0].ID != marker || !pens[0].Enclosed || !slices.Contains(pens[0].Troughs, trough) {
		t.Fatalf("NativeRead.Pens = %+v, want enclosed marker=%d with trough=%d", pens, marker, trough)
	}
	obsPens := observationNativePens(c.g, c.m)
	if len(obsPens) != 1 || obsPens[0].Marker != uint64(marker) || !obsPens[0].Enclosed || !slices.Contains(obsPens[0].Troughs, uint64(trough)) {
		t.Fatalf("observationNativePens = %+v, want enclosed marker=%d with trough=%d", obsPens, marker, trough)
	}
	if c.g.StateHash() != beforeHash {
		t.Fatal("observationNativePens mutated game state")
	}
	// WorkEntities and WorkInputs exercise the nativeWorkEntities adapter and listers.
	if len(nr.WorkEntities.BehaviorReadBuildings()) == 0 {
		t.Fatal("WorkEntities.BehaviorReadBuildings returned no buildings")
	}
	if len(nr.WorkEntities.BehaviorReadAnimals()) < 2 {
		t.Fatal("WorkEntities.BehaviorReadAnimals missing spawned animals")
	}
	inputs := nr.WorkInputs()
	if len(inputs.Animals) == 0 {
		t.Fatal("WorkInputs returned no work animals")
	}
}

func TestLegacyDetachedWhereDroppedUsesPersonWhere(t *testing.T) {
	g := setupColony(t, true, 1)
	home := game.S1CurrentMap(g)
	pawns := game.S1MapPawnIDs(home)
	if len(pawns) < 2 {
		t.Fatalf("need at least 2 pawns, got %d", len(pawns))
	}
	stay, member := pawns[0], pawns[1]

	// On-map colonist: fillNativeFoodEaterPresence reads p.Where directly.
	var stayIn nativeFoodEaterInput
	fillNativeFoodEaterPresence(g, stay, &stayIn)
	if !stayIn.mapPresent || !stayIn.personPresent || whereKey(stayIn.personWhere) != "colony" {
		t.Fatalf("on-map food eater presence = %+v", stayIn)
	}

	// Send member off-map in a caravan.
	planet := game.S1WorldPlanet(g)
	homeTile := game.S1ColonyTile(g)
	tile := -1
	for _, nb := range planet.Neighbours(homeTile) {
		if int(nb) != homeTile && planet.Settlement[nb] < 0 && len(planet.Route(homeTile, int(nb))) == 2 {
			tile = int(nb)
			break
		}
	}
	if tile < 0 {
		t.Fatal("no passable neighbour tile")
	}
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprint(member), Count: tile})
	stepUntil(t, g, 12000, "caravan arrival", func() bool {
		if ws := game.S1WorldSt(g); ws != nil {
			for _, cv := range game.S1WorldStateCaravans(ws) {
				if slices.Contains(cv.C.Members, uint64(member)) && cv.C.State == caravan.Arrived {
					return true
				}
			}
		}
		return false
	})

	var offIn nativeFoodEaterInput
	fillNativeFoodEaterPresence(g, member, &offIn)
	if offIn.mapPresent || !offIn.personPresent || whereKey(offIn.personWhere) != "caravan" {
		t.Fatalf("off-map caravan food eater presence = %+v", offIn)
	}
	if !resourceSummaryOffMapColonist(g, member) {
		t.Fatal("resourceSummaryOffMapColonist = false for off-map caravan colonist, want true")
	}
}
