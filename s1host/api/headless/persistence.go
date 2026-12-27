// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"bytes"
	"errors"
	"io"
	"slices"

	"rimworld-go/api/behaviorhost"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/modstate"
	"rimworld-go/pkg/modapi"
)

// SaveVersion is the current save format version.
const SaveVersion = game.SaveVersion

// SaveInfo is a save's header.
type SaveInfo = game.SaveInfo

// SupportedSaveVersion reports whether a save of version v can be read.
func SupportedSaveVersion(v int) bool { return game.SupportedSaveVersion(v) }

// ReadSaveInfo reads a save's header without restoring it.
func ReadSaveInfo(r io.Reader) (SaveInfo, error) { return game.ReadSaveInfo(r) }

// ErrModuleSave says that a save would lose what the modules keep: the save of
// the core has no place for it, the envelope around it is slice 27.
var ErrModuleSave = errors.New("a session with modules cannot be saved yet")

// Save writes the session as a save named name.
func (s *Session) Save(w io.Writer, name string) error {
	held, err := s.run.Save()
	if err != nil {
		return err
	}
	if len(held.Modules) > 0 || slices.ContainsFunc(held.Commands, func(c behaviorhost.SavedCommand) bool {
		return c.Command.Provider != "" || c.Command.Kind >= game.S1CommandKindBase
	}) {
		return ErrModuleSave
	}
	return s.g.Save(w, name)
}

// Checkpoint is a session at rest in memory: the save of the core and what the
// modules keep beside it.
type Checkpoint struct {
	Core    []byte
	Modules behaviorhost.Saved
}

// Checkpoint takes the session's state.
func (s *Session) Checkpoint(name string) (Checkpoint, error) {
	held, err := s.run.Save()
	if err != nil {
		return Checkpoint{}, err
	}
	var buf bytes.Buffer
	if err := s.g.Save(&buf, name); err != nil {
		return Checkpoint{}, err
	}
	return Checkpoint{Core: buf.Bytes(), Modules: held}, nil
}

// Resume makes a session from c with the modules it was taken with; p may be
// nil.
func Resume(c Checkpoint, modules []modapi.Module, p *Pool) (*Session, error) {
	content, selected, err := selection(modules)
	if err != nil {
		return nil, err
	}
	g, _, err := game.LoadContent(bytes.NewReader(c.Core), content)
	if err != nil {
		return nil, err
	}
	if p != nil {
		game.S1MapOf(g).SetPool(p)
	}
	return open(g, &c.Modules, selected)
}

// AttachModState sets where a save reads the state of the sandboxed guests.
func (s *Session) AttachModState(src modstate.Source) { game.UseModState(s.g, src) }

// TakeLoadedModState hands over the guests' state that a loaded save held and
// notes on what was dropped. The application restores the guests before the
// next tick.
func (s *Session) TakeLoadedModState() ([]modstate.Blob, []modstate.Note) {
	return game.TakeLoadedModState(s.g)
}

// StateHash is the authoritative hash of the simulation state.
func (s *Session) StateHash() uint64 { return s.g.StateHash() }
