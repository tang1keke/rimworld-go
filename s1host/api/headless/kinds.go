// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

// The player's own command kinds a server submits with Session.Submit. They
// are not capability-gated: Submit is the player's door, the core validates
// each command as it does a click. (A Go provider's commands pass the
// capability gate of the provider contract instead.)
const (
	SetResearch        = command.SetResearch
	AnswerLetter       = command.AnswerLetter
	AcceptLetter       = command.AcceptLetter
	DismissLetter      = command.DismissLetter
	EncounterAnswer    = command.EncounterAnswer
	DesignateHunt      = command.DesignateHunt
	DesignateTame      = command.DesignateTame
	DesignateSlaughter = command.DesignateSlaughter
	ReleaseAnimal      = command.ReleaseAnimal
	SetAnimalFollow    = command.SetAnimalFollow
	SetTraining        = command.SetTraining
	Undesignate        = command.Undesignate
	Capture            = command.Capture
	Arrest             = command.Arrest
	Prioritize         = command.Prioritize
	SetPrisonerMode    = command.SetPrisonerMode
	SetWorkPriority    = command.SetWorkPriority
	SetBedPrisoners    = command.SetBedForPrisoners
	DesignateBuild     = command.DesignateBuild
	DesignateModBuild  = behavior.DesignateModBuild
	RenamePawn         = command.RenamePawn        // Name packs first, nick and last: command.RenameName
	DevFinishResearch  = command.DevFinishResearch // fixtures: finishes the selected project
)

// Orders of Undesignate and Prioritize.
const (
	OrderHunt   = command.OrderHunt
	OrderTame   = command.OrderTame
	OrderRescue = command.OrderRescue
)

// WorkColumn is the command code of work column index (0..), false when out
// of range.
func WorkColumn(column int) (command.WorkType, bool) {
	if column < 0 || column >= int(work.NumTypes) {
		return 0, false
	}
	return work.Type(column).Command(), true
}
