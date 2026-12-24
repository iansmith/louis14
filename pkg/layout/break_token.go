package layout

import "louis14/pkg/geometry/layoutunit"

// MulticolBreakTokenData mirrors Blink's MulticolBreakTokenData
// (third_party/blink/renderer/core/layout/multicol_break_token_data.h).
// Carries algorithm-specific resume state for tokens emitted by
// MulticolLayoutAlgorithm; nil for tokens emitted by other algorithms.
//
// A typed nullable pointer per algorithm (MulticolData, FieldsetData,
// GridData on BlockBreakToken) stands in for Blink's polymorphic
// BreakTokenAlgorithmData (break_token_algorithm_data.h:16 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a token belongs to one node, so
// at most one of them is set, and each algorithm reads its own without a
// type switch.
type MulticolBreakTokenData struct {
	// ConsumedRowBlockSize is the portion of the current column-row block
	// size that was painted in earlier outer fragmentainers. Mirrors
	// Blink's MulticolBreakTokenData::consumed_row_block_size. Used by
	// MulticolLayoutAlgorithm.offsetInCurrentRow to add row progress
	// before the modulo against row_stride, so a row that overflows an
	// outer fragmentainer can resume mid-stride in the next outer
	// fragmentainer.
	ConsumedRowBlockSize float64
}

// BlockBreakToken captures the state needed to resume layout in the next
// fragmentainer. Mirrors Blink's BlockBreakToken
// (third_party/blink/renderer/core/layout/block_break_token.h).
type BlockBreakToken struct {
	// Node is the layout node this token belongs to.
	Node *LayoutInputNode

	// ConsumedBlockSize is how much of this node's block-size has been
	// consumed by previous fragments. The next fragment starts here.
	ConsumedBlockSize layoutunit.LayoutUnit

	// SequenceNumber is which fragment this is (0-indexed). A
	// break-before token carries none of its own: the node's first
	// fragment follows it (see sequenceNumberAfter).
	SequenceNumber int

	// ChildBreakTokens contains break tokens for children that need to
	// resume. Children completed before the break are omitted.
	//
	// For tokens emitted by MulticolLayoutAlgorithm this list is flat
	// document-order; each entry's Node identifies its role to the
	// MulticolPartWalker (column-content vs spanner vs OOF). Other
	// callers continue treating it as a list of direct-child resume
	// tokens dispatched by Node identity. An inline formatting context
	// resumes through InlineBreakTokens: the next line's start, and its
	// floats continuing in parallel flows.
	ChildBreakTokens []BreakToken

	// IsBreakBefore means the node hasn't started yet — it should
	// begin fresh in the next fragmentainer.
	IsBreakBefore bool

	// IsForcedBreak means the break was caused by a forced break value
	// (break-before:column, break-after:column, etc.) rather than running
	// out of fragmentainer space. Mirrors Blink's BlockBreakToken::IsForcedBreak.
	IsForcedBreak bool

	// IsCausedByColumnSpanner means a column-span:all element caused the break.
	IsCausedByColumnSpanner bool

	// HasSeenAllChildren means all in-flow children have been encountered
	// (some may still be breaking).
	HasSeenAllChildren bool

	// IsAtBlockEnd means layout was past the block-end border edge of the
	// node when it fragmented — i.e. the node's own box finished, but
	// something is overflowing it, establishing a parallel flow.
	// Subsequent content may be placed into the same fragmentainer as a
	// fragment whose break-token carries this flag, as long as it fits.
	// Mirrors Blink's BlockBreakToken::IsAtBlockEnd
	// (block_break_token.h:~287). Set by FinishFragmentation when the
	// parent's box is satisfied but a child still has content to lay out
	// (fragmentation_utils.cc:875, 891).
	//
	// See https://www.w3.org/TR/css-break-3/#parallel-flows.
	IsAtBlockEnd bool

	// MonolithicOverflow is how far monolithic content overflowed the
	// fragmentainer; later fragments steer clear of it. Mirrors Blink's
	// BlockBreakToken::MonolithicOverflow (block_break_token.h:101-111 @
	// a9f50e522efa). Its only original producer, BoxFragmentBuilder::AddResult
	// (box_fragment_builder.cc:532-565), is gated on page fragmentation,
	// which louis14 lacks, so outside hand-built tokens it stays 0.
	MonolithicOverflow float64

	// HasUnpositionedListMarker signals that the list-item's ::marker was not
	// placed during layout and should be seeded again when this break token is
	// resumed in the next fragment. Mirrors Blink's
	// BlockBreakToken::has_unpositioned_list_marker_.
	HasUnpositionedListMarker bool

	// MulticolData carries MulticolLayoutAlgorithm-specific resume state.
	// Nil for tokens emitted by other algorithms. Mirrors Blink's
	// BlockBreakToken::data_ + MulticolBreakTokenData
	// (multicol_break_token_data.h).
	MulticolData *MulticolBreakTokenData

	// FieldsetData is the fieldset container's token data (legend
	// block-size contribution); nil for other nodes. Mirrors Blink's
	// BlockBreakToken::TokenData() holding a FieldsetBreakTokenData
	// (forms/fieldset_break_token_data.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	FieldsetData *FieldsetBreakTokenData

	// GridData is the grid container's token data (the sized grid and how
	// far fragmentation has moved its rows); nil for other nodes. Mirrors
	// Blink's BlockBreakToken::TokenData() holding a GridBreakTokenData
	// (grid/grid_break_token_data.h:42-138 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	GridData *GridBreakTokenData

	// OofStartOffset is the resume position of an OOF child that spans
	// multiple fragmentainers (e.g. an abspos taller than a column).
	// Carried on the OOF child's OWN BlockBreakToken (not the CB's). Zero
	// value (0,0) is the "no resume offset set" state; for non-OOF tokens
	// the field is unused. Phase 25 — mirrors Blink's
	// `BlockBreakToken::oof_start_offset_` (block_break_token.h:259-268)
	// with accessors `OofBlockStartOffset()` / `OofInlineStartOffset()`.
	// Blink mutates this via a `MutableForOofFragmentation` friend; in Go
	// we just write the field directly since BlockBreakToken is not
	// interned.
	OofStartOffset LogicalOffset
}

// CreateBreakBefore returns a break-before token for node: layout of node
// is to start in the next fragmentainer. A list item's token records that its
// outside marker is still unpositioned, so the item's first fragment seeds it
// (block_layout_algorithm.cc:323-328). Mirrors Blink's
// BlockBreakToken::CreateBreakBefore (block_break_token.h:40-50 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), minus the oof_start_offset
// parameter: no louis14 break-before site passes one.
func CreateBreakBefore(node *LayoutInputNode, isForcedBreak bool) *BlockBreakToken {
	return &BlockBreakToken{
		Node:                      node,
		IsBreakBefore:             true,
		IsForcedBreak:             isForcedBreak,
		HasUnpositionedListMarker: node.IsListItem(),
	}
}

// HasBreakToken returns true if there is more content to lay out.
func (t *BlockBreakToken) HasBreakToken() bool {
	return t != nil
}

// IsBreakInside reports whether this token represents a break INSIDE a node —
// i.e. the node already started laying out in a previous fragmentainer and is
// resuming — as opposed to a break *before* the node (which never started).
// Mirrors Blink's IsBreakInside (fragmentation_utils.h:63-67 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// `token && !token->IsBreakBefore() && !token->IsRepeated()`. Louis14 has no
// repeated-content fragmentation, so the IsRepeated clause is absent.
//
// Resumed-fragment sizing (consumed-size subtraction / intrinsic-content
// substitution) applies only under a break-inside token: a break-before token
// carries nothing consumed, so its fragment must size fresh.
func (t *BlockBreakToken) IsBreakInside() bool {
	return t != nil && !t.IsBreakBefore
}

// HasMonolithicOverflow reports whether t carries monolithic overflow from
// an earlier fragmentainer; nil-safe (Blink: token && token->MonolithicOverflow()).
func (t *BlockBreakToken) HasMonolithicOverflow() bool {
	return t != nil && t.MonolithicOverflow > 0
}

// IsFirstForNode reports whether a child resumed with this token (nil when
// not resumed) is producing its first fragment, so a break before it is
// possible. A break-before token — forced or not — means the child has not
// started. Mirrors Blink's is_first_for_node / PhysicalBoxFragment::
// IsFirstForNode as consumed by MovePastBreakpoint (fragmentation_utils.cc:
// 1119-1131 @ a9f50e522efa); a forced break-before cannot fire again at the
// start of a resumed container because there is no container separation
// there (block_layout_algorithm.cc:3160-3169).
func (t *BlockBreakToken) IsFirstForNode() bool {
	return !t.IsBreakInside()
}

// InputBreakToken returns the first child break token for resumption, as a
// block break token, or nil.
func (t *BlockBreakToken) InputBreakToken() *BlockBreakToken {
	if t == nil || len(t.ChildBreakTokens) == 0 {
		return nil
	}
	tok, _ := t.ChildBreakTokens[0].(*BlockBreakToken)
	return tok
}

// sequenceNumberAfter is the sequence number of the fragment that resumes
// from previousBreakToken: 0 for a node's first fragment, which has no
// token or follows a break-before token, else one past the previous
// fragment's. Mirrors the sequence-number half of Blink's
// SetupFragmentBuilderForFragmentation (fragmentation_utils.cc:426-430 @
// a9f50e522efa), which sets it on the builder; louis14 builders carry no
// sequence number, so each token-creating site calls this.
func sequenceNumberAfter(previousBreakToken *BlockBreakToken) int {
	if previousBreakToken == nil || previousBreakToken.IsBreakBefore {
		return 0
	}
	return previousBreakToken.SequenceNumber + 1
}
