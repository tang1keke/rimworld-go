// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import "slices"

// S1ReadPens runs read with the current map's pens up to date and leaves the
// saved ones as they were: the first look after a marker was set or taken away
// writes the settings, and belongs to the tick.
func S1ReadPens(g *Game, read func()) {
	m := g.mapState
	if ps := &m.pen; ps.synced && ps.syncVer == g.structVer && ps.syncGn == g.fences().gen {
		read()
		return
	}
	state, pens := m.pen, m.pens
	defer func() { m.pen, m.pens = state, pens }()
	m.pen, m.pens = penState{ver: state.ver, was: state.was, since: state.since}, slices.Clone(pens)
	read()
}
