// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package visitread

import (
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// ProjectGroups lists the visiting parties. ColonyFood stays false: the core
// does not keep whether a guest may eat from the colony's store.
func ProjectGroups(groups []visit.Group, visitors []visit.Rec, mapID uint32, read MemberReader) []behavior.VisitGroup {
	records := make(map[entity.EntityID]visit.Rec, len(visitors))
	for _, rec := range visitors {
		records[rec.ID] = rec
	}
	out := make([]behavior.VisitGroup, 0, len(groups))
	for _, group := range groups {
		view := behavior.VisitGroup{ID: group.ID, Leader: uint64(group.Leader), MapID: mapID,
			Kind: groupKind(group.Kind), Phase: groupPhase(group.Phase),
			Faction: group.Faction, ArrivedAt: group.ArrivedAt, LeaveAt: group.LeaveAt}
		for _, member := range group.Members {
			m := read.Member(member.ID, member.Departed)
			m.PawnID, m.PersonID, m.Role = uint64(member.ID), uint64(member.ID), uint8(member.Role)
			if rec, ok := records[member.ID]; ok {
				m.Rations, m.LeaveAt, m.Leaving = rec.Rations, rec.LeaveAt, rec.Leaving
			}
			view.Members = append(view.Members, m)
		}
		out = append(out, view)
	}
	return out
}
