// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

//go:build race

package component

// Probing is true when stores count visits for a Probe: only in -race
// builds, which every test run uses. Benchmarks and release builds compile
// the count out.
const Probing = true
