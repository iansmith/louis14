package render

import (
	"slices"

	"mazarin/textshape"

	"louis14/pkg/graphics"
	"louis14/pkg/layout"
)

// clipNodeKind is the property a ClipPaintPropertyNode comes from.
type clipNodeKind int

const (
	// clipNodeCssClip is the CSS `clip` rect (UpdateCssClip).
	clipNodeCssClip clipNodeKind = iota
	// clipNodeOverflowClip is the overflow clip of a box's contents
	// (UpdateOverflowClip).
	clipNodeOverflowClip
	// clipNodePixelMovingFilterClipExpander is the clip the descendants of a
	// box whose filter moves pixels paint under (UpdateFilter,
	// core/paint/paint_property_tree_builder.cc:2512-2532 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It clips nothing
	// (CombineClip, platform/graphics/compositing/paint_chunks_to_cc_layer.cc:
	// 414-415 @ a9f50e52): the filter input is not cut by the clips above it,
	// which clip the filter output instead.
	clipNodePixelMovingFilterClipExpander
)

// ClipPaintPropertyNode is a clip in the clip tree. Mirrors the subset of
// blink::ClipPaintPropertyNode (platform/graphics/paint/
// clip_paint_property_node.h) that FragmentPaintPropertyTreeBuilder builds
// in UpdateCssClip, UpdateFilter (the PixelMovingFilterClipExpander) and
// UpdateOverflowClip
// (core/paint/paint_property_tree_builder.cc:2560-2575, :3039-3139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The clip shape is the owner
// layer's (CSSClipRect / applyOverflowClip, rounded corners included); its
// coordinates are in the owner's transform space.
type ClipPaintPropertyNode struct {
	Layer  *PaintLayer
	Kind   clipNodeKind
	Parent *ClipPaintPropertyNode
	// applied counts this node's entries on the Renderer's clipStack.
	applied int
}

// clipTreeBuilder builds the clip tree for one paint, lazily per box: the
// FragmentPaintPropertyTreeBuilder walk that sets context_.current.clip and
// records each fragment's LocalBorderBoxProperties clip
// (UpdateLocalBorderBoxContext, :2756-2779). The box tree parents an
// absolutely or fixed positioned box under its containing block, so walking
// box parents follows Blink's absolute_position / fixed_position clip
// contexts.
type clipTreeBuilder struct {
	layerByBox map[*layout.Box]*PaintLayer
	contents   map[*layout.Box]*ClipPaintPropertyNode // memo; nil = no clip
}

func newClipTreeBuilder(root *PaintLayer) *clipTreeBuilder {
	b := &clipTreeBuilder{
		layerByBox: make(map[*layout.Box]*PaintLayer),
		contents:   make(map[*layout.Box]*ClipPaintPropertyNode),
	}
	var index func(*PaintLayer)
	index = func(l *PaintLayer) {
		if l == nil {
			return
		}
		if l.Box != nil {
			if _, ok := b.layerByBox[l.Box]; !ok {
				b.layerByBox[l.Box] = l
			}
		}
		for _, list := range [][]*PaintLayer{l.NegativeZ, l.FlowChildren, l.FloatChildren, l.AutoZero, l.PositiveZ} {
			for _, c := range list {
				index(c)
			}
		}
	}
	index(root)
	return b
}

// localBorderBoxClip returns the clip box's painting enters under: the
// contents clip of its containing-block parent. This is the clip of
// FragmentData::LocalBorderBoxProperties without the box's own CssClip,
// which paintLayerContent (pushOwnClips) installs under the box's transform
// as Blink orders it (UpdateCssClip follows UpdateTransform in
// UpdateForSelf), or, for a filtered box, paintLayerWithFilter around the
// filter output.
func (b *clipTreeBuilder) localBorderBoxClip(box *layout.Box) *ClipPaintPropertyNode {
	if b == nil || box == nil || box.Parent == nil {
		return nil
	}
	return b.contentsClip(box.Parent)
}

// contentsClip returns the clip box's descendants paint under: its CSS clip,
// its PixelMovingFilterClipExpander and its overflow clip, in that order, over
// its own LocalBorderBoxProperties clip.
func (b *clipTreeBuilder) contentsClip(box *layout.Box) *ClipPaintPropertyNode {
	if clip, ok := b.contents[box]; ok {
		return clip
	}
	clip := b.localBorderBoxClip(box)
	if layer := b.layerByBox[box]; layer != nil && box.Style != nil {
		if layer.HasCSSClip {
			clip = &ClipPaintPropertyNode{Layer: layer, Kind: clipNodeCssClip, Parent: clip}
		}
		if layer.needsPixelMovingFilterClipExpander() {
			clip = &ClipPaintPropertyNode{Layer: layer, Kind: clipNodePixelMovingFilterClipExpander, Parent: clip}
		}
		if layer.HasClip {
			clip = &ClipPaintPropertyNode{Layer: layer, Kind: clipNodeOverflowClip, Parent: clip}
		}
	}
	b.contents[box] = clip
	return clip
}

// ownClipNode returns the node of the given kind owned by layer, which
// contentsClip created, or nil for a layer outside the indexed tree.
func (b *clipTreeBuilder) ownClipNode(layer *PaintLayer, kind clipNodeKind) *ClipPaintPropertyNode {
	if b == nil || layer.Box == nil {
		return nil
	}
	for n := b.contentsClip(layer.Box); n != nil && n.Layer == layer; n = n.Parent {
		if n.Kind == kind {
			return n
		}
	}
	return nil
}

// applyClipNode installs the clip of the given kind owned by layer on the
// draw context; the caller has Push()ed.
func (r *Renderer) applyClipNode(layer *PaintLayer, kind clipNodeKind) {
	switch kind {
	case clipNodeOverflowClip:
		r.applyOverflowClip(layer)
		return
	case clipNodePixelMovingFilterClipExpander:
		return // clips nothing (CombineClip)
	}
	// The CSS clip rect, in physical coordinates (CSS Writing Modes §7.6).
	cx, cy, cw, ch := pixelSnap(layer.CSSClipRect[0], layer.CSSClipRect[1],
		layer.CSSClipRect[2], layer.CSSClipRect[3])
	r.dc.DrawRectangle(cx, cy, cw, ch)
	// A clip node becomes an anti-aliased ClipRectOp
	// (paint_chunks_to_cc_layer.cc:573-579 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	clipPath(r.dc, graphics.AntiAliased, textshape.ClipOpIntersect)
}

// pushClipNode applies layer's clip of the given kind and records its node
// as the innermost applied clip. Pair with popClipNode.
func (r *Renderer) pushClipNode(layer *PaintLayer, kind clipNodeKind) {
	r.pushClip(layer, kind, r.clipTree.ownClipNode(layer, kind))
}

// needsPixelMovingFilterClipExpander mirrors
// EffectPaintPropertyNode::NeedsPixelMovingFilterClipExpander: a layer whose
// filter moves pixels. The clip tree and paint share it, so every expander
// node is pushed (pushPixelMovingFilterClipExpander).
func (layer *PaintLayer) needsPixelMovingFilterClipExpander() bool {
	return layer.paintsWithFilters() && layer.hasFilterThatMovesPixels()
}

// pushPixelMovingFilterClipExpander pushes layer's expander node, a clip that
// clips nothing, so descendants' clip chains stop at it; it reports whether it
// pushed one. Pair a true result with popClipNode.
func (r *Renderer) pushPixelMovingFilterClipExpander(layer *PaintLayer) bool {
	if !layer.needsPixelMovingFilterClipExpander() {
		return false
	}
	node := r.clipTree.ownClipNode(layer, clipNodePixelMovingFilterClipExpander)
	if node == nil {
		return false
	}
	r.pushClip(layer, clipNodePixelMovingFilterClipExpander, node)
	return true
}

// pushClip applies layer's clip of the given kind and pushes node.
func (r *Renderer) pushClip(layer *PaintLayer, kind clipNodeKind, node *ClipPaintPropertyNode) {
	r.dc.Push()
	r.applyClipNode(layer, kind)
	r.clipStack = append(r.clipStack, node)
	if node != nil {
		node.applied++
	}
}

// innermostClip returns the node on top of the clip stack, nil when it is
// empty or the top entry has no node.
func (r *Renderer) innermostClip() *ClipPaintPropertyNode {
	if len(r.clipStack) == 0 {
		return nil
	}
	return r.clipStack[len(r.clipStack)-1]
}

// pushClipBarrier saves the draw context's state and records an entry without
// a node on the clip stack, for a state that is not a clip of the clip tree: a
// transform, a clip-path, a canvas of its own. switchToClip ends no clip below
// it, which lies in another space or on another canvas. Every state saved
// around the painting of a layer needs one, or switchToClip would restore that
// state in place of a clip. Pair with popClipNode.
func (r *Renderer) pushClipBarrier() {
	r.dc.Push()
	r.clipStack = append(r.clipStack, nil)
}

// popClipNode undoes pushClipNode or pushClipBarrier.
func (r *Renderer) popClipNode() {
	if node := r.innermostClip(); node != nil {
		node.applied--
	}
	r.clipStack = r.clipStack[:len(r.clipStack)-1]
	r.dc.Pop()
}

// switchToClip makes target the innermost applied clip: it ends the applied
// clips that are not target or above it in the clip tree, then applies the
// missing ones, outermost first. With a nil target it ends all clips. It
// returns the function that restores the clips. Blink paints each chunk in
// its own property tree state, and ConversionContext::SwitchToClip and
// EndClips walk from one chunk's clip to the next (platform/graphics/
// compositing/paint_chunks_to_cc_layer.cc:483, :909 @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159); :466, :834 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 paints immediately, so it
// switches around each layer.
func (r *Renderer) switchToClip(target *ClipPaintPropertyNode) (restore func()) {
	var ended, started []*ClipPaintPropertyNode
	for n := r.innermostClip(); n != nil && !n.isAncestorOf(target); n = r.innermostClip() {
		ended = append(ended, n)
		r.popClipNode()
	}
	for n := target; n != nil && n.applied == 0; n = n.Parent {
		started = append(started, n)
	}
	r.startClips(started)
	return func() {
		for range started {
			r.popClipNode()
		}
		r.startClips(ended)
	}
}

// startClips applies clips, which holds the innermost one first.
func (r *Renderer) startClips(clips []*ClipPaintPropertyNode) {
	for _, n := range slices.Backward(clips) {
		r.pushClip(n.Layer, n.Kind, n)
	}
}

// isAncestorOf reports whether n is other or a node above it.
func (n *ClipPaintPropertyNode) isAncestorOf(other *ClipPaintPropertyNode) bool {
	for ; other != nil; other = other.Parent {
		if other == n {
			return true
		}
	}
	return false
}

// enterLocalBorderBoxClip switches the draw context to the clip layer's
// painting enters under, its LocalBorderBoxProperties clip, wherever in paint
// order layer paints. A stacking context's z-order lists hold layers from
// anywhere below it: clips between the two may be missing, and an out-of-flow
// box takes its clip from its containing block (UpdateOutOfFlowContext and
// SwitchToOOFContext, core/paint/paint_property_tree_builder.cc:3974, :4111 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :3617-3622, :3750-3754 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which can be outside a clip that is
// applied. The layer stays inside the context's effect, which is not a clip.
// Clips are applied before layer's transform, in the parent's space. A layer
// without a box has no clip of its own and stays under the current ones.
// Returns the function that restores the clips.
func (r *Renderer) enterLocalBorderBoxClip(layer *PaintLayer) (exit func()) {
	if layer.Box == nil {
		return func() {}
	}
	return r.switchToClip(r.clipTree.localBorderBoxClip(layer.Box))
}

// effectCanUseCurrentClipAsOutputClip mirrors FragmentPaintPropertyTreeBuilder::
// EffectCanUseCurrentClipAsOutputClip (core/paint/
// paint_property_tree_builder.cc:1998-2033 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1856-1892 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): whether the clip layer enters under
// clips its whole effect. It does not when an absolute or fixed descendant's
// containing block is outside that clip. The effect then has no output clip:
// all clips end before it, and its contents switch to their own inside it.
func (r *Renderer) effectCanUseCurrentClipAsOutputClip(layer *PaintLayer) bool {
	clip := r.clipTree.localBorderBoxClip(layer.Box)
	return clip == nil || outOfFlowDescendantsContainedBy(layer, clip.Layer.Box)
}
