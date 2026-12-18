// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package crowd

import "rimworld-go/internal/domain/sim/entity"

// Host is what the index reads of the simulation (a consumer-owned role):
// the creature lists, positions, the map size, the tick and the guards.
type Host interface {
	// Lists are the host's own pawn, raider (visitors included) and
	// animal id slices, read only; their concatenation is the input order
	// (Entry.Ord).
	Lists() (pawns, raiders, animals []entity.EntityID)
	// Pos is id's tile (ok false when it has none).
	Pos(id entity.EntityID) (x, y int, ok bool)
	MapSize() (w, h int)
	// Now is the game's tick (the grid is rebuilt at most once a tick).
	Now() uint64
	// SelfCheck: compare this answer with the list scan (panics on a
	// difference).
	SelfCheck() bool
	// Frozen: a parallel path stage is running; a stale part is not
	// rebuilt and the query answers from a list scan with no write.
	Frozen() bool
}

// Rooms is the room map as the room lists read it (a consumer-owned
// role).
type Rooms interface {
	// RoomAt is the room id at (x, y): ≥0, or the room.Outdoors and
	// room.Wall sentinels (crowd maps them to keys).
	RoomAt(x, y int) int
	// RoomCount is how many rooms there are (ids 0..RoomCount-1).
	RoomCount() int
	// RoomKey moves whenever a room list could change: (positions
	// version, structure version, grid version).
	RoomKey() [3]uint64
}

// Foes is the foe-candidate rule (a consumer-owned role): which animals
// could pass a threat predicate before the next rebuild. Callers re-check
// every candidate with their own predicate.
type Foes interface {
	// FoeKey is the candidate list's key: the registry's identity (a load
	// replaces it) and its threat version.
	FoeKey() (src any, ver uint64)
	// Candidate: animal id is a foe candidate now.
	Candidate(id entity.EntityID) bool
}
