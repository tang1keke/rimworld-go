// SPDX-License-Identifier: GPL-3.0-only

package behavior

// PawnClinicalReadView is an optional exact, current native clinical
// projection. It does not imply the full Pawn or PawnOperationalFacts
// contract, a complete roster, or authorization to execute any command.
// The caller must verify the selected IDs and the observation's scope.
type PawnClinicalReadView interface {
	PawnClinical(mapID uint32, ids []uint64) ([]PawnClinicalRow, bool)
}

type PawnClinicalRow struct {
	Pawn         PawnClinicalIdentity
	FactsPresent bool
	Facts        PawnClinicalFacts
}

type PawnClinicalIdentity struct {
	ID                                 uint64
	X, Y                               int
	Alive, Colonist, Drafted, Prisoner bool
}

// PawnClinicalFacts uses the existing native health, care and need groups.
// DoctorWork, HaulWork and MedicineSkill refer only to their exact native columns.
// ReservationCount counts owned native claim entries, not reserved quantities.
// This is not complete Work, Skills, Job, Schedule or Mood evidence.
type PawnClinicalFacts struct {
	ID, Map, Tick                                           uint64
	X, Y                                                    int
	Alive, Colonist, Visitor, HomeVisibleKnown, HomeVisible bool
	Drafted, Asleep, Breaking, OrderDue                     bool
	Break                                                   string
	QueuedOrderCount                                        int
	Needs                                                   PawnNeedsFacts
	Health                                                  PawnHealthFacts
	Care                                                    PawnCareFacts
	Job                                                     PawnClinicalJob
	DoctorWork                                              PawnWorkFact
	DoctorWorkKnown                                         bool
	HaulWork                                                PawnWorkFact
	HaulWorkKnown                                           bool
	ReservationCount                                        int
	ReservationCountKnown                                   bool
	MedicineSkill                                           PawnSkillFact
	MedicineSkillKnown                                      bool
	ScheduleCurrent                                         string
}

type PawnClinicalJob struct {
	Kind, State, Source                          string
	Active, Forced, Idle                         bool
	Target, Destination                          uint64
	TargetX, TargetY, DestinationX, DestinationY int
}
