// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"os"
	"slices"
	"strings"
	"testing"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/pkg/modapi"
)

// TestStockSceneAsOnTheOldCore plays the scene that testdata/stock_old.txt
// tells of the old core (scene/old/run.sh). The values of each step must be the
// same, and so must the families that came, except where one of the two cores
// started over and sent every row.
func TestStockSceneAsOnTheOldCore(t *testing.T) {
	var out strings.Builder
	content := game.Content{Items: item.Core().WithPerKindStackLimits()}
	err := scene.Stock(&out, content, func(g *game.Game) scene.Read {
		w := watchOver(colony{t, g, game.S1CurrentMap(g)}, stockGroups()...)
		return func(epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
			return w.e.ChangesSince(0, epoch, cursor, reads, budget)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile("testdata/stock_old.txt")
	if err != nil {
		t.Fatal(err)
	}
	was, now := steps(string(old)), steps(out.String())
	if len(was) != len(now) || len(now) < 10 {
		t.Fatalf("%d steps, the old core has %d", len(now), len(was))
	}
	for i := range now {
		over := ""
		for _, l := range append(slices.Clone(was[i]), now[i]...) {
			if strings.HasSuffix(l, " starts over") {
				over += l[:3] + "|"
			}
		}
		skip := func(l string) bool {
			return len(l) > 3 && strings.Contains(over, l[:3]) && (strings.Contains(l, " families ") || strings.HasSuffix(l, " starts over"))
		}
		a, b := slices.DeleteFunc(was[i], skip), slices.DeleteFunc(now[i], skip)
		for _, d := range knownDifferences {
			if j := slices.Index(a, d[0]); j >= 0 && slices.Contains(b, d[1]) {
				a[j] = d[1]
			}
		}
		for _, l := range a {
			if !slices.Contains(b, l) {
				t.Errorf("%s: only the old core has %s", a[0], l)
			}
		}
		for _, l := range b {
			if !slices.Contains(a, l) {
				t.Errorf("%s: only the new core has %s", b[0], l)
			}
		}
	}
}

// knownDifferences are lines of the old core and what the new one says instead.
var knownDifferences = [][2]string{
	// The old core had no published limit for a meal and fell back to 1000.
	{" 82      2 StackLimit 1000", " 82      2 StackLimit 10"},
}

func steps(text string) (out [][]string) {
	for _, step := range strings.Split(strings.TrimSpace(text), "== ")[1:] {
		out = append(out, strings.Split(strings.TrimSpace(step), "\n"))
	}
	return out
}
