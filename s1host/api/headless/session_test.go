// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless_test

import (
	"bytes"
	"sync"
	"testing"

	"rimworld-go/api/headless"
)

func TestSlice1BrokenHullSaveLoadAndDeterminism(t *testing.T) {
	cal := headless.CalendarPolicy{DaysPerQuadrum: 60, Revision: 1}
	cl := &headless.Climate{YearMean: 160, Amplitude: 110, DaySwing: 40, PeakDay: 60}
	cfg := headless.Config{
		Seed:       11,
		Width:      250,
		Height:     250,
		StartNames: []string{"Kotone", "Misuzu"},
		Start: &headless.Start{
			Scenario:    "broken_hull",
			Storyteller: "steady",
			MapSize:     250,
		},
		Calendar: cal,
		Climate:  cl,
	}

	s, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := s.MapSize(); w != 250 || h != 250 {
		t.Fatalf("MapSize = (%d, %d), want (250, 250)", w, h)
	}
	if got := s.Calendar(); got.QuadrumDays() != 60 {
		t.Fatalf("Calendar = %+v, want 60-day quadrum", got)
	}
	if err := s.Step(2500); err != nil {
		t.Fatal(err)
	}
	beforeReads := s.StateHash()
	res := s.Residents()
	if len(res) != 2 || res[0].Name != "Kotone" || res[1].Name != "Misuzu" {
		t.Fatalf("Residents = %+v, want Kotone then Misuzu", res)
	}
	if s.World().TerrainW != 250 {
		t.Fatalf("World.TerrainW = %d, want 250", s.World().TerrainW)
	}
	if s.StateHash() != beforeReads {
		t.Fatalf("read models mutated StateHash: %x != %x", s.StateHash(), beforeReads)
	}

	var buf bytes.Buffer
	if err := s.Save(&buf, "slice1"); err != nil {
		t.Fatal(err)
	}
	info, err := headless.ReadSaveInfo(bytes.NewReader(buf.Bytes()))
	if err != nil || !headless.SupportedSaveVersion(info.Version) || info.Version != headless.SaveVersion {
		t.Fatalf("ReadSaveInfo = %+v err=%v", info, err)
	}
	loaded, err := headless.Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.StateHash() != s.StateHash() || loaded.Tick() != s.Tick() {
		t.Fatalf("loaded hash/tick = %x/%d, want %x/%d", loaded.StateHash(), loaded.Tick(), s.StateHash(), s.Tick())
	}

	for _, x := range []*headless.Session{s, loaded} {
		if err := x.Step(600); err != nil {
			t.Fatal(err)
		}
	}
	if loaded.StateHash() != s.StateHash() {
		t.Fatalf("post-load divergence: %x != %x", loaded.StateHash(), s.StateHash())
	}

	second, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Step(3100); err != nil {
		t.Fatal(err)
	}
	if second.StateHash() != s.StateHash() {
		t.Fatalf("same seed hash = %x, want %x", second.StateHash(), s.StateHash())
	}
}

func TestErrorMessagesMatchSource(t *testing.T) {
	s, err := headless.New(headless.Config{Seed: 3, Width: 16, Height: 10})
	if err != nil {
		t.Fatal(err)
	}

	// Wrong step counts.
	for _, tc := range []struct {
		n    int
		want string
	}{
		{-1, "invalid step count -1"},
		{60001, "invalid step count 60001"},
	} {
		err := s.Step(tc.n)
		if err == nil || err.Error() != tc.want {
			t.Fatalf("Step(%d) err = %v, want %q", tc.n, err, tc.want)
		}
	}
	var nilSession *headless.Session
	if err := nilSession.Step(1); err == nil || err.Error() != "invalid step count 1" {
		t.Fatalf("nil.Step(1) err = %v, want %q", err, "invalid step count 1")
	}

	// Wrong schedule activity at an hour.
	var badGrid [24]uint8
	badGrid[5] = 4
	_, err = headless.New(headless.Config{
		Seed: 1, Width: 16, Height: 10, InitialSchedule: &badGrid,
	})
	wantHour := "initial schedule hour 5: invalid activity 4"
	if err == nil || err.Error() != wantHour {
		t.Fatalf("InitialSchedule err = %v, want %q", err, wantHour)
	}

	// Wrong founder names and counts.
	for _, tc := range []struct {
		name string
		cfg  headless.Config
		want string
	}{
		{
			name: "empty founder name on Colony",
			cfg:  headless.Config{Seed: 1, Width: 64, Height: 64, Colony: true, StartNames: []string{""}},
			want: "founder name 1 is empty",
		},
		{
			name: "whitespace second founder name on Start",
			cfg:  headless.Config{Seed: 1, Width: 64, Height: 64, Start: &headless.Start{}, StartNames: []string{"Ada", "  "}},
			want: "founder name 2 is empty",
		},
		{
			name: "founder count mismatch",
			cfg:  headless.Config{Seed: 1, Width: 80, Height: 80, Start: &headless.Start{Colonists: 3}, StartNames: []string{"Kotone", "Misuzu"}},
			want: "founder names count 2 does not match starting colonists 3",
		},
		{
			name: "unknown scenario",
			cfg:  headless.Config{Seed: 1, Width: 80, Height: 80, Start: &headless.Start{Scenario: "nope"}},
			want: `unknown scenario "nope"`,
		},
		{
			name: "unknown storyteller",
			cfg:  headless.Config{Seed: 1, Width: 80, Height: 80, Start: &headless.Start{Storyteller: "nope"}},
			want: `unknown storyteller "nope"`,
		},
		{
			name: "too many colonists",
			cfg:  headless.Config{Seed: 1, Width: 80, Height: 80, Start: &headless.Start{Colonists: 11}},
			want: "starting colonists must be between 1 and 10",
		},
		{
			name: "negative colonists",
			cfg:  headless.Config{Seed: 1, Width: 80, Height: 80, Start: &headless.Start{Colonists: -1}},
			want: "starting colonists must be between 1 and 10",
		},
		{
			name: "zero width on empty map",
			cfg:  headless.Config{Seed: 1, Width: 0, Height: 10},
			want: "invalid map size 0x10",
		},
		{
			name: "negative map size on Start",
			cfg:  headless.Config{Seed: 1, Start: &headless.Start{MapSize: -5}},
			want: "invalid map size -5",
		},
		{
			name: "negative calendar days",
			cfg:  headless.Config{Seed: 1, Width: 16, Height: 10, Calendar: headless.CalendarPolicy{DaysPerQuadrum: -1}},
			want: "invalid calendar quadrum days -1",
		},
		{
			name: "start names on empty map",
			cfg:  headless.Config{Seed: 1, Width: 16, Height: 10, StartNames: []string{"Ada"}},
			want: "start names require Colony or Start",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := headless.New(tc.cfg)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("New() err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestInitialScheduleAndColonyStartNames(t *testing.T) {
	var grid [24]uint8
	grid[17] = 2
	grid[23] = 3
	cfg := headless.Config{
		Seed:            1,
		Width:           64,
		Height:          64,
		Colony:          true,
		StartNames:      []string{"Ada", "Bo"},
		InitialSchedule: &grid,
	}
	s, err := headless.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	grid[0] = 1 // caller mutation must not alias the live session.

	check := func(s *headless.Session) {
		t.Helper()
		res := s.Residents()
		if len(res) != 2 || res[0].Name != "Ada" || res[1].Name != "Bo" {
			t.Fatalf("Residents = %+v, want Ada then Bo", res)
		}
		for _, p := range res {
			if len(p.Schedule) != 24 {
				t.Fatalf("pawn %s schedule len = %d", p.Name, len(p.Schedule))
			}
			if p.Schedule[0].String() != "anything" || p.Schedule[17].String() != "recreation" || p.Schedule[23].String() != "sleep" {
				t.Fatalf("pawn %s schedule = %v", p.Name, p.Schedule)
			}
		}
	}
	check(s)

	var buf bytes.Buffer
	if err := s.Save(&buf, "schedule"); err != nil {
		t.Fatal(err)
	}
	loaded, err := headless.Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	check(loaded)

	// Drop-pod scenario start also inherits InitialSchedule upon landing.
	var podGrid [24]uint8
	podGrid[10] = 1
	podGrid[22] = 3
	podSess, err := headless.New(headless.Config{
		Seed:            9,
		Width:           80,
		Height:          80,
		Start:           &headless.Start{},
		StartNames:      []string{"Ada", "Bo"},
		InitialSchedule: &podGrid,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := podSess.Step(600); err != nil {
		t.Fatal(err)
	}
	res := podSess.Residents()
	if len(res) != 2 {
		t.Fatalf("pod residents = %d, want 2", len(res))
	}
	for _, p := range res {
		if p.Schedule[0].String() != "anything" || p.Schedule[10].String() != "work" || p.Schedule[22].String() != "sleep" {
			t.Fatalf("pod pawn %s schedule = %v", p.Name, p.Schedule)
		}
	}
}

func TestStartAtDayZeroAndSpawnStanding(t *testing.T) {
	cal := headless.CalendarPolicy{DaysPerQuadrum: 60, Revision: 1}
	cl := &headless.Climate{YearMean: 160, Amplitude: 110, DaySwing: 40, PeakDay: 60}
	s, err := headless.New(headless.Config{
		Seed:       7,
		Width:      80,
		Height:     80,
		StartNames: []string{"Ada", "Bo"},
		Start: &headless.Start{
			Scenario:       "broken_hull",
			Storyteller:    "steady",
			StartAtDayZero: true,
			SpawnStanding:  true,
		},
		Calendar: cal,
		Climate:  cl,
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.Tick() != 8*2500 {
		t.Fatalf("StartAtDayZero initial tick = %d, want %d", s.Tick(), 8*2500)
	}
	if res := s.Residents(); len(res) != 2 || res[0].Name != "Ada" || res[1].Name != "Bo" {
		t.Fatalf("SpawnStanding residents = %+v", res)
	}
	if err := s.Step(120); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := s.Save(&buf, "dayzero"); err != nil {
		t.Fatal(err)
	}
	loaded, err := headless.Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.StateHash() != s.StateHash() {
		t.Fatalf("dayzero save/load hash mismatch: %x != %x", loaded.StateHash(), s.StateHash())
	}

	// Drop-pod StartAtDayZero: pods must land promptly after day 0 morning.
	pods, err := headless.New(headless.Config{
		Seed:       7,
		Width:      80,
		Height:     80,
		StartNames: []string{"Ada", "Bo"},
		Start: &headless.Start{
			Scenario:       "broken_hull",
			Storyteller:    "steady",
			StartAtDayZero: true,
		},
		Calendar: cal,
		Climate:  cl,
	})
	if err != nil {
		t.Fatal(err)
	}
	if pods.Tick() != 8*2500 {
		t.Fatalf("drop-pod StartAtDayZero initial tick = %d, want %d", pods.Tick(), 8*2500)
	}
	if err := pods.Step(600); err != nil {
		t.Fatal(err)
	}
	if res := pods.Residents(); len(res) != 2 {
		t.Fatalf("drop-pod StartAtDayZero residents after 600 ticks = %d, want 2", len(res))
	}
}

func TestPoolDoesNotChangeTheSimulation(t *testing.T) {
	run := func(p *headless.Pool) uint64 {
		s, err := headless.New(headless.Config{Seed: 21, Width: 80, Height: 60, Colony: true, Pool: p})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Step(300); err != nil {
			t.Fatal(err)
		}
		var save bytes.Buffer
		if err := s.Save(&save, "pool"); err != nil {
			t.Fatal(err)
		}
		loaded, err := headless.LoadWithPool(bytes.NewReader(save.Bytes()), p)
		if err != nil {
			t.Fatal(err)
		}
		if err := loaded.Step(200); err != nil {
			t.Fatal(err)
		}
		return loaded.StateHash()
	}
	want := run(nil)
	p := headless.NewPool(4)
	defer p.Close()
	if p.Lanes() != 4 {
		t.Fatalf("Lanes = %d, want 4", p.Lanes())
	}
	var wg sync.WaitGroup
	got := make([]uint64, 3)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = run(p)
		}()
	}
	wg.Wait()
	for i, h := range got {
		if h != want {
			t.Fatalf("session %d on shared pool: hash %x != serial %x", i, h, want)
		}
	}
}
