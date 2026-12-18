// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package scenario builds deterministic benchmark fixtures for the engine
// scale work (NG-1 §6.2): grown colonies assembled only through the
// game's public dev hooks and typed commands, warmed up, and returned as
// save bytes so every benchmark Loads an identical starting state. The
// colonist count is a parameter (DefaultColonists = 20 is the fixed layout,
// MinColonists = 3 the start kit, more stand outside the colony site); it
// is part of the memo key and, other than 20, of the cache file name.
//
// BuildCrowded adds an idle crowd to Build's colony (AC-4): Crowd.Stacks
// forbidden item stacks and Crowd.Plants wild berry bushes on the walkable,
// dry cells outside the colony site, scanned row-major from (0, 0). The
// stacks are forbidden on the first tick, so nobody hauls them; the plants
// are never tended. A shortfall of free cells or a negative count is an
// error, and Crowd{} is exactly Build. It is a test fixture: it is not
// memoised and adds nothing to the cache files.
package scenario
