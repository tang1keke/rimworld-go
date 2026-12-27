// SPDX-License-Identifier: GPL-3.0-only

package behavior

import "slices"

// TacticalReachPage is the reach-only TacticalProbe in bounded pawn pages.
// Cell rows are implicit row-major indices, with exact native values and
// packed per-pawn boolean masks. Auxiliary data occurs on the first page.
// No line of sight, range, ammunition or action approval is implied.
type TacticalReachPage struct {
	Map                            uint32
	Tick                           uint64
	Width, Height, RaidPoints      int
	SourceKnown, AuxiliaryIncluded bool
	Cells                          TacticalCellPlanes
	Pawns                          []TacticalReachPawn
	Reservations                   []TacticalReservation
	Power                          []TacticalPowerState
}

type TacticalCellPlanes struct {
	Flags           []byte // bit0 walkable, bit1 fogged, bit2 roofed
	Roof, CoverKind []byte
	Fire            []int
	// RoomWalk is the optional exact public room/walk membership bitset.
	// nil denotes a historical/unsupported source, not an empty room set.
	// The row-major mask is LSB-first with unused trailing bits zero.
	RoomWalk []byte `json:",omitempty" cbor:",omitempty"`
}

type TacticalReachPawn struct {
	Pawn            uint64
	X, Y            int
	Area, Reachable []byte // row-major, LSB first; trailing unused bits zero
}

// TacticalReachPageProbe permits a native owner to project just one page
// directly from its existing observation-scoped probe, without copying all
// other pawns' masks on each request.
type TacticalReachPageProbe interface {
	TacticalReachPage(mapID, cursor, limit uint32) (TacticalReachPage, uint32, bool)
}

// TacticalReachPageOf copies only the requested page and first-page
// auxiliary data. It never retains the input or invents missing cells.
func TacticalReachPageOf(src TacticalProbe, cursor, limit uint32) (TacticalReachPage, uint32, bool) {
	total := uint32(len(src.Pawns))
	n := src.Width * src.Height
	if src.Width <= 0 || src.Height <= 0 || n <= 0 || n != len(src.Cells) || cursor > total || limit == 0 {
		return TacticalReachPage{}, 0, false
	}
	out := TacticalReachPage{Map: src.Map, Tick: src.Tick, Width: src.Width, Height: src.Height, RaidPoints: src.RaidPoints, SourceKnown: true, AuxiliaryIncluded: cursor == 0}
	if cursor == 0 {
		var ok bool
		out.Cells, ok = PackTacticalCells(src.Cells, src.Width, src.Height)
		if !ok {
			return TacticalReachPage{}, 0, false
		}
		out.Reservations = slices.Clone(src.Reservations)
		out.Power = slices.Clone(src.Power)
	}
	count := min(limit, total-cursor)
	out.Pawns = make([]TacticalReachPawn, 0, count)
	for _, p := range src.Pawns[cursor : cursor+count] {
		if p.Pawn == 0 || len(p.Area) != n || len(p.Reachable) != n {
			return TacticalReachPage{}, 0, false
		}
		row := TacticalReachPawn{Pawn: p.Pawn, X: p.X, Y: p.Y, Area: make([]byte, (n+7)/8), Reachable: make([]byte, (n+7)/8)}
		for i, a := range p.Area {
			if a {
				row.Area[i/8] |= 1 << uint(i%8)
			}
			if p.Reachable[i] {
				row.Reachable[i/8] |= 1 << uint(i%8)
			}
		}
		out.Pawns = append(out.Pawns, row)
	}
	return out, total, true
}

// PackTacticalCells projects the exact existing row-major tactical cells.
func PackTacticalCells(cells []TacticalCell, width, height int) (TacticalCellPlanes, bool) {
	n := width * height
	if width <= 0 || height <= 0 || n != len(cells) {
		return TacticalCellPlanes{}, false
	}
	out := NewTacticalCellPlanes(n)
	allKnown := true
	for _, c := range cells {
		if !c.RoomWalkKnown {
			allKnown = false
			break
		}
	}
	if allKnown {
		out.RoomWalk = make([]byte, (n+7)/8)
	}
	for i, c := range cells {
		if c.X != i%width || c.Y != i/width {
			return TacticalCellPlanes{}, false
		}
		out.SetCell(i, c)
	}
	return out, true
}

// NewTacticalCellPlanes allocates only the existing wire representation.
// The native cell producer can fill it directly without a full cell array.
func NewTacticalCellPlanes(n int) TacticalCellPlanes {
	return TacticalCellPlanes{Flags: make([]byte, n), Roof: make([]byte, n), CoverKind: make([]byte, n), Fire: make([]int, n)}
}

func (p TacticalCellPlanes) SetCell(i int, c TacticalCell) {
	var f byte
	if c.Walkable {
		f |= 1
	}
	if c.Fogged {
		f |= 2
	}
	if c.Roofed {
		f |= 4
	}
	p.Flags[i], p.Roof[i], p.CoverKind[i], p.Fire[i] = f, c.Roof, c.CoverKind, c.Fire
	if p.RoomWalk != nil {
		mask := byte(1 << uint(i%8))
		if c.RoomWalkKnown && c.RoomWalkable {
			p.RoomWalk[i/8] |= mask
		} else {
			p.RoomWalk[i/8] &^= mask
		}
	}
}

func (p TacticalCellPlanes) Clone() TacticalCellPlanes {
	return TacticalCellPlanes{Flags: slices.Clone(p.Flags), Roof: slices.Clone(p.Roof), CoverKind: slices.Clone(p.CoverKind), Fire: slices.Clone(p.Fire), RoomWalk: slices.Clone(p.RoomWalk)}
}

// Cell returns the same original cell at its implicit row-major index.
func (p TacticalCellPlanes) Cell(i, width int) TacticalCell {
	f := p.Flags[i]
	roomWalk, roomKnown := p.RoomWalkAt(i)
	return TacticalCell{X: i % width, Y: i / width, Fire: p.Fire[i], Roof: p.Roof[i], CoverKind: p.CoverKind[i], Walkable: f&1 != 0, Fogged: f&2 != 0, Roofed: f&4 != 0, RoomWalkKnown: roomKnown, RoomWalkable: roomWalk}
}

// RoomWalkAt reads the optional original room eligibility without
// treating absent metadata as a known negative.
func (p TacticalCellPlanes) RoomWalkAt(i int) (walkable, known bool) {
	if i < 0 || i >= len(p.Flags) || len(p.RoomWalk) != (len(p.Flags)+7)/8 || len(p.RoomWalk) == 0 {
		return false, false
	}
	return p.RoomWalk[i/8]&(1<<uint(i%8)) != 0, true
}

// PackedTacticalReachPageOf detaches one page from the current observation's
// already packed native source. This does not decode or reproject the masks.
func PackedTacticalReachPageOf(src TacticalReachPage, cursor, limit uint32) (TacticalReachPage, uint32, bool) {
	total := uint32(len(src.Pawns))
	if !src.SourceKnown || !src.AuxiliaryIncluded || cursor > total || limit == 0 {
		return TacticalReachPage{}, 0, false
	}
	out := src
	out.AuxiliaryIncluded = cursor == 0
	if cursor == 0 {
		out.Cells = src.Cells.Clone()
		out.Reservations = slices.Clone(src.Reservations)
		out.Power = slices.Clone(src.Power)
	} else {
		out.Cells = TacticalCellPlanes{}
		out.Reservations = nil
		out.Power = nil
	}
	count := min(limit, total-cursor)
	out.Pawns = make([]TacticalReachPawn, 0, count)
	for _, p := range src.Pawns[cursor : cursor+count] {
		p.Area, p.Reachable = slices.Clone(p.Area), slices.Clone(p.Reachable)
		out.Pawns = append(out.Pawns, p)
	}
	return out, total, true
}
