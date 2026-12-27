// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package hostsave names what the modules keep in a save.
package hostsave

import (
	"errors"
	"slices"
)

var ErrModuleMismatch = errors.New("save selected module mismatch")

func EqualModuleIDs(left, right []string) bool { return slices.Equal(left, right) }
