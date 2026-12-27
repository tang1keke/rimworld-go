// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"context"
	"encoding/binary"
	"errors"
	"reflect"
	"strings"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

// Exercise the real metered Wasm VM. Its mutable counter stands for
// Guest live state; the actual query/receive/send/emit imports execute
// exactly as in the selected product. No host state injection on success.
func atomicCallbackGuest(t *testing.T, trapCommand, badUndo bool, statuses ...uint32) []byte {
	t.Helper()
	status := uint32(0)
	if len(statuses) != 0 {
		status = statuses[0]
	}
	return atomicCallbackGuestWithWake(t, trapCommand, badUndo, status, nil)
}

const scopedWakeTestPtr = 1<<20 + 2048

func atomicCallbackGuestWithWake(t *testing.T, trapCommand, badUndo bool, status uint32, wake []byte) []byte {
	t.Helper()
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(20, 20)
	for _, name := range []string{"external_send", "external_recv", "emit_batch"} {
		b.Import("rimworld", name, []byte{i, i}, []byte{i})
	}
	live := b.Global(i, true, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	mark := b.Global(i, true, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("callback_count", wasmtest.KindGlobal, live)
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	cmd, err := encodeCommandBatchV2([]behavior.Command{{Kind: command.SetWorkPriority, Request: 1, Pawn: 1, Map: 0, MapSet: true, Work: command.WorkType(1), Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	const cmdPtr = 1<<20 + 1024
	b.Data(cmdPtr, cmd)
	if wake != nil {
		b.Data(scopedWakeTestPtr, wake)
	}
	run := []byte{wasmtest.OpGlobalGet, byte(live), wasmtest.OpGlobalSet, byte(mark), wasmtest.OpGlobalGet, byte(live), wasmtest.OpI32Const, 1, wasmtest.OpI32Add, wasmtest.OpGlobalSet, byte(live)}
	run = append(run, c0Const(128)...)
	run = append(run, c0Const(16)...)
	run = append(run, wasmtest.OpCall, 1, wasmtest.OpDrop)
	run = append(run, c0Const(64)...)
	run = append(run, wasmtest.OpGlobalGet, byte(live), wasmtest.OpI32Store, 2, 0)
	run = append(run, c0Const(64)...)
	run = append(run, c0Const(4)...)
	run = append(run, wasmtest.OpCall, 0, wasmtest.OpDrop)
	run = append(run, c0Const(cmdPtr)...)
	run = append(run, c0Const(int64(len(cmd)))...)
	run = append(run, wasmtest.OpCall, 2, wasmtest.OpDrop)
	if trapCommand {
		run = append(run, wasmtest.OpLocalGet, 2, wasmtest.OpI32Const, byte(callCommand), wasmtest.OpI32Eq, wasmtest.OpIf, wasmtest.Empty, wasmtest.OpUnreachable, wasmtest.OpEnd)
	}
	run = append(run, c0Const(int64(int32(status)))...)
	run = append(run, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	undo := []byte{wasmtest.OpGlobalGet, byte(mark), wasmtest.OpGlobalSet, byte(live)}
	if badUndo {
		undo = append(undo, c0Const(64)...)
		undo = append(undo, c0Const(4)...)
		undo = append(undo, wasmtest.OpCall, 0, wasmtest.OpDrop)
	}
	undo = append(undo, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_rollback", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, undo...))
	return b.Bytes()
}

func atomicCallbackSpec(permit bool) Spec {
	caps := []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands}
	if permit {
		caps = append(caps, behavior.ManageWorkPriorities)
	}
	return Spec{Namespace: "s1", ProviderID: "s1.atomic", StateVersion: 1, MemoryPages: 20, FuelPerCall: 1 << 29,
		AtomicProviderCallbacks: true, ModCommands: true,
		ExternalFeeds: []scripting.ExternalFeedDeclaration{{Name: "s1.planner", MaxBytes: 1 << 20}},
		Capabilities:  caps, EveryTicks: 1}
}

func openAtomicCallback(t *testing.T, permit, trap, badUndo bool) (*Host, *behavior.Registry, behavior.ReadView, *game.Game) {
	t.Helper()
	h, err := Open(context.Background(), atomicCallbackSpec(permit), atomicCallbackGuest(t, trap, badUndo))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	for _, e := range []error{h.BindExternalColony("owner", "session"), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
		if e != nil {
			t.Fatal(e)
		}
	}
	g, _ := twoFounders(t)

	owner, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	r := behavior.NewRegistry()
	if err = r.Register(h); err != nil {
		t.Fatal(err)
	}
	return h, r, owner.ReadView(), g
}

func atomicLiveCount(h *Host) uint64 { return h.mods[0].inst.ExportedGlobal("callback_count").Get() }

func atomicSubmit(_ string, cs []behavior.Command) error {
	if len(cs) != 1 || cs[0].Kind != command.SetWorkPriority {
		return errors.New("unexpected proposal")
	}
	return nil
}

func TestAtomicSelectedCallbackNativeGateRollback(t *testing.T) {
	h, r, v, _ := openAtomicCallback(t, true, false, false)
	arrive := func(submit func(string, []behavior.Command) error) error {
		return r.ExternalArrival(h.spec.ProviderID, v.Tick(), v, submit)
	}
	if err := arrive(atomicSubmit); err != nil {
		t.Fatal(err)
	}
	out := h.DrainExternalRequests()
	if len(out) != 1 || out[0].RequestID != 1 || atomicLiveCount(h) != 1 {
		t.Fatal("initial commit")
	}
	req := out[0]
	if err := h.StageExternalInbound(w15InputFrom(req, v.Tick(), []byte{7, 8, 9}), false); err != nil {
		t.Fatal(err)
	}
	before, err := h.ExternalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	denied := errors.New("actual native submit refused")
	gateCalls := 0
	err = arrive(func(id string, cs []behavior.Command) error {
		gateCalls++
		if len(h.external.outbound) != 0 || len(h.external.waiting) != 1 || len(h.external.inbound) != 1 || len(h.external.staged) != 1 || len(h.external.seen) != 1 || h.external.nextID != 1 {
			t.Fatal("transport published before native gate")
		}
		return denied
	})
	if !errors.Is(err, denied) || gateCalls != 1 {
		t.Fatal(err, gateCalls)
	}
	after, err := h.ExternalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) || atomicLiveCount(h) != 1 || len(h.DrainExternalRequests()) != 0 || h.Stats()[0].Off {
		t.Fatal("rollback divergence")
	}
	if err = arrive(atomicSubmit); err != nil {
		t.Fatal(err)
	}
	out = h.DrainExternalRequests()
	if len(out) != 1 || out[0].RequestID != 2 || atomicLiveCount(h) != 2 || h.ExternalMemoryUsage().BufferedInbound != 0 {
		t.Fatal("retry did not commit exactly once")
	}
}

func TestAtomicSelectedCallbackCapabilityAndHostRefusal(t *testing.T) {
	t.Run("native-capability", func(t *testing.T) {
		h, r, v, _ := openAtomicCallback(t, false, false, false)

		err := r.ExternalArrival(h.spec.ProviderID, v.Tick(), v, func(string, []behavior.Command) error { t.Fatal("denied command reached submit"); return nil })
		if err == nil || !strings.Contains(err.Error(), "capability denied") || atomicLiveCount(h) != 0 || len(h.DrainExternalRequests()) != 0 || h.Stats()[0].Off {
			t.Fatalf("capability rejection: %v count=%d", err, atomicLiveCount(h))
		}
	})
	t.Run("status-zero-command-payload-not-read", func(t *testing.T) {
		h, _, v, _ := openAtomicCallback(t, true, false, false)

		// rgo_run returns success, but Host rejects the authorized RGOM
		// because this actual fixture did not fetch its payload.
		_, err := h.HandleCommand(v, nil, 1, []byte("{}"))
		if err == nil || !strings.Contains(err.Error(), "did not consume") || atomicLiveCount(h) != 0 || len(h.DrainExternalRequests()) != 0 || h.Stats()[0].Off {
			t.Fatalf("post-status0 rejection: %v count=%d", err, atomicLiveCount(h))
		}

		if _, err = h.OnExternalArrival(v); err != nil || atomicLiveCount(h) != 1 || len(h.DrainExternalRequests()) != 1 {
			t.Fatal("same-K recovery", err)
		}
	})
}

func TestAtomicSelectedCallbackTerminalTrapRetainsPriorCommit(t *testing.T) {
	h, _, v, _ := openAtomicCallback(t, true, true, false)

	if _, err := h.OnExternalArrival(v); err != nil {
		t.Fatal(err)
	}
	before, err := h.ExternalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}

	_, err = h.HandleCommand(v, nil, 1, []byte("{}"))
	if err == nil || !h.Stats()[0].Off || h.ExternalFeedError() == nil {
		t.Fatal("trap not terminal", err)
	}
	if !reflect.DeepEqual(h.PendingExternal(), []scripting.ExternalRequest{before.Pending[0].Request}) || h.ExternalMemoryUsage().StagedRequests != 0 || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("trap discarded prior commit or published speculative transport")
	}
	if _, err = h.ExternalCheckpoint(); err == nil {
		t.Fatal("terminal Host checkpoint accepted")
	}

}

func TestAtomicSelectedCallbackRollbackImportsDenied(t *testing.T) {
	h, r, v, _ := openAtomicCallback(t, true, false, true)

	err := r.ExternalArrival(h.spec.ProviderID, v.Tick(), v, func(string, []behavior.Command) error { return errors.New("refused") })
	if err == nil || !strings.Contains(err.Error(), "import forbidden during callback rollback") || !h.Stats()[0].Off || h.ExternalFeedError() == nil || len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("rollback import escape or silent failure", err)
	}
}

func TestAtomicSelectedCallbackOptInRequiresExport(t *testing.T) {
	spec := atomicCallbackSpec(true)
	if h, err := Open(context.Background(), spec, feedActiveGuest()); err == nil {
		h.Close()
		t.Fatal("old pin accepted as atomic")
	}
	spec.AtomicProviderCallbacks = false
	h, err := Open(context.Background(), spec, feedActiveGuest())
	if err != nil {
		t.Fatal("legacy pin refused", err)
	}
	h.Close()
}

func TestAtomicSelectedCallbackNativeWriterDoesNotCreateAdmissionProof(t *testing.T) {
	h, _, v, g := openAtomicCallback(t, true, false, false)
	if err := h.BeginCallback(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.OnExternalArrival(v); err != nil {
		t.Fatal(err)
	}
	if h.atomicPending == nil {
		t.Fatal("missing normal callback transaction")
	}
	if why := applyNow(g, behavior.Command{Kind: command.DraftPawn, Pawn: uint64(g.Colonists()[0].ID), Enabled: true}); why != "" {
		t.Fatal(why)
	}
	gateCalls := 0
	err := h.FinishCallback(true, func() error { gateCalls++; return nil })
	if err != nil || gateCalls != 1 || atomicLiveCount(h) != 1 || len(h.DrainExternalRequests()) != 1 {
		t.Fatalf("native writer incorrectly vetoed ordinary gate: %v %d", err, gateCalls)
	}

}

// An unapproved feed is not a failed lease. A revoked or missed-input
// Host is terminal even when the Guest makes no successful feed import.
func TestAtomicCallbackUsesExistingFailureFenceWithoutSuccessfulFeedImport(t *testing.T) {
	for _, mode := range []string{"unapproved", "revoked-before", "revoked-during", "missed-replay-input"} {
		t.Run(mode, func(t *testing.T) {
			h, err := Open(context.Background(), atomicCallbackSpec(true), atomicCallbackGuest(t, false, false))
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if err = h.BindExternalColony("owner", "session"); err != nil {
				t.Fatal(err)
			}
			g := game.NewColony(game.Config{Seed: 20261120, Width: 64, Height: 64})
			runner, err := attachModules(g)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "missed-replay-input" {
				if err = h.EnableExternalReplay("owner", "session"); err != nil {
					t.Fatal(err)
				}
				if err = h.ApproveExternalReplayFeed("s1.planner"); err != nil {
					t.Fatal(err)
				}
				e := scripting.ExternalInbound{Tick: uint64(g.Tick()), ModuleID: "s1", FeedName: "s1.planner", OwnerID: "owner", SessionID: "session", RequestID: 3, Sequence: 3, InboundBytes: []byte("original")}
				if err = h.StageExternalInbound(e, true); err != nil {
					t.Fatal(err)
				}
				g.Step(1)
			} else {
				if err = h.RegisterExternalFeed("s1.planner"); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "revoked-before" {
				if err = h.RevokeExternalFeed("s1.planner"); err != nil {
					t.Fatal(err)
				}
			}
			view := runner.ReadView()
			beforeCalls := h.Stats()[0].Calls
			if err = h.BeginCallback(); err != nil {
				t.Fatal(err)
			}
			proposal, err := h.OnDue(behavior.DueContext{MapID: 0, Tick: view.Tick(), View: view})
			if mode == "revoked-before" || mode == "missed-replay-input" {
				if err == nil || len(proposal.Commands) != 0 || h.Stats()[0].Calls != beforeCalls || atomicLiveCount(h) != 0 {
					t.Fatal("failed Host executed Guest callback", proposal, err)
				}
				if err = h.FinishCallback(false, nil); err != nil {
					t.Fatal(err)
				}
				if h.ExternalFeedError() == nil {
					t.Fatal("terminal failure disappeared")
				}
				if _, err = h.ExternalCheckpoint(); err == nil {
					t.Fatal("terminal Host checkpointed")
				}
				return
			}
			if err != nil || len(proposal.Commands) != 1 || proposal.Commands[0].Kind != command.SetWorkPriority || atomicLiveCount(h) != 1 {
				t.Fatal("unapproved native-only callback did not stage its actual command", proposal, err)
			}
			if h.ExternalMemoryUsage().ReservedBytes != 0 || h.Stats()[0].External.SendBytes != 0 || h.Stats()[0].External.RecvBytes != 0 {
				t.Fatal("fixture unexpectedly used a successful feed import")
			}
			if mode == "revoked-during" {
				if err = h.RevokeExternalFeed("s1.planner"); err != nil {
					t.Fatal(err)
				}
			}
			submits := 0
			err = h.FinishCallback(true, func() error { submits++; return nil })
			if mode == "unapproved" {
				if err != nil || submits != 1 || atomicLiveCount(h) != 1 {
					t.Fatal("no grant incorrectly treated as failed lease", err, submits)
				}
			} else {
				if err == nil || submits != 0 || atomicLiveCount(h) != 0 || h.ExternalFeedError() == nil {
					t.Fatal("revoke between Wasm and native gate failed to roll back", err, submits)
				}
				if _, err = h.ExternalCheckpoint(); err == nil {
					t.Fatal("revoked Host checkpointed")
				}
			}
			if len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
				t.Fatal("terminal/no-grant callback published transport")
			}
		})
	}
}

func TestTrustedObservationWakeCommitsOnlyWithNativeGate(t *testing.T) {
	spec := atomicCallbackSpec(true)
	spec.EveryTicks = 0
	spec.Cadences = []behavior.Cadence{{Name: "observe", Scope: behavior.ScopeMap, Interval: 1}}
	spec.Limits = Options{
		ContextStateLimit:   true,
		ObservationPageRows: 4096, ObservationPageBytes: 8 << 20,
		ObservationWorkPerTick: 4096, ObservationReplyBytesPerTick: 32 << 20,
		ObservationImportsPerTick: 128,
	}
	h, err := Open(context.Background(), spec, atomicCallbackGuest(t, false, false, 0x80000000|2500))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, e := range []error{h.BindExternalColony("owner", "session"), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
		if e != nil {
			t.Fatal(e)
		}
	}
	g, _ := twoFounders(t)
	owner, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	r := behavior.NewRegistry()
	if err = r.Register(h); err != nil {
		t.Fatal(err)
	}
	v := owner.ReadView()
	k := v.Tick()
	denied := errors.New("actual native submit refused")
	if err := r.ExternalArrival(spec.ProviderID, k, v, func(string, []behavior.Command) error { return denied }); !errors.Is(err, denied) {
		t.Fatal(err)
	}
	if !r.CadenceReady(spec.ProviderID, "observe", k) || atomicLiveCount(h) != 0 || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("rejected callback committed hint or guest state")
	}
	if err := r.ExternalArrival(spec.ProviderID, k, v, atomicSubmit); err != nil {
		t.Fatal(err)
	}
	if r.CadenceReady(spec.ProviderID, "observe", k+2499) || !r.CadenceReady(spec.ProviderID, "observe", k+2500) || atomicLiveCount(h) != 1 {
		t.Fatal("committed deadline was not honored exactly")
	}
	out := h.DrainExternalRequests()
	if len(out) != 1 {
		t.Fatal(out)
	}
	if err := h.StageExternalInbound(w15InputFrom(out[0], k, []byte{7}), false); err != nil {
		t.Fatal(err)
	}
	if !r.CadenceReady(spec.ProviderID, "observe", k) {
		t.Fatal("inbound hidden by quiet wake")
	}
	if err := r.ExternalArrival(spec.ProviderID, k, v, atomicSubmit); err != nil {
		t.Fatal(err)
	}
	if r.CadenceReady(spec.ProviderID, "observe", k) {
		t.Fatal("quiet hint not restored after consuming inbound")
	}
	if err := h.RevokeExternalFeed("s1.planner"); err != nil {
		t.Fatal(err)
	}
	if !r.CadenceReady(spec.ProviderID, "observe", k) {
		t.Fatal("revocation hidden by quiet wake")
	}
}

func TestTrustedScopedObservationWakeCommitsOnlyWithNativeGate(t *testing.T) {
	spec := atomicCallbackSpec(true)
	spec.EveryTicks = 0
	spec.Cadences = []behavior.Cadence{{Name: "observe", Scope: behavior.ScopeMap, Interval: 1}}
	spec.Limits = Options{
		ContextStateLimit: true, ScopedObservationWake: true,
		ObservationPageRows: 4096, ObservationPageBytes: 8 << 20,
		ObservationWorkPerTick: 4096, ObservationReplyBytesPerTick: 32 << 20,
		ObservationImportsPerTick: 128,
	}
	g, _ := twoFounders(t)
	other, ok := game.DevOpenMap(g, 5)
	if !ok || other == 0 {
		t.Fatal("expected second Native map")
	}
	owner, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	v := owner.ReadView()
	k := v.Tick()
	packet := make([]byte, 20)
	copy(packet, "RGOW")
	binary.LittleEndian.PutUint32(packet[4:], 1)
	binary.LittleEndian.PutUint64(packet[8:], k+2500)
	binary.LittleEndian.PutUint32(packet[16:], uint32(other))
	h, err := Open(context.Background(), spec, atomicCallbackGuestWithWake(t, false, false, 0xc0000000|scopedWakeTestPtr, packet))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for _, e := range []error{h.BindExternalColony("owner", "session"), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
		if e != nil {
			t.Fatal(e)
		}
	}
	r := behavior.NewRegistry()
	if err := r.Register(h); err != nil {
		t.Fatal(err)
	}
	ready := func(tick uint64, id uint32) bool {
		return r.CadenceMapReady(spec.ProviderID, "observe", tick, id)
	}
	denied := errors.New("actual native submit refused")
	if err := r.ExternalArrival(spec.ProviderID, k, v, func(string, []behavior.Command) error { return denied }); !errors.Is(err, denied) {
		t.Fatal(err)
	}
	if !ready(k, 0) || !ready(k, uint32(other)) || atomicLiveCount(h) != 0 || len(h.DrainExternalRequests()) != 0 {
		t.Fatal("rejected callback committed scoped wake or guest state")
	}
	if err := r.ExternalArrival(spec.ProviderID, k, v, atomicSubmit); err != nil {
		t.Fatal(err)
	}
	if r.CadenceReady(spec.ProviderID, "observe", k+2499) || ready(k+2500, 0) || !ready(k+2500, uint32(other)) || !ready(k+2501, 0) || atomicLiveCount(h) != 1 {
		t.Fatal("scoped deadline, map isolation, or conservative overdue wake lost")
	}
	out := h.DrainExternalRequests()
	if len(out) != 1 {
		t.Fatal(out)
	}
	if err := h.StageExternalInbound(w15InputFrom(out[0], k, []byte{7}), false); err != nil {
		t.Fatal(err)
	}
	if !ready(k, 0) || !ready(k, uint32(other)) {
		t.Fatal("inbound hidden by scoped wake")
	}
	if err := r.ExternalArrival(spec.ProviderID, k, v, atomicSubmit); err != nil {
		t.Fatal(err)
	}
	if ready(k, 0) || ready(k, uint32(other)) {
		t.Fatal("scoped quiet hint not restored")
	}
	if err := h.RevokeExternalFeed("s1.planner"); err != nil {
		t.Fatal(err)
	}
	if !ready(k, 0) || !ready(k, uint32(other)) {
		t.Fatal("revocation hidden by scoped wake")
	}
}
