// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package art

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// syntheticAtlas writes a packed family "dummy" of n sprites, one per page,
// into a fresh assets root: sprite i has a (4+i)x3 block at (i,2) in a
// 24x16 canvas, packed at (1,1) of its page. It returns the root.
func syntheticAtlas(t *testing.T, n int) string {
	t.Helper()
	return syntheticAtlasFamily(t, "dummy", n)
}

// syntheticAtlasFamily is syntheticAtlas for any family name.
func syntheticAtlasFamily(t *testing.T, family string, n int) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "palettes"), 0o755); err != nil {
		t.Fatal(err)
	}
	base := "version: 1\ntints:\n  skin:  {pale: \"#f0d3be\"}\n"
	if err := os.WriteFile(filepath.Join(root, "palettes", "base.yaml"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	var y strings.Builder
	fmt.Fprintf(&y, "version: 1\nfamily: %s\nmax: 64\npages: %d\nsprites:\n", family, n)
	for i := 0; i < n; i++ {
		w := 4 + i
		page := image.NewNRGBA(image.Rect(0, 0, 40, 20))
		mask := image.NewGray(image.Rect(0, 0, 40, 20))
		norm := image.NewNRGBA(image.Rect(0, 0, 40, 20))
		for k := 0; k < len(norm.Pix); k += 4 {
			norm.Pix[k], norm.Pix[k+1], norm.Pix[k+2], norm.Pix[k+3] = 128, 128, 255, 255
		}
		for py := 0; py < 3; py++ {
			for px := 0; px < w; px++ {
				page.SetNRGBA(1+px, 1+py, color.NRGBA{uint8(10 * i), uint8(px), uint8(py), 255})
				mask.SetGray(1+px, 1+py, color.Gray{uint8(100 + px)})
				norm.SetNRGBA(1+px, 1+py, color.NRGBA{128, uint8(i), 255, 255}) // pages are opaque RGB
			}
		}
		writeTestPNG(t, filepath.Join(root, "generated", "atlas", fmt.Sprintf("%s_%d.png", family, i)), page)
		writeTestPNG(t, filepath.Join(root, "generated", "atlas", fmt.Sprintf("%s_%d_mask.png", family, i)), mask)
		writeTestPNG(t, filepath.Join(root, "generated", "atlas", fmt.Sprintf("%s_%d_n.png", family, i)), norm)
		fmt.Fprintf(&y, "  s%d:\n    page: %d\n    rect: [1, 1, %d, 3]\n    trim: [%d, 2]\n    normal: %t\n", i, i, w, i, i%2 == 0)
		fmt.Fprintf(&y, "    id: \"core:%s/s%d\"\n    image: generated/atlas/%s_%d.png\n    scale: 2\n", family, i, family, i)
		fmt.Fprintf(&y, "    canvas: [24, 16]\n    footprint: [1, 1]\n    origin_px: [3, 4]\n")
		fmt.Fprintf(&y, "    tint:\n      group: skin\n      mask: generated/atlas/%s_%d_mask.png\n", family, i)
		fmt.Fprintf(&y, "    attachments:\n      hold: [1.5, 2.5]\n")
	}
	mp := filepath.Join(root, "metadata", "atlas", family+".yaml")
	if err := os.MkdirAll(filepath.Dir(mp), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp, []byte(y.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestParseSpriteAtlas(t *testing.T) {
	t.Parallel()
	src := `# generated
version: 1
family: pawn
max: 4096
pages: 2
sprites:
  a:
    page: 1
    rect: [5, 6, 7, 8]
    trim: [1, 2]
    normal: true
    id: "core:pawn/a"
    image: generated/atlas/pawn_1.png
    canvas: [20, 30]
    tint:
      group: skin
      mask: generated/atlas/pawn_1_mask.png
  b:
    page: 0
    rect: [0, 0, 1, 1]
    trim: [0, 0]
    normal: false
    id: "core:pawn/b"
    image: generated/atlas/pawn_0.png
    canvas: [2, 2]
`
	fam, pages, es, err := ParseAtlas(src)
	if err != nil {
		t.Fatal(err)
	}
	if fam != "pawn" || pages != 2 || len(es) != 2 {
		t.Fatalf("got %q %d %d", fam, pages, len(es))
	}
	a := es[0]
	if a.Key != "a" || a.Page != 1 || a.Rect != image.Rect(5, 6, 12, 14) || a.Trim != image.Pt(1, 2) || !a.Normal {
		t.Fatalf("entry a = %+v", a)
	}
	m, err := ParseMeta(a.Meta)
	if err != nil {
		t.Fatalf("embedded metadata does not parse: %v\n%s", err, a.Meta)
	}
	if m.ID != "core:pawn/a" || m.Image != "generated/atlas/pawn_1.png" || m.Canvas != [2]int{20, 30} ||
		m.TintGroup != "skin" || m.TintMask != "generated/atlas/pawn_1_mask.png" {
		t.Fatalf("meta = %+v", m)
	}
	if es[1].Normal || es[1].Page != 0 {
		t.Fatalf("entry b = %+v", es[1])
	}
	for _, bad := range []string{
		"pages: x\n",
		"sprites:\n  a:\n    page: x\n",
		"sprites:\n  a:\n    rect: [1, 2]\n",
		"sprites:\n  a:\n    trim: [1]\n",
		"sprites:\n  a:\n    rect: 1,2,3,4\n",
		"sprites:\n  a:\n    rect: [1, 2, 3, z]\n",
	} {
		if _, _, _, err := ParseAtlas(bad); err == nil {
			t.Errorf("ParseAtlas(%q) accepted bad input", bad)
		}
	}
}

func TestLoadAtlasCutsSpritesLikeFiles(t *testing.T) {
	t.Parallel()
	root := syntheticAtlas(t, 7) // more pages than AtlasPageCache: eviction is exercised
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Sprites) != 7 {
		t.Fatalf("%d sprites, want 7", len(c.Sprites))
	}
	for pass := 0; pass < 2; pass++ { // the second pass re-reads evicted pages
		for i := 0; i < 7; i++ {
			key := fmt.Sprintf("dummy/s%d", i)
			if !c.Has(key) {
				t.Fatalf("%s missing", key)
			}
			sp := c.Sprite(key)
			if sp.Pix.Bounds().Size() != (image.Point{24, 16}) {
				t.Fatalf("%s: canvas %v, want 24x16", key, sp.Pix.Bounds().Size())
			}
			if sp.Meta.Origin != [2]float64{3, 4} || sp.Meta.Attach["hold"] != [2]float64{1.5, 2.5} || sp.Meta.TintGroup != "skin" {
				t.Fatalf("%s: metadata changed: %+v", key, sp.Meta)
			}
			w := 4 + i
			for y := 0; y < 16; y++ {
				for x := 0; x < 24; x++ {
					inBlock := x >= i && x < i+w && y >= 2 && y < 5
					wantPix, wantMask := color.NRGBA{}, color.NRGBA{0, 0, 0, 255}
					if inBlock {
						px, py := x-i, y-2
						wantPix = color.NRGBA{uint8(10 * i), uint8(px), uint8(py), 255}
						g := uint8(100 + px)
						wantMask = color.NRGBA{g, g, g, 255}
					}
					if got := sp.Pix.NRGBAAt(x, y); got != wantPix {
						t.Fatalf("%s pix (%d,%d) = %v, want %v", key, x, y, got, wantPix)
					}
					if got := sp.Mask.NRGBAAt(x, y); got != wantMask {
						t.Fatalf("%s mask (%d,%d) = %v, want %v", key, x, y, got, wantMask)
					}
				}
			}
			n := sp.Src.NormalImage(sp)
			if (i%2 == 0) != (n != nil) {
				t.Fatalf("%s: normal map present = %v", key, n != nil)
			}
			if n != nil {
				// RGB from the page, alpha from the sprite; transparent flat blue elsewhere
				if n.Bounds().Size() != sp.Pix.Bounds().Size() || n.NRGBAAt(i, 2) != (color.NRGBA{128, uint8(i), 255, 255}) ||
					n.NRGBAAt(0, 0) != (color.NRGBA{128, 128, 255, 0}) {
					t.Fatalf("%s: normal map wrong: %v %v", key, n.NRGBAAt(i, 2), n.NRGBAAt(0, 0))
				}
			}
		}
	}
	if len(c.Sprites["dummy/s0"].Src.Atlas.Cache) > AtlasPageCache {
		t.Fatalf("page cache holds %d pages, want at most %d", len(c.Sprites["dummy/s0"].Src.Atlas.Cache), AtlasPageCache)
	}
}

func TestLoadAtlasPrefersPagesOverIndividualFiles(t *testing.T) {
	t.Parallel()
	root := syntheticAtlas(t, 1)
	// an individual file for the same family that must not be read
	mp := filepath.Join(root, "metadata", "dummy", "stray.yaml")
	if err := os.MkdirAll(filepath.Dir(mp), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp, []byte("id: \"core:dummy/stray\"\nimage: generated/world/dummy/missing.png\ncanvas: [2, 2]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if c.Has("dummy/stray") || !c.Has("dummy/s0") {
		t.Fatal("a packed family must be served from its atlas only")
	}
}

func TestLoadAtlasRejectsBrokenAtlases(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(root string){
		"missing page": func(root string) { os.Remove(filepath.Join(root, "generated", "atlas", "dummy_0.png")) },
		"rect outside page": func(root string) {
			p := filepath.Join(root, "metadata", "atlas", "dummy.yaml")
			b, _ := os.ReadFile(p)
			os.WriteFile(p, bytes.Replace(b, []byte("rect: [1, 1, 4, 3]"), []byte("rect: [39, 1, 4, 3]"), 1), 0o644)
		},
		"trim beyond canvas": func(root string) {
			p := filepath.Join(root, "metadata", "atlas", "dummy.yaml")
			b, _ := os.ReadFile(p)
			os.WriteFile(p, bytes.Replace(b, []byte("trim: [0, 2]"), []byte("trim: [22, 2]"), 1), 0o644)
		},
		"wrong family": func(root string) {
			p := filepath.Join(root, "metadata", "atlas", "dummy.yaml")
			b, _ := os.ReadFile(p)
			os.WriteFile(p, bytes.Replace(b, []byte("family: dummy"), []byte("family: other"), 1), 0o644)
		},
		"corrupt page": func(root string) {
			os.WriteFile(filepath.Join(root, "generated", "atlas", "dummy_0.png"), []byte("not a png"), 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := syntheticAtlas(t, 1)
			edit(root)
			if _, err := Load(root); err == nil {
				t.Fatal("want a load error")
			}
		})
	}
}

// A page that goes bad after load leaves a blank sprite, not a panic.
func TestAtlasSpriteSurvivesUnreadablePage(t *testing.T) {
	t.Parallel()
	root := syntheticAtlas(t, 1)
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"dummy_0.png", "dummy_0_mask.png", "dummy_0_n.png"} {
		os.WriteFile(filepath.Join(root, "generated", "atlas", f), []byte("garbage"), 0o644)
	}
	sp := c.Sprite("dummy/s0")
	if sp == nil || sp.Pix == nil || sp.Mask == nil || sp.Pix.Bounds().Size() != (image.Point{24, 16}) {
		t.Fatalf("sprite = %+v", sp)
	}
	if n := sp.Src.NormalImage(sp); n != nil {
		t.Fatal("an unreadable normal page must give no normal map")
	}
}

// TestPrewarmAsyncMatchesPrewarm: the background prewarm leaves exactly
// the compressed copies the synchronous one does (every page layer cut
// once), and sprites taken while it runs come out as without it.
func TestPrewarmAsyncMatchesPrewarm(t *testing.T) {
	t.Parallel()
	root := syntheticAtlas(t, 5)
	want, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	want.PrewarmAtlases()
	got, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	<-got.PrewarmAsync()
	for key, sp := range want.Sprites {
		g := got.Sprites[key]
		if sp.Src == nil || g == nil || g.Src == nil {
			t.Fatalf("%s: not atlas-backed", key)
		}
		if !sameLayers(g.Src.Z, sp.Src.Z) {
			t.Fatalf("%s: compressed copies differ from the synchronous prewarm", key)
		}
	}
	a := got.Sprites["dummy/s0"].Src.Atlas
	for pg := range a.Cut {
		for layer, done := range a.Cut[pg] {
			if !done {
				t.Fatalf("page %d layer %d not cut", pg, layer)
			}
		}
	}
	if a.Decodes != want.Sprites["dummy/s0"].Src.Atlas.Decodes || len(a.Cache) != 0 {
		t.Fatalf("decodes %d (sync %d), cache %d", a.Decodes, want.Sprites["dummy/s0"].Src.Atlas.Decodes, len(a.Cache))
	}

	// draws racing the prewarm (run with -race): same pixels as a plain load
	plain, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	racing, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	done := racing.PrewarmAsync()
	for i := 4; i >= 0; i-- {
		key := fmt.Sprintf("dummy/s%d", i)
		p, r := plain.Sprite(key), racing.Sprite(key)
		if !bytes.Equal(p.Pix.Pix, r.Pix.Pix) || !bytes.Equal(p.Mask.Pix, r.Mask.Pix) {
			t.Fatalf("%s: pixels differ while prewarming", key)
		}
		pn, rn := p.Src.NormalImage(p), r.Src.NormalImage(r)
		if (pn == nil) != (rn == nil) || pn != nil && !bytes.Equal(pn.Pix, rn.Pix) {
			t.Fatalf("%s: normal map differs while prewarming", key)
		}
	}
	<-done
}

func sameLayers(a, b [AtlasLayers][]byte) bool {
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

// TestIndexPreferFilesSkipsIntermediates: a git-ignored NG-1 render left
// over from an older make art is not served from its own file (the atlas
// page is), while a committed per-sprite file of the family still is.
func TestIndexPreferFilesSkipsIntermediates(t *testing.T) {
	t.Parallel()
	root := syntheticAtlasFamily(t, "pawn", 1)
	for _, name := range []string{"body_east", "body_f_avg_east"} {
		img := "generated/world/pawn/" + name + ".png"
		writeTestPNG(t, filepath.Join(root, img), image.NewNRGBA(image.Rect(0, 0, 2, 2)))
		mp := filepath.Join(root, "metadata", "pawn", name+".yaml")
		if err := os.MkdirAll(filepath.Dir(mp), 0o755); err != nil {
			t.Fatal(err)
		}
		meta := "id: \"core:pawn/" + name + "\"\nimage: " + img + "\ncanvas: [2, 2]\n"
		if err := os.WriteFile(mp, []byte(meta), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Index(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Has("pawn/s0") || !c.Has("pawn/body_east") {
		t.Fatal("the atlas key and the committed per-sprite file must be served")
	}
	if c.Has("pawn/body_f_avg_east") {
		t.Fatal("a git-ignored intermediate must not be served from its own file")
	}
}

func TestIntermediate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		family, name string
		want         bool
	}{
		{"pawn", "body_f_avg_east.yaml", true},
		{"pawn", "duster_leather_m_heavy_south_aim.png", true},
		{"pawn", "body_m_avg_east.yaml", false},
		{"pawn", "body_south.yaml", false},
		{"animal", "body_f_avg_east.yaml", false},
	} {
		if got := Intermediate(tc.family, tc.name); got != tc.want {
			t.Errorf("Intermediate(%s, %s) = %v, want %v", tc.family, tc.name, got, tc.want)
		}
	}
}

// TestIntermediateGlobsMatchGitignore keeps pawnIntermediateGlobs equal
// to the NG-1 block of .gitignore for the generated and metadata dirs.
func TestIntermediateGlobsMatchGitignore(t *testing.T) {
	t.Parallel()
	assets, err := Locate()
	if err != nil {
		t.Skip(err)
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(assets), ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"assets/generated/world/pawn/", "assets/metadata/pawn/"} {
		var got []string
		for line := range strings.Lines(string(raw)) {
			if g, ok := strings.CutPrefix(strings.TrimSpace(line), dir); ok {
				got = append(got, g)
			}
		}
		if !slices.Equal(got, pawnIntermediateGlobs[:]) {
			t.Errorf(".gitignore %s* = %v, pawnIntermediateGlobs = %v", dir, got, pawnIntermediateGlobs)
		}
	}
}
