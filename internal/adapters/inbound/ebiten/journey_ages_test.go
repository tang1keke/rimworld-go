// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"fmt"
	"strings"
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/ports"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/pawngen"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/randx"
)

// agesJourney is a colony whose first colonist slept 300 years in stasis.
func agesJourney(t *testing.T) *journey {
	t.Helper()
	d, ok := scenario.Builtin("ember_clan") // its colonists stand on the map at once
	if !ok {
		t.Fatal("no built-in scenario ember_clan")
	}
	s := &game.Setup{
		Scenario: d, Storyteller: "steady", Preset: difficulty.Seasoned, Difficulty: difficulty.Of(difficulty.Seasoned),
		Site: site.Site{Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate,
			Stones: []geology.Stone{geology.Granite}},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(7)),
		MapSize:  60, Season: game.SeasonSpring, Seed: 4242,
	}
	s.Colonists = game.NewCandidatePool(s.Seed, s.Scenario.Apply()).Selected()
	s.Colonists[0].StasisDays = 300 * pawngen.DaysPerYear
	b := game.NewColonyBuilder(game.Config{Setup: s})
	for range 400 {
		if _, _, done := b.Step(1); done {
			j := newJourney(t, jGame(b.Game()))
			if j.a.uiSt().ModalOpen() {
				j.key("Escape", 0) // the scenario's letter
			}
			return j
		}
	}
	t.Fatal("the colony builder never finished")
	return nil
}

// drawnLines is every text one frame of the real Draw puts on the screen.
func drawnLines(t *testing.T, j *journey) []string {
	t.Helper()
	var out []string
	for _, e := range thingTraceDraw(t, func() { j.draw(1) }) {
		if e.Kind == "text" {
			out = append(out, e.Text)
		}
	}
	return out
}

// TestJourneyColonistTwoAges: click a colonist who slept in stasis, and both
// ages are on the screen: on the docked card, and with the card switched off
// in the pane's subtitle and, opened with the mouse, the Bio tab; the same in
// Korean, picked in Options. Not parallel: the draw trace is process-wide.
func TestJourneyColonistTwoAges(t *testing.T) {
	j := agesJourney(t)
	var p game.PawnView
	for _, v := range j.g.Snapshot() {
		if v.ChronoYears > v.AgeYears {
			p = v
		}
	}
	if p.ID == 0 || p.ChronoYears != p.AgeYears+300 {
		t.Fatalf("no colonist with two ages: %+v", p)
	}
	both := fmt.Sprintf("%d (%d)", p.AgeYears, p.ChronoYears)
	shows := func(where, want string) {
		t.Helper()
		lines := drawnLines(t, j)
		for _, l := range lines {
			if strings.Contains(l, want) {
				return
			}
		}
		t.Errorf("no %s with %q on the screen: %q", where, want, lines)
	}
	check := func(card, subtitle, bio string) {
		t.Helper()
		dossierOn(j, true)
		careSelect(j, uint64(p.ID))
		shows("card line", card)
		dossierOff(j)
		careSelect(j, uint64(p.ID))
		shows("pane subtitle", subtitle)
		if j.a.insp.PaneOpenTab() != "inspector.bio" && !j.clickID("inspector.bio") {
			t.Fatal("the Bio tab is disabled")
		}
		shows("Bio tab", bio)
		j.clickID("inspector.bio") // shut again
	}
	check("age "+both+" and ", "Age "+both, ", age "+both+",")

	j.key("Escape", 0)
	j.update(1)
	optOpen(j, "general")
	if !j.clickID("options.language") || j.a.settings.General.Language != "ko-KR" {
		t.Fatalf("the language is %q", j.a.settings.General.Language)
	}
	for i := 0; i < 3 && j.a.nav.screen() != ports.ScreenColony; i++ {
		j.key("Escape", 0)
		j.update(1)
	}
	check(both+"세 ", both+"세", ", "+both+"세,")
}
