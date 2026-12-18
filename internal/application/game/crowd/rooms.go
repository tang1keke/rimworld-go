// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import (
	"fmt"
	"slices"

	"rimworld-go/internal/domain/sim/entity"
)

// sentinels is how many negative room ids Rooms.RoomAt answers besides
// the rooms (room.Outdoors -1, room.Wall -2): each gets a key after the
// rooms.
const sentinels = 2

// roomKey is room id v's bucket among n rooms (-1: not indexed).
func roomKey(v, n int) int {
	switch {
	case v >= 0 && v < n:
		return v
	case v < 0 && v >= -sentinels:
		return n - 1 - v
	}
	return -1
}

// roomsFresh reports the room lists current, rebuilding them when the
// key moved; false while frozen and stale.
func (ix *Index) roomsFresh(h Host, rm Rooms) bool {
	rp, n := &ix.rooms, count(h)
	if rp.ok && rp.key == rm.RoomKey() && rp.n == n {
		return true
	}
	if h.Frozen() {
		return false
	}
	nr := rm.RoomCount() // brings the rooms up to date before the key
	rp.ents, rp.keys = rp.ents[:0], rp.keys[:0]
	eachListed(h, func(e Entry) bool {
		k := -1
		if x, y, ok := h.Pos(e.ID); ok {
			k = roomKey(rm.RoomAt(x, y), nr)
		}
		rp.ents, rp.keys = append(rp.ents, e), append(rp.keys, int32(k))
		return true
	})
	rp.b.Fill(nr+sentinels, n, func(i int) int { return int(rp.keys[i]) })
	rp.ok, rp.key, rp.n, rp.rooms = true, rm.RoomKey(), n, nr
	rp.builds++
	return true
}

// InRoom calls fn, in list order, for every creature of a kind in kinds
// whose tile is in room (each re-checked at its live tile).
func (ix *Index) InRoom(h Host, rm Rooms, room int, kinds uint8, fn func(id entity.EntityID, x, y int)) {
	check := h.SelfCheck()
	if !ix.roomsFresh(h, rm) {
		eachListed(h, func(e Entry) bool {
			if x, y, ok := inRoom(h, rm, e, room, kinds); ok {
				fn(e.ID, x, y)
			}
			return true
		})
		return
	}
	if check {
		ix.verifyRoom(h, rm, room, kinds)
	}
	rp := &ix.rooms
	for _, i := range rp.b.Of(roomKey(room, rp.rooms)) {
		if x, y, ok := inRoom(h, rm, rp.ents[i], room, kinds); ok {
			fn(rp.ents[i].ID, x, y)
		}
	}
}

// inRoom reports entry e of a kind in kinds standing in room now.
func inRoom(h Host, rm Rooms, e Entry, room int, kinds uint8) (x, y int, ok bool) {
	if e.Kind&kinds == 0 {
		return 0, 0, false
	}
	if x, y, ok = h.Pos(e.ID); !ok || rm.RoomAt(x, y) != room {
		return 0, 0, false
	}
	return x, y, true
}

// verifyRoom compares room's list with a scan of every creature.
func (ix *Index) verifyRoom(h Host, rm Rooms, room int, kinds uint8) {
	a, b := ix.a[:0], ix.b[:0]
	rp := &ix.rooms
	for _, i := range rp.b.Of(roomKey(room, rp.rooms)) {
		if _, _, ok := inRoom(h, rm, rp.ents[i], room, kinds); ok {
			a = append(a, rp.ents[i])
		}
	}
	eachListed(h, func(e Entry) bool {
		if _, _, ok := inRoom(h, rm, e, room, kinds); ok {
			b = append(b, e)
		}
		return true
	})
	if !slices.Equal(a, b) {
		panic(fmt.Sprintf("crowd.InRoom(%d kinds %b): index %v, scan %v", room, kinds, a, b))
	}
	ix.a, ix.b = a[:0], b[:0]
}
