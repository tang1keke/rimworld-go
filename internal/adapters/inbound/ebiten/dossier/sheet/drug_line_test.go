// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package sheet

import (
	"path/filepath"
	"strings"
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/lang"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/drug"
)

// TestDrugLineKorean: every row the drugs can put on the Health tab is Korean
// in Korean, phrase and drug name, and its label as it was in English.
func TestDrugLineKorean(t *testing.T) {
	t.Parallel()
	ko, err := lang.Load(filepath.Join("..", "..", "..", "..", "..", "..", "assets", "lang"), "ko-KR")
	if err != nil {
		t.Fatal(err)
	}
	var rows []drug.Line
	for _, k := range drug.Kinds() {
		for _, s := range []drug.State{
			{Highs: []drug.High{{Drug: k, Severity: 500}}},
			{Addictions: []drug.Addiction{{Drug: k, Need: 500}}},
			{Addictions: []drug.Addiction{{Drug: k, Seeking: true}}},
			{Addictions: []drug.Addiction{{Drug: k, Withdrawal: true}}},
		} {
			rows = append(rows, s.Lines()...)
		}
	}
	for alcohol := int32(50); alcohol <= 1000; alcohol += 50 {
		rows = append(rows, (&drug.State{Alcohol: alcohol, Doses: 5}).Lines()...)
	}
	lines := []game.DrugLineView{{Label: "numbroot: pain halved"}}
	for _, r := range rows {
		lines = append(lines, game.DrugLineView{Label: r.Label, Kind: r.Kind, Name: r.Name})
	}
	for _, l := range lines {
		if got := DrugLine(lang.English{}, l); got != l.Label {
			t.Errorf("English row %q, want %q", got, l.Label)
		}
		if got := DrugLine(ko, l); got == "" || strings.ContainsAny(got, "abcdefghijklmnopqrstuvwxyz%") {
			t.Errorf("%q in Korean: %q", l.Label, got)
		}
	}
	leaf := (&drug.State{Addictions: []drug.Addiction{{Drug: item.AshFlake, Withdrawal: true}}}).Lines()[0]
	view := game.DrugLineView{Label: leaf.Label, Pct: 100, Kind: leaf.Kind, Name: leaf.Name}
	if got := DrugLine(ko, view); got != "정제 잎 약물 금단 증상" {
		t.Errorf("withdrawal row %q", got)
	}
	if tip := JoinTip(HealthTip(ko, game.HealthView{Drugs: []game.DrugLineView{view}})); !strings.Contains(tip, "정제 잎 약물 금단 증상") {
		t.Errorf("health tip %q", tip)
	}
}
