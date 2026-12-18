// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package perfgate

import (
	"os"
	"testing"
)

const (
	// TimingEnv opts in to wall-clock budget tests when set to "1".
	TimingEnv = "RIMWORLD_TIMING"
	// ScaleEnv opts in to heavy-fixture tests when set to "1".
	ScaleEnv = "RIMWORLD_SCALE"
)

// Timing skips tb unless RIMWORLD_TIMING=1, and always under -short or -race.
func Timing(tb testing.TB) {
	tb.Helper()
	if testing.Short() || Race || os.Getenv(TimingEnv) != "1" {
		tb.Skip("wall-clock budget: set RIMWORLD_TIMING=1 (not under -short or -race)")
	}
}

// Scale skips tb unless RIMWORLD_SCALE=1, and always under -short.
func Scale(tb testing.TB) {
	tb.Helper()
	if testing.Short() || os.Getenv(ScaleEnv) != "1" {
		tb.Skip("heavy fixture: set RIMWORLD_SCALE=1 (not under -short)")
	}
}
