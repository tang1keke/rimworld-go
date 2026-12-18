// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package gfx

import (
	"bytes"
	_ "embed"
	"image/color"
	"math"
	"strings"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

//go:embed fontdata/NotoSans-Regular.ttf
var notoRegular []byte

//go:embed fontdata/NotoSans-SemiBold.ttf
var notoSemiBold []byte

//go:embed fontdata/NotoSansCJK-KR-Regular-subset.otf
var notoKoreanRegular []byte

//go:embed fontdata/NotoSansCJK-KR-SemiBold-subset.otf
var notoKoreanSemiBold []byte

// Align is a text style's horizontal alignment about its x.
type Align uint8

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// TextColor is the default text colour (NG-1 §1.2 uiText).
var TextColor = color.RGBA{R: 0xE8, G: 0xE4, B: 0xDA, A: 0xFF}

// TextStyle is how a run of UI text is drawn.
type TextStyle struct {
	Size  float64
	Bold  bool
	Color color.Color
	Align Align
}

// SmallSize and LargerSmallSize are the Small style's pixel sizes, normal and
// with the larger-small-text option on (OPT-009): the Body size.
const (
	SmallSize       = 11
	LargerSmallSize = BodySize
)

// The reference game's three text sizes (UIS-012, UIS-013), as Noto Sans
// pixel sizes with the same cap height (tiny cap 8, small cap 10, medium cap
// 15) and their line pitches.
const (
	BodySize   = 14
	TitleSize  = 21
	SmallPitch = 15
	BodyPitch  = 16
	TitlePitch = 24
)

// The type scale (NG-1 §1.1, UIS-012) in logical pixels. Faces are
// rasterised at Size x the UI scale (PLAY-012), so text is always sharp;
// positions and metrics stay logical. Small, Body and Title are the
// reference sizes; Label is Body in our SemiBold. Large has no reference
// size and goes as its last callers move to Title or Body; Huge is for the
// main menu and splash only.
var (
	Small = TextStyle{Size: SmallSize}
	Body  = TextStyle{Size: BodySize}
	Label = TextStyle{Size: BodySize, Bold: true}
	Large = TextStyle{Size: 16, Bold: true}
	Title = TextStyle{Size: TitleSize, Bold: true}
	Huge  = TextStyle{Size: 32, Bold: true}
)

// pitchOf is the line pitch of a face size in logical pixels: the
// reference pitch for its three sizes, else 0 (ascent + descent + 2).
func pitchOf(size float64) float64 {
	switch size {
	case SmallSize:
		return SmallPitch
	case BodySize:
		return BodyPitch
	case TitleSize:
		return TitlePitch
	}
	return 0
}

// faceKey is a face's pixel size and weight.
type faceKey struct {
	size   float64
	bold   bool
	korean bool
}

var (
	fontMu      sync.Mutex
	fontSources [2]*text.GoTextFaceSource
	koreanFont  [2]*text.GoTextFaceSource
	fontFaces   = map[faceKey]text.Face{}
)

// ForgetFonts drops the fonts and with them Ebitengine's cache of shaped text,
// which evicts on the game loop's tick. Tests have no loop, so they call this.
func ForgetFonts() {
	fontMu.Lock()
	defer fontMu.Unlock()
	fontSources = [2]*text.GoTextFaceSource{}
	koreanFont = [2]*text.GoTextFaceSource{}
	clear(fontFaces)
}

// FaceSize is the pixel size a style is rasterised at under UI scale s,
// and k = that size / the style size (the glyph scale). At s = 1 it is
// the style size. Otherwise it is floored to whole pixels: the shaper
// rounds a fractional size up to the next whole ppem, which would make
// text wider than the layout measured. Whole sizes scale linearly, so
// logical widths (physical / k) match s = 1 to well under a pixel, and
// the drawn text never exceeds its scaled box (it may be up to one ppem
// smaller).
func FaceSize(size, s float64) (px, k float64) {
	if s == 1 || size <= 0 {
		return size, 1
	}
	px = max(1, math.Floor(size*s+1e-6))
	return px, px / size
}

// face returns the cached face for a style at UI scale s and its glyph
// scale k (call with fontMu held).
func face(st TextStyle, s float64, korean bool) (text.Face, float64) {
	px, sc := FaceSize(sizeOf(st), s)
	k := faceKey{size: px, bold: st.Bold, korean: korean}
	if f, ok := fontFaces[k]; ok {
		return f, sc
	}
	i := 0
	if st.Bold {
		i = 1
	}
	if fontSources[i] == nil {
		data := notoRegular
		if st.Bold {
			data = notoSemiBold
		}
		src, err := text.NewGoTextFaceSource(bytes.NewReader(data))
		if err != nil {
			panic("ui font: " + err.Error()) // embedded data: a broken build, not a runtime state
		}
		fontSources[i] = src
	}
	f := &text.GoTextFace{Source: fontSources[i], Size: k.size}
	if !korean {
		fontFaces[k] = f
		return f, sc
	}
	if koreanFont[i] == nil {
		b := notoKoreanRegular
		if k.bold {
			b = notoKoreanSemiBold
		}
		source, err := text.NewGoTextFaceSource(bytes.NewReader(b))
		if err != nil {
			panic("ui Korean font: " + err.Error())
		}
		koreanFont[i] = source
	}
	merged, err := text.NewMultiFace(f, &text.GoTextFace{Source: koreanFont[i], Size: k.size})
	if err != nil {
		panic("ui Korean font fallback: " + err.Error())
	}
	fontFaces[k] = merged
	return merged, sc
}

// needsKoreanFallback limits the extra shaping work to CJK text; ordinary
// Latin UI retains its original face, measurements, and cache.
func needsKoreanFallback(s string) bool {
	// original tuning: select the CJK/Hangul Unicode blocks for font fallback.
	for _, r := range s {
		if r >= 0x3000 && r <= 0xD7FF || r >= 0x1100 && r <= 0x11FF {
			return true
		}
	}
	return false
}

// sizeOf is the pixel size st is drawn at: Small grows to LargerSmallSize
// with the larger-small-text option on.
func sizeOf(st TextStyle) float64 {
	if st.Size == SmallSize && cur.largerSmall {
		return LargerSmallSize
	}
	return st.Size
}

// Text draws s with its top-left at logical (x, y) (or its top-centre/
// top-right for centred/right-aligned styles). Newlines start new lines.
// It draws at physical (x, y) x the UI scale with a face of that size, a
// logical line height apart.
func Text(dst *ebiten.Image, s string, x, y float64, st TextStyle) {
	if deferring(dst) { // world_scale.go: drawn at native size after the map
		deferText(s, x, y, st)
		return
	}
	sc := UIScale()
	fontMu.Lock()
	defer fontMu.Unlock()
	f, k := face(st, sc, needsKoreanFallback(s))
	op := &text.DrawOptions{}
	op.GeoM.Translate(x*sc, y*sc)
	op.LineSpacing = logicalLineH(f, k, sizeOf(st)) * sc
	switch st.Align {
	case AlignCenter:
		op.PrimaryAlign = text.AlignCenter
	case AlignRight:
		op.PrimaryAlign = text.AlignEnd
	}
	c := st.Color
	if c == nil {
		c = TextColor
	}
	op.ColorScale.ScaleWithColor(c)
	if cur.drawTrace != nil && s != "" {
		traceText(dst, s, f, op, x*sc, y*sc, st.Align, k*sizeOf(st))
	}
	text.Draw(dst, s, f, op)
}

// traceText reports a text run to cur.drawTrace: the physical box its glyphs
// cover, from the anchor (px, py) its alignment is about (tests only).
func traceText(dst *ebiten.Image, s string, f text.Face, op *text.DrawOptions, px, py float64, a Align, pxSize float64) {
	w, h := text.Measure(s, f, op.LineSpacing)
	switch a {
	case AlignCenter:
		px -= w / 2
	case AlignRight:
		px -= w
	}
	emitEvent(dst, TraceEvent{Kind: "text", Text: s, X: float32(px), Y: float32(py), W: float32(w), H: float32(h), Size: float32(pxSize)})
}

// Measure is the logical size of s drawn in st: measured on the scaled
// face, divided by its glyph scale.
func Measure(s string, st TextStyle) (w, h float64) {
	sc := HUDScale() // text is drawn at the HUD scale, also from a world pass
	fontMu.Lock()
	defer fontMu.Unlock()
	f, k := face(st, sc, needsKoreanFallback(s))
	w, h = text.Measure(s, f, logicalLineH(f, k, sizeOf(st))*k)
	if k != 1 {
		w, h = w/k, h/k
	}
	return w, h
}

// LineH is the logical line height of st: the reference pitch for Small,
// Body and Title (pitchOf), else ascent + descent + 2 px leading.
func LineH(st TextStyle) float64 {
	sc := HUDScale()
	fontMu.Lock()
	defer fontMu.Unlock()
	f, k := face(st, sc, false)
	return logicalLineH(f, k, sizeOf(st))
}

// How far Noto Sans's glyphs reach from the baseline, in em: ascenders
// above, descenders below (the line box's ascent and descent add room for
// accents).
const (
	glyphAbove = 0.76
	glyphBelow = 0.24
)

// CenterTop is the top to draw one line of st at (as Text takes it) so its
// capitals are centred in the band [y, y+h]. It moves the line as little as
// needed to keep its ascenders and descenders inside the band; a band too
// short for both keeps the ascenders inside.
func CenterTop(y, h float64, st TextStyle) float64 {
	sc := HUDScale()
	fontMu.Lock()
	defer fontMu.Unlock()
	f, k := face(st, sc, false)
	m := f.Metrics()
	asc, capH := m.HAscent/k, m.CapHeight/k
	size := sizeOf(st)
	base := y + (h+capH)/2
	base = min(base, y+h-glyphBelow*size)
	base = max(base, y+glyphAbove*size)
	return base - asc
}

// logicalLineH is a face's line height in logical pixels (glyph scale k,
// style size size): its reference pitch, else ascent + descent + 2 px leading.
func logicalLineH(f text.Face, k, size float64) float64 {
	if p := pitchOf(size); p > 0 {
		return p
	}
	m := f.Metrics()
	if k == 1 {
		return m.HAscent + m.HDescent + 2
	}
	return (m.HAscent+m.HDescent)/k + 2
}

// WrapPx breaks s into lines no wider than maxW, on spaces; a word wider
// than maxW is broken by runes. Existing newlines are kept.
func WrapPx(s string, st TextStyle, maxW float64) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if w, _ := Measure(try, st); w <= maxW {
				line = try
				continue
			}
			if line != "" {
				out = append(out, line)
			}
			line = ""
			for w, _ := Measure(word, st); w > maxW && len([]rune(word)) > 1; w, _ = Measure(word, st) {
				r := []rune(word)
				n := len(r) - 1
				for n > 1 {
					if pw, _ := Measure(string(r[:n]), st); pw <= maxW {
						break
					}
					n--
				}
				out = append(out, string(r[:n]))
				word = string(r[n:])
			}
			line = word
		}
		out = append(out, line)
	}
	return out
}

// Ellipsize shortens s with "…" so it fits maxW.
func Ellipsize(s string, st TextStyle, maxW float64) string {
	if s == "" { // nothing to shorten: no lone "…" in a box too narrow for it
		return ""
	}
	if w, _ := Measure(s, st); w <= maxW {
		return s
	}
	r := []rune(s)
	for n := len(r) - 1; n > 0; n-- {
		t := string(r[:n]) + "…"
		if w, _ := Measure(t, st); w <= maxW {
			return t
		}
	}
	return "…"
}

// WithColor is st drawn in c.
func WithColor(st TextStyle, c color.Color) TextStyle {
	st.Color = c
	return st
}

// LineStep is the whole-pixel line height of st.
func LineStep(st TextStyle) float32 {
	return float32(math.Ceil(LineH(st)))
}

// MaxTextW is the widest of lines in st.
func MaxTextW(lines []string, st TextStyle) float32 {
	var w float32
	for _, l := range lines {
		w = max(w, TextW(l, st))
	}
	return w
}

// TextW is the width of s in style st.
func TextW(s string, st TextStyle) float32 {
	w, _ := Measure(s, st)
	return float32(w)
}
