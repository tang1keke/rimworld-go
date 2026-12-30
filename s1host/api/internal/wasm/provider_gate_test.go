// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"context"
	"os"
	"testing"

	"rimworld-go/api/internal/wasm/wasmrewrite"
)

// Exact W0 independently produced S1 policy guests. This probes actual Core
// adapter instantiation, not merely a standalone wasmrewrite.Prepare.
func TestCoreSelectedLargeGuestPrepareAndLoad(t *testing.T) {
	for _, path := range []string{
		"testdata/w0-candidate-v2-for-core-probe.wasm",
		"testdata/w0-c0b-exact-for-core-probe.wasm",
	} {
		t.Run(path[5:], func(t *testing.T) {
			b, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				t.Skip("W0 candidate fixture not installed in Core testdata")
			}
			if err != nil {
				t.Fatal(err)
			}
			out, err := wasmrewrite.Prepare(b, rewriteConfig())
			if err != nil {
				t.Fatalf("Prepare bytes=%d: %v", len(b), err)
			}
			t.Logf("actual W0 guest Prepare PASS input=%d rewritten=%d", len(b), len(out))
			h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "s1.colony_ai", StateVersion: 1, FuelPerCall: 1 << 29, MemoryPages: 256}, b)
			if err != nil {
				t.Fatalf("selected native host Load: %v", err)
			}
			defer h.Close()
			t.Logf("loaded actual W0 guest: stats=%+v", h.Stats())
		})
	}
}
