package svg

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"strings"
)

// ElementAdapter is the abstract DOM-element view consumed by the SVG
// tree builder. It exists so pkg/layout/svg avoids importing pkg/layout
// (which would create an import cycle: layout → layout/svg → layout).
// pkg/layout wraps its LayoutInputNode in a tiny adapter that implements
// this interface.
//
// The surface is small: tag name, attribute lookup, the element children
// (all the generic tree walk reads) and, for the text content elements, the
// child nodes with the text nodes among them.
type ElementAdapter interface {
	// TagName returns the SVG element tag in lowercase (HTML tokenizer
	// canonical form), e.g. "svg", "g", "rect".
	TagName() string

	// Attribute returns the named attribute value and whether it was set.
	// HTML's tokenizer lowercases attribute names, so SVG's camelCase
	// names (viewBox, preserveAspectRatio) are stored lowercased.
	// Callers should try both forms when the camelCase spelling matters.
	Attribute(name string) (string, bool)

	// SVGChildren returns the element's children as ElementAdapters in
	// DOM order, skipping text nodes and other non-element content.
	SVGChildren() []ElementAdapter

	// IsAtShadowBoundary reports whether the element is a child of a shadow
	// root: the copy a <use> makes of its target. Mirrors IsAtShadowBoundary
	// (core/dom/shadow_root.h:288-294 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsAtShadowBoundary() bool

	// ChildNodes returns the element's children in DOM order, the text
	// nodes included: what a <text> and the inline elements in it collect
	// their text from (NewSVGText).
	ChildNodes() []SVGChildNode
}

// SVGChildNode is one child of an element, as ElementAdapter.ChildNodes
// returns it: an element, or a text node.
type SVGChildNode struct {
	// Element is the child when it is an element, and nil when it is a
	// text node.
	Element ElementAdapter

	// Text is a text node's data and RawText the same as it was written.
	// They differ for parsed text, where the parser has made each run of
	// white space in Text one space: a text whose style preserves white
	// space reads RawText, when it is not empty.
	Text    string
	RawText string

	// DOMNode identifies a text node to the caller that made the adapter
	// (pkg/layout's is its *html.Node); nil when the tree has no DOM.
	DOMNode any
}

// SVGRoot is the root of an inline <svg>'s SVG layout subtree. It owns
// the SVG coordinate system: the parsed viewBox, the preserveAspectRatio
// directive, the resolved local-to-border-box transform, and the SVG
// child subtree. Mirrors Blink's LayoutSVGRoot
// (core/layout/svg/layout_svg_root.{h,cc}).
//
// SVGRoot is NOT a LayoutInputNode and NOT in the CSS box tree — its
// outer presence in HTML flow is the <svg> replaced-element box, sized
// the same way as before (via getInlineSVGIntrinsicInfo and
// ComputeReplacedSize). SVGRoot only governs what is inside that box.
type SVGRoot struct {
	// ContainerSize is the SVG content-box physical size (CSS px). This
	// is the viewport the SVG content is rendered into. Equal to the
	// <svg> box's CSS content-box size (post border/padding subtraction).
	// Mirrors Blink's LayoutSVGRoot::container_size_.
	ContainerSize geometry.SizeF

	// ViewBox is the parsed `viewBox` attribute. Invalid/missing leaves
	// Valid=false; the transform below is then the identity (user units
	// == CSS px).
	ViewBox ViewBox

	// PreserveAspectRatio is the parsed `preserveAspectRatio` attribute.
	// Defaults to xMidYMid meet per SVG 2 §8.2.4.
	PreserveAspectRatio PreserveAspectRatio

	// LocalToBorderBoxTransform maps a point in viewBox/user-units space
	// to a point in the <svg> content-box's CSS px coordinate system.
	// Built by BuildViewBoxToViewportTransform from the parsed viewBox
	// and preserveAspectRatio against ContainerSize. Mirrors Blink's
	// LayoutSVGRoot::local_to_border_box_transform_.
	LocalToBorderBoxTransform geometry.AffineTransform

	// Children are the structural SVG children of the root in DOM order
	// (each one already routed through the BuildSVGTree dispatch — Phase
	// 1: SVGContainer stubs for everything that isn't <svg> itself).
	Children []SVGNode

	// Resources is the registry of `url(#id)`-referenceable elements
	// (gradients, patterns; clip/mask in Phase 5) anywhere in the
	// outermost SVG's subtree. Built during BuildSVGRoot by scanning
	// for `<linearGradient>`/`<radialGradient>`/`<pattern>` elements
	// (and Phase 5 will add `<clipPath>`/`<mask>`). Nested `<svg>`
	// elements share the OUTERMOST SVG's registry — `url(#id)` is a
	// document-fragment reference (SVG 2 §3.1), not a scope-local one.
	// Mirrors Blink's per-TreeScope SVGTreeScopeResources scoping.
	Resources *SVGResourceRegistry

	// bbox accumulated by UpdateSVGLayout. Phase 1: always empty.
	bbox geometry.RectF
	// strokeBox caches the children's stroke bounding box
	// (StrokeBoundingBox) once strokeBoxFilled: at UpdateSVGLayout, or on
	// first read. The root's object box is bbox.
	strokeBox       geometry.RectF
	strokeBoxFilled bool
}

// ObjectBoundingBox returns the union of children's bounding boxes (in
// viewBox / user-unit coordinates). Phase 1: empty.
func (r *SVGRoot) ObjectBoundingBox() geometry.RectF { return r.bbox }

// invalidateBoxes drops the cached stroke box (boxCache).
func (r *SVGRoot) invalidateBoxes() { r.strokeBoxFilled = false }

// StrokeBoundingBox returns the union of the children's stroke bounding
// boxes (SVGContentContainer::ComputeStrokeBoundingBox).
func (r *SVGRoot) StrokeBoundingBox() geometry.RectF {
	if !r.strokeBoxFilled {
		r.strokeBox, r.strokeBoxFilled = computeStrokeBoundingBox(r.Children), true
	}
	return r.strokeBox
}

// LocalTransform returns the viewBox→viewport mapping. Phase 1: this is
// the only non-identity transform any node may carry; descendant
// containers/shapes return identity until Phase 3.
func (r *SVGRoot) LocalTransform() geometry.AffineTransform {
	return r.LocalToBorderBoxTransform
}

// UpdateSVGLayout runs the SVG layout pass over the subtree and the
// resources declared in it. Mirrors the content layout of Blink's
// LayoutSVGRoot::LayoutRoot (core/layout/svg/layout_svg_root.cc:152-201 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *SVGRoot) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	combined := layoutSVGChildren(r.Children, info)
	// Resource elements are hoisted out of Children into the registry;
	// Blink lays them out in place, as hidden containers
	// (LayoutSVGResourceContainer::UpdateSVGLayout, core/layout/svg/
	// layout_svg_resource_container.cc:75-94 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each gets the root's
	// layout info, wherever it was declared.
	r.Resources.ForEach(func(res SVGResource) {
		if node, ok := res.(SVGNode); ok && node.UpdateSVGLayout(info).HasViewportDependence {
			combined.HasViewportDependence = true
		}
	})
	r.bbox = geometry.RectF{} // Phase 1.
	r.strokeBox, r.strokeBoxFilled = computeStrokeBoundingBox(r.Children), true
	return combined
}

// Paint is a no-op in Phase 1 — children are all stubs and the painter
// hook isn't wired yet. Mirrors Blink's SVGRootPainter::PaintReplaced
// signature for forward-compat: Phase 2 will apply
// LocalToBorderBoxTransform, set up the viewport clip, and recurse.
func (r *SVGRoot) Paint(ctx *SVGPaintContext) {
	// Phase 1: no-op. SVG content still renders blank.
}

// StyleResolver maps an SVG ElementAdapter to the element's resolved
// computed style. Supplied by the caller (pkg/layout's tree builder
// has the per-DOM-node styles map populated by css.ComputeStyle). May
// return nil for elements that didn't get cascade attention — the
// painter falls back to SVG property defaults in that case.
type StyleResolver func(ElementAdapter) *css.Style

// BuildSVGRoot constructs an SVGRoot from an <svg> ElementAdapter and the
// physical content-box size of its CSS box. Performs the viewBox /
// preserveAspectRatio parse and computes the local-to-border-box
// transform. The SVG subtree is built by BuildSVGTree.
//
// The styleResolver callback is invoked for every element built into
// the subtree; the resolved *css.Style is attached to the SVGShape /
// SVGContainer for the painter to read at paint time. nil is
// tolerated (e.g. for tests that only exercise geometry); SVG
// default values then apply.
//
// Phase 2 adds shape dispatch; Phase 3 will add <g>/nested-<svg>.
func BuildSVGRoot(svgElement ElementAdapter, containerSize geometry.SizeF, styleResolver StyleResolver) *SVGRoot {
	if svgElement == nil {
		return &SVGRoot{
			ContainerSize:             containerSize,
			LocalToBorderBoxTransform: geometry.Identity(),
			PreserveAspectRatio:       DefaultPreserveAspectRatio(),
		}
	}

	root := &SVGRoot{
		ContainerSize:       containerSize,
		PreserveAspectRatio: DefaultPreserveAspectRatio(),
		Resources:           NewSVGResourceRegistry(),
	}

	// Parse viewBox. The HTML tokenizer lowercases attribute names, so
	// SVG's camelCase "viewBox" is stored as "viewbox". Try both for
	// robustness against XHTML / future case-preserving paths.
	vb, ok := svgElement.Attribute("viewBox")
	if !ok {
		vb, ok = svgElement.Attribute("viewbox")
	}
	if ok {
		if x, y, w, h, parsed := ParseViewBox(vb); parsed {
			root.ViewBox = ViewBox{X: x, Y: y, Width: w, Height: h, Valid: true}
		}
	}

	root.PreserveAspectRatio = ElementPreserveAspectRatio(svgElement)

	// Build the local-to-border-box transform: viewBox → viewport rect.
	// The viewport rect is the SVG content box; its origin is (0, 0) in
	// the <svg> box's content-box coordinate system.
	viewport := geometry.NewRectF(0, 0, containerSize.Width, containerSize.Height)
	root.LocalToBorderBoxTransform = BuildViewBoxToViewportTransform(
		root.ViewBox, viewport, root.PreserveAspectRatio,
	)

	// Build the SVG layout subtree from the <svg>'s children. Paint
	// servers (and Phase 5's clipPath/mask) discovered during the walk
	// are routed into root.Resources instead of the visible Children
	// list — they live in the resource registry rather than the paint
	// tree (mirrors Blink's LayoutSVGHiddenContainer routing).
	// Children resolve percentages against the viewBox size when it is
	// non-empty, else the root's viewport (SVGViewportResolver::
	// ResolveViewport's LayoutSVGRoot case, core/svg/
	// svg_length_functions.cc:55-60 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	lengthCtx := NewSVGLengthContext(root.ViewBox.viewportSizeOr(containerSize))
	for _, child := range svgElement.SVGChildren() {
		node := buildSVGTreeWithResources(child, lengthCtx, styleResolver, root.Resources)
		if node != nil {
			root.Children = append(root.Children, node)
			setBoxParent(node, root)
		}
	}

	return root
}

// layoutObjectIsNeeded reports whether elt gets a node of its own in the
// SVG paint tree: false when its resolved style has display:none or
// display:contents. A nil resolver or nil style (geometry-only callers)
// counts as displayed. Mirrors Blink SVGElement::LayoutObjectIsNeeded
// (core/svg/svg_element.cc:873-875 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), which defers to
// Element::LayoutObjectIsNeeded (core/dom/element.cc:4226-4229 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The only SVG elements whose
// display can still be contents here are nested <svg>, <g>, <use> and
// <tspan> (css.AdjustStyleForSvgElement); see DisplayContents.
func layoutObjectIsNeeded(elt ElementAdapter, styleResolver StyleResolver) bool {
	if styleResolver == nil {
		return true
	}
	style := styleResolver(elt)
	if style == nil {
		return true
	}
	d := style.GetDisplay()
	return d != css.DisplayNone && d != css.DisplayContents
}

// svgLayoutObjectTags are the SVG elements that create an SVG layout object
// (their Blink classes override CreateLayoutObject). Any other element —
// <title>, <desc>, <metadata>, an unknown element — gets none a parent
// accepts (SVGContentContainer::IsChildAllowed requires an SVG layout
// object, core/layout/svg/svg_content_container.cc:136-148 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var svgLayoutObjectTags = map[string]bool{
	"svg": true, "g": true, "defs": true, "a": true, "switch": true, "symbol": true, "use": true,
	"image": true, "foreignobject": true, "text": true, "tspan": true, "textpath": true,
	"marker": true, "clippath": true, "mask": true, "pattern": true, "lineargradient": true,
	"radialgradient": true, "stop": true, "filter": true,
}

// svgLeafTag reports whether tag's layout object takes no SVG children: a
// shape, <image> or <stop> has no child list (LayoutObject::CanHaveChildren,
// core/layout/layout_object.h:531-534 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a <foreignObject> takes
// none that is an SVG child (LayoutSVGForeignObject::IsChildAllowed,
// core/layout/svg/layout_svg_foreign_object.cc:32, same SHA).
func svgLeafTag(tag string) bool {
	return svgShapeTags[tag] || tag == "image" || tag == "foreignobject" || tag == "stop"
}

// svgShapeTags are the basic shapes and <path>.
var svgShapeTags = map[string]bool{
	"rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true, "path": true,
}

// CreatesLayoutObject reports whether the SVG element elt, under a parent
// whose layout object takes children (TakesSVGChildren), creates a layout
// object: <defs> and <g> always do, as hidden containers when not rendered
// (SVGDefsElement::CreateLayoutObject, svg_defs_element.cc:31-33;
// SVGGElement, svg_g_element.cc:32-50 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); an element that creates an SVG
// layout object (svgLayoutObjectTags; a filter primitive's is
// LayoutSVGFilterPrimitive) does unless layoutObjectIsNeeded says not; any
// other never. A display:contents element creates none, and its children
// are its parent's (DisplayContents).
func CreatesLayoutObject(elt ElementAdapter, styleResolver StyleResolver) bool {
	tag := elt.TagName()
	if tag == "defs" || tag == "g" {
		return true
	}
	if !svgLayoutObjectTags[tag] && !svgShapeTags[tag] && !strings.HasPrefix(tag, "fe") {
		return false
	}
	return layoutObjectIsNeeded(elt, styleResolver)
}

// TakesSVGChildren reports whether the layout object of the SVG element
// named tag takes children (svgLeafTag).
func TakesSVGChildren(tag string) bool {
	return !svgLeafTag(tag)
}

// DisplayContents reports whether elt is a display:contents element
// whose children are hoisted into its parent (css-display "Unboxing in
// SVG"): it has no layout object of its own, but Blink attaches its
// children to the nearest layout-parent ancestor
// (LayoutTreeBuilderTraversal::LayoutParent,
// core/dom/layout_tree_builder_traversal.cc:65-80 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func DisplayContents(elt ElementAdapter, styleResolver StyleResolver) bool {
	if styleResolver == nil {
		return false
	}
	style := styleResolver(elt)
	return style != nil && style.GetDisplay() == css.DisplayContents
}

// buildSVGHoistedChildren builds the children of a display:contents
// element into a style-less, transform-less SVGContainer, so they paint as
// if they were children of its parent. No Blink analog: Blink parents the
// children's layout objects directly; louis14's builder returns one node
// per element, and a container without style or transform is transparent.
func buildSVGHoistedChildren(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver, resources *SVGResourceRegistry) SVGNode {
	container := NewSVGContainer("")
	for _, child := range elt.SVGChildren() {
		if c := buildSVGTreeWithResources(child, lengthCtx, styleResolver, resources); c != nil {
			container.AppendChild(c)
		}
	}
	return container
}

// buildSVGHiddenContainer walks elt's children only to register the
// resources among them; nothing is painted. Mirrors Blink's
// LayoutSVGHiddenContainer, used for <defs> (SVGDefsElement::
// CreateLayoutObject, core/svg/svg_defs_element.cc:31-33) and for a
// display:none <g> (core/svg/svg_g_element.cc:38-39 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func buildSVGHiddenContainer(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver, resources *SVGResourceRegistry) {
	for _, child := range elt.SVGChildren() {
		_ = buildSVGTreeWithResources(child, lengthCtx, styleResolver, resources)
	}
}

// buildSVGTreeWithResources is the resource-aware variant of
// BuildSVGTree. It registers gradient/pattern resource elements into
// the supplied registry and returns nil for them (so they don't end up
// in the paint tree). Other elements recurse as in BuildSVGTree but
// always go through this entry point so resource elements buried deep
// inside `<g>`/`<defs>`/nested-`<svg>` are still discovered. A
// display:none element produces no paint node (layoutObjectIsNeeded).
func buildSVGTreeWithResources(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver, resources *SVGResourceRegistry) SVGNode {
	if elt == nil {
		return nil
	}
	tag := elt.TagName()
	switch tag {
	case "lineargradient":
		// HTML tokenizer lowercases SVG element names — `<linearGradient>`
		// arrives here as "lineargradient". Same for radialgradient.
		g := NewSVGLinearGradient(elt, styleResolver)
		resources.RegisterBuiltFrom(g, elt)
		return nil
	case "radialgradient":
		g := NewSVGRadialGradient(elt, styleResolver)
		resources.RegisterBuiltFrom(g, elt)
		return nil
	case "pattern":
		p := NewSVGPattern(elt, lengthCtx, styleResolver)
		resources.RegisterBuiltFrom(p, elt)
		return nil
	case "clippath":
		// HTML tokenizer lowercases SVG element names —
		// `<clipPath>` arrives here as "clippath".
		c := NewSVGResourceClipper(elt, lengthCtx, styleResolver)
		resources.RegisterBuiltFrom(c, elt)
		return nil
	case "mask":
		m := NewSVGResourceMasker(elt, lengthCtx, styleResolver)
		resources.RegisterBuiltFrom(m, elt)
		return nil
	case "filter":
		// A <filter> is a document resource built from the DOM, laid out
		// or not (layout's treeScopeSVGResources); it paints nothing here.
		return nil
	case "defs":
		// `<defs>` is a non-rendering grouping element (SVG 2 §5.5);
		// its purpose is to declare resource elements. Recurse to
		// register any paint servers inside, but do not produce a
		// visible node.
		buildSVGHiddenContainer(elt, lengthCtx, styleResolver, resources)
		return nil
	}
	// The resource elements and <defs> above register whatever their
	// display; any other display:none element paints nothing. A
	// display:none <g> still walks its children for the resources inside
	// (Blink SVGGElement::CreateLayoutObject returns a
	// LayoutSVGHiddenContainer for display:none,
	// core/svg/svg_g_element.cc:32-50 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520).
	if DisplayContents(elt, styleResolver) {
		return buildSVGHoistedChildren(elt, lengthCtx, styleResolver, resources)
	}
	if !layoutObjectIsNeeded(elt, styleResolver) {
		if tag == "g" {
			buildSVGHiddenContainer(elt, lengthCtx, styleResolver, resources)
		}
		return nil
	}
	// Delegate the rest to the original dispatch. For container kinds
	// we recurse with the resource-aware variant so a paint server
	// declared inside a `<g>` is still registered. Leaves (newSVGLeaf)
	// don't recurse (they have no SVG-element children).
	if leaf, ok := newSVGLeaf(elt, lengthCtx, styleResolver); ok {
		return leaf
	}
	// A <symbol> is laid out only as the copy a <use> makes
	// (SVGSymbolElement::CreateLayoutObject, core/svg/
	// svg_symbol_element.cc:40-45 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if tag == "symbol" && !elt.IsAtShadowBoundary() {
		buildSVGHiddenContainer(elt, lengthCtx, styleResolver, resources)
		return nil
	}
	switch tag {
	case "text":
		if svgText := tryBuildSVGText(elt, lengthCtx, styleResolver); svgText != nil {
			return svgText
		}
		// A nil return falls through to the generic SVGContainer path
		// below; see tryBuildSVGText.
	case "tspan":
		return nil // not in a text content element; see BuildSVGTree
	case "svg", "symbol":
		vc := NewSVGViewportContainer(elt, lengthCtx)
		if vc == nil {
			return nil
		}
		if styleResolver != nil {
			vc.Style = styleResolver(elt)
		}
		childCtx := vc.ChildLengthContext()
		for _, child := range elt.SVGChildren() {
			if c := buildSVGTreeWithResources(child, childCtx, styleResolver, resources); c != nil {
				vc.AppendChild(c)
			}
		}
		return vc
	}
	container := newSVGElementContainer(elt, lengthCtx, styleResolver)
	for _, child := range elt.SVGChildren() {
		if c := buildSVGTreeWithResources(child, lengthCtx, styleResolver, resources); c != nil {
			container.AppendChild(c)
		}
	}
	return container
}

// tryBuildSVGText constructs the SVGText of a `<text>` element, or returns
// nil when the `<text>` is out of SVGText's scope: it has a `<textPath>` in
// it (NewSVGText), or its style carries a filter SVGText's painter can't
// apply (svgTextHasUnsupportedFilter). The caller then falls through to the
// generic SVGContainer path, so the element keeps the rendering it had.
// Shared by BuildSVGTree and buildSVGTreeWithResources so the two
// `case "text":` dispatch arms stay in lockstep.
func tryBuildSVGText(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver) *SVGText {
	svgText := NewSVGText(elt, lengthCtx, styleResolver)
	if svgText == nil || svgTextHasUnsupportedFilter(svgText.Style) {
		return nil
	}
	return svgText
}

// svgTextHasUnsupportedFilter reports whether style carries a `filter`
// property SVGText's painter (pkg/render/svg_text_painter.go) cannot
// apply — this ticket's scope adds fill/stroke/text-shadow painting
// for `<text>` only; SVG filter dispatch on text (the filter-effect
// graph, offscreen rasterization, `<feFlood>` etc.) is not implemented
// there. `<text>` falling back to the generic SVGContainer path
// instead of becoming an SVGText preserves the pre-existing (and
// still-correct) container-level filter dispatch
// (trySVGFilterDispatch in pkg/render/svg_filter_container_painter.go),
// which runs even for an empty/childless container — exactly what a
// filtered `<text>` degrades to under SVGContainer, and exactly the
// case svg-visibility-hidden-element-with-filter-003.html exercises
// (a `<text visibility="hidden" filter="url(#floodFilter)">` whose
// expected output is the filter's OWN flood color, regardless of the
// text's own visibility or content).
//
// Reuses Style.GetFilter() (pkg/css/style.go) rather than re-parsing
// the raw property string — GetFilter's parseFilterList already
// handles both `url(#id)` single-references and CSS filter-function
// chains (blur(), drop-shadow(), etc.), and already treats "none"/
// unset as "no filter" (nil slice), the exact same semantics this
// check needs.
func svgTextHasUnsupportedFilter(style *css.Style) bool {
	return style != nil && len(style.GetFilter()) > 0
}

// BuildSVGTree dispatches an ElementAdapter to the right SVGNode
// constructor based on its tag name. Phase 2 recognizes the seven
// shape tags (<rect>, <circle>, <ellipse>, <line>, <polyline>,
// <polygon>, <path>) and routes them to SVGShape. LOU-345 adds
// <text>, routed to SVGText; LOU-797 routes <image> to SVGImage. All other tags fall through to
// SVGContainer, the recursive structural shell from Phase 1 — Phase 3
// promotes <g> to SVGTransformableContainer and nested <svg> to
// SVGViewportContainer; Phase 6 routes
// <mask>/<clipPath>/<filter>/<linearGradient>/<radialGradient>/<pattern>
// to resource containers.
//
// Mirrors the dispatch in Blink's LayoutTreeBuilder for SVG element
// kinds (core/layout/svg/svg_resources.cc and the per-element
// CreateLayoutObject impl on SVGGeometryElement subclasses). A
// display:none element produces no node (layoutObjectIsNeeded).
func BuildSVGTree(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver) SVGNode {
	if elt == nil || !layoutObjectIsNeeded(elt, styleResolver) {
		return nil
	}
	tag := elt.TagName()
	if tag == "foreignobject" {
		// The content of a <clipPath>, <mask> or <pattern> is what this walk
		// builds, and a <foreignObject> creates no layout object in a hidden
		// container (SVGForeignObjectElement::CreateLayoutObject, core/svg/
		// svg_foreign_object_element.cc:86-107 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		return nil
	}
	if leaf, ok := newSVGLeaf(elt, lengthCtx, styleResolver); ok {
		// Leaves do not have SVG-element children (text content inside a
		// <rect> is ignored per SVG 1.1 §5.6). Skip the recursive child
		// walk.
		return leaf
	}
	if tag == "symbol" && !elt.IsAtShadowBoundary() {
		return nil // hidden, as in buildSVGTreeWithResources
	}
	switch tag {
	case "text":
		// A `<text>` collects its own inline children and text nodes
		// (NewSVGText), so it skips the element child walk like the
		// leaves above. A nil return falls through to the generic
		// SVGContainer path below; see tryBuildSVGText.
		if svgText := tryBuildSVGText(elt, lengthCtx, styleResolver); svgText != nil {
			return svgText
		}
	case "tspan":
		// A <tspan> has a layout object only when its parent is an <a>, a
		// <text>, a <textPath> or a <tspan> (SVGTSpanElement::
		// LayoutObjectIsNeeded, core/svg/svg_tspan_element.cc:38-46 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). NewSVGText collects
		// the inlines of a <text>, so a <tspan> this walk reaches has
		// another parent, or is in a <text> that fell back to a container,
		// where none of its text painted before either.
		return nil
	case "svg", "symbol":
		// Nested <svg>: establishes a new viewport + viewBox + length
		// context for its descendants. Mirrors Blink's
		// LayoutSVGViewportContainer.
		vc := NewSVGViewportContainer(elt, lengthCtx)
		if vc == nil {
			return nil
		}
		if styleResolver != nil {
			vc.Style = styleResolver(elt)
		}
		childCtx := vc.ChildLengthContext()
		for _, child := range elt.SVGChildren() {
			if c := BuildSVGTree(child, childCtx, styleResolver); c != nil {
				vc.AppendChild(c)
			}
		}
		return vc
	}
	// Default: a plain SVG container (covers <g> and <use>, and falls back
	// to the structural shell for any tag we don't yet recognize).
	container := newSVGElementContainer(elt, lengthCtx, styleResolver)
	for _, child := range elt.SVGChildren() {
		if c := BuildSVGTree(child, lengthCtx, styleResolver); c != nil {
			container.AppendChild(c)
		}
	}
	return container
}
