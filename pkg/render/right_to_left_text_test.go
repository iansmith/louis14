package render

import (
	"bytes"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// rightToLeftTextLayer is shapedTextLayer for a fragment of a right-to-left
// level.
func rightToLeftTextLayer(r *Renderer, props map[string]string, s string) *PaintLayer {
	layer := shapedTextLayer(r, props, s)
	layer.Box.BidiLevel = 1
	layer.Box.TextShapeResult = r.fontOfLayer(layer).Shape(s, []text.DirectionRun{{End: len(s), RTL: true}}, layer.FontSize, layer.FontFeatures)
	return layer
}

// hebrewAndHan is a right-to-left text that serif20 sets in two fonts, and
// hebrewAndHanVisual the same text along the line, from left to right.
const (
	hebrewAndHan       = "(אב]人"
	hebrewAndHanVisual = "人[בא)"
)

// A right-to-left fragment is painted from the glyphs of the shape result
// layout made, which are in the order of the line, and its text is not shaped
// again (ShapeResultView::ForEachGlyph, platform/fonts/shaping/
// shape_result_view.cc:521-541 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestDrawTextSegment_RightToLeftFragmentDrawsItsShapeResult(t *testing.T) {
	for _, tt := range []struct{ name, text string }{
		{"two fonts", hebrewAndHan},
		{"joined letters", "ععع"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, rec, _ := recordingRenderer(t)
			layer := rightToLeftTextLayer(r, serif20, tt.text)
			r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
			// At the baseline: the box's top and the font's ascent.
			if want := wantGlyphRuns(r, layer, layer.Box.X, 26); !reflect.DeepEqual(rec.glyphRuns, want) {
				t.Errorf("DrawGlyphs calls = %+v, want %+v", rec.glyphRuns, want)
			}
			if len(rec.strings) != 0 {
				t.Errorf("strings drawn: %q, want none", rec.strings)
			}
		})
	}
}

// HarfBuzz mirrors the brackets of a right-to-left text, and paint does not
// mirror them again: the "(" the text begins with is drawn as ")", at the
// line's right.
func TestDrawTextSegment_RightToLeftBracketsAreMirroredOnce(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := rightToLeftTextLayer(r, serif20, "(אב]")
	r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
	var got []uint32
	for _, call := range rec.glyphRuns {
		got = append(got, call.glyphs...)
	}
	if len(got) != 4 {
		t.Fatalf("%d glyphs drawn, want 4", len(got))
	}
	runs := layer.Box.TextShapeResult.Runs
	glyphOf := func(run text.ShapeResultRun, c rune) uint32 {
		return uint32(text.GlyphForCharacter(run.FontPath, layer.FontSize, c))
	}
	if want := glyphOf(runs[len(runs)-1], '['); got[0] != want {
		t.Errorf("the glyph at the left is %d, want %d, that of [", got[0], want)
	}
	if want := glyphOf(runs[0], ')'); got[3] != want {
		t.Errorf("the glyph at the right is %d, want %d, that of )", got[3], want)
	}
}

// A right-to-left fragment that keeps the string path is drawn as the string
// that reads along the line from left to right, its brackets mirrored.
func TestDrawTextSegment_RightToLeftStringPath(t *testing.T) {
	for _, tt := range []struct {
		name  string
		style map[string]string
		setUp func(layer *PaintLayer)
		want  string // the strings drawn, joined
	}{
		{"no shape result", nil, func(layer *PaintLayer) { layer.Box.TextShapeResult = nil }, hebrewAndHanVisual},
		{"letter-spacing and a shadow", map[string]string{"letter-spacing": "2px", "text-shadow": "2px 2px blue"}, nil, hebrewAndHanVisual + hebrewAndHanVisual},
		{"letter-spacing", map[string]string{"letter-spacing": "2px"}, nil, hebrewAndHanVisual},
		{"a first-line text-transform", nil, func(layer *PaintLayer) { layer.HasFirstLineTextTransform = true }, hebrewAndHanVisual},
		{"a selected part with letter-spacing", map[string]string{"letter-spacing": "2px"}, func(layer *PaintLayer) {
			layer.segmentInlineSize, layer.hasSegmentInlineSize = layer.Box.Width, true
		}, hebrewAndHanVisual},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, rec, _ := recordingRenderer(t)
			style := maps.Clone(serif20)
			maps.Copy(style, tt.style)
			layer := rightToLeftTextLayer(r, style, hebrewAndHan)
			if tt.setUp != nil {
				tt.setUp(layer)
			}
			if got := strings.Join(drawnStrings(t, r, rec, layer), ""); got != tt.want {
				t.Errorf("strings drawn: %q, want %q", got, tt.want)
			}
		})
	}
}

// The emphasis marks over a text drawn as a string are glyphs too: one for each
// character that takes one, which a bracket does not.
func TestDrawTextSegment_RightToLeftStringPathEmphasisMarks(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	style := maps.Clone(serif20)
	maps.Copy(style, map[string]string{"letter-spacing": "2px", "text-emphasis-style": "dot"})
	layer := rightToLeftTextLayer(r, style, hebrewAndHan)
	r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
	if got := strings.Join(rec.strings, ""); got != hebrewAndHanVisual {
		t.Errorf("strings drawn: %q, want %q", got, hebrewAndHanVisual)
	}
	dot := emphasisMarkGlyph(r, layer, "•")
	if want := []uint32{dot, dot, dot}; len(rec.glyphRuns) != 1 || !slices.Equal(rec.glyphRuns[0].glyphs, want) {
		t.Errorf("DrawGlyphs calls = %+v, want one of %v", rec.glyphRuns, want)
	}
}

// emphasisMarkGlyph is the glyph of the text-emphasis mark of layer.
func emphasisMarkGlyph(r *Renderer, layer *PaintLayer, mark string) uint32 {
	return r.fontOfLayer(layer).Shape(mark, nil, layout.EmphasisMarkFontSize(layer.FontSize), layer.FontFeatures).EmphasisMarkGlyphData().Glyph
}

// The string of a right-to-left text is drawn in the fonts of the text's own
// shape result, which has its runs at the offsets of the logical text.
func TestFontRuns_RightToLeft(t *testing.T) {
	r, _, _ := recordingRenderer(t)
	layer := rightToLeftTextLayer(r, serif20, "人אב")
	runs := layer.Box.TextShapeResult.Runs
	if len(runs) != 2 || runs[0].FontPath == runs[1].FontPath {
		t.Fatalf("test premise: shaped in %d runs, want two fonts", len(runs))
	}
	// Each in the other's font, which shaping the string again would not do.
	runs[0].FontPath, runs[1].FontPath = runs[1].FontPath, runs[0].FontPath
	ofHan, ofHebrew := r.openFont(runs[0].FontPath, layer.FontSize), r.openFont(runs[1].FontPath, layer.FontSize)
	want := []fontRun{{start: 0, end: 4, fontID: ofHebrew}, {start: 4, end: 7, fontID: ofHan}}
	if got := r.fontRuns("בא人", r.fontIDForLayer(layer), layer.featureInputs()); !slices.Equal(got, want) {
		t.Errorf("font runs = %+v, want %+v", got, want)
	}
	// A mark is in its own order.
	slices.Reverse(want)
	want[0].start, want[0].end, want[1].start, want[1].end = 0, 3, 3, 7
	if got := r.fontRuns(layer.Box.Text, r.fontIDForLayer(layer), fontFeatureInputs{layer: layer}); !slices.Equal(got, want) {
		t.Errorf("font runs of the text in its own order = %+v, want %+v", got, want)
	}
}

const (
	kufiFace  = "NotoKufiArabic-Regular.ttf"
	naskhFace = "../pkg/visualtest/testdata/wpt-css3/fonts/noto/NotoNaskhArabic-regular.woff2"
	serifFace = "NotoSerif-Regular.ttf"
)

// paintLine renders content in a block of the direction, in the face file.
func paintLine(t *testing.T, file, direction, content string) []byte {
	t.Helper()
	return RenderPage(t, `<!DOCTYPE html><style>
	@font-face { font-family: f; src: url("`+file+`") }
	body { margin: 0 }
	div { font: 40px/80px f; padding: 0 10px; color: black; direction: `+direction+` }
	b { font-weight: inherit; color: red }
	u { text-decoration: underline 3px; text-decoration-skip-ink: none }
</style><div>`+content+`</div>`, 240, 80).Pix
}

// A word is painted as one, joined, whatever tags are in it, and its shadow is
// too.
func TestRightToLeftText_JoinsOverTags(t *testing.T) {
	for _, tt := range []struct{ name, file, direction, word, tagged string }{
		{"right to left", kufiFace, "rtl", "ععع", "ع<span>ع</span>ع"},
		{"in a left-to-right line", kufiFace, "ltr", "ععع", "ع<span>ع</span>ع"},
		{"a ligature", naskhFace, "rtl", "علا", "ع<span>ل</span>ا"},
		{"brackets", kufiFace, "rtl", "(عع]", "(<span>ع</span>ع]"},
		{"left to right", serifFace, "ltr", "effi", "ef<span>f</span>i"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, shadow := range []string{"none", "4px 4px blue", "4px 4px 3px blue"} {
				paint := func(content string) []byte {
					return paintLine(t, tt.file, tt.direction, `<div style="padding: 0; text-shadow: `+shadow+`">`+content+`</div>`)
				}
				want := paint(tt.word)
				if bytes.Equal(want, paint("")) {
					t.Fatal("test premise: the word is painted")
				}
				if !bytes.Equal(paint(tt.tagged), want) {
					t.Errorf("text-shadow: %s: %s is not painted as %s is", shadow, tt.tagged, tt.word)
				}
			}
		})
	}
}

// The glyph of a ligature is painted with the fragment that has its first
// character, in that fragment's colour and with its decorations; the others
// have no glyph and no width (ShapeResultView::ForEachGlyph draws the glyphs of
// the characters in the view's range, platform/fonts/shaping/
// shape_result_view.cc:521-541 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// Chrome 159 paints these so.
func TestLigatureOverTags_IsPaintedWithItsFirstCharacter(t *testing.T) {
	for _, tt := range []struct{ name, file, direction, first, rest string }{
		{"left to right", serifFace, "ltr", "f", "fi"},
		{"right to left", naskhFace, "rtl", "ل", "ا"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			paint := func(content string) []byte { return paintLine(t, tt.file, tt.direction, content) }
			whole := tt.first + tt.rest
			for _, tag := range []string{"b", "u"} {
				in := func(content string) string { return "<" + tag + ">" + content + "</" + tag + ">" }
				if bytes.Equal(paint(whole), paint(in(whole))) {
					t.Fatalf("test premise: the style of <%s> is painted", tag)
				}
				for _, tc := range []struct{ content, same string }{
					{in(tt.first) + tt.rest, in(whole)},
					{tt.first + in(tt.rest), whole},
				} {
					if !bytes.Equal(paint(tc.content), paint(tc.same)) {
						t.Errorf("%s is not painted as %s is", tc.content, tc.same)
					}
				}
			}
		})
	}
}

// The edges of the parts of a right-to-left fragment are in the order of the
// line, the first part's at the right, and where the parts' glyphs are; a
// part's text is in its own order.
func TestHighlightPainter_RightToLeftParts(t *testing.T) {
	for _, parts := range [][]string{
		{"(א", "ב]", "人"},
		{"T.", "o", "V."}, // each pair kerned as it is drawn, also across parts
	} {
		s := strings.Join(parts, "")
		t.Run(s, func(t *testing.T) {
			r, _, _ := recordingRenderer(t)
			layer := rightToLeftTextLayer(r, serif20, s)
			fontID := r.fontIDForLayer(layer)
			// The advance of a part's glyphs in the fragment's shape result.
			advance := func(seg selectionSegment) float64 {
				return layer.Box.TextShapeResult.SubRange(seg.start, seg.end).Width
			}
			var segs []selectionSegment
			end := 0
			for _, part := range parts {
				segs = append(segs, selectionSegment{start: end, end: end + len(part)})
				end += len(part)
			}
			p := r.newHighlightPainter(layer, fontID, segs)
			if alone := r.measureSegmentAdvance(layout.ReverseAndMirrorRunes(parts[2]), fontID, layer); s[0] == 'T' && advance(segs[2]) == alone {
				t.Fatalf("test premise: %q is as wide when shaped alone", parts[2])
			}
			// The caret is measured from the right, so it is off by rounding.
			same := func(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }
			x := 0.0
			for i, seg := range slices.Backward(segs) {
				left, right := p.partEdges(seg.start, seg.end)
				if !same(left.x, x) {
					t.Errorf("%q: the left edge is at %v, want %v", parts[i], left.x, x)
				}
				x += advance(seg)
				if i > 0 && !same(right.x, x) {
					t.Errorf("%q: the right edge is at %v, want %v", parts[i], right.x, x)
				}
				if got := p.rangeBox(left, right).Text; got != parts[i] {
					t.Errorf("part [%d, %d) has the text %q, want %q", seg.start, seg.end, got, parts[i])
				}
				if atLeft, atRight := i == len(parts)-1, i == 0; p.atLineLeft(left) != atLeft || p.atLineRight(right) != atRight {
					t.Errorf("%q: at the line's left %v and right %v, want %v and %v", parts[i], p.atLineLeft(left), p.atLineRight(right), atLeft, atRight)
				}
			}
		})
	}
}
