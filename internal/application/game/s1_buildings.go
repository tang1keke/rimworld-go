// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

// Read-only counters for building observation gates (facets 4, 5, 81, 84).

// S1PowerStateKey moves whenever power state, switch/pin topology, or the
// solar flare flips on m, without rebuilding the power graph.
func S1PowerStateKey(g *Game, m *mapState) [4]uint64 {
	var ver, flare uint64
	if m.pw != nil {
		ver = m.pw.ver
		if uint64(g.clock.Now()) < m.pw.flareUntil {
			flare = 1
		}
	}
	return [4]uint64{ver, m.pwc.topo, m.pwc.vers, flare}
}

// S1ThermoTargetsKey hashes every non-default thermostat target on m.
func S1ThermoTargetsKey(m *mapState) [2]uint64 {
	if m.pw == nil || len(m.pw.thermo) == 0 {
		return [2]uint64{}
	}
	var sum uint64
	for id, t := range m.pw.thermo {
		sum += mixBuildingKey(uint64(id), uint64(t.Target))
	}
	return [2]uint64{uint64(len(m.pw.thermo)), sum}
}

// S1BankedKey hashes the campfires banked down on g.
func S1BankedKey(g *Game) [2]uint64 {
	if len(g.banked) == 0 {
		return [2]uint64{}
	}
	var sum uint64
	for id := range g.banked {
		sum += mixBuildingKey(uint64(id), 1)
	}
	return [2]uint64{uint64(len(g.banked)), sum}
}

// S1RoofVer counts roof changes on m.
func S1RoofVer(m *mapState) uint64 { return m.roofx.ver }

func mixBuildingKey(a, b uint64) uint64 {
	x := a*0x9e3779b97f4a7c15 ^ b*0xbf58476d1ce4e5b9
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ (x >> 31)
}
