package modapi

import "testing"

func TestObservationNotificationMasksMatchPublicFields(t *testing.T) {
	for _, tt := range []struct {
		facet  FacetID
		mask   FamilyMask
		fields []string
	}{
		{ObservationFacetItems, observationItemNotificationMask, []string{"ID", "X", "Count", "Forbidden", "StorageZone", "Food", "DiedAt", "Condition", "WeaponStats"}},
		{ObservationFacetStockSource, observationStockSourceNotificationMask, []string{"ID", "X", "Quantity", "Forbidden", "Rotten", "StorageZone"}},
		{ObservationFacetMapStock, observationMapStockNotificationMask, []string{"ID", "Fogged", "Quantity", "Deliverable", "Forbidden", "Storage", "HomeReachable"}},
		{ObservationFacetBuildings, observationBuildingNotificationMask, []string{"ID", "X", "HP", "Deconstruct", "Ruin", "DoorOpen", "Bench", "Burner", "Electric", "Bed", "GraveFilled", "TroughFill", "Thermostat"}},
		{ObservationFacetAreas, observationAreaNotificationMask, []string{"Stockpiles.ID", "Stockpiles.Cells", "Stockpiles.Config", "Stockpiles.Capacity", "Anchor", "Areas.ID", "Areas.Mask"}},
		{ObservationFacetPawnOperational, observationOperationalNotificationMask, []string{"Operational.ID", "Pawn.Alive", "Operational.Drafted", "Pawn.HasBed", "Pawn.Apparel", "Operational.Work", "Operational.Skills", "Operational.Health.Status", "Operational.Diet", "Operational.Wielded", "Operational.OrderDue", "Operational.FatalGuardKnown", "Operational.Health.ConsciousnessPermille", "Operational.Care.CareLevel", "Operational.Health.HasBody", "Operational.Break", "Operational.PackItems"}},
		{ObservationFacetPawnClinical, observationClinicalNotificationMask, []string{"Pawn.ID", "Facts.Alive", "Facts.Drafted", "Facts.OrderDue", "Facts.Health.Status", "Facts.Health.ConsciousnessPermille", "Facts.MedicineSkill", "FactsPresent"}},
		{ObservationFacetPrisonCurrent, observationPrisonCurrentNotificationMask, []string{"MedicineReserve", "Demand"}},
		{ObservationFacetHomeReach, observationHomeReachNotificationMask, []string{"Width", "Bits"}},
		{ObservationFacetCurrentGroundFacts, observationGroundNotificationMask, []string{"Ground.Terrain", "Ground.InHome", "FirstLoose", "GrowRefusal"}},
		{ObservationFacetVisiblePlants, observationCultivationPlantNotificationMask, []string{"ID", "X", "Harvestable", "Designated", "ZoneID", "BlightKnown"}},
		{ObservationFacetWoodCut, observationWoodNotificationMask, []string{"ID", "X", "Mature", "ClaimOwner", "WoodYield"}},
		{ObservationFacetFoodForage, observationForageNotificationMask, []string{"Candidates.ID", "Candidates.X", "Candidates.Harvestable", "Candidates.Reachable"}},
		{ObservationFacetEcologyAux, observationGrowZoneNotificationMask, []string{"GrowZones"}},
	} {
		var want FamilyMask
		for _, field := range tt.fields {
			bit, ok := ObservationFieldFamily(tt.facet, field)
			if !ok {
				t.Fatalf("facet %d: missing writer field %s", tt.facet, field)
			}
			want |= bit
		}
		if tt.mask != want {
			t.Fatalf("facet %d: writer mask %x, public fields %x", tt.facet, tt.mask, want)
		}
	}

}
