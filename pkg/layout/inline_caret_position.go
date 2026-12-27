package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/html"
)

// Where the caret is in a line's text: the parts of
// core/layout/inline/inline_caret_position.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad that louis14 has a use for. Its
// affinity is downstream, at which a fragment's start always holds the caret
// (CanResolveInlineCaretPositionBeforeFragment, :49). Not ported: upstream
// affinity, the sides of atomic inlines, bidi control characters beside a
// fragment, and the adjustment at a change of direction
// (AdjustInlineCaretPositionForBidiText).

// resolutionType mirrors ResolutionType (:40): the caret is not in a
// fragment, is in it unless a later one is better, or is in it.
type resolutionType int

const (
	resolutionFailed resolutionType = iota
	resolutionFoundCandidate
	resolutionResolved
)

// ComputeInlineCaretPosition returns the text fragment under root that holds
// the caret at offset, an offset in the text of t as laid out
// (TextOffsetRange), and the item after it on its line. fragment is nil if
// none holds offset, next if fragment ends its line. A hyphen is generated
// text, which never holds the caret. An item hidden by text-overflow is
// searched too: it has its whole range and comes before the one that shows its
// part, so the caret is where it is in the text not truncated. Mirrors
// ComputeInlineCaretPosition (:384-420).
func ComputeInlineCaretPosition(root *Box, t *html.Node, offset int) (fragment, next *Box) {
	var candidate, afterCandidate, first, afterFirst *Box
	// visit looks through the items of b, which is on line, whose last
	// logical leaf is leaf, and reports whether it found the fragment that
	// holds the caret.
	var visit func(b, line, leaf *Box) bool
	visit = func(b, line, leaf *Box) bool {
		items := b.FragmentItems()
		if b.IsLineBox {
			line, leaf = b, LastLogicalLeaf(items, b.IsRTLLine(), true)
		}
		for i, item := range items {
			if item.TextNode == t {
				var after *Box
				if i+1 < len(items) {
					after = items[i+1]
				}
				if first == nil || item.TextOffset.Start < first.TextOffset.Start {
					first, afterFirst = item, after
				}
				canResolveAfter := canResolveInlineCaretPositionAfterFragment(item, line, leaf) &&
					!item.againstLine(line)
				switch tryResolveInlineCaretPositionInTextFragment(item, offset, canResolveAfter) {
				case resolutionResolved:
					fragment, next = item, after
					return true
				case resolutionFoundCandidate:
					// BetterCandidateBetween (:270): the first, unless it is
					// a line break the offset is after (IsUpstreamAfterLineBreak,
					// :255).
					if candidate == nil || (candidate.IsLineBreak && offset == candidate.TextOffset.End) {
						candidate, afterCandidate = item, after
					}
				}
			}
			if visit(item, line, leaf) {
				return true
			}
		}
		return false
	}
	if visit(root, nil, nil) {
		return fragment, next
	}
	// White space collapsed at the start of the node's text is in no
	// fragment. Blink's is not in the text content either, so its offsets are
	// that of the text after it, which the node's first fragment starts with.
	if candidate == nil && first != nil && offset < first.TextOffset.Start {
		return first, afterFirst
	}
	return candidate, afterCandidate
}

// tryResolveInlineCaretPositionInTextFragment mirrors
// TryResolveInlineCaretPositionInTextFragment (:92-170).
func tryResolveInlineCaretPositionInTextFragment(fragment *Box, offset int, canResolveAfter bool) resolutionType {
	r := fragment.TextOffset
	switch {
	case offset < r.Start || offset > r.End:
		return resolutionFailed
	case offset == r.Start || offset < r.End:
		return resolutionResolved
	case !fragment.IsLineBreak && canResolveAfter:
		return resolutionResolved
	}
	return resolutionFoundCandidate
}

// canResolveInlineCaretPositionAfterFragment reports whether the end of
// fragment, on line, holds the caret: not if it is the last logical leaf of
// a line that wraps softly. Mirrors
// CanResolveInlineCaretPositionAfterFragment (:70-89).
func canResolveInlineCaretPositionAfterFragment(fragment, line, leaf *Box) bool {
	return fragment != leaf || !line.HasSoftWrapToNextLine
}

// LastLogicalLeaf returns the last leaf of a line's items in logical order:
// the last at every level of a line in a left-to-right block, the first in a
// right-to-left one, not descending into atomic inlines (InlineCursor::
// MoveToLastLogicalLeaf, core/layout/inline/inline_cursor.cc:1107 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 lists the fragment of
// an inline box beside what the box holds, not around it; skipInlineBoxes
// passes over those that hold nothing.
func LastLogicalLeaf(items []*Box, rtl, skipInlineBoxes bool) *Box {
	for i := range items {
		item := items[len(items)-1-i]
		if rtl {
			item = items[i]
		}
		if skipInlineBoxes && item.IsInlineBox && len(item.Children) == 0 {
			continue
		}
		if len(item.Children) > 0 && (item.Style == nil || !item.Style.IsAtomicInlineDisplay()) {
			return LastLogicalLeaf(item.Children, rtl, skipInlineBoxes)
		}
		return item
	}
	return nil
}

// againstLine reports whether the bidi level of fragment b differs from the
// base level of its line. Blink moves a caret at the end of such a fragment
// to a neighbour (AdjustInlineCaretPositionForBidiText, :247); that is not
// ported, so the end does not resolve and the fragment that starts there
// holds the caret.
func (b *Box) againstLine(line *Box) bool {
	base := DirectionLTR
	if line != nil {
		base = line.BaseDirection
	}
	return b.BidiLevel != base.level()
}

// IsRTLLine reports whether the block of line box b is right to left, which is
// what LastLogicalLeaf goes by. The line itself has a BaseDirection.
func (b *Box) IsRTLLine() bool {
	return b != nil && b.Parent != nil && b.Parent.Style != nil && b.Parent.Style.GetDirection() == css.DirectionRTL
}

// LastTextOffset returns where the fragments of t in root end, in the text of
// t as laid out, or 0 if it has none. A line break that ends the text does not
// count: the caret stays before it. no Blink analog: Blink's OffsetMapping
// leads from the end of the DOM's text there.
func LastTextOffset(root *Box, t *html.Node) int {
	end := 0
	for _, item := range root.FragmentItems() {
		if item.TextNode == t && !item.IsLineBreak {
			end = max(end, item.TextOffset.End)
		}
		end = max(end, LastTextOffset(item, t))
	}
	return end
}
