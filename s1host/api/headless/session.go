// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"fmt"
	"io"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/world/temperature"
)

// Read-model and configuration aliases exposed to callers.
type (
	PawnView       = game.PawnView
	WorldView      = game.WorldView
	CalendarPolicy = clock.CalendarPolicy
	Climate        = temperature.Climate
)

// Config describes a new game.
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
	Pool *Pool
}

// Session wraps one authoritative game.Game.
type Session struct {
	g *game.Game
	m game.S1Map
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
	gc := game.Config{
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
	m := game.S1MapOf(g)
	if needsPool && cfg.Pool != nil {
		m.SetPool(cfg.Pool)
	}
	return &Session{g: g, m: m}, nil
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
	m := game.S1MapOf(g)
	if p != nil {
		m.SetPool(p)
	}
	return &Session{g: g, m: m}, nil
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
