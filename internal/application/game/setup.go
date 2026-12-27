// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/saveutil"
	"slices"

	"rimworld-go/internal/application/game/setupview"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/research"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/storyteller"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/mapgen"
	"rimworld-go/internal/domain/world/mapgen/pipeline"
	"rimworld-go/internal/domain/world/temperature"
)

// New-game setup (NG-1 §5.1): builds a colony from the wizard's Setup in
// budgeted steps so the loading screen shows progress. Owned by SETUP.
//
// A nil Config.Setup is the legacy colony (NewColony, in one step) and
// every NG-1 hook in the package is a no-op for it, so legacy games, the
// -scenario set pieces and the golden hashes are unchanged bit for bit.

// ng1State is the live state of a colony started from a Setup. The zero
// value is a legacy colony.
type ng1State struct {
	setup *Setup // nil: legacy
	// landing is the landing spot chosen by the map generator (MAPGEN-2);
	// hasLanding false means the map centre (legacy and older saves).
	landing    [2]int
	hasLanding bool
	fx         scenario.Effects // setup.Scenario.Apply() (derived, not saved)
	// factions are the world's other peoples (copied from the Setup).
	factions []faction.Faction
	// story is the storyteller's memory; plan the pending threat (its
	// AtTick relative to the landing day); adapt the difficulty adaptation.
	story storyteller.State
	plan  storyteller.Decision
	adapt difficulty.Adapter
	// startDay is the calendar day the colony landed on: colony days
	// (relDay) count from it.
	startDay int
	// dead are the colonists already counted as lost; lost is set by a
	// death since the last day rollover (adaptation).
	dead []entity.EntityID
	lost bool
	// climateOff: the climate event's offset in g.climate (unsaved);
	// legacyExtreme: an older save's event (weather_ng1.go, TEMP-2).
	climateOff    int
	legacyExtreme extremeEvent
	// pods are the arrival's drop pods (arrival.go); introDone: the intro
	// letter was posted.
	pods      []podState
	introDone bool
}

// ColonyBuilder builds a new colony step by step.
type ColonyBuilder struct {
	cfg  Config
	g    *Game
	gen  *pipeline.Builder // the map generator (nil after a failed start)
	res  mapgen.Result
	step int
	done bool
}

// NewColonyBuilder starts building cfg's colony. A nil cfg.Setup builds the
// legacy colony in one step.
func NewColonyBuilder(cfg Config) *ColonyBuilder { return &ColonyBuilder{cfg: cfg} }

// Step does up to units of work (at least one build step); phase names the
// step now in progress for the loading screen ("" once done) and frac the
// share done.
func (b *ColonyBuilder) Step(units int) (phase string, frac float32, done bool) {
	if b.done {
		return "", 1, true
	}
	if b.cfg.Setup == nil {
		b.g, b.done = NewColony(b.cfg), true
		return "", 1, true
	}
	for n := max(units, 1); n > 0 && !b.done; n-- {
		b.runStep()
	}
	if b.done {
		return "", 1, true
	}
	return setupview.BuildPhase(b.step), float32(b.step) / float32(setupview.BuildSteps()), false
}

// Game is the built colony (nil until done).
func (b *ColonyBuilder) Game() *Game {
	if !b.done {
		return nil
	}
	b.g.regs.paths.SetPool(b.cfg.Pool) // map 0's; maps opened later share it (runRepaths)
	return b.g
}

// runStep runs the next build step: the game, each generator step, the
// site and its wildlife, then the arrival.
func (b *ColonyBuilder) runStep() {
	s := b.cfg.Setup
	n := pipeline.Steps()
	switch {
	case b.step == 0:
		b.g = newSetupGame(b.cfg, s)
		b.g.ng.setup.GenVersion = mapgen.Version
		side := b.g.grid.Width()
		b.gen, _ = pipeline.NewBuilder(mapgen.Config{Seed: s.Seed, W: side, H: side, Site: s.Site, Biome: biome.DefOf(s.Site.Biome)})
	case b.step <= n:
		if b.gen == nil {
			break
		}
		if _, _, done, err := b.gen.Step(); err != nil {
			b.gen = nil // a failed generator leaves the plain map
		} else if done {
			b.res = b.gen.Result()
		}
	case b.step == n+1:
		b.g.applySite(b.res) // setup_mapgen.go
		b.g.spawnWildlife()
	default:
		b.g.finishSetup()
		b.g.warmIndexes(true) // jobindex.go: not on the first tick
		b.g.wealth.PrimeForMood()
		b.done = true
	}
	b.step++
}

// mapSideOf is the Setup's map side (MaxEnabledSide when unset).
func mapSideOf(cfg Config) int {
	if cfg.Setup != nil && cfg.Setup.MapSize > 0 {
		return cfg.Setup.MapSize
	}
	if cfg.Width > 0 {
		return cfg.Width
	}
	return MaxEnabledSide
}

// newSetupGame is New for a Setup: the chosen size, biome and climate, the
// clock at 08:00 on the chosen season's first day, and the setup seed.
func newSetupGame(cfg Config, s *Setup) *Game {
	side := mapSideOf(cfg)
	cfg.Width, cfg.Height, cfg.Biome, cfg.Seed = side, side, s.Site.Biome, s.Seed
	g := New(cfg)
	cp := *s
	// Normalize historical defaults at the creation boundary as well as
	// import: a fresh colony and its first checkpoint hash the same state.
	cp.Difficulty = cp.Difficulty.Upgraded()
	cp.Factions = cloneFactionList(s.Factions)
	cp.Colonists = slices.Clone(s.Colonists)
	g.ng.setup = &cp
	g.ng.fx = cp.Scenario.Apply()
	g.ng.factions = cloneFactionList(s.Factions)
	g.climate = s.Site.Climate
	if g.climate == (temperature.Climate{}) {
		g.climate = biome.DefOf(s.Site.Biome).Climate
	}
	if cfg.Climate != nil {
		g.climate = *cfg.Climate
	}
	g.climate = setupview.WithConditions(g.climate, g.ng.fx.Conditions).WithCalendar(g.clock.Calendar())
	g.ng.startDay = setupview.SeasonStartDayPolicy(g.climate.PeakDay, uint8(s.Season), g.clock.Calendar())
	g.ng.startDay = s1StartDay(g.ng.startDay, cfg.StartAtDayZero) // s1
	g.clock = clock.NewAt(clock.Tick(g.ng.startDay*clock.TicksPerDay+clock.StartHour*clock.TicksPerHour), g.clock.Calendar())
	g.lab.Prog = research.Progress{} // a new colony knows nothing yet
	return g
}

// cloneFactionList deep-copies factions (game/setupview).
func cloneFactionList(fs []faction.Faction) []faction.Faction { return setupview.CloneFactions(fs) }

// seasonStartDay is the calendar day season s starts on (game/setupview).
func seasonStartDay(peak int, s Season) int { return setupview.SeasonStartDay(peak, uint8(s)) }

// finishSetup is the last build step: arrival, Home, research, scenario
// rules and the storyteller (§5.1 steps 3-10).
func (g *Game) finishSetup() {
	g.landColony() // arrival.go
	g.initFog()    // fog.go: the map is unexplored beyond the landing spot
	g.startHome()  // home.go: around the landing spot
	for _, p := range g.ng.fx.Research {
		g.lab.Grant(p) // game/research: with its prerequisites, hidden ones too
	}
	g.scheduleThreats() // raids.go: the storyteller's first plan
	g.seedFamilies()    // people.go: the founders' relations
}

// --- helpers for the rest of the package -----------------------------------

// hasSetup reports a colony started from the new-game wizard.
func (g *Game) hasSetup() bool { return g.ng.setup != nil }

// dayOff is the landing day's first tick: colony time starts there.
func (g *Game) dayOff() uint64 { return uint64(g.ng.startDay) * clock.TicksPerDay }

// rel is now as colony time (ticks since the landing day began); a legacy
// colony lands on day 0, so it is now itself.
func (g *Game) rel(now uint64) uint64 {
	if off := g.dayOff(); now >= off {
		return now - off
	}
	return 0
}

// relDay is the colony day of now (0 on the landing day).
func (g *Game) relDay(now uint64) int { return int(g.rel(now) / clock.TicksPerDay) }

// season names the season at now: the map's own calendar (a southern site
// has its summer in the north's winter); the legacy calendar otherwise.
func (g *Game) season(now uint64) string {
	if g.hasSetup() || g.clock.Calendar() != (clock.CalendarPolicy{}) {
		return g.climate.SeasonAt(clock.Tick(now))
	}
	return temperature.SeasonPolicy(clock.Tick(now), g.clock.Calendar())
}

// diff is the colony's difficulty (Seasoned for a legacy colony; callers
// check hasSetup where legacy must stay exact).
func (g *Game) diff() difficulty.Settings {
	if g.hasSetup() {
		return g.ng.setup.Difficulty
	}
	return difficulty.Of(difficulty.Seasoned)
}

// Difficulty fields that scale yields retain their original numeric IDs.
const (
	DiffCrop    = difficulty.YieldCrop
	DiffMine    = difficulty.YieldMine
	DiffButcher = difficulty.YieldButcher
)

func (g *Game) diffScale(field, base int) int {
	if !g.hasSetup() {
		return base
	}
	return difficulty.ScaleYield(g.ng.setup.Difficulty, field, base)
}

// moodOffset is the difficulty's constant mood offset (0 for a legacy
// colony); the thoughts show it as a "Difficulty" line when non-zero.
func (g *Game) moodOffset() int {
	if !g.hasSetup() {
		return 0
	}
	return g.ng.setup.Difficulty.MoodOffset
}

// growthPct is plant growth speed in percent under the permanent
// conditions (Ashfall sky: 85); 100 otherwise.
func (g *Game) growthPct() int {
	if g.hasCondition(scenario.AshfallSky) {
		return 85
	}
	return 100
}

// hasCondition reports a permanent scenario condition.
func (g *Game) hasCondition(c scenario.Condition) bool {
	return g.hasSetup() && slices.Contains(g.ng.fx.Conditions, c)
}

// ReasonScenario is the placement reason for a building the scenario
// forbids.
const ReasonScenario = "Not allowed by this scenario"

// scenarioForbids reports a building kind the scenario disallows.
func (g *Game) scenarioForbids(k construction.Kind) bool {
	return g.hasSetup() && g.ng.fx.Disallowed[k]
}

// incidentDisabled reports an incident key the scenario disables.
func (g *Game) incidentDisabled(key string) bool {
	return g.hasSetup() && g.ng.fx.Disabled[key]
}

// spawnGeneratedFn spawns a generated colonist (skills.go).
var spawnGeneratedFn = (*Game).spawnGenerated

// --- saves -------------------------------------------------------------------

// SetupState is the NG-1 state a save carries (nil for a legacy colony).
type SetupState struct {
	Setup     Setup
	Factions  []faction.Faction
	Story     storyteller.State
	Plan      storyteller.Decision
	Adapt     difficulty.Adapter
	Climate   temperature.Climate
	StartDay  int
	Dead      []entity.EntityID
	Lost      bool
	Setback   difficulty.Setback
	Extreme   extremeEvent // before TEMP-2 (v8): migrateExtreme; never written now
	Pods      []podState
	IntroDone bool
}

// exportSetupState is the setup state for a save (nil: legacy colony).
func (g *Game) exportSetupState(owned ...bool) *SetupState {
	if !g.hasSetup() {
		return nil
	}
	st := g.ng
	s := *st.setup
	s.Factions = cloneFactionList(s.Factions)
	own := len(owned) > 0 && owned[0]
	s.Colonists = saveutil.DetachElements(own, slices.Clone(s.Colonists), saveutil.ClonePawn)
	s.Scenario.Parts, s.Site.Stones, s.World.Factions = saveutil.OwnSlice(own, s.Scenario.Parts), saveutil.OwnSlice(own, s.Site.Stones), saveutil.OwnSlice(own, s.World.Factions)
	return &SetupState{
		Setup: s, Factions: cloneFactionList(st.factions), Story: st.story, Plan: st.plan, Adapt: canonicalAdaptation(st.adapt, g.relDay(uint64(g.clock.Now()))),
		Climate: baseClimate(g), StartDay: st.startDay, Dead: slices.Clone(st.dead), Lost: st.lost,
		Pods: clonePods(st.pods), IntroDone: st.introDone,
	}
}

// importSetupState restores the setup state after a load (nil leaves a
// legacy colony). It must run after the climate is re-derived from the
// biome: a setup colony keeps its saved climate.
func (g *Game) importSetupState(s *SetupState) {
	if s == nil {
		g.ng = ng1State{}
		return
	}
	setup := s.Setup
	setup.Difficulty = setup.Difficulty.Upgraded()
	g.ng = ng1State{
		setup: &setup, fx: setup.Scenario.Apply(), factions: cloneFactionList(s.Factions),
		story: s.Story, plan: s.Plan, adapt: s.Adapt, startDay: s.StartDay,
		dead: slices.Clone(s.Dead), lost: s.Lost,
		legacyExtreme: s.Extreme, pods: clonePods(s.Pods), introDone: s.IntroDone,
	}
	g.ng.adapt.Migrate(g.relDay(uint64(g.clock.Now())))
	if s.Climate != (temperature.Climate{}) {
		g.climate = s.Climate
	}
}

// landingSpot is where the colony landed: the generator's choice, or the
// map centre for legacy colonies and older saves.
func (g *Game) landingSpot() (int, int) {
	if g.ng.hasLanding && g.id == 0 {
		return g.ng.landing[0], g.ng.landing[1]
	}
	if m := atlasRow(g); m != nil && m.HasLand { // MAP-06: another map's own spot
		return m.Land[0], m.Land[1]
	}
	return g.grid.Width() / 2, g.grid.Height() / 2
}

// worldSeed is the seed people and factions are drawn from: the setup's,
// or the game seed in a legacy colony (which has a faction only from
// DevAddFactions).
func (g *Game) worldSeed() uint64 {
	if g.ng.setup != nil {
		return g.ng.setup.Seed
	}
	return g.streams.seed
}
