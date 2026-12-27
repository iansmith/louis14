package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout/svg"
	"louis14/pkg/text"
)

// LayoutAlgorithm is the interface for all formatting context algorithms.
// Each display type (block, flex, table, grid) implements this interface.
//
// Ported from Blink's LayoutAlgorithm pattern.
type LayoutAlgorithm interface {
	// Layout performs layout and returns the result.
	Layout() *LayoutResult
}

// DocumentFetcher returns the content of the document at a URI and its MIME
// type, empty when that is not known. Used to load nested documents for
// iframe/object elements during layout.
type DocumentFetcher func(uri string) (content, mimeType string, err error)

// LayoutContext carries shared state needed by all layout algorithms.
// Algorithms receive this context rather than being methods on a god object.
// Style access is through LayoutInputNode.Style(), not a map lookup.
type LayoutContext struct {
	// Viewport dimensions for resolving viewport-relative units.
	ViewportWidth  float64
	ViewportHeight float64

	// LayoutView is the view of the document being laid out;
	// layoutRootInView sets it. Nil when an algorithm runs without it
	// (layoutViewContentRect then answers with the whole viewport).
	LayoutView *LayoutView

	// BaseDir is the document's base, the analog of Document::BaseURL
	// (third_party/blink/renderer/core/dom/document.cc:5083 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520); ApplyStylesToDocument
	// stamps the same value on each computed Style.BaseDir. Relative URLs
	// are completed against it where they are used, as Document::CompleteURL
	// (document.cc:7553) does: <img src> against Style.BaseDir
	// (getImgIntrinsicInfo) and iframe/object src against it
	// (frameOwnerSource), before they reach the document-agnostic
	// ImageFetcher and DocumentFetcher. Empty for a top-level document.
	BaseDir string

	// FrameAncestorURLs are the URLs the frames around the document being
	// laid out were loaded from, outermost first, this document's own
	// last: what a frame it embeds is checked against
	// (isSelfReferentialURL). Empty for the top-level document, whose URL
	// layout does not know, and a srcdoc document adds none.
	FrameAncestorURLs []string

	// ImageFetcher for loading images during layout (intrinsic sizing).
	ImageFetcher images.ImageFetcher

	// SVGRootContainerSize is the container size an SVG image's document is
	// laid out in: the document-element <svg> takes exactly this size
	// (LayoutSVGRoot::SetContainerSize, layout_svg_root.h:84-95, read by
	// ComputeReplacedSize, length_utils.cc:1238-1249 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink keeps it on the
	// LayoutSVGRoot; louis14 rebuilds layout objects per pass, so it rides on
	// the context. Empty outside an SVG image.
	SVGRootContainerSize geometry.PhysicalSize

	// SVGRootFillsFrame is set for an SVG document in an <object> or
	// <embed>: its document-element <svg> takes the size of the frame
	// (LayoutSVGRoot::IsEmbeddedThroughFrameContainingSVGDocument,
	// core/layout/svg/layout_svg_root.cc:117-135 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever its own
	// properties say. Not so in an <iframe>.
	SVGRootFillsFrame bool

	// HideScrollbars is Blink's Settings::GetHideScrollbars, a setting of
	// the page and so of every document in it: no scrollable area, the
	// view's included, has scrollbars (PaintLayerScrollableArea::
	// ComputeScrollbarExistence, core/paint/paint_layer_scrollable_area.cc:
	// 1738-1747 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Gutters are
	// not scrollbars: `scrollbar-gutter: stable` still reserves one. The
	// LayoutView carries it to the document's boxes (hideScrollbars).
	HideScrollbars bool

	// FrameViewCannotHaveScrollbars is the negation of Blink's
	// LocalFrameView::CanHaveScrollbars for the document being laid out:
	// set for a frame whose owner element has scrolling="no"
	// (LocalFrameView's constructor, core/frame/local_frame_view.cc:311-315
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; frameOwnerScrollbarsOff)
	// and for an SVG image's document (IsolatedSVGDocumentHost,
	// core/svg/graphics/isolated_svg_document_host.cc:144-146, same SHA).
	// The LayoutView then has no scrollbars
	// (LayoutView.calculateScrollbarModes).
	FrameViewCannotHaveScrollbars bool

	// ViewportHeightIsAuto is set when ViewportHeight is a placeholder: the
	// render's target is as tall as the document, so the viewport has no
	// height of its own (LayoutEngine.SetViewportHeightIsAuto). Read by
	// the LayoutView. No Blink analog.
	ViewportHeightIsAuto bool

	// DocumentFetcher for loading nested documents (iframe, object).
	DocumentFetcher DocumentFetcher

	// FontConfig provides font paths for text measurement, including @font-face fonts.
	// If zero-value, DefaultFontConfig() is used.
	FontConfig text.FontConfig

	// orthogonalInProgress is the set of orthogonal flow roots whose
	// contribution is being measured (orthogonalFlowRootContribution), to
	// detect a cycle.
	orthogonalInProgress map[*LayoutInputNode]bool

	// orthogonalContributions caches orthogonal flow roots' min/max
	// contributions, so a min-content and a max-content pass share one
	// layout.
	orthogonalContributions map[*LayoutInputNode]orthogonalContribution

	// orthogonalCells caches the measured inline sizes of table cells that
	// are orthogonal flow roots, one for each space they are measured in
	// (orthogonalCellInlineSize).
	orthogonalCells map[textFitMeasureKey]orthogonalCellSize

	// textFitMeasures caches what the measuring layouts of the blocks with
	// text-fit: consistent found, so that nested ones do not double the
	// layouts at every level (measurePerBlockScale).
	textFitMeasures map[textFitMeasureKey]textFitMeasured

	// subgrids is what is kept of the subgrids measured so far.
	subgrids subgridCaches

	// layoutSideEffectsDisabled counts the open DisableLayoutSideEffects
	// scopes (layout_box.go).
	layoutSideEffectsDisabled int

	// ComputedStyles is the per-DOM-node style map produced by
	// css.ApplyStylesToDocument and stored on LayoutEngine. SVG
	// descendants of an inline <svg> are not LayoutInputNodes (they
	// live under the SVGRoot subtree, not under the CSS box tree),
	// so the SVGRootAlgorithm needs this map to attach computed
	// style to each SVGShape at build time. Populated by
	// LayoutEngine.Layout before laying out the document root, and
	// shared by the page's documents: layoutNestedDocument adds the
	// styles of a frame's document, so it may be nil only for a page
	// without frames. SVG descendants without a style entry fall back
	// to SVG property defaults.
	ComputedStyles map[*html.Node]*css.Style

	// SVGRoots maps each outermost <svg> laid out in this document to its
	// latest SVGRoot (recorded by SVGRootAlgorithm), for the document's id
	// map (treeScopeSVGResources).
	SVGRoots map[*html.Node]*svg.SVGRoot
}

// orthogonalContribution is an orthogonal flow root's min/max contribution
// (min equals max), for the parent-space inputs in space
// (orthogonalFlowRootContribution).
type orthogonalContribution struct {
	space        orthogonalContributionSpace
	contribution float64
	// result is the layout the contribution was measured from.
	result *LayoutResult
}

// orthogonalContributionSpace is the parent-space inputs an orthogonal flow
// root's contribution depends on: its available inline size, the
// orthogonal fallback sizes, and the parent's percentage block size (its
// percentage inline size).
type orthogonalContributionSpace [4]float64

// IsOrthogonalComputing reports whether an orthogonal flow root's
// contribution is being measured: measuring it again is a cycle.
func (ctx *LayoutContext) IsOrthogonalComputing(node *LayoutInputNode) bool {
	return ctx.orthogonalInProgress[node]
}

// SetOrthogonalComputing marks an orthogonal flow root as being measured,
// or (false) no longer.
func (ctx *LayoutContext) SetOrthogonalComputing(node *LayoutInputNode, computing bool) {
	if !computing {
		delete(ctx.orthogonalInProgress, node)
		return
	}
	if ctx.orthogonalInProgress == nil {
		ctx.orthogonalInProgress = make(map[*LayoutInputNode]bool)
	}
	ctx.orthogonalInProgress[node] = true
}
