// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/application/game/behavior"

// A provider may assert these small optional facets on its ReadView.
type TacticalReadView = behavior.TacticalReadView
type EnvironmentReadView = behavior.EnvironmentReadView
type RockReadView = behavior.RockReadView
