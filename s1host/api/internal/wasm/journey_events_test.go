// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"encoding/json"
	"reflect"
	"testing"

	"rimworld-go/pkg/behavior"
	simevent "rimworld-go/pkg/event"
)

func TestNativeJourneyRGOE3(t *testing.T) {
	p := &behavior.CaravanJourneyFacts{Origin: simevent.JourneyOrigin{ID: 1, Map: 0, Tile: 77}, Caravan: 2, Previous: 1, Stage: "returned", Tile: 77, RestoredMembers: []uint64{9}, Delivered: []simevent.CargoDelivery{{Stack: 999, Kind: "silver", Count: 19}}}
	events := []behavior.Event{{Kind: behavior.CaravanJourney, Sequence: 10, Tick: 12, Subject: 2, Category: "returned", Journey: p}}
	h := &Host{}
	h.events = events
	h.currentTick = 12
	b := make([]byte, 64<<10)
	st := []uint64{0}
	h.hostEventsV3(b, st)
	if h.callErr != nil || st[0] < 24 || string(b[:4]) != "RGOE" || get32(b[8:12]) != 1 {
		t.Fatalf("wire failure %v %v", h.callErr, st)
	}
	var got []behavior.Event
	if err := json.Unmarshal(b[24:st[0]], &got); err != nil || !reflect.DeepEqual(events, got) {
		t.Fatalf("journey event changed %v %+v", err, got)
	}
}
