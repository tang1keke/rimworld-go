// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package component

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/entity"
)

func TestStoreObserveOrderAndValues(t *testing.T) {
	t.Parallel()
	type event struct {
		id         entity.EntityID
		hasBefore  bool
		before     int
		hasAfter   bool
		after      int
		storeAfter int
		storeHas   bool
		ver        uint64
	}
	s := NewStore[int]()
	var got []event
	s.Observe(func(id entity.EntityID, before, after *int) {
		ev := event{id: id, ver: s.Ver()}
		if before != nil {
			ev.hasBefore, ev.before = true, *before
		}
		if after != nil {
			ev.hasAfter, ev.after = true, *after
		}
		ev.storeAfter, ev.storeHas = s.Get(id)
		got = append(got, ev)
	})

	s.Set(1, 10)
	s.Set(2, 20)
	s.Set(1, 15)
	s.Set(1, 15) // same-value replacement still counts as a write
	s.Delete(99) // absent delete must not fire
	s.Delete(1)
	s.Delete(1) // already removed
	s.Set(1, 30)
	s.Delete(2)

	want := []event{
		{id: 1, hasAfter: true, after: 10, storeAfter: 10, storeHas: true, ver: 1},
		{id: 2, hasAfter: true, after: 20, storeAfter: 20, storeHas: true, ver: 2},
		{id: 1, hasBefore: true, before: 10, hasAfter: true, after: 15, storeAfter: 15, storeHas: true, ver: 3},
		{id: 1, hasBefore: true, before: 15, hasAfter: true, after: 15, storeAfter: 15, storeHas: true, ver: 4},
		{id: 1, hasBefore: true, before: 15, ver: 5},
		{id: 1, hasAfter: true, after: 30, storeAfter: 30, storeHas: true, ver: 6},
		{id: 2, hasBefore: true, before: 20, ver: 7},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("events mismatch:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestStoreObserveReplaceAndRemove(t *testing.T) {
	t.Parallel()
	s := NewStore[int]()
	var a, b int
	s.Observe(func(entity.EntityID, *int, *int) { a++ })
	s.Set(1, 1)
	s.Observe(func(entity.EntityID, *int, *int) { b++ })
	s.Set(1, 2)
	s.Observe(nil)
	s.Set(1, 3)
	s.Delete(1)
	if a != 1 || b != 1 {
		t.Fatalf("counts a=%d b=%d, want 1 and 1", a, b)
	}
}

func TestStoreObserveCrossStoreWriteAllowed(t *testing.T) {
	t.Parallel()
	a := NewStore[int]()
	b := NewStore[int]()
	var mirrored []int
	b.Observe(func(_ entity.EntityID, _, after *int) {
		if after != nil {
			mirrored = append(mirrored, *after)
		}
	})
	a.Observe(func(id entity.EntityID, _, after *int) {
		if after != nil {
			b.Set(id, *after*2)
		}
	})
	a.Set(1, 7)
	a.Set(2, 9)
	if !slices.Equal(mirrored, []int{14, 18}) {
		t.Fatalf("mirrored = %v, want [14 18]", mirrored)
	}
}

func TestStoreObserveReentrantWritePanics(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		act  func(s *Store[int], id entity.EntityID)
	}{
		{"Set existing", func(s *Store[int], id entity.EntityID) { s.Set(id, 99) }},
		{"Set new", func(s *Store[int], _ entity.EntityID) { s.Set(2, 99) }},
		{"Delete existing", func(s *Store[int], id entity.EntityID) { s.Delete(id) }},
		{"Delete missing", func(s *Store[int], _ entity.EntityID) { s.Delete(777) }},
		{"Observe nil", func(s *Store[int], _ entity.EntityID) { s.Observe(nil) }},
		{"Observe replace", func(s *Store[int], _ entity.EntityID) { s.Observe(func(entity.EntityID, *int, *int) {}) }},
	}
	for _, tc := range cases {
		t.Run("during_set/"+tc.name, func(t *testing.T) {
			t.Parallel()
			s := NewStore[int]()
			s.Set(1, 10)
			s.Observe(func(id entity.EntityID, _, _ *int) {
				tc.act(s, id)
			})
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				s.Set(1, 20)
			}()
			if recovered == nil {
				t.Fatal("expected panic on re-entrant write during Set")
			}
			// Store recovers cleanly after panic so subsequent writes work.
			s.Observe(nil)
			s.Set(1, 30)
			if got, ok := s.Get(1); !ok || got != 30 {
				t.Fatalf("post-panic Get(1) = %d, %v, want 30, true", got, ok)
			}
		})
		t.Run("during_delete/"+tc.name, func(t *testing.T) {
			t.Parallel()
			s := NewStore[int]()
			s.Set(1, 10)
			s.Observe(func(id entity.EntityID, _, _ *int) {
				tc.act(s, id)
			})
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				s.Delete(1)
			}()
			if recovered == nil {
				t.Fatal("expected panic on re-entrant write during Delete")
			}
		})
	}
}

func TestStoreObserveZeroAllocsPerWrite(t *testing.T) {
	// Not parallel: testing.AllocsPerRun measures process-wide allocations.
	type payload struct {
		A, B, C, D uint64
		X, Y       int
	}
	s := NewStore[payload]()
	s.Set(1, payload{A: 1})
	s.Set(2, payload{A: 2})
	s.Delete(2)

	// Unset observer: zero allocations on replace and add+delete.
	if n := testing.AllocsPerRun(100, func() {
		s.Set(1, payload{A: 7, X: 3, Y: 4})
	}); n != 0 {
		t.Fatalf("unset Set replace allocs = %v, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() {
		s.Set(2, payload{A: 8, X: 5, Y: 6})
		s.Delete(2)
	}); n != 0 {
		t.Fatalf("unset Set+Delete allocs = %v, want 0", n)
	}

	// Installed observer: zero allocations on replace and add+delete.
	var lastA uint64
	s.Observe(func(_ entity.EntityID, before, after *payload) {
		if before != nil {
			lastA += before.A
		}
		if after != nil {
			lastA += after.A
		}
	})
	if n := testing.AllocsPerRun(100, func() {
		s.Set(1, payload{A: 9, X: 3, Y: 4})
	}); n != 0 {
		t.Fatalf("observed Set replace allocs = %v, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() {
		s.Set(2, payload{A: 10, X: 5, Y: 6})
		s.Delete(2)
	}); n != 0 {
		t.Fatalf("observed Set+Delete allocs = %v, want 0", n)
	}
	if lastA == 0 {
		t.Fatal("observer did not run")
	}
}
