// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package recreate

import (
	"slices"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/sim/entity"
)

// s1Asks notes the jobs a search would start and starts none.
type s1Asks struct {
	Host
	jobs []job.Record
}

func (h *s1Asks) StartJob(_ entity.EntityID, rec job.Record) bool {
	h.jobs = append(h.jobs, rec)
	return false
}

// S1Choices are the recreation jobs id would try now, best first, by the
// search that sends it: a refused one makes it try the next cell or piece.
func S1Choices(v View, id entity.EntityID) []job.Record {
	h := &s1Asks{Host: v.h}
	s := State{h: h}
	if v.s != nil {
		s.s = v.s.s
		s.s.Craving = slices.Clone(s.s.Craving)
	}
	s.Seek(id, 1)
	return h.jobs
}
