// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// JobSource distinguishes the current planner's work from manual orders.
func JobSource(active, forced, queued bool) string {
	switch {
	case !active:
		return ""
	case !forced:
		return "ai"
	case queued:
		return "queued"
	default:
		return "forced"
	}
}
