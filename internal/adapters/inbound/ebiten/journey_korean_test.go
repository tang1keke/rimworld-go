// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"strings"
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/lang"
)

// TestJourneyKoreanLanguageSelection uses the real Options click path,
// including a Draw after switching to the bundled Korean catalog.
func TestJourneyKoreanLanguageSelection(t *testing.T) {
	j := newJourney(t)
	dir := j.a.shell.shellTexts.dir
	if dir == "" {
		t.Fatal("the shipped catalog directory was not found")
	}
	codes := lang.Codes(dir)
	if len(codes) != 2 || codes[0].Code != "en" || codes[1].Code != "ko-KR" ||
		codes[1].Name != "한국어" {
		t.Fatalf("unexpected installed languages: %+v", codes)
	}
	optOpen(j, "general")
	if !j.clickID("options.language") {
		t.Fatal("the language option was disabled")
	}
	if got := j.a.settings.General.Language; got != "ko-KR" {
		t.Fatalf("clicked language became %q", got)
	}
	catalog := j.a.shell.shellTexts
	if got := catalog.T("Save"); got != "저장" {
		t.Fatalf("save action not translated after selecting Korean: %q", got)
	}
	if label := optLabel(j, "options.language"); !strings.Contains(label, "한국어") {
		t.Fatalf("Options language row does not show Korean: %q", label)
	}
	j.draw(2)
	if !j.clickID("options.language") {
		t.Fatal("could not switch back to English")
	}
	if got := j.a.settings.General.Language; got != "en" {
		t.Fatalf("switching back to English produced %q", got)
	}
	if got := catalog.T("Save"); got != "Save" {
		t.Fatalf("English not restored: %q", got)
	}
}
