// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The core both fixture trees share. Each test adds a reader to the old tree
// and may change the new one.
const coreGame = `package game

import "rimworld-go/internal/domain/item"

type Game struct {
	*mapState
	names  map[int]string
	power  powerState
	limits [3]int
}

type mapState struct {
	id     uint32
	stacks map[int]item.Stack
	power2 *powerState
}

type powerState struct {
	c     circuit
	Ready bool
}

type circuit struct{ on bool }

type finder struct {
	g    *Game
	deep bool
}

func (f finder) Find(x int) int { return x + f.g.free(x) }

const slack = 3

var table = map[int]int{1: 2}

func New() *Game { return &Game{mapState: &mapState{}} }

func (g *Game) Tick() uint64            { return 1 }
func (g *Game) free(x int) int          { return x - slack }
func (g *Game) sum(xs ...int) (n int)   { for _, x := range xs { n += x }; return n }
func (m *mapState) at(x, y int) (int, bool) { return m.stacks[x].Qty + y, true }
func leftFound(x int) bool              { return x > 0 }
`

const coreItem = `package item

type Kind uint8

const Wood Kind = 4

type Stack struct {
	Kind Kind
	Qty  int
}
`

const (
	gameFile = "internal/application/game/game.go"
	itemFile = "internal/domain/item/item.go"
	reader   = "internal/application/game/behavior_reader.go"
)

func baseTree() map[string]string {
	return map[string]string{"go.mod": "module rimworld-go\n\ngo 1.27\n", gameFile: coreGame, itemFile: coreItem}
}

func writeTree(t *testing.T, files map[string]string) *index {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := load(source{dir, []string{"./..."}})
	if err != nil {
		t.Fatal(err)
	}
	return newIndex(tr)
}

// port runs the tool on the shared core plus the given old and new files.
func runFixture(t *testing.T, table string, old, new map[string]string) (*port, map[string]*written) {
	t.Helper()
	c, err := parseTable([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	a, b := baseTree(), baseTree()
	maps.Copy(a, old)
	maps.Copy(b, new)
	p := newPort(c, writeTree(t, a), writeTree(t, b))
	if err := p.plan(); err != nil {
		t.Fatal(err)
	}
	files, err := p.generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.checkFiles(t.TempDir(), files); err != nil {
		t.Fatal(err)
	}
	return p, files
}

func tableFor(extra string, roots ...string) string {
	return `{"target": "rimworld-go/api/facet", "host": ["^behavior_"], "hooks": ["^observe[A-Z]", "^capture[A-Z]"], ` + extra +
		`"groups": [{"name": "one", "roots": ["` + strings.Join(roots, `", "`) + `"]}]}`
}

func (p *port) all() (out []issue) {
	for _, d := range append(p.sorted(), p.whole...) {
		out = append(out, d.issues...)
	}
	return out
}

func facet(files map[string]*written) string { return files["s1host/api/facet/one_gen.go"].text }

func wantText(t *testing.T, text string, parts ...string) {
	t.Helper()
	flat := strings.Join(strings.Fields(text), " ")
	for _, p := range parts {
		if !strings.Contains(flat, strings.Join(strings.Fields(p), " ")) {
			t.Errorf("missing %q in:\n%s", p, text)
		}
	}
}

func wantNone(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(text, p) {
			t.Errorf("unexpected %q in:\n%s", p, text)
		}
	}
}

func wantClean(t *testing.T, p *port) {
	t.Helper()
	for _, i := range p.all() {
		t.Errorf("open point %+v", i)
	}
}

func wantIssue(t *testing.T, p *port, kind, old string) {
	t.Helper()
	for _, i := range p.all() {
		if i.Kind == kind && i.Old == old {
			return
		}
	}
	t.Errorf("no %q for %s in %+v", kind, old, p.all())
}

func TestAccessors(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor("", "Game.BehaviorRow", "mapState.rowAt"), map[string]string{reader: `package game

import "rimworld-go/internal/domain/item"

// BehaviorRow keeps its comment.
func (g *Game) BehaviorRow(x int) (string, bool) {
	st := g.stacks[x] // a field of the embedded map
	st.Qty++
	n, _ := g.at(x, st.Qty)
	n += g.limits[1] + g.free(n) + g.sum(1, 2) + slack + table[1]
	if g.power.c.on || g.power2.c.on || g.power.Ready || st.Kind == item.Wood {
		return g.names[x], leftFound(n)
	}
	var f finder
	_ = &g.power
	return g.rowAt(x), f.Find(x) > int(g.Tick())
}

func (m *mapState) rowAt(x int) string {
	if m == nil || m.id == 0 {
		return ""
	}
	return "row"
}
`}, nil)
	wantClean(t, p)
	wantText(t, facet(files),
		"// BehaviorRow keeps its comment.\nfunc BehaviorRow(g *game.Game, x int) (string, bool) {",
		"st := game.S1MapStacks(game.S1CurrentMap(g))[x] // a field",
		"game.S1MapAt(game.S1CurrentMap(g), x, st.Qty)", "game.S1Limits(g)[1]", "game.S1Free(g, n)", "game.S1Sum(g, 1, 2)", "game.S1Slack", "game.S1Table()[1]",
		"game.S1CircuitOn(game.S1PowerStateC(game.S1Power(g)))", "game.S1Power(g).Ready", "rowAt(game.S1CurrentMap(g), x)", "func rowAt(m *game.S1MapState, x int) string")
	wantText(t, files["internal/application/game/s1_port_game_gen.go"].text,
		"func S1Power(v *Game) *powerState { return &v.power }", "func S1Names(v *Game) map[int]string { return v.names }",
		"func S1Sum(v *Game, a0 ...int) int { return v.sum(a0...) }")
}

func TestMethodValueBecomesClosure(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor("", "Game.BehaviorEach"), map[string]string{reader: `package game

func each(f func(int) int, h func(int, int) (int, bool)) {}

func (g *Game) BehaviorEach() { each(g.twice, g.at); each(g.free, nil) }

func (g *Game) twice(x int) int { return 2 * x }
`}, nil)
	wantClean(t, p)
	wantText(t, facet(files), "func(a0 int) int { return twice(g, a0) }", "func(a0 int) int { return game.S1Free(g, a0) }")
}

func TestNamesThatCollide(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{reader: `package game

func (g *Game) BehaviorA() int {
	row := g.row()
	row += g.row() + g.count() + row2()
	return row
}

func (g *Game) row() int       { return 1 }
func (g *Game) count() int     { return g.mapState.tally() }
func (m *mapState) tally() int { return 2 }
func row2() int                { return tally() }
func tally() int               { return 3 }
`}, nil)
	wantClean(t, p)
	wantText(t, facet(files), "row := rowOf(g)", "func rowOf(g *game.Game) int", "func mapTally(m *game.", "func tally() int")
}

func TestHooksGo(t *testing.T) {
	t.Parallel()
	hooks := `
func (g *Game) observeRow(x int)           {}
func (g *Game) captureRow(x int) func()    { return nil }
func (g *Game) observedRate() int          { return 1 }
`
	p, files := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{
		"internal/application/game/writes.go": "package game\n" + hooks,
		reader: `package game

func (g *Game) BehaviorA(x int) int {
	// the journal hears of it
	g.observeRow(x)
	defer g.captureRow(x)()
	done := g.captureRow(1)
	if done != nil {
		defer done()
	}
	go func() { g.observeRow(2); print(x) }()
	return x
}
`}, nil)
	wantClean(t, p)
	wantText(t, facet(files), "{ print(x) }")
	wantNone(t, facet(files), "observe", "capture", "done", "journal")
	if len(p.hooks) != 4 {
		t.Errorf("hooks listed: %+v", p.hooks)
	}
	// observedRate is a reader, not a hook: losing it must be listed.
	p, _ = runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{
		"internal/application/game/writes.go": "package game\n" + hooks,
		reader:                                "package game\n\nfunc (g *Game) BehaviorA() int { return g.observedRate() }\n"}, nil)
	wantIssue(t, p, missing, "Game.observedRate")
}

func TestDifferencesAreListedNotGuessed(t *testing.T) {
	t.Parallel()
	changed := strings.NewReplacer(
		"names  map[int]string", "names  map[int]int",
		"func (g *Game) free(x int) int          { return x - slack }", "func (g *Game) free(x, y int) int { return x }",
		"f.g.free(x)", "f.g.free(x, 0)",
		"m.stacks[x].Qty", "int(m.stacks[x].Qty)",
		"const slack = 3", "const slack = 4",
		"func leftFound(x int) bool              { return x > 0 }", "",
	).Replace(coreGame)
	p, files := runFixture(t, tableFor(`"objects": {"Game.sum": {"note": "counts the hidden ones too"}},`, "Game.BehaviorA"), map[string]string{reader: `package game

func (g *Game) BehaviorA(x int) bool {
	_ = g.names[x]
	_ = g.free(x) + slack
	_ = g.sum(1)
	_ = g.stacks[x].Qty
	return leftFound(x)
}
`}, map[string]string{gameFile: changed, itemFile: strings.Replace(coreItem, "Qty  int", "Qty  int32", 1)})
	wantIssue(t, p, typeOther, "Game.names")
	wantIssue(t, p, typeOther, "Game.free")
	wantIssue(t, p, valueOther, "slack")
	wantIssue(t, p, meaning, "Game.sum")
	wantIssue(t, p, typeOther, "domain/item.Stack.Qty")
	wantIssue(t, p, missing, "leftFound")
	wantText(t, facet(files), "g.names /* portmod: type differs", "game.S1Sum /* portmod: meaning differs: Game.sum: counts the hidden ones too */ (g, 1)",
		"game.leftFound /* portmod: name missing: leftFound: was in game.go:")
	if _, ok := p.acc[gamePath+".Game.names"]; ok {
		t.Error("an accessor was made for a field of another type")
	}
}

func TestOnlyTheCurrentMapIsWritten(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{reader: `package game

func (g *Game) BehaviorA(m *mapState) {
	before := g.mapState
	g.mapState = m
	defer func() { g.mapState = before }()
	g.names[1] = "x"
	m.id++
	st := g.stacks[1]
	st.Qty = 2
}
`}, nil)
	wantText(t, facet(files), "game.S1SetMap(g, m)", "defer func() { game.S1SetMap(g, before) }()", `g.names[1] = "x" /* portmod: writes core state`, "st.Qty = 2")
	wantIssue(t, p, write, "g.names[1]")
	wantIssue(t, p, write, "m.id")
	if n := len(p.all()); n != 2 {
		t.Errorf("%d open points: %+v", n, p.all())
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor(`"split": {"Game.fields": "f"}, "splitConsts": "rimworld-go/internal/application/game.Facet",`, "Game.fields@FacetStock"), map[string]string{reader: `package game

type Facet uint32

const (
	FacetStock Facet = 3
	FacetPlant Facet = 4
)

var plants, moving = FacetPlant, FacetPlant

func init() { moving = FacetStock }

func (g *Game) fields(f Facet, id, mask int) int {
	// plants first
	if f == FacetPlant && mask != 0 {
		return g.onlyPlants()
	}
	if f != FacetStock || id < 0 {
		return 0
	}
	if f == plants {
		return g.onlyPlants()
	}
	if f == moving {
		id++
	}
	switch f {
	case FacetPlant:
		return g.onlyPlants()
	case FacetStock:
		if mask == 1 {
			return g.fields(f, id, 0) + g.fields(FacetStock, id, 0)
		}
		return id
	default:
		return -1
	}
}

func (g *Game) onlyPlants() int { return 9 }
`}, nil)
	wantClean(t, p)
	text := facet(files)
	wantText(t, text, "func fieldsStock(g *game.Game, f Facet, id, mask int) int { if f != FacetStock || id < 0 { return 0 } if f == moving { id++ } if mask == 1 { return fieldsStock(g, f, id, 0) + fieldsStock(g, FacetStock, id, 0) } return id }")
	wantNone(t, text, "onlyPlants", "plants first", "switch")
}

func TestConstructor(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{reader: `package game

type host struct{ g *Game }

func (h host) Free(x int) int { return h.g.free(x) }

func (g *Game) BehaviorA(x int) int {
	f := &finder{g: g, deep: true}
	return finder{g: g}.Find(x) + f.Find(x) + host{g}.Free(x)
}
`}, nil)
	wantClean(t, p)
	wantText(t, facet(files), "f := game.S1NewFinderGDeep(g, true)", "(*game.S1NewFinderG(g)).Find(x)", "host{g}.Free(x)", "func (h host) Free(x int) int { return game.S1Free(h.g, x) }")
}

func TestPackagesMoveAndNamesChange(t *testing.T) {
	t.Parallel()
	extra := `"packages": {
		"rimworld-go/internal/application/game/haul/read": {"to": "rimworld-go/api/haulread", "move": true},
		"rimworld-go/internal/domain/fact": {"to": "rimworld-go/pkg/fact"}},
		"objects": {"rimworld-go/internal/application/game/derive.LeftFound": {"to": "leftFound"}},`
	p, files := runFixture(t, tableFor(extra, "Game.BehaviorA"), map[string]string{
		"internal/domain/fact/fact.go":                "package fact\n\ntype Row struct{ ID int }\n",
		"internal/application/game/derive/derive.go":  "package derive\n\nfunc LeftFound(x int) bool { return x > 1 }\n",
		"internal/application/game/haul/read/read.go": "package read\n\nimport \"rimworld-go/internal/domain/fact\"\n\n// Row is one row.\nfunc Row(x int) fact.Row { return fact.Row{ID: x} }\n",
		reader: `package game

import (
	"rimworld-go/internal/application/game/derive"
	haulread "rimworld-go/internal/application/game/haul/read"
	"rimworld-go/internal/domain/fact"
)

func (g *Game) BehaviorA(x int) (fact.Row, bool) { return haulread.Row(x), derive.LeftFound(x) }
`}, map[string]string{"pkg/fact/fact.go": "package fact\n\ntype Row struct{ ID int }\n"})
	wantClean(t, p)
	wantText(t, facet(files), `"rimworld-go/pkg/fact"`, "haulread.Row(x), game.S1LeftFound(x)")
	wantText(t, files["s1host/api/haulread/read_gen.go"].text, "package haulread", `"rimworld-go/pkg/fact"`, "// Row is one row.")
}

func TestNumbersLeftOutNamesAndFieldsOfATakenDefinition(t *testing.T) {
	t.Parallel()
	extra := `"packages": {
		"rimworld-go/internal/application/game/haul/read": {"to": "rimworld-go/api/haulread", "move": true},
		"rimworld-go/internal/domain/fact": {"to": "rimworld-go/pkg/fact"},
		"rimworld-go/internal/domain/note": {"to": "rimworld-go/pkg/note"}},
		"renumbered": ["^domain/fact\\."],
		"leave": {"application/game/haul/read.Old": "gone", "application/game/haul/read.Gone": "gone"},`
	core := map[string]string{
		"pkg/fact/fact.go": "package fact\n\ntype Row struct{ ID int }\n\nconst Kind = 200\n",
		"pkg/note/note.go": "package note\n\nimport \"rimworld-go/pkg/fact\"\n\ntype Note fact.Row\n",
	}
	p, files := runFixture(t, tableFor(extra, "Game.BehaviorA"), map[string]string{
		"internal/domain/fact/fact.go": "package fact\n\ntype Row struct{ ID int }\n\nconst Kind = 80\n",
		"internal/domain/note/note.go": "package note\n\nimport \"rimworld-go/internal/domain/fact\"\n\ntype Note fact.Row\n",
		"internal/application/game/haul/read/read.go": `package read

import (
	"rimworld-go/internal/domain/fact"
	"rimworld-go/internal/domain/note"
)

func Old() int { return Gone }

const (
	Gone = 1
	Kept = 2
)

func ID(n note.Note) int { return n.ID + fact.Kind + Kept }
`,
		reader: `package game

import (
	haulread "rimworld-go/internal/application/game/haul/read"
	"rimworld-go/internal/domain/note"
)

func (g *Game) BehaviorA(n note.Note) int { return haulread.ID(n) }
`}, core)
	wantClean(t, p)
	text := files["s1host/api/haulread/read_gen.go"].text
	wantText(t, text, "n.ID + fact.Kind + Kept", "Kept = 2")
	wantNone(t, text, "Old", "Gone")
}

func TestPartOfAPackageMovesAndCallsAreRewritten(t *testing.T) {
	t.Parallel()
	extra := `"packages": {"rimworld-go/internal/domain/item": {"to": "rimworld-go/api/hostitem", "move": true, "files": ["^extra"]}},
		"objects": {"rimworld-go/internal/domain/item.Stack.Full": {"call": "{rimworld-go/internal/domain/item}.IsFull($r.Qty, $1)"}},`
	p, files := runFixture(t, tableFor(extra, "Game.BehaviorA"), map[string]string{
		"internal/domain/item/extra.go": "package item\n\n// Pair is ours.\ntype Pair struct{ A, B Stack }\n\nfunc Two(s Stack) Pair { return Pair{s, s} }\n",
		"internal/domain/item/full.go":  "package item\n\nfunc (s Stack) Full(n int) bool { return s.Qty >= n }\n",
		reader: `package game

import "rimworld-go/internal/domain/item"

type holder struct{ *Game }

func (h *holder) free() int { return h.free2(1) + h.power2.c.n() }

func (g *Game) free2(x int) int { return g.free(x) }

func (c circuit) n() int { return 1 }

func (g *Game) BehaviorA(x int) (item.Pair, bool) {
	h := holder{g}
	each := (*holder).free
	return item.Two(g.stacks[x]), g.stacks[x].Full(each(&h) + 1)
}
`}, map[string]string{
		"internal/domain/item/full.go": "package item\n\nfunc IsFull(q, n int) bool { return q >= n }\n",
		gameFile:                       coreGame + "\nfunc (c circuit) n() int { return 1 }\n",
	})
	wantClean(t, p)
	wantText(t, facet(files), `"rimworld-go/api/hostitem"`, "(hostitem.Pair, bool)", "hostitem.Two(", "item.IsFull(game.S1MapStacks(game.S1CurrentMap(g))[x].Qty, each(&h)+1)",
		"free2(h.Game, 1)", "each := (*holder).free")
	wantText(t, files["s1host/api/hostitem/extra_gen.go"].text, "type Pair struct{ A, B item.Stack }")
}

func TestCompareFindsWhatOnlyLooksTheSame(t *testing.T) {
	t.Parallel()
	oldGame := strings.Replace(coreGame, "{ return x - slack }", "{ g.observeRow(x); return x - slack }", 1) + "\nfunc (g *Game) observeRow(x int) {}\n"
	newGame := strings.NewReplacer("return x > 0", "return x >= 0", "deep bool", "deep bool\n\twide bool").Replace(coreGame) +
		"\nfunc (g *Game) checks(v int) bool { /* renamed */ return leftFound(v) }\n"
	p, _ := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{
		gameFile: oldGame + "\nfunc (g *Game) checks(x int) bool { return leftFound(x) }\n",
		reader:   "package game\n\nfunc (g *Game) BehaviorA(x int) bool { var f finder; _ = f; return g.checks(g.free(x)) || leftFound(x) }\n",
	}, map[string]string{gameFile: newGame})
	got := map[string]comparison{}
	for _, c := range p.compare() {
		got[c.Key] = c
	}
	if c := got["leftFound"]; !c.Direct {
		t.Errorf("leftFound: %+v", c)
	}
	if c := got["Game.checks"]; c.Direct || !c.Below {
		t.Errorf("Game.checks: %+v", c)
	}
	if c := got["Game.free"]; c.Direct || c.Below {
		t.Errorf("Game.free differs only by a hook: %+v", c)
	}
	if c := got["finder"]; !c.Direct || c.Detail != "+wide bool" {
		t.Errorf("finder: %+v", c)
	}
}

func TestRepeatableAndHandWorkStays(t *testing.T) {
	t.Parallel()
	table := tableFor("", "Game.BehaviorA", "Game.BehaviorB")
	old := map[string]string{reader: `package game

func (g *Game) BehaviorA(x int) int { return g.free(x) + g.BehaviorB(x) }
func (g *Game) BehaviorB(x int) int { return g.sum(x, len(g.names)) }
`}
	p, first := runFixture(t, table, old, nil)
	_, second := runFixture(t, table, old, nil)
	for f := range first {
		if first[f].text != second[f].text {
			t.Errorf("%s differs between two runs", f)
		}
	}
	if len(p.acc) != 3 {
		t.Errorf("accessors: %v", sortedKeys(p.acc))
	}

	dir := t.TempDir()
	hand := filepath.Join(dir, "s1host/api/facet")
	if err := os.MkdirAll(hand, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hand, "b.go"), []byte("package facet\n\nimport \"rimworld-go/internal/application/game\"\n\nfunc BehaviorB(g *game.Game, x int) int { return x }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.readHand(dir); err != nil {
		t.Fatal(err)
	}
	p.acc = map[string]*accessor{}
	files, err := p.generate()
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, facet(files), "+ BehaviorB(g, x)")
	wantNone(t, facet(files), "func BehaviorB")
	if len(p.acc) != 1 {
		t.Errorf("accessors for hand-written code: %v", sortedKeys(p.acc))
	}
}

func TestSetAsideLeavesTheTreeAsItWas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	game := filepath.Join(dir, "internal/application/game")
	for _, d := range []string{game, filepath.Join(dir, "s1host/api")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gen, own := filepath.Join(game, "s1_port_game_gen.go"), filepath.Join(game, "game.go")
	for f, s := range map[string]string{gen: header + "\npackage game\n", own: "package game\n"} {
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := setAside(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gen); err == nil {
		t.Error("the generated file is still seen")
	}
	if _, err := os.Stat(own); err != nil {
		t.Error(err)
	}
	if err := a.restore(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(gen); err != nil || !strings.HasPrefix(string(b), header) {
		t.Errorf("not restored: %v", err)
	}
}

const ruleFile = "internal/domain/rule/rule.go"

func TestBringMovesOursOutOfAnyPackage(t *testing.T) {
	t.Parallel()
	core := "package rule\n\ntype Book struct{ rows []int }\n\nfunc (b *Book) Len() int { return len(b.rows) }\n"
	p, files := runFixture(t, tableFor(`"below": "rimworld-go/api/view", "bring": ["^domain/rule\\.Book\\.First$", "^Game\\.ours$"], `, "Game.BehaviorA"), map[string]string{
		ruleFile:                             core + "\nfunc (b *Book) First() int { return b.rows[0] + b.Len() }\n",
		"internal/application/game/other.go": "package game\n\nfunc (g *Game) ours() int { return 1 }\nfunc (g *Game) theirs() int { return 2 }\n",
		reader:                               "package game\n\nimport \"rimworld-go/internal/domain/rule\"\n\nfunc (g *Game) BehaviorA(b *rule.Book) int { return b.First() + g.ours() + g.theirs() }\n",
	}, map[string]string{ruleFile: core})
	wantText(t, facet(files), "view.BookFirst(b) + ours(g) + g.theirs /* portmod: name missing")
	wantText(t, files["s1host/api/view/one_gen.go"].text, "func BookFirst(b *rule.Book) int { return rule.S1BookRows(b)[0] + b.Len() }")
	wantText(t, files["internal/domain/rule/s1_port_gen.go"].text, "func S1BookRows(v *Book) []int { return v.rows }")
	if n := len(p.all()); n != 1 {
		t.Fatalf("%d open points: %+v", n, p.all())
	}
}

func TestAnotherBodyNeedsAVerdict(t *testing.T) {
	t.Parallel()
	old := map[string]string{reader: "package game\n\nfunc (g *Game) BehaviorA(x int) bool { return leftFound(g.free(x)) }\n"}
	now := map[string]string{gameFile: strings.Replace(coreGame, "return x > 0", "return x >= 0", 1)}
	p, _ := runFixture(t, tableFor(`"judged": {"Game.free": "same"}, `, "Game.BehaviorA"), old, now)
	wantIssue(t, p, unjudged, "leftFound")
	p, _ = runFixture(t, tableFor(`"judged": {"leftFound": "core: zero counts"}, `, "Game.BehaviorA"), old, now)
	wantClean(t, p)
}

func TestTemplatesForFieldsAndAccessors(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor(`"objects": {"Game.gone": {"call": "false"}, "mapState.old": {"call": "{@mapState.at}($r, $1, 0)"}}, `, "Game.BehaviorA"), map[string]string{
		gameFile: strings.Replace(coreGame, "limits [3]int", "limits [3]int\n\tgone bool", 1) + "\nfunc (m *mapState) old(x int) (int, bool) { return m.at(x, 0) }\n",
		reader:   "package game\n\nfunc (g *Game) BehaviorA(x int) (int, bool) {\n\tif g.gone {\n\t\treturn 0, false\n\t}\n\treturn g.mapState.old(x)\n}\n",
	}, nil)
	wantClean(t, p)
	wantText(t, facet(files), "if false {", "return game.S1MapAt(game.S1CurrentMap(g), x, 0)")
}

func TestCleanOnlyLeavesOutWhatIsOpenAndItsUsers(t *testing.T) {
	t.Parallel()
	c, err := parseTable([]byte(tableFor("", "Game.BehaviorA", "Game.BehaviorB")))
	if err != nil {
		t.Fatal(err)
	}
	a := baseTree()
	a[gameFile] = strings.Replace(coreGame, "limits [3]int", "limits [3]int\n\tgone bool", 1)
	a[reader] = "package game\n\nfunc (g *Game) BehaviorA() bool { return g.behaviorOpen() }\nfunc (g *Game) behaviorOpen() bool { return g.gone }\nfunc (g *Game) BehaviorB() int { return g.free(1) }\n"
	p := newPort(c, writeTree(t, a), writeTree(t, baseTree()))
	if err := p.plan(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files, err := p.generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.checkFiles(dir, files); err != nil {
		t.Fatal(err)
	}
	if files, err = p.cleanOnly(dir); err != nil {
		t.Fatal(err)
	}
	wantText(t, facet(files), "func BehaviorB(")
	wantNone(t, facet(files), "BehaviorA", "behaviorOpen", "portmod: ")
}

func TestGameIsFoundOnTheWay(t *testing.T) {
	t.Parallel()
	old := strings.Replace(coreGame, "type mapState struct {", "type mapState struct {\n\t*mapRoof", 1) + "\ntype mapRoof struct{ n int }\n\nfunc (m *mapRoof) roofAt(x int) int { return m.n + x }\n"
	now := coreGame + "\nfunc (g *Game) roofAt(x int) int { return x }\n"
	p, files := runFixture(t, tableFor(`"objects": {"mapRoof.roofAt": {"call": "{@Game.roofAt}($g, $1)"}}, `, "Game.BehaviorA", "row"), map[string]string{
		gameFile: old,
		reader:   "package game\n\ntype row struct{ *Game }\n\nfunc (r row) at(x int) int { return r.roofAt(x) }\n\nfunc (g *Game) BehaviorA(m *mapState, x int) int { return row{g}.at(x) + g.roofAt(x) + m.roofAt(x) }\n",
	}, map[string]string{gameFile: now})
	wantText(t, facet(files), "return game.S1RoofAt(r.Game, x)", "game.S1RoofAt(g, x)")
	wantIssue(t, p, unsupport, "m")
}

func TestVariantDropsLocalsNobodyReads(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor(`"split": {"Game.fields": "f"}, "splitConsts": "rimworld-go/internal/domain/item.Kind", `, "Game.fields@Wood"), map[string]string{
		reader: `package game

import "rimworld-go/internal/domain/item"

func (g *Game) fields(f item.Kind, x int) int {
	wide := int64(x)
	twice := func() int64 { return 2 * wide }
	kept := g.free(x)
	if f != item.Wood {
		return int(twice()) + kept
	}
	return x
}
`,
	}, nil)
	wantNone(t, facet(files), "wide", "twice")
	wantText(t, facet(files), "kept := game.S1Free(g, x)") // a call may do something: a person decides
	wantIssue(t, p, compiler, "declared and not used: kept")
}

func TestStayAndWhatWaitsForIt(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor(`"stay": ["^behaviorB$"], `, "Game.BehaviorA", "Game.BehaviorC"), map[string]string{
		reader: "package game\n\nfunc (g *Game) BehaviorA() int { return behaviorB() }\nfunc behaviorB() int { return 1 }\nfunc (g *Game) BehaviorC() int {\n\treturn g.BehaviorA()\n}\n",
	}, nil)
	wantNone(t, facet(files), "func behaviorB")
	wantIssue(t, p, missing, "behaviorB")
	if h := p.held(p.sorted()); len(h) != 1 || h[0].d.name != "BehaviorA" || h[0].lines != 3 {
		t.Errorf("held back: %+v", h)
	}
}

func TestVariantsKeepTheirOrder(t *testing.T) {
	t.Parallel()
	table := tableFor(`"split": {"Game.fields": "f"}, "splitConsts": "rimworld-go/internal/domain/item.Kind", `, "Game.fields@Wood", "Game.fields@KindSteel", "Game.fields@KindBeer")
	kinds := coreItem + "\nconst (\n\tKindSteel Kind = 5\n\tKindBeer  Kind = 6\n)\n"
	src := map[string]string{itemFile: kinds, reader: "package game\n\nimport \"rimworld-go/internal/domain/item\"\n\nfunc (g *Game) fields(f item.Kind, x int) int {\n\tif f == item.Wood {\n\t\treturn 1\n\t}\n\treturn x\n}\n"}
	_, first := runFixture(t, table, src, map[string]string{itemFile: kinds})
	for range 8 {
		if _, again := runFixture(t, table, src, map[string]string{itemFile: kinds}); facet(again) != facet(first) {
			t.Fatal("the order of the variants changes between runs")
		}
	}
}

func TestGenericTypesGetNoAccessor(t *testing.T) {
	t.Parallel()
	core := coreGame + "\ntype entry[T any] struct{ v T }\n\nfunc (e entry[T]) get() T { return e.v }\n"
	p, _ := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{
		gameFile: core,
		reader:   "package game\n\nfunc (g *Game) BehaviorA(x int) int { e := entry[int]{v: x}; return e.v + e.get() }\n",
	}, map[string]string{gameFile: core})
	for _, i := range p.all() {
		if i.Kind != unsupport && i.Kind != compiler {
			t.Errorf("open point %+v", i)
		}
	}
	if len(p.all()) == 0 {
		t.Error("a generic type passes")
	}
}

func TestUnknownFamilyAndRuledMethodsLeaveNoTrace(t *testing.T) {
	t.Parallel()
	p, files := runFixture(t, tableFor(`"unknown": {"famSafe": "later"}, "stay": ["^safe$"],
		"objects": {"Game.twice": {"call": "{@Game.free}($r, $1)"}}, `, "Game.BehaviorA", "Game.twice"), map[string]string{
		reader: `package game

const famSafe, famArea = 1, 2

func each(f func(int) int) int { return f(1) }

func (g *Game) twice(x int) int { return 2 * x }
func safe() int                 { return 1 }

func (g *Game) BehaviorA(mask int) (out int) {
	if mask&famSafe != 0 {
		out = safe()
	}
	if mask&famArea != 0 {
		out += each(g.twice)
	}
	return out
}
`,
	}, nil)
	wantClean(t, p)
	wantNone(t, facet(files), "safe()", "twice")
	wantText(t, facet(files), "mask&famArea != 0", "each(func(a0 int) int { return game.S1Free(g, a0) })")
}

func TestWhatHandWorkReplacedStaysBehind(t *testing.T) {
	t.Parallel()
	p, _ := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{reader: `package game

func (g *Game) BehaviorA() int { return behaviorB() }
func behaviorB() int           { return behaviorC() + behaviorD() }
func behaviorC() int           { return 1 }
func behaviorD() int           { return 2 }
`}, nil)
	dir := t.TempDir()
	hand := filepath.Join(dir, "s1host/api/facet")
	if err := os.MkdirAll(hand, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hand, "b.go"), []byte("package facet\n\nfunc behaviorB() int { return behaviorD() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.readHand(dir); err != nil {
		t.Fatal(err)
	}
	if err := p.close(); err != nil {
		t.Fatal(err)
	}
	files, err := p.generate()
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, facet(files), "func BehaviorA", "func behaviorD")
	wantNone(t, facet(files), "func behaviorB", "behaviorC")
}

func TestHandWrittenConstructorNeedsKeepAccessor(t *testing.T) {
	t.Parallel()
	p, _ := runFixture(t, tableFor("", "Game.BehaviorA"), map[string]string{reader: `package game

func (g *Game) BehaviorA() int { return 1 }
`}, nil)
	dir := t.TempDir()
	hand := filepath.Join(dir, "s1host/api/internal/facts")
	if err := os.MkdirAll(hand, 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package facts\n\nimport \"rimworld-go/internal/application/game\"\n\nfunc use(g *game.Game) int { return game.S1NewFinderG(g).Find(1) }\n"
	if err := os.WriteFile(filepath.Join(hand, "use.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.readHand(dir); err != nil {
		t.Fatal(err)
	}
	if err := p.close(); err != nil {
		t.Fatal(err)
	}
	files, err := p.generate()
	if err != nil {
		t.Fatal(err)
	}
	other := files["internal/application/game/s1_port_other_gen.go"]
	if other == nil {
		t.Fatal("s1_port_other_gen.go was not generated")
	}
	wantText(t, other.text, "func S1NewFinderG(a0 *Game) *finder { return &finder{g: a0} }")
}
