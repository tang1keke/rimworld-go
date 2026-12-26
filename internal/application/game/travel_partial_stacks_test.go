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

// layMeals lays three stacks of 10 lavish meals around the rig, clean,
// poisoned, and half spoiled with rice in it, and returns the load list
// for 8 of each: every stack is needed, one of them only in part.
func (r partialRig) layMeals(t *testing.T) string {
	t.Helper()
	g := r.g
	if n := g.stockOf(item.LavishMeal); n != 0 {
		t.Fatalf("the start already has %d lavish meals", n)
	}
	lots := []item.Stack{{}, {Poison: 600}, {Poison: 300, Rot: item.LavishMeal.ShelfTicks() / 2}}
	lots[2].AddIngredient(item.Rice, 0)
	var list []string
	for d := 2; d < 12 && len(list) < len(lots); d++ {
		for cx := r.x - d; cx <= r.x+d && len(list) < len(lots); cx++ {
			if cy := r.y - d; g.dryWalkable(cx, cy) && g.itemAt(cx, cy) == 0 && g.layerBldgAt(cx, cy, construction.LayerObject) == 0 {
				st := lots[len(list)]
				id, err := g.SpawnStack(item.LavishMeal, 10, cx, cy)
				if err != nil {
					t.Fatal(err)
				}
				st.Kind, st.Qty, st.X, st.Y = item.LavishMeal, 10, cx, cy
				g.putStack(id, st)
				list = append(list, entityStr(id)+":8")
			}
		}
	}
	if len(list) != len(lots) {
		t.Fatal("no cells for the meals")
	}
	return strings.Join(list, ",")
}

// mealsKept checks that h holds 24 of the 30 meals layMeals laid, and that
// no poison, spoilage or ingredient went missing between it and the map.
func (r partialRig) mealsKept(t *testing.T, h travel.Hold) {
	t.Helper()
	qty, poison, rot, rice := 0, 0, 0, false
	add := func(st item.Stack) {
		if st.Kind == item.LavishMeal {
			qty, poison, rot = qty+st.Qty, poison+st.Qty*int(st.Poison), rot+st.Qty*st.Rot
		}
	}
	for _, st := range h.Items {
		add(st)
		rice = rice || st.HasIngredient(item.Rice)
	}
	if qty != 24 || !rice {
		t.Errorf("%d meals loaded, rice among their ingredients %v; want 24, true: %+v", qty, rice, h.Items)
	}
	for _, id := range r.g.itemIDs {
		if st, ok := r.g.stacks.Get(id); ok {
			add(st)
		}
	}
	// merged stacks average both in whole numbers: under one per meal and merge
	const slack = 3 * 30
	if want := 10*600 + 10*300; qty != 30 || poison < want-slack || poison > want+slack {
		t.Errorf("%d meals with %d permille of poison in all, want 30 with %d", qty, poison, want)
	}
	if want := 10 * (item.LavishMeal.ShelfTicks() / 2); rot < want-slack { // more: they age meanwhile
		t.Errorf("%d ticks of rot in all, want at least %d", rot, want)
	}
}

func mealsIn(h travel.Hold) (n int) {
	for _, st := range h.Items {
		if st.Kind == item.LavishMeal {
			n += st.Qty
		}
	}
	return n
}

// Meals split off a stack or joined with others on the way into a caravan
// keep their poison, spoilage and ingredients.
func TestCaravanLoadKeepsMealState(t *testing.T) {
	t.Parallel()
	r := newPartialRig(t)
	g, ada := r.g, r.g.pawnIDs[0]
	dest, list := nearDest(t, g), r.layMeals(t)
	buildNow(t, g, construction.HitchingSpot, item.Wood, construction.South, r.x+1, r.y)
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: entityStr(ada) + "," + list, Count: dest})
	g.Step(1)
	c := fleetOf(g).Of(ada)
	if c == nil {
		t.Fatal("no caravan")
	}
	cid := c.C.ID
	cargo := func() travel.Hold { return travel.Hold{Items: travelOf(g).Goods(cid)} }
	r.run(t, 20000, 24, func() int { return mealsIn(cargo()) }, func() bool { return mealsIn(cargo()) == 24 })
	r.mealsKept(t, cargo())
}

// The same for a transport pod.
func TestPodLoadKeepsMealState(t *testing.T) {
	t.Parallel()
	r := newPartialRig(t)
	g, list := r.g, r.layMeals(t)
	pod, _ := ax9PodRig(t, g, r.x+1, r.y, 150)
	g.Enqueue(command.Command{Kind: command.LoadPods, Target: uint64(pod), Enabled: true, Name: list})
	hold := func() travel.Hold {
		if s := g.worldSt.ax9.Export(); s != nil && len(s.Holds) == 1 {
			return s.Holds[0].Hold
		}
		return travel.Hold{}
	}
	r.run(t, 20000, 24, func() int { return mealsIn(hold()) }, func() bool { return mealsIn(hold()) == 24 })
	r.mealsKept(t, hold())
}

// Two pods of 148.5 kg each have 3 kg left between them, not the 2 kg that
// rounding each pod up leaves (wiki: Transport pod: a group ignores the
// single pod's capacity): 3 kg more is accepted, loaded and shown as 300.
func TestPodGroupLoadCountsGrams(t *testing.T) {
	t.Parallel()
	r := newPartialRig(t, 12)
	g := r.g
	pod, _ := ax9PodRig(t, g, r.x+1, r.y, 150)
	second := buildNow(t, g, construction.TransportPod, item.Steel, construction.South, r.x+2, r.y)
	ax9Stock(g, pod, item.Plasteel, 594)
	ax9Stock(g, second, item.Plasteel, 594)
	if v := ax9View(t, g, pod); v.AX.LoadKg != 297 || v.AX.CapKg != 300 {
		t.Errorf("the group shows %d/%d kg, want 297/300", v.AX.LoadKg, v.AX.CapKg)
	}
	g.Enqueue(command.Command{Kind: command.LoadPods, Target: uint64(pod), Enabled: true, Name: r.picks})
	held := func() (n int) {
		for _, h := range g.worldSt.ax9.Export().Holds {
			n += plasteelIn(h.Hold)
		}
		return n
	}
	r.run(t, 5000, 1200, held, func() bool { return held() == 1200 })
	if v := ax9View(t, g, pod); held() != 1200 || v.AX.LoadKg != 300 {
		t.Errorf("%d of 1200 plasteel aboard, shown as %d kg, want 300", held(), v.AX.LoadKg)
	}
}

// A load taken off a bigger stack is the same thing as the rest of it.
func TestPickUpPartKeepsStackState(t *testing.T) {
	t.Parallel()
	g := worldGame(t)
	x, y := ax9Free(t, g)
	id := g.pawnIDs[0]
	want := item.Stack{Kind: item.FertileEgg, X: x, Y: y, Rot: 7, Dried: true, Animal: 3, Hatch: 9, Tame: true, Poison: 11,
		Quality: 2, Wear: 5, Stuff: item.Steel, Building: 4, Book: 6, Yield: 8, Of: 12, DiedAt: 13}
	for name, take := range map[string]func(stack entity.EntityID) entity.EntityID{
		"haul to a caravan, pod or trap": func(stack entity.EntityID) entity.EntityID {
			c, _, _, _ := combatSupply{g}.PickUp(id, stack, 2)
			return c
		},
		"ingredients": func(stack entity.EntityID) entity.EntityID { return craftStock{g}.Carry(id, stack, 2) },
	} {
		stack, err := g.SpawnStack(want.Kind, 5, x, y)
		if err != nil {
			t.Fatal(err)
		}
		st := want
		st.Qty = 5
		g.putStack(stack, st)
		got, _ := g.stacks.Get(take(stack))
		exp := want
		exp.Qty, exp.Carrier = 2, id
		if got != exp {
			t.Errorf("%s: carried %+v, want %+v", name, got, exp)
		}
		if rest, _ := g.stacks.Get(stack); rest.Qty != 3 || rest.Carrier != 0 {
			t.Errorf("%s: left %+v, want 3 on the ground", name, rest)
		}
	}
}
