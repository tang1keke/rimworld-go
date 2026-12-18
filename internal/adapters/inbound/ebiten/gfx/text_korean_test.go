// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package gfx

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Korean text is shaped with the bundled glyph fallback. Latin-only HUD
// numbers retain their original face and cached rendering path.
func TestKoreanTextUsesGlyphFallback(t *testing.T) {
	fontMu.Lock()
	latin, _ := face(Body, 1, false)
	korean, _ := face(Body, 1, needsKoreanFallback("한국어"))
	koreanBold, _ := face(Title, 1, needsKoreanFallback("한국어"))
	separateFonts := koreanFont[0] != nil && koreanFont[1] != nil && koreanFont[0] != koreanFont[1]
	fontMu.Unlock()
	if !separateFonts {
		t.Fatal("Korean regular and semi-bold font sources were not distinct")
	}

	if _, ok := latin.(*text.GoTextFace); !ok {
		t.Fatal("Latin HUD text stopped using its original face")
	}
	if _, ok := korean.(*text.MultiFace); !ok {
		t.Fatal("Korean text was not assigned a multi-font face")
	}
	if _, ok := koreanBold.(*text.MultiFace); !ok {
		t.Fatal("bold Korean text did not use its semi-bold font")
	}
	glyphs := text.AppendLazyGlyphs(nil, "한국어", korean, nil)
	if len(glyphs) != 3 {
		t.Fatalf("Korean text shaped into %d glyphs, want 3", len(glyphs))
	}
	for i, g := range glyphs {
		if g.ImageBounds.Dx() == 0 || g.ImageBounds.Dy() == 0 {
			t.Fatalf("Korean glyph %d has no visible outline", i)
		}
	}
	if w, _ := text.Measure("한국어", korean, 16); w <= 0 {
		t.Fatal("Korean text has no measurable width")
	}
}
