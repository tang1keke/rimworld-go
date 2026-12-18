// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package lang

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The shipped locale must retain every current source and every translation
// must survive format-argument validation.
func TestKoreanCatalogEntriesStayLoadable(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "assets", "lang")
	all := shippedCatalogs(t, dir)
	en, ko := all["en"], all["ko-KR"]
	if len(en) == 0 || len(ko) == 0 {
		t.Fatal("source or Korean locale missing")
	}
	for key := range en {
		if _, ok := ko[key]; !ok {
			t.Errorf("missing current source translation: %q", key)
		}
	}
	for key, translation := range ko {
		if translation == "" || !sameVerbs(key, translation) {
			t.Errorf("translation would silently fall back to English: %q", key)
		}
	}
	catalog, err := Load(dir, "ko-KR")
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Code() != "ko-KR" || catalog.Name() != "한국어" || catalog.Len() != len(ko) {
		t.Fatalf("loaded locale differs from shipped translation set: code=%q name=%q loaded=%d source=%d",
			catalog.Code(), catalog.Name(), catalog.Len(), len(ko))
	}
	raw, err := os.ReadFile(filepath.Join(dir, "ko-KR.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded) != len(ko)+1 {
		t.Fatalf("locale JSON has lost a source key: entries=%d source=%d err=%v",
			len(decoded), len(ko), err)
	}
}
