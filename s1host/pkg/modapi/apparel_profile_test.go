package modapi

import (
	"testing"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/quality"
)

func TestApparelInstanceProfileUsesObservedMaterialAndQuality(t *testing.T) {
	for _, material := range []item.Kind{item.Cloth, item.Leather} {
		for _, level := range quality.All() {
			p, ok := ApparelInstanceProfile(item.Parka.String(), material.String(), level.String())
			cold, heat := item.Insulation(item.Parka, material, quality.Stored(level))
			hp := (item.Stack{Kind: item.Parka, Stuff: material}).MaxHP()
			if !ok || p.Cold != cold || p.Heat != heat || p.MaxHP != hp || p.Slot != item.Parka.Slot().String() {
				t.Fatalf("wrong physical apparel profile: %+v", p)
			}
		}
	}
	if _, ok := ApparelInstanceProfile("parka", "unknown", "normal"); ok {
		t.Fatal("unknown material silently became a default profile")
	}
}
