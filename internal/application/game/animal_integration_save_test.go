// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"os"
	"testing"

	"rimworld-go/internal/application/game/herd"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
)

func loadAnimalV22Fixture(t *testing.T, name string) *Game {
	t.Helper()
	raw, err := os.ReadFile("testdata/historical-v22-" + name + ".sav")
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(raw))
	if err != nil || info.Version != 22 {
		t.Fatalf("v22 %s fixture: version %d, error %v", name, info.Version, err)
	}
	return g
}

func TestIntegratedV22AutoSlaughterMigration(t *testing.T) {
	g := loadAnimalV22Fixture(t, "autoslaughter")
	want := herd.Caps{Detailed: true, Males: 2, Females: 3, Young: -1, Total: 8, YoungMales: 1, YoungFemales: 2, AllowPregnant: true, AllowBonded: true}
	if got := g.wl.Herd.Caps["goat"]; got != want {
		t.Fatalf("detailed caps: %+v, want %+v", got, want)
	}
	legacy := herd.Caps{Males: 1, Females: 3, Young: 0, Total: -1, YoungMales: -1, YoungFemales: -1}
	if got := g.wl.Herd.Caps["cow"]; got != legacy {
		t.Fatalf("legacy caps: %+v, want %+v", got, legacy)
	}
	h, info := saveLoadInfo(t, g)
	if info.Version != 24 || h.StateHash() != g.StateHash() {
		t.Fatalf("v24 round trip: version %d, hash %x vs %x", info.Version, h.StateHash(), g.StateHash())
	}
}

func TestIntegratedV22FeedingMigration(t *testing.T) {
	g := loadAnimalV22Fixture(t, "feeding")
	want := herd.Caps{Males: 2, Females: 3, Young: 1, Total: -1, YoungMales: -1, YoungFemales: -1}
	if got := g.wl.Herd.Caps["goat"]; got != want {
		t.Fatalf("feeding branch caps: %+v, want %+v", got, want)
	}
	found := false
	for _, id := range g.animalIDs {
		a := animalOf(g, id)
		if a.Name != "V22 delayed kid" {
			continue
		}
		found = true
		v := viewOf(g, id)
		if a.GrowthDelay != 4*clock.TicksPerDay || v.Adult || v.CullCategory != 4 {
			t.Fatalf("delayed female classified incorrectly: delay %d, view %+v", a.GrowthDelay, v)
		}
	}
	if !found {
		t.Fatal("delayed animal missing")
	}
	_, st := alCarcass(t, g, animal.Cow, 13, 10)
	if st.Yield != 500 || animal.StackNutrition(st) != 62400 {
		t.Fatalf("legacy carcass changed: %+v", st)
	}
	h, info := saveLoadInfo(t, g)
	if info.Version != 24 || h.StateHash() != g.StateHash() {
		t.Fatalf("v24 round trip: version %d, hash %x vs %x", info.Version, h.StateHash(), g.StateHash())
	}
}

func TestIntegratedDevelopmentDrivesDailyCullCategory(t *testing.T) {
	g := feedField(30, 20)
	adult := animal.LifeOf(animal.Goat).AdultDays
	advance(g, uint64(adult+2)*clock.TicksPerDay)
	id := spawnSexed(t, g, "goat", 12, 10, true, true, "Delayed")
	setAnimal(g, id, func(a *animal.State) {
		a.Born = animal.BornAt(uint64(g.Tick()), uint64(adult)*clock.TicksPerDay)
		a.GrowthDelay = 4 * clock.TicksPerDay
		a.Food, a.Rest = animal.Full, animal.Full
	})
	applyNow(g, command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: -1, X: -1, Y: 0, X2: -1, Y2: -1})
	if v := viewOf(g, id); v.Adult || v.CullCategory != 4 {
		t.Fatalf("delayed animal: %+v", v)
	}
	if got := g.herdOf().Auto.Check(); got != 0 || animalOf(g, id).Designated {
		t.Fatal("adult-only policy marked a delayed juvenile")
	}
	advance(g, uint64(g.Tick())+clock.TicksPerDay)
	if v := viewOf(g, id); !v.Adult || v.CullCategory != 2 {
		t.Fatalf("mature animal: %+v", v)
	}
	if got := g.herdOf().Auto.Check(); got != 1 || !animalOf(g, id).Designated {
		t.Fatal("adult cap did not mark mature animal")
	}
	if got := g.herdOf().Auto.Check(); got != 0 {
		t.Fatal("repeated check marked another animal")
	}
}

func TestIntegratedV22CapsMigrateOnEveryMap(t *testing.T) {
	g, _, _, _, _, _ := twoMaps(t)
	for _, m := range g.maps {
		g.mapState = m
		applyNow(g, command.Command{Kind: command.SetAutoSlaughter, Map: m.id, MapSet: true, Name: "cow", X: 2, Y: 3, X2: 1})
		applyNow(g, command.Command{Kind: command.SetAutoSlaughter, Map: m.id, MapSet: true, Name: "goat", Mode: 1, Count: 6, X: 2, Y: 3, X2: 1, Y2: 2, Enabled: true})
	}
	for _, m := range g.maps {
		if len(m.wl.Herd.Caps) != 2 {
			t.Fatalf("map %d test setup did not apply both policies", m.id)
		}
	}
	g.mapState = g.view
	info, state := animalSaveState(t, g)
	info.Version = 22
	h, err := loadAnimalStateFile(t, info, state)
	if err != nil {
		t.Fatal(err)
	}
	legacy := herd.Caps{Males: 2, Females: 3, Young: 1, Total: -1, YoungMales: -1, YoungFemales: -1}
	detailed := herd.Caps{Males: 2, Females: 3, Young: -1, Detailed: true, Total: 6, YoungMales: 1, YoungFemales: 2, AllowPregnant: true}
	for _, m := range h.maps {
		if m.wl.Herd.Caps["cow"] != legacy || m.wl.Herd.Caps["goat"] != detailed {
			t.Fatalf("map %d migrated caps incorrectly: %+v", m.id, m.wl.Herd.Caps)
		}
	}
	reloaded := saveLoad(t, h)
	if reloaded.StateHash() != h.StateHash() {
		t.Fatal("migrated two-map state changed on v24 reload")
	}
}

// The fixture was written by the v23 writer before exact carcass nutrition.
func TestHistoricalV23CarcassMigration(t *testing.T) {
	raw, err := os.ReadFile("testdata/historical-v23-feeding.sav")
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(raw))
	if err != nil || info.Version != 23 {
		t.Fatalf("v23 load: version %d, error %v", info.Version, err)
	}
	_, st := alCarcass(t, g, animal.Cow, 13, 10)
	if st.Yield != 500 || animal.StackNutrition(st) != 62400 {
		t.Fatalf("legacy carcass changed: %+v", st)
	}
	h, info := saveLoadInfo(t, g)
	if info.Version != 24 || h.StateHash() != g.StateHash() {
		t.Fatalf("v24 round trip: version %d, hash %x vs %x", info.Version, h.StateHash(), g.StateHash())
	}
}
