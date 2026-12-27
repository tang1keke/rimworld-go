// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"fmt"
	"rimworld-go/internal/domain/sim/command"
)

// ExternalArrivalHandler is an OPTIONAL capability of a registered selected
// sandbox provider. It consumes ONLY input already checked by its journaled
// W15 ExternalInboundSink; it does not grant access to a Go planner or permit
// a second module engine. Existing manifest capabilities and the normal
// atomic typed-command gate still govern every returned proposal.
type ExternalArrivalHandler interface {
	Provider
	OnExternalArrival(ReadView) (Proposal, error)
}

// ExternalArrival dispatches a single authenticated K-tick input to its
// exact selected provider. Neither a named feed nor an opaque CBOR payload
// bypasses the existing registry command gate or state transaction.
func (r *Registry) ExternalArrival(providerID string, tick uint64, view ReadView, submit func(string, []command.Command) error) error {
	entry, ok := r.provider(providerID)
	if !ok {
		return fmt.Errorf("external arrival: unregistered provider %q", providerID)
	}
	handler, ok := entry.provider.(ExternalArrivalHandler)
	if !ok {
		return fmt.Errorf("external arrival: provider %q has no input receiver", providerID)
	}
	if view == nil || view.Tick() != tick {
		return fmt.Errorf("external arrival: no exact Core tick-scoped read")
	}
	r.beginCall(tick)
	proposal, err := invokeExternalArrival(handler, view)
	return r.commit(entry, tick, proposal, err, submit)
}

func invokeExternalArrival(p ExternalArrivalHandler, v ReadView) (out Proposal, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	if err := beginCallback(p); err != nil {
		return Proposal{}, err
	}
	return p.OnExternalArrival(v)
}
