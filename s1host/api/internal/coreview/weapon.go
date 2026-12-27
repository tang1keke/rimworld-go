// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package coreview holds what the readers ask of the core's rule packages and
// the core itself does not offer. It imports no package game. Most of it is
// written by portmod; the files without its header are not.
package coreview

import (
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/pkg/behavior"
)

// WeaponView is the core's view of a weapon with the gap between the shots of
// a burst, which the core leaves out.
type WeaponView struct {
	weapon.View
	BurstTicks int
}

func WeaponStats(k weapon.Kind) WeaponView {
	return WeaponView{View: weapon.Stats(k), BurstTicks: weapon.DefOf(k).BurstTicks}
}

func BehaviorTacticalWeaponStats(v WeaponView) behavior.TacticalWeaponStats {
	return behavior.TacticalWeaponStats{
		Name:        v.Name,
		Damage:      v.Damage,
		ArmorPen:    v.ArmorPen,
		Warmup:      v.Warmup,
		Cooldown:    v.Cooldown,
		Burst:       v.Burst,
		BurstTicks:  v.BurstTicks,
		Range:       v.Range,
		Accuracy:    v.Accuracy,
		Melee:       v.Melee,
		Blast:       v.Blast,
		BlastRadius: v.BlastRadius,
		MinRange:    v.MinRange,
		SingleUse:   v.SingleUse,
	}
}
