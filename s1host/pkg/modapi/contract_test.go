// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package modapi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/internal/contractdump"
	"rimworld-go/pkg/modapi"
)

func TestContractGolden(t *testing.T) {
	wantBytes, err := os.ReadFile("contract.golden")
	if err != nil {
		t.Fatalf("read contract.golden: %v", err)
	}
	want := strings.ReplaceAll(string(wantBytes), "\r\n", "\n")
	got, err := contractdump.Dump([]string{"..", filepath.Join("..", "..", "..")}, ".")
	if err != nil {
		t.Fatalf("dump contract: %v", err)
	}
	if got == want {
		return
	}
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	limit := max(len(wantLines), len(gotLines))
	shown := 0
	for i := 0; i < limit && shown < 40; i++ {
		var w, g string
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if w != g {
			t.Errorf("line %d:\n  want: %s\n  got:  %s", i+1, w, g)
			shown++
		}
	}
	t.Fatalf("contract mismatch (want %d lines, got %d lines)", len(wantLines), len(gotLines))
}

func TestMovedCommandKinds(t *testing.T) {
	// Core command kinds >= 176 take their current core values.
	if modapi.RenamePawn != 176 {
		t.Errorf("RenamePawn = %d, want 176", modapi.RenamePawn)
	}
	if modapi.DismissVisitorGroup != 177 {
		t.Errorf("DismissVisitorGroup = %d, want 177", modapi.DismissVisitorGroup)
	}

	// Host command kinds live in 200-255, disjoint from core kinds.
	hostKinds := []struct {
		name string
		kind modapi.CommandKind
		want modapi.CommandKind
	}{
		{"AttackPawn", modapi.AttackPawn, 200},
		{"RetreatRaidGroup", modapi.RetreatRaidGroup, 201},
		{"BehaviorCrops", modapi.BehaviorCrops, 202},
		{"BehaviorInfrastructure", modapi.BehaviorInfrastructure, 203},
		{"BehaviorAssignPatient", modapi.BehaviorAssignPatient, 204},
		{"ModCommand", modapi.ModCommand, 205},
		{"BehaviorStorage", modapi.BehaviorStorage, 206},
		{"FireIncident", modapi.FireIncident, 207},
		{"OfferJoin", modapi.OfferJoin, 208},
		{"TransferOut", behavior.TransferOut, 209},
		{"TransferIn", behavior.TransferIn, 210},
		{"TransferRestore", behavior.TransferRestore, 211},
		{"TransferRelease", behavior.TransferRelease, 212},
		{"TransferTakeStack", behavior.TransferTakeStack, 213},
		{"TransferPlaceStack", behavior.TransferPlaceStack, 214},
		{"TransferRestoreStack", behavior.TransferRestoreStack, 215},
		{"DamageBuilding", modapi.DamageBuilding, 216},
		{"InjurePawn", modapi.InjurePawn, 217},
		{"ReturnStashedPawn", modapi.ReturnStashedPawn, 218},
		{"PostChoiceLetter", modapi.PostChoiceLetter, 219},
		{"SetRaidStealCap", modapi.SetRaidStealCap, 220},
		{"SetRaidDamageCap", modapi.SetRaidDamageCap, 221},
		{"SetFatalGuard", modapi.SetFatalGuard, 222},
		{"StashPawn", modapi.StashPawn, 223},
		{"HealPawn", modapi.HealPawn, 224},
		{"TendPawn", modapi.TendPawn, 225},
		{"AddMoodMemory", modapi.AddMoodMemory, 226},
		{"SetBiologicalAge", modapi.SetBiologicalAge, 227},
		{"SetPawnTrait", modapi.SetPawnTrait, 228},
		{"RemovePawnConditions", modapi.RemovePawnConditions, 229},
		{"ScriptPlacePlant", behavior.ScriptPlacePlant, 230},
		{"DesignateModBuild", modapi.DesignateModBuild, 231},
	}
	seen := make(map[modapi.CommandKind]string, len(hostKinds))
	for _, tc := range hostKinds {
		if tc.kind < 200 {
			t.Errorf("%s = %d, must be in 200..255", tc.name, tc.kind)
		}
		if tc.kind != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.kind, tc.want)
		}
		if prev, dup := seen[tc.kind]; dup {
			t.Errorf("duplicate host kind %d for %s and %s", tc.kind, prev, tc.name)
		}
		seen[tc.kind] = tc.name
	}
}
