package behavior

import (
	"strings"
	"testing"
)

func TestStorageRemovalGuardStrictCanonical(t *testing.T) {
	row := Stockpile{ID: 1, Kind: "stockpile", Priority: 1, Cells: [][2]int{{4, 5}, {3, 5}}, Allowed: []string{"wood", "steel"}, Capacity: 2, Config: &StorageConfig{DefaultSettings: true, CustomFilter: true}}
	alt := row
	alt.ID = 2
	alt.Cells = [][2]int{{7, 8}, {8, 8}}
	g := StorageRemovalGuard{Map: 2, Hauler: 4, Source: row, Alternate: alt}
	s, e := EncodeStorageRemovalGuard(g)
	if e != nil {
		t.Fatal(e)
	}
	d, ok := DecodeStorageRemovalGuard(s)
	if !ok || d.Source.Cells[0] != ([2]int{3, 5}) || row.Cells[0] != ([2]int{4, 5}) || d.Source.Allowed[0] != "steel" {
		t.Fatal("canonicalization mutated input or not canonical")
	}
	for _, b := range []string{"", s + " ", strings.Replace(s, "\"Map\":2", "\"Map\":2,\"Map\":2", 1), strings.Replace(s, "\"Hauler\":4", "\"Hauler\":0", 1), strings.Repeat("x", StorageRemovalMaxBytes+1)} {
		if _, ok := DecodeStorageRemovalGuard(b); ok {
			t.Fatal("malformed guard accepted")
		}
	}
	g.Alternate.Cells = append(g.Alternate.Cells, g.Alternate.Cells[0])
	g.Alternate.Capacity++
	if _, e = EncodeStorageRemovalGuard(g); e == nil {
		t.Fatal("duplicate cell accepted")
	}
	g.Alternate = row
	if c, e := GuardedStorageRemovalCommand(g); e == nil || c.Kind != 0 {
		t.Fatal("invalid guard constructed a deletion")
	}
}
