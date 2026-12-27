// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facts_test

import (
	"bytes"
	"slices"
	"testing"

	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/api/internal/facts"
	"rimworld-go/api/internal/live"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/trade"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/social"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/internal/domain/world/weather"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
)

// told is a game whose host keeps every fact.
type told struct {
	*testing.T
	facet.HomeReaches
	g     *game.Game
	hub   *facts.Hub
	facts []event.Event
}

// listen attaches a host that takes the kinds want names, nil for all.
func listen(t *testing.T, g *game.Game, want func(event.Kind) bool) *told {
	c := &told{T: t, HomeReaches: facet.HomeReaches{}, g: g}
	_, c.hub = live.Of(g)
	game.UseS1Host(g, c)
	if want == nil {
		want = func(event.Kind) bool { return true }
	}
	c.hub.Subscribe(want)
	return c
}

func (c *told) EndTick(tick uint64)                   { c.facts = append(c.facts, c.hub.EndTick(tick)...) }
func (c *told) Command(game.MapID, command.Command)   {}
func (c *told) Fact(f game.S1Fact)                    { c.hub.Fact(f) }
func (c *told) Working(id entity.EntityID, by string) { c.hub.Working(id, by) }
func (c *told) Fatal(entity.EntityID, health.Cause, entity.EntityID) bool {
	return false
}

// drain takes what happened since, without a tick.
func (c *told) drain() []event.Event {
	c.EndTick(uint64(c.g.Tick()))
	out := c.facts
	c.facts = nil
	return out
}

func only[T event.Event](all []event.Event) (out []T) {
	for _, e := range all {
		if v, ok := e.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

func (c *told) m() *game.S1MapState { return game.S1CurrentMap(c.g) }

func (c *told) pawn(x, y int, name string) entity.EntityID {
	c.Helper()
	id, err := c.g.SpawnNamedPawn(x, y, name)
	if err != nil {
		c.T.Fatal(err)
	}
	c.g.SetNeeds(id, needs.Full, needs.Full)
	return id
}

func (c *told) stack(k item.Kind, n, x, y int) entity.EntityID {
	c.Helper()
	id, err := c.g.SpawnStack(k, n, x, y)
	if err != nil {
		c.T.Fatal(err)
	}
	return id
}

func (c *told) do(cmd command.Command) {
	c.g.Enqueue(cmd)
	c.g.ApplyPending()
}

func flat(seed uint64, w, h int) *game.Game {
	g := game.New(game.Config{Seed: seed, Width: w, Height: h})
	g.ClearPlants(0, 0, w-1, h-1)
	return g
}

func TestFirstTickAndAnAddAndRemoveInOneTick(t *testing.T) {
	c := listen(t, flat(3, 24, 16), nil)
	stacks := game.S1MapStacks(c.m())
	id := c.stack(item.Wood, 4, 5, 5)
	st, _ := stacks.Get(id)
	st.Qty = 3
	stacks.Set(id, st)
	stacks.Delete(id)
	var kinds []event.Kind
	for i, e := range c.drain() {
		if m := e.Meta(); m.Tick != uint64(c.g.Tick()) || m.Sequence != uint64(i+1) {
			t.Fatalf("%s has tick %d and number %d", e.Kind(), m.Tick, m.Sequence)
		}
		if v, ok := e.(event.Thing); ok && v.ID == uint64(id) {
			kinds = append(kinds, v.Verb)
		}
	}
	if want := []event.Kind{event.KindItemAdded, event.KindItemChanged, event.KindItemRemoved}; !slices.Equal(kinds, want) {
		t.Fatalf("told %v, want %v", kinds, want)
	}
}

func hasNewStack(all []event.Event, id entity.EntityID, mapID uint32) bool {
	return slices.ContainsFunc(only[event.Thing](all), func(v event.Thing) bool {
		return v.Verb == event.KindItemAdded && v.ID == uint64(id) && v.Meta().Map == mapID
	})
}

func (c *told) spawnOn(mapID uint32, k item.Kind) entity.EntityID {
	c.Helper()
	was := c.m()
	game.S1SetMap(c.g, game.S1MapByID(c.g, mapID))
	defer game.S1SetMap(c.g, was)
	return c.stack(k, 2, 5, 5)
}

func TestReconnectAfterLoadUnsubscribeAndNewMaps(t *testing.T) {
	c := listen(t, flat(4, 24, 16), nil)
	site, ok := game.DevOpenMap(c.g, -1)
	if !ok {
		t.Fatal("no second map")
	}
	c.drain()
	first := c.spawnOn(uint32(site), item.Wood)
	if !hasNewStack(c.drain(), first, uint32(site)) {
		t.Fatal("the second map is not heard")
	}
	stale := c.spawnOn(uint32(site), item.Steel)
	c.hub.Subscribe(nil)
	unheard := c.stack(item.Steel, 1, 9, 9)
	if all := c.drain(); len(all) != 0 {
		t.Fatalf("facts for nobody: %v", all)
	}
	c.hub.Subscribe(func(event.Kind) bool { return true })
	fresh := c.stack(item.Steel, 1, 7, 7)
	if all := c.drain(); !hasNewStack(all, fresh, 0) || hasNewStack(all, stale, uint32(site)) || hasNewStack(all, unheard, 0) {
		t.Fatal("a new listener hears what was before it, or not what follows")
	}

	var buf bytes.Buffer
	if err := c.g.Save(&buf, "facts"); err != nil {
		t.Fatal(err)
	}
	g, _, err := game.Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	c = listen(t, g, nil)
	if all := c.drain(); len(all) != 0 {
		t.Fatalf("loading is no fact: %v", all)
	}
	if id := c.spawnOn(uint32(site), item.Steel); !hasNewStack(c.drain(), id, uint32(site)) {
		t.Fatal("a loaded map is not heard")
	}
}

func TestJobOutcomes(t *testing.T) {
	c := listen(t, flat(18, 24, 16), nil)
	id, jobs := c.pawn(5, 5, "Worker"), game.S1MapJobs(c.m())
	c.drain()
	r := job.Record{Kind: job.Mine, Target: 99, State: job.Do}
	jobs.Set(id, r)
	r.State = job.Complete
	jobs.Set(id, r)
	jobs.Set(id, r)
	jobs.Set(id, job.Record{})
	r = job.Record{Kind: job.Haul, Target: 100, State: job.Do}
	jobs.Set(id, r)
	r.State, r.Fail = job.Fail, job.Unreachable
	jobs.Set(id, r)
	jobs.Set(id, r)
	all := c.drain()
	done, failed := only[event.JobCompleted](all), only[event.JobFailed](all)
	if len(done) != 1 || done[0].Job != "mine" || done[0].TargetID != 99 {
		t.Fatalf("completed %+v", done)
	}
	if len(failed) != 1 || failed[0].Job != "haul" || failed[0].TargetID != 100 || failed[0].FailReason != job.Unreachable.String() {
		t.Fatalf("failed %+v", failed)
	}
	if done[0].Meta().Sequence >= failed[0].Meta().Sequence {
		t.Fatal("out of order")
	}
	started, ended := only[event.JobStarted](all), only[event.JobEnded](all)
	if len(started) != 2 || len(ended) != 2 || !ended[0].Idle || !ended[1].Idle {
		t.Fatalf("started %+v, ended %+v", started, ended)
	}
}

func TestDeathOnce(t *testing.T) {
	c := listen(t, flat(2, 24, 16), nil)
	id := c.pawn(5, 5, "Victim")
	c.drain()
	c.g.Injure(id, health.MaxHP)
	c.g.Injure(id, health.MaxHP)
	all := c.drain()
	died, hit := only[event.PawnDied](all), only[event.DamageResolved](all)
	if len(died) != 1 || died[0].PawnID != uint64(id) || died[0].Name != "Victim" || died[0].Cause != health.CauseInjury.String() {
		t.Fatalf("deaths %+v", died)
	}
	if len(hit) != 1 || !hit[0].Killed || hit[0].HealthLeft != 0 || hit[0].TargetKind != "pawn" || hit[0].Amount != health.MaxHP || hit[0].SourceID != 0 ||
		hit[0].Meta().Sequence <= died[0].Meta().Sequence {
		t.Fatalf("blow %+v, death %+v", hit, died)
	}
}

// The core settles a blow before it tells it, so the raider's part comes first.
func TestBlowOfARaider(t *testing.T) {
	c := listen(t, flat(42, 32, 20), nil)
	id := c.pawn(8, 10, "Ada")
	c.g.RaidArmed(item.Club)
	raider := game.S1MapRaiderIDs(c.m())[0]
	c.drain()
	c.hub.Fact(game.S1Fact{Kind: game.S1FactHarm, Actor: raider, Target: id, Name: "pawn", Count: 70, Left: 30, X: 8, Y: 10, Downed: true, Reason: "injury"})
	c.hub.Fact(game.S1Fact{Kind: game.S1FactHarm, Target: id, Name: "pawn", Count: 1, Left: 29, X: 8, Y: 10, Downed: true, Reason: "injury"})
	all := c.drain()
	down, hit := only[event.PawnDownedByRaid](all), only[event.DamageResolved](all)
	if len(down) != 1 || down[0].PawnID != uint64(id) || down[0].RaiderID != uint64(raider) || down[0].X != 8 || down[0].Y != 10 {
		t.Fatalf("downed by a raid: %+v", down)
	}
	if len(hit) != 2 || hit[0].SourceID != uint64(raider) || hit[0].HealthLeft != 30 || down[0].Meta().Sequence >= hit[0].Meta().Sequence {
		t.Fatalf("blows %+v", hit)
	}
}

func TestIncidentsBeginAndEnd(t *testing.T) {
	for key, until := range map[string]func(*game.S1MapState) uint64{
		"eclipse":         func(m *game.S1MapState) uint64 { return game.S1MapIncidents(m).EclipseUntil },
		"volcanic_winter": func(m *game.S1MapState) uint64 { return game.S1MapIncidents(m).ClimateUntil },
		"solar_flare":     game.S1MapFlareUntil,
	} {
		t.Run(key, func(t *testing.T) {
			c := listen(t, flat(19, 36, 24), nil)
			c.g.BuildNow("power conduit", "steel", "south", 5, 5)
			c.g.BuildNow("battery", "steel", "south", 5, 7)
			c.g.Step(1)
			c.facts = nil
			if !c.g.FireIncident(key) || c.g.FireIncident(key) {
				t.Fatal("it starts once")
			}
			end := until(c.m())
			c.g.Step(1)
			if end <= uint64(c.g.Tick()) {
				t.Fatalf("ends at %d", end)
			}
			game.S1Clock(c.g).Advance(int(end - uint64(c.g.Tick())))
			c.g.Step(3)
			var began, over int
			for _, v := range only[event.IncidentStarted](c.facts) {
				if v.ID == key && v.Outcome == "fired" {
					began++
				}
			}
			for _, v := range only[event.IncidentResolved](c.facts) {
				if v.ID == key {
					over++
					if v.Outcome != "expired" || v.Meta().Tick != end || v.Meta().Map != 0 {
						t.Fatalf("%+v, want it at %d", v, end)
					}
				}
			}
			if began != 1 || over != 1 {
				t.Fatalf("began %d times, over %d times", began, over)
			}
		})
	}
}

func TestCalendarBoundaries(t *testing.T) {
	g := game.New(game.Config{Seed: 21, Width: 24, Height: 16, Calendar: clock.CalendarPolicy{DaysPerQuadrum: 20}})
	c := listen(t, g, nil)
	dates := func(all []event.Event) (out []event.Kind) {
		for _, e := range all {
			switch e.Kind() {
			case event.KindNewDay, event.KindNewQuadrum, event.KindNewYear:
				out = append(out, e.Kind())
			}
		}
		return out
	}
	c.g.Step(1)
	if d := dates(c.facts); d != nil {
		t.Fatalf("a day began in its middle: %v", d)
	}
	jump := func(to uint64) {
		game.S1Clock(c.g).Advance(int(to - uint64(c.g.Tick())))
		c.facts = nil
		c.g.Step(1)
	}
	jump(20 * clock.TicksPerDay)
	if d := dates(c.facts); !slices.Equal(d, []event.Kind{event.KindNewDay, event.KindNewQuadrum}) {
		t.Fatalf("quadrum 1: %v", d)
	}
	jump(80 * clock.TicksPerDay)
	if d := dates(c.facts); !slices.Equal(d, []event.Kind{event.KindNewDay, event.KindNewQuadrum, event.KindNewYear}) {
		t.Fatalf("year 1: %v", d)
	}
	if y := only[event.NewYear](c.facts)[0]; y.Year != 1 || y.Day != 0 || y.Quadrum != 0 || y.Meta().Tick != 80*clock.TicksPerDay {
		t.Fatalf("%+v", y)
	}
}

// Every command that writes a zone, a mark or the research is followed by the
// facts of what it changed, and by no other.
func TestEveryWriteOfZonesMarksAndResearch(t *testing.T) {
	c := listen(t, flat(9, 60, 40), nil)
	c.pawn(14, 12, "P")
	wood := c.stack(item.Wood, 50, 16, 14)
	stacks := game.S1MapStacks(c.m())
	haul := func(on bool) {
		st, _ := stacks.Get(wood)
		st.Unclaimed, st.HaulMarked = true, on
		stacks.Set(wood, st)
	}
	if !c.g.BuildNow("campfire", "wood", "south", 20, 20) {
		t.Fatal("no campfire")
	}
	for i := range 60 * 3 {
		game.S1MapTerr(c.m()).Set(i%60, 25+i/60, terrain.Rock)
	}
	for _, s := range []string{"deer", "cow"} {
		if _, err := c.g.SpawnAnimal(s, 40, 10); err != nil {
			t.Fatal(err)
		}
	}
	for x := 30; x <= 34; x += 2 {
		if _, err := c.g.SpawnCrop("potato", x, 5, 100); err != nil {
			t.Fatal(err)
		}
	}
	c.g.ResetResearch()
	c.hub.Subscribe(func(event.Kind) bool { return true })
	box := func(k command.Kind, x, y, x2, y2 int) func() {
		return func() { c.do(command.Command{Kind: k, X: x, Y: y, X2: x2, Y2: y2}) }
	}
	zoneID := func(i int) uint64 { return uint64(game.S1MapZones(c.m()).Zones()[i].ID) }
	project := game.S1SkillStateContent(game.S1Sk(c.g)).Research.All()[0].Name
	w := c.now()
	wrote := 0
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"paint a stockpile", box(command.DesignateStockpile, 3, 3, 6, 5)},
		{"paint one beside it", box(command.DesignateStockpile, 7, 3, 8, 5)},
		{"paint a field", box(command.DesignateGrowZone, 20, 3, 24, 6)},
		{"rename a zone", func() { c.do(command.Command{Kind: command.RenameZone, Target: zoneID(0), Name: "Stores"}) }},
		{"stop sowing", func() { c.do(command.Command{Kind: command.SetZoneSow, Target: zoneID(1)}) }},
		{"grow a zone", func() { c.do(command.Command{Kind: command.ExpandZone, Target: zoneID(0), X: 3, Y: 6, X2: 8, Y2: 6}) }},
		{"cut a zone in two", func() {
			c.do(command.Command{Kind: command.RemoveZoneCells, Target: zoneID(0), X: 5, Y: 3, X2: 5, Y2: 6})
		}},
		{"cancel cells", box(command.DesignateCancel, 20, 3, 24, 4)},
		{"delete a zone", func() { c.do(command.Command{Kind: command.DeleteZone, Target: zoneID(0)}) }},
		{"mine", box(command.DesignateMine, 10, 25, 14, 26)},
		{"smooth", box(command.DesignateSmooth, 20, 26, 22, 27)},
		{"mine less", box(command.DesignateCancel, 10, 25, 11, 26)},
		{"hunt", box(command.DesignateHunt, 38, 8, 42, 12)},
		{"tame", box(command.DesignateTame, 38, 8, 42, 12)},
		{"haul", func() { haul(true) }},
		{"do not haul", func() { haul(false) }},
		{"haul again", func() { haul(true) }},
		{"harvest", box(command.DesignateHarvest, 0, 0, 59, 39)},
		{"cut plants", box(command.DesignateCut, 0, 0, 59, 39)},
		{"deconstruct", func() {
			c.do(command.Command{Kind: command.DesignateDeconstruct, Enabled: true, X: 20, Y: 20, X2: 20, Y2: 20})
		}},
		{"cancel everything", box(command.DesignateCancel, 0, 0, 59, 39)},
		{"light fires", func() {
			c.do(command.Command{Kind: command.DevStartFire, X: 30, Y: 30})
			c.do(command.Command{Kind: command.DevStartFire, X: 31, Y: 30})
		}},
		{"one project", func() { c.g.AddResearch(project, 1<<20) }},
		{"all projects", func() { c.g.CompleteResearch() }},
	} {
		zones := game.S1MapZones(c.m()).Zones()
		step.do()
		all := c.drain()
		c.apply(w, all)
		c.agree(w, step.name)
		changed := map[uint64]bool{}
		for _, z := range only[event.Zone](all) {
			changed[z.ZoneID] = true
		}
		for _, z := range game.S1MapZones(c.m()).Zones() {
			i := slices.IndexFunc(zones, func(old zone.Zone) bool { return old.ID == z.ID })
			if same := i >= 0 && zones[i] == z; same == changed[uint64(z.ID)] {
				t.Errorf("%s: zone %d is the same: %v, told: %v", step.name, z.ID, same, changed[uint64(z.ID)])
			}
		}
		if len(all) == 0 {
			t.Errorf("%s: nobody was told", step.name)
		}
		wrote += len(all)
	}
	if wrote < 40 {
		t.Fatalf("only %d facts", wrote)
	}
}

func TestTreatmentPlace(t *testing.T) {
	for _, place := range []string{"medical", "ordinary", "floor"} {
		t.Run(place, func(t *testing.T) {
			c := listen(t, flat(2, 20, 12), func(k event.Kind) bool { return k == event.KindPawnTreated })
			patient, doctor := c.pawn(14, 6, "Patient"), c.pawn(4, 6, "Doc")
			if place != "floor" && !c.g.BuildNow("bed", "wood", "south", 2, 2) {
				t.Fatal("no bed")
			}
			var bed game.BuildingView
			for _, b := range c.g.World().Buildings {
				bed = b
			}
			if place == "medical" {
				c.do(command.Command{Kind: command.SetBedMedical, Target: uint64(bed.ID), Enabled: true})
			}
			c.g.Injure(patient, health.DownedInjury+10)
			for i := 0; i < 400 && len(c.facts) == 0; i++ {
				c.g.Step(10)
				c.g.SetNeeds(doctor, needs.Full, needs.Full)
				c.g.SetNeeds(patient, needs.Full, needs.Full)
			}
			got := only[event.PawnTreated](c.facts)
			if len(got) != 1 || got[0].Meta().Tick == 0 {
				t.Fatalf("treated %+v", got)
			}
			f := got[0].Treatment
			if f.Patient != uint64(patient) || f.Doctor != uint64(doctor) {
				t.Fatalf("%+v", f)
			}
			if place == "medical" {
				if f.MedicalBed != uint64(bed.ID) || f.BedX != bed.X || f.BedY != bed.Y || !construction.Covers(construction.Bed, construction.South, bed.X, bed.Y, f.X, f.Y) {
					t.Fatalf("%+v, bed %d at %d,%d", f, bed.ID, bed.X, bed.Y)
				}
			} else if f.MedicalBed != 0 {
				t.Fatalf("no medical bed there: %+v", f)
			}
		})
	}
}

func TestConstructedAndRebuilt(t *testing.T) {
	c := listen(t, flat(9, 32, 24), nil)
	if !c.g.BuildNow("wall", "wood", "south", 9, 9) {
		t.Fatal("no wall")
	}
	all := c.drain()
	built := only[event.BuildingConstructed](all)
	if len(built) != 1 || built[0].BuildingKind != "wall" || built[0].Stuff != "wood" || built[0].X != 9 || built[0].Y != 9 {
		t.Fatalf("built %+v", built)
	}
	id := entity.EntityID(built[0].BuildingID)
	buildings, frames := game.S1MapBldgs(c.m()), game.S1MapFrames(c.m())
	b, _ := buildings.Get(id)
	b.Tint = 1
	buildings.Set(id, b)
	if again := only[event.BuildingConstructed](c.drain()); len(again) != 0 {
		t.Fatalf("built twice %+v", again)
	}
	fell := func(cause string) {
		c.hub.Fact(game.S1Fact{Kind: game.S1FactDestroyed, Target: id, X: 9, Y: 9, Reason: cause, Building: b})
		buildings.Delete(id)
	}
	lay := func(rebuild bool) {
		fr := construction.Frame{Kind: construction.Wall, Stuff: item.Wood, X: 9, Y: 9}
		frames.Set(777, fr)
		fr.Rebuild = rebuild
		frames.Set(777, fr)
	}
	fell("damage")
	lay(true)
	all = c.drain()
	gone, next := only[event.BuildingDestroyed](all), only[event.BuildingRebuildCreated](all)
	if len(gone) != 1 || gone[0].BuildingID != uint64(id) || gone[0].BuildingKind != "wall" || gone[0].Stuff != "wood" || gone[0].Cause != "damage" ||
		gone[0].Facing != "south" || gone[0].KindID != uint8(construction.Wall) {
		t.Fatalf("destroyed %+v", gone)
	}
	if len(next) != 1 || next[0].FrameID != 777 || next[0].FrameKind != "wall" || next[0].Destroyed.BuildingID != uint64(id) || next[0].Destroyed.Cause != "damage" {
		t.Fatalf("to rebuild %+v", next)
	}
	removed := slices.IndexFunc(all, func(e event.Event) bool { return e.Kind() == event.KindBuildingRemoved })
	if removed < 0 || all[removed].Meta().Sequence <= gone[0].Meta().Sequence {
		t.Fatal("it was removed before it fell")
	}
	frames.Delete(777)
	buildings.Set(id, b)
	c.drain()
	fell("fire")
	lay(true)
	if n := len(only[event.BuildingRebuildCreated](c.drain())); n != 0 {
		t.Fatal("nobody rebuilds after a fire by himself")
	}
}

func (c *told) goods(all []event.Event) (made []event.ItemProduced, used []event.ItemConsumed) {
	return only[event.ItemProduced](all), only[event.ItemConsumed](all)
}

func TestMovedAndUntoldGoodsAreNoTransaction(t *testing.T) {
	c := listen(t, flat(23, 28, 20), nil)
	stacks := game.S1MapStacks(c.m())
	worker := c.pawn(3, 3, "Worker")
	id := c.stack(item.Wood, 7, 8, 8)
	c.drain()
	st, _ := stacks.Get(id)
	put := func(x, qty int) {
		st.X, st.Qty = x, qty
		stacks.Set(id, st)
	}
	put(10, 7)
	put(10, 4)
	if made, used := c.goods(c.drain()); len(made)+len(used) != 0 {
		t.Fatalf("nobody worked: %+v %+v", made, used)
	}
	c.hub.Working(worker, "trade")
	put(12, 1)                          // 3 of the 4 change hands,
	part := c.stack(item.Wood, 1, 8, 8) // one of them only lies elsewhere now
	c.stack(item.Steel, 5, 9, 9)
	c.hub.Working(0, "")
	put(12, 0)
	made, used := c.goods(c.drain())
	if len(used) != 1 || used[0].ItemID != uint64(id) || used[0].Count != 2 || used[0].ItemKind != "wood" || used[0].ActorID != uint64(worker) || used[0].Source != "trade" {
		t.Fatalf("used %+v (part %d)", used, part)
	}
	if len(made) != 1 || made[0].Count != 5 || made[0].ItemKind != "steel" || made[0].X != 9 || made[0].Y != 9 || made[0].Source != "trade" ||
		made[0].Meta().Sequence <= used[0].Meta().Sequence {
		t.Fatalf("made %+v", made)
	}
}

func TestEatingAndHarvest(t *testing.T) {
	c := listen(t, flat(23, 28, 20), nil)
	id := c.pawn(5, 5, "Eater")
	food := c.stack(item.Berries, 60, 5, 6)
	c.g.SetNeeds(id, needs.Full/2, needs.Full)
	c.drain()
	game.S1MapJobs(c.m()).Set(id, job.Record{Kind: job.Eat, State: job.Do, Target: food, Count: 2})
	st, _ := game.S1MapStacks(c.m()).Get(food)
	c.g.Step(1)
	left, _ := game.S1MapStacks(c.m()).Get(food)
	made, used := c.goods(c.facts)
	if len(made) != 0 || len(used) != 1 || used[0].ItemID != uint64(food) || used[0].ActorID != uint64(id) || used[0].Source != "eating" ||
		used[0].ItemKind != "berries" || used[0].Count != st.Qty-left.Qty || used[0].Count == 0 {
		t.Fatalf("%d eaten, told %+v %+v", st.Qty-left.Qty, used, made)
	}

	bush, err := c.g.SpawnPlantSpecies("berry_bush", 12, 5, plant.DefOf(plant.BerryBush).GrowTicks)
	if err != nil {
		t.Fatal(err)
	}
	total := func() (n int) {
		game.S1MapStacks(c.m()).All(func(_ entity.EntityID, s item.Stack) {
			if s.Kind == item.Berries {
				n += s.Qty
			}
		})
		return n
	}
	for range 20 { // a harvest may be fumbled
		p, _ := game.S1MapPlants(c.m()).Get(bush)
		p.Growth = plant.DefOf(plant.BerryBush).GrowTicks
		game.S1MapPlants(c.m()).Set(bush, p)
		c.facts = nil
		before := total()
		game.S1MapJobs(c.m()).Set(id, job.Record{Kind: job.Harvest, Target: bush, State: job.Do, WorkLeft: 1})
		c.g.Step(1)
		made, used = c.goods(c.facts)
		if n := total() - before; n > 0 {
			if len(used) != 0 || len(made) != 1 || made[0].Count != n || made[0].Source != "harvest" || made[0].HarvestPlantID != uint64(bush) || made[0].X != 12 || made[0].Y != 5 ||
				made[0].ActorID != uint64(id) || made[0].HarvestFreeNutrition != n*item.Berries.Nutrition() {
				t.Fatalf("%d picked, told %+v %+v", n, made, used)
			}
			return
		}
	}
	t.Fatal("every harvest was fumbled")
}

func TestUrgentHaulTellsWhatIsStored(t *testing.T) {
	for _, storage := range []bool{true, false} {
		c := listen(t, flat(23, 28, 20), nil)
		if storage {
			c.do(command.Command{Kind: command.DesignateStockpile, X: 12, Y: 8, X2: 13, Y2: 9})
		}
		c.stack(item.Wood, 3, 12, 8)
		src := c.stack(item.Wood, 4, 5, 5)
		id := c.pawn(12, 8, "Hauler")
		game.S1HaulStateStore(game.S1MapHaul(c.m())).Urgent.Mark(src, true)
		stacks := game.S1MapStacks(c.m())
		st, _ := stacks.Get(src)
		st.Carrier = id
		stacks.Set(src, st)
		game.S1IndexesGround(game.S1MapIdx(c.m())).Moved()
		c.drain()
		game.S1MapJobs(c.m()).Set(id, job.Record{Kind: job.Haul, State: job.Do, Target: src, Carry: src, TX: 12, TY: 8, DestX: 12, DestY: 8})
		c.g.Step(1)
		if stacks.Has(src) {
			t.Fatal("the stacks did not join")
		}
		got := only[event.ItemStored](c.facts)
		if !storage {
			if len(got) != 0 {
				t.Fatalf("stored nowhere: %+v", got)
			}
			continue
		}
		if len(got) != 1 || got[0].ItemID != uint64(src) || got[0].ActorID != uint64(id) || got[0].Count != 4 || got[0].X != 12 || got[0].Y != 8 {
			t.Fatalf("stored %+v", got)
		}
	}
}

func TestRomanceAndGoodwill(t *testing.T) {
	c := listen(t, flat(19, 28, 20), nil)
	a, b := c.pawn(5, 5, "A"), c.pawn(6, 5, "B")
	c.drain()
	var got []event.RelationshipChanged
	for _, kind := range []string{"lover", "lover", "fiance"} {
		first, second := a, b
		if kind == "fiance" {
			first, second = b, a
		}
		if !c.g.DevSetPair(first, second, kind) {
			t.Fatal("refused")
		}
		for _, r := range only[event.RelationshipChanged](c.drain()) {
			if r.Relation == "romance" {
				got = append(got, r)
			}
		}
	}
	if len(got) != 2 || got[0].Before != 0 || got[0].After != int(social.PairLover) || got[1].Before != int(social.PairLover) || got[1].After != int(social.PairFiance) ||
		got[0].FirstID != uint64(a) || got[0].SecondID != uint64(b) {
		t.Fatalf("romance %+v", got)
	}
	e := game.S1EdgeOf(c.g, a, b)
	game.S1EdgeFriend(e)[game.S1EdgeDir(e, b)] = true
	if r := only[event.RelationshipChanged](c.drain()); len(r) != 1 || r[0].Relation != "friend" || r[0].FirstID != uint64(b) || r[0].SecondID != uint64(a) || r[0].After != 1 {
		t.Fatalf("friend %+v", r)
	}

	c.g.DevAddFactions()
	if all := only[event.FactionGoodwillChanged](c.drain()); len(all) != 0 {
		t.Fatalf("new factions changed no mind: %+v", all)
	}
	factions := game.S1Ng1StateFactions(game.S1Ng(c.g))
	i := slices.IndexFunc(factions, func(f faction.Faction) bool { return !faction.DefOf(f.Type).Fixed })
	f := &factions[i]
	f.Goodwill = 90
	c.drain()
	faction.Adjust(f, 20, "gift")
	first := only[event.FactionGoodwillChanged](c.drain())
	faction.Adjust(f, 20, "clamped")
	faction.Adjust(f, 0, "no-op")
	if len(first) != 1 || first[0].Before != 90 || first[0].After != 100 || first[0].Delta != 10 || first[0].Reason != "gift" || first[0].Meta().Map != 0 {
		t.Fatalf("goodwill %+v", first)
	}
	if again := only[event.FactionGoodwillChanged](c.drain()); len(again) != 0 {
		t.Fatalf("nothing changed: %+v", again)
	}
}

func TestMentalThreat(t *testing.T) {
	c := listen(t, flat(4, 32, 20), nil)
	ada, bo := c.pawn(5, 5, "Ada"), c.pawn(7, 5, "Bo")
	c.drain()
	take := func() []event.PawnMentalThreatChanged { return only[event.PawnMentalThreatChanged](c.drain()) }
	c.g.ForceBreak(bo, mentalbreak.SadWander)
	if got := take(); len(got) != 0 {
		t.Fatalf("a sad one threatens nobody: %+v", got)
	}
	c.g.ForceBreak(ada, mentalbreak.MurderousRage)
	got := take()
	if len(got) != 1 || !got[0].Active || got[0].PawnID != uint64(ada) || got[0].TargetID != uint64(bo) || got[0].Break != mentalbreak.MurderousRage.String() {
		t.Fatalf("%+v", got)
	}
	if got = take(); len(got) != 0 {
		t.Fatalf("nothing changed: %+v", got)
	}
	c.g.ForceBreak(ada, mentalbreak.Berserk)
	got = take()
	if len(got) != 2 || got[0].Active || !got[1].Active || got[0].Break != mentalbreak.MurderousRage.String() || got[1].Break != mentalbreak.Berserk.String() || got[1].TargetID != 0 {
		t.Fatalf("%+v", got)
	}
	c.g.Injure(ada, health.MaxHP)
	if got = take(); len(got) != 1 || got[0].Active || got[0].Break != mentalbreak.Berserk.String() {
		t.Fatalf("death ends it: %+v", got)
	}
}

func TestAnimalThreat(t *testing.T) {
	c := listen(t, flat(4, 40, 20), nil)
	ada, bob := c.pawn(13, 10, "Ada"), c.pawn(14, 10, "Bob")
	beast := func(kind string, x int) entity.EntityID {
		id, err := c.g.SpawnAnimal(kind, x, 12)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	wolf, hare, goat := beast("timber_wolf", 10), beast("hare", 20), beast("goat", 22)
	c.g.TameAnimal(goat, "Heidi")
	c.drain()
	animals := game.S1MapAnimals(c.m())
	attack := func(target entity.EntityID, prev, next uint64) {
		t.Helper()
		a, _ := animals.Get(wolf)
		if a.Mode, a.Target = animal.Attack, target; target == 0 {
			a.Mode = animal.Wander
		}
		animals.Set(wolf, a)
		got := only[event.AnimalThreatChanged](c.drain())
		if prev == next {
			if len(got) != 0 {
				t.Fatalf("nothing changed for the colony: %+v", got)
			}
			return
		}
		if len(got) != 1 || got[0].AnimalID != uint64(wolf) || got[0].PreviousTarget != prev || got[0].TargetID != next {
			t.Fatalf("%+v, want %d after %d", got, next, prev)
		}
	}
	attack(hare, 0, 0)
	attack(ada, 0, uint64(ada))
	attack(ada, 0, 0)
	attack(bob, uint64(ada), uint64(bob))
	attack(goat, uint64(bob), uint64(goat))
	attack(0, uint64(goat), 0)
}

func TestRaidGroup(t *testing.T) {
	c := listen(t, flat(29, 40, 24), nil)
	c.pawn(20, 12, "A")
	c.drain()
	c.g.RaidArmed(item.Club, item.Club)
	groups := game.S1MapRaidGroups(c.m())
	if len(groups) != 1 {
		t.Fatalf("%+v", groups)
	}
	groups[0].Over = true
	got := only[event.RaidGroup](c.drain())
	if len(got) != 2 || got[0].Verb != event.KindRaidGroupStarted || got[1].Verb != event.KindRaidGroupEnded || got[0].GroupID != 1 || got[1].GroupID != 1 || got[0].Size != groups[0].Size {
		t.Fatalf("%+v", got)
	}
	if again := only[event.RaidGroup](c.drain()); len(again) != 0 {
		t.Fatalf("%+v", again)
	}
}

func TestTraderCaravanComesAndGoes(t *testing.T) {
	g := scene.Landed(11, 80)
	first := true
	for i := range game.S1Ng1StateFactions(game.S1Ng(g)) {
		f := &game.S1Ng1StateFactions(game.S1Ng(g))[i]
		if !f.Type.Human() {
			continue
		}
		f.Defeated, f.Relation = false, faction.Hostile
		if first {
			f.Relation, first = faction.Neutral, false
		}
	}
	c := listen(t, g, nil)
	if !g.FireIncident("trader_caravan") {
		t.Fatal("no caravan")
	}
	in := only[event.CaravanEntered](c.drain())
	if len(in) != 1 || in[0].CaravanID == 0 || in[0].FactionID == "" || in[0].CaravanKind == "" || in[0].X == 0 && in[0].Y == 0 {
		t.Fatalf("came %+v", in)
	}
	for i := 0; i < 200 && len(only[event.CaravanLeft](c.facts)) == 0; i++ {
		c.facts = nil
		g.Step(1000)
	}
	out := only[event.CaravanLeft](c.facts)
	if len(out) != 1 || out[0].CaravanID != in[0].CaravanID || out[0].FactionID != in[0].FactionID || out[0].CaravanKind != in[0].CaravanKind || out[0].Reason != "departed" && out[0].Reason != "lost" {
		t.Fatalf("left %+v", out)
	}
	t.Log(out[0].Reason)
}

func TestPawnsLook(t *testing.T) {
	c := listen(t, flat(5, 28, 20), nil)
	id := c.pawn(5, 5, "Ada")
	c.drain()
	life := func(verb event.Kind) (n int) {
		for _, e := range only[event.PawnLife](c.facts) {
			if e.Verb == verb && e.PawnID == uint64(id) {
				n++
			}
		}
		return n
	}
	c.g.InjureCut(id, 30)
	c.g.Step(1)
	if life(event.KindPawnBodyHealthChanged) != 1 || life(event.KindPawnCapacityChanged) != 1 {
		t.Fatalf("a wound: %+v", c.facts)
	}
	c.facts = nil
	game.S1Joy(c.g)[id] = 0
	c.g.Step(60)
	bands := slices.DeleteFunc(only[event.NeedBandChanged](c.facts), func(b event.NeedBandChanged) bool { return b.Need != "recreation" })
	if len(bands) != 1 || bands[0].PawnID != uint64(id) || bands[0].Band == bands[0].From {
		t.Fatalf("bored: %+v", bands)
	}
}

func provider(c *told, cmd behavior.Command) {
	c.Helper()
	cmd.Provider = "test.order"
	c.hub.BeginCommand(0, cmd)
	c.do(command.Command{Kind: cmd.Kind, Pawn: cmd.Pawn, X: cmd.X, Y: cmd.Y, Order: cmd.Order, Queue: cmd.Queue, Target: cmd.Target})
	c.hub.EndCommand(true)
}

type stage struct {
	request uint64
	stage   string
	reason  string
}

func stages(all []event.Event) (out []stage) {
	for _, e := range only[event.OrderProgress](all) {
		out = append(out, stage{e.Progress.Request, e.Progress.Stage, e.Progress.Reason})
	}
	return out
}

func orderKinds(k event.Kind) bool {
	return k == event.KindOrderProgress || k == event.KindOrderSupplyDelivered
}

func TestOrderArrivesAlsoAfterALoad(t *testing.T) {
	c := listen(t, flat(5, 32, 20), orderKinds)
	id := uint64(c.pawn(5, 5, "Ada"))
	provider(c, behavior.Command{Kind: command.MovePawn, Pawn: id, X: 8, Y: 5, Request: 77})
	c.g.Step(1)
	if got := stages(c.facts); !slices.Equal(got, []stage{{77, "started", ""}}) {
		t.Fatalf("%+v", got)
	}
	var buf bytes.Buffer
	if err := c.g.Save(&buf, "order"); err != nil {
		t.Fatal(err)
	}
	kept := c.hub.Orders()
	g, _, err := game.Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	c = listen(t, g, orderKinds)
	c.hub.SetOrders(kept)
	c.g.Step(1000)
	all := only[event.OrderProgress](c.facts)
	if len(all) != 1 {
		t.Fatalf("%+v", all)
	}
	f := all[0].Progress
	if f.Stage != "completed" || f.Request != 77 || f.Pawn != id || !f.PositionKnown || f.X != 8 || f.Y != 5 || f.TX != 8 || f.TY != 5 ||
		f.CommandKind != uint8(command.MovePawn) || f.Provider != "test.order" || f.Source != "forced" || f.Job != "goto" {
		t.Fatalf("%+v", f)
	}
	if len(c.hub.Orders()) != 0 {
		t.Fatal("a done order is kept")
	}
}

func TestOrderReplacedAndDoneAtOnce(t *testing.T) {
	c := listen(t, flat(5, 32, 20), orderKinds)
	id := uint64(c.pawn(5, 5, "Ada"))
	provider(c, behavior.Command{Kind: command.MovePawn, Pawn: id, X: 9, Y: 5, Request: 1})
	provider(c, behavior.Command{Kind: command.MovePawn, Pawn: id, X: 5, Y: 5, Request: 2})
	c.g.Step(1)
	if got := stages(c.facts); !slices.Equal(got, []stage{{1, "started", ""}, {1, "failed", "cancelled"}, {2, "completed", ""}}) {
		t.Fatalf("%+v", got)
	}
	c.facts = nil
	c.do(command.Command{Kind: command.MovePawn, Pawn: id, X: 6, Y: 5})
	c.g.Step(200)
	if len(c.facts) != 0 {
		t.Fatalf("the player's own order: %+v", c.facts)
	}
}

func TestOrdersWaitTheirTurn(t *testing.T) {
	c := listen(t, flat(5, 32, 20), orderKinds)
	id := uint64(c.pawn(5, 5, "Ada"))
	for i, x := range []int{8, 11, 5} {
		provider(c, behavior.Command{Kind: command.MovePawn, Pawn: id, X: x, Y: 5, Queue: i > 0, Request: uint64(i + 1)})
	}
	c.g.Step(2000)
	want := []stage{{1, "started", ""}, {1, "completed", ""}, {2, "started", ""}, {2, "completed", ""}, {3, "started", ""}, {3, "completed", ""}}
	if got := stages(c.facts); !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestOrderedSupplyReachesItsFrame(t *testing.T) {
	c := listen(t, flat(1, 30, 20), orderKinds)
	id := uint64(c.pawn(5, 5, "Carrier"))
	c.stack(item.Wood, 100, 6, 5)
	c.do(command.Command{Kind: command.DesignateBuild, X: 8, Y: 5, X2: 8, Y2: 5, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), Facing: uint8(construction.South)})
	frame := game.S1MapFrameIDs(c.m())[0]
	provider(c, behavior.Command{Kind: command.Prioritize, Order: command.OrderSupply, Pawn: id, X: 8, Y: 5, Request: 31})
	c.g.Step(1000)
	got := only[event.OrderSupplyDelivered](c.facts)
	if len(got) != 1 {
		t.Fatalf("%+v", c.facts)
	}
	f := got[0].Progress
	if f.Request != 31 || f.DeliveredFrame != uint64(frame) || f.DeliveredKind != "wood" || f.DeliveredBefore != 0 || f.DeliveredCount == 0 || f.DeliveredAfter != f.DeliveredCount || f.DeliveredStack == 0 {
		t.Fatalf("%+v", f)
	}
	if s := stages(c.facts); !slices.Equal(s, []stage{{31, "started", ""}, {31, "completed", ""}}) {
		t.Fatalf("%+v", s)
	}
}

func TestOrderedMealIsEaten(t *testing.T) {
	c := listen(t, flat(1, 30, 20), orderKinds)
	id := c.pawn(5, 5, "Eater")
	food := c.stack(item.Meal, 5, 9, 5)
	c.g.SetNeeds(id, needs.Full/3, needs.Full)
	provider(c, behavior.Command{Kind: command.Prioritize, Order: command.OrderEat, Pawn: uint64(id), X: 9, Y: 5, Target: uint64(food), Request: 5})
	c.g.Step(3000)
	if s := stages(c.facts); !slices.Equal(s, []stage{{5, "started", ""}, {5, "consumed", ""}, {5, "completed", ""}}) {
		t.Fatalf("%+v", s)
	}
	f := only[event.OrderProgress](c.facts)[1].Progress
	if f.ConsumedStack == 0 || f.ConsumedCount != 1 || f.ConsumedNutrition != item.Meal.Nutrition() {
		t.Fatalf("%+v", f)
	}
}

// The commands of a provider that only wants world facts cost it nothing, and
// what nobody takes is never queued.
func TestOnlyWantedKinds(t *testing.T) {
	c := listen(t, flat(5, 32, 20), func(k event.Kind) bool { return k == event.KindZoneAdded })
	c.pawn(5, 5, "Ada")
	c.stack(item.Wood, 5, 9, 9)
	c.do(command.Command{Kind: command.DesignateStockpile, X: 3, Y: 3, X2: 6, Y2: 5})
	c.g.Step(5)
	if len(c.facts) != 1 || c.facts[0].Kind() != event.KindZoneAdded {
		t.Fatalf("%+v", c.facts)
	}
}

func TestBaselineDeterminismSameTickBuildingAndPlantSite(t *testing.T) {
	run := func() ([]event.Kind, entity.EntityID) {
		g := flat(5, 32, 20)
		ada, err := g.SpawnNamedPawn(5, 5, "Ada")
		if err != nil {
			t.Fatal(err)
		}
		c := listen(t, g, nil)
		g.Step(2)
		if slices.ContainsFunc(only[event.PawnSpawned](c.facts), func(e event.PawnSpawned) bool { return e.PawnID == uint64(ada) }) {
			t.Fatal("baseline reported existing pawn")
		}
		bo := c.pawn(7, 5, "Bo")
		g.Step(1)
		if !slices.ContainsFunc(only[event.PawnSpawned](c.facts), func(e event.PawnSpawned) bool { return e.PawnID == uint64(bo) }) {
			t.Fatalf("missing PawnSpawned for Bo: %+v", c.facts)
		}
		g.SetNeeds(ada, needs.Full, needs.CriticalRest-100)
		g.Step(1)
		var got *event.NeedBandChanged
		for _, e := range only[event.NeedBandChanged](c.facts) {
			if e.PawnID == uint64(ada) && e.Need == "rest" {
				v := e
				got = &v
			}
		}
		if got == nil || got.Band != 2 || got.From != 0 {
			t.Fatalf("rest band change = %+v", got)
		}
		kinds := make([]event.Kind, len(c.facts))
		for i, e := range c.facts {
			kinds[i] = e.Kind()
		}
		return kinds, bo
	}
	a, bo1 := run()
	b, bo2 := run()
	if !slices.Equal(a, b) || bo1 != bo2 {
		t.Fatalf("event streams differ: %v vs %v", a, b)
	}

	c := listen(t, flat(5, 32, 20), nil)
	c.drain()
	if !c.g.BuildNow("bed", "wood", "south", 9, 9) {
		t.Fatal("no bed")
	}
	ids := game.S1MapBldgIDs(c.m())
	bedID := ids[len(ids)-1]
	game.S1MapBldgs(c.m()).Delete(bedID)
	var bOrder []event.Kind
	for _, e := range only[event.Thing](c.drain()) {
		if e.ID == uint64(bedID) && (e.Verb == event.KindBuildingAdded || e.Verb == event.KindBuildingRemoved) {
			bOrder = append(bOrder, e.Verb)
		}
	}
	if want := []event.Kind{event.KindBuildingAdded, event.KindBuildingRemoved}; !slices.Equal(bOrder, want) {
		t.Fatalf("building %d facts %v, want %v", bedID, bOrder, want)
	}

	bush, err := c.g.SpawnPlantSpecies("berry_bush", 4, 5, plant.DefOf(plant.BerryBush).GrowTicks)
	if err != nil {
		t.Fatal(err)
	}
	c.drain()
	plants := game.S1MapPlants(c.m())
	p, _ := plants.Get(bush)
	p.Designated = true
	plants.Set(bush, p)
	p.X = 5
	plants.Set(bush, p)
	var pChanges []event.Thing
	for _, e := range only[event.Thing](c.drain()) {
		if e.Verb == event.KindPlantChanged && e.ID == uint64(bush) {
			pChanges = append(pChanges, e)
		}
	}
	if len(pChanges) != 2 || !pChanges[0].PlantSiteUnchanged || pChanges[1].PlantSiteUnchanged {
		t.Fatalf("plant site unchanged flags: %+v", pChanges)
	}
}

func TestRaidDamageOrderAndZeroDamageSilence(t *testing.T) {
	c := listen(t, flat(42, 32, 20), nil)
	id := c.pawn(8, 10, "Ada")
	c.g.RaidArmed(item.Club)
	raider := game.S1MapRaiderIDs(c.m())[0]
	c.drain()
	c.g.Injure(id, 0)
	if got := c.drain(); len(only[event.DamageResolved](got)) != 0 || len(only[event.PawnDownedByRaid](got)) != 0 {
		t.Fatalf("zero-damage blow emitted %+v", got)
	}
	c.hub.Fact(game.S1Fact{Kind: game.S1FactHarm, Actor: raider, Target: id, Name: "pawn", Count: health.DownedInjury + 10, Left: health.MaxHP - (health.DownedInjury + 10), X: 8, Y: 10, Downed: true, Reason: health.CauseInjury.String()})
	c.hub.Fact(game.S1Fact{Kind: game.S1FactPawnDied, Actor: raider, Target: id, Name: "Ada", Reason: health.CauseInjury.String()})
	c.hub.Fact(game.S1Fact{Kind: game.S1FactHarm, Actor: raider, Target: id, Name: "pawn", Count: health.MaxHP + 10, Left: 0, X: 8, Y: 10, Killed: true, Reason: health.CauseInjury.String()})
	all := c.drain()
	downs, damage, deaths := only[event.PawnDownedByRaid](all), only[event.DamageResolved](all), only[event.PawnDied](all)
	if len(downs) != 1 || len(damage) != 2 || len(deaths) != 1 {
		t.Fatalf("counts downs=%+v damage=%+v deaths=%+v", downs, damage, deaths)
	}
	if !(downs[0].Meta().Sequence < damage[0].Meta().Sequence &&
		damage[0].Meta().Sequence < deaths[0].Meta().Sequence &&
		deaths[0].Meta().Sequence < damage[1].Meta().Sequence) {
		t.Fatalf("out of order: downs=%+v damage=%+v deaths=%+v", downs, damage, deaths)
	}
	if again := c.drain(); len(only[event.PawnDownedByRaid](again)) != 0 || len(only[event.DamageResolved](again)) != 0 {
		t.Fatalf("quiet drain re-emitted: %+v", again)
	}
}

func TestConstructedOrderAndExistingSwapRebuildSuppression(t *testing.T) {
	c := listen(t, flat(9, 32, 24), nil)
	if !c.g.BuildNow("bed", "wood", "south", 9, 9) {
		t.Fatal("no bed")
	}
	all := c.drain()
	built := only[event.BuildingConstructed](all)
	if len(built) != 1 {
		t.Fatalf("built %+v", built)
	}
	id := entity.EntityID(built[0].BuildingID)
	var addedSeq uint64
	for _, e := range only[event.Thing](all) {
		if e.Verb == event.KindBuildingAdded && e.ID == uint64(id) {
			addedSeq = e.Meta().Sequence
		}
	}
	if addedSeq == 0 || built[0].Meta().Sequence <= addedSeq {
		t.Fatalf("added seq %d, constructed %+v", addedSeq, built[0])
	}
	// Clearing a building without S1FactDestroyed emits BuildingRemoved only.
	if !c.g.BuildNow("bed", "wood", "south", 13, 9) {
		t.Fatal("no second bed")
	}
	c.drain()
	other := game.S1MapBldgIDs(c.m())[len(game.S1MapBldgIDs(c.m()))-1]
	game.S1MapBldgs(c.m()).Delete(other)
	all = c.drain()
	if len(only[event.BuildingDestroyed](all)) != 0 || !slices.ContainsFunc(only[event.Thing](all), func(e event.Thing) bool { return e.Verb == event.KindBuildingRemoved && e.ID == uint64(other) }) {
		t.Fatalf("ordinary removal: %+v", all)
	}
	// An existing non-rebuild swap frame on the tile must not emit BuildingRebuildCreated.
	b, _ := game.S1MapBldgs(c.m()).Get(id)
	frames := game.S1MapFrames(c.m())
	frames.Set(888, construction.Frame{Kind: construction.Bed, Stuff: item.Steel, X: 9, Y: 9})
	c.drain()
	c.hub.Fact(game.S1Fact{Kind: game.S1FactDestroyed, Target: id, X: 9, Y: 9, Reason: "damage", Building: b})
	game.S1MapBldgs(c.m()).Delete(id)
	all = c.drain()
	if len(only[event.BuildingDestroyed](all)) != 1 || len(only[event.BuildingRebuildCreated](all)) != 0 {
		t.Fatalf("existing swap frame: %+v", all)
	}
}

func TestItemTransactionsAcrossSaveLoadAndTrade(t *testing.T) {
	c := listen(t, flat(23, 28, 20), nil)
	worker := c.pawn(3, 3, "Worker")
	c.stack(item.Wood, 7, 8, 8)
	c.drain()
	var buf bytes.Buffer
	if err := c.g.Save(&buf, "transactions"); err != nil {
		t.Fatal(err)
	}
	restored, _, err := game.Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	rc := listen(t, restored, nil)
	restored.Step(1)
	if made, used := rc.goods(rc.facts); len(made) != 0 || len(used) != 0 {
		t.Fatalf("restore invented transactions: %+v %+v", made, used)
	}
	id := rc.stack(item.Wood, 1, 15, 8)
	rc.drain()
	rc.hub.Working(worker, "fuel")
	game.S1MapStacks(rc.m()).Delete(id)
	rc.hub.Working(0, "")
	if made, used := rc.goods(rc.drain()); len(made) != 0 || len(used) != 1 || used[0].Count != 1 || used[0].Source != "fuel" {
		t.Fatalf("post-restore transaction lost: %+v %+v", made, used)
	}

	// End-to-end trade: accepted offer reports exchange, rejected offer is silent.
	g := scene.Landed(11, 80)
	first := true
	for i := range game.S1Ng1StateFactions(game.S1Ng(g)) {
		f := &game.S1Ng1StateFactions(game.S1Ng(g))[i]
		if !f.Type.Human() {
			continue
		}
		f.Defeated, f.Relation = false, faction.Hostile
		if first {
			f.Relation, first = faction.Neutral, false
		}
	}
	tc := listen(t, g, nil)
	if !g.FireIncident("trader_caravan") {
		t.Fatal("no caravan")
	}
	var trader entity.EntityID
	var buyKind item.Kind
	game.S1Caravans(game.S1Trade(g), func(car *game.S1TraderCaravan) {
		trader = car.Trader
		buyKind = car.Stock.Lines[0].Kind
	})
	if trader == 0 || buyKind == 0 {
		t.Fatal("caravan has no trader or stock")
	}
	pos, _ := game.S1MapPositions(tc.m()).Get(trader)
	neg := game.S1MapPawnIDs(tc.m())[0]
	hx, hy := game.S1Home(g)
	tc.g.SetWeather(weather.Clear, 0)
	tc.do(command.Command{Kind: command.DesignateStockpile, X: hx - 2, Y: hy - 2, X2: hx + 2, Y2: hy + 2})
	tc.stack(item.Silver, 900, hx, hy)
	tc.stack(item.Components, 10, hx+1, hy)
	game.S1MapPositions(tc.m()).Set(neg, game.Position{X: pos.X, Y: pos.Y})
	tc.do(command.Command{Kind: command.Prioritize, Order: command.OrderTrade, Pawn: uint64(neg), X: pos.X, Y: pos.Y})
	for i := 0; i < 600; i++ {
		if _, ok := g.TradeView(); ok {
			break
		}
		g.Step(1)
	}
	if _, ok := g.TradeView(); !ok {
		t.Fatal("trade never opened")
	}
	tc.facts = nil
	offer := []trade.Delta{{Kind: buyKind, Qty: 1}, {Kind: item.Components, Qty: -4}}
	if buyKind > item.Components {
		offer[0], offer[1] = offer[1], offer[0]
	}
	tc.do(command.Command{Kind: command.ProposeTrade, Name: trade.EncodeOffer(offer)})
	if v, ok := g.TradeView(); !ok || v.Reason != "" {
		t.Fatalf("accepted trade refused: %+v ok=%v", v, ok)
	}
	g.Step(1)
	made, used := tc.goods(tc.facts)
	var bought, sold bool
	for _, v := range made {
		if v.ItemKind == buyKind.String() && v.Count == 1 && v.ActorID == uint64(neg) && v.Source == "trade" {
			bought = true
		}
	}
	for _, v := range used {
		if v.ItemKind == item.Components.String() && v.Count == 4 && v.ActorID == uint64(neg) && v.Source == "trade" {
			sold = true
		}
	}
	if !bought || !sold {
		t.Fatalf("trade facts missing: bought=%v sold=%v made=%+v used=%+v", bought, sold, made, used)
	}
	tc.facts = nil
	tc.do(command.Command{Kind: command.ProposeTrade, Name: trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1000000}})})
	g.Step(1)
	if m2, u2 := tc.goods(tc.facts); len(m2) != 0 || len(u2) != 0 {
		t.Fatalf("rejected offer emitted transactions: %+v %+v", m2, u2)
	}
}

func TestTraderCaravanDepartedAndLost(t *testing.T) {
	for _, lost := range []bool{false, true} {
		name := "departed"
		if lost {
			name = "lost"
		}
		t.Run(name, func(t *testing.T) {
			g := scene.Landed(11, 80)
			first := true
			for i := range game.S1Ng1StateFactions(game.S1Ng(g)) {
				f := &game.S1Ng1StateFactions(game.S1Ng(g))[i]
				if !f.Type.Human() {
					continue
				}
				f.Defeated, f.Relation = false, faction.Hostile
				if first {
					f.Relation, first = faction.Neutral, false
				}
			}
			c := listen(t, g, nil)
			if !g.FireIncident("trader_caravan") {
				t.Fatal("no caravan")
			}
			var trader entity.EntityID
			game.S1Caravans(game.S1Trade(g), func(car *game.S1TraderCaravan) { trader = car.Trader })
			in := only[event.CaravanEntered](c.drain())
			if len(in) != 1 || trader == 0 {
				t.Fatalf("came %+v trader=%d", in, trader)
			}
			if lost {
				g.Injure(trader, health.MaxHP)
				g.Step(2)
			} else {
				for i := 0; i < 200 && len(only[event.CaravanLeft](c.facts)) == 0; i++ {
					c.facts = nil
					g.Step(1000)
				}
			}
			out := only[event.CaravanLeft](c.facts)
			if len(out) != 1 || out[0].CaravanID != in[0].CaravanID || out[0].FactionID != in[0].FactionID ||
				out[0].CaravanKind != in[0].CaravanKind || out[0].Reason != name {
				t.Fatalf("left %+v, want %s", out, name)
			}
			c.facts = nil
			g.Step(5)
			if again := only[event.CaravanLeft](c.facts); len(again) != 0 {
				t.Fatalf("left twice: %+v", again)
			}
		})
	}
}

func TestOrderSupplyDeliveryOriginalFrameAndSkippedStop(t *testing.T) {
	for _, skip := range []bool{false, true} {
		name := "delivered"
		if skip {
			name = "skipped"
		}
		t.Run(name, func(t *testing.T) {
			g := flat(1, 30, 12)
			g.SetGround(0, 0, 29, 11, "grass", "", "")
			c := listen(t, g, orderKinds)
			c.stack(item.Wood, 300, 3, 3)
			id := c.pawn(6, 6, "Hauler")
			game.S1Labor(g).Set(id, work.Mask(0).Set(work.Haul, true))
			for x := 10; x <= 13; x++ {
				c.do(command.Command{Kind: command.DesignateBuild, X: x, Y: 7, X2: x, Y2: 7, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), Facing: uint8(construction.South)})
			}
			var first entity.EntityID
			for _, fid := range game.S1MapFrameIDs(c.m()) {
				if fr, ok := game.S1MapFrames(c.m()).Get(fid); ok && fr.X == 12 && fr.Y == 7 {
					first = fid
					break
				}
			}
			if first == 0 {
				t.Fatal("missing target frame at (12,7)")
			}
			before, _ := game.S1MapFrames(c.m()).Get(first)
			cmd := behavior.Command{Kind: command.Prioritize, Pawn: uint64(id), Order: command.OrderSupply, X: 12, Y: 7, Provider: "test.supply", Request: 83}
			c.hub.BeginCommand(0, cmd)
			c.do(command.Command{Kind: cmd.Kind, Pawn: cmd.Pawn, Order: cmd.Order, X: cmd.X, Y: cmd.Y})
			c.hub.EndCommand(true)
			j, _ := game.S1MapJobs(c.m()).Get(id)
			if !j.Forced || j.Kind != job.Haul || len(j.Route) < 2 || j.Route[0] != first {
				t.Fatalf("actual supply route %+v (first=%d)", j, first)
			}
			if skip {
				fr := before
				fr.Wood = fr.Need
				game.S1MapFrames(c.m()).Set(first, fr)
			}
			var buf bytes.Buffer
			if err := g.Save(&buf, "tracked supply"); err != nil {
				t.Fatal(err)
			}
			kept := c.hub.Orders()
			h, _, err := game.Load(&buf)
			if err != nil {
				t.Fatal(err)
			}
			rc := listen(t, h, orderKinds)
			rc.hub.SetOrders(kept)
			var deliveries []event.OrderSupplyDelivered
			var complete *event.OrderProgressFacts
			for i := 0; i < 4000 && complete == nil; i++ {
				h.Step(1)
				for _, e := range rc.facts {
					switch ev := e.(type) {
					case event.OrderSupplyDelivered:
						deliveries = append(deliveries, ev)
					case event.OrderProgress:
						if ev.Progress.Request == 83 && ev.Progress.Stage == "completed" {
							v := ev.Progress
							complete = &v
						}
					}
				}
				rc.facts = nil
			}
			if complete == nil || complete.Dest == uint64(first) || complete.Request != 83 {
				t.Fatalf("route terminal did not advance %+v", complete)
			}
			after, _ := game.S1MapFrames(rc.m()).Get(first)
			if skip {
				if len(deliveries) != 0 || after.Wood != before.Need {
					t.Fatalf("skipped frame credited %+v", deliveries)
				}
			} else {
				if len(deliveries) != 1 {
					t.Fatalf("actual original delivery count %d", len(deliveries))
				}
				d := deliveries[0].Progress
				if d.Stage != "delivered" || d.Provider != cmd.Provider || d.Request != cmd.Request || d.Pawn != uint64(id) || d.CommandX != cmd.X || d.CommandY != cmd.Y ||
					d.DeliveredFrame != uint64(first) || d.DeliveredStack == 0 || d.DeliveredKind != "wood" || d.DeliveredCount <= 0 || d.DeliveredBefore != before.Wood ||
					d.DeliveredAfter != after.Wood || d.DeliveredAfter-d.DeliveredBefore != d.DeliveredCount {
					t.Fatalf("actual first delivery mismatch %+v frame=%+v", d, after)
				}
			}
		})
	}
}
