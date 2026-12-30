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
// new one says instead; each must have a reason in its comment.
func asOnTheOldCore(t *testing.T, name string, groups []observe.Group, differences [][2]string) {
	t.Helper()
	was, now := steps(onTheOldCore(t, name)), steps(onTheNewCore(t, name, groups))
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
			if j := slices.Index(a, d[0]); j >= 0 && slices.Contains(b, d[1]) {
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

func TestStockSceneAsOnTheOldCore(t *testing.T) {
	asOnTheOldCore(t, "stock", stockGroups(), [][2]string{
		// The old core had no published limit for a meal and fell back to 1000.
		{" 82      2 StackLimit 1000", " 82      2 StackLimit 10"},
	})
}

func TestWorldSceneAsOnTheOldCore(t *testing.T) {
	const quoteLane = " 68:00000000000000005451303103160001000000000000000d000000000000000035333a2d31160001000000000000000d000000000000000035303a2d3116000100000000000000ffffffffffffffff0035333a2d31"
	asOnTheOldCore(t, "world", worldGroups(), [][2]string{
		// Facets 10 (empty selector) and 67 (Inventory | Comms) compare rows at
		// read and answer deltas instead of restarting every tick.
		{" 10 answers changes of 0, only whole f7f, not 0", " 10 answers changes of f7f, only whole 0, not 0"},
		{" 67 answers changes of 0, only whole 42, not 0", " 67 answers changes of 42, only whole 0, not 0"},
		{" 10 answers changes of 0, only whole c00, not 0", " 10 answers changes of c00, only whole 0, not 0"},

		// Drifters starting goodwill changed from [-90, 10] to [-100, -80]
		// (always hostile) in the new core, so Marbury Wanderers starts at -90.
		{
			` 10 18446744073709551615 Expeditions.Settlements [{"Besieged":false,"Faction":"the Restless Compact","Name":"Yargate","Relation":"neutral","Tile":4038,"Visitable":true},{"Besieged":false,"Faction":"Marbury Wanderers","Name":"Oakmere","Relation":"neutral","Tile":6192,"Visitable":true},{"Besieged":false,"Faction":"People of the Zenholm","Name":"Eldfield","Relation":"neutral","Tile":5007,"Visitable":true},{"Besieged":false,"Faction":"Fennel-Wing Clan","Name":"Ravmarsh","Relation":"hostile","Tile":342,"Visitable":false},{"Besieged":false,"Faction":"Vole Clan","Name":"Garbury","Relation":"hostile","Tile":4875,"Visitable":false},{"Besieged":false,"Faction":"Restless Knives","Name":"Ravholm","Relation":"hostile","Tile":6292,"Visitable":false}]`,
			` 10 18446744073709551615 Expeditions.Settlements [{"Besieged":false,"Faction":"the Restless Compact","Name":"Yargate","Relation":"neutral","Tile":4038,"Visitable":true},{"Besieged":false,"Faction":"Marbury Wanderers","Name":"Oakmere","Relation":"hostile","Tile":6192,"Visitable":false},{"Besieged":false,"Faction":"People of the Zenholm","Name":"Eldfield","Relation":"neutral","Tile":5007,"Visitable":true},{"Besieged":false,"Faction":"Fennel-Wing Clan","Name":"Ravmarsh","Relation":"hostile","Tile":342,"Visitable":false},{"Besieged":false,"Faction":"Vole Clan","Name":"Garbury","Relation":"hostile","Tile":4875,"Visitable":false},{"Besieged":false,"Faction":"Restless Knives","Name":"Ravholm","Relation":"hostile","Tile":6292,"Visitable":false}]`,
		},
		{
			`112:010000000000000003000000000000000100000000000000ffffffffffffffff      1 Preview {"BeaconSilver":0,"Console":3,"Factions":[{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are not friendly enough"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are not friendly enough"},"FactionType":1,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-31,"ID":0,"Name":"the Restless Compact","Relation":"neutral","Type":"settlers"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are not friendly enough"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are not friendly enough"},"FactionType":3,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-39,"ID":1,"Name":"Marbury Wanderers","Relation":"neutral","Type":"drifters"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are not friendly enough"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are not friendly enough"},"FactionType":2,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-13,"ID":2,"Name":"People of the Zenholm","Relation":"neutral","Type":"clans"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":6,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-80,"ID":3,"Name":"Fennel-Wing Clan","Relation":"hostile","Type":"fierce-clans"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":7,"Gift":{"Allowed":false,"Cost":0,"Reason":"needs a powered trade beacon"},"Goodwill":-100,"ID":4,"Name":"Vole Clan","Relation":"hostile","Type":"savage-clans"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":4,"Gift":{"Allowed":false,"Cost":0,"Reason":"needs a powered trade beacon"},"Goodwill":-100,"ID":5,"Name":"Restless Knives","Relation":"hostile","Type":"freebooters"}],"Operator":1,"OperatorName":"Ada","Orbital":{"CallOK":false,"CallReason":"no ship in range","CaravanFaction":"","CaravanHoursLeft":0,"CaravanVisiting":false,"HoursLeft":0,"Kind":"","Present":false,"Ship":""}}`,
			`112:010000000000000003000000000000000100000000000000ffffffffffffffff      1 Preview {"BeaconSilver":0,"Console":3,"Factions":[{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are not friendly enough"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are not friendly enough"},"FactionType":1,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-31,"ID":0,"Name":"the Restless Compact","Relation":"neutral","Type":"settlers"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":3,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-90,"ID":1,"Name":"Marbury Wanderers","Relation":"hostile","Type":"drifters"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are not friendly enough"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are not friendly enough"},"FactionType":2,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-13,"ID":2,"Name":"People of the Zenholm","Relation":"neutral","Type":"clans"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":6,"Gift":{"Allowed":false,"Cost":40,"Reason":"needs a powered trade beacon"},"Goodwill":-80,"ID":3,"Name":"Fennel-Wing Clan","Relation":"hostile","Type":"fierce-clans"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":7,"Gift":{"Allowed":false,"Cost":0,"Reason":"needs a powered trade beacon"},"Goodwill":-100,"ID":4,"Name":"Vole Clan","Relation":"hostile","Type":"savage-clans"},{"Aid":{"Allowed":false,"Cost":31,"Reason":"they are hostile"},"Caravan":{"Allowed":false,"Cost":19,"Reason":"they are hostile"},"FactionType":4,"Gift":{"Allowed":false,"Cost":0,"Reason":"needs a powered trade beacon"},"Goodwill":-100,"ID":5,"Name":"Restless Knives","Relation":"hostile","Type":"freebooters"}],"Operator":1,"OperatorName":"Ada","Orbital":{"CallOK":false,"CallReason":"no ship in range","CaravanFaction":"","CaravanHoursLeft":0,"CaravanVisiting":false,"HoursLeft":0,"Kind":"","Present":false,"Ship":""}}`,
		},

		// TradeQuote hashes the item book (whose entries and stack limits
		// changed in the new core) into Basis and ReviewBasis; prices match.
		{quoteLane + `      1 Basis "TQB1:41065a2a4598ea705111aa75ea7e226a"`, quoteLane + `      1 Basis "TQB1:7c430dababe9d53cbdedd129d6986228"`},
		{quoteLane + `      1 ReviewBasis "TQC1:711e16094c8f8af633d3e1f210efa72b"`, quoteLane + `      1 ReviewBasis "TQC1:99747f5700f345229112d3465fbe6caa"`},
		{quoteLane + `      2 Basis "TQB1:41065a2a4598ea705111aa75ea7e226a"`, quoteLane + `      2 Basis "TQB1:7c430dababe9d53cbdedd129d6986228"`},
		{quoteLane + `      2 ReviewBasis "TQC1:711e16094c8f8af633d3e1f210efa72b"`, quoteLane + `      2 ReviewBasis "TQC1:99747f5700f345229112d3465fbe6caa"`},
		{quoteLane + `      1 Basis "TQB1:eeb97a69a35830b6ede40d04dc4e4fed"`, quoteLane + `      1 Basis "TQB1:452c06e3659a9248fa813d9962ba0075"`},
		{quoteLane + `      1 ReviewBasis "TQC1:e4a51ca667a96fcc684efc397bd8676c"`, quoteLane + `      1 ReviewBasis "TQC1:093e6374de7112eef567218a117b4bd3"`},
		{quoteLane + `      2 Basis "TQB1:eeb97a69a35830b6ede40d04dc4e4fed"`, quoteLane + `      2 Basis "TQB1:452c06e3659a9248fa813d9962ba0075"`},
		{quoteLane + `      2 ReviewBasis "TQC1:e4a51ca667a96fcc684efc397bd8676c"`, quoteLane + `      2 ReviewBasis "TQC1:093e6374de7112eef567218a117b4bd3"`},

		// FatalGuard stays unknown until slice 23.
		{" 10      2 WorldPawns.FatalGuardKnown true", " 10      2 WorldPawns.FatalGuardKnown false"},
		{" 10:03      2 WorldPawns.FatalGuardKnown true", " 10:03      2 WorldPawns.FatalGuardKnown false"},

		// The new core adds the Art work type (Type 19, Work 20).
		{
			` 10      2 WorldPawns.Native {"Asleep":false,"Breaking":false,"FeedDue":false,"Helpless":false,"Hungry":false,"Job":"","JobActive":false,"JobState":"","OrderDue":false,"Skills":[{"Level":7,"Passion":0,"Skill":"shooting"},{"Level":7,"Passion":0,"Skill":"melee"},{"Level":7,"Passion":0,"Skill":"construction"},{"Level":7,"Passion":0,"Skill":"mining"},{"Level":7,"Passion":0,"Skill":"cooking"},{"Level":7,"Passion":0,"Skill":"plants"},{"Level":7,"Passion":0,"Skill":"animals"},{"Level":7,"Passion":0,"Skill":"crafting"},{"Level":7,"Passion":0,"Skill":"medicine"},{"Level":7,"Passion":0,"Skill":"social"},{"Level":7,"Passion":0,"Skill":"intellectual"},{"Level":7,"Passion":0,"Skill":"artistic"}],"Standing":false,"Work":[{"Configured":true,"Enabled":true,"Incapable":false,"Order":0,"Priority":3,"Type":0,"Work":13},{"Configured":true,"Enabled":true,"Incapable":false,"Order":1,"Priority":3,"Type":14,"Work":15},{"Configured":true,"Enabled":true,"Incapable":false,"Order":2,"Priority":3,"Type":1,"Work":8},{"Configured":true,"Enabled":true,"Incapable":false,"Order":3,"Priority":3,"Type":15,"Work":16},{"Configured":true,"Enabled":true,"Incapable":false,"Order":4,"Priority":3,"Type":16,"Work":17},{"Configured":false,"Enabled":false,"Incapable":false,"Order":5,"Priority":0,"Type":12,"Work":12},{"Configured":true,"Enabled":true,"Incapable":false,"Order":6,"Priority":3,"Type":11,"Work":11},{"Configured":true,"Enabled":true,"Incapable":false,"Order":7,"Priority":3,"Type":3,"Work":5},{"Configured":true,"Enabled":true,"Incapable":false,"Order":8,"Priority":3,"Type":5,"Work":6},{"Configured":true,"Enabled":true,"Incapable":false,"Order":9,"Priority":3,"Type":4,"Work":2},{"Configured":true,"Enabled":true,"Incapable":false,"Order":10,"Priority":3,"Type":2,"Work":3},{"Configured":true,"Enabled":true,"Incapable":false,"Order":11,"Priority":3,"Type":9,"Work":4},{"Configured":true,"Enabled":true,"Incapable":false,"Order":12,"Priority":3,"Type":13,"Work":14},{"Configured":true,"Enabled":true,"Incapable":false,"Order":13,"Priority":3,"Type":17,"Work":18},{"Configured":true,"Enabled":true,"Incapable":false,"Order":14,"Priority":3,"Type":18,"Work":19},{"Configured":true,"Enabled":true,"Incapable":false,"Order":15,"Priority":3,"Type":10,"Work":7},{"Configured":true,"Enabled":true,"Incapable":false,"Order":16,"Priority":3,"Type":6,"Work":1},{"Configured":true,"Enabled":true,"Incapable":false,"Order":17,"Priority":3,"Type":7,"Work":10},{"Configured":true,"Enabled":true,"Incapable":false,"Order":18,"Priority":3,"Type":8,"Work":9}]}`,
			` 10      2 WorldPawns.Native {"Asleep":false,"Breaking":false,"FeedDue":false,"Helpless":false,"Hungry":false,"Job":"","JobActive":false,"JobState":"","OrderDue":false,"Skills":[{"Level":7,"Passion":0,"Skill":"shooting"},{"Level":7,"Passion":0,"Skill":"melee"},{"Level":7,"Passion":0,"Skill":"construction"},{"Level":7,"Passion":0,"Skill":"mining"},{"Level":7,"Passion":0,"Skill":"cooking"},{"Level":7,"Passion":0,"Skill":"plants"},{"Level":7,"Passion":0,"Skill":"animals"},{"Level":7,"Passion":0,"Skill":"crafting"},{"Level":7,"Passion":0,"Skill":"medicine"},{"Level":7,"Passion":0,"Skill":"social"},{"Level":7,"Passion":0,"Skill":"intellectual"},{"Level":7,"Passion":0,"Skill":"artistic"}],"Standing":false,"Work":[{"Configured":true,"Enabled":true,"Incapable":false,"Order":0,"Priority":3,"Type":0,"Work":13},{"Configured":true,"Enabled":true,"Incapable":false,"Order":1,"Priority":3,"Type":14,"Work":15},{"Configured":true,"Enabled":true,"Incapable":false,"Order":2,"Priority":3,"Type":1,"Work":8},{"Configured":true,"Enabled":true,"Incapable":false,"Order":3,"Priority":3,"Type":15,"Work":16},{"Configured":true,"Enabled":true,"Incapable":false,"Order":4,"Priority":3,"Type":16,"Work":17},{"Configured":false,"Enabled":false,"Incapable":false,"Order":5,"Priority":0,"Type":12,"Work":12},{"Configured":true,"Enabled":true,"Incapable":false,"Order":6,"Priority":3,"Type":11,"Work":11},{"Configured":true,"Enabled":true,"Incapable":false,"Order":7,"Priority":3,"Type":3,"Work":5},{"Configured":true,"Enabled":true,"Incapable":false,"Order":8,"Priority":3,"Type":5,"Work":6},{"Configured":true,"Enabled":true,"Incapable":false,"Order":9,"Priority":3,"Type":4,"Work":2},{"Configured":true,"Enabled":true,"Incapable":false,"Order":10,"Priority":3,"Type":2,"Work":3},{"Configured":true,"Enabled":true,"Incapable":false,"Order":11,"Priority":3,"Type":9,"Work":4},{"Configured":true,"Enabled":true,"Incapable":false,"Order":12,"Priority":3,"Type":13,"Work":14},{"Configured":true,"Enabled":true,"Incapable":false,"Order":13,"Priority":3,"Type":17,"Work":18},{"Configured":true,"Enabled":true,"Incapable":false,"Order":14,"Priority":3,"Type":18,"Work":19},{"Configured":true,"Enabled":true,"Incapable":false,"Order":15,"Priority":3,"Type":19,"Work":20},{"Configured":true,"Enabled":true,"Incapable":false,"Order":16,"Priority":3,"Type":10,"Work":7},{"Configured":true,"Enabled":true,"Incapable":false,"Order":17,"Priority":3,"Type":6,"Work":1},{"Configured":true,"Enabled":true,"Incapable":false,"Order":18,"Priority":3,"Type":7,"Work":10},{"Configured":true,"Enabled":true,"Incapable":false,"Order":19,"Priority":3,"Type":8,"Work":9}]}`,
		},

		// On a caravan return, the old core marked the one-person selector's
		// family unknown on the tombstone batch; the new core keeps answering
		// deltas of family 4 and emits the tombstone cleanly.
		{
			" 10:020200000000000000 answers changes of 0, only whole 0, not 4",
			" 10:020200000000000000      2 families 4 gone true",
		},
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
