// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// wakeLedger stores only the current dispatch tick's due identities. It is
// dormant and allocation-free until a provider is actually due or woken;
// neither a 0-provider tick nor a no-due tick scans/copies this table.
type wakeLedger struct {
	tick uint64
	seen map[wakeIdentity]wakeClaim
}

type wakeClaim struct {
	reason    DueReason
	failed    bool
	succeeded bool
}

type wakeIdentity struct {
	provider, cadence string
	mapID             uint32
	entity            uint64
}

// claim prevents a scheduled interval and an event from invoking the same
// cadence/entity twice on a tick, regardless of which one ran first.
// Distinct native events on a single tick are deliberately not collapsed:
// their producer order and event Sequence remain authoritative.
func (w *wakeLedger) claim(tick uint64, id wakeIdentity, reason DueReason) bool {
	return w.claimEvent(tick, id, reason, false)
}

// An exact-input consumer must see the actual event even after a periodic
// callback ran at the same dispatch tick. State-only providers retain their
// historical interval/event coalescing.
func (w *wakeLedger) claimEvent(tick uint64, id wakeIdentity, reason DueReason, exact bool) bool {
	if w.seen == nil {
		w.seen = make(map[wakeIdentity]wakeClaim)
		w.tick = tick
	} else if w.tick != tick {
		clear(w.seen)
		w.tick = tick
	}
	if previous, exists := w.seen[id]; exists {
		if reason == DueEvent && (exact || previous.reason == DueEvent) {
			return true // distinct same-tick facts are not an interval duplicate
		}
		return false
	}
	w.seen[id] = wakeClaim{reason: reason}
	return true
}

func (w *wakeLedger) finish(tick uint64, id wakeIdentity, err error) {
	if tick != w.tick {
		return
	}
	if previous, ok := w.seen[id]; ok {
		if err == nil {
			previous.succeeded = true
			previous.failed = false
		} else if !previous.succeeded {
			previous.failed = true
		}
		w.seen[id] = previous
	}
}

func (w *wakeLedger) failed(tick uint64, id wakeIdentity) bool {
	if tick != w.tick {
		return false
	}
	previous, ok := w.seen[id]
	return ok && previous.failed
}
