// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package perfgate is the one opt-in gate for wall-clock budget tests
// (RIMWORLD_TIMING=1; never under -short or -race) and heavy-fixture tests
// (RIMWORLD_SCALE=1; never under -short).
package perfgate
