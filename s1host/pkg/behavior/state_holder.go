// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"fmt"
	"slices"
)

// StateHolder is an optional Provider interface for a provider that keeps its
// decoded state live between calls instead of re-decoding and re-encoding
// bytes on every tick. RimWorld mods do the same: a GameComponent or
// WorldComponent holds live objects and Scribe/ExposeData serializes them only
// when the game saves or loads (Verse.Scribe_Values and IExposable.ExposeData,
// run by GameDataSaveLoader), never per tick.
//
// For a holder the host passes no state bytes to Propose, OnEvents,
// HandleCommand or ValidateCommand (the state argument is nil: the provider
// reads its own live state) and the provider returns no Proposal.State (a
// proposal that carries state bytes is refused). The host asks for bytes only
// at a boundary that needs them: SnapshotState on save, checkpoint, state hash,
// Registry.State and the host swap; RestoreState on load, SetState and after a
// Migrator step. SnapshotState must be canonical: the bytes a byte-path
// provider would have kept after the same calls, at most MaxStateBytes, or the
// save fails with an error instead of truncating. RestoreState gets the saved
// bytes (empty for a provider saved with none) and replaces the live state.
// Both run on the game writer, deterministically.
type StateHolder interface {
	SnapshotState() ([]byte, error)
	RestoreState(data []byte) error
}

// stateArg is the state bytes a call hands provider e: a copy of its saved
// state, nothing for a StateHolder, which keeps its state live.
func (r *Registry) stateArg(e registered) []byte {
	if e.holder != nil {
		return nil
	}
	return slices.Clone(r.states[e.manifest.ID].Data)
}

// StateTx is an optional hook for a StateHolder that mutates its live state
// while it works: the byte path leaves the saved state untouched when a call
// fails, so a holder needs the same. After every Propose, OnEvents or
// HandleCommand call the host calls CommitState when the call and its
// proposal were accepted (an empty proposal included) and RollbackState on
// every failure: the provider's error or panic, a too large or capability
// refused proposal, or the command gate refusing the commands. RollbackState
// restores the live state as it was before the call (keep a lazily cloned
// "before"); exactly one of the two follows each call. ValidateCommand must
// not mutate state and gets neither.
type StateTx interface {
	CommitState()
	RollbackState()
}

func (r *Registry) holderOf(id string) StateHolder {
	for _, e := range r.providers {
		if e.manifest.ID == id {
			return e.holder
		}
	}
	return nil
}

func snapshotOf(h StateHolder) (data []byte, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	if data, err = h.SnapshotState(); err == nil && len(data) > MaxStateBytes {
		err = fmt.Errorf("state is %d bytes, over the %d byte limit", len(data), MaxStateBytes)
	}
	return data, err
}

func restoreInto(h StateHolder, data []byte) (err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panic: %v", x)
		}
	}()
	return h.RestoreState(slices.Clone(data))
}

// ExportStates is every provider's saved state, a StateHolder's taken live
// with SnapshotState. It fails (visibly, nothing truncated) when a holder's
// snapshot errors or exceeds MaxStateBytes: a save or checkpoint then fails.
func (r *Registry) ExportStates() ([]StoredState, error) {
	out := r.exportRaw()
	for i := range out {
		h := r.holderOf(out[i].ID)
		if h == nil {
			continue
		}
		data, err := snapshotOf(h)
		if err != nil {
			return nil, fmt.Errorf("behavior %s: snapshot state: %w", out[i].ID, err)
		}
		out[i].Data = slices.Clone(data)
	}
	return out, nil
}

// Export is ExportStates for callers with no error path (tests, tools); it
// panics where ExportStates fails.
func (r *Registry) Export() []StoredState {
	out, err := r.ExportStates()
	if err != nil {
		panic(err)
	}
	return out
}
