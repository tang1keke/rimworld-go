// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package coreview

import (
	"rimworld-go/internal/application/game/craft"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// ActiveBillRun returns the pawn holding the exclusive bench claim for a live
// production job on bid and the bill row index it owns, or (0, -1).
func ActiveBillRun(b *craft.Bills, bid entity.EntityID) (entity.EntityID, int) {
	h := craft.S1BillsH(b)
	owner, held := h.Claims().EntityOwner(bid)
	if !held || owner == 0 {
		return 0, -1
	}
	j, ok := h.Job(owner)
	if !ok || !j.Active() || j.Dest != bid || !craft.S1BillJob(j.Kind) || j.BillIndex < 0 {
		return 0, -1
	}
	rows := craft.S1BillsList(b)[bid]
	i := craft.S1BillOf(j, rows)
	if i >= len(rows) {
		return 0, -1
	}
	return owner, i
}

// BillEditStamp returns bench bid's last recorded configuration edit.
func BillEditStamp(b *craft.Bills, bid entity.EntityID) command.ConfigEdit {
	_, stamp := b.Configuration(bid)
	return stamp
}
