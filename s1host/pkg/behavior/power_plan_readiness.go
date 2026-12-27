// SPDX-License-Identifier: GPL-3.0-only

package behavior

import (
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/power"
	"slices"
)

// PowerPlanRequest selects the exact standing or prospective consumer and ordered
// hypothetical electrical parts, relative to the original map anchor.
// ConsumerPart is a one-based index into Parts, mutually exclusive with
// ConsumerID. It asks only for a power budget; it is not a construction admission.
type PowerPlanRequest struct {
	ConsumerID   uint64
	ConsumerPart uint8 `json:",omitempty" cbor:",omitempty"`
	Anchor       Cell
	Parts        []PlannedPart
}

type PowerPlanWitness struct {
	ConsumerID       uint64
	ConsumerPart     uint8 `json:",omitempty" cbor:",omitempty"`
	Anchor           Cell
	Parts            []PlannedPart
	Known, Connected bool
	Budget           PowerBudget
}

type PowerPlanReadinessProbe interface {
	PowerPlanBudget(mapID uint32, requests []PowerPlanRequest) ([]PowerPlanWitness, bool)
}

// ValidPowerPlanRequests checks the entire bounded selection, independently
// of current entity visibility. Current existence is the native owner's job.
func ValidPowerPlanRequests(requests []PowerPlanRequest, w, h int) bool {
	if len(requests) == 0 || len(requests) > 8 {
		return false
	}
	inBounds := func(x, y int) bool { return x >= 0 && x < w && y >= 0 && y < h }
	for i, r := range requests {
		if (r.ConsumerID == 0) == (r.ConsumerPart == 0) || int(r.ConsumerPart) > len(r.Parts) || !inBounds(r.Anchor.X, r.Anchor.Y) || len(r.Parts) > 47 {
			return false
		}
		for _, previous := range requests[:i] {
			if previous.ConsumerID == r.ConsumerID && previous.ConsumerPart == r.ConsumerPart && previous.Anchor == r.Anchor && slices.Equal(previous.Parts, r.Parts) {
				return false
			}
		}
		for i, p := range r.Parts {
			k, ok := construction.Parse(p.Build)
			f := parseFacingName(p.Facing)
			if !ok || k.String() != p.Build || power.SpecOf(k).Role == power.None || f.String() != p.Facing ||
				p.X < -w || p.X >= w || p.Y < -h || p.Y >= h {
				return false
			}
			if i+1 == int(r.ConsumerPart) && power.SpecOf(k).Role != power.Consumer {
				return false
			}
			cells, _, _ := construction.Footprint(k, f, r.Anchor.X+p.X, r.Anchor.Y+p.Y)
			if len(cells) == 0 {
				return false
			}
			for _, c := range cells {
				if !inBounds(c[0], c[1]) {
					return false
				}
			}
		}
	}
	return true
}

func parseFacingName(f string) construction.Facing {
	for v := construction.South; v <= construction.West; v++ {
		if v.String() == f {
			return v
		}
	}
	return construction.South
}
