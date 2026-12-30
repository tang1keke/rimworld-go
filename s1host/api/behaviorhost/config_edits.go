// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"slices"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

// sentEdits are the commands of this host behind the core's list of recent
// configuration edits, which has no room for who sent them.
type sentEdits []sentEdit

type sentEdit struct {
	edit command.ConfigMutation
	sent behavior.Command
}

// note records that c made the edits after the first had of those listed for
// map id, and drops what is listed there no more.
func (s *sentEdits) note(id game.MapID, listed []command.ConfigMutation, had int, c behavior.Command) {
	if len(listed) <= had {
		return
	}
	*s = slices.DeleteFunc(*s, func(e sentEdit) bool { return e.edit.Map == uint32(id) && !slices.Contains(listed, e.edit) })
	for _, e := range listed[had:] {
		*s = append(*s, sentEdit{e, c})
	}
}

// SentEdit is the command that came through this host and made edit e.
func (h *Runner) SentEdit(e command.ConfigMutation) (behavior.Command, bool) {
	for _, s := range h.edits {
		if s.edit == e {
			return s.sent, true
		}
	}
	return behavior.Command{}, false
}
