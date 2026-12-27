// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"slices"
	"testing"
	"time"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/sched"
	"rimworld-go/pkg/behavior"
)

type rosterDueView struct {
	sysView
	id uint64
}

// The native stagger path must not ask a due slot's ReadView to enumerate
// maps, build a pawn roster, or project individual pawns merely for scheduling.
func (rosterDueView) MapIDs() []uint32        { panic("native due enumerated MapIDs") }
func (rosterDueView) PawnIDs(uint32) []uint64 { panic("native due enumerated PawnIDs") }
func (rosterDueView) Pawn(uint32, uint64) (behavior.Pawn, bool) {
	panic("native due projected a Pawn")
}

func TestNativeStaggerSlotSkipsReadViewUntilAPawnIsDue(t *testing.T) {
	g := game.New(game.Config{Seed: 31, Width: 32, Height: 20})
	r := behavior.NewRegistry()
	var got []sysCall
	p := sysProvider{
		manifest: behavior.Manifest{
			ID: "test.native", StateVersion: 1,
			Cadences:     []behavior.Cadence{{Name: "needs", Scope: behavior.ScopePawn, Interval: 30, Stagger: true}},
			Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		},
		calls: &got,
	}
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	var now uint64
	var views int
	var id uint64
	cs := calls{
		g:        g,
		registry: r,
		tick:     func() uint64 { return now },
		view: func(uint64) behavior.ReadView {
			views++
			return rosterDueView{id: id}
		},
		submit: func(string, []behavior.Command) error { return nil },
		emit:   func(run func()) { run() },
	}
	s, err := newTail(sched.Wrap("base", PhaseBehavior, func() {}), cs.systems(""))
	if err != nil {
		t.Fatal(err)
	}
	for now = 1; now <= 60; now++ {
		s.Pass(true, now)
	}
	if views != 0 || len(got) != 0 {
		t.Fatalf("empty roster built %d views and dispatched %d due callbacks", views, len(got))
	}
	pawn, err := g.SpawnNamedPawn(5, 5, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	id = uint64(pawn)
	want := 0
	for now = 61; now <= 150; now++ {
		s.Pass(true, now)
		if (now+id)%30 == 0 {
			want++
		}
	}
	if views != want || len(got) != want {
		t.Fatalf("native pawn %d: views=%d callbacks=%d, want %d", id, views, len(got), want)
	}
	for _, v := range got {
		if v.Entity != id || v.Map != 0 || (v.Tick+id)%30 != 0 {
			t.Fatalf("unexpected native stagger dispatch: %+v", v)
		}
	}
}

// A resident and a raider can be due together. PawnIDs intentionally lists
// both for the UI; only the native colonist roster may receive ScopePawn Due.
func TestNativeStaggerScopeDoesNotDispatchRaidersWhenResidentIsDue(t *testing.T) {
	g := game.New(game.Config{Seed: 317, Width: 48, Height: 32})
	colonist, err := g.SpawnNamedPawn(24, 16, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	g.Raid(3)
	_, raiders := g.Raiders()
	if raiders == 0 {
		t.Fatal("native raid fixture failed to produce any raiders")
	}
	var got []sysCall
	p := sysProvider{
		manifest: behavior.Manifest{ID: "test.raider", StateVersion: 1,
			Cadences:     []behavior.Cadence{{Name: "daily", Scope: behavior.ScopePawn, Interval: 1, Stagger: true}},
			Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}},
		calls: &got,
	}
	if _, err := attachProviders(g, p); err != nil {
		t.Fatal(err)
	}
	// DueRestored is emitted at the first Step, before periodic ScopePawn.
	// It has Entity 0 and must survive the dispatch optimization unchanged.
	g.Step(1)
	if len(got) != 2 || got[0].Entity != 0 || got[1].Entity != uint64(colonist) || got[1].Map != 0 {
		t.Fatalf("native ScopePawn restore or periodic due incorrect: %+v (colonist %d, raiders %d)", got, colonist, raiders)
	}
}

// In the real Runner seven idle pawn slots should not create a probe/read
// handle after the module's required first DueRestored delivery.
func TestNativeStaggerSevenIdleSlotsHaveNoReadOrProbe(t *testing.T) {
	g := game.New(game.Config{Seed: 318, Width: 32, Height: 22})
	if _, err := g.SpawnNamedPawn(5, 5, "Ada"); err != nil {
		t.Fatal(err)
	}
	var got []sysCall
	cds := make([]behavior.Cadence, 7)
	for i := range cds {
		cds[i] = behavior.Cadence{Name: "idle" + string(rune('a'+i)), Scope: behavior.ScopePawn, Interval: 2000, Stagger: true}
	}
	p := sysProvider{manifest: behavior.Manifest{ID: "test.idle7", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}, Cadences: cds}, calls: &got}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1) // first module restore happens here, and may use a probe
	initialCalls := len(got)
	h.invalidateTickProbe()
	g.Step(40) // below any pawn's next 2000-tick stagger
	if len(got) != initialCalls || h.onTickRead != nil {
		t.Fatalf("idle native slots: new calls=%d read=%v", len(got)-initialCalls, h.onTickRead)
	}
}

// A different scheduled module's map cadence must not be gated by a native
// pawn slot. Module restores and periodic scheduling remain independent.
func TestNativeStaggerIdleDoesNotSuppressMapDue(t *testing.T) {
	g := game.New(game.Config{Seed: 319, Width: 32, Height: 22})
	var pawns, maps []sysCall
	pawn := sysProvider{manifest: behavior.Manifest{ID: "test.idle", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		Cadences:     []behavior.Cadence{{Name: "pawn", Scope: behavior.ScopePawn, Interval: 1000, Stagger: true}}}, calls: &pawns}
	mp := sysProvider{manifest: behavior.Manifest{ID: "test.hour", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		Cadences:     []behavior.Cadence{{Name: "map", Scope: behavior.ScopeMap, Interval: 2, Offset: 1}}}, calls: &maps}
	if _, err := attachProviders(g, pawn, mp); err != nil {
		t.Fatal(err)
	}
	g.Step(1) // restore both modules
	pawnBefore, mapBefore := len(pawns), len(maps)
	g.Step(4)
	if len(pawns) != pawnBefore || len(maps) != mapBefore+2 {
		t.Fatalf("independent map due lost: pawn=%+v map=%+v", pawns[pawnBefore:], maps[mapBefore:])
	}
	if maps[mapBefore].Tick+2 != maps[mapBefore+1].Tick {
		t.Fatalf("map cadence wrong interval: %+v", maps[mapBefore:])
	}
}

// Save immediately before the selected pawn's due boundary: a fresh Game and
// module Runner must restore first and then deliver that same native due once.
func TestNativeStaggerSaveRestoreBeforeDueMatchesUninterrupted(t *testing.T) {
	g := game.New(game.Config{Seed: 320, Width: 32, Height: 22})
	pawn, err := g.SpawnNamedPawn(6, 6, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	manifest := behavior.Manifest{ID: "test.restore", StateVersion: 1,
		Cadences:     []behavior.Cadence{{Name: "needs", Scope: behavior.ScopePawn, Interval: 17, Stagger: true}},
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	var uninterrupted, restored []sysCall
	h, err := attachProviders(g, sysProvider{manifest: manifest, calls: &uninterrupted})
	if err != nil {
		t.Fatal(err)
	}
	g.Step(1) // the first DueRestored phase is sent once
	now := uint64(g.Tick())
	untilDue := (17 - (now+uint64(pawn))%17) % 17
	if untilDue == 0 {
		untilDue = 17
	}
	g.Step(int(untilDue - 1))
	loaded, _, err := loadProviders(mustStore(t, h), sysProvider{manifest: manifest, calls: &restored})
	if err != nil {
		t.Fatal(err)
	}
	start := len(uninterrupted)
	g.Step(3)
	loaded.Step(3)
	var a, b []sysCall
	for _, c := range uninterrupted[start:] {
		if c.Entity != 0 {
			a = append(a, c)
		}
	}
	for _, c := range restored {
		if c.Entity != 0 {
			b = append(b, c)
		}
	}
	if len(a) != 1 || len(b) != 1 || a[0] != b[0] || a[0].Entity != uint64(pawn) {
		t.Fatalf("checkpoint at tick %d; native due uninterrupted=%+v restored=%+v", now+untilDue-1, a, b)
	}
	if g.StateHash() != loaded.StateHash() {
		t.Fatal("native stagger save/restore changed the simulation hash")
	}
}

// A repeatable scheduler-only cost/counter sample. This intentionally does
// not claim whole-Game TPS or probe construction time; those need the v23 S1
// ABBA in the same x86 slot. Timings are observation, not test assertions.
func TestNativeStagger100ResidentsSchedulerCostAndCallbacks(t *testing.T) {
	g := game.New(game.Config{Seed: 321, Width: 64, Height: 64})
	for i := range 100 {
		if _, err := g.SpawnNamedPawn(5+i%10, 5+i/10, "Resident"); err != nil {
			t.Fatal(err)
		}
	}
	r := behavior.NewRegistry()
	var got []sysCall
	cds := make([]behavior.Cadence, 7)
	for i := range cds {
		cds[i] = behavior.Cadence{Name: "slot" + string(rune('a'+i)), Scope: behavior.ScopePawn, Interval: 150, Stagger: true}
	}
	if err := r.Register(sysProvider{manifest: behavior.Manifest{ID: "test.cost", StateVersion: 1,
		Cadences: cds, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}, calls: &got}); err != nil {
		t.Fatal(err)
	}
	var now uint64
	var views int
	// The production Runner memoizes a native read handle within a tick;
	// reuse the interface here to avoid measuring fake view boxing.
	sharedView := behavior.ReadView(rosterDueView{})
	cs := calls{g: g, registry: r, tick: func() uint64 { return now },
		view: func(uint64) behavior.ReadView {
			views++
			return sharedView
		},
		submit: func(string, []behavior.Command) error { return nil },
		emit:   func(run func()) { run() }}
	s, err := newTail(sched.Wrap("base", PhaseBehavior, func() {}), cs.systems(""))
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		name string
		tick uint64
		want int
	}{
		{"no-due", 1, 0}, // IDs 1..100; none matches ID 149
		{"due", 149, 7},  // exactly ID 1 is due in each slot
	} {
		now = sample.tick
		views, got = 0, got[:0]
		s.Pass(true, now)
		if views != sample.want || len(got) != sample.want {
			t.Fatalf("%s: reads=%d callbacks=%d, want %d", sample.name, views, len(got), sample.want)
		}
		// Prewarm the result slice and measure allocations over the same
		// single scheduler pass. Nothing from the sample escapes the call.
		allocs := testing.AllocsPerRun(200, func() {
			got = got[:0]
			s.Pass(true, now)
		})
		durations := make([]time.Duration, 1000)
		for i := range durations {
			got = got[:0]
			start := time.Now()
			s.Pass(true, now)
			durations[i] = time.Since(start)
		}
		slices.Sort(durations)
		t.Logf("NATIVE_STAGGER_SCHED_ONLY population=100 slots=7 mode=%s run=%d read=%d due=%d allocs/pass=%.2f p50=%s p95=%s", sample.name,
			sample.want, sample.want, sample.want, allocs, durations[len(durations)/2], durations[len(durations)*95/100])
	}
}

// Refused native ScopePawn due commands must not partly commit state or
// enqueue gameplay commands; the optimization must keep Registry.Due's gate.
type rejectedNativePawnDue struct{ periodic, restored int }

func (*rejectedNativePawnDue) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: "test.reject-native", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		Cadences:     []behavior.Cadence{{Name: "pawn", Scope: behavior.ScopePawn, Interval: 1, Stagger: true}}}
}
func (p *rejectedNativePawnDue) OnDue(c behavior.DueContext) (behavior.Proposal, error) {
	if c.Reason == behavior.DueRestored {
		p.restored++
		return behavior.Proposal{}, nil
	}
	p.periodic++
	return behavior.Proposal{State: []byte("not committed"), Commands: []behavior.Command{{Kind: behavior.FireIncident, Name: "unapproved", MapSet: true}}}, nil
}

func TestNativeStaggerPeriodicDuePreservesAtomicRollback(t *testing.T) {
	g := game.New(game.Config{Seed: 322, Width: 32, Height: 22})
	if _, err := g.SpawnNamedPawn(5, 5, "Ada"); err != nil {
		t.Fatal(err)
	}
	p := &rejectedNativePawnDue{}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		g.Step(1)
		if p.restored != 1 || p.periodic != i || len(h.Failures()) != 1 {
			t.Fatalf("tick %d restore=%d periodic=%d failures=%+v", i, p.restored, p.periodic, h.Failures())
		}
		if got := h.Export(); len(got) != 1 || len(got[0].Data) != 0 {
			t.Fatalf("tick %d refused native pawn due committed state: %+v", i, got)
		}
	}
}

// Replacing the loaded module set must remove its native scheduler slots,
// not merely skip provider calls while continuing to materialize reads.
func TestNativeStaggerUnloadedModuleHasNoIdleOrDueSideEffects(t *testing.T) {
	g := game.New(game.Config{Seed: 323, Width: 32, Height: 22})
	if _, err := g.SpawnNamedPawn(5, 5, "Ada"); err != nil {
		t.Fatal(err)
	}
	var got []sysCall
	p := sysProvider{manifest: behavior.Manifest{ID: "test.unload-native", StateVersion: 1,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands},
		Cadences:     []behavior.Cadence{{Name: "pawn", Scope: behavior.ScopePawn, Interval: 1, Stagger: true}}}, calls: &got}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(2)
	before := len(got)
	if before < 2 {
		t.Fatalf("loaded native due never fired: %+v", got)
	}
	if _, err := attachProviders(g); err != nil {
		t.Fatal(err)
	}
	h.invalidateTickProbe()
	g.Step(10)
	if len(got) != before || h.onTickRead != nil {
		t.Fatalf("unloaded native module retained callbacks=%d read=%v", len(got)-before, h.onTickRead)
	}
}
