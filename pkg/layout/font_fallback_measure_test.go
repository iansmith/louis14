package layout

import "testing"

// Layout measures each character of a text in the first font of the
// font-family list that has a glyph for it, where it measured the whole
// text with one font (HarfBuzzShaper::ShapeSegment,
// third_party/blink/renderer/platform/fonts/shaping/harfbuzz_shaper.cc:
// 982-1141 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// A face restricted to U+26 by unicode-range serves the ampersand alone:
// the text is as wide as the same text with only the ampersand set in the
// face's family.
func TestTextMeasuredPerCharacterInUnicodeRangeFace(t *testing.T) {
	tb, rb := layoutWithFontFace(t, `@font-face { font-family: amp; src: url(Ahem.ttf); unicode-range: U+26; }
@font-face { font-family: all; src: url(Ahem.ttf); }`, "amp",
		`<!DOCTYPE html><style>div { display: inline-block; font-size: 20px }</style>
<div id="t" style="font-family: amp, serif">a&amp;b</div><br>
<div id="r" style="font-family: serif">a<span style="font-family: all">&amp;</span>b</div>`)
	if tb.Width != rb.Width {
		t.Errorf("text width = %v, want %v: serif a and b around a 20px Ahem ampersand", tb.Width, rb.Width)
	}
}

// A character the family's font has no glyph for is measured in the next
// family's font, in the line and in the min- and max-content sizes.
func TestTextMeasuredInNextFamilyForMissingGlyph(t *testing.T) {
	tb, rb := layoutWithFontFace(t, `@font-face { font-family: all; src: url(Ahem.ttf); }`, "all",
		`<!DOCTYPE html><style>div { display: inline-block; font-size: 20px }</style>
<div id="t" style="font-family: all, serif">X&#x2192;X</div><br>
<div id="r"><span style="font-family: all">X</span><span style="font-family: serif">&#x2192;</span><span style="font-family: all">X</span></div>`)
	if tb.Width != rb.Width {
		t.Errorf("text width = %v, want %v: the arrow as wide as serif has it", tb.Width, rb.Width)
	}
}

// Upright vertical text advances by the vertical advance of each
// character's own font.
func TestVerticalTextMeasuredInNextFamilyForMissingGlyph(t *testing.T) {
	tb, rb := layoutWithFontFace(t, `@font-face { font-family: all; src: url(Ahem.ttf); }`, "all",
		`<!DOCTYPE html><style>div { display: inline-block; writing-mode: vertical-rl; text-orientation: upright; font-size: 20px }</style>
<div id="t" style="font-family: all, serif">X&#x2192;X</div><br>
<div id="r"><span style="font-family: all">X</span><span style="font-family: serif">&#x2192;</span><span style="font-family: all">X</span></div>`)
	if tb.Height != rb.Height {
		t.Errorf("text height = %v, want %v", tb.Height, rb.Height)
	}
}

// A run mixing Latin with a character only the fallback font covers
// measures the fallback font's advance for it, not .notdef's: Ahem has no
// alpha, and no family after it is named, so the alpha is measured in the
// script fallback font, serif.
func TestTextMeasuredInFallbackFontForMissingGlyph(t *testing.T) {
	tb, rb := layoutWithFontFace(t, `@font-face { font-family: all; src: url(Ahem.ttf); }`, "all",
		`<!DOCTYPE html><style>div { display: inline-block; font-size: 20px }</style>
<div id="t" style="font-family: all">X&#x3B1;X</div><br>
<div id="r"><span style="font-family: all">X</span><span style="font-family: serif">&#x3B1;</span><span style="font-family: all">X</span></div>`)
	if tb.Width != rb.Width {
		t.Errorf("text width = %v, want %v: the alpha as wide as the fallback font has it", tb.Width, rb.Width)
	}
}
