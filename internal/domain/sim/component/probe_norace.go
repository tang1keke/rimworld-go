// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

//go:build !race

package component

// Probing is false outside -race builds: the visit count is compiled out
// of every Store lookup and walk (probe_race.go).
const Probing = false
