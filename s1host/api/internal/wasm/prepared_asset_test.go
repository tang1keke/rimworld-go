// SPDX-License-Identifier: GPL-3.0-only
package wasm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/pkg/behavior"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const preparedPath = "scripts/test.prepared.wasm"

func TestPreparedAssetIndependentHostLifecycle(t *testing.T) {
	for _, engine := range []Engine{Compiler, Interpreter} {
		t.Run(fmt.Sprint(engine), func(t *testing.T) {
			ctx := context.Background()
			opts := Options{Engine: engine, Fuel: 1 << 29, MaxPages: 2}
			code := selectedMiniGuest()
			spec := Spec{Namespace: "test", ProviderID: "test.prepared", Limits: opts, StateVersion: 1}
			p, err := PrepareAsset(ctx, opts, code)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			ordinary, err := Open(ctx, spec, code)
			if err != nil {
				t.Fatal(err)
			}
			defer ordinary.Close()
			// Prepared code cannot alias mutable caller input.
			clear(code)
			makeHost := func() *Host {
				t.Helper()
				h, err := OpenPrepared(ctx, spec, p)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = h.Close() })
				if h.compiles != 1 {
					t.Fatalf("store-local compiled handle count %d", h.compiles)
				}
				return h
			}
			a, b := makeHost(), makeHost()
			snapshot := func(h *Host) []byte {
				t.Helper()
				out, err := h.Save("test", preparedPath)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			initial := snapshot(ordinary)
			if !bytes.Equal(initial, snapshot(a)) || !bytes.Equal(initial, snapshot(b)) {
				t.Fatal("initial state differs")
			}
			changed := bytes.Clone(initial)
			changed[blobHeader] = 0x77
			if err := a.Load("test", preparedPath, changed); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(snapshot(a), changed) || !bytes.Equal(snapshot(b), initial) {
				t.Fatal("shared state or host import closure")
			}
			if _, ok := a.mods[0].mem.Grow(1); !ok {
				t.Fatal("growth")
			}
			if b.mods[0].mem.Size() != 65536 {
				t.Fatal("shared linear memory")
			}
			for _, h := range []*Host{ordinary, a, b} {
				if _, err := h.OnDue(behavior.DueContext{MapID: 0, View: c0SelectedReadView{}}); err != nil {
					t.Fatal(err)
				}
			}
			if a.LastFuelUsed() != ordinary.LastFuelUsed() || b.LastFuelUsed() != ordinary.LastFuelUsed() {
				t.Fatal("metering differs")
			}
			old := b.LastFuelUsed()
			before := b.Stats()
			if !bytes.Equal(snapshot(b), initial) || !reflect.DeepEqual(b.Stats(), before) || b.LastFuelUsed() != old {
				t.Fatal("export changed live state")
			}
			a.Reset()
			if a.compiles != 1 || a.mods[0].mem.Size() != 65536 || !bytes.Equal(snapshot(a), initial) {
				t.Fatal("reset compiled or reused memory")
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
			if a.rt != nil || a.mods != nil || a.prepared != nil {
				t.Fatal("closed prepared Host retained store or memory")
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
			// Reopen after earlier hosts close, and after retirement
			// (already living hosts must still execute/save correctly).
			c := makeHost()
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenPrepared(ctx, spec, p); err == nil {
				t.Fatal("retired asset reopened")
			}
			if p.users != 2 || p.cache == nil {
				t.Fatal("retirement released live code")
			}
			if !bytes.Equal(snapshot(b), initial) || !bytes.Equal(snapshot(c), initial) {
				t.Fatal("retired live code unavailable")
			}
			if err := b.Close(); err != nil {
				t.Fatal(err)
			}
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			if p.users != 0 || p.cache != nil || p.anchor != nil {
				t.Fatal("compiled lifecycle not released")
			}
		})
	}
}

// A rejected oversized asset must not allocate a second copy or build a runtime.
func TestPreparedAssetOversizeRejectedBeforeCopy(t *testing.T) {
	input := make([]byte, 4<<20)
	opts := Options{MaxWasmBytes: 128}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	p, err := PrepareAsset(context.Background(), opts, input)
	runtime.ReadMemStats(&after)
	if p != nil || err == nil || !strings.Contains(err.Error(), "module is 4194304 bytes, at most 128") {
		t.Fatalf("unexpected size rejection: %v", err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated >= uint64(len(input)) {
		t.Fatalf("oversized input copied before rejection: allocated %d bytes", allocated)
	}
}

func TestPreparedAssetStrictBudgetsAndNoGrant(t *testing.T) {
	ctx := context.Background()
	spec := explicitBudgetSpec()
	opts := spec.Limits
	opts.Fuel = uint64(spec.FuelPerCall)
	code := budgetGuest(8, 16, 70<<10, 4096)
	p, err := PrepareAsset(ctx, opts, code)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := PrepareAsset(ctx, Options{}, code); err == nil {
		t.Fatal("ordinary validation bypassed")
	}
	for _, edit := range []func(*Spec){
		func(s *Spec) { s.Limits = Options{} },
		func(s *Spec) { s.MemoryPages = 256 },
		func(s *Spec) { s.FuelPerCall-- },
		func(s *Spec) { s.Limits.MaxBody-- },
		func(s *Spec) { s.Limits.Engine = Interpreter },
		func(s *Spec) { s.Limits.MaxStateBytes-- },
		func(s *Spec) { s.Limits.MaxExternalPendingBytes-- },
		func(s *Spec) { s.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "bad", MaxBytes: 1 << 31}} },
		func(s *Spec) { s.AtomicProviderCallbacks = true },
	} {
		bad := spec
		edit(&bad)
		if h, err := OpenPrepared(ctx, bad, p); err == nil {
			h.Close()
			t.Fatal("wrong spec accepted")
		}
	}
	if p.users != 0 {
		t.Fatal("invalid opens acquired code")
	}
	spec.ExternalFeeds = []scripting.ExternalFeedDeclaration{{Name: "feed.test", MaxBytes: 16}}
	a, err := OpenPrepared(ctx, spec, p)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := OpenPrepared(ctx, spec, p)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, err := range []error{a.BindExternalColony("A", "session-A"), a.RegisterExternalFeed("feed.test"), a.ApproveExternalFeed("feed.test")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.OnDue(behavior.DueContext{MapID: 0, View: c0SelectedReadView{}}); err != nil {
		t.Fatal(err)
	}
	if len(a.external.outbound) != 1 || len(b.external.outbound) != 0 {
		t.Fatal("host import owner leaked")
	}
	// The other instance has the same declaration, but no approval.
	if _, err := b.OnDue(behavior.DueContext{MapID: 0, View: c0SelectedReadView{}}); err != nil {
		t.Fatal(err)
	}
	if len(b.external.outbound) != 0 || b.Stats()[0].External.SendDenied == 0 || a.Stats()[0].External.SendDenied != 0 {
		t.Fatal("grant shared across hosts")
	}
	if a.LastFuelUsed() == 0 || b.LastFuelUsed() == 0 {
		t.Fatal("unmetered execution")
	}
	if _, err := PrepareAsset(ctx, opts, []byte("not wasm")); err == nil {
		t.Fatal("malformed asset")
	}
	if _, err := PrepareAsset(ctx, opts, crasher(t)); err == nil {
		t.Fatal("original validation panic allowed")
	}
	// A valid Wasm file still fails normal host binding if its selected
	// ABI promises a rollback export it does not contain.
	bad := spec

	bad.AtomicProviderCallbacks = true
	if h, err := OpenPrepared(ctx, bad, p); err == nil {
		h.Close()
		t.Fatal("missing rollback accepted")
	} else if !strings.Contains(err.Error(), "rollback") {
		t.Fatal(err)
	}
	if p.users != 2 {
		t.Fatal("failed binding leaked compile ref")
	}
}

func TestPreparedAssetConcurrentIndependentStores(t *testing.T) {
	ctx := context.Background()
	opts := Options{Fuel: 1 << 29, MaxPages: 2}
	p, err := PrepareAsset(ctx, opts, selectedMiniGuest())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			h, err := OpenPrepared(ctx, Spec{Namespace: "test", ProviderID: "test.prepared", Limits: opts}, p)
			if err != nil {
				errs <- err
				return
			}
			defer h.Close()
			state, err := h.Save("test", preparedPath)
			if err != nil {
				errs <- err
				return
			}
			state[blobHeader] = byte(i + 10)
			if err = h.Load("test", preparedPath, state); err != nil {
				errs <- err
				return
			}
			got, err := h.Save("test", preparedPath)
			if err != nil || !bytes.Equal(got, state) {
				errs <- fmt.Errorf("store %d state mismatch: %v", i, err)
				return
			}
			if _, err = h.OnDue(behavior.DueContext{MapID: 0, View: c0SelectedReadView{}}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if p.users != 0 {
		t.Fatal("closed stores leaked references")
	}
}

func TestPreparedAssetAtomicNativeGateIsolation(t *testing.T) {
	ctx := context.Background()
	allow := atomicCallbackSpec(true)
	opts := allow.Limits
	opts.Fuel = uint64(allow.FuelPerCall)
	opts.MaxPages = allow.MemoryPages
	p, err := PrepareAsset(ctx, opts, atomicCallbackGuest(t, false, false))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	open := func(owner string, spec Spec) (*Host, *behavior.Registry, behavior.ReadView) {
		t.Helper()
		h, err := OpenPrepared(ctx, spec, p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = h.Close() })
		for _, err := range []error{h.BindExternalColony(owner, "session-"+owner), h.RegisterExternalFeed("s1.planner"), h.ApproveExternalFeed("s1.planner")} {
			if err != nil {
				t.Fatal(err)
			}
		}
		g, _ := twoFounders(t)

		r, err := attachModules(g)
		if err != nil {
			t.Fatal(err)
		}
		reg := behavior.NewRegistry()
		if err := reg.Register(h); err != nil {
			t.Fatal(err)
		}
		return h, reg, r.ReadView()
	}
	a, ar, av := open("A", allow)
	b, br, bv := open("B", allow)
	c, cr, cv := open("C", atomicCallbackSpec(false))
	arrive := func(h *Host, r *behavior.Registry, v behavior.ReadView, submit func(string, []behavior.Command) error) error {

		return r.ExternalArrival(h.spec.ProviderID, v.Tick(), v, submit)
	}
	if err := arrive(a, ar, av, atomicSubmit); err != nil {
		t.Fatal(err)
	}
	out := a.DrainExternalRequests()
	if len(out) != 1 || out[0].OwnerID != "A" || out[0].RequestID != 1 || atomicLiveCount(a) != 1 {
		t.Fatal("A request owner")
	}
	reject := errors.New("native admission refused")
	if err := arrive(b, br, bv, func(string, []behavior.Command) error { return reject }); !errors.Is(err, reject) {
		t.Fatalf("rollback: %v", err)
	}
	if atomicLiveCount(b) != 0 || len(b.DrainExternalRequests()) != 0 || atomicLiveCount(a) != 1 {
		t.Fatal("rollback leaked across stores")
	}
	if err := arrive(c, cr, cv, func(string, []behavior.Command) error { t.Fatal("capability denied reached submit"); return nil }); err == nil || !strings.Contains(err.Error(), "capability denied") {
		t.Fatalf("capability: %v", err)
	}
	if atomicLiveCount(c) != 0 || len(c.DrainExternalRequests()) != 0 {
		t.Fatal("foreign grant")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := arrive(b, br, bv, atomicSubmit); err != nil {
		t.Fatal(err)
	}
	out = b.DrainExternalRequests()
	if len(out) != 1 || out[0].OwnerID != "B" || out[0].RequestID != 1 || atomicLiveCount(b) != 1 {
		t.Fatal("B accepted retry")
	}
}
