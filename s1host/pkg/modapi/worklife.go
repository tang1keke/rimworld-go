// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/application/game/behavior"

// Generic recreation and situation facts projected from the native world
// read model. The aliases preserve the single behavior/modapi value contract.
type RoomFacts = behavior.RoomFacts
type RecreationFacts = behavior.RecreationFacts
type FireFact = behavior.FireFact
type SituationFacts = behavior.SituationFacts
