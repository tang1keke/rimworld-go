// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// CellRule lets a module close cells to the colony's own work: a pawn takes
// no work there and walks around them. Without a rule nothing is closed.
type CellRule struct {
	// Open starts the rule for one map and returns what closes its cells. The
	// core drops it with the map.
	//
	// It runs inside the tick, and only when a cell is asked about while the
	// facts differ from the last ones it saw: a creature stepped to another
	// cell, not a pawn's search. It must depend on nothing but the facts. The
	// answer is kept until its next call and must not change before that.
	Open func() func(CellFacts) ClosedCells
	// Jobs are the kinds of job (Pawn.Job names) that may neither end on nor
	// lead through a closed cell. Every other kind walks as if nothing were
	// closed.
	Jobs []string
	// Forced holds the player's orders too.
	Forced bool
}

// CellFacts are what a CellRule decides from. The slices are only valid
// during the call.
type CellFacts struct {
	Map           uint32
	Width, Height int
	// Opaque has a bit per cell, row by row, for each cell that stops sight:
	// rock, walls and shut doors. Sight changes with it.
	Opaque []uint64
	Sight  uint64
	// Creatures are those hostile to the colony or attacking someone.
	Creatures []CellCreature
	Pawns     []CellPawn
}

// CellCreature is one creature of CellFacts.
type CellCreature struct {
	ID, Attacks              uint64 // Attacks: whom it is attacking (0: nobody)
	X, Y                     int32
	Animal, Hostile, Fleeing bool
}

// CellPawn is one pawn of CellFacts. Response is its threat response
// (0 default, 1 flee, 2 attack, 3 ignore).
type CellPawn struct {
	ID                uint64
	Colonist, Drafted bool
	Response          uint8
}

// ClosedCells is a CellRule's answer. A set has a bit per cell, row by row.
type ClosedCells struct {
	Sets   [][]uint64
	Pawns  []int // the set each of CellFacts.Pawns works clear of; -1: none
	Beds   []int // the set each may not lie down on; -1: none
	Others int   // the set for a place chosen for nobody in particular; -1: none
}
