package render

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/graphics"
	"louis14/pkg/graphics/filters"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout"
	"louis14/pkg/layout/svg"
	"louis14/pkg/text"
	stdnet "louis14/std/net"
	"mazarin/textshape"
)

// fontCacheKey identifies a font by path and size: size is the style's
// font size, openedSize the size the face is opened at, which differs from
// it for a face with an @font-face size-adjust (text.EffectiveFontSize).
type fontCacheKey struct {
	path       string
	size       int32
	openedSize int32
}

// Renderer paints a tree of layout boxes onto an image.
type Renderer struct {
	dc                 textshape.DrawContext
	target             *image.RGBA
	fonts              text.FontConfig
	imageFetcher       images.ImageFetcher
	externalSVGFetcher func(uri string) ([]byte, error)
	// externalSVG caches external SVG documents and the filters built from
	// them for the current paint pass (beginPaintPass resets it).
	externalSVG *externalSVGCache
	scrollY     float64

	// paintingLayer is the layer being painted: url() references resolve
	// in its document (lookupSVGResources). Set on every path into a
	// layer's paint (paintLayer, paintLayerContents), restored on leaving.
	paintingLayer *PaintLayer

	// opacityLayer is the layer whose opacity paintLayerWithBackdrop's
	// layer applies: its effects paint without it (effectOpacity).
	opacityLayer *PaintLayer

	// svgImagesForContainer keeps each SVG image drawn at a container size
	// for this renderer's paint pass (svgImageForContainer).
	svgImagesForContainer map[svgImageForContainerKey]image.Image

	// Font ID cache: (path, size) → fontID
	fontCache   map[fontCacheKey]int32
	fontCacheMu sync.Mutex
	// fontKeys is fontCache read the other way: a path and size openFont
	// opened a font ID for, a sized path only where no unsized one got the ID.
	fontKeys map[int32]fontCacheKey
	// faceFeatureSettings holds, per font ID openFont returned for a
	// registered @font-face, that face's font-feature-settings descriptor —
	// the face-level input shapeFeatures resolves against each run's
	// description. Guarded by fontCacheMu.
	faceFeatureSettings map[int32][]textshape.FontFeature
	// hasFaceFeatureSettings is len(faceFeatureSettings) > 0, read without
	// the lock so shapeFeatures' common case (no descriptor face open)
	// skips the mutex.
	hasFaceFeatureSettings atomic.Bool
	// shapeFeaturesMemo caches shapeFeatures results for the most recent
	// (font ID, description) pairs, so the per-glyph measure/draw loops
	// resolve a face's features once rather than per call — Blink resolves
	// them once into the face's FontPlatformData. Copy-on-write, read
	// without a lock.
	shapeFeaturesMemo atomic.Pointer[[]shapeFeaturesMemoEntry]

	// tempFontIDs collects fontIDs returned by openFont during the
	// current Render call. Each public Render entry point resets this
	// to empty on entry and defers a closeTempFonts that releases each
	// ID via dc.CloseTemporaryFont. Permanent-pool fontIDs (returned
	// by the OpenTemporaryFont permanent-first dedupe) close to a no-op,
	// so this list can include any fontID openFont produced.
	tempFontIDs []int32

	// Custom @counter-style rules, keyed by name.
	counterStyles map[string]css.CounterStyleRule

	// embeddedViewport, when non-zero, signals that the renderer is painting
	// inside a host DrawContext that owns more area than just the HTML viewport
	// (e.g. mancini's WebInteractor inside a larger app). In that mode the
	// base white fill and the view background (ViewPainter.backgroundRect)
	// are scoped to (0,0)-(viewport.W, viewport.H) instead of calling
	// dc.Clear(), which blanks the entire host DC.
	// Set by RenderEmbedded; cleared on entry to Render.
	embeddedViewport struct{ W, H float64 }

	// transformDepth counts the active stack of layer transforms (including
	// `will-change: transform`) wrapping the current paint operation. Per
	// CSS Transforms 1 §6, when this counter is > 0, `background-attachment:
	// fixed` on a non-canvas layer degrades to `scroll` (the element is no
	// longer fixed to the viewport). Mirrors Blink's
	// FixedBackgroundPaintsInLocalCoordinates check in
	// background_image_geometry.cc @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
	transformDepth int

	// clipTree is the clip property tree of the box tree being painted;
	// clipStack holds the clip nodes applied to r.dc, outermost first (nil
	// for a bracket whose layer has no node, and for a saved state that is
	// not a clip node: pushClipBarrier). Set per paintBoxes root.
	clipTree  *clipTreeBuilder
	clipStack []*ClipPaintPropertyNode

	// view paints the canvas background of the document being rendered
	// (ViewPainter, view_painter.go); nil when no root box. Set per
	// paintBoxes call.
	view *ViewPainter

	// nodeBoxIndex maps each html.Node to its primary layout box. Built once
	// per Render call in paintBoxes. Used by parentPerspective and the
	// transform tree's layout parent walk (layoutParentBox) to
	// locate the perspective-establishing box for an abspos child whose
	// box tree parent (containing block) differs from its layout parent.
	nodeBoxIndex map[*html.Node]*layout.Box

	// transformTree builds each box's TransformPaintPropertyNode for this
	// paint; context3D is the 3D rendering context being drawn
	// (paintRenderingContext3D), nil otherwise.
	transformTree *transformTreeBuilder
	context3D     *renderingContext3D

	// unculledBelow memoizes hasUnculledDescendant per layer for one paint.
	unculledBelow map[*PaintLayer]bool

	// inlineNodesBelow memoizes inlineElementNodes per block for one paint.
	inlineNodesBelow map[*layout.LayoutInputNode]map[*html.Node]*layout.LayoutInputNode

	// LOU-344: ::selection highlight painting. selectionRange carries the
	// document's current DOM Selection/Range (html.Document.Selection,
	// populated by pkg/js's Selection/Range API bindings);
	// selectionStylesheets + selectionViewportW/H are what
	// css.ComputePseudoElementStyle(node, "selection", ...) needs to
	// resolve a ::selection rule at paint time. Mirrors how pkg/layout's
	// LayoutTreeBuilder already holds b.stylesheets to resolve
	// ::marker/::first-letter/::first-line — pkg/render previously had NO
	// stylesheet/document access at all (it only consumed the pre-built
	// Box tree), so this is new plumbing rather than reuse of an existing
	// field. Set via SetSelectionContext; nil when the caller doesn't
	// supply a selection, in which case selection painting is skipped
	// entirely (same fail-open shape as r.imageFetcher == nil).
	selectionRange *html.Range
	// focusedElement and caret: the document's focused element, and the
	// caret this paint draws at a collapsed selection (frame_caret.go).
	focusedElement       *html.Node
	caret                *frameCaret
	selectionStylesheets []*css.Stylesheet
	selectionViewportW   float64
	selectionViewportH   float64

	// selectionStyleCache memoizes ComputePseudoElementStyle(node,
	// "selection", ...) per originating element for the duration of one
	// Render call — multiple text fragments commonly share the same
	// originating element (e.g. several line-wrapped runs of one <p>).
	selectionStyleCache map[*html.Node]*css.Style

	// LOU-349: ::target-text highlight painting. targetTextRanges carries
	// the document's current Text Fragment matches
	// (html.Document.TargetTextRanges, populated by window.location's
	// hash/href setters — see pkg/js/dom_location.go). Unlike
	// selectionRange above this is a SLICE: one logical `:~:text=` match
	// can already expand to multiple *html.Range (one per spanned text
	// node, see html.FindTextFragmentMatches's doc comment), and a fragment
	// can carry multiple independent `&text=` directives
	// (target-text-003.html). Set via SetTargetTextRanges; nil when the
	// caller doesn't supply any matches, in which case target-text painting
	// is skipped entirely (same fail-open shape as selectionRange == nil).
	// Reuses selectionStylesheets/selectionViewportW/H rather than adding
	// parallel fields — both are just "the document's stylesheets/viewport
	// dimensions", not selection-specific, and every caller that sets one
	// sets the other from the same document in the same call (see
	// SetTargetTextRanges's doc comment).
	targetTextRanges []*html.Range

	// targetTextStyleCache mirrors selectionStyleCache, but for
	// ComputePseudoElementStyle(node, "target-text", ...). Kept as a
	// separate map (not reused) since a single originating element can
	// have BOTH a ::selection and a ::target-text rule simultaneously (not
	// exercised by any of the 14 LOU-349 target tests, but the two pseudo
	// styles are independent values and must not collide on one cache key).
	targetTextStyleCache map[*html.Node]*css.Style

	// LOU-354: ::highlight(name) highlight painting (CSS Custom Highlight
	// API). customHighlights carries the document's registered highlights
	// (html.Document.CustomHighlights, populated by CSS.highlights.set —
	// see pkg/js/dom_highlight.go), keyed by name; customHighlightOrder is
	// the same names in first-registration order (html.Document.
	// CustomHighlightOrder), used as the bottom-to-top paint order within
	// the custom-highlight portion of the overlay stack (CSS Pseudo-4
	// §highlight-overlay-stack) when no test spreads priority values. Set
	// via SetCustomHighlights; nil/empty when the caller supplies none, in
	// which case custom-highlight painting is skipped entirely (same
	// fail-open shape as targetTextRanges == nil).
	customHighlights     map[string][]*html.Range
	customHighlightOrder []string

	// customHighlightStyleCaches mirrors targetTextStyleCache, but one
	// per-name map rather than one map total — each ::highlight(name) rule
	// is an INDEPENDENT resolved style (highlight-painting-currentcolor-
	// 001.html's ::highlight(a) and ::highlight(b) have different color/
	// background-color), so a single shared cache keyed only by originating
	// element would collide across names the way selectionStyleCache/
	// targetTextStyleCache never need to worry about (those each cover
	// exactly one fixed pseudo-element name).
	customHighlightStyleCaches map[string]map[*html.Node]*css.Style

	// highlightChainStyleCaches memoizes selection_paint.go's
	// resolveHighlightChainStyle per pseudo-element name ("selection",
	// "target-text", "highlight(<name>)") and per originating element —
	// the louis14 stand-in for Blink's per-element StyleHighlightData
	// storage (LOU-352, CSS Pseudo-4 §highlight-cascade; see
	// resolveHighlightChainStyle's doc comment). Values may be nil: an
	// explicit nil entry means "no rule for this highlight matches the
	// node or any ancestor", distinct from a missing entry (not yet
	// resolved). Kept separate from the final-style caches above because a
	// node's chain style is shared by pointer down the subtree, while the
	// final style may be a per-node UA-default bake.
	highlightChainStyleCaches map[string]map[*html.Node]*css.Style

	// selectionTextConsumed tracks, per DOM text node, how many UTF-16
	// code units of that node's text content have already been painted by
	// prior text fragments in this Render call. A single DOM text node can
	// produce multiple Box/PhysicalFragment text runs (line wraps, bidi
	// splits, justify-expansion splits — see inline_layout.go's
	// emitTextFragment) but pkg/render only sees the flattened Box tree
	// (Box.Node is the PARENT ELEMENT for text fragments, not the text
	// node itself — see fragmentToBox/emitTextFragment), so this is how
	// drawText recovers "which node-local character range does THIS
	// fragment cover" without new plumbing through pkg/layout: walk
	// box.Node's children in order, and for each text-node child consume
	// len(fragment text) code units starting at the running counter.
	selectionTextConsumed map[*html.Node]int
}

// newProvider returns the shared GlyphProvider used by both layout-time
// measurement and paint-time rendering. Reusing the same provider — instead
// of constructing a fresh DirectGlyphProvider per renderer — keeps
// @font-face buffers (registered via [text.FontRegistry.RegisterFontFace])
// visible across the layout↔render handoff. See `text.CurrentProvider`.
func newProvider() textshape.GlyphProvider {
	return text.CurrentProvider()
}

// NewRenderer creates a new renderer with a fresh image of the given dimensions.
func NewRenderer(width, height int) *Renderer {
	return newRendererForContext(textshape.NewDrawContext(width, height, newProvider()))
}

// newRendererForContext wraps a fresh root draw context. The context
// anti-aliases fills, strokes and images, as a GraphicsContext does by
// default (GraphicsContextState::should_antialias_,
// platform/graphics/graphics_context_state.cc:22-30 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); child contexts inherit it.
func newRendererForContext(dc *textshape.DrawContextImpl) *Renderer {
	dc.SetAntiAlias(true)
	return NewRendererForDrawContext(dc)
}

// NewRendererForImage creates a renderer that paints onto an existing image.
func NewRendererForImage(target *image.RGBA) *Renderer {
	return newRendererForContext(textshape.NewDrawContextForImage(target, newProvider()))
}

// NewRendererForImageWithProvider creates a renderer that paints onto an
// existing image using the supplied GlyphProvider for font rasterization.
func NewRendererForImageWithProvider(target *image.RGBA, provider textshape.GlyphProvider) *Renderer {
	return newRendererForContext(textshape.NewDrawContextForImage(target, provider))
}

// NewRendererForDrawContext creates a renderer that paints using an
// existing DrawContext. The DrawContext's image, translation, and
// clipping state are used directly — no intermediate buffer is created.
// Use this when the caller already owns the drawing surface (e.g.,
// mancini interactor framework). The renderer tracks the draw context's
// matrix from here on (trackDrawContext), reading its starting matrix once
// with an affine probe: dc must not already be projective, and it panics if
// it is.
func NewRendererForDrawContext(dc textshape.DrawContext) *Renderer {
	// dc is validated before any global state changes.
	tracked := trackDrawContext(dc)
	target, ok := dc.Image().(*image.RGBA)
	if !ok {
		panic("render: the host draw context's image is not an *image.RGBA")
	}
	text.SetTextLayout(dc.TextLayout())
	return &Renderer{
		dc:        tracked,
		target:    target,
		fonts:     text.DefaultFontConfig(),
		fontCache: make(map[fontCacheKey]int32),
	}
}

// SetFonts configures font paths for text rendering.
func (r *Renderer) SetFonts(fonts text.FontConfig) {
	r.fonts = fonts
}

// SetImageFetcher sets the image fetcher for loading network images during painting.
func (r *Renderer) SetImageFetcher(fetcher images.ImageFetcher) {
	r.imageFetcher = fetcher
}

// SetSelectionContext supplies what drawText needs to paint the ::selection
// highlight (LOU-344): the document's current Selection/Range (nil if
// nothing is selected — selection painting is then skipped entirely) and
// the stylesheets + viewport dimensions needed to resolve a ::selection
// rule via css.ComputePseudoElementStyle, mirroring how pkg/layout's
// LayoutTreeBuilder resolves ::marker/::first-letter against the same
// b.stylesheets/b.viewportWidth/b.viewportHeight triple.
func (r *Renderer) SetSelectionContext(selection *html.Range, stylesheets []*css.Stylesheet, viewportWidth, viewportHeight float64) {
	r.selectionRange = selection
	r.selectionStylesheets = stylesheets
	r.selectionViewportW = viewportWidth
	r.selectionViewportH = viewportHeight
}

// SetTargetTextRanges supplies what drawText needs to paint the
// ::target-text highlight (LOU-349): the document's current Text Fragment
// matches (nil/empty if none — target-text painting is then skipped
// entirely). Stylesheets/viewport dimensions are NOT separate parameters
// here — callers are expected to have already called SetSelectionContext
// (or to call it alongside this, even with a nil selection) on the same
// Renderer for the same document/Render call, since both pseudo-elements
// resolve against the identical stylesheet set and viewport; duplicating
// those two parameters on this method would invite them drifting out of
// sync with selectionStylesheets/selectionViewportW/H for no benefit.
func (r *Renderer) SetTargetTextRanges(ranges []*html.Range) {
	r.targetTextRanges = ranges
}

// SetCustomHighlights supplies what drawText needs to paint ::highlight
// (name) highlights (LOU-354, CSS Custom Highlight API): the document's
// registered highlights (nil/empty if none — custom-highlight painting is
// then skipped entirely) plus their first-registration order. Stylesheets/
// viewport dimensions are NOT separate parameters here, for the same reason
// SetTargetTextRanges doesn't take them — see that method's doc comment.
func (r *Renderer) SetCustomHighlights(highlights map[string][]*html.Range, order []string) {
	r.customHighlights = highlights
	r.customHighlightOrder = order
}

// SetExternalSVGFetcher installs a closure that resolves
// `filter: url(doc#id)` references to external SVG document bytes
// (data:, file://, http(s)://, or harness-resolved relative URLs).
// Consumed by FilterEffectBuilder.lookupReferenceFilter's external
// branch. LOU-130 Phase 2 wiring.
func (r *Renderer) SetExternalSVGFetcher(fetcher func(uri string) ([]byte, error)) {
	r.externalSVGFetcher = fetcher
	r.externalSVG = nil // the next use builds a cache over the new fetcher
}

// SetScrollY sets the vertical scroll offset.
func (r *Renderer) SetScrollY(scrollY float64) {
	r.scrollY = scrollY
}

// SetCounterStyles registers custom @counter-style rules for list marker rendering.
func (r *Renderer) SetCounterStyles(rules []css.CounterStyleRule) {
	r.counterStyles = make(map[string]css.CounterStyleRule, len(rules))
	for _, rule := range rules {
		r.counterStyles[rule.Name] = rule
	}
}

// openFont returns the fontID for the given path+size, opening it if needed.
// The path is parsed into a logical (family, variant) pair before calling
// dc.OpenTemporaryFont so that IPC-only providers (e.g. mazzy fontsvc) receive
// a resolvable family name rather than the raw filesystem path.
//
// Uses OpenTemporaryFont so that fontIDs returned during a single Render
// call can be released en masse at the end via closeTempFonts. Fonts that
// dedupe against the provider's permanent pool (system fonts, repeats
// across renders) come back as permanent-range fontIDs whose
// CloseTemporaryFont is a no-op — so the open/close discipline is
// uniform regardless of which pool actually services the request.
//
// The provider gives one fontID to every path of a face at one size, among
// them the sized paths of font-size-adjust (text.IsSizedFontPath), which are
// drawn at a size other than the one asked for. A sized path does not replace
// an unsized path's fontKeys entry: fontRuns reads the entry for text set in
// the font, which may not be opened again.
func (r *Renderer) openFont(fontPath string, fontSize float64) int32 {
	// The face is drawn at the size layout measured it at: fontSize with
	// the face's @font-face size-adjust applied (text.EffectiveFontSize).
	size := int32(math.Round(text.EffectiveFontSize(fontPath, fontSize)))
	key := fontCacheKey{path: fontPath, size: int32(math.Round(fontSize)), openedSize: size}
	r.fontCacheMu.Lock()
	defer r.fontCacheMu.Unlock()
	if id, ok := r.fontCache[key]; ok {
		return id
	}
	family, variant := text.FontPathToFamilyVariant(fontPath)
	metrics, err := r.dc.OpenTemporaryFont(family, variant, size)
	if err != nil {
		return -1
	}
	r.fontCache[key] = metrics.FontID
	if r.fontKeys == nil {
		r.fontKeys = make(map[int32]fontCacheKey)
	}
	if held, ok := r.fontKeys[metrics.FontID]; !ok || !text.IsSizedFontPath(key.path) || text.IsSizedFontPath(held.path) {
		r.fontKeys[metrics.FontID] = key
	}
	r.tempFontIDs = append(r.tempFontIDs, metrics.FontID)
	if settings := r.fonts.Registry.FontFeatureSettingsForPath(fontPath); len(settings) > 0 {
		if r.faceFeatureSettings == nil {
			r.faceFeatureSettings = make(map[int32][]textshape.FontFeature)
		}
		r.faceFeatureSettings[metrics.FontID] = settings
		r.hasFaceFeatureSettings.Store(true)
	}
	return metrics.FontID
}

// fontFeatureInputs is the feature state of a text run's font description
// that shaping needs, each input kept apart: features is Blink's
// Font::GetFontFeatures() with the font-variant-caps overlay (PaintLayer.
// FontFeatures), settings is FontDescription::FeatureSettings() (the
// font-feature-settings property) and alternates is the
// font-variant-alternates features.
//
// layer is the text's paint layer, which has the Font the text is shaped
// with and the text fragment's shape result (fontRuns); nil for a text
// drawn in the one font of its font ID.
//
// uprightVertical is set for an upright character of a vertical line
// (uprightVerticalFeatureInputs).
type fontFeatureInputs struct {
	features        []textshape.FontFeature
	settings        []textshape.FontFeature
	alternates      []textshape.FontFeature
	layer           *PaintLayer
	uprightVertical bool
}

// featureInputs returns the layer's fontFeatureInputs.
func (layer *PaintLayer) featureInputs() fontFeatureInputs {
	return fontFeatureInputs{
		features:   layer.FontFeatures,
		settings:   layer.FontFeatureSettings,
		alternates: layer.FontVariantAlternates,
		layer:      layer,
	}
}

// uprightVerticalFeatureInputs returns the layer's fontFeatureInputs for
// its upright characters in a vertical line: shapeFeatures makes the list
// text.UprightVerticalFeatures, which selects the glyph of the
// top-to-bottom shape layout measured.
func (layer *PaintLayer) uprightVerticalFeatureInputs() fontFeatureInputs {
	in := layer.featureInputs()
	in.uprightVertical = true
	return in
}

// shapeFeatures is the final feature list a run shaped with fontID uses:
// the face's ResolvedFeatures, then the run's own features. Mirrors
// ShapeRange inserting current_font->PlatformData().ResolvedFeatures()
// before the font's features (platform/fonts/shaping/harfbuzz_shaper.cc:
// 327-340 @ 5992657f556bcd9d207a4aca187488462f027cab). The resolved
// features are keyed to the face that shapes the run (fontID), so a
// fallback face gets its own. An upright character of a vertical line has
// text.UprightVerticalFeatures of the list: the shaper's vertical default
// goes ahead of the face's features too.
//
// Layout shapes with in.features alone, so a text this gives any other list
// is not drawn from layout's shape result: shapeResultToDraw names each
// source of one.
func (r *Renderer) shapeFeatures(fontID int32, in fontFeatureInputs) []textshape.FontFeature {
	hasDescriptors := r.hasFaceFeatureSettings.Load()
	if !hasDescriptors && len(in.alternates) == 0 && !in.uprightVertical {
		return in.features
	}
	var memo []shapeFeaturesMemoEntry
	if p := r.shapeFeaturesMemo.Load(); p != nil {
		memo = *p
	}
	for i := range memo {
		if memo[i].fontID == fontID && memo[i].in.sameAs(in) {
			return memo[i].result
		}
	}
	var descriptor []textshape.FontFeature
	if hasDescriptors {
		r.fontCacheMu.Lock()
		descriptor = r.faceFeatureSettings[fontID]
		r.fontCacheMu.Unlock()
	}
	result := in.features
	if resolved := resolveFontFeatures(descriptor, in.settings, in.alternates); len(resolved) > 0 {
		result = append(resolved, in.features...) // resolved never aliases an input
	}
	if in.uprightVertical {
		result = text.UprightVerticalFeatures(result)
	}
	next := make([]shapeFeaturesMemoEntry, 0, shapeFeaturesMemoSize)
	next = append(next, shapeFeaturesMemoEntry{fontID: fontID, in: in, result: result})
	next = append(next, memo[:min(len(memo), shapeFeaturesMemoSize-1)]...)
	r.shapeFeaturesMemo.Store(&next)
	return result
}

// shapeFeaturesMemoSize bounds shapeFeaturesMemo: enough for a run's font
// IDs (primary, small-caps, emphasis) across the layers being painted.
const shapeFeaturesMemoSize = 8

// shapeFeaturesMemoEntry is one memoized shapeFeatures result.
type shapeFeaturesMemoEntry struct {
	fontID int32
	in     fontFeatureInputs
	result []textshape.FontFeature
}

// sameAs reports whether in and o are the same description inputs: the
// same slices (a PaintLayer's feature lists are built once and never
// modified), compared by identity, for the same orientation.
func (in fontFeatureInputs) sameAs(o fontFeatureInputs) bool {
	return in.uprightVertical == o.uprightVertical &&
		sameFeatureSlice(in.features, o.features) &&
		sameFeatureSlice(in.settings, o.settings) &&
		sameFeatureSlice(in.alternates, o.alternates)
}

func sameFeatureSlice(a, b []textshape.FontFeature) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// resolveFontFeatures is a face's ResolvedFeatures: the
// font-variant-alternates features, then the face's @font-face
// font-feature-settings descriptor features that neither the
// font-feature-settings property nor the alternates name. Mirrors
// CSSFontFace::GetFontData merging the descriptor into the face's
// FontDescription (core/css/css_font_face.cc:149-151), then
// FontDescription::MergeFontFeatureSettingsWithDescriptor and
// ResolveFontFeatures (platform/fonts/font_description.cc:549-576), whose
// result becomes the face's FontPlatformData::ResolvedFeatures
// (core/css/binary_data_font_face_source.cc:58), all @
// 5992657f556bcd9d207a4aca187488462f027cab. The result never aliases its
// inputs.
func resolveFontFeatures(descriptor, settings, alternates []textshape.FontFeature) []textshape.FontFeature {
	resolved := resolveFontFeatureSettingsDescriptor(settings, descriptor)
	if len(alternates) == 0 {
		return resolved
	}
	return append(slices.Clip(alternates), resolveFontFeatureSettingsDescriptor(alternates, resolved)...)
}

// closeTempFonts releases every fontID openFont produced during the
// current Render call, then drops the per-render fontCache. Permanent-
// range fontIDs close to no-op at the provider level. The cache is
// cleared so the next Render re-opens (and re-defers-close) cleanly —
// without this, a stale fontID could survive into the next render
// where the provider may have recycled the underlying slot.
//
// Called via defer from each public Render entry point.
func (r *Renderer) closeTempFonts() {
	r.fontCacheMu.Lock()
	defer r.fontCacheMu.Unlock()
	for _, id := range r.tempFontIDs {
		_ = r.dc.CloseTemporaryFont(id)
	}
	r.tempFontIDs = r.tempFontIDs[:0]
	if len(r.fontCache) > 0 {
		r.fontCache = make(map[fontCacheKey]int32)
		r.fontKeys = nil
	}
	r.faceFeatureSettings = nil
	r.hasFaceFeatureSettings.Store(false)
	r.shapeFeaturesMemo.Store(nil)
}

// Render paints the box tree onto the image. Clears the entire underlying
// DrawContext to white first; intended for the standalone case where the DC
// owns the whole image. Embedded callers (e.g. WebInteractor inside a larger
// mancini scene) should use [RenderEmbedded] instead so the surrounding DC
// content isn't blanked.
//
// Implements CSS 2.1 Appendix E paint order (simplified).
func (r *Renderer) Render(boxes []*layout.Box) {
	// The base background color behind the view background (ViewPainter::
	// PaintRootGroup, view_painter.cc:36-74 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	r.renderOnBase(boxes, color.RGBA{R: 255, G: 255, B: 255, A: 255})
}

// paintPassDoneHook, when set, runs at the end of each paint pass
// (endPaintPass). Tests set it to assert the renderer's passes left no
// Push/Pop imbalance.
var paintPassDoneHook func(*Renderer)

// endPaintPass ends a paint pass (paintPassDoneHook).
func (r *Renderer) endPaintPass() {
	if paintPassDoneHook != nil {
		paintPassDoneHook(r)
	}
}

// beginPaintPass starts a paint pass over an embedder viewport of
// viewportW×viewportH (0×0: the target is the viewport), dropping what the
// previous pass kept. Callers defer closeTempFonts.
func (r *Renderer) beginPaintPass(viewportW, viewportH float64) {
	r.embeddedViewport.W = viewportW
	r.embeddedViewport.H = viewportH
	r.svgImagesForContainer = nil
	r.inlineNodesBelow = nil
	r.tempFontIDs = r.tempFontIDs[:0]
	r.externalSVG = newExternalSVGCache(r.externalSVGFetcher)
}

// newChildRenderer returns a renderer painting into buf for an offscreen
// effect or resource buffer (a filter source, a mask, a clip), sharing the
// paint pass's external SVG cache, so a filter nested there fetches and
// builds its documents once with the rest of the paint, and its fonts, so
// text there is painted in the faces it was laid out in, the page's
// @font-face faces included.
func (r *Renderer) newChildRenderer(buf *image.RGBA) *Renderer {
	c := NewRendererForImage(buf)
	c.externalSVG = r.externalSVGs()
	c.fonts = r.fonts
	return c
}

// externalSVGs is the paint pass's external SVG cache, made on first use
// outside a paint pass (a filter built directly).
func (r *Renderer) externalSVGs() *externalSVGCache {
	if r == nil {
		return nil
	}
	if r.externalSVG == nil {
		r.externalSVG = newExternalSVGCache(r.externalSVGFetcher)
	}
	return r.externalSVG
}

// renderOnBase paints a whole document over the frame view's base
// background color (LocalFrameView::BaseBackgroundColor): white for a
// page, transparent for an SVG image (IsolatedSVGDocumentHost,
// core/svg/graphics/isolated_svg_document_host.cc:148 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so only the document's own
// backgrounds paint there. Each call is a new paint pass.
func (r *Renderer) renderOnBase(boxes []*layout.Box, base color.RGBA) {
	defer r.endPaintPass()
	r.beginPaintPass(0, 0)
	defer r.closeTempFonts()

	if base.A != 0 {
		r.dc.SetColor(base)
		r.dc.Clear()
	}

	r.paintBoxes(boxes)
}

// RenderEmbedded paints the box tree onto the DrawContext without calling
// dc.Clear(). The white canvas background is painted with FillRectangle
// scoped to (0,0)-(viewportW,viewportH), so any clip the caller pushed is
// respected and pixels outside the viewport are left untouched. Use this
// when the renderer's DrawContext is shared with other UI components
// (e.g. mancini's WebInteractor).
//
// The viewport is also recorded so the view background
// (ViewPainter.PaintRootElementGroup) covers only that rectangle.
func (r *Renderer) RenderEmbedded(boxes []*layout.Box, viewportW, viewportH float64) {
	defer r.endPaintPass()
	r.beginPaintPass(viewportW, viewportH)
	defer r.closeTempFonts()

	r.dc.SetColor(color.RGBA{R: 255, G: 255, B: 255, A: 255})
	r.dc.FillRectangle(0, 0, viewportW, viewportH)

	r.paintBoxes(boxes)
}

// buildNodeBoxIndex populates r.nodeBoxIndex with a node→first-box mapping
// by walking every box tree in boxes. For nodes that map to multiple boxes
// (e.g. inline split across lines), only the first box encountered is stored;
// for perspective lookup this is sufficient since we only need the style and
// position of the container.
func (r *Renderer) buildNodeBoxIndex(boxes []*layout.Box) {
	r.nodeBoxIndex = make(map[*html.Node]*layout.Box)
	var walk func(*layout.Box)
	walk = func(b *layout.Box) {
		if b == nil {
			return
		}
		if b.Node != nil {
			if _, exists := r.nodeBoxIndex[b.Node]; !exists {
				r.nodeBoxIndex[b.Node] = b
			}
		}
		for _, child := range b.Children {
			walk(child)
		}
	}
	for _, b := range boxes {
		walk(b)
	}
}

// paintBoxes performs the per-box paint pass shared by [Render] and
// [RenderEmbedded]. The base background fill (white, or none for an SVG image) is the caller's responsibility; the
// view background is painted from the root layer (paintViewBackground).
func (r *Renderer) paintBoxes(boxes []*layout.Box) {
	// LOU-344: reset the per-render ::selection bookkeeping. Both maps are
	// populated lazily by drawText, so a fresh nil map here is enough —
	// avoids stale per-node consumed-offset counts or cached pseudo-styles
	// leaking from a prior Render call on the same *Renderer (the test
	// harness's two-pass JS-mutation re-layout in RenderHTMLToFileWithBase
	// constructs a fresh Renderer per pass, so this mainly guards reuse by
	// other callers, e.g. mancini's WebInteractor).
	r.selectionStyleCache = nil
	r.selectionTextConsumed = nil
	// LOU-349: same reset for ::target-text's parallel per-render
	// bookkeeping. targetTextStyleCache is its own map (see that field's
	// doc comment), but findOriginatingTextNode's consumed-offset tracking
	// (selectionTextConsumed) is intentionally SHARED with ::selection —
	// both pseudo-elements resolve the same fragment's originating text
	// node via the same per-box call in drawText, so a second independent
	// counter would double-consume and desync node-local offsets.
	r.targetTextStyleCache = nil
	// LOU-354: same reset for ::highlight(name)'s per-render style cache.
	r.customHighlightStyleCaches = nil
	// LOU-352: same reset for the highlight-cascade chain caches (see that
	// field's doc comment).
	r.highlightChainStyleCaches = nil

	// Build the node→box index used by parentPerspectiveContext to resolve
	// the perspective-establishing layout parent for out-of-flow (abspos) children.
	r.buildNodeBoxIndex(boxes)
	r.updateFrameCaret()
	r.transformTree = newTransformTreeBuilder(r.parentPerspective, r.layoutParentBox)
	r.context3D = nil
	r.unculledBelow = make(map[*PaintLayer]bool)
	// Phase 6: detect reference cycles in each document's id map.
	// Cycle-flagged resources (a self-referential `<mask>`, two masks
	// pointing at each other, etc.) are treated as `none` at paint time so
	// the painters don't infinite-loop. Mirrors Blink's
	// SVGResourcesCycleSolver pass that runs before any paint dispatch.
	solveSVGResourceCycles(boxes)
	// Paint via PaintLayer tree (CSS 2.1 Appendix E stacking order). The
	// view paints the canvas background from inside the root layer's paint
	// (paintViewBackground); the root and a propagating body skip their own
	// (backgroundTransfersToView).
	for i, box := range boxes {
		layer := BuildPaintTree(box)
		if i == 0 {
			r.view = newViewPainter(r, box, layer)
		}
		r.clipTree = newClipTreeBuilder(layer)
		exitViewClip := func() {}
		if i == 0 {
			exitViewClip = r.view.enterOverflowClip(r)
		}
		r.paintLayer(layer)
		exitViewClip()
	}
}

// IsViewportDefiningBody reports whether the given box is the BODY element
// whose `overflow` property propagates to the viewport per CSS Overflow 3
// §3.3 ("Overflow viewport propagation"): the document's viewport-defining
// element (layout.LayoutInputNode.ViewportDefiningElement, Blink's
// Document::ViewportDefiningElement) when that is the body and not the
// root. Blink consults it lazily at consumer sites
// (`LayoutView::CalculateScrollbarModes`, `ViewPainter::
// PaintRootElementGroup`); louis14 mirrors that pattern by querying it at
// paint-layer construction.
//
// When this returns true, callers should treat the body's own `overflow` as
// `visible` (no body-local clip) — the actual overflow is owned by the
// viewport instead.
func IsViewportDefiningBody(box *layout.Box) bool {
	if box == nil || box.Node == nil || box.Node.TagName != "body" || box.LayoutNode == nil {
		return false
	}
	return box.LayoutNode == box.LayoutNode.ViewportDefiningElement()
}

// clampColor clamps RGBA values to [0,255] and returns a color.RGBA.
func clampColor(rv, g, b, a float64) color.RGBA {
	clamp := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	return color.RGBA{R: clamp(rv), G: clamp(g), B: clamp(b), A: clamp(a)}
}

// lookupSVGResources returns the id map of the painting layer's document
// (LayoutInputNode.TreeScopeSVGResources on its document element, the
// nearest one up its box's ancestors): url() references resolve per
// document, as in Blink's TreeScope. nil outside a layer's paint or in a
// document without SVG. A layer without a box takes the view's document.
func (r *Renderer) lookupSVGResources() *svg.SVGResourceRegistry {
	if r == nil {
		return nil
	}
	var box *layout.Box
	switch {
	case r.paintingLayer != nil && r.paintingLayer.Box != nil:
		box = r.paintingLayer.Box
	case r.view != nil && r.view.rootLayer != nil:
		box = r.view.rootLayer.Box
	}
	for ; box != nil; box = box.Parent {
		if box.LayoutNode != nil && box.LayoutNode.IsDocumentElement() {
			return box.LayoutNode.TreeScopeSVGResources
		}
	}
	return nil
}

// solveSVGResourceCycles flags the reference cycles in the id map of every
// document under boxes, nested ones included.
func solveSVGResourceCycles(boxes []*layout.Box) {
	for _, b := range boxes {
		if b.LayoutNode != nil && b.LayoutNode.TreeScopeSVGResources != nil {
			svg.SolveResourceCycles(b.LayoutNode.TreeScopeSVGResources)
		}
		solveSVGResourceCycles(b.Children)
	}
}

// paintLayer paints a PaintLayer and its descendants using the pre-built
// stacking order.
//
// 3D rendering contexts. The root of a context draws the context's layers
// itself, depth-sorted (paintRenderingContext3D); such a layer reached in
// paint order is skipped, except while the root draws it.
func (r *Renderer) paintLayer(layer *PaintLayer) {
	if layer == nil {
		return
	}
	outerLayer := r.paintingLayer
	r.paintingLayer = layer
	defer func() { r.paintingLayer = outerLayer }()
	if c := r.context3D; c != nil && c.units[layer] {
		if layer == c.drawing.layer {
			r.paintLayerContents(layer)
		}
		return
	}
	if r.transformTree != nil && layer.Box != nil {
		if node := r.transformTree.node(layer.Box); node != nil && node.RenderingContextRoot == layer.Box {
			defer r.enterLocalBorderBoxClip(layer)()
			r.paintRenderingContext3D(layer, node)
			return
		}
	}
	r.paintLayerContents(layer)
}

// paintLayerContents paints one layer at its place in the stacking order.
// All paint decisions use pre-computed fields — no Style access.
func (r *Renderer) paintLayerContents(layer *PaintLayer) {
	if layer.HiddenFrameDocument {
		return
	}
	outerLayer := r.paintingLayer
	r.paintingLayer = layer
	defer func() { r.paintingLayer = outerLayer }()
	if outer, ok := r.enterFrameView(layer); ok {
		defer func() { r.view = outer }()
		defer r.view.enterOverflowClip(r)()
		r.pushClipBarrier()
		defer r.popClipNode()
	}
	if c := r.context3D; c != nil && layer == c.drawing.layer {
		// drawPolygon has set up the polygon's clip and projection.
		r.pushClipBarrier()
		defer r.popClipNode()
	}
	// visibility:hidden suppresses only the layer's own content
	// (paintLayerContent); its effects, child layers and visible descendants
	// still paint (LOU-725). A hidden filtered element's filter thus still
	// evaluates against its visible descendants, or a transparent input
	// (Filter Effects 1 §3.3).
	if layer.Opacity <= 0 {
		return
	}
	// CSS Transforms L2 §11: `backface-visibility: hidden`.
	if r.skipsBackfaceCulledSubtree(layer) {
		return
	}
	if r.needsEffect(layer) && !r.effectCanUseCurrentClipAsOutputClip(layer) {
		// No output clip: all clips end. The layer enters its own inside the
		// effect (paintLayerContentDirectNoOpacityGroup).
		defer r.switchToClip(nil)()
	} else {
		defer r.enterLocalBorderBoxClip(layer)()
	}
	if r.paintsBackdrop(layer) {
		r.paintLayerWithBackdrop(layer)
		return
	}
	r.paintLayerEffects(layer, r.paintLayerWithFilter)
}

// needsEffect reports whether layer paints as a group: with opacity, a blend
// mode, or isolation. Mirrors NeedsEffectIgnoringClipPathAnd2DScale
// (core/paint/paint_property_tree_builder.cc:1894 @
// feb46ee808abee961e9321277b70b55697d3f8ad), without the effects whose output
// clip changes nothing: a mask's contents, absolute and fixed ones included,
// all paint under its MaskClip, which is under the current clip (UpdateEffect,
// :2445 @ feb46ee8; :2182 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a
// box with a filter or a backdrop-filter contains every out-of-flow descendant.
func (r *Renderer) needsEffect(layer *PaintLayer) bool {
	return !layer.paintsMask() && (r.hasOpacityOrBlendMode(layer) || layer.isIsolatedGroup())
}

// hasOpacityOrBlendMode reports whether layer composites with an opacity or a
// blend mode of its own.
func (r *Renderer) hasOpacityOrBlendMode(layer *PaintLayer) bool {
	return r.effectOpacity(layer) < 1 || hasBlendMode(layer)
}

// isIsolatedGroup reports whether layer paints into a buffer of its own for a
// descendant that blends or filters its backdrop (paintLayerIsolated).
//
// CSS Compositing 1 §8: a stacking context that contains a blended
// descendant must be rendered as an isolated group — into an offscreen
// buffer initialised to transparent black — before being alpha-
// composited onto the canvas. Inside the isolation buffer the blended
// descendant sees the parent group's own painted content (and only
// that) as its backdrop, so overflow past the parent's painted area
// blends against transparent (which per Compositing 1 §10.3 reduces to
// the source colour) rather than against the canvas underneath.
// Mirrors Blink's PaintLayer isolation promotion at paint_layer.cc @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// CSS Filter Effects 2 §3.5: a Backdrop Root that contains a descendant
// with backdrop-filter must render its subtree into an isolated buffer
// so the descendant's backdrop sample is bounded by the backdrop-root
// rather than reaching out to the canvas underneath. Without this,
// applyBackdropFilter samples r.target — which holds the full canvas
// including ancestor content painted before this layer — and the
// descendant filter is computed against the wrong backdrop. The
// isolation buffer pre-fills to transparent black, so a descendant's
// backdrop-filter that samples outside the layer's own painted area
// sees transparent (not the ancestor canvas). Mirrors Blink's backdrop-
// root paint-property promotion at effect_paint_property_node.cc @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (layer *PaintLayer) isIsolatedGroup() bool {
	return layer.HasBlendingDescendant || (layer.IsBackdropRoot && layer.HasBackdropFilterDescendant)
}

// paintsMask reports whether layer paints through its mask image. A hidden box
// paints no mask image, so nothing masks its visible descendants:
// PaintLayerPainter paints the kMask phase only for a layer with visible
// content (paint_layer_painter.cc:525-531) and BoxFragmentPainter::PaintObject
// paints the mask only for a visible box (box_fragment_painter.cc:876 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (layer *PaintLayer) paintsMask() bool {
	return layer.HasMaskImage && layer.Visible
}

// paintOnCanvas runs paint with the draw context and target set to buf, whose
// draw context starts with no transform and no clip. The clips outside buf
// stay marked applied, so nothing painted into it applies them again. buf
// must start at pixel (0, 0): the draw context allocates its opacity groups
// and clip masks from there.
func (r *Renderer) paintOnCanvas(buf *image.RGBA, paint func()) {
	origDC, origTarget := r.dc, r.target
	r.dc, r.target = origDC.NewChildContext(buf), buf
	r.pushClipBarrier()
	paint()
	r.popClipNode()
	r.dc, r.target = origDC, origTarget
}

// paintLayerEffects paints layer through its own effects: mask, filter
// (paintFilter), blending, isolation, transform and opacity.
func (r *Renderer) paintLayerEffects(layer *PaintLayer, paintFilter func(*PaintLayer)) {
	// CSS mask-image: render subtree to offscreen buffer, apply mask, composite.
	if layer.paintsMask() {
		r.paintLayerWithMask(layer)
		return
	}

	// CSS Filters, inside the layer's effect node (opacity, mix-blend-mode).
	if layer.HasFilter {
		r.paintLayerWithEffect(layer, paintFilter)
		return
	}

	// CSS mix-blend-mode: the effect node over the layer's transformed content.
	if hasBlendMode(layer) {
		r.paintLayerWithEffect(layer, r.paintLayerContentDirectNoOpacityGroup)
		return
	}

	if layer.isIsolatedGroup() {
		r.paintLayerIsolated(layer)
		return
	}

	r.paintLayerContentDirect(layer)
}

// enterLayerTransform starts painting layer's content in its own
// transform: it first paints the view background when layer is the
// document element's (the view paints it in the root's PreTransform state,
// ViewPainter::PaintBoxDecorationBackground, view_painter.cc:183-201 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), then pushes and applies the
// layer's transform and enters its transform paint context. Reports
// whether the layer must not paint: its projection is edge-on (see
// applyTransforms) or its 4×4 is not invertible (isLayerTransformSingular).
// Pair with exitLayerTransform.
func (r *Renderer) enterLayerTransform(layer *PaintLayer) (singular bool) {
	r.paintViewBackground(layer)
	if r.appliesTransform(layer) {
		r.pushClipBarrier()
		singular = r.applyTransforms(layer) || !r.transformTree.node(layer.Box).Matrix.IsInvertible()
	}
	if layer.HasTransformPaint {
		r.transformDepth++
	}
	return singular
}

// appliesTransform reports whether layer paints under a transform of its
// own: a transform, or — for a 3D-rendering-context participant painted
// from the context base — its projection to that base.
func (r *Renderer) appliesTransform(layer *PaintLayer) bool {
	return layer.HasTransform || r.paintsFromContextBase(layer)
}

// exitLayerTransform undoes enterLayerTransform.
func (r *Renderer) exitLayerTransform(layer *PaintLayer) {
	if layer.HasTransformPaint {
		r.transformDepth--
	}
	if r.appliesTransform(layer) {
		r.popClipNode()
	}
}

// paintLayerWithMask renders the entire layer subtree into an offscreen buffer,
// generates or loads the mask image, and applies per-pixel alpha masking.
//
// Per CSS Masking Level 1:
//   - url() images use the mask's alpha channel (mask-mode: alpha)
//   - Gradients use the mask's luminance (mask-mode: luminance)
//   - The default mask-mode is "match-source" which selects between the two
//
// For each pixel: result.A = element.A * maskValue
// where maskValue is either mask.A (alpha mode) or luminance(mask) (luminance mode).
func (r *Renderer) paintLayerWithMask(layer *PaintLayer) {
	// Cull edge-on or non-invertible transforms before setting up the offscreen buffer.
	if r.isLayerTransformSingular(layer) {
		return
	}
	// The buffer is the layer's MaskClip, which clips its contents: the
	// enclosing pixel rect of the mask bounding box, the border box
	// (CSSMaskPainter::MaskBoundingBox, core/paint/css_mask_painter.cc:44-98;
	// UpdateMaskClip with gfx::ToEnclosingRect, core/paint/
	// paint_property_tree_builder.cc:1992-2005 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). mask-clip: no-clip and
	// mask-border outsets, which widen the box, are not ported.
	box := layer.maskBox()
	maskClip := geometry.ToEnclosingRect(boxRectF(box))
	bx, by, bw, bh := maskClip.Min.X, maskClip.Min.Y, maskClip.Dx(), maskClip.Dy()
	if maskClip.Empty() {
		// An empty mask clip: the contents paint nothing.
		r.paintViewBackground(layer)
		return
	}

	if !effectBufferUsable(bw, bh) {
		// Fallback: render without mask to avoid OOM.
		r.paintViewBackground(layer)
		r.paintLayerContent(layer)
		return
	}

	// Step 1: Render the element to an offscreen buffer.
	buf := image.NewRGBA(image.Rect(0, 0, bw, bh))
	r.paintOnCanvas(buf, func() {
		r.dc.Translate(float64(-bx), float64(-by))

		// Paint with transforms and opacity in the offscreen buffer.
		r.enterLayerTransform(layer)
		if r.effectOpacity(layer) < 1.0 {
			r.dc.PushGroup()
			r.paintLayerContent(layer)
			r.dc.PopGroupWithAlpha(r.effectOpacity(layer))
		} else {
			r.paintLayerContent(layer)
		}
		r.exitLayerTransform(layer)
	})

	// Step 2: Generate the mask image.
	maskVal := layer.MaskImage
	// Default mask-mode is match-source: for a mask-image of type <image>
	// (a CSS gradient or a raster image) the alpha values of the mask
	// layer image are used as the mask values — NOT luminance. Luminance
	// mode is the default only for an SVG <mask> element reference.
	// (CSS Masking Level 1 §6.4.)
	useLuminance := false
	var maskImg *image.RGBA

	// SVG fast path: if mask-image is `url(#id)` and the id resolves to
	// an SVG `<mask>` element in the document's SVG resource
	// registry, rasterize that mask's children into an alpha buffer and
	// apply with kDstIn directly. Mirrors Blink's
	// SVGMaskPainter::PaintSVGMaskForCSS dispatch (when the mask
	// reference resolves to an SVGMaskElement, take the SVG path; else
	// fall through to the CSS Images-3 image-or-gradient path). This
	// also implements the css-masking Phase 3 promise the foundation
	// claims (SVG `<mask>` resolution: mask-opacity-1d gate).
	//
	// Note: per CSS Masking 1 §3.7 the rendering order is filter →
	// mask → opacity → composite. The buffer above already had opacity
	// applied through PushGroup/PopGroupWithAlpha, so this branch repaints
	// the layer without it, masks that, then applies opacity in the
	// composite.
	//
	// The reference is the URL's fragment (of a list of layers, the first
	// one's), percent-decoded; a "%" that starts no escape stays
	// (CSSImageValue::NormalizedFragmentIdentifier, core/css/
	// css_image_value.cc:269 @ feb46ee808abee961e9321277b70b55697d3f8ad,
	// :189 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	src, afterURL, isURL := css.ConsumeURL(maskVal)
	if _, id := splitURLFragment(src); id != "" && (afterURL == "" || afterURL[0] == ',') {
		id = stdnet.LenientPercentDecode(id)
		if registry := r.lookupSVGResources(); registry != nil {
			if masker, ok := registry.LookupMasker(id); ok && masker != nil && masker.CycleState() != svg.SVGCycleHasCycle {
				// Repaint the layer WITHOUT opacity, into a fresh
				// buffer. We re-create `buf` because the existing
				// one above had opacity baked in via PushGroup.
				freshBuf := image.NewRGBA(image.Rect(0, 0, bw, bh))
				r.paintOnCanvas(freshBuf, func() {
					r.dc.Translate(float64(-bx), float64(-by))
					r.paintLayerContentDirectNoOpacityGroup(layer)
				})

				refBox := boxRectF(box)
				maskBuf := r.rasterizeSVGMask(masker, refBox, bw, bh, bx, by)
				if maskBuf != nil {
					applySVGMaskToBuffer(freshBuf, maskBuf, masker.MaskType)
					// CSS Masking 1 §3.7 rendering order: filter → mask →
					// opacity → composite.
					r.drawBufferWithOpacity(freshBuf, bx, by, r.effectOpacity(layer))
					return
				}
			}
		}
	}

	if css.IsGradient(maskVal) {
		// Gradient mask: <image> type → match-source resolves to alpha mode.
		maskImg = image.NewRGBA(image.Rect(0, 0, bw, bh))

		// Create a temporary renderer to draw the gradient into the mask buffer.
		maskR := &Renderer{
			dc:           r.dc.NewChildContext(maskImg),
			target:       maskImg,
			fonts:        r.fonts,
			imageFetcher: r.imageFetcher,
		}
		// The mask layer image is positioned over the element's border box
		// (default mask-origin), so the gradient must be drawn at the
		// element's box geometry within the offscreen buffer — the element
		// origin maps to (box.X-bx, box.Y-by) and the gradient spans the
		// border box's exact width/height. Drawing it over the buffer's
		// extent instead would shift the gradient line and the
		// per-row colour banding off the element's own paint geometry.
		maskR.drawLinearGradient(maskVal,
			box.X-float64(bx), box.Y-float64(by), box.Width, box.Height, box.Style)
	} else if isURL && afterURL == "" && strings.HasPrefix(src, "#") {
		// A reference to no <mask>, or to a cyclic one, is a transparent mask
		// (SVGMaskPainter::PaintSVGMaskLayer,
		// core/paint/svg_mask_painter.cc:282-286 @
		// feb46ee808abee961e9321277b70b55697d3f8ad, :281-285 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the element does not
		// show. But lookupSVGResources has only the document's ids, so an
		// element in a shadow tree, whose ids are its own tree's
		// (ElementStyleResources::LoadMaskSource, core/css/resolver/
		// element_style_resources.cc:430 @
		// feb46ee808abee961e9321277b70b55697d3f8ad, :381 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), stays unmasked.
		if !styledInShadowTree(layer.Box.Node) {
			return
		}
	} else if isURL && afterURL == "" {
		// Image mask: load the image and use its alpha channel.
		// A mask image is always an anonymous CORS request
		// (ElementStyleResources::LoadMaskSource and LoadPendingImages,
		// core/css/resolver/element_style_resources.cc:436, :541 @
		// feb46ee808abee961e9321277b70b55697d3f8ad; :387, :498 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		fetcher := images.FetcherWithCrossOrigin(r.layerImageFetcher(layer), html.CrossOriginAttributeAnonymous)
		loadedImg, err := images.LoadImageWithFetcher(src, fetcher)
		if err != nil {
			// An SVG image the raster decoder does not read is drawn as an
			// SVG document, at its concrete object size.
			if svgImage := images.LoadSVGImageWithFetcher(src, fetcher); svgImage != nil {
				size := layout.ConcreteObjectSizeF(naturalSizingInfoForSVG(svgImage.Sizing), geometry.SizeF{Width: box.Width, Height: box.Height})
				maskImg, _ = r.svgImageForContainer(svgImage, size, bw, bh).(*image.RGBA)
			}
		}
		switch {
		case maskImg != nil:
		case err == nil:
			// Scale/stretch mask image to element bounds (default mask-size: auto → cover).
			maskImg = image.NewRGBA(image.Rect(0, 0, bw, bh))
			imgBounds := loadedImg.Bounds()
			imgW := imgBounds.Dx()
			imgH := imgBounds.Dy()
			if imgW > 0 && imgH > 0 {
				for py := 0; py < bh; py++ {
					srcY := py * imgH / bh
					if srcY >= imgH {
						srcY = imgH - 1
					}
					for px := 0; px < bw; px++ {
						srcX := px * imgW / bw
						if srcX >= imgW {
							srcX = imgW - 1
						}
						r, g, b, a := loadedImg.At(imgBounds.Min.X+srcX, imgBounds.Min.Y+srcY).RGBA()
						maskImg.SetRGBA(px, py, color.RGBA{
							R: uint8(r >> 8),
							G: uint8(g >> 8),
							B: uint8(b >> 8),
							A: uint8(a >> 8),
						})
					}
				}
			}
		case images.ImageLoadIsAttempted(src, fetcher):
			// A failed image paints nothing (`image->CanRender()`,
			// core/paint/box_painter_base.cc:675, :1350 @
			// feb46ee808abee961e9321277b70b55697d3f8ad, :681, :1366 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the mask is
			// transparent, and the element does not show.
			return
		}
	}

	if maskImg == nil {
		// A value not supported (a list of layers, a shorthand with more than
		// the image, an id in a shadow tree), or an image that is not
		// requested for want of a fetcher: composite the element as it is.
		r.dc.DrawImage(buf, bx, by)
		return
	}

	// Step 3: Apply the mask — modulate element alpha by mask value.
	for py := 0; py < bh; py++ {
		for px := 0; px < bw; px++ {
			ei := buf.PixOffset(px, py)
			mi := maskImg.PixOffset(px, py)

			var maskFactor float64
			if useLuminance {
				// Luminance = 0.2126*R + 0.7152*G + 0.0722*B (sRGB coefficients).
				// Premultiplied alpha: un-premultiply first.
				ma := maskImg.Pix[mi+3]
				if ma == 0 {
					maskFactor = 0
				} else {
					maf := float64(ma) / 255.0
					mr := float64(maskImg.Pix[mi+0]) / 255.0 / maf
					mg := float64(maskImg.Pix[mi+1]) / 255.0 / maf
					mb := float64(maskImg.Pix[mi+2]) / 255.0 / maf
					lum := 0.2126*mr + 0.7152*mg + 0.0722*mb
					maskFactor = lum * maf
				}
			} else {
				// Alpha mode: use mask's alpha channel directly.
				maskFactor = float64(maskImg.Pix[mi+3]) / 255.0
			}

			// Multiply all RGBA channels by maskFactor (premultiplied alpha).
			buf.Pix[ei+0] = uint8(float64(buf.Pix[ei+0]) * maskFactor)
			buf.Pix[ei+1] = uint8(float64(buf.Pix[ei+1]) * maskFactor)
			buf.Pix[ei+2] = uint8(float64(buf.Pix[ei+2]) * maskFactor)
			buf.Pix[ei+3] = uint8(float64(buf.Pix[ei+3]) * maskFactor)
		}
	}

	// Step 4: Composite the masked buffer onto the canvas.
	r.dc.DrawImage(buf, bx, by)
}

// styledInShadowTree reports whether the element n, or the originating element
// of the pseudo-element n, is in a shadow tree. The parent of a
// ::scroll-button()'s or ::scroll-marker-group's node is its box's: a shadow
// host when the scroller is at the top of the host's shadow tree.
func styledInShadowTree(n *html.Node) bool {
	if n == nil {
		return false
	}
	if n.IsInShadowTree() {
		return true
	}
	pseudo, isPseudo := strings.CutPrefix(n.TagName, "::")
	return isPseudo && (css.IsScrollButtonPseudoElement(pseudo) || pseudo == css.PseudoElementScrollMarkerGroup) &&
		n.Parent != nil && n.Parent.GetShadowRoot() != nil
}

// layerFilter is a filtered layer's filter graph, its region set to the
// buffer the layer's content paints into, and the CTM split it was built
// for (prepareLayerFilter).
type layerFilter struct {
	filter  *filters.Filter
	mapping filters.Mapping
	// own is the layer's own projection, dm the draw context's device
	// matrix (dmAffine false when it is projective).
	own, dm  geometry.Transform
	dmAffine bool
}

// prepareLayerFilter builds layer's filter graph and sizes its buffer. paints
// is false when the layer paints nothing (its transform is singular or its
// CTM does not decompose); a nil layerFilter that paints falls back to
// unfiltered paint: no supported filter functions, or a buffer too large.
func (r *Renderer) prepareLayerFilter(layer *PaintLayer) (lf *layerFilter, paints bool) {
	// Cull edge-on or non-invertible transforms before setting up the offscreen buffer.
	if r.isLayerTransformSingular(layer) {
		return nil, false
	}
	box := layer.linesOrBorderBox()

	// The SaveLayer's CTM: the draw context's matrix (the ancestors') ∘ the
	// layer's own projection. Under a projective draw context the CTM is
	// taken relative to it, and the remainder is still drawn through it.
	own := r.ownLayerProjection(layer)
	dm, dmAffine := drawContextAffine(r.dc)
	ctm := own
	if dmAffine {
		ctm = dm.Mul(own)
	}

	// Build the filter graph; SVG `filter: url(#id)` references resolve
	// through the renderer's resource registry (lookupReferenceFilter).
	builder := r.newFilterEffectBuilder(layer)
	// The reference box: the border box, or, for a filter that moves pixels,
	// the bounding box of the layer and its self-painting descendants
	// (PaintLayer::UpdateFilterReferenceBox, core/paint/paint_layer.cc:
	// 2021-2044 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	paintBounds := r.localBoundingBoxIncludingSelfPaintingDescendants(layer).ToRectF()
	borderBox := boxRectF(box)
	referenceBox := borderBox
	if layer.hasFilterThatMovesPixels() {
		referenceBox = paintBounds
	}
	builder.ReferenceBox = referenceBox
	builder.FilterViewport = rectFFromRect(filters.SnapRectOut(borderBox))
	// SourceGraphic extent: the layer's paint bounds, which can extend beyond
	// the border box (positioned or overflowing descendants). For drop-shadow
	// the shadow is cast from the whole painted shape, so the source buffer
	// must cover it (drop-shadow-clipped).
	paintExtent := filters.SnapRectOut(paintBounds)
	// The graph runs in layer pixels: the builder maps its parameter-space
	// boxes and parameters into the layer; the source extent is mapped here.
	stages := builder.resolveStages(layer.Filters)
	filter, mapping, ok := r.layerSpaceFilter(ctm, builder, stages, func(m filters.Mapping) bool {
		sub, ok := m.ParamToLayerPixels(paintBounds)
		paintExtent = sub
		return ok
	})
	if !ok {
		return nil, false
	}
	if filter == nil {
		// No supported CSS filter functions (e.g. only url() references,
		// not yet handled) — paint without filtering rather than dropping
		// the element.
		return nil, true
	}

	// The buffer. A reference filter keeps its SVG region and a chain with a
	// url() stage the region its builder gave it; an empty SVG region falls
	// back to the source extent mapped through the filter, as before (exact
	// sizing for these is LOU-704). A shorthand-only chain is not cropped
	// (filters.Filter.EnsureRegion): its buffer holds the content and what
	// the chain draws from it, clipped to the device clip as Skia clips a
	// layer's bounds (get_layer_mapping_and_bounds, src/core/SkCanvas.cpp:
	// 570-600 @ skia d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e) and grown by
	// the filter's reach (filterLayerClip). Without a clip (a projective ancestor, or the
	// layer's own perspective) the chain keeps the region it had before.
	refPixels := builder.LayerReferenceBox()
	switch {
	case hasReferenceStage(stages):
		filter.EnsureRegion(refPixels.Union(paintExtent), false)
	case dmAffine:
		if clip, ok := r.filterLayerClip(filter, mapping); ok {
			filter.EnsureRegion(paintExtent, true)
			filter.FilterRegion = filter.FilterRegion.Intersect(clip)
		}
	}
	filter.EnsureRegion(refPixels, false)
	if region := filter.FilterRegion; region.Empty() || region.Dx() > 8000 || region.Dy() > 8000 {
		// Fallback: render without filters to avoid OOM.
		return nil, true
	}
	return &layerFilter{filter: filter, mapping: mapping, own: own, dm: dm, dmAffine: dmAffine}, true
}

// paintLayerWithFilter paints layer through its filter node: the subtree is
// recorded into a layer as the graph's SourceGraphic, the graph runs over it,
// and the output is drawn into the canvas.
//
// The filter node's local transform space is the layer's own transform
// (FragmentPaintPropertyTreeBuilder::UpdateFilter sets local_transform_space
// to context_.current.transform, paint_property_tree_builder.cc:2453 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and ConversionContext::
// StartEffect switches to it before pushing the filter's SaveLayerOp
// (paint_chunks_to_cc_layer.cc:690-731 @ a9f50e52). Skia then splits that
// CTM into the layer the graph runs in and the remainder the layer is drawn
// with (get_layer_mapping_and_bounds, src/core/SkCanvas.cpp:570-600; skif::
// Mapping::decomposeCTM, src/core/SkImageFilterTypes.cpp:259-298 @ skia
// d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e — see filters.Mapping). Opacity
// and blending belong to the parent effect node (paintLayerWithEffect).
func (r *Renderer) paintLayerWithFilter(layer *PaintLayer) {
	lf, paints := r.prepareLayerFilter(layer)
	r.paintPreparedFilter(layer, lf, paints)
}

// paintPreparedFilter is paintLayerWithFilter with the filter prepared
// (prepareLayerFilter).
func (r *Renderer) paintPreparedFilter(layer *PaintLayer, lf *layerFilter, paints bool) {
	switch {
	case !paints:
		return
	case lf == nil:
		// No filter to run, or a buffer too large: the content paints
		// unfiltered, and so does its backdrop (paintLayerWithBackdrop).
		r.paintLayerContentDirectNoOpacityGroup(layer)
		return
	}
	filter, mapping, own, dm, dmAffine := lf.filter, lf.mapping, lf.own, lf.dm, lf.dmAffine
	paramToLayer := mapping.ParamToLayer
	region := filter.FilterRegion
	bx, by := region.Min.X, region.Min.Y
	bw, bh := region.Dx(), region.Dy()

	// Render the layer subtree into the source buffer (filter-region sized).
	// Filter Effects 1 §3.3: a `visibility: hidden` element paints none of
	// its own content into the source, but its visible descendants do
	// (paintLayerContent), and the filter graph still evaluates.
	// The layer's own clips are its filter's output clip when the filter
	// moves pixels: the descendants then paint under the
	// PixelMovingFilterClipExpander, not under those clips. A filter that does
	// not move pixels has no expander, so its source is clipped as usual, as
	// is a layer whose own homography is singular, which has no local space
	// to clip the output in.
	ownH := homographyTransform(own)
	clipsOnOutput := layer.needsPixelMovingFilterClipExpander() &&
		(layer.HasCSSClip || layer.ClipPath != nil) && ownH.IsInvertible()
	buf := image.NewRGBA(image.Rect(0, 0, bw, bh))
	r.paintOnCanvas(buf, func() {
		// Layer pixel (bx, by) is buffer pixel (0, 0); the content paints in
		// its local space mapped into the layer.
		r.dc.Translate(float64(-bx), float64(-by))
		multiplyDCHomography(r.dc, projectiveHomography(paramToLayer))
		r.paintFilterSourceGraphic(layer, clipsOnOutput)
	})

	// Run the FilterEffect graph and composite the output back at the
	// filter region origin.
	filter.SetSourceImage(buf)
	out := filter.ApplyToSRGB()
	if out == nil {
		// The graph and its region are set (prepareLayerFilter), so only an
		// effect producing nothing gets here: the filtered output is empty.
		return
	}

	// Draw the layer through the remainder (fLayerToDevMatrix) on top of the
	// draw context's matrix: own ∘ paramToLayer⁻¹, which is dm⁻¹ when the
	// layer is device space. With the layer's own clips, the filter's output
	// clip, it is split as own ∘ fromLocal so they apply in between, in its
	// local space.
	var onDC geometry.Transform
	switch {
	case !mapping.LayerToDev.IsIdentity():
		onDC = own.Mul(paramToLayer.InverseOrIdentity())
	case dmAffine:
		onDC = dm.InverseOrIdentity()
	}
	if !clipsOnOutput {
		// The own clips, if any, clipped the source.
		r.dc.Push()
		multiplyDCHomography(r.dc, projectiveHomography(onDC))
		r.dc.DrawImage(out, bx, by)
		r.dc.Pop()
		return
	}
	// The split is taken on the z=0 homographies the draw context uses, so
	// own ∘ fromLocal is exactly onDC there even when own is 3D.
	fromLocal := ownH.InverseOrIdentity().Mul(homographyTransform(onDC))
	r.inOwnSpaceAndClips(layer, own, func() {
		multiplyDCHomography(r.dc, projectiveHomography(fromLocal))
		r.dc.DrawImage(out, bx, by)
	})
}

// inOwnSpaceAndClips runs paint with the layer's own projection on the draw
// context and its own clips (CSS clip, clip-path) applied.
func (r *Renderer) inOwnSpaceAndClips(layer *PaintLayer, own geometry.Transform, paint func()) {
	r.dc.Push()
	multiplyDCHomography(r.dc, projectiveHomography(own))
	r.pushOwnClips(layer)
	paint()
	r.popOwnClips(layer)
	r.dc.Pop()
}

// layerSpaceFilter builds builder's graph of stages in the layer space ctm
// decomposes into for it (skif::Mapping::decomposeCTM, src/core/
// SkImageFilterTypes.cpp:259-298 @ skia
// d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e), once: the capability is read
// from the stages (filterStagesCapability), the CTM decomposed, and the
// graph built with builder.Mapping set to the result. An integer
// translation is folded into LayerToDev (FoldIntegerTranslation). inLayer,
// when non-nil, maps the caller's own boxes into the layer before the build
// and reports false when it cannot. ok is false when the CTM does not
// decompose or inLayer fails; filter is nil, with ok, when no stage builds
// anything.
func (r *Renderer) layerSpaceFilter(ctm geometry.Transform, builder *FilterEffectBuilder, stages []filterStage, inLayer func(filters.Mapping) bool) (filter *filters.Filter, mapping filters.Mapping, ok bool) {
	capability, builds := filterStagesCapability(stages)
	if !builds {
		return nil, mapping, true
	}
	if !mapping.DecomposeCTM(ctm, capability, r.filterDecompositionCenter(ctm)) {
		return nil, mapping, false
	}
	mapping.FoldIntegerTranslation()
	builder.Mapping = mapping
	if inLayer != nil && !inLayer(mapping) {
		return nil, mapping, false
	}
	return builder.buildStages(stages), mapping, true
}

// filterLayerClip returns the draw context's clip in the filter layer's pixels,
// grown by the filter's reach so pixels just outside it still feed the
// filtered pixels inside: the layer bounds Skia keeps, the device clip mapped
// into the layer (fLayerToDevMatrix inverse) and expanded by the filter's
// required input (get_layer_mapping_and_bounds, src/core/SkCanvas.cpp:570-600
// @ skia d19e557ac3175dc4f9e52d86dd1476c4dfe06a3e). louis14 has no reverse
// MapRect (LOU-704), so the reach is the forward MapRect's largest outset per
// axis; it serves shorthand-only chains, whose primitives all report their
// reach that way.
func (r *Renderer) filterLayerClip(filter *filters.Filter, mapping filters.Mapping) (image.Rectangle, bool) {
	c := r.dc.ClipBounds()
	var inv geometry.Transform
	if !mapping.LayerToDev.GetInverse(&inv) {
		return image.Rectangle{}, false
	}
	layerClip, ok := filters.MapRectAsM33(inv, rectFFromRect(c))
	if !ok {
		return image.Rectangle{}, false
	}
	// No reach to measure leaves the region unclipped.
	return outsetByReach(filter, filters.SnapRectOut(layerClip))
}

// outsetByReach outsets rect by the filter's reach: on each axis, the larger
// distance its forward bounds mapping (Filter.MapRect) moves either edge, so
// the result covers both what the filter draws from rect and what it reads
// for rect. ok is false when the mapping is empty.
func outsetByReach(filter *filters.Filter, rect image.Rectangle) (image.Rectangle, bool) {
	m := filter.MapRect(rect)
	if m.Empty() {
		return image.Rectangle{}, false
	}
	padX := max(rect.Min.X-m.Min.X, m.Max.X-rect.Max.X, 0)
	padY := max(rect.Min.Y-m.Min.Y, m.Max.Y-rect.Max.Y, 0)
	return image.Rect(rect.Min.X-padX, rect.Min.Y-padY, rect.Max.X+padX, rect.Max.Y+padY), true
}

// maxEffectBufferDimension caps an offscreen effect buffer's width and
// height, in device pixels; a larger one paints without the effect, or, for
// SVG content painted as a group or in a shader, in several buffers
// (forEachSVGEffectBuffer).
const maxEffectBufferDimension = 4000

// effectBufferUsable reports whether an offscreen effect buffer w×h is
// non-empty and within maxEffectBufferDimension.
func effectBufferUsable(w, h int) bool {
	return w > 0 && h > 0 && w <= maxEffectBufferDimension && h <= maxEffectBufferDimension
}

// homographyTransform returns m's z=0 homography (projectiveHomography) as a
// transform with no z terms, so products and inverses of it match those of the
// homographies the draw context composes.
func homographyTransform(m geometry.Transform) geometry.Transform {
	return transformFromHomography(projectiveHomography(m))
}

// transformFromHomography is a 3×3 row-major z=0 homography as a transform
// with no z terms (projectiveHomography's inverse).
func transformFromHomography(h [9]float64) geometry.Transform {
	return geometry.TransformRowMajor(
		h[0], h[1], 0, h[2],
		h[3], h[4], 0, h[5],
		0, 0, 1, 0,
		h[6], h[7], 0, h[8])
}

// newFilterEffectBuilder returns a FilterEffectBuilder for layer's filters,
// with the renderer's resources and fetchers; the caller sets the boxes.
func (r *Renderer) newFilterEffectBuilder(layer *PaintLayer) *FilterEffectBuilder {
	return &FilterEffectBuilder{
		CurrentColor: layer.CurrentColor,
		Resources:    r.lookupSVGResources(),
		ExternalSVG:  r.externalSVGs(),
		ImageFetcher: r.layerImageFetcher(layer),
	}
}

// ownLayerProjection is the transform applyTransforms paints layer's content
// with on top of the draw context: its projection (layerProjection), or the
// identity when it paints under no transform of its own.
func (r *Renderer) ownLayerProjection(layer *PaintLayer) geometry.Transform {
	if !r.appliesTransform(layer) || r.transformTree == nil {
		return geometry.Transform{}
	}
	node := r.transformTree.node(layer.Box)
	if node == nil {
		return geometry.Transform{}
	}
	return r.layerProjection(layer, node)
}

// paintFilterSourceGraphic paints layer's content as its filter's
// SourceGraphic: in the layer's local space, which the caller has already
// mapped into the filter layer. With clipsOnOutput the layer's own clips are
// left to the filter output (UpdateCssClip and UpdateClipPathClip run before
// UpdateFilter, whose output_clip is the clip they leave,
// core/paint/paint_property_tree_builder.cc:4079-4082, 2485 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the descendants paint under
// the PixelMovingFilterClipExpander (:2512-2532).
func (r *Renderer) paintFilterSourceGraphic(layer *PaintLayer, clipsOnOutput bool) {
	// The canvas background is in the root's effect: the view paints it in
	// the root's LocalBorderBoxProperties with its PreTransform
	// (ViewPainter::PaintBoxDecorationBackground, view_painter.cc:183-188 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the root's filter
	// applies to it (compositing/root-element-filter).
	r.paintViewBackground(layer)
	if layer.HasTransformPaint {
		r.transformDepth++
	}
	if clipsOnOutput {
		expander := r.pushPixelMovingFilterClipExpander(layer)
		r.paintLayerContentWithoutOwnClips(layer)
		if expander {
			r.popClipNode()
		}
	} else {
		r.paintLayerContent(layer)
	}
	if layer.HasTransformPaint {
		r.transformDepth--
	}
}

// filterDecompositionCenter is the local point a perspective CTM's layer
// scale is measured at: the centre of the device clip mapped back through the
// CTM. Mirrors compute_decomposition_center without content bounds
// (src/core/SkCanvas.cpp:531-546 @ skia d19e557a).
func (r *Renderer) filterDecompositionCenter(ctm geometry.Transform) geometry.PointF {
	c := r.dc.ClipBounds()
	v := [4]float64{float64(c.Min.X+c.Max.X) / 2, float64(c.Min.Y+c.Max.Y) / 2, 0, 1}
	ctm.InverseOrIdentity().TransformVector4(&v)
	return geometry.PointF{X: v[0] / v[3], Y: v[1] / v[3]}
}

// backdropFilterOperations returns the operations the layer's backdrop is
// filtered with: its backdrop-filter followed by its filter, which Blink
// appends because the backdrop's effect node comes before the filter's
// (PaintLayer::UpdateBackdropFilters, paint_layer.cc:2601-2614 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (layer *PaintLayer) backdropFilterOperations() []css.FilterFunction {
	return append(slices.Clip(layer.BackdropFilters), layer.Filters...)
}

// applyBackdropFilter draws layer's filtered backdrop (CSS Filter Effects 2
// backdrop-filter): it reads the backdrop under the element's border box
// from r.target, runs ops over it, clips the result to the border box,
// honouring border-radius, and draws it through r.dc. ops is the
// backdrop-filter's, followed by the element's filter's when its content is
// filtered (backdropFilterOperations).
//
// paintLayerWithBackdrop calls it in the layer's own space, under its own
// clips, before the layer's effects paint: r.target is then the canvas the
// layer composites onto, and r.dc draws into it or into the layer's effect
// layer.
func (r *Renderer) applyBackdropFilter(layer *PaintLayer, ops []css.FilterFunction) {
	box := layer.linesOrBorderBox()

	// A logically zero-area border box paints no backdrop. Skip before
	// snapping to device pixels — otherwise floor/ceil on fractional Y
	// inflates 0 logical height to 1 device row and lets the filter
	// (e.g. invert) stamp a 1px-tall strip onto the canvas.
	if box.Width <= 0 || box.Height <= 0 {
		return
	}

	// The backdrop filter lives on an effect node in the element's local
	// transform space (PropertyTreeManager::PopulateCcEffectNode,
	// property_tree_manager.cc:1346-1360 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the backdrop under the
	// transformed bounds is read from the target, filtered in that space and
	// drawn back through the transform. The CTM splits as for a filter
	// (filters.Mapping): the graph runs in layer space (ParamToLayer, the
	// CTM's scale), which LayerToDev maps onto the target. Under a projective
	// draw context the backdrop is sampled untransformed.
	ctm, _ := drawContextAffine(r.dc) // the identity when projective

	// Element's border-box region, pixel-snapped: Blink's backdrop-filter
	// bounds are the reference box's PixelSnappedContouredBorder
	// (PaintLayer::BackdropFilterBounds, paint_layer.cc:2072-2078 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the same snapping as the
	// box's background.
	sx, sy, sw, sh := pixelSnap(box.X, box.Y, box.Width, box.Height)
	localBox := image.Rect(int(sx), int(sy), int(sx+sw), int(sy+sh))
	// The filtered backdrop shows only as far as the layer paints, the bounds
	// of its cc layers (measured in Chrome 159; see boxPaintBounds). They can
	// be smaller than localBox only for an inline that something empty widens.
	shown := localBox
	if layer.paintedLinesBoundingBox != layer.linesBoundingBox {
		shown = localBox.Intersect(snapRectF(r.boxPaintBounds(layer, false)))
		if shown.Empty() {
			return
		}
	}

	builder := r.newFilterEffectBuilder(layer)
	var layerBox image.Rectangle
	builder.ReferenceBox = rectFFromRect(localBox)
	builder.FilterViewport = rectFFromRect(localBox)
	filter, mapping, ok := r.layerSpaceFilter(ctm, builder, builder.resolveStages(ops), func(m filters.Mapping) bool {
		lb, ok := filters.MapRectAsM33(m.ParamToLayer, geometry.NewRectF(sx, sy, sw, sh))
		layerBox = snapRectF(lb)
		return ok
	})
	if !ok || filter == nil {
		return
	}

	// CSS Filter Effects 2 §3.4: the filter input is the backdrop content
	// within the element's filter region (border box). Samples the blur
	// kernel would pull from outside the border box are NOT canvas pixels
	// — that would import content the spec excludes from the backdrop
	// (e.g. green boxes painted before but outside the filter element).
	// Blink's compositor crops a backdrop filter's input to the layer
	// bounds with a mirror edge mode (paint_layer.cc:2612-2614 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	//
	// Our model: snapshot the backdrop for the region the chain reads in
	// layer space — the box outset by the chain's reach (outsetByReach) —
	// reflecting each sample into the border box, in local space, before
	// reading the target (sampleBackdrop). Pixels in the pad area thus
	// mirror the border box — as WPT's simulate-backdrop-blur.js reference
	// builds it.
	region, ok := outsetByReach(filter, layerBox)
	if !ok {
		region = layerBox
	}
	// Only the part that can reach the device clip is read and filtered, as
	// for a filter (filterLayerClip): a scaled-up box is not refused for its
	// layer-space size.
	if clip, ok := r.filterLayerClip(filter, mapping); ok {
		region = region.Intersect(clip)
	}
	if region.Empty() || region.Dx() > 8000 || region.Dy() > 8000 {
		return
	}
	backdrop := r.sampleBackdrop(region, localBox, mapping, ctm)

	filter.FilterRegion = region
	filter.SetSourceImage(backdrop)
	out := filter.ApplyToSRGB()
	if out == nil {
		return
	}

	// Clip the filtered backdrop to the element's border box, honouring
	// border-radius, then draw it back. The clip is the reason a
	// backdrop-filter element with rounded corners does not tint outside
	// its rounded shape. The clip is built in local space, under the CTM;
	// the backdrop is drawn in layer space.
	r.dc.Push()
	if hasBorderRadius(layer) {
		r.buildRoundedRectPath(sx, sy, sw, sh, layer.BorderRadius)
	} else {
		r.dc.DrawRectangle(sx, sy, sw, sh)
	}
	// Blink hands this shape to cc as BackdropFilterInfo::bounds
	// (PopulateBackdropFilterIfNeeded, paint_property_tree_builder.cc:
	// 4186-4212 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); viz clips the
	// filtered backdrop to it anti-aliased (viz-side, not in Blink's tree).
	clipPath(r.dc, graphics.AntiAliased, textshape.ClipOpIntersect)
	if shown != localBox {
		r.clipContouredRect(FloatRoundedRect{Rect: rectFFromRect(shown)}, textshape.ClipOpIntersect, graphics.AntiAliased)
	}
	if !mapping.ParamToLayer.IsIdentity() {
		multiplyDCHomography(r.dc, projectiveHomography(mapping.ParamToLayer.InverseOrIdentity()))
	}
	r.dc.DrawImage(out, region.Min.X, region.Min.Y)
	r.dc.Pop()
}

// mirrorPixelCentre mirrors the pixel-centre coordinate v into the pixel
// centres of [lo, hi): mirrorCoord, kept off the edge line by half a pixel,
// so a sample never sits on the edge. An empty range returns lo.
func mirrorPixelCentre(v, lo, hi float64) float64 {
	if hi <= lo {
		return lo
	}
	return min(max(mirrorCoord(v, lo, hi), lo+0.5), hi-0.5)
}

// mirrorPixel is the pixel of [lo, hi) the mirrored centre of pixel v lands
// on: the edge pixel repeats once (Skia's SkTileMode::kMirror).
func mirrorPixel(v, lo, hi int) int {
	return int(math.Floor(mirrorPixelCentre(float64(v)+0.5, float64(lo), float64(hi))))
}

// sampleBackdrop returns the backdrop for region, in layer space. Each layer
// pixel's centre is mapped back to local space and mirrored onto the box's
// pixel centres (mirrorPixelCentre, in local space, so a rotated box reflects
// only its own pixels), then read from the target through ctm bilinearly,
// with the taps clamped to the box's device bounds. An integer translation
// reads target pixels directly, so nothing outside the box is read; under a
// rotation or skew a tap can still reach a pixel within half a pixel of the
// box's edge, as any bilinear read of the edge does.
func (r *Renderer) sampleBackdrop(region, box image.Rectangle, mapping filters.Mapping, ctm geometry.Transform) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, region.Dx(), region.Dy()))
	tb := r.target.Bounds()
	a, b, c := ctm.Rc(0, 0), ctm.Rc(0, 1), ctm.Rc(0, 3)
	d, e, f := ctm.Rc(1, 0), ctm.Rc(1, 1), ctm.Rc(1, 3)
	if mapping.ParamToLayer.IsIdentity() && ctm.IsIdentityOrIntegerTranslation() {
		// Exact pixel centres: copy. Unlike the general path, which clamps
		// its taps to the target, a pixel off the target stays transparent.
		tx, ty := int(c), int(f)
		cols := make([]int, region.Dx())
		for x := range cols {
			cols[x] = mirrorPixel(region.Min.X+x, box.Min.X, box.Max.X) + tx
		}
		for y := 0; y < region.Dy(); y++ {
			sy := mirrorPixel(region.Min.Y+y, box.Min.Y, box.Max.Y) + ty
			if sy < tb.Min.Y || sy >= tb.Max.Y {
				continue
			}
			for x, sx := range cols {
				if sx < tb.Min.X || sx >= tb.Max.X {
					continue
				}
				copy(out.Pix[out.PixOffset(x, y):][:4], r.target.Pix[r.target.PixOffset(sx, sy):][:4])
			}
		}
		return out
	}
	toLocal := mapping.ParamToLayer.InverseOrIdentity()
	la, lb, lc := toLocal.Rc(0, 0), toLocal.Rc(0, 1), toLocal.Rc(0, 3)
	ld, le, lf := toLocal.Rc(1, 0), toLocal.Rc(1, 1), toLocal.Rc(1, 3)
	devBox, ok := filters.MapRectAsM33(ctm, rectFFromRect(box))
	if !ok {
		return out
	}
	// The pixels whose centres lie inside the box's device bounds.
	tap := snapRectF(devBox).Intersect(tb)
	if tap.Empty() {
		return out
	}
	minX, maxX := float64(box.Min.X), float64(box.Max.X)
	minY, maxY := float64(box.Min.Y), float64(box.Max.Y)
	for y := 0; y < region.Dy(); y++ {
		py := float64(region.Min.Y+y) + 0.5
		for x := 0; x < region.Dx(); x++ {
			px := float64(region.Min.X+x) + 0.5
			qx := mirrorPixelCentre(la*px+lb*py+lc, minX, maxX)
			qy := mirrorPixelCentre(ld*px+le*py+lf, minY, maxY)
			out.SetRGBA(x, y, graphics.SampleBilinearPremultiplied(r.target, a*qx+b*qy+c, d*qx+e*qy+f, tap.Min.X, tap.Min.Y, tap.Max.X-1, tap.Max.Y-1))
		}
	}
	return out
}

// paintLayerIsolated renders a stacking-context layer's full subtree into an
// offscreen buffer initialised to transparent black, then alpha-composites
// the buffer through r.dc with normal (source-over) compositing. The buffer
// is sized to cover both the layer's own box and the union of all descendant
// border boxes, so an overflowing blended descendant still paints its full
// extent inside the isolation group.
//
// This is the implementation of CSS Compositing 1 §8's "parent group" rule:
// when a layer contains a descendant with mix-blend-mode != normal, that
// descendant's blend operates against the parent group's painted content
// (the contents of this isolation buffer), not against whatever the canvas
// already holds underneath the parent group. Where the blender overflows
// past the parent's painted area, the backdrop within the buffer is
// transparent black, and Compositing 1 §10.3 reduces the blend operation to
// the source colour — exactly what reftests like
// mix-blend-mode-overflowing-child and mix-blend-mode-parent-with-border-
// radius assert.
//
// Mirrors Blink's PaintLayer isolation step (paint_layer_painter.cc /
// paint_layer.cc) at SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func (r *Renderer) paintLayerIsolated(layer *PaintLayer) {
	// Cull edge-on or non-invertible transforms before setting up the offscreen buffer.
	if r.isLayerTransformSingular(layer) {
		return
	}
	box := layer.Box
	if box == nil {
		r.paintLayerContent(layer)
		return
	}

	// Buffer extent: the layer's paint bounds, so an overflowing blended
	// descendant is fully captured.
	extent := filters.SnapRectOut(r.localBoundingBoxIncludingSelfPaintingDescendants(layer).ToRectF())
	bx, by := extent.Min.X, extent.Min.Y
	bw, bh := extent.Dx(), extent.Dy()
	if bw <= 0 || bh <= 0 || bw > 8000 || bh > 8000 {
		// Buffer would be empty or unreasonably large — fall back to a
		// non-isolated paint. Better to mispaint the blend than to OOM.
		r.paintLayerContentDirect(layer)
		return
	}

	// Render the layer subtree into the buffer (transparent black init).
	buf := image.NewRGBA(image.Rect(0, 0, bw, bh))

	// Inside the isolation, paint WITHOUT the PushGroup/PopGroupWithAlpha
	// opacity wrap: PushGroup swaps dc.im to a fresh buffer for the
	// group, but r.target stays pointed at `buf` — so a descendant's
	// backdrop-filter sees the empty buf instead of the layer's painted
	// content. Apply opacity by post-modulating the alpha channel of buf
	// at composite-out time, which preserves the same composited result
	// (per CSS Color §15: applying alpha to premultiplied colour values
	// before source-over composite is equivalent to PushGroup with the
	// same alpha). Mirrors Blink's PaintLayer using SkBlendMode::kSrcOver
	// with a constant-alpha layer rather than a separate group surface
	// for opacity-only stacking contexts (paint_layer_painter.cc @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	r.paintOnCanvas(buf, func() {
		r.dc.Translate(float64(-bx), float64(-by))
		r.paintLayerContentDirectNoOpacityGroup(layer)
	})

	r.drawBufferWithOpacity(buf, bx, by, r.effectOpacity(layer))
}

// drawBufferWithOpacity draws buf, painted in the local space of the draw
// context, with its corner at (x, y) and modulated by opacity: under the
// context's matrix and clip and into its open opacity group. It scales buf's
// pixels in place. Blink enters an
// effect's output clip and transform space before it pushes the effect's
// SaveLayerAlphaOp (ConversionContext::StartEffect, platform/graphics/
// compositing/paint_chunks_to_cc_layer.cc:719-786 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :674-734 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) drawBufferWithOpacity(buf *image.RGBA, x, y int, opacity float64) {
	applyConstantAlphaToBuffer(buf, opacity)
	r.dc.DrawImage(buf, x, y)
}

// paintLayerContentDirectNoOpacityGroup paints layer's content in its clip and
// its transform, the view background included. The caller applies the layer's
// opacity: around it (paintLayerContentDirect) or at composite-out time
// (typically paintLayerIsolated), so that r.target stays pointed at the surface
// the layer is actually painting into — necessary for descendants whose
// backdrop-filter samples r.target.
//
// The clip is entered here, inside the layer's effect, because it is not
// applied yet when the effect has no output clip
// (effectCanUseCurrentClipAsOutputClip).
//
// A flattened transform that maps the box to a zero-area quad (edge-on,
// e.g. rotateX(90deg) under the default flat transform-style) makes the
// layer and its subtree paint nothing — Blink culls such a layer because
// its concatenated transform is non-invertible and its visual rect is
// empty (GeometryMapper / TransformPaintPropertyNode invertibility,
// paint_property_tree_builder.cc @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
// So does a layer whose own 4×4 is not invertible (scale3d(2, 2, 0); cc
// node_and_ancestors_are_animated_or_invertible, see
// isLayerTransformSingular). The Push/Pop and transformDepth stay balanced
// so the paint walk stays consistent.
func (r *Renderer) paintLayerContentDirectNoOpacityGroup(layer *PaintLayer) {
	defer r.enterLocalBorderBoxClip(layer)()
	if transformSingular := r.enterLayerTransform(layer); !transformSingular {
		r.paintLayerContent(layer)
	}
	r.exitLayerTransform(layer)
}

// paintLayerContentDirect paints layer's content in its opacity and its
// transform, the view background included, without paintLayerEffects's
// branches for mask, filter, blend mode and isolation: its last step, and
// paintLayerIsolated's fallback for a layer that owns none of those.
//
// The opacity group (CSS Color 4 §14.2) is outside the transform, as the
// effect is in Blink: the view background of the document element's
// layer, which enterLayerTransform paints before the transform, is in the
// root's effect (ViewPainter::PaintBoxDecorationBackground paints it in
// the root's LocalBorderBoxProperties with its PreTransform,
// view_painter.cc:183-188 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) paintLayerContentDirect(layer *PaintLayer) {
	opacity := r.effectOpacity(layer)
	if opacity < 1.0 {
		r.dc.PushGroup()
	}
	r.paintLayerContentDirectNoOpacityGroup(layer)
	if opacity < 1.0 {
		r.dc.PopGroupWithAlpha(opacity)
	}
}

// hasBlendMode reports whether layer has a mix-blend-mode other than normal.
func hasBlendMode(layer *PaintLayer) bool {
	return layer.BlendMode != css.MixBlendModeNormal && layer.BlendMode != ""
}

// paintLayerWithEffect paints layer's contents (paintContents) inside its
// effect node: a layer of its own that is composited with the layer's opacity
// and mix-blend-mode. Blink's effect node for opacity and blending is the
// parent of the layer's filter node (UpdateEffect runs before UpdateFilter,
// paint_property_tree_builder.cc:4080-4082 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and ConversionContext::
// StartEffect pushes its SaveLayer[Alpha]Op with the blend mode and opacity
// separately from the filter's SaveLayerOp (paint_chunks_to_cc_layer.cc:
// 700-735 @ a9f50e52) — so both apply to the filter's output.
//
// The layer is a buffer covering the current clip, addressed like the current
// canvas and drawn under the same device matrix (Skia's saveLayer keeps the
// CTM). With neither
// effect, paintContents paints directly.
func (r *Renderer) paintLayerWithEffect(layer *PaintLayer, paintContents func(*PaintLayer)) {
	if !r.hasOpacityOrBlendMode(layer) {
		paintContents(layer)
		return
	}
	if r.isLayerTransformSingular(layer) {
		return
	}
	buf, parent, ok := r.paintIntoEffectLayer(func() { paintContents(layer) })
	switch {
	case !ok:
		paintContents(layer)
		return
	case buf == nil:
		return
	}

	// The layer covers the clip in effect here (its bounds; a rounded clip
	// is not reapplied).
	if !hasBlendMode(layer) {
		compositeBufferWithOpacityOnto(parent, buf, 0, 0, r.effectOpacity(layer))
		return
	}
	applyConstantAlphaToBuffer(buf, r.effectOpacity(layer))
	blendComposite(parent, buf, buf.Rect.Min.X, buf.Rect.Min.Y, layer.BlendMode)
}

// paintIntoEffectLayer runs paint into a layer of its own: a buffer covering
// the current clip, addressed like the current canvas and drawn under the
// same device matrix (Skia's saveLayer keeps the CTM). It returns the layer
// and the canvas to composite it onto. ok is false, and nothing paints, when
// the canvas is not a bitmap; an empty clip paints nothing and returns no
// layer.
func (r *Renderer) paintIntoEffectLayer(paint func()) (buf, parent *image.RGBA, ok bool) {
	parent, ok = r.dc.Image().(*image.RGBA)
	if !ok {
		return nil, nil, false
	}
	clip := parent.Bounds().Intersect(r.dc.ClipBounds())
	if clip.Empty() {
		return nil, parent, true
	}
	// The buffer is painted under the draw context's whole matrix, a
	// projective one included; the content's near-plane clipping happens as
	// it paints.
	dm := drawContextTransform(r.dc)
	// The canvas starts at the origin (paintOnCanvas); the layer is the clip's
	// part of it.
	canvas := image.NewRGBA(image.Rectangle{Max: clip.Max})
	r.paintOnCanvas(canvas, func() {
		multiplyDCHomography(r.dc, projectiveHomography(dm))
		paint()
	})
	return canvas.SubImage(clip).(*image.RGBA), parent, true
}

// paintsBackdrop reports whether layer paints a backdrop-filter: its own
// content paints, and it is not a 3D-context member's content polygon.
func (r *Renderer) paintsBackdrop(layer *PaintLayer) bool {
	return layer.HasBackdropFilter && r.paintsOwnContent(layer) && r.context3D.partOf(layer) != memberContent
}

// paintLayerWithBackdrop paints a layer with a backdrop-filter. viz draws the
// element into a layer initialized with its filtered backdrop: the content
// draws into it with the element's mix-blend-mode, and the layer restores
// source-over with the element's opacity (SkiaRenderer::PrepareCanvasForRPDQ,
// components/viz/service/display/skia_renderer.cc:1736-1773 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So the backdrop is read from the
// canvas the element composites onto, before its mask, filter and blending
// paint, and is inside its opacity. With neither opacity nor blending, that
// layer is the canvas itself.
func (r *Renderer) paintLayerWithBackdrop(layer *PaintLayer) {
	if r.isLayerTransformSingular(layer) {
		return
	}
	// The element's filter ops are appended only when its content is
	// filtered (backdropFilterOperations), so a filter that falls back to
	// unfiltered paint leaves the backdrop unfiltered by it too. The filter
	// is prepared once, for both: the effect layer keeps the device matrix.
	ops := layer.BackdropFilters
	paintFilter := r.paintLayerWithFilter
	if layer.HasFilter {
		lf, paints := r.prepareLayerFilter(layer)
		if lf != nil {
			ops = layer.backdropFilterOperations()
		}
		paintFilter = func(l *PaintLayer) { r.paintPreparedFilter(l, lf, paints) }
	}
	applyBackdrop := func() {
		r.inOwnSpaceAndClips(layer, r.ownLayerProjection(layer), func() { r.applyBackdropFilter(layer, ops) })
	}
	if r.hasOpacityOrBlendMode(layer) {
		canvas := r.target
		buf, parent, ok := r.paintIntoEffectLayer(func() {
			layerBuf := r.target
			r.target = canvas
			applyBackdrop()
			r.target = layerBuf
			// The layer takes the opacity; a blend mode blends the content
			// against the backdrop in the layer.
			outer := r.opacityLayer
			r.opacityLayer = layer
			r.paintLayerEffects(layer, paintFilter)
			r.opacityLayer = outer
		})
		if ok {
			if buf != nil {
				compositeBufferWithOpacityOnto(parent, buf, 0, 0, layer.Opacity)
			}
			return
		}
	}
	applyBackdrop()
	r.paintLayerEffects(layer, paintFilter)
}

// effectOpacity is the opacity layer's effects paint with: none when
// paintLayerWithBackdrop's layer applies it.
func (r *Renderer) effectOpacity(layer *PaintLayer) float64 {
	if layer == r.opacityLayer {
		return 1
	}
	return layer.Opacity
}

// blendComposite performs pixel-level blend compositing of src onto dst
// at offset (ox, oy) using the specified CSS mix-blend-mode.
func blendComposite(dst *image.RGBA, src *image.RGBA, ox, oy int, mode css.MixBlendMode) {
	srcBounds := src.Bounds()
	dstBounds := dst.Bounds()

	for sy := 0; sy < srcBounds.Dy(); sy++ {
		dy := sy + oy
		if dy < dstBounds.Min.Y || dy >= dstBounds.Max.Y {
			continue
		}
		for sx := 0; sx < srcBounds.Dx(); sx++ {
			dx := sx + ox
			if dx < dstBounds.Min.X || dx >= dstBounds.Max.X {
				continue
			}

			srcOff := sy*src.Stride + sx*4
			dstOff := (dy-dstBounds.Min.Y)*dst.Stride + (dx-dstBounds.Min.X)*4

			sa := float64(src.Pix[srcOff+3]) / 255
			if sa == 0 {
				continue
			}

			sr := float64(src.Pix[srcOff]) / 255
			sg := float64(src.Pix[srcOff+1]) / 255
			sb := float64(src.Pix[srcOff+2]) / 255
			dr := float64(dst.Pix[dstOff]) / 255
			dg := float64(dst.Pix[dstOff+1]) / 255
			db := float64(dst.Pix[dstOff+2]) / 255

			var rr, rg, rb float64
			switch mode {
			case css.MixBlendModeMultiply:
				rr, rg, rb = sr*dr, sg*dg, sb*db
			case css.MixBlendModeScreen:
				rr = sr + dr - sr*dr
				rg = sg + dg - sg*dg
				rb = sb + db - sb*db
			case css.MixBlendModeOverlay:
				rr = overlayChannel(dr, sr)
				rg = overlayChannel(dg, sg)
				rb = overlayChannel(db, sb)
			case css.MixBlendModeDarken:
				rr = math.Min(sr, dr)
				rg = math.Min(sg, dg)
				rb = math.Min(sb, db)
			case css.MixBlendModeLighten:
				rr = math.Max(sr, dr)
				rg = math.Max(sg, dg)
				rb = math.Max(sb, db)
			case css.MixBlendModeDifference:
				rr = math.Abs(sr - dr)
				rg = math.Abs(sg - dg)
				rb = math.Abs(sb - db)
			default:
				rr, rg, rb = sr, sg, sb
			}

			// Source-over compositing with blended color.
			da := float64(dst.Pix[dstOff+3]) / 255
			outA := sa + da*(1-sa)
			if outA > 0 {
				dst.Pix[dstOff] = clampByte((rr*sa + dr*da*(1-sa)) / outA * 255)
				dst.Pix[dstOff+1] = clampByte((rg*sa + dg*da*(1-sa)) / outA * 255)
				dst.Pix[dstOff+2] = clampByte((rb*sa + db*da*(1-sa)) / outA * 255)
				dst.Pix[dstOff+3] = clampByte(outA * 255)
			}
		}
	}
}

// overlayChannel implements the CSS overlay blend formula for a single channel.
func overlayChannel(backdrop, source float64) float64 {
	if backdrop < 0.5 {
		return 2 * backdrop * source
	}
	return 1 - 2*(1-backdrop)*(1-source)
}

// clampFilter01 clamps a value to the [0, 1] range.
func clampFilter01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// clampByte clamps a float64 to [0, 255] and returns a uint8.
func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// applyTransforms applies the layer's TransformPaintPropertyNode to the draw
// context. The draw context holds the flattened projection of the space the
// node's parent paints into, so a node that flattens what it inherits
// composes its own matrix onto it (projecting the z=0 plane of a flattened
// parent commutes with the product). A node that participates in a 3D
// rendering context is painted from the context base instead (its root
// draws it, paintRenderingContext3D) and applies its whole
// projection to that base, GeometryMapper::SourceToDestinationProjection
// (projectionToRenderingContextBase), so its preserve-3d ancestors' 4×4s
// compose before anything is projected.
//
// The node matrix carries the transform-origin on the pixel-snapped border
// box (TransformPaintPropertyNode::Build adds the origin to the snapped
// border box), so the paint-time transform pivots on the pixel grid the box
// is rasterized to.
//
// Returns whether the applied projection maps the box to a zero-area quad
// (edge-on, e.g. rotateX(90deg)) while the layer flattens its children: the
// HasTransform paint scope then culls the subtree (an empty visual rect in
// Blink). A preserve-3d layer is never culled by its own projection: its
// participating descendants are painted from the context base, not under it.
func (r *Renderer) applyTransforms(layer *PaintLayer) bool {
	node := r.transformTree.node(layer.Box)
	if node == nil {
		return false
	}
	h := projectiveHomography(r.layerProjection(layer, node))
	singular := !layer.Box.Preserves3D() && isSingularProjection(h[0], h[3], h[1], h[4])
	if !multiplyDCHomography(r.dc, h) {
		return false
	}
	return singular
}

// multiplyDCHomography composes a 3×3 row-major homography onto dc: as an
// affine matrix when its bottom row is [0 0 1] (reported true), else in
// projective mode with the perspective divide.
func multiplyDCHomography(dc textshape.DrawContext, h [9]float64) (affine bool) {
	if h[6] != 0 || h[7] != 0 || h[8] != 1 {
		dc.MultiplyProjectiveMatrix(h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7], h[8])
		return false
	}
	// h = [xx xy x0 / yx yy y0 / 0 0 1]; MultiplyMatrix expects (xx,yx,xy,yy,x0,y0).
	dc.MultiplyMatrix(h[0], h[3], h[1], h[4], h[2], h[5])
	return true
}

// layerProjection is the transform applyTransforms paints layer with: its
// node matrix onto its parent's flattened projection, or — painted from its
// 3D rendering context base — its projection to that base.
func (r *Renderer) layerProjection(layer *PaintLayer, node *TransformPaintPropertyNode) geometry.Transform {
	if r.paintsFromContextBase(layer) {
		return projectionToRenderingContextBase(node)
	}
	return node.Matrix
}

// isLayerTransformSingular returns true if layer.HasTransform is set and the
// layer's 4×4 transform is not invertible, or it flattens its children while
// the projection it paints with is singular (edge-on / zero-area). Used to
// cull the layer before any paint path — including the special-effect paths
// (HasMaskImage, HasFilter, blend, isolated) that would otherwise bypass the
// transformSingular check in the main paintLayer body. A participant of a 3D
// rendering context is judged by its projection to the context base, as
// applyTransforms paints it.
func (r *Renderer) isLayerTransformSingular(layer *PaintLayer) bool {
	if !r.appliesTransform(layer) || layer.Box == nil {
		return false
	}
	node := r.transformTree.node(layer.Box)
	if node == nil {
		return false
	}
	// A layer whose own 4×4 transform is not invertible is skipped with its
	// subtree, preserve-3d or not, even when its 2D projection is invertible
	// (scale3d(2, 2, 0)). Mirrors cc's
	// TransformNode::node_and_ancestors_are_animated_or_invertible
	// (cc/trees/property_tree.cc:939-955: is_invertible is the node's
	// to_parent.IsInvertible()) and the layer skip in
	// cc/trees/draw_property_utils.cc:544-549 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. louis14 bakes animations
	// into the style, so the has_potential_animation exemption has no
	// counterpart; descendants of a skipped layer are not painted, which
	// covers the ancestor half for layers painted inside it.
	if !node.Matrix.IsInvertible() {
		return true
	}
	if layer.Box.Preserves3D() {
		return false
	}
	h := projectiveHomography(r.layerProjection(layer, node))
	return isSingularProjection(h[0], h[3], h[1], h[4])
}

// singularProjectionEpsilon bounds the determinant magnitude below which a
// flattened 2D transform projection is treated as singular (degenerate to a
// zero-area quad). It must catch the floating-point residue a 90° axis
// rotation leaves in the projection (e.g. rotateX(90deg) yields
// yy = cos(90°) ≈ 6.12e-17, so det ≈ 6.12e-17) while sitting far below any
// determinant a legitimately-visible transform produces — the smallest
// plausible legit determinant is from an aggressive uniform scale-down whose
// det is the square of the scale factor, orders of magnitude above this bound.
const singularProjectionEpsilon = 1e-12

// isSingularProjection reports whether a flattened 2D affine projection with
// linear coefficients (xx, yx, xy, yy) maps its input to a zero-area image —
// i.e. the layer is edge-on after flattening and must paint nothing. Mirrors
// Blink's GeometryMapper / TransformPaintPropertyNode invertibility check: a
// layer whose concatenated transform produces a degenerate (non-invertible)
// mapping has an empty visual rect and is culled rather than painted
// (paint_property_tree_builder.cc @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func isSingularProjection(xx, yx, xy, yy float64) bool {
	det := xx*yy - xy*yx
	return math.Abs(det) < singularProjectionEpsilon
}

// parentPerspective returns the perspective node matrix box's layout parent
// applies to box: perspective(d) about the parent's perspective-origin in
// absolute coordinates (FragmentPaintPropertyTreeBuilder::UpdatePerspective,
// paint_property_tree_builder.cc:3153-3216 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ComputedStyle::ApplyPerspective).
func (r *Renderer) parentPerspective(box *layout.Box) (geometry.Transform, bool) {
	var m geometry.Transform
	d, opx, opy, ok := r.parentPerspectiveContext(box)
	if !ok {
		return m, false
	}
	m.ApplyPerspectiveDepth(d)
	m.ApplyTransformOrigin(opx, opy, 0)
	return m, true
}

// layoutParentBox returns the box of box's layout parent: the element of
// its nearest non-anonymous ancestor in the layout input tree, which is
// built from the flat tree without the display: contents elements, a slot
// among them (LayoutTreeBuilderTraversal::LayoutParent, core/dom/
// layout_tree_builder_traversal.cc:69-79 @ a9f50e52). nil when that element
// has no box (an inline holding a block, a table's row group): its own
// parent is not box's. A box with no layout node (a text or inline box
// fragment, whose node is the element it is in) or no element above it
// (generated content) uses its node's flat tree parent instead, without
// skipping; the index holds a culled inline's first text fragment for it.
func (r *Renderer) layoutParentBox(box *layout.Box) *layout.Box {
	if box == nil || box.Node == nil {
		return nil
	}
	if lin := box.LayoutNode; lin != nil {
		if n := nearestDOMNode(lin.Parent()); n != nil {
			return r.nodeBoxIndex[n]
		}
	}
	return r.nodeBoxIndex[html.LayoutTreeBuilderTraversalParent(box.Node)]
}

// parentPerspectiveContext reports whether the box's layout parent establishes a
// `perspective` property and, if so, returns the perspective distance plus the
// screen-space perspective-origin (parent box position + resolved
// perspective-origin offset). Used to apply parent-sourced perspective to a
// child's transform in applyTransforms.
//
// Perspective applies only to the perspective element's child boxes
// (CSS Transforms L2 §6; csswg-drafts #918). The box tree reparents
// absolutely/fixed-positioned boxes under their containing block, so box.Parent
// may not be the layout parent: layoutParentBox looks it up.
func (r *Renderer) parentPerspectiveContext(box *layout.Box) (d, opx, opy float64, ok bool) {
	p := r.layoutParentBox(box)
	// A non-atomic inline has no perspective (NeedsPerspective needs
	// object.IsBox(), core/paint/paint_property_tree_builder.cc:3471-3473 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :3149-3151 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). p is its box fragment or,
	// if it has none, its first text fragment, which has its style and node.
	if p == nil || p.Style == nil || layout.IsLayoutInline(p.Style, p.Node) {
		return 0, 0, 0, false
	}
	pd, has := p.Style.GetPerspective()
	if !has {
		return 0, 0, 0, false
	}
	psx, psy, _, _ := pixelSnap(p.X, p.Y, p.Width, p.Height)
	oox, ooy := p.Style.ResolvePerspectiveOriginPx(p.Width, p.Height)
	return pd, psx + oox, psy + ooy, true
}

// paintLayerContent paints the layer's own box and children in
// CSS 2.1 Appendix E order using the pre-sorted PaintLayer lists.
//
// The walk is split into phases (mirrors Blink's PaintLayerPainter):
//  1. Self decorations — bg, borders, shadows, outline, list marker.
//  2. NegativeZ z-children (step 2).
//  3. PhaseBackground across non-self-painting descendants (step 3).
//  4. PhaseFloat across non-self-painting descendants (step 4).
//  5. Self foreground — text + image.
//  6. PhaseForeground across non-self-painting descendants (step 5).
//  7. AutoZero + PositiveZ z-children (steps 6-7).
//
// Descendant painting is split into phases so floats (step 4) can paint
// above earlier siblings' block backgrounds but below later siblings'
// inline content — a constraint that a single DOM-order walk cannot
// satisfy for block-in-inline structures.
func (r *Renderer) paintLayerContent(layer *PaintLayer) {
	r.pushOwnClips(layer)
	expander := r.pushPixelMovingFilterClipExpander(layer)
	r.paintLayerContentWithoutOwnClips(layer)
	if expander {
		r.popClipNode()
	}
	r.popOwnClips(layer)
}

// paintLayerContentWithoutOwnClips is paintLayerContent without the layer's
// own CSS clip and clip-path: a filter's source, whose output they clip.
func (r *Renderer) paintLayerContentWithoutOwnClips(layer *PaintLayer) {
	// A backface-culled layer reaching here has unculled descendants to
	// paint; its own content is skipped (skipsBackfaceCulledSubtree). So is
	// a hidden layer's: visibility is per box, and its descendants still
	// paint (PaintLayerPainter::PaintLayerContents gates only the layer's
	// own content, paint_layer_painter.cc:362-366 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	own := r.paintsOwnContent(layer)
	// A layer that preserves 3D in a context being drawn paints its
	// background and its other content as separate polygons, around its
	// negative z-index children (paintRenderingContext3D).
	part := r.context3D.partOf(layer)

	if own && part != memberContent {
		// Self decorations: bg, borders, shadows, outline, list marker.
		r.paintSelfDecorations(layer)
	}
	if part == memberBackground {
		return
	}

	// Overflow clip using pre-computed rectangle.
	if layer.HasClip {
		r.pushClipNode(layer, clipNodeOverflowClip)
	}

	// Step 2: Negative z-index stacking contexts.
	for _, child := range layer.NegativeZ {
		r.paintLayer(child)
	}

	// Step 3: Descendant block backgrounds (non-self-painting subtree).
	r.paintDescendantsPhase(layer, PhaseBackground)

	// A collapsed table paints its borders after its descendants'
	// backgrounds (box_fragment_painter.cc:941-947 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). paintLayerContent reaches
	// a self-painting table; paintDescendantPhase reaches the others.
	if own {
		r.PaintCollapsedBorders(layer)
	}

	// Step 4: Floats (each runs its own full phase loop).
	r.paintDescendantsPhase(layer, PhaseFloat)

	// Step 5a: Self foreground — text + image content. A block caret paints
	// first, under the text it covers (paintFrameCaret).
	if !r.isBackfaceCulled(layer) {
		r.paintFrameCaret(layer, true)
		r.paintSelfForeground(layer)
	}

	// Step 5b: Descendant foreground (text/image + non-positioned SCs), then
	// a bar or underscore caret over it.
	r.paintDescendantsPhase(layer, PhaseForeground)
	if !r.isBackfaceCulled(layer) {
		r.paintFrameCaret(layer, false)
	}

	// Step 5c: Descendant outlines (CSS 2.1 Appendix E step 10). Painted
	// after all in-flow foreground content so an outline overlapping its
	// element's text or background (e.g. negative outline-offset) draws on
	// top; before the z-ordered child layers, mirroring Blink's
	// PaintLayerPainter phase order (kDescendantOutlinesOnly before child
	// layers @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). Descendant
	// outlines stay inside the overflow clip — a scroller clips its
	// contents' outlines.
	r.paintDescendantsPhase(layer, PhaseOutline)

	// Step 6: z-index:auto positioned + z-index:0 SCs.
	for _, child := range layer.AutoZero {
		r.paintLayer(child)
	}

	// Step 7: Positive z-index stacking contexts.
	for _, child := range layer.PositiveZ {
		r.paintLayer(child)
	}

	if layer.HasClip {
		r.popClipNode()
	}

	// Classic scrollbar widget (overflow controls). Painted after the
	// box's content and child layers and OUTSIDE the overflow content
	// clip — the gutter sits between the inner border edge and the
	// padding edge, which the content clip excludes. Mirrors Blink's
	// ScrollableAreaPainter::PaintOverflowControls running after the
	// foreground phase (scrollable_area_painter.cc @
	// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	// Self outline paints OUTSIDE the element's own overflow clip — the
	// clip applies to the box's contents, never to its own outline ring
	// (Blink paints kSelfOutlineOnly without the contents clip) — but
	// still inside clip-path / CSS clip, which do clip outlines.
	if own {
		r.paintScrollbars(layer)
		r.paintSelfOutline(layer)
	}

}

// paintsOwnContent reports whether the layer paints its own decorations,
// foreground and outline: not when backface-culled, and not when hidden
// (visibility is per box; its descendants still paint).
func (r *Renderer) paintsOwnContent(layer *PaintLayer) bool {
	return layer.Visible && !r.isBackfaceCulled(layer)
}

// paintSelfOutline paints the layer's own outline. CSS 2.1 Appendix E
// step 10: outlines paint after all in-flow content of the stacking
// context, so an outline overlapping its own element's text or background
// (e.g. with a negative outline-offset) draws on top. Mirrors Blink's
// dedicated PaintPhase::kSelfOutlineOnly phase (paint_phase.h @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (r *Renderer) paintSelfOutline(layer *PaintLayer) {
	if layer.inlinePaintGroup != nil {
		return // its fragments paint it (see paintSelfDecorations)
	}
	if layer.hasOutline() {
		r.drawOutline(layer)
	}
}

// paintSelfDecorations paints a layer's own background, borders,
// shadows, column rules, and list marker — the subset of
// painting that precedes descendant painting in CSS 2.1 Appendix E.
// The outline is NOT painted here; it has its own post-content phase
// (see paintSelfOutline). Called once per layer (not once per phase).
//
// An inline paint group's layer paints no box of its own: its box fragments
// paint the inline's background, borders, shadows and outline, as Blink's
// InlineBoxFragmentPainter::Paint does per fragment
// (inline_box_fragment_painter.cc:61-77 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); BoxFragmentPainter never paints
// an inline box (box_fragment_painter.cc:594).
func (r *Renderer) paintSelfDecorations(layer *PaintLayer) {
	if layer.inlinePaintGroup != nil {
		return
	}
	// empty-cells: hide — skip background, borders, and box shadows for
	// empty table cells in the separate border model (CSS 2.1 §17.6.1.1).
	// The cell still occupies space; only painting is suppressed.
	if layer.Box != nil && layer.Box.IsFieldsetContainer {
		r.paintFieldsetBoxDecorationBackground(layer)
	} else if !layer.EmptyCellHide {
		rect := borderBoxRect(layer.Box)
		// A table paints its background and border on its grid rect: the
		// table box without its captions (TablePainter::
		// PaintBoxDecorationBackground, table_painters.cc:421-435 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if g := layer.Box.TableGridRect; g != nil {
			rect = rectXYWH(layer.Box.X+g.Offset.X, layer.Box.Y+g.Offset.Y, g.Size.Width, g.Size.Height)
		}
		clipped := r.clipOwnTableCellBackground(layer.Box, rect)
		if len(layer.BoxShadows) > 0 {
			r.drawOutsetBoxShadows(layer, rect)
		}
		if isTableRowGroup(layer.Box.Style) {
			r.paintTableSectionBackground(layer, rect)
		} else {
			r.drawBackground(layer, rect)
		}
		// A collapsed table and its cells paint no border of their own;
		// the table paints the collapsed borders (PaintCollapsedBorders).
		if !layer.HasCollapsedBorders {
			r.drawBorders(layer, rect)
		}
		if len(layer.BoxShadows) > 0 {
			r.drawInsetBoxShadows(layer, rect)
		}
		if clipped {
			r.dc.Pop()
		}
	}

	// Gap decorations paint after the background and borders
	// (box_fragment_painter.cc:1428-1436 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	r.paintGapDecorations(layer)

	// List markers are real laid-out ::marker boxes in the fragment tree
	// (marker-foundation Phases 3-4): inside markers flow through the inline
	// pipeline, outside markers are placed by the UnpositionedListMarker
	// carry/claim protocol. They paint as ordinary box fragments — there is no
	// paint-time marker hack any more.
}

// paintSelfForeground paints a layer's own text and replaced-element
// image — the content that paints at CSS 2.1 Appendix E step 5
// (inline foreground), after step-4 floats. Inline <svg> is a
// replaced element whose content is the SVG subtree; it routes
// through paintSVGRoot in the same slot as <img>'s drawImage.
// Mirrors Blink's ReplacedPainter::PaintReplacedContent dispatch on
// LayoutSVGRoot.
//
// An inline <svg> walks its content even when hidden: ReplacedPainter::
// ShouldPaint lets an SVG root through (replaced_painter.cc:270-273 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as SVG checks visibility per
// element and a filtered descendant still applies its filter. Text, image
// and canvas paint only for a visible box.
func (r *Renderer) paintSelfForeground(layer *PaintLayer) {
	if isInlineSVGLayer(layer) {
		r.paintSVGRoot(layer)
		return
	}
	if !layer.Visible {
		return
	}
	if layer.Box != nil && layer.Box.Text != "" {
		r.drawText(layer)
	}
	// An <img> / image-typed <object>/<embed> paints through
	// ImagePainter::PaintReplaced; a <video> through VideoPainter::
	// PaintReplaced (video_painter.cc:20-117 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which — with no media
	// player, so only in kPoster mode (ImageSrc set) — takes the same
	// replaced content rect and ClipsToContentBox visual rect and paints the
	// poster through ImagePainter::PaintIntoRect, i.e. drawImage.
	if layer.ImageSrc != "" {
		r.drawImage(layer)
	} else if layer.Canvas != nil {
		r.paintCanvas(layer)
	}
}

// paintDescendantsPhase walks the non-self-painting descendants of
// layer, painting only the work associated with phase. Self-painting
// descendants (positioned + z-index, opacity<1, transform, etc.) are
// not visited here — they are reached via the enclosing stacking
// context's z-lists instead.
//
// Non-positioned stacking contexts live in FlowChildren for DOM-order
// placement (buildPaintSubtree) but paint atomically: they are
// visited only during PhaseForeground, where paintLayer drives their
// own full phase loop.
func (r *Renderer) paintDescendantsPhase(layer *PaintLayer, phase PaintPhase) {
	for _, child := range layer.FlowChildren {
		r.paintDescendantPhase(child, phase)
	}
	if phase == PhaseFloat {
		for _, child := range layer.FloatChildren {
			// Each float runs its own full phase loop — a non-positioned
			// float still paints bg/border/content in Appendix E order
			// within the step-4 slot.
			r.paintLayer(child)
		}
	}
}

// paintDescendantPhase paints a single non-self-painting descendant
// (a direct or transitive FlowChild) at the given phase, then
// recurses into its own descendants for the same phase.
//
// Stacking-context descendants short-circuit to paintLayer during
// PhaseForeground; they are otherwise skipped (their own phase loop
// runs inside paintLayer).
//
// Atomic inlines (display: inline-block / inline-flex / inline-grid /
// inline-table) paint atomically: parent's PhaseForeground calls
// paintLayer which drives the atomic inline's own full phase loop.
// Their internal floats thus paint between their own bg and their
// own text, not at the outer SC's step 4.
//
// Pure inlines (display: inline) defer self decorations to
// PhaseForeground but recurse through their subtree on every phase so
// any nested atomic inlines, block-in-inline wrappers, or floats get
// their correct phase slot.
func (r *Renderer) paintDescendantPhase(child *PaintLayer, phase PaintPhase) {
	if child == nil {
		return
	}
	if child.Opacity <= 0 {
		return
	}
	// A stacking context, an atomic inline or an absolutely positioned flow
	// child (kept in DOM-order paint because an overflow clip contains it)
	// paints as a unit, like the self-painting PaintLayer Blink gives every
	// stacked (positioned) box (PaintLayer::ShouldBeSelfPaintingLayer,
	// core/paint/paint_layer.cc:2274-2276 → LayoutBox::LayerTypeRequired,
	// layout/layout_box.cc:556-563 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
	// its background must not drop to the parent's step-3 background phase
	// and paint under in-flow text that precedes it in DOM order.
	// A unit of the 3D rendering context being drawn paints only as that unit.
	if paintsAsLayer(child) || r.context3D != nil && r.context3D.units[child] {
		if phase == PhaseForeground {
			r.paintLayer(child)
		}
		return
	}

	// CSS Transforms L2 §11: the paintLayerContents gate, for flow children
	// that paint in their parent's phases (the branches above reach it
	// through paintLayer).
	if r.skipsBackfaceCulledSubtree(child) {
		return
	}
	// A hidden child paints its descendants but not its own decorations or
	// outline (paintSelfForeground checks visibility itself).
	culled := r.isBackfaceCulled(child)
	pureInline := isPureInlineForPaint(child)

	switch {
	case culled:
		// Backface culled: only descendants paint.
	case phase == PhaseBackground:
		if child.Visible && !pureInline {
			r.paintSelfDecorations(child)
		}
		// Pure inline defers self decorations to PhaseForeground.
	case phase == PhaseForeground:
		if child.Visible && pureInline {
			r.paintSelfDecorations(child)
		}
		r.paintSelfForeground(child)
	case phase == PhaseOutline && child.Visible:
		r.paintSelfOutline(child)
		// PhaseFloat: skip self — floats paint their own bg during their
		// paintLayer.
	}

	// Overflow clip on a non-SC descendant still applies to its own
	// descendants' phase work. Wrap the recursion in the same clip
	// setup used at the SC level, but scoped per phase so each phase
	// pass is independently clipped.
	clipping := false
	if child.HasClip {
		clipping = true
		r.pushClipNode(child, clipNodeOverflowClip)
	}

	// The caret paints inside the block's overflow clip: a block caret
	// before its contents, a bar or underscore caret after them
	// (paintFrameCaret).
	caretSlot := !culled && phase == PhaseForeground
	if caretSlot {
		r.paintFrameCaret(child, true)
	}
	r.paintDescendantsPhase(child, phase)
	if caretSlot {
		r.paintFrameCaret(child, false)
	}

	// A collapsed table's borders, after its descendants' backgrounds
	// (see paintLayerContent).
	if !culled && child.Visible && phase == PhaseBackground {
		r.PaintCollapsedBorders(child)
	}

	if clipping {
		r.popClipNode()
	}

	// Classic scrollbar widget for a non-stacking-context scroll container.
	// Painted in the foreground phase (on top of the box's content) and
	// OUTSIDE the box's overflow clip, mirroring the self-painting-layer
	// path in paintLayerContent. A box reaches exactly one of the two
	// paths, so the scrollbar paints once.
	if !culled && child.Visible && phase == PhaseForeground {
		r.paintScrollbars(child)
	}
}

// isAtomicInlineForPaint returns true for boxes that paint as a
// single atomic unit at CSS 2.1 Appendix E step 5. These include:
//   - Atomic inline-level boxes: inline-block, inline-flex,
//     inline-grid, inline-table (CSS 2.1 §10.3.7).
//   - Flex items (CSS Flexbox §13: "flex items paint exactly the
//     same as inline blocks").
//   - Grid items (CSS Grid §17 painting, same treatment).
//   - Replaced elements with non-visible overflow (CSS Overflow 4 §3.7
//     applies a UA `overflow: clip` rule to embed/iframe/img/video;
//     routing them through paintLayer is the only path that honors
//     the established clip rectangle around the replaced content,
//     mirroring Blink's LayoutReplaced::PaintReplaced @
//     4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
//
// Atomic-paint boxes short-circuit the phase walk: the parent calls
// paintLayer during PhaseForeground, driving the box's own full
// phase loop. This ensures their bg, internal floats, and text all
// paint within their own z-range, not interleaved with siblings'.
func isAtomicInlineForPaint(layer *PaintLayer) bool {
	if layer == nil || layer.Box == nil || layer.Box.Style == nil {
		return false
	}
	switch layer.Box.Style.GetDisplay() {
	case css.DisplayInlineBlock,
		css.DisplayInlineFlex,
		css.DisplayInlineGrid,
		css.DisplayInlineTable:
		return true
	}
	if layer.Box.IsFlexItem() {
		return true
	}
	// Inline <svg> is a CSS replaced element (Blink's
	// LayoutSVGRoot : LayoutReplaced @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
	// Replaced elements paint atomically at CSS 2.1 Appendix E step 5 —
	// background/border, then content — and the SVG root's UA viewport
	// clip needs to wrap the SVG content paint. Routing inline <svg>
	// through paintLayer ensures the standard CSS-clip path (which is
	// what `overflow-clip-margin` rides on) is established before
	// paintSVGRoot draws the SVG subtree.
	if isInlineSVGLayer(layer) {
		return true
	}
	// Replaced inline elements with non-visible overflow (e.g. UA
	// `overflow: clip` on <img>/<video>/<embed>/<iframe>) must paint
	// atomically through paintLayer so the established clip rectangle
	// constrains the replaced content paint. Without this routing the
	// content paints through the parent's inline phase with no clip,
	// and a sub-pixel content size that rounds UP can spill past the
	// content-box into the border ring — diverging from a sibling flex
	// or inline-block path that DOES route through paintLayer.
	if layer.Box.Node != nil && html.IsReplacedElement(layer.Box.Node) {
		s := layer.Box.Style
		if s.GetOverflowX() != css.OverflowVisible || s.GetOverflowY() != css.OverflowVisible {
			return true
		}
	}
	return false
}

// isOutOfFlowForPaint reports whether layer's box is absolutely or fixed
// positioned.
func isOutOfFlowForPaint(layer *PaintLayer) bool {
	return layer != nil && layer.Box != nil && isOutOfFlow(layer.Box)
}

// isPureInlineForPaint returns true for display: inline — a
// non-atomic inline-level box whose bg / borders paint with its text
// at step 5, but whose subtree is still walked per phase by the
// containing stacking context (for any atomic-inline or block-level
// descendants). An inline list-item is one too (LayoutInlineListItem
// derives from LayoutInline, layout/list/layout_inline_list_item.h:13 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isPureInlineForPaint(layer *PaintLayer) bool {
	if layer == nil || layer.Box == nil || layer.Box.Style == nil {
		return false
	}
	s := layer.Box.Style
	return s.GetDisplay() == css.DisplayInline || s.IsInlineBoxListItem()
}

// pixelSnap rounds a box's position and size to integer pixel boundaries.
// Mirrors Blink's PhysicalRect::ToPixelSnappedRect (physical_rect.h:224):
// origin via ToRoundedPoint, size via SnapSizeToPixel(size, unsnapped_origin)
// — each axis snapped independently against its own unsnapped origin.
// SnapSizeToPixel applies the >4-raw thin-line clause, so a sub-quantum size
// at a sub-pixel origin no longer collapses to 0; the 1/64 LayoutUnit quantum
// also pins float64 IEEE-754 noise to the nearest raw step before rounding.
func pixelSnap(x, y, w, h float64) (float64, float64, float64, float64) {
	sx := math.Round(x)
	sy := math.Round(y)
	luX := layoutunit.FromFloat64Round(x)
	luY := layoutunit.FromFloat64Round(y)
	luW := layoutunit.FromFloat64Round(w)
	luH := layoutunit.FromFloat64Round(h)
	sw := float64(layoutunit.SnapSizeToPixel(luW, luX))
	sh := float64(layoutunit.SnapSizeToPixel(luH, luY))
	return sx, sy, sw, sh
}

// pushOwnClips applies layer's CSS clip (rect(), physical coordinates per CSS
// Writing Modes §7.6) and clip-path, which clip everything the layer paints.
// Pair with popOwnClips.
func (r *Renderer) pushOwnClips(layer *PaintLayer) {
	if layer.HasCSSClip {
		r.pushClipNode(layer, clipNodeCssClip)
	}
	if layer.ClipPath != nil {
		// UpdateClipPathClip makes this the clip of the absolute and fixed
		// contexts too (core/paint/paint_property_tree_builder.cc:2969 @
		// feb46ee808abee961e9321277b70b55697d3f8ad; :2687 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): no descendant leaves it
		// or the clips above it.
		r.pushClipBarrier()
		r.applyClipPath(layer)
	}
}

// popOwnClips undoes pushOwnClips.
func (r *Renderer) popOwnClips(layer *PaintLayer) {
	if layer.ClipPath != nil {
		r.popClipNode()
	}
	if layer.HasCSSClip {
		r.popClipNode()
	}
}

// applyClipPath builds the clip-path shape and calls Clip().
// Caller must have already called Push(); will Pop() to restore.
//
// The reference box for a <basic-shape> clip-path is the border box
// (CSS Masking L1 default geometry-box). It is pixel-snapped the same
// way backgroundClipRectForClip snaps the border box for background
// painting, so a clip-path shape lands on the same pixel grid as the
// element's background and borders.
func (r *Renderer) applyClipPath(layer *PaintLayer) {
	// Pixel-snapped clip-path reference box.
	ref := layer.clipPathReferenceBox()
	bx, by, bw, bh := pixelSnap(ref.X(), ref.Y(), ref.Width(), ref.Height())

	// Reference variant: resolve `url(#id)` against the document's
	// SVG resource registry and install the resolved clip directly.
	// Mirrors Blink's ClipPathClipper::ApplyReferenceClipPath dispatch
	// (core/paint/clip_path_clipper.cc).
	if layer.ClipPath.Type == css.ClipPathReference {
		target := geometry.NewRectF(bx, by, bw, bh)
		r.applySVGClipPath(target, layer.ClipPath.ReferenceID)
		return
	}

	cp := layer.ClipPath.ResolveClipPath(bw, bh)

	switch cp.Type {
	case css.ClipPathCircle:
		// A circle is an ellipse with rx == ry. Build it as a rounded
		// rectangle whose bounding box is the circle's bounding box and
		// whose four corner radii all equal the circle radius. This is
		// the exact same path construction used for a border-radius
		// circle (buildRoundedRectPathOnDC), so a clip-path: circle()
		// rasterizes pixel-identically to the border-radius circle these
		// tests are reftested against.
		cx, cy := bx+cp.Cx, by+cp.Cy
		rad := cp.Radius
		radii := css.EllipticalRadii{
			{Rx: rad, Ry: rad}, {Rx: rad, Ry: rad},
			{Rx: rad, Ry: rad}, {Rx: rad, Ry: rad},
		}
		buildRoundedRectPathOnDC(r.dc, cx-rad, cy-rad, 2*rad, 2*rad, radii)

	case css.ClipPathEllipse:
		// An ellipse is a rounded rectangle whose bounding box is the
		// ellipse's bounding box and whose four corner radii all equal
		// (rx, ry) — identical construction to a border-*-radius: rx ry
		// ellipse, so it rasterizes pixel-identically to the reference.
		cx, cy := bx+cp.Cx, by+cp.Cy
		rx, ry := cp.Rx, cp.Ry
		radii := css.EllipticalRadii{
			{Rx: rx, Ry: ry}, {Rx: rx, Ry: ry},
			{Rx: rx, Ry: ry}, {Rx: rx, Ry: ry},
		}
		buildRoundedRectPathOnDC(r.dc, cx-rx, cy-ry, 2*rx, 2*ry, radii)

	case css.ClipPathPolygon:
		pts := cp.Points
		if len(pts) < 4 {
			return // Need at least 2 points
		}
		for i := 0; i < len(pts)-1; i += 2 {
			px := bx + pts[i]
			py := by + pts[i+1]
			if i == 0 {
				r.dc.MoveTo(px, py)
			} else {
				r.dc.LineTo(px, py)
			}
		}
		r.dc.ClosePath()

	case css.ClipPathInset:
		// BasicShapeInset::GetPath (core/style/basic_shapes.cc:349-379 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the reference box
		// inset by the four offsets (size clamped at 0), corner radii
		// constrained (FloatRoundedRect::ConstrainRadii) to that rect.
		// Path::MakeRoundedRect of a radius-free rect is a plain rect
		// (SkPath::addRRect of a kRect_Type SkRRect), which takes the
		// draw context's axis-aligned clip fast path.
		top, right, bottom, left := cp.Insets[0], cp.Insets[1], cp.Insets[2], cp.Insets[3]
		w := math.Max(bw-left-right, 0)
		h := math.Max(bh-top-bottom, 0)
		if radii := cp.InsetRadii.ConstrainRadii(w, h); !radii.IsZero() {
			buildRoundedRectPathOnDC(r.dc, bx+left, by+top, w, h, radii)
		} else {
			r.dc.DrawRectangle(bx+left, by+top, w, h)
		}

	default:
		return // Unknown type, no clipping
	}

	// A path-based clip-path is a clip node whose ClipPathOp anti-aliases
	// (paint_chunks_to_cc_layer.cc:581-583 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	clipPath(r.dc, graphics.AntiAliased, textshape.ClipOpIntersect)
}

// hasBorderRadius returns true if any corner radius is non-zero.
func hasBorderRadius(layer *PaintLayer) bool {
	return !layer.BorderRadius.IsZero()
}

// applyOverflowClip installs layer's overflow clip on the draw context
// (the caller has Push()ed):
//   - overflow-clip-margin: the margin-adjusted rect rounded by
//     overflowClipRadii (AdjustRoundedClipForOverflowClipMargin).
//   - a table cell forced to clip to its border box: that rect rounded by
//     the border-box radii.
//   - otherwise Blink's two clip nodes: the rectangular OverflowClip
//     (ClipRect, excluding the scrollbar gutter) and, when the box clips
//     along both axes, the InnerBorderRadiusClip — the padding box rounded
//     by the inner border radii, ContouredBorderGeometry::
//     PixelSnappedContouredInnerBorder (NeedsInnerBorderRadiusClip /
//     UpdateInnerBorderRadiusClip, paint_property_tree_builder.cc:2816-2976
//     @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The rect goes first so
//     the rounded mask folds it in without cloning.
func (r *Renderer) applyOverflowClip(layer *PaintLayer) {
	ox, oy, ow, oh := pixelSnap(layer.ClipRect[0], layer.ClipRect[1],
		layer.ClipRect[2], layer.ClipRect[3])
	box := layer.Box
	rounded := hasBorderRadius(layer)
	switch {
	case rounded && layer.HasClipMargin:
		r.buildRoundedRectPath(ox, oy, ow, oh, overflowClipRadii(layer))
	case rounded && box.ClipContentToBorderBox:
		r.buildRoundedRectPath(ox, oy, ow, oh, layer.BorderRadius)
	default:
		r.dc.DrawRectangle(ox, oy, ow, oh)
		if rounded && layer.ClipX && layer.ClipY {
			clipPath(r.dc, graphics.AntiAliased, textshape.ClipOpIntersect)
			r.clipContouredRect(PixelSnappedContouredInnerBorder(layer.BorderRadius,
				toLayoutRect(box.X, box.Y, box.Width, box.Height),
				toLayoutStrut(box.Border)), textshape.ClipOpIntersect, graphics.AntiAliased)
			return
		}
	}
	// Overflow clip nodes become ClipRectOp / ClipRRectOp with
	// antialias=true (paint_chunks_to_cc_layer.cc:573-579 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	clipPath(r.dc, graphics.AntiAliased, textshape.ClipOpIntersect)
}

// overflowClipRadii returns the elliptical radii to use when drawing the
// overflow clip path for `layer`. CSS Overflow 4 §3.2 specifies that the
// overflow clip edge "is shaped in the corners exactly the same way as an
// outer box-shadow with a spread radius of the same cumulative offset
// from the box's border edge" — so this must stay formula-identical to
// the box-shadow spread path (WPT overflow-clip-margin-border-radius
// asserts the parity directly).
//
// Mirrors Blink's `AdjustRoundedClipForOverflowClipMargin`
// (core/paint/paint_property_tree_builder.cc:2869 @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f): start from the inner
// (padding-box) radii — border-box radii inset by the border widths —
// then apply ONE corner-corrected outset combining the reference-box
// delta (border widths for border-box, zero for padding-box, minus
// padding for content-box) and the margin length, using the same
// coverage-factor formula as box-shadow spread. The coverage edge is
// the pre-outset padding-box size.
//
// Only the overflow-clip-margin path calls it (see applyOverflowClip).
func overflowClipRadii(layer *PaintLayer) css.EllipticalRadii {
	box := layer.Box
	radii := layer.BorderRadius.Inset(
		box.Border.Top, box.Border.Right, box.Border.Bottom, box.Border.Left)
	// Per-side outset from the padding edge to the clip edge:
	// borderWidth − visualBoxInset + marginLength.
	s := layer.ClipMarginLength
	top := box.Border.Top - layer.ClipMarginVisualBoxInset[0] + s
	right := box.Border.Right - layer.ClipMarginVisualBoxInset[1] + s
	bottom := box.Border.Bottom - layer.ClipMarginVisualBoxInset[2] + s
	left := box.Border.Left - layer.ClipMarginVisualBoxInset[3] + s
	pw := box.Width - box.Border.Left - box.Border.Right
	ph := box.Height - box.Border.Top - box.Border.Bottom
	return radii.OutsetWithCornerCorrectionUsingCoverageFactor(
		top, right, bottom, left, pw, ph)
}

// buildRoundedRectPath traces a rounded rectangle path using CubicTo for
// elliptical corner arcs. Uses kappa constant for quarter-ellipse approximation.
func (r *Renderer) buildRoundedRectPath(x, y, w, h float64, radii css.EllipticalRadii) {
	buildRoundedRectPathOnDC(r.dc, x, y, w, h, radii)
}

// roundedCornerKappa places a cubic Bézier's control points for a quarter
// ellipse: 4*(sqrt(2)-1)/3 of the radius from each end along its tangent.
const roundedCornerKappa = 0.5522847498

// buildRoundedRectPathOnDC traces an elliptical rounded rectangle path on any DrawContext.
// This is the single source of truth for rounded-rect path construction.
func buildRoundedRectPathOnDC(dc pathBuilder, x, y, w, h float64, radii css.EllipticalRadii) {
	const k = roundedCornerKappa
	tl, tr, br, bl := radii[0], radii[1], radii[2], radii[3]

	dc.MoveTo(x+tl.Rx, y)
	// Top edge → top-right corner
	dc.LineTo(x+w-tr.Rx, y)
	dc.CubicTo(x+w-tr.Rx+tr.Rx*k, y, x+w, y+tr.Ry-tr.Ry*k, x+w, y+tr.Ry)
	// Right edge → bottom-right corner
	dc.LineTo(x+w, y+h-br.Ry)
	dc.CubicTo(x+w, y+h-br.Ry+br.Ry*k, x+w-br.Rx+br.Rx*k, y+h, x+w-br.Rx, y+h)
	// Bottom edge → bottom-left corner
	dc.LineTo(x+bl.Rx, y+h)
	dc.CubicTo(x+bl.Rx-bl.Rx*k, y+h, x, y+h-bl.Ry+bl.Ry*k, x, y+h-bl.Ry)
	// Left edge → top-left corner
	dc.LineTo(x, y+tl.Ry)
	dc.CubicTo(x, y+tl.Ry-tl.Ry*k, x+tl.Rx-tl.Rx*k, y, x+tl.Rx, y)
	dc.ClosePath()
}

// buildRoundedRectPathReverseDC traces a rounded rectangle path in reverse (CCW)
// on any DrawContext. Used with even-odd fill rule to cut out inner regions.
func buildRoundedRectPathReverseDC(dc pathBuilder, x, y, w, h float64, radii css.EllipticalRadii) {
	const k = roundedCornerKappa
	tl, tr, br, bl := radii[0], radii[1], radii[2], radii[3]
	dc.MoveTo(x+tl.Rx, y)
	// top-left (reverse: CW to CCW)
	dc.CubicTo(x+tl.Rx-tl.Rx*k, y, x, y+tl.Ry-tl.Ry*k, x, y+tl.Ry)
	dc.LineTo(x, y+h-bl.Ry)
	// bottom-left (reverse)
	dc.CubicTo(x, y+h-bl.Ry+bl.Ry*k, x+bl.Rx-bl.Rx*k, y+h, x+bl.Rx, y+h)
	dc.LineTo(x+w-br.Rx, y+h)
	// bottom-right (reverse)
	dc.CubicTo(x+w-br.Rx+br.Rx*k, y+h, x+w, y+h-br.Ry+br.Ry*k, x+w, y+h-br.Ry)
	dc.LineTo(x+w, y+tr.Ry)
	// top-right (reverse)
	dc.CubicTo(x+w, y+tr.Ry-tr.Ry*k, x+w-tr.Rx+tr.Rx*k, y, x+w-tr.Rx, y)
	dc.ClosePath()
}

// borderBoxRect returns box's border-box rect: the rect Blink's box
// decoration painters take (BoxPainterBase::PaintFillLayers,
// BoxBorderPainter::PaintBorder, PaintNormalBoxShadow), which a fieldset
// contracts for its legend (paint/fieldset_painter.cc:75-84 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func borderBoxRect(box *layout.Box) layout.PhysicalRect {
	return rectXYWH(box.X, box.Y, box.Width, box.Height)
}

// rectXYWH builds a PhysicalRect from its origin and size.
func rectXYWH(x, y, w, h float64) layout.PhysicalRect {
	return layout.PhysicalRect{Offset: layout.PhysicalOffset{X: x, Y: y}, Size: layout.PhysicalSize{Width: w, Height: h}}
}

// backgroundClipRectForClip computes the background painting area based on
// a background-clip value (border-box, padding-box, content-box).
func backgroundClipRectForClip(box *layout.Box, rect layout.PhysicalRect, clip css.BackgroundClipType) (float64, float64, float64, float64) {
	switch clip {
	case css.BackgroundClipPaddingBox:
		return pixelSnap(
			rect.Offset.X+box.Border.Left, rect.Offset.Y+box.Border.Top,
			rect.Size.Width-box.Border.Left-box.Border.Right,
			rect.Size.Height-box.Border.Top-box.Border.Bottom)
	case css.BackgroundClipContentBox:
		return pixelSnap(
			rect.Offset.X+box.Border.Left+box.Padding.Left,
			rect.Offset.Y+box.Border.Top+box.Padding.Top,
			rect.Size.Width-box.Border.Left-box.Border.Right-box.Padding.Left-box.Padding.Right,
			rect.Size.Height-box.Border.Top-box.Border.Bottom-box.Padding.Top-box.Padding.Bottom)
	default: // border-box
		return pixelSnap(rect.Offset.X, rect.Offset.Y, rect.Size.Width, rect.Size.Height)
	}
}

// backgroundPaintRectForLayer returns the background painting area for a
// box's fill layer: its background-clip rect. (The canvas background is
// painted by the view, view_painter.go.)
func (r *Renderer) backgroundPaintRectForLayer(layer *PaintLayer, rect layout.PhysicalRect, clip css.BackgroundClipType) (float64, float64, float64, float64) {
	return backgroundClipRectForClip(layer.Box, rect, clip)
}

// isClippedWithLocalScrolling mirrors FillLayerInfo::
// is_clipped_with_local_scrolling (box_painter_base.cc:639-641 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), fed PhysicalBoxFragment::
// IsScrollContainer by BoxFragmentPainter::GetFillLayerInfo
// (box_fragment_painter.cc:2345-2358): a fill layer with
// background-attachment: local on a scroll container paints in the
// scrolled contents' coordinate space. A canvas background is painted by
// the view (ViewPainter), never through this box path.
func isClippedWithLocalScrolling(layer *PaintLayer, attachment css.BackgroundAttachmentType) bool {
	return layer.Box != nil && layer.Box.IsScrollContainer() &&
		attachment == css.BackgroundAttachmentLocal
}

// contouredBorderClip returns the box ContouredBorderRectForClip
// (box_painter_base.cc:1236-1246 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) clips a rounded fill to:
// content-box first, then the padding box for padding-box or a
// local-scrolling layer (its inner border), else the declared clip.
func contouredBorderClip(clip css.BackgroundClipType, local bool) css.BackgroundClipType {
	switch {
	case clip == css.BackgroundClipContentBox:
		return clip
	case clip == css.BackgroundClipPaddingBox || local:
		return css.BackgroundClipPaddingBox
	}
	return clip
}

// bottomLayerAttachment returns the background-attachment of the bottom
// surviving fill layer, or the element's style when it has no fill layers
// (only background-color + background-attachment are declared).
func bottomLayerAttachment(layer *PaintLayer) css.BackgroundAttachmentType {
	var bottom *css.FillLayer
	for cur := layer.BackgroundLayers; cur != nil; cur = cur.Next {
		bottom = cur
	}
	if bottom != nil {
		return bottom.Attachment
	}
	if layer.Box != nil && layer.Box.Style != nil {
		return layer.Box.Style.GetBackgroundAttachment()
	}
	return ""
}

// effectiveBackgroundClip returns the box the background color's rounded
// clip uses: the bottom-most CSS layer's declared clip resolved through
// ContouredBorderRectForClip (contouredBorderClip) with the bottom layer's
// local scrolling.
//
// The declared clip is the pre-computed background-color clip
// (Style.GetBackgroundColorClip), which already selects the bottom-most
// CSS layer's clip with the proper layer-count cycling. The
// BackgroundLayers list must NOT be used to re-derive it: CullEmptyLayers
// drops empty trailing layers and always keeps the head, so its tail is
// the topmost surviving layer rather than the CSS bottom-most layer (e.g.
// `background-image: none, none` collapses to the head's clip).
func effectiveBackgroundClip(layer *PaintLayer) css.BackgroundClipType {
	return contouredBorderClip(layer.BackgroundClip,
		isClippedWithLocalScrolling(layer, bottomLayerAttachment(layer)))
}

// backgroundClipRadiiForClip returns the border radii inset to a
// background-clip box: Blink's Radii inset (shrink Rx by the horizontal
// inset, Ry by the vertical), NOT re-constrained to the inset rect — only
// the outer border radii are constrained (PixelSnappedContouredBorderWithOutsets
// / PixelSnappedContouredInnerBorder, contoured_border_geometry.cc:207-255 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Radii that overlap in the inset
// rect are clipped corner by corner (clipRoundedInnerRect).
func backgroundClipRadiiForClip(layer *PaintLayer, rect layout.PhysicalRect, clip css.BackgroundClipType) css.EllipticalRadii {
	radii := layer.BorderRadius
	box := layer.Box
	var top, right, bottom, left float64
	switch clip {
	case css.BackgroundClipPaddingBox:
		top, right, bottom, left = box.Border.Top, box.Border.Right, box.Border.Bottom, box.Border.Left
	case css.BackgroundClipContentBox:
		top = box.Border.Top + box.Padding.Top
		right = box.Border.Right + box.Padding.Right
		bottom = box.Border.Bottom + box.Padding.Bottom
		left = box.Border.Left + box.Padding.Left
	default: // border-box
		return radii
	}
	return radii.Inset(top, right, bottom, left)
}

// bodyOverflowPropagatesToViewport reports whether a <body> element's overflow
// propagates to the viewport (CSS Overflow §3.3). Propagation happens only when
// the root <html> has visible overflow and establishes no paint/layout
// containment; root containment (e.g. contain: paint) stops propagation, so the
// body retains its own scrollbar. When the root itself has non-visible overflow,
// the root — not the body — is the viewport-propagating element, and the body
// keeps its own scrollbar.
// paintScrollbars paints the scrollbars a scroll container box has
// (paintScrollbarWidgets), in the space layout reserved for them
// (box.ComputeScrollbars, CSS Overflow §3); the vertical bar is on the
// physical right by default or the physical left for horizontal RTL
// (ShouldPlaceVerticalScrollbarOnLeft), the horizontal bar on the physical
// bottom.
//
// Blink analog: ScrollableAreaPainter::PaintScrollbar /
// ScrollbarThemeAura::PaintThumb+PaintTrackBackground
// (scrollable_area_painter.cc @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (r *Renderer) paintScrollbars(layer *PaintLayer) {
	box := layer.Box
	if box == nil || box.Style == nil {
		return
	}
	// Only the scrollbars that exist: a scrollbar-gutter reserved for a
	// scrollbar the box does not have stays empty (RectForVerticalScrollbar
	// / RectForHorizontalScrollbar, paint_layer_scrollable_area.cc:
	// 1488-1527 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	sb := box.ComputeScrollbars(layout.ExcludeScrollbarGutter)
	if sb.Right <= 0 && sb.Left <= 0 && sb.Bottom <= 0 {
		return // no scrollbar (the common case)
	}
	// Skip boxes that do not own their scrollbar widget:
	//   - The root <html> and a viewport-defining <body> propagate their
	//     overflow to the viewport (CSS Overflow §3.3); the viewport — not the
	//     element box — owns that scrollbar, and the view paints it
	//     (ViewPainter.paintScrollbars). IsViewportDefiningBody encodes the propagation
	//     rule (root overflow visible + no containment + first body in DOM),
	//     so a body kept non-propagating by root containment still paints its
	//     own scrollbar (overflow-body-propagation-011).
	//   - Replaced elements (img, iframe, video, canvas, …) get the UA
	//     `overflow: clip` treatment and never generate scrollbars even with
	//     overflow: scroll (CSS Overflow §3.7).
	if box.Node != nil {
		switch {
		case box.Node.TagName == "html":
			return
		case IsViewportDefiningBody(box):
			return
		case html.IsReplacedElement(box.Node):
			return
		}
	}

	// Padding-box geometry: the gutter sits between the inner border edge
	// and the padding edge. Overflow controls are clipped to the border
	// box: a scrollbar thicker than its box shows only the part inside it
	// (FragmentPaintPropertyTreeBuilder::NeedsOverflowControlsClip /
	// UpdateOverflowControlsClip, core/paint/paint_property_tree_builder.cc:
	// 2799-2859 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	r.paintScrollbarWidgets(scrollbarWidgets{
		paddingBox: layout.PhysicalRect{
			Offset: layout.PhysicalOffset{X: box.X + box.Border.Left, Y: box.Y + box.Border.Top},
			Size: layout.PhysicalSize{
				Width:  box.Width - box.Border.Left - box.Border.Right,
				Height: box.Height - box.Border.Top - box.Border.Bottom,
			},
		},
		clip: layout.PhysicalRect{
			Offset: layout.PhysicalOffset{X: box.X, Y: box.Y},
			Size:   layout.PhysicalSize{Width: box.Width, Height: box.Height},
		},
		scrollbars: layout.PhysicalEdges{Top: sb.Top, Right: sb.Right, Bottom: sb.Bottom, Left: sb.Left},
		colors:     box.Style.GetScrollbarColor(),
		scroll:     box,
	})
}

// scrollbarWidgets is what paintScrollbarWidgets paints: the scrollbars of
// one scroll container, a box or the LayoutView.
type scrollbarWidgets struct {
	// paddingBox is the scroll container's padding box, the scrollbars
	// along its edges; clip is the rect they are clipped to.
	paddingBox, clip layout.PhysicalRect
	// scrollbars is the thickness of each scrollbar that exists, on its
	// side (ComputeScrollbars with ExcludeScrollbarGutter): the vertical
	// one at Right or Left, the horizontal one at Bottom.
	scrollbars layout.PhysicalEdges
	// colors is the container's scrollbar-color.
	colors css.ScrollbarColorValue
	// scroll carries the container's scroll offset and range; nil when it
	// is not scrolled.
	scroll *layout.Box
}

// paintScrollbarWidgets paints the classic scrollbar widget (track + thumb)
// of each scrollbar in w: the vertical bar spans the padding box's height
// and owns the corner, the horizontal bar fills the remaining width beside
// it. scrollbar-color maps the thumb and track colours (CSS Scrollbars 1);
// auto uses the engine's default classic colours. The thumb is half the
// track, placed along it by the scroll position (thumbPosition).
func (r *Renderer) paintScrollbarWidgets(w scrollbarWidgets) {
	vWidth, vOnLeft := w.scrollbars.Right, false
	if w.scrollbars.Left > 0 {
		vWidth, vOnLeft = w.scrollbars.Left, true
	}
	hHeight := w.scrollbars.Bottom

	// Resolve track/thumb colours. scrollbar-color: <thumb> <track>.
	trackColor := css.Color{R: 200, G: 200, B: 200, A: 1}
	thumbColor := css.Color{R: 160, G: 160, B: 160, A: 1}
	if !w.colors.IsAuto {
		thumbColor = w.colors.Thumb
		trackColor = w.colors.Track
	}
	var offset, minimum, maximum html.ScrollOffset
	if w.scroll != nil {
		offset, minimum, maximum = w.scroll.ScrollOffset, w.scroll.MinimumScrollOffset, w.scroll.MaximumScrollOffset
	}

	px, py := w.paddingBox.Offset.X, w.paddingBox.Offset.Y
	pw, ph := w.paddingBox.Size.Width, w.paddingBox.Size.Height
	fill := func(x, y, width, height float64, c css.Color) {
		x0, y0 := max(x, w.clip.Offset.X), max(y, w.clip.Offset.Y)
		width, height = min(x+width, w.clip.Offset.X+w.clip.Size.Width)-x0, min(y+height, w.clip.Offset.Y+w.clip.Size.Height)-y0
		if width <= 0 || height <= 0 {
			return
		}
		sx, sy, sw, sh := pixelSnap(x0, y0, width, height)
		r.setColor(c)
		r.dc.DrawRectangle(sx, sy, sw, sh)
		r.dc.Fill()
	}

	// Vertical bar: full padding-box height, owns the corner.
	if vWidth > 0 {
		vx := px + pw - vWidth
		if vOnLeft {
			vx = px
		}
		fill(vx, py, vWidth, ph, trackColor)
		fill(vx, py+thumbPosition(ph, offset.Y, minimum.Y, maximum.Y), vWidth, ph*0.5, thumbColor)
	}
	// Horizontal bar: remaining width beside the vertical bar.
	if hHeight > 0 {
		hx := px
		if vOnLeft {
			hx = px + vWidth
		}
		hw := pw - vWidth
		hy := py + ph - hHeight
		fill(hx, hy, hw, hHeight, trackColor)
		fill(hx+thumbPosition(hw, offset.X, minimum.X, maximum.X), hy, hw*0.5, hHeight, thumbColor)
	}
}

// thumbPosition returns the thumb's offset along a track of trackLength
// whose thumb is half the track: the scroll position (offset relative to
// the minimum, Scrollbar::CurrentPos) scaled from the scroll range
// (Scrollbar::Maximum, scroll/scrollbar.cc:147-154) onto the free track.
// Mirrors ScrollbarTheme::ThumbPosition (scroll/scrollbar_theme.cc:195-208
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) with louis14's fixed
// half-track thumb length.
func thumbPosition(trackLength, offset, minimum, maximum float64) float64 {
	size := maximum - minimum
	if size <= 0 {
		return 0
	}
	return max(0, offset-minimum) * (trackLength - trackLength*0.5) / size
}

// drawBackground paints the layer's background color and image layers (pre-computed).
// Layers are painted bottom-to-top (Blink's IterateFillLayersInReverseOrder).
// Background-color is painted only with the bottommost layer.
//
// A background that transfers to the view is painted by the view
// (paintViewBackground), not here (BoxFragmentPainter::PaintBackground,
// box_fragment_painter.cc:1923 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) drawBackground(layer *PaintLayer, rect layout.PhysicalRect) {
	if r.backgroundTransfersToView(layer) {
		return
	}
	r.paintFillLayers(layer, rect, nil)
}

// paintFillLayers paints layer's background color and fill layers on rect.
// ctx is the background paint context; nil means the box's own
// (BoxFragmentPainter::PaintFillLayers, box_fragment_painter.cc:1946 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) paintFillLayers(layer *PaintLayer, rect layout.PhysicalRect, ctx *BoxBackgroundPaintContext) {
	fl := layer.BackgroundLayers
	if fl == nil {
		// No fill layers: only the background color.
		r.paintFillLayerColor(layer, rect)
		return
	}

	// The paint context is per box, shared by all its fill layers
	// (BoxBackgroundPaintContext, box_background_paint_context.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	paintRect := backgroundPaintRect(rect)
	if ctx == nil {
		ctx = r.newBoxBackgroundPaintContext(layer)
	}

	// Paint from bottom to top.
	fl.IterateReverse(func(bg *css.FillLayer) {
		// FillLayerInfo takes the respect-orientation from the painted box's
		// style (box_painter_base.cc:633 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		img := r.loadFillLayerImage(layer, bg)
		// Background-color only on the bottom layer, and not under an
		// image that occludes it (FillLayerInfo::should_paint_color,
		// box_painter_base.cc:696-699).
		if bg.IsBottomLayer() && !imageOccludesNextLayers(bg, img) {
			r.paintFillLayerColor(layer, rect)
		}
		if bg.Gradient != "" || !img.isNone() {
			r.paintFillLayer(layer, ctx, rect, paintRect, bg, img)
		}
	})
}

// paintFillLayerColor paints the background color under the bottom-most
// CSS layer's clip (effectiveBackgroundClip) — the color branch of
// BoxPainterBase::PaintFillLayer for the bottom layer
// (PaintFillLayerBackground, box_painter_base.cc:1264-1275 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it fills the layer's clip
// area, within the scrolled contents for a local-scrolling bottom layer.
func (r *Renderer) paintFillLayerColor(layer *PaintLayer, rect layout.PhysicalRect) {
	if layer.BackgroundColor.A == 0 {
		return
	}
	local := isClippedWithLocalScrolling(layer, bottomLayerAttachment(layer))
	r.dc.Push()
	defer r.dc.Pop()
	r.fillLayerClipPath(layer, rect, effectiveBackgroundClip(layer), local)
	r.setColor(layer.BackgroundColor)
	r.dc.Fill()
}

// fillLayerImage is one fill layer's fetched url() image (StyleFetchedImage):
// a raster image, or an SVG image drawn at the tile size. Neither set means
// the layer paints its gradient.
type fillLayerImage struct {
	raster image.Image
	svg    *images.SVGImage
}

func (f fillLayerImage) isNone() bool { return f.raster == nil && f.svg == nil }

// imageOccludesNextLayers reports whether bg's image covers everything
// beneath it: FillLayer::ImageOccludesNextLayers for the source-over,
// normal-blend composite louis14 paints with — an image that tiles the
// layer (ImageTilesLayer: repeat or round on both axes) and is known to be
// opaque with a non-empty size (ImageIsOpaque) (core/style/fill_layer.cc:
// 419-464 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It takes the decoded
// image because louis14's css.FillLayer holds only the url. Only a raster
// image is known to be opaque here (BitmapImage::
// CurrentFrameKnownToBeOpaque); an SVG image never is, and a gradient's
// opacity (CSSGradientValue::KnownToBeOpaque) is not ported.
func imageOccludesNextLayers(bg *css.FillLayer, img fillLayerImage) bool {
	tiles := func(t css.BackgroundRepeatType) bool {
		return t == css.BackgroundRepeatRepeat || t == css.BackgroundRepeatRound
	}
	if img.raster == nil || !tiles(bg.Repeat.X) || !tiles(bg.Repeat.Y) || img.raster.Bounds().Empty() {
		return false
	}
	o, ok := img.raster.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

// layerImageFetcher returns the image fetcher making its requests for the
// document of layer's element: that document's origin decides which images
// are cross-origin. A nil layer is of no known document.
func (r *Renderer) layerImageFetcher(layer *PaintLayer) images.ImageFetcher {
	if layer == nil || layer.Box == nil || layer.Box.Node == nil {
		return r.imageFetcher
	}
	return images.FetcherForDocument(r.imageFetcher, layer.Box.Node.GetDocument())
}

// loadFillLayerImage fetches the url() image of a fill layer of layer's box,
// keeping an SVG document as an SVGImage (StyleFetchedImage over an SVGImage)
// so it is sized by its natural sizing info and drawn for its container. A
// bitmap is loaded as it is drawn under the box's image-orientation: its size
// is then Image::SizeAsFloat(respect_orientation), so the natural sizing info
// every painter derives from it is the oriented one (StyleFetchedImage::
// GetNaturalSizingInfo, style_fetched_image.cc:163-176 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). None when the layer has no url()
// image or there is no fetcher (data: URIs decode inline and need none).
func (r *Renderer) loadFillLayerImage(layer *PaintLayer, bg *css.FillLayer) fillLayerImage {
	if bg.Image == nil || (r.imageFetcher == nil && !stdnet.IsDataURL(bg.Image.Data.Absolute)) {
		return fillLayerImage{}
	}
	url, fetcher := bg.Image.Data.Absolute, r.layerImageFetcher(layer)
	if svg := images.LoadSVGImageWithFetcher(url, fetcher); svg != nil {
		return fillLayerImage{svg: svg}
	}
	img, _ := images.LoadImageForOrientation(url, fetcher, layer.ImageOrientation)
	return fillLayerImage{raster: img}
}

// paintFillLayer paints one fill layer's image content (url() image img,
// or the layer's gradient when img is none) clipped to its background-clip
// area. Mirrors the image branch of BoxPainterBase::PaintFillLayer
// (box_painter_base.cc:1349-1570 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a local-scrolling layer is
// positioned in the scrolled paint rect (:1378-1386, :1424-1425).
func (r *Renderer) paintFillLayer(layer *PaintLayer, ctx *BoxBackgroundPaintContext, rect layout.PhysicalRect, paintRect geometry.PhysicalRect, bg *css.FillLayer, img fillLayerImage) {
	local := isClippedWithLocalScrolling(layer, bg.Attachment)
	r.dc.Push()
	defer r.dc.Pop()
	scrolledPaintRect, aa := r.fillLayerClipPath(layer, rect, contouredBorderClip(bg.Clip, local), local)
	clipPath(r.dc, aa, textshape.ClipOpIntersect)
	if local {
		paintRect = backgroundPaintRect(scrolledPaintRect)
	}
	r.paintFillLayerImage(ctx, paintRect, bg, img, layer.ImageRendering, ctx.ImageStyle(layer.Box.Style))
}

// fillLayerClipPath builds the path of a fill layer's clip area and
// returns its scrolled paint rect. clip is already resolved by
// contouredBorderClip. A local-scrolling layer first clips the context to
// the overflow clip rect (AdjustRectForScrolledContent; the caller holds
// the state save), so a padding-box clip of the scrolled rect equals
// Blink's unclipped border-box one there. The rounded fill clips against
// the unscrolled rect (ContouredBorderRectForClip, box_painter_base.cc:
// 1474-1477 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the non-rounded
// padding/content clip contracts the scrolled one (:1533-1551).
//
// It also returns how a clip to that path anti-aliases: a renderable
// rounded rect is RoundedInnerRectClipper's ClipContouredRect
// (anti-aliased); a plain rect is GraphicsContext::Clip
// (ToPixelSnappedRect(clip_rect), not anti-aliased, :1540-1551).
func (r *Renderer) fillLayerClipPath(layer *PaintLayer, rect layout.PhysicalRect, clip css.BackgroundClipType, local bool) (layout.PhysicalRect, graphics.AntiAliasingMode) {
	scrolledPaintRect := rect
	if local {
		scrolledPaintRect = r.adjustRectForScrolledContent(layer.Box, rect)
	}
	if radii := backgroundClipRadiiForClip(layer, rect, clip); !radii.IsZero() {
		x, y, w, h := r.backgroundPaintRectForLayer(layer, rect, clip)
		rr := FloatRoundedRect{Rect: geometry.NewRectF(x, y, w, h), Radii: radii}
		// A border-box fill under borders that obscure its edge shrinks
		// away from the anti-aliased border edge (ContouredBorderRectForClip,
		// box_painter_base.cc:1226-1231).
		if clip == css.BackgroundClipBorderBox && !local {
			if edges := borderEdgesForLayer(layer, backgroundPaintRect(rect)); computeBleedAvoidance(layer, edges) == layout.BackgroundBleedShrinkBackground {
				rr = backgroundRoundedRectAdjustedForBleedAvoidance(edges, rr)
			}
		}
		if rr.IsRenderable() {
			rr.addPath(r.dc)
			return scrolledPaintRect, graphics.AntiAliased
		}
		// Non-renderable rrect: corner-wise clip, then the plain rect
		// (PaintFastBottomLayer / PaintFillLayer's
		// RoundedInnerRectClipper, box_painter_base.cc:1101-1108,
		// :1503-1505 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		r.clipRoundedInnerRect(geometry.NewRectF(rect.Offset.X, rect.Offset.Y, rect.Size.Width, rect.Size.Height), rr)
		r.dc.DrawRectangle(x, y, w, h)
	} else {
		r.dc.DrawRectangle(r.backgroundPaintRectForLayer(layer, scrolledPaintRect, clip))
	}
	return scrolledPaintRect, graphics.NotAntiAliased
}

// adjustRectForScrolledContent mirrors BoxFragmentPainter::
// AdjustRectForScrolledContent (box_fragment_painter.cc:2321-2343 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it clips the context to the
// overflow clip rect (LayoutBox::OverflowClipRect, layout_box.cc:2364-2416:
// the padding box minus the scrollbars, not their empty gutters) and
// returns the paint rect of the
// scrolled contents with the borders at its ends — offset by the floored
// −ScrollPosition and sized to ScrollSize plus the borders snapped to
// whole pixels (ComputeSnappedBorders, box_painter_base.cc:1340-1345).
func (r *Renderer) adjustRectForScrolledContent(box *layout.Box, rect layout.PhysicalRect) layout.PhysicalRect {
	b, sb := box.Border, box.ComputeScrollbars(layout.ExcludeScrollbarGutter)
	x, y, w, h := backgroundClipRectForClip(box, rect, css.BackgroundClipPaddingBox)
	r.dc.DrawRectangle(x+sb.Left, y+sb.Top, w-sb.Left-sb.Right, h-sb.Top-sb.Bottom)
	r.dc.Clip()
	pos := box.ScrollPosition()
	return rectXYWH(
		rect.Offset.X-math.Floor(pos.X), rect.Offset.Y-math.Floor(pos.Y),
		box.ScrollSize.Width+math.Trunc(b.Left)+math.Trunc(b.Right),
		box.ScrollSize.Height+math.Trunc(b.Top)+math.Trunc(b.Bottom))
}

// toLayoutRect converts a float rect to LayoutUnits (round-to-nearest
// 1/64 px).
func toLayoutRect(x, y, w, h float64) geometry.PhysicalRect {
	return geometry.PhysicalRect{
		Offset: geometry.PhysicalOffsetFromF64Round(x, y),
		Size:   geometry.PhysicalSizeFromF64Round(w, h),
	}
}

// toLayoutStrut converts a css.BoxEdge to a LayoutUnit PhysicalBoxStrut.
func toLayoutStrut(e css.BoxEdge) geometry.PhysicalBoxStrut {
	return geometry.PhysicalBoxStrut{
		Top:    layoutunit.FromFloat64Round(e.Top),
		Right:  layoutunit.FromFloat64Round(e.Right),
		Bottom: layoutunit.FromFloat64Round(e.Bottom),
		Left:   layoutunit.FromFloat64Round(e.Left),
	}
}

// backgroundPaintRect returns Blink's paint_rect for a box's fill layer:
// its border-box paint rect.
func backgroundPaintRect(rect layout.PhysicalRect) geometry.PhysicalRect {
	return toLayoutRect(rect.Offset.X, rect.Offset.Y, rect.Size.Width, rect.Size.Height)
}

// newBoxBackgroundPaintContext builds the BoxBackgroundPaintContext for a
// box's fill layers: the LayoutBoxModelObject constructor
// (box_background_paint_context.cc:117-119, :176-187 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), positioning_box_ = the box
// itself. (The view's constructor is newViewBoxBackgroundPaintContext,
// view_painter.go.)
//
// louis14's has_background_fixed_to_viewport_ (HasBackgroundFixedToViewport,
// :342-364: no transformed ancestor) is the transform-depth rule CSS
// Transforms 1 §6 states. The fixed positioning area is the view's
// background rect, its overflow clip rect, as for the view's own fixed
// backgrounds (FixedAttachmentPositioningArea, :366-389); the target's
// bounds when there is no view.
func (r *Renderer) newBoxBackgroundPaintContext(layer *PaintLayer) *BoxBackgroundPaintContext {
	ctx := &BoxBackgroundPaintContext{
		fixedAttachmentPositioningArea: geometry.PhysicalRectFromRect(r.target.Bounds()),
	}
	if r.view != nil {
		ctx.fixedAttachmentPositioningArea = r.view.backgroundRect
	}
	box := layer.Box
	ctx.positioningBoxStyle = box.Style
	ctx.hasBackgroundFixedToViewport = r.transformDepth == 0
	ctx.borderOutsets = toLayoutStrut(box.Border)
	ctx.paddingOutsets = toLayoutStrut(box.Padding)
	widths := [4]float64{box.Border.Top, box.Border.Right, box.Border.Bottom, box.Border.Left}
	for side := range 4 {
		// BorderEdge::ObscuresBackground (core/style/border_edge.cc:56-67 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a double border
		// narrower than 3px paints as solid (BorderEdge::EffectiveStyle,
		// :23-30).
		style := layer.BorderStyles[side]
		if style == css.BorderStyleDouble && widths[side] < 3 {
			style = css.BorderStyleSolid
		}
		present := widths[side] > 0 && style != css.BorderStyleNone && style != "hidden"
		ctx.obscuringEdges[side] = present && layer.BorderColors[side].A >= 1 &&
			style != css.BorderStyleDotted && style != css.BorderStyleDashed && style != css.BorderStyleDouble
	}
	ctx.hasBorderImageOrCollapse = layer.BorderImageSource != nil ||
		(box.Style != nil && box.Style.GetBorderCollapse() == css.BorderCollapseCollapse)
	return ctx
}

// paintFillLayerImage paints one fill layer's image through the shared
// BackgroundImageGeometry: img is the fetched url() image, or none to paint
// the layer's gradient — a generated image with no natural size, painted
// through exactly the same geometry and tiling (StyleGeneratedImage →
// GradientGeneratedImage sized to TileSize()). An SVG image reports its
// natural sizing info (StyleFetchedImage::GetNaturalSizingInfo,
// style_fetched_image.cc:163-183) and is drawn laid out in a TileSize()
// container (StyleFetchedImage::GetImage → SVGImageForContainer,
// :231-247; box_painter_base.cc:1441-1443). Mirrors the image branch of
// BoxPainterBase::PaintFillLayer (box_painter_base.cc:1349-1570 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) → BackgroundImageGeometry::
// Calculate → PaintFillLayerBackground (:1250-1298) → DrawTiledBackground.
// imageStyle is BoxBackgroundPaintContext::ImageStyle
// (box_background_paint_context.cc:399-405).
func (r *Renderer) paintFillLayerImage(ctx *BoxBackgroundPaintContext, paintRect geometry.PhysicalRect, bg *css.FillLayer, img fillLayerImage, imageRendering string, imageStyle *css.Style) {
	var info layout.NaturalSizingInfo
	var tileImage func(w, h int) image.Image
	switch {
	case img.svg != nil:
		info = naturalSizingInfoForSVG(img.svg.Sizing)
		tileImage = func(w, h int) image.Image {
			if tile := r.svgImageForContainer(img.svg, geometry.SizeF{Width: float64(w), Height: float64(h)}, w, h); tile != nil {
				return tile
			}
			return image.Transparent
		}
	case img.raster != nil:
		src := img.raster
		srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
		if srcW == 0 || srcH == 0 {
			return
		}
		info = layout.MakeFixedNaturalSizingInfo(geometry.SizeF{Width: float64(srcW), Height: float64(srcH)})
		tileImage = func(w, h int) image.Image {
			if w == srcW && h == srcH {
				return src
			}
			return scaleImage(src, srcW, srcH, w, h, imageRendering)
		}
	default:
		tileImage = func(w, h int) image.Image {
			return r.renderGeneratedImage(bg.Gradient, w, h, imageStyle)
		}
	}
	var g BackgroundImageGeometry
	g.Calculate(bg, ctx, paintRect, info)
	// PaintFillLayerBackground skips an empty dest rect or tile
	// (box_painter_base.cc:1277-1278).
	if g.SnappedDestRect().IsEmpty() || g.TileSize().Width.LessEqual(layoutunit.Zero) ||
		g.TileSize().Height.LessEqual(layoutunit.Zero) {
		return
	}
	r.drawTiledBackground(&g, tileImage)
}

// drawTiledBackground paints the tile grid the geometry describes into its
// snapped dest rect: tiles of TileSize() separated by SpaceSize(), the first
// at SnappedDestRect().offset + ComputePhase(). Each tile is drawn at its
// pixel-snapped extent through the draw context, so the active clip
// (including a rounded background clip mask) and transform apply to every
// pixel. Mirrors DrawTiledBackground (box_painter_base.cc:814-890 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), including its rule that a tile
// within 0.5px of the dest size takes the dest size (no lone repeated row
// or column, :862-874). tileImage returns the image scaled to a w×h tile.
func (r *Renderer) drawTiledBackground(g *BackgroundImageGeometry, tileImage func(w, h int) image.Image) {
	dest := g.SnappedDestRect()
	destPx := geometry.ToPixelSnappedRect(dest)
	tileW, tileH := g.TileSize().Width.Float64(), g.TileSize().Height.Float64()
	if math.Abs(tileW-dest.Size.Width.Float64()) <= 0.5 {
		tileW = dest.Size.Width.Float64()
	}
	if math.Abs(tileH-dest.Size.Height.Float64()) <= 0.5 {
		tileH = dest.Size.Height.Float64()
	}
	stepW := tileW + g.SpaceSize().Width.Float64()
	stepH := tileH + g.SpaceSize().Height.Float64()
	if stepW <= 0 || stepH <= 0 {
		return
	}
	phase := g.ComputePhase()
	originX := dest.Offset.Left.Float64() + phase.Left.Float64()
	originY := dest.Offset.Top.Float64() + phase.Top.Float64()
	// The pattern extends in both directions. ComputePhase keeps the phase
	// within one step, so at most one step back reaches the near edge.
	if originX > float64(destPx.Min.X) {
		originX -= stepW
	}
	if originY > float64(destPx.Min.Y) {
		originY -= stepH
	}

	// Assemble the visible tiles into one dest-sized buffer, then draw it
	// once through the context so its clip (a rounded background clip
	// mask) and transform are applied once per layer, not once per tile.
	// Zero-origin buffer: the context's transformed DrawImage path maps
	// source coordinates from (0,0), so a buffer whose bounds start at
	// destPx.Min would be offset twice under a transform.
	buf := image.NewRGBA(image.Rect(0, 0, destPx.Dx(), destPx.Dy()))
	var tiles [4]struct {
		size image.Point
		img  image.Image
	}
	nTiles := 0
	tileFor := func(size image.Point) image.Image {
		for i := range nTiles {
			if tiles[i].size == size {
				return tiles[i].img
			}
		}
		img := tileImage(size.X, size.Y)
		if nTiles < len(tiles) {
			tiles[nTiles].size, tiles[nTiles].img = size, img
			nTiles++
		}
		return img
	}
	for j := 0; ; j++ {
		ty := originY + float64(j)*stepH
		if ty >= float64(destPx.Max.Y) {
			break
		}
		y0, y1 := int(math.Round(ty)), int(math.Round(ty+tileH))
		if y1 <= destPx.Min.Y || y1 <= y0 {
			continue
		}
		for i := 0; ; i++ {
			tx := originX + float64(i)*stepW
			if tx >= float64(destPx.Max.X) {
				break
			}
			x0, x1 := int(math.Round(tx)), int(math.Round(tx+tileW))
			if x1 <= destPx.Min.X || x1 <= x0 {
				continue
			}
			tileRect := image.Rect(x0, y0, x1, y1)
			tile := tileFor(tileRect.Size())
			vis := tileRect.Intersect(destPx)
			draw.Draw(buf, vis.Sub(destPx.Min), tile, tile.Bounds().Min.Add(vis.Min.Sub(tileRect.Min)), draw.Src)
		}
	}
	r.dc.DrawImage(buf, destPx.Min.X, destPx.Min.Y)
}

// drawImage paints an <img> element's image. Mirrors
// ImagePainter::PaintReplaced (core/paint/image_painter.cc:118-203 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the paint rect is the replaced
// content rect (LayoutReplaced::ReplacedContentRect →
// ComputeReplacedContentRect, layout_replaced.cc:356-420, which without an
// object-view-box is ComputeObjectFitAndPositionRect over the image's natural
// size), and the visual rect is the content box when the element
// ClipsToContentBox, else the paint rect.
func (r *Renderer) drawImage(layer *PaintLayer) {
	if layer.ImageSrc == "" || (r.imageFetcher == nil && !stdnet.IsDataURL(layer.ImageSrc)) {
		return
	}
	contentRect := replacedContentBox(layer.Box)
	if contentRect.Size.IsEmpty() {
		return
	}

	fetcher := images.FetcherWithCrossOrigin(r.layerImageFetcher(layer), layer.Box.Node.CrossOriginAttribute())

	// An SVG image is fitted by its SVG natural dimensions
	// (LayoutImageResource::GetNaturalDimensions → SVGImageForContainer::
	// GetNaturalDimensions, layout_image_resource.cc:153-158 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and drawn laid out at the
	// destination size: PaintIntoRect paints image_resource.GetImage(
	// dest_rect.size), an SVGImageForContainer (image_painter.cc:214-217).
	if svg := images.LoadSVGImageWithFetcher(layer.ImageSrc, fetcher); svg != nil {
		paintRect := layout.ComputeReplacedContentRect(layer.ObjectFit, layer.ObjectPosition, layer.ObjectViewBox, contentRect,
			layout.PhysicalNaturalSizingInfoFromSizingInfo(naturalSizingInfoForSVG(svg.Sizing)))
		dest := geometry.ToPixelSnappedRect(paintRect)
		if dest.Empty() {
			return
		}
		img := r.svgImageForContainer(svg, geometry.SizeF{Width: paintRect.Size.Width.Float64(), Height: paintRect.Size.Height.Float64()}, dest.Dx(), dest.Dy())
		if img == nil {
			return
		}
		r.paintImageIntoRect(layer, img, paintRect, imageVisualRect(layer, contentRect, paintRect))
		return
	}

	// ImagePainter::PaintIntoRect draws with the style's respect-orientation
	// (image_painter.cc:224-247), and the natural size the replaced content
	// rect is fitted to is the oriented size.
	img, err := images.LoadImageForOrientation(layer.ImageSrc, fetcher, layer.ImageOrientation)
	if err != nil {
		return
	}
	srcW, srcH := img.Bounds().Dx(), img.Bounds().Dy()
	if srcW == 0 || srcH == 0 {
		return
	}
	paintRect := layout.ComputeReplacedContentRect(layer.ObjectFit, layer.ObjectPosition, layer.ObjectViewBox, contentRect,
		layout.MakeFixedPhysicalNaturalSizingInfo(geometry.NewPhysicalSize(srcW, srcH)))
	r.paintImageIntoRect(layer, img, paintRect, imageVisualRect(layer, contentRect, paintRect))
}

// replacedContentBox is a replaced box's content box in page coordinates
// (PhysicalContentBoxRect moved to the paint offset).
func replacedContentBox(box *layout.Box) geometry.PhysicalRect {
	return geometry.PhysicalRect{
		Offset: geometry.PhysicalOffsetFromF64Round(box.X+box.Border.Left+box.Padding.Left, box.Y+box.Border.Top+box.Padding.Top),
		Size: geometry.PhysicalSizeFromF64Round(
			box.Width-box.Border.Left-box.Border.Right-box.Padding.Left-box.Padding.Right,
			box.Height-box.Border.Top-box.Border.Bottom-box.Padding.Top-box.Padding.Bottom),
	}
}

// paintCanvas paints a <canvas>'s bitmap. Mirrors HTMLCanvasPainter::
// PaintReplaced (core/paint/html_canvas_painter.cc:36-88 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the paint rect is the replaced
// content rect over the canvas's natural size (its bitmap size), drawn with
// the image-rendering interpolation (InterpolationQualityForCanvas, :22-33)
// and, like an image, clipped to the content box when the element
// ClipsToContentBox. A clear canvas paints nothing.
func (r *Renderer) paintCanvas(layer *PaintLayer) {
	bitmap := layer.Canvas.CanvasBitmap
	if bitmap == nil {
		return
	}
	contentRect := replacedContentBox(layer.Box)
	if contentRect.Size.IsEmpty() {
		return
	}
	w, h := layer.Canvas.CanvasSize()
	paintRect := layout.ComputeReplacedContentRect(layer.ObjectFit, layer.ObjectPosition, layer.ObjectViewBox, contentRect,
		layout.MakeFixedPhysicalNaturalSizingInfo(geometry.NewPhysicalSize(w, h)))
	r.paintImageIntoRect(layer, bitmap, paintRect, imageVisualRect(layer, contentRect, paintRect))
}

// imageVisualRect is ImagePainter::PaintReplaced's visual rect
// (image_painter.cc:141-146 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the
// content box when the element ClipsToContentBox, else the paint rect.
func imageVisualRect(layer *PaintLayer, contentRect, paintRect geometry.PhysicalRect) geometry.PhysicalRect {
	if layer.ClipsToContentBox {
		return contentRect
	}
	return paintRect
}

// paintImageIntoRect draws img scaled into destRect, restricted to
// contentRect. Mirrors ImagePainter::PaintIntoRect (core/paint/
// image_painter.cc:205-302 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): when
// contentRect does not contain destRect, the pixel-snapped destination is
// intersected with the pixel-snapped content rect and the source rect mapped
// to match, and the draw clamps sampling to that source rect
// (Image::ImageClampingMode::kClampImageToSourceRect, :297-301). louis14
// scales the whole image to the pixel-snapped destination and crops that,
// which maps destination pixels to the same source points as Blink's
// mapped source rect; the bilinear filter is clamped to the source pixels
// the mapped rect covers so pixels outside it do not bleed in.
func (r *Renderer) paintImageIntoRect(layer *PaintLayer, img image.Image, destRect, contentRect geometry.PhysicalRect) {
	pixelSnappedDestRect := geometry.ToPixelSnappedRect(destRect)
	if pixelSnappedDestRect.Empty() {
		return
	}
	srcW, srcH := img.Bounds().Dx(), img.Bounds().Dy()
	drawRect := pixelSnappedDestRect
	clamp := image.Rect(0, 0, srcW, srcH)
	if !contentRect.Contains(destRect) {
		drawRect = geometry.ToPixelSnappedRect(contentRect).Intersect(pixelSnappedDestRect)
		if drawRect.Empty() {
			return
		}
		// src_rect = MapRect(pixel-snapped content ∩ dest, pixel-snapped
		// dest, full source) (image_painter.cc:230-240).
		d := pixelSnappedDestRect
		sx := float64(srcW) / float64(d.Dx())
		sy := float64(srcH) / float64(d.Dy())
		clamp = image.Rect(
			int(math.Floor(float64(drawRect.Min.X-d.Min.X)*sx)),
			int(math.Floor(float64(drawRect.Min.Y-d.Min.Y)*sy)),
			int(math.Ceil(float64(drawRect.Max.X-d.Min.X)*sx)),
			int(math.Ceil(float64(drawRect.Max.Y-d.Min.Y)*sy))).Intersect(clamp)
	}
	scaled := scaleImageClamped(img, srcW, srcH, pixelSnappedDestRect.Dx(), pixelSnappedDestRect.Dy(), layer.ImageRendering, clamp)
	finalImg := scaled.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(drawRect.Sub(pixelSnappedDestRect.Min))
	finalX, finalY := drawRect.Min.X, drawRect.Min.Y

	r.dc.DrawImage(finalImg, finalX, finalY)
}

// scaleImageNearest scales src to dstW×dstH using nearest-neighbor.
func scaleImageNearest(src image.Image, srcW, srcH, dstW, dstH int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for dy := 0; dy < dstH; dy++ {
		sy := dy * srcH / dstH
		for dx := 0; dx < dstW; dx++ {
			sx := dx * srcW / dstW
			dst.Set(dx, dy, src.At(src.Bounds().Min.X+sx, src.Bounds().Min.Y+sy))
		}
	}
	return dst
}

// scaleImageBilinear scales src to dstW×dstH using bilinear interpolation.
// This produces smoother results than nearest-neighbor for photographic images.
// The filter's source taps are clamped to clamp (source pixel coordinates).
func scaleImageBilinear(src image.Image, srcW, srcH, dstW, dstH int, clamp image.Rectangle) image.Image {
	if dstW <= 0 || dstH <= 0 || srcW <= 0 || srcH <= 0 {
		return image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	b := src.Bounds()

	for dy := 0; dy < dstH; dy++ {
		// Map destination pixel center to source coordinate.
		sy := (float64(dy)+0.5)*float64(srcH)/float64(dstH) - 0.5
		sy0 := int(math.Floor(sy))
		sy1 := sy0 + 1
		fy := sy - float64(sy0)
		sy0, sy1 = clampInt(sy0, clamp.Min.Y, clamp.Max.Y-1), clampInt(sy1, clamp.Min.Y, clamp.Max.Y-1)

		for dx := 0; dx < dstW; dx++ {
			sx := (float64(dx)+0.5)*float64(srcW)/float64(dstW) - 0.5
			sx0 := int(math.Floor(sx))
			sx1 := sx0 + 1
			fx := sx - float64(sx0)
			sx0, sx1 = clampInt(sx0, clamp.Min.X, clamp.Max.X-1), clampInt(sx1, clamp.Min.X, clamp.Max.X-1)

			// Sample four source pixels.
			r00, g00, b00, a00 := src.At(b.Min.X+sx0, b.Min.Y+sy0).RGBA()
			r10, g10, b10, a10 := src.At(b.Min.X+sx1, b.Min.Y+sy0).RGBA()
			r01, g01, b01, a01 := src.At(b.Min.X+sx0, b.Min.Y+sy1).RGBA()
			r11, g11, b11, a11 := src.At(b.Min.X+sx1, b.Min.Y+sy1).RGBA()

			// Bilinear interpolation.
			lerp := func(v00, v10, v01, v11 uint32) uint8 {
				top := float64(v00)*(1-fx) + float64(v10)*fx
				bot := float64(v01)*(1-fx) + float64(v11)*fx
				return uint8((top*(1-fy) + bot*fy) / 256)
			}

			dst.SetRGBA(dx, dy, color.RGBA{
				R: lerp(r00, r10, r01, r11),
				G: lerp(g00, g10, g01, g11),
				B: lerp(b00, b10, b01, b11),
				A: lerp(a00, a10, a01, a11),
			})
		}
	}
	return dst
}

// isNearestNeighborRendering returns true if the image-rendering value
// requests nearest-neighbor (pixelated) interpolation.
func isNearestNeighborRendering(imageRendering string) bool {
	switch imageRendering {
	case "pixelated", "crisp-edges", "-webkit-optimize-contrast":
		return true
	}
	return false
}

// scaleImage scales src to dstW×dstH using interpolation determined by imageRendering.
// "pixelated", "crisp-edges", "-webkit-optimize-contrast" use nearest-neighbor;
// everything else (including "auto" and "") uses bilinear.
func scaleImage(src image.Image, srcW, srcH, dstW, dstH int, imageRendering string) image.Image {
	return scaleImageClamped(src, srcW, srcH, dstW, dstH, imageRendering, image.Rect(0, 0, srcW, srcH))
}

// scaleImageClamped is scaleImage with bilinear taps clamped to clamp
// (source pixel coordinates); nearest-neighbor sampling of a destination
// pixel never leaves the source pixels it maps onto.
func scaleImageClamped(src image.Image, srcW, srcH, dstW, dstH int, imageRendering string, clamp image.Rectangle) image.Image {
	if isNearestNeighborRendering(imageRendering) {
		return scaleImageNearest(src, srcW, srcH, dstW, dstH)
	}
	return scaleImageBilinear(src, srcW, srcH, dstW, dstH, clamp)
}

// clampInt returns v limited to [lo, hi].
func clampInt(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// drawBorders paints the layer's borders in rect, its border box: the
// border image when one is set and loads, else BoxBorderPainter
// (BoxPainterBase::PaintBorder, box_painter_base.cc:1745-1780 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) drawBorders(layer *PaintLayer, rect layout.PhysicalRect) {
	if layer.hasBorderImage() {
		if r.paintNinePieceImage(layer, rect) {
			return
		}
		// Fall through to regular borders if the image failed to load.
	}
	r.PaintBorder(layer, toLayoutRect(rect.Offset.X, rect.Offset.Y, rect.Size.Width, rect.Size.Height))
}

// drawColumnRuleRect paints one pixel-snapped column-rule segment through
// BoxBorderPainter::DrawBoxSide (box_border_painter.cc:2497-2507 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as Blink's gap decoration
// painter does. horizontalRule is true when the multicol's writing mode is
// vertical, so the rule runs along the physical horizontal axis (Blink
// picks the equivalent BoxSide at bfp.cc:1897-1902: kLeft for horizontal
// writing modes, kTop otherwise). Styles css.BorderStyle cannot hold
// (groove, ridge, inset, outset) paint solid.
func (r *Renderer) drawColumnRuleRect(style string, c css.Color, x, y, w, h float64, horizontalRule bool) {
	side := BoxSideLeft
	if horizontalRule {
		side = BoxSideTop
	}
	r.DrawBoxSide(intRect{int(x), int(y), int(x+w) - int(x), int(y+h) - int(y)}, side, c, css.BorderStyle(style))
}

// drawOutline draws the CSS outline around the border-box, offset by outline-offset.
//
// Geometry (CSS UI 4 §4.3): The outline is a band whose INNER edge sits at
// `border-box ± outline-offset`, and whose OUTER edge sits another
// `outline-width` further out.
//
//	Inner-edge  = border-box + outline-offset   (the gap)
//	Outer-edge  = Inner-edge + outline-width    (the visible band)
//
// For positive offsets the outline draws outside the border-box; for negative
// offsets the inner edge moves inward into the border-box (and the band can
// extend over content/background).
//
// CSS UI §4.3 negative-offset clamp: the outside of the outline shape must
// never become smaller than `2 × outline-width` in either dimension. Without
// this clamp, a sufficiently negative offset collapses the outline; the spec
// mandates clamping the outer rectangle to a minimum of 2*outline-width.
// Mirrors Blink's OutlinePainter::ComputeOutlineRect adjustment at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// Painting strategy: rectangular (non-rounded) outlines are filled as a
// single even-odd ring (outer rect minus inner rect) via fillOutlineSides,
// which avoids diagonal seam artifacts from per-side painting.

// outlinePaintRect returns the pixel-snapped rect a single-rect non-auto
// outline is drawn around: the union of the layer's outline rects, which
// drawOutline reaches only when that union is the first rect (several
// rects otherwise go through complexOutline).
func outlinePaintRect(layer *PaintLayer) (x, y, w, h float64) {
	rects := layer.outlineRects()
	u := rects[0]
	for _, r := range rects[1:] {
		u = u.Union(r)
	}
	return pixelSnap(u.Origin.X, u.Origin.Y, u.Size.Width, u.Size.Height)
}

// unionEvenIfEmpty is the smallest rect containing every rect, empty ones
// included (gfx::Rect::UnionEvenIfEmpty, as PaintOutlineRects unites a
// non-auto outline's rects, outline_painter.cc:956-967).
func unionEvenIfEmpty(rects []image.Rectangle) image.Rectangle {
	u := rects[0]
	for _, rc := range rects[1:] {
		u.Min.X, u.Min.Y = min(u.Min.X, rc.Min.X), min(u.Min.Y, rc.Min.Y)
		u.Max.X, u.Max.Y = max(u.Max.X, rc.Max.X), max(u.Max.Y, rc.Max.Y)
	}
	return u
}

// pixelSnappedOutlineRects returns outline rects pixel-snapped (Blink's
// per-rect ToPixelSnappedRect in OutlinePainter::PaintOutline).
func pixelSnappedOutlineRects(rects []geometry.RectF) []image.Rectangle {
	out := make([]image.Rectangle, 0, len(rects))
	for _, r := range rects {
		x, y, w, h := pixelSnap(r.Origin.X, r.Origin.Y, r.Size.Width, r.Size.Height)
		out = append(out, image.Rect(int(x), int(y), int(x+w), int(y+h)))
	}
	return out
}

// Blink's focus ring geometry (core/paint/outline_painter.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a 3px ring at zoom 1
// (FocusRingStrokeWidth, :38-47) drawn as two strokes of twice the inner
// width, so 2px each (:50-57, :921-929); the default corner radius is the
// ring width (DefaultFocusRingCornerRadius, :758-761).
const (
	focusRingStrokeWidth      = 3.0
	focusRingInnerStrokeWidth = focusRingStrokeWidth / 3
	focusRingOuterStrokeWidth = focusRingStrokeWidth / 3 * 2
)

// focusRingOuterColor is the outer ring's color in a light color scheme
// (PaintFocusRing, outline_painter.cc:879-880 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; #101010 in a dark one).
var focusRingOuterColor = css.Color{R: 255, G: 255, B: 255, A: 1}

// drawFocusRing paints outline-style: auto around the layer's outline rects
// as Blink's PaintFocusRing / PaintSingleFocusRing do
// (outline_painter.cc:813-930 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// for each ring, the rects are outset by its offset and united
// (rightAnglePath); an outer white ring one inner-ring width further out is
// stroked first, then the inner ring in outline-color over it, both 2px
// wide and centred on the contour (DrawPlatformFocusRing,
// platform/graphics/platform_focus_ring.cc, same SHA). A rectangular union
// is stroked as a rounded rect; otherwise a uniform corner radius rounds
// the contour's corners with the corner path effect (cornerPathEffect) and
// non-uniform radii are baked in (addCornerRadiiToPath). Not ported: dark
// color schemes (outer #101010, inner white), zoom scaling,
// native-appearance radii, and corner-shape.
func (r *Renderer) drawFocusRing(layer *PaintLayer) {
	// Blink drops empty pixel-snapped rects from a focus ring and paints
	// nothing when none is left (OutlinePainter::PaintOutlineRects,
	// outline_painter.cc:956-967).
	rects := slices.DeleteFunc(pixelSnappedOutlineRects(r.focusRingOutlineRects(layer)), image.Rectangle.Empty)
	if len(rects) == 0 {
		return
	}
	offset := int(focusRingOffset(layer))
	radii := focusRingCornerRadii(layer)
	for _, ring := range []struct {
		outset int
		color  css.Color
	}{
		{offset + int(math.Ceil(focusRingInnerStrokeWidth)), focusRingOuterColor},
		{offset, layer.OutlineColor},
	} {
		contours := rightAnglePath(rects, ring.outset, 0)
		if len(contours) == 0 {
			continue
		}
		switch radius, uniform := uniformRadius(radii); {
		case len(contours) == 1 && len(contours[0]) == 4:
			c := contours[0]
			r.buildRoundedRectPath(float64(c[0].X), float64(c[0].Y), float64(c[2].X-c[0].X), float64(c[2].Y-c[0].Y), radii)
		case uniform:
			for _, c := range contours {
				cornerPathEffect(r.dc, c, radius)
			}
		default:
			for _, c := range contours {
				addCornerRadiiToPath(r.dc, c, radii, radii)
			}
		}
		r.setColor(ring.color)
		r.dc.SetLineWidth(focusRingOuterStrokeWidth)
		r.dc.Stroke()
	}
}

// uniformRadius is FloatRoundedRect::Radii::UniformRadius: the radius when
// all four corners are the same circle.
func uniformRadius(radii css.EllipticalRadii) (float64, bool) {
	c := radii[0]
	if c.Rx != c.Ry {
		return 0, false
	}
	for _, o := range radii[1:] {
		if o != c {
			return 0, false
		}
	}
	return c.Rx, true
}

// focusRingOffset is Blink's FocusRingOffset (outline_painter.cc:59-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): outline-offset, pulled one
// pixel in when every border edge is at least a pixel wide.
func focusRingOffset(layer *PaintLayer) float64 {
	offset := math.Trunc(layer.OutlineOffset)
	if b := layer.Box; b != nil && min(b.Border.Top, b.Border.Right, b.Border.Bottom, b.Border.Left) >= 1 {
		offset--
	}
	return offset
}

// outlineOutsetExtent is Blink's OutlinePainter::OutlineOutsetExtent
// (outline_painter.cc:1050-1061 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// how far an outline reaches outside its outline rects. A focus ring draws
// only part of its width outside its offset; another outline its whole
// width.
func outlineOutsetExtent(layer *PaintLayer) int {
	if layer.OutlineStyle == "auto" {
		return int(focusRingOffset(layer)) + int(math.Ceil(focusRingStrokeWidth/3))*2
	}
	return max(int(layer.OutlineWidth)+int(layer.OutlineOffset), 0)
}

// focusRingCornerRadii is Blink's GetFocusRingCornerRadii for an element
// without native appearance (outline_painter.cc:763-811 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an author border-radius
// outset by outline-offset with every radius at least the ring width, else
// the ring width on every corner.
func focusRingCornerRadii(layer *PaintLayer) css.EllipticalRadii {
	ringRadius := css.EllipticalRadius{Rx: focusRingStrokeWidth, Ry: focusRingStrokeWidth}
	if !hasBorderRadius(layer) {
		return css.EllipticalRadii{ringRadius, ringRadius, ringRadius, ringRadius}
	}
	o := layer.OutlineOffset
	radii := layer.BorderRadius.Outset(o, o, o, o)
	for i := range radii {
		radii[i].Rx = math.Max(radii[i].Rx, ringRadius.Rx)
		radii[i].Ry = math.Max(radii[i].Ry, ringRadius.Ry)
	}
	return radii
}

func (r *Renderer) drawOutline(layer *PaintLayer) {
	if layer.OutlineStyle == "auto" {
		r.drawFocusRing(layer)
		return
	}
	rects := pixelSnappedOutlineRects(layer.outlineRects())
	if len(rects) == 0 {
		// No outline without an outline rect (FragmentPainter::PaintOutline,
		// core/paint/fragment_painter.cc:28-29 @
		// feb46ee808abee961e9321277b70b55697d3f8ad and @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return
	}
	// Several rects whose union is not the first go through
	// ComplexOutlinePainter (OutlinePainter::PaintOutlineRects,
	// outline_painter.cc:1018-1031 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the rest paint around one
	// rect below.
	if unionEvenIfEmpty(rects) != rects[0] {
		r.complexOutline(layer, rects)
		return
	}
	x, y, w, h := outlinePaintRect(layer)

	width := layer.OutlineWidth
	offset := layer.OutlineOffset

	// Inner edge (the gap-edge facing the border-box).
	innerX := x - offset
	innerY := y - offset
	innerW := w + 2*offset
	innerH := h + 2*offset

	// Outer edge: extend outward by outline-width.
	outerX := innerX - width
	outerY := innerY - width
	outerW := innerW + 2*width
	outerH := innerH + 2*width

	// CSS UI §4.3: clamp the outer rectangle so that neither dimension shrinks
	// below 2*outline-width. Apply per-dimension (long boxes with extreme
	// negative offset clamp width and height independently — see outline-014/-015).
	minDim := 2 * width
	if outerW < minDim {
		// Re-center on the original box and grow to minDim.
		outerX = x + w/2 - minDim/2
		outerW = minDim
	}
	if outerH < minDim {
		outerY = y + h/2 - minDim/2
		outerH = minDim
	}

	if outerW <= 0 || outerH <= 0 || width <= 0 {
		return
	}

	r.setColor(layer.OutlineColor)

	style := layer.OutlineStyle
	switch style {
	case "solid":
		if hasBorderRadius(layer) {
			// For rounded corners, draw the outline as a filled ring between
			// the outer rounded rect and an inner rounded rect inset by
			// outline-width. Use even-odd fill so the inner shape punches
			// the outline interior cleanly.
			outerRadii := layer.BorderRadius.Outset(offset+width, offset+width, offset+width, offset+width)
			innerRadii := layer.BorderRadius.Outset(offset, offset, offset, offset)
			r.buildRoundedRectPath(outerX, outerY, outerW, outerH, outerRadii)
			iX := outerX + width
			iY := outerY + width
			iW := outerW - 2*width
			iH := outerH - 2*width
			if iW > 0 && iH > 0 {
				r.buildRoundedRectPath(iX, iY, iW, iH, innerRadii)
			}
			r.dc.SetFillRule(textshape.FillRuleEvenOdd)
			r.dc.Fill()
			r.dc.SetFillRule(textshape.FillRuleWinding)
		} else {
			// Rectangular outline as a single even-odd ring.
			r.fillOutlineSides(outerX, outerY, outerW, outerH, width)
		}
	case "dashed", "dotted", "double":
		// Non-solid single-rect outlines paint as a border through
		// BoxBorderPainter::PaintSingleRectOutline (outline_painter.cc:
		// 1018-1026 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), unless the
		// CSS UI minimum-size clamp moved the rect; then each side's run
		// spans the full outer edge with its centerline half a band inside.
		if outerW > minDim && outerH > minDim {
			ro, wi := layoutunit.FromFloat64Round(offset), layoutunit.FromFloat64Round(width)
			r.paintSingleRectOutline(layer.BorderRadius, toLayoutRect(x, y, w, h), int(wi.Round()),
				geometry.PhysicalBoxStrut{Top: ro, Right: ro, Bottom: ro, Left: ro}, layer.OutlineColor, css.BorderStyle(style))
			return
		}
		if style == "double" {
			outerR, outerB := outerX+outerW, outerY+outerH
			midT, midB := outerY+width/2, outerB-width/2
			midL, midR := outerX+width/2, outerR-width/2
			r.drawDoubleLine(outerX, midT, outerR, midT, width) // top
			r.drawDoubleLine(midR, outerY, midR, outerB, width) // right
			r.drawDoubleLine(outerX, midB, outerR, midB, width) // bottom
			r.drawDoubleLine(midL, outerY, midL, outerB, width) // left
			return
		}
		bs := css.BorderStyleDashed
		if style == "dotted" {
			bs = css.BorderStyleDotted
		}
		l, t, wi := int(outerX), int(outerY), int(width)
		rt, b := int(outerX+outerW), int(outerY+outerH)
		r.drawDashedOrDottedBoxSide(l, t, rt, t+wi, BoxSideTop, layer.OutlineColor, wi, bs)
		r.drawDashedOrDottedBoxSide(rt-wi, t, rt, b, BoxSideRight, layer.OutlineColor, wi, bs)
		r.drawDashedOrDottedBoxSide(l, b-wi, rt, b, BoxSideBottom, layer.OutlineColor, wi, bs)
		r.drawDashedOrDottedBoxSide(l, t, l+wi, b, BoxSideLeft, layer.OutlineColor, wi, bs)
	default:
		// Treat unknown / not-yet-implemented styles (groove/ridge/inset/outset)
		// as solid for visibility — matches Blink's fallback behavior for
		// outline-style values that don't have a distinct platform rendering.
		r.fillOutlineSides(outerX, outerY, outerW, outerH, width)
	}
}

// fillOutlineSides paints a rectangular outline as a single even-odd filled ring,
// with the outer rectangle and inner hole (inset by width on all sides).
// This mirrors the rounded-corner branch and eliminates the diagonal seams
// that resulted from painting 4 separate trapezoid sides.
// Blink analog: OutlinePainter::PaintOutline @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f
func (r *Renderer) fillOutlineSides(outerX, outerY, outerW, outerH, width float64) {
	outerL := outerX
	outerT := outerY
	outerR := outerX + outerW
	outerB := outerY + outerH
	innerL := outerL + width
	innerT := outerT + width
	innerR := outerR - width
	innerB := outerB - width
	if innerL > innerR {
		innerL, innerR = (outerL+outerR)/2, (outerL+outerR)/2
	}
	if innerT > innerB {
		innerT, innerB = (outerT+outerB)/2, (outerT+outerB)/2
	}

	// Build outer rectangle path (CW).
	r.dc.MoveTo(outerL, outerT)
	r.dc.LineTo(outerR, outerT)
	r.dc.LineTo(outerR, outerB)
	r.dc.LineTo(outerL, outerB)
	r.dc.ClosePath()

	// Build inner rectangle path (CCW) for even-odd hole punch.
	if innerR-innerL > 0 && innerB-innerT > 0 {
		r.dc.MoveTo(innerL, innerT)
		r.dc.LineTo(innerL, innerB)
		r.dc.LineTo(innerR, innerB)
		r.dc.LineTo(innerR, innerT)
		r.dc.ClosePath()
	}

	// Fill as a single even-odd ring.
	r.dc.SetFillRule(textshape.FillRuleEvenOdd)
	r.dc.Fill()
	r.dc.SetFillRule(textshape.FillRuleWinding)
}

// drawDoubleLine draws two parallel lines from (x1,y1) to (x2,y2).
// Each line is width/3 thick with a width/3 gap between them.
// Falls back to solid for borders thinner than 3px.
func (r *Renderer) drawDoubleLine(x1, y1, x2, y2, width float64) {
	if width < 3 {
		// Too thin for double — draw as solid line
		r.drawSolidLine(x1, y1, x2, y2, width)
		return
	}
	nx, ny := -(y2 - y1), (x2 - x1)
	length := math.Sqrt(nx*nx + ny*ny)
	if length == 0 {
		return
	}
	nx, ny = nx/length, ny/length

	lineW := width / 3
	offset := width/2 - lineW/2
	// Outer line
	r.drawSolidLine(x1+nx*offset, y1+ny*offset, x2+nx*offset, y2+ny*offset, lineW)
	// Inner line
	r.drawSolidLine(x1-nx*offset, y1-ny*offset, x2-nx*offset, y2-ny*offset, lineW)
}

// drawSolidLine draws a filled rectangle along a line from (x1,y1) to (x2,y2) with the given width.
func (r *Renderer) drawSolidLine(x1, y1, x2, y2, width float64) {
	dx := x2 - x1
	dy := y2 - y1
	length := math.Sqrt(dx*dx + dy*dy)
	if length == 0 {
		return
	}
	nx, ny := -dy/length, dx/length
	hw := width / 2

	r.dc.MoveTo(x1+nx*hw, y1+ny*hw)
	r.dc.LineTo(x2+nx*hw, y2+ny*hw)
	r.dc.LineTo(x2-nx*hw, y2-ny*hw)
	r.dc.LineTo(x1-nx*hw, y1-ny*hw)
	r.dc.ClosePath()
	r.dc.Fill()
}

// premultipliedRGBA converts a straight-alpha css.Color to an alpha-
// premultiplied color.RGBA.
//
// mazarin's DrawContext rasterizer composites fill colours through Go's
// color.RGBA, whose RGBA() contract is alpha-PREMULTIPLIED: it scales the
// stored channels to 16-bit WITHOUT re-applying alpha, and the source-over
// blend (textshape draw_impl.go fillWithPattern) computes src + dst*(1-a)
// directly. Handing it a straight-alpha colour (full R,G,B with A<255)
// therefore omits the src*a term and overflows uint8 when src+dst*(1-a) > 255
// — e.g. a translucent background painted over already-opaque content (the
// inverted backdrop of a backdrop-filter element) wraps to garbage. Storing
// the premultiplied value makes the rasterizer's arithmetic the correct
// Porter-Duff over. Opaque colours (A==255) are unchanged since c*255/255==c.
func premultipliedRGBA(c css.Color) color.RGBA {
	a := uint8(c.A * 255)
	return color.RGBA{
		R: uint8(uint32(c.R) * uint32(a) / 255),
		G: uint8(uint32(c.G) * uint32(a) / 255),
		B: uint8(uint32(c.B) * uint32(a) / 255),
		A: a,
	}
}

// setColor sets the draw context color from a css.Color.
func (r *Renderer) setColor(c css.Color) {
	r.dc.SetColor(premultipliedRGBA(c))
}

// List markers are real laid-out ::marker boxes (marker-foundation Phases
// 3-4): inside markers flow through the inline pipeline, outside markers are
// placed by the UnpositionedListMarker carry/claim protocol. Both paint as
// ordinary box fragments, their text generated at layout by css.CounterStyle.

// drawTextStr draws a text string, applying OpenType features if present on the layer.
// The baseline Y is pixel-snapped; X is passed through fractionally so the
// rasterizer's subpixel pen carry (StartPenX in textshape.DrawText) produces
// consistent glyph positioning regardless of how a line's text is split across
// inline runs.
//
// LOU-367: this baseline round chooses the integer device row the glyph mask
// lands on. It pairs with mazzy's RenderGlyph grid-fit (rasterize.go): the
// rasterizer now bakes the mask with the exact fractional top edge as the y
// origin (DrMinY rounded), so a full-em Ahem glyph lands on whole rows with no
// fractional α≈0.804/0.2 seam (previously the floored outline bounds baked the
// seam into the mask; e.g. multicol-rule-px-001). See
// TestAhemGlyphNoFractionalSeam for the executable guard.
func (r *Renderer) drawTextStr(text string, fontID int32, x, y float64, in fontFeatureInputs) {
	r.drawTextRuns(r.dc, text, fontID, x, math.Round(y), in)
}

// drawTextRuns draws content on dc with its baseline origin at (x, y), each of
// its runs in the run's own font (fontRuns), one after the other. Mirrors
// Font::DrawText handing the fragment's shape result to
// ShapeResultBloberizer::FillGlyphsNG, which adds each glyph with its run's
// font data (platform/fonts/font.cc:91-110, shaping/
// shape_result_bloberizer.cc:520-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Here the rasterizer shapes
// each run's text again in the run's font. drawShapeResult draws the glyphs
// of the fragment's shape result instead, for the text shapeResultToDraw
// gives it.
func (r *Renderer) drawTextRuns(dc textshape.DrawContext, content string, fontID int32, x, y float64, in fontFeatureInputs) {
	draw := func(run string, fontID int32, x float64) {
		run = text.SeparatorsAsSpaces(run)
		if skewX := r.syntheticItalicSkewX(fontID, in.layer); skewX != 0 {
			dc.Push()
			defer dc.Pop()
			slantAboutBaseline(dc, skewX, y)
		}
		if features := r.shapeFeatures(fontID, in); len(features) > 0 {
			dc.DrawTextWithFeatures(run, fontID, x, y, features)
		} else {
			dc.DrawText(run, fontID, x, y)
		}
	}
	runs := r.fontRuns(content, fontID, in)
	if len(runs) == 0 {
		draw(content, fontID, x)
		return
	}
	for i, run := range runs {
		sub := content[run.start:run.end]
		draw(sub, run.fontID, x)
		if i < len(runs)-1 {
			x += r.measureInFont(sub, run.fontID, in)
		}
	}
}

// syntheticItalicSkewX is the skew the font fontID of layer's text is drawn
// with: text.SyntheticItalicSkewX when the face the font was opened from
// does not have the italic the layer's style asks for
// (text.SyntheticItalic), else 0.
func (r *Renderer) syntheticItalicSkewX(fontID int32, layer *PaintLayer) float64 {
	if layer == nil || !text.SyntheticItalicRequested(layer.FontSelection, layer.FontSynthesisStyle) {
		return 0
	}
	key, ok := r.fontKey(fontID)
	if !ok {
		return 0
	}
	return syntheticItalicSkewXOfFace(key.path, layer)
}

// syntheticItalicSkewXOfFace is syntheticItalicSkewX for the face at
// fontPath.
func syntheticItalicSkewXOfFace(fontPath string, layer *PaintLayer) float64 {
	if !text.SyntheticItalic(fontPath, layer.FontSelection, layer.FontSynthesisStyle) {
		return 0
	}
	return text.SyntheticItalicSkewX
}

// slantAboutBaseline skews dc by skewX for glyphs drawn with their baseline
// at y: the glyphs are slanted about the baseline, where the pen runs, so
// each glyph's origin stays where it is (but for slantedPenOffset).
func slantAboutBaseline(dc textshape.DrawContext, skewX, y float64) {
	dc.MultiplyMatrix(1, 0, skewX, 1, -skewX*y+slantedPenOffset(dc), 0)
}

// slantedPenOffset is what the draw matrix of a slanted run moves the pen
// by, in the run's own space, so that its glyphs snap to the pixel columns
// of the same run upright. The slant is the font's in Blink, not a
// transform of the text, and leaves the pen alone; here it is in the draw
// matrix, and mazarin places each glyph of a text under a matrix that is
// not axis-aligned at the nearest pixel (DrawContextImpl.
// drawTextTransformed in ~/mazzy/mazarin/textshape). Upright, dc's own
// matrix decides:
//
//   - a translation: the pen is floored, after rounding where the text
//     starts within its pixel to a 64th (drawTextUntransformed). Half a
//     pixel back, less half a 64th, turns the nearest pixel into that.
//   - a scale along the axes, a mirror included: the pen is floored
//     (drawTextTransformed), and half a device pixel back does it.
//   - anything else: the nearest pixel, as slanted.
//
// A text mazarin fills as paths (above a device size of 256) is not
// snapped at all, slanted or upright; it gets the offset all the same.
func slantedPenOffset(dc textshape.DrawContext) float64 {
	m, affine := drawContextAffine(dc)
	xx := m.Rc(0, 0)
	if !affine || math.Abs(m.Rc(0, 1)) > matrixTolerance || math.Abs(m.Rc(1, 0)) > matrixTolerance || math.Abs(xx) <= matrixTolerance {
		return 0
	}
	if math.Abs(xx-1) <= matrixTolerance && math.Abs(m.Rc(1, 1)-1) <= matrixTolerance {
		return -0.5 + 1.0/128
	}
	return -0.5 / xx
}

// syntheticItalicOverhang is how far, in whole pixels, a glyph of layer's
// text may lean past the start and past the end of its run when a font of
// the text is drawn slanted (syntheticItalicSkewX): the skew of a font's
// descent and of its ascent. A buffer the text is drawn into is this much
// longer at each end. Both are 0 when the style asks for no synthetic
// italic.
func syntheticItalicOverhang(layer *PaintLayer, ascent, descent float64) (start, end int) {
	if layer == nil || !text.SyntheticItalicRequested(layer.FontSelection, layer.FontSynthesisStyle) {
		return 0, 0
	}
	return int(math.Ceil(-text.SyntheticItalicSkewX * descent)), int(math.Ceil(-text.SyntheticItalicSkewX * ascent))
}

// fontKey returns the path and size fontID was opened with (openFont).
func (r *Renderer) fontKey(fontID int32) (fontCacheKey, bool) {
	r.fontCacheMu.Lock()
	defer r.fontCacheMu.Unlock()
	key, ok := r.fontKeys[fontID]
	return key, ok
}

// measureTextStr measures a text string, applying OpenType features if
// present: the sum of its runs' advances, each in the run's own font
// (fontRuns).
func (r *Renderer) measureTextStr(text string, fontID int32, in fontFeatureInputs) float64 {
	runs := r.fontRuns(text, fontID, in)
	if len(runs) == 0 {
		return r.measureInFont(text, fontID, in)
	}
	var w float64
	for _, run := range runs {
		w += r.measureInFont(text[run.start:run.end], run.fontID, in)
	}
	return w
}

// measureInFont measures run in the one font fontID, as drawTextRuns draws
// it.
func (r *Renderer) measureInFont(run string, fontID int32, in fontFeatureInputs) float64 {
	run = text.SeparatorsAsSpaces(run)
	if features := r.shapeFeatures(fontID, in); len(features) > 0 {
		return r.dc.MeasureTextWithFeatures(run, fontID, features)
	}
	return r.dc.MeasureText(run, fontID)
}

// shapeResultCovers reports whether result is the shape result of a text of
// n bytes. A box that paints a part of a fragment (highlightPainter.rangeLayer) has
// the part as its text and the whole fragment's result.
func shapeResultCovers(result *text.ShapeResult, n int) bool {
	runs := result.Runs
	return len(runs) > 0 && runs[0].StartIndex == 0 && runs[len(runs)-1].EndIndex() == n
}

// shapeResultToDraw returns the view of the shape result layout made of
// layer's text fragment when drawTextSegment draws the fragment's text from
// the glyphs of that result (drawShapeResult), and nil when it draws the
// text as a string that the rasterizer shapes again (drawTextStrWithSpacing
// and its neighbours). Blink draws every text from its fragment's result
// (TextFragmentPaintInfo::shape_result, platform/fonts/
// text_fragment_paint_info.h:32-34 @
// feb46ee808abee961e9321277b70b55697d3f8ad); each condition below goes away
// with the work named beside it, of S3 (LOU-1292) where no other is named.
func (r *Renderer) shapeResultToDraw(layer *PaintLayer) *text.ShapeResultView {
	box := layer.Box
	result := box.TextShapeResult
	switch {
	case result == nil || !shapeResultCovers(result, len(box.Text)):
		// No result of this text: a part of a fragment, cut at the edges
		// of a highlight or a selection (rangeBox), or a box that is not
		// a fragment's. PR 4 paints a part as a range of the fragment's
		// view.
		return nil
	case layer.hasSegmentInlineSize:
		// A highlighted or selected part that is the whole fragment: the
		// other parts of its line are strings. PR 4.
		return nil
	case layer.HasFirstLineTextTransform:
		// The text drawn is transformed at paint, so it is not the text
		// of the result. LOU-1403 transforms it in layout.
		return nil
	case layer.IsSidewaysRL || layer.IsSidewaysLR || layer.IsVerticalText:
		// Layout shapes upright text as horizontal text, and sideways
		// text is drawn into a bitmap that is turned. PR 3.
		return nil
	case box.BidiLevel%2 != 0 || result.Direction() != geometry.DirectionLTR:
		// A right-to-left fragment has its text reversed and a result
		// without glyphs (layout's visualShapeResult). PR 2.
		return nil
	case layer.LetterSpacing != 0 || layer.WordSpacing != 0:
		// The result's advances have no spacing: paint adds it, a
		// character at a time. S4 puts it into the result.
		return nil
	case len(layer.TextShadows) > 0:
		// A shadow is drawn as a string; the text over it has to be
		// shaped as its shadow is. PR 4.
		return nil
	case strings.Contains(box.Text, "\t"):
		// The result has a glyph and no tab stop for a tab
		// (drawTextWithTabs). T6 shapes tabs.
		return nil
	case r.synthesizesSmallCaps(layer):
		// The lowercase letters are drawn as capitals of a smaller font
		// (drawTextSmallCaps), which the result does not hold. S9.
		return nil
	case len(layer.FontVariantAlternates) > 0:
		// Layout shaped the text without the features of
		// font-variant-alternates, which paint adds (shapeFeatures). The
		// feature half of PR 1 gives them to layout.
		return nil
	case box.Style != nil && box.Style.GetFontLanguageOverride() != "":
		// Neither path applies font-language-override: layout shaped the
		// text in the content language, and a string is shaped in no
		// language, which keeps what was drawn before where the content
		// language's forms are not the override's. LOU-1314 (PR 5)
		// shapes with the override.
		return nil
	}
	for i := range result.Runs {
		run := &result.Runs[i]
		if run.RTL || len(run.Glyphs) == 0 {
			// A run of the other direction in a left-to-right fragment,
			// or a run without glyphs. PR 2.
			return nil
		}
		if len(r.fonts.Registry.FontFeatureSettingsForPath(run.FontPath)) > 0 {
			// Layout shaped the run without the features of its face's
			// font-feature-settings descriptor, which paint adds
			// (shapeFeatures). The feature half of PR 1.
			return nil
		}
		if r.openFont(run.FontPath, layer.FontSize) < 0 {
			// The rasterizer has no face for the run's glyphs, which no
			// other face can draw; the string is drawn in the text's
			// first font instead (fontRuns). No Blink analog: a run's
			// SimpleFontData is the font Skia draws with. This stays
			// while paint opens a run's face by its path; PR 4, which
			// ends the string path, decides what is drawn then.
			return nil
		}
	}
	return result.View()
}

// fontRun is a stretch of a painted text set in one font: the bytes
// [start, end) of the text, drawn with fontID.
type fontRun struct {
	start, end int
	fontID     int32
}

// fontOfLayer is the Font layer's text is shaped with, its style's: the one
// layout shaped the fragment with (layout's resolveFont reads the same
// properties).
func (r *Renderer) fontOfLayer(layer *PaintLayer) *text.Font {
	if layer.font == nil {
		fonts := r.fonts.WithLocale(layer.FontLocale)
		if layer.Box != nil && layer.Box.Style != nil {
			fonts = fonts.WithFontSizeAdjust(layer.Box.Style.GetFontSizeAdjust(), layer.Box.Style.GetFontSize(), layer.Box.Style.UsedFontSize, layer.Box.Style.ComputeFontOrientation())
		}
		layer.font = fonts.NewFont(
			layer.FontFamily, layer.FontSelection, layer.FontMono, layer.FontAhem, layer.FontSynthesisWeight, layer.FontSynthesisStyle)
	}
	return layer.font
}

// fontRuns returns the runs of a text of in's layer drawn with fontID as
// its primary font: one run for each font a stretch of the text is set in,
// at fontID's size. It returns nil for a text that is all in fontID, and
// for one without a layer.
//
// The runs are in the text's order, which is the order they are drawn in:
// a right-to-left fragment's text is already reordered (Box.Text), and
// mazarin draws a string from its first character on.
//
// The runs are those of the text fragment's shape result when text is the
// fragment's (TextFragmentPaintInfo::shape_result, platform/fonts/
// text_fragment_paint_info.h:17-39 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A part of the fragment's text,
// a transformed text and a mark are shaped here with the layer's Font,
// where Blink takes a ShapeResultView of the part; the layer keeps each
// result, by its text alone: only the fonts of its runs are read, which
// the features a text is shaped with do not change.
func (r *Renderer) fontRuns(str string, fontID int32, in fontFeatureInputs) []fontRun {
	layer := in.layer
	if layer == nil || str == "" {
		return nil
	}
	key, ok := r.fontKey(fontID)
	if !ok {
		return nil
	}
	var result *text.ShapeResult
	if box := layer.Box; box != nil && box.TextShapeResult != nil {
		fragment := box.TextShapeResult
		switch {
		case len(fragment.Runs) == 1 && fragment.Runs[0].FontPath == key.path && strings.Contains(box.Text, str):
			// A part of a fragment set in the one font is set in it too.
			return nil
		case box.Text == str && shapeResultCovers(fragment, len(str)):
			result = fragment
		}
	}
	if result == nil {
		if result, ok = layer.shapeResults[str]; !ok {
			result = r.fontOfLayer(layer).Shape(str, nil, layer.FontSize, in.features)
			if layer.shapeResults == nil {
				layer.shapeResults = make(map[string]*text.ShapeResult)
			}
			layer.shapeResults[str] = result
		}
	}
	if len(result.Runs) == 0 || (len(result.Runs) == 1 && result.Runs[0].FontPath == key.path) {
		return nil
	}
	runs := make([]fontRun, 0, len(result.Runs))
	for _, run := range result.Runs {
		id := fontID
		if run.FontPath != key.path {
			if id = r.openFont(run.FontPath, float64(key.size)); id < 0 {
				id = fontID
			}
		}
		runs = append(runs, fontRun{start: run.StartIndex, end: run.EndIndex(), fontID: id})
	}
	return runs
}

// synthesizesSmallCaps reports whether layer's text is drawn with
// synthesized small caps (drawTextSmallCaps).
//
// CSS font-variant-caps: small-caps / all-small-caps. When the active
// face carries native `smcp`/`c2sc` glyphs (emitted as feature tags in
// paint_layer.go), HarfBuzz substitutes them during shaping and the
// regular drawText path renders correctly. We only need the synthesized
// scale-lowercase-to-uppercase fallback (drawTextSmallCaps) when:
//
//	(a) the synthesis is permitted (font-synthesis-small-caps != none), AND
//	(b) the active face has no native small-caps support.
//
// Heuristic for (b): a face that resolved through the @font-face
// FontRegistry is treated as "may have native smcp" (defer to feature
// emission); a face from the UA built-in defaults is treated as "no
// native smcp" (synthesize). This handles the WPT
// font-synthesis-small-caps-not-applied fixture (Exo-DemiBold via
// @font-face) without needing a per-fontID GSUB probe. CSS Fonts 4 §6.6
// mirrors Blink's gate at
// platform/fonts/opentype/open_type_caps_support.cc::SyntheticSmallCapsAllowed
// (SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f), which checks only the
// synthesis flag — Blink's NeedsSyntheticFont() then consults a real
// per-font GSUB lookup. The louis14 heuristic is a conservative stand-in
// that avoids double-application of native + synthesized small-caps.
func (r *Renderer) synthesizesSmallCaps(layer *PaintLayer) bool {
	wantsCaps := layer.FontVariantCaps == "small-caps" || layer.FontVariantCaps == "all-small-caps"
	return wantsCaps && layer.FontSynthesisSmallCaps && !r.familyDeclaredViaFontFace(layer.FontFamily)
}

// familyDeclaredViaFontFace reports whether any family name in the CSS
// `font-family` list was declared via @font-face — i.e. resolves through
// the FontRegistry rather than a UA built-in or system fallback. Used as
// the louis14 heuristic for "the active face may carry native OpenType
// features" (small-caps GSUB lookups) when deciding whether to also run
// the synthesized small-caps fallback.
func (r *Renderer) familyDeclaredViaFontFace(family string) bool {
	if r.fonts.Registry == nil {
		return false
	}
	for _, fam := range text.ParseFontFamilyList(family) {
		if r.fonts.Registry.IsDeclared(fam) {
			return true
		}
	}
	return false
}

// shouldFlipUnderlineAndOverline reports whether a central-baseline
// (upright or mixed vertical) run's underline resolves to the over side,
// which swaps its underline and overline: Blink's ResolveUnderlinePosition
// central branch (core/paint/text_decoration_info.cc:23-53 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and flip_underline_and_overline_
// (:224-235). Japanese (Katakana/Hiragana) or Korean script resolves over
// unless text-underline-position has left; any other script only when it has
// right. left and right name the same sides in vertical-rl and vertical-lr:
// Blink rotates both clockwise, so line-over is physical right in both.
func shouldFlipUnderlineAndOverline(layer *PaintLayer) bool {
	if !layer.IsUprightVertical {
		return false
	}
	pos := layer.TextUnderlinePosition
	if layer.TextScriptIsKanaOrHangul {
		return !strings.Contains(pos, "left")
	}
	return strings.Contains(pos, "right")
}

// isKanaOrHangulLocale reports whether the script of the content language is
// USCRIPT_KATAKANA_OR_HIRAGANA or USCRIPT_HANGUL (FontDescription::GetScript),
// the scripts ResolveUnderlinePosition flips for
// (core/paint/text_decoration_info.cc:41-47 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Han (zh) and Mongolian (mn)
// don't flip: Chrome keeps a lang=zh underline on the under side.
func isKanaOrHangulLocale(locale string) bool {
	switch text.LocaleToScriptCodeForFontSelection(locale) {
	case text.ScriptKatakanaOrHiragana, text.ScriptHangul:
		return true
	}
	return false
}

// sidewaysUnderlineGoesRight reports whether the underline for a rotated
// (IsSidewaysRL or IsSidewaysLR) text run should paint on the physical RIGHT
// side of the line column. Per CSS Text Decor 4 §3.3:
//
//   - Default (auto): follows the rotated alphabetic baseline's under
//     direction. CW rotation (vertical-rl/-lr mixed, sideways-rl) puts the
//     under-side on physical LEFT (rotated baseline runs vertically with
//     "below baseline" mapped to physical -X). CCW rotation (sideways-lr)
//     puts it on physical RIGHT.
//
//   - `text-underline-position: right` / `left`: per CSS Text Decor 3 §3.5
//     these keywords apply ONLY in upright/mixed vertical writing modes
//     (central-baseline). In sideways modes the line is laid out horizontally
//     and the entire line column is then rotated by the canvas, so left/right
//     are spec'd to have no effect — the underline stays on the rotated-
//     baseline's natural under-side. Mirrors Blink's gating on
//     GetFontBaseline() == kCentralBaseline in ResolveUnderlinePosition() at
//     third_party/blink/renderer/core/paint/text_decoration_info.cc:13-39
//     @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// louis14 doesn't yet type the property; the raw string lives on
// PaintLayer.TextUnderlinePosition and we do substring-contains checks here.
// Only true sideways runs (sideways-rl / sideways-lr /
// vertical-*+text-orientation:sideways) reach it: central-baseline vertical
// runs, which louis14 also marks IsSidewaysRL (engine.go:374), decorate
// line-relative (drawLineRelativeTextDecoration).
func sidewaysUnderlineGoesRight(layer *PaintLayer) bool {
	pos := layer.TextUnderlinePosition
	// `under` keyword: follows block-end direction.
	//   vertical-rl / sideways-rl: block-end = LEFT (block progresses to left).
	//   vertical-lr / sideways-lr: block-end = RIGHT.
	if strings.Contains(pos, "under") {
		return layer.IsWritingModeVerticalLR || layer.IsSidewaysLR
	}
	// auto / from-font / empty (and left|right, ignored here): follow
	// rotation direction. CCW (IsSidewaysLR) → RIGHT; CW → LEFT.
	return layer.IsSidewaysLR
}

// textShadowMode is TextPainter::ShadowMode (core/paint/text_painter.h:91 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): what one drawTextSegment call
// paints of a text run.
type textShadowMode int

const (
	bothShadowsAndTextProper textShadowMode = iota
	shadowsOnly
	textProperOnly
)

// drawText paints a text fragment as TextFragmentPainter::Paint does
// (core/paint/text_fragment_painter.cc:736-806 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). With no highlight over it
// (kNoHighlights) it is one drawTextSegment. With only a selection and no
// decorations (kFastSelection) it is drawFastSelection. Otherwise
// (kOverlay; see selection_paint.go's computeSelectionSegments for the
// parts) the originating shadow is painted for the whole fragment
// (HighlightPainter::PaintOriginatingShadow), then the highlight overlays
// (HighlightPainter::PaintHighlightOverlays, core/paint/
// highlight_painter.cc:863-1012 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :847-996 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): each layer's
// backgrounds and then its own shadows, bottom layer first, and last each
// part's decorations and text proper, clipped to the part.
func (r *Renderer) drawText(layer *PaintLayer) {
	box := layer.Box
	if box == nil {
		return
	}

	segs, selectionOnly := r.computeSelectionSegments(box)
	if len(segs) == 1 && !segs[0].highlighted() {
		r.drawTextSegment(layer, bothShadowsAndTextProper, r.computeSpaceSkipWidths(layer))
		return
	}

	fontID := r.fontIDForLayer(layer)
	if fontID < 0 {
		// Mirrors drawTextSegment's own openFont-failure guard (further
		// below in this file) — without it, the measurement calls below
		// run with an invalid font ID before that guard would ever fire.
		return
	}
	// Where each part lies along the line.
	p := r.newHighlightPainter(layer, fontID, segs)

	// The originating shadows, below everything else in both cases
	// (PaintOriginatingShadow; the first step of
	// PaintSuppressingTextProperWhereSelected).
	if len(layer.TextShadows) > 0 {
		r.drawTextSegment(layer, shadowsOnly, spaceSkipWidths{})
	}

	if selected := fastSelectionSegment(layer, segs, selectionOnly); selected >= 0 {
		r.drawFastSelection(p, segs, selected)
		return
	}
	layerCount := 0
	for _, seg := range segs {
		for _, pl := range seg.layers {
			layerCount = max(layerCount, pl.index+1)
		}
	}
	for index := range layerCount {
		// Parts merge where the layer paints them alike, so a
		// half-transparent background has no seam and a shadow run is not
		// cut (MergedHighlightPart; see forEachMergedHighlightPart).
		forEachMergedHighlightPart(segs, index,
			func(a, b *highlightPartLayer) bool {
				return a.background != nil && b.background != nil && *a.background == *b.background
			},
			func(first, last int, pl *highlightPartLayer) {
				if pl.background == nil || pl.background.A == 0 {
					return
				}
				// Only the ::selection rect reaches a selected soft line
				// break (ComputeBackgroundRectForSelection; see
				// backgroundRect).
				widen := pl.id.kind == "selection" && segs[last].selectsSoftLineBreak
				x, y, w, h := p.backgroundRect(segs[first].start, segs[last].end, widen)
				r.fillHighlightBackground(*pl.background, x, y, w, h)
			})
		forEachMergedHighlightPart(segs, index,
			func(a, b *highlightPartLayer) bool { return slices.Equal(a.textShadows, b.textShadows) },
			func(first, last int, pl *highlightPartLayer) {
				if len(pl.textShadows) == 0 {
					return
				}
				run := p.rangeLayer(p.partEdges(segs[first].start, segs[last].end))
				run.TextShadows = pl.textShadows
				p.drawRange(run, shadowsOnly, spaceSkipWidths{})
			})
	}

	skip := r.computeSpaceSkipWidths(layer)
	for _, seg := range segs {
		// The part's stretch of the fragment's inline size, the one at the
		// line-right edge reaching the fragment's end: what paints across
		// the inline size (decorations) paints each stretch once. The box
		// keeps its size, so the glyph buffers it sizes still hold the
		// glyphs' tails.
		lineLeft, lineRight := p.partEdges(seg.start, seg.end)
		segLayer := p.rangeLayer(lineLeft, lineRight)
		if seg.highlighted() {
			originatingColor := segLayer.CurrentColor
			segLayer.setHighlightColor(seg.foreground)
			segLayer.TextDecorationColor = segLayer.TextColor
			segLayer.AppliedTextDecorations = highlightPartDecorations(
				segLayer.AppliedTextDecorations, seg.decorations, originatingColor, segLayer.TextColor, box.Style)
		}
		// Clip this part's glyph/decoration paint to its own ADVANCE-axis
		// span (LOU-348) — see segmentClipRect's doc comment for the full
		// Blink-mirroring rationale.
		clipMinX, clipMinY, clipMaxX, clipMaxY := p.segmentClipRect(lineLeft, lineRight)
		r.dc.Push()
		r.dc.DrawRectangle(clipMinX, clipMinY, clipMaxX-clipMinX, clipMaxY-clipMinY)
		r.dc.Clip()
		p.drawRange(segLayer, textProperOnly,
			skip.ofPart(lineLeft.x, lineRight.x, layer.decorationInlineSize()))
		r.dc.Pop()
	}
}

// fastSelectionSegment returns the index of the selected segment when the
// fragment is painted by the fast selection path, or -1: only the selection
// is over the fragment's text (selectionOnly, from
// computeSelectionSegments), and neither the originating style nor
// ::selection has applied text decorations (HighlightPainter::
// ComputePaintCase's kFastSelection, core/paint/highlight_painter.cc:
// 660-706 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 has no
// spelling or grammar markers.
func fastSelectionSegment(layer *PaintLayer, segs []selectionSegment, selectionOnly bool) int {
	if !selectionOnly || layer.hasTextDecoration() {
		return -1
	}
	selected := slices.IndexFunc(segs, selectionSegment.highlighted)
	if selected < 0 || len(segs[selected].decorations) > 0 {
		return -1
	}
	return selected
}

// drawFastSelection paints a text fragment whose only highlight is the
// selection over segs[selected], after its originating shadows, as
// TextFragmentPainter::Paint does for kFastSelection
// (core/paint/text_fragment_painter.cc:775-814 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :764-803 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the line numbers below are at
// the first SHA, then the second):
//
//  1. the unselected text, whole (SelectionPaintState::
//     PaintSuppressingTextProperWhereSelected, core/paint/
//     highlight_painter.cc:388-416, :373-401);
//  2. the selection background over it (PaintSelectionBackground,
//     :357-370, :342-355), so a glyph of the unselected text reaching into
//     the selection shows through a translucent background, and a cluster
//     the selection starts inside of, which is unselected text, is under
//     it;
//  3. the selected text (TextPainter::PaintSelectedText, core/paint/
//     text_painter.cc:432-507, :433-508): in the selection's style when it is the
//     whole fragment or the selection rect holds all the fragment's ink;
//     otherwise the selection's shadows clipped to the rect grown by them,
//     then the text in the originating style outside the rect and in the
//     selection's style inside it.
//
// The fragment's ink is textInkOverflowRect, which has no glyph bounds.
func (r *Renderer) drawFastSelection(p *highlightPainter, segs []selectionSegment, selected int) {
	layer, seg := p.layer, &segs[selected]
	// Slices of the fragment's text, each holding the clusters that start
	// in it.
	if selected > 0 {
		p.drawRange(p.rangeLayer(p.partEdges(0, seg.start)), textProperOnly, spaceSkipWidths{})
	}
	if selected < len(segs)-1 {
		p.drawRange(p.rangeLayer(p.partEdges(seg.end, len(p.text))), textProperOnly, spaceSkipWidths{})
	}

	x, y, w, h := p.backgroundRect(seg.start, seg.end, seg.selectsSoftLineBreak)
	// The selection is the fragment's only highlight layer.
	selection := &seg.layers[0]
	if selection.background != nil && selection.background.A != 0 {
		r.fillHighlightBackground(*selection.background, x, y, w, h)
	}

	// styled is a range painted in the selection's style.
	styled := func(originating PaintLayer) PaintLayer {
		originating.setHighlightColor(seg.foreground)
		originating.TextShadows = selection.textShadows
		return originating
	}

	holdsInk := geometry.PhysicalRectEnclosingRect(geometry.NewRectF(pixelSnap(x, y, w, h)).Outset(1)).Contains(r.textInkOverflowRect(layer))
	if holdsInk || len(segs) == 1 {
		p.drawRange(styled(p.rangeLayer(p.partEdges(seg.start, seg.end))), bothShadowsAndTextProper, spaceSkipWidths{})
		return
	}
	// Every cluster the selection reaches into, the rect being what cuts
	// it (ShapeResult::ExpandRangeToIncludePartialGlyphs): the range the
	// rect covers.
	originating := p.rangeLayer(p.lineLeftAndRightForOffsets(seg.start, seg.end))
	selectedText := styled(originating)
	if len(selectedText.TextShadows) > 0 {
		// ShadowList::AdjustRectForShadow.
		top, right, bottom, left := textShadowOutsets(selectedText.TextShadows)
		r.dc.Push()
		r.clip(x-left, y-top, w+left+right, h+top+bottom)
		p.drawRange(selectedText, shadowsOnly, spaceSkipWidths{})
		r.dc.Pop()
	}
	r.dc.Push()
	r.clipOut(x, y, w, h)
	p.drawRange(originating, textProperOnly, spaceSkipWidths{})
	r.dc.Pop()
	r.dc.Push()
	r.clip(x, y, w, h)
	p.drawRange(selectedText, textProperOnly, spaceSkipWidths{})
	r.dc.Pop()
}

// rangeBox is the fragment's box cut down to the text between two of its
// edges, lineLeft before lineRight along the line, and moved along the line
// to where the range starts: down the page in vertical-rl, vertical-lr and
// sideways-rl and up it in sideways-lr, whose line-left is the bottom
// (FragmentItem::LocalRect's kSidewaysLr case, below). no Blink analog:
// Blink paints a part as a range of the fragment's one shape result, at the
// fragment's own origin.
func (p *highlightPainter) rangeBox(lineLeft, lineRight highlightEdgeInfo) *layout.Box {
	// The part's box keeps the whole fragment's TextShapeResult: fontRuns
	// reads it only for the fragment's whole text (shapeResultCovers).
	rangeBox := *p.layer.Box
	rangeBox.Text = rangeBox.Text[lineLeft.visual:lineRight.visual]
	switch {
	case !p.layer.IsVerticalText:
		rangeBox.X += lineLeft.x
	case p.layer.IsSidewaysLR:
		rangeBox.Y -= lineLeft.x
	default:
		rangeBox.Y += lineLeft.x
	}
	return &rangeBox
}

// rangeLayer is the fragment's layer cut down to the text between two of
// its edges: its rangeBox, the range's stretch of the fragment's inline
// size, and the decorating boxes where the fragment put them.
func (p *highlightPainter) rangeLayer(lineLeft, lineRight highlightEdgeInfo) PaintLayer {
	rangeLayer := *p.layer
	rangeLayer.Box = p.rangeBox(lineLeft, lineRight)
	rangeLayer.segmentInlineSize, rangeLayer.hasSegmentInlineSize = lineRight.x-lineLeft.x, true
	rangeLayer.AppliedTextDecorations = rebaseDecoratingBoxes(p.layer.AppliedTextDecorations, lineLeft.x,
		!p.atLineLeft(lineLeft), !p.atLineRight(lineRight))
	return rangeLayer
}

// drawRange paints a rangeLayer. A range with no text paints nothing: a
// part that lies inside one cluster, which the part holding the cluster's
// start paints.
func (p *highlightPainter) drawRange(rangeLayer PaintLayer, mode textShadowMode, skip spaceSkipWidths) {
	if rangeLayer.Box.Text != "" {
		p.r.drawTextSegment(&rangeLayer, mode, skip)
	}
}

// backgroundRect is the rect of a highlight's background over the
// fragment's text from startOffset to endOffset, widened for a selected soft
// line break when selectsSoftLineBreak, not pixel-snapped
// (HighlightPainter::ComputeBackgroundRect and
// ComputeBackgroundRectForSelection, core/paint/highlight_painter.cc:850-861
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :829-845 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, both FragmentItem::LocalRect of
// the offsets).
//
// It starts at the range's line-left edge (newHighlightPainter) and is as
// long as the range's own visual width, not the distance to its line-right
// edge: the spacing between its characters is covered and the spacing after
// the last one is not (measureSegmentVisualWidth,
// measureSegmentVisualWidthWithTabs; selection-intercharacter-011/-012).
func (p *highlightPainter) backgroundRect(startOffset, endOffset int, selectsSoftLineBreak bool) (x, y, w, h float64) {
	r, layer, box := p.r, p.layer, p.layer.Box
	lineLeft, lineRight := p.lineLeftAndRightForOffsets(startOffset, endOffset)
	covered := box.Text[lineLeft.visual:lineRight.visual]
	var inlineSize float64
	if strings.Contains(covered, "\t") {
		// A tab's stop is counted from where the range starts.
		inlineSize = r.measureSegmentVisualWidthWithTabs(p.rangeBox(lineLeft, lineRight), p.fontID, layer)
	} else {
		inlineSize = r.measureSegmentVisualWidth(covered, p.fontID, layer)
	}
	inlineStart := lineLeft.x
	if selectsSoftLineBreak {
		inlineStart, inlineSize = p.widenForSoftLineBreak(inlineStart, inlineSize)
	}
	return localRect(layer, inlineStart, inlineSize, p.crossOrigin, p.crossExtent)
}

// localRect is the physical rect of the stretch of layer's fragment that
// starts lineLeft from its line-left edge and is inlineSize long, as
// FragmentItem::LocalRect makes it of the positions
// LineLeftAndRightForOffsets returns (core/layout/inline/
// fragment_item.cc:1238-1272 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :1201-1235 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and
// ComputeBackgroundRect moves it to the fragment's place: along X for
// horizontal text; down Y from the fragment's top in vertical-rl,
// vertical-lr and sideways-rl; and up Y from the fragment's bottom in
// sideways-lr ("height - end_position"). Across the line it is crossOrigin
// and crossExtent, the caller's, where Blink's is the fragment's own extent.
// box.Height, not box.Width, is the fragment's inline size under any vertical
// writing mode (pkg/layout/writing_mode_converter.go's ToPhysicalSize).
func localRect(layer *PaintLayer, lineLeft, inlineSize, crossOrigin, crossExtent float64) (x, y, w, h float64) {
	box := layer.Box
	switch {
	case !layer.IsVerticalText:
		return box.X + lineLeft, crossOrigin, inlineSize, crossExtent
	case layer.IsSidewaysLR:
		return crossOrigin, box.Y + box.Height - (lineLeft + inlineSize), crossExtent, inlineSize
	default:
		return crossOrigin, box.Y + lineLeft, crossExtent, inlineSize
	}
}

// forEachMergedHighlightPart calls paint for each maximal run of adjacent
// segments first..last over which the highlight layer at index is active
// and same holds between neighbours, with the layer's entry in the run's
// first segment (MergedHighlightPart::Merge and Take, core/paint/
// highlight_painter.cc:238-277 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :234-272 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func forEachMergedHighlightPart(segs []selectionSegment, index int, same func(a, b *highlightPartLayer) bool, paint func(first, last int, pl *highlightPartLayer)) {
	var merged *highlightPartLayer
	first := 0
	for i := range segs {
		var next *highlightPartLayer
		for k := range segs[i].layers {
			if segs[i].layers[k].index == index {
				next = &segs[i].layers[k]
				break
			}
		}
		if merged != nil && (next == nil || !same(merged, next)) {
			paint(first, i-1, merged)
			merged = nil
		}
		if merged == nil && next != nil {
			merged, first = next, i
		}
	}
	if merged != nil {
		paint(first, len(segs)-1, merged)
	}
}

// rebaseDecoratingBoxes returns tds with each decorating box's offset
// measured from a fragment start advance further along, as a selection
// segment's box starts: the boxes stay where the fragment put them. A range
// cut from inside the fragment on its left (cutLeft) or right (cutRight) is
// joined there to the part beside it, so both parts snap the cut to the same
// pixel edge (clampDecorationBounds).
func rebaseDecoratingBoxes(tds []css.AppliedTextDecoration, advance float64, cutLeft, cutRight bool) []css.AppliedTextDecoration {
	if (advance == 0 && !cutLeft && !cutRight) || !slices.ContainsFunc(tds, func(td css.AppliedTextDecoration) bool { return td.HasDecoratingBox }) {
		return tds
	}
	rebased := slices.Clone(tds)
	for i := range rebased {
		if rebased[i].HasDecoratingBox {
			rebased[i].DecoratingBoxOffsetX -= advance
			rebased[i].JoinedAtLeft = rebased[i].JoinedAtLeft || cutLeft
			rebased[i].JoinedAtRight = rebased[i].JoinedAtRight || cutRight
		}
	}
	return rebased
}

// fillHighlightBackground fills a highlight's background over the rect
// (x, y, w, h), pixel-snapped (HighlightPainter::PaintHighlightBackground,
// core/paint/highlight_painter.cc:998-1020 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is snapped like
// drawBackground's element-background rect, so it lands on the same pixel
// grid as an equivalent real background-color box: without this, sub-pixel
// rounding differences between this rect and the WPT reference's actual
// `background-color` <div> box left a 1px red fringe on two edges
// (active-selection-012).
func (r *Renderer) fillHighlightBackground(c css.Color, x, y, w, h float64) {
	r.setColor(c)
	r.dc.DrawRectangle(pixelSnap(x, y, w, h))
	r.dc.Fill()
}

// widenForSoftLineBreak widens a selected segment's background extent
// along the advance axis by the font's space width at its inline end, so a
// selection running past a soft line break visibly reaches it
// (ExpandedSelectionRectForSoftLineBreakIfNeeded,
// core/layout/inline/inline_cursor.cc:38-54 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which grows the logical inline
// size before the rect is snapped; SpaceWidth is the space glyph's advance,
// without letter- or word-spacing). origin and extent are along the line,
// from the fragment's line-left edge; the inline end is the line-right end
// of LTR text and the line-left one of RTL text.
func (p *highlightPainter) widenForSoftLineBreak(origin, extent float64) (float64, float64) {
	space := p.r.dc.MeasureText(" ", p.fontID)
	if p.rtl {
		origin -= space
	}
	return origin, extent + space
}

// segmentClipRect computes the integer-pixel clip bounds (minX, minY, maxX,
// maxY) for one drawText segment's glyph/decoration paint (LOU-348),
// mirroring Blink's HighlightPainter::ClipToPartRect
// (third_party/blink/renderer/core/paint/highlight_painter.cc @ Chromium
// main, 2026-06-30): each highlight "part" (a character range with one
// resolved paint style, from HighlightOverlay::ComputeParts) is painted
// from the SAME shaped line run but clipped to its own part rect before its
// text is drawn — without that clip, a glyph whose rasterized ink overhangs
// past its own part's advance box (e.g. an italic integral's hooked
// terminal) bleeds into the ADJACENT part's paint, which here painted a
// different color moments later and silently overwrote pixels the earlier
// part's color (here, ::selection's `color: transparent`) should have left
// alone. Confirmed via glyph-run dump: selection-background-painting-
// order.html's unselected "∫∫" run positions its first glyph at a NEGATIVE
// relative X (HarfBuzz left-side-bearing overhang for this italic glyph),
// landing squarely inside the PRECEDING selected "ii∫" segment's highlight
// rect and painting solid opaque orange there instead of leaving the
// transparent segment's (correctly invisible) pixels alone.
//
// lineLeft and lineRight are the segment's edges (highlightPainter.
// partEdges), so neighbouring segments' clips meet with no gap between them
// where one's trailing letter- or word-spacing lies; across the line the
// rect starts from the painter's crossOrigin/crossExtent
// (selectionRectCrossAxis's result, shared with the highlight fill rect).
// The rect is made along the line and then placed as localRect places one,
// so in sideways-lr its line-left edge is its bottom.
//
// The CROSS axis is deliberately left unclipped (padded a full fontSize
// past crossOrigin/crossExtent) rather than clipping tightly to it: Blink's
// own clip derives its cross-axis bound from the fragment's InkOverflowRect
// (actual rasterized ink bounds, which for an italic ascender/descender
// legitimately exceeds the CSS em-box), not from the fragment/line-box
// geometry selectionRectCrossAxis computes for sizing the
// highlight FILL rect. This engine has no per-fragment ink-overflow
// tracking to mirror that exactly; reusing the tight fragment rect here (as
// observed before LOU-959, when the fill rect was the em box)
// clipped off genuine ascender antialiasing at the very top of this test's
// italic glyphs (confirmed empirically: y=74-76 antialiasing pixels
// disappeared when the cross axis was clipped to crossOrigin/crossExtent).
// Since the bug being fixed is purely an ADVANCE-axis bleed between
// segments, padding the cross axis by a full font-size in each direction
// comfortably covers any realistic glyph overshoot without the precision a
// real ink-overflow rect would give.
//
// A part's clip holds no shadow: shadows are painted before the parts,
// unclipped (HighlightPainter::PaintOriginatingShadow and each layer's
// shadow pass in PaintHighlightOverlays, core/paint/highlight_painter.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The ADVANCE axis is ALSO padded outward at the fragment's own outer
// edges (an edge atLineLeft at line-left, one atLineRight at line-right), as
// Blink's PaintHighlightOverlays grows the text's clip to the fragment's ink
// overflow there ("If we're at the far left or right end of a fragment,
// expand the clip": AdjustLineStartToInkOverflow and
// AdjustLineEndToInkOverflow, core/paint/highlight_painter.cc:986-993 and
// core/paint/line_relative_rect.cc:107-154 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :970-977 and :107-154 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A glyph's natural overhang at
// the very start/end of the WHOLE fragment has no adjacent segment to bleed
// into, so there is nothing to protect against by clipping it. Confirmed
// empirically: without this widening, the unselected "∫∫" run's own trailing
// glyph's top-hook overhang (past the last segment's end) was clipped away.
// INTERIOR boundaries stay tight — that boundary is exactly where this bug's
// cross-segment glyph-ink bleed happens and must stay clipped.
//
// Two differences from Blink, both because this one clip is around a part's
// text and its decorations alike (drawTextSegment paints both), where Blink
// clips a part's decorations to the part's own rect and grows only the
// text's clip (PaintDecorationsExceptLineThrough and
// PaintDecorationsOnlyLineThrough's ClipToPartRect, highlight_painter.cc:
// 1142-1271 @ feb46ee8, :1126-1255 @ a9f50e52):
//
//   - the growth is by the edge the part has on the line, where Blink's is
//     by the part's place in logical order (its range starting or ending the
//     fragment's), which is the same in left-to-right text. In right-to-left
//     text Blink grows the interior edge of the part at each end by the ink
//     overflow of the fragment's opposite edge; with it a decoration, which
//     here is laid out over the whole decorating box and cut to its part by
//     this clip alone, would run across the neighbouring parts.
//   - the growth is four font sizes, not the fragment's ink overflow, which
//     this engine does not keep.
//
// The advance-axis origin/extent used below is the edges' own x — the
// SAME raw (non-pixel-snapped) values drawTextStr positions this segment's
// glyphs from (drawTextStr's own doc comment: "X is passed through
// fractionally so the rasterizer's subpixel pen carry... produces
// consistent glyph positioning") — NOT a pixelSnap'd rect (as used for the
// highlight FILL rect). Using a pixel-snapped rect here misaligned the clip
// boundary from the glyph rasterizer's own sub-pixel grid by a fraction of
// a pixel, clipping one extra antialiased fringe pixel at every INTERIOR
// segment boundary vs. an unclipped reference (highlight-painting-
// currentcolor-003a's 13-pixel regression, confirmed empirically:
// switching this from a pixel-snapped rect to the segment's raw origin and
// extent took it to
// 0 diff pixels with no change to the main LOU-348 target's result).
//
// Finally, mazzy's DrawContextImpl.Clip fast-paths an axis-aligned
// rectangle via int(rect[...]), which TRUNCATES toward zero rather than
// rounding — a fractional-pixel clip max (e.g. 45.8125) silently became
// 45, excluding a pixel this clip was meant to include (highlight-
// painting-currentcolor-003a's last remaining diff pixel: the trailing
// edge of an interior segment's own underline landed at x=45.81, truncated
// to clipRect.Max.X=45, dropping pixel 45 itself). Rounding the min corner
// down and the max corner up guarantees the integer clip rect always
// CONTAINS the intended fractional span, never truncates into it.
func (p *highlightPainter) segmentClipRect(lineLeft, lineRight highlightEdgeInfo) (minX, minY, maxX, maxY float64) {
	pad := p.layer.FontSize
	var advStart, advEnd float64
	if p.atLineLeft(lineLeft) {
		advStart = pad * 4
	}
	if p.atLineRight(lineRight) {
		advEnd = pad * 4
	}
	clipX, clipY, clipW, clipH := localRect(p.layer, lineLeft.x-advStart, lineRight.x-lineLeft.x+advStart+advEnd, p.crossOrigin-pad, p.crossExtent+2*pad)
	return math.Floor(clipX), math.Floor(clipY), math.Ceil(clipX + clipW), math.Ceil(clipY + clipH)
}

// fontIDForLayer opens (or reuses, via the font cache) the font this
// layer's text would be drawn with. Factored out of drawTextSegment so
// drawText's segment-splitting path can measure segment widths with the
// exact same font selection logic before delegating the actual glyph
// paint — avoids re-deriving the font path/ID twice with any risk of
// drift between the two call sites.
func (r *Renderer) fontIDForLayer(layer *PaintLayer) int32 {
	return r.openFont(r.fontPathForLayer(layer), layer.FontSize)
}

// resolveFontFeatureSettingsDescriptor keeps the descriptor features whose
// tag the font-feature-settings property does not name. Mirrors Blink's
// ResolveFontFeatureSettingsDescriptor (platform/fonts/
// resolved_font_features.cc:14-43 @ 5992657f556bcd9d207a4aca187488462f027cab).
func resolveFontFeatureSettingsDescriptor(existing, descriptor []textshape.FontFeature) []textshape.FontFeature {
	var resolved []textshape.FontFeature
	for _, f := range descriptor {
		if !slices.ContainsFunc(existing, func(e textshape.FontFeature) bool { return e.Tag == f.Tag }) {
			resolved = append(resolved, f)
		}
	}
	return resolved
}

// fontPathForLayer is the path of the primary font of layer's text style
// (Blink's Font::PrimaryFont, platform/fonts/font.h:148 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the first font of its list
// with the space character. A text painter reads the text's metrics from
// it, its baseline among them, and draws each run of the text in the run's
// own font (drawTextRuns).
func (r *Renderer) fontPathForLayer(layer *PaintLayer) string {
	return r.fontOfLayer(layer).FontPathForCharacter(' ')
}

// usedFontUnderlineThickness returns textDecorationInfo's reader of that
// name for layer's text. The thickness is the primary font's post table
// value at the font's size (SimpleFontData::PlatformInit,
// platform/fonts/simple_font_data.cc:139-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); mazarin's metrics do not tell
// a missing post table from a zero thickness. openFont opens faces at whole
// pixel sizes, so the face's value is scaled to the font's own size.
func (r *Renderer) usedFontUnderlineThickness(layer *PaintLayer) func(decoratingBox *css.Style) float64 {
	return func(decoratingBox *css.Style) float64 {
		fontPath, fontSize := r.fontPathForLayer(layer), layer.FontSize
		if decoratingBox != nil {
			fontPath, fontSize = layout.PrimaryFontPath(decoratingBox, r.fonts), decoratingBox.GetUsedFontSize()
		}
		fontID := r.openFont(fontPath, fontSize)
		fontSize = text.EffectiveFontSize(fontPath, fontSize)
		openedSize := math.Round(fontSize)
		if fontID < 0 || openedSize <= 0 {
			return 0
		}
		return float64(r.dc.GetFontMetrics(fontID).UnderlineThickness) / 64 * fontSize / openedSize
	}
}

// drawTextStrWithSpacing draws text on the renderer's context with its
// baseline origin at (x, baselineY), rounded to a whole pixel as drawTextStr
// rounds it, and layer's spacing (drawTextRunsWithSpacing).
func (r *Renderer) drawTextStrWithSpacing(text string, fontID int32, x, baselineY float64, layer *PaintLayer) {
	r.drawTextRunsWithSpacing(r.dc, text, fontID, x, math.Round(baselineY), layer)
}

// drawTextRunsWithSpacing draws text on dc with its baseline origin at (x,
// baselineY) and layer's letter-spacing after each character and
// word-spacing after each space; measureSegmentAdvance is its advance.
func (r *Renderer) drawTextRunsWithSpacing(dc textshape.DrawContext, text string, fontID int32, x, baselineY float64, layer *PaintLayer) {
	switch {
	case layer.LetterSpacing != 0:
		// Character-by-character rendering for letter-spacing.
		for _, ch := range text {
			r.drawTextRuns(dc, string(ch), fontID, x, baselineY, layer.featureInputs())
			charW := r.measureTextStr(string(ch), fontID, layer.featureInputs())
			x += charW + layer.LetterSpacing
			if ch == ' ' {
				x += layer.WordSpacing
			}
		}
	case layer.WordSpacing != 0:
		// Word-by-word rendering for word-spacing only.
		// Drawing words as units avoids sub-pixel accumulation errors
		// that occur with per-character rendering.
		words := strings.Split(text, " ")
		spaceW := r.measureTextStr(" ", fontID, layer.featureInputs())
		for i, word := range words {
			if word != "" {
				r.drawTextRuns(dc, word, fontID, x, baselineY, layer.featureInputs())
				x += r.measureTextStr(word, fontID, layer.featureInputs())
			}
			if i < len(words)-1 {
				x += spaceW + layer.WordSpacing
			}
		}
	default:
		r.drawTextRuns(dc, text, fontID, x, baselineY, layer.featureInputs())
	}
}

// measureSegmentAdvance measures the inline-axis advance of text exactly
// as drawTextStrWithSpacing (above) draws it — i.e. INCLUDING the
// per-character layer.LetterSpacing gap after every character (and layer.WordSpacing
// after every space). Plain measureTextStr only measures glyph advances,
// which under letter-spacing under-counts the true on-screen width drawn
// by the character-by-character loop; drawText's segment-splitting (used
// to position later segments and to size the ::selection background rect)
// needs the same total advance the draw loop actually produces, or the
// background rect and the next segment's X both land short
// (selection-intercharacter-011/-012). Falls back to plain measureTextStr when letter-spacing and
// word-spacing are both zero (the overwhelmingly common case), since the
// per-character loop and the whole-string measurement agree exactly there
// — using the cheaper path keeps every non-letter-spacing target test's
// hot path unaffected by this addition.
func (r *Renderer) measureSegmentAdvance(text string, fontID int32, layer *PaintLayer) float64 {
	return r.measureSegmentAdvanceTrailing(text, fontID, layer, true)
}

// measureSegmentVisualWidth is measureSegmentAdvance without the FINAL
// character's trailing letter-spacing/word-spacing gap — the highlight
// rect for a selected segment must not bleed into the gap between it and
// the next (unselected) character, even though that same gap WOULD be
// included when this segment is merely a prefix used to position a LATER
// segment's X (see measureSegmentAdvance's doc comment). Confirmed against
// selection-intercharacter-011's WPT reference: the yellow ::selection
// background ends exactly at the last selected glyph's trailing edge, not
// one letter-spacing gap past it.
func (r *Renderer) measureSegmentVisualWidth(text string, fontID int32, layer *PaintLayer) float64 {
	return r.measureSegmentAdvanceTrailing(text, fontID, layer, false)
}

// measureSegmentAdvanceTrailing is the shared implementation behind
// measureSegmentAdvance (includeTrailing=true) and
// measureSegmentVisualWidth (includeTrailing=false, drops the final
// character's own trailing spacing contribution). Plain measureTextStr
// only measures glyph advances, which under letter-spacing under-counts
// the true on-screen width drawn by drawTextStrWithSpacing's character-by-
// character loop; falls back to it directly when letter-spacing and
// word-spacing are both zero (the overwhelmingly common case, where the
// per-character loop and the whole-string measurement agree exactly) to
// keep every non-letter-spacing target test's hot path unaffected.
func (r *Renderer) measureSegmentAdvanceTrailing(text string, fontID int32, layer *PaintLayer, includeTrailing bool) float64 {
	if text == "" {
		return 0
	}
	// Upright vertical text (IsVerticalText, NOT the sideways-collapsed
	// case — see drawTextSegment's IsVerticalText branch) advances each
	// cluster by its upright advance along the advance axis, NOT by its
	// horizontal glyph width — the per-cluster draw loop only uses
	// measureTextStr of the cluster to CENTER the glyphs within the
	// cross-axis box.Width, never as an advance. WordSpacing has
	// no effect in that loop (no space-character special case), matching
	// the dispatch below. Sideways text (IsSidewaysRL/IsSidewaysLR, which
	// also sets IsVerticalText per engine.go:373-391) is excluded: it
	// renders the run as ordinary horizontal glyphs into an off-screen
	// buffer before rotating the whole buffer, so measureTextStr's glyph
	// width IS the correct per-character advance there, same as horizontal
	// text.
	if layer.IsVerticalText && !layer.IsSidewaysRL && !layer.IsSidewaysLR {
		return measureUprightVerticalSegmentAdvance(text, layer, r.fontOfLayer(layer), includeTrailing)
	}
	if layer.LetterSpacing == 0 && layer.WordSpacing == 0 {
		return r.measureTextStr(text, fontID, layer.featureInputs())
	}
	if layer.LetterSpacing != 0 {
		runes := []rune(text)
		var total float64
		for i, ch := range runes {
			total += r.measureTextStr(string(ch), fontID, layer.featureInputs())
			if includeTrailing || i < len(runes)-1 {
				total += layer.LetterSpacing
				if ch == ' ' {
					total += layer.WordSpacing
				}
			}
		}
		return total
	}
	// Word-spacing only: mirrors the word-by-word branch.
	words := strings.Split(text, " ")
	spaceW := r.measureTextStr(" ", fontID, layer.featureInputs())
	var total float64
	for i, word := range words {
		if word != "" {
			total += r.measureTextStr(word, fontID, layer.featureInputs())
		}
		if i < len(words)-1 {
			total += spaceW + layer.WordSpacing
		}
	}
	return total
}

// measureUprightVerticalSegmentAdvance measures the advance-axis extent of
// text exactly as drawTextSegment's upright-vertical loop (render.go's
// IsVerticalText branch) advances y: the sum of uprightVerticalClusters
// (that loop has no WordSpacing effect at all — see
// measureSegmentAdvanceTrailing's dispatch comment for why sideways text does
// not take this path). includeTrailing mirrors measureSegmentAdvance vs.
// measureSegmentVisualWidth's existing contract: true keeps the final rune's
// own trailing LetterSpacing gap (positioning a LATER segment), false drops
// it (sizing the highlighted rect itself, which must not bleed into the gap
// before the next, unselected rune).
func measureUprightVerticalSegmentAdvance(text string, layer *PaintLayer, font *text.Font, includeTrailing bool) float64 {
	return uprightAdvanceExtent(uprightVerticalClusters(layer, text, font), layer, includeTrailing)
}

// uprightAdvanceExtent sums the advances of clusters, the segment's
// uprightVerticalClusters, dropping the final rune's trailing LetterSpacing
// unless includeTrailing (see measureUprightVerticalSegmentAdvance). An
// empty segment is 0.
func uprightAdvanceExtent(clusters []uprightCluster, layer *PaintLayer, includeTrailing bool) float64 {
	if len(clusters) == 0 {
		return 0
	}
	var total float64
	for _, c := range clusters {
		total += c.advance
	}
	if !includeTrailing {
		total -= layer.LetterSpacing
	}
	return total
}

// uprightCluster is a cell of upright text in a vertical line: the
// characters of a cluster of its shape, in logical order, the distance the
// cell advances down the line, and the distance from the top of the cell
// down to the baseline its glyphs are drawn on (text.ShapeResultGlyph.OffsetY).
type uprightCluster struct {
	text    string
	advance float64
	offsetY float64
}

// uprightVerticalClusters returns the cells drawTextSegment's own
// IsVerticalText paint loop draws str in, from the top of the line: the
// clusters of the top-to-bottom shape layout measured
// (text.Font.ShapeUprightVertical with the features layout shaped with),
// each advancing by its glyphs' vertical advances — those of the shape
// result Blink paints (HarfBuzzGetGlyphVerticalAdvance,
// platform/fonts/shaping/harfbuzz_face.cc:359-372 @
// 5992657f556bcd9d207a4aca187488462f027cab) — plus layer.LetterSpacing for
// each of its runes (that loop has no WordSpacing effect at all). A cluster
// is one cell whatever its characters: a ligature, or a letter with its
// combining marks.
//
// str is the fragment's text or a part of it, in the order of Box.Text. A
// right-to-left fragment's is the visual order: it is shaped in its logical
// order, as layout shaped it, and its clusters are returned last first.
// Blink shapes the logical text bottom to top (RangeContext::
// HarfBuzzDirection's HB_DIRECTION_REVERSE, platform/fonts/shaping/
// harfbuzz_shaper.cc:250-260 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The characters stay the mirrored ones of the visual text, which are the
// ones drawn. The caret (caretAtTextOffset) hands a right-to-left fragment's
// text over in logical order, so its text is shaped in visual order: the
// advance differs where the glyphs of a text depend on its order.
//
// Shared by the paint loop, measureUprightVerticalSegmentAdvance and the
// upright decoration length, so the highlight rect's measured extent never
// drifts from what the glyphs actually draw at, and, as layout ceils only
// the sum of the same advances (text.Font.MeasureTextVertical), the glyphs
// never paint past the layout box.
func uprightVerticalClusters(layer *PaintLayer, str string, font *text.Font) []uprightCluster {
	rtl := layer.Box != nil && layout.DirectionFromLevel(layer.Box.BidiLevel) == layout.DirectionRTL
	if rtl {
		runes := []rune(str)
		slices.Reverse(runes)
		str = string(runes)
	}
	shaped := font.ShapeUprightVertical(str, layer.FontSize, layer.FontFeatures).Clusters()
	clusters := make([]uprightCluster, len(shaped))
	for i, c := range shaped {
		s := str[c.Start:c.End]
		clusters[i] = uprightCluster{text: s, advance: c.Advance + layer.LetterSpacing*float64(utf8.RuneCountInString(s)), offsetY: c.OffsetY}
	}
	if rtl {
		slices.Reverse(clusters)
	}
	return clusters
}

// setHighlightColor gives a highlighted part of a text fragment its colors:
// foreground, the topmost color its highlight layers resolve, or with none
// (nil) the originating element's color. The glyphs are filled with that
// color either way: -webkit-text-fill-color does not apply to a highlight
// pseudo-element, so a layer's fill is its color
// (HighlightStyleUtils::MaybeResolveColor, core/highlight/
// highlight_style_utils.cc:300-312 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a layer without one takes
// the current color of the layer below, not its fill color
// (ResolveColorsFromPreviousLayer, highlight_style_utils.cc:551-557).
func (layer *PaintLayer) setHighlightColor(foreground *css.Color) {
	if foreground != nil {
		layer.CurrentColor = *foreground
	}
	layer.TextColor = layer.CurrentColor
}

// highlightPartDecorations is the decorations of a highlighted part of a
// text fragment, in paint order: the originating element's, in the part's
// current color whatever their own, then each active highlight layer's own
// (HighlightPainter::PaintDecorationsExceptLineThrough and
// PaintDecorationsOnlyLineThrough, core/paint/highlight_painter.cc:
// 1141-1255 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where
// SetHighlightOverrideColor(part.style.current_color) recolors the
// originating ones; TextDecorationInfo::LineColor,
// core/paint/text_decoration_info.cc:408-423). A layer's decoration with
// no color yet takes originatingColor, the fragment's own current color: the
// color chain below it reached the originating element
// (HighlightStyleUtils::ResolveColorsFromPreviousLayer,
// core/highlight/highlight_style_utils.cc:544-577). A layer's decoration
// decorates the fragment itself, so its SourceStyle, which gives the
// painters the decorating box's direction and font, is fragmentStyle: a highlight
// pseudo style inherits its direction from the parent highlight style,
// not from the originating element.
func highlightPartDecorations(originating, layers []css.AppliedTextDecoration, originatingColor, partColor css.Color, fragmentStyle *css.Style) []css.AppliedTextDecoration {
	if len(originating)+len(layers) == 0 {
		return nil
	}
	decorations := make([]css.AppliedTextDecoration, 0, len(originating)+len(layers))
	for _, td := range originating {
		td.Color, td.HasColor = partColor, true
		decorations = append(decorations, td)
	}
	for _, td := range layers {
		if !td.HasColor {
			td.Color, td.HasColor = originatingColor, true
		}
		td.SourceStyle = fragmentStyle
		decorations = append(decorations, td)
	}
	return decorations
}

// drawnText is the fragment's text as paint draws it: as layout transformed
// it (text-transform), but for the stopgap of hasFirstLineTextTransform,
// which transforms each fragment as if it followed a space.
func (layer *PaintLayer) drawnText() string {
	if layer.HasFirstLineTextTransform {
		return layer.Box.Style.ApplyTextTransform(layer.Box.Text, ' ', nil)
	}
	return layer.Box.Text
}

// drawTextSegment paints one run of text in one colour: its shadows, its
// decorations and its glyphs, across the sideways / vertical / small-caps /
// tab / letter-spacing dispatch below. mode picks the shadows, the text
// proper (decorations and glyphs), or both (TextPainter::Paint's
// ShadowMode). Shadows paint first, below the run's own under- and
// overlines (TextFragmentPainter::Paint's paint_shadows_first,
// core/paint/text_fragment_painter.cc:739-746 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Only horizontal text paints
// shadows.
func (r *Renderer) drawTextSegment(layer *PaintLayer, mode textShadowMode, skip spaceSkipWidths) {
	box := layer.Box
	text := layer.drawnText()

	fontPath := r.fontPathForLayer(layer)
	fontID := r.openFont(fontPath, layer.FontSize)
	if fontID < 0 {
		return
	}
	r.setColor(layer.TextColor)

	metrics := r.dc.GetFontMetrics(fontID)
	ascent := float64(metrics.Ascent) / 64.0

	horizontal := !layer.IsSidewaysRL && !layer.IsSidewaysLR && !layer.IsVerticalText
	if mode != textProperOnly && horizontal && len(layer.TextShadows) > 0 {
		r.drawTextShadows(layer, text, box, fontID, ascent)
	}
	if mode == shadowsOnly {
		return
	}

	// Sideways text: CSS Writing Modes §7.3.
	// sideways-rl / sideways-lr treat the entire line as horizontal text
	// rotated 90°.  The physical box already has Width=lineHeight,
	// Height=textAdvance.  Strategy: render the string horizontally into an
	// off-screen (textAdvance × lineHeight) buffer, then rotate the pixels
	// into a (lineHeight × textAdvance) destination and blit at box origin.
	if layer.IsSidewaysRL || layer.IsSidewaysLR {
		ta := int(math.Ceil(box.Height)) // text advance → off-screen width
		lh := int(math.Ceil(box.Width))  // line height  → off-screen height
		if ta <= 0 || lh <= 0 {
			return
		}

		// Strategy A: paint decorations into the off-screen buffer before
		// rotation. The buffer is in horizontal coords; decoration geometry is
		// computed against a virtual box offset to the text position within the
		// buffer. After rotation, buffer srcY maps to physical X according to
		// the rotation direction (CW for IsSidewaysRL, CCW for IsSidewaysLR).
		//
		// Two orthogonal axes determine where the underline lands physically:
		//
		//   1. Rotation direction (set by IsSidewaysRL vs IsSidewaysLR).
		//      Both vertical-rl mixed and vertical-lr mixed map to CW
		//      (IsSidewaysRL=true; IsWritingModeVerticalLR disambiguates the
		//      original writing mode). sideways-lr is the only CCW case.
		//
		//   2. Underline side (LEFT or RIGHT physical side of the line column).
		//      Per CSS Text Decor 4 §3.3, the default (auto position) follows
		//      the rotated alphabetic baseline's under direction:
		//        CW rotation → physical LEFT
		//        CCW rotation → physical RIGHT
		//      `text-underline-position: left|right` overrides to a specific
		//      physical side regardless of rotation.
		//
		// The buffer is extended on one side to make room for the decoration:
		//
		//   underline → LEFT, rotation CW (vertical-rl/-lr mixed, sideways-rl):
		//     Paint decoration BELOW text in buffer (decorExt rows). After CW
		//     rotation, low destX = LEFT. blitX = box.X - decorExt to keep text
		//     glyphs aligned at box.X.
		//
		//   underline → RIGHT, rotation CW (e.g. vertical-lr + text-underline-
		//   position: right):
		//     Paint decoration ABOVE text (topExt rows). After CW rotation,
		//     high destX = RIGHT. blitX = box.X (no shift; text occupies the
		//     low destX rows after CW maps srcY=topExt..lhExt-1 to destX =
		//     decorExt..lhExt-1-topExt = 0..lh-1, which is the leftmost
		//     range of dest with blitX = box.X).
		//
		//   underline → RIGHT, rotation CCW (sideways-lr default):
		//     Paint decoration BELOW text (decorExt rows). After CCW rotation,
		//     high destX = RIGHT. blitX = box.X (text at low destX maps to
		//     box.X..box.X+lh; decoration past lh maps to box.X+lh..box.X+
		//     lh+decorExt-1).
		//
		//   underline → LEFT, rotation CCW (e.g. sideways-lr + text-underline-
		//   position: left):
		//     Paint decoration ABOVE text (topExt rows). After CCW rotation,
		//     low destX = LEFT. blitX = box.X - topExt to keep text aligned.
		//
		// Mirrors Blink's ConcatCTM(*rotation) at
		// third_party/blink/renderer/core/paint/text_fragment_painter.cc:1002-1009
		// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		metrics := r.dc.GetFontMetrics(fontID)
		descent := float64(metrics.Descent) / 64.0
		// The decorations span the fragment's inline size, not the ceiled
		// buffer width ta.
		decorationInlineSize := layer.decorationInlineSize()

		// A central-baseline (vertical-*, mixed) run's decorations paint
		// line-relative after the blit instead (drawLineRelativeTextDecoration).
		centralBaseline := layer.IsUprightVertical
		hasDecor := !centralBaseline && layer.hasTextDecoration()

		// underToRight: true when the underline paints on the physical RIGHT
		// side of the line column. See the block comment above for the rotation
		// × position truth table.
		//
		// For RTL sideways text the underline flips to the opposite physical
		// side from LTR: sideways-rl RTL → RIGHT (not LEFT), sideways-lr RTL →
		// LEFT (not RIGHT). Mirrors Blink's WritingMode × direction × position
		// truth table in text_decoration_info.cc:ComputeUnderlinePosition.
		underToRight := sidewaysUnderlineGoesRight(layer)
		rotCW := layer.IsSidewaysRL // vs CCW for sideways-lr
		if len(layer.AppliedTextDecorations) > 0 {
			if td0 := layer.AppliedTextDecorations[0]; td0.SourceStyle != nil &&
				td0.SourceStyle.GetDirection() == css.DirectionRTL {
				underToRight = !underToRight
			}
		}

		// decorExt: rows BELOW text in buffer. topExt: rows ABOVE text.
		// Exactly one side is non-zero (determined by underToRight × rotation).
		decorExt := 0
		topExt := 0

		// Inline-axis buffer extensions for text-decoration-inset with
		// negative values (which extend the decoration past the fragment's
		// inline-start / inline-end edges). The buffer X axis is the inline
		// axis pre-rotation; without extending the buffer, a negative inset
		// would clip at the buffer edge and produce no extension after
		// rotation. CSS Text Decor 4 §3.6 (text-decoration-inset).
		//
		// Gated on HasDecoratingBox + IsFirstFragment/IsLastFragment so the
		// extension only fires at the actual outer edges of the decorating
		// box (per LOU-149 Phase 4 metadata + the C68 multi-line block
		// extension). For a single-fragment inline decoration (e.g.
		// `<u>brown</u>` in a vertical writing mode) the layout-side
		// stamping marks HasDecoratingBox=true with IsFirstFragment=true
		// AND IsLastFragment=true so both edges extend. For multi-line
		// block decorations, only the first line's first-frag and last
		// line's last-frag extend.
		// A slanted glyph leans past the ends of the run too
		// (syntheticItalicOverhang).
		inlineStartExt, inlineEndExt := syntheticItalicOverhang(layer, ascent, math.Abs(descent))

		// underBelow: which side of the text the underline grows toward in the
		// pre-rotation buffer. Overline support in this branch is currently
		// limited — see the paint block below for the rationale.
		underBelow := (rotCW && !underToRight) || (!rotCW && underToRight)
		if hasDecor && len(layer.AppliedTextDecorations) > 0 {
			virtualBox := &layout.Box{X: 0, Y: 0, Width: decorationInlineSize, Height: float64(lh)}
			tmpInfo := newVerticalTextDecorationInfo(virtualBox, decorationInlineSize, layer.FontSize, ascent, descent, r.usedFontUnderlineThickness(layer), layer.blockUnderDirection())
			for _, td := range layer.AppliedTextDecorations {
				if !td.Lines.Has(css.TextDecorationLineUnderline) {
					continue
				}
				th := int(math.Ceil(tmpInfo.computeThickness(td)))
				gap := int(math.Ceil(tmpInfo.computeUnderlineZeroOffset(td.UnderlinePosition)))
				offsetExt := int(math.Ceil(td.UnderlineOffset))
				if offsetExt < 0 {
					offsetExt = 0
				}
				needed := gap + th + offsetExt
				if underBelow {
					if needed > decorExt {
						decorExt = needed
					}
				} else {
					if needed > topExt {
						topExt = needed
					}
				}
				// Inline-axis extension for negative insets.
				//
				// Two stamp paths for "this fragment IS at the decorating-
				// box edge":
				//
				//  (a) HasDecoratingBox=true: LOU-149 inline-multi-fragment
				//      or C68 multi-line-block layout-stamped metadata.
				//      Trust td.IsFirstFragment / td.IsLastFragment.
				//
				//  (b) HasDecoratingBox=false: layout didn't stamp because
				//      no fragmentation is happening. Cascade default has
				//      IsFirstFragment=true AND IsLastFragment=true. Treat
				//      this fragment as the complete decorating box and
				//      extend at both edges — this is the single-fragment
				//      inline path (e.g. `<u>brown</u>` in vertical-rl).
				//
				// Branch (b) requires BOTH flags true so we don't over-
				// extend in a non-LOU-149-tracked path where they might
				// differ (defensive).
				appliesAtStart := false
				appliesAtEnd := false
				if td.HasDecoratingBox {
					appliesAtStart = td.IsFirstFragment
					appliesAtEnd = td.IsLastFragment
				} else if td.IsFirstFragment && td.IsLastFragment {
					appliesAtStart = true
					appliesAtEnd = true
				}
				// For RTL sideways text (both sideways-rl and sideways-lr)
				// the logical InlineStart and InlineEnd map to the OPPOSITE
				// physical sides compared to LTR, so the buffer-extension
				// bucket assignments are swapped.
				//
				// sideways-rl RTL: InlineStart=physical BOTTOM=high buffer X,
				//                  InlineEnd=physical TOP=low buffer X.
				// sideways-lr RTL: InlineStart=physical TOP=high buffer X,
				//                  InlineEnd=physical BOTTOM=low buffer X.
				//
				// In both cases a negative InlineEnd (extend past inline-end)
				// extends toward low buffer X → inlineStartExt; LTR would
				// extend inlineEndExt instead.
				sidewaysRTL := td.SourceStyle != nil && td.SourceStyle.GetDirection() == css.DirectionRTL
				if sidewaysRTL {
					if appliesAtStart && td.Inset.InlineStart < 0 {
						ext := int(math.Ceil(-td.Inset.InlineStart))
						if ext > inlineEndExt {
							inlineEndExt = ext
						}
					}
					if appliesAtEnd && td.Inset.InlineEnd < 0 {
						ext := int(math.Ceil(-td.Inset.InlineEnd))
						if ext > inlineStartExt {
							inlineStartExt = ext
						}
					}
				} else {
					if appliesAtStart && td.Inset.InlineStart < 0 {
						ext := int(math.Ceil(-td.Inset.InlineStart))
						if ext > inlineStartExt {
							inlineStartExt = ext
						}
					}
					if appliesAtEnd && td.Inset.InlineEnd < 0 {
						ext := int(math.Ceil(-td.Inset.InlineEnd))
						if ext > inlineEndExt {
							inlineEndExt = ext
						}
					}
				}
			}
		}

		lhExt := lh + decorExt + topExt                 // enlarged buffer height
		taExt := ta + inlineStartExt + inlineEndExt + 1 // enlarged buffer width (inline axis), +1 for inlineFrac
		textOff := topExt                               // srcY where text glyph top lands

		// The buffer is blitted at whole pixels and the run's fractional
		// inline origin stays inside it (rotatedInlineOrigin); the text
		// starts at buffer X = textX. Without this a run that starts
		// mid-pixel, such as the text after a <span>, lands up to half a
		// pixel away from the same glyphs inside one run.
		blitY, inlineFrac := rotatedInlineOrigin(rotCW, box.Y, box.Y+box.Height, taExt, inlineStartExt)
		textX := float64(inlineStartExt) + inlineFrac

		// Draw horizontal text into an off-screen buffer. Text is painted
		// at buffer X = textX so the inlineStartExt columns to its left
		// remain available for negative-inset overflow.
		src := image.NewRGBA(image.Rect(0, 0, taExt, lhExt))
		childDC := r.dc.NewChildContext(src)
		childDC.SetColor(premultipliedRGBA(layer.TextColor))

		// Phase 1 (underline/overline) must paint BEFORE text glyphs so glyphs
		// render on top. Mirrors Blink's PaintDecorationsExceptLineThrough called
		// before text in TextFragmentPainter::Paint @ 4883d11f. Only the
		// below-text path (underBelow) uses drawTextDecoration here; the
		// above-text path paints its underline by hand, after the text (below).
		if hasDecor && underBelow {
			origDC := r.dc
			r.dc = childDC
			// virtualBox X = textX anchors the inset math so
			// drawOneAppliedTextDecoration's
			//   logicalStart = box.X + Inset.InlineStart
			//   logicalEnd   = box.X + inline size - Inset.InlineEnd
			// lands the painted rect inside the extended buffer
			// [0, taExt) — and HasDecoratingBox=true branches anchor
			// at box.X + DecoratingBoxOffsetX, which stays valid too.
			virtualBox := &layout.Box{X: textX, Y: float64(textOff), Width: decorationInlineSize, Height: float64(lhExt)}
			r.drawTextDecoration(layer, text, virtualBox, fontID, ascent, skip, false)
			r.dc = origDC
			// drawTextDecoration mutates r.dc's color (via r.setColor). Since
			// r.dc was childDC during the call, childDC's color is now the
			// decoration color. Restore the text color so the glyph draw below
			// uses the correct color. Mirrors the r.setColor(layer.TextColor)
			// call in the non-rotation drawText path.
			childDC.SetColor(premultipliedRGBA(layer.TextColor))
		}

		r.drawTextRuns(childDC, text, fontID, textX, ascent+float64(textOff), layer.featureInputs())

		// Paint decorations into the buffer (Strategy A). Temporarily swap r.dc
		// for childDC so the painter writes into src.
		//
		// Underline painting is split by `underBelow` (the buffer side where
		// the underline sits before rotation). The below-text path's phase 1
		// (underline/overline) already ran above, before glyph drawing. Phase
		// 2 (line-through, onlyLineThrough=true) runs here on either side: a
		// line-through is across the text wherever the underline is
		// (TextDecorationPainter::PaintOnlyLineThrough, called after the text
		// by TextFragmentPainter::Paint, core/paint/text_fragment_painter.cc:
		// 760-770 @ feb46ee808abee961e9321277b70b55697d3f8ad, :749-759 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		//
		// The above-text path computes the underline rect manually because
		// drawOneAppliedTextDecoration assumes srcY-down, which would
		// re-introduce the offset-cancellation bug.
		//
		// Overline painting is delegated to drawTextDecoration's standard
		// horizontal geometry (rect [textTop - thickness, textTop] grows
		// upward from text-top, so srcY < textOff). After rotation:
		//   CW (vertical-rl/-lr mixed, sideways-rl): above-text → physical RIGHT
		//   CCW (sideways-lr): above-text → physical LEFT
		// Only true sideways runs reach here; central-baseline (mixed) runs
		// decorate line-relative instead (drawLineRelativeTextDecoration).
		if hasDecor {
			origDC := r.dc
			r.dc = childDC
			if !underBelow && len(layer.AppliedTextDecorations) > 0 {
				// Above-text underline path: paint each rect manually with the
				// offset moving srcY UP (away from text), so after rotation
				// the offset moves the decoration FURTHER from the text in
				// the under-direction. Inset trims/extends the rect on the
				// inline axis (buffer X); HasDecoratingBox/first/last
				// fragment flags gate inset application at the decorating-
				// box edges so interior line breaks don't extend at the line
				// wrap. Mirrors drawOneAppliedTextDecoration's logic.
				info := newVerticalTextDecorationInfo(&layout.Box{X: 0, Width: decorationInlineSize}, decorationInlineSize, layer.FontSize, ascent, descent, r.usedFontUnderlineThickness(layer), layer.blockUnderDirection())
				for _, td := range layer.AppliedTextDecorations {
					if !td.Lines.Has(css.TextDecorationLineUnderline) {
						continue
					}
					th := roundDownThickness(info.computeThickness(td))
					gap := info.computeUnderlineZeroOffset(td.UnderlinePosition)
					rectTopSrcY := float64(topExt) - gap - th - td.UnderlineOffset
					xStart := textX
					xEnd := textX + decorationInlineSize
					// Apply RTL inset swap for all sideways RTL text.
					// Both sideways-rl and sideways-lr RTL have InlineStart
					// at high buffer X and InlineEnd at low buffer X,
					// opposite to LTR — so the RTL applyDecorationInset
					// swap is correct for both rotation directions.
					sidewaysRTL := td.SourceStyle != nil && td.SourceStyle.GetDirection() == css.DirectionRTL
					xStart, xEnd = applyDecorationInset(xStart, xEnd, td, sidewaysRTL)
					xStart, xEnd = skip.trim(xStart, xEnd)
					if xEnd <= xStart {
						continue
					}
					childDC.SetColor(premultipliedRGBA(td.Color))
					childDC.DrawRectangle(xStart, rectTopSrcY, xEnd-xStart, th)
					childDC.Fill()
				}
			}
			// Phase 2: line-through only, painted after glyphs so it renders over them.
			virtualBox := &layout.Box{X: textX, Y: float64(textOff), Width: decorationInlineSize, Height: float64(lhExt)}
			r.drawTextDecoration(layer, text, virtualBox, fontID, ascent, skip, true)
			r.dc = origDC
		}

		// Rotate pixels 90° into destination (lhExt × taExt) buffer. The
		// extended buffer width (taExt = ta + inlineStartExt + inlineEndExt + 1)
		// carries negative-inset decoration overflow on the inline axis.
		rot := image.NewRGBA(image.Rect(0, 0, lhExt, taExt))
		rotate90(rot, src, rotCW)

		// Blit position depends on which side of the buffer carries the text:
		//   below-text (decorExt > 0):
		//     CW rotation: text glyphs occupy high srcY → low destX; the
		//       decorExt rows (high srcY past lh) map to even lower destX,
		//       which must end up LEFT of box.X. So blitX = box.X - decorExt.
		//     CCW rotation: text glyphs occupy low srcY → low destX; the
		//       decorExt rows (high srcY past lh) map to high destX, which
		//       lands RIGHT of box.X + lh naturally. blitX = box.X.
		//   above-text (topExt > 0):
		//     CW rotation: topExt rows (low srcY) map to high destX, landing
		//       RIGHT of box.X + lh naturally. blitX = box.X.
		//     CCW rotation: topExt rows map to low destX, which must end up
		//       LEFT of box.X. blitX = box.X - topExt.
		blitShift := 0
		if rotCW {
			blitShift = decorExt
		} else {
			blitShift = topExt
		}
		blitX := int(math.Round(box.X)) - blitShift
		// A central-baseline run decorates line-relative across its advance,
		// letter- and word-spacing included as Blink's text fragment's inline
		// size is (measureSegmentAdvance): under- and overlines
		// beneath the glyphs, line-through over them. Rotated glyphs skip
		// ink, unlike upright ones (InterceptsFromBlobs,
		// platform/fonts/font.cc:161-162 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		var glyphs []glyphExtent
		var inlineLen float64
		lineRelativeDecor := centralBaseline && layer.hasTextDecoration()
		if lineRelativeDecor {
			glyphs = r.skipInkGlyphs(layer, text, fontID, box.Y)
			inlineLen = r.measureSegmentAdvance(text, fontID, layer)
			r.drawLineRelativeTextDecoration(layer, box, inlineLen, fontID, ascent, glyphs, skip, false)
		}
		r.dc.DrawImage(rot, blitX, blitY)
		if lineRelativeDecor {
			r.drawLineRelativeTextDecoration(layer, box, inlineLen, fontID, ascent, glyphs, skip, true)
		}

		// Per-character emphasis marks: each mark renders as its own small
		// rotated off-screen buffer at the annotation-equivalent screen
		// position. Mirrors louis14's ruby annotation paint structure
		// (`pkg/layout/inline_layout_ruby.go:60-83`) so emphasis pixels land
		// at the same fractional inline origins as ruby annotation pixels.
		if layer.TextEmphasisMark != "" {
			var characters []uprightCluster
			for _, ch := range text {
				// The text is drawn without letter- or word-spacing, so the
				// marks are placed without it, or they would drift off the
				// glyphs.
				s := string(ch)
				characters = append(characters, uprightCluster{text: s, advance: r.measureTextStr(s, fontID, layer.featureInputs())})
			}
			r.drawVerticalEmphasisMarks(layer, characters, box)
		}
		return
	}

	// Vertical text: draw each cluster stacked vertically.
	// CSS Writing Modes §5.1: in vertical writing modes, upright glyphs
	// advance in the block-progression (vertical) direction. Each cluster's
	// cell is its vertical advance tall (uprightVerticalClusters) and its
	// glyphs are centered horizontally.
	if layer.IsVerticalText {
		y := box.Y
		clusters := uprightVerticalClusters(layer, text, r.fontOfLayer(layer))
		// Decorations paint line-relative along the glyphs' upright advances
		// plus letter-spacing: under- and overlines beneath the glyphs,
		// line-through over them (TextFragmentPainter::Paint,
		// core/paint/text_fragment_painter.cc @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Upright glyphs skip no
		// ink: Blink computes no intercepts for upright blobs
		// (InterceptsFromBlobs, platform/fonts/font.cc:161-162).
		inlineLen := uprightAdvanceExtent(clusters, layer, true)
		if layer.hasTextDecoration() {
			r.drawLineRelativeTextDecoration(layer, box, inlineLen, fontID, ascent, nil, skip, false)
		}
		in := layer.uprightVerticalFeatureInputs()
		for _, c := range clusters {
			// The cluster's characters are one string: the rasterizer
			// shapes them together, as the top-to-bottom shape did. A
			// cluster of several advancing glyphs (two .notdef of one
			// grapheme) is drawn as one row at the top of its cell, not
			// stacked down it.
			clusterW := r.measureTextStr(c.text, fontID, in)
			// Center the glyphs on the central baseline.
			xOffset := layout.CentralBaselineUnderSide(box.Width) - clusterW/2
			if xOffset < 0 {
				xOffset = 0
			}
			// The baseline is the glyph's own font's vertical origin below
			// the top of the cell, not the primary font's ascent
			// (OpenTypeVerticalData::GetVerticalTranslationsForGlyphs,
			// platform/fonts/opentype/open_type_vertical_data.cc:303-358 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
			r.drawTextStr(c.text, fontID, box.X+xOffset, y+c.offsetY, in)
			y += c.advance
		}
		if layer.TextEmphasisMark != "" {
			r.drawVerticalEmphasisMarks(layer, clusters, box)
		}
		if layer.hasTextDecoration() {
			r.drawLineRelativeTextDecoration(layer, box, inlineLen, fontID, ascent, nil, skip, true)
		}
		return
	}

	// Draw underline and overline before text glyphs so text renders on top.
	// Mirrors Blink TextPainter::PaintDecorationsExceptLineThrough called
	// before the text in TextFragmentPainter::Paint @ 4883d11f.
	r.drawTextDecoration(layer, text, box, fontID, ascent, skip, false)
	// Restore the text color after drawTextDecoration mutates the color state.
	r.setColor(layer.TextColor)

	if view := r.shapeResultToDraw(layer); view != nil {
		r.drawShapeResult(r.dc, view, view.StartIndex(), view.EndIndex(), box.X, math.Round(box.Y+ascent), layer)
	} else if r.synthesizesSmallCaps(layer) {
		r.drawTextSmallCaps(layer, text, box, fontPath, fontID, ascent)
	} else if strings.Contains(text, "\t") {
		// CSS Text 3 §4.2: tab characters advance to the next tab stop.
		r.drawTextWithTabs(layer, text, box, fontID, ascent)
	} else {
		r.drawTextStrWithSpacing(text, fontID, box.X, box.Y+ascent, layer)
	}

	// Draw text decoration lines: line-through (after text so it paints over glyphs).
	// Underline and overline were drawn before text glyphs (see below).
	r.drawTextDecoration(layer, text, box, fontID, ascent, skip, true)

	// Draw text emphasis marks (small marks above/below each character).
	if layer.TextEmphasisMark != "" {
		r.drawTextEmphasis(layer, text, box, fontID, ascent)
	}
}

// emHeightOverAdjustment is text.EmHeightOverAdjustment for an emphasized
// item on its dominant baseline, which Blink reads from the item's style
// (style->GetFontBaseline(), ruby_utils.cc:920-929 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) emHeightOverAdjustment(size float64, fontPath string, centralBaseline bool) float64 {
	return text.EmHeightOverAdjustment(size, fontPath, centralBaseline)
}

// emHeightAscent is text.EmHeightAscent, named apart from the text
// parameters of the emphasis painters.
func (r *Renderer) emHeightAscent(size float64, fontPath string, centralBaseline bool) float64 {
	return text.EmHeightAscent(size, fontPath, centralBaseline)
}

// drawTextEmphasis renders text emphasis marks (e.g., dots, circles, sesame)
// above or below each character. The mark is drawn at ~50% of the text font
// size, centered horizontally over each glyph.
func (r *Renderer) drawTextEmphasis(layer *PaintLayer, text string, box *layout.Box, fontID int32, ascent float64) {
	mark := layer.TextEmphasisMark
	emphFontSize := layout.EmphasisMarkFontSize(layer.FontSize)

	// Open a font for the emphasis mark at half size.
	fontPath := r.fontPathForLayer(layer)
	emphFontID := r.openFont(fontPath, emphFontSize)
	if emphFontID < 0 {
		return
	}

	// The mark's ascent and descent are those of the font that has its
	// glyph, the ones layout sizes the mark with
	// (emphasisMarkOutsetsFromLine). A mark without a font has neither
	// and is not painted, as in drawVerticalEmphasisMarks.
	emphAscent, emphDescent := layout.EmphasisMarkAscentAndDescent(r.fontOfLayer(layer), mark, layer.FontSize)
	if emphAscent+emphDescent <= 0 {
		return
	}

	r.setColor(layer.TextEmphasisColor)

	// The mark is set in the layer's Font too, so it is drawn in that
	// font (Font::GetEmphasisMarkGlyphData shapes the mark,
	// platform/fonts/font.cc:251-257 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	markInputs := fontFeatureInputs{layer: layer}
	markW := r.measureTextStr(mark, emphFontID, markInputs)

	// Compute vertical position of the emphasis mark.
	// TextPainter::SetEmphasisMark (core/paint/text_painter.cc:510-550 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) offsets the mark's baseline
	// from the text's:
	//
	//   over:  floor(-baseAscent - annotation ascent - emphDescent)
	//   under: ceil(baseDescent + annotation descent + emphAscent)
	//
	// The annotation ascent and descent are the text item's
	// (text_item->AnnotationMetrics(), :526-532), which layout set
	// (box.AnnotationMetrics): the negated em-height adjustment of the
	// edge, or the reach of the ruby annotation the item is the base of,
	// which the mark then clears. box.Y is the baseline less the integer
	// base ascent, so the over mark baseline is
	// box.Y + floor(-annotation ascent - emphDescent). box.Y + box.Height
	// is the baseline plus the integer base descent, so the under mark
	// baseline is box.Y + box.Height + ceil(annotation descent +
	// emphAscent). DrawText draws with the baseline at the y argument, so
	// emphY is the mark baseline less emphAscent.
	emphY := box.Y + math.Floor(-box.AnnotationMetrics.Ascent-emphDescent) - emphAscent
	if !layer.TextEmphasisOver {
		emphY = box.Y + box.Height + math.Ceil(box.AnnotationMetrics.Descent+emphAscent) - emphAscent
	}

	// Iterate over each character and draw the mark centered above/below it.
	x := box.X
	for _, ch := range text {
		charStr := string(ch)
		charW := r.measureTextStr(charStr, fontID, layer.featureInputs())

		// Skip characters that cannot receive emphasis marks.
		if canReceiveTextEmphasis(ch) {
			markX := x + (charW-markW)/2
			r.drawTextRuns(r.dc, mark, emphFontID, markX, emphY+emphAscent, markInputs)
		}

		x += charW
		if layer.LetterSpacing != 0 {
			x += layer.LetterSpacing
		}
		if ch == ' ' && layer.WordSpacing != 0 {
			x += layer.WordSpacing
		}
	}

	// Restore original text color.
	r.setColor(layer.TextColor)
}

// rotatedInlineOrigin places a rotated run whose buffer is bufW pixels
// wide on the inline axis. It returns the whole-pixel dest Y to blit the
// buffer at and the fraction at which to draw inside it, so the run keeps
// its fractional inline origin as Blink paints it (TextFragmentPainter::
// Paint, core/paint/text_fragment_painter.cc:369-379, :516-522 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A CW run reads top-down from
// start (buffer X u lands at dest Y blitY + u); a CCW run reads bottom-up
// from end (u lands at blitY + bufW - u). The run starts startExt pixels
// into the buffer, after the fraction.
func rotatedInlineOrigin(cw bool, start, end float64, bufW, startExt int) (blitY int, frac float64) {
	if cw {
		return int(math.Floor(start)) - startExt, start - math.Floor(start)
	}
	return int(math.Ceil(end)) - bufW + startExt, math.Ceil(end) - end
}

// rotate90 copies src into dst rotated a quarter turn, clockwise when cw.
// dst is src's height wide and src's width tall.
func rotate90(dst, src *image.RGBA, cw bool) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			if cw {
				dst.SetRGBA(h-1-y, x, c)
			} else {
				dst.SetRGBA(y, w-1-x, c)
			}
		}
	}
}

// drawVerticalEmphasisMarks renders the text-emphasis marks of a text run in
// a vertical writing mode, whose characters have the advances of
// characters. On the central baseline a mark that is an upright character
// (text.IsUprightInMixedVertical), or any mark under text-orientation:
// upright, is drawn upright, as a ruby annotation would be; other marks are
// rotated with the line. Each rotated mark is drawn into its
// own small off-screen RGBA at its fractional inline origin, rotated CW/CCW
// to match the parent's writing mode, and blitted at whole pixels, the way
// the rotated text path paints a ruby annotation
// (`pkg/layout/inline_layout_ruby.go:60-83 @ b555e690`), so the marks land
// where the WPT references' ruby annotations do.
func (r *Renderer) drawVerticalEmphasisMarks(layer *PaintLayer, characters []uprightCluster, box *layout.Box) {
	mark := layer.TextEmphasisMark
	emphFontSize := layout.EmphasisMarkFontSize(layer.FontSize)
	fontPath := r.fontPathForLayer(layer)
	emphFontID := r.openFont(fontPath, emphFontSize)
	if emphFontID < 0 {
		return
	}
	// Those of the font that has the mark's glyph, as in drawTextEmphasis.
	emphAscent, emphDescent := layout.EmphasisMarkAscentAndDescent(r.fontOfLayer(layer), mark, layer.FontSize)
	// The mark is set in the layer's Font too, so it is drawn in that
	// font (Font::GetEmphasisMarkGlyphData shapes the mark,
	// platform/fonts/font.cc:251-257 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	markInputs := fontFeatureInputs{layer: layer}
	markW := r.measureTextStr(mark, emphFontID, markInputs)

	// The buffer's on-screen position comes from Blink's line-relative
	// geometry (sidewaysEmphasisGeometry.screenX) below.

	// The annotation-fragment's WIDTH (advance dimension in horizontal frame,
	// = HEIGHT in screen after sideways rotation) is markW. Its HEIGHT (block
	// dimension in horizontal frame, = WIDTH in screen after rotation) covers
	// the typo ascent + descent of the emphasis font.
	// A slanted mark leans past both ends of its advance
	// (syntheticItalicOverhang).
	slantStart, slantEnd := syntheticItalicOverhang(layer, emphAscent, emphDescent)
	annotW := slantStart + int(math.Ceil(markW)) + slantEnd + 1 // the last column holds the fractional inline origin
	// Match ruby's annotation line-height = annotation-font-size: ceil(ascent+descent)
	// with no safety margin. Adding margin shifts the rotated glyph 1 px left in
	// screen X (the rotation maps the buffer's bottom edge to dest x=0).
	annotH := int(math.Ceil(emphAscent + emphDescent))

	if annotW <= 0 || annotH <= 0 {
		return
	}

	// Each mark is drawn into its own buffer at its fractional inline
	// origin, as the rotated text path draws a run (and so a ruby
	// annotation): the buffer is blitted at whole pixels and the fraction
	// stays inside it. Marks are cached by fraction: in CJK text, where
	// emphasis is common, advances are whole and the fractions repeat.
	markSrc := image.NewRGBA(image.Rect(0, 0, annotW, annotH))
	markDC := r.dc.NewChildContext(markSrc)
	markDC.SetColor(premultipliedRGBA(layer.TextEmphasisColor))
	marks := map[float64]*image.RGBA{}
	rotatedMark := func(inlineFrac float64) *image.RGBA {
		if m, ok := marks[inlineFrac]; ok {
			return m
		}
		clear(markSrc.Pix)
		r.drawTextRuns(markDC, mark, emphFontID, float64(slantStart)+inlineFrac, emphAscent, markInputs)
		m := image.NewRGBA(image.Rect(0, 0, annotH, annotW))
		rotate90(m, markSrc, layer.IsSidewaysRL)
		marks[inlineFrac] = m
		return m
	}

	// The loop-invariant screen X of the mark buffer, from Blink's
	// line-relative geometry (sidewaysEmphasisGeometry.screenX).
	geometry := sidewaysEmphasisGeometry{
		boxLeft: box.X, boxWidth: box.Width,
		under:      !layer.TextEmphasisOver,
		central:    sidewaysEmphasisCentralBaseline(box),
		markAscent: emphAscent, markDescent: emphDescent,
		annotH: annotH,
	}
	// The annotation metric of the fragment's edge on the marks' side, as
	// layout set it. On the central baseline the marks of an item outside
	// a ruby start at its em height (sidewaysEmphasisGeometry.screenX);
	// those of the base of a ruby column, whose metric is not the negated
	// em-height adjustment, start where layout says the column's
	// annotations end, which is the item's FixedAscent or FixedDescent
	// moved by the metric (SetTextEmphasisAnnotationMetrics,
	// core/layout/inline/ruby_utils.cc:920-939 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	switch {
	case geometry.central && geometry.under:
		geometry.emHeight = layout.EmHeightDescent(layer.FontSize, fontPath, true)
		if annotation := box.AnnotationMetrics.Descent; annotation != -layout.EmHeightUnderAdjustment(layer.FontSize, fontPath, true) {
			_, descent := layout.FixedAscentAndDescent(layer.FontSize, fontPath, true)
			geometry.emHeight = descent + annotation
		}
	case geometry.central:
		geometry.emHeight = r.emHeightAscent(layer.FontSize, fontPath, true)
		if annotation := box.AnnotationMetrics.Ascent; annotation != -r.emHeightOverAdjustment(layer.FontSize, fontPath, true) {
			ascent, _ := layout.FixedAscentAndDescent(layer.FontSize, fontPath, true)
			geometry.emHeight = ascent + annotation
		}
	case geometry.under:
		geometry.annotation = box.AnnotationMetrics.Descent
	default:
		geometry.annotation = box.AnnotationMetrics.Ascent
	}
	screenX := geometry.screenX(layer.IsSidewaysRL)
	screenXi := int(math.Round(screenX))

	// drawMark draws one mark, which is markAdvance long, from inline on.
	markAdvance := markW
	drawMark := func(inline float64) {
		// CW marks run top-down from box.Y, CCW marks bottom-up from
		// box.Y + box.Height.
		blitY, frac := rotatedInlineOrigin(layer.IsSidewaysRL, box.Y+inline, box.Y+box.Height-inline, annotW, slantStart)
		r.dc.DrawImage(rotatedMark(frac), screenXi, blitY)
	}
	if geometry.central && ((layer.IsVerticalText && !layer.IsSidewaysRL && !layer.IsSidewaysLR) || strings.ContainsFunc(mark, text.IsUprightInMixedVertical)) {
		// The mark is an upright glyph: its baseline is its own font's
		// vertical origin below the top of its cell, as in the upright
		// loop of drawTextSegment. A mark of several clusters is drawn as
		// one row, on its first cluster's; a mark that shapes to none, on
		// the emphasis font's ascent.
		markAdvance = 0
		markOffsetY := float64(r.dc.GetFontMetrics(emphFontID).Ascent) / 64
		for i, c := range r.fontOfLayer(layer).ShapeUprightVertical(mark, emphFontSize, layer.FontFeatures).Clusters() {
			markAdvance += c.Advance
			if i == 0 {
				markOffsetY = c.OffsetY
			}
		}
		markX := screenX + max(0, layout.CentralBaselineUnderSide(float64(annotH))-markW/2)
		drawMark = func(inline float64) {
			r.setColor(layer.TextEmphasisColor)
			r.drawTextStr(mark, emphFontID, markX, box.Y+inline+markOffsetY, markInputs)
			r.setColor(layer.TextColor)
		}
	}

	// A mark is centered over each character that takes one, as a ruby
	// annotation is over its base.
	inline := 0.0
	for _, c := range characters {
		if ch, _ := utf8.DecodeRuneInString(c.text); canReceiveTextEmphasis(ch) {
			drawMark(inline + (c.advance-markAdvance)/2)
		}
		inline += c.advance
	}
}

// smallCapsScale is the ratio of the small-caps glyph size to the normal size.
// Blink uses ~0.7; CSS Fonts Level 4 suggests using the font's x-height/cap-height
// ratio when available, but synthesis typically uses 0.7–0.8.
const smallCapsScale = 0.7

// drawTextSmallCaps renders text with font-variant-caps: small-caps or all-small-caps.
// Lowercase letters (and for all-small-caps, uppercase too) are drawn as uppercase
// glyphs at a reduced font size.  The baseline remains aligned with the normal text.
func (r *Renderer) drawTextSmallCaps(layer *PaintLayer, text string, box *layout.Box, fontPath string, fontID int32, ascent float64) {
	allSmall := layer.FontVariantCaps == "all-small-caps"

	// Open a second font at the reduced size for small-cap glyphs.
	smallSize := math.Round(layer.FontSize * smallCapsScale)
	if smallSize < 1 {
		smallSize = 1
	}
	smallFontID := r.openFont(fontPath, smallSize)
	if smallFontID < 0 {
		smallFontID = fontID // fallback: draw at normal size
	}
	smallMetrics := r.dc.GetFontMetrics(smallFontID)
	smallAscent := float64(smallMetrics.Ascent) / 64.0

	baselineY := box.Y + ascent
	x := box.X

	for _, ch := range text {
		s := string(ch)

		// Determine if this character should be drawn as a small cap.
		isSmallCap := false
		drawStr := s
		if allSmall {
			// all-small-caps: both upper and lowercase become small caps.
			if unicode.IsLetter(ch) {
				isSmallCap = true
				drawStr = strings.ToUpper(s)
			}
		} else {
			// small-caps: only lowercase letters become small caps.
			if unicode.IsLower(ch) {
				isSmallCap = true
				drawStr = strings.ToUpper(s)
			}
		}

		if isSmallCap {
			// Draw uppercase glyph at reduced size, baseline-aligned.
			// The small font has a smaller ascent; shift down so baselines match.
			smallBaselineY := baselineY + (ascent - smallAscent)
			r.drawTextStr(drawStr, smallFontID, x, smallBaselineY, layer.featureInputs())
			charW := r.measureTextStr(drawStr, smallFontID, layer.featureInputs())
			x += charW
		} else {
			// Draw at normal size.
			r.drawTextStr(drawStr, fontID, x, baselineY, layer.featureInputs())
			charW := r.measureTextStr(drawStr, fontID, layer.featureInputs())
			x += charW
		}

		// Apply letter-spacing after each character.
		x += layer.LetterSpacing
		if ch == ' ' {
			x += layer.WordSpacing
		}
	}
}

// tabStopIntervalPx computes the tab stop interval in pixels for layer:
// tab-size as an explicit length uses that length directly; tab-size as a
// bare number is that many space-character widths (CSS Text 3 §4.2).
// Factored out of drawTextWithTabs so measureSegmentVisualWidthWithTabs
// (the ::selection highlight-rect sizing path) computes the SAME interval
// rather than re-deriving it and risking drift (CLAUDE.md §4 dedup).
func (r *Renderer) tabStopIntervalPx(layer *PaintLayer, fontID int32) float64 {
	tabSizeVal := layer.TabSize
	var tabStopPx float64
	if layer.TabSizeIsLength {
		tabStopPx = tabSizeVal
	} else {
		spaceW := r.measureTextStr(" ", fontID, layer.featureInputs())
		if spaceW <= 0 {
			spaceW = layer.FontSize
		}
		tabStopPx = tabSizeVal * spaceW
	}
	if tabStopPx <= 0 {
		tabStopPx = layer.FontSize * 8
	}
	return tabStopPx
}

// tabAdvance returns the width a tab character occupies: the distance from
// posFromLineStart forward to the next tab stop, or a full tabStopPx when
// already exactly on one. Shared by drawTextWithTabs and
// measureSegmentVisualWidthWithTabs so the painted glyph advance and the
// ::selection highlight-rect width stay identical (CLAUDE.md §4 dedup).
func tabAdvance(posFromLineStart, tabStopPx float64) float64 {
	rem := math.Mod(posFromLineStart, tabStopPx)
	if rem < 1e-9 {
		return tabStopPx
	}
	return tabStopPx - rem
}

// lineStartX finds the line start (containing block's content-area left
// edge) for box: the nearest ancestor with a Style, per CSS Text 3 §4.2's
// "tab stops are measured from the line's start" rule. Factored out of
// drawTextWithTabs for the same dedup reason as tabStopIntervalPx.
func lineStartX(box *layout.Box) float64 {
	lineStart := box.X
	for p := box.Parent; p != nil; p = p.Parent {
		if p.Style != nil {
			return p.X + p.Padding.Left + p.Border.Left
		}
	}
	return lineStart
}

// measureSegmentVisualWidthWithTabs is measureSegmentVisualWidth's tab-
// aware counterpart: text containing a tab character expands each tab to
// its tab stop (CSS Text 3 §4.2), exactly mirroring drawTextWithTabs'
// advance math, so the ::selection highlight rect covers the SAME width
// the glyphs (or, for a bare tab, the expanded blank run) actually occupy
// — plain measureSegmentVisualWidth measures "\t" as an ordinary glyph
// advance (a few px), which left the highlight rect far narrower than the
// real tab-stop-wide gap (active-selection-063.html: a lone tab's
// highlight covered ~1 character cell instead of the full 4-character
// tab-size span). segBox supplies X/Parent for the line-start-relative
// tab-stop phase calculation; only the FINAL trailing tab-stop expansion
// after the last non-tab segment is included (matching
// measureSegmentVisualWidth's no-trailing-gap contract — there is no
// "next character" to leave a gap before when this is the last/only
// segment, which is the only shape LOU-344's target tests exercise).
func (r *Renderer) measureSegmentVisualWidthWithTabs(segBox *layout.Box, fontID int32, layer *PaintLayer) float64 {
	return r.measureTabAwareAdvance(segBox.Text, segBox, fontID, layer, false)
}

// measureSegmentAdvanceWithTabs is measureSegmentVisualWidthWithTabs'
// counterpart for prefix positioning: measures the tab-aware advance of
// text (typically box.Text[:n], everything BEFORE a later segment) so a
// segment positioned after a tab lands at the tab-stop-expanded X, not the
// tab's raw (much narrower) glyph advance — drawText's prefix-positioning
// call previously used the plain (non-tab-aware) measureSegmentAdvance
// unconditionally, which mispositioned any segment following a tab even
// though the SELECTED segment's own width was already tab-stop-correct
// (CodeRabbit review, LOU-344 PR #148).
func (r *Renderer) measureSegmentAdvanceWithTabs(text string, refBox *layout.Box, fontID int32, layer *PaintLayer) float64 {
	return r.measureTabAwareAdvance(text, refBox, fontID, layer, true)
}

// measureTabAwareAdvance is the shared implementation behind
// measureSegmentVisualWidthWithTabs (text == refBox.Text, the selected
// segment's own already-sliced box, refBox.X is where THAT segment starts)
// and measureSegmentAdvanceWithTabs (text is a PREFIX of the original,
// un-sliced box.Text, so refBox must be the ORIGINAL box — refBox.X is
// where the prefix starts, i.e. the line's text-run start). Either way
// refBox.X anchors the tab-stop phase calculation relative to the line
// start; only Parent/X are read, never refBox.Text itself. The text between
// the tabs advances as measureSegmentAdvanceTrailing has it, includeTrailing
// saying whether the last character of text keeps its spacing. A vertical
// line's tabs are painted as characters, with no tab stop (drawTextWithTabs
// is the horizontal painter's), and measure as such.
func (r *Renderer) measureTabAwareAdvance(text string, refBox *layout.Box, fontID int32, layer *PaintLayer, includeTrailing bool) float64 {
	if layer.IsVerticalText || !strings.Contains(text, "\t") {
		return r.measureSegmentAdvanceTrailing(text, fontID, layer, includeTrailing)
	}
	tabStopPx := r.tabStopIntervalPx(layer, fontID)
	startX := lineStartX(refBox)
	posFromLineStart := refBox.X - startX
	total := 0.0
	segments := strings.Split(text, "\t")
	for i, seg := range segments {
		if seg != "" {
			segW := r.measureSegmentAdvanceTrailing(seg, fontID, layer, includeTrailing || i < len(segments)-1)
			total += segW
			posFromLineStart += segW
		}
		if i < len(segments)-1 {
			tabW := tabAdvance(posFromLineStart, tabStopPx)
			total += tabW
			posFromLineStart += tabW
		}
	}
	return total
}

// drawTextWithTabs renders text containing tab characters. Tab characters
// advance to the next tab stop without drawing a glyph. Tab stops are at
// multiples of (tab-size × space-width) or (tab-size in px) from the line
// start (containing block's content edge).
func (r *Renderer) drawTextWithTabs(layer *PaintLayer, text string, box *layout.Box, fontID int32, ascent float64) {
	tabStopPx := r.tabStopIntervalPx(layer, fontID)

	// Position within the line, measured from line start.
	posFromLineStart := box.X - lineStartX(box)
	x := box.X
	baselineY := box.Y + ascent

	segments := strings.Split(text, "\t")
	for i, seg := range segments {
		if seg != "" {
			if layer.LetterSpacing != 0 {
				for _, ch := range seg {
					r.drawTextStr(string(ch), fontID, x, baselineY, layer.featureInputs())
					charW := r.measureTextStr(string(ch), fontID, layer.featureInputs())
					x += charW + layer.LetterSpacing
					posFromLineStart += charW + layer.LetterSpacing
					if ch == ' ' {
						x += layer.WordSpacing
						posFromLineStart += layer.WordSpacing
					}
				}
			} else {
				r.drawTextStr(seg, fontID, x, baselineY, layer.featureInputs())
				segW := r.measureTextStr(seg, fontID, layer.featureInputs())
				if layer.WordSpacing != 0 {
					segW += layer.WordSpacing * float64(strings.Count(seg, " "))
				}
				x += segW
				posFromLineStart += segW
			}
		}
		// After each segment except the last, advance to next tab stop.
		if i < len(segments)-1 {
			tabW := tabAdvance(posFromLineStart, tabStopPx)
			x += tabW
			posFromLineStart += tabW
		}
	}
}

// drawTextShadows paints text shadows behind the actual text glyphs.
// Shadows are painted in reverse declaration order (last declared = behind).
func (r *Renderer) drawTextShadows(layer *PaintLayer, text string, box *layout.Box, fontID int32, ascent float64) {
	for i := len(layer.TextShadows) - 1; i >= 0; i-- {
		shadow := layer.TextShadows[i]
		if shadow.Blur > 0 {
			r.drawBlurredTextShadow(layer, text, box, fontID, ascent, shadow)
		} else {
			// No blur: just draw text at offset position with shadow color.
			r.setColor(shadow.Color)
			r.drawTextStrWithSpacing(text, fontID, box.X+shadow.OffsetX, box.Y+ascent+shadow.OffsetY, layer)
		}
	}
	// Restore text color for actual text drawing.
	r.setColor(layer.TextColor)
}

// drawBlurredTextShadow renders a single text shadow with Gaussian-like blur
// by drawing text into an offscreen buffer, applying box blur, then compositing.
func (r *Renderer) drawBlurredTextShadow(layer *PaintLayer, text string, box *layout.Box, fontID int32, ascent float64, shadow css.TextShadow) {
	// Measure text to determine buffer size: up to the end of the last
	// glyph, which a negative letter-spacing after it does not cut.
	textWidth := r.measureSegmentVisualWidth(text, fontID, layer)
	metrics := r.dc.GetFontMetrics(fontID)
	textHeight := float64(metrics.Ascent-metrics.Descent) / 64.0

	sigma := shadow.Blur / 2
	extend := math.Ceil(sigma * 3)

	slantStart, slantEnd := syntheticItalicOverhang(layer, ascent, textHeight-ascent)
	extendStart := extend + float64(slantStart)
	bw := int(math.Ceil(textWidth+2*extend)) + slantStart + slantEnd
	bh := int(math.Ceil(textHeight + 2*extend))
	if bw <= 0 || bh <= 0 || bw > 2000 || bh > 2000 {
		// Fallback: draw without blur.
		r.setColor(shadow.Color)
		r.drawTextStrWithSpacing(text, fontID, box.X+shadow.OffsetX, box.Y+ascent+shadow.OffsetY, layer)
		return
	}

	// Render text into offscreen buffer.
	buf := image.NewRGBA(image.Rect(0, 0, bw, bh))
	childDC := r.dc.NewChildContext(buf)
	childDC.SetColor(premultipliedRGBA(shadow.Color))
	r.drawTextRunsWithSpacing(childDC, text, fontID, extendStart, extend+ascent, layer)

	// Apply 3-pass box blur (approximates Gaussian blur).
	blurRadius := int(math.Round(sigma))
	gaussianBlur3Box(buf, blurRadius)

	// Composite back at shadow offset position.
	dx := int(math.Round(box.X + shadow.OffsetX - extendStart))
	dy := int(math.Round(box.Y + shadow.OffsetY - extend))
	r.dc.DrawImage(buf, dx, dy)
}

// emphasisPunctuationException returns true if the rune is in the explicit
// allow-list of "symbol-like" punctuation that may receive text-emphasis marks.
// This list mirrors Blink's Character::CanReceiveTextEmphasis exception switch,
// verified against Chromium @ 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
// The 23 code points are: # % & @ § ¶ ‰ ‱ ⁊ ⁋ ⁓ 〽 and their fullwidth/small
// variants (NFKD-equivalent sets); hardcoding avoids a runtime normalization
// dependency and matches Blink's structure.
func emphasisPunctuationException(r rune) bool {
	switch r {
	case 0x0023, // #, NUMBER SIGN
		0x0025, // %, PERCENT SIGN
		0x0026, // &, AMPERSAND
		0x0040, // @, COMMERCIAL AT
		0x00A7, // §, SECTION SIGN
		0x00B6, // ¶, PILCROW
		0x0609, // ARABIC-INDIC PER MILLE SIGN
		0x060A, // ARABIC-INDIC PER TEN THOUSAND SIGN
		0x066A, // ARABIC PERCENT SIGN
		0x2030, // ‰, PER MILLE SIGN
		0x2031, // ‱, PER TEN THOUSAND SIGN
		0x204A, // ⁊, TIRONIAN SIGN ET
		0x204B, // ⁋, REVERSED PILCROW
		0x2053, // ⁓, SWUNG DASH
		0x303D, // 〽, PART ALTERNATION MARK
		0xFE5F, // ﹟, SMALL NUMBER SIGN
		0xFE60, // ﹠, SMALL AMPERSAND
		0xFE6A, // ﹪, SMALL PERCENT SIGN
		0xFE6B, // ﹫, SMALL COMMERCIAL AT
		0xFF03, // ＃, FULLWIDTH NUMBER SIGN
		0xFF05, // ％, FULLWIDTH PERCENT SIGN
		0xFF06, // ＆, FULLWIDTH AMPERSAND
		0xFF20: // ＠, FULLWIDTH COMMERCIAL AT
		return true
	}
	return false
}

// canReceiveTextEmphasis reports whether a character may receive text-emphasis
// marks. Mirrors Blink's Character::CanReceiveTextEmphasis @ character.cc
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f, implementing CSS Text Decor L3/L4
// emphasis skip rules: suppress marks over whitespace, control, format,
// NotAssigned, and punctuation — except the 23-codepoint symbol-like exception list.
func canReceiveTextEmphasis(r rune) bool {
	// Skip whitespace (covers Zs, Zl U+2028, Zp U+2029, and ASCII controls
	// via Go's unicode.IsSpace), control (Cc), format (Cf), and unassigned (Cn).
	if unicode.IsSpace(r) ||
		unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Cn, r) {
		return false
	}
	// Skip punctuation, unless it's a symbol-like exception.
	if unicode.IsPunct(r) {
		return emphasisPunctuationException(r)
	}
	return true
}

// isDecorationSkipSpace reports whether text-decoration-skip-spaces skips
// ch (IsDecorationSkipSpace, core/paint/text_fragment_painter.cc:125-130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): ASCII space, or a Unicode space
// separator.
func isDecorationSkipSpace(ch rune) bool {
	return text.IsASCIISpace(ch) || unicode.Is(unicode.Zs, ch)
}

// spaceSkipWidths is how much text-decoration-skip-spaces takes off a text
// fragment's decorations at line-left (start) and at line-right (end)
// (SpaceSkipWidths, core/paint/text_fragment_painter.cc:132-135 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type spaceSkipWidths struct{ start, end float64 }

// trim takes the widths off the decoration extent [start, end].
func (w spaceSkipWidths) trim(start, end float64) (float64, float64) {
	return start + w.start, end - w.end
}

// ofPart is what the part [from, to] of a fragment size long loses of the
// widths taken off the fragment's ends.
func (w spaceSkipWidths) ofPart(from, to, size float64) spaceSkipWidths {
	return spaceSkipWidths{
		start: max(w.start-from, 0),
		end:   max(w.end-(size-to), 0),
	}
}

// computeSpaceSkipWidths returns the widths to skip of the fragment of
// layer: its leading spaces' if only spaces lie between it and line-left,
// and its trailing spaces' if only spaces lie between it and line-right
// (TextFragmentPainter::Paint's is_first_text_on_line and
// is_last_text_on_line, core/paint/text_fragment_painter.cc:541-615, and
// ComputeSpaceSkipWidths, :188-224, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). As there, the leading spaces
// are the logical ones, at line-left even where they are at the other end of
// a right-to-left fragment. text-decoration-skip-spaces: all skips only what
// start end does: the spaces inside a line and the letter-spacing at its end
// stay decorated.
func (r *Renderer) computeSpaceSkipWidths(layer *PaintLayer) spaceSkipWidths {
	var widths spaceSkipWidths
	box := layer.Box
	if box.Style == nil || !layer.hasTextDecoration() {
		return widths
	}
	skip := box.Style.GetTextDecorationSkipSpaces()
	if !skip.SkipStart && !skip.SkipEnd {
		return widths
	}
	str := layer.drawnText()
	// The text is str[:leading], then neither kind, then str[trailing:].
	leading := len(str) - len(strings.TrimLeftFunc(str, isDecorationSkipSpace))
	trailing := len(strings.TrimRightFunc(str, isDecorationSkipSpace))
	if leading == 0 && trailing == len(str) {
		return widths
	}
	line := containingLineBox(box)
	if line == nil {
		return widths
	}
	atLineLeft, atLineRight := r.spaceSkipLineEnds(line, box)
	atLineLeft = atLineLeft && skip.SkipStart
	atLineRight = atLineRight && skip.SkipEnd
	if !atLineLeft && !atLineRight {
		return widths
	}
	fontID := r.fontIDForLayer(layer)
	if fontID < 0 {
		return widths
	}
	// The widths of the spaces at the visual text's two ends, all of the
	// fragment's inline size when it holds nothing else.
	left, right := layer.decorationInlineSize(), layer.decorationInlineSize()
	if leading < len(str) {
		advanceTo := func(end int) float64 {
			return r.measureSegmentAdvanceWithTabs(str[:end], box, fontID, layer)
		}
		left, right = 0, 0
		if leading > 0 {
			// Where the first other character starts, as
			// LineLeftAndRightForOffsets reads it from the shaped item:
			// after any kerning between it and the space before it.
			_, size := utf8.DecodeRuneInString(str[leading:])
			next := leading + size
			left = advanceTo(next) - r.measureSegmentAdvance(str[leading:next], fontID, layer)
		}
		if trailing < len(str) {
			right = max(advanceTo(len(str))-advanceTo(trailing), 0)
		}
	}
	// The logical leading spaces are at the visual end of a right-to-left
	// fragment.
	if layout.DirectionFromLevel(box.BidiLevel) == layout.DirectionRTL {
		left, right = right, left
	}
	if atLineLeft {
		widths.start = left
	}
	if atLineRight {
		widths.end = right
	}
	return widths
}

// spaceSkipLineEnds reports whether Blink's cursor, walking the inline leaves
// from textBox to line-left and to line-right, meets none but text of skip
// spaces alone (InlineCursor::MoveToPreviousInlineLeaf and
// MoveToNextInlineLeaf, core/layout/inline/inline_cursor.cc:1174-1260, and
// the walks over them, core/paint/text_fragment_painter.cc:548-590, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An atomic inline is no text.
// The line's items come first and then those of the ruby annotations, each an
// item list of its own (FragmentItemsBuilder::AddLine,
// core/layout/inline/fragment_items_builder.cc:129-180 @ same SHA). From
// inside an inline box fragment the walk is of that box's items alone
// (spaceSkipScope), and, as Chrome 159 does, from inside an annotation of
// that annotation's.
func (r *Renderer) spaceSkipLineEnds(line, textBox *layout.Box) (left, right bool) {
	at := slices.Index(line.Children, textBox)
	block := containingLayoutNode(textBox)
	if at < 0 || block == nil {
		return false, false
	}
	scope := r.spaceSkipScope(line, textBox, block)
	// stops reports whether the walk ends at item: an inline leaf in scope
	// that is not text of skip spaces.
	stops := func(item *layout.Box) bool {
		if isTextFragment(item) && strings.TrimLeftFunc(item.Text, isDecorationSkipSpace) == "" {
			return false
		}
		if item.IsHiddenForPaint || item.IsEllipsis || isFirstLineBand(item, block) ||
			isInlineBoxFragment(item) || isFloat(item) || isOutOfFlow(item) {
			return false // no inline leaf
		}
		return scope == nil || isInclusiveAncestor(scope, item.Node)
	}
	// rubyTextOf returns the ruby annotation box is in, or nil.
	rubyTextOf := func(box *layout.Box) *html.Node {
		for n := box.Node; n != nil && n != block.DOMNode; n = html.LayoutTreeBuilderTraversalParent(n) {
			if node := r.inlineElementNodes(block)[n]; node != nil && node.Style() != nil && node.Style().IsInlineRubyText() {
				return n
			}
		}
		return nil
	}
	own := rubyTextOf(textBox)
	// stopsBeside is stops in the item list of textBox.
	stopsBeside := func(item *layout.Box) bool {
		return stops(item) && rubyTextOf(item) == own
	}
	left = !slices.ContainsFunc(line.Children[:at], stopsBeside)
	right = !slices.ContainsFunc(line.Children[at+1:], stopsBeside)
	if right && scope == nil && own == nil {
		// The annotations follow the line's own items.
		right = !slices.ContainsFunc(line.Children, func(item *layout.Box) bool {
			return stops(item) && rubyTextOf(item) != nil
		})
	}
	return left, right
}

// spaceSkipScope returns the inline box whose items Blink's cursor walks
// from textBox (an inline box fragment's InlineCursor::CursorForDescendants),
// the nearest one around it below block, or nil when the cursor walks the
// whole line, as it does through culled inlines. The boxes are those with a
// fragment on line, and those Blink makes one for where louis14 makes none
// (hasBoxFragmentInBlink).
func (r *Renderer) spaceSkipScope(line, textBox *layout.Box, block *layout.LayoutInputNode) *html.Node {
	for n := textBox.Node; n != nil && n != block.DOMNode; n = html.LayoutTreeBuilderTraversalParent(n) {
		if slices.ContainsFunc(line.Children, func(c *layout.Box) bool { return c.Node == n && isInlineBoxFragment(c) }) {
			return n
		}
		if node := r.inlineElementNodes(block)[n]; node != nil && hasBoxFragmentInBlink(node) {
			return n
		}
	}
	return nil
}

// inlineElementNodes returns the layout node of each element of block's
// inline formatting context, made once a paint: every text box of a
// paragraph asks.
func (r *Renderer) inlineElementNodes(block *layout.LayoutInputNode) map[*html.Node]*layout.LayoutInputNode {
	if nodes, ok := r.inlineNodesBelow[block]; ok {
		return nodes
	}
	nodes := map[*html.Node]*layout.LayoutInputNode{}
	var add func(*layout.LayoutInputNode)
	add = func(parent *layout.LayoutInputNode) {
		for _, child := range parent.Children() {
			if child.DOMNode != nil && nodes[child.DOMNode] == nil {
				nodes[child.DOMNode] = child
			}
			// What a block or an atomic inline holds is no part of it.
			if child.IsAnonymous() || layout.IsLayoutInline(child.Style(), child.DOMNode) {
				add(child)
			}
		}
	}
	add(block)
	if r.inlineNodesBelow == nil {
		r.inlineNodesBelow = map[*layout.LayoutInputNode]map[*html.Node]*layout.LayoutInputNode{}
	}
	r.inlineNodesBelow[block] = nodes
	return nodes
}

// hasBoxFragmentInBlink reports whether Blink gives the inline node a box
// fragment for something louis14, with nothing of it to paint, makes none
// for: its padding or margin
// (LayoutInline::ComputeInitialShouldCreateBoxFragment,
// core/layout/layout_inline.cc:179-227), a block or an atomic inline in it
// (InlineItemsBuilder's AppendBlockInInline and AppendAtomicInline), or an
// inline in it with a margin, a vertical-align or a font of another height,
// as a ruby annotation has (BoxInfo::ShouldCreateBoxFragmentForChild),
// core/layout/inline/inline_items_builder.cc:256-281 and :1285-1337, @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Blink compares the fonts'
// ascents and descents (GetFontHeight, :249), this their sums.
func hasBoxFragmentInBlink(node *layout.LayoutInputNode) bool {
	style := node.Style()
	if style == nil {
		return false
	}
	if hasMargin(style) || hasPadding(style) {
		return true
	}
	return slices.ContainsFunc(node.Children(), func(child *layout.LayoutInputNode) bool {
		childStyle := child.Style()
		if child.IsText() || childStyle == nil || childStyle.GetDisplay() == css.DisplayNone ||
			child.IsFloatingOrOutOfFlowPositioned() || child.TagName() == "br" || child.TagName() == "wbr" {
			return false
		}
		if !layout.IsLayoutInline(childStyle, child.DOMNode) {
			return true // an atomic inline or a block
		}
		if hasMargin(childStyle) || childStyle.GetVerticalAlign() != css.VerticalAlignBaseline {
			return true
		}
		view := node.DocumentElement().LayoutView()
		return view != nil && view.PrimaryFontHeight(childStyle) != view.PrimaryFontHeight(style)
	})
}

// hasMargin reports that a margin of style is non-zero, a percentage
// included, or auto, on some side (ComputedStyle::MayHaveMargin, which the
// SetMargin* setters set, core/style/computed_style.h:3344-3373 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasMargin(style *css.Style) bool {
	margin := style.GetMargin()
	// Any percentage base but zero tells a zero percentage from another.
	return margin.AutoTop || margin.AutoRight || margin.AutoBottom || margin.AutoLeft ||
		style.GetAllMarginsForWidth(100) != (css.BoxEdge{})
}

// hasPadding is hasMargin for padding (MayHavePadding, :3423-3453).
func hasPadding(style *css.Style) bool {
	return style.GetPaddingForWidth(100) != (css.BoxEdge{})
}

// isFirstLineBand reports whether box is the ::first-line background of a
// line of block: a box of no element, which is no item in Blink.
func isFirstLineBand(box *layout.Box, block *layout.LayoutInputNode) bool {
	return box.Node == nil && box.Style != nil && box.Style == block.FirstLineStyle
}

// drawTextDecoration renders underline, overline, or line-through decoration
// lines for non-vertical, non-sideways text.
//
// CSS Text Decor 3 §2: a text run paints every AppliedTextDecoration on its
// accumulated vector (one per ancestor that established a decoration). When
// the vector is empty, the legacy single-decoration fallback below paints —
// used for anonymous boxes synthesized without a cascade pass.
//
// skip is what text-decoration-skip-spaces takes off the lines' ends
// (computeSpaceSkipWidths). onlyLineThrough controls the paint phase (see
// drawOneAppliedTextDecoration).
func (r *Renderer) drawTextDecoration(layer *PaintLayer, text string, box *layout.Box, fontID int32, ascent float64, skip spaceSkipWidths, onlyLineThrough bool) {
	// Fast path when there are no accumulated decorations and no legacy entry.
	if !layer.hasTextDecoration() {
		return
	}

	metrics := r.dc.GetFontMetrics(fontID)
	descent := float64(metrics.Descent) / 64.0
	// The lines span the fragment's laid-out inline size
	// (PaintLayer.decorationInlineSize).
	inlineSize := layer.decorationInlineSize()

	if len(layer.AppliedTextDecorations) > 0 {
		info := newTextDecorationInfo(box, inlineSize, layer.FontSize, ascent, descent, r.usedFontUnderlineThickness(layer))
		// CSS Text Decor 4 §1.1.5 text-decoration-skip-ink: when `auto`
		// (default), the under/overline is interrupted where it crosses a
		// glyph's ink bounding box.
		//
		// IMPLEMENTATION SCOPE — louis14 today does not have per-glyph ink
		// bounding boxes; the closest stand-in is the per-character advance,
		// which is correct ONLY for Ahem (1em-square solid glyphs where
		// advance ≡ ink). For real fonts (Liberation, Atkinson, …) the
		// advance is a broad superset of the ink — applying skip-ink on
		// advance over-skips and regresses text-decoration-inset-*, text-
		// decoration-skip-spaces-*, and text-underline-position-* tests whose
		// Blink-generated references show uninterrupted underlines (Blink's
		// skip-ink uses real ink bboxes and doesn't fire there). Until a
		// glyph-ink-bbox API ships through textshape, gate skip-ink on
		// `FontAhem` so it stays a no-op for real fonts and matches the
		// Blink references on those.
		glyphs := r.skipInkGlyphs(layer, text, fontID, box.X)
		for _, td := range layer.AppliedTextDecorations {
			r.drawOneAppliedTextDecoration(td, info, box, inlineSize, skip, glyphs, onlyLineThrough)
		}
		return
	}

	// Legacy fallback (anonymous boxes / synthetic styles). Same rect-top
	// semantics as drawOneAppliedTextDecoration above — see the paintLine
	// comments there for the contract: rectTop for solid, centerY for
	// non-solid.
	r.setColor(layer.TextDecorationColor)
	r.dc.SetLineWidth(layer.TextDecorationThickness)

	thickness := layer.TextDecorationThickness

	var rectTop, centerY, wavyOffset float64
	switch layer.TextDecoration {
	case css.TextDecorationUnderline:
		if onlyLineThrough {
			return
		}
		// text-underline-offset:0 / position:auto sits at the alphabetic baseline
		// (box.Y+ascent), no descent gap — matching computeUnderlineZeroPosition
		// and the spec (CSS Text Decor 4 §line-offset-zero). The pre-port
		// descent*0.25 term here was a stale relic; it leaked the underline below
		// the glyph and broke text-underline-offset-zero-position.html (LOU-333).
		//
		// Rounded to the integer pixel grid like drawOneAppliedTextDecoration's
		// lineY (its "aligns with the rounded baseline" comment): an
		// unrounded fractional ascent (e.g. font-size: 300%) lands the
		// 1px-thick rect straddling a pixel boundary, which the
		// antialiased rasterizer spreads across two rows instead of one —
		// a 1px-too-tall underline.
		centerY = math.Round(box.Y + ascent + layer.TextUnderlineOffset)
		rectTop = centerY // already Blink's paint_underline_offset (rect TOP)
		wavyOffset = doubleOffsetFromThickness(thickness)
	case css.TextDecorationOverline:
		if onlyLineThrough {
			return
		}
		centerY = box.Y
		rectTop = centerY - thickness // overline rect grows UPWARD from TextTop
		wavyOffset = -doubleOffsetFromThickness(thickness)
	case css.TextDecorationLineThrough:
		if !onlyLineThrough {
			return
		}
		centerY = box.Y + ascent*0.65
		rectTop = centerY - thickness/2 // the solid line is centered on centerY
	default:
		return
	}

	legacyXStart, legacyXEnd := skip.trim(box.X, box.X+inlineSize)
	if legacyXEnd <= legacyXStart {
		return
	}
	if st, ok := decorationStrokeStyle(layer.TextDecorationStyle); ok {
		r.drawLineAsStroke(legacyXStart, rectTop, legacyXEnd-legacyXStart, thickness, st, nil)
		return
	}
	switch layer.TextDecorationStyle {
	case "double":
		r.drawDoubleLine(legacyXStart, centerY, legacyXEnd, centerY, thickness)
	case "wavy":
		r.drawWavyLine(legacyXStart, rectTop, legacyXEnd-legacyXStart, thickness, wavyOffset, nil)
	default: // "solid"
		r.drawLineAsRect(legacyXStart, rectTop, legacyXEnd-legacyXStart, thickness)
	}
}

// drawOneAppliedTextDecoration paints a single AppliedTextDecoration entry on a
// text run. Geometry (resolved thickness + per-line Y) comes from the shared
// textDecorationInfo built by drawTextDecoration. Mirrors one iteration of
// Blink's `TextDecorationInfo` paint loop (core/paint/text_decoration_info.cc
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
//
// applyDecorationInset applies text-decoration-inset to an already-positioned
// decoration extent [start, end], returning the adjusted [start, end].
//
// It handles the HasDecoratingBox × RTL × IsFirst/IsLastFragment matrix:
//   - HasDecoratingBox: inset is applied only at the actual box edges (first/
//     last fragment flags) so interior line-break boundaries are untouched.
//   - Bare path: inset is applied unconditionally to both edges.
//   - RTL: InlineStart trims the physical END; InlineEnd trims (or extends,
//     when negative) the physical START — opposite of the LTR convention.
func applyDecorationInset(start, end float64, td css.AppliedTextDecoration, isRTL bool) (float64, float64) {
	if td.HasDecoratingBox {
		if isRTL {
			if td.IsFirstFragment {
				end -= td.Inset.InlineStart // trim right
			}
			if td.IsLastFragment {
				start += td.Inset.InlineEnd // extend left
			}
		} else {
			if td.IsFirstFragment {
				start += td.Inset.InlineStart // trim left
			}
			if td.IsLastFragment {
				end -= td.Inset.InlineEnd // extend right
			}
		}
	} else {
		if isRTL {
			start += td.Inset.InlineEnd // negative InlineEnd → extends left
			end -= td.Inset.InlineStart
		} else {
			start += td.Inset.InlineStart
			end -= td.Inset.InlineEnd
		}
	}
	return start, end
}

// computeDecorationExtent returns the logical (physical-axis) start and end of
// the decoration line, with text-decoration-inset applied.
//   - HasDecoratingBox: the extent spans the layout-stamped decorating-box width.
//   - Bare (single-fragment fallback): the extent spans [boxX, boxX+inlineSize].
//
// Inset adjustment is delegated to applyDecorationInset.
func computeDecorationExtent(td css.AppliedTextDecoration, isRTL bool, boxX, inlineSize float64) (logicalStart, logicalEnd float64) {
	if td.HasDecoratingBox {
		logicalStart = boxX + td.DecoratingBoxOffsetX
		logicalEnd = logicalStart + td.DecoratingBoxWidth
	} else {
		logicalStart = boxX
		logicalEnd = boxX + inlineSize
	}
	return applyDecorationInset(logicalStart, logicalEnd, td, isRTL)
}

// clampDecorationBounds clamps the painting extent to the fragment's physical
// boundary for the HasDecoratingBox case. Both sides of an interior joint
// (JoinedAtLeft / JoinedAtRight: the neighbouring fragment touches this one)
// snap up to the same whole pixel, so the joint pixel is painted once, fully,
// by the earlier fragment: neither double-covered nor left as a seam. An
// interior edge beside a gap (padding, margin, border) stays where the
// fragment ends, as Chrome paints nothing in the gap. The
// snap is a louis14 stand-in (no Blink analog): Blink paints each fragment's stretch
// from its unsnapped origin (TextDecorationInfo local_origin_ / width_,
// text_decoration_info.cc:125-145 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose joints land on whole
// pixels when advances are rounded (SkiaTextMetrics without subpixel
// positioning, platform/fonts/skia/skia_text_metrics.cc:32-33, 57-71).
// Dropping it waits on that text-metrics port (LOU-662).
//
// The inline-start edge (physical left for LTR, physical right for RTL) is NOT
// clamped on the first fragment, and the inline-end edge (physical right for
// LTR, physical left for RTL) is NOT clamped on the last fragment, because a
// negative inset legitimately extends the decoration past those edges.
//
// RTL flips which physical edge is "inline-start" vs "inline-end":
//
//	LTR: inline-start = physical LEFT  (IsFirstFragment), inline-end = RIGHT (IsLastFragment)
//	RTL: inline-start = physical RIGHT (IsFirstFragment), inline-end = LEFT  (IsLastFragment)
//
// The flags follow the box across lines but the fragments of one line in
// visual order, so under RTL the swap frees the edges of a line's end
// fragments that face its interior, and each paints over its neighbours.
// Where the text skips spaces, which that would cover, only an edge of the
// decorating box stays free.
//
// The extent collapsed where the returned xEnd <= xStart.
func clampDecorationBounds(logicalStart, logicalEnd float64, td css.AppliedTextDecoration, box *layout.Box, inlineSize float64) (xStart, xEnd float64) {
	xStart, xEnd = logicalStart, logicalEnd
	if td.HasDecoratingBox {
		// first/last track which fragment edge is free from clamping.
		// RTL swaps inline-start (physical right) and inline-end (physical left),
		// so the free-left and free-right fragment flags are exchanged.
		first, last := td.IsFirstFragment, td.IsLastFragment
		if td.SourceStyle != nil && td.SourceStyle.GetDirection() == css.DirectionRTL {
			first, last = last, first
			if box.Style != nil && box.Style.GetTextDecorationSkipSpaces() != (css.TextDecorationSkipSpaces{}) {
				// Half a pixel absorbs rounding between the offsets and
				// the fragment's size.
				first = first && td.DecoratingBoxOffsetX > -0.5
				last = last && td.DecoratingBoxOffsetX+td.DecoratingBoxWidth < inlineSize+0.5
			}
		}
		if !first && box.X > xStart {
			xStart = box.X
			if td.JoinedAtLeft {
				xStart = math.Ceil(box.X)
			}
		}
		if !last && box.X+inlineSize < xEnd {
			xEnd = box.X + inlineSize
			if td.JoinedAtRight {
				xEnd = math.Min(math.Ceil(xEnd), logicalEnd)
			}
		}
	}
	return xStart, xEnd
}

// drawLineThroughStroke paints a line-through in the style given by styleVal
// ("solid", "dashed", "dotted", "double", "wavy"). lineY is the stroke
// center, thickness the stroke width.
func (r *Renderer) drawLineThroughStroke(xStart, xEnd, lineY, thickness float64, styleVal string) {
	if st, ok := decorationStrokeStyle(styleVal); ok {
		r.drawLineAsStroke(xStart, lineY-thickness/2, xEnd-xStart, thickness, st, nil)
		return
	}
	switch styleVal {
	case "double":
		r.drawDoubleLine(xStart, lineY, xEnd, lineY, thickness)
	case "wavy":
		r.drawWavyLine(xStart, lineY-thickness/2, xEnd-xStart, thickness, 0, nil)
	default: // "solid"
		r.drawLineAsRect(xStart, lineY-thickness/2, xEnd-xStart, thickness)
	}
}

// drawLineAsRect paints a solid horizontal text-decoration line, the
// non-SVG branch of Blink's DrawLineAsRect (core/paint/
// decoration_line_painter.cc:104-124 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the rect is snapped on its
// y axis (SnapYAxis, :40-45 — top rounded half up, thickness rounded
// down, roundDownThickness) so the line does not anti-alias vertically,
// then filled with the fill flags (anti-aliased).
// A path fill (not FillRectangle's fast path) keeps it inside the
// layer's overflow clip mask (text-underline-offset-scroll-001).
func (r *Renderer) drawLineAsRect(x, y, w, thickness float64) {
	top := math.Floor(y + 0.5)
	r.dc.DrawRectangle(x, top, w, roundDownThickness(thickness))
	r.dc.Fill()
}

// roundDownThickness is the whole rows a solid line of the given thickness
// paints, at least one: Blink's RoundDownThickness
// (core/paint/decoration_line_painter.cc:21-23 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func roundDownThickness(thickness float64) float64 {
	return math.Max(math.Floor(thickness), 1)
}

// appliedDecorationIsRTL reports whether the decoration's inline axis runs
// right-to-left. It prefers box.Style (normal horizontal path) and falls back
// to td.SourceStyle for the sideways path where the synthetic virtualBox has
// no Style attached.
func appliedDecorationIsRTL(box *layout.Box, td css.AppliedTextDecoration) bool {
	if box.Style != nil {
		return box.Style.GetDirection() == css.DirectionRTL
	}
	return td.SourceStyle != nil && td.SourceStyle.GetDirection() == css.DirectionRTL
}

// td.Color is already resolved at cascade time per CSS Text Decor 3 §2 — no
// currentcolor substitution needed here.
// onlyLineThrough=false: draw underline+overline (called before text glyphs).
// onlyLineThrough=true:  draw line-through only (called after text glyphs).
// Mirrors Blink TextPainter::PaintDecorationsExceptLineThrough /
// PaintDecorationLineThrough split in text_fragment_painter.cc @ 4883d11f.
func (r *Renderer) drawOneAppliedTextDecoration(td css.AppliedTextDecoration, info textDecorationInfo, box *layout.Box, inlineSize float64, skip spaceSkipWidths, glyphs []glyphExtent, onlyLineThrough bool) {
	if td.Lines.IsNone() {
		return
	}

	thickness := info.computeThickness(td)

	// LOU-149 Phase 4: when this fragment is part of a multi-fragment
	// decorating box, layout has stamped the decorating-box extent + edge
	// flags on td (see css.AppliedTextDecoration). The painter paints the
	// SLICE of the logical decoration that falls within this fragment, with
	// the inset trim applied only at the decorating box's actual logical
	// edges. HasDecoratingBox=false → LOU-142 single-fragment fallback.
	isRTL := appliedDecorationIsRTL(box, td)
	logicalStart, logicalEnd := computeDecorationExtent(td, isRTL, box.X, inlineSize)
	// Clamp at INTERIOR fragment boundaries only. The first fragment's left
	// edge and the last fragment's right edge are the decorating box's OUTER
	// edges where a negative text-decoration-inset (= extension) legitimately
	// overflows the fragment. Clamp uses the inline size (layout-time) to match
	// the layout-time DecoratingBoxOffsetX / Width values; clamping by a
	// paint-time measurement would leak sub-pixel drift between adjacent
	// fragments.
	//
	// Interior edges snap to whole pixels; see clampDecorationBounds. The
	// skipped spaces come off what this fragment paints of the line, which
	// for a decorating box is its own stretch.
	xStart, xEnd := skip.trim(clampDecorationBounds(logicalStart, logicalEnd, td, box, inlineSize))
	if xEnd <= xStart {
		return
	}

	r.setColor(td.Color)
	r.dc.SetLineWidth(thickness)

	// paintLine paints one decoration stroke (under/over/through) on the
	// SOLID path as a top-aligned filled rectangle, or on a non-solid path
	// (dashed/dotted/double/wavy) using stroke-centered geometry around
	// `centerY`. Mirrors Blink's `TextDecorationInfo::ComputeLineData`
	// (text_decoration_info.cc @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f),
	// which builds the line rect as
	//   gfx::RectF(start_point, gfx::SizeF(width, thickness))
	// growing DOWN from `start_point.y`. For under/over the rect-top differs
	// from the stroke center; for line-through Blink's offset already centers
	// the rect on `2*ascent/3` (it subtracts thickness/2 from the rect top),
	// so we can keep the existing stroke-centered geometry there.
	//
	// glyphYTop and glyphYBottom approximate the vertical (perpendicular)
	// extent of the glyph ink for horizontal text. For Ahem (1em-square
	// solid glyphs) this is exact — the em-square IS the ink. For real
	// fonts it's a conservative superset (the box can overestimate ink),
	// matching the spec's intent of skipping where the line "would cross"
	// the glyph; non-Ahem cases are not covered by the C65 reftests but
	// the gate prevents over-eager skipping when the underline is offset
	// well below the text (text-decoration-skip-ink-003 — `text-underline-
	// offset: .5em` puts the line BELOW the em-square, and skip-ink must
	// NOT trigger).
	glyphYTop := box.Y
	glyphYBottom := box.Y + info.ascent + info.descent

	// rectTop = the y-coordinate of the rect's TOP edge for the SOLID path.
	// centerY = the y-coordinate of the stroke's CENTER for non-solid styles.
	// skipInk: when true and the decoration's perpendicular position overlaps
	// the glyph ink extent, the paint is split into sub-segments that avoid
	// the glyph extents (CSS Text Decor 4 §1.1.5). Skip-ink does NOT apply
	// to line-through per spec. wavyOffset places a wavy line (drawWavyLine).
	paintLine := func(rectTop, centerY, wavyOffset float64, skipInk bool) {
		segments := []inkSegment{{Start: xStart, End: xEnd}}
		// Apply skip-ink only when the line's perpendicular extent overlaps
		// the glyph ink: its rect [rectTop, rectTop+thickness], or a wavy
		// line's paint rect (DecorationLinePainter::Bounds).
		lineTop, lineBottom := rectTop, rectTop+thickness
		if td.Style == "wavy" {
			top, height := wavyPaintRect(rectTop, thickness, wavyOffset)
			lineTop, lineBottom = top, top+height
		}
		skipped := skipInk && len(glyphs) > 0 && decorationBandCrossesGlyphs(lineTop, lineBottom, glyphYTop, glyphYBottom)
		if skipped {
			segments = skipInkSegments(xStart, xEnd, thickness, glyphs)
		}
		// Dashed, dotted and wavy lines paint the fragment's whole line, their
		// pattern starting at its own start; skip-ink clips.
		var keep []inkSegment
		if skipped {
			keep = segments
		}
		if st, ok := decorationStrokeStyle(td.Style); ok {
			r.drawLineAsStroke(xStart, rectTop, xEnd-xStart, thickness, st, keep)
			return
		}
		if td.Style == "wavy" {
			r.drawWavyLine(xStart, rectTop, xEnd-xStart, thickness, wavyOffset, keep)
			return
		}
		for _, seg := range segments {
			switch td.Style {
			case "double":
				r.drawDoubleLine(seg.Start, centerY, seg.End, centerY, thickness)
			default: // "solid"
				r.drawLineAsRect(seg.Start, rectTop, seg.End-seg.Start, thickness)
			}
		}
	}

	if !onlyLineThrough && td.Lines.Has(css.TextDecorationLineUnderline) {
		// computeUnderlineLineY returns Blink's `paint_underline_offset`
		// (= rect TOP for solid). Round to integer pixels so the underline
		// aligns with the rounded baseline used by drawTextStr (math.Round),
		// preventing a sub-pixel gap that exposes the underline below the glyph.
		lineY := info.underlineRectTop(td)
		paintLine(lineY, lineY, doubleOffsetFromThickness(thickness), true)
	}
	if !onlyLineThrough && td.Lines.Has(css.TextDecorationLineOverline) {
		// computeOverlineLineY returns the TextTop position (box.Y), which
		// is the stroke center for the non-solid path (matches the
		// pre-port baseline). Blink's solid overline rect ends at
		// text-top and grows UPWARD (see
		// text-decoration-thickness-overline-001).
		paintLine(info.overlineRectTop(thickness), info.computeOverlineLineY(), -doubleOffsetFromThickness(thickness), true)
	}
	if onlyLineThrough && td.Lines.Has(css.TextDecorationLineLineThrough) {
		// Line-through stays stroke-centered for all styles. Blink centers
		// at `2*ascent/3` (it adds the `-thickness/2` offset to keep the
		// stroke around that center point). Switching to rect-top would
		// regress text-decoration-thickness-linethrough-001 which uses
		// 1.1em thickness on a 1em-tall box.
		lineY := info.computeLineThroughLineY(thickness)
		r.drawLineThroughStroke(xStart, xEnd, lineY, thickness, td.Style)
	}
}

// hasTextDecoration reports whether the layer carries any text decoration.
func (layer *PaintLayer) hasTextDecoration() bool {
	return len(layer.AppliedTextDecorations) > 0 ||
		(layer.TextDecoration != css.TextDecorationNone && layer.TextDecoration != "")
}

// skipInkGlyphs returns a run's glyph extents along its inline axis from
// inlineStart, for skip-ink, or nil when the run skips none. Gated on Ahem,
// whose glyphs fill their advance: louis14 has no glyph ink bounds yet, and
// on other fonts the advance over-skips (see drawTextDecoration).
func (r *Renderer) skipInkGlyphs(layer *PaintLayer, text string, fontID int32, inlineStart float64) []glyphExtent {
	if layer.TextDecorationSkipInk != css.TextDecorationSkipInkAuto || !layer.FontAhem {
		return nil
	}
	return r.buildGlyphExtentsHorizontal(text, fontID, layer.featureInputs(), inlineStart, layer.LetterSpacing, layer.WordSpacing)
}

// drawLineRelativeTextDecoration paints a central-baseline vertical run's
// decorations line-relative, inlineLen long down from box.Y: upright runs,
// and mixed-orientation runs whose glyphs rotate, which Blink decorates
// alike (TextFragmentPainter::Paint rotates the context by the writing-mode
// rotation either way, core/paint/text_fragment_painter.cc:369-379 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). glyphs are the run's glyph
// extents along the inline axis for skip-ink, nil when it skips none.
// onlyLineThrough picks the line-through, painted after the glyphs, over
// the under- and overlines, painted before them, as drawTextDecoration's
// does.
func (r *Renderer) drawLineRelativeTextDecoration(layer *PaintLayer, box *layout.Box, inlineLen float64, fontID int32, ascent float64, glyphs []glyphExtent, skip spaceSkipWidths, onlyLineThrough bool) {
	r.dc.Push() // the decorations' colours stay off the glyphs
	defer r.dc.Pop()

	metrics := r.dc.GetFontMetrics(fontID)
	descent := float64(metrics.Descent) / 64.0

	// Upright text's line-under side is physical left in vertical-rl and
	// vertical-lr alike: Blink rotates both clockwise (TextFragmentPainter::
	// Paint, core/paint/text_fragment_painter.cc:369-379 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as Chrome draws them. flip
	// swaps the underline to the over side and the overline to the under
	// side (shouldFlipUnderlineAndOverline).
	dir := blockUnderLeft

	info := newVerticalTextDecorationInfo(box, inlineLen, layer.FontSize, ascent, descent, r.usedFontUnderlineThickness(layer), dir)
	info.flipUnderlineAndOverline = shouldFlipUnderlineAndOverline(layer)

	if len(layer.AppliedTextDecorations) > 0 {
		for _, td := range layer.AppliedTextDecorations {
			r.drawOneAppliedVerticalDecoration(td, info, glyphs, skip, onlyLineThrough)
		}
		return
	}

	// Legacy single-decoration fallback.
	thickness := math.Max(1.0, math.Round(layer.TextDecorationThickness))
	r.setColor(layer.TextDecorationColor)

	if (layer.TextDecoration == css.TextDecorationLineThrough) != onlyLineThrough {
		return // painted in the other pass
	}
	var rectLeft float64
	switch layer.TextDecoration {
	case css.TextDecorationUnderline:
		rectLeft, _ = info.underlineRectLeft(layer.TextUnderlineOffset, thickness)
	case css.TextDecorationOverline:
		rectLeft, _ = info.overlineRectLeft(thickness)
	case css.TextDecorationLineThrough:
		perpX := info.computeLineThroughPerpX()
		rectLeft = perpX - thickness/2
	default:
		return
	}
	lineStart, lineEnd := skip.trim(box.Y, box.Y+inlineLen)
	if lineEnd <= lineStart {
		return
	}
	r.dc.DrawRectangle(rectLeft, lineStart, thickness, lineEnd-lineStart)
	r.dc.Fill()
}

// drawOneAppliedVerticalDecoration paints a single AppliedTextDecoration entry
// for an upright vertical text run. Perpendicular coordinate (physical X) is
// derived from textDecorationInfo with axis=decorationAxisVertical; the line
// itself paints line-relative (see paintLine), each line on the side
// underlineRectLeft / overlineRectLeft resolve.
func (r *Renderer) drawOneAppliedVerticalDecoration(td css.AppliedTextDecoration, info textDecorationInfo, glyphs []glyphExtent, skip spaceSkipWidths, onlyLineThrough bool) {
	if td.Lines.IsNone() {
		return
	}
	thickness := info.computeThickness(td)
	r.setColor(td.Color)

	// paintLine paints one decoration line-relative: Blink rotates the
	// context by the writing-mode rotation and paints the decoration as in
	// horizontal text (TextFragmentPainter::Paint, core/paint/
	// text_fragment_painter.cc:369-379, :686-692 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; DecorationLinePainter::Paint,
	// decoration_line_painter.cc:437-476). Rotating 90° clockwise about
	// (rectLeft + thickness, 0) maps the line-relative rect at (lineStart, 0),
	// inlineLen x thickness, onto the physical column [rectLeft,
	// rectLeft + thickness] running down from lineStart, trimmed or extended
	// by text-decoration-inset. skipInk lets an under- or overline that
	// crosses the glyphs' column skip their ink, as horizontal text does.
	//
	// doubleOffset is where a double decoration's second line sits,
	// line-relative along y: thickness + 1 away from the text for under and
	// over, floor(thickness + 1) toward line-under for line-through;
	// wavyOffset where a wavy line's centreline sits, the same but 0 for
	// line-through (TextDecorationInfo::
	// ComputeLineData, text_decoration_info.cc:255-282;
	// DecorationLinePainter::Paint's kDoubleStroke,
	// decoration_line_painter.cc:464-473). Under the rotation, line-relative
	// +y is physical -x.
	rtl := td.SourceStyle != nil && td.SourceStyle.GetDirection() == css.DirectionRTL
	lineStart, lineEnd := skip.trim(applyDecorationInset(info.box.Y, info.box.Y+info.width, td, rtl))
	if lineEnd <= lineStart {
		return
	}
	paintLine := func(rectLeft, doubleOffset, wavyOffset float64, skipInk bool) {
		// The line's bounds across it, physical x: its rect, or a wavy
		// line's paint rect mapped through the rotation (line-relative y
		// runs from rectLeft + thickness toward physical -x).
		lo, hi := rectLeft, rectLeft+thickness
		if td.Style == "wavy" {
			top, height := wavyPaintRect(0, thickness, wavyOffset)
			lo, hi = rectLeft+thickness-(top+height), rectLeft+thickness-top
		}
		var keep []inkSegment
		if skipInk && len(glyphs) > 0 && decorationBandCrossesGlyphs(lo, hi, info.box.X, info.box.X+info.box.Width) {
			keep = skipInkSegments(lineStart, lineEnd, thickness, glyphs)
		}
		r.dc.Push()
		defer r.dc.Pop()
		r.dc.Translate(rectLeft+thickness, 0)
		r.dc.Rotate(math.Pi / 2)
		if st, ok := decorationStrokeStyle(td.Style); ok {
			r.drawLineAsStroke(lineStart, 0, lineEnd-lineStart, thickness, st, keep)
			return
		}
		if td.Style == "wavy" {
			r.drawWavyLine(lineStart, 0, lineEnd-lineStart, thickness, wavyOffset, keep)
			return
		}
		segments := keep
		if segments == nil {
			segments = []inkSegment{{Start: lineStart, End: lineEnd}}
		}
		for _, seg := range segments {
			r.drawLineAsRect(seg.Start, 0, seg.End-seg.Start, thickness)
			if td.Style == "double" {
				r.drawLineAsRect(seg.Start, doubleOffset, seg.End-seg.Start, thickness)
			}
		}
	}

	// A double or wavy line's offset leads away from the text on the side
	// the line lands on.
	paintOnSide := func(rectLeft float64, side blockUnderDir) {
		offset := awayFromText(side) * doubleOffsetFromThickness(thickness)
		paintLine(rectLeft, offset, offset, true)
	}
	if !onlyLineThrough && td.Lines.Has(css.TextDecorationLineUnderline) {
		paintOnSide(info.underlineRectLeft(td.UnderlineOffset, thickness))
	}
	if !onlyLineThrough && td.Lines.Has(css.TextDecorationLineOverline) {
		paintOnSide(info.overlineRectLeft(thickness))
	}
	if onlyLineThrough && td.Lines.Has(css.TextDecorationLineLineThrough) {
		paintLine(info.computeLineThroughPerpX()-thickness/2, awayFromText(info.underDir)*math.Floor(doubleOffsetFromThickness(thickness)), 0, false)
	}
}

// awayFromText is the line-relative y direction (see
// drawOneAppliedVerticalDecoration's rotation) that leads away from the text
// for a decoration on the dir side: physical left (blockUnderLeft) is
// line-relative +y, physical right -y.
func awayFromText(dir blockUnderDir) float64 {
	if dir == blockUnderLeft {
		return 1
	}
	return -1
}

// vertDecorationRectLeft computes the left X edge of a vertical decoration rect.
//
// perpX is the "inner edge" coordinate — the edge of the decoration nearest to
// the text glyph column:
//   - blockUnderLeft (vertical-rl, under=left): inner edge at the LEFT of text,
//     decoration extends further LEFT → rectLeft = perpX - thickness
//   - blockUnderRight (vertical-lr, under=right): inner edge at the RIGHT of text,
//     decoration extends further RIGHT → rectLeft = perpX
func vertDecorationRectLeft(perpX, thickness float64, dir blockUnderDir) float64 {
	if dir == blockUnderLeft {
		return perpX - thickness
	}
	return perpX
}

// wrapIntoPeriod returns v's canonical representative in [0, period). math.Mod
// returns same-signed values for negative inputs, so we normalize once here
// rather than scatter sign fixes through the phased draw helpers below.
func wrapIntoPeriod(v, period float64) float64 {
	v = math.Mod(v, period)
	if v < 0 {
		v += period
	}
	return v
}

// mirrorCoord reflects v into [lo, hi] about the edges, repeating with
// period 2(hi - lo) (a triangle wave). It is SVG spreadMethod="reflect" and
// Skia's SkTileMode::kMirror.
func mirrorCoord(v, lo, hi float64) float64 {
	if lo <= v && v <= hi {
		return v
	}
	w := hi - lo
	if w <= 0 {
		return lo
	}
	t := wrapIntoPeriod(v-lo, 2*w)
	if t > w {
		t = 2*w - t
	}
	return lo + t
}

// SavePNG writes the rendered image to a PNG file.
func (r *Renderer) SavePNG(filename string) error {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, r.target)
}

// applySpreadToShadowShape expands (or shrinks, for negative spread) shadow
// radii by the spread distance, mirroring Blink's ApplySpreadToShadowShape
// (box_painter_base.cc:91 @ 4883d11fef4a): coverage-factor corner correction
// against the pre-spread box (w, h), then radius constraining against the
// spread-adjusted box (outW, outH). No-op when spread is zero, matching
// Blink's early return.
func applySpreadToShadowShape(radii css.EllipticalRadii, spread, w, h, outW, outH float64) css.EllipticalRadii {
	if spread == 0 {
		return radii
	}
	return radii.
		OutsetWithCornerCorrectionUsingCoverageFactor(spread, spread, spread, spread, w, h).
		ConstrainRadii(outW, outH)
}

// drawOutsetBoxShadows paints outset box shadows behind the element.
// Shadows are painted in reverse declaration order (last = behind).
func (r *Renderer) drawOutsetBoxShadows(layer *PaintLayer, rect layout.PhysicalRect) {
	x, y, w, h := pixelSnap(rect.Offset.X, rect.Offset.Y, rect.Size.Width, rect.Size.Height)

	for i := len(layer.BoxShadows) - 1; i >= 0; i-- {
		shadow := layer.BoxShadows[i]
		if shadow.Inset {
			continue
		}

		// Shadow rectangle: offset by (offsetX, offsetY), expanded by spread.
		sx := x + shadow.OffsetX - shadow.Spread
		sy := y + shadow.OffsetY - shadow.Spread
		sw := w + 2*shadow.Spread
		sh := h + 2*shadow.Spread

		if sw <= 0 || sh <= 0 {
			continue
		}

		// Expand border radii by spread for the shadow shape.
		shadowRadii := applySpreadToShadowShape(layer.BorderRadius, shadow.Spread, w, h, sw, sh)

		// Use offscreen buffer to clip out the border box from the shadow.
		// Per CSS spec: outset shadows are only visible outside the border edge.
		r.drawOutsetShadowBuffer(sx, sy, sw, sh, shadowRadii,
			x, y, w, h, layer.BorderRadius, shadow)
	}
}

// drawOutsetShadowBuffer renders an outset shadow using an offscreen buffer.
// Fills the shadow shape, optionally blurs it, clears the border box area,
// then composites.
func (r *Renderer) drawOutsetShadowBuffer(
	sx, sy, sw, sh float64, shadowRadii css.EllipticalRadii,
	bx, by, bw, bh float64, borderRadii css.EllipticalRadii,
	shadow css.BoxShadow,
) {
	sigma := shadow.Blur / 2
	extend := math.Ceil(sigma * 3)

	// Compute the bounding box that covers both shadow and border box + blur.
	minX := math.Min(sx, bx) - extend
	minY := math.Min(sy, by) - extend
	maxX := math.Max(sx+sw, bx+bw) + extend
	maxY := math.Max(sy+sh, by+bh) + extend

	bufW := int(math.Ceil(maxX - minX))
	bufH := int(math.Ceil(maxY - minY))
	if !effectBufferUsable(bufW, bufH) {
		return
	}

	buf := image.NewRGBA(image.Rect(0, 0, bufW, bufH))

	childDC := r.dc.NewChildContext(buf)
	childDC.SetColor(premultipliedRGBA(shadow.Color))

	lsx, lsy := sx-minX, sy-minY
	lbx, lby := bx-minX, by-minY

	// Fill the shadow shape and blur it whole: the blur is a draw looper on
	// the fill (BoxPainterBase::PaintNormalBoxShadow, box_painter_base.cc:
	// 348-353, :383 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if !shadowRadii.IsZero() {
		buildRoundedRectPathOnDC(childDC, lsx, lsy, sw, sh, shadowRadii)
	} else {
		childDC.DrawRectangle(lsx, lsy, sw, sh)
	}
	childDC.Fill()
	if shadow.Blur > 0 {
		gaussianBlur3Box(buf, int(math.Round(sigma)))
	}
	// Then clip out the border box (ClipOutContouredRect / ClipOut,
	// box_painter_base.cc:175-197). Cutting it before the blur would spread
	// the hole outward, leaving the shadow see-through next to the box. The
	// hole is cleared by its anti-aliased coverage, as the border painter's
	// clip-out (paintClippedOut) cuts the same rrect.
	r.clearHoleFromBuffer(buf, lbx, lby, bw, bh, borderRadii)

	r.dc.DrawImage(buf, int(math.Round(minX)), int(math.Round(minY)))
}

// clearHoleFromBuffer clears (toward transparent) the pixels of buf that fall
// inside the given rectangle, optionally with rounded corners. It rasterizes
// the shape to an alpha mask using the draw context's rasterizer — so rounded
// corners match other path rendering exactly — then multiplies each covered
// buffer pixel toward zero by the mask's inverse coverage. Shared by the outset
// shadow's hole clear and the inset shadow's inner-hole clear. Coordinates are buffer-local.
func (r *Renderer) clearHoleFromBuffer(buf *image.RGBA, x, y, w, h float64, radii css.EllipticalRadii) {
	if w <= 0 || h <= 0 {
		return
	}
	bounds := buf.Bounds()
	bw, bh := bounds.Dx(), bounds.Dy()

	holeMask := image.NewRGBA(image.Rect(0, 0, bw, bh))
	holeDC := r.dc.NewChildContext(holeMask)
	holeDC.SetColor(color.White)
	if !radii.IsZero() {
		buildRoundedRectPathOnDC(holeDC, x, y, w, h, radii)
	} else {
		holeDC.DrawRectangle(x, y, w, h)
	}
	holeDC.Fill()

	// The mask is non-zero only within the hole's bounding box, so clamp the
	// scan to it: the buffer is deliberately expanded by the blur radius on all
	// sides, so walking its transparent margin is pure waste.
	x0, y0 := max(0, int(math.Floor(x))), max(0, int(math.Floor(y)))
	x1, y1 := min(bw, int(math.Ceil(x+w))), min(bh, int(math.Ceil(y+h)))
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			moff := py*holeMask.Stride + px*4
			a := holeMask.Pix[moff+3]
			if a == 0 {
				continue
			}
			off := py*buf.Stride + px*4
			if a == 255 {
				buf.Pix[off+0] = 0
				buf.Pix[off+1] = 0
				buf.Pix[off+2] = 0
				buf.Pix[off+3] = 0
			} else {
				keep := 255 - uint16(a)
				buf.Pix[off+0] = uint8(uint16(buf.Pix[off+0]) * keep / 255)
				buf.Pix[off+1] = uint8(uint16(buf.Pix[off+1]) * keep / 255)
				buf.Pix[off+2] = uint8(uint16(buf.Pix[off+2]) * keep / 255)
				buf.Pix[off+3] = uint8(uint16(buf.Pix[off+3]) * keep / 255)
			}
		}
	}
}

// drawInsetBoxShadows paints inset box shadows inside the element,
// after background and borders. Per CSS spec, inset shadows are drawn
// inside the padding box, creating a "donut" between the box edge and
// the shadow inner rect.
func (r *Renderer) drawInsetBoxShadows(layer *PaintLayer, rect layout.PhysicalRect) {
	box := layer.Box
	// Inset shadows paint inside the padding box.
	px := rect.Offset.X + box.Border.Left
	py := rect.Offset.Y + box.Border.Top
	pw := rect.Size.Width - box.Border.Left - box.Border.Right
	ph := rect.Size.Height - box.Border.Top - box.Border.Bottom
	px, py, pw, ph = pixelSnap(px, py, pw, ph)

	if pw <= 0 || ph <= 0 {
		return
	}

	// Compute inner border radii (radii shrink by border width) — Blink's Inset.
	innerRadii := layer.BorderRadius.Inset(box.Border.Top, box.Border.Right, box.Border.Bottom, box.Border.Left)

	for i := len(layer.BoxShadows) - 1; i >= 0; i-- {
		shadow := layer.BoxShadows[i]
		if !shadow.Inset {
			continue
		}

		// Inner shadow rect: padding-box shrunk by spread, offset.
		// Positive spread shrinks the hole (makes shadow wider).
		ix := px + shadow.Spread + shadow.OffsetX
		iy := py + shadow.Spread + shadow.OffsetY
		iw := pw - 2*shadow.Spread
		ih := ph - 2*shadow.Spread

		// Adjust inner radii by the negated spread (Blink passes
		// -shadow.Spread() for inset shadows, box_painter_base.cc:547
		// @ 4883d11fef4a): positive spread degenerates to a linear
		// per-dimension shrink, negative spread grows radii via the
		// coverage-factor correction.
		shadowInnerRadii := applySpreadToShadowShape(innerRadii, -shadow.Spread, pw, ph, iw, ih)

		r.setColor(shadow.Color)

		// Use offscreen buffer for all inset shadows: fill the padding box
		// with shadow color, clear the inner hole, optionally blur, then
		// composite clipped to the padding box.
		r.drawInsetShadowBuffer(px, py, pw, ph, innerRadii,
			ix, iy, iw, ih, shadowInnerRadii, shadow)
	}
}

// drawInsetShadowBuffer renders an inset shadow using an offscreen buffer.
// Fills the buffer with shadow color, clears the inner hole, optionally blurs,
// then clips to the padding box and composites.
func (r *Renderer) drawInsetShadowBuffer(
	px, py, pw, ph float64, clipRadii css.EllipticalRadii,
	ix, iy, iw, ih float64, innerRadii css.EllipticalRadii,
	shadow css.BoxShadow,
) {
	sigma := shadow.Blur / 2
	extend := math.Ceil(sigma * 3)

	// Buffer covers the padding box + blur extend.
	bx := px - extend
	by := py - extend
	bw := int(math.Ceil(pw + 2*extend))
	bh := int(math.Ceil(ph + 2*extend))
	if bw <= 0 || bh <= 0 || bw > 2000 || bh > 2000 {
		return
	}

	buf := image.NewRGBA(image.Rect(0, 0, bw, bh))

	// Fill the entire buffer with shadow color (premultiplied so the
	// later DrawImage composite matches Go's premultiplied color.RGBA).
	sc := premultipliedRGBA(shadow.Color)
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			off := y*buf.Stride + x*4
			buf.Pix[off+0] = sc.R
			buf.Pix[off+1] = sc.G
			buf.Pix[off+2] = sc.B
			buf.Pix[off+3] = sc.A
		}
	}

	// Clear the inner hole (set to transparent). The inner edge is then blurred
	// below, which is correct for inset shadows: their inner boundary is soft.
	// An outset shadow, by contrast, cuts its border-box hole after its blur.
	r.clearHoleFromBuffer(buf, ix-bx, iy-by, iw, ih, innerRadii)

	// Apply box blur if needed.
	if shadow.Blur > 0 {
		gaussianBlur3Box(buf, int(math.Round(sigma)))
	}

	// Clip the buffer to the padding box before compositing.
	r.clipInsetShadowBuffer(buf, bx, by, px, py, pw, ph, clipRadii)

	r.dc.DrawImage(buf, int(math.Round(bx)), int(math.Round(by)))
}

// clipInsetShadowBuffer zeroes pixels outside the clip rect in a shadow buffer.
// Uses a rasterized clip mask for rounded corners to match path rendering exactly.
func (r *Renderer) clipInsetShadowBuffer(buf *image.RGBA, bx, by, cx, cy, cw, ch float64, radii css.EllipticalRadii) {
	bounds := buf.Bounds()
	bw, bh := bounds.Dx(), bounds.Dy()
	hasRadius := !radii.IsZero()

	if !hasRadius {
		// Simple rectangular clip.
		for y := 0; y < bh; y++ {
			for x := 0; x < bw; x++ {
				px := bx + float64(x)
				py := by + float64(y)
				if px < cx || px >= cx+cw || py < cy || py >= cy+ch {
					off := y*buf.Stride + x*4
					buf.Pix[off+0] = 0
					buf.Pix[off+1] = 0
					buf.Pix[off+2] = 0
					buf.Pix[off+3] = 0
				}
			}
		}
		return
	}

	// Rasterize the rounded clip rect to a mask.
	clipMask := image.NewRGBA(image.Rect(0, 0, bw, bh))
	childDC := r.dc.NewChildContext(clipMask)
	childDC.SetColor(color.White)
	lcx, lcy := cx-bx, cy-by
	buildRoundedRectPathOnDC(childDC, lcx, lcy, cw, ch, radii)
	childDC.Fill()

	// Zero out pixels outside the clip mask.
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			moff := y*clipMask.Stride + x*4
			a := clipMask.Pix[moff+3]
			if a == 0 {
				off := y*buf.Stride + x*4
				buf.Pix[off+0] = 0
				buf.Pix[off+1] = 0
				buf.Pix[off+2] = 0
				buf.Pix[off+3] = 0
			} else if a < 255 {
				// Partial coverage: reduce.
				off := y*buf.Stride + x*4
				buf.Pix[off+0] = uint8(uint16(buf.Pix[off+0]) * uint16(a) / 255)
				buf.Pix[off+1] = uint8(uint16(buf.Pix[off+1]) * uint16(a) / 255)
				buf.Pix[off+2] = uint8(uint16(buf.Pix[off+2]) * uint16(a) / 255)
				buf.Pix[off+3] = uint8(uint16(buf.Pix[off+3]) * uint16(a) / 255)
			}
		}
	}
}

// gaussianBlur3Box approximates a Gaussian blur of standard deviation
// about radius with three box-blur passes. no Blink analog: Blink blurs
// with Skia's Gaussian image filter; louis14 rasterizes in Go.
func gaussianBlur3Box(img *image.RGBA, radius int) {
	boxBlur(img, radius)
	boxBlur(img, radius)
	boxBlur(img, radius)
}

// boxBlur applies a separable box blur (horizontal then vertical pass)
// to an RGBA image. The kernel size is (2*radius+1).
func boxBlur(img *image.RGBA, radius int) {
	if radius <= 0 {
		return
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return
	}

	stride := img.Stride

	// Temporary buffer for intermediate results.
	tmp := make([]uint8, len(img.Pix))

	// Horizontal pass: read from img.Pix, write to tmp.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rSum, gSum, bSum, aSum uint32
			count := uint32(0)
			for kx := -radius; kx <= radius; kx++ {
				sx := x + kx
				if sx < 0 || sx >= w {
					continue
				}
				off := y*stride + sx*4
				rSum += uint32(img.Pix[off+0])
				gSum += uint32(img.Pix[off+1])
				bSum += uint32(img.Pix[off+2])
				aSum += uint32(img.Pix[off+3])
				count++
			}
			off := y*stride + x*4
			tmp[off+0] = uint8(rSum / count)
			tmp[off+1] = uint8(gSum / count)
			tmp[off+2] = uint8(bSum / count)
			tmp[off+3] = uint8(aSum / count)
		}
	}

	// Vertical pass: read from tmp, write back to img.Pix.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rSum, gSum, bSum, aSum uint32
			count := uint32(0)
			for ky := -radius; ky <= radius; ky++ {
				sy := y + ky
				if sy < 0 || sy >= h {
					continue
				}
				off := sy*stride + x*4
				rSum += uint32(tmp[off+0])
				gSum += uint32(tmp[off+1])
				bSum += uint32(tmp[off+2])
				aSum += uint32(tmp[off+3])
				count++
			}
			off := y*stride + x*4
			img.Pix[off+0] = uint8(rSum / count)
			img.Pix[off+1] = uint8(gSum / count)
			img.Pix[off+2] = uint8(bSum / count)
			img.Pix[off+3] = uint8(aSum / count)
		}
	}
}
