// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/internal/domain/sim/command"

// Command is the contract command value exchanged between providers and the host.
// It keeps the provider attribution and module payload fields that the core
// command struct no longer carries.
type Command struct {
	Kind               command.Kind
	Pawn               uint64
	X, Y               int
	X2, Y2             int
	Work               command.WorkType
	Enabled            bool
	Build              uint8
	Facing             uint8
	Order              command.Order
	Layer              uint8
	Stuff              uint8
	Recipe             uint8
	Index              int
	Mode               uint8
	Count              int
	Queue              bool
	Target             uint64
	Name               string
	Store              uint8
	Zone               uint64
	Radius             int
	SkillMin, SkillMax uint8
	Worker             uint64
	UnpauseAt          int
	Map                uint32
	MapSet             bool
	Provider           string
	Request            uint64
	Module             string
	ModKind            uint16
	Payload            string
}

// Host command kinds live in 200-255 so they do not collide with core command kinds.
const (
	AttackPawn             command.Kind = 200
	RetreatRaidGroup       command.Kind = 201
	BehaviorCrops          command.Kind = 202
	BehaviorInfrastructure command.Kind = 203
	BehaviorAssignPatient  command.Kind = 204
	ModCommand             command.Kind = 205
	BehaviorStorage        command.Kind = 206
	FireIncident           command.Kind = 207
	OfferJoin              command.Kind = 208
	TransferOut            command.Kind = 209
	TransferIn             command.Kind = 210
	TransferRestore        command.Kind = 211
	TransferRelease        command.Kind = 212
	TransferTakeStack      command.Kind = 213
	TransferPlaceStack     command.Kind = 214
	TransferRestoreStack   command.Kind = 215
	DamageBuilding         command.Kind = 216
	InjurePawn             command.Kind = 217
	ReturnStashedPawn      command.Kind = 218
	PostChoiceLetter       command.Kind = 219
	SetRaidStealCap        command.Kind = 220
	SetRaidDamageCap       command.Kind = 221
	SetFatalGuard          command.Kind = 222
	StashPawn              command.Kind = 223
	HealPawn               command.Kind = 224
	TendPawn               command.Kind = 225
	AddMoodMemory          command.Kind = 226
	SetBiologicalAge       command.Kind = 227
	SetPawnTrait           command.Kind = 228
	RemovePawnConditions   command.Kind = 229
	ScriptPlacePlant       command.Kind = 230
	DesignateModBuild      command.Kind = 231
)

// IsTransfer reports whether k is one of the pawn or stack transfer commands.
func IsTransfer(k command.Kind) bool {
	return k >= TransferOut && k <= TransferRestoreStack
}

// Host command mode and flag constants.
const (
	BuildWithoutDefaultBills uint8 = 1

	GuardOff   uint8 = 0
	GuardDown  uint8 = 1
	GuardStash uint8 = 2

	HealWounds  uint8 = 1 << 0
	HealParts   uint8 = 1 << 1
	HealIllness uint8 = 1 << 2
	HealNeeds   uint8 = 1 << 3
	HealMind    uint8 = 1 << 4
	HealRevive  uint8 = 1 << 5

	PrioritizeResumeWork uint8 = 2
	PrioritizeMixedHaul  uint8 = 3
	PrioritizePackedHaul uint8 = 4

	DeleteZoneGuarded uint8 = 1

	ReturnRequireHomeReach uint8 = 1 << 0
	ReturnKeepHomeArea     uint8 = 1 << 1
	ReturnSafeAir          uint8 = 1 << 2
	ReturnAvoidThreats     uint8 = 1 << 3
	ReturnNearest          uint8 = 1 << 4
	ReturnDestinationMask        = ReturnRequireHomeReach | ReturnKeepHomeArea | ReturnSafeAir | ReturnAvoidThreats | ReturnNearest

	AssignBedOwnerGuarded          uint8 = 1
	AssignBedOwnerGuardedUncovered uint8 = 2
)
