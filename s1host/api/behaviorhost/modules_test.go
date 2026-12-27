// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rimworld-go/api/internal/hostsave"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

func TestSelectedModuleNewSaveLoadAndMigration(t *testing.T) {
	cfg := game.Config{Seed: 7, Width: 16, Height: 10}
	moduleV1 := modapi.Module{
		ID:        "selected",
		Version:   1,
		Providers: []modapi.Provider{testProvider{id: "selected.provider"}},
	}
	g, host, err := newWithModules(cfg, moduleV1)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"core", "selected"}; !reflect.DeepEqual(host.ModuleIDs(), want) {
		t.Fatalf("selected module IDs = %v, want %v", host.ModuleIDs(), want)
	}
	// Load warms derived room indexes, so warm them here as well.
	g.World()
	emptyState := fingerprint(t, host)
	state := []byte("module-state-v1")
	if err := host.SetModuleState("selected", state); err != nil {
		t.Fatal(err)
	}
	if fingerprint(t, host) == emptyState {
		t.Fatal("module-owned state is not part of what is saved")
	}
	state[0] = 'X'
	if got, ok := host.ModuleState("selected"); !ok || string(got) != "module-state-v1" {
		t.Fatalf("module state was not detached: %q, present=%t", got, ok)
	}
	saved := mustStore(t, host)
	if want := []hostsave.TrustedModuleIdentity{{ID: "selected", Version: 1}}; !reflect.DeepEqual(saved.held.Modules, want) {
		t.Fatalf("saved selected modules = %+v, want %+v", saved.held.Modules, want)
	}
	extra := modapi.Module{ID: "extra", Version: 1}
	wrong := modapi.Module{ID: "other", Version: 1}
	for name, selection := range map[string][]modapi.Module{"none": nil, "one more": {moduleV1, extra}, "another": {wrong}} {
		if _, _, err := loadWithModules(saved, selection...); !errors.Is(err, hostsave.ErrModuleMismatch) {
			t.Fatalf("load with %s accepted the save: %v", name, err)
		}
	}

	_, restored, err := loadWithModules(saved, moduleV1)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := restored.ModuleState("selected"); !ok || string(got) != "module-state-v1" {
		t.Fatalf("module state did not round-trip: %q, present=%t", got, ok)
	}
	if a, b := fingerprint(t, host), fingerprint(t, restored); a != b {
		t.Fatalf("selected-module save and load differ:\n%s\n%s", a, b)
	}

	moduleV2 := moduleV1
	moduleV2.Version = 2
	moduleV2.Migrate = func(from uint32, data []byte) ([]byte, error) {
		if from != 1 {
			return nil, errors.New("unexpected source version")
		}
		return append(data, []byte("-v2")...), nil
	}
	_, migrated, err := loadWithModules(saved, moduleV2)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := migrated.ModuleState("selected"); !ok || string(got) != "module-state-v1-v2" {
		t.Fatalf("module state migration = %q, present=%t", got, ok)
	}
	if want := []hostsave.TrustedModuleIdentity{{ID: "selected", Version: 2}}; !reflect.DeepEqual(mustStore(t, migrated).held.Modules, want) {
		t.Fatalf("migrated module identity = %+v, want %+v", migrated.ModuleIdentities(), want)
	}

	withoutMigration := moduleV2
	withoutMigration.Migrate = nil
	if _, _, err := loadWithModules(saved, withoutMigration); err == nil || !strings.Contains(err.Error(), "requires migration") {
		t.Fatalf("module state version change without migration was accepted: %v", err)
	}
}

// commandProvider answers a ModCommand with a message intent carrying its payload.
type commandProvider struct{ testProvider }

func (p commandProvider) Manifest() behavior.Manifest {
	m := p.testProvider.Manifest()
	m.Capabilities = append(m.Capabilities, behavior.PostMessages)
	return m
}

func (p commandProvider) HandleCommand(_ behavior.ReadView, state []byte, kind uint16, payload []byte) (behavior.Proposal, error) {
	if kind != 7 {
		return behavior.Proposal{}, errors.New("unknown kind")
	}
	return behavior.Proposal{
		State:    append(slices.Clone(state), payload...),
		Commands: []behavior.Command{{Kind: command.ScriptMessage, Mode: command.ScriptNote, Name: "queued " + string(payload), Map: 0, MapSet: true}},
	}, nil
}

func TestModCommandRunsThroughItsModulesProvider(t *testing.T) {
	cfg := game.Config{Seed: 7, Width: 16, Height: 10}
	mod := modapi.Module{ID: "mod", Version: 1, Providers: []modapi.Provider{commandProvider{testProvider{id: "mod.p"}}}}
	g, r, err := newWithModules(cfg, mod)
	if err != nil {
		t.Fatal(err)
	}
	has := func(text string) bool {
		for _, m := range g.World().Messages {
			if strings.Contains(m.Text, text) {
				return true
			}
		}
		return false
	}
	r.Enqueue(behavior.Command{Kind: behavior.ModCommand, Module: "mod", ModKind: 7, Payload: "from the old save"})
	g.Step(3)
	if !has("queued from the old save") {
		t.Fatal("the module's provider did not run the command")
	}
	if st := r.Export(); len(st) != 1 || string(st[0].Data) != "from the old save" {
		t.Fatalf("the provider's state answer was not kept: %+v", st)
	}
	r.Enqueue(behavior.Command{Kind: behavior.ModCommand, Module: "mod", ModKind: 9})
	r.Enqueue(behavior.Command{Kind: behavior.ModCommand, Module: "absent", ModKind: 7})
	g.Step(3)
	if !has("Module mod dropped a command") || !has("Module absent dropped a command") {
		t.Fatal("refused module commands were not reported")
	}
}
