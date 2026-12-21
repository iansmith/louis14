package svg

import (
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// SVGText is the layout node for an SVG `<text>` element. Mirrors
// Blink's LayoutSVGText (core/layout/svg/layout_svg_text.h @ blob
// f53f8184c42dcf29c57c84f832fd84773d38b9cf), scoped down to what
// LOU-345's 5 target reftests need: a single line of direct
// text-node content positioned at the element's `x`/`y` attributes,
// left-to-right, `text-anchor: start` (the SVG default). No
// `<tspan>`, no `textPath`, no per-character x/y position lists — see
// the ticket plan's explicit scope cut.
//
// Like SVGShape, SVGText owns geometry only; pkg/render/svg_text_painter.go
// holds the DrawContext and does the actual glyph rasterization
// (mirrors Blink's LayoutSVGText / SVGTextPainter split).
type SVGText struct {
	// TagName is always "text" — kept for parity with SVGShape/
	// SVGContainer's TagName field (debug logging, painter dispatch
	// symmetry).
	TagName string

	// Element holds a reference to the original SVG element adapter,
	// same role as SVGShape.Element: the painter can read presentation
	// attributes / resolve style through it at paint time.
	Element ElementAdapter

	// Style is the resolved computed style for the element's DOM node,
	// attached by the tree builder via the StyleResolver callback —
	// same wiring as SVGShape.Style. Carries the folded `fill`/`stroke`/
	// `text-shadow`/etc. presentation attributes and any cascaded CSS
	// (pkg/css/cascade.go's applySVGPresentationalAttributes already
	// applies generically to every element, `<text>` included).
	Style *css.Style

	// X, Y are the resolved `x`/`y` attributes in user units — the text
	// baseline's start point per SVG 1.1 §10.5. Default 0 when absent.
	X, Y float64

	// Text is the element's own direct text-node content (SVG 1.1
	// §10.5's "character data content"). Deep-descendant content
	// (nested `<tspan>`) is out of scope — see this type's doc comment.
	Text string

	// Viewport is the size of the nearest SVG viewport, the reference box
	// of the element's CSS transform for transform-box: view-box.
	Viewport geometry.SizeF

	// TextContent is the text of the element's inline formatting context,
	// and Fragments its runs, positioned by Layout.
	TextContent string
	Fragments   []SVGTextFragment

	// box is the object bounding box, which the painter measures
	// (UpdateBoundingBox).
	box geometry.RectF
	// transform is the parsed `transform` attribute.
	transform geometry.AffineTransform
}

// NewSVGText builds an SVGText from a `<text>` ElementAdapter,
// resolving x/y against the supplied SVGLengthContext. Mirrors
// SVGShape's NewSVGShape construction pattern: read geometry
// attributes, resolve lengths, done — no painting here.
//
// Returns nil when elt has any SVG-element children (e.g. `<tspan>`)
// — squarely the "no `<tspan>` support" scope cut this type's doc
// comment describes. The caller (BuildSVGTree/buildSVGTreeWithResources)
// falls back to the pre-existing SVGContainer path for a nil return,
// exactly as it already does for any other unrecognized-shape tag.
// Without this guard, a `<text>` with BOTH a `<tspan>` child AND its
// own trailing direct text (e.g. `<text><tspan>A</tspan> B</text>`)
// would silently drop the `<tspan>`'s content and render only " B" —
// a worse, silently-wrong partial render, not merely an unsupported
// no-op. Falling back to SVGContainer instead reproduces this ticket's
// pre-existing (contentless, but at least not WRONG) behavior for
// exactly the same "nothing renders" outcome text-decoration-
// propagation-display-contents.html's reference already relies on
// (both test and reference used to render blank there; a naive fix
// made the test side render partial garbage instead, a regression
// caught by this ticket's own no-regression sweep, not by a target
// test).
func NewSVGText(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver) *SVGText {
	if elt == nil {
		return nil
	}
	var text strings.Builder
	for _, child := range elt.ChildNodes() {
		if child.Element != nil {
			return nil
		}
		text.WriteString(child.Text)
	}
	transformAttr, _ := elt.Attribute("transform")
	return &SVGText{
		TagName:   elt.TagName(),
		Element:   elt,
		X:         getLength(elt, "x", LengthModeWidth, lengthCtx, 0),
		Y:         getLength(elt, "y", LengthModeHeight, lengthCtx, 0),
		Text:      text.String(),
		Viewport:  lengthCtx.ViewportSize(),
		transform: ParseSVGTransform(transformAttr),
	}
}

// SVGTextFragment is one run of an SVGText's text, positioned by
// SVGText.Layout.
type SVGTextFragment struct {
	Text       string
	Style      *css.Style
	X, Y       float64
	InlineSize float64
}

// SVGTextMeasurer measures text for SVGText.Layout.
type SVGTextMeasurer interface {
	// Advance is the inline size of text shaped in style's font.
	Advance(text string, style *css.Style) float64
	// FontHeight is the ascent and descent of style's primary font.
	FontHeight(style *css.Style) (ascent, descent float64)
}

// Layout positions the text's fragments.
func (t *SVGText) Layout(measurer SVGTextMeasurer) {}

// ObjectBoundingBox returns the box of the text: its advance by its font's
// ascent and descent around the baseline, as LayoutSVGText::ObjectBoundingBox
// unites its text items' boxes (core/layout/svg/layout_svg_text.cc:285-310 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is empty until the painter
// has measured the text (UpdateBoundingBox).
func (t *SVGText) ObjectBoundingBox() geometry.RectF {
	return t.box
}

// UpdateBoundingBox sets the object bounding box.
//
// no Blink analog: LayoutSVGText lays its text out in UpdateSVGLayout and
// reads the box from the fragment items. louis14's SVG layout pass shapes no
// text, so the painter, which does, gives the box before it reads the
// transform that may depend on it.
func (t *SVGText) UpdateBoundingBox(box geometry.RectF) {
	t.box = box
}

// StrokeBoundingBox is the object bounding box outset by the stroke width
// when the text has a stroke, and empty when that box is. Mirrors
// LayoutSVGText::StrokeBoundingBox and SVGLayoutSupport::
// ExtendTextBBoxWithStroke (layout_svg_text.cc:312-319,
// svg_layout_support.cc:253-268 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t *SVGText) StrokeBoundingBox() geometry.RectF {
	if t.box.IsEmpty() {
		return geometry.RectF{}
	}
	if t.Style == nil || t.Style.GetStroke().Kind == css.SVGPaintNone {
		return t.box
	}
	return t.box.Outset(t.Style.GetStrokeWidth())
}

// LocalTransform returns the parsed `transform` attribute; a specified CSS
// transform replaces it at paint time (ElementTransform).
func (t *SVGText) LocalTransform() geometry.AffineTransform {
	return t.transform
}

// UpdateSVGLayout is a no-op, mirroring SVGShape's Phase-2-era
// UpdateSVGLayout: geometry was resolved at construction time and
// louis14 doesn't yet incrementally invalidate SVG geometry.
func (t *SVGText) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	return SVGLayoutResult{}
}

// Paint is a no-op — pkg/render/svg_text_painter.go drives the actual
// glyph rasterization, same split as SVGShape.Paint.
func (t *SVGText) Paint(ctx *SVGPaintContext) {
	// Intentionally empty; see doc comment above.
}
