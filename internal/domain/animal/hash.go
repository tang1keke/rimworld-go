// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import (
	"reflect"

	"rimworld-go/internal/domain/sim/statehash"
)

// hashOrder is the order the state hash reads an animal's fields in, from
// when State was one flat struct. It is frozen: moving a name moves every
// hash. A field missing here is read after these, so a new one needs no
// entry and at its zero value moves no hash.
var hashOrder = [...]string{
	"Species", "Injury", "Mode", "Target", "Attacker", "FleeUntil",
	"Hunger", "Designated", "NextThink", "Cooldown", "Path", "PathI",
	"GoalX", "GoalY", "Tame", "Name", "TameMark", "TameRetry", "Manhunter",
	"Dormant", "NoFollow", "RetryAt", "Food", "Rest", "Female", "HasSex",
	"Born", "Pregnant", "Mated", "Product", "Feed", "FeedLeft", "NextFeed",
	"Starving", "HuntSince", "Herd", "ExitX", "ExitY", "NextDecide",
	"Leaving", "Mate", "MateLeft", "MateUntil", "ChargeSince", "NextCharge",
	"Master", "Bond", "Trained", "TrainDecay", "NextBondCheck",
	"ConfusedUntil", "Mother", "ChaseWarnedAt", "ChaseWarnedTarget",
	"FeedClaim", "Body", "Errand", "StepGait", "Downed", "DownedTick",
}

var hashKept, hashAdded = statehash.FlatFields[State](hashOrder[:])

// HashFields makes State hash as one flat struct (statehash.Flat).
func (State) HashFields() (kept, added []reflect.StructField) { return hashKept, hashAdded }
