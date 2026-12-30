// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/pkg/behavior"
)

func decodeOriginalScoped[T any](t *testing.T, raw c4ActualQuery, v behavior.ReadView) []T {
	t.Helper()
	var page nativeScopedRows[T]
	if err := c4CBORDecodeMode.Unmarshal(raw.Payload, &page); err != nil {
		t.Fatal(err)
	}
	if !page.SourceKnown || page.Map != 0 || page.Tick != v.Tick() || len(page.Rows) != int(raw.Count) {
		t.Fatal("wrong original request scope")
	}
	return page.Rows
}

// The real Host encodes the native new-zone filter classification, not a
// string guess based on the stack kind. Unknown origin is explicit.
func TestABIOriginalStorageDefaultsWire(t *testing.T) {
	g := game.New(game.Config{Seed: 39, Width: 48, Height: 48})
	wood, e := g.SpawnStack(item.Wood, 12, 8, 8)
	if e != nil {
		t.Fatal(e)
	}
	chunk, e := g.SpawnStack(item.GraniteChunk, 1, 9, 8)
	if e != nil {
		t.Fatal(e)
	}
	body, e := g.SpawnStack(item.CorpseHuman, 1, 10, 8)
	if e != nil {
		t.Fatal(e)
	}
	r, e := attachModules(g)
	if e != nil {
		t.Fatal(e)
	}
	h := c4QueryHost(t)
	v := r.ReadView()
	got := indexEntityRows(fullEntityRows[behavior.Item](t, h, v, 3, false), func(i behavior.Item) uint64 { return i.ID })
	for _, tc := range []struct {
		id          uint64
		stock, dump bool
	}{{uint64(wood), true, false}, {uint64(chunk), false, true}, {uint64(body), false, true}} {
		i, ok := got[tc.id]
		if !ok || !i.DefaultStorageKnown || i.DefaultStockpileAccepted != tc.stock || i.DefaultDumpAccepted != tc.dump || i.CorpseOriginKnown || i.CorpsePawn != 0 {
			t.Fatalf("native item storage wire: %+v", i)
		}
	}
}
