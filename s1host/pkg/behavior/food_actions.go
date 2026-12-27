// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// FoodCareProbe is the native food/care read extension. Providers may
// type-assert World.Probe to this interface without owning Game state.
type FoodCareProbe interface {
	Butchery(mapID uint32) (ButcheryRead, bool)
	CaptureJob(mapID uint32, pawn uint64) (JobResumeToken, bool)
	PatientMeal(mapID uint32, feeder, patient uint64) (MealWitness, bool)
	ResidentHasFood(mapID uint32, resident uint64) (bool, bool)
	StorageZoneAllowed(mapID uint32, kind string, x, y int) (bool, string)
}

// ButcheryRead is a snapshot of native worker, bill, storage and corpse
// conditions. The provider decides which job or storage action to request.
type ButcheryRead struct {
	ActiveBill     bool
	AvailableCooks []uint64
	CorpseStorage  bool
	MeatStorage    bool
	Corpses        []ButcheryCorpse
}

// ButcheryCorpse is a visible animal carcass which the colony can reach.
// Reserved and already marked corpses are excluded from the candidate list.
type ButcheryCorpse struct {
	ID    uint64
	X, Y  int
	Kind  string
	Found bool // true: a found/unclaimed corpse needs a haul mark
}

// MealWitness reports the native best meal for a feeder to obtain for a
// particular patient's diet, including a nutrient-paste dispenser.
type MealWitness struct {
	Feeder, Patient   uint64
	Source            uint64
	X, Y              int
	Paste             bool
	Reachable         bool
	PatientAccessible bool
}

// StorageZoneSpec is an all-or-nothing storage-zone request. Priority is
// the native -1..3 priority, Filter contains native filter-node names.
// A missing or unknown filter node rejects the request. Special contains
// native filter toggles and optional ranges applied before the zone is born.
type StorageZoneSpec struct {
	Kind         string
	X, Y, X2, Y2 int
	Filter       []string
	Priority     int
	Special      []StorageSpecial
}

type StorageSpecial struct {
	Index     int
	Allowed   bool
	Low, High int
}

// JobResumeToken carries the exact native job record through a provider's
// persisted state. The Core revalidates the target, route and reservations
// before accepting a resume; Path is recalculated, never replayed.
type JobResumeToken struct {
	Pawn       uint64
	Map        uint32
	CapturedAt uint64
	Job        string // JSON-encoded native job.Record, including progress and route
	Deliveries []JobDeliveryShare
}

// JobDeliveryShare is one outstanding native HAUL-001 incoming allocation.
// A route needs these as well as the job record to resume without
// over-delivering construction materials.
type JobDeliveryShare struct {
	Frame    uint64
	Quantity int
}
