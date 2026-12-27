// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"sync"

	"rimworld-go/internal/platform/pool"
)

// Pool shares worker lanes across sessions. Runs from different sessions are
// serialized so one Pool can safely serve every session in a process.
type Pool struct {
	mu sync.Mutex
	p  *pool.Pool
}

// NewPool creates a Pool of lanes worker lanes (1 to 8; 0 means 8).
func NewPool(lanes int) *Pool { return &Pool{p: pool.New(pool.Options{Lanes: lanes})} }

// Lanes is the number of lanes a run may use.
func (p *Pool) Lanes() int { return p.p.Lanes() }

// Run calls task(lane, i) once for every i in [0, n) and returns when all done.
func (p *Pool) Run(n int, task func(lane, i int)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.p.Run(n, task)
}

// Close stops the parked workers; later runs execute on the caller's goroutine.
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.p.Close()
}
