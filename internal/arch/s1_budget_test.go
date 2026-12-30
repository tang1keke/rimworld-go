// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package arch

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// addOwnBudget raises upstream SOLID ceilings by the explicit deltas in
// s1_budget*.txt, one file per part of the host, so solid_budget.txt stays byte-identical to upstream.
func addOwnBudget(t *testing.T, budget map[string]int) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(moduleRoot(t), "internal", "arch", "s1_budget*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		applyOwnBudget(t, f, budget)
	}
}

func applyOwnBudget(t *testing.T, path string, budget map[string]int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatal(err)
	}
	defer f.Close()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fs := strings.Fields(line)
		if len(fs) == 0 {
			continue
		}
		if len(fs) != 3 {
			t.Fatalf("%s:%d: want `rule key +delta`, got %q", path, n, sc.Text())
		}
		if _, ok := limits[fs[0]]; !ok {
			t.Fatalf("%s:%d: unknown numeric rule %q", path, n, fs[0])
		}
		if !strings.HasPrefix(fs[2], "+") {
			t.Fatalf("%s:%d: delta %q must start with +", path, n, fs[2])
		}
		delta, err := strconv.Atoi(fs[2][1:])
		if err != nil || delta <= 0 {
			t.Fatalf("%s:%d: delta %q must be a positive integer", path, n, fs[2])
		}
		id := fs[0] + " " + fs[1]
		if seen[id] {
			t.Fatalf("%s:%d: %s listed twice", path, n, id)
		}
		seen[id] = true
		if _, ok := budget[id]; !ok {
			t.Fatalf("%s:%d: %s is not in solid_budget.txt", path, n, id)
		}
		budget[id] += delta
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestS1Budget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "s1.txt")
	body := "# own deltas\nfiles rimworld-go/internal/application/game +2  # s1 files\nlines rimworld-go/internal/application/game +50\n\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	b := map[string]int{
		"files rimworld-go/internal/application/game": 176,
		"lines rimworld-go/internal/application/game": 53147,
	}
	applyOwnBudget(t, p, b)
	if b["files rimworld-go/internal/application/game"] != 178 || b["lines rimworld-go/internal/application/game"] != 53197 {
		t.Fatalf("unexpected adjusted budget: %v", b)
	}
	// A missing own-budget file leaves upstream ceilings untouched.
	applyOwnBudget(t, filepath.Join(dir, "missing.txt"), b)
	if b["files rimworld-go/internal/application/game"] != 178 {
		t.Fatalf("missing file changed budget: %v", b)
	}
}
