// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package component

import "rimworld-go/internal/domain/sim/entity"

type storeObserver[T any] struct {
	fn     func(id entity.EntityID, before, after *T)
	before T
	busy   bool
}

func (o *storeObserver[T]) finish() {
	o.busy = false
	var zero T
	o.before = zero
}

// Observe sets fn as the store's sole write observer, or removes it when fn is
// nil. fn runs after each Set and each present Delete with a store-owned
// scratch copy of the previous value (nil on insert) and a pointer to the
// stored value (nil on delete). fn must not keep either pointer or write the
// same store.
func (s *Store[T]) Observe(fn func(id entity.EntityID, before, after *T)) {
	if s.obs != nil && s.obs.busy {
		panic("component.Store: observer changed registration of the same store")
	}
	if fn == nil {
		s.obs = nil
		return
	}
	s.obs = &storeObserver[T]{fn: fn}
}

func (s *Store[T]) setObserved(id entity.EntityID, v T) {
	o := s.obs
	if o.busy {
		panic("component.Store: observer wrote the same store")
	}
	s.ver++
	var before *T
	var idx int
	if i, ok := s.slot(id); ok {
		o.before = s.denseValues[i]
		before = &o.before
		s.denseValues[i] = v
		idx = i
	} else {
		idx = len(s.denseEntities)
		s.setIndex(id, idx)
		s.denseEntities = append(s.denseEntities, id)
		s.denseValues = append(s.denseValues, v)
	}
	o.busy = true
	defer o.finish()
	o.fn(id, before, &s.denseValues[idx])
}

func (s *Store[T]) deleteObserved(id entity.EntityID) {
	o := s.obs
	if o.busy {
		panic("component.Store: observer wrote the same store")
	}
	idx, ok := s.slot(id)
	if !ok {
		return
	}
	o.before = s.denseValues[idx]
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

	o.busy = true
	defer o.finish()
	o.fn(id, &o.before, nil)
}
