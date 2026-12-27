// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"testing"

	"rimworld-go/pkg/behavior"
)

func fullEntityRows[T any](t *testing.T, h *Host, v behavior.ReadView, facet uint32, scoped bool) []T {
	t.Helper()
	var out []T
	for cursor := uint32(0); ; {
		raw, err := c4ImportQuery(t, h, v, facet, cursor, 128, true)
		if err != nil {
			t.Fatal(err)
		}
		if facet == QueryFacetMapStock || facet == QueryFacetStockSource {
			var page struct {
				SourceKnown bool
				Map         uint32
				Tick        uint64
				Stacks      []T
			}
			if err := c4CBORDecodeMode.Unmarshal(raw.Payload, &page); err != nil {
				t.Fatal(err)
			}
			if !page.SourceKnown || page.Tick != v.Tick() {
				t.Fatal("original stock page unavailable")
			}
			out = append(out, page.Stacks...)
		} else if scoped {
			var page nativeScopedRows[T]
			if err := c4CBORDecodeMode.Unmarshal(raw.Payload, &page); err != nil {
				t.Fatal(err)
			}
			if !page.SourceKnown || page.Tick != v.Tick() {
				t.Fatal("original full source unavailable")
			}
			out = append(out, page.Rows...)
		} else {
			var rows []T
			if err := c4CBORDecodeMode.Unmarshal(raw.Payload, &rows); err != nil {
				t.Fatal(err)
			}
			out = append(out, rows...)
		}
		if raw.Next == ^uint32(0) {
			break
		}
		cursor = raw.Next
	}
	return out
}
func indexEntityRows[T any](rows []T, id func(T) uint64) map[uint64]T {
	out := make(map[uint64]T, len(rows))
	for _, r := range rows {
		out[id(r)] = r
	}
	return out
}

// Prove every advertised native source is present and that retention never
// hides actual original query changes, across actual same-K and later-K edits.
// The six bounded scopes use the existing ordinary caller selector channels.
