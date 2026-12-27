// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import (
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/animal/training"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/sim/entity"
)

// State is one animal as a detached value: a copy of the nine groups an
// active animal's Live points into, and the form it is saved in. A field
// belongs to exactly one group.
//
// Saves from before the groups hold an animal as one flat record, and gob
// fills it in by matching each name to a promoted field here. So the groups
// stay embedded by value, and no field shares its name with a group or with
// a field of another group (TestStateKeepsFlatSavesReadable).
type State struct {
	Identity
	Vitals
	Intent
	Motion
	Threat
	Feeding
	Handling
	Reproduction
	Medical
}

// Identity is the animal's origin, species and colony ownership.
type Identity struct {
	Species Species
	Tame    bool // belongs to the colony and has a name
	Name    string
	Female  bool // set at spawn when HasSex
	HasSex  bool
	Born    uint64 // tick (0: an adult from an older save)
	Herd    uint32 // spawn group: herds bed down and leave together
	// GrowthLost (FOOD-3) is the growth hunger cost it while young, in
	// quarter ticks (LoseGrowth); GrowthDays reads it with Born. Zero in
	// older saves.
	GrowthLost uint64
}

// Vitals are the needs and hit points (SIM-024; zero in saves from before
// them, which the game reads as fed and rested).
type Vitals struct {
	Injury   int
	Hunger   uint64 // ticks since the last meal (predators)
	Food     int    // 0..Full
	Rest     int    // 0..Full
	Starving uint64 // tick food ran out (0: fed)
	// Downed (MED-09 follow-up): too hurt or too bled to stand. A downed
	// animal lies where it fell and does nothing but bleed, heal and be
	// tended; DownedTick is the tick it went down. Zero in older saves
	// (standing).
	Downed     bool
	DownedTick uint64
}

// Intent is what the animal is doing and when it decides next.
type Intent struct {
	Mode       Mode
	Target     entity.EntityID
	NextThink  uint64
	Cooldown   int
	NextDecide uint64 // next full decision (DecideEvery)
	// Leaving: walking off the map to ExitX/ExitY (a herd over capacity,
	// a crossing); a flee or a fight on the way returns to Leave after.
	Leaving bool
	ExitX   int // Leave mode's map-edge exit
	ExitY   int
	// Errand (PLAY-022) is set by the animal's think each tick it is on
	// an errand that is not a mode of its own (led on a rope, following
	// its drafted master, going to a mate): its steps are walked, not
	// ambled. Zero in older saves.
	Errand bool
	// Dormant (MAPGEN-3): a sealed vault's sleeping defender; it neither
	// thinks nor needs until the vault is breached or it is hurt.
	Dormant bool
}

// Motion is the route under way.
type Motion struct {
	Path  []pathing.Point
	PathI int
	GoalX int
	GoalY int
	// RetryAt: after a failed path search, no new search before this tick.
	RetryAt uint64
	// StepGait is the gait of the step it last took; the step's ticks and
	// the view's label stay fixed to it until the next step. Zero in older
	// saves.
	StepGait Gait
}

// Threat is fleeing, rage, hunts and charges.
type Threat struct {
	Attacker entity.EntityID
	// FleeUntil keeps a hurt grazer running for a while.
	FleeUntil uint64
	Manhunter uint64 // enraged, hunting colonists until this tick (0: calm)
	HuntSince uint64 // tick the current hunt started or last struck
	// Charges (PLAY-010): a wild predator may rush a person who comes
	// close. ChargeSince is the tick the current charge began (0: none);
	// NextCharge the first tick it may roll for another.
	ChargeSince uint64
	NextCharge  uint64
	// Chase warnings (PLAY-017): ChaseWarnedTarget is the colonist the
	// player was last warned this animal is chasing; ChaseWarnedAt the
	// last tick it was seen on that chase. A new warning needs a new
	// target, or that chase over for an hour.
	ChaseWarnedAt     uint64
	ChaseWarnedTarget entity.EntityID
}

// Feeding is the meal under way.
type Feeding struct {
	Feed     FeedTarget
	FeedLeft int    // ticks left eating the current target
	NextFeed uint64 // found nothing to eat: no new search before this tick
	// FeedClaim (PLAY-017) is the stack a tame animal holds a reservation
	// on while it walks to it and eats (0: none).
	FeedClaim entity.EntityID
}

// Handling is the player's marks, and masters, training and bonds
// (ENG-003, M10; zero in older saves).
type Handling struct {
	Designated bool   // marked for hunting
	TameMark   bool   // marked for taming
	TameRetry  uint64 // no new taming attempt before this tick
	// NoFollow (PLAY-015): the player turned off following the drafted
	// master (zero: a trained animal follows, as before).
	NoFollow bool
	// Master and Bond are colonist ids (0: none); Trained the steps learnt
	// per training.Skill, decaying from TrainDecay; NextBondCheck the next
	// bond roll; ConfusedUntil ends Confused.
	Master        uint64
	Bond          uint64
	Trained       [training.LegacySkills]uint8
	TrainDecay    uint64
	NextBondCheck uint64
	ConfusedUntil uint64
}

// Reproduction is pregnancy, mating and products (SIM-026, life.go).
type Reproduction struct {
	Pregnant uint64 // due tick (0: not pregnant)
	Mated    int    // eggs still to lay under the last mating (MatedEggs)
	Product  int    // milk/wool/oil fullness, permille
	// Mate is the partner of a mating under way (both sides point at each
	// other); MateLeft the ticks of it still to go once the male stands
	// beside her; MateUntil the tick it is given up if it has not happened.
	Mate      entity.EntityID
	MateLeft  int
	MateUntil uint64
	Mother    uint64 // the animal's mother
}

// Medical is a wounded animal's medical body.
type Medical struct {
	// Body (MED-09) holds its wounds, lost parts, blood loss and
	// infections. Since MED-13 it has its species' anatomy (AnatomyOf,
	// parts scaled to its hit points); a body saved before then (one
	// virtual part) migrates on load. Made on the first wound, dropped once
	// nothing is left to treat and no part is lost; nil otherwise, so it is
	// saved only while present and older saves load with none. Injury stays
	// the hit point scalar; the open wounds never add up to more than it.
	Body *body.Body
}
