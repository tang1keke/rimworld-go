// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package perf holds the colony-scale acceptance tests and benchmarks: tick
// and frame budgets at 100, 500 and 1,000 colonists (MASTER_SPEC.md 100c
// under 2 ms, 500c under 8 ms, 1,000c under 16 ms; a 16.67 ms frame) and a
// long-run heap check. It has no production code; everything is in
// package perf_test.
//
// What each test asserts:
//
//   - TestColonyCI/colony100-allocs: allocations per tick at 100 colonists
//     stay under a fixed budget (counted, so it holds under -race).
//   - TestColonyCI/frame-scaling: allocations per frame per colonist at 100
//     colonists stay within a fixed ratio of those at 50, the default-CI
//     stand-in for the 500 and 1,000 colonist frame budgets.
//   - TestColony100Budget: mean ms per tick over the best of 3 windows.
//   - TestColony500FrameBudget, TestColony1000FrameBudget: Counts, allocs per
//     frame and the p99 frame time at 500 and 1,000 colonists.
//   - TestHeapStable, TestHeapStableLong: the live heap stays flat over
//     in-game hours (CI) and days (opt-in).
//
// Two opt-ins keep the default run cheap. RIMWORLD_TIMING=1 enables
// wall-clock assertions (skipped under -short and -race). RIMWORLD_SCALE=1
// enables the heavy fixtures (500 and 1,000 colonists build in minutes,
// the multi-day heap run); it needs no timing opt-in for the count and
// allocation assertions. See internal/testkit/perfgate.
//
// Budgets are fixed from a measured baseline before an assertion first runs
// and are never raised after a failing run; a spec target that the baseline
// misses becomes a guard of ceil(baseline x 1.5) and a finding.
package perf
