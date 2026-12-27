package modapi

import "encoding/binary"

// Cultivation excludes wild food rows already owned by FoodForage.
// The versioned selector prevents reuse of the former overlapping census.
func ObservationCultivationPlantSelector() []byte { return []byte{2} }

// ObservationHarvestPlantSelector names the exact physical plant IDs
// already owned by pending harvest intents. Absence in this completed
// scope is absence from the Native visible plant owner, not a candidate filter.
func ObservationHarvestPlantSelector(ids []uint64) []byte {
	if len(ids) == 0 || len(ids) > 128 {
		return nil
	}
	out := []byte{3}
	var last uint64
	for _, id := range ids {
		if id == 0 || id <= last || id == ^uint64(0) {
			return nil
		}
		out = binary.LittleEndian.AppendUint64(out, id)
		last = id
	}
	return out
}

func DecodeObservationHarvestPlantSelector(selector []byte) ([]uint64, bool) {
	if len(selector) < 9 || selector[0] != 3 || (len(selector)-1)%8 != 0 || (len(selector)-1)/8 > 128 {
		return nil, false
	}
	ids := make([]uint64, 0, (len(selector)-1)/8)
	var last uint64
	for i := 1; i < len(selector); i += 8 {
		id := binary.LittleEndian.Uint64(selector[i : i+8])
		if id == 0 || id <= last || id == ^uint64(0) {
			return nil, false
		}
		ids = append(ids, id)
		last = id
	}
	return ids, true
}
