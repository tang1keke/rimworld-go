// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pathstage

import (
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
)

// Rewalk is walk job j continued along path, searched from where its pawn
// stands now: there already when the path is empty, failed as unreachable
// when none was found (ok false).
func Rewalk(j job.Record, path []pathing.Point, ok bool) job.Record {
	if !ok {
		j.State, j.Fail = job.Fail, job.Unreachable
		return j
	}
	j.Path, j.PathI = path, 0
	if len(path) == 0 {
		return Arrived(j)
	}
	return j
}

// Arrived is walk job j at the end of its walk: a move order is complete,
// any other job starts its work.
func Arrived(j job.Record) job.Record {
	if j.Kind == job.Move {
		j.State = job.Complete
	} else {
		j.State = job.Do
	}
	return j
}
