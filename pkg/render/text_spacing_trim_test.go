package render

import (
	"bytes"
	"maps"
	"math"
	"reflect"
	"testing"
	"unicode/utf8"

	"mazarin/textshape"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// halvingFont is a font with the features halt and vhal.
const halvingFont = "../pkg/visualtest/testdata/wpt-css3/fonts/noto/cjk/NotoSansCJKjp-Regular-subset-halt.otf"

// useContextualSpacingFace is useFace with halvingFont whose feature palt is
// renamed to chws. As that it halves every full-width punctuation mark.
func useContextualSpacingFace(t *testing.T, r *Renderer, rule css.FontFaceRule) {
	t.Helper()
	useFacesFrom(r, func(string) ([]byte, error) {
		font, err := repoFontFetcher(halvingFont)
		if n := bytes.Count(font, []byte("palt")); err == nil && n != 1 {
			t.Errorf("palt is in the font %d times", n)
		}
		return bytes.Replace(font, []byte("palt"), []byte("chws"), 1), err
	}, faceOf(rule, "chws.otf"))
}

// When layout halves full-width punctuation, text drawn as strings is as in the
// shape result: each string starts where layout has its first character, and the
// strings of two parts, cut anywhere, are together as long as the result.
func TestTextSpacingTrim_StringsAreWhereTheyAreLaidOut(t *testing.T) {
	const face = "LOU1577"
	const pairs = "国）（国国"
	for _, tt := range []struct {
		name            string
		style           map[string]string
		text            string
		rtl             bool
		alternates      bool   // FontVariantAlternates, which make paint draw strings
		featureSettings string // of the face, which do too
		contextual      bool   // the font is that of useContextualSpacingFace
	}{
		{name: "font-variant-alternates", text: pairs, alternates: true},
		{name: "a face with feature settings", text: pairs, featureSettings: `"liga" 1`},
		{name: "letter-spacing", style: map[string]string{"letter-spacing": "4px"}, text: pairs, alternates: true},
		{name: "word-spacing", style: map[string]string{"word-spacing": "4px"}, text: "国）（国 ）（国", alternates: true},
		{name: "two fonts", style: map[string]string{"font-family": "serif"}, text: "ab）（国ab）（", alternates: true},
		{name: "small caps", style: map[string]string{"font-family": "serif", "font-variant-caps": "small-caps"}, text: "国）（国）", alternates: true},
		{name: "a line separator", text: "国\u2028国）（国", alternates: true},
		{name: "right to left, letter-spacing", style: map[string]string{"letter-spacing": "4px"}, text: pairs, rtl: true, alternates: true},
		{name: "right to left, emphasis marks", style: map[string]string{"text-emphasis-style": "dot"}, text: pairs, rtl: true},
		{name: "the font's chws", text: pairs, alternates: true, contextual: true},
		{name: "the font's chws, letter-spacing", style: map[string]string{"letter-spacing": "4px"}, text: pairs, alternates: true, contextual: true},
		{name: "the author's chws", style: map[string]string{"font-feature-settings": `"chws" 1`}, text: pairs, alternates: true, contextual: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, rec, _ := recordingRenderer(t)
			rule := css.FontFaceRule{Family: face, FeatureSettings: tt.featureSettings}
			if tt.contextual {
				useContextualSpacingFace(t, r, rule)
			} else {
				useFace(r, rule, halvingFont)
			}
			style := map[string]string{"font-family": face, "font-size": "40px"}
			maps.Copy(style, tt.style)
			newLayer := shapedTextLayer
			if tt.rtl {
				newLayer = rightToLeftTextLayer
			}
			layer := newLayer(r, style, tt.text)
			if tt.alternates {
				layer.FontVariantAlternates = []textshape.FontFeature{feature("salt", 1)}
			}
			result := layer.Box.TextShapeResult
			if !hasHalvedCluster(result, layer.FontSize) {
				t.Fatal("nothing is halved in the shape result")
			}

			fontID := r.fontIDForLayer(layer)
			for i := range tt.text {
				before, after := layer.textPart(0, i), layer.textPart(i, len(tt.text))
				if got := r.measureTextPart(before, fontID) + r.measureTextPart(after, fontID); math.Abs(got-result.Width) > 0.01 {
					t.Errorf("the strings of two parts cut at %d are %v long, want %v", i, got, result.Width)
				}
			}

			if layer.hasVariantCaps() {
				// Its strings are drawn as the glyphs of the shaper.
				r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
				ascent, _ := r.fontAscentAndDescent(layer, layer.FontSize)
				if want := wantGlyphRuns(r, layer, layer.Box.X, math.Round(layer.Box.Y+ascent)); !reflect.DeepEqual(rec.glyphRuns, want) || len(rec.strings) != 0 {
					t.Errorf("DrawGlyphs calls = %+v and strings %q, want %+v alone", rec.glyphRuns, rec.strings, want)
				}
				return
			}

			drawn := drawnStrings(t, r, rec, layer)
			// Emphasis marks are drawn after the text.
			for i, offset := 0, 0; offset < len(tt.text); i++ {
				if i == len(drawn) {
					t.Fatalf("strings drawn: %q, want the whole of %q", drawn, tt.text)
				}
				logical := offset
				if tt.rtl {
					logical = len(tt.text) - offset
				}
				want := layer.Box.X + result.CaretPositionForOffset(logical, text.GraphemeClusterEnds(tt.text))
				if got := rec.origins[i].X; math.Abs(got-want) > 0.01 {
					t.Errorf("%q is drawn at %v, want %v", drawn[i], got, want)
				}
				for range drawn[i] { // a line separator, 3 bytes, is drawn as a space; right-to-left texts have none
					_, size := utf8.DecodeRuneInString(tt.text[offset:])
					offset += size
				}
			}
		})
	}
}

// An underline in Ahem skips the characters of a fallback font where layout has
// them, those after a halved pair included.
func TestTextSpacingTrim_UnderlineSkipsCharactersWhereTheyAreLaidOut(t *testing.T) {
	const str = "X国）（国X"
	r, _, _ := recordingRenderer(t)
	useFaces(r, faceOf(css.FontFaceRule{Family: "Ahem"}, "Ahem.ttf"), faceOf(css.FontFaceRule{Family: "fallback"}, halvingFont))
	layer := shapedTextLayer(r, map[string]string{"font-family": "Ahem, fallback", "font-size": "40px"}, str)
	result := layer.Box.TextShapeResult
	if !hasHalvedCluster(result, layer.FontSize) {
		t.Fatal("nothing is halved in the shape result")
	}

	glyphs := r.skipInkGlyphs(layer, str, r.fontIDForLayer(layer), 0)
	ends := text.GraphemeClusterEnds(str)
	if len(glyphs) != len(ends) {
		t.Fatalf("%d characters are skipped, want %d", len(glyphs), len(ends))
	}
	positions := result.CaretPositionsForOffsets(append([]int{0}, ends...), ends)
	for i, got := range glyphs {
		want := glyphExtent{Start: positions[i], End: positions[i+1]}
		if math.Abs(got.Start-want.Start) > 0.01 || math.Abs(got.End-want.End) > 0.01 {
			t.Errorf("character %d of %q is skipped at %v, want %v", i, str, got, want)
		}
	}
}

// hasHalvedCluster reports whether a cluster of result is half of size long, but
// for the spacing after it.
func hasHalvedCluster(result *text.ShapeResult, size float64) bool {
	for _, c := range result.Clusters() {
		if math.Abs(c.Advance-c.Spacing-size/2) < 0.01 {
			return true
		}
	}
	return false
}
