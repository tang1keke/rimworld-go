// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "iter"

// WorldQuestReadView is the optional global quest read port (not a map
// lister). An expired observation yields no IDs or quest values. Dismissed
// and terminal quests remain visible, as in WorldReadView.Expeditions.
type WorldQuestReadView interface {
	QuestIDs() iter.Seq[uint32]
	Quest(id uint32) (Quest, bool)
}
