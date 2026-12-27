// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"testing"

	"rimworld-go/api/behaviorhost"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

func attachModules(g *game.Game, modules ...modapi.Module) (*behaviorhost.Runner, error) {
	return behaviorhost.Attach(g, behaviorhost.Sources{}, nil, modules...)
}

func namedColony(t *testing.T, cfg game.Config, names ...string) *game.Game {
	t.Helper()
	g, err := game.S1NewColony(cfg, names)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// twoFounders is a colony of two with a runner that has no module.
func twoFounders(t *testing.T) (*game.Game, behavior.ReadView) {
	t.Helper()
	g := namedColony(t, game.Config{Seed: 20261120, Width: 250, Height: 250}, "Original A", "Original B")
	r, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	return g, r.ReadView()
}

func applyNow(g *game.Game, c behavior.Command) string {
	return game.S1HostOf(g).(*behaviorhost.Runner).ApplyNow(c)
}

// loadWithModules loads what saved took from g just now.
func loadWithModules(g *game.Game, saved bytes.Buffer, modules ...modapi.Module) (*game.Game, *behaviorhost.Runner, game.SaveInfo, error) {
	held, err := game.S1HostOf(g).(*behaviorhost.Runner).Save()
	if err != nil {
		return nil, nil, game.SaveInfo{}, err
	}
	loaded, info, err := game.Load(bytes.NewReader(saved.Bytes()))
	if err != nil {
		return nil, nil, info, err
	}
	r, err := behaviorhost.Attach(loaded, behaviorhost.Sources{}, &held, modules...)
	return loaded, r, info, err
}

func newColonyWithModules(cfg game.Config, modules ...modapi.Module) (*game.Game, *behaviorhost.Runner, error) {
	g := game.NewColony(cfg)
	r, err := attachModules(g, modules...)
	return g, r, err
}
