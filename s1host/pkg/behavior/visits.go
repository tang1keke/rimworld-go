// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "slices"

// VisitGroup is the native arrival and departure state of a visitor party.
// Member IDs are also their stable remembered person IDs in this world.
type VisitGroup struct {
	ID, Leader         uint64
	MapID              uint32
	Kind               string
	Phase              string
	Faction            int
	ArrivedAt, LeaveAt uint64
	Members            []VisitMember
}

// VisitMember carries identity, age and skill facts from the native person
// record, together with the current job state of the physical map pawn.
type VisitMember struct {
	PawnID, PersonID                                                       uint64
	Name                                                                   string
	AgeYears                                                               int
	Role                                                                   uint8
	Present, Alive, Leaving, Busy, Strolling, Eating, Carried, MentalBreak bool
	Rations                                                                uint8
	ColonyFood                                                             bool
	Hunger                                                                 int
	Ate                                                                    bool
	LastMeal                                                               string
	LeaveAt                                                                uint64
	Skills                                                                 []VisitSkill
	// Only present native visitors have current social evidence.
	// Relations are actual recent interaction peers in the original
	// opinion roster, not a recruitment decision or guessed relationship.
	SocialKnown  bool
	Relations    []VisitRelation
	JoinLetterID uint64
}

type VisitRelation struct {
	Other                 uint64
	Opinion, OtherOpinion int
	LastInteractionTick   uint64
}

type VisitSkill struct {
	Key     string
	Level   uint8
	Passion uint8
}

func (v VisitGroup) Clone() VisitGroup {
	v.Members = slices.Clone(v.Members)
	for i := range v.Members {
		v.Members[i].Skills = slices.Clone(v.Members[i].Skills)
		v.Members[i].Relations = slices.Clone(v.Members[i].Relations)
	}
	return v
}
