// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"fmt"
	"slices"
	"strings"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/storyteller"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/randx"
)

// Start chooses a scenario, storyteller, roster size, and arrival mode for a
// new colony. Zero values pick the defaults of the first built-in scenario.
type Start struct {
	// Scenario is a built-in scenario key ("broken_hull", "ember_clan",
	// "gilded_expedition", "bare_hands"); default "broken_hull".
	Scenario string
	// Colonists overrides the scenario's starting pawn count; zero uses its
	// default or Config.StartNames' length when founder names are supplied.
	Colonists int
	// Storyteller is the storyteller key; default "steady".
	Storyteller string
	// MapSize is the map side in tiles; default Config.Width.
	MapSize int
	// StartAtDayZero anchors the clock to day 0 morning after map setup.
	StartAtDayZero bool
	// SpawnStanding lands founders standing instead of in drop pods.
	SpawnStanding bool
}

func setupOf(seed uint64, side int, s Start) (*game.Setup, error) {
	key := s.Scenario
	if key == "" {
		key = "broken_hull"
	}
	def, ok := scenario.Builtin(key)
	if !ok {
		return nil, fmt.Errorf("unknown scenario %q", key)
	}
	if s.SpawnStanding {
		def.Arrival = scenario.Standing
	}
	if s.Colonists != 0 {
		if s.Colonists < scenario.MinPeople || s.Colonists > scenario.MaxPeople {
			return nil, fmt.Errorf("starting colonists must be between %d and %d", scenario.MinPeople, scenario.MaxPeople)
		}
		def.People = s.Colonists
		if def.ChooseFrom < s.Colonists {
			def.ChooseFrom = s.Colonists
		}
		if def.ChooseFrom > s.Colonists+scenario.MaxExtraPool {
			def.ChooseFrom = s.Colonists + scenario.MaxExtraPool
		}
	}
	def.Parts = slices.Clone(def.Parts)
	teller := s.Storyteller
	if teller == "" {
		teller = "steady"
	}
	if _, ok := storyteller.ByKey(teller); !ok {
		return nil, fmt.Errorf("unknown storyteller %q", teller)
	}
	if s.MapSize != 0 {
		side = s.MapSize
	}
	out := &game.Setup{
		Scenario:    def,
		Storyteller: teller,
		Preset:      difficulty.Settled,
		Difficulty:  difficulty.Of(difficulty.Settled),
		Site: site.Site{
			Biome:   biome.TemperateForest,
			Climate: biome.DefOf(biome.TemperateForest).Climate,
			Stones:  []geology.Stone{geology.Granite, geology.Marble},
		},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(seed)),
		MapSize:  side,
		Season:   game.SeasonSpring,
		Seed:     seed,
	}
	out.Colonists = game.NewCandidatePool(seed, def.Apply()).Selected()
	return out, nil
}

func normalizeFounderNames(names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = strings.TrimSpace(name)
		if out[i] == "" {
			return nil, fmt.Errorf("founder name %d is empty", i+1)
		}
	}
	return out, nil
}

func applyFounderNames(setup *game.Setup, names []string) error {
	if len(names) == 0 {
		return nil
	}
	if setup == nil {
		return fmt.Errorf("cannot name founders without a wizard setup")
	}
	if len(names) != len(setup.Colonists) {
		return fmt.Errorf("founder names count %d does not match starting colonists %d", len(names), len(setup.Colonists))
	}
	for i, name := range names {
		if name == "" {
			return fmt.Errorf("founder name %d is empty", i+1)
		}
		setup.Colonists[i].Nick = name
	}
	return nil
}

func build(cfg game.Config) (*game.Game, error) {
	b := game.NewColonyBuilder(cfg)
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	g := b.Game()
	if g == nil {
		return nil, fmt.Errorf("colony not built")
	}
	return g, nil
}
