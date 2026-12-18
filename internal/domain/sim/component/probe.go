// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package component

import "sync/atomic"

// Probe is a test-installed, concurrency-safe visit counter on a Store
// (Store.SetProbe). A visit is one entity entry touched: one Get, Has or
// Ref lookup (hit or miss), or one entry walked by All or AnyRef. Writes
// (Set, Delete) and Len/Ver are not visits. The count is atomic because
// parallel path-search lanes read stores concurrently; it is observation
// only and never feeds the simulation.
type Probe struct{ n atomic.Uint64 }

// Visits is the number of visits counted so far.
func (p *Probe) Visits() uint64 { return p.n.Load() }

func (p *Probe) add(n uint64) { p.n.Add(n) }
