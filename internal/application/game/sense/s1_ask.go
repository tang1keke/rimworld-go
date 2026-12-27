// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package sense

import (
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/sim/entity"
)

// s1Walks agrees to any stroll and sends nobody.
type s1Walks struct{ Walks }

func (s1Walks) StartJob(entity.EntityID, job.Record) bool { return true }

// s1Dice rolls every pair of an n by n square in turn.
type s1Dice struct {
	Strolls
	n, at int
}

func (d *s1Dice) Roll(n int) int {
	d.n = n
	i := d.at
	d.at++
	if i%2 == 0 {
		return i / 2 % n
	}
	return i / 2 / n % n
}

// S1CanStroll reports that id would find somewhere to stroll with enough
// tries: Pick draws eight cells, this draws them all.
func S1CanStroll(c Wander, id entity.EntityID) bool {
	d := &s1Dice{Strolls: c.strolls}
	c.walks, c.strolls = s1Walks{c.walks}, d
	for {
		if c.Pick(id, 1) {
			return true
		}
		if d.at >= 2*d.n*d.n { // also when it looked for a roof and rolled nothing
			return false
		}
	}
}
