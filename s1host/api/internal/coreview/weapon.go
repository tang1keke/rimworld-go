// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package coreview holds what the readers ask of the core's rule packages and
// the core itself does not offer. Most of it is written by portmod; the files
// without its header are not.
package coreview

import (
	"math"
	"sync"

	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/pkg/behavior"
)

// burstTicks is the gap between the shots of a burst by the core's view of
// the weapon, which leaves it out.
var burstTicks = sync.OnceValue(func() map[weapon.View]int {
	out := map[weapon.View]int{}
	for k := range weapon.Kind(math.MaxUint8) {
		if d := weapon.DefOf(k); d.Name != "" {
			out[weapon.Stats(k)] = d.BurstTicks
		}
	}
	return out
})

func BehaviorTacticalWeaponStats(v weapon.View) behavior.TacticalWeaponStats {
	return behavior.TacticalWeaponStats{
		Name:        v.Name,
		Damage:      v.Damage,
		ArmorPen:    v.ArmorPen,
		Warmup:      v.Warmup,
		Cooldown:    v.Cooldown,
		Burst:       v.Burst,
		BurstTicks:  burstTicks()[v],
		Range:       v.Range,
		Accuracy:    v.Accuracy,
		Melee:       v.Melee,
		Blast:       v.Blast,
		BlastRadius: v.BlastRadius,
		MinRange:    v.MinRange,
		SingleUse:   v.SingleUse,
	}
}
