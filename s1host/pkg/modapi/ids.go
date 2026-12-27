// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import (
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/backstory"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/pawn/skill"
	"rimworld-go/internal/domain/pawn/trait"
)

// Typed commands name definitions by id (Command.Build, Stuff, Facing).
// These resolve the names a snapshot uses to those ids; Recipe.ID is the id
// AddBill's Recipe takes.

// BuildKindID is the Command.Build of the building kind named name.
func BuildKindID(name string) (uint8, bool) {
	k, ok := construction.Parse(name)
	return uint8(k), ok
}

// StuffID is the Command.Stuff of the item kind named name (a material).
func StuffID(name string) (uint8, bool) {
	k, ok := item.ParseKind(name)
	return uint8(k), ok
}

// FacingID is the Command.Facing of the facing named name ("" is south, the
// default; otherwise north, east, south or west).
func FacingID(name string) (uint8, bool) {
	if name == "" {
		return uint8(construction.South), true
	}
	for _, f := range []construction.Facing{construction.North, construction.East, construction.South, construction.West} {
		if f.String() == name {
			return uint8(f), true
		}
	}
	return 0, false
}

// BuildFacingMatches reports the orientation equivalence allowed by the
// Native placement and reorientation rules. Callers must also match the
// exact entity, material, origin and footprint; this grants no ownership.
func BuildFacingMatches(build, requested uint8, observed string) bool {
	k := construction.Kind(build)
	actual, ok := FacingID(observed)
	if !k.Valid() || requested > uint8(construction.West) || !ok || observed == "" {
		return false
	}
	if actual == requested {
		return true
	}
	if autoOriented(k) && orientPiece(k) && !multiTile(k) {
		return true
	}
	return !construction.DefOf(k).Rotatable && !autoOriented(k) && actual == uint8(construction.South)
}

func autoOriented(k construction.Kind) bool {
	return k.IsDoor() || k == construction.FenceGate || k.WallMounted() || k.WallHung()
}

func orientPiece(k construction.Kind) bool {
	switch k {
	case construction.Wall, construction.Door, construction.Autodoor, construction.Fence, construction.FenceGate,
		construction.OrnateDoor, construction.AnimalFlap:
		return true
	}
	return false
}

func multiTile(k construction.Kind) bool {
	s := construction.DefOf(k).Size
	return s[0] > 1 || s[1] > 1
}

// FacingName is the exact compass name of a valid command facing.
func FacingName(id uint8) (string, bool) {
	if id > uint8(construction.West) {
		return "", false
	}
	return construction.Facing(id).String(), true
}

// BackstoryKey, TraitKey and SkillKey are the keys of the core books' ids
// (what a saved bio carries) in the form VisitorPerson takes. An id the core
// book lacks (a plugin's, or none) has no key here.
func BackstoryKey(id uint16) (string, bool) {
	k := backstory.Core().Key(backstory.ID(id))
	return k, k != ""
}

func TraitKey(id uint8) (string, bool) {
	k := trait.Core().Key(trait.ID(id))
	return k, k != ""
}

func SkillKey(index int) (string, bool) {
	if index < 0 || index >= int(skill.NumSkills) {
		return "", false
	}
	return skill.ID(index).Key(), true
}

// ItemNutrition returns the native item's nutrition, independent of a
// colony's current stock. A known inedible kind has zero nutrition.
func ItemNutrition(name string) (int, bool) {
	k, ok := item.ParseKind(name)
	if !ok {
		return 0, false
	}
	return k.Nutrition(), true
}

// ItemIsWeapon classifies a core item by its native definition.
func ItemIsWeapon(name string) (bool, bool) {
	k, ok := item.ParseKind(name)
	return ok && k.IsWeapon(), ok
}

// MedicalCareAllows uses the same native care ceiling as ordinary tending.
// A permitted medicine is not a requirement to delay care until it arrives.
func MedicalCareAllows(level uint8, name string) bool {
	k, ok := item.ParseKind(name)
	return ok && medcare.Allows(medcare.Policy(level), k)
}
