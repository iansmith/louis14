package render

import (
	"math"
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/layout/svg"
)

// Hit testing: which node is at a point. It walks the paint tree front to
// back, as Blink's PaintLayer::HitTest walks the PaintLayers and
// BoxFragmentPainter::NodeAtPoint their fragments (core/paint/paint_layer.cc
// and core/paint/box_fragment_painter.cc). Lines of those two files are cited @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159).

// hitTestPhase is a phase of the hit test of a layer's own content (Blink
// HitTestPhase, core/layout/hit_test_phase.h @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type hitTestPhase int

const (
	hitTestForeground hitTestPhase = iota
	hitTestFloat
	hitTestDescendantBlockBackgrounds
	hitTestSelfBlockBackground
)

// hitTestLocation is the tested point in the space of some box: the point, and
// the rect of one CSS pixel at it that boxes are tested with (HitTestLocation,
// core/layout/hit_test_location.cc:150-248 @
// feb46ee808abee961e9321277b70b55697d3f8ad; RectForPoint,
// core/layout/hit_test_location.h:85 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type hitTestLocation struct {
	point       geometry.PointF
	boundingBox geometry.PhysicalRect
}

// intersects reports whether the pixel at the point intersects rect
// (HitTestLocation::Intersects(const PhysicalRect&)).
func (l *hitTestLocation) intersects(rect geometry.PhysicalRect) bool {
	return !rect.Intersect(l.boundingBox).IsEmpty()
}

// intersectsRounded reports whether the pixel at the point intersects r
// (HitTestLocation::Intersects(const ContouredRect&)).
func (l *hitTestLocation) intersectsRounded(r FloatRoundedRect) bool {
	return r.intersectsRect(l.boundingBox.ToRectF())
}

// intersectsRect mirrors FloatRoundedRect::IntersectsQuad
// (platform/geometry/float_rounded_rect.cc:276-334 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a quad that is a rect, the
// only kind a hit test location has. Edges are inside.
func (r FloatRoundedRect) intersectsRect(rect geometry.RectF) bool {
	touches := func(x, y, right, bottom float64) bool {
		return rect.X() <= right && x <= rect.Right() && rect.Y() <= bottom && y <= rect.Bottom()
	}
	left, top, right, bottom := r.Rect.X(), r.Rect.Y(), r.Rect.Right(), r.Rect.Bottom()
	if !touches(left, top, right, bottom) {
		return false
	}
	for i, radii := range r.Radii {
		rx, ry := radii.Rx, radii.Ry
		if rx <= 0 || ry <= 0 {
			continue
		}
		// The corner's rect, and the center of its ellipse.
		x, y := left, top
		cx, cy := left+rx, top+ry
		if i == 1 || i == 2 { // right
			x, cx = right-rx, right-rx
		}
		if i >= 2 { // bottom
			y, cy = bottom-ry, bottom-ry
		}
		if !touches(x, y, x+rx, y+ry) {
			continue
		}
		dx := (min(max(cx, rect.X()), rect.Right()) - cx) / rx
		dy := (min(max(cy, rect.Y()), rect.Bottom()) - cy) / ry
		if dx*dx+dy*dy > 1 {
			return false
		}
	}
	return true
}

// hitTestingTransformState is the tested point on its way down the transform
// tree (Blink HitTestingTransformState,
// core/paint/hit_testing_transform_state.cc:30-81 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the point and the pixel at it in
// the last plane that flattened, and the transform from there.
type hitTestingTransformState struct {
	lastPlanarPoint geometry.PointF
	lastPlanarQuad  geometry.QuadF
	accumulated     geometry.Transform
	// invertible is false when nothing painted with the state can be hit: a
	// transform on the way has no inverse
	// (PaintLayer::HitTestLayerByApplyingTransform).
	invertible bool
	location   hitTestLocation
}

func newHitTestingTransformState(point geometry.PointF, quad geometry.QuadF, accumulated geometry.Transform) *hitTestingTransformState {
	s := &hitTestingTransformState{lastPlanarPoint: point, lastPlanarQuad: quad, accumulated: accumulated}
	s.invertible = accumulated.IsInvertible()
	inverse := accumulated.InverseOrIdentity()
	s.location.point, _ = inverse.ProjectPoint(point)
	s.location.boundingBox = geometry.PhysicalRectEnclosingRect(quadBoundingBox(projectQuad(inverse, quad)))
	return s
}

// projectQuad mirrors gfx::Transform::ProjectQuad (ui/gfx/geometry/
// transform.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func projectQuad(t geometry.Transform, q geometry.QuadF) geometry.QuadF {
	project := func(p geometry.PointF) geometry.PointF {
		p, _ = t.ProjectPoint(p)
		return p
	}
	return geometry.QuadF{P1: project(q.P1), P2: project(q.P2), P3: project(q.P3), P4: project(q.P4)}
}

// quadBoundingBox mirrors gfx::QuadF::BoundingBox (ui/gfx/geometry/quad_f.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func quadBoundingBox(q geometry.QuadF) geometry.RectF {
	left, right := min(q.P1.X, q.P2.X, q.P3.X, q.P4.X), max(q.P1.X, q.P2.X, q.P3.X, q.P4.X)
	top, bottom := min(q.P1.Y, q.P2.Y, q.P3.Y, q.P4.Y), max(q.P1.Y, q.P2.Y, q.P3.Y, q.P4.Y)
	return geometry.NewRectF(left, top, right-left, bottom-top)
}

// flattened returns s with its transform applied to the point
// (HitTestingTransformState::Flatten).
func (s *hitTestingTransformState) flattened() *hitTestingTransformState {
	if s.accumulated.IsIdentity() {
		return s
	}
	flat := newHitTestingTransformState(s.location.point, projectQuad(s.accumulated.InverseOrIdentity(), s.lastPlanarQuad), geometry.Transform{})
	flat.invertible = s.invertible
	return flat
}

// zOffset is the depth of the hit point in the 3D rendering context
// (ComputeZOffset, paint_layer.cc:1141).
func (s *hitTestingTransformState) zOffset() float64 {
	if s.accumulated.Is2dTransform() {
		return 0
	}
	return s.accumulated.MapPoint3F(geometry.Point3F{X: s.location.point.X, Y: s.location.point.Y}).Z
}

// hitTester is the hit test of one point of a page. It reads the paint tree
// and the property trees that painting builds, through a Renderer that draws
// nothing.
type hitTester struct {
	r     *Renderer
	root  *hitTestingTransformState
	state map[*TransformPaintPropertyNode]*hitTestingTransformState
	clips map[*ClipPaintPropertyNode]bool
	// floats has the hit of each float tested so far, nil for none.
	floats map[*PaintLayer]*html.Node
	// clipContents has the results of clipContentContains.
	clipContents map[clipContentTest]bool
	// clipPathCycles has, for each <clipPath> and node in one, the state of the
	// reference that is its clip-path, once one is needed.
	clipPathCycles map[svg.SVGNode]svg.SVGCycleState
	// clipPathReferences has the results of clipPathReferencesIn.
	clipPathReferences map[*svg.SVGResourceClipper][]clipPathReference
}

// HitTest returns the element the page shows at the point (x, y) of its
// viewport, in CSS pixels (Blink LayoutView::HitTest and
// HitTestResult::InnerNode): the element whose box or text is there, or the
// pseudo-element generating it, and the document element where nothing is hit
// (PaintLayer::HitTest). root is the document element's box. The content of a
// frame and the shapes of an <svg> are not tested: the point hits the frame
// owner or the <svg>.
func HitTest(root *layout.Box, x, y float64) *html.Node {
	if root == nil {
		return nil
	}
	// The set-up of Renderer.paintBoxes that the paint tree, its clips and its
	// transforms need.
	boxes := []*layout.Box{root}
	r := &Renderer{}
	r.buildNodeBoxIndex(boxes)
	r.transformTree = newTransformTreeBuilder(r.parentPerspective, r.layoutParentBox)
	layer := BuildPaintTree(root)
	r.paintingLayer = layer
	r.clipTree = newClipTreeBuilder(layer)

	left, top := layoutunit.FromFloat64Floor(x), layoutunit.FromFloat64Floor(y)
	pixel := geometry.PhysicalRect{
		Offset: geometry.PhysicalOffset{Left: left, Top: top},
		Size:   geometry.PhysicalSize{Width: layoutunit.New(1), Height: layoutunit.New(1)},
	}
	h := &hitTester{
		r:                  r,
		root:               newHitTestingTransformState(geometry.PointF{X: x, Y: y}, geometry.QuadFFromRect(pixel.ToRectF()), geometry.Transform{}),
		state:              make(map[*TransformPaintPropertyNode]*hitTestingTransformState),
		clips:              make(map[*ClipPaintPropertyNode]bool),
		floats:             make(map[*PaintLayer]*html.Node),
		clipContents:       make(map[clipContentTest]bool),
		clipPathReferences: make(map[*svg.SVGResourceClipper][]clipPathReference),
	}
	if hit := h.hitTestLayer(layer, nil); hit != nil {
		return hit
	}
	return root.Node
}

// transformState returns the state of the point for what paints with the
// transform node n (PaintLayer::CreateLocalTransformState,
// paint_layer.cc:1156): a node in the 3D rendering context of its parent goes
// on from the parent's transform, any other from the point in its parent's
// plane.
func (h *hitTester) transformState(n *TransformPaintPropertyNode) *hitTestingTransformState {
	if n == nil {
		return h.root
	}
	if s := h.state[n]; s != nil {
		return s
	}
	var container *hitTestingTransformState
	if n.participatesInRenderingContext() && n.Parent != nil {
		container = h.transformState(n.Parent)
	} else {
		container = h.transformState(h.r.transformTree.localBorderBoxTransform(h.r.transformTree.paintParent(n.Box))).flattened()
	}
	s := newHitTestingTransformState(container.lastPlanarPoint, container.lastPlanarQuad, container.accumulated.Mul(n.Matrix))
	s.invertible = s.invertible && container.invertible
	h.state[n] = s
	return s
}

// boxState returns the state of the point for box's own painting.
func (h *hitTester) boxState(box *layout.Box) *hitTestingTransformState {
	return h.transformState(h.r.transformTree.localBorderBoxTransform(box))
}

// insideClip reports whether the point is inside the clip n and those above
// it, each tested in the space of the box it belongs to.
func (h *hitTester) insideClip(n *ClipPaintPropertyNode) bool {
	if n == nil {
		return true
	}
	inside, ok := h.clips[n]
	if !ok {
		inside = h.insideClip(n.Parent) && h.insideOwnClip(n.Layer, n.Kind)
		h.clips[n] = inside
	}
	return inside
}

// locationInClip returns the point in the space of box, nil when it is outside
// clip or nothing box paints can be hit.
func (h *hitTester) locationInClip(box *layout.Box, clip *ClipPaintPropertyNode) *hitTestLocation {
	state := h.boxState(box)
	if !state.invertible || !h.insideClip(clip) {
		return nil
	}
	return &state.location
}

// insideOwnClip reports whether the point is inside the clip of the given kind
// that layer has. Hit testing uses the clip rects before pixel snapping, and
// the snapped border with rounded corners (NodeAtPoint,
// box_fragment_painter.cc:2433).
func (h *hitTester) insideOwnClip(layer *PaintLayer, kind clipNodeKind) bool {
	location := &h.boxState(layer.Box).location
	switch kind {
	case clipNodePixelMovingFilterClipExpander:
		return true // clips nothing
	case clipNodeCssClip:
		c := layer.CSSClipRect
		return location.intersects(toLayoutRect(c[0], c[1], c[2], c[3]))
	}
	c := layer.ClipRect
	rect := toLayoutRect(c[0], c[1], c[2], c[3])
	if !location.intersects(rect) {
		return false
	}
	box := layer.Box
	switch {
	case !hasBorderRadius(layer):
		return true
	case layer.HasClipMargin:
		return location.intersectsRounded(FloatRoundedRect{Rect: rect.ToRectF(), Radii: overflowClipRadii(layer)})
	case box.ClipContentToBorderBox:
		return location.intersectsRounded(FloatRoundedRect{Rect: rect.ToRectF(), Radii: layer.BorderRadius})
	}
	return location.intersectsRounded(PixelSnappedContouredInnerBorder(layer.BorderRadius, fragmentRect(box), toLayoutStrut(box.Border)))
}

// insideClipPath reports whether the point is inside layer's clip-path, whose
// reference box is not pixel snapped here.
func (h *hitTester) insideClipPath(layer *PaintLayer) bool {
	// The user space of a CSS box starts at the top left of its reference box
	// (UserSpaceToClipPathTransform, core/paint/clip_path_clipper.cc:459-473 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	box := layer.clipPathReferenceBox()
	ref := geometry.NewRectF(0, 0, box.Width(), box.Height())
	location := &h.boxState(layer.Box).location
	p := geometry.PointF{X: location.point.X - box.X(), Y: location.point.Y - box.Y()}

	// The bounds of the clip-path (ClipPathClipper::LocalClipPathBoundingBox,
	// clip_path_clipper.cc:403-457) are a clip rect of the layer, by its
	// ClipPathClip or the clip of its mask (UpdateClipPathClip and UpdateEffect,
	// core/paint/paint_property_tree_builder.cc:2593-2690 and :1990-2006;
	// PaintLayerClipper::CalculateBackgroundClipRectInternal,
	// core/paint/paint_layer_clipper.cc:133, all @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Only this test has the right and
	// bottom edges outside: the one of the clip-path itself has all edges inside.
	inBounds := func(r geometry.RectF) bool {
		return location.intersects(fastAndLossyFromRectF(geometry.NewRectF(box.X()+r.X(), box.Y()+r.Y(), r.Width(), r.Height())))
	}
	if layer.ClipPath.Type != css.ClipPathReference {
		shape, ok := resolveClipShape(layer.ClipPath, ref)
		return !ok || inBounds(shape.bounds) && shape.contains(p)
	}
	clipper := h.referencedClipper(layer.ClipPath)
	if clipper == nil {
		return true
	}
	// LayoutSVGResourceClipper::ResourceBoundingBox and CalculateLocalClipBounds,
	// which leaves out the clip-paths in the <clipPath> (core/layout/svg/
	// layout_svg_resource_clipper.cc:283-292 and :216-228 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if bounds, ok := clipChildrenBounds(clipper.Children); ok && !inBounds(clipTransform(clipper, ref).MapRect(bounds)) {
		return false
	}
	return h.clipContentContains(clipper, ref, p)
}

// fastAndLossyFromRectF mirrors PhysicalRect::FastAndLossyFromRectF
// (core/layout/geometry/physical_rect.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose argument has floats.
func fastAndLossyFromRectF(r geometry.RectF) geometry.PhysicalRect {
	unit := func(v float64) layoutunit.LayoutUnit { return layoutunit.FromFloat64Trunc(float64(float32(v))) }
	return geometry.PhysicalRect{
		Offset: geometry.PhysicalOffset{Left: unit(r.X()), Top: unit(r.Y())},
		Size:   geometry.PhysicalSize{Width: unit(r.Width()), Height: unit(r.Height())},
	}
}

// clipChildrenBounds returns the bounds of what children, those of a <clipPath>
// or of a <use> in one, add to the clip. ok is false when there is text, which
// has no size before it is painted.
func clipChildrenBounds(children []svg.SVGNode) (bounds geometry.RectF, ok bool) {
	for _, child := range children {
		switch n := child.(type) {
		case *svg.SVGShape:
			if styleIsVisible(n.Style) {
				bounds = bounds.Union(svg.ElementTransform(n, n.Style, n.Viewport).MapRect(n.StrokeBoundingBox()))
			}
		case *svg.SVGContainer:
			if n.TagName == "use" {
				content, ok := clipChildrenBounds(n.Children)
				if !ok {
					return geometry.RectF{}, false
				}
				bounds = bounds.Union(svg.ElementTransform(n, n.Style, n.Viewport).MapRect(content))
			}
		case *svg.SVGText:
			if styleIsVisible(n.Style) {
				return geometry.RectF{}, false
			}
		}
	}
	return bounds, true
}

// referencedClipper returns the <clipPath> that clipPath refers to, nil if none.
func (h *hitTester) referencedClipper(clipPath *css.ClipPath) *svg.SVGResourceClipper {
	if clipPath == nil || clipPath.Type != css.ClipPathReference {
		return nil
	}
	clipper, _ := h.r.lookupSVGResources().LookupClipper(clipPath.ReferenceID)
	return clipper
}

// clipShape is a basic shape of a clip-path: its bounds, and whether a point is
// in it, on its edge included (HitTestLocation::Intersects(const Path&),
// core/layout/hit_test_location.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type clipShape struct {
	bounds   geometry.RectF
	contains func(p geometry.PointF) bool
}

// resolveClipShape returns the shape of clipPath in the reference box ref. ok is
// false when it has none, and clips nothing.
func resolveClipShape(clipPath *css.ClipPath, ref geometry.RectF) (shape clipShape, ok bool) {
	cp := clipPath.ResolveClipPath(ref.Width(), ref.Height())
	switch cp.Type {
	case css.ClipPathCircle, css.ClipPathEllipse:
		rx, ry := cp.Rx, cp.Ry
		if cp.Type == css.ClipPathCircle {
			rx, ry = cp.Radius, cp.Radius
		}
		cx, cy := ref.X()+cp.Cx, ref.Y()+cp.Cy
		return clipShape{geometry.NewRectF(cx-rx, cy-ry, 2*rx, 2*ry), func(p geometry.PointF) bool {
			// Rounded as in toFloatPrecision, so that the error of the calculation
			// does not put a point on the edge outside.
			return float32(math.Hypot((p.X-cx)/rx, (p.Y-cy)/ry)) <= 1
		}}, true
	case css.ClipPathPolygon:
		if len(cp.Points) < 4 {
			return clipShape{}, false
		}
		var polygon svg.Path
		polygon.MoveTo(ref.X()+cp.Points[0], ref.Y()+cp.Points[1])
		for i := 2; i+1 < len(cp.Points); i += 2 {
			polygon.LineTo(ref.X()+cp.Points[i], ref.Y()+cp.Points[i+1])
		}
		return clipShape{polygon.BoundingBox(), func(p geometry.PointF) bool { return svgPathContains(&polygon, p, false) }}, true
	case css.ClipPathInset:
		top, right, bottom, left := cp.Insets[0], cp.Insets[1], cp.Insets[2], cp.Insets[3]
		inset := FloatRoundedRect{
			Rect:  geometry.NewRectF(ref.X()+left, ref.Y()+top, max(ref.Width()-left-right, 0), max(ref.Height()-top-bottom, 0)),
			Radii: cp.InsetRadii,
		}
		inset.ConstrainRadii()
		return clipShape{inset.Rect, func(p geometry.PointF) bool {
			return inset.intersectsRect(geometry.NewRectF(p.X, p.Y, 0, 0))
		}}, true
	}
	return clipShape{}, false
}

// clipTransform maps the space of the content of clipper to the user space it is
// referenced from (LayoutSVGResourceClipper::CalculateClipTransform,
// core/layout/svg/layout_svg_resource_clipper.cc:237-248 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func clipTransform(clipper *svg.SVGResourceClipper, ref geometry.RectF) geometry.AffineTransform {
	return clipper.Transform.Compose(resolveGradientPaintTransform(clipper.ClipPathUnits, ref, geometry.Identity()))
}

// clipContentTest is a call of clipContentContains.
type clipContentTest struct {
	clipper *svg.SVGResourceClipper
	ref     geometry.RectF
	p       geometry.PointF
}

// clipContentContains reports whether p, in the user space clipper is referenced
// from, is inside what the <clipPath> contains (LayoutSVGResourceClipper::
// HitTestClipContent, core/layout/svg/layout_svg_resource_clipper.cc:250-281 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink tests it again for each
// reference; the result is kept here, because there can be exponentially many
// ways from one <clipPath> to another.
func (h *hitTester) clipContentContains(clipper *svg.SVGResourceClipper, ref geometry.RectF, p geometry.PointF) bool {
	test := clipContentTest{clipper, ref, p}
	inside, ok := h.clipContents[test]
	if !ok {
		content, invertible := inverseMapPoint(clipTransform(clipper, ref), p)
		inside = invertible && h.insideStyleClipPath(clipper, clipper.Style(), ref, ref, p) &&
			h.clipChildrenContain(clipper.Children, content)
		h.clipContents[test] = inside
	}
	return inside
}

// inverseMapPoint maps p by the inverse of m (TransformedHitTestLocation,
// core/layout/svg/transformed_hit_test_location.cc:14-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). ok is false when there is none.
func inverseMapPoint(m geometry.AffineTransform, p geometry.PointF) (mapped geometry.PointF, ok bool) {
	inverse, ok := m.Invert()
	if !ok {
		return p, false
	}
	return toFloatPrecision(inverse.MapPoint(p)), true
}

// toFloatPrecision returns p with the coordinates of a gfx::PointF, which are
// floats. A point that a transform puts next to an edge, by the error of the
// calculation, is on the edge then.
func toFloatPrecision(p geometry.PointF) geometry.PointF {
	return geometry.PointF{X: float64(float32(p.X)), Y: float64(float32(p.Y))}
}

// clipChildrenContain reports whether p, in the space children are in, is inside
// one of them: a shape, or the <use> of one, that is visible
// (DetermineClipStrategy, layout_svg_resource_clipper.cc:54-100, and
// LayoutSVGShape::NodeAtPoint, core/layout/svg/layout_svg_shape.cc:535-573, both
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Text has no size before it is
// painted, so all points are inside it.
func (h *hitTester) clipChildrenContain(children []svg.SVGNode, p geometry.PointF) bool {
	return slices.ContainsFunc(children, func(node svg.SVGNode) bool {
		// local maps p into the space of node, and reports whether it is in node's
		// own clip-path.
		local := func(style *css.Style, viewport geometry.SizeF) (geometry.PointF, bool) {
			p, ok := inverseMapPoint(svg.ElementTransform(node, style, viewport), p)
			return p, ok && h.insideStyleClipPath(node, style, node.ObjectBoundingBox(), node.StrokeBoundingBox(), p)
		}
		switch n := node.(type) {
		case *svg.SVGShape:
			if !styleIsVisible(n.Style) {
				return false
			}
			p, inside := local(n.Style, n.Viewport)
			return inside && svgPathContains(&n.Path, p, h.inheritedValue(layout.SVGElementDOMNode(n.Element), "clip-rule") == "evenodd")
		case *svg.SVGContainer:
			if n.TagName != "use" {
				return false
			}
			p, inside := local(n.Style, n.Viewport)
			return inside && h.clipChildrenContain(n.Children, p)
		case *svg.SVGText:
			return styleIsVisible(n.Style)
		}
		return false
	})
}

// insideStyleClipPath reports whether p is inside the clip-path of client, a
// <clipPath> or a node in one with the given style, if it has one. The reference
// box is fillBox for a url() and strokeBox for a shape (ClipPathClipper::HitTest
// and CalcLocalReferenceBox, core/paint/clip_path_clipper.cc:489-530 and
// :364-387 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h *hitTester) insideStyleClipPath(client svg.SVGNode, style *css.Style, fillBox, strokeBox geometry.RectF, p geometry.PointF) bool {
	if style == nil {
		return true
	}
	clipPath := style.GetClipPath()
	if clipPath == nil {
		return true
	}
	if clipPath.Type != css.ClipPathReference {
		shape, ok := resolveClipShape(clipPath, strokeBox)
		return !ok || shape.contains(p)
	}
	clipper := h.referencedClipper(clipPath)
	return clipper == nil || h.closesClipPathCycle(clipPathReference{client, clipper}) || h.clipContentContains(clipper, fillBox, p)
}

// clipPathReference is the clip-path of client, a <clipPath> or a node in one,
// that refers to clipper. Blink's SVGResource keeps the state of a cycle check
// for each client; svg.SolveResourceCycles, which painting uses, for each
// resource.
type clipPathReference struct {
	client  svg.SVGNode
	clipper *svg.SVGResourceClipper
}

// closesClipPathCycle reports whether ref is the reference that closes a cycle.
// It clips nothing; the others in the cycle do.
func (h *hitTester) closesClipPathCycle(ref clipPathReference) bool {
	if h.clipPathCycles == nil {
		h.clipPathCycles = make(map[svg.SVGNode]svg.SVGCycleState)
		h.findClipPathCycles()
	}
	h.findClipPathCycle(ref) // if the walk did not get to it
	return h.clipPathCycles[ref.client] == svg.SVGCycleHasCycle
}

// findClipPathCycles checks the references in the <clipPath>s of the page for
// cycles. Which reference of a cycle closes it depends on where the search
// starts. Blink checks a reference when it first needs it, in the pre-paint walk,
// so the elements are visited in the order of the layout tree. Those outside a
// <clipPath> are in no cycle, but lead to one.
func (h *hitTester) findClipPathCycles() {
	resources := h.r.lookupSVGResources()
	for node := h.r.paintingLayer.Box.Node; node != nil; {
		style := h.styleOf(node)
		if style != nil && style.GetDisplay() == css.DisplayNone {
			node = html.LayoutTreeBuilderTraversalNextSkippingChildren(node, nil)
			continue
		}
		var clipper *svg.SVGResourceClipper
		if node.HasSVGTagName("clippath") {
			id, _ := node.GetAttribute("id")
			clipper, _ = resources.LookupClipper(strings.TrimSpace(id))
		} else {
			clipper = h.styleClipper(style)
		}
		if clipper != nil {
			for _, ref := range h.clipPathReferencesIn(clipper) {
				h.findClipPathCycle(ref)
			}
		}
		node = html.LayoutTreeBuilderTraversalNext(node, nil)
	}
}

// findClipPathCycle reports whether ref is being checked already, and otherwise
// keeps in clipPathCycles whether it closes a cycle (SVGResource::FindCycle and
// ResourceContainer, core/svg/svg_resource.cc:139-194 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). References of other kinds, such as a
// pattern in a <clipPath>, are not followed.
func (h *hitTester) findClipPathCycle(ref clipPathReference) bool {
	switch h.clipPathCycles[ref.client] {
	case svg.SVGCyclePerformingCheck:
		return true
	case svg.SVGCycleHasCycle, svg.SVGCycleNoCycle:
		// Blink walks on from a kNoCycle reference, which finds nothing: all it
		// leads to has been checked, so none of it is being checked now.
		return false
	}
	h.clipPathCycles[ref.client] = svg.SVGCyclePerformingCheck
	state := svg.SVGCycleNoCycle
	if slices.ContainsFunc(h.clipPathReferencesIn(ref.clipper), h.findClipPathCycle) {
		state = svg.SVGCycleHasCycle
	}
	h.clipPathCycles[ref.client] = state
	return false // the cycle, if any, ends at ref
}

// clipPathReferencesIn returns the references of clipper and the nodes in it, in
// tree order (LayoutSVGResourceContainer::FindCycle and FindCycleInDescendants,
// core/layout/svg/layout_svg_resource_container.cc:211-300 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h *hitTester) clipPathReferencesIn(clipper *svg.SVGResourceClipper) []clipPathReference {
	refs, ok := h.clipPathReferences[clipper]
	if !ok {
		refs = h.appendClipPathReferences(nil, clipper, clipper.Style(), clipper.Children)
		h.clipPathReferences[clipper] = refs
	}
	return refs
}

// appendClipPathReferences appends to refs those of node, with the given style
// and children, and its descendants.
func (h *hitTester) appendClipPathReferences(refs []clipPathReference, node svg.SVGNode, style *css.Style, children []svg.SVGNode) []clipPathReference {
	if clipper := h.styleClipper(style); clipper != nil {
		refs = append(refs, clipPathReference{node, clipper})
	}
	for _, child := range children {
		switch n := child.(type) {
		case *svg.SVGShape:
			refs = h.appendClipPathReferences(refs, n, n.Style, nil)
		case *svg.SVGText:
			refs = h.appendClipPathReferences(refs, n, n.Style, nil)
		case *svg.SVGImage:
			refs = h.appendClipPathReferences(refs, n, n.Style, nil)
		case *svg.SVGForeignObject:
			refs = h.appendClipPathReferences(refs, n, n.Style, nil)
		case *svg.SVGContainer:
			refs = h.appendClipPathReferences(refs, n, n.Style, n.Children)
		case *svg.SVGViewportContainer:
			refs = h.appendClipPathReferences(refs, n, n.Style, n.Children)
		}
	}
	return refs
}

// styleClipper returns the <clipPath> that the clip-path of an element with the
// given style refers to, nil if none.
func (h *hitTester) styleClipper(style *css.Style) *svg.SVGResourceClipper {
	if style == nil {
		return nil
	}
	clipper := h.referencedClipper(style.GetClipPath())
	if clipper == nil || style.GetDisplay() == css.DisplayContents {
		return nil
	}
	return clipper
}

// svgPathContains reports whether p is inside path filled with the rule evenodd
// or nonzero (Path::Contains, platform/geometry/path.cc:97-110 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which is SkPath::contains). A point
// on an edge is inside, unless it is on an even number of them that cancel out:
// all do for evenodd, those of opposite directions for nonzero.
func svgPathContains(path *svg.Path, p geometry.PointF, evenodd bool) bool {
	winding, edges := 0, 0
	var tangents []geometry.PointF // of the edges p is on, but for opposite pairs
	var start, current geometry.PointF
	lineTo := func(to geometry.PointF) {
		a, b := current, to
		current = to
		if a == b || p.Y < min(a.Y, b.Y) || p.Y > max(a.Y, b.Y) {
			return
		}
		tangent := geometry.PointF{X: b.X - a.X, Y: b.Y - a.Y}
		side := tangent.X*(p.Y-a.Y) - (p.X-a.X)*tangent.Y
		switch {
		case side == 0 && min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X):
			if p != b { // the end is the start of the next edge
				edges++
			}
			opposite := slices.IndexFunc(tangents, func(t geometry.PointF) bool {
				return t.X*tangent.Y == t.Y*tangent.X && t.X*tangent.X <= 0 && t.Y*tangent.Y <= 0
			})
			if opposite >= 0 {
				tangents = slices.Delete(tangents, opposite, opposite+1)
			} else {
				tangents = append(tangents, tangent)
			}
		case p.Y == max(a.Y, b.Y):
		case b.Y > a.Y && side < 0:
			winding++
		case b.Y < a.Y && side > 0:
			winding--
		}
	}
	// curveTo flattens the cubic Bézier curve with the control points c1, c2.
	curveTo := func(c1, c2, to geometry.PointF) {
		const steps = 64
		from := current
		if p.Y < min(from.Y, c1.Y, c2.Y, to.Y) || p.Y > max(from.Y, c1.Y, c2.Y, to.Y) {
			current = to // the curve is above or below p
			return
		}
		for i := 1; i < steps; i++ {
			t := float64(i) / steps
			u := 1 - t
			a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
			lineTo(geometry.PointF{
				X: a*from.X + b*c1.X + c*c2.X + d*to.X,
				Y: a*from.Y + b*c1.Y + c*c2.Y + d*to.Y,
			})
		}
		lineTo(to)
	}
	for _, seg := range path.Segments {
		end := toFloatPrecision(seg.End)
		switch seg.Kind {
		case svg.SegMove:
			lineTo(start) // a subpath is closed for filling
			start, current = end, end
		case svg.SegLine:
			lineTo(end)
		case svg.SegQuad:
			toward := func(q, end geometry.PointF) geometry.PointF {
				return geometry.PointF{X: end.X + (q.X-end.X)*2/3, Y: end.Y + (q.Y-end.Y)*2/3}
			}
			curveTo(toward(seg.C1, current), toward(seg.C1, end), end)
		case svg.SegCubic:
			curveTo(seg.C1, seg.C2, end)
		case svg.SegClose:
			lineTo(start)
		}
	}
	lineTo(start)
	if evenodd {
		return winding%2 != 0 || edges%2 != 0
	}
	return winding != 0 || edges%2 != 0 || len(tangents) > 0
}

// hitTestLayer hit tests layer and everything it paints, front to back
// (PaintLayer::HitTestLayer, paint_layer.cc:1300-1669). In a 3D rendering
// context zOffset is the depth of the front-most hit so far, and what is behind
// it is not hit.
func (h *hitTester) hitTestLayer(layer *PaintLayer, zOffset *float64) *html.Node {
	if layer.HiddenFrameDocument || h.isHitTestCulled(layer) {
		return nil
	}
	if layer.ClipPath != nil && !h.insideClipPath(layer) {
		return nil
	}
	state := h.boxState(layer.Box)
	if !state.invertible {
		return nil
	}

	// The hits of the child layers of a layer that preserves 3D have to be
	// compared, and so do those of a layer in a 3D rendering context with the
	// rest of the context (paint_layer.cc:1471-1488).
	depthSort := layer.Box.Preserves3D()
	var zOffsetForDescendants *float64
	if depthSort {
		if zOffset == nil {
			local := math.Inf(-1)
			zOffset = &local
		}
		zOffsetForDescendants = zOffset
	}

	var candidate *html.Node
	// consider takes hit unless it is behind an earlier one, and reports
	// whether the test is over: with depth sorting a later hit can be in front
	// (IsHitCandidateForDepthOrder, paint_layer.cc:1215).
	consider := func(hit *html.Node, canDepthSort bool) (done bool) {
		if hit == nil {
			return false
		}
		if !canDepthSort && zOffset != nil {
			z := state.zOffset()
			if z <= *zOffset {
				return false
			}
			*zOffset = z
		}
		candidate = hit
		return !depthSort
	}

	if consider(h.hitTestOverflowControls(layer), false) {
		return candidate
	}
	positive, negative := stackingChildren(layer)
	for _, c := range slices.Backward(positive) {
		if consider(h.hitTestLayer(c, zOffsetForDescendants), depthSort) {
			return candidate
		}
	}
	for phase := hitTestForeground; phase <= hitTestDescendantBlockBackgrounds; phase++ {
		if hit := h.hitTestContents(layer, phase); hit != nil {
			if consider(hit, false) {
				return candidate
			}
			break
		}
	}
	for _, c := range slices.Backward(negative) {
		if consider(h.hitTestLayer(c, zOffsetForDescendants), depthSort) {
			return candidate
		}
	}
	consider(h.hitTestContents(layer, hitTestSelfBlockBackground), false)
	return candidate
}

// stackingChildren returns the layers in layer's stacking context that are
// tested before and after its own content, in paint order. The paint tree keeps
// the stacking contexts among the children of a box that preserves 3D with its
// flow children and floats (collectContextUnits).
func stackingChildren(layer *PaintLayer) (positive, negative []*PaintLayer) {
	if !hasStackedChild(layer, layer.FlowChildren) && !hasStackedChild(layer, layer.FloatChildren) {
		return slices.Concat(layer.AutoZero, layer.PositiveZ), layer.NegativeZ
	}
	stacked := &PaintLayer{
		NegativeZ: slices.Clone(layer.NegativeZ),
		AutoZero:  slices.Clone(layer.AutoZero),
		PositiveZ: slices.Clone(layer.PositiveZ),
	}
	for _, c := range slices.Concat(layer.FlowChildren, layer.FloatChildren) {
		if isStackedChild(c) {
			stacked.addToZOrderList(c)
		}
	}
	stacked.sortZLists()
	return slices.Concat(stacked.AutoZero, stacked.PositiveZ), stacked.NegativeZ
}

// unstacked returns those of children, the flow children or the floats of layer,
// that stackingChildren does not have.
func unstacked(layer *PaintLayer, children []*PaintLayer) []*PaintLayer {
	if !hasStackedChild(layer, children) {
		return children
	}
	return slices.DeleteFunc(slices.Clone(children), isStackedChild)
}

// hasStackedChild reports whether stackingChildren has one of children, the flow
// children or the floats of layer.
func hasStackedChild(layer *PaintLayer, children []*PaintLayer) bool {
	return len(children) > 0 && layer.Box.Preserves3D() && slices.ContainsFunc(children, isStackedChild)
}

// isStackedChild reports whether the child c of a layer is a stacking context.
func isStackedChild(c *PaintLayer) bool {
	return paintsAsLayer(c) && createsStackingContext(c.Box)
}

// isHitTestCulled reports whether layer's back face is toward the viewer and
// hidden, which leaves out its whole subtree (paint_layer.cc:1463-1469).
func (h *hitTester) isHitTestCulled(layer *PaintLayer) bool {
	n := h.r.transformTree.node(layer.Box)
	return n != nil && n.BackfaceVisibility == BackfaceVisibilityHidden && h.transformState(n).accumulated.IsBackFaceVisible()
}

// hitTestContents hit tests in one phase what layer paints itself: its flow
// children, its line boxes, its floats and its own box
// (HitTestFragmentsWithPhase and BoxFragmentPainter::NodeAtPoint,
// box_fragment_painter.cc:2433).
func (h *hitTester) hitTestContents(layer *PaintLayer, phase hitTestPhase) *html.Node {
	if !isReplacedForHitTest(layer) {
		if hit := h.hitTestChildren(layer, phase); hit != nil {
			return hit
		}
	}
	self := hitTestSelfBlockBackground
	if isHitInForeground(layer) {
		self = hitTestForeground
	}
	if phase != self {
		return nil
	}
	return h.hitTestSelf(layer)
}

// isReplacedForHitTest reports whether nothing inside layer's box is tested:
// a frame's document and SVG shapes are not here yet.
func isReplacedForHitTest(layer *PaintLayer) bool {
	return isInlineSVGLayer(layer) || layer.Box.Node != nil && html.IsReplacedElement(layer.Box.Node)
}

// isHitInForeground reports whether layer's box is hit in the foreground phase
// and not in a background one: LayoutBlock is hit as a background, an inline or
// replaced box as content (IsInSelfHitTestingPhase, core/layout/
// layout_block.h:212, layout_box.h:448 and layout_replaced.h:139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isHitInForeground(layer *PaintLayer) bool {
	return isInlineItemOfLine(layer) || isReplacedForHitTest(layer) && !isBlockLevelControl(layer)
}

// isBlockLevelControl reports whether layer is of a block-level form control
// that is hit as a block: louis14 sizes it as a replaced element, and Blink lays
// it out as a block. One on a line or in a flex or grid container is hit
// atomically (PhysicalFragment::IsPaintedAtomically, core/layout/
// physical_fragment.h:290 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isBlockLevelControl(layer *PaintLayer) bool {
	if !isFormControl(layer.Box) || isInlineBlockControl(layer.Box) {
		return false
	}
	node, parent := layer.Box.Node, layer.Box.Parent
	if node.TagName == "input" {
		switch html.InputTypeName(node) {
		case "image": // a LayoutImage
			return false
		case "range": // its slider container, which has no box here, fills it and is a flex item
			return false
		}
	}
	return parent != nil && !parent.IsLineBox && !isFlexOrGridContainer(parent.Style)
}

// isFormControl reports whether box is of a form control that louis14 sizes as a
// replaced element.
func isFormControl(box *layout.Box) bool {
	return box.Node != nil && box.Node.IsHTMLElement() && html.IsSemiReplacedElementTag(box.Node.TagName)
}

// isInlineBlockControl reports whether box is of a form control with the display
// of a part of a table, which Blink makes an inline-block if the theme draws the
// control (LayoutTheme::AdjustStyle, core/layout/layout_theme.cc:290-308 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). layoutObjectDisplay of pkg/layout
// does so only for a table column, by the test of isThemedFormControl there.
func isInlineBlockControl(box *layout.Box) bool {
	if !isFormControl(box) || box.Style == nil {
		return false
	}
	switch box.Style.GetDisplay() {
	case css.DisplayTableCell, css.DisplayTableRow, css.DisplayTableRowGroup,
		css.DisplayTableHeaderGroup, css.DisplayTableFooterGroup, css.DisplayTableCaption:
	default:
		return false
	}
	if box.Node.TagName == "input" {
		if t := html.InputTypeName(box.Node); t == "image" || t == "file" {
			return false
		}
	}
	return !slices.ContainsFunc([]string{"appearance", "-webkit-appearance"}, func(property string) bool {
		value, _ := box.Style.Get(property)
		return strings.EqualFold(value, "none")
	})
}

// hitTestChildren hit tests layer's flow children, line boxes and floats.
func (h *hitTester) hitTestChildren(layer *PaintLayer, phase hitTestPhase) *html.Node {
	if phase == hitTestFloat {
		for _, c := range slices.Backward(unstacked(layer, layer.FloatChildren)) {
			if hit := h.hitTestFloatChild(c); hit != nil {
				return hit
			}
		}
	}
	if phase == hitTestSelfBlockBackground {
		if defersLineBoxHits(layer) {
			for _, line := range slices.Backward(lineBoxes(layer.Box)) {
				if hit := h.hitTestLineBox(layer, line); hit != nil {
					return hit
				}
			}
		}
		return nil
	}

	// A line box is hit after its children and before the line before it.
	var lines []*layout.Box
	if phase == hitTestForeground {
		lines = lineBoxes(layer.Box)
	}
	hitTestLine := func(line *layout.Box) *html.Node {
		if hit := h.hitTestCulledInlines(layer, line); hit != nil || defersLineBoxHits(layer) {
			return hit
		}
		return h.hitTestLineBox(layer, line)
	}
	for _, c := range slices.Backward(unstacked(layer, layer.FlowChildren)) {
		if line := lineBoxOf(c.Box, layer.Box); line != nil && len(lines) > 0 && lines[len(lines)-1] != line {
			if at := slices.Index(lines, line); at >= 0 {
				for _, later := range slices.Backward(lines[at+1:]) {
					if hit := hitTestLine(later); hit != nil {
						return hit
					}
				}
				lines = lines[:at+1]
			}
		}
		if hit := h.hitTestFlowChild(c, phase); hit != nil {
			return hit
		}
	}
	for _, line := range slices.Backward(lines) {
		if hit := hitTestLine(line); hit != nil {
			return hit
		}
	}
	return nil
}

// hitTestFloatChild hit tests the float c, once: its line asks for it too
// (hitsFloatOfLine).
func (h *hitTester) hitTestFloatChild(c *PaintLayer) *html.Node {
	hit, ok := h.floats[c]
	if !ok {
		hit = h.hitTestLayer(c, nil)
		h.floats[c] = hit
	}
	return hit
}

// hitTestFlowChild hit tests in one phase the flow child c of a layer, as
// paintDescendantPhase paints it: a self-painting one, or an atomic inline,
// whole in the foreground (HitTestBlockChildren, box_fragment_painter.cc:2901, and
// HitTestInlineChildBoxFragment, box_fragment_painter.cc:2779).
func (h *hitTester) hitTestFlowChild(c *PaintLayer, phase hitTestPhase) *html.Node {
	if isFrameDocumentRoot(c.Box) {
		return nil
	}
	if hitsAsLayer(c) {
		if phase == hitTestForeground {
			return h.hitTestLayer(c, nil)
		}
		return nil
	}
	if h.isHitTestCulled(c) {
		return nil
	}
	if phase == hitTestForeground {
		if hit := h.hitTestOverflowControls(c); hit != nil {
			return hit
		}
	}
	hit := h.hitTestContents(c, phase)
	if hit == nil && phase == hitTestDescendantBlockBackgrounds {
		hit = h.hitTestContents(c, hitTestSelfBlockBackground)
	}
	return hit
}

// hitsAsLayer reports whether the flow child c is hit as a whole. It is
// paintsAsLayer but for
//   - a form control that Blink makes an inline-block, which is atomic;
//   - a block-level form control, and the legend and the anonymous content box
//     of a <fieldset>: isAtomicInlineForPaint may take them for a replaced
//     element or a flex item, and Blink hits them in phases, as any block
//     (HitTestBlockChildren, core/paint/box_fragment_painter.cc:2870 @
//     a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hitsAsLayer(c *PaintLayer) bool {
	if isInlineBlockControl(c.Box) {
		return true
	}
	parent := c.Box.Parent
	if isBlockLevelControl(c) || (parent != nil && parent.IsFieldsetContainer) {
		return createsStackingContext(c.Box) || isOutOfFlowForPaint(c)
	}
	return paintsAsLayer(c)
}

// hitTestSelf hit tests layer's own box, or its text. A table cell that
// empty-cells hides is hidden for paint and not hit.
func (h *hitTester) hitTestSelf(layer *PaintLayer) *html.Node {
	box := layer.Box
	if layer.inlinePaintGroup != nil || layer.documentElementLayer != nil {
		return nil
	}
	// Table rows and row groups are never hit (box_fragment_painter.cc:2524-2530),
	// but a replaced element or a form control is no part of a table.
	if (layer.EmptyCellHide || isTableRow(box) || isTableRowGroup(box.Style)) && !html.IsReplacedOrFormControl(box.Node) {
		return nil
	}
	// The box's own rect is tested first, as few boxes are at the point.
	location := &h.boxState(box).location
	border := blockRectForHitTest(box)
	rect := border
	inline := isInlineItemOfLine(layer)
	if inline {
		s := geometry.ToPixelSnappedRect(border)
		rect = toLayoutRect(float64(s.Min.X), float64(s.Min.Y), float64(s.Dx()), float64(s.Dy()))
	}
	if !location.intersects(rect) || !h.isVisibleToHitTest(layer) {
		return nil
	}
	// An inline item is only hit where its line box is, which is not snapped
	// (box_fragment_painter.cc:2682).
	if line := box.Parent; inline && line != nil && line.IsLineBox && !location.intersects(lineOverflowRect(line)) {
		return nil
	}
	if h.locationInClip(box, h.r.clipTree.localBorderBoxClip(box)) == nil || layer.HasCSSClip && !h.insideOwnClip(layer, clipNodeCssClip) {
		return nil
	}
	if hasBorderRadius(layer) && !location.intersectsRounded(PixelSnappedContouredBorder(layer.BorderRadius, border)) {
		return nil
	}
	return nodeForHitTest(box)
}

// blockRectForHitTest returns the border box that Blink tests for box.
func blockRectForHitTest(box *layout.Box) geometry.PhysicalRect {
	if box.IsColumnBox {
		return columnTextRect(box)
	}
	return fragmentRect(box)
}

// columnTextRect returns the area of column that is hit. A column is not hit
// itself (PhysicalFragment::IsInSelfHitTestingPhase, core/layout/
// physical_fragment.h:355 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), but the
// anonymous block that Blink puts around text in a multicol container is
// (AllowsInlineChildren, core/layout/layout_block_flow.cc:82 @ the same).
// Layout makes no such block and puts the line boxes in the column. The block
// reaches the end of its last line, and also fills each column but the last
// before a spanner or the end of the container.
func columnTextRect(column *layout.Box) geometry.PhysicalRect {
	lines := lineBoxes(column)
	if len(lines) == 0 {
		return geometry.PhysicalRect{}
	}
	rect, lastLine := fragmentRect(column), fragmentRect(lines[len(lines)-1])
	text := rect
	switch wdm := layout.NewWritingDirectionMode(column.Parent.Style); {
	case wdm.IsHorizontal():
		text.Size.Height = lastLine.Bottom().Sub(rect.Offset.Top)
	case wdm.IsFlippedBlocks():
		text.Offset.Left = lastLine.Offset.Left
		text.Size.Width = rect.Right().Sub(lastLine.Offset.Left)
	default:
		text.Size.Width = lastLine.Right().Sub(rect.Offset.Left)
	}
	siblings := column.Parent.Children
	rest := siblings[slices.Index(siblings, column)+1:]
	next := slices.IndexFunc(rest, func(b *layout.Box) bool { return !isOutOfFlow(b) })
	if next >= 0 && rest[next].IsColumnBox {
		return text.UniteEvenIfEmpty(rect)
	}
	return text
}

// isInlineItemOfLine reports whether layer is of a text or an inline box
// fragment.
func isInlineItemOfLine(layer *PaintLayer) bool {
	return isTextFragment(layer.Box) || isPureInlineForPaint(layer)
}

// hitTestCulledInlines hit tests the inlines on a line of layer's box that have
// no box fragment there, over the area of the texts and boxes in them
// (HitTestCulledInlineAncestors, box_fragment_painter.cc:202-272, and
// LayoutInline::HitTestCulledInline, core/layout/layout_inline.cc:602 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is for a point where none of
// those was hit, as they are hidden or take no pointer events.
func (h *hitTester) hitTestCulledInlines(layer *PaintLayer, line *layout.Box) *html.Node {
	location := h.locationInClip(layer.Box, h.r.clipTree.contentsClip(layer.Box))
	if location == nil {
		return nil
	}
	hasBox := func(node *html.Node) bool {
		return slices.ContainsFunc(line.Children, func(c *layout.Box) bool { return c.Node == node && isInlineBoxFragment(c) })
	}
	container := nodeForHitTest(layer.Box)
	for _, c := range slices.Backward(line.Children) {
		if c.Node == nil || c.IsEllipsis || isFloat(c) || isOutOfFlow(c) || !location.intersects(fragmentRect(c)) {
			continue
		}
		node := c.Node
		if !isTextFragment(c) {
			node = html.LayoutTreeBuilderTraversalParent(node)
		}
		for ; node != nil && node != container && !hasBox(node); node = html.LayoutTreeBuilderTraversalParent(node) {
			style := h.styleOf(node)
			if style != nil && style.GetDisplay() != css.DisplayContents && style.GetVisibility() == "visible" && h.takesPointerEvents(node) {
				return node
			}
		}
	}
	return nil
}

// nodeForHitTest returns the node a hit on box is one on: its own, for an
// anonymous box that of the box it is in, which for a block in an inline is the
// inline (LayoutObject::NodeForHitTest, core/layout/layout_object.cc:4244 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and HitTestBlockChildren,
// box_fragment_painter.cc:2901).
func nodeForHitTest(box *layout.Box) *html.Node {
	for ; box != nil; box = box.Parent {
		if box.Node != nil {
			return box.Node
		}
		if box.IsBlockInInline {
			if node := anonymousBoxParent(box); node != nil {
				return node
			}
		}
	}
	return nil
}

// isVisibleToHitTest reports whether layer's box is visible and takes pointer
// events (ComputedStyle::VisibleToHitTesting, core/style/computed_style.h:2046 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h *hitTester) isVisibleToHitTest(layer *PaintLayer) bool {
	return layer.Visible && h.takesPointerEvents(nodeForHitTest(layer.Box))
}

// takesPointerEvents reports whether the used pointer-events of node is not
// none (ComputedStyle::UsedPointerEvents, core/style/computed_style.h:1859 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an inert element has none.
func (h *hitTester) takesPointerEvents(node *html.Node) bool {
	return !html.IsInert(node) && h.inheritedValue(node, "pointer-events") != "none"
}

// inheritedValue returns, in lower case, the value node has of an inherited
// property that css.Style does not inherit: the nearest declared one, or "".
func (h *hitTester) inheritedValue(node *html.Node, property string) string {
	for ; node != nil; node = html.LayoutTreeBuilderTraversalParent(node) {
		style := h.styleOf(node)
		if style == nil {
			continue
		}
		value, _ := style.Get(property)
		if value = strings.ToLower(value); value != "" && value != "inherit" && value != "unset" {
			return value
		}
	}
	return ""
}

// styleOf returns the computed style of node: that of its box, or, for an
// element without one, such as a display: contents one, that of the latest
// style recalc. It is nil when neither exists.
func (h *hitTester) styleOf(node *html.Node) *css.Style {
	if box := h.r.nodeBoxIndex[node]; box != nil && box.Style != nil {
		return box.Style
	}
	style, _ := node.ComputedStyle.(*css.Style)
	return style
}

// hitTestOverflowControls hit tests layer's scrollbars, which are over its
// content (LayoutBox::HitTestOverflowControl, core/layout/layout_box.cc:1914 @
// feb46ee808abee961e9321277b70b55697d3f8ad; PaintLayerScrollableArea::
// HitTestOverflowControls, core/paint/paint_layer_scrollable_area.cc:2212 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Which boxes have one is
// paintScrollbars' rule.
func (h *hitTester) hitTestOverflowControls(layer *PaintLayer) *html.Node {
	box := layer.Box
	if box.Node == nil || box.Text != "" || box.Node.TagName == "html" || IsViewportDefiningBody(box) || html.NeverScrolls(box.Node) {
		return nil
	}
	sb := box.ComputeScrollbars(layout.ExcludeScrollbarGutter)
	if sb.Right <= 0 && sb.Left <= 0 && sb.Bottom <= 0 {
		return nil
	}
	location := h.locationInClip(box, h.r.clipTree.localBorderBoxClip(box))
	if location == nil || !h.isVisibleToHitTest(layer) {
		return nil
	}
	padding := fragmentRect(box).Contract(toLayoutStrut(box.Border))
	content := padding.Contract(toLayoutStrut(sb))
	point := geometry.PhysicalRectEnclosingRect(geometry.NewRectF(math.Floor(location.point.X), math.Floor(location.point.Y), 1, 1))
	if padding.Contains(point) && !content.Contains(point) {
		return box.Node
	}
	return nil
}

// lineBoxes returns the line boxes of the inline formatting context of box.
func lineBoxes(box *layout.Box) []*layout.Box {
	var lines []*layout.Box
	for _, c := range box.Children {
		if c.IsLineBox {
			lines = append(lines, c)
		} else if c.Style == nil {
			lines = append(lines, lineBoxes(c)...)
		}
	}
	return lines
}

// lineOverflowRect returns the area of line and the boxes on it, for Blink's ink
// overflow of a line box, which also has their glyphs and shadows.
func lineOverflowRect(line *layout.Box) geometry.PhysicalRect {
	rect := fragmentRect(line)
	for _, c := range line.Children {
		rect = rect.Unite(fragmentRect(c))
	}
	return rect
}

// lineBoxOf returns the line box of container that box is in, nil for none.
func lineBoxOf(box, container *layout.Box) *layout.Box {
	var line *layout.Box
	for ; box != nil && box != container; box = box.Parent {
		if box.IsLineBox {
			line = box
		}
	}
	return line
}

// defersLineBoxHits reports whether the line boxes of layer's box are hit after
// its negative z-index children (ShouldDeferLineBoxHitToBackground,
// box_fragment_painter.cc:502).
func defersLineBoxHits(layer *PaintLayer) bool {
	return len(layer.NegativeZ) > 0 && createsStackingContext(layer.Box)
}

// hitTestLineBox hit tests the area of a line box of layer's box, a hit on the
// box itself (HitTestLineBoxFragment, box_fragment_painter.cc:2682).
func (h *hitTester) hitTestLineBox(layer *PaintLayer, line *layout.Box) *html.Node {
	box := layer.Box
	location := &h.boxState(box).location
	rect := fragmentRect(line)
	if layer.inlinePaintGroup != nil || !location.intersects(rect) || !h.isVisibleToHitTest(layer) ||
		h.locationInClip(box, h.r.clipTree.contentsClip(box)) == nil {
		return nil
	}
	// HitTestClippedOutByBorder (box_fragment_painter.cc:3196) puts the block's
	// border box at the line box, so of a line box larger than its block only
	// that much is hit.
	border := geometry.PhysicalRect{Offset: rect.Offset, Size: blockRectForHitTest(box).Size}
	if !location.intersectsRounded(PixelSnappedContouredBorder(layer.BorderRadius, border)) ||
		hasBorderRadius(layer) && !location.intersectsRounded(PixelSnappedContouredBorder(layer.BorderRadius, rect)) {
		return nil
	}
	if slices.ContainsFunc(line.Children, func(c *layout.Box) bool { return c.IsBlockInInline }) || h.hitsFloatOfLine(layer, line) {
		return nil
	}
	return nodeForHitTest(box)
}

// hitsFloatOfLine reports whether a float in the line box line of layer is hit:
// the float is tested in a later phase than the line
// (box_fragment_painter.cc:2749-2763).
func (h *hitTester) hitsFloatOfLine(layer *PaintLayer, line *layout.Box) bool {
	for _, c := range unstacked(layer, layer.FloatChildren) {
		if containingLineBox(c.Box) == line && h.hitTestFloatChild(c) != nil {
			return true
		}
	}
	for _, c := range layer.FlowChildren {
		if isPureInlineForPaint(c) && h.hitsFloatOfLine(c, line) {
			return true
		}
	}
	return false
}
