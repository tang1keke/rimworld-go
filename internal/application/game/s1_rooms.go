// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"maps"
	"slices"

	"rimworld-go/internal/application/game/thermo"
	"rimworld-go/internal/domain/world/roof"
)

// s1Rooms is the part of a map that a room rebuild writes or that is cached
// from it.
type s1Rooms struct {
	grid  []int
	rooms []roomStats
	index roomIndex
	air   *thermo.Model
	roofs []roof.Cell
	roofx roofIndex
	filth filthState
	light lightGrid
	power powerCache
	views viewCache
	roof  layerCache
}

func (m *mapState) s1Rooms() s1Rooms {
	return s1Rooms{m.roomGrid, m.rooms, m.regs.rooms, m.thermo, m.roofs, m.roofx, m.filth, m.light, m.pwc, m.views, m.viewRoof}
}

func (m *mapState) s1SetRooms(r s1Rooms) {
	m.roomGrid, m.rooms, m.regs.rooms, m.thermo, m.roofs, m.roofx, m.filth, m.light, m.pwc, m.views, m.viewRoof =
		r.grid, r.rooms, r.index, r.air, r.roofs, r.roofx, r.filth, r.light, r.power, r.views, r.roof
}

// S1ReadRooms runs read with the current map's rooms up to date and leaves the
// map as it was: a rebuild also moves the air, the roofs and the dirt, which
// are saved, and belongs to the phase that does it. With clean rooms it only
// calls read.
func S1ReadRooms(g *Game, read func()) {
	m := g.mapState
	if !m.roomDirty && m.roomGrid != nil {
		read()
		return
	}
	saved := m.s1Rooms()
	defer func() {
		m.s1SetRooms(saved)
		m.roomDirty = true
	}()
	air := thermo.New(newThermoHost(g))
	air.Import(slices.Clone(saved.air.Temps), maps.Clone(saved.air.Residual), saved.air.Export())
	own := s1Rooms{grid: saved.grid, rooms: saved.rooms, air: air, roofs: slices.Clone(saved.roofs), roofx: saved.roofx, filth: saved.filth}
	own.roofx.plans, own.roofx.loss, own.roofx.counts = slices.Clone(saved.roofx.plans), slices.Clone(saved.roofx.loss), nil
	own.roofx.countsOK = false
	own.filth.roomSum, own.filth.tread, own.filth.cleanQ = nil, nil, slices.Clone(saved.filth.cleanQ)
	m.s1SetRooms(own)
	g.ensureRooms()
	read()
}
