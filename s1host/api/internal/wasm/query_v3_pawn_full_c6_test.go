// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"rimworld-go/pkg/behavior"
)

type c6MissingFullFacts struct {
	behavior.Probe
	mode string
}

func (p c6MissingFullFacts) PawnFacts(mapID uint32, id uint64) (behavior.PawnFacts, bool) {
	if p.mode == "unknown" {
		return behavior.PawnFacts{}, false
	}
	f, ok := p.Probe.PawnFacts(mapID, id)
	if p.mode == "stale" {
		f.Tick++
	}
	if p.mode == "foreign" {
		f.Map++
	}
	return f, ok
}

type c6InvalidFullSource struct {
	behavior.ReadView
	behavior.PawnReadView
	behavior.EntityBatchReadView
	mode string
}

func (v c6InvalidFullSource) Probe() behavior.Probe {
	return c6MissingFullFacts{Probe: v.ReadView.Probe(), mode: v.mode}
}
func (v c6InvalidFullSource) Pawns(mapID uint32, ids []uint64) []behavior.Pawn {
	rows := v.EntityBatchReadView.Pawns(mapID, ids)
	switch v.mode {
	case "missing":
		return rows[:0]
	case "reordered":
		if len(rows) > 0 {
			rows[0].ID++
		}
	}
	return rows
}
