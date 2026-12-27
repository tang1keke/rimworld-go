// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

import "testing"

func TestItemTransactionsPreserveMapOrderAndSkipEmptyOrUnwanted(t *testing.T) {
	var q Queue
	q.Clock = func() uint64 { return 39 }
	q.ItemProduced(ItemProduced{Metadata: Meta{Map: 2}, ItemID: 7, ItemKind: "wood", Count: 3, ActorID: 11, Source: "harvest"})
	q.ItemConsumed(ItemConsumed{Metadata: Meta{Map: 1}, ItemID: 6, ItemKind: "steel", Count: 2, ActorID: 10, Source: "craft"})
	q.ItemProduced(ItemProduced{Metadata: Meta{Map: 0}, ItemID: 8, ItemKind: "berries", Count: 0, Source: "failed"})
	q.ItemConsumed(ItemConsumed{Metadata: Meta{Map: 0}, ItemID: 8, ItemKind: "berries", Count: -3, Source: "failed"})
	var seen []Event
	q.Each(func(e Event) { seen = append(seen, e) })
	if len(seen) != 2 || seen[0].Kind() != KindItemProduced || seen[1].Kind() != KindItemConsumed {
		t.Fatalf("item queue %+v", seen)
	}
	for i, e := range seen {
		if e.Meta().Sequence != uint64(i+1) || e.Meta().Tick != 39 || e.Meta().Map != uint32(2-i) {
			t.Fatalf("item queue order %d: %+v", i, e.Meta())
		}
	}
	q.Reset()
	q.Want = func(k Kind) bool { return k == KindItemProduced }
	q.ItemConsumed(ItemConsumed{Count: 4})
	q.ItemProduced(ItemProduced{Count: 4})
	if q.Len() != 1 {
		t.Fatalf("suppressed kind still queued: %d", q.Len())
	}
}
