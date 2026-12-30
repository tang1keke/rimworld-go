// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"fmt"
	"strings"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// CreationSource reads the objects of g's current map that a command may have
// made.
func CreationSource(g *game.Game) behavior.CreationSource { return creationReadHost{g} }

// CommandRefusal is the gate in front of a command's owner on the current map:
// why the state it was meant for is gone, "" when it may go on.
func CommandRefusal(g *game.Game, c behavior.Command) string {
	pawn := entity.EntityID(c.Pawn)
	autonomous := c.Provider != "" && c.Provider != "script"
	switch c.Kind {
	case command.DraftPawn, command.SetThreatResponse, command.SetFireAtWill, command.SetHoldPosition,
		command.ThrowGrenade, command.DropWeapon, command.PopSmokepop:
		if why := tacticalControlRefusal(g, c); why != "" {
			return why
		}
		if c.Kind == command.DraftPawn && game.S1Breaking(g, pawn) {
			return "mental_break"
		}
	case command.DesignateMine:
		if c.Enabled && autonomous && c.X == c.X2 && c.Y == c.Y2 {
			return autonomousMineRefusal(g, c.X, c.Y)
		}
	case command.Undesignate:
		if c.Order == command.OrderTame && c.Target != 0 {
			return boundTameCancellationRefusal(g, c)
		}
	case command.DesignateHunt:
		if c.Target != 0 {
			return boundHuntRefusal(g, c)
		}
	case command.SetSchedule:
		if c.Pawn != 0 && !game.S1Colonist(g, pawn) {
			return "unknown_pawn"
		}
	case command.RecoverCargoToCaravan:
		if !c.Enabled || !c.MapSet || c.Count < 0 || c.Zone == 0 || c.Target == 0 || c.Name == "" {
			return "invalid_cargo_recovery"
		}
		st, ok := game.S1MapStacks(game.S1CurrentMap(g)).Get(entity.EntityID(c.Target))
		if !ok || uint64(st.Carrier) != c.Pawn || c.Name != fmt.Sprintf("core:map:%d:stack:%d", c.Map, c.Target) {
			return "cargo_source_missing_or_stale"
		}
	case command.ScriptSpawn:
		if c.Count < 1 || c.Count > scripting.MaxSpawn {
			return "bad_count"
		}
		if !game.S1ScriptItem(g, c.Name) {
			return "unknown_item"
		}
	case command.ScriptMessage:
		if c.Mode == command.ScriptLetter {
			title, body, found := strings.Cut(c.Name, "\n")
			if !found || scripting.CheckText("letter title", title) != nil || scripting.CheckText("letter", body) != nil {
				return "bad_message"
			}
		} else if scripting.CheckText("message", c.Name) != nil {
			return "bad_message"
		}
	}
	return ""
}

// MapOpen reports that map id is open.
func MapOpen(g *game.Game, id game.MapID) bool { return game.S1MapByID(g, uint32(id)) != nil }
