// SPDX-License-Identifier: GPL-3.0-only

package modapi

import (
	"encoding/binary"

	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
)

// PackPlacementPlan carries the complete prospective geometry independently
// of the bounded current placement rows. No placement result is encoded.
func PackPlacementPlan(parts []PlacementAccessPart) ([]byte, bool) {
	if len(parts) == 0 || len(parts) > ObservationPlacementPlanMaxParts {
		return nil, false
	}
	out := make([]byte, 0, len(parts)*PlacementPlanPartBytes)
	seen := make(map[[PlacementPlanPartBytes]byte]bool, len(parts))
	ids := make(map[[3]string][3]byte)
	for _, p := range parts {
		name := [3]string{p.Build, p.Stuff, p.Facing}
		id, found := ids[name]
		if !found {
			k, ok := BuildKindID(p.Build)
			st, material := StuffID(p.Stuff)
			f, facing := FacingID(p.Facing)
			if !ok || !material || !facing || p.Facing == "" {
				return nil, false
			}
			id = [3]byte{k, st, f}
			ids[name] = id
		}
		if p.Cell.X < 0 || p.Cell.Y < 0 || p.Cell.X >= 1024 || p.Cell.Y >= 1024 {
			return nil, false
		}
		var row [PlacementPlanPartBytes]byte
		copy(row[:3], id[:])
		binary.LittleEndian.PutUint16(row[3:5], uint16(p.Cell.X))
		binary.LittleEndian.PutUint16(row[5:7], uint16(p.Cell.Y))
		if seen[row] {
			return nil, false
		}
		seen[row] = true
		out = append(out, row[:]...)
	}
	return out, true
}

func UnpackPlacementPlan(raw []byte) ([]PlacementAccessPart, bool) {
	if len(raw) == 0 || len(raw)%PlacementPlanPartBytes != 0 ||
		len(raw)/PlacementPlanPartBytes > ObservationPlacementPlanMaxParts {
		return nil, false
	}
	out := make([]PlacementAccessPart, 0, len(raw)/PlacementPlanPartBytes)
	seen := make(map[[PlacementPlanPartBytes]byte]bool, cap(out))
	names := make(map[[3]byte][3]string)
	for len(raw) != 0 {
		row := [PlacementPlanPartBytes]byte(raw[:PlacementPlanPartBytes])
		if seen[row] {
			return nil, false
		}
		seen[row] = true
		id := [3]byte{row[0], row[1], row[2]}
		name, found := names[id]
		if !found {
			k, st := construction.Kind(id[0]), item.Kind(id[1])
			stuff := st.String()
			sid, material := StuffID(stuff)
			facing, valid := FacingName(id[2])
			if !k.Valid() || !material || sid != id[1] || !valid {
				return nil, false
			}
			name = [3]string{k.String(), stuff, facing}
			names[id] = name
		}
		x, y := int(binary.LittleEndian.Uint16(row[3:5])), int(binary.LittleEndian.Uint16(row[5:7]))
		if x >= 1024 || y >= 1024 {
			return nil, false
		}
		out = append(out, PlacementAccessPart{Build: name[0], Stuff: name[1], Facing: name[2], Cell: Cell{X: x, Y: y}})
		raw = raw[PlacementPlanPartBytes:]
	}
	return out, true
}
