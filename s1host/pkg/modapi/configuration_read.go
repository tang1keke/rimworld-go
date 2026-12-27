// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import (
	"rimworld-go/internal/application/game/configview"
	"rimworld-go/internal/domain/sim/command"
)

// ConfigurationRead is a detached current-map configuration and recent edit source.
// Native edit stamps do not authenticate their owner.
type ConfigurationRead interface {
	Configuration(mapID uint32) (Configuration, bool)
}
type Configuration = configview.Configuration
type BenchConfig = configview.BenchConfig
type NativePenConfig = configview.PenConfig
type TroughConfig = configview.TroughConfig
type ConfigEdit = command.ConfigEdit
type ConfigMutation = command.ConfigMutation
