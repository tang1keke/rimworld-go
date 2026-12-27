package modapi

// ObservationOperationalStableSelector requests the Native writer-backed
// operational roster, independently of current-time and computed facts.
// It is a complete map roster, not an individual-pawn probe.
func ObservationOperationalStableSelector() []byte { return []byte{1} }

func IsObservationOperationalStableSelector(selector []byte) bool {
	return len(selector) == 1 && selector[0] == 1
}

// These are the fields whose existing physical pawn writers cover the
// operational alias. Native tests require equality with its actual mask.
// Do not add a computed family here before its real writer is joined.
var observationOperationalStableFamilies = func() FamilyMask {
	var mask FamilyMask
	for _, path := range []string{"Operational.ID", "Operational.X", "Operational.Drafted", "Operational.FatalGuardKnown", "Operational.Job.Path", "Operational.Skills", "Pawn.Apparel", "Operational.Wielded", "Operational.BioKnown", "Pawn.Alive", "Operational.OrderDue", "Operational.Work", "Pawn.DoctorReady", "Operational.Diet", "Operational.Care.CareLevel", "Pawn.HasBed", "Operational.Needs.Hunger", "Operational.Job.Kind", "Operational.Job.Target", "Operational.Job.WorkLeft", "Operational.Health.Status", "Operational.Health.HasBody", "Operational.Health.ConsciousnessPermille", "Operational.Break", "Operational.Reservations", "Operational.PackItems"} {
		bit, ok := ObservationFieldFamily(ObservationFacetPawnOperational, path)
		if !ok {
			panic("missing operational stable family: " + path)
		}
		mask |= bit
	}
	return mask
}()

func ObservationOperationalStableFamilies() FamilyMask { return observationOperationalStableFamilies }

// The two physical operational reads use the same visible population.
// Other selectors remain genuinely selected domains.
// ObservationBuildingPowerSelector addresses only buildings with a Native power role.
func ObservationBuildingPowerSelector() []byte { return []byte{1} }

func IsObservationBuildingPowerSelector(selector []byte) bool {
	return len(selector) == 1 && selector[0] == 1
}

func IsObservationMapRosterRead(read FacetFamilies) bool {
	return len(read.Selector) == 0 || read.Facet == ObservationFacetPawnOperational && IsObservationOperationalStableSelector(read.Selector) || IsObservationAnimalStableSelector(read.Facet, read.Selector)
}

// ObservationGearEquipSelector separates the actual ground equipment rows
// from the pawn policy roster. Stock quantities and positions use PF82.
func ObservationGearEquipSelector() []byte { return []byte{1} }
func IsObservationGearEquipSelector(selector []byte) bool {
	return len(selector) == 1 && selector[0] == 1
}

// ObservationForageLocalMarkedSelector selects actual visible wild food marks
// anywhere and food plants in a caller-specified square around Native home.
func ObservationForageLocalMarkedSelector(radius int) []byte {
	if radius < 0 || radius > 65535 {
		return nil
	}
	return []byte{1, byte(radius), byte(radius >> 8)}
}
func DecodeObservationForageLocalMarkedSelector(selector []byte) (int, bool) {
	if len(selector) != 3 || selector[0] != 1 {
		return 0, false
	}
	return int(selector[1]) | int(selector[2])<<8, true
}
