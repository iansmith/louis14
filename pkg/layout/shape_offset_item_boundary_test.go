package layout

import (
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// advanceBefore is the sum of the advances of the glyphs of result whose
// characters come before the byte offset end.
func advanceBefore(result *text.ShapeResult, end int) (w float64) {
	for _, run := range result.Runs {
		for _, g := range run.Glyphs {
			if g.CharacterIndex < end {
				w += g.Advance
			}
		}
	}
	return w
}

// A glyph is drawn where the advances before it end, whatever else is in
// the text: HarfBuzz gives the kerning of " A" in Liberation Serif as a
// shorter space when the text is all in the font, and half of it as an x
// offset on the "A" when the text also holds a character the font lacks
// (text.foldXOffsets folds the offset into the advances).
func TestGlyphOriginIndependentOfFallbackRun(t *testing.T) {
	style := makeStyle("display", "block", "font-size", "32px")
	font := resolveFont(style, text.DefaultFontConfig())

	const fallback, rest = "水", " ABCDEF"
	alone := font.Shape(rest, nil, 32, nil)
	if len(alone.Runs) != 1 || !strings.Contains(alone.Runs[0].FontPath, "LiberationSerif") {
		t.Fatalf("%q is not shaped in Liberation Serif alone: %+v", rest, alone.Runs)
	}
	withFallback := font.Shape(fallback+rest, nil, 32, nil)
	if len(withFallback.Runs) != 2 {
		t.Fatalf("%q: %d runs, want a fallback run and the primary font's", fallback+rest, len(withFallback.Runs))
	}
	fallbackWidth := font.Shape(fallback, nil, 32, nil).Width
	want := advanceBefore(alone, len(" "))
	if got := advanceBefore(withFallback, len(fallback+" ")) - fallbackWidth; got != want {
		t.Errorf("the space before A advances %v after a fallback run, %v without one", got, want)
	}
	if got, want := withFallback.Width, fallbackWidth+alone.Width; got != want {
		t.Errorf("width %v, want %v", got, want)
	}
}

// The same in layout: text split at a span starts where it does in one
// text node. Blink shapes the text of adjacent items in one font together
// (InlineNode::ShapeText, core/layout/inline/inline_node.cc:1551 @
// a9f50e52). WPT css-text-decor/text-decoration-skip-spaces-001.html and
// its reference differ in just that.
func TestTextAfterFallbackRunStartsAtSameOffsetInSpan(t *testing.T) {
	block := makeStyle("display", "block", "font-size", "32px")
	inline := makeStyle("display", "inline", "font-size", "32px")
	span := makeNode("span", makeTextNode("ABCDEF"))
	div := makeNode("div", makeTextNode("水 "), span)
	fonts := text.DefaultFontConfig()
	line := firstLineIn(t, div, map[*html.Node]*css.Style{div: block, span: inline}, WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}, fonts)
	if len(line.Results) == 0 {
		t.Fatal("no results")
	}
	font := resolveFont(block, fonts)
	// Where one text node's "A" is drawn: after the fallback glyph and the
	// space as the primary font shapes it before "ABCDEF".
	want := font.Shape("水", nil, 32, nil).Width + advanceBefore(font.Shape(" ABCDEF", nil, 32, nil), len(" "))
	if got := line.Results[0].InlineSize; got != want {
		t.Errorf("the text before the span is %v wide, want %v", got, want)
	}
}

// A glyph a feature places by itself keeps its advances: palt gives "（" a
// shorter advance and an x offset, the same wherever the glyph stands, and
// paint applies that offset again when it shapes a box that starts with it
// (text.contextualXOffsets).
func TestSinglePositioningOffsetIsNotFolded(t *testing.T) {
	style := makeStyle("display", "block", "font-family", "Noto Sans CJK SC", "font-size", "32px", "font-feature-settings", `"palt"`)
	font := resolveFont(style, text.DefaultFontConfig())
	features := text.GetFontFeatures(style)

	const first, second = "あ", "（"
	plain := font.Shape(second, nil, 32, nil).Width
	alone := font.Shape(second, nil, 32, features).Width
	if alone >= plain {
		t.Fatalf("palt does not shorten %q: %v with it, %v without", second, alone, plain)
	}
	want := font.Shape(first, nil, 32, features).Width
	both := font.Shape(first+second, nil, 32, features)
	if got := advanceBefore(both, len(first)); got != want {
		t.Errorf("%q advances %v before %q, %v alone", first, got, second, want)
	}
	if got := both.Width; got != want+alone {
		t.Errorf("width %v, want %v", got, want+alone)
	}
}
