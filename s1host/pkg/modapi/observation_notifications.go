// SPDX-License-Identifier: GPL-3.0-only

package modapi

import "encoding/binary"

// ObservationNotificationFamilies reports the families whose actual physical
// journal writers also deliver ObservationChanged. It is notification
// coverage only, not read coverage, a value, or a request to acquire every
// such family. The subscriber chooses its exact invalidations. Current-only
// computations and continuously sampled clocks/needs/progress retain their
// independent acquisition contracts.
//
// A full map roster and an exact cell selection are the same physical
// writer domain. Families without a joined notification owner are omitted.
func ObservationNotificationFamilies(facet FacetID, selector []byte) FamilyMask {
	switch facet {
	case ObservationFacetItems:
		if len(selector) == 0 {
			// Rot age is a sampled/continuous dependency.
			return observationItemNotificationMask
		}
	case ObservationFacetStockSource:
		if len(selector) == 0 {
			return observationStockSourceNotificationMask
		}
	case ObservationFacetMapStock:
		if len(selector) == 0 {
			return observationMapStockNotificationMask
		}
	case ObservationFacetBuildings:
		if len(selector) == 0 {
			return observationBuildingNotificationMask
		}
	case ObservationFacetAreas:
		if len(selector) == 0 {
			return observationAreaNotificationMask
		}
	case ObservationFacetPawnOperational:
		if len(selector) == 0 || IsObservationOperationalStableSelector(selector) {
			return observationOperationalNotificationMask
		}
	case ObservationFacetHomeReach:
		if len(selector) == 0 {
			return observationHomeReachNotificationMask
		}
	case ObservationFacetPawnClinical:
		if len(selector) == 0 {
			return observationClinicalNotificationMask
		}
	case ObservationFacetPrisonCurrent:
		if len(selector) == 0 {
			// The existing medicine reserve and prison-duty writers own
			// stock-linked changes. These are notification families only;
			// PF114 remains a current-only Native acquisition.
			return observationPrisonCurrentNotificationMask
		}
	case ObservationFacetVisiblePlants:
		// Only the actual selected cultivation complement owns these
		// notifications. Full/explicit harvest views have their own owners.
		if len(selector) == 1 && selector[0] == 2 {
			return observationCultivationPlantNotificationMask
		}
	case ObservationFacetWoodCut:
		// Only the actual material population journals (global and local)
		// own these notifications. Exact footprint and unselected rows
		// retain their separate acquisition contract.
		if len(selector) == 1 && selector[0] == 1 || len(selector) == 5 && selector[0] == 3 && binary.LittleEndian.Uint32(selector[1:]) <= 512 {
			return observationWoodNotificationMask
		}
	case ObservationFacetFoodForage:
		_, local := DecodeObservationForageLocalMarkedSelector(selector)
		if len(selector) == 0 || local {
			return observationForageNotificationMask
		}
	case ObservationFacetEcologyAux:
		if len(selector) == 1 && selector[0] == 1 {
			return observationGrowZoneNotificationMask
		}
	case ObservationFacetCurrentGroundFacts:
		if len(selector) != 0 && len(selector)%8 == 0 && len(selector)/8 <= 512 {
			return observationGroundNotificationMask
		}
	}
	return 0
}

// These masks name the already writer-owned fields, not semantic event
// sources or an independent set of physical predicates. The Native journal
// append/fence is the only producer. No computed bill state or timed ground
// family is claimed here.
// The public family wire bits are append-only. These masks select only the
// certified writer subset; the test resolves every named field against the
// authoritative family table. Constants avoid dynamic startup in the Guest.
const (
	observationItemNotificationMask        FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<6 | 1<<7 | 1<<8 | 1<<9                                 // identity, position, quantity, designation, storage, food, corpse, condition, weapon_stats
	observationStockSourceNotificationMask FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5                                                      // identity, position, quantity, designation, decay, storage
	observationMapStockNotificationMask    FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6                                               // identity, position, quantity, classification, designation, storage, access
	observationBuildingNotificationMask    FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6 | 1<<8 | 1<<9 | 1<<10 | 1<<11 | 1<<12 | 1<<13 // identity, position, durability, designation, ownership, door, bench, fuel, power, bed, grave, trough, temperature
	observationAreaNotificationMask        FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6                                               // stockpile_identity, stockpile_geometry, stockpile_policy, stockpile_capacity, anchor, area_identity, area_geometry
	// Native owns these discrete stable transitions. Do not opt continuous
	// position, needs, job progress/assignment, or computed readiness into
	// ordinary event wake merely because their values are readable.
	observationOperationalNotificationMask      FamilyMask = 1<<0 | 1<<2 | 1<<3 | 1<<5 | 1<<6 | 1<<9 | 1<<10 | 1<<14 | 1<<16 | 1<<19 | 1<<21 | 1<<22 | 1<<27 | 1<<31 | 1<<43 | 1<<44 | 1<<46
	observationClinicalNotificationMask         FamilyMask = 1<<0 | 1<<2 | 1<<3 | 1<<5 | 1<<7 | 1<<8 | 1<<16 | 1<<19
	observationPrisonCurrentNotificationMask    FamilyMask = 1<<0 | 1<<1 // medicine reserve, actual prison demand
	observationHomeReachNotificationMask        FamilyMask = 1<<0 | 1<<1
	observationCultivationPlantNotificationMask FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5
	observationWoodNotificationMask             FamilyMask = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4
	observationForageNotificationMask           FamilyMask = 1<<1 | 1<<2 | 1<<3 | 1<<4
	observationGrowZoneNotificationMask         FamilyMask = 1 << 14
	observationGroundNotificationMask           FamilyMask = 1<<1 | 1<<4 | 1<<7 | 1<<8 // terrain, area, occupancy, zone_eligibility
)

// ObservationNotificationWriterFamilies is the map-wide union for the
// physical journal's writer. It is also used when a real continuity fence
// does not have exact IDs.
func ObservationNotificationWriterFamilies(facet FacetID) FamilyMask {
	switch facet {
	case ObservationFacetCurrentGroundFacts:
		return observationGroundNotificationMask
	case ObservationFacetVisiblePlants:
		return observationCultivationPlantNotificationMask
	case ObservationFacetEcologyAux:
		return observationGrowZoneNotificationMask
	case ObservationFacetWoodCut:
		return observationWoodNotificationMask
	}
	return ObservationNotificationFamilies(facet, nil)
}

// ObservationChangeMatches is the same public row-identity convention as
// the Native selected read. Only an explicit broad fence (ID zero) matches
// every selection for that facet. The caller checks the event's map and
// its own declared acquisition mask; no policy is implied here.
func ObservationChangeMatches(read FacetFamilies, change ObservationChange) bool {
	if change.Facet != read.Facet || read.Families&FamilyMask(change.Families)&ObservationNotificationFamilies(read.Facet, read.Selector) == 0 {
		return false
	}
	if change.ID == 0 || len(read.Selector) == 0 || read.Facet == ObservationFacetPawnOperational && IsObservationOperationalStableSelector(read.Selector) {
		return true
	}
	// The cultivation notification is produced by the selected
	// complement's journal. Forage notifications include the full domain
	// and the selected marked-membership transition; local readers may
	// conservatively receive a wild-plant write outside their square.
	if read.Facet == ObservationFacetVisiblePlants || read.Facet == ObservationFacetFoodForage || read.Facet == ObservationFacetEcologyAux || read.Facet == ObservationFacetWoodCut {
		return true
	}
	if read.Facet == ObservationFacetCurrentGroundFacts {
		for selector := read.Selector; len(selector) >= 8; selector = selector[8:] {
			if binary.LittleEndian.Uint64(selector[:8])+1 == change.ID {
				return true
			}
		}
	}
	return false
}
