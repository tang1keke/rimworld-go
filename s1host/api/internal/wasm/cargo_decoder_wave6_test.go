// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	"rimworld-go/pkg/behavior"
)

// Wave6 W12 supplies the native debit/credit command. W8's packet decoder
// must represent it losslessly, without becoming another authorization gate.
func TestWave6RecoverCargoToCaravanV2NativeGateAndReplay(t *testing.T) {
	c := behavior.RecoverCargoToCaravanCommand(7, 41, 283, 17, "native:map:7:stack:283", 2, 991, true)
	c.Worker = 0
	wire, err := encodeCommandBatchV2([]behavior.Command{c})
	if err != nil {
		t.Fatal(err)
	}
	decode := func(b []byte, used map[uint64]bool, currentMap uint32) ([]behavior.Command, error) {
		return decodeCommandBatchV2(b, 1, currentMap, true, func(m uint32) bool { return m == currentMap }, false, used)
	}
	got, err := decode(wire, nil, 7)
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], c) {
		t.Fatalf("W12 typed cargo command not lossless: %+v err=%v", got, err)
	}
	if behavior.Permits(map[behavior.Capability]bool{
		behavior.ReadWorld: true, behavior.ProposeCommands: true,
	}, got[0]) {
		t.Fatal("unprivileged native provider authorized cargo recovery")
	}
	if !behavior.Permits(map[behavior.Capability]bool{
		behavior.ReadWorld: true, behavior.ProposeCommands: true, behavior.ManageExpeditions: true,
	}, got[0]) {
		t.Fatal("valid native expedition capability was refused")
	}
	// R2 approval is a physical native Game decision, not something the
	// decoder silently fabricates. The OFF/negative case retains Enabled=false.
	denied := c
	denied.Enabled = false
	dWire, err := encodeCommandBatchV2([]behavior.Command{denied})
	if err != nil {
		t.Fatal(err)
	}
	d, err := decode(dWire, nil, 7)
	if err != nil || len(d) != 1 || d[0].Enabled || !reflect.DeepEqual(d[0], denied) {
		t.Fatalf("unapproved command was mutated or rejected before native R2 gate: %+v %v", d, err)
	}
	// Existing request IDs are reserved for as long as the sender's typed
	// pending/receipt ledger says so; the decoder cannot replay them.
	if out, err := decode(wire, map[uint64]bool{c.Request: true}, 7); err == nil || len(out) != 0 {
		t.Fatal("already seen request replay accepted")
	}
	duplicates, err := encodeCommandBatchV2([]behavior.Command{c, c})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := decodeCommandBatchV2(duplicates, 2, 7, true, func(m uint32) bool { return m == 7 }, false, nil); err == nil || len(out) != 0 {
		t.Fatal("two commands with identical request IDs were accepted")
	}
	for name, mutate := range map[string]func([]byte){
		"invalid_kind": func(b []byte) {
			binary.LittleEndian.PutUint32(b[CommandBatchV2Header+40:], uint32(behavior.RemovePawnConditions)+1)
		},
		"empty_kind":          func(b []byte) { binary.LittleEndian.PutUint32(b[CommandBatchV2Header+40:], 0) },
		"missing_map_set":     func(b []byte) { b[CommandBatchV2Header+123] &^= 4 },
		"invalid_string_span": func(b []byte) { binary.LittleEndian.PutUint32(b[CommandBatchV2Header+132:], uint32(len(b))) },
		"invalid_flag":        func(b []byte) { b[CommandBatchV2Header+123] |= 0x80 },
		"short_total":         func(b []byte) { binary.LittleEndian.PutUint32(b[24:28], uint32(len(b)-1)) },
	} {
		t.Run(name, func(t *testing.T) {
			malformed := bytes.Clone(wire)
			mutate(malformed)
			out, err := decode(malformed, nil, 7)
			if err == nil || len(out) != 0 {
				t.Fatalf("invalid cargo packet silently accepted: %+v", out)
			}
		})
	}
	if out, err := decode(wire, nil, 8); err == nil || len(out) != 0 {
		t.Fatalf("foreign-map source was accepted: %+v", out)
	}
	over := bytes.Repeat([]byte{'x'}, maxCommandV2Bytes+1)
	tooLarge := c
	tooLarge.Name = string(over)
	if _, err := encodeCommandBatchV2([]behavior.Command{tooLarge}); err == nil || !strings.Contains(err.Error(), "1MiB") {
		t.Fatalf("oversize source root accepted: %v", err)
	}
}
