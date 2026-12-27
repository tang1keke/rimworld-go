// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

// JourneyOrigin is immutable for a native journey. ID zero means unknown
// (older saves or a site containing multiple unrelated journeys).
type JourneyOrigin struct {
	ID   uint64
	Map  uint32
	Tile int
}

// CargoDelivery names the actual receiving ground stack, even when a
// returned load merges or spills into more than one existing stack.
type CargoDelivery struct {
	Stack uint64
	Kind  string
	Count int
}

type CargoLoss struct {
	Kind  string
	Count int
}

// CaravanJourneyFacts are emitted by the native map-entry, reform and
// terminal owners. They never infer return from disappearance of a row.
// Returned means this exact origin map/tile was entered. Failed IDs and
// LostCargo distinguish incomplete physical restoration. On reform,
// Previous is the actual dissolved carrier and Caravan the new carrier.
// LeftBehind are removed forming members, not an assertion of survival.
type CaravanJourneyFacts struct {
	Origin                           JourneyOrigin
	Caravan, Previous                uint64
	Stage                            string
	Tile                             int
	RestoredMembers, RestoredAnimals []uint64
	FailedMembers, FailedAnimals     []uint64
	LeftBehind                       []uint64
	Delivered                        []CargoDelivery
	LostCargo                        []CargoLoss
}

type CaravanJourney struct {
	Metadata Meta
	Journey  CaravanJourneyFacts
}

func (CaravanJourney) Kind() Kind   { return KindCaravanJourney }
func (e CaravanJourney) Meta() Meta { return e.Metadata }
