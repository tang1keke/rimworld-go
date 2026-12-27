package modapi

import "rimworld-go/internal/application/game/behavior"

// ObservationLivestockTask contains the native task-specific facts of a
// visible live animal. Identity, species, ownership, mark, diet, downed
// state and pregnancy are the same registry facts in the visible PF83
// row and are intentionally not repeated here. Penned, PenTarget,
// Leaving, Master and Bond retain their Native task meaning rather than
// substituting the public display's different projection.
// A known nil value means the visible registry row has no live task row.
type ObservationLivestockTask struct {
	PenTarget, Master, Bond                                                 uint64
	Mode, ProductKind                                                       string
	MinHandling, TameNutrition, Food, TameChancePermille, BestHandlerSkill  int
	Leaving, Penned, Pet, CanTame, TameFeedAvailable                        bool
	TrainGuard, GuardOn, GuardLearned, TrainDue, ProductKnown, ProductReady bool
}

// ObservationHuntAnimal is the exact visible wildlife row consumed by hunt,
// not the public/UI animal record or a route admission. All visible occupants
// remain represented even if they cannot be hunted.
type ObservationHuntAnimal = behavior.ObservationHuntAnimal
