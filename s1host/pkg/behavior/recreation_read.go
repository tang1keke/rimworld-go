// SPDX-License-Identifier: GPL-3.0-only

package behavior

// RecreationOpportunity is one of the native bounded Seek candidates with
// an actually free, allowed and reachable interaction cell. These are
// pre-StartJob opportunities, not permission or a promised job result.
type RecreationOpportunity struct {
	ID                  uint64
	Kind, Joy, Job      string
	X, Y                int
	NeedsPower, Powered bool
}

type RecreationJobFact struct {
	Pawn                                   uint64
	Resident, Standing                     bool
	ActiveJob, ActiveJoy                   string
	ActiveFacility                         uint64
	ActivePerforming, ActiveFacilityUsable bool
	FacilityRetryAt                        uint64
	Facilities                             []RecreationOpportunity
	// WanderAvailable is the existence of an admissible native solitary
	// target, not a guarantee the simulation's random draws will select it.
	WanderAvailable bool
}

// RecreationJobRead returns facts for the specified current map roster IDs.
// It neither chooses a schedule nor starts/interrupts a job.
type RecreationJobRead interface {
	RecreationJobs(mapID uint32, ids []uint64) ([]RecreationJobFact, bool)
}
