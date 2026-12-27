// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package drug

import "rimworld-go/internal/domain/economy/item"

// Craving hysteresis: start seeking below craveStart, stop above craveStop.
const (
	craveStart = 300
	craveStop  = 700
)

// Craving is the first drug the colonist needs now, with hysteresis.
func (s *State) Craving() (item.Kind, bool) {
	for _, a := range s.Addictions {
		if a.Seeking {
			return a.Drug, true
		}
	}
	return 0, false
}

// Craves reports whether a dose of drug k relieves any craving of now.
func (s *State) Craves(k item.Kind) bool {
	for i := range s.Addictions {
		if s.Addictions[i].Seeking && Relieves(k, s.Addictions[i].Drug) {
			return true
		}
	}
	return false
}
