// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/pathstage"
	"rimworld-go/internal/application/game/postpone"
	"rimworld-go/internal/domain/incident"
	"rimworld-go/internal/domain/pawn/inventory"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/temperature"
)

// S1Map exposes map-scoped core state to the host layer.
type S1Map struct {
	g *Game
}

// S1MapOf returns the map port for g.
func S1MapOf(g *Game) S1Map { return S1Map{g: g} }

// Residents returns the current map's pawn views.
func (m S1Map) Residents() []PawnView { return m.g.Snapshot() }

// Calendar returns the authoritative colony calendar policy.
func (m S1Map) Calendar() clock.CalendarPolicy { return m.g.clock.Calendar() }

// Climate returns the current map's outdoor temperature curve.
func (m S1Map) Climate() temperature.Climate { return m.g.climate }

// SetPool configures the path stage worker pool on every open map; maps opened
// later read map 0's pool in preplanPawnPaths and runRepaths.
func (m S1Map) SetPool(p pathstage.Pool) {
	for _, mp := range m.g.maps {
		mp.regs.paths.SetPool(p)
	}
}

// S1HostOf returns the host attached to g, nil without one.
func S1HostOf(g *Game) S1Host { return g.scripts.s1 }

// S1OnPostponedCopy runs read with a copy of the postponed work in place of
// the store: planning drops expired entries as it looks, and a read must not
// change what is saved.
func S1OnPostponedCopy(g *Game, read func()) {
	if g.postponed.Len() == 0 {
		read()
		return
	}
	saved := g.postponed.Store
	c := postpone.New()
	saved.All(c.Put)
	c.Rev, c.SweepAt = saved.Rev, saved.SweepAt
	g.postponed.Store = c
	defer func() { g.postponed.Store = saved }()
	read()
}

// S1FogStateVer moves with every reveal.
func S1FogStateVer(v *fogState) uint64 { return v.ver }

// What the host compares at the end of a tick, because the core changes it
// without a store in between.

// S1FireStateVer moves with every change of a fire.
func S1FireStateVer(v *fireState) uint64 { return v.ver }

// S1MapMinesVer moves with every change of the mining marks.
func S1MapMinesVer(v *mapState) uint64 { return v.minesVer }

// S1MapSmooths are the tiles marked for smoothing.
func S1MapSmooths(v *mapState) map[[2]int]bool { return v.smooths }

// S1MapIncidents is the state of the nature events of a map.
func S1MapIncidents(v *mapState) *incident.State { return &v.incidents }

// S1MapFlareUntil is when the solar flare over a map ends, 0 without one.
func S1MapFlareUntil(v *mapState) uint64 {
	if v.pw == nil {
		return 0
	}
	return v.pw.flareUntil
}

// S1Joy is the recreation of every colonist.
func S1Joy(g *Game) map[entity.EntityID]int { return g.joy }

// S1Pack is what pawn id carries in its pack.
func S1Pack(g *Game, id entity.EntityID) inventory.Pack {
	if g.worldSt == nil || g.worldSt.sense == nil {
		return inventory.Pack{}
	}
	return g.worldSt.sense.Gear.Pack(id)
}

// S1StashRecID is the pawn or animal of a stash record.
func S1StashRecID(v *stashRec) entity.EntityID { return v.ID }

// S1WentHome reports a world person who left the map on their own feet.
func S1WentHome(g *Game, id entity.EntityID) bool {
	p := g.personOf(id)
	return p != nil && p.Where == whereOffMap
}

// S1Caravans calls fn for every trader caravan that trades here now.
func S1Caravans(t *tradeState, fn func(*traderCaravan)) {
	if t.caravan != nil {
		fn(t.caravan)
	}
	for _, c := range t.others {
		fn(c)
	}
}

// S1FollowedOrder is the player order pawn id follows on a map.
func S1FollowedOrder(v *mapState, id entity.EntityID) (command.Command, bool) {
	q, ok := v.postponed.orders[id]
	return q.cmd, ok
}

// S1WaitingOrders calls fn for the orders that wait behind the followed one,
// next first.
func S1WaitingOrders(g *Game, id entity.EntityID, fn func(command.Command)) {
	for _, q := range g.orderQueue[id] {
		fn(q.cmd)
	}
}

// S1TraderCaravan is a trader caravan on a map.
type S1TraderCaravan = traderCaravan

// S1SocState is what the people think of each other.
func S1SocState(g *Game) *socialState { return g.socState() }
