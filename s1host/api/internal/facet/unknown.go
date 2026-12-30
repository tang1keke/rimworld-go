// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

// Unknown are the families of a facet that no reader can answer yet. A page
// names them as unknown; their fields are never sent empty.
func Unknown(facet modapi.FacetID) modapi.FamilyMask {
	switch facet {
	case modapi.ObservationFacetBedDemand:
		// Nobody in the core looks for a cell that is safe to sleep in; that
		// comes with the PR on cold and heat.
		return nativeObservationFamily(facet, "SafeSleepDeficit")
	case modapi.ObservationFacetVisitsWorld:
		// The host keeps what a caravan is about to do in slice 22.
		return nativeObservationFamily(facet, "Expeditions.Caravans")
	case modapi.ObservationFacetTradeState:
		// So with trade sessions and with who asked for a caravan or a delivery.
		var mask modapi.FamilyMask
		for _, path := range [...]string{"Tick", "Caravans", "OrbitalDeliveries", "Trade", "PendingCaravans"} {
			mask |= nativeObservationFamily(facet, path)
		}
		return mask
	}
	return 0
}

// fatalGuard is unknown for everyone: who is protected from death is not kept
// yet, so a row never says that nobody is.
func fatalGuard(*game.Game, entity.EntityID) (mode uint8, known bool) { return 0, false }
