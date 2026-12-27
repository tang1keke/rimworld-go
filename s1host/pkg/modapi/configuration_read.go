// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import (
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

// ConfigurationRead is a detached current-map configuration and recent edit source.
// Native edit stamps do not authenticate their owner.
type ConfigurationRead interface {
	Configuration(mapID uint32) (Configuration, bool)
}
type Configuration = behavior.Configuration
type BenchConfig = behavior.BenchConfig
type NativePenConfig = behavior.NativePenConfig
type TroughConfig = behavior.TroughConfig
type ConfigEdit = command.ConfigEdit
type ConfigMutation = behavior.ConfigMutation
