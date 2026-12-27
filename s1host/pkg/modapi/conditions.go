// SPDX-License-Identifier: GPL-3.0-only
package modapi

import "rimworld-go/internal/domain/pawn/body"

type ChronicConditionDef struct {
	Key      string
	OnsetAge int
}

// ChronicConditionDefs returns detached native definition metadata, not pawn state.
func ChronicConditionDefs() []ChronicConditionDef {
	out := make([]ChronicConditionDef, 0, len(body.Chronics()))
	for _, c := range body.Chronics() {
		out = append(out, ChronicConditionDef{Key: body.ConditionKey(c.Kind), OnsetAge: c.OnsetAge})
	}
	return out
}
