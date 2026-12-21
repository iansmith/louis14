package svg

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// SVGViewportContainer is the layout node for a nested <svg> element.
// Mirrors Blink's LayoutSVGViewportContainer
// (core/layout/svg/layout_svg_viewport_container.{h,cc}):
//
//   - The nested <svg> positions a new viewport rect inside its parent
//     SVG coordinate system (x, y, width, height — all SVG lengths
//     resolved against the parent's length context).
//   - It establishes a new viewBox → viewport mapping via
//     BuildViewBoxToViewportTransform; the combined local transform is
//     translate(x, y) · viewBox→viewport (mirrors Blink's
//     LayoutSVGViewportContainer::CalculateLocalTransform).
//   - It defaults to overflow: hidden (SVG 2 §3.5) — the painter clips
//     descendants to the viewport rect.
//   - Establishes a new SVGLengthContext for descendants (their
//     percentage lengths resolve against the nested viewport, not the
//     outer SVG's container size).
//
// Like SVGContainer, the layout node only carries data; the painter in
// pkg/render/svg_container_painter.go owns the DrawContext and runs
// the actual clip + transform stack.
type SVGViewportContainer struct {
	// TagName is "svg" (lowercased by the HTML tokenizer).
	TagName string

	// Style is the resolved computed style for the nested <svg>'s
	// element. The painter reads `overflow` here (Phase 3 hardcodes
	// the SVG 2 default of `hidden` because nested <svg>'s UA style
	// is overflow: hidden — that's the spec default per §3.5, not a
	// per-element override) and `transform` (CSS transform on the
	// nested <svg>) via ParseCSSTransformForSVG.
	Style *css.Style

	// X, Y position the nested viewport within the parent SVG
	// coordinate system, in user units. Default 0, 0.
	X, Y float64

	// Width, Height are the size of the nested viewport rect in the
	// parent SVG coordinate system, in user units. A 0/negative
	// width or height produces an empty viewport (no descendant
	// paint), matching SVG 2 §8.2.3.
	Width, Height float64

	// ViewBox is the parsed viewBox attribute on the nested <svg>.
	// Invalid/missing leaves ViewBox.Valid = false (descendants then
	// use the nested viewport's user-unit space directly).
	ViewBox ViewBox

	// PreserveAspectRatio is the parsed preserveAspectRatio attribute.
	// Defaults to xMidYMid meet per SVG 2 §8.2.4.
	PreserveAspectRatio PreserveAspectRatio

	// Viewport is the size of the viewport of the nested <svg>'s parent
	// (SVGViewportResolver::ResolveViewport): the reference box of the
	// element's CSS transform for transform-box: view-box
	// (TransformHelper::ComputeReferenceBox).
	Viewport geometry.SizeF

	// LocalToBorderBoxTransform is the viewBox → viewport mapping
	// (NOT including the translate(x, y) that positions the nested
	// viewport in its parent). Mirrors the same name on SVGRoot for
	// symmetry. Composed with Translate(X, Y) at paint time.
	LocalToBorderBoxTransform geometry.AffineTransform

	// Children are the SVG children of the nested <svg> in DOM order.
	Children []SVGNode

	// boxes caches the children's bounding boxes in the nested viewport's
	// local (viewBox) space: inside its LocalTransform.
	boxes containerBoxes
	// parent is the node this one was appended to, whose boxes depend on
	// its own (invalidateBoxes).
	parent boxCache
}

// NewSVGViewportContainer constructs a nested-<svg> container by
// reading x/y/width/height/viewBox/preserveAspectRatio off the
// element adapter and computing the viewBox→viewport mapping. The
// children are NOT built here — BuildSVGTree handles that with a
// fresh SVGLengthContext.
func NewSVGViewportContainer(elt ElementAdapter, parentCtx SVGLengthContext) *SVGViewportContainer {
	if elt == nil {
		return nil
	}
	vc := &SVGViewportContainer{
		Viewport:                  parentCtx.ViewportSize(),
		TagName:                   elt.TagName(),
		PreserveAspectRatio:       DefaultPreserveAspectRatio(),
		LocalToBorderBoxTransform: geometry.Identity(),
	}

	// x, y default to 0; resolved against the parent's length
	// context (the nested viewport's own context isn't built until
	// width/height are known).
	vc.X = getLength(elt, "x", LengthModeWidth, parentCtx, 0)
	vc.Y = getLength(elt, "y", LengthModeHeight, parentCtx, 0)
	// width, height default to 100% per SVG 2 §8.2.3 — but only on
	// the outermost <svg>. For a nested <svg>, the spec defaults to
	// 100% as well (it inherits the same defaulting from the
	// SVGSVGElement spec). We honour that.
	if v, ok := elt.Attribute("width"); ok {
		vc.Width = parentCtx.Resolve(v, LengthModeWidth)
	} else {
		vc.Width = parentCtx.ViewportSize().Width
	}
	if v, ok := elt.Attribute("height"); ok {
		vc.Height = parentCtx.Resolve(v, LengthModeHeight)
	} else {
		vc.Height = parentCtx.ViewportSize().Height
	}
	if vc.Width < 0 {
		vc.Width = 0
	}
	if vc.Height < 0 {
		vc.Height = 0
	}

	// Parse viewBox.
	vb, ok := elt.Attribute("viewBox")
	if !ok {
		vb, ok = elt.Attribute("viewbox")
	}
	if ok {
		if x, y, w, h, parsed := ParseViewBox(vb); parsed {
			vc.ViewBox = ViewBox{X: x, Y: y, Width: w, Height: h, Valid: true}
		}
	}
	vc.PreserveAspectRatio = ElementPreserveAspectRatio(elt)

	// viewBox → viewport mapping. The viewport rect for the mapping
	// has origin (0, 0) — the translate(X, Y) is composed
	// separately so the viewBox→viewport mapping is reusable as the
	// nested viewport's "intrinsic" coordinate transform (mirrors
	// Blink's split: LocalToParent = translate(viewport.origin) ·
	// viewBoxToViewport, with viewBoxToViewport based at (0,0)).
	innerViewport := geometry.NewRectF(0, 0, vc.Width, vc.Height)
	vc.LocalToBorderBoxTransform = BuildViewBoxToViewportTransform(
		vc.ViewBox, innerViewport, vc.PreserveAspectRatio,
	)
	return vc
}

// AppendChild appends a child to the nested-<svg> in DOM order.
func (v *SVGViewportContainer) AppendChild(child SVGNode) {
	if child == nil {
		return
	}
	v.Children = append(v.Children, child)
	setBoxParent(child, v)
	v.invalidateBoxes()
}

func (v *SVGViewportContainer) invalidateBoxes() {
	v.boxes.filled = false
	if v.parent != nil {
		v.parent.invalidateBoxes()
	}
}

func (v *SVGViewportContainer) setParent(p boxCache) { v.parent = p }

// ChildLengthContext returns the SVGLengthContext that the nested
// <svg>'s children should use for resolving percentage lengths: the
// viewBox size when it has a non-empty one, else the nested viewport.
// Mirrors SVGViewportResolver::ResolveViewport's LayoutSVGViewportContainer
// case (core/svg/svg_length_functions.cc:62-67 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v *SVGViewportContainer) ChildLengthContext() SVGLengthContext {
	return NewSVGLengthContext(v.ViewBox.viewportSizeOr(geometry.SizeF{Width: v.Width, Height: v.Height}))
}

// ObjectBoundingBox returns the union of children's bounding boxes, each
// mapped through the child's own transform, in the nested viewport's local
// space (inside its LocalTransform). Mirrors Blink's
// LayoutSVGContainer::ObjectBoundingBox, the union of children transformed
// by each child's local transform; the viewBox transform applies between
// that union and the parent's space.
func (v *SVGViewportContainer) ObjectBoundingBox() geometry.RectF {
	return v.boxes.object(v.Children)
}

// StrokeBoundingBox returns the union of the children's stroke bounding
// boxes, in the same space as ObjectBoundingBox
// (SVGContentContainer::ComputeStrokeBoundingBox).
func (v *SVGViewportContainer) StrokeBoundingBox() geometry.RectF {
	return v.boxes.stroke(v.Children)
}

// LocalTransform returns the transform that maps a point in this
// nested viewport's local (viewBox / user-unit) space into its
// parent's SVG coordinate system: translate(X, Y) · viewBox→viewport.
//
// SVG 2 §7.5 says CSS `transform` on a nested <svg> is applied AFTER
// the SVG-defined transform — composed as `cssT ∘ svgT` at the paint
// stage. To keep the LocalTransform API consistent across SVGNode
// implementations, this returns the SVG-only part; the painter is
// responsible for composing the CSS transform on top of it (mirrors
// Blink's split between `LayoutSVGViewportContainer::LocalToParent`
// for the SVG-only transform and the paint-time application of CSS
// transform via TransformHelper::ComputeTransform).
func (v *SVGViewportContainer) LocalTransform() geometry.AffineTransform {
	if v.X == 0 && v.Y == 0 {
		return v.LocalToBorderBoxTransform
	}
	return geometry.Translate(v.X, v.Y).Compose(v.LocalToBorderBoxTransform)
}

// UpdateSVGLayout walks children and caches the union of their object and
// stroke bounding boxes in this viewport's local space.
func (v *SVGViewportContainer) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	combined := layoutSVGChildren(v.Children, info)
	v.boxes.update(v.Children)
	return combined
}

// Paint is a no-op; the render-side painter walks the tree directly.
func (v *SVGViewportContainer) Paint(ctx *SVGPaintContext) {}

// SVGContainer is the layout node for an SVG container element. Phase
// 1 used this as a recursive structural stub for any unrecognized tag;
// Phase 3 upgrades it into a real transformable container (mirrors
// Blink's LayoutSVGTransformableContainer for `<g>`) and continues to
// serve as the fallback for SVG elements we don't yet recognize
// specifically (Phase 6 will route resource elements to dedicated
// types).
//
// Mirrors core/layout/svg/layout_svg_container.{h,cc}: children list,
// a parsed local transform, computed style for paint, and an
// ObjectBoundingBox that's the union of children mapped through this
// container's local transform.
type SVGContainer struct {
	// TagName is the SVG tag this node represents.
	TagName string

	// Viewport is the size of the nearest SVG viewport
	// (SVGViewportResolver::ResolveViewport): the reference box of the
	// element's CSS transform for transform-box: view-box
	// (TransformHelper::ComputeReferenceBox).
	Viewport geometry.SizeF

	// Style is the resolved computed style for the container element.
	// Carries fill/stroke/etc. for child inheritance (the cascade
	// has already handled inheritance — this is the container's own
	// computed values, used by the painter for paint-state setup).
	Style *css.Style

	// transform is the parsed `transform` attribute (SVG-side). A
	// specified CSS `transform` replaces it at paint time
	// (ElementTransform).
	transform geometry.AffineTransform

	// additionalTranslation is the x and y of a <use>, inside its transform.
	// Mirrors LayoutSVGTransformableContainer::additional_translation_
	// (core/layout/svg/layout_svg_transformable_container.cc:76-97 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	additionalTranslation geometry.PointF

	// Children are the SVG children of this container in DOM order.
	Children []SVGNode

	// boxes caches the children's bounding boxes in this container's
	// local space: inside its own transform.
	boxes containerBoxes
	// parent is the node this one was appended to, whose boxes depend on
	// its own (invalidateBoxes).
	parent boxCache
}

// NewSVGContainer constructs a container with the identity transform.
// Callers (BuildSVGTree) populate the transform separately via
// ParseSVGTransform on the element's `transform` attribute.
func NewSVGContainer(tagName string) *SVGContainer {
	return &SVGContainer{
		TagName:   tagName,
		transform: geometry.Identity(),
	}
}

// newSVGElementContainer constructs the container of elt, an element without
// a node type of its own: its style, its `transform` attribute and, for a
// <use>, its position. The caller appends the children.
//
// `transform` is parsed on every tag. Only <g> and a handful of other
// elements accept it (SVG 1.1 §7.6), but it is the identity where it is
// absent.
func newSVGElementContainer(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver) *SVGContainer {
	c := NewSVGContainer(elt.TagName())
	c.Viewport = lengthCtx.ViewportSize()
	if styleResolver != nil {
		c.Style = styleResolver(elt)
	}
	if v, ok := elt.Attribute("transform"); ok {
		c.SetSVGTransform(ParseSVGTransform(v))
	}
	if c.TagName == "use" {
		c.additionalTranslation = geometry.PointF{
			X: geometryLength(elt, c.Style, "x", LengthModeWidth, lengthCtx),
			Y: geometryLength(elt, c.Style, "y", LengthModeHeight, lengthCtx),
		}
	}
	return c
}

// SetSVGTransform sets the parsed SVG `transform` attribute on the
// container. BuildSVGTree calls this after construction so a `<g>`'s
// `transform="translate(...)"` is honoured by the painter.
func (c *SVGContainer) SetSVGTransform(t geometry.AffineTransform) {
	c.transform = t
	// Its ancestors map its boxes through it.
	c.invalidateBoxes()
}

// AppendChild adds a child node to the container, in DOM order.
func (c *SVGContainer) AppendChild(child SVGNode) {
	if child == nil {
		return
	}
	c.Children = append(c.Children, child)
	setBoxParent(child, c)
	c.invalidateBoxes()
}

func (c *SVGContainer) invalidateBoxes() {
	c.boxes.filled = false
	if c.parent != nil {
		c.parent.invalidateBoxes()
	}
}

func (c *SVGContainer) setParent(p boxCache) { c.parent = p }

// boxCache is a node caching boxes that depend on its children's
// (SVGContainer, SVGViewportContainer, SVGRoot): a change below it
// invalidates them, up to the root.
type boxCache interface{ invalidateBoxes() }

// setBoxParent records parent on child when child caches boxes of its own,
// so a change below child invalidates parent's too.
func setBoxParent(child SVGNode, parent boxCache) {
	if c, ok := child.(interface{ setParent(boxCache) }); ok {
		c.setParent(parent)
	}
}

// ObjectBoundingBox returns the union of children's bounding boxes, each
// mapped through the child's own transform, in this container's local space:
// inside its own transform, where its children paint.
func (c *SVGContainer) ObjectBoundingBox() geometry.RectF {
	return c.boxes.object(c.Children)
}

// StrokeBoundingBox returns the union of the children's stroke bounding
// boxes (SVGContentContainer::ComputeStrokeBoundingBox).
func (c *SVGContainer) StrokeBoundingBox() geometry.RectF {
	return c.boxes.stroke(c.Children)
}

// computeStrokeBoundingBox unions each rendered child's stroke bounding box
// mapped into the container's space, an empty one absorbed (plain Union).
// Mirrors SVGContentContainer::ComputeStrokeBoundingBox
// (core/layout/svg/svg_content_container.cc:254-266 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeStrokeBoundingBox(children []SVGNode) (box geometry.RectF) {
	unionChildBoxes(children, SVGNode.StrokeBoundingBox, func(r geometry.RectF) { box = box.Union(r) })
	return box
}

// unionChildBoxes calls add with the box of each child whose bounding box
// is valid (hasValidBoundingBoxForContainer), mapped through the child's
// transform into the container's space (the child's transform is its
// attribute: LocalTransform; LOU-648).
func unionChildBoxes(children []SVGNode, box func(SVGNode) geometry.RectF, add func(geometry.RectF)) {
	for _, child := range children {
		if hasValidBoundingBoxForContainer(child) {
			add(child.LocalTransform().MapRect(box(child)))
		}
	}
}

// computeObjectBoundingBox unions the children's object bounding boxes,
// empty ones included, as UpdateObjectBoundingBox does with
// UnionEvenIfEmpty (svg_content_container.cc:77-86, 196-224 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); valid reports whether any
// child counted (object_bounding_box_valid_).
func computeObjectBoundingBox(children []SVGNode) (box geometry.RectF, valid bool) {
	unionChildBoxes(children, SVGNode.ObjectBoundingBox, func(r geometry.RectF) {
		if valid {
			box = box.UnionEvenIfEmpty(r)
		} else {
			box, valid = r, true
		}
	})
	return box, valid
}

// containerBoxes caches a container's object and stroke bounding boxes
// and whether its object bounding box is valid. UpdateSVGLayout fills it;
// content that is not laid out (a <clipPath>'s, or a tree built outside a
// layout pass) fills it on first read, so a box is never read unfilled and
// each subtree is walked once.
type containerBoxes struct {
	filled           bool
	objectBox        geometry.RectF
	strokeBox        geometry.RectF
	objectBoxIsValid bool
}

func (b *containerBoxes) update(children []SVGNode) {
	b.objectBox, b.objectBoxIsValid = computeObjectBoundingBox(children)
	b.strokeBox = computeStrokeBoundingBox(children)
	b.filled = true
}

func (b *containerBoxes) ensure(children []SVGNode) *containerBoxes {
	if !b.filled {
		b.update(children)
	}
	return b
}

func (b *containerBoxes) object(children []SVGNode) geometry.RectF {
	return b.ensure(children).objectBox
}

func (b *containerBoxes) stroke(children []SVGNode) geometry.RectF {
	return b.ensure(children).strokeBox
}

func (b *containerBoxes) valid(children []SVGNode) bool {
	return b.ensure(children).objectBoxIsValid
}

// layoutSVGChildren runs UpdateSVGLayout on each child and combines the
// results.
func layoutSVGChildren(children []SVGNode, info SVGLayoutInfo) SVGLayoutResult {
	var combined SVGLayoutResult
	for _, child := range children {
		res := child.UpdateSVGLayout(info)
		combined.BoundsChanged = combined.BoundsChanged || res.BoundsChanged
		combined.HasViewportDependence = combined.HasViewportDependence || res.HasViewportDependence
	}
	return combined
}

// layoutSVGHiddenContainer lays out the content of a resource element (a
// <mask>, a <pattern>), which is never painted in place: its bounds do not
// change its parent's. Mirrors LayoutSVGHiddenContainer::UpdateSVGLayout
// (core/layout/svg/layout_svg_hidden_container.cc:29-42 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func layoutSVGHiddenContainer(children []SVGNode, info SVGLayoutInfo) SVGLayoutResult {
	return SVGLayoutResult{HasViewportDependence: layoutSVGChildren(children, info).HasViewportDependence}
}

// LocalTransform returns the container's SVG `transform` attribute, and the
// translation of a <use>. A specified CSS `transform` replaces the attribute
// at paint time (ElementTransform); callers that walk the tree without a
// painter — e.g. bbox accumulation — see only the attribute (LOU-648 moves it
// into the cascade).
func (c *SVGContainer) LocalTransform() geometry.AffineTransform {
	return c.translated(c.transform)
}

// translated adds the translation of a <use> to t, its own transform.
func (c *SVGContainer) translated(t geometry.AffineTransform) geometry.AffineTransform {
	return t.Compose(geometry.Translate(c.additionalTranslation.X, c.additionalTranslation.Y))
}

// UpdateSVGLayout walks children and caches the union of their object and
// stroke bounding boxes in this container's local space.
func (c *SVGContainer) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	combined := layoutSVGChildren(c.Children, info)
	c.boxes.update(c.Children)
	return combined
}

// Paint is a no-op; the render-side painter walks the tree directly.
func (c *SVGContainer) Paint(ctx *SVGPaintContext) {}

// hasValidBoundingBoxForContainer reports whether child counts toward its
// container's boxes. Mirrors HasValidBoundingBoxForContainer
// (svg_content_container.cc:88-106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a shape counts unless it has no
// geometry (IsShapeEmpty), so a horizontal <line>, whose fill box is empty,
// still adds its stroke; a container when its object bounding box is valid,
// empty or not (a <g> of one such <line>). Hidden containers (<defs>, the
// resources) build no container node. Any other node stands in with a
// non-empty object bounding box: an <image> (LayoutSVGImage::
// IsObjectBoundingBoxValid, layout_svg_image.h:59-62 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), or SVGText (LOU-795).
func hasValidBoundingBoxForContainer(child SVGNode) bool {
	switch c := child.(type) {
	case *SVGShape:
		return !c.Path.Empty()
	case *SVGContainer:
		return c.boxes.valid(c.Children)
	case *SVGViewportContainer:
		return c.boxes.valid(c.Children)
	}
	return !child.ObjectBoundingBox().IsEmpty()
}
