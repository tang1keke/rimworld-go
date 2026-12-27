// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngen

import (
	"fmt"
	"hash/fnv"
	"strings"
	"testing"

	"rimworld-go/internal/domain/pawn/trait"
)

// legacyGolden fingerprints 1,200 Legacy-generated pawns including the
// newly appended Artistic skill slot. The eleven pre-v21 slots retain
// their original ordering; appending Artistic intentionally changes this
// whole-pawn fingerprint. StasisDays and AgeRemainder, always 0 in a
// generated pawn, are left out of the print, so the fingerprint is still
// that of the older fields.
const legacyGolden = 0x833d997dc5201ca7

func pawnPrint(r Rules) uint64 {
	h := fnv.New64a()
	for seed := uint64(0); seed < 300; seed++ {
		for slot := 0; slot < 4; slot++ {
			rr := r
			if slot == 3 {
				rr.Forced = []ForcedTrait{{Trait: trait.Gentle, Chance: 50}}
			}
			p := fmt.Sprintf("%+v;", Generate(seed*7919, slot, int(seed%3), rr))
			p = strings.Replace(p, " StasisDays:0", "", 1)
			p = strings.Replace(p, " AgeRemainder:0", "", 1)
			fmt.Fprint(h, p)
		}
	}
	return h.Sum64()
}

func TestLegacyRulesUnchanged(t *testing.T) {
	if got := pawnPrint(Rules{Legacy: true}); got != legacyGolden {
		t.Fatalf("legacy generation moved: %#x, want %#x", got, uint64(legacyGolden))
	}
	if pawnPrint(Rules{}) == legacyGolden {
		t.Fatal("the full trait set changed nothing")
	}
}

// TestNewTraitsGenerated: outside legacy rules the ENG-003 traits appear,
// orientation traits rarely, and never two of one group.
func TestNewTraitsGenerated(t *testing.T) {
	seen := map[trait.ID]int{}
	for _, p := range many(3000, Rules{}) {
		for _, a := range p.Traits {
			seen[a]++
		}
	}
	if seen[trait.Striking] == 0 || seen[trait.Hedonist] == 0 || seen[trait.Gay] == 0 {
		t.Fatalf("new traits missing: %v", seen)
	}
	if seen[trait.Gay] >= seen[trait.Striking] || seen[trait.Asexual] > seen[trait.Gay] {
		t.Fatalf("orientation not rare: gay %d asexual %d striking %d", seen[trait.Gay], seen[trait.Asexual], seen[trait.Striking])
	}
	for _, p := range many(300, Rules{Legacy: true}) {
		for _, a := range p.Traits {
			if a > trait.Sturdy {
				t.Fatalf("legacy pawn rolled %s", trait.Core().DefOf(a).Label)
			}
		}
	}
}
