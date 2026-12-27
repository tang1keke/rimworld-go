// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/internal/domain/sim/command"

// RecoverCargoToCaravanCommand encodes the real native package-to-caravan
// transfer without creating a synthetic package or adding free cargo.
// Holder is the observed native carrier, or zero for a loose stack.
// The existing approval flag remains part of the command contract.
func RecoverCargoToCaravanCommand(m uint32, caravanID, packageID, holder uint64, sourceRoot string, quantity int, request uint64, approved bool) command.Command {
	return command.Command{
		Kind: command.RecoverCargoToCaravan,
		Zone: caravanID, Target: packageID, Pawn: holder, Name: sourceRoot,
		Count: quantity, Map: m, MapSet: true, Request: request, Enabled: approved,
	}
}
