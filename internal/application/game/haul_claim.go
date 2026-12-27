// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// PLAY-017: haulers carry only the colony's own things. Stacks found on
// the map (ruin loot, stone chunks, a predator's kill) are Unclaimed and
// wait for the player's haul mark; only haulToStockpile (tick.go) leaves
// them, every other job uses them. Whatever a colonist picks up, puts
// down or stores is the colony's (doHaul, dropCarry, mergeOrSet).

// spawnUnclaimed drops found goods at native caps, preserving their flags.
func (g *Game) spawnUnclaimed(k item.Kind, qty, x, y int, forbid bool) {
	g.dropStackOf(item.Stack{Kind: k, Qty: qty, Unclaimed: true, Forbidden: forbid}, x, y)
}

// claim makes st the colony's: no longer found, no haul mark.
func claim(st *item.Stack) { st.Unclaimed, st.HaulMarked = false, false }

// leftFound reports a stack haulers leave alone by themselves: found on
// the map and not marked for hauling.
func leftFound(st *item.Stack) bool { return st.Unclaimed && !st.HaulMarked }

// setHaulMark applies a SetHaulMark command: it marks (or unmarks) a
// ground stack for hauling, allowing it too (game/allow).
func (g *Game) setHaulMark(id entity.EntityID, on bool) { forbids(g).Mark(id, on) }

// pickUp has pawn carrier pick take up off ground stack id (st) and returns
// the carried stack: id itself when that is all of it, else a new one, the
// same thing as the rest (haul.SplitLoad).
func pickUp(g *Game, carrier, id entity.EntityID, st item.Stack, take int) entity.EntityID {
	if st.Qty <= take {
		st.Carrier = carrier
		g.putStack(id, st)
		return id
	}
	load := haul.SplitLoad(st, take)
	load.Carrier = carrier
	st.Qty -= take
	g.putStack(id, st)
	nid := g.entities.Next()
	g.itemIDs = append(g.itemIDs, nid)
	g.putStack(nid, load)
	return nid
}

// markHaul is the Haul things tool (DesignateHaul; cancelRect unmarks):
// every visible ground stack in the rectangle allowed, found ones marked.
func (g *Game) markHaul(x1, y1, x2, y2 int, on bool) { forbids(g).HaulRect(x1, y1, x2, y2, on) }

// migrateClaims marks an older save's loose stone chunks and animal
// carcasses unclaimed: those lying outside any stockpile, not carried and
// not reserved. Anything else stays the colony's.
func (g *Game) migrateClaims() {
	for _, id := range g.itemIDs {
		st, ok := g.stacks.Get(id)
		if !ok || st.Carrier != 0 || st.Unclaimed || !item.IsChunk(st.Kind) && !isCarcass(st.Kind) {
			continue
		}
		if _, stored := g.zoneOf(zone.KindStockpile, st.X, st.Y); stored {
			continue
		}
		if _, taken := g.reserve.EntityOwner(id); taken {
			continue
		}
		st.Unclaimed = true
		g.putStack(id, st)
	}
}

// isCarcass reports an animal's corpse (any species, legacy kinds too).
func isCarcass(k item.Kind) bool { return k.IsCorpse() && k != item.CorpseHuman }
