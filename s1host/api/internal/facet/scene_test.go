// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rimworld-go/api/internal/facet/scene"
	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/pkg/modapi"
)

func onTheNewCore(t *testing.T, name string, groups []observe.Group) string {
	t.Helper()
	var out strings.Builder
	err := scene.Scenes[name](&out, game.Content{Items: item.Core().WithPerKindStackLimits()}, func(g *game.Game) scene.Read {
		w := watchOver(colony{t, g, game.S1CurrentMap(g)}, groups...)
		return func(epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
			return w.e.ChangesSince(0, epoch, cursor, reads, budget)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func onTheOldCore(t *testing.T, name string) string {
	t.Helper()
	old, err := os.ReadFile("testdata/" + name + "_old.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(old)
}

// asOnTheOldCore plays a scene and compares it with testdata/<name>_old.txt,
// which scene/old/run.sh wrote. The values of each step must be the same, and
// so must the families that came, except where the old core started over and
// sent every row. differences are lines of the old core and what the
// new one says instead, "" for nothing; each must have a reason in its comment.
func asOnTheOldCore(t *testing.T, name string, groups []observe.Group, differences [][2]string) {
	t.Helper()
	was, now := steps(withoutDropped(onTheOldCore(t, name))), steps(onTheNewCore(t, name, groups))
	used := make([]bool, len(differences))
	if len(was) != len(now) || len(now) < 10 {
		t.Fatalf("%d steps, the old core has %d", len(now), len(was))
	}
	for i := range now {
		// Only the old core may start over: rows that come without need cost
		// the planner a page.
		var over []string
		for _, l := range was[i] {
			if lane, ok := strings.CutSuffix(l, " starts over"); ok {
				over = append(over, lane+" ")
			}
		}
		skip := func(l string) bool {
			return (strings.Contains(l, " families ") || strings.HasSuffix(l, " starts over")) &&
				slices.ContainsFunc(over, func(lane string) bool { return strings.HasPrefix(l, lane) })
		}
		a, b := slices.DeleteFunc(was[i], skip), slices.DeleteFunc(now[i], skip)
		for k, d := range differences {
			j := slices.Index(a, d[0])
			switch {
			case j < 0:
			case d[1] == "":
				a, used[k] = slices.Delete(a, j, j+1), true
			case slices.Contains(b, d[1]):
				a[j], used[k] = d[1], true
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
	for k, d := range differences {
		if !used[k] {
			t.Errorf("no step differs in %q", d[0])
		}
	}
}

// withoutDropped takes the items and trees that only the old core has out of
// its lists.
func withoutDropped(text string) string {
	for _, name := range slices.Concat(scene.Dropped, []string{"oak_tree", "cocoa_tree"}) {
		name = `"` + name + `"`
		text = strings.NewReplacer(name+":true,", "", ","+name+":true", "", name+":false,", "", ","+name+":false", "", ","+name, "").Replace(text)
	}
	return text
}

func TestStockSceneAsOnTheOldCore(t *testing.T) {
	asOnTheOldCore(t, "stock", stockGroups(), [][2]string{
		// The old core had no published limit for a meal and fell back to 1000.
		{" 82      2 StackLimit 1000", " 82      2 StackLimit 10"},
	})
}

func steps(text string) (out [][]string) {
	for _, step := range strings.Split(strings.TrimSpace(text), "== ")[1:] {
		out = append(out, strings.Split(strings.TrimSpace(step), "\n"))
	}
	return out
}

// TestKindsAsOnTheOldCore compares what both cores say of every kind of item, in
// the open and in two kinds of storage, and of the site of every building.
func TestKindsAsOnTheOldCore(t *testing.T) {
	was, now := rowsOf(onTheOldCore(t, "kinds")), rowsOf(onTheNewCore(t, "kinds", stockGroups()))
	if len(was) < 1000 {
		t.Fatalf("only %d rows", len(was))
	}
	limits := 0
	for _, row := range slices.Sorted(maps.Keys(was)) {
		a, b := was[row], now[row]
		if b == nil {
			t.Errorf("%s: only the old core has it", row)
			continue
		}
		delete(now, row)
		_, name, _ := strings.Cut(row, "|")
		name, _, _ = strings.Cut(name, " in a ")
		if l, ok := changedLimits[name]; ok && a["StackLimit"] != nil {
			limits++
			if a["StackLimit"] == l[0] && b["StackLimit"] == l[1] {
				delete(a, "StackLimit")
				delete(b, "StackLimit")
			}
		}
		if withHitPoints[name] && a["Condition"] == nil {
			if c, _ := b["Condition"].(map[string]any); c["HP"] == c["MaxHP"] && c["HP"] != nil {
				delete(b, "Condition")
			}
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s:\n old %v\n new %v", row, a, b)
		}
	}
	for row := range now {
		t.Errorf("%s: only the new core has it", row)
	}
	if limits != 3*len(changedLimits) {
		t.Errorf("%d rows with a changed limit, want three of each of %d kinds", limits, len(changedLimits))
	}
}

// changedLimits are the most of a kind that one stack holds, in the old core and
// in the new one. The old core falls back to 1000 for what its table leaves
// out, the new one has a limit for every kind.
var changedLimits = map[string][2]float64{
	"antimatter warhead": {25, 1}, "fertile egg": {75, 10}, "wool": {100, 75}, "hay": {200, 75}, "bones": {1000, 1}, "meal": {1000, 10},
	"industrial medicine": {1000, 25}, "numbroot tincture": {1000, 25}, "ashleaf tea": {1000, 150}, "ember oil": {1000, 150}, "spark tablet": {1000, 150},
	"ashleaf": {1000, 75}, "beans": {1000, 75}, "brewgrain": {1000, 75}, "cloth carpet": {1000, 75}, "leather carpet": {1000, 75}, "lettuce": {1000, 75},
	"pumpkins": {1000, 75}, "radishes": {1000, 75}, "straw carpet": {1000, 75}, "straw": {1000, 75}, "wheat": {1000, 75}, "wood carpet": {1000, 75}, "wool carpet": {1000, 75},
}

// withHitPoints are the kinds that wear out only in the new core.
var withHitPoints = map[string]bool{"EMP grenades": true, "frag grenades": true, "molotov cocktails": true}

// rowsOf reads the lines "facet|name|fields".
func rowsOf(text string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for l := range strings.Lines(text) {
		facet, rest, ok := strings.Cut(strings.TrimSpace(l), "|")
		if !ok {
			continue
		}
		name, fields, _ := strings.Cut(rest, "|")
		var v any
		if err := json.Unmarshal([]byte(fields), &v); err != nil {
			v = fields
		}
		m, ok := v.(map[string]any)
		if !ok {
			m = map[string]any{"": v}
		}
		out[facet+"|"+name] = m
	}
	return out
}
