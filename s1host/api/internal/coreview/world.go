// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package coreview

import (
	"slices"

	"rimworld-go/internal/application/game/letters"
	"rimworld-go/internal/application/game/maps"
	"rimworld-go/internal/domain/economy/item"
	qd "rimworld-go/internal/domain/quest"
	"rimworld-go/pkg/behavior"
)

// BehaviorQuest projects a quest and locates its offer letter by quest ID and
// Info kind (failed letters are Caution, finished letters Good).
func BehaviorQuest(b item.Book, n qd.Quest, nativeLetters []letters.Letter) behavior.Quest {
	out := behavior.Quest{
		ID: uint32(n.ID), Kind: BehaviorQuestKind(n.Kind),
		State: BehaviorQuestState(n.State), Reason: BehaviorQuestReason(n.Reason),
		Giver: n.Giver, Target: n.Target, Stars: n.Stars, Points: n.Points,
		OfferedAt: n.OfferedAt, AcceptedAt: n.AcceptedAt, EndedAt: n.EndedAt,
		AcceptBy: n.AcceptBy, Deadline: n.Deadline, Dismissed: n.Dismissed,
		Chosen: int(n.Chosen), Paid: n.Paid,
	}
	for _, l := range nativeLetters {
		if l.Quest == uint32(n.ID) && l.Kind == letters.Info {
			out.OfferLetterID = l.ID
			break
		}
	}
	for _, p := range n.Parts {
		part := behavior.QuestPart{
			Kind: BehaviorQuestPartKind(p.Kind), Tile: p.Tile, Map: p.Map,
			Layout: p.Layout, Pawn: p.Pawn, Seed: p.Seed,
			Threat: p.Threat, Points: p.Points, At: p.At, Count: p.Count, Done: p.Done,
		}
		for _, line := range p.Lines {
			part.Lines = append(part.Lines, BehaviorQuestLine(b, line))
		}
		out.Parts = append(out.Parts, part)
	}
	for _, r := range n.Rewards {
		reward := behavior.QuestReward{
			Goodwill: r.Goodwill, PawnSeed: r.Pawn, SiteLoot: r.SiteLoot, Value: r.Value,
		}
		for _, line := range r.Lines {
			reward.Lines = append(reward.Lines, BehaviorQuestLine(b, line))
		}
		out.Rewards = append(out.Rewards, reward)
	}
	return out
}

// BehaviorSiteMap projects open world-map metadata; journey origins are absent
// in the core until slice 22.
func BehaviorSiteMap(m maps.Meta) behavior.SiteMap {
	return behavior.SiteMap{
		ID: m.ID, Kind: m.Kind.String(), Tile: m.Tile, Faction: m.Faction,
		Opened: m.Opened, Expires: m.Expires, PackBy: m.PackBy,
		ResumeDest: m.ResumeDest, Defeated: m.Defeated, Lump: m.Lump.String(),
		Cells: slices.Clone(m.Cells), Raided: m.Raided, Clear: m.Clear,
		Hostile: m.Hostile, Empty: m.Empty, Done: m.Done, Routed: m.Routed,
		Land: m.Land, HasLand: m.HasLand, Quest: m.Quest, Foe: m.Foe,
		Reinforce: m.Reinforce, Reinforced: m.Reinforced,
	}
}
