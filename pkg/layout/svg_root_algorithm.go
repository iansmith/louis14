package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout/svg"
)

// SVGRootAlgorithm lays out an inline <svg> element. Mirrors Blink's
// LayoutSVGRoot::LayoutRoot pattern: the <svg> is a CSS replaced-element
// box to its HTML parent (sized via getInlineSVGIntrinsicInfo +
// ComputeReplacedSize, exactly as before), but it owns an SVG subtree
// internally — viewBox / preserveAspectRatio / localToBorderBoxTransform
// plus the SVG layout nodes that paint inside it.
//
// Phase 1 scope: outer sizing is delegated to BlockLayoutAlgorithm so the
// HTML-flow position and size of the <svg> box stay byte-identical to the
// pre-Phase-1 behavior. The SVGRoot is built and stashed on the
// LayoutInputNode where the painter can reach it via Box.LayoutNode.
// Phase 2 fills in shape paint and wires the painter; Phase 1 SVG content
// still renders blank.
type SVGRootAlgorithm struct {
	ctx   *LayoutContext
	node  *LayoutInputNode
	space ConstraintSpace
}

// NewSVGRootAlgorithm constructs the algorithm. Callers should check
// IsInlineSVG(node) before invoking.
func NewSVGRootAlgorithm(ctx *LayoutContext, node *LayoutInputNode, space ConstraintSpace) *SVGRootAlgorithm {
	return &SVGRootAlgorithm{ctx: ctx, node: node, space: space}
}

// Layout produces the LayoutResult for the <svg> box. The result is
// byte-identical to what BlockLayoutAlgorithm would produce for the same
// <svg> node — outer sizing flows through the same ComputeReplacedSize
// path. The SVG subtree is attached as a side-channel on the
// LayoutInputNode.
func (sra *SVGRootAlgorithm) Layout() *LayoutResult {
	// Step 1: outer sizing via the standard block path. <svg> is a
	// replaced element (IsReplacedElement returns true); the block
	// algorithm's replaced-element branch already calls
	// ComputeReplacedSize via getInlineSVGIntrinsicInfo. This gives us a
	// LayoutResult with the correct CSS-box geometry, byte-identical to
	// the pre-Phase-1 behavior.
	result := NewBlockLayoutAlgorithm(sra.ctx, sra.node, sra.space).Layout()
	if result == nil || result.Fragment == nil {
		return result
	}

	// Step 2: derive the SVG content-box physical size from the result.
	// fragment.Size is the border-box size; subtract border + padding to
	// get the content-box, which is the SVG viewport. We read these from
	// the BoxData populated by BlockLayoutAlgorithm.
	frag := result.Fragment
	borderBoxW := frag.Size.WidthF64()
	borderBoxH := frag.Size.HeightF64()
	var borderPaddingX, borderPaddingY float64
	if frag.BoxData != nil {
		borderPaddingX = frag.BoxData.Border.Left + frag.BoxData.Border.Right +
			frag.BoxData.Padding.Left + frag.BoxData.Padding.Right
		borderPaddingY = frag.BoxData.Border.Top + frag.BoxData.Border.Bottom +
			frag.BoxData.Padding.Top + frag.BoxData.Padding.Bottom
	}
	contentW := borderBoxW - borderPaddingX
	if contentW < 0 {
		contentW = 0
	}
	contentH := borderBoxH - borderPaddingY
	if contentH < 0 {
		contentH = 0
	}
	containerSize := geometry.SizeF{Width: contentW, Height: contentH}

	// Step 3: build the SVG root + subtree. The style resolver gives
	// each SVGShape its computed style by looking up the cascade map
	// supplied on LayoutContext (LayoutEngine.Layout populates this
	// with the same per-node styles ApplyStylesToDocument produced).
	root := svg.BuildSVGRoot(newSVGElementAdapter(sra.node.DOMNode), containerSize, computedStyleResolver(sra.ctx.ComputedStyles))

	// Step 4: run the SVG layout pass: containers unite their children's
	// boxes, an <image> loads its image and sizes its box from it, and a
	// <foreignObject> lays out its content.
	root.UpdateSVGLayout(svg.SVGLayoutInfo{
		ForceLayout:         true,
		ImageResources:      svgImageResources(sra.ctx.ImageFetcher),
		LayoutForeignObject: sra.foreignObjectLayout(frag),
	})

	// Step 5: stash the SVGRoot on the LayoutInputNode for the painter.
	sra.node.SVGRoot = root
	if sra.node.DOMNode != nil {
		if sra.ctx.SVGRoots == nil {
			sra.ctx.SVGRoots = make(map[*html.Node]*svg.SVGRoot)
		}
		sra.ctx.SVGRoots[sra.node.DOMNode] = root
	}

	return result
}

// foreignObjectLayout returns the function that lays out the content of the
// <foreignObject>s in the <svg>, each as a block of its box's size, and makes
// the block a child of frag, the <svg>'s fragment. Mirrors the content part of
// LayoutSVGForeignObject::UpdateSVGLayout (core/layout/svg/
// layout_svg_foreign_object.cc:127-155 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The child's offset is the box's x and y (Blink's overridden_location_) from
// the <svg>'s content box, with no transform: the painter applies those of the
// <svg> and of the SVG elements between the two.
func (sra *SVGRootAlgorithm) foreignObjectLayout(frag *PhysicalFragment) func(*svg.SVGForeignObject) {
	var nodes map[*html.Node]*LayoutInputNode
	return func(foreignObject *svg.SVGForeignObject) {
		if nodes == nil {
			nodes = make(map[*html.Node]*LayoutInputNode)
			collectForeignObjects(sra.node, nodes)
		}
		node := nodes[SVGElementDOMNode(foreignObject.Element)]
		if node == nil {
			return
		}
		viewport := foreignObject.ObjectBoundingBox().Size
		wdm := NewWritingDirectionMode(node.Style())
		size := ToLogicalSize(geomSizeToOld(geometry.PhysicalSizeFromF64Floor(viewport.Width, viewport.Height)), wdm.WM)
		space := NewConstraintSpaceBuilder(wdm, wdm, true).
			SetAvailableSize(size).
			SetPercentageResolutionSize(size).
			SetIsFixedInlineSize(true).
			SetIsFixedBlockSize(true).
			SetIsBlockSizeOverride(true).
			Build()
		result := layoutElement(sra.ctx, node, space)
		if result == nil || result.Fragment == nil {
			return
		}
		frag.Children = append(frag.Children, ChildLink{
			Offset:   foreignObject.PaintOffset(),
			Fragment: result.Fragment,
		})
	}
}

// MoveBoxTo moves box, with everything in it, so that its border box starts at
// (x, y).
func MoveBoxTo(box *Box, x, y float64) {
	if box.X != x || box.Y != y {
		shiftBox(box, x-box.X, y-box.Y)
	}
}

// collectForeignObjects adds the box of each <foreignObject> under node to
// nodes, by element, but for those in another <foreignObject>, whose <svg>
// lays them out.
func collectForeignObjects(node *LayoutInputNode, nodes map[*html.Node]*LayoutInputNode) {
	for _, child := range node.children {
		if child.DOMNode.HasSVGTagName("foreignobject") {
			nodes[child.DOMNode] = child
			continue
		}
		collectForeignObjects(child, nodes)
	}
}

// IsInlineSVG reports whether a layout node is an outermost inline
// <svg> element — the trigger for SVGRootAlgorithm dispatch in
// layoutElement. Nested <svg> elements (an <svg> with an SVG ancestor)
// are NOT outermost — they live inside the parent SVG's subtree as
// SVGViewportContainers and must not become their own SVGRoot or CSS
// replaced-element box. One in the content of a <foreignObject> is outermost
// again. Mirrors Blink's
// LayoutSVGRoot::IsLayoutSVGRootForSVGElement check, which only flags
// the root <svg> as a CSS box; nested <svg>'s LayoutObject is a
// LayoutSVGViewportContainer.
func IsInlineSVG(node *LayoutInputNode) bool {
	if node == nil || node.DOMNode == nil || !node.DOMNode.HasSVGTagName("svg") {
		return false
	}
	// Walk up the DOM looking for an SVG ancestor. If we find one,
	// this <svg> is nested and is handled by the outer SVG's
	// SVGViewportContainer path.
	for p := node.DOMNode.Parent; p != nil; p = p.Parent {
		if p.HasSVGTagName("foreignobject") {
			return true
		}
		if p.HasSVGTagName("svg") {
			return false
		}
	}
	return true
}

// svgElementAdapter implements svg.ElementAdapter over an html.Node,
// bridging the layout/svg package's abstract DOM view to louis14's
// concrete DOM type without creating an import cycle. The adapter is
// stateless — every call walks the underlying DOM directly.
type svgElementAdapter struct {
	node *html.Node
}

// computedStyleResolver resolves an SVG element's style from the
// document's computed styles.
func computedStyleResolver(styles map[*html.Node]*css.Style) svg.StyleResolver {
	return func(elt svg.ElementAdapter) *css.Style {
		if styles == nil {
			return nil
		}
		if adapter, ok := elt.(svgElementAdapter); ok && adapter.node != nil {
			return styles[adapter.node]
		}
		return nil
	}
}

// treeScopeSVGResources builds the id map for url() references of the
// document and of each shadow tree with a laid-out <svg>, makes it the
// registry of that tree's laid-out <svg>s, and returns the document's. Blink
// resolves an id in the referencing element's tree scope
// (TreeScope::getElementById; a resource's target, LocalSVGResource,
// core/svg/svg_resource.cc:196 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the first element with the id
// in tree order, whatever its kind, and the referencing property then checks
// the kind, so a wrong kind resolves to no resource. The first element
// provides:
//   - a <filter>: built from the DOM, laid out or not
//     (FilterEffectBuilder::BuildReferenceFilter, core/paint/
//     filter_effect_builder.cc:514-521), NoLayoutObject when it has none;
//   - a gradient, pattern, clipPath or mask: the resource its laid-out
//     <svg> built from it (Blink's need a LayoutSVGResourceContainer);
//   - anything else: no resource.
//
// roots are the document's laid-out <svg> elements (LayoutContext.SVGRoots).
func treeScopeSVGResources(root *html.Node, styles map[*html.Node]*css.Style, roots map[*html.Node]*svg.SVGRoot) *svg.SVGResourceRegistry {
	registries := make(map[*html.Node]*svg.SVGResourceRegistry)
	registryOf := func(scopeRoot *html.Node) *svg.SVGResourceRegistry {
		registry, ok := registries[scopeRoot]
		if !ok && hasSVGElement(scopeRoot) {
			registry = svg.NewSVGResourceRegistry()
			w := treeScopeWalker{reg: registry, resolve: computedStyleResolver(styles), roots: roots}
			w.walk(scopeRoot, treeScopeState{}, true)
		}
		registries[scopeRoot] = registry
		return registry
	}
	for node, r := range roots {
		scopeRoot := root
		if shadowRoot := node.ContainingShadowRoot(); shadowRoot != nil {
			scopeRoot = shadowRoot.RootNode()
		}
		r.Resources = registryOf(scopeRoot)
	}
	return registryOf(root)
}

// treeScopeState is an element's place in the document for its id map:
// whether it is inside an <svg>, the laid-out <svg> it is in, and whether it
// has a layout object there.
type treeScopeState struct {
	inSVG           bool
	svgRoot         *svg.SVGRoot
	hasLayoutObject bool
	// takesChildren reports whether this element's layout object takes
	// children.
	takesChildren bool
}

// treeScopeWalker builds a tree scope's id map (treeScopeSVGResources).
type treeScopeWalker struct {
	reg     *svg.SVGResourceRegistry
	resolve svg.StyleResolver
	roots   map[*html.Node]*svg.SVGRoot
}

// walk visits the elements under n in tree order and registers the first
// element with each id. allowed is allowsChildNode's answer for n.
func (w *treeScopeWalker) walk(n *html.Node, parent treeScopeState, allowed bool) {
	st := parent
	if n.Type == html.ElementNode {
		elt := svgElementAdapter{node: n}
		if n.HasSVGTagName("svg") {
			st.inSVG = true
		}
		switch r := w.roots[n]; {
		case r != nil:
			st = treeScopeState{inSVG: true, svgRoot: r, hasLayoutObject: true, takesChildren: true}
		case st.inSVG && !svg.DisplayContents(elt, w.resolve):
			// A display:contents element hands its parent's state on.
			// An element of another namespace gets no SVG layout object
			// (SVGContentContainer::IsChildAllowed,
			// core/layout/svg/svg_content_container.cc:136 @
			// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :137 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			st.hasLayoutObject = parent.hasLayoutObject && parent.takesChildren && allowed && n.IsSVGElement() && svg.CreatesLayoutObject(elt, w.resolve)
			st.takesChildren = svg.TakesSVGChildren(n.TagName)
		}
		// The first element with its id only (RegisterElement is
		// first-wins).
		if w.reg.RegisterElement(elt) && st.inSVG {
			w.registerResource(elt, st)
		}
		if n.GetShadowRoot() != nil {
			// The children of a shadow host are not laid out where they are
			// written, those of a <use> nowhere.
			st.hasLayoutObject, st.takesChildren = false, false
		}
	}
	filter := newSVGChildFilter(n, w.resolve)
	for _, c := range n.Children {
		w.walk(c, st, allowsChildNode(&filter, c))
	}
}

// newSVGChildFilter returns the filter for the SVG children of parent. An <a>
// asks its parent, and the children of a display:contents element are those of
// its layout parent.
func newSVGChildFilter(parent *html.Node, resolve svg.StyleResolver) svg.ChildFilter {
	filter := svg.ChildFilter{StyleResolver: resolve}
	for p := parent; p != nil && p.IsSVGElement(); p = html.FlatTreeTraversalParent(p) {
		if svg.DisplayContents(svgElementAdapter{node: p}, resolve) {
			continue
		}
		if p.TagName != "a" {
			filter.InSwitch = p.TagName == "switch"
			break
		}
		// An <a> in it is in no layout object, so p is the layout parent.
		filter.InAnchor = true
	}
	return filter
}

// allowsChildNode is filter.Allows for the next child node of any kind: what
// is no SVG element passes, and so does the document element, which always has
// a layout object (SVGSVGElement::LayoutObjectIsNeeded, core/svg/
// svg_svg_element.cc:504-515 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func allowsChildNode(filter *svg.ChildFilter, child *html.Node) bool {
	return !child.IsSVGElement() || child.Parent != nil && child.Parent.TagName == "document" ||
		filter.Allows(svgElementAdapter{node: child})
}

// hasSVGElement reports whether there is an <svg> element under n.
func hasSVGElement(n *html.Node) bool {
	if n.HasSVGTagName("svg") {
		return true
	}
	for _, c := range n.Children {
		if hasSVGElement(c) {
			return true
		}
	}
	return false
}

// registerResource registers the resource elt, the first element with its
// id, provides (treeScopeSVGResources).
func (w *treeScopeWalker) registerResource(elt svgElementAdapter, st treeScopeState) {
	if elt.node.HasSVGTagName("filter") {
		if f := svg.NewSVGResourceFilter(elt, svg.SVGLengthContext{}, w.resolve); f != nil {
			f.NoLayoutObject = !st.hasLayoutObject
			w.reg.Register(f)
		}
		return
	}
	if st.svgRoot == nil {
		return
	}
	if res, ok := st.svgRoot.Resources.ResourceBuiltFrom(elt); ok {
		w.reg.Register(res)
	}
}

func newSVGElementAdapter(n *html.Node) svg.ElementAdapter {
	if n == nil {
		return nil
	}
	return svgElementAdapter{node: n}
}

func (a svgElementAdapter) TagName() string {
	return a.node.TagName
}

func (a svgElementAdapter) Attribute(name string) (string, bool) {
	return a.node.GetAttribute(name)
}

func (a svgElementAdapter) SVGChildren() []svg.ElementAdapter {
	if a.node == nil {
		return nil
	}
	var out []svg.ElementAdapter
	for _, c := range html.FlatTreeTraversalChildrenOf(a.node) {
		if !c.IsSVGElement() {
			continue
		}
		out = append(out, svgElementAdapter{node: c})
	}
	return out
}

// IsAtShadowBoundary implements svg.ElementAdapter.
func (a svgElementAdapter) IsAtShadowBoundary() bool {
	return a.node.Parent != nil && a.node.Parent.IsShadowRoot()
}

// SVGAncestor returns the nearest ancestor that is an SVG element, nil if
// there is none below the document or the shadow root the element is in.
func (a svgElementAdapter) SVGAncestor() svg.ElementAdapter {
	for p := a.node.Parent; p != nil; p = p.Parent {
		if p.IsSVGElement() {
			return svgElementAdapter{node: p}
		}
	}
	return nil
}

// ChildNodes implements svg.ElementAdapter: the SVG element and text node
// children in DOM order. Comments, elements of other namespaces and other
// nodes are left out.
func (a svgElementAdapter) ChildNodes() []svg.SVGChildNode {
	if a.node == nil {
		return nil
	}
	children := html.FlatTreeTraversalChildrenOf(a.node)
	out := make([]svg.SVGChildNode, 0, len(children))
	for _, c := range children {
		if c == nil {
			continue
		}
		switch c.Type {
		case html.ElementNode:
			if c.IsSVGElement() {
				out = append(out, svg.SVGChildNode{Element: svgElementAdapter{node: c}})
			}
		case html.TextNode:
			out = append(out, svg.SVGChildNode{Text: c.Text, RawText: c.RawText, DOMNode: c})
		}
	}
	return out
}

// SVGElementDOMNode returns the *html.Node backing elt (the ELEMENT
// node itself, e.g. the `<text>` element — not a text-node child) when
// elt is the real DOM-backed svg.ElementAdapter (svgElementAdapter), or
// nil for any other implementation (e.g. the external-SVG-document
// adapter, or a test fake). Exported so pkg/render's SVG text painter
// (LOU-345) can find an SVGText's originating element for ::selection
// resolution (ComputePseudoElementStyle matches against the element,
// same as drawText's box.Node).
//
// This is a type assertion on the adapter rather than an interface method:
// only svgElementAdapter wraps a DOM node, and an external document's
// adapter or a test fake has none to return.
func SVGElementDOMNode(elt svg.ElementAdapter) *html.Node {
	if adapter, ok := elt.(svgElementAdapter); ok {
		return adapter.node
	}
	return nil
}
