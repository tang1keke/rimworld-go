// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"errors"
	"fmt"
)

// DeliverRecordedModInput hands the one receiving provider of module an input
// that the embedding application recorded for tick. stage gives the input to
// the provider's own runtime, which alone knows its format and its right to it;
// when it fails, nothing happened. The commands the gate accepts are queued for
// the next tick.
func (h *Runner) DeliverRecordedModInput(module string, tick uint64, stage func() error) error {
	if err := h.rejectionError(); err != nil {
		return err
	}
	provider, hasReceiver := h.recordedModInputReceiver(module)
	if !hasReceiver {
		return fmt.Errorf("recorded mod input: no unique selected receiver for module %q", module)
	}
	if stage == nil {
		return errors.New("recorded mod input: missing runtime staging callback")
	}
	if uint64(h.g.Tick()) != tick {
		return fmt.Errorf("recorded mod input: expected native tick %d, got %d", tick, h.g.Tick())
	}
	read := h.newReadView()
	if err := stage(); err != nil {
		return err
	}
	if !read.valid() {
		return errors.New("recorded mod input: runtime staging changed native read scope")
	}
	before := len(h.pending)
	err := h.registry.ExternalArrival(provider, tick, read, h.submit)
	if fault := h.flushRejected(); fault != nil {
		err = errors.Join(err, fault)
	}
	h.queuePending(before)
	return err
}
