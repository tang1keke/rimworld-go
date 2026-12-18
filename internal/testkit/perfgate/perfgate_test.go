// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package perfgate

import (
	"fmt"
	"testing"
)

// recorder observes Skip instead of ending the test.
type recorder struct {
	testing.TB
	skips []string
}

func (r *recorder) Helper()                     {}
func (r *recorder) Skip(args ...any)            { r.skips = append(r.skips, fmt.Sprint(args...)) }
func (r *recorder) Skipf(f string, args ...any) { r.skips = append(r.skips, fmt.Sprintf(f, args...)) }

func TestRaceMatchesBuild(t *testing.T) {
	if Race != wantRace {
		t.Fatalf("Race = %v, want %v", Race, wantRace)
	}
}

func TestGates(t *testing.T) {
	const timingMsg = "wall-clock budget: set RIMWORLD_TIMING=1 (not under -short or -race)"
	const scaleMsg = "heavy fixture: set RIMWORLD_SCALE=1 (not under -short)"
	short := testing.Short()
	cases := []struct {
		name       string
		env        string
		set        bool
		wantTiming bool // skip expected
		wantScale  bool
	}{
		{"unset", "", false, true, true},
		{"one", "1", true, short || Race, short},
		{"true", "true", true, true, true},
		{"zero", "0", true, true, true},
		{"empty", "", true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, g := range []struct {
				env  string
				run  func(testing.TB)
				want bool
				msg  string
			}{
				{TimingEnv, Timing, tc.wantTiming, timingMsg},
				{ScaleEnv, Scale, tc.wantScale, scaleMsg},
			} {
				// Clear both, then set only the gate under test.
				t.Setenv(TimingEnv, "")
				t.Setenv(ScaleEnv, "")
				if tc.set {
					t.Setenv(g.env, tc.env)
				}
				r := &recorder{TB: t}
				g.run(r)
				if g.want {
					if len(r.skips) != 1 || r.skips[0] != g.msg {
						t.Errorf("%s: skips = %q, want exactly [%q]", g.env, r.skips, g.msg)
					}
				} else if len(r.skips) != 0 {
					t.Errorf("%s: unexpected skip %q", g.env, r.skips)
				}
			}
		})
	}
}
