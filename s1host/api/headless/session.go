// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"fmt"
	"io"

	"rimworld-go/api/behaviorhost"
	"rimworld-go/api/internal/live"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/modding"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/world/temperature"
	"rimworld-go/pkg/modapi"
)

// Read-model and configuration aliases exposed to callers.
type (
	PawnView       = game.PawnView
	WorldView      = game.WorldView
	CalendarPolicy = clock.CalendarPolicy
	Climate        = temperature.Climate
)

// GameVersion is the version modules' Game compatibility is checked against.
const GameVersion = "0.1.0"

// Config describes a new game. Modules are all enabled, in the mod system's
// load order.
type Config struct {
	Seed          uint64
	Width, Height int
	// Colony builds a legacy playable colony; false leaves an empty map.
	Colony bool
	// StartNames are optional founder display names in roster order.
	StartNames []string
	// InitialSchedule sets the new world default (0 anything, 1 work,
	// 2 recreation, 3 sleep). Loaded worlds keep their saved schedule.
	InitialSchedule *[24]uint8
	// Start builds the colony through the scenario setup path instead of
	// the legacy start.
	Start    *Start
	Calendar CalendarPolicy
	Climate  *Climate
	// Pool runs path searches on shared worker lanes when non-nil.
	Pool    *Pool
	Modules []modapi.Module
}

// Session is one authoritative game and the runner of its modules.
type Session struct {
	g       *game.Game
	m       game.S1Map
	run     *behaviorhost.Runner
	journal []JournalEntry
}

// selection runs the modules through the mod system: the content and the
// modules in load order.
func selection(modules []modapi.Module) (game.Content, []modapi.Module, error) {
	found, err := behaviorhost.Plugins(modules)
	if err != nil {
		return game.Content{}, nil, err
	}
	enabled := make([]string, len(found))
	for i, p := range found {
		enabled[i] = p.Manifest.ID
	}
	cat, problems := modding.Build(found, enabled, GameVersion)
	for _, problem := range problems {
		if !problem.Warn {
			return game.Content{}, nil, fmt.Errorf("mods: %s", problem)
		}
	}
	return behaviorhost.ContentOf(cat), behaviorhost.Selected(modules, cat.Order), nil
}

// open attaches the runner to g and wraps both.
func open(g *game.Game, saved *behaviorhost.Saved, modules []modapi.Module) (*Session, error) {
	seen, told := live.Of(g)
	run, err := behaviorhost.Attach(g, behaviorhost.Sources{Observation: seen, Facts: told}, saved, modules...)
	if err != nil {
		return nil, err
	}
	return &Session{g: g, m: game.S1MapOf(g), run: run}, nil
}

// New creates a new simulation session.
func New(cfg Config) (*Session, error) {
	names, err := normalizeFounderNames(cfg.StartNames)
	if err != nil {
		return nil, err
	}
	cfg.StartNames = names
	if cfg.Calendar.DaysPerQuadrum < 0 {
		return nil, fmt.Errorf("invalid calendar quadrum days %d", cfg.Calendar.DaysPerQuadrum)
	}
	var initSched *schedule.Grid
	if cfg.InitialSchedule != nil {
		var grid schedule.Grid
		for hour, v := range *cfg.InitialSchedule {
			if v > uint8(schedule.Sleep) {
				return nil, fmt.Errorf("initial schedule hour %d: invalid activity %d", hour, v)
			}
			grid[hour] = schedule.Activity(v)
		}
		initSched = &grid
	}
	var climate *Climate
	if cfg.Climate != nil {
		cl := *cfg.Climate
		if cl.Calendar == (CalendarPolicy{}) {
			cl.Calendar = clock.Policy(cfg.Calendar)
		}
		climate = &cl
	}
	content, selected, err := selection(cfg.Modules)
	if err != nil {
		return nil, err
	}
	gc := game.Config{
		Content:  content,
		Seed:     cfg.Seed,
		Width:    cfg.Width,
		Height:   cfg.Height,
		Calendar: cfg.Calendar,
		Climate:  climate,
	}
	if cfg.Pool != nil {
		gc.Pool = cfg.Pool
	}
	var g *game.Game
	needsPool := false
	switch {
	case cfg.Start != nil:
		start := *cfg.Start
		if start.MapSize < 0 {
			return nil, fmt.Errorf("invalid map size %d", start.MapSize)
		}
		if start.MapSize == 0 && cfg.Width < 0 {
			return nil, fmt.Errorf("invalid map size %d", cfg.Width)
		}
		if len(cfg.StartNames) > 0 {
			if start.Colonists == 0 {
				start.Colonists = len(cfg.StartNames)
			}
			if start.Colonists != len(cfg.StartNames) {
				return nil, fmt.Errorf("founder names count %d does not match starting colonists %d", len(cfg.StartNames), start.Colonists)
			}
		}
		if gc.Setup, err = setupOf(cfg.Seed, cfg.Width, start); err != nil {
			return nil, err
		}
		gc.StartAtDayZero = start.StartAtDayZero
		if climate != nil {
			gc.Setup.Site.Climate = *climate
		}
		if err = applyFounderNames(gc.Setup, cfg.StartNames); err != nil {
			return nil, err
		}
		if g, err = build(gc); err != nil {
			return nil, err
		}
	case cfg.Colony:
		if cfg.Width <= 0 || cfg.Height <= 0 {
			return nil, fmt.Errorf("invalid map size %dx%d", cfg.Width, cfg.Height)
		}
		if len(cfg.StartNames) == 0 {
			if g, err = build(gc); err != nil {
				return nil, err
			}
		} else if g, err = game.S1NewColony(gc, cfg.StartNames); err != nil {
			return nil, err
		}
	default:
		if len(cfg.StartNames) > 0 {
			return nil, fmt.Errorf("start names require Colony or Start")
		}
		if cfg.Width <= 0 || cfg.Height <= 0 {
			return nil, fmt.Errorf("invalid map size %dx%d", cfg.Width, cfg.Height)
		}
		g = game.New(gc)
		needsPool = true
	}
	if initSched != nil {
		game.S1ApplyInitialSchedule(g, *initSched)
	}
	if needsPool && cfg.Pool != nil {
		game.S1MapOf(g).SetPool(cfg.Pool)
	}
	return open(g, nil, selected)
}

// Load restores a session from a saved game.
func Load(r io.Reader) (*Session, error) {
	return LoadWithPool(r, nil)
}

// LoadWithPool restores a session from a saved game using p for parallel work.
func LoadWithPool(r io.Reader, p *Pool) (*Session, error) {
	g, _, err := game.Load(r)
	if err != nil {
		return nil, err
	}
	if p != nil {
		game.S1MapOf(g).SetPool(p)
	}
	return open(g, nil, nil)
}

// Step advances the simulation n ticks.
func (s *Session) Step(n int) error {
	if s == nil || s.g == nil || n < 0 || n > 60000 {
		return fmt.Errorf("invalid step count %d", n)
	}
	s.g.Step(n)
	return nil
}

// Tick is the current tick.
func (s *Session) Tick() uint64 { return uint64(s.g.Tick()) }

// MapSize is the home map's width and height in tiles.
func (s *Session) MapSize() (int, int) { return s.g.Width(), s.g.Height() }

// Calendar is the world's calendar policy.
func (s *Session) Calendar() CalendarPolicy { return s.m.Calendar() }

// Residents are the home map's pawn views.
func (s *Session) Residents() []PawnView { return s.m.Residents() }

// World is the home map's read model.
func (s *Session) World() WorldView { return s.g.World() }

// Failures are the providers' recorded failures.
func (s *Session) Failures() []modapi.Failure { return s.run.Failures() }

// CommandReceiptObservation is a copy of the result of a command.
type CommandReceiptObservation = behaviorhost.CommandReceiptObservation

// ObserveCommandReceipts calls fn with every result a provider is told, for
// diagnosis only; nil stops it. fn must not change the session.
func (s *Session) ObserveCommandReceipts(fn func(CommandReceiptObservation)) {
	s.run.ObserveCommandReceipts(fn)
}

// ReadView is the read view a provider gets now. It is out of date after the
// next step or command.
func (s *Session) ReadView() modapi.ReadView { return s.run.ReadView() }

// ModuleIDs are the core and the selected modules.
func (s *Session) ModuleIDs() []string { return s.run.ModuleIDs() }

// ModuleState is a copy of a module's own state.
func (s *Session) ModuleState(id string) ([]byte, bool) { return s.run.ModuleState(id) }

// SetModuleState replaces a module's own state.
func (s *Session) SetModuleState(id string, data []byte) error { return s.run.SetModuleState(id, data) }

// ProviderState is a copy of the state of provider id ("s1.colony").
func (s *Session) ProviderState(id string) ([]byte, bool) { return s.run.ProviderState(id) }

// SetProviderState replaces provider id's state. The journal keeps it, so that
// a replay sets it at the same tick.
func (s *Session) SetProviderState(id string, data []byte) error {
	if err := s.run.SetProviderState(id, data); err != nil {
		return err
	}
	s.journal = append(s.journal, JournalEntry{Tick: s.Tick(), Provider: id, State: append([]byte(nil), data...)})
	return nil
}

// DeliverRecordedModInput hands the receiving provider of module an input that
// the embedding application recorded for tick, see the runner.
func (s *Session) DeliverRecordedModInput(module string, tick uint64, stage func() error) error {
	return s.run.DeliverRecordedModInput(module, tick, stage)
}
