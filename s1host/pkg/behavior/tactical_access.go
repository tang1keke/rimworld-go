// SPDX-License-Identifier: GPL-3.0-only

package behavior

import "slices"

// TacticalCellsPage contains the exact original tactical cell planes,
// independently of pawn location, reservations and power.
type TacticalCellsPage struct {
	Map           uint32
	Tick          uint64
	SourceKnown   bool
	Width, Height int
	Cells         TacticalCellPlanes
}

// TacticalAccessPawn references the original packed masks in this page.
// Indices are zero-based and page-local, not persistent entity IDs.
type TacticalAccessPawn struct {
	Pawn            uint64
	X, Y            int
	Area, Reachable uint32
	// WorkAllowed includes native adjacent-cell area admission for blocked
	// targets; WorkSpotReachable means an actual walkable work spot.
	WorkAllowed, WorkSpotReachable uint32
}

// TacticalAccessPage is the original reach-only pawn projection, with each
// distinct native mask stored once per page. Its current dynamic auxiliary
// facts occur on the first page. No cells/geometry are repeated here.
type TacticalAccessPage struct {
	Map                            uint32
	Tick                           uint64
	SourceKnown, AuxiliaryIncluded bool
	WorkIncluded                   bool
	Width, Height, RaidPoints      int
	Masks                          [][]byte
	Pawns                          []TacticalAccessPawn
	Reservations                   []TacticalReservation
	Power                          []TacticalPowerState
}

type TacticalSplitReadProbe interface {
	TacticalCells(mapID uint32) (TacticalCellsPage, bool)
	TacticalAccessPage(mapID, cursor, limit uint32) (TacticalAccessPage, uint32, bool)
}

// TacticalAccessPageOf detaches the selected rows and only the masks they
// use, from the same observation's native dictionary.
func TacticalAccessPageOf(src TacticalAccessPage, cursor, limit uint32) (TacticalAccessPage, uint32, bool) {
	total := uint32(len(src.Pawns))
	if !src.SourceKnown || !src.AuxiliaryIncluded || cursor > total || limit == 0 {
		return TacticalAccessPage{}, 0, false
	}
	out := src
	out.AuxiliaryIncluded = cursor == 0
	out.Pawns = nil
	out.Masks = nil
	out.Reservations = nil
	out.Power = nil
	if cursor == 0 {
		out.Reservations = slices.Clone(src.Reservations)
		out.Power = slices.Clone(src.Power)
	}
	count := min(limit, total-cursor)
	out.Pawns = make([]TacticalAccessPawn, 0, count)
	refs := make(map[uint32]uint32)
	add := func(i uint32) uint32 {
		if j, ok := refs[i]; ok {
			return j
		}
		j := uint32(len(out.Masks))
		refs[i] = j
		out.Masks = append(out.Masks, slices.Clone(src.Masks[i]))
		return j
	}
	for _, row := range src.Pawns[cursor : cursor+count] {
		row.Area, row.Reachable = add(row.Area), add(row.Reachable)
		if src.WorkIncluded {
			row.WorkAllowed, row.WorkSpotReachable = add(row.WorkAllowed), add(row.WorkSpotReachable)
		}
		out.Pawns = append(out.Pawns, row)
	}
	return out, total, true
}

// ExpandTacticalAccess reproduces the historical detached facet80 rows.
// Both paths use the same original packed masks, never another movement
// or area predicate. Used only by legacy callers and the parity oracle.
func ExpandTacticalAccess(src TacticalAccessPage, cells TacticalCellPlanes) TacticalReachPage {
	out := TacticalReachPage{Map: src.Map, Tick: src.Tick, SourceKnown: src.SourceKnown, AuxiliaryIncluded: src.AuxiliaryIncluded,
		Width: src.Width, Height: src.Height, RaidPoints: src.RaidPoints, Cells: cells,
		Reservations: slices.Clone(src.Reservations), Power: slices.Clone(src.Power)}
	out.Pawns = make([]TacticalReachPawn, 0, len(src.Pawns))
	for _, p := range src.Pawns {
		out.Pawns = append(out.Pawns, TacticalReachPawn{Pawn: p.Pawn, X: p.X, Y: p.Y, Area: slices.Clone(src.Masks[p.Area]), Reachable: slices.Clone(src.Masks[p.Reachable])})
	}
	return out
}
