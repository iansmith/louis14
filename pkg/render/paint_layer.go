package render

import (
	"cmp"
	"louis14/pkg/graphics/filters"
	"math"
	"slices"
	"sort"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/graphics"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/text"
	"louis14/pkg/text/fontselection"
	urlpkg "louis14/pkg/url"
	"mazarin/textshape"
)

// PaintPhase selects the subset of painting work done in one pass over
// a stacking-context subtree. Mirrors Blink's PaintPhase enum
// (kDescendantBlockBackgroundsOnly / kFloat / kForeground).
//
// CSS 2.1 Appendix E splits non-positioned descendant painting into
// three ordered passes: block backgrounds (step 3), floats (step 4),
// inline foreground (step 5). A single DOM-order tree walk cannot
// express this ordering because inline foreground must paint AFTER
// floats even though the inline is structurally inside a sibling.
type PaintPhase int

const (
	// PhaseBackground paints backgrounds, borders, and list markers of
	// non-self-painting descendants (Appendix E step 3).
	PhaseBackground PaintPhase = iota
	// PhaseFloat recurses into non-self-painting descendants looking
	// for floats, each of which is painted with its full phase loop
	// (Appendix E step 4).
	PhaseFloat
	// PhaseForeground paints text, images, and replaced content of
	// non-self-painting descendants (Appendix E step 5).
	PhaseForeground
	// PhaseOutline paints outlines of non-self-painting descendants
	// (Appendix E step 10): outlines paint after all in-flow content of
	// the stacking context so they overlap text and backgrounds they
	// cover (e.g. negative outline-offset). Mirrors Blink's
	// PaintPhase::kSelfOutlineOnly / kDescendantOutlinesOnly
	// (paint_phase.h @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	PhaseOutline
)

// PaintLayer represents a node in the pre-paint tree.
// Built from the layout Box tree before painting, PaintLayers pre-sort
// children by CSS 2.1 Appendix E stacking order and pre-compute
// all paint-relevant properties so draw methods never access Style.
//
// Boxes without Style (line boxes, text runs) do NOT get PaintLayers.
// They remain reachable via their parent PaintLayer's Box.Children
// and are painted inline during the parent's paint.
//
// Mirrors Blink's PaintLayer / PrePaintTreeWalk.
type PaintLayer struct {
	Box      *layout.Box
	Position css.PositionType // Always set (PositionStatic for unstyled)
	ZIndex   int

	// Stacking children (only populated for stacking context roots):
	NegativeZ []*PaintLayer // z < 0, sorted ascending
	AutoZero  []*PaintLayer // z-index:auto positioned + z-index:0 SCs, tree order
	PositiveZ []*PaintLayer // z > 0, sorted ascending

	// Non-positioned children in DOM order (Appendix E steps 3-5):
	FlowChildren []*PaintLayer

	// Float children (Appendix E step 4: floats paint after non-float blocks).
	// Floats are separated from FlowChildren so they paint above block backgrounds.
	FloatChildren []*PaintLayer

	// SVGForeignObjects are the layers of the <foreignObject>s in an <svg>'s
	// content. Each paints at its element's place in the SVG tree
	// (paintSVGForeignObject), never in the <svg>'s z-order: Blink's
	// PaintLayer::IsReplacedNormalFlowStackingContext (paint_layer.cc:
	// 1885-1903 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
	// PaintLayerPainter::PaintChildren skips (paint_layer_painter.cc:648-657).
	SVGForeignObjects []*PaintLayer

	// inlinePaintGroup is the OpenTag item of the inline paint group this
	// layer is (see layout.IsInlinePaintGroup and ensureInlinePaintGroup), nil
	// for every other layer. Its Box is synthesized, with no geometry and no
	// box of its own to paint.
	inlinePaintGroup *layout.InlineItem
	// inlineBoxFragments are a LayoutInline layer's box fragments, gathered
	// while the inline's members are routed and put in line order by
	// finalizeInlineLayer (Blink walks them with an InlineCursor).
	inlineBoxFragments []*layout.Box
	// linesBoundingBox is LayoutInline::PhysicalLinesBoundingBox
	// (layout_inline.cc:658-673 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
	// the union of inlineBoxFragments, skipping zero-size ones, which
	// finalizeInlineLayer adds once the paint tree is built, and for an
	// inline list item of the blocks in it, which addBlockInInline adds.
	linesBoundingBox geometry.PhysicalRect
	// paintedLinesBoundingBox is the same union but skips every empty rect,
	// in which nothing is painted, as LayoutInline::
	// LinesVisualOverflowBoundingBox does (layout_inline.cc:675-692 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	paintedLinesBoundingBox geometry.PhysicalRect
	// linesBox is a copy of a LayoutInline layer's box with
	// linesBoundingBox as its border box and the inline's border and
	// padding; see linesOrBorderBox. Set by finalizeInlineLayer.
	linesBox *layout.Box
	// inlineMembersSC is the stacking context that collects the positioned
	// and stacking descendants of an inline paint group: a LayoutInline's
	// layer itself when it is one, otherwise (a relatively or sticky
	// positioned inline with z-index auto, a synthetic ::first-line group)
	// the one around it.
	inlineMembersSC *PaintLayer
	// inlineMembersBackdropRoot is the backdrop root in effect for those
	// descendants: the layer itself when it is one, else the one around it.
	inlineMembersBackdropRoot *PaintLayer

	// Overflow clip (pre-computed from Style):
	HasClip  bool
	ClipX    bool       // true if X axis is clipped (overflow-x != visible)
	ClipY    bool       // true if Y axis is clipped (overflow-y != visible)
	ClipRect [4]float64 // x, y, w, h of the rectangular overflow clip (padding box minus scrollbar gutter by default)

	// Overflow-clip-margin geometry (CSS Overflow 3 §3.2).
	//
	// The clip rect is the chosen visual-box (border-box,
	// padding-box, or content-box — `ClipMarginVisualBoxInset` is its
	// per-side inset from the border edge, always ≥ 0, in CSS px)
	// outward-expanded by `ClipMarginLength` on every side. The clip
	// radii are computed lazily by overflowClipRadii, mirroring
	// Blink's `AdjustRoundedClipForOverflowClipMargin`
	// (core/paint/paint_property_tree_builder.cc:2869 @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f): padding-box radii
	// expanded by the combined reference-box delta + margin using the
	// same coverage-factor corner correction as box-shadow spread.
	//
	// Zero/false when overflow-clip-margin is not applied.
	HasClipMargin            bool
	ClipMarginVisualBoxInset [4]float64
	ClipMarginLength         float64

	// CSS clip: rect() (purely physical, per CSS Writing Modes §7.6):
	HasCSSClip  bool
	CSSClipRect [4]float64 // x, y, w, h of clip region

	// Pre-computed paint properties — no Style access needed during paint.

	// Compositing:
	Visible bool // false = visibility:hidden: the layer's own content does not paint
	// HiddenFrameDocument marks the root layer of a frame's document whose
	// frame owner is hidden: nothing in it paints.
	HiddenFrameDocument bool

	// documentElementLayer is the layer of the document element when this is
	// the one of its LayoutView (buildDocumentPaintTree), else nil.
	documentElementLayer *PaintLayer
	Opacity              float64 // 0.0..1.0; 1.0 = fully opaque

	// Image (for <img> replaced elements):
	ImageSrc string // <img> src completed against its owning document's base; empty if not an img element
	// Canvas is the <canvas> element whose bitmap the layer paints
	// (HTMLCanvasPainter); nil otherwise.
	Canvas         *html.Node
	ObjectFit      css.ObjectFit   // fill, contain, cover, none, scale-down
	ObjectPosition css.LengthPoint // computed object-position (ComputedStyle::ObjectPosition)
	// ObjectViewBox is the computed object-view-box, nil for none
	// (ComputedStyle::ObjectViewBox).
	ObjectViewBox *css.BasicShapeInset
	// ClipsToContentBox mirrors LayoutReplaced::ClipsToContentBox: the
	// image's visual rect is its content box (ImagePainter::PaintReplaced).
	ClipsToContentBox bool
	ImageRendering    string // auto, pixelated, crisp-edges, -webkit-optimize-contrast
	// ImageOrientation is the computed image-orientation
	// (ComputedStyle::ImageOrientation).
	ImageOrientation graphics.RespectImageOrientationEnum

	// Background:
	BackgroundColor  css.Color              // A==0 means no background
	BackgroundClip   css.BackgroundClipType // clip for background-color (always set)
	BackgroundLayers *css.FillLayer         // linked list of layers, head = topmost CSS layer

	// Borders: indices 0=Top, 1=Right, 2=Bottom, 3=Left
	BorderColors [4]css.Color
	BorderStyles [4]css.BorderStyle
	BorderRadius css.EllipticalRadii // TopLeft, TopRight, BottomRight, BottomLeft (elliptical)

	// Border image (9-slice): replaces regular border drawing when source is set.
	BorderImageSource    *css.CSSImageValue // url() source; nil = none or generated (LOU-138 phase 7.3)
	BorderImageGenerated string             // gradient source (Blink StyleGeneratedImage); "" = none or url()
	BorderImage          css.NinePieceImage // slices, widths, outsets, repeat rules (Blink NinePieceImage)

	// Box shadows (outset and inset):
	BoxShadows []css.BoxShadow

	// Outline (doesn't affect layout, drawn outside border-box):
	OutlineStyle  string // none, solid, dashed, dotted, double
	OutlineWidth  float64
	OutlineColor  css.Color
	OutlineOffset float64
	// OutlineFragments are the boxes of a multi-line inline element's line
	// fragments, set on its first fragment by consolidateInlineOutlines
	// (whose other fragments paint no outline); empty means the layer's own
	// box. outlineRects derives the rects the outline is drawn around.
	OutlineFragments []*layout.Box

	// Text. TextColor is the color glyphs are filled with, the used
	// -webkit-text-fill-color, and CurrentColor the element's color, which
	// filters and highlights resolve currentcolor against
	// (TextPaintStyle::fill_color and ::current_color,
	// core/paint/text_paint_style.h:25-26 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). They differ only when
	// -webkit-text-fill-color is set.
	TextColor    css.Color
	CurrentColor css.Color
	FontSize     float64
	// FontSelection is the weight, width and slope the text's font is
	// selected by (css.Style.GetFontSelectionRequest).
	FontSelection fontselection.FontSelectionRequest
	FontMono      bool
	FontAhem      bool
	FontFamily    string
	// font-synthesis-* gates (CSS Fonts 4 §6.6). When `Weight` is false the
	// font fallback path must not pick a bold variant of a different
	// physical family to "synthesize" weight. `Style` carries the
	// three-valued css.FontSynthesisStyleValue enum (auto / none /
	// oblique-only) — none forbids cross-family italic fallback, oblique-only
	// forbids italic↔oblique substitution at the matcher (and still allows
	// skew on a true oblique face). See
	// text.FontConfig.FontPathForFamilyWithSynthesis. FontSynthesisSmallCaps
	// gates the synthesize-caps fallback in render.drawTextSmallCaps; native
	// OpenType `smcp`/`c2sc` features are emitted unconditionally below in
	// the font-feature-settings block.
	FontSynthesisWeight    bool
	FontSynthesisStyle     css.FontSynthesisStyleValue
	FontSynthesisSmallCaps bool
	// FontLocale is the content language of the text (css.Style.Locale).
	FontLocale              string
	LetterSpacing           float64
	WordSpacing             float64
	TabSize                 float64 // tab-size value (character count or px)
	TabSizeIsLength         bool    // true = px length, false = character count
	IsVerticalText          bool
	IsSidewaysLR            bool
	IsSidewaysRL            bool
	IsWritingModeVerticalLR bool // vertical-lr + mixed text-orientation (IsSidewaysRL also true)

	// IsUprightVertical is true when the writing mode is vertical-rl or vertical-lr
	// AND text-orientation is not "sideways". This is the louis14 analogue of Blink's
	// `GetFontBaseline() == kCentralBaseline` check used by ResolveUnderlinePosition()
	// at third_party/blink/renderer/core/paint/text_decoration_info.cc:13-39 @ SHA
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	//
	// Per CSS Text Decor 3 §3.5, `text-underline-position: left | right` keywords
	// apply ONLY in upright/mixed vertical writing modes (central-baseline). In
	// sideways writing modes (horizontal typographic mode after rotation), `left`
	// and `right` MUST be ignored and the rotation-direction default applies.
	//
	// Note: louis14 collapses vertical-{rl,lr}+mixed into IsSidewaysRL=true at
	// engine.go:374, so this flag is what distinguishes those cases from true
	// sideways writing modes (writing-mode: sideways-*) and from vertical modes
	// with explicit text-orientation: sideways.
	IsUprightVertical bool

	// Text decoration (underline, overline, line-through):
	TextDecoration          css.TextDecoration
	TextDecorationColor     css.Color // defaults to TextColor (the fill color)
	TextDecorationThickness float64   // defaults to ~1px
	TextDecorationStyle     string    // solid, double, dotted, dashed, wavy
	TextUnderlineOffset     float64   // additional offset for underline (px); 0 = auto/default

	// TextUnderlinePosition is the raw CSS text-underline-position value
	// (auto / under / left / right / from-font, space-separated combinations
	// like "from-font right"). Used by the vertical text-decoration painters
	// to flip the under-side between physical LEFT and RIGHT independently
	// of the writing-mode's natural under-direction. Per CSS Text Decor 4 §3.3,
	// `left` / `right` override the writing-mode-derived under-side; `auto`
	// follows the rotated baseline's under direction (LEFT after CW rotation,
	// RIGHT after CCW). louis14 keeps the raw string here because the parser
	// doesn't yet type the property; consumers do substring-contains checks
	// for "left"/"right"/"under".
	TextUnderlinePosition string

	// TextScriptIsKanaOrHangul is set when FontLocale gives the Japanese or
	// Korean script (isKanaOrHangulLocale), which flips a vertical run's
	// underline to the over side (shouldFlipUnderlineAndOverline).
	TextScriptIsKanaOrHangul bool

	// AppliedTextDecorations is the accumulated CSS Text Decor 3 vector for
	// this element (mirrors Blink's `AppliedTextDecorationVector` on
	// ComputedStyle at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Each
	// entry was contributed by an ancestor that established a decoration.
	// Phase 1: populated directly from Style; Phase 4 will refine to use
	// per-decorating-box origins. Painters iterate this vector; when non-nil
	// it supersedes the legacy single-decoration fields above.
	AppliedTextDecorations []css.AppliedTextDecoration

	// segmentInlineSize, when hasSegmentInlineSize is set, is the stretch of
	// the fragment's inline size a selection segment's decorations span
	// (drawText); see decorationInlineSize.
	segmentInlineSize    float64
	hasSegmentInlineSize bool

	// segmentTextOffset is how far along the line from Box the text of a
	// segment starts whose Box is that of its decorations alone
	// (highlightPainter.unscaledDecorations).
	segmentTextOffset float64

	// textStart is where Box.Text starts in the text of
	// Box.TextShapeResult: 0, but for the layer of a part of a fragment
	// (textPart), which has the whole fragment's result.
	textStart int

	// textParent is the box that vertical text is moved to a whole pixel with
	// (textPaintBox), nil for other text.
	textParent *layout.Box

	// TextDecorationSkipInk is the resolved text-decoration-skip-ink property
	// (CSS Text Decor 4 §1.1.5). When auto (the default), the decoration line
	// is interrupted where it would otherwise cross over a glyph's extent.
	// Lives on PaintLayer so the sideways (Strategy A) and upright (Strategy B)
	// paint paths can read it without depending on `box.Style` — the sideways
	// path paints into an off-screen buffer with a synthetic virtual box that
	// has no Style attached.
	TextDecorationSkipInk css.TextDecorationSkipInk

	// Text shadows:
	TextShadows []css.TextShadow

	// CSS font-variant-caps (small-caps, all-small-caps, etc.):
	FontVariantCaps string

	// FontFeatures is text.GetFontFeatures of the style: the face-independent
	// OpenType feature list, the one layout measures with. Shaping prepends
	// the face's ResolvedFeatures (Renderer.shapeFeatures).
	FontFeatures []textshape.FontFeature

	// FontFeatureSettings is the font-feature-settings property alone, a
	// list of its own (FontFeatures holds a copy): Blink's
	// FontDescription::FeatureSettings(), which decides which @font-face
	// descriptor features survive (Renderer.resolveFontFeatures).
	FontFeatureSettings []textshape.FontFeature

	// FontVariantAlternates is the font-variant-alternates features, the
	// leading part of every face's ResolvedFeatures (Renderer.resolveFontFeatures).
	//
	// FontFeatures, FontFeatureSettings and FontVariantAlternates are built
	// once by newPaintLayer and never modified afterwards (a copy of the
	// layer may share them): Renderer.shapeFeatures memoizes by their
	// identity.
	FontVariantAlternates []textshape.FontFeature

	// font is the Font the layer's text is shaped with, made when first
	// asked for (Renderer.fontOfLayer). shapeResults keeps the shape
	// results of the texts of the layer that are not its fragment's own
	// (Renderer.fontRuns).
	font         *text.Font
	shapeResults map[string]*text.ShapeResult

	// Text emphasis marks (small marks above/below each character):
	TextEmphasisMark  string    // resolved mark character ("●", "•", etc.); "" = none
	TextEmphasisColor css.Color // defaults to currentColor
	TextEmphasisOver  bool      // true = over (above), false = under (below)

	// HasFirstLineTextTransform is true when ::first-line gives the text a
	// text-transform that is not the one layout transformed it with: paint
	// applies it (hasFirstLineTextTransform).
	HasFirstLineTextTransform bool

	// List markers are real laid-out ::marker boxes in the fragment tree
	// (marker-foundation Phases 3-4) — they paint as ordinary box fragments
	// through the normal box/inline paint paths. The PaintLayer no longer
	// carries marker-paint shortcut fields; the paint-time drawListMarker hack
	// has been retired.

	// CSS Transforms:
	HasTransform bool

	// HasTransformPaint is true when this layer participates in transform
	// paint semantics — either it has an actual `transform` (HasTransform)
	// or it has any `will-change: transform`-class property. Per CSS
	// Transforms 1 §6, both make `background-attachment: fixed` on
	// descendants degrade to `scroll`. Mirrors Blink's
	// HasWillChangeAnyTransformProperty() ∪ HasTransform() check in
	// background_image_geometry.cc @ 4883d11fef.
	HasTransformPaint bool

	// CSS Filters:
	Filters   []css.FilterFunction
	HasFilter bool

	// CSS Backdrop Filters:
	BackdropFilters   []css.FilterFunction
	HasBackdropFilter bool

	// CSS clip-path:
	ClipPath *css.ClipPath // nil = no clip-path

	// CSS mask-image:
	MaskImage    string // "none", url(...), or gradient value
	HasMaskImage bool

	// CSS mix-blend-mode:
	BlendMode css.MixBlendMode

	// HasBlendingDescendant is true when this stacking-context layer
	// contains a descendant with `mix-blend-mode != normal` somewhere in
	// its subtree (bounded by inner stacking contexts that themselves
	// carry the flag — the flag propagates UP only to the nearest
	// ancestor stacking context). Per CSS Compositing 1 §8, the parent
	// group of a blended element is treated as an isolated group: the
	// renderer paints this layer into an offscreen buffer initialised to
	// transparent black so the descendant's blend can see the parent's
	// painted area as backdrop without leaking the ancestor canvas
	// underneath. Mirrors Blink's PaintLayer::HasNonIsolatedDescendant
	// WithBlendMode tracking at paint_layer.cc @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	HasBlendingDescendant bool

	// IsBackdropRoot is true when this layer's style forms a Backdrop Root
	// per CSS Filter Effects 2 §3.5 (opacity < 1, filter, mask, mask-image,
	// mask-border, clip-path, backdrop-filter, mix-blend-mode, or
	// will-change of any of the above). Backdrop Roots BOUND the backdrop
	// sample that a descendant's `backdrop-filter` consumes — the captured
	// region of the canvas only includes content painted within this layer
	// (and descendants painted before the backdrop-filter element), not
	// content painted further up the ancestor chain.
	//
	// Set by buildPaintSubtree from `style.IsBackdropRoot()`. Notably
	// transform/perspective/z-index DO NOT trigger backdrop-root, even
	// though they create a stacking context — the spec intentionally
	// separates the two predicates.
	//
	// Mirrors Blink's `effect_paint_property_node.cc::DetermineBackdropRoot`
	// at 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	IsBackdropRoot bool

	// HasBackdropFilterDescendant is true when this layer is a Backdrop
	// Root that contains a descendant (within the backdrop-root boundary)
	// with `backdrop-filter != none`. When set, paintLayer routes the layer
	// through paintLayerIsolated so the descendant's backdrop-filter samples
	// the isolated buffer instead of the canvas underneath the backdrop-
	// root. The flag is only meaningful in combination with IsBackdropRoot.
	HasBackdropFilterDescendant bool

	// empty-cells: hide — skip background/border painting for empty table cells
	// (CSS 2.1 §17.6.1.1, only in separate border model).
	EmptyCellHide bool

	// HasCollapsedBorders marks a border-collapse:collapse table and its
	// cells. Their own borders never paint (BoxDecorationData's
	// has_non_collapsed_border_decoration, box_decoration_data.h:38-40 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the table paints the
	// resolved collapsed borders instead (TablePainter, table_painters.go).
	HasCollapsedBorders bool

	// Column rules (for multicol containers):
	IsMulticol      bool
	ColumnRuleWidth float64 // rule width in px
	ColumnRuleStyle string  // none, solid, dashed, dotted, etc.
	ColumnRuleColor css.Color

	// GapGeometry carries column-rule geometry for multicol containers.
	// Nil when no column rules are active or for non-multicol layers.
	GapGeometry *layout.GapGeometry
}

// BuildPaintTree constructs a PaintLayer tree from a layout Box tree.
// The root box is always treated as a stacking context root
// (CSS 2.1 Appendix E: root element establishes the initial stacking context).
//
// The implicit root Backdrop Root per CSS Filter Effects 2 §3.5 is left as
// a NIL currentBackdropRoot: when a top-level descendant has backdrop-filter,
// the nearest ancestor backdrop-root search returns nil, which the renderer
// reads as "sample the canvas directly" — exactly the implicit-root
// semantics. Routing the root layer itself through paintLayerIsolated would
// pre-fill the buffer with transparent black instead of the canvas
// background, breaking descendants whose backdrop-filter expects to invert
// the white canvas. Mirrors Blink's effect tree, where the root's
// kBackdropRoot flag is implicit and not realised as an isolation group.
func BuildPaintTree(root *layout.Box) *PaintLayer {
	if root == nil {
		return nil
	}
	rootLayer := newPaintLayer(root)
	groups := &inlinePaintGroups{
		layers:    map[*layout.InlineItem]*PaintLayer{},
		listItems: map[*html.Node]*layout.InlineItem{},
		rubyTexts: map[*html.Node]bool{},
	}
	rootLayer = buildDocumentPaintTree(rootLayer, nil, groups)
	for _, g := range groups.layers {
		g.finalizeInlineLayer()
	}
	// Re-home z-ordered layers to their nearest stacking-context-creating
	// flat tree ancestor. This corrects out-of-flow children hoisted past
	// that ancestor SC by the layout containing-block rule. Mirrors Blink's
	// PaintLayerStackingNode::AncestorStackingContext semantics.
	reparentZOrderByAncestorSC(rootLayer)
	rootLayer.sortZLists()
	// Consolidate outline drawing for multi-line inline elements: the first
	// fragment carries every fragment's box (OutlineFragments) and the others
	// paint no outline.
	consolidateInlineOutlines(rootLayer)
	return rootLayer
}

// boxRectF is b's border box as a RectF.
func boxRectF(b *layout.Box) geometry.RectF {
	return geometry.NewRectF(b.X, b.Y, b.Width, b.Height)
}

// outlineFragments returns the boxes of the layer's fragments:
// OutlineFragments, or its own box.
func (l *PaintLayer) outlineFragments() []*layout.Box {
	if len(l.OutlineFragments) > 0 {
		return l.OutlineFragments
	}
	return []*layout.Box{l.Box}
}

// outlineRects returns the layer's own outline rects (Blink's
// LayoutObject::CollectOutlineRects, without the rects of its contents): its
// fragments' boxes, less an inline box's fragments of no size, the ones it
// has on an empty line (AddOutlineRectsForInlineBox,
// core/layout/physical_box_fragment.cc:1282-1288 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1343-1349 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). None may be left. A non-auto
// outline is drawn around these; an inline's focus ring adds its contents'
// rects to them (Renderer.focusRingOutlineRects).
func (l *PaintLayer) outlineRects() []geometry.RectF {
	frags := l.outlineFragments()
	rects := make([]geometry.RectF, 0, len(frags))
	for _, f := range frags {
		if f.Width == 0 && f.Height == 0 && isInlineBoxFragment(f) {
			continue
		}
		rects = append(rects, boxRectF(f))
	}
	return rects
}

// childLists returns the lists of layer's child layers, z-ordered ones first.
func (layer *PaintLayer) childLists() [6][]*PaintLayer {
	return [...][]*PaintLayer{layer.NegativeZ, layer.AutoZero, layer.PositiveZ,
		layer.FlowChildren, layer.FloatChildren, layer.SVGForeignObjects}
}

// layerIndex maps a node to its layers in paint tree order: one per box
// fragment, or the one layer of a self-painting inline (inlinePaintGroup).
type layerIndex map[*html.Node][]*PaintLayer

// buildLayerIndex indexes the layers under root for lookup during
// post-passes.
func buildLayerIndex(root *PaintLayer) layerIndex {
	idx := make(layerIndex)
	var collect func(*PaintLayer)
	collect = func(l *PaintLayer) {
		if l == nil || l.Box == nil {
			return
		}
		// A fragment of an inline is no layer of its node. The text of an inline
		// that has one may come before that layer, in the synthetic ::first-line
		// group.
		if l.Box.Node != nil && !l.isInlineFragment() {
			fragments := idx[l.Box.Node]
			if len(fragments) == 0 || l.Box.LayoutNode != nil && fragments[0].inlinePaintGroup == nil {
				idx[l.Box.Node] = append(fragments, l)
			}
		}
		for _, list := range l.childLists() {
			for _, c := range list {
				collect(c)
			}
		}
	}
	collect(root)
	return idx
}

// reparentZOrderByAncestorSC re-homes z-ordered layers to their nearest
// stacking-context-creating flat tree ancestor. This corrects out-of-flow
// children hoisted past that ancestor SC by the layout containing-block rule.
// Mirrors PaintLayer::AncestorStackingContext (paint_layer.cc:663 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :651 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Example: a static-position parent `#wc` establishes no containing block,
// so its absolutely-positioned child hoists to the ICB/root. buildPaintSubtree
// routes it to rootLayer.NegativeZ. This pass moves it back to #wc's z-list
// if #wc creates a stacking context.
func reparentZOrderByAncestorSC(root *PaintLayer) {
	if root == nil {
		return
	}
	idx := buildLayerIndex(root)
	ancestorSCs := make(ancestorSCCache)

	// For each z-ordered layer, compute its correct z-order parent
	// (nearest ancestor in the flat tree whose layer creates a stacking context)
	// and move it there if needed. Walk all z-lists recursively.
	var reparent func(*PaintLayer)
	reparent = func(parent *PaintLayer) {
		if parent == nil || parent.Box == nil {
			return
		}

		// Process and potentially reparent z-list children.
		parent.NegativeZ = reparentZList(parent.NegativeZ, parent, idx, ancestorSCs)
		parent.AutoZero = reparentZList(parent.AutoZero, parent, idx, ancestorSCs)
		parent.PositiveZ = reparentZList(parent.PositiveZ, parent, idx, ancestorSCs)

		// Recurse into all children.
		for _, c := range parent.NegativeZ {
			reparent(c)
		}
		for _, c := range parent.AutoZero {
			reparent(c)
		}
		for _, c := range parent.PositiveZ {
			reparent(c)
		}
		for _, c := range parent.FlowChildren {
			reparent(c)
		}
		for _, c := range parent.FloatChildren {
			reparent(c)
		}
		for _, c := range parent.SVGForeignObjects {
			reparent(c)
		}
	}
	reparent(root)
}

// reparentZList moves z-list entries to their correct ancestor stacking
// context parent if they were hoisted past it. Returns the filtered list
// for the current parent (entries that belong elsewhere are removed).
//
// Only an absolute or fixed layer, and the z-ordered layers inside it, move:
// layout puts an out-of-flow box under its containing block, but its stacking
// context is the nearest one up the flat tree, whatever contains it. Its clips
// still come from the containing block (enterLocalBorderBoxClip). A layer
// already under a fragment of its stacking context, or whose box is inside one,
// stays there.
func reparentZList(zlist []*PaintLayer, parent *PaintLayer, idx layerIndex, ancestorSCs ancestorSCCache) []*PaintLayer {
	if len(zlist) == 0 {
		return zlist
	}

	filtered := make([]*PaintLayer, 0, len(zlist))
	for _, child := range zlist {
		if child == nil || child.Box == nil || child.Box.Node == nil || isInTopLayer(child.Box) {
			filtered = append(filtered, child)
			continue
		}
		ancestor := ancestorStackingContext(child.Box.Node, idx, ancestorSCs)
		hoisted := isOutOfFlow(child.Box) || ancestor.throughOutOfFlow
		if !hoisted || len(ancestor.fragments) == 0 || ancestor.fragments[0].Box.Node == parent.Box.Node ||
			slices.ContainsFunc(ancestor.fragments, func(f *PaintLayer) bool { return containingBlockWithin(child.Box, f.Box) }) {
			filtered = append(filtered, child)
			continue
		}
		sc := fragmentInColumnOf(child.Box, ancestor.fragments)
		sc.addToZOrderList(child)
		noteReparentedCompositing(child, sc, idx)
	}
	return filtered
}

// ancestorSC is what ancestorStackingContext finds: the layers of the stacking
// context, none for the root one, and whether an absolute or fixed box lies
// between it and the node.
type ancestorSC struct {
	fragments        []*PaintLayer
	throughOutOfFlow bool
}

// ancestorSCCache maps a node to the ancestorSC of its children.
type ancestorSCCache map[*html.Node]ancestorSC

// ancestorStackingContext returns node's nearest flat tree ancestor that
// creates a stacking context. The ancestor chain is the layout tree's: a
// slotted node's parent is its slot (LayoutTreeBuilderTraversal::Parent,
// core/dom/layout_tree_builder_traversal.cc:53-63 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func ancestorStackingContext(node *html.Node, idx layerIndex, ancestorSCs ancestorSCCache) ancestorSC {
	parent := html.LayoutTreeBuilderTraversalParent(node)
	if parent == nil {
		return ancestorSC{}
	}
	found, ok := ancestorSCs[parent]
	if ok {
		return found
	}
	if layers := idx[parent]; len(layers) > 0 && createsStackingContext(layers[0].Box) {
		found.fragments = layers
	} else {
		found = ancestorStackingContext(parent, idx, ancestorSCs)
		if len(layers) > 0 && isOutOfFlow(layers[0].Box) {
			found.throughOutOfFlow = true
		}
	}
	ancestorSCs[parent] = found
	return found
}

// fragmentInColumnOf returns the one of an element's fragments that is in the
// innermost multicol column around box that holds any, else the first. No Blink
// analog: there an element has one PaintLayer, and its object a FragmentData
// per fragment (core/layout/layout_object.h:2934 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func fragmentInColumnOf(box *layout.Box, fragments []*PaintLayer) *PaintLayer {
	if len(fragments) > 1 {
		for column := box.Parent; column != nil; column = column.Parent {
			if !column.IsColumnBox {
				continue
			}
			for _, f := range fragments {
				if containingBlockWithin(f.Box, column) {
					return f
				}
			}
		}
	}
	return fragments[0]
}

// noteReparentedCompositing redoes, for a layer reparentZList moved under sc,
// the bookkeeping buildPaintSubtree did against its old parent
// (noteCompositingDescendants): its blending makes sc an isolated group, and
// a backdrop-filter at or under it that no backdrop root of its own encloses
// samples back to the backdrop root enclosing sc. In Blink the layer is
// parented there from the start, so its effect node's ancestry already says
// this. The flags set on the old parent stay (an extra isolation, no change
// in output).
func noteReparentedCompositing(child, sc *PaintLayer, idx layerIndex) {
	root := enclosingBackdropRoot(sc, idx)
	noteCompositingDescendants(child, sc, root)
	if root != nil && !child.IsBackdropRoot && hasUnrootedBackdropFilter(child) {
		root.HasBackdropFilterDescendant = true
	}
}

// enclosingBackdropRoot returns sc when it is a backdrop root, else the
// layer of sc's nearest flat tree ancestor that is one; nil for the root's
// implicit backdrop root.
func enclosingBackdropRoot(sc *PaintLayer, idx layerIndex) *PaintLayer {
	if sc.IsBackdropRoot {
		return sc
	}
	for n := sc.Box.Node; n != nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		if fragments := idx[n]; len(fragments) > 0 && fragments[0].IsBackdropRoot {
			return fragments[0]
		}
	}
	return nil
}

// hasUnrootedBackdropFilter reports whether a descendant layer of l that no
// backdrop root at or below l encloses has a backdrop-filter: one that
// samples the backdrop root enclosing l.
func hasUnrootedBackdropFilter(l *PaintLayer) bool {
	found := false
	l.forEachChild(func(c *PaintLayer, _ bool) {
		if !found {
			found = c.HasBackdropFilter || (!c.IsBackdropRoot && hasUnrootedBackdropFilter(c))
		}
	})
	return found
}

// consolidateInlineOutlines resolves the outline-drawing geometry for split
// inline elements. A non-atomic inline element (a LayoutInline, an inline list
// item too) that spans multiple lines produces one PaintLayer per line
// fragment, each with its own outline. Drawn independently, the outlines leave
// gaps between lines. This pass collects the boxes of all FlowChild layers
// that share the same html.Node and have a visible outline into the first
// fragment's OutlineFragments, and suppresses the outline on all other
// fragments.
//
// Only FlowChildren are inspected — z-ordered layers are self-painting contexts
// that manage their own outlines and don't participate in the inline flow.
//
// Mirrors the outline owner of a LayoutInline, its first fragment, which
// collects the rects of them all; the others have no outline and no outline
// ink (PhysicalBoxFragment::InlineContainerFragmentIfOutlineOwner,
// core/layout/physical_box_fragment.cc:791-803 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :830-842 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consolidateInlineOutlines(root *PaintLayer) {
	if root == nil {
		return
	}
	var walk func(*PaintLayer)
	walk = func(parent *PaintLayer) {
		if parent == nil {
			return
		}

		// Scan FlowChildren for groups of layers sharing the same html.Node
		// with a visible outline on a non-atomic inline's box.
		// nodeOrder preserves insertion (DOM) order for deterministic union iteration.
		nodeOrder := make([]*html.Node, 0)
		byNode := make(map[*html.Node][]*PaintLayer)

		for _, child := range parent.FlowChildren {
			if child == nil || child.Box == nil || child.Box.Node == nil {
				continue
			}
			if child.OutlineStyle == "none" || child.OutlineWidth <= 0 {
				continue
			}
			if !isInlineBoxFragment(child.Box) {
				continue
			}
			n := child.Box.Node
			if _, seen := byNode[n]; !seen {
				nodeOrder = append(nodeOrder, n)
			}
			byNode[n] = append(byNode[n], child)
		}

		// For each node with 2+ outline fragments, collect the boxes and
		// suppress outline on all but the first fragment.
		for _, n := range nodeOrder {
			layers := byNode[n]
			if len(layers) < 2 {
				continue
			}
			first := layers[0]
			first.OutlineFragments = make([]*layout.Box, 0, len(layers))
			for _, l := range layers {
				first.OutlineFragments = append(first.OutlineFragments, l.Box)
			}
			// Suppress outline on all subsequent fragments.
			for _, l := range layers[1:] {
				l.OutlineStyle = "none"
			}
		}

		// Recurse into all children.
		for _, list := range parent.childLists() {
			for _, child := range list {
				walk(child)
			}
		}
	}
	walk(root)
}

func newPaintLayer(box *layout.Box) *PaintLayer {
	layer := &PaintLayer{
		Box:      box,
		Position: css.PositionStatic,
		Visible:  true,
		Opacity:  1.0,
		// The initial font-weight, font-stretch and font-style, for a
		// layer without a style.
		FontSelection: fontselection.NormalRequest,
	}
	s := box.Style
	if s == nil {
		// Unstyled root (rare): no paint properties to compute.
		return layer
	}

	layer.Position = box.Position
	if layer.Position == "" {
		layer.Position = css.PositionStatic
	}
	// z-index applies only to a positioned box or a flex or grid item
	// (StyleAdjuster::AdjustComputedStyle, core/css/resolver/
	// style_adjuster.cc:1264-1271 @ feb46ee808abee961e9321277b70b55697d3f8ad;
	// :1246-1255 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if layer.Position != css.PositionStatic || (box.Parent != nil && isFlexOrGridContainer(box.Parent.Style)) {
		layer.ZIndex = box.ZIndex
	}

	// Overflow clip (or paint containment clip at padding box).
	// Per CSS Overflow Level 3, overflow-x and overflow-y are independent:
	// a box may clip in one axis but not the other.
	//
	// CSS Overflow 3 §3.3: when the BODY is the viewport-defining element
	// (root has overflow:visible, no containment, body is first body that
	// generates a box), the body's `overflow` propagates to the viewport
	// and the body's OWN paint pass uses `overflow: visible` (no body-local
	// clip). Mirrors Blink's `Document::ViewportDefiningElement()` query
	// consumed by `ViewPainter::PaintRootElementGroup` at chromium
	// @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	//
	// Otherwise the box clips along the axes layout decided
	// (LayoutObject::GetOverflowClipAxes, layout_object.h:2058-2061 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): none for a box that does
	// not respect overflow (a non-atomic inline, a fieldset container).
	//
	// The document element never clips its own overflow either: when its
	// overflow is not visible it is the viewport-defining element, whose
	// overflow the viewport applies, and a viewport-defining element does
	// not respect CSS overflow (LayoutBlock::RespectsCSSOverflow,
	// layout_block.cc:166-170; Document::ViewportDefiningElement,
	// document.cc:4147-4180 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
	// otherwise its overflow is visible and it has no containment. The
	// viewport's own clip is the paint target's bounds.
	axes := box.OverflowClipAxes
	if IsViewportDefiningBody(box) || (box.LayoutNode != nil && box.LayoutNode.IsDocumentElement()) {
		axes = layout.NoOverflowClip
	}
	clipX := axes&layout.OverflowClipX != 0
	clipY := axes&layout.OverflowClipY != 0

	// CSS Tables 3 §5.4.1: rowspan cells whose span overlaps a
	// visibility:collapse row must clip content to their border-box,
	// regardless of the computed `overflow` property (the default on
	// <td> is `visible`). Layout sets Box.ClipContentToBorderBox on
	// such cells; here we promote it into a two-axis clip with the
	// border-box as the clip rectangle (not the padding box, per the
	// spec wording "clip the content to the table-cell's border-box").
	forceBorderBoxClip := box.ClipContentToBorderBox
	if forceBorderBoxClip {
		clipX = true
		clipY = true
	}

	// No multicol-container clip special case. Blink's UpdateFromStyle
	// computes HasNonVisibleOverflow purely from (!IsOverflowVisibleAlongBothAxes()
	// || ShouldApplyPaintContainment()) && RespectsCSSOverflow(). There is no
	// multicol-specific branch — the clip is a function of the CSS overflow
	// property, not the formatting context type.

	// Phase 16.e+18 v2 B3: ClipBlockAxisOnly paint branch removed.
	// Blink has no per-column paint clip (box_fragment_painter.cc:
	// 1080-1114 — fragmentainer branch sets up a paint-cache scope but
	// no clip recorder). The Phase 12h F2 partial workaround that set
	// this flag is gone; layout-time floors (16.d.1 per-fragment clamp,
	// 16.d.2/3 TallestUnbreakable carrier) prevent the visual overflow
	// the clip used to mask. See findings.md § "Phase 16.d Blink
	// research" + "v2 Step 0 diagnostic".
	//
	// Phase 20 P20.3: column fragments now carry box.IsColumnBox
	// (forwarded from PhysicalFragment.BoxType == BoxTypeColumn).
	// Per Blink box_fragment_painter.cc::PaintBlockChild, the
	// fragmentainer branch only establishes a display-item-fragment
	// identity scope (paint cache identity across multiple fragments
	// of the same LayoutObject) — no clip is emitted. louis14 has no
	// paint-cache mechanism today, so IsColumnBox is currently
	// consumed only by drawColumnRules (P20.4) for rule extents; no
	// per-column clip is set here, matching Blink.

	if clipX || clipY {
		layer.HasClip = true
		layer.ClipX = clipX
		layer.ClipY = clipY

		// overflow-clip-margin extends the clip only where Blink applies it
		// (LayoutObject::ShouldApplyOverflowClipMargin, core/layout/
		// layout_object.h:588-617 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
		// not a scroll container, a margin with an effect, and overflow:clip
		// on both axes (any non-visible value for a replaced element) or
		// paint containment.
		applyMargin := box.ShouldApplyOverflowClipMargin()
		marginBox := css.OverflowClipMarginPaddingBox
		var marginLength float64
		if applyMargin {
			m, _ := s.GetOverflowClipMargin()
			marginBox, marginLength = m.Box, m.Length
		}

		var padX, padY, clipW, clipH float64
		// visualBoxInset records, per side, the linear shrink from the
		// border-box to the chosen visual-box (always ≥ 0). The clip
		// rect's geometry is `visual_box outset by marginLength on every
		// side`. The corresponding border-radius is computed lazily by
		// overflowClipRadii (coverage-factor corner correction shared
		// with box-shadow spread).
		var visualBoxInset [4]float64 // [Top, Right, Bottom, Left], set when applyMargin
		switch {
		case forceBorderBoxClip:
			// CSS Tables 3 §5.4.1 forces a border-box clip irrespective of
			// the overflow property; no overflow-clip-margin involvement.
			padX = box.X
			padY = box.Y
			clipW = box.Width
			clipH = box.Height
		case applyMargin:
			visualBoxInset = overflowClipMarginVisualBoxInset(box, marginBox)
			// Per-side outward offset from the border-edge to the clip edge
			// (positive = outward, negative = inward).
			edgeTop := -visualBoxInset[0] + marginLength
			edgeRight := -visualBoxInset[1] + marginLength
			edgeBottom := -visualBoxInset[2] + marginLength
			edgeLeft := -visualBoxInset[3] + marginLength
			padX = box.X - edgeLeft
			padY = box.Y - edgeTop
			clipW = box.Width + edgeLeft + edgeRight
			clipH = box.Height + edgeTop + edgeBottom
		default:
			// Overflow clip defaults to the padding box minus the
			// scrollbars that exist. The gutters scrollbar-gutter adds
			// do not occlude the content underneath, so they are not
			// clipped out (ExcludeScrollbars with kExcludeScrollbarGutter
			// in LayoutBox::OverflowClipRect, layout_box.cc:2410-2416 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			sb := box.ComputeScrollbars(layout.ExcludeScrollbarGutter)
			padX = box.X + box.Border.Left + sb.Left
			padY = box.Y + box.Border.Top + sb.Top
			clipW = box.Width - box.Border.Left - box.Border.Right - sb.Left - sb.Right
			clipH = box.Height - box.Border.Top - box.Border.Bottom - sb.Top - sb.Bottom
		}
		if clipW < 0 {
			clipW = 0
		}
		if clipH < 0 {
			clipH = 0
		}

		// For an unclipped axis, extend the clip rect to a very large range
		// so that content is not clipped along that axis.
		const largeExtent = 1e7
		if !clipX {
			padX = -largeExtent / 2
			clipW = largeExtent
		}
		if !clipY {
			padY = -largeExtent / 2
			clipH = largeExtent
		}

		layer.ClipRect = [4]float64{padX, padY, clipW, clipH}
		// Stash the visual-box selection and outward length so
		// overflowClipRadii can rebuild the clip radii from the
		// padding-box radii with one corner-corrected outset, matching
		// Blink's `AdjustRoundedClipForOverflowClipMargin` flow.
		layer.ClipMarginVisualBoxInset = visualBoxInset
		layer.ClipMarginLength = marginLength
		// Any applied overflow-clip-margin — border-box 0 included —
		// takes Blink's AdjustRoundedClipForOverflowClipMargin path
		// (paint_property_tree_builder.cc:2909-2935 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which outsets the
		// inner-border rrect whenever ShouldApplyOverflowClipMargin.
		layer.HasClipMargin = applyMargin
	}

	// CSS clip: rect() — applies to absolutely positioned elements (CSS 2.1 §11.1.2).
	// Values are physical offsets from the element's border-box top-left corner.
	if cr := s.GetClipRect(); cr != nil {
		layer.HasCSSClip = true
		clipRight := cr.Right
		if clipRight < 0 {
			clipRight = box.Width // "auto" sentinel
		}
		clipBottom := cr.Bottom
		if clipBottom < 0 {
			clipBottom = box.Height // "auto" sentinel
		}
		layer.CSSClipRect = [4]float64{
			box.X + cr.Left,
			box.Y + cr.Top,
			clipRight - cr.Left,
			clipBottom - cr.Top,
		}
	}

	// Compositing.
	// A child the line truncator hid keeps its box but paints nothing
	// (LineTruncator::HideChild, inline/line_truncator.cc:450-475 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if !styleIsVisible(s) || box.IsHiddenForPaint {
		layer.Visible = false
	}
	// A hidden frame owner paints none of its frame's document, whose own
	// styles may be visible: ReplacedPainter::ShouldPaint bails for an
	// invisible replaced box before EmbeddedContentPainter paints the child
	// frame (replaced_painter.cc:270-276 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	layer.HiddenFrameDocument = isFrameDocumentRoot(box) && !styleIsVisible(box.Parent.Style)

	layer.Opacity = s.GetOpacity()

	// Replaced element (img): capture src for paint-time image loading.
	// Blink paints the ImageResourceContent the element already fetched;
	// louis14 has no per-element resource and re-fetches by string, so the
	// src is completed here against the owning document's base, as
	// ImageLoader::ImageSourceToKURL does
	// (third_party/blink/renderer/core/loader/image_loader.cc:746 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520). An <img> showing fallback
	// content is a block flow that paints its alt text, never the image (only
	// a LayoutImage paints one, HTMLImageElement::CreateLayoutObject,
	// html_image_element.cc:517-543 @ the same SHA). An image-typed
	// <object>/<embed> and a <video> showing its poster are LayoutImages too
	// (layout.LayoutImageSource).
	// A <canvas> is a LayoutHTMLCanvas, a replaced element fitted like an
	// image (HTMLCanvasPainter::PaintReplaced, core/paint/
	// html_canvas_painter.cc:36-88 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isCanvas := box.Node.IsHTMLCanvasElement()
	if src, isLayoutImage := layout.LayoutImageSource(box.Node); isLayoutImage || isCanvas {
		if isCanvas {
			layer.Canvas = box.Node
		} else if src != "" {
			layer.ImageSrc = urlpkg.CompleteURL(src, s.BaseDir)
		}
		layer.ObjectFit = s.GetObjectFit()
		layer.ObjectPosition = s.ObjectPosition()
		layer.ObjectViewBox = s.ObjectViewBox()
		clipMargin, _ := s.GetOverflowClipMargin()
		layer.ClipsToContentBox = layout.ClipsToContentBox(clipX && clipY, clipMargin)
	}
	// image-orientation applies to every image the element paints: its
	// LayoutImage content and its CSS images (FillLayerInfo / the nine-piece
	// painter read style.ImageOrientation(), box_painter_base.cc:633,
	// nine_piece_image_painter.cc:214-215 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	layer.ImageOrientation = s.ImageOrientation()
	// image-rendering applies to all elements (images and background images).
	if ir, ok := s.Get("image-rendering"); ok {
		layer.ImageRendering = ir
	}

	// Background color.
	// Text runs (box.Text != "") inherit the parent element's style which may
	// include background-color, but CSS backgrounds are painted on element boxes,
	// not on individual text runs within them. Skip background for text runs
	// to avoid painting the inherited background outside the element's area.
	//
	// `background-color: currentcolor` resolves to the element's computed
	// `color` value per CSS Color 4 §4.4. ParseColor doesn't recognize
	// `currentcolor` as a color literal, so we resolve it here against the
	// same Style.GetColor() that other color-property accessors use
	// (e.g. GetColumnRuleColor in pkg/css/style.go). The same accessor handles
	// CSS Color 5 §4 relative-color forms `<func>(from currentColor ...)`
	// where the base color is the element's computed `color` value.
	if box.Text == "" {
		layer.BackgroundColor = s.UsedBackgroundColor()
	}

	// Background clip for background-color (uses bottom layer's clip per CSS spec).
	layer.BackgroundClip = s.GetBackgroundColorClip()

	// Background layers (multi-layer support via FillLayer linked list).
	// Text runs inherit the parent element's style but CSS background-image
	// is painted on element boxes, not on individual text runs within them.
	if box.Text == "" {
		layer.BackgroundLayers = s.GetBackgroundLayers()
	}
	// Fallback for single-layer backgrounds not caught by GetBackgroundLayers:
	// e.g., when background-image is a single gradient not in url() form.
	// Text runs do not paint backgrounds (see above).
	if layer.BackgroundLayers == nil && box.Text == "" {
		if val, ok := s.Get("background-image"); ok && val != "none" && val != "" {
			if css.IsGradient(val) {
				fl := &css.FillLayer{
					Gradient:      val,
					ImageSet:      true,
					Repeat:        s.GetBackgroundRepeat(),
					RepeatSet:     true,
					PositionSet:   true,
					Size:          s.GetBackgroundSize(),
					SizeSet:       true,
					Clip:          s.GetBackgroundClip(),
					ClipSet:       true,
					Origin:        s.GetBackgroundOrigin(),
					OriginSet:     true,
					Attachment:    s.GetBackgroundAttachment(),
					AttachmentSet: true,
				}
				s.MapFillPosition(fl)
				layer.BackgroundLayers = fl
			}
		}
	}

	// Border colors (initial currentcolor).
	currentColor := s.GetColor()
	sides := [4]string{"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"}
	for i, prop := range sides {
		layer.BorderColors[i] = s.VisitedDependentColor(prop)
	}

	// Border styles.
	bs := s.GetBorderStyle()
	layer.BorderStyles = [4]css.BorderStyle{bs.Top, bs.Right, bs.Bottom, bs.Left}

	// Border radius — resolve percentages against box dimensions and constrain.
	layer.BorderRadius = s.GetBorderRadiiResolved(box.Width, box.Height).
		ConstrainRadii(box.Width, box.Height)

	// Border image (9-slice): a url() or a generated (gradient) source,
	// plus the NinePieceImage geometry. Mirrors ComputedStyle::BorderImage
	// (StyleImage + NinePieceImage, core/style/nine_piece_image.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	//
	// Border image and box shadows are box decorations: Blink paints them
	// only for box fragments, in BoxFragmentPainter::
	// PaintBoxDecorationBackgroundWithRectImpl (core/paint/
	// box_fragment_painter.cc:1649 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
	// shadows at :1663/:1712/:1717). Text runs share their element's style
	// but are text fragments, so they paint neither (as with the background
	// and outline guards in this function).
	if biSrc := s.GetBorderImageSource(); box.Text == "" && biSrc != "" && biSrc != "none" {
		if url, ok := css.ParseURLValue(biSrc); ok {
			layer.BorderImageSource = &css.CSSImageValue{Data: css.URLData{Relative: url, Absolute: url}}
		} else if css.IsGradient(biSrc) {
			layer.BorderImageGenerated = biSrc
		}
		if layer.hasBorderImage() {
			layer.BorderImage = s.GetBorderImage()
		}
	}

	// Box shadows (box fragments only; see the border-image note above).
	// Resolve currentcolor to the element's text color.
	if box.Text == "" {
		layer.BoxShadows = s.GetBoxShadow()
		for i := range layer.BoxShadows {
			if layer.BoxShadows[i].UseCurrentColor {
				layer.BoxShadows[i].Color = currentColor
			}
		}
	}

	// Outline — applies to element boxes only, not text runs.
	// Text run boxes inherit the parent element's style (including outline),
	// but CSS outlines are drawn on the element's border-box, not per text run.
	// This mirrors how background-color is suppressed for text runs above.
	if box.Text == "" {
		layer.OutlineStyle = s.GetOutlineStyle()
		if layer.OutlineStyle != "none" {
			layer.OutlineWidth = s.GetOutlineWidth()
			r, g, b, a := s.GetOutlineColor()
			layer.OutlineColor = css.Color{R: r, G: g, B: b, A: a}
			layer.OutlineOffset = s.GetOutlineOffset()
		}
	}

	// Text. The paint layer rasterizes glyphs at the *used* font-size so
	// `font-size-adjust` (CSS Fonts 5 §1.7) reaches the shaper. The 0 →
	// 16 clamp below is **disabled when the used size is genuinely 0**
	// (`font-size-adjust: 0` collapses glyphs); only negative or NaN-shaped
	// values fall back to 16.
	//
	// Current and fill color: TextPainter::TextPaintingStyle,
	// core/paint/text_painter.cc:693-696 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
	layer.CurrentColor = currentColor
	layer.TextColor = s.GetTextFillColor()
	layer.FontSize = s.GetUsedFontSize()
	if layer.FontSize < 0 {
		layer.FontSize = 16
	}
	layer.FontSelection = s.GetFontSelectionRequest()
	layer.FontMono = s.IsMonospaceFamily()
	layer.FontAhem = s.IsAhemFamily()
	synth := s.GetFontSynthesis()
	layer.FontSynthesisWeight = synth.Weight
	layer.FontSynthesisStyle = synth.Style
	layer.FontSynthesisSmallCaps = synth.SmallCaps
	layer.FontLocale = s.Locale()
	if family, ok := s.Get("font-family"); ok {
		layer.FontFamily = family
	}
	layer.LetterSpacing = s.GetLetterSpacing()
	layer.WordSpacing = s.GetWordSpacing()
	layer.TabSize, layer.TabSizeIsLength = s.GetTabSize()
	layer.IsVerticalText = box.IsVerticalText
	if box.IsVerticalText && box.Text != "" {
		layer.textParent = textParentBox(box)
	}
	layer.IsSidewaysLR = box.IsSidewaysLR
	layer.IsSidewaysRL = box.IsSidewaysRL
	layer.IsWritingModeVerticalLR = box.IsWritingModeVerticalLR
	// IsUprightVertical: vertical-rl/vertical-lr writing modes that retain a
	// central baseline (text-orientation != "sideways"). Gates the
	// text-underline-position: left|right handling in the sideways-rotated
	// decoration painter — sideways-* and vertical+sideways must IGNORE those
	// keywords per CSS Text Decor 3 §3.5.
	{
		wm, _ := s.Get("writing-mode")
		to, _ := s.Get("text-orientation")
		layer.IsUprightVertical = (wm == "vertical-rl" || wm == "vertical-lr") && to != "sideways"
	}

	// Text decoration (CSS Text Decor 3 §2 — AppliedTextDecoration vector).
	// The new accumulated vector supersedes the legacy single-enum fields when
	// non-nil; Phase 2's geometry port will eventually retire them entirely.
	//
	// LOU-149 Phase 4: a text fragment that participates in a multi-fragment
	// decorating box carries its own stamped vector on the Box, with per-
	// fragment DecoratingBoxOriginX/Width + IsFirstFragment/IsLastFragment
	// flags. Prefer that when present; otherwise fall back to the cascade
	// vector (LOU-142 single-fragment behavior).
	if box.AppliedTextDecorations != nil {
		layer.AppliedTextDecorations = box.AppliedTextDecorations
	} else {
		layer.AppliedTextDecorations = s.GetAppliedTextDecorations()
	}

	// Legacy single-decoration fields. Kept for the (now-empty) fallback path
	// in drawTextDecoration when the AppliedTextDecorations vector is absent
	// (e.g. anonymous boxes synthesized without a cascade pass).
	layer.TextDecoration = s.GetTextDecoration()
	if decColor, ok := s.GetTextDecorationColor(); ok {
		layer.TextDecorationColor = decColor
	} else {
		layer.TextDecorationColor = layer.TextColor
	}
	// The ellipsis has no text decorations
	// (TextDecorationPainter::UpdateDecorationInfo,
	// paint/text_decoration_painter.cc:48-53 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if box.IsEllipsis {
		layer.AppliedTextDecorations = nil
		layer.TextDecoration = css.TextDecorationNone
	}
	layer.TextDecorationThickness = s.GetTextDecorationThickness()
	layer.TextDecorationStyle = s.GetTextDecorationStyle()
	layer.TextDecorationSkipInk = s.GetTextDecorationSkipInk()
	layer.TextUnderlineOffset = s.GetTextUnderlineOffset()
	// text-underline-position is not yet typed in louis14's css pkg; pull the
	// raw cascaded string so vertical painters can detect explicit `left` /
	// `right` overrides without needing a full typed property.
	if tup, ok := s.Get("text-underline-position"); ok {
		layer.TextUnderlinePosition = tup
	}
	layer.TextScriptIsKanaOrHangul = isKanaOrHangulLocale(layer.FontLocale)
	layer.TextShadows = s.GetTextShadow()
	layer.FontVariantCaps = s.GetFontVariantCaps()

	// The property alone is its own input to the descriptor resolution
	// (Renderer.resolveFontFeatures); FontFeatures carries it last.
	layer.FontFeatureSettings = text.FeatureSettings(s)
	layer.FontFeatures = text.GetFontFeatures(s)

	// CSS Fonts 4 §6.6 font-variant-alternates: keyword + functional notation
	// → OpenType tag table. Functional values (stylistic/styleset/
	// character-variant/swash/ornaments/annotation) carry @font-feature-values
	// names that resolve to a per-family index list at paint time. Mirrors
	// Blink's FontDescription::SetVariantAlternates() in font_description.cc
	// at Chromium SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	// Kept apart from FontFeatures: Blink folds the alternates into the
	// face's ResolvedFeatures ahead of the @font-face descriptor
	// (FontDescription::ResolveFontFeatures, platform/fonts/
	// font_description.cc:549-568 @ 5992657f556bcd9d207a4aca187488462f027cab).
	if alt := s.GetFontVariantAlternates(); alt != "" && alt != "normal" {
		family, _ := s.Get("font-family")
		layer.FontVariantAlternates = fontVariantAlternatesFeatures(alt, family, s.FontFeatureValues)
	}

	// Text emphasis marks.
	isHorizontal := !box.IsVerticalText && !box.IsSidewaysRL && !box.IsSidewaysLR
	// The ellipsis has no emphasis marks (ShouldPaintEmphasisMark,
	// paint/text_fragment_painter.cc:110-112 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if mark := s.GetTextEmphasisMark(isHorizontal); mark != "" && !box.IsEllipsis {
		layer.TextEmphasisMark = mark
		layer.TextEmphasisColor = s.GetTextEmphasisColor()
		layer.TextEmphasisOver = layout.TextEmphasisLineLogicalOver(s, isHorizontal, box.IsSidewaysLR)
	}

	layer.HasFirstLineTextTransform = hasFirstLineTextTransform(box)

	// List markers are real laid-out ::marker boxes (marker-foundation Phases
	// 3-4) — no paint-layer marker setup is needed; the marker box fragment
	// paints itself like any other box.

	// CSS Transforms (individual properties + shorthand).
	// Per CSS Transforms Level 2, the effective transform is:
	//   translate * rotate * scale * transform
	// i.e., individual properties are applied first, then the shorthand.
	//
	// Per CSS Transforms Level 1 §3 "transformable element":
	//   "A transformable element is an element in one of these
	//    categories: all elements whose layout is governed by the CSS
	//    box model except for non-replaced inline boxes, table-column
	//    boxes, and table-column-group boxes, [+ certain SVG elements]."
	// (https://www.w3.org/TR/css-transforms-1/#transformable-element)
	//
	// So transform / translate / rotate / scale all silently no-op on
	// non-replaced inline-level boxes (`display: inline | ruby |
	// ruby-text`) and on table column / column-group boxes. Mirrors
	// Blink's gate in paint_property_tree_builder.cc:1310 (NeedsTransform,
	// :1299-:1319) at SHA 4883d11fef — `if (!object.IsBox()) return false;`
	// short-circuits transform consideration for non-atomic inlines.
	//
	// Text-fragment pseudo-boxes (box.Text != "") share their parent
	// element's *css.Style pointer. Reading the parent's transform here
	// would double-apply it — the parent element's own PaintLayer already
	// consumed the transform. Mirrors Blink's LayoutText which has no
	// TransformPropertyTreeNode. Same suppression pattern as background-color
	// above (line 594: `if box.Text == ""`).
	//
	// IsTransformableBox is true for an inline list item, which is a
	// LayoutInline and so has no transform either; see isInlineListItem.
	// layout.IsLayoutInline does not do here: it is also true for a replaced
	// element or form control with that display, which is a box.
	if layout.IsTransformableBox(s, box.Node) && box.Text == "" && !isInlineListItem(box) {
		// ComputedStyle::ApplyTransform without the origin: the translate,
		// rotate and scale properties, then the transform list, with
		// percentages against the border box.
		// A <foreignObject>'s is an SVG transform, which its painter applies.
		if s.HasTransform() {
			layer.HasTransform = !isSVGForeignObjectBox(box)
			layer.HasTransformPaint = true
		}
	}

	// `will-change: transform` (or any will-change-any-transform-property
	// member) creates a transform paint context per CSS Will Change 1 §3:
	// for descendant fixed-attachment backgrounds it acts like a transform,
	// degrading them to scroll. This mirrors Blink's
	// HasWillChangeAnyTransformProperty() check in
	// background_image_geometry.cc @ 4883d11fef.
	if s.HasWillChangeAnyTransformProperty() {
		layer.HasTransformPaint = true
	}

	// CSS Filters. SVG content elements (descendants of an inline <svg> other
	// than the SVG root itself) carry CSS `filter` only because the SVG
	// presentation attribute `filter="url(#id)"` maps to the CSS property
	// through the cascade. The SVG paint walk (svg_shape_painter.go) is the
	// authoritative consumer: svgShapePainter.paintWithFilter is called
	// from svgShapePainter.paint when the shape has a `filter` style. Letting the
	// generic CSS-layer dispatch ALSO run paintLayerWithFilter would
	// double-paint the filter, and on the CSS path the reference box / region
	// resolves from the layer's HTML border-box (which has degenerate
	// 1-pixel-tall dimensions for an SVG <rect>'s flex/inline-box layout),
	// producing a wrong-sized FEImage source that leaks pixels past the SVG
	// content. Mirrors Blink's split: LayoutSVGShape/LayoutSVGContainer use
	// SVGObjectPainter (which routes filters through SVGFilterPainter); the
	// PaintLayer.Filter dispatch only fires for HTML LayoutBox descendants.
	filters := s.GetFilter()
	if len(filters) > 0 && !isSVGContentBox(box) {
		layer.Filters = filters
		layer.HasFilter = true
	}

	// CSS Backdrop Filters.
	//
	// backdrop-filter on the document element (<html>) is a no-op: the root
	// element forms the implicit backdrop root and there is no backdrop
	// content behind it to filter (CSS Filter Effects 2 §3 — the root's
	// backdrop is the canvas itself, which the filter does not apply to).
	// Mirrors Blink, which excludes the LayoutView/document element from
	// backdrop-filter painting (ComputedStyle::IsBackdropRoot handles the
	// root separately) @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	bdFilters := s.GetBackdropFilter()
	if len(bdFilters) > 0 && !(box.Node != nil && box.Node.TagName == "html") {
		layer.BackdropFilters = bdFilters
		layer.HasBackdropFilter = true
	}

	// CSS clip-path.
	layer.ClipPath = s.GetClipPath()

	// CSS mask-image.
	if s.HasMask() && !hasSVGMask(box) {
		layer.MaskImage = s.GetMaskImage()
		layer.HasMaskImage = true
	}

	// CSS mix-blend-mode.
	layer.BlendMode = s.GetMixBlendMode()

	// CSS Filter Effects 2 §3.5: Backdrop Root predicate. The flag is
	// consumed by paintLayer in combination with HasBackdropFilterDescendant
	// (set in the subtree walk) to decide whether to route this layer
	// through paintLayerIsolated so a descendant's backdrop-filter samples
	// the isolated buffer instead of the underlying canvas.
	if s.IsBackdropRoot() {
		layer.IsBackdropRoot = true
	}

	// Column rules for multicol containers: layout decides which boxes are
	// (IsMulticolContainer) — not column boxes, not text runs carrying
	// their parent's column style, not an <img> fallback, not a fieldset
	// whose columns its content box takes.
	if box.IsMulticolContainer {
		layer.IsMulticol = true
		layer.ColumnRuleWidth = css.ClampLineWidth(s.GetColumnRuleWidth())
		layer.ColumnRuleStyle = s.GetColumnRuleStyle()
		layer.ColumnRuleColor = s.GetColumnRuleColor()
		// GapGeometry: forwarded from layout when column rules are active.
		if box.GapGeometry != nil {
			layer.GapGeometry = box.GapGeometry
		}
	}

	// empty-cells: hide — suppress background/border for empty table cells
	// in the separate border model (CSS 2.1 §17.6.1.1).
	if s.GetDisplay() == css.DisplayTableCell &&
		s.GetEmptyCells() == "hide" &&
		s.GetBorderCollapse() == css.BorderCollapseSeparate &&
		len(box.Children) == 0 &&
		box.Node != nil && isCellNodeEmpty(box.Node) {
		layer.EmptyCellHide = true
	}

	// border-collapse: collapse — the table and its cells paint no border of
	// their own; table layout marks their fragments.
	layer.HasCollapsedBorders = box.HasCollapsedBorders

	return layer
}

// isCellNodeEmpty returns true if a table cell's DOM node has no visible content.
// Per CSS 2.1 §17.6.1.1: whitespace-only text is not "visible content",
// but &nbsp; (U+00A0) IS content, and any child element means not empty.
func isCellNodeEmpty(node *html.Node) bool {
	for _, child := range node.Children {
		if child.Type == html.TextNode {
			if strings.TrimSpace(child.Text) != "" {
				return false
			}
		} else if child.Type == html.ElementNode {
			return false
		}
	}
	return true
}

// The list-item ordinal is now resolved at layout-tree-build time
// (layout_tree_builder.go listItemOrdinal),
// feeding the real ::marker box's text — the paint-time computeListItemIndex
// DOM-sibling hack has been retired (marker-foundation Phase 4).

// domOrderedChildren returns the children of box in DOM tree order.
//
// In-flow children (block, inline, anonymous) are already laid out in DOM
// order and appear in box.Children in that order. Out-of-flow (abs-pos/fixed)
// children are appended at the end of box.Children by OutOfFlowLayoutPart,
// regardless of their DOM position. This function re-inserts out-of-flow
// children at their correct DOM position while keeping in-flow children
// (including anonymous boxes) in their original order.
func domOrderedChildren(box *layout.Box) []*layout.Box {
	// Flex containers: children are already in order-modified document order
	// from flex layout. CSS Flexbox §4.3 says flex items paint in this order,
	// NOT in DOM order. Skip the DOM reordering.
	if box.Style != nil {
		d := box.Style.GetDisplay()
		if d == css.DisplayFlex || d == css.DisplayInlineFlex {
			return box.Children
		}
	}

	lin := box.LayoutNode
	if lin == nil {
		return box.Children
	}

	// Identify out-of-flow (abs-pos/fixed) children. These are appended at
	// the end of box.Children by OutOfFlowLayoutPart out of DOM order.
	oofSet := make(map[*layout.Box]bool)
	for _, child := range box.Children {
		if child.Position == css.PositionAbsolute || child.Position == css.PositionFixed {
			oofSet[child] = true
		}
	}

	if len(oofSet) == 0 {
		// No out-of-flow children — in-flow order is already correct.
		return box.Children
	}

	// Build LIN → Box map for out-of-flow children only.
	byLIN := make(map[*layout.LayoutInputNode]*layout.Box, len(oofSet))
	for _, child := range box.Children {
		if oofSet[child] && child.LayoutNode != nil {
			byLIN[child.LayoutNode] = child
		}
	}

	// Collect in-flow children in their original (already DOM-correct) order.
	inFlow := make([]*layout.Box, 0, len(box.Children)-len(oofSet))
	for _, child := range box.Children {
		if !oofSet[child] {
			inFlow = append(inFlow, child)
		}
	}

	// Walk lin.Children() (DOM order) to interleave out-of-flow boxes at their
	// correct positions. Each non-OOF LIN child corresponds to one in-flow box
	// (block, anonymous block, or continuation). OOF LIN children are inserted
	// at their DOM position without consuming an in-flow slot.
	result := make([]*layout.Box, 0, len(box.Children))
	inserted := make(map[*layout.Box]bool)
	inFlowIdx := 0
	for _, linChild := range lin.Children() {
		if cb, ok := byLIN[linChild]; ok {
			// Out-of-flow child: insert at this DOM position.
			result = append(result, cb)
			inserted[cb] = true
		} else if linChild.IsText() {
			// Text node: block layout never emits a box child for text nodes
			// (they are handled by inline layout inside anonymous blocks).
			// Skip without consuming an inFlow slot.
			continue
		} else {
			// In-flow (or anonymous) child: emit next in-flow box in order.
			if inFlowIdx < len(inFlow) {
				result = append(result, inFlow[inFlowIdx])
				inFlowIdx++
			}
		}
	}
	// Emit any remaining in-flow boxes (e.g. line boxes with no LIN).
	for ; inFlowIdx < len(inFlow); inFlowIdx++ {
		result = append(result, inFlow[inFlowIdx])
	}
	// Insert OOF children that propagated up from descendants (not direct
	// layout input children of this box) at their correct DOM position.
	// These weren't found during the DOM walk above because their
	// LayoutInputNode lives deeper in the tree. We use DOMIndex to find
	// the ancestor that IS a direct child of this box, then insert the
	// OOF child just before that ancestor so it's processed in correct
	// DOM tree order relative to positioned descendants encountered
	// during subtree recursion (CSS 2.1 Appendix E).
	for _, child := range box.Children {
		if oofSet[child] && !inserted[child] {
			pos := len(result)
			// Find the DOMIndex of the direct child (of this box's LIN)
			// that is an ancestor of this OOF child. The OOF child should
			// be painted within that ancestor's subtree.
			if child.LayoutNode != nil && lin != nil {
				ancestorIdx := findAncestorDOMIndex(child.LayoutNode, lin)
				if ancestorIdx >= 0 {
					// Insert just before the ancestor in the result, so the
					// OOF child is processed before the ancestor's subtree.
					for k := 0; k < len(result); k++ {
						if result[k].DOMIndex == ancestorIdx {
							pos = k
							break
						}
					}
				}
			}
			result = append(result, nil)
			copy(result[pos+1:], result[pos:])
			result[pos] = child
		}
	}
	return result
}

// findAncestorDOMIndex walks up the layout input tree from lin to find the
// LayoutInputNode that is a direct child of parentLIN, returning its DOMIndex.
// Returns -1 if not found. That tree is built from the flat tree without the
// display: contents elements, so a slotted node is under the box around its
// slot (LayoutTreeBuilderTraversal::LayoutParent, core/dom/
// layout_tree_builder_traversal.cc:69-79 @ a9f50e52).
func findAncestorDOMIndex(lin, parentLIN *layout.LayoutInputNode) int {
	for ; lin != nil; lin = lin.Parent() {
		if lin.Parent() == parentLIN {
			return lin.DOMIndex
		}
	}
	return -1
}

// isFlexContainer returns true if box is a flex or inline-flex container.
func isFlexContainer(box *layout.Box) bool {
	if box.Style == nil {
		return false
	}
	d := box.Style.GetDisplay()
	return d == css.DisplayFlex || d == css.DisplayInlineFlex
}

// isFlexOrGridContainer reports whether style's children are flex or grid
// items: the displays of pkg/layout's
// Box.layoutParentStyleForcesZIndexToCreateStackingContext.
func isFlexOrGridContainer(style *css.Style) bool {
	if style == nil {
		return false
	}
	switch style.GetDisplay() {
	case css.DisplayFlex, css.DisplayInlineFlex, css.DisplayGrid, css.DisplayInlineGrid:
		return true
	}
	return false
}

// paintOrderChildren returns the children of box in the order they should
// be painted. For flex containers, box.Children is already in order-modified
// document order (sorted by the CSS order property during flex layout).
// For other boxes, DOM tree order is used.
func paintOrderChildren(box *layout.Box) []*layout.Box {
	if isFlexContainer(box) {
		// Flex layout produces children in order-modified document order
		// (sorted by CSS order property, ties broken by DOM order).
		// Use this order directly — do NOT re-sort to DOM order.
		return box.Children
	}
	return moveOutsideMarkerToFront(domOrderedChildren(box))
}

// moveOutsideMarkerToFront reorders a list item's children so an OUTSIDE
// ::marker box paints FIRST (under the item's content). CSS Lists: an outside
// marker is generated content at the start of the list item — like ::before, it
// paints before (under) the principal content. louis14's layout appends the
// marker fragment LAST (UnpositionedListMarker.AddToBox adds it after the
// content's line boxes), so in raw child order it would paint OVER the content.
// That is invisible for an ordinary text bullet sitting in the gutter, but a
// wide image marker (list-style-image / ::marker content:url()) overflows into
// the content box and abuts the text; painted last it occludes the glyph's
// antialiased edge where they meet (LOU-337 / css-pseudo marker-content-012:
// the "item" glyph against the 32px green marker). The reference models the
// same marker as an inline-block ::before, which paints before the text — this
// reordering reproduces that. Returns the slice unchanged when there is no
// outside marker child (the common case) or it is already first.
func moveOutsideMarkerToFront(children []*layout.Box) []*layout.Box {
	markerIdx := -1
	for i, c := range children {
		if c.LayoutNode != nil && c.LayoutNode.IsMarkerNode() && c.LayoutNode.MarkerIsOutside {
			markerIdx = i
			break
		}
	}
	if markerIdx <= 0 {
		return children
	}
	reordered := make([]*layout.Box, 0, len(children))
	reordered = append(reordered, children[markerIdx])
	reordered = append(reordered, children[:markerIdx]...)
	reordered = append(reordered, children[markerIdx+1:]...)
	return reordered
}

// buildPaintSubtree walks the Box tree, creating PaintLayers and assigning
// them to the correct parent/stacking-context lists.
//
// parentLayer:        the PaintLayer that owns FlowChildren at this level.
// currentSC:          the nearest ancestor stacking context's PaintLayer.
// currentBackdropRoot: the nearest ancestor PaintLayer with IsBackdropRoot set.
//
//	Per CSS Filter Effects 2 §3.5, this is the boundary of
//	the backdrop sampled by any backdrop-filter descendant
//	within the subtree. Set by HasBackdropFilterDescendant
//	when a descendant with backdrop-filter is encountered.
//
// ensureInlinePaintGroup returns the self-painting PaintLayer of a
// non-atomic inline (see layout.IsInlinePaintGroup), creating it on first
// sighting. The layer's Box is synthesized (the inline's style and node, no
// geometry): geometry lives on the member fragments routed into
// FlowChildren/FloatChildren, and the reference boxes come from the inline's
// box fragments (inlineBoxFragments). The layer applies the inline's effects
// once around all of them. Keyed by the OpenTag InlineItem, not the style
// pointer — inline layout clones styles (e.g. the position reset on
// background fragments), but every fragment of one inline references the
// same item. The group's box hangs off container, the box whose walk met the
// first member, so the group paints under the clips of the inline's
// containing block (an inline box itself never clips overflow).
//
// A LayoutInline's layer joins the z-order list of the stacking context that
// collects it — the enclosing group's when that one is a stacking context —
// by its z-index (addToZOrderList), and sorts there by the inline's DOM
// index. A synthetic ::first-line group has no layer in Blink, where
// ::first-line is only a style of its block's first line
// (LayoutObject::FirstLineStyleWithoutFallback, core/layout/layout_object.cc:
// 4856-4880 @ feb46ee808abee961e9321277b70b55697d3f8ad; :4320-4345 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it paints with the content of
// the layer it is in, that of the inline it is nested in or else parentLayer,
// and the layers in it join the z-order lists they would without it.
func ensureInlinePaintGroup(item *layout.InlineItem, container *layout.Box, parentLayer, currentSC, currentBackdropRoot *PaintLayer, groups *inlinePaintGroups) *PaintLayer {
	if g, ok := groups.layers[item]; ok {
		return g
	}
	s := item.Style
	// z-index applies only to a positioned inline: a non-atomic inline is
	// never a flex or grid item (Blink's AllowsZIndex, style_adjuster.cc:
	// 1245-1254 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	box := &layout.Box{
		Node: item.Node, Style: s, Parent: container,
		Position: s.GetPosition(), DOMIndex: item.DOMIndex,
		// The box is the inline's own: compositing reasons that need a paint
		// layer (will-change) see it as one (Box.IsOwnPaintGroupFragment).
		PaintGroup: item,
	}
	if box.Position != css.PositionStatic && s.HasExplicitZIndex() {
		box.ZIndex = s.GetZIndex()
	}
	g := newPaintLayer(box)
	g.inlinePaintGroup = item
	groups.layers[item] = g
	sc, backdropRoot := currentSC, currentBackdropRoot
	if enclosing := groups.enclosing(item, container); enclosing != nil {
		outer := ensureInlinePaintGroup(enclosing, container, parentLayer, currentSC, currentBackdropRoot, groups)
		parentLayer, sc, backdropRoot = outer, outer.inlineMembersSC, outer.inlineMembersBackdropRoot
	}
	if g.isLayoutInline() {
		sc.addToZOrderList(g)
		backdropRoot = noteCompositingDescendants(g, sc, backdropRoot)
		if g.Box.CreatesStackingContext() {
			sc = g
		}
	} else {
		// The group is there for the opacity alone: no other effect applies
		// to ::first-line.
		g.clearGroupEffects()
		g.Opacity = s.GetOpacity()
		parentLayer.FlowChildren = append(parentLayer.FlowChildren, g)
	}
	g.inlineMembersSC, g.inlineMembersBackdropRoot = sc, backdropRoot
	return g
}

// addToZOrderList files a stacking-context or positioned child into the
// z-order list its z-index selects. One with z-index auto or 0 paints at step
// 6 in tree order.
func (sc *PaintLayer) addToZOrderList(child *PaintLayer) {
	switch {
	case child.ZIndex < 0:
		sc.NegativeZ = append(sc.NegativeZ, child)
	case child.ZIndex > 0:
		sc.PositiveZ = append(sc.PositiveZ, child)
	default:
		sc.AutoZero = append(sc.AutoZero, child)
	}
}

// addInlineBoxFragment records one of the inline's own box fragments.
func (g *PaintLayer) addInlineBoxFragment(frag *layout.Box) {
	g.inlineBoxFragments = append(g.inlineBoxFragments, frag)
}

// fragmentRect is a box's border box as an enclosing PhysicalRect.
func fragmentRect(b *layout.Box) geometry.PhysicalRect {
	return geometry.PhysicalRectEnclosingRect(boxRectF(b))
}

// isInlineFragment reports whether box is a box fragment or text of a
// non-atomic inline. It paints as content of the layer it is in, whatever its
// style, which on a first line has the properties of ::first-line too.
func isInlineFragment(box *layout.Box) bool {
	return box.LayoutNode == nil && layout.IsLayoutInline(box.Style, box.Node)
}

// isInlineFragment reports whether the layer is that of a fragment of an
// inline. The layer of an inline that has one is that of its paint group.
func (layer *PaintLayer) isInlineFragment() bool {
	return layer.inlinePaintGroup == nil && isInlineFragment(layer.Box)
}

// needsGroupingLayer reports whether an inline with style s has a paint layer
// whatever its position: the CreatesGroup and animation terms of
// LayoutInline::LayerTypeRequired (core/layout/layout_inline.cc:847-854 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :760-767 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func needsGroupingLayer(s *css.Style) bool {
	return s.HasGroupingProperty(s.HasBoxReflect()) || s.ShouldCompositeForCurrentAnimations()
}

// isInlineListItem reports whether box is a box fragment of an inline list
// item (LayoutInlineListItem, a LayoutInline: core/layout/list/
// layout_inline_list_item.h:14 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// layout.IsTransformableBox is true for every list item, which makes
// layout.IsInlinePaintGroup false, so inline layout makes no paint group of
// one; inlinePaintGroups does. With IsTransformableBox false for a
// LayoutInlineListItem, one has a group like any other inline, and this
// function, needsGroupingLayer, inlineBoxNode and all of inlinePaintGroups but
// layers and the ::first-line part of groupOf can go. addBlockInInline is then
// to cover every inline with a layer, and maskBox needs no case for list items.
func isInlineListItem(box *layout.Box) bool {
	return box.LayoutNode == nil && !box.IsLineBox && box.Text == "" && box.Node != nil && box.Style.IsInlineBoxListItem()
}

// inlinePaintGroups are the inline paint groups of a paint tree being built.
type inlinePaintGroups struct {
	layers map[*layout.InlineItem]*PaintLayer
	// listItems are the groups of the inline list items met so far, which
	// layout does not make; see isInlineListItem.
	listItems map[*html.Node]*layout.InlineItem
	// rubyTexts are the ruby-text boxes in listItems.
	rubyTexts map[*html.Node]bool
}

// groupOf returns the paint group box is a member of, nil if there is none.
// firstLine is the firstLineGroup of the line box that box is a child of. Every
// child of the line is in that group, with two exceptions: the box fragments of
// an inline with a layer, which are in that layer only, and anything in an
// inline with an opacity, as in layout's flPaintGroup.
func (g *inlinePaintGroups) groupOf(box *layout.Box, firstLine *firstLinePaintGroup) *layout.InlineItem {
	if isInlineListItem(box) && g.listItems[box.Node] == nil && needsGroupingLayer(box.Style) {
		g.addListItem(box)
	}
	group := box.PaintGroup
	if firstLine == nil && len(g.listItems) == 0 {
		return group
	}
	n := box.Node
	if isAnonymousBoxInInline(box) {
		n = anonymousBoxParent(box)
	} else if group != nil && group.Node != nil && group.Node.Parent == n {
		// The letter of ::first-letter: its Node is the element it is in.
		n = group.Node
	}
	if firstLine != nil && group == firstLine.item {
		group = firstLine.inlineAround(n)
	}
	if inner := g.innermost(n, group, box.Parent); inner != group && !g.isInRubyText(box, n, inner.Node) {
		group = inner
	}
	if firstLine == nil || group != nil && box.Text == "" && box.Node == group.Node {
		return group
	}
	// Not from group: that of a ruby annotation is not the inline's around it.
	for around := g.innermost(n, firstLine.inlineAround(n), box.Parent); around != nil; around = g.enclosing(around, box.Parent) {
		if around.Style.GetOpacity() < 1 {
			return group
		}
	}
	return firstLine.in(group)
}

// isInRubyText reports whether box, a fragment of the node n in the inline list
// item, is in a ruby-text box in the item and is text, a box fragment of an
// inline, or an atomic inline or float that is neither positioned nor a stacking
// context. Such a fragment is in no layer around the ruby-text box:
// LayoutObject::PaintingLayer goes from there to the containing block, not to
// the parent (core/layout/layout_object.cc:1340-1344 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1218-1222 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Unlike in Blink, the layers inside
// such a box are not in the item's layer either.
func (g *inlinePaintGroups) isInRubyText(box *layout.Box, n, item *html.Node) bool {
	for ; n != nil && n != item; n = html.LayoutTreeBuilderTraversalParent(n) {
		if g.rubyTexts[n] {
			isPositioned := box.Position != css.PositionStatic && box.Position != ""
			return box.LayoutNode == nil || !isPositioned && !box.CreatesStackingContext()
		}
	}
	return false
}

// hasFirstLineTextTransform reports whether the text box has a
// text-transform from ::first-line that is not the one layout transformed
// its text with. The box of a text on a first line has the style merged
// with ::first-line's (layout's applyFirstLineStyles).
//
// STOPGAP, which LOU-1403 removes. Blink transforms the text of the first
// line with the first-line style before layout, in a second InlineItemsData
// (InlineNode::ShapeTextForFirstLineIfNeeded, core/layout/inline/
// inline_node.cc:1787-1855 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1799
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Here layout transforms a text
// once, with its own style, and paint transforms the fragment again with the
// first-line style (drawTextSegment), as it did before LOU-1289. What that
// gets wrong:
//   - the fragment is measured and the line broken with the text's own
//     transform, not the first line's;
//   - a transform that changes the length of the text paints a text whose
//     offsets are not those the selection and the caret map to;
//   - the text's own transform is not undone, so ::first-line's none, or
//     another keyword, leaves an element's uppercase in place;
//   - capitalize takes the start of each fragment for the start of a word;
//   - a transform ::first-line declares that is also the one the block
//     inherits is not told from the inherited one, so a descendant with
//     another transform of its own keeps it on the first line (div
//     {uppercase}, div::first-line {uppercase} and a <p> of none inside
//     paint the <p>'s text as it is, where Blink paints it uppercase).
func hasFirstLineTextTransform(box *layout.Box) bool {
	if box.Text == "" || box.TextNode == nil {
		return false
	}
	transform := box.Style.GetTextTransform()
	if transform == css.TextTransformNone {
		return false
	}
	// The block of the line, through the boxes that have no node: an
	// anonymous block, a fragmentainer.
	block := containingLineBox(box)
	for block != nil && block.LayoutNode == nil {
		block = block.Parent
	}
	if block == nil {
		return false
	}
	firstLine := block.LayoutNode.FirstLineStyle
	if firstLine == nil || firstLine.GetTextTransform() != transform {
		return false
	}
	// The style of ::first-line inherits from its element, the outermost
	// block that has it (the blocks that begin with its first line have the
	// same one): a text-transform that is the element's is not one that
	// ::first-line gives the line.
	element := block
	for b := block.Parent; b != nil && (b.LayoutNode == nil || b.LayoutNode.FirstLineStyle == firstLine); b = b.Parent {
		if b.LayoutNode != nil {
			element = b
		}
	}
	if element.Style.GetTextTransform() == transform {
		return false
	}
	own, ok := block.LayoutNode.TextTransformOfText(box.TextNode)
	return ok && own != transform
}

// firstLinePaintGroup is the synthetic paint group of a line with an opacity on
// ::first-line. Layout puts text and atomic inlines straight in item, whatever
// inlines they are in. Here the members in an inline with a layer make a group
// of their own in that layer, which they paint in (LayoutObject::PaintingLayer,
// core/layout/layout_object.cc:1333 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :1211 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Once flPaintGroup in layout's createLineBoxEx nests the groups and gets every
// member, or there is no such group, this type and firstLineGroup can go.
type firstLinePaintGroup struct {
	item *layout.InlineItem
	// inlines are the paint groups of the inlines on the line, by node.
	inlines map[*html.Node]*layout.InlineItem
	// parts are the parts of the group by the paint group they are in: item for
	// nil, else one nested in one of inlines or in an inline list item's group.
	parts map[*layout.InlineItem]*layout.InlineItem
}

// firstLineGroup returns the synthetic ::first-line paint group of box, nil if
// box is no line box or has none.
func firstLineGroup(box *layout.Box) *firstLinePaintGroup {
	if !box.IsLineBox {
		return nil
	}
	i := slices.IndexFunc(box.Children, func(c *layout.Box) bool {
		return c.PaintGroup != nil && c.PaintGroup.Node == nil
	})
	if i < 0 {
		return nil
	}
	item := box.Children[i].PaintGroup
	f := &firstLinePaintGroup{
		item:    item,
		inlines: map[*html.Node]*layout.InlineItem{},
		parts:   map[*layout.InlineItem]*layout.InlineItem{nil: item},
	}
	for _, c := range box.Children {
		for g := c.PaintGroup; g != nil && g.Node != nil && f.inlines[g.Node] == nil; g = g.EnclosingPaintGroup {
			f.inlines[g.Node] = g
		}
	}
	return f
}

// inlineAround returns the paint group of the innermost inline on the line that
// has one and is n or around it, nil if there is none.
func (f *firstLinePaintGroup) inlineAround(n *html.Node) *layout.InlineItem {
	if len(f.inlines) == 0 {
		return nil
	}
	for ; n != nil; n = html.LayoutTreeBuilderTraversalParent(n) {
		if group := f.inlines[n]; group != nil {
			return group
		}
	}
	return nil
}

// in returns the part of the group that is in the paint group inline.
func (f *firstLinePaintGroup) in(inline *layout.InlineItem) *layout.InlineItem {
	if f.parts[inline] == nil {
		f.parts[inline] = &layout.InlineItem{Style: f.item.Style, EnclosingPaintGroup: inline}
	}
	return f.parts[inline]
}

// isAnonymousBoxInInline reports whether box is an anonymous box that is
// itself content of an inline: that of blocks in it, or an inline-level one,
// such as the table around a table cell.
func isAnonymousBoxInInline(box *layout.Box) bool {
	return box.IsBlockInInline || box.Node == nil && box.Text == "" && box.Parent != nil && box.Parent.IsLineBox
}

// anonymousBoxParent returns the DOM node an anonymous box is in, nil if it is
// not known. The box may not have its layout node, but its content does.
func anonymousBoxParent(box *layout.Box) *html.Node {
	for box.LayoutNode == nil {
		if len(box.Children) == 0 {
			return nil
		}
		box = box.Children[0]
	}
	return nearestDOMNode(box.LayoutNode.Parent())
}

// addBlockInInline records box, the one of blocks in item's inline, for every
// inline list item around it: the item's box fragment on their line, which
// layout does not make, is as large (InlineLayoutStateStack::OnBlockInInline,
// core/layout/inline/inline_box_state.cc:472-489 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :481-498 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (g *inlinePaintGroups) addBlockInInline(item *layout.InlineItem, box *layout.Box) {
	for ; item != nil; item = g.enclosing(item, box.Parent) {
		if item == g.listItems[item.Node] {
			g.layers[item].addLineRect(fragmentRect(box))
		}
	}
}

// addListItem makes the paint group of the inline list item that box is the
// first box fragment of, if the item needs one: box may only have the opacity
// of ::first-line.
func (g *inlinePaintGroups) addListItem(box *layout.Box) {
	block := containingLayoutNode(box)
	if block == nil {
		return
	}
	n := inlineBoxNode(block, box.Node)
	if n == nil || !needsGroupingLayer(n.Style()) {
		return
	}
	g.listItems[box.Node] = &layout.InlineItem{
		Type: layout.InlineItemOpenTag, Node: box.Node, Style: n.Style(), DOMIndex: n.DOMIndex,
		EnclosingPaintGroup: box.PaintGroup,
	}
	g.addRubyTexts(n)
}

// addRubyTexts records the ruby-text boxes below n.
func (g *inlinePaintGroups) addRubyTexts(n *layout.LayoutInputNode) {
	for _, child := range n.Children() {
		if style := child.Style(); style != nil && style.IsInlineRubyText() {
			g.rubyTexts[child.DOMNode] = true
		}
		g.addRubyTexts(child)
	}
}

// enclosing returns the paint group around item, an inline in container.
func (g *inlinePaintGroups) enclosing(item *layout.InlineItem, container *layout.Box) *layout.InlineItem {
	if item.Node == nil || len(g.listItems) == 0 {
		return item.EnclosingPaintGroup
	}
	return g.innermost(html.LayoutTreeBuilderTraversalParent(item.Node), item.EnclosingPaintGroup, container)
}

// innermost returns the paint group of n, a node in container's inline
// formatting context: group, which layout found, or that of an inline list
// item inside group.
func (g *inlinePaintGroups) innermost(n *html.Node, group *layout.InlineItem, container *layout.Box) *layout.InlineItem {
	for container != nil && container.LayoutNode == nil {
		if isAnonymousBoxInInline(container) {
			// That box is in the inline's layer, and n with it.
			return group
		}
		container = container.Parent
	}
	var stop *html.Node
	if container != nil {
		stop = nearestDOMNode(container.LayoutNode)
	}
	for ; n != nil && n != stop; n = html.LayoutTreeBuilderTraversalParent(n) {
		if group != nil && n == group.Node {
			return group
		}
		if item := g.listItems[n]; item != nil {
			return item
		}
	}
	return group
}

// paintsAsLayer reports whether the flow child c paints through paintLayer,
// not in the phases of the layer it is in.
func paintsAsLayer(c *PaintLayer) bool {
	return isSelfPaintingFlowChild(c) && !c.isInlineFragment()
}

// hasStackingContextLayer reports whether box is a stacking context of the
// paint tree: only one with a layer collects layers
// (PaintLayer::AncestorStackingContext, core/paint/paint_layer.cc:663-670 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :651-658 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasStackingContextLayer(box *layout.Box) bool {
	return !isInlineFragment(box) && createsStackingContext(box)
}

// createsStackingContext reports whether box's element is a stacking context.
// A <foreignObject> and a box in the top layer always are one
// (StyleAdjuster::AdjustComputedStyle, core/css/resolver/
// style_adjuster.cc:1239-1271 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func createsStackingContext(box *layout.Box) bool {
	return isSVGForeignObjectBox(box) || isInTopLayer(box) || box.CreatesStackingContext()
}

// isLayoutInline reports whether the layer is a non-atomic inline's
// self-painting layer; Blink reaches the equivalent through
// DynamicTo<LayoutInline>(GetLayoutObject()). A synthetic ::first-line paint
// group is a paint group but no LayoutInline.
func (layer *PaintLayer) isLayoutInline() bool {
	return layer.inlinePaintGroup != nil && layer.inlinePaintGroup.Node != nil
}

// clipPathReferenceBox returns the clip-path reference box: the border box,
// or an inline's first box fragment (ClipPathClipper's BorderBoxRect,
// clip_path_clipper.cc:97-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// empty when it has none).
func (layer *PaintLayer) clipPathReferenceBox() geometry.RectF {
	if !layer.isLayoutInline() {
		return geometry.NewRectF(layer.Box.X, layer.Box.Y, layer.Box.Width, layer.Box.Height)
	}
	if len(layer.inlineBoxFragments) == 0 {
		return geometry.RectF{}
	}
	return fragmentRect(layer.inlineBoxFragments[0]).ToRectF()
}

// linesOrBorderBox returns the layer's box, or for a LayoutInline's layer a
// copy whose border box is the inline's PhysicalLinesBoundingBox. That is the
// rect Blink uses for an inline wherever it would use a box's border box:
// PaintLayer::BackdropFilterReferenceBox (paint_layer.cc:2065-2070) and
// ComputeFilterViewport (:164-168), both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. For a mask, see maskBox.
func (layer *PaintLayer) linesOrBorderBox() *layout.Box {
	if layer.linesBox != nil {
		return layer.linesBox
	}
	return layer.Box
}

// addLineRect adds the rect of an inline's fragment on a line to both of its
// layer's lines bounding boxes.
func (layer *PaintLayer) addLineRect(rect geometry.PhysicalRect) {
	layer.linesBoundingBox = layer.linesBoundingBox.UniteIfNonZero(rect)
	layer.paintedLinesBoundingBox = layer.paintedLinesBoundingBox.Unite(rect)
}

// maskBox returns the box the layer's mask is painted over: linesOrBorderBox
// (CSSMaskPainter::MaskBoundingBox, css_mask_painter.cc:80-92 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), but of an inline list item only
// its paintedLinesBoundingBox. Blink paints an inline's mask per box fragment
// (InlineBoxFragmentPainter::PaintMask, core/paint/
// inline_box_fragment_painter.cc:96-151 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :96-150 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so none for an empty one; here it
// is painted once, over all of them. Any other inline lacks the fragments
// around the blocks in it (see addBlockInInline), so its empty fragments may be
// all that makes the box reach over the blocks. The box carries the inline's
// border and padding, so the insets of mask-clip are the inline's.
func (layer *PaintLayer) maskBox() *layout.Box {
	if !layer.isLayoutInline() || !layer.Box.Style.IsInlineBoxListItem() {
		return layer.linesOrBorderBox()
	}
	box := *layer.linesBox
	setBorderBox(&box, layer.paintedLinesBoundingBox)
	return &box
}

// setBorderBox makes rect the border box of box.
func setBorderBox(box *layout.Box, rect geometry.PhysicalRect) {
	r := rect.ToRectF()
	box.X, box.Y, box.Width, box.Height = r.X(), r.Y(), r.Width(), r.Height()
}

// finalizeInlineLayer adds a LayoutInline layer's box fragments to its lines
// bounding boxes, then resolves its border radii against linesBoundingBox, the
// rect its contoured backdrop-filter bounds are built from
// (PaintLayer::BackdropFilterBounds, paint_layer.cc:2072-2078 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). newPaintLayer resolved them
// against the synthesized box, which has no size.
func (layer *PaintLayer) finalizeInlineLayer() {
	if !layer.isLayoutInline() {
		return
	}
	// The paint-tree walk does not visit the fragments in line order (a
	// block-in-inline splits them across containers): order them by block
	// offset, the order Blink's InlineCursor yields them in.
	wdm := layout.NewWritingDirectionMode(layer.Box.Style)
	blockOffset := func(b *layout.Box) float64 {
		switch {
		case wdm.IsHorizontal():
			return b.Y
		case wdm.IsFlippedBlocks():
			return -(b.X + b.Width)
		}
		return b.X
	}
	sort.SliceStable(layer.inlineBoxFragments, func(i, j int) bool {
		return blockOffset(layer.inlineBoxFragments[i]) < blockOffset(layer.inlineBoxFragments[j])
	})
	lines := *layer.Box
	for _, f := range layer.inlineBoxFragments {
		layer.addLineRect(fragmentRect(f))
		// A fragment drops the inline-start or -end edges it does not
		// carry on its line; together the fragments carry all four.
		lines.Border = maxBoxEdges(lines.Border, f.Border)
		lines.Padding = maxBoxEdges(lines.Padding, f.Padding)
	}
	setBorderBox(&lines, layer.linesBoundingBox)
	layer.linesBox = &lines
	layer.BorderRadius = layer.Box.Style.GetBorderRadiiResolved(lines.Width, lines.Height).
		ConstrainRadii(lines.Width, lines.Height)
}

// maxBoxEdges is the per-side maximum of two box edges.
func maxBoxEdges(a, b css.BoxEdge) css.BoxEdge {
	a.Top, a.Right = max(a.Top, b.Top), max(a.Right, b.Right)
	a.Bottom, a.Left = max(a.Bottom, b.Bottom), max(a.Left, b.Left)
	return a
}

// clearGroupEffects drops the effects an inline's own fragment carries in
// its style (the inline's) and that the inline's layer applies once: the
// grouping properties of ComputedStyle::HasStackingGroupingProperty that a
// fragment layer would otherwise apply per line.
func (layer *PaintLayer) clearGroupEffects() {
	layer.Opacity = 1.0
	layer.Filters, layer.HasFilter = nil, false
	layer.BackdropFilters, layer.HasBackdropFilter = nil, false
	layer.ClipPath = nil
	layer.MaskImage, layer.HasMaskImage = "", false
	layer.BlendMode = css.MixBlendModeNormal
	layer.IsBackdropRoot = false
}

// noteCompositingDescendants records the compositing bookkeeping a child layer
// imposes on its ancestors and returns the backdrop root in effect for the
// child's own subtree. CSS Compositing 1 §8: a blended child makes its nearest
// ancestor stacking context an isolated group. CSS Filter Effects 2 §3.5: a
// backdrop-filter child samples back to its nearest Backdrop Root. Shared by
// the inline-paint-group branch and the ordinary descendant walk so grouped
// members get identical treatment.
func noteCompositingDescendants(childLayer, enclosingSC, currentBackdropRoot *PaintLayer) *PaintLayer {
	if hasBlendMode(childLayer) {
		enclosingSC.HasBlendingDescendant = true
	}
	if childLayer.HasBackdropFilter && currentBackdropRoot != nil {
		currentBackdropRoot.HasBackdropFilterDescendant = true
	}
	if childLayer.IsBackdropRoot {
		return childLayer
	}
	return currentBackdropRoot
}

// buildDocumentPaintTree builds the paint tree below rootLayer, the layer of a
// document element that paints under backdropRoot, and returns the document's
// top one: rootLayer, or with boxes in the top layer that of the LayoutView.
// The view collects the document element, then every top layer box above it
// whatever its z-index, in the order of the top layer
// (PaintLayerStackingNode::RebuildZOrderLists,
// core/paint/paint_layer_stacking_node.cc:311-323 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func buildDocumentPaintTree(rootLayer, backdropRoot *PaintLayer, groups *inlinePaintGroups) *PaintLayer {
	root := rootLayer.Box
	buildPaintSubtree(root, rootLayer, rootLayer, backdropRoot, groups)
	var view *PaintLayer
	for _, child := range root.Children {
		if !isInTopLayer(child) {
			continue
		}
		if view == nil {
			view = newLayoutViewLayer(rootLayer)
		}
		childLayer := newPaintLayer(child)
		childLayer.ZIndex = math.MaxInt
		view.addToZOrderList(childLayer)
		childBackdropRoot := noteCompositingDescendants(childLayer, view, backdropRoot)
		buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
	}
	if view == nil {
		return rootLayer
	}
	if root.Parent == nil {
		// The main document's view is the group of the canvas, whose base
		// background Render has filled.
		view.HasBlendingDescendant = false
	}
	return view
}

// newLayoutViewLayer returns the layer of the LayoutView that holds the
// document element of rootLayer. Layout makes no box for the view: this one has
// its style (StyleResolver::StyleForViewport, core/css/resolver/
// style_resolver.cc:1304-1321 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and
// no size, and paints nothing.
func newLayoutViewLayer(rootLayer *PaintLayer) *PaintLayer {
	style := css.NewStyle()
	style.Set("display", "block")
	style.Set("position", "absolute")
	style.Set("z-index", "0")
	view := newPaintLayer(&layout.Box{Style: style, Position: css.PositionAbsolute, Parent: rootLayer.Box.Parent})
	view.HiddenFrameDocument = rootLayer.HiddenFrameDocument
	view.documentElementLayer = rootLayer
	view.addToZOrderList(rootLayer)
	return view
}

// isInTopLayer mirrors LayoutObject::IsInTopOrViewTransitionLayer
// (core/layout/layout_object.cc:790 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without view transitions. Text has
// the style of its element, but is in no top layer itself. A document element
// there is not counted: it is painted first in its view in any case
// (newLayoutViewLayer).
func isInTopLayer(box *layout.Box) bool {
	return box.Style.IsRenderedInTopLayer() && box.LayoutNode != nil && !box.LayoutNode.IsDocumentElement()
}

// containerBox returns the box that contains box: its parent, but for a child
// of the LayoutView the frame owner's box, nil in the main document. Layout
// has no box for the view and puts its children in the document element's.
func containerBox(box *layout.Box) *layout.Box {
	if isChildOfLayoutView(box) {
		return box.Parent.Parent
	}
	return box.Parent
}

// isChildOfLayoutView reports whether box is a child of the LayoutView other
// than the document element: a box in the top layer, or a fixed one inside it.
func isChildOfLayoutView(box *layout.Box) bool {
	return box.Parent != nil && box.Parent.LayoutNode.HoldsForLayoutView(box.LayoutNode)
}

func buildPaintSubtree(box *layout.Box, parentLayer, currentSC, currentBackdropRoot *PaintLayer, groups *inlinePaintGroups) {
	alignSVGForeignObjects(box)
	firstLine := firstLineGroup(box)
	for _, child := range paintOrderChildren(box) {
		if isInTopLayer(child) {
			// A child of the LayoutView (buildDocumentPaintTree).
			continue
		}
		if isSVGForeignObjectBox(child) {
			childLayer := newPaintLayer(child)
			parentLayer.SVGForeignObjects = append(parentLayer.SVGForeignObjects, childLayer)
			childBackdropRoot := noteCompositingDescendants(childLayer, currentSC, currentBackdropRoot)
			buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
			continue
		}
		if child.Style == nil {
			// Unstyled box (line box, text run) — no PaintLayer.
			// Recurse to find any styled descendants.
			buildPaintSubtree(child, parentLayer, currentSC, currentBackdropRoot, groups)
			continue
		}
		// A non-atomic inline with a self-painting layer (opacity, filter,
		// clip-path, relative position, ...) owns every fragment inline
		// layout stamped with Box.PaintGroup: its per-line box fragments,
		// text runs, atomic inlines, and floats. All of them route into ONE
		// lazily-created layer per inline. Mirrors Blink's
		// LayoutObject::PaintingLayer (layout_object.cc:1218 @ 4883d11f)
		// resolving every fragment and inline-contained float of the
		// LayoutInline to the same self-painting PaintLayer.
		parent, sc, backdropRoot := parentLayer, currentSC, currentBackdropRoot
		if group := groups.groupOf(child, firstLine); group != nil {
			groupLayer := ensureInlinePaintGroup(group, box, parentLayer, currentSC, currentBackdropRoot, groups)
			groupSC := groupLayer.inlineMembersSC
			// The inline's own fragments (its per-line box fragments and text,
			// which carry its style) paint inside its layer and must not
			// re-apply the layer's effects: the layer applies them once to the
			// whole inline. A synthetic ::first-line group (LOU-305) has no DOM
			// node; its own fragments are the band, text and inlines' box
			// fragments, whose style has the merged ::first-line opacity, and
			// anonymous boxes, which have no effects.
			inFirstLine := group.Node == nil
			ownFragment := child.Node == group.Node
			if inFirstLine {
				ownFragment = child.LayoutNode == nil
			}
			if ownFragment {
				childLayer := newPaintLayer(child)
				if inFirstLine {
					childLayer.Opacity = 1.0
				} else {
					childLayer.clearGroupEffects()
					if child.Text == "" {
						groupLayer.addInlineBoxFragment(child)
					}
				}
				childBackdropRoot := noteCompositingDescendants(childLayer, groupSC, groupLayer.inlineMembersBackdropRoot)
				if isFloat(child) {
					groupLayer.FloatChildren = append(groupLayer.FloatChildren, childLayer)
				} else {
					groupLayer.FlowChildren = append(groupLayer.FlowChildren, childLayer)
				}
				buildPaintSubtree(child, childLayer, groupSC, childBackdropRoot, groups)
				continue
			}
			// Any other member (text, atomic inlines, floats, positioned
			// descendants) is a descendant of the inline's layer: it paints
			// in the layer's flow, and its stacking or positioned layers join
			// the layer's z-order lists when the inline is a stacking context,
			// else those of the enclosing one. Mirrors Blink's
			// LayoutObject::PaintingLayer (layout_object.cc:1218 @ 4883d11f)
			// resolving every fragment and inline-contained float of the
			// LayoutInline to the inline's self-painting PaintLayer.
			parent, sc, backdropRoot = groupLayer, groupSC, groupLayer.inlineMembersBackdropRoot
			if child.IsBlockInInline {
				groups.addBlockInInline(group, child)
			}
		}
		// Text fragments (LayoutNode==nil with Text set) carry their parent
		// element's Style so the renderer can resolve font/color. A text run
		// is inline-level: it paints during the parent's foreground phase.
		if isTextFragment(child) {
			childLayer := newPaintLayer(child)
			parent.FlowChildren = append(parent.FlowChildren, childLayer)
			continue
		}

		childLayer := newPaintLayer(child)
		isPositioned := child.Position != css.PositionStatic && child.Position != ""

		// Blend / backdrop-filter isolation bookkeeping (CSS Compositing 1 §8,
		// CSS Filter Effects 2 §3.5). backdropRoot may be nil for
		// descendants of the implicit root backdrop-root — the canvas IS the
		// backdrop there, so no extra isolation is needed.
		childBackdropRoot := noteCompositingDescendants(childLayer, sc, backdropRoot)

		// A frame's document paints with its owner's content. The owner's layer
		// is a kForcedPaintLayer (LayoutEmbeddedContent::LayerTypeRequired,
		// core/layout/layout_embedded_content.cc:105-111 @
		// feb46ee808abee961e9321277b70b55697d3f8ad; :162-168 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so not a self-painting
		// one (PaintLayer::ShouldBeSelfPaintingLayer, core/paint/
		// paint_layer.cc:2308-2310 @ feb46ee8; :2274-2276 @ a9f50e52).
		if isFrameDocumentRoot(child) {
			parent.FlowChildren = append(parent.FlowChildren, buildDocumentPaintTree(childLayer, childBackdropRoot, groups))
			continue
		}

		// CSS Flexbox §4.3: Flex items with explicit z-index create stacking
		// contexts even if position is static. They participate in the nearest
		// ancestor stacking context's z-lists, just like positioned elements
		// with explicit z-index.
		if !isPositioned && child.IsFlexItem() && child.Style.HasExplicitZIndex() {
			sc.addToZOrderList(childLayer)
			// New stacking context — descendants collected by childLayer.
			buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
			continue
		}

		if !isPositioned {
			if hasStackingContextLayer(child) {
				// Non-positioned elements that create stacking contexts (due to
				// transform, opacity, will-change, contain:layout/paint, etc.)
				// paint at CSS 2.1 Appendix E step 6 in DOM order, or by
				// z-index where that applies (a grid item), alongside
				// positioned z-index:auto descendants. The CSS Stacking spec
				// (and all browser implementations) treat all z-index:auto
				// stacking contexts uniformly at step 6 — "flow order" (step 3/5)
				// only applies to non-SC elements. An overflow clip between the
				// child and the stacking context does not change that: the
				// child paints under it through the clip tree
				// (enterLocalBorderBoxClip).
				if isFloat(child) {
					parent.FloatChildren = append(parent.FloatChildren, childLayer)
					buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
				} else if box.Preserves3D() {
					// Inside a preserve-3d rendering context: children's visual
					// order is 3D-sorted, not 2D-stacked. Keep in FlowChildren so
					// the context root collects the participant for depth sorting
					// (paintRenderingContext3D).
					parent.FlowChildren = append(parent.FlowChildren, childLayer)
					buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
				} else {
					sc.addToZOrderList(childLayer)
					buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
				}
			} else if isFloat(child) {
				// CSS 2.1 Appendix E step 4: floats paint after non-float block
				// backgrounds (step 3) so they appear above block backgrounds.
				parent.FloatChildren = append(parent.FloatChildren, childLayer)
				buildPaintSubtree(child, childLayer, sc, childBackdropRoot, groups)
			} else {
				parent.FlowChildren = append(parent.FlowChildren, childLayer)
				buildPaintSubtree(child, childLayer, sc, childBackdropRoot, groups)
			}
			continue
		}

		// Positioned child forming a stacking context. Per CSS 2.1 Appendix E,
		// z-index ordering takes precedence over overflow containment — the
		// child is z-sorted in the nearest ancestor stacking context even
		// when clipped by a parent's overflow. Clipping is applied at paint
		// time from the clip tree (enterLocalBorderBoxClip); it does not
		// change z-order.
		if child.CreatesStackingContext() {
			sc.addToZOrderList(childLayer)
			// New stacking context — descendants collected by childLayer.
			buildPaintSubtree(child, childLayer, childLayer, childBackdropRoot, groups)
			continue
		}

		// Positioned, z-index:auto — participates at Appendix E step 6 of
		// the nearest stacking context, which also collects its positioned
		// descendants in tree order (PaintLayerPaintOrderIterator over the
		// stacking context's z-order lists). Overflow clips do not change
		// paint order: the layer paints under the clips of its
		// containing-block chain (enterLocalBorderBoxClip). LOU-609, LOU-612.
		sc.AutoZero = append(sc.AutoZero, childLayer)
		buildPaintSubtree(child, childLayer, sc, childBackdropRoot, groups)
	}
}

// isFloat reports whether the box floats, for any float value but none,
// logical ones included. Text does not, though it has the style of its parent.
func isFloat(box *layout.Box) bool {
	return !isTextFragment(box) && box.Style != nil && box.Style.IsFloating()
}

// fontVariantAlternatesFeatures maps a CSS font-variant-alternates value to
// the OpenType feature tag list per CSS Fonts 4 §6.6. Functional notations
// (stylistic/styleset/character-variant/swash/ornaments/annotation) carry
// @font-feature-values names that resolve against `ffvRules` filtered by
// `family` (the element's first font-family).
//
// Mirrors Blink's FontDescription::SetVariantAlternates path in
// font_description.cc at Chromium SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// Callers handle `normal`/empty themselves.
func fontVariantAlternatesFeatures(value, family string, ffvRules []css.FontFeatureValuesRule) []textshape.FontFeature {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	// Resolve the @font-feature-values rule for this family once.
	ffv := css.LookupFontFeatureValues(ffvRules, firstFontFamily(family))

	var features []textshape.FontFeature

	// Tokenize: the value is a space-separated mix of bare keywords and
	// functional notations like `stylistic(name)` or `styleset(a, b, c)`.
	tokens := splitAlternatesTokens(value)
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		// Bare `historical-forms` keyword (the only non-functional positional).
		if strings.EqualFold(tok, "historical-forms") {
			features = append(features,
				textshape.FontFeature{Tag: [4]byte{'h', 'i', 's', 't'}, Value: 1},
			)
			continue
		}
		// Functional: name(args).
		openParen := strings.IndexByte(tok, '(')
		if openParen < 0 || !strings.HasSuffix(tok, ")") {
			continue
		}
		fnName := strings.ToLower(strings.TrimSpace(tok[:openParen]))
		argStr := tok[openParen+1 : len(tok)-1]
		args := splitCommaArgs(argStr)
		for _, name := range args {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			features = append(features,
				resolveAlternateName(fnName, name, ffv)...)
		}
	}
	return features
}

// resolveAlternateName produces the OpenType feature(s) for one functional
// notation `fn(name)` per CSS Fonts 4 §6.6. The mapping from function name
// to OT tag is fixed; the index comes from the @font-feature-values rule
// lookup.
func resolveAlternateName(fn, name string, ffv css.FontFeatureValuesRule) []textshape.FontFeature {
	switch fn {
	case "stylistic":
		// salt <index>
		if idxs, ok := ffv.Stylistic[name]; ok && len(idxs) > 0 {
			return []textshape.FontFeature{
				{Tag: [4]byte{'s', 'a', 'l', 't'}, Value: uint32(idxs[0])},
			}
		}
	case "styleset":
		// ssXX for each index (capped at 99 per spec / ss01..ss20 are the
		// canonical set, but the CSS spec allows up to ss99).
		if idxs, ok := ffv.Styleset[name]; ok {
			out := make([]textshape.FontFeature, 0, len(idxs))
			for _, i := range idxs {
				if i < 1 || i > 99 {
					continue
				}
				tag := ssTag("ss", i)
				out = append(out, textshape.FontFeature{Tag: tag, Value: 1})
			}
			return out
		}
	case "character-variant":
		// cvXX. Index 1..99 → "cv01".."cv99". Two-value form: `name: 1 3` →
		// cv01=3 (per CSS Fonts 4 §6.6 — selects variant 3 of cv01).
		if idxs, ok := ffv.CharacterVariant[name]; ok && len(idxs) >= 1 {
			i := idxs[0]
			if i < 1 || i > 99 {
				return nil
			}
			tag := ssTag("cv", i)
			val := uint32(1)
			if len(idxs) >= 2 && idxs[1] >= 0 {
				val = uint32(idxs[1])
			}
			return []textshape.FontFeature{{Tag: tag, Value: val}}
		}
	case "swash":
		// Per spec, swash() activates BOTH swsh AND cswh at the named index.
		if idxs, ok := ffv.Swash[name]; ok && len(idxs) > 0 {
			i := uint32(idxs[0])
			return []textshape.FontFeature{
				{Tag: [4]byte{'s', 'w', 's', 'h'}, Value: i},
				{Tag: [4]byte{'c', 's', 'w', 'h'}, Value: i},
			}
		}
	case "ornaments":
		// ornm <index>
		if idxs, ok := ffv.Ornaments[name]; ok && len(idxs) > 0 {
			return []textshape.FontFeature{
				{Tag: [4]byte{'o', 'r', 'n', 'm'}, Value: uint32(idxs[0])},
			}
		}
	case "annotation":
		// nalt <index>
		if idxs, ok := ffv.Annotation[name]; ok && len(idxs) > 0 {
			return []textshape.FontFeature{
				{Tag: [4]byte{'n', 'a', 'l', 't'}, Value: uint32(idxs[0])},
			}
		}
	}
	return nil
}

// ssTag returns the 4-byte OT tag for a ssXX or cvXX feature: prefix + 2
// decimal digits zero-padded. prefix must be 2 bytes ("ss" or "cv"); i in
// 1..99.
func ssTag(prefix string, i int) [4]byte {
	var t [4]byte
	t[0] = prefix[0]
	t[1] = prefix[1]
	t[2] = byte('0' + i/10)
	t[3] = byte('0' + i%10)
	return t
}

// splitAlternatesTokens splits a font-variant-alternates value into its
// space-separated tokens, respecting parenthesized argument lists. So
// `swash(foo) styleset(bar, baz)` → ["swash(foo)", "styleset(bar, baz)"].
func splitAlternatesTokens(value string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ' ', '\t':
			if depth == 0 {
				if i > start {
					out = append(out, value[start:i])
				}
				start = i + 1
			}
		}
	}
	if start < len(value) {
		out = append(out, value[start:])
	}
	return out
}

// splitCommaArgs splits a comma-separated argument list, trimming each
// element.
func splitCommaArgs(s string) []string {
	var out []string
	for _, a := range strings.Split(s, ",") {
		out = append(out, strings.TrimSpace(a))
	}
	return out
}

// firstFontFamily returns the first family of a CSS font-family value,
// unquoted (text.ParseFontFamilyList).
func firstFontFamily(family string) string {
	if families := text.ParseFontFamilyList(family); len(families) > 0 {
		return families[0]
	}
	return ""
}

// blockUnderDirection returns the physical direction that is "toward block-end"
// (the canonical under-side) for an upright vertical text run on this layer.
// vertical-rl: block-end = physical left  → blockUnderLeft.
// vertical-lr: block-end = physical right → blockUnderRight.
//
// The condition mirrors the three inline call sites in render.go:
// IsSidewaysRL && !IsWritingModeVerticalLR is true only for genuine vertical-rl.
// vertical-lr is represented as IsSidewaysRL=true, IsWritingModeVerticalLR=true.
func (layer *PaintLayer) blockUnderDirection() blockUnderDir {
	if layer.IsSidewaysRL && !layer.IsWritingModeVerticalLR {
		return blockUnderLeft
	}
	return blockUnderRight
}

// childOfFlexboxOrGridParentOrGrandparent returns n if its parent is a flex
// or grid container, or else its parent if its grandparent is one. Mirrors
// ChildOfFlexboxOrGridOrGridLanesParentOrGrandparent (core/paint/
// paint_layer_stacking_node.cc:187-205 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func childOfFlexboxOrGridParentOrGrandparent(n *layout.LayoutInputNode) *layout.LayoutInputNode {
	for range 2 {
		parent := n.Parent()
		if parent == nil {
			return nil
		}
		if isFlexOrGridContainer(parent.Style()) {
			return n
		}
		n = parent
	}
	return nil
}

// compareOrder compares the sibling layers first and second by the `order`
// property; 0 leaves them in tree order. Mirrors OrderLessThan (core/paint/
// paint_layer_stacking_node.cc:207-237 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func compareOrder(first, second *layout.LayoutInputNode) int {
	firstItem := childOfFlexboxOrGridParentOrGrandparent(first)
	secondItem := childOfFlexboxOrGridParentOrGrandparent(second)
	if firstItem == nil || secondItem == nil || firstItem.Parent() != secondItem.Parent() {
		return 0
	}
	order := func(item, layer *layout.LayoutInputNode) int {
		// An out-of-flow child of the container paints as if its order was 0.
		if item == layer && item.Style().HasOutOfFlowPosition() {
			return 0
		}
		return item.Style().GetOrder()
	}
	return cmp.Compare(order(firstItem, first), order(secondItem, second))
}

// layerNode returns the node of layer's box, nil if it has none.
func layerNode(layer *PaintLayer) *layout.LayoutInputNode {
	if !layer.isLayoutInline() {
		return layer.Box.LayoutNode
	}
	// A LayoutInline layer's box is synthesized without its node: look that up
	// from the inline's containing block.
	if block := containingLayoutNode(layer.Box); block != nil {
		return nodeWithDOMIndex(block, layer.Box.DOMIndex)
	}
	return nil
}

// nearestDOMNode returns the DOM node of n or of its nearest ancestor that has
// one; anonymous nodes have none.
func nearestDOMNode(n *layout.LayoutInputNode) *html.Node {
	for ; n != nil; n = n.Parent() {
		if n.DOMNode != nil {
			return n.DOMNode
		}
	}
	return nil
}

// containingLayoutNode returns the node of box's nearest ancestor that has one.
func containingLayoutNode(box *layout.Box) *layout.LayoutInputNode {
	for box = box.Parent; box != nil; box = box.Parent {
		if box.LayoutNode != nil {
			return box.LayoutNode
		}
	}
	return nil
}

// inlineBoxNode returns the node below n of the inline dom, nil if there is
// none.
func inlineBoxNode(n *layout.LayoutInputNode, dom *html.Node) *layout.LayoutInputNode {
	for _, child := range n.Children() {
		if child.DOMNode == dom {
			return child
		}
		if found := inlineBoxNode(child, dom); found != nil {
			return found
		}
	}
	return nil
}

// nodeWithDOMIndex returns the node with the given DOM index in n's tree.
func nodeWithDOMIndex(n *layout.LayoutInputNode, index int) *layout.LayoutInputNode {
	for n.Parent() != nil {
		n = n.Parent()
	}
	for n.DOMIndex != index {
		// The indices are pre-order: the last child not after index holds it.
		children := n.Children()
		i := sort.Search(len(children), func(i int) bool { return children[i].DOMIndex > index })
		if i == 0 {
			return nil
		}
		n = children[i-1]
	}
	return n
}

// enclosingLayerNodes returns the nodes from the root down to node that have
// a paint layer: a layer's ancestors in Blink's PaintLayer tree, and itself.
// There an object has a layer if its LayerTypeRequired says so
// (LayoutBoxModelObject::StyleDidChange, core/layout/
// layout_box_model_object.cc:203-215 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :194-206 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// tableBoxHasLayer's answer holds for any box here: only a replaced box's
// differs, and that has no layers inside.
func enclosingLayerNodes(node *layout.LayoutInputNode) []*layout.LayoutInputNode {
	var nodes []*layout.LayoutInputNode
	for n := node; n != nil; n = n.Parent() {
		if n == node || tableBoxHasLayer(n.Box) || layout.IsInlinePaintGroup(n.Style(), n.DOMNode) {
			nodes = append(nodes, n)
		}
	}
	slices.Reverse(nodes)
	return nodes
}

// sortByTreeOrder puts a z-order list in the order a walk of Blink's
// PaintLayer tree meets the layers: by DOM index, as the box tree the list is
// built from has an out-of-flow box among the children of its containing
// block, with sibling layers in order-modified document order
// (ForAllChildrenSortedByOrder, core/paint/paint_layer_stacking_node.cc:
// 259-281 @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func sortByTreeOrder(list []*PaintLayer) {
	if len(list) < 2 {
		return
	}
	slices.SortStableFunc(list, func(a, b *PaintLayer) int { return cmp.Compare(a.Box.DOMIndex, b.Box.DOMIndex) })
	if !slices.ContainsFunc(list, func(l *PaintLayer) bool { return hasOrderedAncestor(layerNode(l)) }) {
		return
	}
	enclosing := make(map[*PaintLayer][]*layout.LayoutInputNode, len(list))
	for _, l := range list {
		enclosing[l] = enclosingLayerNodes(layerNode(l))
	}
	slices.SortStableFunc(list, func(a, b *PaintLayer) int {
		as, bs := enclosing[a], enclosing[b]
		for i := range min(len(as), len(bs)) {
			if as[i] != bs[i] {
				// The sibling layers that a and b are, or are in.
				return compareOrder(as[i], bs[i])
			}
		}
		return 0
	})
}

// hasOrderedAncestor reports whether n or an ancestor has an `order`, the only
// case in which compareOrder can tell two layers apart.
func hasOrderedAncestor(n *layout.LayoutInputNode) bool {
	for ; n != nil; n = n.Parent() {
		if style := n.Style(); style != nil && style.GetOrder() != 0 {
			return true
		}
	}
	return false
}

// sortZLists puts each z-order list in tree order, then sorts NegativeZ and
// PositiveZ by z-index (ascending), so layers of equal z-index stay in tree
// order (PaintLayerStackingNode::RebuildZOrderLists, core/paint/
// paint_layer_stacking_node.cc:283-301 @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (layer *PaintLayer) sortZLists() {
	sortByTreeOrder(layer.NegativeZ)
	sortByTreeOrder(layer.AutoZero)
	sortByTreeOrder(layer.PositiveZ)
	sort.SliceStable(layer.NegativeZ, func(i, j int) bool {
		return layer.NegativeZ[i].ZIndex < layer.NegativeZ[j].ZIndex
	})
	sort.SliceStable(layer.PositiveZ, func(i, j int) bool {
		return layer.PositiveZ[i].ZIndex < layer.PositiveZ[j].ZIndex
	})
	for _, list := range layer.childLists() {
		for _, child := range list {
			child.sortZLists()
		}
	}
}

// paintsWithFilters mirrors PaintLayer::PaintsWithFilters
// (core/paint/paint_layer.cc:269-273 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the layer has a filter-inducing property. louis14 has no box-reflect.
func (layer *PaintLayer) paintsWithFilters() bool {
	return len(layer.Filters) > 0
}

// hasFilterThatMovesPixels mirrors PaintLayer::HasFilterThatMovesPixels
// (ComputeHasFilterThatMovesPixels, paint_layer.cc:2653-2662 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): some operation moves pixels.
// Reference, blur and drop-shadow operations do (FilterOperation::MovesPixels,
// core/style/filter_operation.h:152, 336, 372 @ a9f50e52).
func (layer *PaintLayer) hasFilterThatMovesPixels() bool {
	for _, op := range layer.Filters {
		switch op.Name {
		case "url", "blur", "drop-shadow":
			return true
		}
	}
	return false
}

// forEachChild calls f on each child layer of layer in paint order, with
// whether it is a self-painting layer: PaintLayerPaintOrderIterator(this,
// kAllChildren) and IsSelfPaintingLayer (paint_layer.cc:2201-2206 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A flow child is self-painting when
// paintDescendantPhase paints it through paintLayer (paintsAsLayer).
func (layer *PaintLayer) forEachChild(f func(c *PaintLayer, selfPainting bool)) {
	for _, c := range layer.NegativeZ {
		f(c, true)
	}
	for _, c := range layer.FlowChildren {
		f(c, paintsAsLayer(c))
	}
	for _, list := range [][]*PaintLayer{layer.FloatChildren, layer.SVGForeignObjects, layer.AutoZero, layer.PositiveZ} {
		for _, c := range list {
			f(c, true)
		}
	}
}

// overflowScope is what visualOverflowRect needs to know of a layer's
// subtree: the boxes painted by self-painting descendant layers, which it
// leaves out, and the layer of every other box under it, which carries the
// box's paint-time style (its shadows, border-image and outline).
type overflowScope struct {
	selfPainting map[*layout.Box]bool
	layers       map[*layout.Box]*PaintLayer
	// textInk is a text layer's ink overflow (Renderer.textInkOverflowRect),
	// which needs the renderer's fonts; nil leaves text ink out.
	textInk func(*PaintLayer) geometry.PhysicalRect
}

// overflowScope returns layer's overflowScope: the boxes of its
// self-painting descendant layers at any depth, and the layers of the rest.
func (layer *PaintLayer) overflowScope() overflowScope {
	scope := overflowScope{selfPainting: map[*layout.Box]bool{}, layers: map[*layout.Box]*PaintLayer{}}
	var walk func(l *PaintLayer)
	walk = func(l *PaintLayer) {
		l.forEachChild(func(c *PaintLayer, selfPainting bool) {
			if c.Box != nil {
				if selfPainting {
					scope.selfPainting[c.Box] = true
				} else if _, ok := scope.layers[c.Box]; !ok {
					scope.layers[c.Box] = c
				}
			}
			walk(c)
		})
	}
	walk(layer)
	return scope
}

// localBoundingBox mirrors PaintLayer::LocalBoundingBox (paint_layer.cc:
// 2172-2179 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the layer box's visual
// overflow rect. louis14 works in absolute coordinates, without the layer's own
// transform.
//
// A LayoutInline's VisualOverflowRect starts from
// LinesVisualOverflowBoundingBox (core/layout/layout_inline.cc:735-752 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :675-692 @ a9f50e52): the inline's
// fragments and their contents. In louis14 those hang under the inline's layer
// as its non-self-painting children, each with its own ink overflow
// (selfInkOverflowRect). The outline rects of its children that
// VisualOverflowRect adds for an inline with an outline (:754-784 @ feb46ee8;
// :694-724 @ a9f50e52) are not ported.
func (layer *PaintLayer) localBoundingBox(scope overflowScope) geometry.PhysicalRect {
	if !layer.isLayoutInline() {
		// scope holds the layer's descendants only, so its own ink
		// overflow is added here.
		return visualOverflowRect(layer.Box, scope).Unite(layer.selfInkOverflowRect())
	}
	rect := layer.paintedLinesBoundingBox
	layer.forEachChild(func(c *PaintLayer, childSelfPainting bool) {
		if !childSelfPainting && c.Box != nil {
			rect = rect.Unite(visualOverflowRect(c.Box, scope))
		}
	})
	return rect
}

// selfInkOverflowRect mirrors PhysicalBoxFragment::ComputeSelfInkOverflow
// (core/layout/physical_box_fragment.cc:1109-1180 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) less the border box: the border
// box grown by its BoxDecorationOutsets, united with the outline's ink
// overflow. Empty when the layer has neither.
func (layer *PaintLayer) selfInkOverflowRect() geometry.PhysicalRect {
	ink := layer.outlineInkOverflowRect()
	if o := layer.boxDecorationOutsets(); !o.IsZero() && layer.Box != nil {
		ink = ink.Unite(fragmentRect(layer.Box).ExpandEdges(o.Top, o.Right, o.Bottom, o.Left))
	}
	return ink
}

// maxShadowRectOutsets folds one shadow's ShadowData::RectOutsets
// (core/style/shadow_data.cc:32-43 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
// ceil(3 sigma) + spread around its offset, sigma = blur / 2) into the
// running per-side maxima.
func maxShadowRectOutsets(top, right, bottom, left, blur, spread, offsetX, offsetY float64) (float64, float64, float64, float64) {
	e := math.Ceil(3*blur/2) + spread
	return max(top, e-offsetY), max(right, e+offsetX), max(bottom, e+offsetY), max(left, e-offsetX)
}

// hasBorderImage is BorderImage().HasImage(): a url() or generated
// border-image-source.
func (layer *PaintLayer) hasBorderImage() bool {
	return layer.BorderImageSource != nil || layer.BorderImageGenerated != ""
}

// boxDecorationOutsets mirrors ComputedStyle::BoxDecorationOutsets
// (core/style/computed_style.cc:2700-2718 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the outer box-shadows'
// outsets, each ceil(3 sigma) + spread around its offset (ShadowData::
// RectOutsets, core/style/shadow_data.cc:32-43, sigma = blur / 2,
// shadow_data.h:75-81; ShadowList::RectOutsetsIncludingOriginal,
// shadow_list.cc:39-48) enclosed in whole LayoutUnits, united with the
// border-image's outsets when it has an image (HasBorderImageOutsets,
// computed_style.h:1412-1417). louis14 has no mask-box-image.
func (layer *PaintLayer) boxDecorationOutsets() geometry.PhysicalBoxStrut {
	var top, right, bottom, left float64
	for _, sh := range layer.BoxShadows {
		if !sh.Inset {
			top, right, bottom, left = maxShadowRectOutsets(top, right, bottom, left, sh.Blur, sh.Spread, sh.OffsetX, sh.OffsetY)
		}
	}
	if layer.Box != nil && layer.hasBorderImage() {
		b := layer.Box.Border
		o := layer.BorderImage.ImageOutsets([4]float64{b.Top, b.Right, b.Bottom, b.Left})
		top, right, bottom, left = max(top, o[0]), max(right, o[1]), max(bottom, o[2]), max(left, o[3])
	}
	return geometry.PhysicalBoxStrut{
		Top: layoutunit.FromFloat64Ceil(top), Right: layoutunit.FromFloat64Ceil(right),
		Bottom: layoutunit.FromFloat64Ceil(bottom), Left: layoutunit.FromFloat64Ceil(left),
	}
}

// outlineInkOverflowRect is the ink overflow the layer's own outline adds to
// its visual overflow: its outline rect inflated by OutlineOutsetExtent, as
// PhysicalBoxFragment::ComputeSelfInkOverflow unites it
// (core/layout/physical_box_fragment.cc:1102-1115 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1162-1175 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Empty when the layer has no
// outline.
//
// The outline rect is that of a UnionOutlineRectCollector over
// AddSelfOutlineRects (outlineFragments): the first rect as it is and the
// others united even if empty (UnionOutlineRectCollector::AddRect,
// core/layout/outline_rect_collector.cc:15-21 at both), so a box without a
// width or a height keeps its outline where it is. Only an inline's box
// fragment of no size at all adds no rect (AddOutlineRectsForInlineBox,
// physical_box_fragment.cc:1282-1288 @ feb46ee8; :1343-1349 @ a9f50e52), and
// with none the rect is an empty one at the fragment itself
// (UnionOutlineRectCollector::Rect, outline_rect_collector.h:55 at both).
// Uniting the fragments that have a size into an empty rect at the layer's box
// does all of that: a box that is no inline's has one outline rect, its own.
//
// Not ported: for outline-style: auto Blink also collects the rects of the
// box's contents (OutlineRectsShouldIncludeBlockInkOverflow,
// physical_box_fragment.cc:1106-1108 @ feb46ee8; :1166-1168 @ a9f50e52), as
// Renderer.focusRingOutlineRects does to paint the ring.
func (layer *PaintLayer) outlineInkOverflowRect() geometry.PhysicalRect {
	if !layer.hasOutline() {
		return geometry.PhysicalRect{}
	}
	united := geometry.PhysicalRect{Offset: fragmentRect(layer.Box).Offset}
	for _, f := range layer.outlineFragments() {
		// The fragment's own size: off the LayoutUnit grid the rect that
		// encloses a fragment of no size has one.
		if f.Width != 0 || f.Height != 0 {
			united = united.UniteIfNonZero(fragmentRect(f))
		}
	}
	e := layoutunit.New(outlineOutsetExtent(layer))
	return united.ExpandEdges(e, e, e, e)
}

// hasOutline is ComputedStyle::HasOutline: an outline with a style and a
// width.
func (layer *PaintLayer) hasOutline() bool {
	return layer.OutlineStyle != "none" && layer.OutlineWidth > 0
}

// visualOverflowRect stands in for LayoutBox::VisualOverflowRect
// (core/layout/layout_box.cc:3690-3728 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the border box united with the contents' overflow, which an overflow clip
// cuts back to the border box on each clipped axis (ApplyOverflowClip), or,
// with an overflow-clip-margin, to the border box expanded by
// BorderOutsetsForClipping. A descendant painted by a self-painting layer of
// its own is left out, as Blink leaves it out of its ancestors' visual
// overflow; ExpandRectForSelfPaintingDescendants adds it.
//
// Each box's own ink overflow (selfInkOverflowRect) comes from its layer in
// scope; the overflow clip never cuts it.
//
// no Blink analog: louis14 keeps no visual overflow, so this is built from
// border boxes, their layers' self ink overflow and, through scope.textInk,
// text runs' ink (textInkOverflowRect).
func visualOverflowRect(box *layout.Box, scope overflowScope) geometry.PhysicalRect {
	border := fragmentRect(box)
	self := border
	if l := scope.layers[box]; l != nil {
		self = self.Unite(l.selfInkOverflowRect())
		if scope.textInk != nil && box.Text != "" {
			self = self.Unite(scope.textInk(l))
		}
	}
	var contents geometry.PhysicalRect
	for _, child := range box.Children {
		if !scope.selfPainting[child] && !isChildOfLayoutView(child) {
			contents = contents.Unite(visualOverflowRect(child, scope))
		}
	}
	// An overflow clip cuts the contents' overflow back, never the box's
	// own ink overflow (LayoutBox::VisualOverflowRect clips only
	// ContentsVisualOverflowRect).
	if outsets, ok := borderOutsetsForClipping(box); ok {
		if contents.IsEmpty() {
			return self
		}
		clip := geometry.PhysicalRectEnclosingRect(geometry.NewRectF(
			box.X-outsets[3], box.Y-outsets[0],
			box.Width+outsets[1]+outsets[3], box.Height+outsets[0]+outsets[2]))
		return clip.Intersect(contents).Unite(self)
	}
	if contents.IsEmpty() {
		return self
	}
	// ApplyOverflowClip: on each clipped axis, the contents keep only the
	// border box's extent.
	clip := contents
	if box.OverflowClipAxes&layout.OverflowClipX != 0 {
		clip.Offset.Left, clip.Size.Width = border.Offset.Left, border.Size.Width
	}
	if box.OverflowClipAxes&layout.OverflowClipY != 0 {
		clip.Offset.Top, clip.Size.Height = border.Offset.Top, border.Size.Height
	}
	return self.Unite(contents.Intersect(clip))
}

// borderOutsetsForClipping mirrors LayoutBox::BorderOutsetsForClipping
// (core/layout/layout_box.cc:3668-3688 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// for a box that applies an overflow-clip-margin: the outsets, [top, right,
// bottom, left] from the border box, of the margin's reference box inflated
// by the margin. ok is false unless the box clips both axes and
// ShouldApplyOverflowClipMargin (core/layout/layout_object.h:588-617 @
// a9f50e52) holds.
func borderOutsetsForClipping(box *layout.Box) (outsets [4]float64, ok bool) {
	if box.Style == nil || box.OverflowClipAxes != layout.OverflowClipBothAxis || !box.ShouldApplyOverflowClipMargin() {
		return outsets, false
	}
	m, _ := box.Style.GetOverflowClipMargin()
	for i, inset := range overflowClipMarginVisualBoxInset(box, m.Box) {
		outsets[i] = m.Length - inset
	}
	return outsets, true
}

// overflowClipMarginVisualBoxInset is the shrink, [top, right, bottom, left],
// from the border box to overflow-clip-margin's reference box
// (BorderOutsetsForClipping's switch, layout_box.cc:3675-3684 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func overflowClipMarginVisualBoxInset(box *layout.Box, marginBox css.OverflowClipMarginBox) [4]float64 {
	switch marginBox {
	case css.OverflowClipMarginContentBox:
		return [4]float64{
			box.Border.Top + box.Padding.Top, box.Border.Right + box.Padding.Right,
			box.Border.Bottom + box.Padding.Bottom, box.Border.Left + box.Padding.Left,
		}
	case css.OverflowClipMarginPaddingBox:
		return [4]float64{box.Border.Top, box.Border.Right, box.Border.Bottom, box.Border.Left}
	}
	return [4]float64{} // border-box: the clip edge starts at the border edge
}

// knownToClipSubtreeToPaddingBox mirrors PaintLayer::KnownToClipSubtreeToPaddingBox
// (paint_layer.cc:2225-2242 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// layer clips its whole subtree on both axes, with no absolute or fixed
// descendant whose containing block lies outside it
// (HasNonContainedAbsolutePositionDescendant, and HasFixedPositionDescendant
// without CanContainFixedPositionObjects; UpdateDescendantDependentFlags,
// :394-395, 422-429).
func (layer *PaintLayer) knownToClipSubtreeToPaddingBox() bool {
	box := layer.Box
	if box == nil || box.OverflowClipAxes != layout.OverflowClipBothAxis || layer.HasClipMargin {
		return false
	}
	return outOfFlowDescendantsContainedBy(layer, box)
}

// outOfFlowDescendantsContainedBy reports whether every absolute or fixed
// descendant layer of l has its containing block at or inside clipper.
func outOfFlowDescendantsContainedBy(l *PaintLayer, clipper *layout.Box) bool {
	contained := true
	l.forEachChild(func(c *PaintLayer, _ bool) {
		if contained && isOutOfFlowForPaint(c) && !containingBlockWithin(c.Box, clipper) {
			contained = false
		}
		contained = contained && outOfFlowDescendantsContainedBy(c, clipper)
	})
	return contained
}

// containingBlockWithin reports whether box's containing block is container or
// a box inside it. Layout parents a box, an out-of-flow one too, under its
// containing block, so that is box.Parent. Blink tracks the same thing with
// flags up its layer tree.
func containingBlockWithin(box, container *layout.Box) bool {
	for a := containerBox(box); a != nil; a = containerBox(a) {
		if a == container {
			return true
		}
	}
	return false
}

// localBoundingBoxIncludingSelfPaintingDescendants mirrors
// PaintLayer::LocalBoundingBoxIncludingSelfPaintingDescendants
// (paint_layer.cc:2244-2249 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) localBoundingBoxIncludingSelfPaintingDescendants(layer *PaintLayer) geometry.PhysicalRect {
	return r.boundingBoxIncludingSelfPaintingDescendants(layer, r.inkOverflowScope(layer))
}

// boundingBoxIncludingSelfPaintingDescendants is
// localBoundingBoxIncludingSelfPaintingDescendants with the overflowScope of
// an ancestor, which serves every layer under it.
func (r *Renderer) boundingBoxIncludingSelfPaintingDescendants(layer *PaintLayer, scope overflowScope) geometry.PhysicalRect {
	result := layer.localBoundingBox(scope)
	r.expandRectForSelfPaintingDescendants(layer, &result, scope)
	return result
}

// expandRectForSelfPaintingDescendants mirrors
// PaintLayer::ExpandRectForSelfPaintingDescendants (paint_layer.cc:2181-2223 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): unite each self-painting child's
// own bounding box, mapped through its filter and then its transform. louis14's
// rects are absolute, so Blink's final offset to the parent is the identity.
//
// A non-self-painting child layer's content is already in this layer's visual
// overflow, but its self-painting descendants are left out of it, and in
// louis14 they hang under that child (floats, atomic inlines). The child
// contributes them through its own expansion. In Blink such a layer has no
// self-painting descendants of its own to drop.
func (r *Renderer) expandRectForSelfPaintingDescendants(layer *PaintLayer, result *geometry.PhysicalRect, scope overflowScope) {
	if layer.knownToClipSubtreeToPaddingBox() {
		return
	}
	layer.forEachChild(func(child *PaintLayer, childSelfPainting bool) {
		if !childSelfPainting || child.Box == nil {
			r.expandRectForSelfPaintingDescendants(child, result, scope)
			return
		}
		added := r.boundingBoxIncludingSelfPaintingDescendants(child, scope)
		if child.paintsWithFilters() {
			added = r.mapRectForFilter(child, added)
		}
		if child.HasTransform {
			added = geometry.PhysicalRectEnclosingRect(localTransformMatrix(child.Box).MapRect(added.ToRectF()))
		}
		*result = result.Unite(added)
	})
}

// mapRectForFilter mirrors PaintLayer::MapRectForFilter (paint_layer.cc:
// 2641-2651 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): FilterOperations::MapRect
// over the layer's filter, built against rect as its reference box, which is
// what Blink's FilterReferenceBox holds for this layer.
func (r *Renderer) mapRectForFilter(layer *PaintLayer, rect geometry.PhysicalRect) geometry.PhysicalRect {
	if !layer.hasFilterThatMovesPixels() {
		return rect
	}
	builder := r.newFilterEffectBuilder(layer)
	builder.ReferenceBox = rect.ToRectF()
	builder.FilterViewport = rectFFromRect(filters.SnapRectOut(geometry.NewRectF(layer.Box.X, layer.Box.Y, layer.Box.Width, layer.Box.Height)))
	filter := builder.BuildFilterEffect(layer.Filters)
	if filter == nil {
		return rect
	}
	m := filter.MapRect(builder.LayerReferenceBox())
	return geometry.PhysicalRectEnclosingRect(rectFFromRect(m))
}

// inkOverflowScope is layer.overflowScope with the renderer's text ink
// overflow, so text runs' decorations and shadows join the visual overflow.
func (r *Renderer) inkOverflowScope(layer *PaintLayer) overflowScope {
	scope := layer.overflowScope()
	scope.textInk = r.textInkOverflowRect
	return scope
}

// textInkOverflowRect mirrors InkOverflow::ComputeTextInkOverflow
// (core/layout/ink_overflow.cc:438-490 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a text layer: its box united
// with its applied decorations' line bounds (ComputeAppliedDecorationOverflow,
// :661-707, each line's DecorationLinePainter::Bounds) and grown by its
// text-shadows' outsets (ExpandForShadowOverflow, :542-554; ShadowData::
// RectOutsets, core/style/shadow_data.cc:32-43, sigma = blur / 2). The box
// stands for the glyph bounds, grown by glyphInkOutsets. Decorations of
// vertical and sideways runs are not included yet (LOU-1047, after LOU-1032's
// vertical placement helpers).
func (r *Renderer) textInkOverflowRect(layer *PaintLayer) geometry.PhysicalRect {
	box := layer.Box
	over, under := r.glyphInkOutsets(layer)
	top, right, bottom, left := layer.lineRelativeOutsetsToPhysical(max(over, 0), 0, max(under, 0), 0)
	ink := fragmentRect(box).ExpandEdges(layoutunit.FromFloat64Ceil(top), layoutunit.FromFloat64Ceil(right),
		layoutunit.FromFloat64Ceil(bottom), layoutunit.FromFloat64Ceil(left))
	if len(layer.AppliedTextDecorations) > 0 && !layer.IsVerticalText && !layer.IsSidewaysRL && !layer.IsSidewaysLR {
		if fontID := r.openFont(r.fontPathForLayer(layer), layer.FontSize); fontID >= 0 {
			textInfo := r.textDecorationInfo(layer, box, box.Width)
			lo, hi := box.Y, box.Y+box.Height
			for _, td := range layer.AppliedTextDecorations {
				info, td := r.resolveDecoration(layer, textInfo, td)
				t := info.computeThickness(td)
				d := doubleOffsetFromThickness(t)
				unite := func(top, doubleOffset, wavyOffset float64) {
					a, b := decorationLineBounds(td.Style, top, t, doubleOffset, wavyOffset)
					lo, hi = min(lo, a), max(hi, b)
				}
				if td.Lines.Has(css.TextDecorationLineUnderline) {
					unite(info.underlineRectTop(td), d, d)
				}
				if td.Lines.Has(css.TextDecorationLineOverline) {
					unite(info.overlineRectTop(t), -d, -d)
				}
				if td.Lines.Has(css.TextDecorationLineLineThrough) {
					unite(info.computeLineThroughLineY(t)-t/2, math.Floor(d), 0)
				}
			}
			ink = ink.Unite(geometry.PhysicalRectEnclosingRect(geometry.NewRectF(box.X, lo, box.Width, hi-lo)))
		}
	}
	top, right, bottom, left = textShadowOutsets(layer.TextShadows)
	return ink.ExpandEdges(layoutunit.FromFloat64Ceil(top), layoutunit.FromFloat64Ceil(right),
		layoutunit.FromFloat64Ceil(bottom), layoutunit.FromFloat64Ceil(left))
}

// textShadowOutsets is how far a text-shadow list reaches past the rect it
// shadows, on each side: the largest of its shadows' ShadowData::RectOutsets
// (see maxShadowRectOutsets; a text shadow has no spread). It is what
// ShadowList::AdjustRectForShadow grows a rect by, as TextPainter::
// PaintSelectedText does (core/paint/text_painter.cc:433-508 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func textShadowOutsets(shadows []css.TextShadow) (top, right, bottom, left float64) {
	for _, sh := range shadows {
		top, right, bottom, left = maxShadowRectOutsets(top, right, bottom, left, sh.Blur, 0, sh.OffsetX, sh.OffsetY)
	}
	return top, right, bottom, left
}

// decorationInlineSize is the inline size this layer's text decorations
// span: the fragment's laid-out inline size, justification expansion and
// letter- and word-spacing included, as TextDecorationPainter::
// UpdateDecorationInfo passes decoration_rect.InlineSize()
// (core/paint/text_decoration_painter.cc:86-96 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). That is box.Height under a
// vertical writing mode (ToPhysicalSize), and a selection segment's own
// stretch of it when drawText split the fragment.
func (layer *PaintLayer) decorationInlineSize() float64 {
	switch {
	case layer.hasSegmentInlineSize:
		return layer.segmentInlineSize
	case layer.IsVerticalText:
		return layer.Box.Height
	}
	return layer.Box.Width
}
