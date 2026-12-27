// SPDX-License-Identifier: GPL-3.0-only

package behavior

// PawnSightWitness is the current directed sight of two requested public
// pawns. Identity survives ordinary movement between observation windows.
// Known=false means at least one pawn is not a living visible member of
// the requested map; it does not disclose its location or grant a result.
type PawnSightWitness struct {
	Pawn, Target   uint64
	Known, Visible bool
	From, To       Cell
}
