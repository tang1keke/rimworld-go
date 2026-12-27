// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"encoding/json"

	"testing"

	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
)

type testingSharedSource struct{}

func (testingSharedSource) ReadShared(v behavior.ReadView, mapID uint32, name string) ([]byte, error) {
	if v == nil || mapID != 0 || name != "colony.crisis" {
		return nil, nil
	}
	return []byte("native S1 owner bytes\x00"), nil
}

func TestEventV3FullAuthoritativeCreatedReceiptAndPlayerEdit(t *testing.T) {
	h := &Host{currentTick: 55, events: []behavior.Event{
		{Sequence: 88, Tick: 55, Map: 0, Kind: behavior.CommandResult,
			Receipt: &behavior.CommandReceiptFacts{Request: 99, Kind: command.DesignateBuild,
				Applied: true, Reason: "", Created: 123456789}},
		{Sequence: 89, Tick: 55, Map: 0, Kind: behavior.PlayerEdit,
			Edit: &behavior.PlayerEditFacts{Pawn: 444, Work: command.WorkDoctor,
				Value: 2, Command: behavior.Command{Kind: command.SetWorkPriority, Pawn: 444, Work: command.WorkDoctor, Count: 2}}},
		{Sequence: 90, Tick: 55, Kind: behavior.CommandResult,
			Receipt: &behavior.CommandReceiptFacts{Request: 100, Kind: command.SetBill,
				Applied: false, Reason: "permission_denied"}},
	}}
	b := make([]byte, 64<<10)
	st := []uint64{0}
	h.hostEventsV3(b, st)
	if h.callErr != nil {
		t.Fatal(h.callErr)
	}
	if string(b[:4]) != "RGOE" || get32(b[4:8]) != EventVersionComplete ||
		get32(b[8:12]) != 3 || st[0] != 24+uint64(get32(b[12:16])) {
		t.Fatalf("invalid event v3 response: %+v", st)
	}
	var decoded []behavior.Event
	if err := json.Unmarshal(b[24:st[0]], &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 3 || decoded[0].Sequence != 88 || decoded[1].Sequence != 89 ||
		decoded[2].Sequence != 90 || decoded[0].Receipt.Created != 123456789 ||
		decoded[2].Receipt.Applied || decoded[2].Receipt.Reason != "permission_denied" ||
		decoded[1].Edit.Pawn != 444 || decoded[1].Edit.Work != command.WorkDoctor {
		t.Fatalf("event v3 lost native receipt/change details: %+v", decoded)
	}
}

// Read the real reply in Guest linear memory after the active public import.
// Preserve the historical header and raw-channel assertions, not a fabricated packet.
func physicalQueryV3Packet(t *testing.T, h *Host, view behavior.ReadView, facet, cursor, limit uint32, channel string) ([]byte, error) {
	t.Helper()
	request := make([]byte, 24+len(channel))
	put32(request[4:8], QueryVersionFacets)
	put32(request[8:12], facet)
	put32(request[12:16], cursor)
	put32(request[16:20], limit)
	put32(request[20:24], uint32(len(channel)))
	copy(request[24:], channel)
	mem := h.mods[0].mem
	if !mem.Write(c0V3RequestPtr, request) {
		t.Fatal("query request outside Guest memory")
	}
	proposal, err := h.OnDue(behavior.DueContext{Tick: view.Tick(), MapID: 0, View: view, Cadence: "public-query", Reason: behavior.DueInterval})
	if err != nil {
		return nil, err
	}
	if len(proposal.Commands) != 0 || h.Stats()[0].Off {
		t.Fatal("public query unexpectedly changed the provider")
	}
	header, ok := mem.Read(c0V3RequestPtr, queryV3Header)
	if !ok || string(header[:4]) != "RGOQ" || get32(header[4:8]) != QueryVersionFacets ||
		get32(header[8:12]) != facet || get32(header[12:16]) != 0 || get64(header[16:24]) != view.Tick() {
		t.Fatalf("bad actual public query header: %x", header)
	}
	n := get32(header[36:40])
	if n > maxQueryBytes-queryV3Header {
		t.Fatal("query response exceeded capacity")
	}
	packet, ok := mem.Read(c0V3RequestPtr, queryV3Header+n)
	if !ok {
		t.Fatal("actual query packet outside Guest memory")
	}
	return bytes.Clone(packet), nil
}
