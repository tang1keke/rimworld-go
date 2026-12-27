// SPDX-License-Identifier: GPL-3.0-only

package behavior

// CombatPairRequest selects a home resident and a visible living animal
// or hostile humanlike. Both directions are observed at the same native K.
type CombatPairRequest struct {
	Pawn, Target uint64
	Approach     bool // opt-in actual current ordinary routes, never a full-map search
}

// CombatParticipant is actual current state, not a safety verdict.
// BleedHours is the native rounded hourly count, -1 means no positive
// bleeding when BleedKnown; HasBody distinguishes unmaterialized bodies.
type CombatParticipant struct {
	ID                                              uint64
	Cell                                            Cell
	Kind, Species                                   string
	HP, MaxHP                                       int
	Standing, Downed, Drafted, CanViolence, Hostile bool
	ReadyAfterDraft                                 bool
	Target                                          uint64
	TargetKnown                                     bool // false withholds target-specific attack progress
	BleedKnown, HasBody                             bool
	BleedHours                                      int
	BleedDeathTicks                                 uint64 // earliest current-rate medical-phase horizon; only meaningful if BleedHours >= 0
	MovingKnown                                     bool
	StraightTicks, DiagonalTicks                    int // base current gait/body/stat, before destination cost or stagger
	// FastestStepTicks is a native lower bound for ordinary animal
	// movement on any ground/floor, at healthy capacity and fastest gait.
	// Zero means no such bound. No map cell or future path is disclosed.
	FastestStepTicks                     int `json:",omitempty" cbor:",omitempty"`
	NextMoveAt, StaggerUntil             uint64
	AttackJob                            bool
	WorkLeft, BurstLeft                  int
	AnimalCooldown, Revenge              int
	Pack, Legendary, Predator, Explosive bool
	Mech, Dormant                        bool
	StunUntil                            uint64
}

// CombatToolFact is one possible current native attack tool. Bounds
// include the native melee damage draw; weight is the actual pick weight.
type CombatToolFact struct {
	Name, Form                                          string
	DamageMin, DamageMax, Penetration, Cooldown, Weight int
}

// CombatAttackFact is conditional on the current pair and its geometry.
// No field promises a hit, future attack, permission, or survival.
// AfterArmorMin/Max bound ONE direct hit against current layers/charge,
// not sustained damage after shield depletion, wear or body changes.
type CombatAttackFact struct {
	Known, Ready, InRange, InSight, Melee, RangedAvailable                       bool
	Range, MinRange                                                              int
	RawDamage, Penetration, Warmup, Cooldown, Burst, BurstTicks, ProjectileSpeed int
	Form                                                                         string
	BlastKind                                                                    string
	BlastRadiusMilli, ScatterCells                                               int
	FiniteUses, SingleUse                                                        bool
	UsesLeft                                                                     int
	AimPermille, CoverPermille, DodgePermille                                    int
	HitKnown                                                                     bool // conditional direct trajectory including current interception / melee dodge; not future damage
	HitMinPermille, HitMaxPermille                                               int
	HitPermille                                                                  int
	Tools                                                                        []CombatToolFact
	DamageKnown, ArmorKnown                                                      bool
	DamageMin, DamageMax, AfterArmorMin, AfterArmorMax                           int
	FirstKnown                                                                   bool
	AfterDraft                                                                   bool // hypothetical ordinary sleeper interruption, not current attack readiness
	FirstMinTicks, FirstMaxTicks, BurstMin, BurstMax, DirectFlightTicks          int
	CycleKnown                                                                   bool
	CycleMin, CycleMax                                                           int // between melee attempts or complete ranged bursts, before movement
}

type CombatPairWitness struct {
	ApproachRequested              bool
	Pawn, Target                   uint64
	Known                          bool
	Actor, Other                   CombatParticipant
	Outgoing, Incoming             CombatAttackFact
	OutgoingFlight, IncomingFlight CombatDirectedFlight
	Support, Contact               *CombatApproach
	SupportAttack, ContactAttack   *CombatAttackFact
}

// CombatDirectedFlight counts already-launched non-building projectiles with
// the exact source/target identities. It is separate from the next attack
// cycle. PublicKnown requires a fully public map or a source whose
// immutable native attack cannot launch projectiles (never a mutable
// equipped weapon or current cooldown). All fields are zero when unknown;
// knownness does not depend on the existence of any hidden projectile.
// RawDamageUpper sums direct pre-armor damage, not guaranteed future wounds.
// LatestTicks bounds remaining unobstructed projectile phases; any shot may
// stop sooner. Zero does not exclude collateral or other-source shots, traps,
// secondary explosions, fire, or another source of injury.
type CombatDirectedFlight struct {
	PublicKnown           bool
	Count, RawDamageUpper int
	LatestTicks           int
}

// CombatApproach is the observed native route to the first reachable
// attack geometry for this frozen pair. It does not promise the moving
// other participant will remain there or exclude future alternative routes.
type CombatApproach struct {
	Known, Found bool
	Path         []Cell
	Timing       *RouteTiming
}

// RouteTiming uses the original selected path, current motion and per-cell
// native step costs. Arrival is positional arrival; Ready includes the
// last step's wait (empty route: both zero). Future collision, door waits, injury, weather and
// route changes are excluded. It is not an unconditional ETA.
type RouteTiming struct {
	Known                    bool
	ArrivalTicks, ReadyTicks uint64
	// Current obstructions are visible facts, not predicted wait times.
	ClearOfCurrentBlockers, DoorFree bool
	End                              Cell
	// Optional exact per-step positional arrival offsets in a timed
	// point-route witness. Same native timing owner as Arrival/Ready.
	// Nil means the legacy aggregate timing only.
	StepArrivalTicks []uint64 `json:",omitempty" cbor:",omitempty"`
}

type CombatEvidenceProbe interface {
	CombatPairs(mapID uint32, requests []CombatPairRequest) ([]CombatPairWitness, bool)
	TimedPawnPaths(mapID uint32, requests []PawnPathRequest, reach int) ([]PawnPathWitness, bool)
}
