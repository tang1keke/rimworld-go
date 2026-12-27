// SPDX-License-Identifier: GPL-3.0-only

package behavior

// HuntTargetPair selects one original resident and one original animal.
type HuntTargetPair struct{ Pawn, Animal uint64 }

// HuntTargetWitness is a current, non-authorizing observation of the native
// hunting prerequisites and ordinary movement route. Ready is not a job
// reservation or a promise of the scheduler's next choice.
type HuntTargetWitness struct {
	Pawn, Animal, ReservedBy                                                                                      uint64
	Known, Marked, Wild, WorkEnabled, WeaponEligible, Idle, Postponed, AreaAllowed, RouteKnown, RouteFound, Ready bool
	From, TargetCell, End                                                                                         Cell
	Path                                                                                                          []Cell
	// Physical facts of the exact selected prey, not a nomination policy.
	TargetFacts *ObservationHuntAnimal
}

// ObservationHuntAnimal is the compact detached native wildlife fact.
type ObservationHuntAnimal struct {
	ID                                                 uint64
	X, Y                                               int
	Species                                            string
	Fogged, Tame, TameMark, Designated, Penned, Bonded bool   `cbor:",omitempty"`
	Hostile, Manhunter, Downed, Mech, Dormant, Leaving bool   `cbor:",omitempty"`
	Revenge                                            int    `cbor:",omitempty"`
	TargetID                                           uint64 `cbor:",omitempty"`
	HarvestKnown, Edible, Predator, Explosive          bool   `cbor:",omitempty"`
	MeatKind                                           string `cbor:",omitempty"`
	MeatPotential                                      int    `cbor:",omitempty"`
}

type HuntTargetReadinessProbe interface {
	HuntTargetReadiness(mapID uint32, pairs []HuntTargetPair) ([]HuntTargetWitness, bool)
}
