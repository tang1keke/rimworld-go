package modapi

import (
	"encoding/binary"
	"slices"
)

// ObservationAnimalStableSelector separates registry-owned roster families
// from computed live geometry, health, training and task admission.
// PF83 selector 1 is cultivation and 2 is pens; 3 is the visible roster.
// PF71 uses its own selector namespace.
func ObservationAnimalStableSelector(facet FacetID) []byte {
	switch facet {
	case ObservationFacetEcologyAux:
		return []byte{3}
	case ObservationFacetLivestock:
		return []byte{1}
	default:
		return nil
	}
}
func IsObservationAnimalStableSelector(facet FacetID, selector []byte) bool {
	return len(selector) == 1 && (facet == ObservationFacetEcologyAux && selector[0] == 3 || facet == ObservationFacetLivestock && selector[0] == 1)
}

var observationAnimalStableFamilies = func() map[FacetID]FamilyMask {
	out := make(map[FacetID]FamilyMask)
	for facet, paths := range map[FacetID][]string{
		ObservationFacetEcologyAux: {"Animals.Tame", "Animals.Pregnant", "Animals.Diet"},
		ObservationFacetLivestock:  {"Animals.ID", "Animals.Designated", "Animals.ManagedTame", "ManagedAnimals.ID", "Caps"},
	} {
		for _, path := range paths {
			bit, ok := ObservationFieldFamily(facet, path)
			if !ok {
				panic("missing animal stable family: " + path)
			}
			out[facet] |= bit
		}
	}
	return out
}()

// Keep the moving food meter on the current livestock projection: its high
// cadence is real, and retaining every intervening write is not a saving.
func ObservationAnimalStableFamilies(facet FacetID) FamilyMask {
	return observationAnimalStableFamilies[facet]
}

// ObservationAnimalManagementSelector selects the physical livestock
// candidates, their occupancy witnesses, and visible safety threats.
// It is not an exhaustive wildlife census or a proof of a command effect.
func ObservationAnimalManagementSelector() []byte { return []byte{4} }

// The owned management domain excludes new tame candidates. It still
// includes existing marks and actual safety/occupancy witnesses.
func ObservationAnimalOwnedManagementSelector() []byte { return []byte{5} }
func IsObservationAnimalOwnedManagementSelector(facet FacetID, selector []byte) bool {
	return IsObservationAnimalManagementSelector(facet, selector) && (selector[0] == 5 || selector[0] == 9)
}
func IsObservationAnimalPolicySelector(facet FacetID, selector []byte) bool {
	return IsObservationAnimalManagementSelector(facet, selector) && (selector[0] == 8 || selector[0] == 9)
}
func IsObservationAnimalManagementSelector(facet FacetID, selector []byte) bool {
	if facet != ObservationFacetEcologyAux || len(selector) == 0 || (selector[0] != 4 && selector[0] != 5 && selector[0] != 8 && selector[0] != 9) || (len(selector)-1)%8 != 0 {
		return false
	}
	var prev uint64
	for pos := 1; pos < len(selector); pos += 8 {
		id := binary.LittleEndian.Uint64(selector[pos : pos+8])
		if id <= prev {
			return false
		}
		prev = id
	}
	return true
}

// ObservationAnimalManagementSelectorWithTargets preserves the ordinary
// management population and includes exact outstanding physical effect targets.
// A released or unmarked animal may otherwise leave that population before
// its receipt can be reconciled. The Native visibility gate still applies.
func ObservationAnimalManagementSelectorWithTargets(ownedOnly bool, targets []uint64) []byte {
	selector := ObservationAnimalManagementSelector()
	if ownedOnly {
		selector = ObservationAnimalOwnedManagementSelector()
	}
	ids := slices.Clone(targets)
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if id != 0 {
			selector = binary.LittleEndian.AppendUint64(selector, id)
		}
	}
	return selector
}

// Policy population and combined physical population have independent
// scope identities. A subset-family reread cannot change either population.
func ObservationAnimalPolicySelector(ownedOnly bool, targets []uint64) []byte {
	selector := ObservationAnimalManagementSelectorWithTargets(ownedOnly, targets)
	selector[0] += 4
	return selector
}
func ObservationAnimalManagementTargets(selector []byte) []uint64 {
	if !IsObservationAnimalManagementSelector(ObservationFacetEcologyAux, selector) || len(selector) == 1 {
		return nil
	}
	out := make([]uint64, 0, (len(selector)-1)/8)
	for pos := 1; pos < len(selector); pos += 8 {
		out = append(out, binary.LittleEndian.Uint64(selector[pos:pos+8]))
	}
	return out
}

var observationAnimalManagementFamilies = func() FamilyMask {
	var out FamilyMask
	for _, path := range []string{"Animals.ID", "Animals.X", "Animals.Tame", "Animals.Hostile", "Animals.Health", "Animals.Pregnant", "Animals.Penned", "Animals.Training", "Animals.Diet", "LivestockTask", "Animals.RopeHandler"} {
		bit, ok := ObservationFieldFamily(ObservationFacetEcologyAux, path)
		if !ok {
			panic("missing livestock management family: " + path)
		}
		out |= bit
	}
	return out
}()

func ObservationAnimalManagementFamilies() FamilyMask { return observationAnimalManagementFamilies }

// ObservationAnimalPositionSelector binds physical position facts to explicit
// animal identities. It does not re-enumerate the management candidate domain.
func ObservationAnimalPositionSelector(targets []uint64) []byte {
	if len(targets) == 0 {
		return nil
	}
	selector := ObservationAnimalManagementSelectorWithTargets(false, targets)
	if len(selector) == 1 {
		return nil
	}
	selector[0] = 6
	return selector
}

// ObservationAnimalOccupancySelector adds the live animals actually
// occupying the selected target cells to the physical position census.
// The management policy roster does not own this transient population.
func ObservationAnimalOccupancySelector(targets []uint64) []byte {
	selector := ObservationAnimalPositionSelector(targets)
	if len(selector) != 0 {
		selector[0] = 7
	}
	return selector
}
func IsObservationAnimalOccupancySelector(facet FacetID, selector []byte) bool {
	_, ok := DecodeObservationAnimalPositionSelector(facet, selector)
	return ok && selector[0] == 7
}
func DecodeObservationAnimalPositionSelector(facet FacetID, selector []byte) ([]uint64, bool) {
	if facet != ObservationFacetEcologyAux || len(selector) <= 1 || (selector[0] != 6 && selector[0] != 7) || (len(selector)-1)%8 != 0 {
		return nil, false
	}
	ids := make([]uint64, 0, (len(selector)-1)/8)
	var previous uint64
	for at := 1; at < len(selector); at += 8 {
		id := binary.LittleEndian.Uint64(selector[at : at+8])
		if id <= previous {
			return nil, false
		}
		ids = append(ids, id)
		previous = id
	}
	return ids, true
}
func ObservationAnimalPositionFamilies() FamilyMask {
	bit, _ := ObservationFieldFamily(ObservationFacetEcologyAux, "Animals.X")
	return bit
}

// ObservationAnimalSelectedWorkFamilies is the physical state needed only
// after a herd policy selects an actual handling candidate.
func ObservationAnimalSelectedWorkFamilies() FamilyMask {
	bit, _ := ObservationFieldFamily(ObservationFacetEcologyAux, "Animals.RopeHandler")
	return ObservationAnimalPositionFamilies() | bit
}
func ObservationAnimalManagementPolicyFamilies() FamilyMask {
	return ObservationAnimalManagementFamilies() &^ ObservationAnimalSelectedWorkFamilies()
}
