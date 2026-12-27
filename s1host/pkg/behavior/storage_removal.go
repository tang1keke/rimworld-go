// SPDX-License-Identifier: GPL-3.0-only

package behavior

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"rimworld-go/internal/domain/sim/command"
)

// StorageRemovalGuard binds both exact native floor-storage rows and a
// common reachable hauler to one map. It is a physical compare-and-remove
// precondition only, not evidence of provider ownership or permission.
// Providers must separately enforce player locks and explicit approval.
type StorageRemovalGuard struct {
	Map               uint32
	Hauler            uint64
	Source, Alternate Stockpile
}

const StorageRemovalPrefix = "storage-removal:"
const StorageRemovalMaxBytes = 8192
const StorageRemovalMaxCells = 32

func canonicalStorageRemovalRow(z Stockpile) (Stockpile, bool) {
	if z.ID == 0 || z.ID > 65535 || z.Kind != "stockpile" || z.Config == nil ||
		!z.Config.DefaultSettings || z.Config.Group != 0 || z.Config.Building != 0 ||
		z.Config.Profile != "" || z.Config.BillReferenced || z.Stored != 0 ||
		len(z.Cells) == 0 || len(z.Cells) > StorageRemovalMaxCells ||
		z.Capacity != len(z.Cells) || len(z.Allowed) == 0 {
		return Stockpile{}, false
	}
	z.Cells = slices.Clone(z.Cells)
	slices.SortFunc(z.Cells, func(a, b [2]int) int {
		if a[1] < b[1] {
			return -1
		}
		if a[1] > b[1] {
			return 1
		}
		if a[0] < b[0] {
			return -1
		}
		if a[0] > b[0] {
			return 1
		}
		return 0
	})
	for i, c := range z.Cells {
		if c[0] < 0 || c[1] < 0 || i > 0 && z.Cells[i-1] == c {
			return Stockpile{}, false
		}
	}
	z.Allowed = slices.Clone(z.Allowed)
	slices.Sort(z.Allowed)
	for i, k := range z.Allowed {
		if k == "" || i > 0 && z.Allowed[i-1] == k {
			return Stockpile{}, false
		}
	}
	conf := *z.Config
	z.Config = &conf
	return z, true
}

func canonicalStorageRemoval(g StorageRemovalGuard) (StorageRemovalGuard, bool) {
	if g.Hauler == 0 {
		return StorageRemovalGuard{}, false
	}
	a, ok := canonicalStorageRemovalRow(g.Source)
	b, bok := canonicalStorageRemovalRow(g.Alternate)
	if !ok || !bok || a.ID == b.ID || a.Priority != b.Priority ||
		*a.Config != *b.Config || !slices.Equal(a.Allowed, b.Allowed) ||
		a.Capacity > b.Capacity || slices.ContainsFunc(a.Cells, func(c [2]int) bool { return slices.Contains(b.Cells, c) }) {
		return StorageRemovalGuard{}, false
	}
	g.Source, g.Alternate = a, b
	return g, true
}

// EncodeStorageRemovalGuard canonicalizes the detached public native rows.
// An invalid guard is an error, never a legacy unguarded delete.
func EncodeStorageRemovalGuard(g StorageRemovalGuard) (string, error) {
	g, ok := canonicalStorageRemoval(g)
	if !ok {
		return "", fmt.Errorf("invalid storage removal witness")
	}
	data, err := json.Marshal(g)
	if err != nil || len(data)+len(StorageRemovalPrefix) > StorageRemovalMaxBytes {
		return "", fmt.Errorf("storage removal witness exceeds limit")
	}
	return StorageRemovalPrefix + string(data), nil
}

func DecodeStorageRemovalGuard(s string) (StorageRemovalGuard, bool) {
	var g StorageRemovalGuard
	if len(s) > StorageRemovalMaxBytes || !strings.HasPrefix(s, StorageRemovalPrefix) ||
		json.Unmarshal([]byte(s[len(StorageRemovalPrefix):]), &g) != nil {
		return g, false
	}
	canonical, err := EncodeStorageRemovalGuard(g)
	if err != nil || canonical != s {
		return StorageRemovalGuard{}, false
	}
	return g, true
}

// GuardedStorageRemovalCommand uses the ordinary DeleteZone capability.
// The explicit mode means a lost or malformed Name cannot become an
// unguarded removal. Map, pawn and source identity are bound twice.
func GuardedStorageRemovalCommand(g StorageRemovalGuard) (command.Command, error) {
	name, err := EncodeStorageRemovalGuard(g)
	if err != nil {
		return command.Command{}, err
	}
	return command.Command{Kind: command.DeleteZone, Mode: command.DeleteZoneGuarded, MapSet: true, Map: g.Map, Pawn: g.Hauler, Target: g.Source.ID, Name: name}, nil
}
