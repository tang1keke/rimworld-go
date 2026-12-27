// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"errors"
	"reflect"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

type registryTestProvider struct {
	manifest Manifest
	call     func(ReadView, []byte) (Proposal, error)
}

func (p registryTestProvider) Manifest() Manifest { return p.manifest }
func (p registryTestProvider) Propose(w ReadView, b []byte) (Proposal, error) {
	if p.call == nil {
		return Proposal{}, nil
	}
	return p.call(w, b)
}

type registryMigrator struct{ registryTestProvider }

func (p registryMigrator) Migrate(from uint32, data []byte) ([]byte, error) {
	if from != 1 || len(data) != 1 {
		return nil, errors.New("bad migration input")
	}
	return []byte{data[0] + 1}, nil
}

func manifestFor(id string) Manifest {
	return Manifest{ID: id, StateVersion: 1, EveryTicks: 5,
		Capabilities: []Capability{ReadWorld, ProposeCommands, PlaceFrames}}
}

func TestBehaviorRegistryRejectsInvalidNamespacedIDs(t *testing.T) {
	for _, id := range []string{"..", ".provider", "vendor.", "vendor..provider", "vendor/provider", "Vendor.provider"} {
		t.Run(id, func(t *testing.T) {
			if err := NewRegistry().Register(registryTestProvider{manifest: manifestFor(id)}); err == nil {
				t.Fatal("malformed manifest namespace accepted")
			}
			if err := NewRegistry().Restore([]StoredState{{ID: id, Version: 1}}); err == nil {
				t.Fatal("malformed saved namespace accepted")
			}
		})
	}
}

// registryReadView models the contract: a shared view, caller-owned returned
// values, and no snapshots of the complete map.
type registryReadView struct {
	tick uint64
	item Item
}

func (v *registryReadView) Tick() uint64     { return v.tick }
func (v *registryReadView) MapIDs() []uint32 { return []uint32{0} }
func (v *registryReadView) Map(id uint32) (MapInfo, bool) {
	return MapInfo{ID: 0}, id == 0
}
func (v *registryReadView) PawnIDs(uint32) []uint64                  { return nil }
func (v *registryReadView) Pawn(uint32, uint64) (Pawn, bool)         { return Pawn{}, false }
func (v *registryReadView) BuildingIDs(uint32) []uint64              { return nil }
func (v *registryReadView) Building(uint32, uint64) (Building, bool) { return Building{}, false }
func (v *registryReadView) ItemIDs(uint32) []uint64                  { return []uint64{v.item.ID} }
func (v *registryReadView) Item(_ uint32, id uint64) (Item, bool) {
	if id != v.item.ID {
		return Item{}, false
	}
	out := v.item
	if out.Condition != nil {
		condition := *out.Condition
		out.Condition = &condition
	}
	return out, true
}
func (v *registryReadView) VisitGroups(uint32) []VisitGroup  { return nil }
func (v *registryReadView) Probe() Probe                     { return nil }
func (v *registryReadView) Calendar() Calendar               { return Calendar{} }
func (v *registryReadView) Wealth() int                      { return 0 }
func (v *registryReadView) Seed() uint64                     { return 0 }
func (v *registryReadView) Colonists() int                   { return 0 }
func (v *registryReadView) WorldPawns() []WorldPawn          { return nil }
func (v *registryReadView) Expeditions() Expeditions         { return Expeditions{} }
func (v *registryReadView) ApparelPolicies() []ApparelPolicy { return nil }

func TestBehaviorRegistryRegistrationOrderAndWorldIsolation(t *testing.T) {
	r := NewRegistry()
	view := &registryReadView{tick: 20000, item: Item{ID: 4, Count: 8, Condition: &ItemCondition{HP: 70}}}
	var order []string
	mutator := registryTestProvider{manifest: manifestFor("test.alpha"), call: func(w ReadView, state []byte) (Proposal, error) {
		item, ok := w.Item(0, 4)
		if !ok || item.Count != 8 || item.Condition.HP != 70 {
			t.Fatal("wrong initial item")
		}
		item.Condition.HP = 0
		item.Count = 999
		ids := w.ItemIDs(0)
		ids[0] = 0
		return Proposal{Commands: []command.Command{{Kind: command.DesignateBuild}}, State: []byte{5}}, nil
	}}
	observer := registryTestProvider{manifest: manifestFor("test.beta"), call: func(w ReadView, state []byte) (Proposal, error) {
		item, ok := w.Item(0, 4)
		if !ok || item.Count != 8 || item.Condition.HP != 70 || w.ItemIDs(0)[0] != 4 {
			t.Fatal("provider's mutation leaked into another provider")
		}
		return Proposal{Commands: []command.Command{{Kind: command.DesignateBuild}}, State: []byte{9}}, nil
	}}
	for _, p := range []Provider{mutator, observer} {
		if err := r.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	r.Step(20000, func() ReadView { return view }, func(id string, cmds []command.Command) error {
		order = append(order, id)
		if len(cmds) != 1 {
			t.Errorf("invalid command count %d", len(cmds))
		}
		return nil
	})
	if !reflect.DeepEqual(order, []string{"test.alpha", "test.beta"}) {
		t.Fatalf("registration order %v", order)
	}
	if view.item.Count != 8 || view.item.Condition.HP != 70 {
		t.Fatal("registry changed the authoritative read source")
	}
	s := r.Export()
	if s[0].ID != "test.alpha" || s[1].ID != "test.beta" || s[0].Data[0] != 5 || s[1].Data[0] != 9 {
		t.Fatalf("export=%+v", s)
	}
	s[0].Data[0] = 77
	if r.Export()[0].Data[0] != 5 {
		t.Fatal("export leaks state storage")
	}
}

func TestBehaviorRegistrySharesReadViewAndSkipsNotDue(t *testing.T) {
	r := NewRegistry()
	view := &registryReadView{tick: 10, item: Item{ID: 7}}
	calls := 0
	for _, id := range []string{"test.first", "test.last"} {
		p := registryTestProvider{manifest: manifestFor(id), call: func(w ReadView, _ []byte) (Proposal, error) {
			if w != view {
				t.Fatal("due providers did not share the same tick view")
			}
			return Proposal{}, nil
		}}
		if err := r.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	notDueManifest := manifestFor("test.not_due")
	notDueManifest.EveryTicks = 7
	if err := r.Register(registryTestProvider{manifest: notDueManifest, call: func(ReadView, []byte) (Proposal, error) {
		t.Error("non-due provider ran")
		return Proposal{}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	r.StepModule("test", 10, func() ReadView { calls++; return view }, func(string, []command.Command) error { return nil })
	if calls != 1 {
		t.Fatalf("view queries %d, want 1", calls)
	}
}

func TestBehaviorRegistryVersionMigrationAndMissingProvider(t *testing.T) {
	r := NewRegistry()
	original := []StoredState{{ID: "test.migration", Version: 1, Data: []byte{3}}, {ID: "test.absent", Version: 5, Data: []byte{7}}}
	if err := r.Restore(original); err != nil {
		t.Fatal(err)
	}
	m := manifestFor("test.migration")
	m.StateVersion = 2
	if err := r.Register(registryTestProvider{manifest: m}); err == nil {
		t.Fatal("older state accepted without migration hook")
	}
	if err := r.Register(registryMigrator{registryTestProvider{manifest: m}}); err != nil {
		t.Fatal(err)
	}
	if miss := r.Missing(); !reflect.DeepEqual(miss, []string{"test.absent"}) {
		t.Fatalf("missing=%v", miss)
	}
	states := r.Export()
	if states[0].ID != "test.absent" || states[0].Version != 5 || states[0].Data[0] != 7 {
		t.Fatalf("unknown state lost: %+v", states)
	}
	if states[1].ID != "test.migration" || states[1].Version != 2 || states[1].Data[0] != 4 {
		t.Fatalf("failed migration: %+v", states)
	}
	original[0].Data[0] = 88
	if r.Export()[1].Data[0] != 4 {
		t.Fatal("registry aliases restored storage")
	}
	future := NewRegistry()
	if err := future.Restore([]StoredState{{ID: "test.migration", Version: 3}}); err != nil {
		t.Fatal(err)
	}
	if err := future.Register(registryMigrator{registryTestProvider{manifest: m}}); err == nil {
		t.Fatal("newer unknown state version accepted")
	}
}

func TestBehaviorRegistryPanicAndPermissionIsolation(t *testing.T) {
	r := NewRegistry()
	a := registryTestProvider{manifest: manifestFor("test.panics"), call: func(ReadView, []byte) (Proposal, error) {
		panic("controlled panic")
	}}
	b := registryTestProvider{manifest: manifestFor("test.valid"), call: func(ReadView, []byte) (Proposal, error) {
		return Proposal{State: []byte("ok")}, nil
	}}
	if err := r.Register(b); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(a); err != nil {
		t.Fatal(err)
	}
	r.Step(5, func() ReadView { return &registryReadView{} }, func(string, []command.Command) error { return nil })
	failures := r.Failures()
	if len(failures) != 1 || failures[0].ID != "test.panics" {
		t.Fatalf("failures=%+v", failures)
	}
	if st := r.Export(); len(st) != 2 || len(st[0].Data) != 0 || string(st[1].Data) != "ok" {
		t.Fatalf("states=%+v", st)
	}
	r.Step(6, func() ReadView { t.Fatal("must not query on idle tick"); return &registryReadView{} }, func(string, []command.Command) error { return nil })
	if len(r.Failures()) != 1 {
		t.Fatal("lost diagnostic on idle tick")
	}
}
