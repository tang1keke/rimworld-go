// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"os"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/application/game/savefmt"
	"rimworld-go/internal/application/game/setupview"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/sim/statehash"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/planet"
)

// Save format v2 (NG-1 §5.8): v1 saves still load, a Setup colony's
// setup, factions, storyteller, adaptation and climate survive a save, and
// the header describes the colony.

const ng1V2Fixture = "testdata/ng1_v2.sav"

// saveLoadInfo saves g and loads it back.
func saveLoadInfo(t *testing.T, g *Game) (*Game, SaveInfo) {
	t.Helper()
	var buf bytes.Buffer
	if err := g.Save(&buf, "round-trip"); err != nil {
		t.Fatal(err)
	}
	h, info, err := Load(&buf)
	if err != nil {
		t.Fatal(err)
	}
	return h, info
}

// commitSetup is a small Broken Hull colony in commitment mode, landed and
// a few hours in.
func commitSetup(t *testing.T) *Game {
	t.Helper()
	g := buildSetup(t, setupFor(t, "broken_hull", func(s *Setup) {
		s.MapSize, s.SaveMode = 60, difficulty.Commitment
	}))
	stepUntilLanded(t, g)
	g.Step(3000)
	return g
}

func TestLoadV1MigratesBios(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/premotion_v1.sav")
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(data))
	if err != nil || info.Version != 1 {
		t.Fatalf("load v1: %v (info %+v)", err, info)
	}
	if info.Commitment || info.Storyteller != "" || info.MapSize != 0 {
		t.Fatalf("a v1 header has no v2 fields: %+v", info)
	}
	if g.hasSetup() || len(g.ng.factions) != 0 || g.Story().Commitment {
		t.Fatal("a v1 save is a legacy colony: no setup, factions or commitment")
	}
	if len(g.pawnIDs) == 0 {
		t.Fatal("fixture has no colonists")
	}
	for _, id := range g.pawnIDs {
		name, _ := g.names.Get(id)
		if got, want := g.sk.bios[id], legacyBio(id, name); !reflect.DeepEqual(got, want) {
			t.Fatalf("pawn %d bio %+v, want the legacy bio %+v", id, got, want)
		}
	}
	// Saved again it is v2 and loads to the same state.
	h, info2 := saveLoadInfo(t, g)
	if info2.Version != SaveVersion || h.StateHash() != g.StateHash() {
		t.Fatalf("v1 -> v2 re-save: version %d, same state %v", info2.Version, h.StateHash() == g.StateHash())
	}
}

func TestSaveV2RoundTripSetup(t *testing.T) {
	t.Parallel()
	g := commitSetup(t)
	h, info := saveLoadInfo(t, g)
	if info.Version != SaveVersion {
		t.Fatalf("version %d", info.Version)
	}
	if !reflect.DeepEqual(h.exportSetupState(), g.exportSetupState()) {
		t.Fatal("setup state (setup, factions, story, plan, adaptation, climate, pods) changed in the round trip")
	}
	if h.climate != g.climate || !slices.Equal(h.grid.BlockedBits(), g.grid.BlockedBits()) {
		t.Fatal("climate or blocked tiles changed in the round trip")
	}
	if !reflect.DeepEqual(h.Story(), g.Story()) || !reflect.DeepEqual(h.Factions(), g.Factions()) {
		t.Fatal("story or faction read models changed")
	}
	// v2 bookkeeping the state hash leaves out: learning, need and research
	// fractions, passion work, drip counters, the postponed-work sweep.
	if !reflect.DeepEqual(h.exportSkillLive(), g.exportSkillLive()) || g.exportSkillLive() == nil {
		t.Fatal("skill state beyond the bios was not saved")
	}
	if !reflect.DeepEqual(h.stains.dripN, g.stains.dripN) || h.postponed.SweepAt != g.postponed.SweepAt {
		t.Fatal("drip counters or the postponed sweep were not saved")
	}
	// The loaded game continues exactly as the original.
	for i := 0; i < 8; i++ {
		if a, b := g.StateHash(), h.StateHash(); a != b {
			t.Fatalf("step %d: state hash %#x (continued) vs %#x (loaded)", i, a, b)
		}
		g.Step(250)
		h.Step(250)
	}
	sameState(t, "after 2000 ticks", g, h)
}

func TestWorldRegeneratedOnLoadMatches(t *testing.T) {
	t.Parallel()
	params := planet.Params{SeedText: "save-v2", Coverage: 30, Rain: 2, Temp: 2, Pop: 1, Factions: faction.DefaultSlots()}
	p := planet.Build(params)
	tile := p.RandomLanding(0)
	if tile < 0 {
		t.Fatal("no landing tile")
	}
	g := buildSetup(t, setupFor(t, "broken_hull", func(s *Setup) {
		s.MapSize, s.World, s.Tile, s.Site = 60, params, tile, p.Site(tile)
		s.Factions = p.Factions
	}))
	h, _ := saveLoadInfo(t, g)
	got := h.ng.setup
	if !reflect.DeepEqual(got.World, params) || got.Tile != tile {
		t.Fatalf("world params %+v tile %d, want %+v tile %d", got.World, got.Tile, params, tile)
	}
	q := planet.Build(got.World)
	if statehash.Of(*q) != statehash.Of(*p) {
		t.Fatal("the planet regenerated from the saved params differs")
	}
	if !reflect.DeepEqual(q.Site(got.Tile), got.Site) {
		t.Fatalf("regenerated site %+v, saved %+v", q.Site(got.Tile), got.Site)
	}
}

func TestClimateNotRederivedForSetup(t *testing.T) {
	t.Parallel()
	g := buildSetup(t, setupFor(t, "broken_hull", func(s *Setup) {
		s.MapSize = 60
		s.Site.Climate.YearMean -= 70 // a colder site than the biome's default
		s.Site.Climate.Amplitude += 30
	}))
	def := biome.DefOf(g.biome).Climate
	if g.climate == def {
		t.Fatal("the test site should not have the biome's default climate")
	}
	h, _ := saveLoadInfo(t, g)
	if h.climate != g.climate {
		t.Fatalf("climate %+v after load, want the site's %+v (not the biome's %+v)", h.climate, g.climate, def)
	}
}

func TestSaveInfoFields(t *testing.T) {
	t.Parallel()
	legacy := NewColony(Config{Seed: 3, Width: 40, Height: 30})
	li := legacy.Info("old")
	if li.Version != SaveVersion || li.MapSize != 40 || li.Biome != biome.DefOf(legacy.biome).Name ||
		li.Commitment || li.Storyteller != "" || li.Difficulty != "" {
		t.Fatalf("legacy info %+v", li)
	}
	g := commitSetup(t)
	want := SaveInfo{Version: SaveVersion, Name: "c", Date: g.Date().String(), Day: int(g.Tick()) / 60000,
		Colonists: 3, Commitment: true, Storyteller: g.Story().Storyteller, Difficulty: "Seasoned",
		MapSize: 60, Biome: "Temperate forest"}
	if got := g.Info("c"); !reflect.DeepEqual(got, want) {
		t.Fatalf("info\n got %+v\nwant %+v", got, want)
	}
	var buf bytes.Buffer
	if err := g.Save(&buf, "c"); err != nil {
		t.Fatal(err)
	}
	// Save stamps only the name; reading names the colony from it (v16).
	named := want
	named.Colony, named.ColonyName, named.Base = "slot:c", "c", "c"
	if got, err := ReadSaveInfo(bytes.NewReader(buf.Bytes())); err != nil || !reflect.DeepEqual(got, named) {
		t.Fatalf("header %+v, %v", got, err)
	}
	// EncodeSaveAs writes the client's stamp into the header as given.
	stamp := savefmt.Stamp{Name: "c-autosave-2", Colony: "col-7", ColonyName: "New Hope", Base: "c", Autosave: true,
		Season: "Aprimay", Build: "v9.9.9", Content: savefmt.Content{Hash: 42, Plugins: []string{"core"}}}
	var raw, file bytes.Buffer
	if err := EncodeSaveAs(g, &raw, stamp); err != nil {
		t.Fatal(err)
	}
	if err := savefmt.Compress(&file, raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	stamped := want
	stamp.Apply(&stamped)
	if got, err := ReadSaveInfo(bytes.NewReader(file.Bytes())); err != nil || !reflect.DeepEqual(got, stamped) {
		t.Fatalf("stamped header\n got %+v, %v\nwant %+v", got, err, stamped)
	}
	if h, info, err := Load(bytes.NewReader(file.Bytes())); err != nil || !reflect.DeepEqual(info, stamped) || h.StateHash() != g.StateHash() {
		t.Fatalf("a stamped save loads with header %+v, %v", info, err)
	}
	r := buildSetup(t, setupFor(t, "broken_hull", func(s *Setup) { s.MapSize = 60 }))
	if r.Info("r").Commitment {
		t.Fatal("a reload-anytime colony is not a commitment save")
	}
}

func TestSupportedSaveVersions(t *testing.T) {
	t.Parallel()
	for v, ok := range map[int]bool{0: false, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 9: true, 10: true, 11: true, 12: true, 13: true, 14: true, 15: true, 16: true, 17: true, 18: true, 19: true, 20: true, 21: true, 22: true, 23: true, 24: true, 25: false} { // v5: PLAY-021, v6: MED-02, v7: FOOD-1, v8: TEMP-*, v9: RSCH-1, v10: STK-BN, v11: AX-0, v12: MAP-0, v13: NST, CSE, v14: GEAR-3, v15: QST-1, v16: SAV-003, v17: EAI-0, v18: PLG-063, v19: DEF 3.1, v20: extended labor masks, v21: Artistic and versioned skill-bearing save fields, v22: animal population caps, v23: carcass group, v24: MED-15
		if SupportedSaveVersion(v) != ok {
			t.Errorf("version %d supported = %v", v, !ok)
		}
	}
}

// TestNG1V2Fixture loads the checked-in v2 save of a Setup colony, so a
// future change that cannot read today's saves fails here. Regenerate it
// only for an intended format break, with RIMWORLD_UPDATE_SAVE_FIXTURE=1.
func TestNG1V2Fixture(t *testing.T) {
	if os.Getenv("RIMWORLD_UPDATE_SAVE_FIXTURE") != "" {
		var buf bytes.Buffer
		if err := commitSetup(t).Save(&buf, "ng1-v2"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ng1V2Fixture, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Parallel()
	data, err := os.ReadFile(ng1V2Fixture)
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(data))
	if err != nil || info.Version != 2 {
		t.Fatalf("load: %v (info %+v)", err, info)
	}
	if !info.Commitment || info.MapSize != 60 || info.Storyteller == "" || info.Colonists != 3 {
		t.Fatalf("fixture header %+v", info)
	}
	if !g.hasSetup() || g.ng.setup.Scenario.Name == "" || len(g.ng.factions) == 0 || !g.Story().Commitment {
		t.Fatal("fixture lost its setup")
	}
	if len(g.sk.bios) != 3 {
		t.Fatalf("fixture bios %d", len(g.sk.bios))
	}
	h, _ := saveLoadInfo(t, g)
	g.Step(600)
	h.Step(600)
	if g.StateHash() != h.StateHash() {
		t.Fatal("the fixture does not continue identically after a re-save")
	}
}

// #120: the header records the planet seed phrase, so the Load list can show it.
func TestSaveHeaderWorldSeedRoundTrips(t *testing.T) {
	t.Parallel()
	for _, phrase := range []string{"amber-hollow", "Amber hollow_1"} {
		g := buildSetup(t, setupFor(t, "broken_hull", func(s *Setup) {
			s.MapSize = 60
			s.World.SeedText = phrase
		}))
		var buf bytes.Buffer
		if err := g.Save(&buf, "seeded"); err != nil {
			t.Fatal(err)
		}
		raw := buf.Bytes()
		head, err := ReadSaveInfo(bytes.NewReader(raw))
		if err != nil || head.WorldSeed != phrase {
			t.Fatalf("header seed %q (%v), want %q", head.WorldSeed, err, phrase)
		}
		_, loaded, err := Load(bytes.NewReader(raw))
		if err != nil || loaded.WorldSeed != phrase {
			t.Fatalf("Load header seed %q (%v), want %q", loaded.WorldSeed, err, phrase)
		}
	}
}

func TestSaveHeaderWorldSeedLegacyEmpty(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 4, Width: 40, Height: 30})
	var buf bytes.Buffer
	if err := g.Save(&buf, "legacy"); err != nil {
		t.Fatal(err)
	}
	head, err := ReadSaveInfo(&buf)
	if err != nil || head.WorldSeed != "" {
		t.Fatalf("legacy header seed %q (%v), want empty", head.WorldSeed, err)
	}
}

// An older header has no WorldSeed: it reads "" and the save still loads; a
// re-save writes the setup's phrase.
func TestSaveHeaderWorldSeedOldHeaders(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"testdata/premotion_v1.sav", saveV12Fixture, ng1V2Fixture} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		head, err := ReadSaveInfo(bytes.NewReader(data))
		if err != nil || head.WorldSeed != "" {
			t.Fatalf("%s: header seed %q (%v), want empty", path, head.WorldSeed, err)
		}
		g, info, err := Load(bytes.NewReader(data))
		if err != nil || info.WorldSeed != "" {
			t.Fatalf("%s: load: %v (seed %q)", path, err, info.WorldSeed)
		}
		if path != ng1V2Fixture {
			continue
		}
		g.ng.setup.World.SeedText = "amber-hollow" // the fixture's setup has none
		_, again := saveLoadInfo(t, g)
		if again.WorldSeed != "amber-hollow" {
			t.Fatalf("re-saved header seed %q, want the setup's phrase", again.WorldSeed)
		}
	}
}

// A legacy colony has no setup to carry its factions. Save its actual
// goodwill, relations and independently copied war ledger.
func TestLegacyColonyFactionsSurviveASaveAndLoad(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 7, Width: 24, Height: 16})
	g.DevAddFactions()
	idx := slices.IndexFunc(g.ng.factions, func(f faction.Faction) bool { return f.Type.Human() })
	if idx < 0 {
		t.Fatal("no visiting human faction")
	}
	g.ng.factions[idx].Goodwill = -77
	g.ng.factions[idx].Relation = faction.Hostile
	want := setupview.CloneFactions(g.ng.factions)
	h, _ := saveLoadInfo(t, g)
	if !reflect.DeepEqual(h.ng.factions, want) {
		t.Fatalf("legacy faction diplomacy lost: got %+v, want %+v", h.ng.factions, want)
	}
	h.DevAddFactions()
	if !reflect.DeepEqual(h.ng.factions, want) || h.hasSetup() {
		t.Fatal("legacy faction roster was redrawn or promoted to wizard setup")
	}
	h.ng.factions[idx].Enemies = append(h.ng.factions[idx].Enemies, -99)
	if reflect.DeepEqual(h.ng.factions, g.ng.factions) {
		t.Fatal("loaded war graph aliases the original state")
	}
}

func TestLegacyColonyWithoutSavedFactionsGetsDefaultDraw(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 7, Width: 24, Height: 16})
	h, _ := saveLoadInfo(t, g)
	if h.hasSetup() || len(h.ng.factions) != 0 {
		t.Fatal("legacy empty faction slot was manufactured during load")
	}
	h.DevAddFactions()
	g.DevAddFactions()
	if len(h.ng.factions) == 0 || !reflect.DeepEqual(h.ng.factions, g.ng.factions) {
		t.Fatal("default faction draw changed across legacy checkpoint")
	}
}
