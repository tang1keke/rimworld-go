// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

import (
	"encoding/json"
	"testing"
)

func TestQueueKeepsEmitOrderAndRestartsSequencePerTick(t *testing.T) {
	var q Queue
	tick := uint64(7)
	q.Clock = func() uint64 { return tick }
	q.Fire(Fire{Verb: KindFireStarted, X: 1, Y: 2})
	q.Zone(Zone{Verb: KindZoneAdded, ZoneID: 3})
	q.RaidGroup(RaidGroup{Verb: KindRaidGroupStarted, GroupID: 1, Size: 2})
	q.Fire(Fire{Verb: KindFireExtinguished, X: 1, Y: 2})
	var got []Event
	q.Each(func(e Event) { got = append(got, e) })
	if len(got) != 4 || got[0].Kind() != KindFireStarted || got[1].Kind() != KindZoneAdded || got[2].Kind() != KindRaidGroupStarted || got[3].Kind() != KindFireExtinguished {
		t.Fatalf("emit order lost: %v", got)
	}
	for i, e := range got {
		if m := e.Meta(); m.Sequence != uint64(i+1) || m.Tick != 7 {
			t.Fatalf("event %d meta %+v", i, m)
		}
	}
	q.Reset()
	tick = 8
	q.Raiders(Raiders{Verb: KindRaidersArrived, RaiderID: 5})
	q.Each(func(e Event) {
		if m := e.Meta(); m.Sequence != 1 || m.Tick != 8 {
			t.Fatalf("after a reset: %+v", m)
		}
	})
	if q.Len() != 1 {
		t.Fatalf("len %d", q.Len())
	}
}

func TestQueueDropsAKindNobodyTakes(t *testing.T) {
	var q Queue
	q.Want = func(k Kind) bool { return k == KindFireStarted }
	q.Fire(Fire{Verb: KindFireExtinguished})
	q.Fire(Fire{Verb: KindFireStarted})
	if q.Len() != 1 {
		t.Fatalf("len %d", q.Len())
	}
}

func TestQueueEmitsWithoutAllocatingOnceWarm(t *testing.T) {
	var q Queue
	emit := func() {
		q.Thing(Thing{Verb: KindBuildingAdded, ID: 1, What: "bed"})
		q.Designation(Designation{Verb: KindDesignationAdded, TargetID: 2, What: "mine"})
		q.Raiders(Raiders{Verb: KindRaidersLeft, RaiderID: 3})
		q.Reset()
	}
	emit()
	if n := testing.AllocsPerRun(100, emit); n != 0 {
		t.Fatalf("an emit allocates %v times", n)
	}
}

func TestEveryWorldKindIsValidAndAFact(t *testing.T) {
	for _, k := range []Kind{KindPawnDespawned, KindPawnDowned, KindPawnPackChanged, KindPawnBodyHealthChanged, KindPawnCapacityChanged, KindNeedBandChanged, KindJobEnded, KindBuildingAdded, KindFrameChanged,
		KindItemRemoved, KindPlantAdded, KindZoneChanged, KindDesignationAdded, KindDesignationRemoved, KindFireStarted, KindFireExtinguished,
		KindRaidersArrived, KindRaidersFled, KindRaidersLeft, KindRaidGroupStarted, KindRaidGroupEnded,
		KindPawnSpawned, KindJobStarted, KindResearchCompleted} {
		if !ValidKind(k) || !IsFact(k) {
			t.Errorf("%s: valid %v fact %v", k, ValidKind(k), IsFact(k))
		}
	}
	for _, k := range []Kind{KindPawnDied, KindPawnDownedByRaid, KindDamageResolved, KindAnimalThreatChanged, KindPawnMentalThreatChanged, KindJobCompleted, KindJobFailed,
		KindBuildingConstructed, KindBuildingDestroyed, KindRelationshipChanged, KindFactionGoodwillChanged, KindItemProduced, KindItemConsumed, KindCaravanEntered, KindCaravanLeft,
		KindIncidentStarted, KindIncidentResolved, KindNewDay, KindNewQuadrum, KindNewYear} {
		if !IsFact(k) {
			t.Errorf("%s is a mutation-time fact and must not be deferred", k)
		}
	}
}

func TestObservationWritesCompactActualRowsWithoutReorderingSemanticFacts(t *testing.T) {
	var q Queue
	tick := uint64(8)
	q.Clock = func() uint64 { return tick }
	q.ObservationWrite(1, ObservationChange{Facet: 3, ID: 9, Families: 1})
	q.Fire(Fire{Verb: KindFireStarted, X: 1, Y: 2})
	q.ObservationWrite(1, ObservationChange{Facet: 3, ID: 9, Families: 4})
	q.ObservationWrite(1, ObservationChange{Facet: 3, ID: 10, Families: 8})
	q.ObservationWrite(2, ObservationChange{Facet: 3, ID: 9, Families: 2})
	q.ObservationWrite(1, ObservationChange{Facet: 8, ID: 0, Families: 16})
	q.Fire(Fire{Verb: KindFireExtinguished, X: 1, Y: 2})
	tick++
	q.ObservationWrite(1, ObservationChange{Facet: 3, ID: 9, Families: 32})
	var got []Event
	q.Each(func(e Event) { got = append(got, e) })
	if len(got) != 5 || got[1].Kind() != KindFireStarted || got[3].Kind() != KindFireExtinguished {
		t.Fatalf("semantic FIFO / compact batches: %+v", got)
	}
	first := got[0].(ObservationChanged)
	second := got[2].(ObservationChanged)
	last := got[4].(ObservationChanged)
	if first.Metadata.Map != 1 || first.Metadata.Tick != 8 || len(first.Changes) != 3 ||
		first.Changes[0] != (ObservationChange{Facet: 3, ID: 9, Families: 5}) ||
		first.Changes[1] != (ObservationChange{Facet: 3, ID: 10, Families: 8}) ||
		first.Changes[2] != (ObservationChange{Facet: 8, ID: 0, Families: 16}) ||
		second.Metadata.Map != 2 || len(second.Changes) != 1 || second.Changes[0].Families != 2 ||
		last.Metadata.Tick != 9 || last.Changes[0].Families != 32 {
		t.Fatalf("wrong map/tick/row coverage: %+v %+v %+v", first, second, last)
	}
	q.Reset()
	q.ObservationWrite(1, ObservationChange{Facet: 3, ID: 9, Families: 64})
	if first.Changes[0].Families != 5 || q.Len() != 1 {
		t.Fatal("drained fact overwritten")
	}
	q.Reset()
	q.Want = func(k Kind) bool { return false }
	q.ObservationWrite(1, ObservationChange{Facet: 3, ID: 9, Families: 1})
	if q.Len() != 0 {
		t.Fatal("unsubscribed notification queued")
	}
	if !ValidKind(KindObservationChanged) || !IsFact(KindObservationChanged) {
		t.Fatal("writer notification must be a fact")
	}
}

func TestObservationWritesBoundCompleteEventPayloadWithoutLosingExactRows(t *testing.T) {
	var q Queue
	const count = maxObservationChangesPerFact*3 + 13
	for i := 1; i <= count; i++ {
		q.ObservationWrite(3, ObservationChange{Facet: 106, ID: uint64(i), Families: 128})
	}
	q.ObservationWrite(3, ObservationChange{Facet: 106, ID: 1, Families: 256})
	q.ObservationWrite(3, ObservationChange{Facet: 106, ID: uint64(count), Families: 256})
	next := uint64(1)
	chunks := 0
	q.Each(func(e Event) {
		b := e.(ObservationChanged)
		chunks++
		if b.Metadata.Map != 3 || len(b.Changes) > maxObservationChangesPerFact {
			t.Fatalf("invalid chunk %v", b.Metadata)
		}
		raw, err := json.Marshal(b)
		if err != nil || len(raw) > 32<<10 {
			t.Fatalf("bounded complete event %d bytes: %v", len(raw), err)
		}
		for _, c := range b.Changes {
			mask := uint64(128)
			if next == 1 || next == count {
				mask |= 256
			}
			if c.ID != next || c.Facet != 106 || c.Families != mask {
				t.Fatalf("row %d lost or duplicated: %+v", next, c)
			}
			next++
		}
	})
	if next != count+1 || chunks != 4 {
		t.Fatalf("rows=%d chunks=%d", next-1, chunks)
	}
}
