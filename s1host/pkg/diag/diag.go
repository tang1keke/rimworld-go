// Package diag defines opt-in runtime diagnostics: trace regions, counters
// and Decide, the structured decision log (topics from RGO_DIAG_TOPICS). Guard entire callsites with
// if diag.Enabled so ordinary builds do not evaluate diagnostic arguments or
// retain diagnostic state. The rgodiag build tag enables the implementation.
package diag

import "time"

const (
	RegionNativeSample    = "native.sample"
	RegionFacetQuery      = "facet.query"
	RegionGuestCallback   = "guest.callback"
	RegionHostDrain       = "host.drain"
	RegionInboundRecord   = "inbound.record"
	RegionWorkerDecode    = "worker.decode"
	RegionPlannerDecision = "planner.decision"
	RegionACKDelivery     = "ack.delivery"
)

// Counter identifies a cumulative process-local diagnostic count.
type Counter uint8

const (
	CounterRows Counter = iota
	CounterBytes
	CounterReads
	CounterDiscardedReads
	CounterSkippedWindows
	CounterRecurFires
	CounterGuestWallNS
	CounterGuestFuel
	counterCount
)

// RecorderConfig is supplied explicitly by the diagnostic harness. MinAge and
// MaxBytes configure the standard flight recorder's retention window; MaxBytes
// is a hint, not a hard bound on total runtime memory or snapshot size.
type RecorderConfig struct {
	MinAge     time.Duration
	MaxBytes   uint64
	TickBudget time.Duration
}

// TopicDress: a colonist's outfit change or upgrade. Mods and consumers
// declare their own topics next to the owner that decides.
const TopicDress = "outfit.dress"
