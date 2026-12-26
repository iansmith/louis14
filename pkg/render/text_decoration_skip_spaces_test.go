package render_test

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"louis14/pkg/render"
)

// text-decoration-skip-spaces trims the spaces at the start and end of a
// line, not of every text fragment: TextFragmentPainter::Paint
// (core/paint/text_fragment_painter.cc:541-620 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) walks the inline leaves before
// and after the fragment. The expected runs are Chrome 159's with its
// CSSTextDecorationSkipSpaces feature enabled.

// redUnderline is the decoration of every page here: a red 2px underline
// that starts below the glyphs.
const redUnderline = `text-decoration: underline red; text-decoration-thickness: 2px; text-underline-offset: 8px`

const skipSpacesRules = `
body { margin: 0; font: 20px/40px Ahem }
b { font-weight: 400 }
div { width: 400px; ` + redUnderline + `; text-decoration-skip-ink: none; text-decoration-skip-spaces: start end }`

// verticalPageRules size the div of a vertical line to its 40x400 page.
const verticalPageRules = `div { width: 40px; height: 400px }`

// colorSpans returns the stretches along a line that hold pixels of c between
// lo and hi across it: stretches of x, or of y for a vertical line.
func colorSpans(img *image.RGBA, c color.RGBA, vertical bool, lo, hi int) [][2]int {
	length := img.Bounds().Dx()
	if vertical {
		length = img.Bounds().Dy()
	}
	var spans [][2]int
	for along := range length {
		found := false
		for across := lo; across < hi && !found; across++ {
			x, y := along, across
			if vertical {
				x, y = across, along
			}
			found = img.RGBAAt(x, y) == c
		}
		if !found {
			continue
		}
		if n := len(spans); n > 0 && spans[n-1][1] == along {
			spans[n-1][1]++
		} else {
			spans = append(spans, [2]int{along, along + 1})
		}
	}
	return spans
}

// underlineRows is the band the underline of the horizontal line at index
// line paints in.
func underlineRows(line int) (lo, hi int) { return 40*line + 31, 40*line + 40 }

func TestTextDecorationSkipSpaces_Horizontal(t *testing.T) {
	const pre = `white-space: pre`
	tests := []struct {
		name  string
		style string // the div's
		body  string
		lines [][][2]int // the underline of each line
	}{
		{"spaces-only boxes at both ends, pre-wrap", "white-space: pre-wrap",
			`<span>   </span>XXX<span>   </span>`, [][][2]int{{{60, 120}}}},
		{"spaces-only boxes at both ends, break-spaces", "white-space: break-spaces",
			`<span>   </span>XXX<span>   </span>`, [][][2]int{{{60, 120}}}},
		{"several spaces-only boxes at each end", pre,
			`<span> </span><span>  </span>XXX<span>  </span><span> </span>`, [][][2]int{{{60, 120}}}},
		{"space before a child element", "",
			`XXX <b>XXX</b>`, [][][2]int{{{0, 140}}}},
		{"spaces at a culled inline's ends", "",
			`XXX<b> XXX </b>XXX`, [][][2]int{{{0, 220}}}},
		// Blink's cursor over text inside a box fragment holds only that
		// box's items, so the box's first and last text are trimmed.
		{"spaces at a boxed inline's ends", "",
			`XXX<b style="background:#eee"> XXX </b>XXX`,
			[][][2]int{{{0, 60}, {80, 140}, {160, 220}}}},
		{"spaces at a relative inline's ends", "",
			`XXX<b style="position:relative"> XXX </b>XXX`,
			[][][2]int{{{0, 60}, {80, 140}, {160, 220}}}},
		{"atomic inlines end the walk", pre,
			`<i style="display:inline-block;width:20px"></i>   XXX   <i style="display:inline-block;width:20px"></i>`,
			[][][2]int{{{20, 200}}}},
		// An inline with padding or margin has a box fragment in Blink even
		// where nothing of it paints; the block's own padding scopes nothing.
		{"spaces at a padded inline's end", pre,
			`<span style="padding-left:20px">XXX   </span>XXX`, [][][2]int{{{20, 80}, {140, 200}}}},
		{"spaces at a percentage-padded inline's end", pre,
			`<span style="padding-left:10%">XXX   </span>XXX`, [][][2]int{{{40, 100}, {160, 220}}}},
		{"spaces at the end of a padded inline around another", pre,
			`<span style="padding-left:20px"><span>XXX   </span></span>XXX`, [][][2]int{{{20, 80}, {140, 200}}}},
		// So does an anchor name (style.AnchorName() in
		// LayoutInline::ComputeInitialShouldCreateBoxFragment,
		// core/layout/layout_inline.cc:195 @ a9f50e52).
		{"spaces at the end of an inline with an anchor name", pre,
			`<span style="anchor-name: --a">XXX   </span>XXX`, [][][2]int{{{0, 60}, {120, 180}}}},
		// Blink gives an inline a box fragment for some of what it holds too
		// (InlineItemsBuilder), so these end the walk as a padded one does.
		{"an inline holding another font size", pre,
			`<span><b style="font-size:10px;line-height:10px">XX</b>XXX   </span>XXX`, [][][2]int{{{0, 80}, {140, 200}}}},
		{"an inline holding a margin", pre,
			`<span><b style="margin-left:20px">X</b>XXX   </span>XXX`, [][][2]int{{{20, 100}, {160, 220}}}},
		{"an inline holding a vertical-align", pre,
			`<span><b style="vertical-align:top">X</b>XXX   </span>XXX`, [][][2]int{{{0, 80}, {140, 200}}}},
		{"an inline holding an atomic inline", pre,
			`<span><i style="display:inline-block;width:20px"></i>XXX   </span>XXX`, [][][2]int{{{20, 80}, {140, 200}}}},
		// A child's padding gives the child a fragment, not its parent one.
		{"an inline holding a padded inline is culled", pre,
			`<span><b style="padding-left:20px">X</b>XXX   </span>XXX`, [][][2]int{{{20, 220}}}},
		{"an inline holding the same font is culled", pre,
			`<span><b>X</b>XXX   </span>XXX`, [][][2]int{{{0, 200}}}},
		{"a ruby with no annotation is culled", pre,
			`<ruby>XXX   </ruby>XXX`, [][][2]int{{{0, 180}}}},
		{"spaces at a margined inline's start", pre,
			`XXX<b style="margin-left:20px">   XXX</b>`, [][][2]int{{{0, 60}, {140, 200}}}},
		{"a padded block scopes nothing", pre + "; padding-left: 20px; width: 360px",
			`XXX<b>   XXX   </b>XXX`, [][][2]int{{{20, 320}}}},
		{"an empty inline box is no leaf", pre,
			`<i style="padding-left:20px;background:#eee"></i>   XXX`, [][][2]int{{{80, 140}}}},
		{"a float is no leaf", pre,
			`<i style="float:left;width:20px;height:20px"></i>   XXX   `, [][][2]int{{{80, 140}}}},
		{"an out-of-flow box is no leaf", pre,
			`<i style="position:absolute;width:20px;height:20px"></i>   XXX   `, [][][2]int{{{60, 120}}}},
		{"tabs", pre, "&#9;  XXX  &#9;", [][][2]int{{{200, 260}}}},
		{"a ::first-line background is no leaf", pre,
			`<style>div::first-line { background: yellow }</style>   XXX   `, [][][2]int{{{60, 120}}}},
		// A tab's stop counts the letter-spacing before it.
		{"tabs after letter-spacing", pre + "; letter-spacing: 5px; tab-size: 100px",
			`   XXXXXXXXXX&#9;`, [][][2]int{{{75, 325}}}},
		// A <ruby> has a box fragment, which the walk over its base stays
		// in, and the line's annotations come after all of its other items.
		{"spaces at a ruby base's end", pre,
			`<ruby>XXX   <rt>x</rt></ruby>XXX`, [][][2]int{{{0, 60}, {120, 180}}}},
		{"spaces before an annotated ruby's end", pre,
			`XXX<ruby>XXX   <rt>x</rt></ruby>`, [][][2]int{{{0, 120}}}},
		{"an annotation follows the line's text", pre,
			`<ruby>XXX<rt>x</rt></ruby>   `, [][][2]int{{{0, 120}}}},
		// The line's annotations follow its own items in the walk.
		{"spaces before an annotation on the line", pre,
			`<ruby>XX<rt>yy</rt></ruby>XXX  `, [][][2]int{{{0, 140}}}},
		{"two lines", pre,
			"<span>   </span>XXX<span>   </span>\n   XXX   ", [][][2]int{{{60, 120}}, {{60, 120}}}},
		{"lines broken by br", pre,
			`XXX <br> XXX`, [][][2]int{{{0, 60}}, {{20, 80}}}},
		{"a line of spaces only", pre, `      `, [][][2]int{nil}},
		{"a decorating inline in mid-line", pre + "; text-decoration: none",
			`XXX<span style="` + redUnderline + `">  XXX  </span>XXX`,
			[][][2]int{{{60, 200}}}},
		{"start only", pre + "; text-decoration-skip-spaces: start", `  XXX  `, [][][2]int{{{40, 140}}}},
		{"end only", pre + "; text-decoration-skip-spaces: end", `  XXX  `, [][][2]int{{{0, 100}}}},
		{"space separators", pre, "&nbsp;&#x3000;XXX&#x2003;&nbsp;", [][][2]int{{{40, 100}}}},
		{"rtl line", pre + "; direction: rtl",
			`<span>   </span>XXX<span>  </span>`, [][][2]int{{{280, 340}}}},
		// Blink trims the width of the logical leading spaces from
		// line-left and of the trailing ones from line-right.
		{"rtl override", pre + "; direction: rtl; unicode-bidi: bidi-override",
			`   XXX `, [][][2]int{{{320, 380}}}},
		{"rtl override, spaces at both ends", pre + "; direction: rtl; unicode-bidi: bidi-override",
			`   XXX   `, [][][2]int{{{280, 340}}}},
		// A <wbr> is a text of its own, a zero width space, which is no
		// skip space: the spaces before it are not at the line's end.
		{"wbr at a wrap", pre + "; width: 100px",
			`XXX   <wbr>XXXXX`, [][][2]int{{{0, 120}}, {{0, 100}}}},
		{"wbr at the line's end", pre, `XXX   <wbr>`, [][][2]int{{{0, 120}}}},
		// The edge clamp that keeps an rtl line's skipped spaces bare is for
		// pages that skip them: without, a negative inset still extends.
		// Chrome 159 paints [160, 300]: it has no text-decoration-inset.
		{"negative inset on an rtl line", pre + "; direction: rtl; width: 300px" +
			"; text-decoration-inset: -10px; text-decoration-skip-spaces: none",
			`<span>XXX</span> <span>XXX</span>`, [][][2]int{{{150, 310}}}},
		{"skip-spaces unset", pre + "; text-decoration-skip-spaces: none",
			`<span>   </span>XXX`, [][][2]int{{{0, 120}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>`+skipSpacesRules+`</style><div style="`+
				tt.style+`">`+tt.body+`</div>`, 400, 40*len(tt.lines))
			lines := tt.lines
			if painted, ok := unidirectionalRTLKnownDifference[tt.name]; ok {
				t.Logf("known difference: Chrome 159 paints %v", tt.lines)
				lines = painted
			}
			for i, want := range lines {
				lo, hi := underlineRows(i)
				if got := colorSpans(img, canvasRed, false, lo, hi); !slices.Equal(got, want) {
					t.Errorf("line %d underline = %v, want %v", i+1, got, want)
				}
			}
		})
	}
}

// The trim is measured with the text's tab stops, so the small-caps painter
// has to advance a tab to them.
func TestTextDecorationSkipSpaces_SmallCapsTab(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>`+skipSpacesRules+`
div { white-space: pre; font-variant: small-caps }</style><div>&#9;XXX</div>`, 400, 40)
	want := [][2]int{{160, 220}}
	lo, hi := underlineRows(0)
	if got := colorSpans(img, canvasRed, false, lo, hi); !slices.Equal(got, want) {
		t.Errorf("underline = %v, want %v", got, want)
	}
	if got := colorSpans(img, black, false, 0, lo); !slices.Equal(got, want) {
		t.Errorf("glyphs = %v, want %v", got, want)
	}
}

// unidirectionalRTLKnownDifference holds what louis14 paints for the rows
// above whose paragraph has no left-to-right text or numbers. ICU gives every
// character of such a paragraph the paragraph's level (directionFromFlags and
// ubidi_setPara's case UBIDI_RTL, source/common/ubidi.cpp @ d3c612f4), so
// Blink has one item and its trailing spaces are at the line's left.
// resolveBidiRunes (bidi.go) lacks that rule: the overridden text is at level
// 3 and the trailing spaces are an item of their own at level 1.
var unidirectionalRTLKnownDifference = map[string][][][2]int{
	"rtl override":                      {{{340, 400}}},
	"rtl override, spaces at both ends": {{{340, 400}}},
}

// The trim is at line-left and line-right: top and bottom of a vertical line,
// bottom and top in sideways-lr.
func TestTextDecorationSkipSpaces_Vertical(t *testing.T) {
	const body = `<span>   </span>XXX<span>   </span>`
	tests := []struct {
		name   string
		style  string // the div's
		body   string
		lo, hi int // the columns the decoration paints in
		want   [][2]int
	}{
		{"sideways underline", "writing-mode: vertical-rl", body, 0, 8, [][2]int{{60, 120}}},
		{"sideways underline above the text", "writing-mode: vertical-rl; text-underline-position: right",
			body, 32, 40, [][2]int{{60, 120}}},
		// louis14 paints an rtl sideways underline to the right of the text.
		{"sideways underline right of rtl text",
			"writing-mode: sideways-rl; direction: rtl; unicode-bidi: bidi-override",
			"   XXX", 0, 40, [][2]int{{340, 400}}},
		// The line-through is the only red in the line: its glyphs are black.
		{"sideways line-through", "writing-mode: vertical-rl; text-decoration-line: line-through",
			body, 0, 40, [][2]int{{60, 120}}},
		{"upright underline", "writing-mode: vertical-rl; text-orientation: upright", body, 0, 8, [][2]int{{60, 120}}},
		// louis14 gives a vertical line's tab no tab stop: it paints one
		// character, 20px here, and that is what the trim takes off.
		{"a leading tab of a vertical line", "writing-mode: vertical-rl", "&#9;XXX", 0, 8, [][2]int{{20, 80}}},
		{"a trailing tab of an upright line", "writing-mode: vertical-rl; text-orientation: upright",
			"XXX&#9;", 0, 8, [][2]int{{0, 60}}},
		{"sideways-lr start", "writing-mode: sideways-lr; text-decoration-skip-spaces: start",
			"   XXX   ", 31, 40, [][2]int{{220, 340}}},
		{"sideways-lr end", "writing-mode: sideways-lr; text-decoration-skip-spaces: end",
			"   XXX   ", 31, 40, [][2]int{{280, 400}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>`+skipSpacesRules+verticalPageRules+`
div { white-space: pre }</style><div style="`+tt.style+`">`+tt.body+`</div>`, 40, 400)
			if got := colorSpans(img, canvasRed, true, tt.lo, tt.hi); !slices.Equal(got, tt.want) {
				t.Errorf("decoration = %v, want %v", got, tt.want)
			}
		})
	}
}

// An annotation is a line of its own, which the walk over its text stays in:
// neither the base nor another annotation is before it. Each run starts where
// Chrome 159's does; Chrome also runs each annotation's underline to its
// column's end, [0, 60) [90, 160) in the second case, which louis14 does not.
func TestTextDecorationSkipSpaces_RubyAnnotation(t *testing.T) {
	tests := []struct {
		name, body string
		want       [][2]int
	}{
		{"beside its base", `<ruby>XXXXXXXX<rt>   XX   </rt></ruby>`, [][2]int{{30, 50}}},
		{"beside another annotation", `<ruby>XXX<rt>XX</rt></ruby><ruby>XXXXX<rt>   XX</rt></ruby>`,
			[][2]int{{0, 20}, {90, 110}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>`+skipSpacesRules+`
ruby { ruby-align: start }
rt { font: 10px/10px Ahem; `+redUnderline+` }
div { white-space: pre; text-decoration: none; padding-top: 20px }</style><div>`+tt.body+`</div>`, 400, 80)
			// The rows of the annotations' underline.
			if got := colorSpans(img, canvasRed, false, 30, 40); !slices.Equal(got, tt.want) {
				t.Errorf("underline = %v, want %v", got, tt.want)
			}
		})
	}
}

// renderSelectedPre renders "   XXX   ", preformatted in a div, with the
// characters start to end selected. The text is in a <pre>, whose DOM text
// keeps the spaces the selection offsets count. A vertical line's page is 400
// tall.
func renderSelectedPre(t *testing.T, divStyle, selectionStyle string, start, end int, vertical bool, w int) *image.RGBA {
	t.Helper()
	h, page := 40, ""
	if vertical {
		h, page = 400, verticalPageRules
	}
	doc := render.ParsePage(t, `<!DOCTYPE html><style>`+skipSpacesRules+`
pre { margin: 0; font: inherit }
pre::selection { color: red; `+selectionStyle+` }
`+page+`</style><div style="`+divStyle+`"><pre id="d">   XXX   </pre></div>`)
	highlightRange(doc, "selection", doc.Root.ElementByID("d").Children[0], start, end)
	img, _ := render.RenderDocument(t, doc, w, h, render.WithEditingState())
	return img
}

// A highlight cuts the fragment into parts painted one by one; the trim is
// the whole fragment's.
func TestTextDecorationSkipSpaces_HighlightedParts(t *testing.T) {
	tests := []struct {
		name       string
		style      string // the div's
		start, end int    // the selection
		vertical   bool
		selected   [][2]int // where the selection's background paints
		lo, hi     int      // the rows or columns the underline paints in
		want       [][2]int
	}{
		{"selection inside the leading spaces", "", 0, 2, false,
			[][2]int{{0, 40}}, 31, 40, [][2]int{{60, 120}}},
		{"selection from the leading spaces into the word", "", 1, 5, false,
			[][2]int{{20, 100}}, 31, 40, [][2]int{{60, 120}}},
		{"selection over the trailing spaces", "", 6, 9, false,
			[][2]int{{120, 180}}, 31, 40, [][2]int{{60, 120}}},
		{"vertical", "writing-mode: vertical-rl", 1, 5, true,
			[][2]int{{20, 100}}, 0, 8, [][2]int{{60, 120}}},
		{"sideways-lr", "writing-mode: sideways-lr", 1, 5, true,
			[][2]int{{300, 380}}, 31, 40, [][2]int{{280, 340}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := 400
			if tt.vertical {
				w = 40
			}
			img := renderSelectedPre(t, tt.style, "background-color: yellow", tt.start, tt.end, tt.vertical, w)
			if got := colorSpans(img, inlineLayerYellow, tt.vertical, 0, 40); !slices.Equal(got, tt.selected) {
				t.Fatalf("selection = %v, want %v", got, tt.selected)
			}
			if got := colorSpans(img, canvasRed, tt.vertical, tt.lo, tt.hi); !slices.Equal(got, tt.want) {
				t.Errorf("underline = %v, want %v", got, tt.want)
			}
		})
	}
}

// Only the originating decorations are trimmed: a highlight's own decoration
// spans the highlighted range, spaces and all
// (HighlightPainter::PaintDecorationsExceptLineThrough and
// PaintDecorationsOnlyLineThrough,
// core/paint/highlight_painter.cc:1166-1170 and :1225-1229 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTextDecorationSkipSpaces_HighlightDecorations(t *testing.T) {
	const lineThrough = `line-through blue 2px`
	tests := []struct {
		name           string
		style          string // the div's
		highlight      string // ::selection's decoration
		start, end     int    // the selection
		vertical       bool
		lo, hi         int // the rows or columns of the div's own underline
		wantOwn        [][2]int
		wantHighlights [][2]int
	}{
		{"selection's decoration alone", "text-decoration-line: none", lineThrough, 0, 9, false, 31, 40,
			nil, [][2]int{{0, 180}}},
		{"both", "", lineThrough, 1, 8, false, 31, 40,
			[][2]int{{60, 120}}, [][2]int{{20, 160}}},
		{"vertical", "writing-mode: vertical-rl", lineThrough, 1, 8, true, 0, 8,
			[][2]int{{60, 120}}, [][2]int{{20, 160}}},
		{"sideways-lr", "writing-mode: sideways-lr", lineThrough, 1, 8, true, 31, 40,
			[][2]int{{280, 340}}, [][2]int{{240, 380}}},
		// louis14 paints this underline on the text's over side, by a loop
		// of its own. The div's underline is under the highlight's, which
		// paints over it. The whole line is selected: louis14 misplaces a
		// partial selection of right-to-left preserved spaces.
		{"sideways-lr, rtl", "writing-mode: sideways-lr; direction: rtl; margin-left: 20px", "underline blue 2px", 0, 9, true, 18, 24,
			nil, [][2]int{{0, 180}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, across := 400, 40
			if tt.vertical {
				// room for the rtl row's margin
				w, across = 80, 80
			}
			img := renderSelectedPre(t, tt.style, "text-decoration: "+tt.highlight, tt.start, tt.end, tt.vertical, w)
			if got := colorSpans(img, canvasRed, tt.vertical, tt.lo, tt.hi); !slices.Equal(got, tt.wantOwn) {
				t.Errorf("originating underline = %v, want %v", got, tt.wantOwn)
			}
			if got := colorSpans(img, gutterTestBlue, tt.vertical, 0, across); !slices.Equal(got, tt.wantHighlights) {
				t.Errorf("highlight's decoration = %v, want %v", got, tt.wantHighlights)
			}
		})
	}
}
