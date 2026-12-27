// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package arch

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

const (
	s1MaxMarkedLines  = 40
	s1CommandKindBase = 200
)

// TestS1MarkedLineCount lists every line ending with "// s1" in upstream files
// under internal/, cmd/ and pkg/ (excluding our own s1_* files) and fails if
// the total exceeds 40.
func TestS1MarkedLineCount(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	var marked []string
	for _, top := range []string{"internal", "cmd", "pkg"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasPrefix(d.Name(), "s1_") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			sc := bufio.NewScanner(bytes.NewReader(src))
			sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
			for n := 1; sc.Scan(); n++ {
				trimmed := strings.TrimSpace(sc.Text())
				if strings.HasSuffix(trimmed, "// s1") {
					marked = append(marked, fmt.Sprintf("%s:%d: %s", rel, n, trimmed))
				}
			}
			return sc.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(marked)
	for _, line := range marked {
		t.Log(line)
	}
	if len(marked) == 0 {
		t.Fatal("expected marked // s1 lines in upstream files, found 0")
	}
	if len(marked) > s1MaxMarkedLines {
		t.Fatalf("found %d marked // s1 lines (limit %d):\n%s", len(marked), s1MaxMarkedLines, strings.Join(marked, "\n"))
	}
}

// TestS1CommandKindHeadroom fails when core command.Kind constants reach the
// host-reserved range 200..255 (decision D6).
func TestS1CommandKindHeadroom(t *testing.T) {
	t.Parallel()
	if int(command.ApplyToPawns) >= s1CommandKindBase {
		t.Fatalf("command.ApplyToPawns = %d, reaches host base %d", command.ApplyToPawns, s1CommandKindBase)
	}
	root := moduleRoot(t)
	cmdFile := filepath.Join(root, "internal", "domain", "sim", "command", "command.go")
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, cmdFile, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	kindCount := 0
	for _, decl := range af.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST || len(gd.Specs) == 0 {
			continue
		}
		first, ok := gd.Specs[0].(*ast.ValueSpec)
		if !ok || len(first.Names) == 0 || first.Names[0].Name != "None" {
			continue
		}
		if ident, ok := first.Type.(*ast.Ident); !ok || ident.Name != "Kind" {
			continue
		}
		for _, sp := range gd.Specs {
			vs, ok := sp.(*ast.ValueSpec)
			if !ok {
				continue
			}
			kindCount += len(vs.Names)
		}
		break
	}
	if kindCount == 0 {
		t.Fatal("did not locate command.Kind iota block in command.go")
	}
	lastKind := kindCount - 1
	t.Logf("core command.Kind count = %d (max = %d, host base = %d)", kindCount, lastKind, s1CommandKindBase)
	if lastKind >= s1CommandKindBase {
		t.Fatalf("core command.Kind max %d reached host base %d", lastKind, s1CommandKindBase)
	}
}
