package modapi

// The FM01 wire format accommodates a larger physical acquisition for an
// explicitly configured embedding host. These are transport ceilings, not
// permissions; the ordinary sandbox keeps ObservationQueryMaxRows/Bytes.
const (
	ObservationQueryMaxTrustedRows  = 4096
	ObservationQueryMaxTrustedBytes = 8 << 20
	// Current facility selections may span the trusted physical page. The
	// host still owns the actual row/work grant for every acquisition.
	ObservationFacilityMaxRows          = ObservationQueryMaxTrustedRows
	ObservationFacilityMaxSelectorBytes = ObservationQueryMaxBytes - observationQueryHeader - observationQueryChannelHeader - observationQueryReadHeader
	// A physical field can enumerate every cell of a supported 500x500 map.
	// This is a bounded Native field decoder limit, not a row or Host grant.
	ObservationMaxPhysicalFieldElements = 1 << 18
	PlacementPlanPartBytes              = 7
	// The plan carries hypothetical geometry, not placement rows. Its
	// encoded bytes must still fit the actual request and Host grant.
	ObservationPlacementPlanMaxParts = (ObservationFacilityMaxSelectorBytes - 4096) / PlacementPlanPartBytes
)

// ObservationBudgetedChangesReadView is the Native producer boundary used
// only after the host has admitted an expanded per-page and aggregate grant.
// pageBytes includes transport overhead; pageCeiling is the configured Host
// maximum, so a temporarily smaller page cannot make a representable row Unknown.
// The ordinary read interfaces retain
// their original physical limits.
type ObservationBudgetedChangesReadView interface {
	ChangesSinceBudgeted(q ObservationQueryRequest, pageBytes, pageCeiling uint32, typed bool) ChangeBatch
}
