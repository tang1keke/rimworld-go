// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package component

import (
	"sync"
	"testing"

	"rimworld-go/internal/domain/sim/entity"
)

// needProbing skips t outside -race builds, where Probing is false and
// stores count nothing.
func needProbing(t *testing.T) {
	t.Helper()
	if !Probing {
		t.Skip("store probes count only in -race builds (component.Probing)")
	}
}

// probed is a store with ids 1..n (values id*10) and a fresh probe.
func probed(n int) (*Store[int], *Probe) {
	s := NewStore[int]()
	for id := 1; id <= n; id++ {
		s.Set(entity.EntityID(id), id*10)
	}
	p := new(Probe)
	s.SetProbe(p)
	return s, p
}

// TestStoreProbe: Get, Has and Ref count 1 per call (hit or miss), All
// counts Len, AnyRef counts the entries it examined (the accepted one
// included), and writes and Len/Ver count nothing.
func TestStoreProbe(t *testing.T) {
	needProbing(t)
	cases := []struct {
		name string
		do   func(*Store[int])
		want uint64
	}{
		{"get hit", func(s *Store[int]) { s.Get(3) }, 1},
		{"get miss", func(s *Store[int]) { s.Get(99) }, 1},
		{"get far miss", func(s *Store[int]) { s.Get(farID + 5) }, 1},
		{"has hit", func(s *Store[int]) { s.Has(2) }, 1},
		{"has miss", func(s *Store[int]) { s.Has(1000) }, 1},
		{"ref hit", func(s *Store[int]) { s.Ref(5) }, 1},
		{"ref miss", func(s *Store[int]) { s.Ref(0) }, 1},
		{"all", func(s *Store[int]) { s.All(func(entity.EntityID, int) {}) }, 5},
		{"anyref none", func(s *Store[int]) { s.AnyRef(func(entity.EntityID, *int) bool { return false }) }, 5},
		{"anyref early exit", func(s *Store[int]) {
			s.AnyRef(func(id entity.EntityID, _ *int) bool { return id == 2 })
		}, 2},
		{"anyref last", func(s *Store[int]) {
			s.AnyRef(func(id entity.EntityID, _ *int) bool { return id == 5 })
		}, 5},
		{"writes and len", func(s *Store[int]) {
			s.Set(3, 7)
			s.Set(8, 80)
			s.Set(farID+1, 1)
			s.Delete(1)
			s.Delete(99)
			s.Delete(farID + 1)
			_, _ = s.Len(), s.Ver()
		}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, p := probed(5)
			c.do(s)
			if got := p.Visits(); got != c.want {
				t.Fatalf("visits = %d, want %d", got, c.want)
			}
		})
	}
}

// TestStoreProbeKeepsResults: a probe changes no answer, and removing it
// (nil) stops the count.
func TestStoreProbeKeepsResults(t *testing.T) {
	s, p := probed(4)
	if v, ok := s.Get(3); !ok || v != 30 || !s.Has(4) || s.Ref(2) == nil || *s.Ref(2) != 20 || s.Has(9) {
		t.Fatal("probed lookups changed results")
	}
	if !s.AnyRef(func(id entity.EntityID, v *int) bool { return *v == 40 }) ||
		s.AnyRef(func(entity.EntityID, *int) bool { return false }) {
		t.Fatal("probed AnyRef changed results")
	}
	sum := 0
	s.All(func(_ entity.EntityID, v int) { sum += v })
	if sum != 100 {
		t.Fatalf("probed All sum = %d", sum)
	}
	before := p.Visits()
	s.SetProbe(nil)
	s.Get(1)
	s.All(func(entity.EntityID, int) {})
	s.AnyRef(func(entity.EntityID, *int) bool { return false })
	if p.Visits() != before {
		t.Fatalf("removed probe still counts: %d -> %d", before, p.Visits())
	}
}

// TestStoreProbeConcurrent: 8 goroutines reading one probed store (as the
// parallel path-search lanes do) total exactly 8 × N visits under -race.
func TestStoreProbeConcurrent(t *testing.T) {
	needProbing(t)
	const lanes, n = 8, 2000
	s, p := probed(64)
	var wg sync.WaitGroup
	for range lanes {
		wg.Go(func() {
			for i := range n {
				s.Get(entity.EntityID(i%80 + 1))
			}
		})
	}
	wg.Wait()
	if got := p.Visits(); got != lanes*n {
		t.Fatalf("visits = %d, want %d", got, lanes*n)
	}
}
