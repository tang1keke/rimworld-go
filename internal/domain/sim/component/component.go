// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package component provides a sparse-set component store used by
// simulation systems to associate typed data with entities.
package component

import "rimworld-go/internal/domain/sim/entity"

// The sparse index is paged: entity IDs are small sequential integers, so
// an ID's dense position lives in a fixed-size page found by shifting,
// not in a hash map (lookups are the simulation's hottest operation).
// A page is allocated on its first ID and freed when its last one is
// deleted, so memory follows the live entities. IDs at or past farID
// (never handed out by entity.Allocator in practice) use a map.
const (
	pageShift = 8
	pageSize  = 1 << pageShift
	farID     = 1 << 26
)

// page holds dense index + 1 for pageSize consecutive IDs (0 = absent).
type page struct {
	n   int32 // IDs present
	idx [pageSize]int32
}

// Store holds one value of T per entity using a dense array for iteration
// and a sparse index for O(1) lookup. Iteration order follows insertion
// order and is therefore deterministic.
type Store[T any] struct {
	denseEntities []entity.EntityID
	denseValues   []T
	pages         []*page
	far           map[entity.EntityID]int
	ver           uint64 // transient Set/Delete sequence, never persisted
	// probe is a test-installed visit counter (probe.go): transient, never
	// saved, never read by the simulation; nil in production; set only
	// between ticks (SetProbe); read only when Probing (-race builds).
	probe *Probe
	obs   *storeObserver[T] // s1
}

// NewStore returns an empty Store.
func NewStore[T any]() *Store[T] {
	return &Store[T]{}
}

// index is id's dense position for a lookup (Get, Has, Ref), counted by
// the probe in -race builds; elsewhere Probing is false and the count is
// compiled out. The page lookup stays inline here (not paged): Get and Ref
// then cost exactly what they did before the probe.
func (s *Store[T]) index(id entity.EntityID) (int, bool) {
	s.visited(1)
	if p := uint64(id >> pageShift); p < uint64(len(s.pages)) {
		if pg := s.pages[p]; pg != nil {
			if v := pg.idx[id&(pageSize-1)]; v != 0 {
				return int(v - 1), true
			}
		}
		return 0, false
	}
	return s.farIndex(id)
}

// slot is id's dense position for a write (Set, Delete): never counted.
func (s *Store[T]) slot(id entity.EntityID) (int, bool) {
	if p := uint64(id >> pageShift); p < uint64(len(s.pages)) {
		return s.paged(p, id)
	}
	return s.farIndex(id)
}

// paged is id's dense position in page p (p < len(s.pages)).
func (s *Store[T]) paged(p uint64, id entity.EntityID) (int, bool) {
	if pg := s.pages[p]; pg != nil {
		if v := pg.idx[id&(pageSize-1)]; v != 0 {
			return int(v - 1), true
		}
	}
	return 0, false
}

func (s *Store[T]) farIndex(id entity.EntityID) (int, bool) {
	if id < farID {
		return 0, false
	}
	idx, ok := s.far[id]
	return idx, ok
}

// setIndex records id at dense position idx.
func (s *Store[T]) setIndex(id entity.EntityID, idx int) {
	if id >= farID {
		if s.far == nil {
			s.far = make(map[entity.EntityID]int)
		}
		s.far[id] = idx
		return
	}
	p := int(id >> pageShift)
	if p >= len(s.pages) {
		s.pages = append(s.pages, make([]*page, p+1-len(s.pages))...)
	}
	pg := s.pages[p]
	if pg == nil {
		pg = new(page)
		s.pages[p] = pg
	}
	v := &pg.idx[id&(pageSize-1)]
	if *v == 0 {
		pg.n++
	}
	*v = int32(idx + 1)
}

// dropIndex forgets id (its page goes once empty).
func (s *Store[T]) dropIndex(id entity.EntityID) {
	if id >= farID {
		delete(s.far, id)
		return
	}
	p := uint64(id >> pageShift)
	if p >= uint64(len(s.pages)) || s.pages[p] == nil {
		return
	}
	pg := s.pages[p]
	if v := &pg.idx[id&(pageSize-1)]; *v != 0 {
		*v = 0
		if pg.n--; pg.n == 0 {
			s.pages[p] = nil
		}
	}
}

// Set assigns v to id, overwriting any existing value.
func (s *Store[T]) Set(id entity.EntityID, v T) {
	if s.obs != nil { // s1
		s.setObserved(id, v) // s1
		return               // s1
	} // s1
	s.ver++
	if idx, ok := s.slot(id); ok {
		s.denseValues[idx] = v
		return
	}
	s.setIndex(id, len(s.denseEntities))
	s.denseEntities = append(s.denseEntities, id)
	s.denseValues = append(s.denseValues, v)
}

// Get returns the value for id and whether it was present.
func (s *Store[T]) Get(id entity.EntityID) (T, bool) {
	idx, ok := s.index(id)
	if !ok {
		var zero T
		return zero, false
	}
	return s.denseValues[idx], true
}

// Has reports whether id has a value (no copy of it is made).
func (s *Store[T]) Has(id entity.EntityID) bool {
	_, ok := s.index(id)
	return ok
}

// Ref returns a pointer to id's value for reading without copying it, or
// nil when id has none. It is valid only until the store next changes
// (a Set of a new ID or a Delete may move values); never write through it.
func (s *Store[T]) Ref(id entity.EntityID) *T {
	idx, ok := s.index(id)
	if !ok {
		return nil
	}
	return &s.denseValues[idx]
}

// Delete removes id from the store via swap-remove, preserving density.
func (s *Store[T]) Delete(id entity.EntityID) {
	if s.obs != nil { // s1
		s.deleteObserved(id) // s1
		return               // s1
	} // s1
	idx, ok := s.slot(id)
	if !ok {
		return
	}
	s.ver++
	lastIdx := len(s.denseEntities) - 1
	lastEntity := s.denseEntities[lastIdx]

	s.denseEntities[idx] = lastEntity
	s.denseValues[idx] = s.denseValues[lastIdx]
	s.setIndex(lastEntity, idx)

	var zero T
	s.denseValues[lastIdx] = zero // release what the value references
	s.denseEntities = s.denseEntities[:lastIdx]
	s.denseValues = s.denseValues[:lastIdx]
	s.dropIndex(id)
}

// Len returns the number of entities currently stored.
func (s *Store[T]) Len() int {
	return len(s.denseEntities)
}

// Ver is the transient version of store values: every Set and each
// successful Delete advances it. Reads through Ref never mutate values.
// It is not saved or used by the deterministic simulation RNG.
func (s *Store[T]) Ver() uint64 { return s.ver }

// AnyRef reports whether fn accepts some stored value, calling it in
// insertion order with a pointer to each (no copy) until one does. fn
// must not mutate the store or write through the pointer.
func (s *Store[T]) AnyRef(fn func(entity.EntityID, *T) bool) bool {
	for i, id := range s.denseEntities {
		if fn(id, &s.denseValues[i]) {
			s.visited(uint64(i + 1))
			return true
		}
	}
	s.visited(uint64(len(s.denseEntities)))
	return false
}

// All calls fn for every stored (id, value) pair in insertion order.
// Do not mutate the store from within fn.
func (s *Store[T]) All(fn func(entity.EntityID, T)) {
	s.visited(uint64(len(s.denseEntities)))
	for i, id := range s.denseEntities {
		fn(id, s.denseValues[i])
	}
}

// SetProbe installs p to count this store's visits (nil removes it). Call
// it only between ticks, never during Step; production code never does.
func (s *Store[T]) SetProbe(p *Probe) { s.probe = p }

// visited counts n visits; outside -race builds it compiles to nothing.
func (s *Store[T]) visited(n uint64) {
	if Probing && s.probe != nil {
		s.probe.add(n)
	}
}
