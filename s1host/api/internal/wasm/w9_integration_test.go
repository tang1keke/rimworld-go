// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"context"
	"reflect"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"strings"
	"testing"
)

type w9Probe struct {
	behavior.Probe
	tick  uint64
	count int
}

func (p w9Probe) PawnFacts(mapID uint32, id uint64) (behavior.PawnFacts, bool) {
	if mapID != 0 || id == 0 || id > uint64(p.count) {
		return behavior.PawnFacts{}, false
	}
	workOrder := []command.WorkType{
		command.WorkFirefight, command.WorkDoctor, command.WorkGrow, command.WorkCook,
		command.WorkConstruct, command.WorkHunt, command.WorkHaul, command.WorkClean,
		command.WorkResearch, command.WorkMine, command.WorkCraft, command.WorkHandle,
		command.WorkWarden, command.WorkPlantCut, command.WorkPatient, command.WorkBedRest,
		command.WorkBasic, command.WorkSmith, command.WorkTailor,
	}
	f := behavior.PawnFacts{ID: id, Map: 0, Tick: p.tick, Alive: true, Colonist: true,
		Needs:    behavior.PawnNeedsFacts{Hunger: 9000, Rest: 9000},
		Schedule: behavior.PawnScheduleFacts{Current: "work"},
		Skills:   []behavior.PawnSkillFact{{Skill: "medicine", Level: int(id % 17), Passion: 1}}}
	for i, w := range workOrder {
		f.Work = append(f.Work, behavior.PawnWorkFact{
			Work: w, Type: uint8(i), Priority: 3, Enabled: true,
		})
	}
	return f, true
}

type w9View struct {
	behavior.ColonyReadView
	behavior.ColonyProductionRead
	behavior.ReadView
	tick  uint64
	count int
}

func (v w9View) Tick() uint64     { return v.tick }
func (v w9View) MapIDs() []uint32 { return []uint32{0, 1} }
func (v w9View) Map(id uint32) (behavior.MapInfo, bool) {
	if id > 1 {
		return behavior.MapInfo{}, false
	}
	return behavior.MapInfo{ID: id, Width: 110, Height: 110}, true
}
func (v w9View) PawnIDs(id uint32) []uint64 {
	if id != 0 {
		return nil
	}
	ids := make([]uint64, v.count)
	for i := range ids {
		ids[i] = uint64(i + 1)
	}
	return ids
}
func (v w9View) Pawn(mapID uint32, id uint64) (behavior.Pawn, bool) {
	if mapID != 0 || id == 0 || id > uint64(v.count) {
		return behavior.Pawn{}, false
	}
	return behavior.Pawn{ID: id, Alive: true, Colonist: true, CookReady: true, CraftReady: true}, true
}
func (v w9View) Probe() behavior.Probe       { return w9Probe{tick: v.tick, count: v.count} }
func (v w9View) Calendar() behavior.Calendar { return behavior.Calendar{TicksPerHour: 2500} }
func (v w9View) MapWork(mapID uint32) (behavior.MapWork, bool) {
	if mapID != 0 {
		return behavior.MapWork{}, false
	}
	return behavior.MapWork{Map: 0, Tick: v.tick, CareNeeded: true, CleanQueue: 1, Frames: true,
		GrowZones: 1, PrisonerNeedsWarden: true}, true
}

type w9Extra struct{ missing bool }

func (p w9Extra) ReadQueryV2(_ behavior.ReadView, _ uint32) (QueryV2Extension, error) {
	if p.missing {
		return QueryV2Extension{}, nil
	}
	return QueryV2Extension{Complete: true, AIEnabled: true, ProjectsHydrated: true,
		FoodReserve: 1 << 30}, nil
}

// The optional fixture loads the ACTUAL compiled W9 TinyGo module from a
// caller-specified immutable artifact; Core never imports S1 policy code.
// W9/Integrator can run this exact test after independently building its
// versioned rgo_* guest, with W8_W9_WASM=/absolute/path/to/s1-work.wasm.
// The frozen W8_W9_WASM policy is no longer the selected provider.
// Exercise the surviving generic 599-command ABI/Registry contract using
// a real metered selected Guest instead of reviving that old policy.
func TestSelectedGuestLargeNativeBatchGate(t *testing.T) {
	commands := make([]behavior.Command, 599)
	for i := range commands {
		commands[i] = behavior.Command{Kind: command.SetWorkPriority, Request: uint64(i + 1), Pawn: uint64(i/5 + 1), MapSet: true, Map: 0, Work: command.WorkHaul, Count: i%4 + 1}
	}
	wire, err := encodeCommandBatchV2(commands)
	if err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{true, false} {
		spec := atomicCallbackSpec(allow)
		h, err := Open(context.Background(), spec, largeNativeBatchGuest(wire, false))
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		r := behavior.NewRegistry()
		if err := r.Register(h); err != nil {
			t.Fatal(err)
		}
		v := w9View{tick: 2500, count: 130}
		calls, denied := 0, 0
		r.OnReject = func(_ string, _ behavior.Command, _ string) { denied++ }
		r.ExternalArrival(h.spec.ProviderID, v.Tick(), v, func(_ string, cs []behavior.Command) error {
			calls++
			if !reflect.DeepEqual(cs, commands) {
				t.Fatal("large batch changed at Native gate")
			}
			return nil
		})
		if allow {
			if calls != 1 || denied != 0 || len(r.Failures()) != 0 {
				t.Fatal("large typed batch not admitted exactly once", r.Failures())
			}
		} else if calls != 0 || denied != len(commands) || len(r.Failures()) != 1 {
			t.Fatal("denied typed batch partially applied", calls, denied, r.Failures())
		}
	}
}

func largeNativeBatchGuest(wire []byte, trap bool) []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(4, 4)
	emit := b.Import("rimworld", "emit_batch", []byte{i, i}, []byte{i})
	b.Data(1024, wire)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	run := append(c0Const(1024), c0Const(int64(len(wire)))...)
	run = append(run, wasmtest.OpCall, byte(emit), wasmtest.OpDrop)
	if trap {
		run = append(run, wasmtest.OpUnreachable)
	}
	run = append(run, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_rollback"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

// Applied receipts are observed at the authoritative Game command boundary,
// not inferred from success at the Wasm emit_batch or Registry submit gate.

// A 599-item proposal with no ManageWorkPriorities grant is one failure.
// None of its 599 rows are submitted, and each native request is refused.

// This is the install/load path through the real Core Game, with an external
// trusted test fact source (production S1 plan/crisis adapter is Integrator
// owned). It is distinct from offline snapshot and Registry-only tests.

// The production-policy guest consumes deterministic instrumented fuel at
// native due, not a wall-clock timeout. The real loop is interrupted before
// an over-budget proposal can reach the native command gate.
func TestSelectedGuestLargeBatchTrapPublishesNothing(t *testing.T) {
	wire, err := encodeCommandBatchV2([]behavior.Command{{Kind: command.SetWorkPriority, Request: 1, Pawn: 1, MapSet: true, Map: 0, Work: command.WorkHaul, Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	h, err := Open(context.Background(), atomicCallbackSpec(true), largeNativeBatchGuest(wire, true))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	r := behavior.NewRegistry()
	if err := r.Register(h); err != nil {
		t.Fatal(err)
	}
	v := w9View{tick: 2500, count: 130}
	if err := r.ExternalArrival(h.spec.ProviderID, v.Tick(), v, func(_ string, _ []behavior.Command) error { t.Fatal("trapped batch reached native submit"); return nil }); err == nil {
		t.Fatal("trap accepted")
	}
	if !h.Stats()[0].Off || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("trap left active selected Guest")
	}
}

// Missing trusted S1 facets, incomplete profiles, or over-cap native rosters
// are not represented with invented zeroes and never run the work policy.
func TestNativeQueryV2MissingSourcesFailClosed(t *testing.T) {
	for _, tc := range []struct {
		src   QueryV2ExtensionSource
		count int
		want  string
	}{
		{nil, 130, "missing trusted colony/project/profile"},
		{w9Extra{missing: true}, 130, "missing required external facts"},
		{w9Extra{}, 513, "exceeds 512 pawns"},
	} {
		h, err := Open(context.Background(), Spec{Namespace: "guestmod", ProviderID: "guestmod.query", MemoryPages: 2, FuelPerCall: 1000000, QueryV2Source: tc.src}, selectedMiniGuest())
		if err != nil {
			t.Fatal(err)
		}
		h.currentView = w9View{tick: 2500, count: tc.count}
		h.currentMap = 0
		h.currentScoped = true
		req := make([]byte, 8)
		put32(req[4:], QueryVersionWorkFacts)
		if !h.mods[0].mem.Write(1024, req) {
			t.Fatal("request buffer")
		}
		stack := []uint64{1024, 4096}
		h.hostQueryV2(context.Background(), h.mods[0].inst, stack)
		if h.callErr == nil || !strings.Contains(h.callErr.Error(), tc.want) || uint32(stack[0]) != ^uint32(0) {
			t.Fatal("missing source accepted", h.callErr)
		}
		h.currentView = nil
		h.Close()
	}
}
