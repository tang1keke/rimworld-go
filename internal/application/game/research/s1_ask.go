// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package research

import (
	"rimworld-go/internal/domain/building/construction"
	proj "rimworld-go/internal/domain/research"
	"rimworld-go/internal/domain/sim/entity"
)

// S1Usable reports whether bench b would do for project p now.
func S1Usable(l *Lab, bench entity.EntityID, b construction.Building, p proj.Project) bool {
	r := *l
	r.Cur = p
	return r.usable(bench, b)
}
