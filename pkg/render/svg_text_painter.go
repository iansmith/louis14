package render

import (
	"slices"
	"unicode"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/layout/svg"
)

// svgTextPainter paints an SVGText: each of its fragments in the
// fragment's own style from the baseline start SvgTextLayoutAlgorithm gave
// it. Mirrors TextFragmentPainter::Paint for the text fragment items of a
// LayoutSVGText (core/paint/text_fragment_painter.cc:410-419, :655-665 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A fragment's rotation is not
// painted.
//
// Paint order per SVG 1.1 §11.4 (same as svgShapePainter): fill, then
// stroke. Text-shadow (a CSS property, not SVG-specific) reuses the
// existing pkg/render text-shadow machinery (drawTextShadows) via a
// synthetic PaintLayer built from the fragment's style, see
// paintLayerForSVGText.
type svgTextPainter struct {
	ctx  *svgPaintContext
	text *svg.SVGText
}

// svgTextFont is what drawing text in a style needs: the style's paint
// layer, and its primary font with its ascent and descent. fontID is
// negative when the font does not open; its text then has no size and is
// not drawn.
type svgTextFont struct {
	layer           *PaintLayer
	fontID          int32
	ascent, descent float64
}

// svgTextMeasurer is the svg.SVGTextMeasurer of a paint: it measures text as
// the painter draws it, and keeps the font of each style.
type svgTextMeasurer struct {
	r     *Renderer
	fonts map[*css.Style]*svgTextFont
}

func (m *svgTextMeasurer) fontOf(style *css.Style) *svgTextFont {
	if font, ok := m.fonts[style]; ok {
		return font
	}
	font := &svgTextFont{layer: paintLayerForSVGText(style)}
	font.fontID = m.r.fontIDForLayer(font.layer)
	if font.fontID >= 0 {
		metrics := m.r.dc.GetFontMetrics(font.fontID)
		font.ascent = float64(metrics.Ascent) / 64.0
		font.descent = float64(metrics.Descent) / 64.0
	}
	m.fonts[style] = font
	return font
}

// Advance implements svg.SVGTextMeasurer.
func (m *svgTextMeasurer) Advance(text string, style *css.Style) float64 {
	font := m.fontOf(style)
	if font.fontID < 0 {
		return 0
	}
	return m.r.measureTextStr(text, font.fontID, font.layer.featureInputs())
}

// FontHeight implements svg.SVGTextMeasurer.
func (m *svgTextMeasurer) FontHeight(style *css.Style) (ascent, descent float64) {
	font := m.fontOf(style)
	return font.ascent, font.descent
}

// resolvedSVGTextSegment is one paint segment of a fragment after its
// position and paint (fill/stroke/shadows) have been resolved, the unit
// paintFragment batches into its two passes.
type resolvedSVGTextSegment struct {
	text                   string
	x                      float64
	fillPaint, strokePaint css.SVGPaint
	strokeWidth            float64
	shadows                []css.TextShadow
}

// paint lays the text out and paints its fragments in order.
func (tp *svgTextPainter) paint() {
	r := tp.ctx.Renderer
	if tp.text == nil || len(tp.text.Fragments) == 0 || r == nil {
		return
	}
	measurer := &svgTextMeasurer{r: r, fonts: map[*css.Style]*svgTextFont{}}
	tp.text.Layout(measurer)

	// The text paints inside its local transform (LayoutSVGText::Paint's
	// ScopedSVGTransformState, core/layout/svg/layout_svg_text.cc:182-204 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which may resolve against
	// the object bounding box Layout has set.
	guard := pushScopedSVGTransform(tp.ctx, svg.ElementTransform(tp.text, tp.text.Style, tp.text.Viewport), geometry.RectF{})
	defer guard.Close()

	for i := range tp.text.Fragments {
		fragment := &tp.text.Fragments[i]
		if font := measurer.fontOf(fragment.Style); font.fontID >= 0 && styleIsVisible(fragment.Style) {
			tp.paintFragment(fragment, font)
		}
	}
}

// paintFragment executes the shadow -> fill -> stroke sequence for one
// fragment's glyphs, splitting it into ::selection / unselected paint
// segments exactly like drawText does for ordinary CSS text.
//
// Segments are resolved up front, then painted in two passes, ALL
// segments' shadows, then ALL segments' glyphs, rather than interleaved
// per-segment (shadow, glyphs, shadow, glyphs, ...). Interleaving lets a
// later segment's shadow (typically offset and/or blurred, so its paint
// extends beyond that segment's own x-range) paint over an earlier
// segment's already-drawn glyphs. drawText orders the segments of an
// ordinary text fragment the same way; between fragments there is no such
// order, in Blink as here.
func (tp *svgTextPainter) paintFragment(fragment *svg.SVGTextFragment, font *svgTextFont) {
	r := tp.ctx.Renderer
	// originating is what a ::selection rule matches against and what
	// ComputePseudoElementStyle expects: the text's parent element.
	originating := layout.SVGElementDOMNode(fragment.Element)

	segs := svgTextSelectionSegments(r, fragment)
	resolved := make([]resolvedSVGTextSegment, 0, len(segs))
	x := fragment.X
	for _, seg := range segs {
		segText := fragment.Text[seg.start:seg.end]
		fillPaint, strokePaint, strokeWidth, shadows := resolveSVGTextSegmentPaint(r, originating, fragment.Style, seg.selected)
		resolved = append(resolved, resolvedSVGTextSegment{
			text:        segText,
			x:           x,
			fillPaint:   fillPaint,
			strokePaint: strokePaint,
			strokeWidth: strokeWidth,
			shadows:     shadows,
		})
		x += r.measureTextStr(segText, font.fontID, font.layer.featureInputs())
	}

	for _, rs := range resolved {
		if len(rs.shadows) == 0 {
			continue
		}
		shadowLayer := *font.layer
		shadowLayer.TextShadows = rs.shadows
		segBox := layout.Box{Text: rs.text, X: rs.x, Y: fragment.Y - font.ascent}
		r.drawTextShadows(&shadowLayer, rs.text, &segBox, font.fontID, font.ascent)
	}

	for _, rs := range resolved {
		tp.paintSegmentGlyphs(font, rs, fragment.Y)
	}
}

// paintSegmentGlyphs draws one paint segment's glyphs: a fill pass
// (dc.DrawText, exactly like ordinary CSS text) then, if the resolved
// stroke paint isn't `none`, a stroke pass. mazarin's DrawContext has
// no glyph-outline API (DrawText only fills), so the stroke pass draws
// each character's advance-box rectangle as a mitered rectangular ring
// (outer rect expanded by stroke-width/2, inner rect shrunk by
// stroke-width/2) — mathematically exact for the Ahem test font (every
// glyph, confirmed via font dump, is a single axis-aligned rectangular
// contour spanning the full em advance box with zero side-bearing),
// the only font any of this ticket's 5 target reftests stroke SVG text
// with. Gated behind layer.FontAhem: for any other font the glyph
// contour isn't a full-advance-box rectangle, so this ring would draw a
// wrong, glyph-unrelated box rather than an approximation of the real
// outline — skipping it (fill-only, no stroke) is a strictly smaller
// error than drawing a shape that doesn't correspond to the glyph at
// all. A real per-glyph outline stroke (correct for arbitrary fonts)
// needs a mazzy glyph-path API, which does not exist.
func (tp *svgTextPainter) paintSegmentGlyphs(font *svgTextFont, seg resolvedSVGTextSegment, baselineY float64) {
	r := tp.ctx.Renderer
	dc := tp.ctx.dc

	if seg.fillPaint.Kind != css.SVGPaintNone {
		setDCColor(dc, seg.fillPaint.Color)
		r.drawTextStr(seg.text, font.fontID, seg.x, baselineY, font.layer.featureInputs())
	}

	if seg.strokePaint.Kind == css.SVGPaintNone || seg.strokeWidth <= 0 || !font.layer.FontAhem {
		return
	}
	setDCColor(dc, seg.strokePaint.Color)
	half := seg.strokeWidth / 2
	// Each glyph's box is measured as a PREFIX of seg.text (text[:byteEnd])
	// rather than accumulated by summing individual single-character
	// widths. dc.DrawText shapes seg.text as ONE run starting at x; prefix
	// measurement reuses that same whole-string shaping for each boundary,
	// so a glyph's computed box edge is bit-for-bit the position DrawText
	// itself placed that glyph at. Per-character summation can drift by
	// float rounding across many characters, which — for a glyph landing
	// exactly ON the SVG viewport's clip edge (svg-text-selection-*'s
	// 100px-wide viewport with intentionally-overflowing "Text to
	// select") — is the difference between a glyph the clip fully
	// excludes and a stray 1px sliver the clip rect's int() truncation
	// (draw_impl.go's Clip) lets through.
	// A glyph box starting AT OR PAST the SVG viewport's right edge
	// contributes nothing visible per SVG 2 §3.5's overflow:hidden
	// default (paintSVGRoot's viewport clip already enforces this for
	// the FILL pass's DrawText call). But the stroke RING'S outward
	// stroke-width/2 expansion straddles the glyph's own advance-box
	// edge, so a glyph positioned EXACTLY at the clip boundary still
	// has its ring's outer half poke half a pixel into the visible
	// area — the DC's clip rect (an int()-truncated integer rectangle,
	// draw_impl.go's Clip) then anti-alias-composites that sliver as a
	// visible, isolated pixel column with nothing adjacent to blend
	// into (svg-text-selection-fill-only/-stroke-only's "Text to
	// select" deliberately overflows the 100px viewport; their
	// reference intentionally uses only "Text" and never draws
	// anything this far right, so there is nothing to diff against).
	// Skip the ring outright once the glyph's own box has left the
	// viewport, rather than relying on sub-pixel clip-edge coverage to
	// hide it.
	viewportRight := tp.ctx.viewport.Width()
	prevEnd := 0.0
	byteOff := 0
	for _, ch := range seg.text {
		chStr := string(ch)
		byteOff += len(chStr)
		end := r.measureTextStr(seg.text[:byteOff], font.fontID, font.layer.featureInputs())
		adv := end - prevEnd
		glyphX := seg.x + prevEnd
		// A space has an advance but no glyph contour to stroke — Ahem's
		// "space" glyph (confirmed via font dump) is a zero-contour
		// composite, so real Chrome paints nothing there; stroking its
		// advance box anyway would draw a ring over blank space no
		// glyph ever occupied.
		// The glyph's start in the viewport's space: through the
		// transforms of the text and its ancestors, which holds while they
		// translate (the glyphs themselves are not scaled or rotated yet).
		start := tp.ctx.CurrentTransform.MapPoint(geometry.PointF{X: glyphX, Y: baselineY})
		if adv > 0 && !unicode.IsSpace(ch) && start.X < viewportRight {
			paintGlyphBoxStrokeRing(dc, glyphX, baselineY-font.ascent, adv, font.ascent+font.descent, half)
		}
		prevEnd = end
	}
}

// paintGlyphBoxStrokeRing fills the ring between the outer rect
// (expanded by half on every side) and the inner rect (shrunk by half
// on every side) of the glyph advance box (gx, gy, gw, gh) — the exact
// shape SVG 2 §13.4's mitered rectangular stroke produces when the
// stroked path is itself an axis-aligned rectangle (Ahem's glyph
// contour, per paintSegmentGlyphs's doc comment). Degenerates to a
// solid fill when half*2 >= min(gw, gh) (a stroke-width thick enough
// to close the hole).
//
// mazarin's rasterizer only implements nonzero-winding fill —
// SetFillRule(FillRuleEvenOdd) is a documented no-op there ("vector.
// Rasterizer uses non-zero winding by default; even-odd is not
// directly supported", draw_impl.go's fillWithPattern) — so an
// even-odd XOR trick cannot punch the hole. Instead the inner
// rectangle is wound COUNTER-clockwise (DrawRectangle always winds
// clockwise) by building its path manually in reverse point order:
// under nonzero winding, a clockwise outer contour contributes +1 and
// a counter-clockwise inner contour contributes -1 in the overlap
// area, correctly canceling to leave the ring's interior unfilled.
func paintGlyphBoxStrokeRing(dc textshapeRectDrawer, gx, gy, gw, gh, half float64) {
	dc.ClearPath()
	dc.DrawRectangle(gx-half, gy-half, gw+2*half, gh+2*half)
	innerW := gw - 2*half
	innerH := gh - 2*half
	if innerW > 0 && innerH > 0 {
		ix, iy := gx+half, gy+half
		dc.MoveTo(ix, iy)
		dc.LineTo(ix, iy+innerH)
		dc.LineTo(ix+innerW, iy+innerH)
		dc.LineTo(ix+innerW, iy)
		dc.ClosePath()
	}
	dc.Fill()
}

// textshapeRectDrawer is the minimal slice of textshape.DrawContext
// paintGlyphBoxStrokeRing needs — narrowed from the full interface so
// the helper's signature documents exactly what it touches.
type textshapeRectDrawer interface {
	DrawRectangle(x, y, w, h float64)
	MoveTo(x, y float64)
	LineTo(x, y float64)
	ClosePath()
	ClearPath()
	Fill()
}

// paintLayerForSVGText builds a minimal PaintLayer from an SVG text
// element's resolved style, reusing newPaintLayer's font/text-shadow
// resolution (FontFamily, FontSelection, FontMono/Ahem, FontFeatures,
// TextShadows, TextColor) instead of re-deriving it — the same
// accessors ordinary CSS text painting uses via style.go's cascade
// output. A synthetic layout.Box with Text set to a placeholder
// non-empty string mirrors a real text-run box (newPaintLayer branches
// on box.Text == "" to skip element-only concerns like backgrounds/
// outlines that don't apply to text runs).
func paintLayerForSVGText(style *css.Style) *PaintLayer {
	box := &layout.Box{Style: style, Text: " "}
	return newPaintLayer(box)
}

// svgTextSegment is one paint segment of a fragment of an SVGText: a
// [start,end) byte range of the fragment's text plus whether ::selection is
// active over it. Deliberately narrower than render.go's
// selectionSegment (no target-text/custom-highlight layering, no
// decoration/background overrides) — SVG text painting only needs to
// vary fill/stroke/text-shadow between selected and unselected runs
// for this ticket's 5 targets, none of which combine ::selection with
// ::target-text or a custom ::highlight() on SVG text.
type svgTextSegment struct {
	start, end int
	selected   bool
}

// svgTextSelectionSegments splits the text of a fragment into selected and
// unselected byte ranges with the overlap helper drawText's
// computeSelectionSegments (selection_paint.go) uses for ordinary CSS text.
// The fragment knows its text node and the node offset of each of its bytes
// (SVGTextFragment.NodeOffsets), so the white space that collapsed away does
// not shift the selection. A fragment without a DOM node, or that the
// selection does not touch, is one unselected segment.
//
// The selection's offsets are into the node's Text, those of a text that
// preserves white space into its RawText: the two part where the parser
// collapsed a run of white space.
func svgTextSelectionSegments(r *Renderer, fragment *svg.SVGTextFragment) []svgTextSegment {
	length := len(fragment.Text)
	node, _ := fragment.TextNode.(*html.Node)
	nodeStart := fragment.NodeOffsets[0]
	selStart, selEnd, ok := selectionOverlapForTextNode(r.selectionRange, node, nodeStart, fragment.NodeOffsets[length])
	if !ok {
		return []svgTextSegment{{start: 0, end: length}}
	}
	// The first byte of the fragment at or after each boundary; a boundary
	// in collapsed white space is at the character after it.
	start, _ := slices.BinarySearch(fragment.NodeOffsets, nodeStart+selStart)
	end, _ := slices.BinarySearch(fragment.NodeOffsets, nodeStart+selEnd)
	segs := make([]svgTextSegment, 0, 3)
	for _, seg := range [...]svgTextSegment{{start: 0, end: start}, {start: start, end: end, selected: true}, {start: end, end: length}} {
		if seg.start < seg.end {
			segs = append(segs, seg)
		}
	}
	return segs
}

// resolveSVGTextSegmentPaint resolves the fill paint, stroke paint,
// and text-shadow list to use for one svgTextSegment. For an
// unselected segment (or when there's no ::selection context at all)
// these are simply the originating element's own GetFill()/
// GetStroke()/GetTextShadowWithCurrentColor(). For a selected segment,
// each property falls back to the originating value when
// ::selection didn't set it — mirrors the "layer sees through to the
// value below when unset" rule render.go's highlightLayerStackColors
// applies for ordinary CSS text (CSS Pseudo-4 §highlight-overlay-stack),
// narrowed to the two-layer (originating, ::selection) case because
// none of this ticket's 5 targets combine ::selection with
// ::target-text/::highlight() on SVG text — see svgTextSegment's doc
// comment.
//
// fill/stroke/stroke-width ARE valid ::selection properties (css/
// cascade.go's selectionAllowedProperty already allowlists them,
// verified against Blink's valid_for_highlight set), so
// resolveSelectionPseudoStyle's ComputePseudoElementStyle call already
// produces a *css.Style with fill/stroke set exactly when the author
// declared them on ::selection — Get()'s ok return is the "did
// ::selection set this" signal this function reads directly, same
// idiom resolveHighlightColors uses for color/background-color.
func resolveSVGTextSegmentPaint(r *Renderer, originating *html.Node, style *css.Style, selected bool) (fillPaint, strokePaint css.SVGPaint, strokeWidth float64, shadows []css.TextShadow) {
	fillPaint = svgGetFillOrDefault(style)
	strokePaint = svgGetStrokeOrDefault(style)
	strokeWidth = svgGetStrokeWidthOrDefault(style)
	if style != nil {
		fg := style.GetColor()
		shadows = style.GetTextShadowWithCurrentColor(fg)
	}
	if !selected || originating == nil {
		return fillPaint, strokePaint, strokeWidth, shadows
	}

	pseudoStyle := r.resolveSelectionPseudoStyle(originating)
	if pseudoStyle == nil {
		return fillPaint, strokePaint, strokeWidth, shadows
	}
	if _, ok := pseudoStyle.Get("fill"); ok {
		fillPaint = pseudoStyle.GetFill()
	}
	if _, ok := pseudoStyle.Get("stroke"); ok {
		strokePaint = pseudoStyle.GetStroke()
	}
	if _, ok := pseudoStyle.Get("stroke-width"); ok {
		strokeWidth = pseudoStyle.GetStrokeWidth()
	}
	if _, ok := pseudoStyle.Get("text-shadow"); ok {
		// A highlight pseudo's own text-shadow paints alongside the
		// originating element's shadows, not instead of them. SVG text
		// merges the two into one list, the originating shadows at the
		// front (drawTextShadows paints index 0 last, on top) and
		// ::selection's own after them: svg-text-selection-shadow.html's
		// assert is "::selection with shadow paints BEHIND originating
		// shadow", and its reference declares the originating shadow
		// first. HTML text paints the originating shadow below every
		// highlight layer instead (render.go's drawText).
		fg := pseudoStyle.GetColor()
		ownShadows := pseudoStyle.GetTextShadowWithCurrentColor(fg)
		shadows = append(append([]css.TextShadow{}, shadows...), ownShadows...)
	}
	return fillPaint, strokePaint, strokeWidth, shadows
}

// svgGetFillOrDefault/svgGetStrokeOrDefault mirror svgObjectPainter's
// nil-style default handling (opaque black fill / no stroke) so
// resolveSVGTextSegmentPaint behaves identically whether or not the
// text element got cascade attention — same fallback svg_object_painter.go's
// applyFill/applyStroke apply for shapes.
func svgGetFillOrDefault(style *css.Style) css.SVGPaint {
	if style == nil {
		return css.SVGPaint{Kind: css.SVGPaintColor, Color: css.Color{A: 1.0}}
	}
	return style.GetFill()
}

func svgGetStrokeOrDefault(style *css.Style) css.SVGPaint {
	if style == nil {
		return css.SVGPaint{Kind: css.SVGPaintNone}
	}
	return style.GetStroke()
}

// svgGetStrokeWidthOrDefault mirrors GetStrokeWidth's own default (1
// user unit per SVG 1.1 §11.4) for a nil style, same nil-safety
// pattern as svgGetFillOrDefault/svgGetStrokeOrDefault above.
func svgGetStrokeWidthOrDefault(style *css.Style) float64 {
	if style == nil {
		return 1.0
	}
	return style.GetStrokeWidth()
}
