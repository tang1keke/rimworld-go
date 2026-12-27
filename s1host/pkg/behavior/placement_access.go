// SPDX-License-Identifier: GPL-3.0-only

package behavior

// PlacementAccessPart is an exact prospective construction tuple. Native
// derives its footprint from the construction definition; callers do not
// supply their own movement mask. An empty selection means this row alone.
type PlacementAccessPart struct {
	Build, Stuff, Facing string
	Cell                 Cell
}

// ResolvePlacementAccessRows expands one-based references to the exact ordered
// placement tuples. The selected first tuple must be included in the proof.
func ResolvePlacementAccessRows(tuples []PlacementAccessPart, rows []uint16) ([]PlacementAccessPart, bool) {
	if len(rows) == 0 || len(rows) > len(tuples) {
		return nil, false
	}
	parts := make([]PlacementAccessPart, 0, len(rows))
	seen := make([]bool, len(tuples))
	for _, row := range rows {
		if row == 0 || int(row) > len(tuples) || seen[int(row)-1] {
			return nil, false
		}
		seen[int(row)-1] = true
		parts = append(parts, tuples[int(row)-1])
	}
	return parts, seen[0]
}

// PlacementAccessOptions requests extra physical witnesses. The caller
// chooses the hypothetical footprint constraint and the exact recipe key.
// No building name implies an access policy.
type PlacementAccessOptions struct {
	PreserveFootprintPerimeter bool   `json:",omitempty" cbor:",omitempty"`
	ObserveHazards             bool   `json:",omitempty" cbor:",omitempty"`
	RecipeKey                  string `json:",omitempty" cbor:",omitempty"`
	IngredientsInHomeReach     bool   `json:",omitempty" cbor:",omitempty"`
}

func (o PlacementAccessOptions) Valid() bool {
	return len(o.RecipeKey) <= 128 && (!o.IngredientsInHomeReach || o.RecipeKey != "")
}

// PlacementAccess is a current physical observation for an exact placement
// selector, not a command grant. Builders are actual eligible residents
// that can reach the work cells and retain access after the selected layout.
type PlacementAccess struct {
	Known, Preserves bool
	Builders         []uint64
	// For one prospective machine, the current physical work-spot
	// roster is independent of construction skill. The consumer must
	// intersect it with the original recipe/owner-qualified roster.

	WorkSpotKnown bool     `json:",omitempty" cbor:",omitempty"`
	WorkSpotPawns []uint64 `json:",omitempty" cbor:",omitempty"`
	// OccupancyOnly is a current selected solid footprint occupied by a
	// pawn with an independently proven escape. The remaining graph
	// is connected, but the current designation is still forbidden.
	// It is not a structural exit veto or permission to move the pawn.
	OccupancyOnly bool `json:",omitempty" cbor:",omitempty"`
	// Hazards reports separate native facts when requested. The caller
	// decides which combination is appropriate for its construction goal.
	Hazards *PlacementHazards `json:",omitempty" cbor:",omitempty"`
	// The exact requested recipe has its own current ingredient witness.
	RecipeReadyKnown bool     `json:",omitempty" cbor:",omitempty"`
	RecipeReadyPawns []uint64 `json:",omitempty" cbor:",omitempty"`
}

type PlacementHazards struct {
	FootprintWalkable bool
	FootprintCover    bool
	FootprintFire     bool
	FootprintReserved bool
	GuardClear        bool
}
