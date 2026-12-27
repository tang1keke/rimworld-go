package behavior

import (
	"fmt"
	"slices"

	"rimworld-go/internal/domain/sim/command"
)

// ObservationFactBatchEnabled is an explicit transport optimization for a
// sole opted-in provider. Other providers retain their original per-fact
// calls, deferred delivery, and wake-on behavior.
func (r *Registry) ObservationFactBatchEnabled(module string) bool {
	found := false
	for _, e := range r.providers {
		if !inModule(e.manifest.ID, module) {
			continue
		}
		p, ok := e.provider.(interface{ ObservationFactBatchEnabled() bool })
		if found || !ok || !p.ObservationFactBatchEnabled() ||
			e.wakes(ObservationChanged) || !slices.Contains(e.manifest.Events, ObservationChanged) {
			return false
		}
		found = true
	}
	return found
}

// DeliverObservationFactBatch consumes a same-drain prefix of non-durable
// observation invalidations. Neither the semantic ordinal nor the deferred
// queue is changed. No packet is retained by the registry.
func (r *Registry) DeliverObservationFactBatch(module string, batch []Event, query func() ReadView, submit func(string, []command.Command) error) {
	if len(batch) == 0 {
		return
	}
	if !r.ObservationFactBatchEnabled(module) || slices.ContainsFunc(batch, func(ev Event) bool {
		return ev.Kind != ObservationChanged || ev.Tick != batch[0].Tick
	}) {
		for _, ev := range batch {
			r.DeliverModule(module, ev, query, submit)
		}
		return
	}
	for _, e := range r.providers {
		if !inModule(e.manifest.ID, module) {
			continue
		}
		view := query()
		tick := batch[0].Tick
		dispatch := tick
		if view != nil {
			dispatch = max(dispatch, view.Tick())
		}
		r.beginCall(dispatch)
		for i := range batch {
			batch[i] = cloneEvent(batch[i])
			batch[i].Sequence = 0
		}
		proposal, err := invokeEvents(e.provider.(EventSubscriber), view, r.stateArg(e), batch)
		if err == nil && proposal.DeferFrom != 0 {
			err = fmt.Errorf("observation invalidation cannot be deferred")
		}
		_ = r.commit(e, tick, proposal, err, submit)
		return
	}
}
