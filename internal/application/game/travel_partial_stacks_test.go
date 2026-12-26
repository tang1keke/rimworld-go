// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"strconv"
	"strings"
	"testing"

	"rimworld-go/internal/application/game/travel"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/caravan"
)

// Goods lying in several stacks, each smaller than the amount wanted, are
// loaded stack by stack (wiki: Caravan, "members will take what they can").

// partialRig is a world game with plasteel (none of it there before) in
// small stacks around the free patch at (x, y).
type partialRig struct {
	g         *Game
	x, y      int
	picks     string // the load list's "stack:qty" entries
	forbidden entity.EntityID
	claimed   entity.EntityID // half of it is another pawn's
}

// newPartialRig lays one stack of each of qtys, all of them picked, plus a
// spare stack, a forbidden one and one partly claimed by someone else.
func newPartialRig(t *testing.T, qtys ...int) partialRig {
	t.Helper()
	g := worldGame(t)
	if n := g.stockOf(item.Plasteel); n != 0 {
		t.Fatalf("the start already has %d plasteel", n)
	}
	x, y := ax9Free(t, g)
	r := partialRig{g: g, x: x, y: y}
	var used [][2]int
	lay := func(qty int) entity.EntityID {
		t.Helper()
		for d := 2; d < 12; d++ {
			for cy := y - d; cy <= y+d; cy++ {
			cells:
				for cx := x - d; cx <= x+d; cx++ {
					if !g.dryWalkable(cx, cy) || g.layerBldgAt(cx, cy, construction.LayerObject) != 0 || cy == y && cx >= x && cx <= x+1 {
						continue
					}
					for _, u := range used {
						if u == [2]int{cx, cy} {
							continue cells
						}
					}
					used = append(used, [2]int{cx, cy})
					id, err := g.SpawnStack(item.Plasteel, qty, cx, cy)
					if err != nil {
						continue
					}
					return id
				}
			}
		}
		t.Fatal("no cell for a stack")
		return 0
	}
	r.forbidden, r.claimed = lay(10), lay(10)
	var list []string
	for _, q := range qtys {
		list = append(list, entityStr(lay(q))+":"+strconv.Itoa(q))
	}
	r.picks = strings.Join(list, ",")
	lay(10) // a spare: loading may use it, never on top of the amount wanted
	g.Enqueue(command.Command{Kind: command.SetForbidden, Target: uint64(r.forbidden), Enabled: true})
	if !g.reserve.TryCount(1<<40, r.claimed, 5, 10) {
		t.Fatal("the other pawn's claim failed")
	}
	return r
}

// run steps until done, at most n ticks, with everyone fed and rested. It
// checks every tick that held (what is loaded) plus what loaders carry or
// fetch stays within want and that the forbidden and the claimed stack lie
// untouched. It returns the most loaders seen at work at once.
func (r partialRig) run(t *testing.T, n, want int, held func() int, done func() bool) int {
	t.Helper()
	g, most := r.g, 0
	for i := 0; i < n && !done(); i++ {
		if i%500 == 0 {
			for _, id := range g.pawnIDs {
				g.SetNeeds(id, needs.Full, needs.Full)
			}
		}
		g.Step(1)
		loaders, coming := 0, 0
		for _, id := range g.pawnIDs {
			if j, ok := g.jobs.Get(id); ok && j.Kind == job.LoadPods && j.Active() && j.Count > 0 {
				loaders++
				coming += j.Count
			}
		}
		most = max(most, loaders)
		if h := held(); h+coming > want {
			t.Fatalf("tick %d: %d loaded and %d on the way, %d wanted", i, h, coming, want)
		}
		for _, id := range []entity.EntityID{r.forbidden, r.claimed} {
			if st, ok := g.stacks.Get(id); !ok || st.Qty != 10 || st.Carrier != 0 {
				t.Fatalf("tick %d: stack %d (forbidden %d, claimed %d) was touched: %+v", i, id, r.forbidden, r.claimed, st)
			}
		}
	}
	return most
}

// plasteelIn is the plasteel in h.
func plasteelIn(h travel.Hold) (n int) {
	for _, st := range h.Items {
		if st.Kind == item.Plasteel {
			n += st.Qty
		}
	}
	return n
}

// A caravan that wants 30 of a good lying as 10+10+10 loads all of it, two
// loaders at once, and sets out before the gathering limit.
func TestCaravanLoadsPartialStacks(t *testing.T) {
	t.Parallel()
	r := newPartialRig(t, 10, 10, 10)
	g, ada := r.g, r.g.pawnIDs[0]
	dest := nearDest(t, g)
	buildNow(t, g, construction.HitchingSpot, item.Wood, construction.South, r.x+1, r.y)
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: entityStr(ada) + "," + r.picks, Count: dest})
	g.Step(1)
	c := fleetOf(g).Of(ada)
	if c == nil || !travelOf(g).Gathering(c.C.ID) {
		t.Fatal("the caravan is not gathering")
	}
	cid := c.C.ID
	cargo := func() (n int) {
		if s := g.worldSt.ax9.Export(); s != nil {
			for _, cc := range s.Cargo {
				if cc.Caravan == cid {
					n += plasteelIn(cc.Hold)
				}
			}
		}
		return n
	}
	most := r.run(t, 20000, 30, cargo, func() bool { return !travelOf(g).Gathering(cid) })
	if n := cargo(); n != 30 || travelOf(g).Gathering(cid) {
		t.Fatalf("the caravan loaded %d of 30, still gathering %v", n, travelOf(g).Gathering(cid))
	}
	if most < 2 {
		t.Fatalf("%d loaders at once, want 2", most)
	}
	r.run(t, 12000, 30, cargo, func() bool {
		c := fleetOf(g).At(entity.EntityID(cid))
		return c == nil || c.C.State != caravan.Forming
	})
	if c := fleetOf(g).At(entity.EntityID(cid)); c == nil || c.C.State == caravan.Forming {
		t.Fatalf("the caravan never left: %+v", c)
	}
}

// podsLoad orders list into a pod, runs until want plasteel is in it and
// returns the pod.
func (r partialRig) podsLoad(t *testing.T, list string, want int) (entity.EntityID, int) {
	t.Helper()
	g := r.g
	pod, _ := ax9PodRig(t, g, r.x+1, r.y, 150)
	g.Enqueue(command.Command{Kind: command.LoadPods, Target: uint64(pod), Enabled: true, Name: list})
	held := func() (n int) {
		if s := g.worldSt.ax9.Export(); s != nil {
			for _, h := range s.Holds {
				n += plasteelIn(h.Hold)
			}
		}
		return n
	}
	most := r.run(t, 20000, want, held, func() bool { return held() == want })
	if n := held(); n != want {
		t.Fatalf("the pod holds %d of %d", n, want)
	}
	return pod, most
}

// A pod that wants 30 of a good lying as 10+10+10 gets all of it from two
// loaders at once, and launches.
func TestPodsLoadPartialStacks(t *testing.T) {
	t.Parallel()
	r := newPartialRig(t, 10, 10, 10)
	g, ada := r.g, r.g.pawnIDs[0]
	dest := nearDest(t, g)
	pod, most := r.podsLoad(t, entityStr(ada)+","+r.picks, 30)
	if most < 2 {
		t.Fatalf("%d loaders at once, want 2", most)
	}
	for i := 0; i < 2000 && !g.isStashed(ada); i++ {
		g.Step(1)
	}
	g.Enqueue(command.Command{Kind: command.LaunchPods, Target: uint64(pod), Count: dest, Mode: command.PodArriveVisit})
	g.Step(1)
	if pods := g.World().AX.Pods; g.bldgs.Has(pod) || len(pods) != 1 {
		t.Fatalf("the loaded pod did not launch: %+v", pods)
	}
}

// A pod filled to its 150 kg takes the last item too when the stacks weigh
// fractions of a kilogram (600 plasteel of 250 g, in odd stacks).
func TestPodsLoadPartialStacksToTheLimit(t *testing.T) {
	t.Parallel()
	r := newPartialRig(t, 99, 99, 99, 99, 99, 99, 6)
	r.podsLoad(t, r.picks, 600)
}
