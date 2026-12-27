//go:build rgodiag

package diag

import (
	"context"
	"fmt"
	"runtime/trace"
	"strings"
	"sync/atomic"
)

const Enabled = true

var counters [counterCount]atomic.Uint64

// Region begins a standard runtime trace region on the calling goroutine.
// Call the returned function on that goroutine at the actual stage boundary.
func Region(ctx context.Context, name string) func() {
	if !trace.IsEnabled() {
		return func() {}
	}
	return trace.StartRegion(ctx, name).End
}

// Add records a nonnegative amount at the owner of the actual boundary.
func Add(counter Counter, n uint64) {
	if counter < counterCount {
		counters[counter].Add(n)
	}
}

// SnapshotCounters returns detached cumulative counts in their stable units.
// Concurrent additions are safe; this is not a transactional multi-counter
// snapshot. Compare snapshots at quiescent measurement boundaries.
func SnapshotCounters() map[string]uint64 {
	names := [counterCount]string{
		CounterRows:           "rows",
		CounterBytes:          "bytes",
		CounterReads:          "reads",
		CounterDiscardedReads: "discarded_reads",
		CounterSkippedWindows: "skipped_windows",
		CounterRecurFires:     "recur_fires",
		CounterGuestWallNS:    "guest_wall_ns",
		CounterGuestFuel:      "guest_fuel",
	}
	result := make(map[string]uint64, len(names))
	for i, name := range names {
		result[name] = counters[i].Load()
	}
	return result
}

// Event records a trace annotation using already available scalar attributes.
// Callers supply alternating string keys and scalar values; no event payloads
// or operational errors should be passed here.
func Event(name string, attrs ...any) {
	if !trace.IsEnabled() {
		return
	}
	var message strings.Builder
	message.WriteString(name)
	for i := 0; i+1 < len(attrs); i += 2 {
		fmt.Fprintf(&message, " %v=%v", attrs[i], attrs[i+1])
	}
	if len(attrs)%2 != 0 {
		fmt.Fprintf(&message, " %v", attrs[len(attrs)-1])
	}
	trace.Log(context.Background(), "diag", message.String())
}
