// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "testing"

func TestWorklifeFactClonesDetachNestedSlices(t *testing.T) {
	work := MapWork{BillWork: []string{"cook"}}
	workCopy := work.Clone()
	workCopy.BillWork[0] = "haul"
	if work.BillWork[0] != "cook" {
		t.Fatal("MapWork.Clone shares BillWork")
	}

	recreation := RecreationFacts{Rooms: []RoomFacts{{ID: 1, Score: 4}}}
	recreationCopy := recreation.Clone()
	recreationCopy.Rooms[0].Score = 9
	if recreation.Rooms[0].Score != 4 {
		t.Fatal("RecreationFacts.Clone shares Rooms")
	}

	situation := SituationFacts{Fires: []FireFact{{X: 1, Y: 2, Size: 3}}}
	situationCopy := situation.Clone()
	situationCopy.Fires[0].X = 8
	if situation.Fires[0].X != 1 {
		t.Fatal("SituationFacts.Clone shares Fires")
	}

	m := Map{Locked: []string{"build:door"}, Work: MapWork{BillWork: []string{"cook"}}}
	mapCopy := m.CloneWorklifeFacts()
	mapCopy.Locked[0] = "build:wall"
	mapCopy.Work.BillWork[0] = "haul"
	if m.Locked[0] != "build:door" || m.Work.BillWork[0] != "cook" {
		t.Fatal("Map.CloneWorklifeFacts shares worklife slices")
	}
}

func TestResidentWorkSnapshotsCloneWorldAndWorldPawns(t *testing.T) {
	r := ResidentWork{
		Work:   []PawnWorkFact{{Priority: 1}},
		Skills: []PawnSkillFact{{Skill: "construction", Level: 9}},
	}
	w := World{
		Maps:       []Map{{Pawns: []Pawn{{ID: 1, Native: r}}}},
		WorldPawns: []WorldPawn{{ID: 2, Colonist: true, Native: r}},
	}
	copy := w.Clone()
	copy.Maps[0].Pawns[0].Native.Work[0].Priority = 4
	copy.Maps[0].Pawns[0].Native.Skills[0].Level = 10
	copy.WorldPawns[0].Native.Work[0].Priority = 2
	copy.WorldPawns[0].Native.Skills[0].Level = 11
	if w.Maps[0].Pawns[0].Native.Work[0].Priority != 1 ||
		w.Maps[0].Pawns[0].Native.Skills[0].Level != 9 ||
		w.WorldPawns[0].Native.Work[0].Priority != 1 ||
		w.WorldPawns[0].Native.Skills[0].Level != 9 {
		t.Fatal("World.Clone retained writable native labor slices")
	}
}
