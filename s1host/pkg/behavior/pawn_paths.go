// SPDX-License-Identifier: GPL-3.0-only

package behavior

type PawnPathRequest struct {
	Pawn        uint64
	Destination Cell
}

// PawnPathWitness returns the actual current ordinary Path result, including
// the real end of an adjacent-to-obstruction path, not just endpoint reach.
// Found=false is a witnessed no-path, not an unavailable observation.
// Known=false echoes only the requested identity; no origin or route
// is available, and Found must not be interpreted in that case.
type PawnPathWitness struct {
	Pawn              uint64
	From, Destination Cell
	Known, Found      bool
	// Exact current original destination room ID and walkability. This
	// attests the selected tile, never a safe/protected shelter choice.
	DestinationRoomKnown    bool `json:",omitempty" cbor:",omitempty"`
	DestinationRoom         int  `json:",omitempty" cbor:",omitempty"`
	DestinationRoomWalkable bool `json:",omitempty" cbor:",omitempty"`
	Path                    []Cell
	Timing                  *RouteTiming `json:",omitempty" cbor:",omitempty"`
	GuardClearance          *PawnPathGuardClearance
	// Only for an actual drafted unrestricted actor on timed source.
	AfterUndraftGuardClearance *PawnPathGuardClearance `json:",omitempty" cbor:",omitempty"`
	// Only the explicitly negotiated prospective query supplies these.
	// A missing prospective clearance never attests a safe route.
	ProspectiveReach     int                     `json:",omitempty" cbor:",omitempty"`
	ProspectiveClearance *PawnPathGuardClearance `json:",omitempty" cbor:",omitempty"`
}

// PawnPathGuardClearance uses precisely the native Guard's present visible
// considered foes. Nil is unknown, NOT a safe route. Good is only the native
// flight ranking predicate (not permission, a chosen flight, or survival).
type PawnPathGuardClearance struct {
	Threat          uint64
	Foes            []uint64
	Here, Path, End int
	Good            bool
	// Timed-only attestation that this is the actual running Guard
	// suffix or its exact ordinary prospective flight route.
	ExactFlightRoute bool `json:",omitempty" cbor:",omitempty"`
}

type PawnPathsProbe interface {
	PawnPaths(mapID uint32, requests []PawnPathRequest) ([]PawnPathWitness, bool)
}

// ProspectivePawnPathsProbe preserves the historical ordinary-path source.
// Reach is an explicit generic lookahead request, not a native Guard policy.
type ProspectivePawnPathsProbe interface {
	ProspectivePawnPaths(mapID uint32, requests []PawnPathRequest, reach int) ([]PawnPathWitness, bool)
}
