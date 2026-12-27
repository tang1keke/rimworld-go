// SPDX-License-Identifier: GPL-3.0-only

package behavior

import "rimworld-go/internal/application/game/tradeview"

// CommsPreviewWitness is an exact current radio operator/console pair.
// Known distinguishes an unavailable native identity from a known pair
// whose native preview is currently absent (e.g. loss of power).
type CommsPreviewWitness struct {
	Pawn, Target uint64
	Known        bool
	Preview      *tradeview.Comms
}

// PrisonCaptureWitness reports the original non-mutating capture plan
// and forced-order admission separately. Neither is an applied command.
type PrisonCaptureWitness struct {
	Pawn, Target             uint64
	Known                    bool
	PlanReason, ForcedReason string
	BedFound                 bool
	Bed                      uint64
}

// PrisonCurrentFacts is the original native prison work/bed census and
// home-reachable free medicine reserve, not a derived provider estimate.
type PrisonCurrentFacts struct {
	MedicineReserve int
	Demand          PrisonDemand
}

type CurrentSocialProbe interface {
	CommsPreviews(mapID uint32, pairs []TradeOrderPair) ([]CommsPreviewWitness, bool)
	PrisonCapturePlans(mapID uint32, pairs []TradeOrderPair) ([]PrisonCaptureWitness, bool)
	PrisonCurrent(mapID uint32) (PrisonCurrentFacts, bool)
}

// GuestCareWitness observes one current visitor target. Target zero selects
// the native warm spot; otherwise Target is an exact visible food stack.
// Free is the native unowned claim quantity, not a permission to eat.
type GuestCareWitness struct {
	Pawn, Target uint64
	Known, Found bool
	X, Y, Free   int
	// FoodTargetKnown and FirstLoose describe the original coordinate
	// OrderEat selector, not permission or an applied job. Warm rows omit both.
	FoodTargetKnown bool   `json:",omitempty"`
	FirstLoose      uint64 `json:",omitempty"`
}

type CurrentGuestCareProbe interface {
	GuestCare(mapID uint32, pairs []TradeOrderPair) ([]GuestCareWitness, bool)
}

// ValidGuestCarePairs keeps the exact ordered request bounded. Zero target
// is the explicit warm-spot selector, never an arbitrary cell lookup.
func ValidGuestCarePairs(pairs []TradeOrderPair) bool {
	if len(pairs) == 0 || len(pairs) > 32 {
		return false
	}
	seen := make(map[TradeOrderPair]bool, len(pairs))
	for _, pair := range pairs {
		if pair.Pawn == 0 || pair.Pawn == pair.Target || seen[pair] {
			return false
		}
		seen[pair] = true
	}
	return true
}
