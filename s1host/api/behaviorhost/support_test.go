// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"bytes"
	"fmt"
	"testing"

	"rimworld-go/api/internal/facet"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/watch"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// testModule wraps providers, all under "test.", into one module.
func testModule(ps ...behavior.Provider) modapi.Module {
	return modapi.Module{ID: "test", Version: 1, Providers: ps}
}

func attachProviders(g *game.Game, ps ...behavior.Provider) (*Runner, error) {
	return Attach(g, Sources{}, nil, testModule(ps...))
}

func newWithModules(cfg game.Config, modules ...modapi.Module) (*game.Game, *Runner, error) {
	g := game.New(cfg)
	h, err := Attach(g, Sources{}, nil, modules...)
	return g, h, err
}

// stored is a save: the core's bytes and what the runner keeps beside them.
type stored struct {
	core []byte
	held Saved
}

func (h *Runner) store() (stored, error) {
	held, err := h.Save()
	if err != nil {
		return stored{}, err
	}
	var buf bytes.Buffer
	err = h.g.Save(&buf, "test")
	return stored{buf.Bytes(), held}, err
}

func mustStore(t *testing.T, h *Runner) stored {
	t.Helper()
	s, err := h.store()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func loadWithModules(s stored, modules ...modapi.Module) (*game.Game, *Runner, error) {
	g, _, err := game.Load(bytes.NewReader(s.core))
	if err != nil {
		return nil, nil, err
	}
	h, err := Attach(g, Sources{}, &s.held, modules...)
	return g, h, err
}

func loadProviders(s stored, ps ...behavior.Provider) (*game.Game, *Runner, error) {
	return loadWithModules(s, testModule(ps...))
}

// fingerprint is everything two equal sessions share: the state of the core and
// what the modules keep.
func fingerprint(t *testing.T, h *Runner) string {
	t.Helper()
	held, err := h.Save()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x %+v", h.g.StateHash(), held)
}

// listenedGame is a game whose runner tells sink everything instead of modules.
func listenedGame(t *testing.T, cfg game.Config, sink scripting.Host) (*game.Game, *Runner) {
	t.Helper()
	g := game.New(cfg)
	h := &Runner{g: g, world: watch.Of(g), registry: behavior.NewRegistry(), modules: &moduleRegistry{}, host: sink, HomeReaches: facet.HomeReaches{}}
	h.commandLog, _ = restoreCommands(nil)
	var err error
	if h.schedule, err = h.newSchedule(); err != nil {
		t.Fatal(err)
	}
	game.UseS1Host(g, h)
	return g, h
}
