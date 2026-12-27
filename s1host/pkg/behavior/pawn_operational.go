// SPDX-License-Identifier: GPL-3.0-only

package behavior

// PawnOperationalFacts is the exact operational part of PawnFacts. It has
// no social opinion or interaction census. It is not a full PawnFacts value.
type PawnOperationalFacts struct {
	ID   uint64
	Map  uint64
	Name string
	X, Y int
	Tick uint64

	// CanTalk: it can speak (the talking capacity); Asleep: sleeping now.
	CanTalk, Asleep bool
	Colonist        bool
	// Visitor: a visiting party member or guest on this map; Alive: not dead.
	Visitor, Alive bool
	// HomeVisible identifies membership in the actual visible, living local
	// home resident roster. Absent HomeVisibleKnown is a legacy/unknown fact.
	HomeVisibleKnown bool `json:",omitempty" cbor:",omitempty"`
	HomeVisible      bool `json:",omitempty" cbor:",omitempty"`
	Drafted          bool
	Breaking         bool
	Break            string
	QueuedOrderCount int
	OrderDue         bool
	// FatalGuardKnown distinguishes actual native guard mode (including Off)
	// from a source that has not supplied it. This is not owner authorization.
	FatalGuardKnown   bool
	FatalGuardMode    uint8
	BioKnown          bool     `json:",omitempty" cbor:",omitempty"`
	AgeDays           int      `json:",omitempty" cbor:",omitempty"`
	BiologicalAgeRate int32    `json:",omitempty" cbor:",omitempty"`
	TraitKeys         []string `json:",omitempty" cbor:",omitempty"`
	// Wielded is the weapon kind the pawn holds ("" fists).
	Wielded string

	Needs           PawnNeedsFacts
	Job             PawnJobFacts
	Work            []PawnWorkFact  // in native work.Order tie-break order
	Skills          []PawnSkillFact // every skill, in native order
	Thoughts        []PawnThoughtFact
	BreakThresholds PawnBreakThresholds
	Schedule        PawnScheduleFacts
	Health          PawnHealthFacts
	Care            PawnCareFacts
	Diet            PawnDietFacts
	Pack            PawnPackFacts
	// SpeechNeedBands are the need bands a pawn's speech reads: "hungry",
	// "tired", "low_mood", then "injured"; "comfortable" when none.
	SpeechNeedBands []string
	Drugs           PawnDrugFacts

	// Reservations are every current native claim held by this pawn, in
	// reservation-table order. Count is zero for a whole-entity claim and
	// positive for a count claim; Tile selects X,Y instead of Target.
	Reservations []PawnReservationFact
}

// Operational selects the exact non-social fields without recalculating them.
func (f PawnFacts) Operational() PawnOperationalFacts {
	return PawnOperationalFacts{
		ID:               f.ID,
		Map:              f.Map,
		Name:             f.Name,
		X:                f.X,
		Y:                f.Y,
		Tick:             f.Tick,
		CanTalk:          f.CanTalk,
		Asleep:           f.Asleep,
		Colonist:         f.Colonist,
		Visitor:          f.Visitor,
		Alive:            f.Alive,
		HomeVisibleKnown: f.HomeVisibleKnown,
		HomeVisible:      f.HomeVisible,
		Drafted:          f.Drafted,
		Breaking:         f.Breaking,
		Break:            f.Break,
		QueuedOrderCount: f.QueuedOrderCount,
		OrderDue:         f.OrderDue,
		FatalGuardKnown:  f.FatalGuardKnown,
		FatalGuardMode:   f.FatalGuardMode,
		BioKnown:         f.BioKnown, AgeDays: f.AgeDays, BiologicalAgeRate: f.BiologicalAgeRate, TraitKeys: f.TraitKeys,
		Wielded:         f.Wielded,
		Needs:           f.Needs,
		Job:             f.Job,
		Work:            f.Work,
		Skills:          f.Skills,
		Thoughts:        f.Thoughts,
		BreakThresholds: f.BreakThresholds,
		Schedule:        f.Schedule,
		Health:          f.Health,
		Care:            f.Care,
		Diet:            f.Diet,
		Pack:            f.Pack,
		SpeechNeedBands: f.SpeechNeedBands,
		Drugs:           f.Drugs,
		Reservations:    f.Reservations,
	}
}

// PawnOperationalRead reads the explicitly selected operational source at current K.
type PawnOperationalRead interface {
	PawnOperationalFacts(mapID uint32, pawn uint64) (PawnOperationalFacts, bool)
}

// PawnOperationalBatchRead reads the selected ordered IDs in one native map
// scope. It returns the same detached facts as PawnOperationalRead.
type PawnOperationalBatchRead interface {
	PawnOperationalFactsBatch(mapID uint32, ids []uint64) ([]PawnOperationalFacts, bool)
}
