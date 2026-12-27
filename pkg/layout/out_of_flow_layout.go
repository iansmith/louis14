package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/html"
)

// OutOfFlowCandidate records an absolutely or fixed positioned child
// discovered during normal layout. Collected by BoxFragmentBuilder,
// resolved by OutOfFlowLayoutPart after the containing block's size
// is known.
//
// Mirrors Blink's OutOfFlowPositionedCandidate.
type OutOfFlowCandidate struct {
	// Node is the layout tree node for the out-of-flow child.
	Node *LayoutInputNode

	// StaticPosition is the position the element would have in normal flow,
	// with edge annotations for alignment. Used when insets are 'auto'.
	// Expressed in the containing block's logical coordinates.
	//
	// Mirrors Blink's LogicalStaticPosition.
	StaticPosition LogicalStaticPosition

	// IsFixedPosition distinguishes position:fixed from position:absolute.
	// Fixed elements propagate past positioned ancestors to the viewport (ICB),
	// unless an ancestor with transform/filter/will-change creates a containing
	// block. Absolute elements stop at the nearest positioned ancestor.
	//
	// Mirrors Blink's NGOutOfFlowPositionedNode::is_for_fragmentation / inline_container
	// type tracking in the candidate.
	IsFixedPosition bool

	// InlineContainer, when non-nil, marks the candidate's containing block
	// as an inline element (CSS 2.1 §10.1.4 / CSS Position 3 §def-cb). The
	// CB geometry is derived from the inline's first-line and last-line
	// fragment rects at OOF resolution time via ComputeInlineContainerGeometry.
	//
	// The DOM node is stored (not the LayoutInputNode) because span
	// background fragments are matched by DOMNode identity during the
	// fragment walk; the style of the inline is available on those fragments.
	//
	// Mirrors Blink's NGOutOfFlowPositionedNode::inline_container.
	InlineContainer *html.Node

	// ContainingNode is the element whose containing block the candidate
	// is laid out against, set when that containing block takes it: an
	// inline containing block's element, the containing block's own, or
	// nil for the initial containing block (Blink's LayoutView). Blink's
	// LayoutObject::ContainerForAbsolutePosition / ContainerForFixedPosition
	// (core/layout/layout_object.cc:1752-1767 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as layout resolved it.
	ContainingNode *html.Node

	// BreakToken is the resume-from break token for this OOF, populated
	// when the OOF spans multiple fragmentainers (e.g. an abspos taller
	// than a column). At resume time it carries OofStartOffset (set on a
	// previous fragment's break token) so the OOF picks up where it left
	// off. Phase 25 — mirrors Blink's `OofPositionedNode::break_token_`
	// (oof_positioned_node.h:171-235; persisted on the base of every
	// derived OOF descendant type).
	BreakToken *BlockBreakToken

	// RequiresContentBeforeBreaking signals that this OOF cannot be
	// pushed past the next fragmentainer break before any content has
	// been placed in the current one. Consumed by break-decision code
	// in the fragmentation utilities. Phase 25 — mirrors Blink's
	// `OofPositionedNode::RequiresContentBeforeBreaking()`
	// (oof_positioned_node.h:212-214).
	RequiresContentBeforeBreaking bool
}

// OutOfFlowLayoutPart lays out the out-of-flow candidates a container
// collected once the container's size is known: those it contains are laid
// out against its padding box (or, in block fragmentation, deferred to the
// fragmentation context root), the others are handed to an ancestor.
//
// Ported from Blink's OutOfFlowLayoutPart (out_of_flow_layout_part.h,
// out_of_flow_layout_part.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Every container constructs one from its builder with
// NewOutOfFlowLayoutPart and calls Run.
type OutOfFlowLayoutPart struct {
	ctx                    *LayoutContext
	containerBuilder       *BoxFragmentBuilder
	containingBlockWDM     WritingDirectionMode
	containingBlockSize    LogicalSize  // padding-box of the containing block (CSS spec §10.3.7)
	containingBlockPadding LogicalEdges // CB's padding, used to adjust child offsets to content-box-relative

	// isAbsoluteContainer / isFixedContainer are the container node's
	// IsAbsoluteContainer / IsFixedContainer (Blink's is_absolute_container_
	// / is_fixed_container_, out_of_flow_layout_part.cc:544-545).
	isAbsoluteContainer bool
	isFixedContainer    bool
	// isRootElement is set for the root element's part, which stands in
	// for the LayoutView.
	isRootElement bool
	// isLayoutView is set for the copy of the root element's part that lays
	// out the top layer, whose boxes only the LayoutView contains.
	isLayoutView bool
	// fixedShift is added to the offset of a fixed-position box when it goes in
	// the builder, for what is taken back from it later: the relative offset
	// of the root element, for the view's (shiftViewFixedBoxes).
	fixedShift LogicalOffset

	// shouldAddOuterFragmentainerChildren defers the candidates the
	// container contains to the fragmentation context root, because the
	// container takes part in block fragmentation (Blink's
	// should_add_outer_fragmentainer_children_, :546-548).
	shouldAddOuterFragmentainerChildren bool
	// isInitialColumnBalancingPass lays the contained candidates out here
	// even then (:1179-1203).
	isInitialColumnBalancingPass bool
	// previousConsumedContentBlockSize is the content block-size the
	// container's earlier fragments consumed, for
	// AdjustFragmentainerDescendant.
	previousConsumedContentBlockSize float64

	// cbOriginInBuilder is the offset of the CB's inline-start/block-start
	// corner within the resolving block's content-box. Non-zero only when
	// the CB is an inline (CSS 2.1 §10.1.4): the inline CB's origin is the
	// start-line union rect's start corner, while the resolved fragment is
	// added as a child of the block — so we shift the final per-candidate
	// AddChild offset by this amount to land it in the block's coordinate
	// space. Zero for normal block CBs (CB == this builder's content box).
	cbOriginInBuilder LogicalOffset

	// contentSize is the container's content-box size, in which the inline
	// containing blocks' line boxes are found (the root's too, whose
	// containing block is the viewport).
	contentSize LogicalSize

	// gridAreaContainingBlock, set by a grid container, returns the grid
	// area that contains a candidate placed within one (its size and its
	// offset in the content box); ok is false for other candidates. The
	// grid branch of Blink's GetContainingBlockInfo
	// (out_of_flow_layout_part.cc:798-834, :902-906 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	gridAreaContainingBlock func(OutOfFlowCandidate) (size LogicalSize, offset LogicalOffset, ok bool)
}

// NewOutOfFlowLayoutPart returns the OutOfFlowLayoutPart of the container
// builder lays out, laid out in space. paddingBoxSize and padding are the
// container's padding-box size and padding (the containing block for the
// candidates it contains); the root element's containing block is the
// initial containing block (the viewport) instead, and the root contains
// every candidate. previousConsumedContentBlockSize is the content
// block-size the container's earlier fragments consumed. Mirrors Blink's
// OutOfFlowLayoutPart constructor (out_of_flow_layout_part.cc:542-613 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's root element stands
// in for the LayoutView, and the caller supplies the padding box because
// louis14 builders do not all have their size and borders set yet.
func NewOutOfFlowLayoutPart(ctx *LayoutContext, builder *BoxFragmentBuilder, space ConstraintSpace, paddingBoxSize LogicalSize, padding LogicalEdges, previousConsumedContentBlockSize float64) *OutOfFlowLayoutPart {
	p := &OutOfFlowLayoutPart{
		ctx:                    ctx,
		containerBuilder:       builder,
		containingBlockWDM:     space.WritingDirection,
		containingBlockSize:    paddingBoxSize,
		containingBlockPadding: padding,
		contentSize: LogicalSize{
			InlineSize: max(0, paddingBoxSize.InlineSize-padding.InlineSum()),
			BlockSize:  max(0, paddingBoxSize.BlockSize-padding.BlockSum()),
		},
	}
	if space.IsRootElement {
		// InitialContainingBlockFixedSize (:531-540) shrunk by the view's
		// border_scrollbar (:599-611), as the view's own padding box is for
		// absolute candidates: the viewport less the view's scrollbars and
		// scrollbar gutters (layoutViewContentRect), with no border or
		// padding. Its origin is the view's content box's, outside the
		// root's border, scrollbar and padding — the root's own candidates
		// are offset in its content box, so that origin lies at minus those
		// edges there — and, for an in-flow root, outside the root's margin
		// too: the view places it at rootOffsetInView. A positioned root is
		// placed by the IMCB math, its margin not counted here.
		p.containingBlockSize = ToLogicalSize(ctx.layoutViewContentRect().Size, space.WritingDirection.WM)
		p.containingBlockPadding = LogicalEdges{}
		rootEdges := builder.BorderScrollbarPadding()
		var inView LogicalOffset
		if node := builder.layoutNode; node != nil && node.Style() != nil && !rootIsOutOfFlow(node.Style()) {
			style, wdm := node.Style(), space.WritingDirection
			inView = rootOffsetInView(style, wdm, p.containingBlockSize,
				paddingBoxSize.InlineSize+ComputeFragmentGeometry(style, wdm).Border.InlineSum())
		}
		p.cbOriginInBuilder = LogicalOffset{
			InlineOffset: -rootEdges.InlineStart - inView.InlineOffset,
			BlockOffset:  -rootEdges.BlockStart - inView.BlockOffset,
		}
		p.isAbsoluteContainer, p.isFixedContainer = true, true
		p.isRootElement = true
		return p
	}
	if node := builder.layoutNode; node != nil {
		p.isAbsoluteContainer = node.IsAbsoluteContainer()
		p.isFixedContainer = node.IsFixedContainer()
	}
	p.shouldAddOuterFragmentainerChildren = InvolvedInBlockFragmentation(space)
	p.isInitialColumnBalancingPass = space.IsInitialColumnBalancingPass
	p.previousConsumedContentBlockSize = previousConsumedContentBlockSize
	return p
}

// Run lays out the candidates collected on the container builder that the
// container contains and returns the others, for an ancestor containing
// block (Blink's AddOutOfFlowDescendant; louis14 hands them up as the
// result's PropagatedOOFCandidates). Mirrors Blink's
// OutOfFlowLayoutPart::Run (out_of_flow_layout_part.cc:615-687 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); a multicol runs
// HandleFragmentation first itself (MulticolLayoutAlgorithm.
// HandleOofFragmentation).
func (p *OutOfFlowLayoutPart) Run() []OutOfFlowCandidate {
	var candidates []OutOfFlowCandidate
	candidates, p.containerBuilder.outOfFlowCandidates = p.containerBuilder.outOfFlowCandidates, nil
	var propagated []OutOfFlowCandidate
	if len(candidates) > 0 {
		propagated = p.LayoutCandidates(candidates)
	} else {
		p.containerBuilder.AdjustFixedposContainingBlockForFragmentainerDescendants(p.previousConsumedContentBlockSize)
		p.containerBuilder.AdjustFixedposContainingBlockForInnerMulticols(p.previousConsumedContentBlockSize)
	}
	if p.isRootElement {
		p.layoutTopLayer()
	}
	return propagated
}

// layoutTopLayer lays out the boxes of the top layer, each with what it
// surfaces before the next, after all others. The view contains them, whatever
// containing block the root element is, and their static position is the view's
// start corner. The last step of Blink's OutOfFlowLayoutPart::Run for the
// LayoutView (out_of_flow_layout_part.cc:640-675 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *OutOfFlowLayoutPart) layoutTopLayer() {
	root := p.containerBuilder.layoutNode
	if root == nil || len(root.topLayerChildren) == 0 {
		return
	}
	view := *p
	view.isLayoutView = true
	view.gridAreaContainingBlock = nil
	relative := ComputeRelativeOffset(root.Style(), p.containingBlockWDM, p.containingBlockSize)
	view.fixedShift = relative
	inView := p.positionedRootOffsetInView().Add(relative)
	view.cbOriginInBuilder.InlineOffset -= inView.InlineOffset
	view.cbOriginInBuilder.BlockOffset -= inView.BlockOffset
	for _, child := range root.topLayerChildren {
		view.LayoutCandidates([]OutOfFlowCandidate{{
			Node:            child,
			IsFixedPosition: child.Style().GetPosition() == css.PositionFixed,
			StaticPosition:  LogicalStaticPosition{Offset: view.cbOriginInBuilder},
		}})
	}
}

// positionedRootOffsetInView returns where the view is about to place the root
// element, whose part p is, when it is out of flow (placeRootInView), which
// cbOriginInBuilder does not count; zero for one in flow, which it does.
func (p *OutOfFlowLayoutPart) positionedRootOffsetInView() LogicalOffset {
	style, wdm := p.containerBuilder.layoutNode.Style(), p.containingBlockWDM
	if !rootIsOutOfFlow(style) {
		return LogicalOffset{}
	}
	edges := p.containerBuilder.BorderScrollbarPadding()
	rootSize := ToPhysicalSize(LogicalSize{
		InlineSize: p.contentSize.InlineSize + edges.InlineSum(),
		BlockSize:  p.contentSize.BlockSize + edges.BlockSum(),
	}, wdm.WM)
	viewSize := ToPhysicalSize(p.containingBlockSize, wdm.WM)
	offset := placeRootInView(style, wdm, viewSize.Width, viewSize.Height, &PhysicalFragment{Size: oldSizeToGeom(rootSize)})
	return NewConverter(wdm, viewSize).ToLogicalOffset(offset, rootSize)
}

// IsContainingBlockForCandidate reports whether the container contains
// candidate: a fixed container contains fixed-position boxes, an absolute
// container absolutely positioned ones. Mirrors Blink's
// OutOfFlowLayoutPart::IsContainingBlockForCandidate
// (out_of_flow_layout_part.cc:2746-2791 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); an inline containing block is
// handled by LayoutCandidates. A column box carries the multicol's node but
// is never a containing block (:2757-2759).
func (p *OutOfFlowLayoutPart) IsContainingBlockForCandidate(candidate OutOfFlowCandidate) bool {
	if p.containerBuilder.IsFragmentainerBoxType() {
		return false
	}
	if candidate.IsFixedPosition {
		return p.isFixedContainer
	}
	return p.isAbsoluteContainer
}

// LayoutCandidates lays out, in order, the candidates the container
// contains — sweeping the candidates each one surfaces (typically fixed
// descendants it does not contain) before its siblings, to keep tree order
// — defers them when the container is involved in block fragmentation, and
// returns the candidates it does not contain. Mirrors Blink's
// OutOfFlowLayoutPart::LayoutCandidates (out_of_flow_layout_part.cc:
// 1178-1291 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A candidate whose
// containing block is an inline is laid out at the first block holding the
// inline's line boxes, against their union rect (the inline branch of
// IsContainingBlockForCandidate, :2780-2788, with ComputeInlineContainingBlocks,
// :916-941); with no box fragment here it is treated as a regular candidate.
func (p *OutOfFlowLayoutPart) LayoutCandidates(candidates []OutOfFlowCandidate) []OutOfFlowCandidate {
	var propagated []OutOfFlowCandidate
	for _, candidate := range candidates {
		if candidate.InlineContainer != nil {
			if inlinePart := p.inlineContainingBlockPart(candidate.InlineContainer); inlinePart != nil {
				candidate.ContainingNode = candidate.InlineContainer
				propagated = append(propagated, p.LayoutCandidates(inlinePart.layoutCandidate(candidate))...)
				continue
			}
			// Not expected: an inline box has a box fragment on each of its
			// lines, empty lines too. Without one there is no geometry to
			// derive a CB from: an enclosing containing block resolves it.
			candidate.InlineContainer = nil
		}
		if !p.IsContainingBlockForCandidate(candidate) {
			propagated = append(propagated, candidate)
			continue
		}
		candidate.ContainingNode = p.containingNode(candidate)
		if p.shouldAddOuterFragmentainerChildren && !p.isInitialColumnBalancingPass {
			// The static position arrives fragment-local in this CB's
			// content-box coordinates; AdjustFragmentainerDescendant makes
			// it CB-stitched. The CB's outgoing fragment isn't built yet, so
			// the parent's PropagateOOFFragmentainerDescendants fills it in.
			d := LogicalOofNodeForFragmentation{Candidate: candidate}
			p.containerBuilder.AdjustFragmentainerDescendant(&d, false, p.previousConsumedContentBlockSize)
			p.containerBuilder.AdjustFixedposContainingBlockForInnerMulticols(p.previousConsumedContentBlockSize)
			p.containerBuilder.AddOutOfFlowFragmentainerDescendant(d)
			continue
		}
		cbPart := p
		if p.gridAreaContainingBlock != nil {
			if size, offset, ok := p.gridAreaContainingBlock(candidate); ok {
				gridPart := *p
				gridPart.containingBlockSize, gridPart.cbOriginInBuilder = size, offset
				gridPart.containingBlockPadding = LogicalEdges{}
				cbPart = &gridPart
			}
		}
		propagated = append(propagated, p.LayoutCandidates(cbPart.layoutCandidate(candidate))...)
	}
	return propagated
}

// containingNode is the element of this containing block for candidate: the
// container's, or for the root element — which stands in for the
// LayoutView and contains every candidate — nil (the initial containing
// block) unless the root element is itself a containing block for it.
func (p *OutOfFlowLayoutPart) containingNode(candidate OutOfFlowCandidate) *html.Node {
	if p.isLayoutView {
		return nil
	}
	if p.isRootElement {
		n := p.containerBuilder.layoutNode
		if n == nil || (candidate.IsFixedPosition && !n.IsFixedContainer()) || (!candidate.IsFixedPosition && !n.IsAbsoluteContainer()) {
			return nil
		}
	}
	return p.containerBuilder.node
}

// inlineContainingBlockPart returns the OutOfFlowLayoutPart that lays out a
// candidate against the union rect of inline's line-box fragments in the
// container builder, or nil when inline produced none here.
func (p *OutOfFlowLayoutPart) inlineContainingBlockPart(inline *html.Node) *OutOfFlowLayoutPart {
	wdm := p.containingBlockWDM
	blockContentPhys := ToPhysicalSize(p.contentSize, wdm.WM)
	inlineGeom := ComputeInlineContainerGeometry(p.containerBuilder.children, inline, wdm, blockContentPhys)
	if inlineGeom == nil {
		return nil
	}
	inlinePart := *p
	inlinePart.containingBlockSize, inlinePart.cbOriginInBuilder = inlineGeom.InlineCBLogical(wdm, blockContentPhys)
	inlinePart.containingBlockPadding = LogicalEdges{}
	return &inlinePart
}

// layoutCandidate lays candidate out against this containing block, adds
// its fragment to the container builder and returns the candidates it
// surfaced, in the container's content-box coordinates. The part of Blink's
// LayoutCandidates after CalculateOffset (out_of_flow_layout_part.cc:
// 1205-1283 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *OutOfFlowLayoutPart) layoutCandidate(candidate OutOfFlowCandidate) []OutOfFlowCandidate {
	info, ok := p.CalculateOffset(candidate)
	if !ok {
		return nil
	}
	// Inline-CB resolutions add cbOriginInBuilder to the offset, so
	// propagated descendants' static positions land in the resolving
	// block's content-box coords (not the inline CB's).
	offset := LogicalOffset{
		InlineOffset: info.Offset.InlineOffset + p.cbOriginInBuilder.InlineOffset,
		BlockOffset:  info.Offset.BlockOffset + p.cbOriginInBuilder.BlockOffset,
	}
	info.result.Fragment.OutOfFlowContainingNode = candidate.ContainingNode
	// The box records the margins ComputeMargins resolved, not the ones its
	// own layout derived from the space it was given (LayoutCandidates passes
	// node_dimensions.margins to AddResult, out_of_flow_layout_part.cc:
	// 1239-1247 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1301-1308 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	setFragmentMargins(info.result.Fragment, info.margins, p.containingBlockWDM)
	builderOffset := offset
	if candidate.IsFixedPosition {
		builderOffset = offset.Add(p.fixedShift)
	}
	p.containerBuilder.AddChild(info.result.Fragment, builderOffset)
	if p.isInitialColumnBalancingPass {
		p.containerBuilder.PropagateTallestUnbreakableBlockSize(info.result.TallestUnbreakableBlockSize)
	}
	return p.propagatedDescendants(info.result, info, offset)
}

// propagatedDescendants returns the OOF descendants childResult surfaced,
// with their static positions translated from the child's content-box
// coordinates into the coordinates childOffset (the child's border-box
// offset) is expressed in. Mirrors BoxFragmentBuilder.PropagateOOFPositionedInfo,
// except the adjustment is applied against the resolved child offset rather
// than a normal-flow block cursor.
func (p *OutOfFlowLayoutPart) propagatedDescendants(childResult *LayoutResult, info OffsetInfo, childOffset LogicalOffset) []OutOfFlowCandidate {
	if len(childResult.PropagatedOOFCandidates) == 0 {
		return nil
	}
	wdm := p.containingBlockWDM
	childGeom, childWDM := info.childGeom, info.childWDM
	childBPLogicalInChild := LogicalEdges{
		InlineStart: childGeom.Border.InlineStart + childGeom.Padding.InlineStart,
		InlineEnd:   childGeom.Border.InlineEnd + childGeom.Padding.InlineEnd,
		BlockStart:  childGeom.Border.BlockStart + childGeom.Padding.BlockStart,
		BlockEnd:    childGeom.Border.BlockEnd + childGeom.Padding.BlockEnd,
	}
	physBPEdges := ToPhysicalEdges(childBPLogicalInChild, childWDM)
	parentBP := ToLogicalEdges(physBPEdges, wdm)
	inlineAdj := childOffset.InlineOffset + parentBP.InlineStart
	blockAdj := childOffset.BlockOffset + parentBP.BlockStart

	needsConv := childWDM.WM != wdm.WM || childWDM.Dir != wdm.Dir
	var childContentPhys PhysicalSize
	if needsConv {
		childContentPhys = PhysicalSize{
			Width:  max(0, childResult.Fragment.Size.WidthF64()-physBPEdges.Left-physBPEdges.Right),
			Height: max(0, childResult.Fragment.Size.HeightF64()-physBPEdges.Top-physBPEdges.Bottom),
		}
	}

	var out []OutOfFlowCandidate
	for _, cand := range childResult.PropagatedOOFCandidates {
		adj := cand
		if needsConv {
			physSP := adj.StaticPosition.ConvertToPhysical(childWDM, childContentPhys)
			adj.StaticPosition = physSP.ConvertToLogical(wdm, childContentPhys)
		}
		adj.StaticPosition.Offset.InlineOffset += inlineAdj
		adj.StaticPosition.Offset.BlockOffset += blockAdj
		out = append(out, adj)
	}
	return out
}

// OffsetInfo is the result of CalculateOffset: the candidate's offset in
// the containing block's content box, the space it was sized in and its
// unfragmented layout result. Mirrors Blink's OutOfFlowLayoutPart::OffsetInfo
// (out_of_flow_layout_part.h:236-268 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 keeps the sizing
// layout's result and space, which a fragmented re-layout starts from
// (GenerateFragment).
type OffsetInfo struct {
	// Offset is the margin-box-adjusted border-box offset in the containing
	// block's content-box coordinates (cbOriginInBuilder not applied).
	Offset LogicalOffset
	// spaceBuilder is the constraint-space builder the candidate was sized
	// with; GenerateFragment copies it.
	spaceBuilder ConstraintSpaceBuilder
	// availableSize is the space's available size, in the containing
	// block's logical coordinates.
	availableSize LogicalSize
	// margins are the used margins, in the containing block's logical
	// coordinates (Blink's node_dimensions.margins).
	margins LogicalEdges
	// result is the unfragmented layout result.
	result    *LayoutResult
	childGeom FragmentGeometry
	childWDM  WritingDirectionMode
}

// CalculateOffset sizes the candidate and resolves its offset against this
// containing block. Mirrors Blink's OutOfFlowLayoutPart::CalculateOffset
// (out_of_flow_layout_part.cc:2150-2342 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) with the IMCB math of
// absolute_utils.cc: build an Inset-Modified Containing Block (IMCB) from
// the resolved insets + static position + alignment; lay out the child with
// an available size derived from that IMCB, fixed to it where the auto
// behavior stretches an auto size; then resolve margins and final insets via
// ComputeMargins / ComputeInsets. ok is false for a candidate without style.
//
// The IMCB math runs in CB-padding-box coordinates. Static positions from
// the candidate are content-box-relative, so we shift them by the CB's
// padding on input and subtract that padding on output — cancelling out in
// the static-based paths, and properly adjusting the inset-based paths.
func (p *OutOfFlowLayoutPart) CalculateOffset(candidate OutOfFlowCandidate) (OffsetInfo, bool) {
	cbInline := p.containingBlockSize.InlineSize
	cbBlock := p.containingBlockSize.BlockSize
	wdm := p.containingBlockWDM

	// Convert logical CB size to physical for percentage resolution of
	// inset properties (top/right/bottom/left percentages resolve against
	// physical width/height, not logical axes).
	cbPhys := ToPhysicalSize(p.containingBlockSize, wdm.WM)

	child := candidate.Node
	childStyle := child.Style()
	if childStyle == nil {
		return OffsetInfo{}, false
	}

	childWDM := NewWritingDirectionMode(childStyle)

	// Static position in CB-content-box coords. Shift to padding-box for
	// IMCB math; we undo the shift when we convert back to the
	// content-box offset that builder.AddChild expects.
	//
	// For inline-CB resolutions the candidate's StaticPosition was captured
	// in the OWNING BLOCK's content-box coords (the line-breaker doesn't
	// know about the inline CB), so subtract cbOriginInBuilder to bring it
	// into the inline CB's coords before IMCB math runs. The final offset
	// is shifted back by the same amount at AddChild time below.
	staticInlinePad := candidate.StaticPosition.Offset.InlineOffset +
		p.containingBlockPadding.InlineStart -
		p.cbOriginInBuilder.InlineOffset
	staticBlockPad := candidate.StaticPosition.Offset.BlockOffset +
		p.containingBlockPadding.BlockStart -
		p.cbOriginInBuilder.BlockOffset
	staticInlineBias := BiasFromStaticEdge(candidate.StaticPosition.InlineEdge)
	staticBlockBias := BiasFromStaticEdge(candidate.StaticPosition.BlockEdge)

	// Resolve physical insets, then convert to logical in CB's WM.
	physOffset := childStyle.GetPositionOffsetResolved(cbPhys.Width, cbPhys.Height)
	insets := PhysicalInsetsToLogical(physOffset, wdm)
	oofInsets := insets.AsOofInsets()

	// Margins and auto-margin flags in the CB's logical coordinates.
	childMargins := ResolveMargins(childStyle, wdm, cbInline)
	rawMargin := childStyle.GetMargin()
	autoInlineStart, autoInlineEnd, autoBlockStart, autoBlockEnd :=
		PhysicalAutoMarginsToLogical(rawMargin, wdm)

	// Child's border+padding in the CB's directions. Percentage padding
	// resolves against the containing block's inline size.
	childGeom := NodeFragmentGeometry(child, childStyle, childWDM, cbInline)
	parallel := wdm.IsVertical() == childWDM.IsVertical()
	var childBPInline, childBPBlock float64
	if parallel {
		childBPInline = childGeom.InlineBorderPadding()
		childBPBlock = childGeom.BlockBorderPadding()
	} else {
		childBPInline = childGeom.BlockBorderPadding()
		childBPBlock = childGeom.InlineBorderPadding()
	}

	// IMCB (padding-box coords). align_self_direction defaults to Block —
	// align-self binds to the block axis in Blink unless explicitly set.
	alignment := ComputeAlignment(childStyle)
	imcb := ComputeInsetModifiedContainingBlock(child.IsTable(),
		LogicalSize{InlineSize: cbInline, BlockSize: cbBlock},
		alignment,
		oofInsets,
		staticInlinePad, staticBlockPad,
		staticInlineBias, staticBlockBias,
		false, // alignSelfDirectionIsInline — block axis default
		wdm, childWDM,
	)

	// --- Pre-layout: constraint-space sizing ---
	// The available size is the IMCB, not the whole containing block: an
	// auto size fits its content within it (ComputeOofInlineDimensions /
	// ComputeOofBlockDimensions resolve against imcb.InlineSize() /
	// imcb.BlockSize(), absolute_utils.cc:619-705, :755-874 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a box at a centered
	// static position gets twice the distance to the nearer edge.
	//
	// The margins come off it, whether the size fits its content or
	// stretches; auto margins are zero for this step (CSS 2.1 §10.3.7), as
	// ResolveMargins has them (ResolveInlineLengthInternal's kStretch and
	// kFitContent, length_utils.cc:46-69, :117-147, and
	// ResolveBlockLengthInternal's kStretch, :178-199; all three at the same
	// lines @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
	// and @ feb46ee808abee961e9321277b70b55697d3f8ad).
	availInline := max(childBPInline, imcb.InlineSize()-childMargins.InlineSum())
	availBlock := cbBlock
	if cbBlock != Indefinite {
		availBlock = max(childBPBlock, imcb.BlockSize()-childMargins.BlockSum())
	}

	// The inset-modified containing block's size, the block-size indefinite
	// where the containing block's is.
	imcbSize := LogicalSize{InlineSize: imcb.InlineSize(), BlockSize: cbBlock}
	if cbBlock != Indefinite {
		imcbSize.BlockSize = imcb.BlockSize()
	}

	// Self alignment and the insets decide whether an auto size in each axis
	// fits its content or stretches. louis14 lays out the form controls as
	// replaced boxes; Blink does not, so they stretch like other boxes.
	fullyReplaced := child.IsReplaced() && !html.IsSemiReplacedElementTag(child.DOMNode.TagName)
	keepsOwnSize := child.IsTable() || fullyReplaced
	inlineAuto := oofAutoSizeBehavior(alignment.InlineAlignment.Position, imcb.HasAutoInlineInset, keepsOwnSize)
	blockAuto := oofAutoSizeBehavior(alignment.BlockAlignment.Position, imcb.HasAutoBlockInset, keepsOwnSize)

	csb := NewConstraintSpaceBuilder(wdm, childWDM, true).
		SetPercentageResolutionSize(LogicalSize{
			InlineSize: cbInline,
			BlockSize:  cbBlock,
		}).
		SetPercentageResolutionInlineSize(cbInline).
		SetInlineAutoBehavior(inlineAuto).
		SetBlockAutoBehavior(blockAuto)
	// The space the box's content is measured in for its automatic minimum
	// size: the whole IMCB, under the auto behaviors above.
	measureCSB := *csb

	// A stretched auto size is fixed to the available size unless an
	// aspect-ratio decides it instead. A replaced box is left to
	// ComputeReplacedSize, which reads the auto behaviors and also applies
	// min/max and the natural ratio.
	useFixedInline := !fullyReplaced &&
		oofSizeStretches(childStyle, wdm, true, inlineAuto)
	useFixedBlock := !fullyReplaced && cbBlock != Indefinite &&
		oofSizeStretches(childStyle, wdm, false, blockAuto)

	var ratio css.AspectRatio
	if useFixedInline || useFixedBlock {
		ratio = boxAspectRatio(p.ctx, child, childStyle)
	}
	if ratio.IsSet {
		// The ratio rules run in the box's own axes.
		own := csb.Build()
		fixInline, fixBlock := &useFixedInline, &useFixedBlock
		ownAvailInline, ownAvailBlock := &availInline, &availBlock
		setOwnBlockAutoBehavior := csb.SetBlockAutoBehavior
		if !parallel {
			fixInline, fixBlock = fixBlock, fixInline
			ownAvailInline, ownAvailBlock = ownAvailBlock, ownAvailInline
			setOwnBlockAutoBehavior = csb.SetInlineAutoBehavior
		}
		// A stretched inline size gives way when may_apply_aspect_ratio
		// holds, or to a size keyword (ComputeOofInlineDimensions,
		// absolute_utils.cc:619-753 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :622-757 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		if mayTransferAspectRatioToInline(logicalBlockSizeValue(childStyle, childWDM), own) ||
			hasSizeKeyword(childStyle, logicalInlineSizeProperty(childWDM)) {
			*fixInline = false
			// The content-based inline size of a ratio box is the one its
			// stretched block size transfers, within the block size's min and
			// max. A box laid out as replaced has its inline min and max
			// applied below; any other applies them to a fixed size itself.
			if *fixBlock && isAutoSizeInDirection(childStyle, childWDM, true) {
				block := clampDefiniteBorderBoxBlock(childStyle, childWDM, own, childGeom, *ownAvailBlock)
				*ownAvailInline = InlineSizeFromAspectRatio(childGeom.BorderBoxPadding(),
					logicalAspectRatio(ratio.Width, ratio.Height, childWDM),
					boxSizingForAspectRatio(childStyle), block)
				*fixInline = true
			}
		}
		// An implicitly stretched block size is left to the ratio too
		// (CanComputeBlockSizeWithoutLayout, absolute_utils.cc:427-452 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :429-454 @
		// feb46ee808abee961e9321277b70b55697d3f8ad), and fits its content
		// where the ratio may apply (may_apply_aspect_ratio,
		// ComputeBlockSizeForFragmentInternal, length_utils.cc:825-843 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :827-845 @
		// feb46ee808abee961e9321277b70b55697d3f8ad), which ComputeReplacedSize reads
		// from the auto behavior.
		if own.BlockAutoBehavior == AutoSizeBehaviorStretchImplicit {
			*fixBlock = false
			setOwnBlockAutoBehavior(AutoSizeBehaviorFitContent)
		}
	}

	// A box louis14 lays out as replaced takes a fixed size as given, so its
	// min and max apply here: Blink's form controls are not replaced, and
	// ComputeOofInlineDimensions and ComputeOofBlockDimensions clamp their
	// auto size (absolute_utils.cc:619-753, :755-874 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :622-757, :759-878 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). ComputeReplacedSize takes the
	// box's own margins off the available size, so an axis that is not fixed
	// gets the whole IMCB.
	if child.IsReplaced() {
		if useFixedInline || useFixedBlock {
			inlineMinMax, blockMinMax := replacedMinMaxSizes(p.ctx, child, csb.Build())
			if !parallel {
				inlineMinMax, blockMinMax = blockMinMax, inlineMinMax
			}
			if useFixedInline {
				availInline = inlineMinMax.ClampSizeToMinAndMax(availInline)
			}
			if useFixedBlock {
				availBlock = blockMinMax.ClampSizeToMinAndMax(availBlock)
			}
		}
		if !useFixedInline {
			availInline = imcbSize.InlineSize
		}
		if !useFixedBlock {
			availBlock = imcbSize.BlockSize
		}
	} else {
		// The margins are off the available size already.
		csb.SetIgnoreMarginsForStretch(geometry.LogicalBoxSides{InlineStart: true, InlineEnd: true, BlockStart: true, BlockEnd: true})
	}

	csb.SetAvailableSize(LogicalSize{InlineSize: availInline, BlockSize: availBlock})
	if useFixedInline {
		csb.SetIsFixedInlineSize(true)
	}
	if useFixedBlock {
		csb.SetIsFixedBlockSize(true)
	}
	childResult := layoutElement(p.ctx, child, csb.Build())

	// A ratio box narrower than its content's min-content is laid out again
	// at that size. A replaced box has no automatic minimum, and a table
	// layout never goes below its own.
	if !child.IsReplaced() && !child.IsTable() && isUsableAspectRatio(childStyle.GetAspectRatio()) {
		measureCSB.SetAvailableSize(imcbSize)
		minInline := oofAutomaticMinInlineSize(p.ctx, child, childGeom, measureCSB.Build())
		if NewLogicalFragment(childWDM, childResult.Fragment).InlineSize() < minInline {
			if parallel {
				availInline = minInline
				csb.SetIsFixedInlineSize(true)
			} else {
				availBlock = minInline
				csb.SetIsFixedBlockSize(true)
			}
			csb.SetAvailableSize(LogicalSize{InlineSize: availInline, BlockSize: availBlock})
			childResult = layoutElement(p.ctx, child, csb.Build())
		}
	}
	childLogical := NewLogicalFragment(wdm, childResult.Fragment)
	usedInline := childLogical.InlineSize()
	usedBlock := childLogical.BlockSize()

	// --- Post-layout: resolve margins and insets via the IMCB ---
	// ComputeMargins handles auto-margin redistribution (centering,
	// one-auto absorption, negative-space start-dominant fallback);
	// ComputeInsets handles non-auto-margin leftover-space distribution
	// via the IMCB's bias (alignment / static edge / one-auto fallback).

	// Inline axis. Start-dominance in CSS 2.1 §10.3.7 picks the
	// direction-start edge in LTR / direction-end in RTL.
	isStartDominantInline := !wdm.IsRTL()
	marginStartI, marginEndI, appliedAutoI := ComputeMargins(
		imcb.InlineSize(),
		childMargins.InlineStart, childMargins.InlineEnd,
		autoInlineStart, autoInlineEnd,
		usedInline, imcb.HasAutoInlineInset,
		isStartDominantInline,
	)
	insetStartI, _ := ComputeInsets(
		cbInline,
		imcb.InlineStart, imcb.InlineEnd,
		imcb.InlineInsetBias,
		imcb.InlineHasDefaultAlignmentOverflow,
		imcb.InlineDefaultInsetBias, imcb.HasInlineDefaultInsetBias,
		imcb.InlineSafeInsetBias, imcb.HasInlineSafeInsetBias,
		marginStartI, marginEndI, usedInline, appliedAutoI,
	)

	// Block axis. When the CB block size is indefinite the IMCB math is
	// not meaningful — fall back to the simple per-case formulas the
	// pre-IMCB code used (which only consults insets that have values).
	var finalBlockOffset float64
	marginStartB, marginEndB := childMargins.BlockStart, childMargins.BlockEnd
	if cbBlock != Indefinite {
		var appliedAutoB bool
		marginStartB, marginEndB, appliedAutoB = ComputeMargins(
			imcb.BlockSize(),
			childMargins.BlockStart, childMargins.BlockEnd,
			autoBlockStart, autoBlockEnd,
			usedBlock, imcb.HasAutoBlockInset,
			true, // block axis is always start-dominant
		)
		insetStartB, _ := ComputeInsets(
			cbBlock,
			imcb.BlockStart, imcb.BlockEnd,
			imcb.BlockInsetBias,
			imcb.BlockHasDefaultAlignmentOverflow,
			imcb.BlockDefaultInsetBias, imcb.HasBlockDefaultInsetBias,
			imcb.BlockSafeInsetBias, imcb.HasBlockSafeInsetBias,
			marginStartB, marginEndB, usedBlock, appliedAutoB,
		)
		finalBlockOffset = insetStartB + marginStartB - p.containingBlockPadding.BlockStart
	} else {
		// Indefinite-block fallback. staticBlockPad is
		// content-box-relative-plus-padding; in either inset-based or
		// static-based case the final conversion subtracts padding so the
		// result comes out content-box-relative.
		var blockPad float64
		switch {
		case insets.HasBlockStart:
			blockPad = insets.BlockStart + childMargins.BlockStart
		case insets.HasBlockEnd:
			// cbBlock is Indefinite here — the child is positioned from
			// bottom, but we have no definite CB. Best effort: anchor the
			// child at inset-end from its own block-size (matches the
			// pre-IMCB formula).
			blockPad = -insets.BlockEnd - childMargins.BlockEnd - usedBlock
		default:
			switch candidate.StaticPosition.BlockEdge {
			case StaticEdgeEnd:
				blockPad = staticBlockPad - childMargins.BlockEnd - usedBlock
			default:
				blockPad = staticBlockPad + childMargins.BlockStart
			}
		}
		finalBlockOffset = blockPad - p.containingBlockPadding.BlockStart
	}

	finalInlineOffset := insetStartI + marginStartI -
		p.containingBlockPadding.InlineStart

	return OffsetInfo{
		Offset:        LogicalOffset{InlineOffset: finalInlineOffset, BlockOffset: finalBlockOffset},
		spaceBuilder:  *csb,
		availableSize: LogicalSize{InlineSize: availInline, BlockSize: availBlock},
		margins: LogicalEdges{
			InlineStart: marginStartI, InlineEnd: marginEndI,
			BlockStart: marginStartB, BlockEnd: marginEndB,
		},
		result:    childResult,
		childGeom: childGeom,
		childWDM:  childWDM,
	}, true
}

// oofAutoSizeBehavior is how an absolutely positioned box's auto size in one
// axis resolves against the inset-modified containing block, given that
// axis's self alignment. Only `stretch` and `normal` fill it, and `normal`
// leaves a table or a replaced box (keepsOwnSize) its own size. Mirrors the
// auto_size_behavior lambda (out_of_flow_layout_part.cc:2458 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, reading GetPosition; :2588 @
// feb46ee808abee961e9321277b70b55697d3f8ad, reading GetComputedPosition).
func oofAutoSizeBehavior(position ItemPosition, hasAutoInset, keepsOwnSize bool) AutoSizeBehavior {
	switch {
	case hasAutoInset:
		return AutoSizeBehaviorFitContent
	case position == ItemPositionStretch:
		return AutoSizeBehaviorStretchExplicit
	case position == ItemPositionNormal && !keepsOwnSize:
		return AutoSizeBehaviorStretchImplicit
	}
	return AutoSizeBehaviorFitContent
}

// isNonStretchableDisplay reports whether a display type has intrinsic
// (content-based) sizing and therefore should not stretch to fill the IMCB
// when both insets are specified. Tables follow CSS 2 §17.5 table sizing,
// independent of the inset-based stretch-fit rule for block-level non-replaced
// elements. Mirrors the node.IsTable() test of Blink's auto_size_behavior
// (out_of_flow_layout_part.cc:2471 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2601 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func isNonStretchableDisplay(style *css.Style) bool {
	return isTableDisplay(style.GetDisplay())
}

// setFragmentMargins records a box's used margins, given in wdm's logical
// coordinates, on its fragment, where CSSOM's resolved margins are read from.
func setFragmentMargins(frag *PhysicalFragment, margins LogicalEdges, wdm WritingDirectionMode) {
	if frag != nil && frag.BoxData != nil {
		frag.BoxData.Margin = ToPhysicalEdges(margins, wdm)
	}
}

// oofAutomaticMinInlineSize is the border-box inline-size, in its own
// writing mode, that an absolutely positioned box with a preferred aspect
// ratio is never narrower than: its content's min-content, no more than its
// max inline-size. Blink asks for it (an auto_min_length of MinIntrinsic)
// where the ratio decides the inline-size: a fit-content one whose
// block-size resolves, or an implicitly stretched one whose block-size also
// is not auto or is stretched explicitly. An explicit stretch never does, nor
// does a box whose inline overflow is not visible (ComputeOofInlineDimensions
// and ComputeMinMaxInlineSizes, absolute_utils.cc:619-753 and
// length_utils.cc:758-800 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// absolute_utils.cc:622-757 and length_utils.cc:760-802 @
// feb46ee808abee961e9321277b70b55697d3f8ad). space is the one the content is
// measured in: the whole inset-modified containing block, under the box's own
// auto behaviors. It is 0 for a box with no such minimum.
func oofAutomaticMinInlineSize(ctx *LayoutContext, node *LayoutInputNode, geom FragmentGeometry, space ConstraintSpace) float64 {
	style := node.Style()
	wdm := space.WritingDirection
	if !mayHaveAutomaticMinInlineSize(style, wdm) {
		return 0
	}

	// The block-size has to resolve (may_apply_aspect_ratio), an auto one
	// only where it stretches, and the ratio has to decide the inline-size.
	if isAutoSizeValue(style, logicalBlockSizeProperty(wdm)) {
		if space.BlockAutoBehavior == AutoSizeBehaviorFitContent ||
			space.AvailableSize.BlockSize.Float64() == Indefinite {
			return 0
		}
	} else if _, ok := ResolveBlockSize(style, wdm, space, geom); !ok {
		return 0
	}
	if !mayTransferAspectRatioToInline(logicalBlockSizeValue(style, wdm), space) {
		return 0
	}

	measured, contentSizes := lazyContentSizes(ctx, node, space, geom, minMaxSizesInput{})
	return ratioAutomaticMinInlineSize(ctx, node, wdm, space, geom, measured, contentSizes) +
		geom.InlineBorderPadding()
}

// hasSizeKeyword reports whether the size property names a content-based
// size, which an auto size behaviour never stretches.
func hasSizeKeyword(style *css.Style, prop string) bool {
	val, _ := style.Get(prop)
	return IsIntrinsicKeyword(val)
}

// oofSizeStretches reports whether the size in one of the containing
// block's axes (inline or block) fills the inset-modified containing
// block: an auto size under a stretching auto size behaviour.
func oofSizeStretches(style *css.Style, cbWDM WritingDirectionMode, inline bool, behavior AutoSizeBehavior) bool {
	return behavior != AutoSizeBehaviorFitContent &&
		isAutoSizeInDirection(style, cbWDM, inline) &&
		!hasSizeKeyword(style, logicalSizeProperty(cbWDM, inline))
}

// logicalSizeProperty is the physical property that is the size in wdm's
// inline or block axis.
func logicalSizeProperty(wdm WritingDirectionMode, inline bool) string {
	if inline {
		return logicalInlineSizeProperty(wdm)
	}
	return logicalBlockSizeProperty(wdm)
}

// isAutoSizeInDirection checks if the child element has auto size in the
// given direction of the containing block's writing mode.
// If inline is true, checks the CB's inline axis; otherwise the block axis.
func isAutoSizeInDirection(childStyle interface {
	Get(string) (string, bool)
	GetLength(string) (float64, bool)
	GetPercentage(string) (float64, bool)
}, cbWDM WritingDirectionMode, inline bool) bool {
	prop := logicalSizeProperty(cbWDM, inline)

	if _, ok := childStyle.GetLength(prop); ok {
		return false
	}
	if _, ok := childStyle.GetPercentage(prop); ok {
		return false
	}
	// CSS Values 4 §10: a math function (calc / min / max / clamp) on
	// width/height is also a definite (non-auto) size — GetLength returns
	// false here because the percent term won't resolve without a base.
	// Mirrors fragment_geometry.Resolve* which DOES resolve such values
	// downstream. Treating it as auto would route the OOF child through
	// the "fill IMCB" stretch-fit path, which then ignores the explicit
	// width entirely (regression in css-values/vh-calc-support-pct).
	// `stretch` is a size of its own too, which the box takes from its
	// available size, less its margins.
	if val, ok := childStyle.Get(prop); ok && (val == "stretch" || css.IsMathFunction(val)) {
		return false
	}
	return true
}

// NodeToLayout is one fragmentainer descendant being laid out at the
// fragmentation context root: the descendant, its offset info, and the
// fragmentainer-relative offset and break token it starts or resumes with.
// Mirrors Blink's OutOfFlowLayoutPart::NodeToLayout / NodeInfo
// (out_of_flow_layout_part.h:198-290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 keeps the containing
// block's relative offset and the sizing part beside it.
type NodeToLayout struct {
	descendant LogicalOofNodeForFragmentation
	offsetInfo OffsetInfo
	// offset is relative to the fragmentainer the node starts or resumes
	// in. It includes the containing block's position:relative offset
	// (Blink's base_container_info.relative_offset): the containing block's
	// fragments are found at link offsets with relative positioning applied.
	offset LogicalOffset
	// originalOffset is the offset in stacked-fragmentainer coordinates
	// (Blink's offset_info.original_offset, out_of_flow_layout_part.cc:
	// 1643-1644).
	originalOffset LogicalOffset
	breakToken     *BlockBreakToken
}

// containingBlockInfo is a fragmentainer descendant's containing block,
// stitched across the fragmentainers: its padding-box size (BoxTotalBlockSize
// for the block-size), its padding, and its content-box offset in
// stacked-fragmentainer coordinates (as if every fragmentainer were stacked
// in the block direction). Mirrors the fragmentation branch of Blink's
// OutOfFlowLayoutPart::GetContainingBlockInfo (out_of_flow_layout_part.cc:
// 842-899 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type containingBlockInfo struct {
	size                 LogicalSize
	padding              LogicalEdges
	contentStackedOffset LogicalOffset
}

// fragmentationContextOOFPart is the OutOfFlowLayoutPart of a block
// fragmentation context root (louis14: the outermost multicol, or the
// limited builder holding an inner multicol's columns in
// LayoutOOFsInMulticol): it lays out the fragmentainer descendants bubbled
// up to the root in its fragmentainers. Mirrors the fragmentation half of
// Blink's OutOfFlowLayoutPart, constructed on the root's container_builder_
// (out_of_flow_layout_part.cc:542-613 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type fragmentationContextOOFPart struct {
	OutOfFlowLayoutPart
	// childFragmentStorage, when set, holds the fragmentainers instead of
	// the container builder's children (Blink's child_fragment_storage_).
	childFragmentStorage *[]logicalChildLink
	// columnBalancingInfo, when set, makes this a column-balancing dry run
	// over childFragmentStorage (Blink's column_balancing_info_).
	columnBalancingInfo *ColumnBalancingInfo
	// delayUnfinishedContainingBlocks makes the fragmentainer descendants
	// whose containing block's last fragment so far has a break token
	// (hasUnfinishedLayout) wait (Blink's delayed_descendants_,
	// out_of_flow_layout_part.cc:1611-1621). False once every containing
	// block has finished.
	delayUnfinishedContainingBlocks bool
	// delayedDescendants are the descendants that waited.
	delayedDescendants []LogicalOofNodeForFragmentation
}

// ColumnBalancingInfo collects what laying out a column line's
// fragmentainer descendants would need — new columns, the minimal space
// shortage, whether a monolithic OOF overflowed — without adding their
// results, so that OOFs affect column balancing. Mirrors Blink's
// OutOfFlowLayoutPart::ColumnBalancingInfo (out_of_flow_layout_part.h:47-84
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// louis14 passes the line's descendants to LayoutFragmentainerDescendants
// rather than storing them here (Blink's
// out_of_flow_fragmentainer_descendants).
type ColumnBalancingInfo struct {
	// MinimalSpaceShortage is the smallest positive space shortage found
	// laying them out in the line's columns (0: none).
	MinimalSpaceShortage float64
	// NumNewColumns is the number of columns they need past the line's.
	NumNewColumns int
	// HasViolatingBreak is set when a monolithic OOF had to overflow.
	HasViolatingBreak bool
}

// PropagateSpaceShortage records a space shortage. Mirrors Blink's
// ColumnBalancingInfo::PropagateSpaceShortage
// (out_of_flow_layout_part.cc:3291-3294 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (info *ColumnBalancingInfo) PropagateSpaceShortage(spaceShortage float64) {
	info.MinimalSpaceShortage = MinPositiveSpaceShortage(info.MinimalSpaceShortage, spaceShortage)
}

// fragmentationContextChildren returns the fragmentainers (and spanners)
// being laid out into. Mirrors Blink's
// OutOfFlowLayoutPart::FragmentationContextChildren.
func (p *fragmentationContextOOFPart) fragmentationContextChildren() *[]logicalChildLink {
	if p.childFragmentStorage != nil {
		return p.childFragmentStorage
	}
	return &p.containerBuilder.children
}

// HandleFragmentation lays out the fragmentainer descendants bubbled up to
// this fragmentation context root, and those of the inner multicols with
// pending OOFs, until none remain, then hands the delayed ones back to the
// container builder. Mirrors Blink's OutOfFlowLayoutPart::HandleFragmentation
// (out_of_flow_layout_part.cc:707-788 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the early return for a nested
// root is the caller's (MulticolLayoutAlgorithm.HandleOofFragmentation). A
// column balancing dry run calls LayoutFragmentainerDescendants directly
// with the line's descendants (Blink's ColumnBalancingInfo branch).
func (p *fragmentationContextOOFPart) HandleFragmentation(fragmentainerProgression LogicalOffset) {
	for p.containerBuilder.HasOutOfFlowFragmentainerDescendants() || p.containerBuilder.HasMulticolsWithPendingOOFs() {
		p.HandleMulticolsWithPendingOOFs()
		var descendants []LogicalOofNodeForFragmentation
		p.containerBuilder.SwapOutOfFlowFragmentainerDescendants(&descendants)
		if len(descendants) > 0 {
			p.LayoutFragmentainerDescendants(&descendants, fragmentainerProgression)
		}
	}
	for _, d := range p.delayedDescendants {
		p.containerBuilder.AddOutOfFlowFragmentainerDescendant(d)
	}
}

// HandleMulticolsWithPendingOOFs lays out the OOFs of every inner multicol
// with pending OOFs, including inner multicols that surface while doing so,
// each once. Mirrors Blink's OutOfFlowLayoutPart::
// HandleMulticolsWithPendingOOFs (out_of_flow_layout_part.cc:1293-1322 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The multicols are handled in
// fragment-tree order (Blink iterates a hash map; louis14 keeps layout
// deterministic).
func (p *fragmentationContextOOFPart) HandleMulticolsWithPendingOOFs() {
	handled := map[*LayoutInputNode]bool{}
	var pending map[*LayoutInputNode]*MulticolWithPendingOOFs
	p.containerBuilder.SwapMulticolsWithPendingOOFs(&pending)
	for len(pending) > 0 {
		multicols, fragments := p.multicolFragments(pending)
		for i, multicol := range multicols {
			p.LayoutOOFsInMulticol(fragments[i], pending[multicol])
			handled[multicol] = true
		}
		// Inner multicols may have been added while handling outer ones.
		pending = nil
		p.containerBuilder.SwapMulticolsWithPendingOOFs(&pending)
		for multicol := range handled {
			delete(pending, multicol)
		}
	}
}

// multicolFragments returns the multicols of pending in tree order, with
// each one's fragments (LayoutBox::PhysicalFragments). No Blink analog for
// the ordering (Blink iterates a hash map); tree order keeps
// HandleMulticolsWithPendingOOFs deterministic.
func (p *fragmentationContextOOFPart) multicolFragments(pending map[*LayoutInputNode]*MulticolWithPendingOOFs) ([]*LayoutInputNode, [][]*PhysicalFragment) {
	multicols := make([]*LayoutInputNode, 0, len(pending))
	for m := range pending {
		if len(m.GetLayoutResults()) > 0 {
			multicols = append(multicols, m)
		}
	}
	slices.SortStableFunc(multicols, func(a, b *LayoutInputNode) int { return a.DOMIndex - b.DOMIndex })
	fragments := make([][]*PhysicalFragment, len(multicols))
	for i, m := range multicols {
		fragments[i] = m.PhysicalFragments()
	}
	return multicols, fragments
}

// LayoutOOFsInMulticol lays out the fragmentainer descendants pending in an
// inner multicol in its columns: the columns of every fragment of the
// multicol (multicolFragments, in order) are collected into a limited
// builder, and the descendants are laid out in them. Columns created for
// OOFs that run past the last one are appended to the last multicol fragment
// that has columns, so they overflow in the inline direction (Blink does not
// put columns into more outer fragmentainers, a documented limitation). The
// candidates the laid-out OOFs surface (a fixed child of an abspos) and the
// inner multicols they bring go to this part's container builder, at the
// multicol's offset. Mirrors Blink's OutOfFlowLayoutPart::LayoutOOFsInMulticol
// (out_of_flow_layout_part.cc:1324-1557 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A fixed box whose fixedpos
// containing block is outside the inner multicol is handed back as a
// fragmentainer descendant contained by it (TransferOutOfFlowCandidates).
// Not ported: outer_context_has_fixedpos_container_'s column consumed-size
// adjustment for an inner multicol that itself breaks across outer
// fragmentainers (:3071-3087).
func (p *fragmentationContextOOFPart) LayoutOOFsInMulticol(multicolFragments []*PhysicalFragment, info *MulticolWithPendingOOFs) {
	first := multicolFragments[0]
	wdm := NewWritingDirectionMode(first.Style)
	limitedBuilder := NewBoxFragmentBuilder(wdm)
	limitedBuilder.SetLayoutNode(first.LayoutNode)
	availableInlineSize := NewLogicalFragment(wdm, first).InlineSize() - NodeFragmentGeometry(first.LayoutNode, first.Style, wdm).InlineBorderPadding()
	columnInlineProgression := ColumnInlineProgression(first.Style, availableInlineSize)

	var multicolChildren []logicalChildLink
	var lastFragmentWithFragmentainer *PhysicalFragment
	var oofNodesToLayout []LogicalOofNodeForFragmentation
	for _, multicolFragment := range multicolFragments {
		// Collect the children of the multicol fragments, with the
		// fragmentainer descendants pending in them. Child offsets are
		// relative to their multicol fragment's content box (louis14's
		// child-link convention; horizontal-tb, like the rest of OOF
		// fragmentation, plan RC-8).
		for _, child := range multicolFragment.Children {
			if child.Fragment == nil {
				continue
			}
			offset := LogicalOffset{InlineOffset: child.Offset.LeftF64(), BlockOffset: child.Offset.TopF64()}
			if child.Fragment.IsFragmentainerBox() {
				lastFragmentWithFragmentainer = multicolFragment
			}
			multicolChildren = append(multicolChildren, logicalChildLink{offset: offset, fragment: child.Fragment})
			var descendants []LogicalOofNodeForFragmentation
			limitedBuilder.PropagateOOFFragmentainerDescendants(child.Fragment, offset, LogicalOffset{}, layoutunit.LayoutUnit{}, nil, nil, &descendants)
			for _, d := range descendants {
				// A descendant whose containing block is inside a column
				// spanner is laid out further up the tree.
				if d.ContainingBlock.Fragment == nil || d.ContainingBlock.IsInsideColumnSpanner {
					continue
				}
				oofNodesToLayout = append(oofNodesToLayout, d)
			}
		}
	}
	if len(oofNodesToLayout) == 0 {
		return
	}

	oldFragmentCount := len(multicolChildren)
	innerPart := &fragmentationContextOOFPart{
		OutOfFlowLayoutPart:  OutOfFlowLayoutPart{ctx: p.ctx, containerBuilder: limitedBuilder, containingBlockWDM: wdm},
		childFragmentStorage: &multicolChildren,
	}
	innerPart.LayoutFragmentainerDescendants(&oofNodesToLayout, LogicalOffset{InlineOffset: columnInlineProgression})

	// Append the columns created for the OOFs to the last multicol fragment
	// that has columns (:1488-1535).
	if len(multicolChildren) > oldFragmentCount && lastFragmentWithFragmentainer != nil {
		for _, child := range multicolChildren[oldFragmentCount:] {
			lastFragmentWithFragmentainer.Children = append(lastFragmentWithFragmentainer.Children, ChildLink{
				Offset:   geometry.PhysicalOffsetFromF64Round(child.offset.InlineOffset, child.offset.BlockOffset),
				Fragment: child.fragment,
			})
		}
		lastFragmentWithFragmentainer.updateScrollableOverflow()
	}

	limitedBuilder.TransferOutOfFlowCandidates(p.containerBuilder, info.MulticolOffset, info)
	var multicolsWithPendingOOFs map[*LayoutInputNode]*MulticolWithPendingOOFs
	limitedBuilder.SwapMulticolsWithPendingOOFs(&multicolsWithPendingOOFs)
	for node, pending := range multicolsWithPendingOOFs {
		p.containerBuilder.AddMulticolWithPendingOOFs(node, pending)
	}
}

// maxOOFFragmentainers bounds the fragmentainers one OOF layout round may
// reach. No Blink analog: Blink relies on every fragmented OOF making
// progress; louis14 guards against a non-advancing break token hanging the
// engine.
const maxOOFFragmentainers = 1000

// LayoutFragmentainerDescendants lays out every fragmentainer descendant in
// the fragmentainers (column boxes) of the container builder, creating
// fragmentainers for those that run past the last one, and repeats for the
// fragmentainer descendants the laid-out OOFs surface. Mirrors Blink's
// OutOfFlowLayoutPart::LayoutFragmentainerDescendants
// (out_of_flow_layout_part.cc:1559-1784 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Not ported: inline
// containing blocks, anchors and repeated fixedpos (pagination).
func (p *fragmentationContextOOFPart) LayoutFragmentainerDescendants(descendants *[]LogicalOofNodeForFragmentation, fragmentainerProgression LogicalOffset) {
	for len(*descendants) > 0 {
		var descendantsToLayout [][]NodeToLayout
		for _, d := range *descendants {
			if p.delayUnfinishedContainingBlocks && d.ContainingBlock.Fragment != nil &&
				hasUnfinishedLayout(d.ContainingBlock.Fragment.LayoutNode) {
				p.delayedDescendants = append(p.delayedDescendants, d)
				continue
			}
			cbInfo, ok := p.GetContainingBlockInfo(d)
			if !ok {
				continue
			}
			cbPart := &OutOfFlowLayoutPart{
				ctx:                    p.ctx,
				containingBlockWDM:     p.containingBlockWDM,
				containingBlockSize:    cbInfo.size,
				containingBlockPadding: cbInfo.padding,
			}
			offsetInfo, ok := cbPart.CalculateOffset(d.Candidate)
			if !ok {
				continue
			}
			// The offset in stacked-fragmentainer coordinates
			// (out_of_flow_layout_part.cc:2636-2641).
			offset := LogicalOffset{
				InlineOffset: cbInfo.contentStackedOffset.InlineOffset + offsetInfo.Offset.InlineOffset,
				BlockOffset:  cbInfo.contentStackedOffset.BlockOffset + offsetInfo.Offset.BlockOffset,
			}
			originalOffset := offset
			blockEstimate := NewLogicalFragment(p.containingBlockWDM, offsetInfo.result.Fragment).BlockSize()
			startIndex := p.ComputeStartFragmentIndexAndRelativeOffset(blockEstimate, &offset)
			if startIndex >= maxOOFFragmentainers {
				continue
			}
			for len(descendantsToLayout) <= startIndex {
				descendantsToLayout = append(descendantsToLayout, nil)
			}
			descendantsToLayout[startIndex] = append(descendantsToLayout[startIndex], NodeToLayout{
				descendant:     d,
				offsetInfo:     offsetInfo,
				offset:         offset,
				originalOffset: originalOffset,
			})
		}

		var fragmentedDescendants []NodeToLayout
		for index := 0; index < len(descendantsToLayout) && index < maxOOFFragmentainers; index++ {
			children := *p.fragmentationContextChildren()
			if index >= len(children) && p.columnBalancingInfo != nil {
				p.columnBalancingInfo.NumNewColumns++
			}
			lastHasBreakInside := false
			// Skip over any column spanners.
			if index >= len(children) || children[index].fragment.IsFragmentainerBox() {
				lastHasBreakInside = p.LayoutOOFsInFragmentainer(descendantsToLayout[index], index, fragmentainerProgression, &fragmentedDescendants)
			}
			// Extend descendantsToLayout when an OOF fragments into a
			// fragmentainer past the last one listed (:1730-1735).
			if index == len(descendantsToLayout)-1 &&
				(lastHasBreakInside || (len(fragmentedDescendants) > 0 && index+1 < len(*p.fragmentationContextChildren()))) {
				descendantsToLayout = append(descendantsToLayout, nil)
			}
		}

		// Sweep the fragmentainer descendants the laid-out OOFs bubbled up
		// to the container builder (nested abspos) — not in a column
		// balancing dry run, which propagates none (:1771-1773).
		*descendants = nil
		if p.columnBalancingInfo == nil {
			p.containerBuilder.SwapOutOfFlowFragmentainerDescendants(descendants)
		}
	}
}

// GetContainingBlockInfo builds the stitched containing-block info for a
// fragmentainer descendant (see containingBlockInfo): the padding box of its
// containing block, from the containing block's fragment (inline-size) and
// all its fragments (BoxTotalBlockSize), at the descendant's
// stacked-fragmentainer containing-block offset. ok is false for a
// descendant without a containing-block fragment. Mirrors the fragmentation
// branch of Blink's OutOfFlowLayoutPart::GetContainingBlockInfo
// (out_of_flow_layout_part.cc:842-899 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *fragmentationContextOOFPart) GetContainingBlockInfo(d LogicalOofNodeForFragmentation) (containingBlockInfo, bool) {
	cbFragment := d.ContainingBlock.Fragment
	if cbFragment == nil || cbFragment.LayoutNode == nil || cbFragment.Style == nil || len(cbFragment.LayoutNode.GetLayoutResults()) == 0 {
		return containingBlockInfo{}, false
	}
	inlineSize := NewLogicalFragment(p.containingBlockWDM, cbFragment).InlineSize()
	totalBlockSize := BoxTotalBlockSize(cbFragment.LayoutNode)
	// The padding box: borders contracted (out_of_flow_layout_part.cc:
	// 864-874 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink does not
	// subtract scrollbars here (a TODO, crbug 1079031); louis14 subtracts
	// the node's (computeScrollbarsForNode), which are none: a scroll
	// container is monolithic, so it never holds a fragmented OOF, and the
	// viewport-defining element, whose style still says it scrolls,
	// reserves nothing of its own. They are computed in the containing
	// block's own writing direction, which decides their sides, and
	// expressed in wdm.
	node, style, wdm := cbFragment.LayoutNode, cbFragment.Style, p.containingBlockWDM
	ownWDM := NewWritingDirectionMode(style)
	border := ComputeBorders(node, style, wdm)
	scrollbar := ToLogicalEdges(ToPhysicalEdges(computeScrollbarsForNode(node, style, ownWDM), ownWDM), wdm)
	return containingBlockInfo{
		size: LogicalSize{
			InlineSize: max(0, inlineSize-border.InlineSum()-scrollbar.InlineSum()),
			BlockSize:  max(0, totalBlockSize-border.BlockSum()-scrollbar.BlockSum()),
		},
		padding:              ComputePadding(node, style, wdm),
		contentStackedOffset: d.ContainingBlock.Offset,
	}, true
}

// ComputeStartFragmentIndexAndRelativeOffset returns the index of the
// fragmentainer an OOF at the stacked-coordinate offset starts in, and makes
// offset relative to that fragmentainer. Past the last fragmentainer it
// extrapolates with the last fragmentainer's block-size. Mirrors Blink's
// OutOfFlowLayoutPart::ComputeStartFragmentIndexAndRelativeOffset
// (out_of_flow_layout_part.cc:3183-3250 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the clipped-container clamp
// is paginated-only and not ported.
func (p *fragmentationContextOOFPart) ComputeStartFragmentIndexAndRelativeOffset(blockEstimate float64, offset *LogicalOffset) int {
	usedBlockSize, currentMaxBlockSize, fragmentainerBlockSize := 0.0, 0.0, 0.0
	children := *p.fragmentationContextChildren()
	childIndex := 0
	for ; childIndex < len(children); childIndex++ {
		child := children[childIndex].fragment
		if !child.IsFragmentainerBox() {
			continue
		}
		fragmentainerBlockSize = ClampedToValidFragmentainerCapacity(NewLogicalFragment(p.containingBlockWDM, child).BlockSize())
		currentMaxBlockSize += fragmentainerBlockSize
		if offset.BlockOffset < currentMaxBlockSize ||
			(offset.BlockOffset == currentMaxBlockSize && blockEstimate == 0) {
			offset.BlockOffset -= usedBlockSize
			return childIndex
		}
		usedBlockSize = currentMaxBlockSize
	}
	remaining := offset.BlockOffset - usedBlockSize
	additional := 0
	if fragmentainerBlockSize > 0 {
		additional = int(math.Floor(remaining / fragmentainerBlockSize))
	}
	offset.BlockOffset = remaining - float64(additional)*fragmentainerBlockSize
	return childIndex + additional
}

// LayoutOOFsInFragmentainer lays out, in the fragmentainer at index, the
// OOFs continuing from the previous one (continuations first) and those
// starting in it, creating the fragmentainer when index is past the last
// one. Continuations it produces replace *fragmentedDescendants. The early
// return omits Blink's !is_last_fragmentainer_so_far condition, which only
// refreshes the last fragmentainer's outgoing break token (louis14 column
// fragments carry none). Reports
// whether an OOF broke inside it. Mirrors Blink's
// OutOfFlowLayoutPart::LayoutOOFsInFragmentainer
// (out_of_flow_layout_part.cc:2904-3026 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *fragmentationContextOOFPart) LayoutOOFsInFragmentainer(pending []NodeToLayout, index int, fragmentainerProgression LogicalOffset, fragmentedDescendants *[]NodeToLayout) bool {
	childrenPtr := p.fragmentationContextChildren()
	numChildren := len(*childrenPtr)
	isNewFragment := index >= numChildren
	continued := *fragmentedDescendants
	*fragmentedDescendants = nil
	if len(pending) == 0 && len(continued) == 0 && !isNewFragment {
		return false
	}

	// Find a non-spanner fragmentainer as a basis.
	lastFragmentainerIndex := min(index, numChildren-1)
	for lastFragmentainerIndex > 0 && !(*childrenPtr)[lastFragmentainerIndex].fragment.IsFragmentainerBox() {
		lastFragmentainerIndex--
	}
	fragmentainerOffset := (*childrenPtr)[lastFragmentainerIndex].offset
	if isNewFragment {
		previous := (*childrenPtr)[lastFragmentainerIndex].fragment
		fragmentainerOffset.InlineOffset += fragmentainerProgression.InlineOffset
		fragmentainerOffset.BlockOffset += fragmentainerProgression.BlockOffset
		*childrenPtr = append(*childrenPtr, logicalChildLink{offset: fragmentainerOffset, fragment: CreateEmptyColumn(p.containingBlockWDM, previous)})
	}
	fragmentainer := (*childrenPtr)[index].fragment
	fragmentainerSize := NewLogicalFragment(p.containingBlockWDM, fragmentainer)
	// The fragmentainer's offset in stacked-fragmentainer coordinates: what
	// the fragmentainers before it hold (Blink's
	// fragmentainer_consumed_block_size_).
	stackedBlockOffset := 0.0
	for _, ch := range (*childrenPtr)[:index] {
		if ch.fragment.IsFragmentainerBox() {
			stackedBlockOffset += ClampedToValidFragmentainerCapacity(NewLogicalFragment(p.containingBlockWDM, ch.fragment).BlockSize())
		}
	}

	hasActualBreakInside := false
	for _, list := range [][]NodeToLayout{continued, pending} {
		for i := range list {
			if p.AddOOFToFragmentainer(&list[i], fragmentainer, fragmentainerSize.BlockSize(), fragmentainerOffset, stackedBlockOffset, fragmentedDescendants) {
				hasActualBreakInside = true
			}
		}
	}
	// Don't update the fragmentainer when performing column balancing.
	if p.columnBalancingInfo == nil {
		fragmentainer.updateScrollableOverflow()
	}
	return hasActualBreakInside
}

// AddOOFToFragmentainer lays the OOF out in the fragmentainer, merges its
// fragment into the fragmentainer (Blink's SimplifiedOofLayoutAlgorithm +
// Merge, simplified_oof_layout_algorithm.cc:14-66 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; louis14 fragments are
// mutable, so the link is appended in place), queues a continuation when it
// broke, and propagates the OOF descendants it surfaced to the container
// builder: regular candidates (e.g. a fixed child whose containing block is
// outside the fragmentation context) at their offset in the root, and
// fragmentainer descendants for the next round. Mirrors Blink's
// OutOfFlowLayoutPart::AddOOFToFragmentainer (out_of_flow_layout_part.cc:
// 3028-3152 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Reports whether
// the OOF broke. Blink's single PropagateOOFPositionedInfo call is split in
// two here (regular candidates, fragmentainer descendants).
func (p *fragmentationContextOOFPart) AddOOFToFragmentainer(n *NodeToLayout, fragmentainer *PhysicalFragment, fragmentainerBlockSize float64, fragmentainerOffset LogicalOffset, fragmentainerStackedBlockOffset float64, fragmentedDescendants *[]NodeToLayout) bool {
	result := p.GenerateFragment(n, fragmentainerBlockSize)
	if result == nil || result.Fragment == nil {
		return false
	}
	brokeInside := false
	if result.BreakToken != nil {
		continuation := *n
		continuation.breakToken = result.BreakToken
		// Resume at the block-start of the next fragmentainer, past any
		// monolithic overflow (:3092-3106).
		continuation.offset.BlockOffset = result.BreakToken.MonolithicOverflow
		*fragmentedDescendants = append(*fragmentedDescendants, continuation)
		brokeInside = true
	}

	// In a column balancing dry run, only note how the OOF affects
	// balancing (:3108-3130). OOFs ignore break rules, but a monolithic one
	// that does not fit overflows instead of moving to the next
	// fragmentainer: that is a violating break.
	if info := p.columnBalancingInfo; info != nil {
		spaceShortage := CalculateSpaceShortage(p.fragmentainerSpace(), result, n.offset.BlockOffset, fragmentainerBlockSize)
		info.PropagateSpaceShortage(spaceShortage)
		if spaceShortage > 0 && result.BreakToken == nil {
			info.HasViolatingBreak = true
		}
		return brokeInside
	}

	offset := n.offset
	conv := NewConverter(p.containingBlockWDM, geomSizeToOld(fragmentainer.Size))
	physOff := conv.ToPhysicalOffset(offset, geomSizeToOld(result.Fragment.Size))
	fragmentainer.Children = append(fragmentainer.Children, ChildLink{
		Offset:   geometry.PhysicalOffsetFromF64Round(physOff.X, physOff.Y),
		Fragment: result.Fragment,
	})

	inRoot := LogicalOffset{
		InlineOffset: fragmentainerOffset.InlineOffset + offset.InlineOffset,
		BlockOffset:  fragmentainerOffset.BlockOffset + offset.BlockOffset,
	}
	// A fixed descendant whose fixedpos containing block is inside this
	// fragmentation context becomes a fragmentainer descendant contained by
	// it, its static position relative to that containing block: the OOF's
	// stacked offset less the containing block's, plus what the OOF's
	// earlier fragments consumed (additional_fixedpos_offset and the
	// fixedpos branch of PropagateOOFPositionedInfo,
	// out_of_flow_layout_part.cc:3057-3070, fragment_builder.cc:783-816 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Relative offsets between
	// the OOF and the containing block are not applied (louis14 finds the
	// containing block's fragments where they were placed).
	fixedposCB := n.descendant.FixedposContainingBlock
	var fixedpos []OutOfFlowCandidate
	if fixedposCB.Fragment != nil {
		if fixedposCBInfo, ok := p.GetContainingBlockInfo(LogicalOofNodeForFragmentation{ContainingBlock: fixedposCB}); ok {
			additional := LogicalOffset{
				InlineOffset: n.originalOffset.InlineOffset - fixedposCBInfo.contentStackedOffset.InlineOffset,
				BlockOffset:  n.originalOffset.BlockOffset - fixedposCBInfo.contentStackedOffset.BlockOffset,
			}
			if n.breakToken != nil {
				additional.BlockOffset += n.breakToken.ConsumedBlockSize.Float64()
			}
			fixedpos = p.propagatedDescendants(result, n.offsetInfo, additional)
		}
	}
	for i, cand := range p.propagatedDescendants(result, n.offsetInfo, inRoot) {
		if fixedpos != nil && cand.IsFixedPosition {
			fixedpos[i].ContainingNode = fixedposContainingNode(fixedposCB, n.descendant.FixedposInlineContainer)
			p.containerBuilder.AddOutOfFlowFragmentainerDescendant(LogicalOofNodeForFragmentation{
				Candidate:               fixedpos[i],
				ContainingBlock:         fixedposCB,
				FixedposContainingBlock: fixedposCB,
				FixedposInlineContainer: n.descendant.FixedposInlineContainer,
			})
			continue
		}
		p.containerBuilder.AddOutOfFlowCandidate(cand)
	}
	// Its fragmentainer descendants' containing-block offsets: the OOF's
	// content-box offset in the fragmentainer, plus the fragmentainer's
	// stacked block offset (containing_block_adjustment,
	// out_of_flow_layout_part.cc:3131-3149).
	contentOffset := offset
	if bd := result.Fragment.BoxData; bd != nil {
		bp := ToLogicalEdges(PhysicalEdges{
			Top: bd.Border.Top + bd.Padding.Top, Right: bd.Border.Right + bd.Padding.Right,
			Bottom: bd.Border.Bottom + bd.Padding.Bottom, Left: bd.Border.Left + bd.Padding.Left,
		}, p.containingBlockWDM)
		contentOffset.InlineOffset += bp.InlineStart
		contentOffset.BlockOffset += bp.BlockStart
	}
	p.containerBuilder.PropagateOOFFragmentainerDescendants(result.Fragment, contentOffset, LogicalOffset{},
		layoutunit.FromFloat64Round(fragmentainerStackedBlockOffset), nil, nil, nil)
	return brokeInside
}

// GenerateFragment lays the OOF out in a fragmentainer: at its resolved
// inline size, with the space it was sized in, set up for fragmentation at
// its offset in the fragmentainer, resuming from its break token. Mirrors
// Blink's OutOfFlowLayoutPart::GenerateFragment (out_of_flow_layout_part.cc:
// 2793-2902 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the space of
// GetFragmentainerConstraintSpace (:3154-3181, kBreakAppealLastResort).
// Divergences: the fragmentainer space is a column one (louis14's only
// fragmentation context root); the available block-size is the one the OOF
// was sized with (the IMCB's, less the margins unless the child takes them
// off itself; the CB's when indefinite) rather than
// offset_info.imcb_block_size.
func (p *fragmentationContextOOFPart) GenerateFragment(n *NodeToLayout, fragmentainerBlockSize float64) *LayoutResult {
	info := n.offsetInfo
	csb := info.spaceBuilder
	usedInline := NewLogicalFragment(p.containingBlockWDM, info.result.Fragment).InlineSize()
	csb.SetAvailableSize(LogicalSize{InlineSize: usedInline, BlockSize: info.availableSize.BlockSize}).
		SetIsFixedInlineSize(true)
	// A monolithic OOF does not take part in block fragmentation: it
	// overflows the fragmentainer in one piece (SetupSpaceBuilderForFragmentation's
	// early return for `child.IsMonolithic() && !child.IsInline()`,
	// fragmentation_utils.cc:321-340 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An OOF is a writing-mode
	// root against its parent, not its containing block
	// (LayoutBox::IsMonolithic, layout_box.cc:3657).
	node := n.descendant.Candidate.Node
	parent := node.Parent()
	isWritingModeRoot := parent != nil && parent.Style() != nil &&
		NewWritingDirectionMode(parent.Style()).WM != NewWritingDirectionMode(node.Style()).WM
	if !node.IsMonolithic(isWritingModeRoot) {
		SetupSpaceBuilderForFragmentation(p.fragmentainerSpace(), n.offset.BlockOffset, fragmentainerBlockSize,
			n.descendant.Candidate.RequiresContentBeforeBreaking, &csb)
	}
	csb.SetBreakToken(n.breakToken)
	space := csb.Build()
	result := layoutElement(p.ctx, node, space)
	if result != nil && result.Fragment != nil {
		result.Fragment.OutOfFlowContainingNode = n.descendant.Candidate.ContainingNode
		// Blink adds this fragment without used margins, so it records the
		// computed ones, auto as zero
		// (BlockNode::UpdateMarginPaddingInfoIfNeeded, block_node.cc:1504-1520
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :1531-1547 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		setFragmentMargins(result.Fragment,
			ResolveMargins(node.Style(), p.containingBlockWDM, space.PercentageResolutionInlineSize),
			p.containingBlockWDM)
	}
	return result
}

// fragmentainerSpace is the part of a fragmentainer's constraint space the
// OOFs laid out in it read: a column, with kBreakAppealLastResort (OOFs
// never break and resume in a subsequent outer fragmentainer). Mirrors the
// space of Blink's GetFragmentainerConstraintSpace
// (out_of_flow_layout_part.cc:3154-3181 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (p *fragmentationContextOOFPart) fragmentainerSpace() ConstraintSpace {
	return ConstraintSpace{
		WritingDirection:       p.containingBlockWDM,
		BlockFragmentationType: FragmentColumn,
		MinBreakAppeal:         BreakAppealLastResort,
	}
}
