// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/scenario"
	"rimworld-go/internal/domain/sim/component"
)

// AC-7 (#23): no per-tick phase touches a whole watched world set more
// often than once per 60 ticks, outside scanAllowlist. A full-scan tick is
// a tick on which one phase's visits to a store (component.Probe: Get,
// Has, Ref lookups and All/AnyRef entries) reach that store's Len.
const (
	scanWindow   = 1200 // ticks watched
	scanEvery    = 60   // the slowest allowed whole-set cadence
	scanMinLen   = 40   // each watched set at least this big, or the test is vacuous
	scanSettle   = 300  // ticks stepped before watching
	scanReported = scanWindow / 2
)

// scanAllow is a known whole-set scan: it may exceed the budget until its
// ref is fixed. The list only shrinks: an entry that no longer trips fails
// the test (the stale check), so a fix must remove it.
type scanAllow struct{ phase, store, ref, reason string }

var scanAllowlist = []scanAllow{
	{"animals", "animals", "GAR-010, #534",
		"phaseAnimals ranges every animal id each tick (animals.go:101)"},
	{"movement", "motion", "GAR-010, #534",
		"phaseMovement reads every mover's motion record each tick (tick.go:1644-1645, motionOf motion_store.go:48)"},
	{"movement", "animals", "finding (run 20261130-1713, #23)",
		"occupancy rebuild walks every animal every 15 ticks and when dirty (occupancy.go:171-181: standing, partner); due animals Ref (tick.go:1650 -> animals.go:306)"},
	{"ai", "buildings", "finding (run 20261130-1713, #23)",
		"work assignment walks every building id: craft/shop.go:33 (Shop.Assign), orders/basic.go:22 (assignCasket)"},
	{"ai", "animals", "finding (run 20261130-1713, #23)",
		"work assignment walks every animal: rope.go:79 (assignRope); AnyLive walks handling.go:101,104, combat_host.go:313, train_animals.go:79, vet_animals.go:41"},
}

// scanTally counts full-scan ticks per (phase, store).
type scanTally struct {
	phases, stores []string
	full           [][]int    // [phase][store] full-scan ticks
	visits         [][]uint64 // [phase][store] visits over the window
	tick           [][]uint64 // [phase][store] visits on the current tick
}

func newScanTally(phases, stores []string) *scanTally {
	t := &scanTally{phases: phases, stores: stores}
	for range phases {
		t.full = append(t.full, make([]int, len(stores)))
		t.visits = append(t.visits, make([]uint64, len(stores)))
		t.tick = append(t.tick, make([]uint64, len(stores)))
	}
	return t
}

// add attributes n visits to store s by phase p on the current tick.
func (t *scanTally) add(p, s int, n uint64) { t.tick[p][s] += n }

// endTick closes a tick: a phase whose visits reached a non-empty store's
// size (lens, read at the tick's end) scanned it whole.
func (t *scanTally) endTick(lens []int) {
	for p := range t.tick {
		for s, n := range t.tick[p] {
			if lens[s] > 0 && n >= uint64(lens[s]) {
				t.full[p][s]++
			}
			t.visits[p][s] += n
			t.tick[p][s] = 0
		}
	}
}

// checkScans is the pure verdict over a window: one error per unlisted
// pair above window/every full-scan ticks, and one per stale allowlist
// entry; notes lists every pair above the budget, with its count.
func checkScans(t *scanTally, window int, allow []scanAllow, lens []int) (errs, notes []string) {
	limit := window / scanEvery
	listed := map[[2]string]bool{}
	for _, a := range allow {
		listed[[2]string{a.phase, a.store}] = false
	}
	for p, phase := range t.phases {
		for s, store := range t.stores {
			n := t.full[p][s]
			if n <= limit {
				continue
			}
			key := [2]string{phase, store}
			note := fmt.Sprintf("%s/%s: %d full-scan ticks in %d (budget %d, Len %d)", phase, store, n, window, limit, lens[s])
			if n <= scanReported {
				note += " [intermittent: between W/60 and W/2]"
			}
			notes = append(notes, note)
			if _, ok := listed[key]; ok {
				listed[key] = true
				continue
			}
			errs = append(errs, fmt.Sprintf("phase %q scans store %q whole on %d of %d ticks (budget %d, Len %d)", phase, store, n, window, limit, lens[s]))
		}
	}
	for _, a := range allow {
		if !listed[[2]string{a.phase, a.store}] {
			errs = append(errs, fmt.Sprintf("stale allowlist entry %s/%s: remove it", a.phase, a.store))
		}
	}
	return errs, notes
}

func TestNoFullScans(t *testing.T) {
	if !component.Probing {
		t.Skip("store probes count only in -race builds (component.Probing)")
	}
	game.SetIndexSelfCheck(false) // the self-check is a debug scan of every index
	t.Cleanup(func() { game.SetIndexSelfCheck(true) })
	g, _, err := scenario.Build(1, 120, 120, scenario.MinColonists)
	if err != nil {
		t.Fatal(err)
	}
	twin, _, err := scenario.Build(1, 120, 120, scenario.MinColonists) // never probed
	if err != nil {
		t.Fatal(err)
	}
	g.Step(scanSettle)

	watched := game.WatchScans(g)
	t.Cleanup(func() { game.UnwatchScans(g) })
	stores := make([]string, len(watched))
	lens := make([]int, len(watched))
	for i, w := range watched {
		stores[i], lens[i] = w.Name, w.Len()
		if lens[i] < scanMinLen {
			t.Fatalf("store %s holds %d (< %d): the test would be vacuous", w.Name, lens[i], scanMinLen)
		}
	}
	phases := game.Phases()
	phaseAt := make(map[string]int, len(phases))
	for i, p := range phases {
		phaseAt[p] = i
	}
	tally := newScanTally(phases, stores)
	last, cur := make([]uint64, len(watched)), make([]uint64, len(watched))
	unknown := ""
	// Each phase's visits are the probe deltas since the previous phase.
	// Step's own work between ticks (map requests, after the last phase)
	// lands on the next tick's first phase, "commands".
	g.SetPhaseObserver(func(phase string, _ time.Duration) {
		p, ok := phaseAt[phase]
		if !ok {
			unknown = phase
			return
		}
		for i := range watched {
			cur[i] = watched[i].Probe.Visits()
			tally.add(p, i, cur[i]-last[i])
			last[i] = cur[i]
		}
	})
	t.Cleanup(func() { g.SetPhaseObserver(nil) })
	for range scanWindow {
		g.Step(1)
		for i, w := range watched {
			lens[i] = w.Len()
		}
		tally.endTick(lens)
	}
	if unknown != "" {
		t.Fatalf("observer saw unknown phase %q", unknown)
	}
	twin.Step(scanSettle + scanWindow)
	if g.StateHash() != twin.StateHash() {
		t.Fatal("the probed game diverged from its unprobed twin: the probe is not observation only")
	}
	for _, w := range watched {
		if w.Probe.Visits() == 0 {
			t.Errorf("store %s: no visit in %d ticks (probe detached?)", w.Name, scanWindow)
		}
	}
	t.Log(scanTable(tally, lens))
	errs, notes := checkScans(tally, scanWindow, scanAllowlist, lens)
	for _, n := range notes {
		t.Log("over budget:", n)
	}
	for _, e := range errs {
		t.Error(e)
	}
}

// scanTable is the per-(phase, store) log: full-scan ticks/visits, for
// every phase that visited a watched store.
func scanTable(t *scanTally, lens []int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "full-scan ticks/visits over %d ticks; Len at end:", scanWindow)
	for s, name := range t.stores {
		fmt.Fprintf(&b, " %s=%d", name, lens[s])
	}
	for p, phase := range t.phases {
		line, any := fmt.Sprintf("\n  %-10s", phase), false
		for s, name := range t.stores {
			if t.visits[p][s] > 0 {
				line += fmt.Sprintf(" %s=%d/%d", name, t.full[p][s], t.visits[p][s])
				any = true
			}
		}
		if any {
			b.WriteString(line)
		}
	}
	return b.String()
}

// TestScanCheckerFlagsEveryTickScan: the checker flags a whole-set scan on
// every tick and on every 30th tick, and passes one every 60 ticks and a
// 1/60 bucket per tick; an allowlisted pair passes only while it trips.
func TestScanCheckerFlagsEveryTickScan(t *testing.T) {
	const size = 120
	lens := []int{size}
	run := func(perTick func(tick int) uint64, allow []scanAllow) []string {
		tally := newScanTally([]string{"ai"}, []string{"items"})
		for tick := range scanWindow {
			tally.add(0, 0, perTick(tick))
			tally.endTick(lens)
		}
		errs, _ := checkScans(tally, scanWindow, allow, lens)
		return errs
	}
	every := func(n int) func(int) uint64 {
		return func(tick int) uint64 {
			if tick%n == 0 {
				return size
			}
			return 0
		}
	}
	bucket := func(int) uint64 { return size / scanEvery }
	listed := []scanAllow{{phase: "ai", store: "items", ref: "test", reason: "test"}}
	cases := []struct {
		name  string
		scan  func(int) uint64
		allow []scanAllow
		fail  string
	}{
		{"every tick", every(1), nil, `phase "ai" scans store "items" whole on 1200 of 1200 ticks`},
		{"every 30th tick", every(30), nil, `whole on 40 of 1200 ticks`},
		{"every 60th tick", every(60), nil, ""},
		{"1/60 bucket per tick", bucket, nil, ""},
		{"listed and tripping", every(1), listed, ""},
		{"listed but fixed", bucket, listed, "stale allowlist entry ai/items: remove it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := run(c.scan, c.allow)
			if c.fail == "" {
				if len(errs) != 0 {
					t.Fatalf("flagged: %v", errs)
				}
				return
			}
			if len(errs) != 1 || !strings.Contains(errs[0], c.fail) {
				t.Fatalf("errors %v, want one containing %q", errs, c.fail)
			}
		})
	}
}
