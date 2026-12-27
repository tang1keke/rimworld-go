package modapi

import "encoding/binary"

// ObservationWorldStashSelector selects off-map people physically retained
// in the queried map's stash. It is not a whole-world person census.
func ObservationWorldStashSelector() []byte { return []byte{1} }

func IsObservationWorldStashSelector(selector []byte) bool {
	return len(selector) == 1 && selector[0] == 1
}

// ObservationWorldPersonSelector asks for the known identity's current world
// presence. Missing from a complete exact scope is a genuine negative.
func ObservationWorldPersonSelector(id uint64) []byte {
	return binary.LittleEndian.AppendUint64([]byte{2}, id)
}
func DecodeObservationWorldPersonSelector(selector []byte) (uint64, bool) {
	if len(selector) != 9 || selector[0] != 2 {
		return 0, false
	}
	id := binary.LittleEndian.Uint64(selector[1:])
	return id, id != 0 && id != ^uint64(0)
}

// ObservationWorldStashStableSelector addresses the same physical stash
// membership, with independently writer-backed identity/presence/guard.
func ObservationWorldStashStableSelector() []byte { return []byte{3} }

func IsObservationWorldStashStableSelector(selector []byte) bool {
	return len(selector) == 1 && selector[0] == 3
}
func IsObservationWorldStashRosterSelector(selector []byte) bool {
	return IsObservationWorldStashSelector(selector) || IsObservationWorldStashStableSelector(selector)
}

var observationWorldStashStableFamilies = func() FamilyMask {
	var mask FamilyMask
	for _, path := range []string{"WorldPawns.ID", "WorldPawns.Stashed", "WorldPawns.FatalGuardKnown", "WorldPawns.BioKnown"} {
		bit, ok := ObservationFieldFamily(ObservationFacetVisitsWorld, path)
		if !ok {
			panic("missing world stash stable family: " + path)
		}
		mask |= bit
	}
	return mask
}()

func ObservationWorldStashStableFamilies() FamilyMask { return observationWorldStashStableFamilies }
