// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package haul

import (
	"testing"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// BenchmarkCategory: 5000 loose stacks, 50 of them food (C6): the lists
// against the item-list scan.
func BenchmarkCategory(b *testing.B) {
	f := newFakeItems(100, 100)
	f.check = false
	for i := 1; i <= 5000; i++ {
		k := item.Wood
		if i%100 == 0 {
			k = item.Foods()[0]
		}
		f.add(entity.EntityID(i), item.Stack{Kind: k, Qty: 1, X: i % 100, Y: (i / 100) % 100})
	}
	food := CategoryOf(item.Foods()[0])
	sink := 0
	fn := func(entity.EntityID) bool { sink++; return true }
	b.Run("index", func(b *testing.B) {
		var gr Ground
		gr.Category(f, food, fn)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			gr.Category(f, food, fn)
		}
	})
	b.Run("scan", func(b *testing.B) {
		var out []entity.EntityID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			out = categoryScan(f, food, out[:0], nil)
			for _, id := range out {
				fn(id)
			}
		}
	})
	_ = sink
}
