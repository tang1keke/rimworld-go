// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/internal/domain/pawn/body"

// PawnMissingParts returns value-only replacement and anatomy facts.
func PawnMissingParts(b *body.Body) (missing []PawnMissingPart, replaceable []int, uncovered int) {
	if b == nil {
		return nil, nil, 0
	}
	for p := body.Part(0); p < 32; p++ {
		if b.Missing>>p&1 == 0 {
			continue
		}
		missing = append(missing, PawnMissingPart{Part: int(p), Label: b.PartLabel(p)})
		if b.PartMissing(p) && b.CanReplace(p) {
			replaceable = append(replaceable, int(p))
		}
	}
	return missing, replaceable, b.MissingUncovered()
}
