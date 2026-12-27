package render

import (
	"cmp"
	"image"
	"image/color"
	"maps"
	"math"
	"slices"
	"testing"

	"mazarin/textshape"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// fragmentCase is a text fragment, and the characters from start to end of it
// that a highlight is over.
type fragmentCase struct {
	name       string
	style      map[string]string
	face       string // the file of the fragment's font, serif20's if empty
	text       string
	start, end int
	// layer makes the fragment's layer (shapedTextLayer).
	layer func(r *Renderer, props map[string]string, s string) *PaintLayer
	// shadowOffset is how far on the page a shadow of (3px, 2px) is from its
	// glyph.
	shadowOffset textshape.Point
}

func sidewaysTextLayer(r *Renderer, props map[string]string, s string) *PaintLayer {
	return verticalTextLayer(r, props, true, s)
}

func uprightTextLayer(r *Renderer, props map[string]string, s string) *PaintLayer {
	return verticalTextLayer(r, props, false, s)
}

// The offset of a shadow is turned with the glyphs of sideways text and not
// with upright ones: its x runs down in vertical-rl, vertical-lr and
// sideways-rl, and up in sideways-lr.
var (
	unturned         = textshape.Point{X: 3, Y: 2}
	clockwise        = textshape.Point{X: -2, Y: 3}
	counterclockwise = textshape.Point{X: 2, Y: -3}
)

// fragmentCases are fragments of every direction and orientation. The
// highlight cuts a kerned pair, a joined word or a ligature where there is
// one.
var fragmentCases = []fragmentCase{
	{name: "kerned", text: "AVAVA", start: 1, end: 3, layer: shapedTextLayer, shadowOffset: unturned},
	{name: "two fonts", text: twoFonts, start: 1, end: 5, layer: shapedTextLayer, shadowOffset: unturned},
	{name: "inside a ligature", face: serifFace, text: "efficient", start: 0, end: 3, layer: shapedTextLayer, shadowOffset: unturned},
	{name: "right to left, two fonts", text: hebrewAndHan, start: 1, end: 5, layer: rightToLeftTextLayer, shadowOffset: unturned},
	{name: "joined letters", face: kufiFace, text: "ععع", start: 2, end: 4, layer: rightToLeftTextLayer, shadowOffset: unturned},
	{name: "inside a lam-alef", face: naskhFace, text: "علا", start: 0, end: 4, layer: rightToLeftTextLayer, shadowOffset: unturned},
	{name: "vertical-rl, sideways run", style: map[string]string{"writing-mode": "vertical-rl"},
		text: "AVA人", start: 1, end: 2, layer: sidewaysTextLayer, shadowOffset: clockwise},
	{name: "sideways-rl", style: map[string]string{"writing-mode": "sideways-rl"},
		text: "AVA人", start: 1, end: 2, layer: sidewaysTextLayer, shadowOffset: clockwise},
	{name: "sideways-lr", style: map[string]string{"writing-mode": "sideways-lr"},
		text: "AVA人", start: 1, end: 2, layer: sidewaysTextLayer, shadowOffset: counterclockwise},
	{name: "upright", style: map[string]string{"writing-mode": "vertical-rl", "text-orientation": "upright"},
		text: twoFonts, start: 1, end: 5, layer: uprightTextLayer, shadowOffset: unturned},
}

// mixedFragment has a run of sideways and a run of upright glyphs, whose
// shadows are in two directions.
var mixedFragment = fragmentCase{name: "vertical-rl, both orientations", style: map[string]string{"writing-mode": "vertical-rl"},
	text: twoFonts, start: 1, end: 5, layer: mixedTextLayer}

// render makes the case's layer in the style props too, with a node its text
// is the text of.
func (c *fragmentCase) render(t *testing.T, props map[string]string) (*Renderer, *recordingDrawContext, *image.RGBA, *PaintLayer) {
	t.Helper()
	r, rec, target := recordingRenderer(t)
	style := maps.Clone(serif20)
	maps.Copy(style, c.style)
	maps.Copy(style, props)
	if c.face != "" {
		style["font-family"] = "LOU1105"
		useFace(r, css.FontFaceRule{Family: "LOU1105"}, c.face)
	}
	layer := c.layer(r, style, c.text)
	if layer.IsVerticalText {
		layer.Box.Height = layer.Box.TextShapeResult.Width
	} else {
		layer.Box.Width = layer.Box.TextShapeResult.Width
	}
	node := &html.Node{Type: html.ElementNode, TagName: "p"}
	node.AddChild(textNode(c.text))
	layer.Box.Node, layer.Box.TextNode = node, node.Children[0]
	layer.Box.TextOffset = layout.TextOffsetRange{End: len(c.text)}
	r.nodeBoxIndex = map[*html.Node]*layout.Box{node: layer.Box}
	return r, rec, target, layer
}

// highlight puts the highlight kind, with the declarations, over the case's
// characters.
func (c *fragmentCase) highlight(t *testing.T, r *Renderer, layer *PaintLayer, kind, declarations string) {
	t.Helper()
	sheet, err := css.ParseStylesheet("p::selection, p::highlight(h) { "+declarations+" }", nil)
	if err != nil {
		t.Fatal(err)
	}
	child := layer.Box.Node.Children[0]
	units := func(offset int) int { return len([]rune(c.text[:offset])) }
	over := &html.Range{StartContainer: child, StartOffset: units(c.start), EndContainer: child, EndOffset: units(c.end)}
	if kind == "selection" {
		r.SetSelectionContext(over, []*css.Stylesheet{sheet}, 240, 120)
		return
	}
	r.SetSelectionContext(nil, []*css.Stylesheet{sheet}, 240, 120)
	r.SetCustomHighlights(map[string][]*html.Range{"h": {over}}, []string{"h"})
}

// edges are where the highlight starts and ends, distances from the left of
// the line.
func (c *fragmentCase) edges(result *text.ShapeResult) (left, right float64) {
	ends := text.GraphemeClusterEnds(c.text)
	start, end := result.CaretPositionForOffset(c.start, ends), result.CaretPositionForOffset(c.end, ends)
	return min(start, end), max(start, end)
}

// alongLine is how far the center of the pixel is from the left of the line of
// the box.
func alongLine(box *layout.Box, x, y int) float64 {
	switch {
	case !box.IsVerticalText:
		return float64(x) + 0.5 - box.X
	case box.IsSidewaysLR:
		return box.Y + box.Height - float64(y) - 0.5
	default:
		return float64(y) + 0.5 - box.Y
	}
}

var (
	black = color.RGBA{A: 255}
	red   = color.RGBA{R: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
	lime  = color.RGBA{G: 255, A: 255}
)

// glyphsOf is the glyphs drawn in the colors, moved back by offset, each once
// and without its color, in one order.
func glyphsOf(placed []placedGlyph, offset textshape.Point, colors ...color.RGBA) []placedGlyph {
	var glyphs []placedGlyph
	for _, g := range placed {
		if slices.Contains(colors, g.color) {
			g.color = color.RGBA{}
			g.at.X -= offset.X
			g.at.Y -= offset.Y
			glyphs = append(glyphs, g)
		}
	}
	slices.SortFunc(glyphs, func(a, b placedGlyph) int {
		switch {
		case near(a.at, b.at):
			return cmp.Or(cmp.Compare(a.fontID, b.fontID), cmp.Compare(a.glyph, b.glyph))
		case math.Abs(a.at.X-b.at.X) > 1e-9:
			return cmp.Compare(a.at.X, b.at.X)
		}
		return cmp.Compare(a.at.Y, b.at.Y)
	})
	return slices.CompactFunc(glyphs, sameGlyph)
}

// sameGlyph reports whether two glyphs are the same glyph at the same place.
func sameGlyph(a, b placedGlyph) bool {
	return a.fontID == b.fontID && a.glyph == b.glyph && near(a.at, b.at)
}

// unhighlighted is the glyphs of the case's text painted whole, without a
// shadow.
func (c *fragmentCase) unhighlighted(t *testing.T) []placedGlyph {
	t.Helper()
	r, rec, _, layer := c.render(t, nil)
	r.drawText(layer)
	glyphs := glyphsOf(rec.placed, textshape.Point{}, black)
	if want := layer.Box.TextShapeResult.NumGlyphs(); len(glyphs) != want || len(rec.strings) != 0 {
		t.Fatalf("test premise: the text is painted as %d glyphs and the strings %q, want %d glyphs", len(glyphs), rec.strings, want)
	}
	return glyphs
}

// reached is how many glyphs the characters the highlight reaches into have.
func (c *fragmentCase) reached(result *text.ShapeResult) int {
	return glyphsOfClusters(result, func(cluster text.ShapeResultCluster) bool { return cluster.Start < c.end && cluster.End > c.start })
}

// startedIn is how many glyphs the characters have that start in the highlight.
func (c *fragmentCase) startedIn(result *text.ShapeResult) int {
	return glyphsOfClusters(result, func(cluster text.ShapeResultCluster) bool { return cluster.Start >= c.start && cluster.Start < c.end })
}

// glyphsOfClusters is how many glyphs the clusters have that are in.
func glyphsOfClusters(result *text.ShapeResult, in func(text.ShapeResultCluster) bool) (n int) {
	for _, cluster := range result.Clusters() {
		if in(cluster) {
			n += result.SubRange(cluster.Start, cluster.End).NumGlyphs()
		}
	}
	return n
}

// withMixed are the cases for a test that a shadow's direction is nothing to.
var withMixed = append(slices.Clone(fragmentCases), mixedFragment)

var paintedHighlights = []string{"selection", "highlight"}

func forEachFragmentCase(t *testing.T, cases []fragmentCase, f func(t *testing.T, c *fragmentCase)) {
	for i := range cases {
		t.Run(cases[i].name, func(t *testing.T) { f(t, &cases[i]) })
	}
}

// The parts a highlight cuts a fragment into are slices of the fragment's one
// shape result: every glyph is where the text without the highlight has it,
// and a glyph the highlight cuts is painted whole in both colors, clipped
// (TextFragmentPaintInfo::Slice, platform/fonts/text_fragment_paint_info.h:20;
// HighlightPainter::PaintHighlightOverlays, core/paint/highlight_painter.cc:
// 863-1012; TextPainter::PaintSelectedText, core/paint/text_painter.cc:
// 432-507, all @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestDrawText_PartsAreSlicesOfTheShapeResult(t *testing.T) {
	forEachFragmentCase(t, withMixed, func(t *testing.T, c *fragmentCase) {
		want := c.unhighlighted(t)
		for _, kind := range paintedHighlights {
			r, rec, _, layer := c.render(t, nil)
			c.highlight(t, r, layer, kind, "color: red; background: yellow")
			r.drawText(layer)
			if len(rec.strings) != 0 {
				t.Errorf("%s: strings drawn: %q, want none", kind, rec.strings)
			}
			if got := glyphsOf(rec.placed, textshape.Point{}, black, red); !slices.EqualFunc(got, want, sameGlyph) {
				t.Errorf("%s: the text is painted as the glyphs\n%+v, want\n%+v", kind, got, want)
			}
			if got, want := len(glyphsOf(rec.placed, textshape.Point{}, red)), c.reached(layer.Box.TextShapeResult); got != want {
				t.Errorf("%s: %d glyphs are in the highlight's color, want %d", kind, got, want)
			}
		}
	})
}

// The color changes at the highlight's edges. Outside a selection the text is as
// it is without one. A highlight cuts the text into parts, and within the edges
// of each are the glyphs of its own characters alone: the foot of a kerned A
// that reaches under the V of the next part does not show there. So Chrome 159
// paints AVAVA with a ::highlight() over VA, horizontal and sideways
// (HighlightPainter::PaintHighlightOverlays, core/paint/highlight_painter.cc:
// 960-1012 @ feb46ee808abee961e9321277b70b55697d3f8ad: each part is clipped to
// its rect, but for the ends of the fragment, and painted from its slice).
func TestDrawText_PartsMeetAtTheEdgesOfTheHighlight(t *testing.T) {
	forEachFragmentCase(t, withMixed, func(t *testing.T, c *fragmentCase) {
		// within is the glyphs of the characters from start to end, alone.
		within := func(start, end int, color string) *image.RGBA {
			r, _, target, layer := c.render(t, map[string]string{"color": color})
			info := r.textFragmentPaintInfo(layer).sliceWithPartialGlyphs(start, end)
			r.paintTextFragment(layer, info, bothShadowsAndTextProper, spaceSkipWidths{})
			return target
		}
		before, over, after := within(0, c.start, "black"), within(c.start, c.end, "red"), within(c.end, len(c.text), "black")
		whole := func(color string) *image.RGBA {
			r, _, target, layer := c.render(t, map[string]string{"color": color})
			r.drawText(layer)
			return target
		}
		inBlack := whole("black")
		for _, kind := range paintedHighlights {
			r, _, target, layer := c.render(t, nil)
			c.highlight(t, r, layer, kind, "color: red")
			r.drawText(layer)
			left, right := c.edges(layer.Box.TextShapeResult)
			onLeft, onRight := before, after
			if layer.isRightToLeft() {
				onLeft, onRight = after, before
			}
			wrong := 0
			for y := range target.Rect.Dy() {
				for x := range target.Rect.Dx() {
					at := alongLine(layer.Box, x, y)
					if math.Abs(at-left) <= 1 || math.Abs(at-right) <= 1 {
						continue // The edge is moved to one of the pixel's.
					}
					var want *image.RGBA
					switch inside := at > left && at < right; {
					case kind == "selection" && inside:
						// The unselected text reaches in under the
						// selected (drawFastSelection).
						continue
					case kind == "selection":
						want = inBlack
					case inside:
						want = over
					case at < left:
						want = onLeft
					default:
						want = onRight
					}
					if target.RGBAAt(x, y) != want.RGBAAt(x, y) {
						wrong++
					}
				}
			}
			if wrong != 0 {
				t.Errorf("%s: %d pixels are not those of their part", kind, wrong)
			}
		}
	})
}

// A shadow is the glyphs of the text, moved by its offset
// (CreateDrawLooper, core/paint/text_painter.cc:83-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad: the offset is under the matrix the
// glyphs are drawn under). So Chrome 159 paints them.
func TestDrawText_ShadowIsTheGlyphsOfTheText(t *testing.T) {
	forEachFragmentCase(t, fragmentCases, func(t *testing.T, c *fragmentCase) {
		want := c.unhighlighted(t)
		check := func(what string, rec *recordingDrawContext) {
			t.Helper()
			if len(rec.strings) != 0 {
				t.Errorf("%s: strings drawn: %q, want none", what, rec.strings)
			}
			if got := glyphsOf(rec.placed, c.shadowOffset, blue); !slices.EqualFunc(got, want, sameGlyph) {
				t.Errorf("%s: the shadow less its offset is the glyphs\n%+v, want\n%+v", what, got, want)
			}
		}
		shadow := map[string]string{"text-shadow": "3px 2px blue"}
		r, rec, _, layer := c.render(t, shadow)
		r.drawText(layer)
		check("no highlight", rec)
		if n := len(rec.placed); n > 0 && rec.placed[n-1].color != black {
			t.Errorf("the last glyph is painted in %v, want the text over its shadow", rec.placed[n-1].color)
		}
		for _, kind := range paintedHighlights {
			r, rec, _, layer := c.render(t, shadow)
			c.highlight(t, r, layer, kind, "color: red; text-shadow: 3px 2px lime")
			r.drawText(layer)
			check(kind, rec)
			// The highlight's own shadow is under the glyphs whose first
			// character it is over: its slice is not made to take in the
			// glyphs it cuts (highlight_painter.cc:921-960 @ feb46ee8).
			own := glyphsOf(rec.placed, c.shadowOffset, lime)
			if n := c.startedIn(layer.Box.TextShapeResult); n == 0 || len(own) != n {
				t.Errorf("%s: its shadow is %d glyphs of %d, want %d", kind, len(own), len(want), n)
			}
			for _, g := range own {
				if !slices.ContainsFunc(want, func(w placedGlyph) bool { return sameGlyph(g, w) }) {
					t.Errorf("%s: a glyph of its shadow is not under one of the text: %+v", kind, g)
				}
			}
		}
	})
}

// Each run of a fragment with upright and sideways glyphs has its shadow in
// its own direction.
func TestDrawText_ShadowOfAnUprightRunOfSidewaysText(t *testing.T) {
	r, rec, _, layer := mixedFragment.render(t, map[string]string{"text-shadow": "3px 2px blue"})
	r.drawText(layer)
	if len(rec.placed) != 2*len([]rune(twoFonts)) {
		t.Fatalf("%d glyphs are drawn, want the shadow's and the text's", len(rec.placed))
	}
	shadow, glyphs := rec.placed[:4], rec.placed[4:]
	for i, offset := range []textshape.Point{clockwise, clockwise, unturned, unturned} {
		want := glyphs[i]
		want.at.X += offset.X
		want.at.Y += offset.Y
		if !sameGlyph(shadow[i], want) || shadow[i].color != blue {
			t.Errorf("glyph %d of the shadow: %+v, want %+v", i, shadow[i], want)
		}
	}
}

// inkCenter is the center of what target has of blue, and how much it is.
func inkCenter(target *image.RGBA) (center textshape.Point, ink float64) {
	for y := range target.Rect.Dy() {
		for x := range target.Rect.Dx() {
			v := float64(target.RGBAAt(x, y).B)
			ink += v
			center.X += v * float64(x)
			center.Y += v * float64(y)
		}
	}
	return textshape.Point{X: center.X / ink, Y: center.Y / ink}, ink
}

// A blurred shadow is around the shadow it is without the blur, also where the
// fragment is painted as strings.
func TestDrawText_BlurredShadowIsAroundTheUnblurred(t *testing.T) {
	forEachFragmentCase(t, withMixed, func(t *testing.T, c *fragmentCase) {
		for _, spacing := range []string{"0px", "1px"} {
			for _, asStrings := range []bool{false, true} {
				paint := func(shadow string) (textshape.Point, float64) {
					r, _, target, layer := c.render(t, map[string]string{"color": "transparent", "text-shadow": shadow, "letter-spacing": spacing})
					layer.HasFirstLineTextTransform = asStrings
					// Away from the edges of the canvas.
					layer.Box.X += 24
					if layer.IsVerticalText {
						layer.Box.Y = 16
					}
					r.drawText(layer)
					return inkCenter(target)
				}
				at, ink := paint("3px 2px blue")
				got, blurredInk := paint("3px 2px 4px blue")
				// The blur loses a little to rounding, and more where the glyphs'
				// shadows are put over one another.
				if ink == 0 || math.Abs(blurredInk/ink-1) > 0.1 {
					t.Errorf("letter-spacing %s, as strings %t: the blurred shadow has %v of ink, the unblurred one %v", spacing, asStrings, blurredInk, ink)
				}
				if d := math.Hypot(got.X-at.X, got.Y-at.Y); !(d <= 0.75) {
					t.Errorf("letter-spacing %s, as strings %t: the blurred shadow is around %v, the unblurred one around %v", spacing, asStrings, got, at)
				}
			}
		}
	})
}

// A fragment that has to be painted as strings is so in all its parts, and
// its shadows too: glyphs of the two kinds need not be at the same places. (A
// small-caps fragment is only where its small capitals are synthesized. The
// rest are painted as glyphs, all their parts and shadows.)
func TestDrawText_StringPathPartsAndShadows(t *testing.T) {
	for _, props := range []map[string]string{
		{"font-variant-caps": "small-caps"},
		{"font-variant-caps": "small-caps", "letter-spacing": "2px"},
		{"white-space": "pre"},
	} {
		forEachFragmentCase(t, withMixed, func(t *testing.T, c *fragmentCase) {
			if props["white-space"] != "" {
				tabbed := *c
				tabbed.text += "\tx"
				c = &tabbed
			}
			props := maps.Clone(props)
			props["text-shadow"] = "3px 2px blue"
			for _, kind := range append(paintedHighlights, "") {
				r, rec, _, layer := c.render(t, props)
				want := []color.RGBA{black, blue}
				if kind != "" {
					want = append(want, red, lime)
					c.highlight(t, r, layer, kind, "color: red; text-shadow: 3px 2px lime")
				}
				r.drawText(layer)
				if props["font-variant-caps"] != "" && !r.synthesizesSmallCaps(layer) {
					if len(rec.strings) != 0 {
						t.Errorf("%v, highlight %q: strings drawn: %q, want glyphs alone", props, kind, rec.strings)
					}
					for _, color := range want {
						if !slices.ContainsFunc(rec.placed, func(g placedGlyph) bool { return g.color == color }) {
							t.Errorf("%v, highlight %q: no glyph is drawn in %v", props, kind, color)
						}
					}
					continue
				}
				if len(rec.placed) != 0 {
					t.Errorf("%v, highlight %q: %d glyphs are drawn, want strings alone", props, kind, len(rec.placed))
				}
				for _, color := range want {
					if !slices.Contains(rec.stringColors, color) {
						t.Errorf("%v, highlight %q: no string is drawn in %v", props, kind, color)
					}
				}
			}
		})
	}
}

// The edges of a fragment's parts are carets in its shape result: at the end
// of the glyphs before them, and inside a ligature at a share of its advance
// (FragmentItem::LineLeftAndRightForOffsets, core/layout/inline/
// fragment_item.cc:1169-1236 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestHighlightPainter_EdgesAreCaretsInTheShapeResult(t *testing.T) {
	forEachFragmentCase(t, withMixed, func(t *testing.T, c *fragmentCase) {
		r, _, _, layer := c.render(t, nil)
		result := layer.Box.TextShapeResult
		// Every offset once, in order: the edges of the parts.
		offsets := slices.Compact([]int{0, c.start, c.end, len(c.text)})
		var segs []selectionSegment
		for i, end := range offsets[1:] {
			segs = append(segs, selectionSegment{start: offsets[i], end: end})
		}
		p := r.newHighlightPainter(layer, r.fontIDForLayer(layer), segs)
		ends := text.GraphemeClusterEnds(c.text)
		for _, offset := range offsets {
			if got, want := p.edge(offset, adjustMidClusterToEnd).x, result.CaretPositionForOffset(offset, ends); math.Abs(got-want) > 1e-9 {
				t.Errorf("the edge at %d is at %v, want %v", offset, got, want)
			}
		}
		// The background is between them, on whole pixels.
		wantLeft, wantRight := c.edges(result)
		for _, kind := range paintedHighlights {
			r, _, target, layer := c.render(t, map[string]string{"color": "transparent"})
			c.highlight(t, r, layer, kind, "background: yellow")
			r.drawText(layer)
			left, right := math.Inf(1), math.Inf(-1)
			for y := range target.Rect.Dy() {
				for x := range target.Rect.Dx() {
					if target.RGBAAt(x, y).A != 0 {
						at := alongLine(layer.Box, x, y)
						left, right = min(left, at-0.5), max(right, at+0.5)
					}
				}
			}
			if math.Abs(left-wantLeft) > 0.5 || math.Abs(right-wantRight) > 0.5 {
				t.Errorf("%s: the background is from %v to %v, want %v to %v", kind, left, right, wantLeft, wantRight)
			}
		}
	})
}
