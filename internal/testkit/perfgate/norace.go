// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

//go:build !race

package perfgate

// Race is true when the binary is built with -race.
const Race = false
