// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"context"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
)

func TestW15CRuntimeModStatisticsRealInputAndShortReceive(t *testing.T) {
	payload := w15Payload(90017)
	h := w15OpenLarge(t, w15LargeSpec("third.party.feed", 0), w15LargeGuest(t, payload), false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	sent := h.DrainExternalRequests()
	if len(sent) != 1 || !bytes.Equal(sent[0].OutboundBytes, payload) {
		t.Fatalf("selected runtime did not transfer original Guest bytes: sent=%d", len(sent))
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	k := s.Tick()
	response := bytes.Clone(payload)
	for i := range response {
		response[i] ^= 0x55
	}
	if err := h.StageExternalInbound(w15InputFrom(sent[0], k, response), false); err != nil {
		t.Fatal(err)
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	st := h.Stats()[0]
	data := st.External
	if st.Plugin != "guestmod" || st.File != "scripts/guestmod.external.wasm" || st.Off ||
		data.SendCalls != 1 || data.SendBytes != uint64(len(payload)) ||
		data.SendAttemptBytes != uint64(len(payload)) || data.SendDenied != 0 ||
		data.RecvCalls != 4 || data.RecvShort != 1 || data.RecvDenied != 0 ||
		data.RecvBytes != uint64(len(response)) || data.RecvCapacityBytes != 3*(64<<10)+uint64(len(response)) {
		t.Fatalf("not original per-Guest import call/copy/short/denial accounting: %+v", st)
	}
	expected := scripting.ExternalImportFuel(uint32(len(payload))) +
		4*scripting.ExternalImportBaseFuel +
		scripting.ExternalImportWordFuel(64<<10) +
		scripting.ExternalImportWordFuel(uint32(len(response)))
	if data.ChargedFuel != expected {
		t.Fatalf("runtime under/overcharging original Guest I/O: got=%d want=%d stats=%+v", data.ChargedFuel, expected, data)
	}
	if data.TransactionRollbacks != 0 || data.RolledBackSendBytes != 0 {
		t.Fatalf("accepted staged request counted as failure: %+v", data)
	}
	if len(h.PendingExternal()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatal("successful copy failed to consume original K-tick input")
	}
	t.Logf("W15_C_REAL_RGO_MOD_IMPORT_STATS_PASS Send=%dB Recv=%dB Calls=%d/%d Short=%d Denied=0 ChargedFuel=%d K=%d", data.SendBytes, data.RecvBytes, data.SendCalls, data.RecvCalls, data.RecvShort, data.ChargedFuel, k)
}

func TestW15CRuntimeUnapprovedAndMalformedPointerBillFuel(t *testing.T) {
	h, err := Open(context.Background(), externalDemoSpec(), externalDummyGuest(t))
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.BindExternalColony("ownerA", "sessionA"); err != nil {
		t.Fatal(err)
	}
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	deny := h.Stats()[0].External
	if deny.SendCalls != 1 || deny.RecvCalls != 1 || deny.SendDenied != 1 ||
		deny.RecvDenied != 0 || deny.SendAttemptBytes != 3 || deny.SendBytes != 0 ||
		deny.RecvBytes != 0 || deny.RecvCapacityBytes != 64 ||
		deny.ChargedFuel != scripting.ExternalImportFuel(3)+scripting.ExternalImportBaseFuel ||
		len(h.DrainExternalRequests()) != 0 {
		t.Fatalf("unapproved Guest got free CPU or leaked bytes: %+v", deny)
	}
	bad := openExternalDummy(t, externalDummyGuestWithWasmPointers(t, 1<<28, 64), false)
	bs := externalReplayNew(t, bad)
	if err := bs.Step(1); err != nil {
		t.Fatal(err)
	}
	m := bad.Stats()[0]
	if !m.Off || m.External.SendCalls != 1 || m.External.SendDenied != 1 ||
		m.External.ChargedFuel < scripting.ExternalImportFuel(3) ||
		len(bad.DrainExternalRequests()) != 0 {
		t.Fatalf("invalid guest pointer granted free import or sent data: %+v", m)
	}
	t.Logf("W15_C_DENIED_AND_MALFORMED_SILVA_CALLS_COST_FUEL_PASS deniedFuel=%d pointerFuel=%d grants=0", deny.ChargedFuel, m.External.ChargedFuel)
}

func TestW15CRuntimeTransactionRollbackCountsOriginalBytes(t *testing.T) {
	payload := w15Payload(1 << 20)
	h := w15OpenLarge(t, w15LargeSpec("third.party.feed", 0), w15FloodGuest(t, 4, payload, true), false)
	s := externalReplayNew(t, h)
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	st := h.Stats()[0]
	if !st.Off || st.External.SendCalls == 0 || st.External.SendBytes == 0 ||
		st.External.TransactionRollbacks != 1 || st.External.RolledBackSendBytes == 0 ||
		st.External.ChargedFuel < scripting.ExternalImportFuel(1<<20) ||
		len(h.DrainExternalRequests()) != 0 || h.ExternalMemoryUsage().ReservedBytes != 0 {
		t.Fatalf("speculative original Wasm source bytes leaked through aborted callback: %+v memory=%+v", st, h.ExternalMemoryUsage())
	}
	t.Logf("W15_C_ROLLBACK_NO_PUBLISHED_MOD_SEND_PASS attempts=%d acceptedImportBytes=%d rejectedTxBytes=%d chargedFuel=%d", st.External.SendCalls, st.External.SendBytes, st.External.RolledBackSendBytes, st.External.ChargedFuel)
}

// wasmrewrite may parse this module as valid Wasm but the only selected Host
// must NEVER instantiate an import that bypasses guest memory and gathers
// original Native source behind the Guest's permitted public query interface.
func TestW15CRetiredNativeSourceImportCannotInstantiate(t *testing.T) {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(1, 2)
	_ = b.Import("rimworld", "external_send_source", []byte{i, i}, []byte{i})
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil,
		wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	spec := externalDemoSpec()
	host, err := Open(context.Background(), spec, b.Bytes())
	if err == nil {
		host.Close()
		t.Fatal("untrusted external_send_source direct Core Native data escape still installed")
	}
	t.Logf("W15_C_FORBIDDEN_DIRECT_NATIVE_IMPORT_DENIED reason=%q", err.Error())
}

var _ scripting.PermissionedExternalModPort = (*Host)(nil)
