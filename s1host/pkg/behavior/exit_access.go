// SPDX-License-Identifier: GPL-3.0-only

package behavior

// ExitAccessSelection is a caller-selected native diagnostic, not an
// authorization to open or remove buildings. The caller is responsible
// for excluding its protected/player-owned candidate IDs.
type ExitAccessSelection struct {
	BlockIDs []uint64
	Requests []PawnPathRequest
}
type ExitBuilderWitness struct {
	Pawn      uint64
	Spot, End Cell
}
type ExitObstacleWitness struct {
	Block    ExitBlock
	Marked   bool
	Builders []ExitBuilderWitness
}

// ExitAccessWitness distinguishes actual current reach from the original
// hypothetical exitroute search. A hypothetical route never attests that
// the pawn can already walk through its listed obstacles.
type ExitAccessWitness struct {
	Pawn                                uint64
	Destination                         Cell
	BlockIDs                            []uint64
	Known, InArea, Reachable, PathFound bool
	Path                                []Cell
	ObstructionKnown, ObstructionFound  bool
	Route                               ExitRoute
	Obstacles                           []ExitObstacleWitness
}
type ExitAccessProbe interface {
	ExitAccess(mapID uint32, selection ExitAccessSelection) ([]ExitAccessWitness, bool)
}

func ValidExitAccessSelection(s ExitAccessSelection, w, h int) bool {
	if len(s.Requests) == 0 || len(s.Requests) > 8 || len(s.BlockIDs) > 512 {
		return false
	}
	blocks := make(map[uint64]bool, len(s.BlockIDs))
	for _, id := range s.BlockIDs {
		if id == 0 || blocks[id] {
			return false
		}
		blocks[id] = true
	}
	reqs := make(map[PawnPathRequest]bool, len(s.Requests))
	for _, r := range s.Requests {
		if r.Pawn == 0 || r.Destination.X < 0 || r.Destination.Y < 0 || r.Destination.X >= w || r.Destination.Y >= h || reqs[r] {
			return false
		}
		reqs[r] = true
	}
	return true
}
