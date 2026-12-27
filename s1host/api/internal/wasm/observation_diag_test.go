package wasm

import (
	"context"
	"testing"

	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/diag"
)

// Use a metered Wasm import, not a direct call to the diagnostic implementation.
func observationDiagnosticGuest(length int64) []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	fn := b.Import("rimworld", "observation_diag", []byte{i, i, i, i}, nil)
	b.Data(128, []byte("observation.read_attempt tick=1"))
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	var run []byte
	for _, n := range []int64{128, length, 0, 0} {
		run = append(run, c0Const(n)...)
	}
	run = append(run, wasmtest.OpCall, byte(fn), wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	for _, name := range []string{"rgo_export", "rgo_import", "rgo_rollback", "rgo_reset_transport"} {
		b.Export(name, wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	}
	return b.Bytes()
}

func TestObservationDiagnosticImportFence(t *testing.T) {
	spec := atomicCallbackSpec(true)
	spec.MemoryPages = 2
	raw := observationDiagnosticGuest(31)
	deny := func(s Spec) {
		t.Helper()
		h, err := Open(context.Background(), s, raw)
		if err == nil {
			h.Close()
			t.Fatal("ungranted diagnostic import accepted")
		}
	}
	deny(spec)
	spec.Limits.ObservationDiagnostics = true
	deny(spec)
	spec.Limits.ContextStateLimit = true
	spec.Limits.ScopedObservationWake = true
	spec.Limits.ObservationPageRows = 4096
	spec.Limits.ObservationPageBytes = 8 << 20
	spec.Limits.ObservationWorkPerTick = 4096
	spec.Limits.ObservationReplyBytesPerTick = 32 << 20
	spec.Limits.ObservationImportsPerTick = 128
	if !diag.Enabled {
		deny(spec)
		return
	}
	unselected := spec
	unselected.AtomicProviderCallbacks = false
	deny(unselected)
	for _, test := range []struct {
		length    int64
		wantError bool
	}{{31, false}, {2049, true}} {
		h, err := Open(context.Background(), spec, observationDiagnosticGuest(test.length))
		if err != nil {
			t.Fatal(err)
		}
		if err = h.BeginCallback(); err != nil {
			h.Close()
			t.Fatal(err)
		}
		_, err = h.OnDue(behavior.DueContext{MapID: 0, Tick: 1, View: w9View{tick: 1, count: 1}})
		if (err != nil) != test.wantError {
			h.Close()
			t.Fatalf("diagnostic length=%d err=%v", test.length, err)
		}
		if !test.wantError {
			if err = h.FinishCallback(true, func() error { return nil }); err != nil {
				h.Close()
				t.Fatal(err)
			}
		}
		h.Close()
	}
}
