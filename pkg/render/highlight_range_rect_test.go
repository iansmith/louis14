package render_test

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/render"
)

// Where a highlight over a DOM range of a text fragment is painted
// (LOU-853). A highlight part is a range of logical offsets
// (HighlightOverlay::HighlightPart, core/paint/highlight_overlay.h:179 @
// feb46ee808abee961e9321277b70b55697d3f8ad); the distance of its two ends
// from the fragment's line-left edge is
// FragmentItem::LineLeftAndRightForOffsets (core/layout/inline/
// fragment_item.cc:1169-1236 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :1132-1199 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which swaps the
// two in a right-to-left fragment, and FragmentItem::LocalRect (:1238-1272;
// :1201-1235) puts that stretch on the physical inline axis, from the
// bottom in sideways-lr.

// highlightKinds are the three highlight pseudo-elements a DOM range paints
// through; all three go through the same parts.
var highlightKinds = []string{"selection", "target-text", "highlight(h)"}

// highlightRange puts the range [start, end) of node's text, in UTF-16 code
// units, under the highlight pseudo-element kind.
func highlightRange(doc *html.Document, kind string, node *html.Node, start, end int) {
	rng := &html.Range{StartContainer: node, StartOffset: start, EndContainer: node, EndOffset: end}
	switch kind {
	case "selection":
		doc.Selection = rng
	case "target-text":
		doc.TargetTextRanges = []*html.Range{rng}
	default:
		doc.CustomHighlights = map[string][]*html.Range{"h": {rng}}
		doc.CustomHighlightOrder = []string{"h"}
	}
}

// rangeRectCellSize is the font size and line height of rangeRectCase's
// page: each character of Ahem is one square cell of the line, its baseline
// rangeRectAscent from the cell's line-over edge.
const (
	rangeRectCellSize = 20
	rangeRectAscent   = rangeRectCellSize * 4 / 5
)

// rangeRectCharacters are three cells that differ in where their ink is:
// Ahem's "p" is ink below the baseline only, "X" is the whole cell and "É"
// (two bytes of UTF-8) is ink above the baseline only.
var rangeRectCharacters = []rune("pXÉ")

// rangeRectCase is one character of rangeRectCharacters, the one at index
// start, under a highlight pseudo-element, in a fragment of the given
// writing mode and direction.
type rangeRectCase struct {
	kind, writingMode, direction string
	start                        int
}

// page renders rangeRectCharacters as one fragment at the page's origin
// with the case's character under its highlight, which paints lime behind
// blue text; spanRules and highlightRules are added to the span's and to
// the highlight's declarations. unicode-bidi: bidi-override makes the
// fragment's direction the element's whatever its characters.
func (c rangeRectCase) page(t *testing.T, spanRules, highlightRules string) *image.RGBA {
	t.Helper()
	return c.render(t, spanRules, highlightRules, true)
}

// render is page, with the highlight only if highlighted.
func (c rangeRectCase) render(t *testing.T, spanRules, highlightRules string, highlighted bool) *image.RGBA {
	t.Helper()
	doc := render.ParsePage(t, fmt.Sprintf(`<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: %[1]dpx/%[1]dpx Ahem; color: black; writing-mode: %[3]s; direction: %[4]s; inline-size: %[2]dpx }
	span { unicode-bidi: bidi-override; %[6]s }
	span::%[5]s { background-color: lime; color: blue; %[7]s }
	span, span::%[5]s { text-decoration-thickness: 2px; text-decoration-skip-ink: none }
</style><div><span id="d">%[8]s</span></div>`,
		rangeRectCellSize, rangeRectCellSize*len(rangeRectCharacters), c.writingMode, c.direction,
		c.kind, spanRules, highlightRules, string(rangeRectCharacters)))
	if highlighted {
		highlightRange(doc, c.kind, doc.Root.ElementByID("d").Children[0], c.start, c.start+1)
	}
	side := rangeRectCellSize * (len(rangeRectCharacters) + 2)
	img, _ := render.RenderDocument(t, doc, side, side, render.WithEditingState())
	return img
}

// cell is the physical cell, counted from the left or the top of the
// fragment, of the character at index i in logical order: the line-left
// edge is the left of a horizontal line, the top of a vertical one and the
// bottom of a sideways-lr one
// (LineRelativeRect::ComputeRelativeToPhysicalTransform,
// core/paint/line_relative_rect.cc:19-75 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a right-to-left fragment's
// first character is at its line-right end.
func (c rangeRectCase) cell(i int) int {
	last := len(rangeRectCharacters) - 1
	fromLineLeft := i
	if c.direction == "rtl" {
		fromLineLeft = last - i
	}
	if c.writingMode == "sideways-lr" {
		return last - fromLineLeft
	}
	return fromLineLeft
}

// cellRect is the physical rectangle of cell.
func (c rangeRectCase) cellRect(cell int) image.Rectangle {
	r := image.Rect(cell*rangeRectCellSize, 0, (cell+1)*rangeRectCellSize, rangeRectCellSize)
	if c.writingMode != "horizontal-tb" {
		r = image.Rect(r.Min.Y, r.Min.X, r.Max.Y, r.Max.X)
	}
	return r
}

// point is the pixel halfway along cell, fromOver from its line-over edge:
// the top of a horizontal line, the right of a vertical one, whose glyphs
// are turned clockwise, and the left of a sideways-lr one, whose glyphs are
// turned the other way.
func (c rangeRectCase) point(cell, fromOver int) image.Point {
	along := cell*rangeRectCellSize + rangeRectCellSize/2
	switch c.writingMode {
	case "horizontal-tb":
		return image.Pt(along, fromOver)
	case "sideways-lr":
		return image.Pt(fromOver, along)
	default:
		return image.Pt(rangeRectCellSize-1-fromOver, along)
	}
}

// holdsColor reports whether the line across cell, halfway along it, holds
// want anywhere in [fromOver, toOver) from its line-over edge.
func (c rangeRectCase) holdsColor(img *image.RGBA, cell, fromOver, toOver int, want color.RGBA) bool {
	for at := fromOver; at < toOver; at++ {
		if p := c.point(cell, at); img.RGBAAt(p.X, p.Y) == want {
			return true
		}
	}
	return false
}

// wantCells checks every cell of the page's fragment: each character's ink
// where the direction and the writing mode put it, blue on lime for the
// case's character and black on white for the others, and the highlight's
// two colors nowhere but in that character's cell.
func (c rangeRectCase) wantCells(t *testing.T, img *image.RGBA) {
	t.Helper()
	aboveBaseline, belowBaseline := rangeRectAscent/2, (rangeRectAscent+rangeRectCellSize)/2
	for i, ch := range rangeRectCharacters {
		ink, background := black, canvasWhite
		if i == c.start {
			ink, background = gutterTestBlue, inlineLayerLime
		}
		wantAbove, wantBelow := ink, ink
		switch ch {
		case 'p':
			wantAbove = background
		case 'É':
			wantBelow = background
		}
		cell := c.cell(i)
		above, below := c.point(cell, aboveBaseline), c.point(cell, belowBaseline)
		what := fmt.Sprintf("%q (character %d, cell %d)", ch, i, cell)
		wantPixel(t, img, above.X, above.Y, wantAbove, what+" above the baseline")
		wantPixel(t, img, below.X, below.Y, wantBelow, what+" below the baseline")
	}
	highlighted := pixelBounds(img, func(p color.RGBA) bool { return p == inlineLayerLime || p == gutterTestBlue })
	if want := c.cellRect(c.cell(c.start)); highlighted != want {
		t.Errorf("the highlight's colors are within %v, want the cell of character %d, %v", highlighted, c.start, want)
	}
}

// bothDirections are the values of the direction property.
var bothDirections = []string{"ltr", "rtl"}

// forEachRangeRectCase runs f for each highlight pseudo-element, writing
// mode, direction of directions and character of rangeRectCharacters: the
// first, a middle and the last character of the fragment.
func forEachRangeRectCase(t *testing.T, directions []string, f func(t *testing.T, c rangeRectCase)) {
	for _, kind := range highlightKinds {
		for _, writingMode := range []string{"horizontal-tb", "vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr"} {
			for _, direction := range directions {
				for start, name := range []string{"first", "middle", "last"} {
					t.Run(fmt.Sprintf("%s/%s/%s/%s", kind, writingMode, direction, name), func(t *testing.T) {
						f(t, rangeRectCase{kind, writingMode, direction, start})
					})
				}
			}
		}
	}
}

// A range over the first, a middle and the last character of a fragment is
// painted over that character, in every writing mode and in both
// directions, by each of the three highlight pseudo-elements.
func TestHighlightRangeRect_IsOverItsCharacters(t *testing.T) {
	forEachRangeRectCase(t, bothDirections, func(t *testing.T, c rangeRectCase) {
		c.wantCells(t, c.page(t, "", ""))
	})
}

// A left-to-right fragment keeps its left-to-right places in a
// right-to-left block: the fragment's direction is its own bidi level's
// (FragmentItem::ResolvedDirection, read by ShapeResult::PositionForOffset,
// platform/fonts/shaping/shape_result.cc:815-853 @
// feb46ee808abee961e9321277b70b55697d3f8ad), not the block's.
func TestHighlightRangeRect_LTRFragmentInRTLBlock(t *testing.T) {
	forEachRangeRectCase(t, []string{"rtl"}, func(t *testing.T, c rangeRectCase) {
		img := c.page(t, "unicode-bidi: normal", "")
		c.direction = "ltr" // the fragment's own
		c.wantCells(t, img)
	})
}

// wantDecoratedCells checks, for each character, whether the line across
// its cell holds the decoration color: want is given whether the character
// is the case's highlighted one.
func (c rangeRectCase) wantDecoratedCells(t *testing.T, img *image.RGBA, what string, want func(highlighted bool) bool) {
	t.Helper()
	for i := range rangeRectCharacters {
		cell := c.cell(i)
		if got, want := c.holdsColor(img, cell, 0, rangeRectCellSize, highlightFuchsia), want(i == c.start); got != want {
			t.Errorf("%s across the cell of character %d (cell %d) = %v, want %v", what, i, cell, got, want)
		}
	}
}

// A highlight's own decoration is painted over the part's rectangle
// (HighlightPainter::PaintHighlightOverlays paints each part's decorations
// clipped to LineRelativeWorldRect(part.range),
// core/paint/highlight_painter.cc:863-1012 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :847-996 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so it crosses the highlighted
// character's cell and no other. line-through is painted over the text.
func TestHighlightRangeRect_LayerDecorationCrossesItsCharacters(t *testing.T) {
	forEachRangeRectCase(t, bothDirections, func(t *testing.T, c rangeRectCase) {
		img := c.page(t, "", "text-decoration: line-through fuchsia")
		c.wantDecoratedCells(t, img, "the highlight's line-through", func(highlighted bool) bool { return highlighted })
	})
}

// An originating decoration is painted in the part's current color where a
// highlight covers it (HighlightPainter::PaintDecorationsOnlyLineThrough,
// core/paint/highlight_painter.cc:1216-1271 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1200-1255 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the originating
// line-through keeps its own color across every cell but the highlighted
// character's. There it is the highlight's blue: across the "p", which has
// no ink above the baseline, only the line-through puts blue there.
func TestHighlightRangeRect_OriginatingDecorationTakesPartColorOverItsCharacters(t *testing.T) {
	forEachRangeRectCase(t, bothDirections, func(t *testing.T, c rangeRectCase) {
		img := c.page(t, "text-decoration: line-through fuchsia", "")
		c.wantDecoratedCells(t, img, "the originating line-through in its own color", func(highlighted bool) bool { return !highlighted })
		if rangeRectCharacters[c.start] == 'p' && !c.holdsColor(img, c.cell(c.start), 0, rangeRectAscent, gutterTestBlue) {
			t.Errorf("no line-through in the highlight's color above the baseline of the highlighted %q (cell %d)", 'p', c.cell(c.start))
		}
	})
}

// Sideways text paints its line-through in both directions, with no
// highlight too: a fragment's line-through is painted after its text
// whatever the side its underline is on
// (TextDecorationPainter::PaintExceptLineThrough, the text, then
// PaintOnlyLineThrough, core/paint/text_fragment_painter.cc:760-770 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :749-759 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestHighlightRangeRect_SidewaysLineThroughWithoutHighlight(t *testing.T) {
	for _, writingMode := range []string{"sideways-rl", "sideways-lr"} {
		for _, direction := range bothDirections {
			t.Run(writingMode+"/"+direction, func(t *testing.T) {
				c := rangeRectCase{kind: highlightKinds[0], writingMode: writingMode, direction: direction}
				img := c.render(t, "text-decoration: line-through fuchsia", "", false)
				c.wantDecoratedCells(t, img, "the line-through", func(bool) bool { return true })
			})
		}
	}
}

// A vertical line's tab goes to its tab stop, as a horizontal one's does, and
// so does the text after it. The selection covers the tab. ::highlight() and
// ::target-text do not, though the tab is in their range: Blink paints a flow
// control only where it is selected (TextFragmentPainter::Paint,
// core/paint/text_fragment_painter.cc:399-407 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The values are Chrome 159's.
func TestHighlightRangeRect_VerticalTabGoesToItsTabStop(t *testing.T) {
	// The line starts below the page's top, so that nothing painted past
	// its line-right end is clipped there.
	const cell, top = rangeRectCellSize, 10 * rangeRectCellSize
	for _, mode := range []struct{ writingMode, rules string }{
		{"vertical-rl", ""},
		{"vertical-rl", "text-orientation: upright"},
		{"sideways-rl", ""},
		{"sideways-lr", ""},
	} {
		// The text is three cells long, as rangeRectCharacters is, without
		// the tab; the tab's stop is eight from the line's start.
		c := rangeRectCase{writingMode: mode.writingMode, direction: "ltr"}
		cellRect := func(i int) image.Rectangle { return c.cellRect(c.cell(i)).Add(image.Pt(0, top)) }
		last := cellRect(8)
		for _, kind := range highlightKinds {
			for _, start := range []int{1, 2} { // from the tab, from the text after it
				t.Run(fmt.Sprintf("%s %s/%s/from %d", mode.writingMode, mode.rules, kind, start), func(t *testing.T) {
					doc := render.ParsePage(t, fmt.Sprintf(`<!DOCTYPE html><style>
	body { margin: %[5]dpx 0 0 }
	div { font: %[1]dpx/%[1]dpx Ahem; color: black; white-space: pre; inline-size: %[2]dpx; writing-mode: %[3]s; %[6]s }
	div::%[4]s { background-color: lime; color: lime }
</style><div id="d">X&#9;X</div>`, cell, 3*cell, mode.writingMode, kind, top, mode.rules))
					plain, _ := render.RenderDocument(t, doc, cell, 2*top)
					wantPixel(t, plain, last.Min.X+cell/2, last.Min.Y+cell/2, black, "the text after the tab")
					highlightRange(doc, kind, doc.Root.ElementByID("d").Children[0], start, 3)
					img, _ := render.RenderDocument(t, doc, cell, 2*top, render.WithEditingState())
					want := last
					if start == 1 && kind == "selection" {
						want = cellRect(1).Union(last)
					}
					got := pixelBounds(img, func(p color.RGBA) bool { return p == inlineLayerLime })
					if got != want {
						t.Errorf("the highlight is at %v, want %v", got, want)
					}
				})
			}
		}
	}
}

// The selection covers a tab from where the tab starts to its tab stop, and a
// part of a run of tabs where layout has those tabs: only the leftmost of a run
// can have another width than the stops are apart (ShapeResult::
// CreateForTabulationCharacters, platform/fonts/shaping/shape_result.cc:
// 1897-1943 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2093-2139 @
// feb46ee808abee961e9321277b70b55697d3f8ad). It covers the letter spacing at a
// tab's end, which is in the tab's width. The rectangles are Chrome 159's.
func TestHighlightRangeRect_SelectedTabs(t *testing.T) {
	for _, tt := range []struct {
		style, text string
		start, end  int
		want        image.Rectangle
	}{
		{"tab-size: 45px", "pp&#9;pp", 2, 3, image.Rect(40, 0, 90, 20)},
		{"tab-size: 100px; letter-spacing: 5px", "pp&#9;&#9;pp", 2, 4, image.Rect(50, 0, 200, 20)},
		{"tab-size: 100px; letter-spacing: 5px", "pp&#9;&#9;pp", 2, 3, image.Rect(50, 0, 100, 20)},
		{"tab-size: 100px; letter-spacing: 5px", "pp&#9;&#9;pp", 3, 4, image.Rect(100, 0, 200, 20)},
		// Stops of no size, and the letter spacing apart.
		{"tab-size: 0", "pp&#9;pp", 1, 4, image.Rect(20, 0, 60, 20)},
		{"tab-size: 0; letter-spacing: 5px", "pp&#9;pp", 2, 3, image.Rect(50, 0, 60, 20)},
		// Stops counted in spaces, with their spacing.
		{"tab-size: 4; letter-spacing: 5px", "p&#9;p", 1, 2, image.Rect(25, 0, 100, 20)},
		{"tab-size: 4; letter-spacing: 5px; word-spacing: 10px", "p&#9;&#9;p", 2, 3, image.Rect(140, 0, 280, 20)},
		{"tab-size: 4; padding-left: 30px", "p&#9;&#9;p", 1, 2, image.Rect(50, 0, 110, 20)},
		{"tab-size: 4; padding-left: 30px", "p&#9;&#9;p", 2, 3, image.Rect(110, 0, 190, 20)},
		// Those are the block's, also of a tab in an inline box.
		{"tab-size: 4", `<span style="letter-spacing: 5px">p&#9;&#9;p</span>`, 1, 2, image.Rect(25, 0, 80, 20)},
		{"tab-size: 4", `<span style="letter-spacing: 5px">p&#9;&#9;p</span>`, 2, 3, image.Rect(80, 0, 160, 20)},
		{"tab-size: 4; letter-spacing: 5px", `<span style="letter-spacing: 0">p&#9;&#9;p</span>`, 2, 3, image.Rect(100, 0, 200, 20)},
		// Stops with a negative distance leave the tabs no width.
		{"tab-size: 4; word-spacing: -30px", `<span style="word-spacing: 0">pp&#9;&#9;p</span>`, 2, 3, image.Rectangle{}},
		// The leftmost tab of right-to-left text is its last.
		{"tab-size: 100px; direction: rtl; unicode-bidi: bidi-override; width: 400px", "pp&#9;&#9;pp", 2, 3, image.Rect(260, 0, 360, 20)},
		{"tab-size: 100px; direction: rtl; unicode-bidi: bidi-override; width: 400px", "pp&#9;&#9;pp", 3, 4, image.Rect(200, 0, 260, 20)},
		{"tab-size: 100px; direction: rtl; unicode-bidi: bidi-override; width: 400px", "pp&#9;&#9;&#9;pp", 2, 3, image.Rect(260, 0, 360, 20)},
		{"tab-size: 100px; direction: rtl; unicode-bidi: bidi-override; width: 400px", "pp&#9;&#9;&#9;pp", 3, 4, image.Rect(160, 0, 260, 20)},
		{"tab-size: 100px; direction: rtl; unicode-bidi: bidi-override; width: 400px", "pp&#9;&#9;&#9;pp", 4, 5, image.Rect(100, 0, 160, 20)},
		{"tab-size: 100px; writing-mode: vertical-rl; letter-spacing: 5px", "pp&#9;&#9;pp", 3, 4, image.Rect(0, 100, 20, 200)},
		{"tab-size: 4; writing-mode: vertical-rl; text-orientation: upright; letter-spacing: 5px", "pp&#9;&#9;pp", 3, 4, image.Rect(0, 100, 20, 200)},
		{"tab-size: 4; writing-mode: sideways-lr; height: 400px", "pp&#9;&#9;pp", 2, 3, image.Rect(0, 320, 20, 360)},
	} {
		t.Run(fmt.Sprintf("%s/%d-%d", tt.style, tt.start, tt.end), func(t *testing.T) {
			doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/20px Ahem; white-space: pre; `+tt.style+` }
	div::selection { background-color: lime; color: lime }
</style><div id="d">`+tt.text+`</div>`)
			textNode := doc.Root.ElementByID("d").Children[0]
			if len(textNode.Children) > 0 {
				textNode = textNode.Children[0]
			}
			highlightRange(doc, "selection", textNode, tt.start, tt.end)
			img, _ := render.RenderDocument(t, doc, 500, 500, render.WithEditingState())
			if got := pixelBounds(img, func(p color.RGBA) bool { return p == inlineLayerLime }); got != tt.want {
				t.Errorf("the selection is at %v, want %v", got, tt.want)
			}
		})
	}
}

// A tab that is not selected paints nothing, its decorations included, whatever
// text-decoration-skip-spaces says (TextFragmentPainter::Paint, core/paint/
// text_fragment_painter.cc:399-407 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Selected, it has them in the
// selection's color. The spans are Chrome 159's.
func TestHighlightRangeRect_TabDecorations(t *testing.T) {
	beside := [][2]int{{0, 40}, {160, 200}}
	for _, tt := range []struct {
		name, line string
		selected   bool
		blue       [][2]int
	}{
		{"underline", "underline", false, nil},
		{"line-through", "line-through", false, nil},
		{"line-through of a selected tab", "line-through", true, [][2]int{{40, 160}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/40px Ahem; white-space: pre; text-decoration: `+tt.line+` red 2px;
	      text-underline-offset: 8px; text-decoration-skip-ink: none; text-decoration-skip-spaces: none }
	div::selection { background-color: transparent; color: blue }
</style><div id="d">pp&#9;pp</div>`)
			if tt.selected {
				highlightRange(doc, "selection", doc.Root.ElementByID("d").Children[0], 2, 3)
			}
			img, _ := render.RenderDocument(t, doc, 300, 40, render.WithEditingState())
			if got := colorSpans(img, canvasRed, false, 0, 40); !slices.Equal(got, beside) {
				t.Errorf("the text's %s = %v, want %v", tt.line, got, beside)
			}
			if got := colorSpans(img, gutterTestBlue, false, 0, 40); !slices.Equal(got, tt.blue) {
				t.Errorf("the tab's %s = %v, want %v", tt.line, got, tt.blue)
			}
		})
	}
}

// Only the ::selection background is as high as the line, and only it covers
// a selected soft line break: every other highlight's is its characters' part
// of the text fragment's own rect, on a selected line too
// (HighlightPainter::PaintHighlightOverlays asks
// ComputeBackgroundRectForSelection for the selection layer and
// ComputeBackgroundRect, FragmentItem::LocalRect, for the others,
// core/paint/highlight_painter.cc:901-905 and :850-861 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :885-889 and :829-845 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The numbers are Chrome 159's.
func TestHighlightRangeRect_OnlySelectionIsAsHighAsTheLine(t *testing.T) {
	for _, tt := range []struct {
		name, divRules, text string
		start, end           int
		highlight, selection image.Rectangle
	}{
		{"line higher than the text", "line-height: 40px", "XXXX", 1, 3,
			image.Rect(20, 10, 60, 30), image.Rect(20, 0, 60, 40)},
		{"line lower than the text", "margin-top: 10px; line-height: 10px", "XXXX", 1, 3,
			image.Rect(20, 5, 60, 25), image.Rect(20, 5, 60, 25)},
		{"vertical line wider than the text", "line-height: 40px; writing-mode: vertical-lr", "XXXX", 1, 3,
			image.Rect(10, 20, 30, 60), image.Rect(0, 20, 40, 60)},
		{"soft line break", "line-height: 20px; width: 100px", "XXX XXX", 0, 7,
			image.Rect(0, 0, 60, 40), image.Rect(0, 0, 80, 40)},
	} {
		for _, kind := range highlightKinds {
			t.Run(tt.name+"/"+kind, func(t *testing.T) {
				doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px Ahem; `+tt.divRules+` }
	div::selection { background-color: transparent; color: transparent }
	div::`+kind+` { background-color: lime; color: transparent }
</style><div id="d">`+tt.text+`</div>`)
				node := doc.Root.ElementByID("d").Children[0]
				highlightRange(doc, "selection", node, tt.start, tt.end)
				highlightRange(doc, kind, node, tt.start, tt.end)
				img, _ := render.RenderDocument(t, doc, 100, 100, render.WithEditingState())
				want := tt.highlight
				if kind == "selection" {
					want = tt.selection
				}
				if got := pixelBounds(img, func(p color.RGBA) bool { return p == inlineLayerLime }); got != want {
					t.Errorf("the background is %v, want %v", got, want)
				}
			})
		}
	}
}

// highlightTextPage renders text in a div at the page's origin, in the
// font family, with [start, end) of it under the highlight kind, which
// paints a lime background and the given text color. It returns the image
// and the laid-out root boxes.
func highlightTextPage(t *testing.T, kind, family, highlightColor, text string, start, end int) (*image.RGBA, []*layout.Box) {
	t.Helper()
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/30px `+family+`; color: black }
	div::`+kind+` { background-color: lime; color: `+highlightColor+` }
</style><div id="d">`+text+`</div>`)
	highlightRange(doc, kind, doc.Root.ElementByID("d").Children[0], start, end)
	return render.RenderDocument(t, doc, 200, 40, render.WithEditingState())
}

// firstTextBox is the first text box, in tree order, that keep accepts.
func firstTextBox(boxes []*layout.Box, keep func(*layout.Box) bool) *layout.Box {
	for _, b := range boxes {
		if b.Text != "" && keep(b) {
			return b
		}
		if found := firstTextBox(b.Children, keep); found != nil {
			return found
		}
	}
	return nil
}

// wantWithinOne reports an edge of a painted rectangle that is more than a
// pixel from want: a rectangle's edge is snapped to a pixel, the position
// it is snapped from is not.
func wantWithinOne(t *testing.T, got int, want float64, what string) {
	t.Helper()
	if math.Abs(float64(got)-want) > 1 {
		t.Errorf("%s at %d, want %.2f", what, got, want)
	}
}

// A range that crosses a direction change is two rectangles: its
// left-to-right characters end at the right of their fragment, and its
// right-to-left ones, the first of their fragment, start at the right of
// theirs (ShapeResult::PositionForOffset, platform/fonts/shaping/
// shape_result.cc:815-853 @ feb46ee808abee961e9321277b70b55697d3f8ad:
// offset 0 of a right-to-left result is at its width), leaving the
// fragment's last character, at its left, between the two. The range over
// that last character alone is the rectangle between them.
func TestHighlightRangeRect_AcrossDirectionChangeIsTwoRectangles(t *testing.T) {
	const (
		line = "abc אבג def"
		// The middle of the line, where a rectangle is unbroken: the
		// highlighted text is lime like its background.
		row = 15
	)
	for _, kind := range highlightKinds {
		t.Run(kind, func(t *testing.T) {
			// "c " and the first two Hebrew letters.
			img, boxes := highlightTextPage(t, kind, `"Liberation Sans"`, "lime", line, 2, 6)
			hebrew := firstTextBox(boxes, func(b *layout.Box) bool {
				return layout.DirectionFromLevel(b.BidiLevel) == layout.DirectionRTL
			})
			if hebrew == nil {
				t.Fatal("no right-to-left fragment")
			}
			runs := colorSpans(img, inlineLayerLime, false, row, row+1)
			if len(runs) != 2 {
				t.Fatalf("lime stretches = %v, want two", runs)
			}
			wantWithinOne(t, runs[0][1], hebrew.X, "the left-to-right rectangle ends")
			wantWithinOne(t, runs[1][1], hebrew.X+hebrew.Width, "the right-to-left rectangle ends")

			// The third Hebrew letter.
			lastLetterImg, _ := highlightTextPage(t, kind, `"Liberation Sans"`, "lime", line, 6, 7)
			lastLetter := colorSpans(lastLetterImg, inlineLayerLime, false, row, row+1)
			if len(lastLetter) != 1 {
				t.Fatalf("lime stretches of the fragment's last letter = %v, want one", lastLetter)
			}
			wantWithinOne(t, lastLetter[0][0], hebrew.X, "the last letter's rectangle starts")
			wantWithinOne(t, runs[1][0], float64(lastLetter[0][1]), "the right-to-left rectangle starts, where the last letter's ends,")
		})
	}
}

// imageDifference is the bounds of the pixels at which a and b, images of
// one size, differ.
func imageDifference(a, b *image.RGBA) image.Rectangle {
	var diff image.Rectangle
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				diff = diff.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return diff
}

// A range's edge inside a grapheme cluster is painted at an edge of the
// cluster.
//
// Its end is painted at the cluster's end, whatever paints it, so up to there
// the range paints as one that ends there does: a part's edges are
// ShapeResult::CaretPositionForOffset with AdjustMidCluster::kToEnd (the
// HighlightPainter constructor's edges_info_,
// core/paint/highlight_painter.cc:516-548 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :505-534 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a background has
// FragmentItem::LocalRect, whose LineLeftAndRightForOffsets
// (core/layout/inline/fragment_item.cc:1169-1236 @ feb46ee8; :1132-1199 @
// a9f50e52) moves the end the same way.
//
// Beyond it a selection painted alone is the same too. Under ::target-text and
// ::highlight() the next part starts there, but its text is cut from the offset
// inside the cluster and then takes in the glyphs it cuts
// (ShapeResultView::ExpandRangeToIncludePartialGlyphs, called at
// highlight_painter.cc:997-1008 @ feb46ee8), so ink of the cluster that reaches
// out of it shows there in the originating color. Chrome 159 paints
// the reordered vowel sign so, whose ka overhangs its advance.
//
// Its start is two edges. The background starts at the cluster's start:
// LineLeftAndRightForOffsets moves the start with AdjustMidCluster::kToStart
// (HighlightPainter::ComputeBackgroundRect and
// ComputeBackgroundRectForSelection, highlight_painter.cc:850-861 @
// feb46ee8; :829-845 @ a9f50e52). The text in the highlight's style starts
// at the cluster's end: a glyph is painted with the range that holds the
// start of its cluster (ShapeResult::ForEachGlyphImpl,
// platform/fonts/shaping/shape_result.cc:930-973 @ feb46ee8; :808-851 @
// a9f50e52), which is how both a part's text and a selection painted alone
// (TextPainter::PaintSelectedText, core/paint/text_painter.cc:432-507 @
// feb46ee8; :433-508 @ a9f50e52) are cut. So the cluster is painted in the
// originating color.
//
// Under ::target-text and ::highlight() it shows over the highlight's
// background, the part's text being painted after its background. Under a
// selection painted alone it does not show: the text outside the selection
// is painted first, and the selection's background over it
// (PaintSuppressingTextProperWhereSelected, then PaintSelectionBackground,
// core/paint/text_fragment_painter.cc:776-797 @ feb46ee8; :765-786 @
// a9f50e52).
func TestHighlightRangeRect_EdgeInsideAClusterIsAtTheClusterEdge(t *testing.T) {
	texts := []struct{ name, family, text string }{
		// e + combining acute accent, X.
		{"combining mark", `"Liberation Sans"`, "e\u0301X"},
		// ka + vowel sign i (set before the ka), X.
		{"reordered vowel sign", `"Noto Sans Devanagari"`, "\u0915\u093fX"},
	}
	for _, kind := range highlightKinds {
		for _, text := range texts {
			page := func(t *testing.T, start, end int) *image.RGBA {
				t.Helper()
				img, _ := highlightTextPage(t, kind, text.family, "blue", text.text, start, end)
				return img
			}
			// bounds is where img holds c, which it must.
			bounds := func(t *testing.T, img *image.RGBA, c color.RGBA, what string) image.Rectangle {
				t.Helper()
				b := pixelBounds(img, func(p color.RGBA) bool { return p == c })
				if b.Empty() {
					t.Fatalf("no %s", what)
				}
				return b
			}
			t.Run(fmt.Sprintf("%s/%s/end", kind, text.name), func(t *testing.T) {
				got, want := page(t, 0, 1), page(t, 0, 2)
				edge := bounds(t, want, inlineLayerLime, "highlight over the cluster").Max.X
				if kind != "selection" {
					// From the pixel of the edge on, the next part has the
					// cluster's ink too, in the text's own color.
					cluster, _ := highlightTextPage(t, kind, text.family, "blue", strings.TrimSuffix(text.text, "X"), 0, 0)
					for y := range want.Rect.Dy() {
						for x := edge; x < want.Rect.Dx(); x++ {
							under, light := want.RGBAAt(x, y), int(cluster.RGBAAt(x, y).G)
							through := func(v uint8) uint8 { return uint8(int(v) * light / 255) }
							want.SetRGBA(x, y, color.RGBA{through(under.R), through(under.G), through(under.B), 255})
						}
					}
				}
				if diff := imageDifference(got, want); !diff.Empty() {
					t.Errorf("the range that ends inside the cluster is not painted as the one that ends at its end: the images differ within %v", diff)
				}
			})
			t.Run(fmt.Sprintf("%s/%s/start", kind, text.name), func(t *testing.T) {
				got, fromClusterStart, fromClusterEnd := page(t, 1, 3), page(t, 0, 3), page(t, 2, 3)
				for _, c := range []struct {
					color color.RGBA
					edge  *image.RGBA
					what  string
				}{
					{inlineLayerLime, fromClusterStart, "the background, as that of the range from the cluster's start"},
					{gutterTestBlue, fromClusterEnd, "the text in the highlight's color, as that of the range from the cluster's end"},
				} {
					if got, want := bounds(t, got, c.color, c.what), bounds(t, c.edge, c.color, c.what); got != want {
						t.Errorf("%s, is within %v, want %v", c.what, got, want)
					}
				}
				isBlack := func(p color.RGBA) bool { return p == black }
				cluster := pixelBounds(got, isBlack)
				if kind == "selection" {
					if !cluster.Empty() {
						t.Errorf("the cluster shows in the originating color within %v, want it under the selection's background", cluster)
					}
				} else if want := bounds(t, fromClusterEnd, black, "cluster in the originating color before the range from its end"); cluster != want {
					t.Errorf("the cluster in the originating color is within %v, want %v as before the range from its end", cluster, want)
				}
			})
		}
	}
}
