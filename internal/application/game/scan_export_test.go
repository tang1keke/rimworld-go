// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import "rimworld-go/internal/domain/sim/component"

// ScanStore is one watched world set for TestNoFullScans: its name, its
// current size and the probe counting its visits (component.Probe).
type ScanStore struct {
	Name  string
	Len   func() int
	Probe *component.Probe
}

// WatchScans installs a fresh probe on each watched store of g's primary
// map (items, plants, buildings, animals, motion) and returns them in that
// order. Call it, and UnwatchScans, only between ticks. Load replaces the
// stores, so a probed game must not load.
func WatchScans(g *Game) []ScanStore {
	m := g.maps[0]
	out := []ScanStore{
		{Name: "items", Len: m.stacks.Len, Probe: new(component.Probe)},
		{Name: "plants", Len: m.plants.Len, Probe: new(component.Probe)},
		{Name: "buildings", Len: m.bldgs.Len, Probe: new(component.Probe)},
		{Name: "animals", Len: m.animals.Len, Probe: new(component.Probe)},
		{Name: "motion", Len: m.motion.Len, Probe: new(component.Probe)},
	}
	m.stacks.SetProbe(out[0].Probe)
	m.plants.SetProbe(out[1].Probe)
	m.bldgs.SetProbe(out[2].Probe)
	m.animals.SetProbe(out[3].Probe)
	m.motion.SetProbe(out[4].Probe)
	return out
}

// UnwatchScans removes the probes WatchScans installed.
func UnwatchScans(g *Game) {
	m := g.maps[0]
	m.stacks.SetProbe(nil)
	m.plants.SetProbe(nil)
	m.bldgs.SetProbe(nil)
	m.animals.SetProbe(nil)
	m.motion.SetProbe(nil)
}
