// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/application/game/behavior"

type Tactical = behavior.Tactical
type TacticalFighter = behavior.TacticalFighter
type TacticalThreat = behavior.TacticalThreat
type TacticalPursuitFact = behavior.TacticalPursuitFact
type TacticalRaidGroup = behavior.TacticalRaidGroup
type TacticalWeapon = behavior.TacticalWeapon
type TacticalWeaponStats = behavior.TacticalWeaponStats
type TacticalAttackProfile = behavior.TacticalAttackProfile
type TacticalFlightPreview = behavior.TacticalFlightPreview
type TacticalProbe = behavior.TacticalProbe
type TacticalCell = behavior.TacticalCell
type TacticalPawnProbe = behavior.TacticalPawnProbe
type TacticalPawnCell = behavior.TacticalPawnCell
type TacticalReservation = behavior.TacticalReservation
type TacticalPowerState = behavior.TacticalPowerState

// Compact original reach-only page used by the public QueryV3 facet.
type TacticalReachPage = behavior.TacticalReachPage
type TacticalCellPlanes = behavior.TacticalCellPlanes
type TacticalReachPawn = behavior.TacticalReachPawn
