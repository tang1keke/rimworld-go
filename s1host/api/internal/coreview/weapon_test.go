// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package coreview

import (
	"math"
	"testing"

	"rimworld-go/internal/domain/combat/weapon"
)

func TestEveryWeaponKeepsItsBurstGap(t *testing.T) {
	bursts := 0
	for k := range weapon.Kind(math.MaxUint8) {
		d := weapon.DefOf(k)
		if got := BehaviorTacticalWeaponStats(weapon.Stats(k)).BurstTicks; d.Name != "" && got != d.BurstTicks {
			t.Errorf("%s: %d ticks between shots, the weapon has %d", d.Name, got, d.BurstTicks)
		}
		if d.BurstTicks > 0 {
			bursts++
		}
	}
	if bursts == 0 {
		t.Fatal("no weapon fires bursts")
	}
}
