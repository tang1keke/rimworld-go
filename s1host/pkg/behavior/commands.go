// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"encoding/json"
	"fmt"

	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/sim/command"
)

// InfrastructurePayload is the JSON a BehaviorInfrastructure command carries
// in its Name.
type InfrastructurePayload struct {
	At                     uint64            `json:"at"`
	Facility               string            `json:"facility"`
	Parts                  []ProjectPart     `json:"parts"`
	KeepMaterials          []MaterialReserve `json:"keep_materials"`
	RequireStablePower     bool              `json:"require_stable_power"`
	RequireSameRoofedRoom  bool              `json:"require_same_roofed_room"`
	RequireGrowLight       bool              `json:"require_grow_light"`
	AvoidAdjacentGrowZones bool              `json:"avoid_adjacent_grow_zones"`
	SearchRadius           int               `json:"search_radius"`
}

// InfrastructureCommand is the BehaviorInfrastructure command for decision d
// on map m at tick now. Its Enabled flag asks the simulation to find the
// deterministic native site itself when the command is applied, so a
// provider, which sees only value snapshots, never needs one.
func InfrastructureCommand(m uint32, now uint64, d InfrastructureDecision) (command.Command, error) {
	if d.Facility == "" {
		return command.Command{}, fmt.Errorf("infrastructure facility is required")
	}
	if len(d.Parts) == 0 || len(d.Parts) > 32 {
		return command.Command{}, fmt.Errorf("infrastructure requires 1..32 native parts")
	}
	blob, err := json.Marshal(InfrastructurePayload{
		At: now, Facility: d.Facility, Parts: d.Parts, KeepMaterials: d.KeepMaterials,
		RequireStablePower:     d.RequireStablePower,
		RequireSameRoofedRoom:  d.RequireSameRoofedRoom,
		RequireGrowLight:       d.RequireGrowLight,
		AvoidAdjacentGrowZones: d.AvoidAdjacentGrowZones,
		SearchRadius:           d.SearchRadius,
	})
	if err != nil {
		return command.Command{}, fmt.Errorf("encode infrastructure proposal: %w", err)
	}
	return command.Command{Kind: command.BehaviorInfrastructure, Name: string(blob), Enabled: true, Map: m, MapSet: true}, nil
}

// CropsCommand is the BehaviorCrops command that lays out a grow zone for
// plot operation d on map m.
func CropsCommand(m uint32, d CropDecision) command.Command {
	return command.Command{
		Kind: command.BehaviorCrops, X: d.X, Y: d.Y, X2: d.X2, Y2: d.Y2,
		Build: d.Species, Name: string(d.Operation), Enabled: d.Planted, Queue: d.Shortage,
		Map: m, MapSet: true,
	}
}

// FireIncidentCommand is the FireIncident command for incident key on map m;
// request is the id its incident.result event answers with (Event.Subject).
func FireIncidentCommand(m uint32, key string, request int) command.Command {
	return command.Command{Kind: command.FireIncident, Name: key, Index: request, Map: m, MapSet: true}
}

// VisitorGroupCommand is a FireIncident of "visitor_group" that brings in
// exactly the people named (1..visit.MaxPeople), as ordinary visitors: they
// join through the native recruit or the joiner letter and leave through
// DismissVisitorGroup.
func VisitorGroupCommand(m uint32, request int, people []visit.Person) (command.Command, error) {
	return VisitorGroupStayCommand(m, request, people, 0)
}

// VisitorGroupStayCommand applies an explicit group stay from the actual
// arrival tick (max uint64 for hosted guests who have no automatic departure).
func VisitorGroupStayCommand(m uint32, request int, people []visit.Person, stayTicks uint64) (command.Command, error) {
	return HostedVisitorGroupCommand(m, request, people, stayTicks, false)
}

// HostedVisitorGroupCommand opts guests into native colony food jobs. Every
// portion is reserved and consumed by the game with real eating time.
func HostedVisitorGroupCommand(m uint32, request int, people []visit.Person, stayTicks uint64, colonyFood bool) (command.Command, error) {
	if len(people) == 0 || len(people) > visit.MaxPeople {
		return command.Command{}, fmt.Errorf("visitor group needs 1..%d people", visit.MaxPeople)
	}
	blob, err := json.Marshal(visit.Payload{People: people, StayTicks: stayTicks, ColonyFood: colonyFood})
	if err != nil {
		return command.Command{}, fmt.Errorf("encode visitor group: %w", err)
	}
	c := FireIncidentCommand(m, "visitor_group", request)
	c.Payload = string(blob)
	return c, nil
}

// VisitorSendHomeCommand sends the group led by leader toward the map edge
// on the next native tick. No speaker, conversation job or forced order.
func VisitorSendHomeCommand(m uint32, leader uint64) command.Command {
	return command.Command{Kind: command.DismissVisitorGroup, Target: leader, Enabled: true, Map: m, MapSet: true}
}

// ChoiceLetter is the JSON a PostChoiceLetter command carries in its Name: a
// letter of Kind ("threat", "caution", "info" or "good") with a Title and a
// message (TextKey, a catalog key or plain text, with TextArgs), the Options
// it offers (Key what the answer is called, LabelKey its button text) and
// ExpiresIn ticks until it lapses (0 never). Answers at most 8 options.
type ChoiceLetter struct {
	Kind       string         `json:"kind"`
	Title      string         `json:"title"`
	TextKey    string         `json:"text_key"`
	TextArgs   []string       `json:"text_args"`
	Options    []ChoiceOption `json:"options"`
	ExpiresIn  uint64         `json:"expires_in"`
	ExpiresAt  uint64         `json:"expires_at,omitempty"`
	DefaultKey string         `json:"default_key,omitempty"`
	Source     string         `json:"source,omitempty"`
}

// ChoiceOption is one answer of a ChoiceLetter.
type ChoiceOption struct {
	Key       string   `json:"key"`
	LabelKey  string   `json:"label_key"`
	LabelArgs []string `json:"label_args"`
}

// ChoiceLetterCommand is the PostChoiceLetter command for letter l on map m;
// request is the id its letter_answer result carries.
func ChoiceLetterCommand(m uint32, request int, l ChoiceLetter) (command.Command, error) {
	if len(l.Options) == 0 || len(l.Options) > 8 {
		return command.Command{}, fmt.Errorf("a choice letter offers 1..8 options")
	}
	blob, err := json.Marshal(l)
	if err != nil {
		return command.Command{}, fmt.Errorf("encode choice letter: %w", err)
	}
	return command.Command{Kind: command.PostChoiceLetter, Name: string(blob), Index: request, Map: m, MapSet: true}, nil
}

// CancelChoiceLetterCommand closes a hosted choice by its native letter ID.
// Consumers discover its ID and Source through World.Expeditions.Letters.
func CancelChoiceLetterCommand(m uint32, letterID uint64) command.Command {
	return command.Command{Kind: command.DismissLetter, Target: letterID, Map: m, MapSet: true}
}

// CaptureCommand starts native autonomous capture without marking the job
// Forced. Prioritize(OrderCapture) is reserved for the player's forced order.
func CaptureCommand(m uint32, worker, target uint64) command.Command {
	return command.Command{Kind: command.Capture, Pawn: worker, Target: target, Map: m, MapSet: true}
}

// RescueCaravanReturnCommand transfers a native kidnapped person to an
// arrived caravan exactly once, then routes both back through the native
// world-map travel pipeline. The calling provider authorizes the rescue off-map.
func RescueCaravanReturnCommand(m uint32, caravanID, personID uint64) command.Command {
	return command.Command{Kind: command.CaravanReturn, Target: caravanID, Pawn: personID, Enabled: true, Map: m, MapSet: true}
}

// OutpostGuardDefendCommands turns an on-map guard over to the native
// automatic defense job (combat.Guard.Defend), with chasing and fire enabled.
// A provider decides which people are on duty; the core owns the fight.
func OutpostGuardDefendCommands(m uint32, pawnID uint64) []command.Command {
	return []command.Command{
		{Kind: command.DraftPawn, Pawn: pawnID, Enabled: false, Map: m, MapSet: true},
		{Kind: command.SetHoldPosition, Pawn: pawnID, Enabled: false, Map: m, MapSet: true},
		{Kind: command.SetFireAtWill, Pawn: pawnID, Enabled: true, Map: m, MapSet: true},
	}
}

// OutpostWithdrawCommand uses the caravan's native world-map return path.
func OutpostWithdrawCommand(m uint32, caravanID uint64) command.Command {
	return command.Command{Kind: command.CaravanReturn, Target: caravanID, Map: m, MapSet: true}
}
