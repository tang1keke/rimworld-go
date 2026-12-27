// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package industry

import (
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/sim/entity"
)

// s1With is a host on which b stands as id.
type s1With struct {
	Host
	id entity.EntityID
	b  construction.Building
}

func (h s1With) Building(id entity.EntityID) (construction.Building, bool) {
	if id == h.id {
		return h.b, true
	}
	return h.Host.Building(id)
}

// S1MillOutput is what watermill b gives standing as id, 0 for one that is
// only planned.
func S1MillOutput(m Mill, id entity.EntityID, b construction.Building) int {
	s := *m.s
	s.mill = millCache{}
	return Mill{s: &s, h: s1With{m.h, id, b}}.Output(id)
}
