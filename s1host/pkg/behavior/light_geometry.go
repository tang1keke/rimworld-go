// SPDX-License-Identifier: GPL-3.0-only

package behavior

// LightRoomWitness describes an entire visible enclosed room, never a
// truncated room. Unknown rows carry only the selected room identity.
type LightRoomCell struct {
	Cell                     Cell
	Roofed, Walkable, InHome bool
}
type LightRoomWitness struct {
	Room  int
	Known bool
	Cells []LightRoomCell
}

// A completed fixture is selected by ID alone. A hypothetical light source
// is selected by canonical build kind and origin; it has static output only.
type LightSampleRequest struct {
	Fixture uint64
	Build   string
	Origin  Cell
}
type LightSampleSelection struct {
	Cells    []Cell
	Requests []LightSampleRequest
}
type LightSampleWitness struct {
	Request LightSampleRequest
	Origin  Cell
	Known   bool
	Output  LightOutput
	Cells   []Cell
	Sight   []bool
}
type LightGeometryProbe interface {
	LightRooms(mapID uint32, rooms []int) ([]LightRoomWitness, bool)
	LightSamples(mapID uint32, selection LightSampleSelection) ([]LightSampleWitness, bool)
}

func ValidLightRooms(rooms []int) bool {
	if len(rooms) == 0 || len(rooms) > 8 {
		return false
	}
	seen := make(map[int]bool, len(rooms))
	for _, r := range rooms {
		if r < 0 || seen[r] {
			return false
		}
		seen[r] = true
	}
	return true
}
func ValidLightSampleSelection(s LightSampleSelection, w, h int) bool {
	if len(s.Cells) == 0 || len(s.Cells) > 512 || len(s.Requests) == 0 || len(s.Requests) > 32 {
		return false
	}
	in := func(c Cell) bool { return c.X >= 0 && c.Y >= 0 && c.X < w && c.Y < h }
	cells := make(map[Cell]bool, len(s.Cells))
	for _, c := range s.Cells {
		if !in(c) || cells[c] {
			return false
		}
		cells[c] = true
	}
	reqs := make(map[LightSampleRequest]bool, len(s.Requests))
	for _, r := range s.Requests {
		if reqs[r] || (r.Fixture != 0 && (r.Build != "" || r.Origin != (Cell{}))) || (r.Fixture == 0 && (len(r.Build) == 0 || len(r.Build) > 64 || !in(r.Origin))) {
			return false
		}
		reqs[r] = true
	}
	return true
}
