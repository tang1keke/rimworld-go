package wasm

import (
	"encoding/json"
	"rimworld-go/pkg/behavior"
	"testing"
)

func TestNativeTreatmentEventV3Encoding(t *testing.T) {
	expected := behavior.PawnTreatmentFacts{Patient: 444, Doctor: 445, MedicalBed: 123, X: 3, Y: 4, BedX: 3, BedY: 3}
	h := &Host{currentTick: 55, events: []behavior.Event{
		{Kind: behavior.PawnTreated, Sequence: 91, Tick: 54, Map: 2, Subject: 444, Treatment: &expected},
	}}
	b := make([]byte, 65536)
	st := []uint64{0}
	h.hostEventsV3(b, st)
	if h.callErr != nil {
		t.Fatal(h.callErr)
	}
	if string(b[:4]) != "RGOE" || get32(b[4:8]) != EventVersionComplete || get32(b[8:12]) != 1 || st[0] != 24+uint64(get32(b[12:16])) {
		t.Fatal("wrong event envelope")
	}
	var events []behavior.Event
	if err := json.Unmarshal(b[24:st[0]], &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Kind != behavior.PawnTreated || events[0].Tick != 54 || events[0].Map != 2 || events[0].Sequence != 91 || events[0].Subject != 444 || events[0].Treatment == nil || *events[0].Treatment != expected {
		t.Fatalf("lost native treatment identity %+v", events)
	}
}
