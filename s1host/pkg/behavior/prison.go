// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// RaiderFact is one stranger the colony holds or faces: every raider the
// map tracks, its prisoners and hosted guests included, with the native
// rules' verdicts (capture, care, bed) as facts.
type RaiderFact struct {
	ID   uint64
	X, Y int
	// OnMap: it stands on this map; Raider: a raider not leaving.
	OnMap, Raider bool
	Alive, Dead   bool
	Downed        bool
	// Standing: on its feet and hostile; Capturable: downed and takeable
	// as a prisoner; BeingCaptured: a captor holds it.
	Standing, Capturable, BeingCaptured bool
	Visitor, Prisoner                   bool
	PrisonMode                          uint8
	NextVisit                           uint64
	// Hungry: its food band wants a meal brought, not before FoodRetry.
	Hungry    bool
	FoodRetry uint64
	// LyingInPrisonBed: downed outside a bed a warden would carry it to;
	// SleptInBed: it has slept in a bed; NeedsTending: a tend is due;
	// Conscious: awake enough to act; SafePrisonBed: a free prison bed
	// could take it from where it lies.
	LyingInPrisonBed, SleptInBed, NeedsTending, Conscious, SafePrisonBed bool
}

// PrisonProbe is the read-only prison and guest-care facts.
type PrisonProbe interface {
	// CaptureBlock is why a forced capture of target by worker (0: the
	// nearest able colonist) would not start, "" when it would.
	CaptureBlock(mapID uint32, worker, target uint64) string
	// PrisonBedForTarget returns the exact currently free, native-ranked
	// prisoner bed a native capture, arrest or warden carry would use for
	// this on-map target. Unlike BedShortage's aggregate it respects existing claims,
	// actual slots and bed safety. It does not reserve or start capture.
	PrisonBedForTarget(mapID uint32, target uint64) (bed uint64, ok bool)
	// MedicineReserve is the free medicine on the map (not forbidden, not
	// left found, not carried); ColonyFoodReserve the free nutrition of
	// food reachable from home, unfogged, not rotten, not left found.
	MedicineReserve(mapID uint32) int
	PrisonDemand(mapID uint32) PrisonDemand
	ColonyFoodReserve(mapID uint32) int
	// WarmSpot is the nearest reachable spot with bearable air for a pawn
	// suffering exposure.
	WarmSpot(mapID uint32, pawn uint64) (x, y int, ok bool)
}

// PrisonDemand counts physically valid beds, active captures and the work
// currently due according to the native prisoner state machine.
type PrisonDemand struct {
	Held, Capturing, Beds, BedShortage     int
	WardenDue, DoctorDue, SlaveSuppressDue int
	Duties                                 []PrisonDuty
}

// PrisonDuty is actionable at At on the selected map, in pawn ID order.
// Warden reasons are bed, feed, release, execute, recruit, reduce, enslave
// and suppress. Doctor is an independent reason on the same prisoner.
type PrisonDuty struct {
	Pawn   uint64
	Warden string
	Doctor bool
	DueAt  uint64
}
