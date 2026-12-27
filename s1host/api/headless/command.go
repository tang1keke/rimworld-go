// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"errors"
	"fmt"

	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// Command is one typed game command, checked like a player's.
type Command = behavior.Command

// ModCommand is a command for a provider of module, which carries out kind.
func ModCommand(module string, kind uint16, payload []byte) Command {
	return Command{Kind: behavior.ModCommand, Module: module, ModKind: kind, Payload: string(payload)}
}

// JournalEntry is a player's command, or a write of a provider's state, at its
// tick. Everything else that reaches the modules from outside belongs to the
// embedding application's own journal.
type JournalEntry struct {
	Tick     uint64
	Now      bool
	Command  Command
	Provider string
	State    []byte
}

// Journal returns a detached copy.
func (s *Session) Journal() []JournalEntry {
	out := append([]JournalEntry(nil), s.journal...)
	for i := range out {
		out[i].State = append([]byte(nil), out[i].State...)
	}
	return out
}

// Submit queues commands for the next tick.
func (s *Session) Submit(cs ...Command) {
	for _, c := range cs {
		s.journal = append(s.journal, JournalEntry{Tick: s.Tick(), Command: c})
		s.run.Enqueue(c)
	}
}

// ApplyNow applies c at the current tick; the error is why it was refused. A
// refused command is in the journal too.
func (s *Session) ApplyNow(c Command) error {
	_, err := s.ApplyNowReceipt(c)
	return err
}

// ApplyNowReceipt is ApplyNow with the whole result.
func (s *Session) ApplyNowReceipt(c Command) (modapi.CommandReceiptFacts, error) {
	s.journal = append(s.journal, JournalEntry{Tick: s.Tick(), Now: true, Command: c})
	r := s.run.ApplyNowReceipt(c)
	if r.Reason != "" {
		return r, errors.New(r.Reason)
	}
	return r, nil
}

// Replay repeats a journal at its ticks.
func (s *Session) Replay(journal []JournalEntry) error {
	for _, e := range journal {
		for now := s.Tick(); now < e.Tick; now = s.Tick() {
			if err := s.Step(int(min(e.Tick-now, 60000))); err != nil {
				return err
			}
		}
		if s.Tick() != e.Tick {
			return fmt.Errorf("replay: session is at tick %d, past the entry at %d", s.Tick(), e.Tick)
		}
		switch {
		case e.Provider != "":
			if err := s.SetProviderState(e.Provider, e.State); err != nil {
				return fmt.Errorf("replay provider %q state: %w", e.Provider, err)
			}
		case e.Now:
			_ = s.ApplyNow(e.Command) // what was refused is refused again
		default:
			s.Submit(e.Command)
		}
	}
	return nil
}

// CancelPendingProviderCommands takes the commands of one provider, or the
// given requests of it, out of the queue and sends their receipts. What was
// applied stays.
func (s *Session) CancelPendingProviderCommands(provider string, requests ...uint64) []Command {
	return s.run.CancelPendingProviderCommands(provider, requests...)
}

// ApplyPendingProviderRequests applies queued requests of a provider without
// a tick.
func (s *Session) ApplyPendingProviderRequests(provider string, requests []uint64) error {
	return s.run.ApplyPendingProviderRequests(provider, requests)
}
