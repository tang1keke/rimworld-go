// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import "rimworld-go/internal/application/game/behavior"

// Providers obtain these optional facets by asserting their ReadView to the
// matching interface. The base ReadView remains small.
type ColonyConstructionRead = behavior.ColonyConstructionRead
type ColonyProductionRead = behavior.ColonyProductionRead
type ResearchBenchRead = behavior.ResearchBenchRead
type ColonyClimateRead = behavior.ColonyClimateRead
type ClimateRead = behavior.ClimateRead
type ColonyAreaRead = behavior.ColonyAreaRead
type HomeAnchor = behavior.HomeAnchor
