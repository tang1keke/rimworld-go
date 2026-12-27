// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package headless

import (
	"io"

	"rimworld-go/internal/application/game"
)

// SaveVersion is the current save format version.
const SaveVersion = game.SaveVersion

// SaveInfo is a save's header.
type SaveInfo = game.SaveInfo

// SupportedSaveVersion reports whether a save of version v can be read.
func SupportedSaveVersion(v int) bool { return game.SupportedSaveVersion(v) }

// ReadSaveInfo reads a save's header without restoring it.
func ReadSaveInfo(r io.Reader) (SaveInfo, error) { return game.ReadSaveInfo(r) }

// Save writes the session as a save named name.
func (s *Session) Save(w io.Writer, name string) error { return s.g.Save(w, name) }

// StateHash is the authoritative hash of the simulation state.
func (s *Session) StateHash() uint64 { return s.g.StateHash() }
