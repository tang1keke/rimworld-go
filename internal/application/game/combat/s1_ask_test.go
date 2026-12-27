// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"math/rand/v2"
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/combat/cover"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/sim/entity"
)

// TestS1InterceptChanceIsTheRollThatStopsTheShot fires past people who stand
// and lie on random cells: the chance is the lowest roll that lets the shot on.
func TestS1InterceptChanceIsTheRollThatStopsTheShot(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(3, 4))
	met := 0
	for range 300 {
		f := newFake(40, 10)
		f.pawn(1, 2, 5, weapon.Rifle)
		f.raider(2, 30, 5, weapon.Club)
		for id := entity.EntityID(3); id < 6; id++ {
			f.pawn(id, 5+r.IntN(4)*6, 5, weapon.Club)
			f.lying[id] = r.IntN(2) == 0
		}
		c := f.ruled(ffRules{f, r.IntN(101)})
		x := 5 + r.IntN(4)*6
		sh := rifleShot(1, 2, 2, 5, 30, 5, true)
		v, downed, ok := S1Interceptor(c.Shots, x, 5, 1, 0)
		if w, d, o := c.Shots.interceptor(x, 5, 1); w != v || d != downed || o != ok {
			t.Fatalf("interceptor %d %v %v, the core has %d %v %v", v, downed, ok, w, d, o)
		}
		if !ok {
			continue
		}
		chance := S1InterceptChance(c.Shots, &sh, x, 5, v, downed)
		if chance > 0 {
			met++
			if stopped, _ := passes(f, c, sh, x, 5, chance-1); !stopped {
				t.Fatalf("roll %d did not stop the shot at chance %d", chance-1, chance)
			}
		}
		if stopped, _ := passes(f, c, sh, x, 5, chance); stopped {
			t.Fatalf("roll %d stopped the shot at chance %d", chance, chance)
		}
		if _, _, ok := S1Interceptor(c.Shots, x, 5, 1, v); ok && f.count(x, 5) == 1 {
			t.Fatal("the one who left still stands in the way")
		}
	}
	if met < 50 {
		t.Fatalf("only %d chances to compare", met)
	}
}

type ffRules struct {
	f   *fakeHost
	pct int
}

func (r ffRules) Colonist(id entity.EntityID) bool { return r.f.pawns[id] }
func (r ffRules) FriendlyFirePct() int             { return r.pct }

func (f *fakeHost) count(x, y int) (n int) {
	for id, p := range f.pos {
		if id != 1 && p == [2]int{x, y} {
			n++
		}
	}
	return n
}

// TestS1FlightRunsWhereTheGuardRuns asks first and then lets the guard act.
func TestS1FlightRunsWhereTheGuardRuns(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(5, 6))
	ran := 0
	for range 200 {
		f := newFake(40, 40)
		x, y := 10+r.IntN(20), 10+r.IntN(20)
		f.pawn(1, x, y, 0)
		fx, fy := x+2+r.IntN(5), y+r.IntN(5)-2
		f.raider(9, fx, fy, weapon.Club)
		for range 120 {
			if p := [2]int{r.IntN(40), r.IntN(40)}; p != [2]int{x, y} && p != [2]int{fx, fy} {
				f.rock[p] = true
			}
		}
		c := f.combat()
		primary := Seen{ID: 9, X: fx, Y: fy}
		to, moves := S1Flight(c.Guard, 1, job.Record{}, x, y, primary, false, f.now)
		if len(f.jobs) != 0 {
			t.Fatal("the question sent somebody")
		}
		c.Guard.runFlight(1, job.Record{}, x, y, primary, false, f.now)
		j, started := f.jobs[1]
		if started != moves || moves && (j.TX != to.X || j.TY != to.Y) {
			t.Fatalf("said %v %v, the guard did %v (%d, %d)", to, moves, started, j.TX, j.TY)
		}
		if moves {
			ran++
		}
	}
	if ran < 50 {
		t.Fatalf("only %d ran", ran)
	}
}

// TestS1ReadSightLeavesTheRefreshToTheTick: a read sees a chunk that lies
// there now; the core's own list and its due time stay.
func TestS1ReadSightLeavesTheRefreshToTheTick(t *testing.T) {
	t.Parallel()
	f := newFake(20, 20)
	c := f.combat()
	if c.Sight.CoverAt(4, 4) != cover.None {
		t.Fatal("something lies there")
	}
	at := c.Sight.chunkAt
	f.chunks = [][2]int{{4, 4}}
	if S1ReadSight(c.Sight).CoverAt(4, 4) != cover.None {
		t.Error("the core still goes by its list, the read does not")
	}
	f.now += chunkEvery
	loose := func(x, y int) bool { return x == 4 && y == 4 }
	for _, p := range [][2]int{{4, 4}, {5, 5}} {
		want := S1ReadSight(c.Sight).CoverAt(p[0], p[1])
		if got := S1CoverAt(c.Sight, p[0], p[1], loose); got != want {
			t.Errorf("cell %v: %v, the whole list says %v", p, got, want)
		}
	}
	if c.Sight.chunkAt != at || len(c.Sight.chunks) != 0 {
		t.Error("the read refreshed the core's list")
	}
	if c.Sight.CoverAt(4, 4) != cover.Chunk {
		t.Error("the tick does not see it")
	}
}
