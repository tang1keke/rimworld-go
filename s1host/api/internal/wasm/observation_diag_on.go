// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

//go:build rgodiag

package wasm

import (
	"github.com/tetratelabs/wazero/api"
	"rimworld-go/api/internal/digest"
	"rimworld-go/pkg/diag"
	"rimworld-go/pkg/modapi"
	"unicode/utf8"
)

// No import is registered for ordinary or unselected hosts, including
// an ordinary host compiled with rgodiag. The selected embedding grants
// this separately from Native reads and all command permissions.
func (h *Host) observationDiagnosticImports() []importDef {
	if !h.opts.ObservationDiagnostics || !h.spec.AtomicProviderCallbacks || h.spec.Namespace == "" {
		return nil
	}
	return []importDef{{"observation_diag", []api.ValueType{vI32, vI32, vI32, vI32}, nil, (*callState).observationDiagnostic}}
}

func (c *callState) observationDiagnostic(s []uint64) {
	if c.h.currentView == nil || c.m.plugin != c.h.spec.Namespace {
		c.stopf("observation_diag: outside selected callback")
	}
	p, n, sp, sn := api.DecodeU32(s[0]), api.DecodeU32(s[1]), api.DecodeU32(s[2]), api.DecodeU32(s[3])
	if n == 0 || n > 2048 || sn > modapi.ObservationQueryMaxBytes {
		c.stopf("observation_diag: invalid diagnostic bounds")
	}
	c.charge(importCost + words(n) + words(sn))
	line := c.view("observation_diag", p, n)
	if !utf8.Valid(line) {
		c.stopf("observation_diag: invalid diagnostic text")
	}
	for _, b := range line {
		if b < 32 || b == 127 {
			c.stopf("observation_diag: invalid diagnostic control byte")
		}
	}
	var selector []byte
	if sn != 0 {
		selector = c.view("observation_diag", sp, sn)
	}
	// Use the existing Host D1 sink. The prefix prevents a Guest annotation
	// from impersonating an authoritative Native read or receipt.
	diag.Event("guest."+string(line), "selector_id", digest.XXH3(selector), "selector_bytes", sn,
		"callback_tick", c.h.currentTick)
}
