// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// PawnAdapterSelectedV1 is ONLY W8's selected Native pawn subset. In
// particular its omitted fields (social, drugs, routes, reservations,
// complete medical, owner ACL) are UNKNOWN, not absent or false. Never cast
// this to PawnFacts or authorize an S1 player/native command from it.
//
// SourceRevision is the Game's EPHEMERAL view-generation (viewGen+1): it may
// reset or reuse a value on fresh Game/Save, map reopen, and a new session.
// It is not a durable changed-since or deletion/tombstone ledger.
type PawnAdapterSelectedV1 struct {
	SourceKnown                bool
	Coverage                   string
	SourceMap                  uint32
	SourceTick, SourceRevision uint64
	Facts                      PawnAdapterSelectedFactsV1
}

// PawnAdapterSelectedFactsV1 is exactly the subset W11 QueryFacet76 makes
// available. Its independent type prevents using a partial observation as
// a complete PawnFacts or fabricating a native approval or right.
type PawnAdapterSelectedFactsV1 struct {
	ID, Map, Tick                              uint64
	Colonist, Visitor, Alive, Asleep, Breaking bool
	QueuedOrderCount                           int
	OrderDue                                   bool
	Needs                                      struct{ Hunger, Rest, Recreation, Mood int }
	Job                                        struct {
		Kind, Source   string
		Active, Forced bool
	}
	Work            []PawnWorkFact
	Skills          []PawnSkillFact
	Thoughts        []PawnThoughtFact
	BreakThresholds PawnBreakThresholds
	Schedule        PawnScheduleFacts
	Health          struct {
		Status                    string
		Bleeding, InfectionLosing bool
		BleedDeathHours           int
	}
	Care struct{ Resting, NeedsTending bool }
	Diet struct{ Allows, DesperateAllows map[string]bool }
	Pack struct{ Items []PawnAdapterSelectedPackV1 }
}

// PawnAdapterSelectedPackV1 preserves original Native source order and only
// the selected nutrition/material facts, not complete inventory ownership.
type PawnAdapterSelectedPackV1 struct {
	ID                                     uint32
	Kind                                   string
	Quantity, NutritionPerItem, FreshTicks int
	IsMeal, Rotten                         bool
}

// PawnAdapterSelectedReadView is optional on a ReadView. When available,
// false means UNKNOWN/MISSING/STALE, not an invitation to call the older
// full-facts producer or to synthesize a default. Its actual source is W8
// Game.BehaviorPawnAdapterNativeBatchV1 in the SAME scoped tick/map.
// Consumers without this optional port use the explicitly old Probe path.
type PawnAdapterSelectedReadView interface {
	PawnAdapterSelectedBatch(mapID uint32, ids []uint64) ([]PawnAdapterSelectedV1, bool)
}

// PawnAdapterPublicV1 is the exact PUBLIC Pawn subset of W11 facet76. It
// must not be promoted to a complete native Pawn, nor used as authorization
// for a player order, diet, owner/grant, drug, care or reservation.
type PawnAdapterPublicV1 struct {
	ID                                         uint64
	X, Y                                       int
	Alive, Colonist, Prisoner, Drafted, HasBed bool
	NoTorsoClothing, NoLegClothing             bool
	Recreation, Mood                           int
	CookReady, CraftReady                      bool
	Job                                        string
	State                                      struct {
		Hunger   int
		Starving bool
	}
}

// PawnAdapterPublicRowV1 is a detached same-map/tick read. The ordinary
// facet76 JSON still contains only its Pawn field; SourceKnown and scope
// remain a private ReadView attestation and cannot mint a user permission.
type PawnAdapterPublicRowV1 struct {
	SourceKnown bool
	SourceMap   uint32
	SourceTick  uint64
	Pawn        PawnAdapterPublicV1
}

// PawnAdapterPublicReadView lets a scoped caller avoid constructing the
// unrelated FULL behavior.Pawn/medical/clinic/gear/job/social projection.
// False on an implemented optional port is UNKNOWN and must fail closed;
// ONLY ReadViews that do not implement this port can use legacy Pawn(s).
type PawnAdapterPublicReadView interface {
	PawnAdapterPublicBatch(mapID uint32, ids []uint64) ([]PawnAdapterPublicRowV1, bool)
}
