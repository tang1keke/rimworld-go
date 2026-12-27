// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/application/game/behavior"

// Generic construction facts and native plan controls are the same contract
// exposed by the behavior host; no parallel provider API is introduced.
type MaterialCost = behavior.MaterialCost
type ConstructionMaterial = behavior.ConstructionMaterial
type ConstructionOptionsWitness = behavior.ConstructionOptionsWitness
type BedDemandWitness = behavior.BedDemandWitness
type Ground = behavior.Ground
type Footprint = behavior.Footprint
type PowerFit = behavior.PowerFit
type ElectricNet = behavior.ElectricNet
type GeneratorOutput = behavior.GeneratorOutput
type PlannedPart = behavior.PlannedPart
type PowerBudget = behavior.PowerBudget
type PowerPlanRequest = behavior.PowerPlanRequest
type PowerPlanWitness = behavior.PowerPlanWitness
type PowerPlanReadinessProbe = behavior.PowerPlanReadinessProbe
type DeepDeposit = behavior.DeepDeposit
type CombatSite = behavior.CombatSite

// PumpCells flags and the moisture pump's full radius.
const (
	PumpMoving   = behavior.PumpMoving
	PumpOcean    = behavior.PumpOcean
	PumpDryable  = behavior.PumpDryable
	PumpRadius10 = behavior.PumpRadius10
)

type LightOutput = behavior.LightOutput
type Probe = behavior.Probe
type ArchitectOption = behavior.ArchitectOption
type BuildInfo = behavior.BuildInfo
type BuildingPower = behavior.BuildingPower
type PowerNet = behavior.PowerNet

const (
	ManageBuilding = behavior.ManageBuilding
	ManageResearch = behavior.ManageResearch

	ManageExpeditions = behavior.ManageExpeditions
	ManageTrade       = behavior.ManageTrade
	ControlJobs       = behavior.ControlJobs
	ManageIncidents   = behavior.ManageIncidents
	ManageGatherings  = behavior.ManageGatherings
	ManageFood        = behavior.ManageFood
	RenamePawns       = behavior.RenamePawns
	ControlPawnFate   = behavior.ControlPawnFate
	EditPawnBio       = behavior.EditPawnBio
)

// ExitBlock and ExitRoute are Probe.ExitRoute's input and answer.
type (
	ExitBlock = behavior.ExitBlock
	ExitRoute = behavior.ExitRoute
)

// GroundFact is the exact original requested-cell physical read.
type GroundFact = behavior.GroundFact
type GroundFactsProbe = behavior.GroundFactsProbe

type PlacementAccessOptions = behavior.PlacementAccessOptions
type PlacementHazards = behavior.PlacementHazards
type PlacementAccessPart = behavior.PlacementAccessPart
type PlacementAccess = behavior.PlacementAccess

func ResolvePlacementAccessRows(tuples []PlacementAccessPart, rows []uint16) ([]PlacementAccessPart, bool) {
	return behavior.ResolvePlacementAccessRows(tuples, rows)
}

type PlacementRelation = behavior.PlacementRelation
type PlacementRelationProbe = behavior.PlacementRelationProbe

type ExitAccessSelection = behavior.ExitAccessSelection
type ExitAccessWitness = behavior.ExitAccessWitness
type ExitObstacleWitness = behavior.ExitObstacleWitness
type ExitBuilderWitness = behavior.ExitBuilderWitness
type ExitAccessProbe = behavior.ExitAccessProbe

type LightRoomCell = behavior.LightRoomCell
type LightRoomWitness = behavior.LightRoomWitness
type LightSampleRequest = behavior.LightSampleRequest
type LightSampleSelection = behavior.LightSampleSelection
type LightSampleWitness = behavior.LightSampleWitness
type LightGeometryProbe = behavior.LightGeometryProbe
