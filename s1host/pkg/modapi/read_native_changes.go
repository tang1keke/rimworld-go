// SPDX-License-Identifier: GPL-3.0-only

package modapi

// ObservationChangesReadView is the common native owner entry for A and B.
// Cursor and epoch are map-local; zero requests a Full, and a stale epoch
// requires Full recovery. Reads preserve their ordered scope for Unknown.
type ObservationChangesReadView interface {
	ChangesSince(mapID uint32, epoch, cursor uint64, reads []FacetFamilies, budget uint32) ChangeBatch
}

// ObservationTypedChangesReadView is the optional in-process form of the same
// canonical observation producer. It changes only field representation; grant,
// scope, cursor and read budget are owned by the requesting runtime.
type ObservationTypedChangesReadView interface {
	ObservationChangesReadView
	ChangesSinceTyped(mapID uint32, epoch, cursor uint64, reads []FacetFamilies, budget uint32) ChangeBatch
}
