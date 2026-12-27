// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import (
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

// More command kinds a provider may propose, by capability.
const (
	Capture          = command.Capture         // ManagePrisoners: Pawn is the handler, Target the captive
	Arrest           = command.Arrest          // ManagePrisoners
	CancelFrame      = command.CancelFrame     // ManageBuilding: drop blueprint or frame Target
	DesignateClaim   = command.DesignateClaim  // ManageBuilding: ruined or abandoned buildings in the rectangle become the colony's
	DesignateCancel  = command.DesignateCancel // ManageBuilding: clear every mark in the rectangle
	FireIncident     = behavior.FireIncident   // ManageIncidents: an incident happens now (Name: its key)
	AddOperation     = command.AddOperation    // ManageMedical
	ReorderOperation = command.ReorderOperation
	RemoveOperation  = command.RemoveOperation
	SetDrugPolicy    = command.SetDrugPolicy
	SetFoodPolicy    = command.SetFoodPolicy // ManageFood
	EditFoodPolicy   = command.EditFoodPolicy
	SetFireAtWill    = command.SetFireAtWill // ControlTactics
	SetHoldPosition  = command.SetHoldPosition
)

// EditFoodPolicy modes (Command.Mode).
const (
	FoodPolicyAllow  = command.FoodPolicyAllow
	FoodPolicyCreate = command.FoodPolicyCreate
	FoodPolicyRename = command.FoodPolicyRename
	FoodPolicyDelete = command.FoodPolicyDelete
)

// Bill modes (Command.Mode of AddBill and SetBill).
const (
	BillDoCount   = uint8(recipe.DoCount)
	BillForever   = uint8(recipe.Forever)
	BillUntilHave = uint8(recipe.UntilHave)
)

// Expedition, quest and letter kinds (ManageExpeditions).
const (
	FormCaravan         = command.FormCaravan
	CaravanReturn       = command.CaravanReturn
	CaravanTravel       = command.CaravanTravel
	CaravanReform       = command.CaravanReform
	EnterMap            = command.EnterMap
	AttackSettlement    = command.AttackSettlement
	SettleHere          = command.SettleHere
	AbandonMap          = command.AbandonMap
	EncounterAnswer     = command.EncounterAnswer
	AcceptQuest         = command.AcceptQuest
	DismissQuest        = command.DismissQuest
	RestoreQuest        = command.RestoreQuest
	FulfilRequest       = command.FulfilRequest
	Negotiate           = command.Negotiate
	SetRewardPref       = command.SetRewardPref
	AnswerLetter        = command.AnswerLetter
	AcceptLetter        = command.AcceptLetter
	DismissLetter       = command.DismissLetter
	DismissVisitorGroup = command.DismissVisitorGroup
	RenamePawn          = command.RenamePawn // RenamePawns: first, nick and last names (command.RenameName)
	OfferJoin           = behavior.OfferJoin // a visitor asks to join; the letter id comes back in incident.result (Name "offer_join")
)

// Trade and comms kinds (ManageTrade).
const (
	ProposeTrade        = command.ProposeTrade
	CloseTrade          = command.CloseTrade
	CommsCallTrader     = command.CommsCallTrader
	CommsGift           = command.CommsGift
	CommsRequestCaravan = command.CommsRequestCaravan
	CommsRequestAid     = command.CommsRequestAid
	CloseComms          = command.CloseComms
)

// Prioritize is the forced-job command (ControlJobs): Pawn does Order now.
// Queue lines it up behind the current order; Mode PrioritizeInterrupt does
// it at once and then returns to the order the colonist was following.
const (
	Prioritize           = command.Prioritize
	PopSmokepop          = command.PopSmokepop // ControlTactics: Pawn sets off its worn smokepop pack where it stands
	PrioritizeInterrupt  = command.PrioritizeInterrupt
	PrioritizeResumeWork = behavior.PrioritizeResumeWork
	PrioritizeMixedHaul  = behavior.PrioritizeMixedHaul
	PrioritizePackedHaul = behavior.PrioritizePackedHaul
	OrderDoBill          = command.OrderDoBill
	OrderDeliverItem     = command.OrderDeliverItem
	OrderHaulMulti       = command.OrderHaulMulti
)

// Building controls (ManageBuilding): power switches and thermostats, doors,
// reconnecting a cut line, roof and smoothing designations.
const (
	SetPowerWanted           = command.SetPowerWanted
	SetThermostat            = command.SetThermostat
	SetDoorHoldOpen          = command.SetDoorHoldOpen
	ReconnectPower           = command.ReconnectPower
	DesignateRoof            = command.DesignateRoof
	DesignateRemoveRoof      = command.DesignateRemoveRoof
	DesignateClearRoofArea   = command.DesignateClearRoofArea
	DesignateClearNoRoofArea = command.DesignateClearNoRoofArea
	DesignateSmooth          = command.DesignateSmooth
)

// RenameName packs RenamePawn's first, nick and last names into Command.Name.
func RenameName(first, nick, last string) string { return command.RenameName(first, nick, last) }

// EditApparelPolicy modes (Command.Mode).
const (
	ApparelPolicyAllow   = command.ApparelPolicyAllow
	ApparelPolicyStuff   = command.ApparelPolicyStuff
	ApparelPolicyCreate  = command.ApparelPolicyCreate
	ApparelPolicyRename  = command.ApparelPolicyRename
	ApparelPolicyDelete  = command.ApparelPolicyDelete
	ApparelPolicyHP      = command.ApparelPolicyHP
	ApparelPolicyQuality = command.ApparelPolicyQuality
	ApparelPolicyTainted = command.ApparelPolicyTainted
	ApparelPolicyDefault = command.ApparelPolicyDefault
)

// SetFatalGuard modes and HealPawn flags (Command.Mode).
const (
	GuardOff    = behavior.GuardOff
	GuardDown   = behavior.GuardDown
	GuardStash  = behavior.GuardStash
	HealWounds  = behavior.HealWounds
	HealParts   = behavior.HealParts
	HealIllness = behavior.HealIllness
	HealNeeds   = behavior.HealNeeds
	HealMind    = behavior.HealMind
	HealRevive  = behavior.HealRevive
)
