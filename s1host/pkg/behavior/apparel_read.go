// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"slices"

	"rimworld-go/internal/application/game/gearview"
)

// ApparelPoliciesOf detaches native outfit rules for provider reads.
func ApparelPoliciesOf(policies []gearview.Policy) []ApparelPolicy {
	out := make([]ApparelPolicy, 0, len(policies))
	for _, p := range policies {
		out = append(out, ApparelPolicy{
			ID: p.ID, Name: p.Name, Allowed: slices.Clone(p.Allowed),
			Stuffs: slices.Clone(p.Stuffs), HPMin: p.HPMin, HPMax: p.HPMax,
			QualityMin: p.QualityMin, QualityMax: p.QualityMax,
			NoTainted: p.NoTainted, Default: p.Default,
		})
	}
	return out
}
