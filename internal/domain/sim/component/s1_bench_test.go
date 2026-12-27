// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package component

import (
	"testing"

	"rimworld-go/internal/domain/sim/entity"
)

type benchPayload struct {
	A, B, C, D uint64
	X, Y       int
	Tag        uint32
	Flag       bool
}

func BenchmarkStoreSetReplace(b *testing.B) {
	s := NewStore[benchPayload]()
	for i := entity.EntityID(1); i <= 256; i++ {
		s.Set(i, benchPayload{A: uint64(i)})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		id := entity.EntityID(i&255 + 1)
		s.Set(id, benchPayload{A: uint64(i), X: i, Y: i + 1})
	}
}

func BenchmarkStoreSetDelete(b *testing.B) {
	s := NewStore[benchPayload]()
	// Keep one entity in page 0 so the page stays allocated during the loop.
	s.Set(1, benchPayload{A: 1})
	s.Set(2, benchPayload{A: 2})
	s.Delete(2)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Set(2, benchPayload{A: uint64(i), X: i})
		s.Delete(2)
	}
}

func BenchmarkStoreGet(b *testing.B) {
	s := NewStore[benchPayload]()
	for i := entity.EntityID(1); i <= 256; i++ {
		s.Set(i, benchPayload{A: uint64(i)})
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sum uint64
	for i := 0; i < b.N; i++ {
		v, _ := s.Get(entity.EntityID(i&255 + 1))
		sum += v.A
	}
	if sum == ^uint64(0) {
		b.Fatal("unreachable")
	}
}

func BenchmarkStoreSetReplaceObserved(b *testing.B) {
	s := NewStore[benchPayload]()
	for i := entity.EntityID(1); i <= 256; i++ {
		s.Set(i, benchPayload{A: uint64(i)})
	}
	var sink uint64
	s.Observe(func(_ entity.EntityID, before, after *benchPayload) {
		if before != nil {
			sink += before.A
		}
		if after != nil {
			sink += after.A
		}
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		id := entity.EntityID(i&255 + 1)
		s.Set(id, benchPayload{A: uint64(i), X: i, Y: i + 1})
	}
	if sink == ^uint64(0) {
		b.Fatal("unreachable")
	}
}

func BenchmarkStoreSetDeleteObserved(b *testing.B) {
	s := NewStore[benchPayload]()
	s.Set(1, benchPayload{A: 1})
	s.Set(2, benchPayload{A: 2})
	s.Delete(2)
	var sink uint64
	s.Observe(func(_ entity.EntityID, before, after *benchPayload) {
		if before != nil {
			sink += before.A
		}
		if after != nil {
			sink += after.A
		}
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Set(2, benchPayload{A: uint64(i), X: i})
		s.Delete(2)
	}
	if sink == ^uint64(0) {
		b.Fatal("unreachable")
	}
}
