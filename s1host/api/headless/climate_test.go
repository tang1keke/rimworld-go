// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"testing"

	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/world/temperature"
)

func TestClimateWarmestDayIsDay60ForStartAndColony(t *testing.T) {
	cal := CalendarPolicy{DaysPerQuadrum: 60, Revision: 1}
	callerClimate := Climate{YearMean: 160, Amplitude: 110, DaySwing: 40, PeakDay: 60}

	cases := []struct {
		name string
		cfg  Config
	}{
		{
			name: "Start",
			cfg: Config{
				Seed:       11,
				Width:      80,
				Height:     80,
				StartNames: []string{"Kotone", "Misuzu"},
				Start:      &Start{Scenario: "broken_hull", Storyteller: "steady"},
				Calendar:   cal,
				Climate:    &callerClimate,
			},
		},
		{
			name: "Colony",
			cfg: Config{
				Seed:     11,
				Width:    64,
				Height:   64,
				Colony:   true,
				Calendar: cal,
				Climate:  &callerClimate,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := New(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			// Caller's Climate struct must not be modified.
			if callerClimate.Calendar != (CalendarPolicy{}) {
				t.Fatalf("caller Climate.Calendar mutated to %+v", callerClimate.Calendar)
			}
			cl := s.m.Climate()
			if cl.PeakDay != 60 || cl.Calendar != cal {
				t.Fatalf("climate = %+v, want PeakDay=60 Calendar=%+v", cl, cal)
			}
			var bestTemp temperature.Temp
			bestDay := -1
			ties := 0
			for day := range 240 {
				temp := cl.DailyMean(clock.Tick(day * clock.TicksPerDay))
				if bestDay == -1 || temp > bestTemp {
					bestTemp, bestDay, ties = temp, day, 1
				} else if temp == bestTemp {
					ties++
				}
			}
			if bestDay != 60 || ties != 1 {
				t.Fatalf("warmest day = %d (ties=%d, temp=%d), want unique day 60", bestDay, ties, bestTemp)
			}
			if got, want := s.World().OutdoorTemp, int(cl.Outdoor(clock.Tick(s.Tick()))); got != want {
				t.Fatalf("World.OutdoorTemp = %d, want %d", got, want)
			}
		})
	}
}
