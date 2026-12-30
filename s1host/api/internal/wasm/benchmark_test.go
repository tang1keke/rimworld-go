// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"context"
	"fmt"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"testing"
)

// Isolated guest/host boundary cost, not native Game tick time or S1 policy.
func BenchmarkSelectedWasmHostBatchBoundary(b *testing.B) {
	for _, n := range []int{20, 50, 100} {
		b.Run(fmt.Sprintf("pawns_%d", n), func(b *testing.B) {
			cs := make([]behavior.Command, n)
			for i := range cs {
				cs[i] = behavior.Command{Kind: command.SetWorkPriority, Request: uint64(i + 1), Pawn: uint64(i + 1), MapSet: true, Map: 0, Work: command.WorkHaul, Count: 1}
			}
			wire, err := encodeCommandBatchV2(cs)
			if err != nil {
				b.Fatal(err)
			}
			spec := Spec{Namespace: "guestmod", ProviderID: "guestmod.batch", StateVersion: 1, MemoryPages: 4, FuelPerCall: 1000000, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.ManageWorkPriorities}}
			h, err := Open(context.Background(), spec, largeNativeBatchGuest(wire, false))
			if err != nil {
				b.Fatal(err)
			}
			defer h.Close()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				v := w9View{tick: uint64(300 + i), count: n}
				p, err := h.OnDue(behavior.DueContext{Tick: v.tick, MapID: 0, View: v})
				if err != nil || len(p.Commands) != n {
					b.Fatal("typed batch", err)
				}
			}
		})
	}
}
