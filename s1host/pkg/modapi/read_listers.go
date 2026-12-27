// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/application/game/behavior"

// The optional query facets are shared with the native Go provider host.
// A caller must check the type assertion before using a facet.
type PawnListerReadView = behavior.PawnListerReadView
type StructureListerReadView = behavior.StructureListerReadView
type StackListerReadView = behavior.StackListerReadView

// WorldQuestReadView reads quest IDs and one detached quest from the world
// history without cloning unrelated caravan, map or letter records.
type WorldQuestReadView = behavior.WorldQuestReadView

// FrameState is a detached scalar projection of one roster-owned blueprint;
// the full frame footprint and incoming haul facts remain separate.
type FrameState = behavior.FrameState

type NeedKind = behavior.NeedKind
type NeedBand = behavior.NeedBand
type StackCategory = behavior.StackCategory
type DesignationKind = behavior.DesignationKind

const (
	NeedHunger     = behavior.NeedHunger
	NeedRest       = behavior.NeedRest
	NeedRecreation = behavior.NeedRecreation

	BandOK       = behavior.BandOK
	BandLow      = behavior.BandLow
	BandCritical = behavior.BandCritical
	BandEmpty    = behavior.BandEmpty
	BandHigh     = behavior.BandHigh

	StackFood     = behavior.StackFood
	StackMedicine = behavior.StackMedicine
	StackWeapon   = behavior.StackWeapon
	StackCorpse   = behavior.StackCorpse
	StackMeat     = behavior.StackMeat

	DesignationMine        = behavior.DesignationMine
	DesignationDeconstruct = behavior.DesignationDeconstruct
	DesignationHarvest     = behavior.DesignationHarvest
	DesignationCut         = behavior.DesignationCut
	DesignationHunt        = behavior.DesignationHunt
	DesignationTame        = behavior.DesignationTame
	DesignationHaul        = behavior.DesignationHaul
)

// PawnSurvivalReadView is the optional native tick-scoped bulk survival read.
type PawnSurvivalReadView = behavior.PawnSurvivalReadView
type PawnSurvivalRow = behavior.PawnSurvivalRow
