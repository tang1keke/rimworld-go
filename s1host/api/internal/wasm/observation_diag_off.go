// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

//go:build !rgodiag

package wasm

func (*Host) observationDiagnosticImports() []importDef { return nil }
