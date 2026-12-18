// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package crowd is the creature index (checklist 40.4, moved from the
// game's animal_index.go): colonists, visitors, raiders and animals by
// 8-tile bucket, by tile and by room, plus the foe-candidate set that the
// threat scans read. Every part is derived from the authoritative lists,
// rebuilt when its key moves and never edited in place, so it holds no
// state of its own and is never saved. Answers equal a scan of the lists,
// in the scan's order (an entry's Ord is its input index), and every hit
// is re-checked against the live stores by the caller's predicate.
//
// It is a consumer sub-package of internal/application/game
// (.agents/specs/SOLID_GO.md §10): it never imports the game package.
// What it reads of the simulation comes through the consumer-owned roles
// in deps.go (Host, Rooms, Foes), which the game implements with small
// adapters in animal_index.go. It is deterministic: no random numbers, no
// wall clock (Host.Now is the game's tick), no map iteration.
package crowd
