// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	artpkg "rimworld-go/internal/adapters/inbound/ebiten/art"
	"strings"
	"testing"
)

// TestAtlasCoversKeys checks the generated atlas of every packed family:
// each sprite key resolves in the catalog (including every key that still
// has committed individual metadata), and a sample of sprites, masks and
// normal maps cut from the pages are byte-identical to their committed
// individual files. Git-ignored NG-1 intermediates are left out: CI never
// has them, and a local copy may predate the committed atlas.
func TestAtlasCoversKeys(t *testing.T) {
	root, err := artpkg.Locate()
	if err != nil {
		t.Skip("generated art not present:", err)
	}
	idxs, _ := filepath.Glob(filepath.Join(root, artpkg.MetadataRel, artpkg.AtlasMetaDir, "*.yaml"))
	if len(idxs) == 0 {
		t.Skip("no atlas generated (go run ./cmd/atlasgen)")
	}
	c := atlasArt(t)
	for _, idx := range idxs {
		family := strings.TrimSuffix(filepath.Base(idx), ".yaml")
		raw, err := os.ReadFile(idx)
		if err != nil {
			t.Fatal(err)
		}
		_, _, entries, err := artpkg.ParseAtlas(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 0 {
			t.Fatalf("%s: empty atlas", family)
		}
		for _, e := range entries {
			if !c.Has(family + "/" + e.Key) {
				t.Errorf("atlas key %s/%s does not resolve", family, e.Key)
			}
		}
		// every sprite that still has its own metadata is in the atlas
		if files, err := os.ReadDir(filepath.Join(root, artpkg.MetadataRel, family)); err == nil {
			for _, f := range files {
				if artpkg.Intermediate(family, f.Name()) {
					continue // git-ignored local render, not the committed artifact
				}
				if k, ok := strings.CutSuffix(f.Name(), ".yaml"); ok && !c.Has(family+"/"+k) {
					t.Errorf("%s/%s has metadata but is not served by the catalog", family, k)
				}
			}
		}
		// pixels from the pages equal the individual files
		step := max(1, len(entries)/16)
		compared := 0
		for i := 0; i < len(entries); i += step {
			e := entries[i]
			sp := c.Sprite(family + "/" + e.Key)
			file := filepath.Join(root, "generated", "world", family, e.Key+".png")
			if _, err := os.Stat(file); err != nil || artpkg.Intermediate(family, e.Key+".png") {
				continue // individual file pruned or a stale-able local intermediate
			}
			want, err := artpkg.DecodeNRGBA(file)
			if err != nil {
				t.Fatal(err)
			}
			if sp.Pix.Bounds() != want.Bounds() || !bytes.Equal(sp.Pix.Pix, want.Pix) {
				t.Errorf("%s/%s: atlas pixels differ from %s", family, e.Key, file)
			}
			if sp.Mask != nil {
				wm, err := artpkg.DecodeNRGBA(strings.TrimSuffix(file, ".png") + "_mask.png")
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(sp.Mask.Pix, wm.Pix) {
					t.Errorf("%s/%s: atlas mask differs from its file", family, e.Key)
				}
			}
			nf := strings.TrimSuffix(file, ".png") + "_n.png"
			if wn, err := artpkg.DecodeNRGBA(nf); err == nil {
				n := sp.Src.NormalImage(sp)
				if n == nil || n.Bounds() != wn.Bounds() {
					t.Errorf("%s/%s: atlas normal map missing or the wrong size", family, e.Key)
				} else if !sameVisible(n, wn) {
					t.Errorf("%s/%s: atlas normal map differs from its file", family, e.Key)
				}
			} else if sp.Src.Entry.Normal {
				t.Errorf("%s/%s: atlas has a normal map the file lacks", family, e.Key)
			}
			compared++
		}
		t.Logf("%s: %d sprites, %d compared with their files", family, len(entries), compared)
	}
}

// sameVisible reports whether a and b agree on alpha and, where a pixel is
// not fully transparent, on colour: the RGB of a transparent pixel is never
// drawn (Ebiten premultiplies on upload).
func sameVisible(a, b *image.NRGBA) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i+3] != b.Pix[i+3] || (a.Pix[i+3] != 0 && !bytes.Equal(a.Pix[i:i+3], b.Pix[i:i+3])) {
			return false
		}
	}
	return true
}
