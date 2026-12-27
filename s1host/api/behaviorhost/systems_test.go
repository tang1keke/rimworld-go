// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"slices"
	"testing"

	"rimworld-go/internal/application/game/sched"
	"rimworld-go/pkg/behavior"
)

// sysView is two maps with colonists, a stranger and buildings.
type sysView struct{ built *int }

func (v sysView) Tick() uint64                              { return 0 }
func (v sysView) MapIDs() []uint32                          { return []uint32{1, 2} }
func (v sysView) Map(uint32) (behavior.MapInfo, bool)       { return behavior.MapInfo{}, false }
func (v sysView) Probe() behavior.Probe                     { return nil }
func (v sysView) ItemIDs(uint32) []uint64                   { return nil }
func (v sysView) Item(uint32, uint64) (behavior.Item, bool) { return behavior.Item{}, false }
func (v sysView) VisitGroups(uint32) []behavior.VisitGroup  { return nil }
func (v sysView) Pawn(_ uint32, id uint64) (behavior.Pawn, bool) {
	return behavior.Pawn{ID: id, Colonist: id != 13, Alive: true}, true
}
func (v sysView) PawnIDs(m uint32) []uint64 {
	if m == 1 {
		return []uint64{10, 11, 12, 13}
	}
	return []uint64{20}
}
func (v sysView) BuildingIDs(m uint32) []uint64 {
	if m == 1 {
		return []uint64{100, 101}
	}
	return nil
}
func (v sysView) Building(uint32, uint64) (behavior.Building, bool) {
	return behavior.Building{}, false
}

type sysCall struct {
	Tick, Entity uint64
	Map          uint32
	Name         string
}

type sysProvider struct {
	manifest behavior.Manifest
	calls    *[]sysCall
}

func (p sysProvider) Manifest() behavior.Manifest { return p.manifest }
func (p sysProvider) Propose(behavior.ReadView, []byte) (behavior.Proposal, error) {
	*p.calls = append(*p.calls, sysCall{Name: "propose"})
	return behavior.Proposal{}, nil
}
func (p sysProvider) OnDue(c behavior.DueContext) (behavior.Proposal, error) {
	*p.calls = append(*p.calls, sysCall{c.Tick, c.EntityID, c.MapID, c.Cadence})
	return behavior.Proposal{}, nil
}

// runSystems registers one provider with every and cadences, turns its slots
// into scheduler systems and runs the scheduler for ticks ticks.
func runSystems(t *testing.T, ticks uint64, every uint64, cs ...behavior.Cadence) (calls []sysCall, built int, order string) {
	t.Helper()
	r := behavior.NewRegistry()
	m := behavior.Manifest{ID: "test.sys", StateVersion: 1, EveryTicks: every, Cadences: cs,
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}
	if err := r.Register(sysProvider{manifest: m, calls: &calls}); err != nil {
		t.Fatal(err)
	}
	var tick uint64
	c := calls0(r, &tick, &built)
	systems := c.systems("")
	s, err := newTail(sched.Wrap("base", PhaseBehavior, func() {}), systems)
	if err != nil {
		t.Fatal(err)
	}
	for tick = range ticks {
		s.Pass(true, tick)
	}
	for _, st := range s.Snapshot() {
		order += st.Name + " "
	}
	return calls, built, order
}

func calls0(r *behavior.Registry, tick *uint64, built *int) calls {
	return calls{registry: r, tick: func() uint64 { return *tick },
		view:   func(uint64) behavior.ReadView { *built++; return sysView{} },
		submit: func(string, []behavior.Command) error { return nil },
		emit:   func(run func()) { run() }}
}

func ticksOf(calls []sysCall) (out []uint64) {
	for _, c := range calls {
		out = append(out, c.Tick)
	}
	return out
}

// An unstaggered map cadence is the scheduler's Every: due on its interval
// only, once per map, and no view is built between.
func TestUnstaggeredMapCadenceRunsOnItsIntervalOnly(t *testing.T) {
	calls, built, _ := runSystems(t, 20, 0, behavior.Cadence{Name: "m", Scope: behavior.ScopeMap, Interval: 5})
	if want := []uint64{0, 0, 5, 5, 10, 10, 15, 15}; !slices.Equal(ticksOf(calls), want) {
		t.Fatalf("map cadence ticks %v, want %v (both maps, in order)", ticksOf(calls), want)
	}
	if built != 4 {
		t.Fatalf("view built %d times, want 4 (only on due ticks)", built)
	}
}

// A staggered pawn cadence is cadence.Due: (tick+id)%interval == 0, for
// colonists only.
func TestStaggeredPawnCadenceIsTheGamesOwnNowPlusIDCadence(t *testing.T) {
	calls, _, _ := runSystems(t, 300, 0, behavior.Cadence{Name: "needs", Scope: behavior.ScopePawn, Interval: behavior.IntervalNeeds, Stagger: true})
	per := map[uint64][]uint64{}
	for _, c := range calls {
		per[c.Entity] = append(per[c.Entity], c.Tick)
		if (c.Tick+c.Entity)%behavior.IntervalNeeds != 0 {
			t.Fatalf("pawn %d called at %d, not (tick+id)%%150==0", c.Entity, c.Tick)
		}
	}
	if _, ok := per[13]; ok {
		t.Fatal("a stranger was called by a per-colonist cadence")
	}
	for _, id := range []uint64{10, 11, 12, 20} {
		if len(per[id]) != 2 || per[id][1]-per[id][0] != behavior.IntervalNeeds {
			t.Fatalf("pawn %d ticks %v, want two, 150 apart", id, per[id])
		}
	}
}

// An offset moves an unstaggered cadence's ticks.
func TestCadenceOffsetMovesItsTicks(t *testing.T) {
	calls, _, _ := runSystems(t, 12, 0, behavior.Cadence{Name: "m", Scope: behavior.ScopeMap, Interval: 5, Offset: 2})
	if want := []uint64{3, 3, 8, 8}; !slices.Equal(ticksOf(calls), want) {
		t.Fatalf("ticks %v, want %v", ticksOf(calls), want)
	}
}

// An entity cadence walks the kind's ids in order; Propose is a system with
// EveryTicks as its Every, before the cadences of its provider.
func TestEntityCadenceAndProposeShareOneOrder(t *testing.T) {
	calls, _, order := runSystems(t, 4, 2, behavior.Cadence{Name: "b", Scope: behavior.ScopeEntity, Kind: "building", Interval: 4})
	if order != "base test.sys/propose test.sys/b " {
		t.Fatalf("order %q", order)
	}
	want := []sysCall{{Name: "propose"}, {0, 100, 1, "b"}, {0, 101, 1, "b"}, {Name: "propose"}}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls %+v, want %+v", calls, want)
	}
}

// Sparse IDs do not make a cadence scan all IDs between zero and the
// highest ID, and the dispatch order is the lister's order.
type sparseView struct{ sysView }

func (sparseView) BuildingIDs(uint32) []uint64 {
	const high = uint64(1 << 48)
	return []uint64{high, high - 30}
}

func TestStaggeredEntityCadenceKeepsSparseListerOrder(t *testing.T) {
	const high = uint64(1 << 48)
	var got []uint64
	cd := behavior.Cadence{Name: "build", Scope: behavior.ScopeEntity, Kind: "building", Interval: 30,
		Offset: (30 - high%30) % 30, Stagger: true}
	runMap(sparseView{}, cd, 0, 1, func(_ uint32, id uint64) { got = append(got, id) })
	if want := []uint64{high, high - 30}; !slices.Equal(got, want) {
		t.Fatalf("sparse building cadence %v, want %v", got, want)
	}
}

type scopedWakeSysProvider struct{ sysProvider }

func (p scopedWakeSysProvider) CadenceReady(_ string, tick uint64) bool {
	return tick == 7 || tick == 15
}
func (p scopedWakeSysProvider) CadenceMapReady(_ string, tick uint64, mapID uint32) bool {
	return tick == 7 && mapID == 2 || tick == 15 && mapID == 1
}

func TestScopedWakeSchedulerSkipsQuietViewsAndUnrelatedMaps(t *testing.T) {
	r := behavior.NewRegistry()
	var got []sysCall
	p := scopedWakeSysProvider{sysProvider{manifest: behavior.Manifest{ID: "test.sys", StateVersion: 1,
		Cadences:     []behavior.Cadence{{Name: "m", Scope: behavior.ScopeMap, Interval: 1}},
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}}, calls: &got}}
	if err := r.Register(p); err != nil {
		t.Fatal(err)
	}
	var tick uint64
	var built int
	c := calls0(r, &tick, &built)
	s, err := newTail(sched.Wrap("base", PhaseBehavior, func() {}), c.systems(""))
	if err != nil {
		t.Fatal(err)
	}
	for tick = range uint64(20) {
		s.Pass(true, tick)
	}
	want := []sysCall{{Tick: 7, Map: 2, Name: "m"}, {Tick: 15, Map: 1, Name: "m"}}
	if built != 2 || !slices.Equal(got, want) {
		t.Fatalf("built %d callbacks %v want %v", built, got, want)
	}
}
