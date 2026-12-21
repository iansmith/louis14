package render

import (
	"unicode"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/layout/svg"
)

// svgTextPainter paints a single SVGText. Mirrors Blink's
// SVGTextPainter / LayoutSVGText (core/layout/svg/layout_svg_text.h @
// blob f53f8184c42dcf29c57c84f832fd84773d38b9cf), reduced to this
// ticket's scope (LOU-345): a single line of direct text-node content,
// positioned at the element's `x`/`y` attributes (the alphabetic
// baseline start point per SVG 1.1 §10.5), `text-anchor: start`. No
// `<tspan>`, no textPath, no per-character position lists.
//
// Paint order per SVG 1.1 §11.4 (same as svgShapePainter): fill, then
// stroke. Text-shadow (a CSS property, not SVG-specific) reuses the
// existing pkg/render text-shadow machinery (drawTextShadows) via a
// synthetic PaintLayer built from the text element's resolved style —
// see paintLayerForSVGText.
type svgTextPainter struct {
	ctx  *svgPaintContext
	text *svg.SVGText
}

// resolvedSVGTextSegment is one paint segment after its position and
// paint (fill/stroke/shadows) have been resolved — the unit paint()
// batches into its two passes below.
type resolvedSVGTextSegment struct {
	text                   string
	x                      float64
	fillPaint, strokePaint css.SVGPaint
	strokeWidth            float64
	shadows                []css.TextShadow
}

// paint executes the shadow -> fill -> stroke sequence for the text
// element's glyphs, splitting the text into ::selection / unselected
// paint segments exactly like drawText does for ordinary CSS text.
//
// Segments are resolved up front, then painted in two passes — ALL
// segments' shadows, then ALL segments' glyphs — rather than
// interleaved per-segment (shadow, glyphs, shadow, glyphs, ...).
// Interleaving lets a later segment's shadow (typically offset and/or
// blurred, so its paint extends beyond that segment's own x-range)
// paint over an earlier segment's already-drawn glyphs — the same
// whole-shadows-before-any-glyphs ordering ordinary CSS text painting
// (drawText) already uses for its own multi-segment case, restored
// here so a partial ::selection on SVG text gets the same guarantee.
func (tp *svgTextPainter) paint() {
	if tp.text == nil || tp.text.Text == "" {
		return
	}
	style := tp.text.Style
	if !styleIsVisible(style) {
		return
	}

	r := tp.ctx.Renderer
	if r == nil {
		return
	}
	layer := paintLayerForSVGText(style)
	fontID := r.fontIDForLayer(layer)
	if fontID < 0 {
		return
	}
	metrics := r.dc.GetFontMetrics(fontID)
	ascent := float64(metrics.Ascent) / 64.0
	descent := float64(metrics.Descent) / 64.0

	// The text paints inside its local transform (LayoutSVGText::Paint's
	// ScopedSVGTransformState, core/layout/svg/layout_svg_text.cc:182-204 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which may resolve against
	// the object bounding box: the advance by the font's ascent and descent
	// around the baseline. Blink also unites the glyphs' ink bounds
	// (FragmentItem::ObjectBoundingBox, core/layout/inline/
	// fragment_item.cc:401-432), which louis14 does not measure.
	tp.text.UpdateBoundingBox(geometry.NewRectF(tp.text.X, tp.text.Y-ascent,
		r.measureTextStr(tp.text.Text, fontID, layer.featureInputs()), ascent+descent))
	guard := pushScopedSVGTransform(tp.ctx, svg.ElementTransform(tp.text, style, tp.text.Viewport), geometry.RectF{})
	defer guard.Close()

	// originating is the <text> ELEMENT node — what a ::selection rule
	// matches against / what ComputePseudoElementStyle expects.
	// svgTextSelectionSegments walks its direct text-node children
	// itself (selectionOverlapForTextNode's byte-offset math is
	// node-local, so each child is tested individually — see its own
	// doc comment) — same role drawText's computeSelectionSegments
	// plays for ordinary CSS text, just reached directly here since SVG
	// text painting never builds a layout.Box.
	originating := layout.SVGElementDOMNode(tp.text.Element)
	segs := svgTextSelectionSegments(r, originating, tp.text.Text)

	resolved := make([]resolvedSVGTextSegment, 0, len(segs))
	x := tp.text.X
	for _, seg := range segs {
		segText := tp.text.Text[seg.start:seg.end]
		if segText == "" {
			continue
		}
		fillPaint, strokePaint, strokeWidth, shadows := resolveSVGTextSegmentPaint(r, originating, style, seg.selected)
		resolved = append(resolved, resolvedSVGTextSegment{
			text:        segText,
			x:           x,
			fillPaint:   fillPaint,
			strokePaint: strokePaint,
			strokeWidth: strokeWidth,
			shadows:     shadows,
		})
		x += r.measureTextStr(segText, fontID, layer.featureInputs())
	}

	for _, rs := range resolved {
		if len(rs.shadows) == 0 {
			continue
		}
		shadowLayer := *layer
		shadowLayer.TextShadows = rs.shadows
		segBox := layout.Box{Text: rs.text, X: rs.x, Y: tp.text.Y - ascent}
		r.drawTextShadows(&shadowLayer, rs.text, &segBox, fontID, ascent)
	}

	for _, rs := range resolved {
		tp.paintSegmentGlyphs(fontID, layer, rs.text, rs.x, ascent, descent, rs.fillPaint, rs.strokePaint, rs.strokeWidth)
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
// needs a mazzy glyph-path API this ticket doesn't add — out of scope
// per the ticket plan's "no per-character positioning" cut, and mazzy
// is a read-only sibling project for this ticket.
func (tp *svgTextPainter) paintSegmentGlyphs(fontID int32, layer *PaintLayer, segText string, x, ascent, descent float64, fillPaint, strokePaint css.SVGPaint, strokeWidth float64) {
	r := tp.ctx.Renderer
	dc := tp.ctx.dc
	baselineY := tp.text.Y

	if fillPaint.Kind != css.SVGPaintNone {
		setDCColor(dc, fillPaint.Color)
		r.drawTextStr(segText, fontID, x, baselineY, layer.featureInputs())
	}

	if strokePaint.Kind == css.SVGPaintNone || strokeWidth <= 0 || !layer.FontAhem {
		return
	}
	setDCColor(dc, strokePaint.Color)
	half := strokeWidth / 2
	// Each glyph's box is measured as a PREFIX of segText (text[:byteEnd])
	// rather than accumulated by summing individual single-character
	// widths. dc.DrawText shapes segText as ONE run starting at x; prefix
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
	for _, ch := range segText {
		chStr := string(ch)
		byteOff += len(chStr)
		end := r.measureTextStr(segText[:byteOff], fontID, layer.featureInputs())
		adv := end - prevEnd
		glyphX := x + prevEnd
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
			paintGlyphBoxStrokeRing(dc, glyphX, baselineY-ascent, adv, ascent+descent, half)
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

// svgTextSegment is one paint segment of an SVGText's content: a
// [start,end) byte range of SVGText.Text plus whether ::selection is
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

// svgAllTextNodeChildren returns elt's direct html.TextNode children,
// in DOM order — the SAME order NewSVGText concatenates
// ElementAdapter.ChildNodes() in, so the Nth node here corresponds exactly to
// the Nth run of bytes in that concatenation. A `<text>` split by a
// comment/entity (e.g. `<text>a<!--c-->b</text>`) has TWO text-node
// children producing SVGText.Text == "ab"; selection must be tested
// against EACH node individually (selectionOverlapForTextNode's
// byte-offset math is node-local), not just the first, or a selection
// starting inside the second node would be silently missed (LOU-345
// PR #156, CodeRabbit).
func svgAllTextNodeChildren(elt *html.Node) []*html.Node {
	if elt == nil {
		return nil
	}
	var out []*html.Node
	for _, c := range elt.Children {
		if c != nil && c.Type == html.TextNode {
			out = append(out, c)
		}
	}
	return out
}

// svgTextSelectionSegments splits text (SVGText.Text, the concatenation
// of every direct text-node child of originating) into selected/
// unselected byte ranges using the SAME selectionOverlapForTextNode
// overlap-detection helper drawText's computeSelectionSegments
// (selection_paint.go) uses for ordinary CSS text — but reached
// directly via originating's own text-node children rather than
// through findOriginatingTextNode's Box-based lookup, because SVG text
// painting is a structurally separate walk (paintSVGNode) that never
// builds a layout.Box for `<text>` at all.
//
// Each text-node child is tested independently (its own node-local
// [0, len(node.Text)) span) and the result mapped into text's GLOBAL
// byte offsets by tracking how many bytes of text the preceding
// children already accounted for — text is the concatenation in the
// same order svgAllTextNodeChildren returns, so this offset bookkeeping
// stays in lockstep with NewSVGText's own concatenation.
//
// Returns a single whole-text unselected segment when there's no
// active selection Range, originating is nil, or the Range doesn't
// overlap any child node.
func svgTextSelectionSegments(r *Renderer, originating *html.Node, text string) []svgTextSegment {
	whole := []svgTextSegment{{start: 0, end: len(text)}}
	if r.selectionRange == nil || originating == nil {
		return whole
	}
	var selectedSpans []svgTextSegment
	globalOffset := 0
	for _, node := range svgAllTextNodeChildren(originating) {
		nodeLen := len(node.Text)
		if selStart, selEnd, ok := selectionOverlapForTextNode(r.selectionRange, node, 0, nodeLen); ok {
			selectedSpans = append(selectedSpans, svgTextSegment{
				start: globalOffset + selStart,
				end:   globalOffset + selEnd,
			})
		}
		globalOffset += nodeLen
	}
	if len(selectedSpans) == 0 {
		return whole
	}
	var segs []svgTextSegment
	cursor := 0
	for _, span := range selectedSpans {
		if span.start > cursor {
			segs = append(segs, svgTextSegment{start: cursor, end: span.start})
		}
		segs = append(segs, svgTextSegment{start: span.start, end: span.end, selected: true})
		cursor = span.end
	}
	if cursor < len(text) {
		segs = append(segs, svgTextSegment{start: cursor, end: len(text)})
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
