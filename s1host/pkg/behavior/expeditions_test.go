// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "testing"

func TestExpeditionsCloneDetachesNestedSlices(t *testing.T) {
	source := Expeditions{
		Caravans: []Caravan{{
			Members: []uint64{1}, Animals: []uint64{2}, Out: []int{3},
			Exiting: []uint64{4}, Path: []int{5},
			Cargo: []CaravanCargo{{Kind: "wood", Count: 6, Value: 7}},
		}},
		Settlements: []Settlement{{Name: "settlement"}},
		SiteMaps:    []SiteMap{{Cells: []int{8, 9}}},
		MapRequests: []MapRequest{{Op: "close", Map: 10}},
		Quests: []Quest{{
			Parts:   []QuestPart{{Lines: []QuestLine{{Kind: "wood", Quantity: 11, Value: 12}}}},
			Rewards: []QuestReward{{Lines: []QuestLine{{Kind: "steel", Quantity: 13, Value: 14}}}},
		}},
		Letters: []Letter{{ChoiceKeys: []string{"accept", "refuse"}}},
	}

	got := source.Clone()
	got.Caravans[0].Members[0] = 101
	got.Caravans[0].Animals[0] = 102
	got.Caravans[0].Out[0] = 103
	got.Caravans[0].Exiting[0] = 104
	got.Caravans[0].Path[0] = 105
	got.Caravans[0].Cargo[0].Count = 106
	got.Settlements[0].Name = "changed"
	got.SiteMaps[0].Cells[0] = 108
	got.MapRequests[0].Op = "changed"
	got.Quests[0].Parts[0].Lines[0].Quantity = 111
	got.Quests[0].Rewards[0].Lines[0].Value = 114
	got.Letters[0].ChoiceKeys[0] = "changed"

	if source.Caravans[0].Members[0] != 1 ||
		source.Caravans[0].Animals[0] != 2 ||
		source.Caravans[0].Out[0] != 3 ||
		source.Caravans[0].Exiting[0] != 4 ||
		source.Caravans[0].Path[0] != 5 ||
		source.Caravans[0].Cargo[0].Count != 6 ||
		source.Settlements[0].Name != "settlement" ||
		source.SiteMaps[0].Cells[0] != 8 ||
		source.MapRequests[0].Op != "close" ||
		source.Quests[0].Parts[0].Lines[0].Quantity != 11 ||
		source.Quests[0].Rewards[0].Lines[0].Value != 14 ||
		source.Letters[0].ChoiceKeys[0] != "accept" {
		t.Fatalf("Clone aliased source slices: source = %+v", source)
	}
}
