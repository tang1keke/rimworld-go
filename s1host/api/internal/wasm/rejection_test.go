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

// The real Registry owns atomic command submission and command.result receipts.
func TestRegistryRejectsCapabilityInvalidABIAndFuelWithReceipts(t *testing.T) {
	for _, mode := range []string{"capability", "malformed", "fuel"} {
		t.Run(mode, func(t *testing.T) {
			wire, err := encodeCommandBatchV2([]behavior.Command{{Kind: command.SetWorkPriority, MapSet: true, Pawn: 1, Request: 9, Work: command.WorkHaul, Count: 1}})
			if err != nil {
				t.Fatal(err)
			}
			if mode == "malformed" {
				wire[0] = 0
			}
			h, err := Open(context.Background(), atomicCallbackSpec(mode != "capability"), largeNativeBatchGuest(wire, false))
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if mode == "fuel" {
				h.opts.Fuel = 1
			}
			r := behavior.NewRegistry()
			if err := r.Register(h); err != nil {
				t.Fatal(err)
			}
			submissions, rejects := 0, 0
			r.OnReject = func(_ string, c behavior.Command, why string) {
				if c.Request == 9 && why == "capability_denied" {
					rejects++
				}
			}
			err = r.ExternalArrival(h.Manifest().ID, 9, w9View{tick: 9, count: 20}, func(_ string, cs []behavior.Command) error { submissions += len(cs); return nil })
			if err == nil || submissions != 0 || len(r.Failures()) == 0 {
				t.Fatalf("rejection lost: %v, submitted=%d", err, submissions)
			}
			if mode == "capability" && rejects != 1 {
				t.Fatalf("capability receipt lost: %d", rejects)
			}
		})
	}
}

func TestNativeRegistryAtomic128CommandsAndRejectedMalformedBatch(t *testing.T) {
	cs := make([]behavior.Command, 128)
	for i := range cs {
		cs[i] = behavior.Command{Kind: command.SetWorkPriority, MapSet: true, Pawn: uint64(i + 1), Request: uint64(i + 1), Work: command.WorkHaul, Count: 1}
	}
	wire, err := encodeCommandBatchV2(cs)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []bool{false, true} {
		payload := append([]byte(nil), wire...)
		if bad {
			payload = payload[:len(payload)-1]
		}
		h, err := Open(context.Background(), atomicCallbackSpec(true), largeNativeBatchGuest(payload, false))
		if err != nil {
			t.Fatal(err)
		}
		r := behavior.NewRegistry()
		if err := r.Register(h); err != nil {
			t.Fatal(err)
		}
		var submitted []behavior.Command
		err = r.ExternalArrival(h.Manifest().ID, 9, w9View{tick: 9, count: 128}, func(_ string, cs []behavior.Command) error { submitted = append(submitted, cs...); return nil })
		h.Close()
		if bad {
			if err == nil || len(submitted) != 0 {
				t.Fatalf("partial batch accepted: %v %d", err, len(submitted))
			}
			continue
		}
		if err != nil || len(submitted) != 128 {
			t.Fatalf("batch failed: %v %d", err, len(submitted))
		}
		for i, c := range submitted {
			if c.Pawn != uint64(i+1) || c.Request != uint64(i+1) || c.Kind != command.SetWorkPriority {
				t.Fatalf("batch command %d corrupted", i)
			}
		}
	}
}
