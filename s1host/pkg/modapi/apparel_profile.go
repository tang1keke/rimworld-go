// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi

import (
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/quality"
)

// ApparelInstanceProfile resolves an observed native garment's actual
// material and quality using the same Native insulation formula as its
// worn outfit. It does not substitute a recipe's default material.
func ApparelInstanceProfile(kind, material, qualityLabel string) (ApparelProfile, bool) {
	k, ok := item.ParseKind(kind)
	if !ok || !k.IsApparel() {
		return ApparelProfile{}, false
	}
	var m item.Kind
	if item.MadeFrom(k) != 0 {
		m, ok = item.ParseKind(material)
		if !ok || !item.MadeFrom(k).Has(m.StuffCategory()) {
			return ApparelProfile{}, false
		}
	} else if material != "" {
		return ApparelProfile{}, false
	}
	var q uint8
	if qualityLabel != "" {
		for _, l := range quality.All() {
			if l.String() == qualityLabel {
				q = quality.Stored(l)
				break
			}
		}
		if q == 0 {
			return ApparelProfile{}, false
		}
	}
	cold, heat := item.Insulation(k, m, q)
	return ApparelProfile{Slot: k.Slot().String(), Cold: cold, Heat: heat, MaxHP: (item.Stack{Kind: k, Stuff: m}).MaxHP()}, true
}
