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
	case modapi.ObservationFacetTradeState:
		// The host counts trade sessions in slice 22.
		return nativeObservationFamily(facet, "Trade")
	}
	return 0
}

// fatalGuard is unknown for everyone: who is protected from death is not kept
// yet, so a row never says that nobody is.
func fatalGuard(*game.Game, entity.EntityID) (mode uint8, known bool) { return 0, false }
