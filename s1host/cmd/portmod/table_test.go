// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTheTableIsReadWithItsParts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "table.json")
	write := func(part, text string) {
		t.Helper()
		if err := os.WriteFile(path[:len(path)-len(".json")]+part+".json", []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("", `{"target": "rimworld-go/api/internal/facet", "stay": ["^a$"], "unknown": {"one": "why"}, "groups": [{"name": "plants", "roots": ["f"]}]}`)
	write("_plants", `{"stay": ["^b$"], "unknown": {"two": "why"}, "judged": {"f": "same"}, "groups": [{"name": "plants", "roots": ["g"]}, {"name": "world", "roots": ["h"]}]}`)
	c, err := readTable(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.stay) != 2 || len(c.Unknown) != 2 || len(c.Judged) != 1 {
		t.Fatalf("stay %d, unknown %v, judged %v", len(c.stay), c.Unknown, c.Judged)
	}
	if len(c.Groups) != 2 || !slices.Equal(c.Groups[0].Roots, []string{"f", "g"}) {
		t.Fatalf("groups %v", c.Groups)
	}
	write("_world", `{"unknown": {"two": "another reason"}}`)
	if _, err := readTable(path); err == nil {
		t.Fatal("a row in two tables was read")
	}
	write("_world", `{"target": "rimworld-go/api/other"}`)
	if _, err := readTable(path); err == nil {
		t.Fatal("a part named a target")
	}
}
