// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"slices"

	"rimworld-go/internal/domain/sim/command"
)

// RoomFacts is the detached room-quality portion of the native world view.
// It is kept beside the coarse Room projection so recreation providers can
// reason about the room without receiving a game or map-state pointer.
type RoomFacts struct {
	ID, Cells                                 int
	Role, Label, SpaceLabel, BeautyLabel      string
	WealthLabel, Cleanliness, RoofKind        string
	Score, Space, Beauty, Wealth, CleanStat   int
	Impressiveness, Temp, Filth, FilthPenalty int
	ExposedWalls, DoubleWalls, HeatRate       int
	Lit                                       bool
	Roofed                                    float64
}

// RecreationFacts is the read-only time, climate and room context for one
// map. Hour is fractional local hours; DayOfYear is zero based. Temperatures
// are tenths of a degree Celsius, matching game.WorldView.
type RecreationFacts struct {
	Hour, WeatherIntensity, WindX, WindY float64
	SnowDepth, Wetness                   float64
	DayOfYear                            int
	Season, Weather                      string
	OutdoorTemp, IndoorTemp              int
	Rooms                                []RoomFacts
}

// FireFact is one burning map cell from the native world read model.
type FireFact struct {
	X, Y, Size int
}

// SituationFacts carries the detailed environmental facts which do not fit
// in the compact Map flags (HomeFire, Powered, Locked and HomeX/HomeY); the
// live power networks are Map.PowerNets.
type SituationFacts struct {
	Fires []FireFact
}

// ResidentWork is the native, detached labor view of a human resident.
// On-map current jobs and availability are current-tick facts; an off-map
// resident retains work settings and skills but has no map job.
type ResidentWork struct {
	Work                                            []PawnWorkFact
	Skills                                          []PawnSkillFact
	Job, JobState                                   string
	JobActive, Asleep, Standing, Breaking, OrderDue bool
	Hungry, Helpless, FeedDue                       bool
}

func (r ResidentWork) Clone() ResidentWork {
	r.Work = slices.Clone(r.Work)
	r.Skills = slices.Clone(r.Skills)
	return r
}

// NativeMapWork holds the native scheduling/queue counters that are not
// derivable from public map decals. All counts refer to the viewed map.
type NativeMapWork struct {
	HomeFires                                         int // burning cells inside the Native Home area, before per-worker reach admission
	CleanQueue, WardenDue, FeedDue, PrisonerDoctorDue int
	LooseCount                                        int
	FramesReady, FrameSupply                          bool
	FrameMaterialMissing                              int
}

// MapWork is the native summary of the work waiting on one map. It states
// facts only: which work to start, and when, stays with the provider.
// FoodNutrition keeps WorldView.FoodDays units (tenths of a day).
type MapWork struct {
	// Map and Tick are the map id and the absolute simulation tick observed.
	// FoodNutrition is tenths of a day, BedsNeeded living on-map colonists,
	// and all other counts discrete native queue entries/targets.
	Map                                      uint32
	Tick                                     uint64
	Fires                                    int
	CareNeeded, VetCareNeeded                bool
	PrisonerNeedsDoctor, PrisonerNeedsWarden bool
	// BillWork lists active bill labels; BillWaiting counts paused
	// until-have bills. BillBenchReady means at least one native worker
	// can begin a bill at a prepared bench this tick.
	BillWork                                         []string
	BillWaiting                                      int
	BillBenchReady                                   bool
	FrameMaterialMissing                             int
	Threats                                          int
	Frames, FramesReady, FrameSupply                 bool
	LooseStorage, PlantCutMarked                     bool
	GrowZones, CleanQueue, FoodNutrition, BedsNeeded int
	ThreatActive                                     bool
	// Pending is the native count of things waiting to be worked, per work
	// column (SetWorkPriority's Work): designations, blueprints, ripe plants,
	// loose stacks, fires, dirty cells, patients. Columns with nothing
	// waiting are absent.
	Pending []WorkDemand
}

// WorkDemand is how much work of one column waits.
type WorkDemand struct {
	Work  command.WorkType
	Count int
}

// Clone returns an independent recreation snapshot.
func (f RecreationFacts) Clone() RecreationFacts {
	f.Rooms = slices.Clone(f.Rooms)
	return f
}

// Clone returns an independent situation snapshot.
func (f SituationFacts) Clone() SituationFacts {
	f.Fires = slices.Clone(f.Fires)
	return f
}

// Clone returns an independent map-work summary.
func (w MapWork) Clone() MapWork {
	w.BillWork = slices.Clone(w.BillWork)
	w.Pending = slices.Clone(w.Pending)
	return w
}

// CloneWorklifeFacts detaches the work summary and the locked keys of a map
// snapshot; World.Clone clones the nested facts by their own Clone methods.
func (m Map) CloneWorklifeFacts() Map {
	m.Work = m.Work.Clone()
	m.Locked = slices.Clone(m.Locked)
	return m
}

// Area is one allowed area: ID is the ref AssignArea's Index and
// PaintArea's Index take, Cells how many cells it holds, Mask its members
// as a row-major bitset over the map (bit y*Width+x of the words).
type Area struct {
	ID    uint16
	Name  string
	Cells int
	Mask  []uint64
}

// Has reports whether cell index i (y*Width+x) belongs to the area.
func (a Area) Has(i int) bool { return i >= 0 && i>>6 < len(a.Mask) && a.Mask[i>>6]&(1<<(i&63)) != 0 }
