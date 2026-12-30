// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Retained for the legacy native-host command/query contract; port these
// checks to Silva rimworld typed imports before re-enabling.

package wasm

import (
	"context"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"testing"
)

// The selected native s1.work provider submits zero request IDs. Retain the
// guest's nonzero request ID until its ABI batch is validated, then emit
// native-compatible typed commands, without weakening ordinary Wasm commands.
func TestNativeWorkRequestIdentityIsScopedToSelectedS1Work(t *testing.T) {
	wire, err := encodeCommandBatchV2([]behavior.Command{{Kind: command.SetWorkPriority, Request: 7, Pawn: 1, Map: 0, MapSet: true, Work: command.WorkHaul, Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	b := largeNativeBatchGuest(wire, false)
	for _, legacy := range []bool{false, true} {
		spec := Spec{Namespace: "s1", ProviderID: "s1.work", NativeState: legacy, NativeZeroWorkRequests: legacy, MemoryPages: 4, FuelPerCall: 1000000, Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.ManageWorkPriorities}}
		h, err := Open(context.Background(), spec, b)
		if err != nil {
			t.Fatal(err)
		}
		p, err := h.OnDue(behavior.DueContext{Tick: 12000, MapID: 0, View: c0SelectedReadView{}})
		h.Close()
		if err != nil || len(p.Commands) != 1 {
			t.Fatal("native work ABI", p, err)
		}
		if c := p.Commands[0]; c.Kind != command.SetWorkPriority || (legacy && c.Request != 0) || (!legacy && c.Request != 7) {
			t.Fatal("wrong native request identity", c)
		}
	}
}
