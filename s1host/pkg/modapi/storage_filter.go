// SPDX-License-Identifier: GPL-3.0-only

package modapi

import (
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
)

// StorageFilterAdmitsBuiltin evaluates an observed compact native Allowed
// list for one builtin item kind, using the exact original filter tree.
// It describes kind admission only, not special stack filters, current
// storage space, reachability or a grant of permission to haul.
// Unknown plugin kinds or unresolved nodes are not silently treated as
// a known rejection. A positive resolved builtin witness remains exact.
func StorageFilterAdmitsBuiltin(allowed []string, kind string) (admits, known bool) {
	k, ok := item.ParseKind(kind)
	if !ok {
		return false, false
	}
	known = true
	for _, node := range allowed {
		filter, ok := zone.Resolve(node)
		if !ok {
			known = false
			continue
		}
		if filter.Has(k) {
			return true, true
		}
	}
	return false, known
}
