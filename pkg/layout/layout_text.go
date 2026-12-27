package layout

import (
	"slices"
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/html"
	textpkg "louis14/pkg/text"
	"louis14/pkg/wtf"
)

// VariableLengthTransformResult is Blink's VariableLengthTransformResult
// (core/layout/layout_view.h:47 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the same struct @
// feb46ee808abee961e9321277b70b55697d3f8ad): the length a text had before a
// text-transform that changed it, and the offset map of the transform.
// Lengths and offsets are bytes of UTF-8.
type VariableLengthTransformResult struct {
	OriginalLength int
	OffsetMap      wtf.TextOffsetMap
}

// RegisterVariableLengthTransformResult is LayoutView::
// RegisterVariableLengthTransformResult (core/layout/layout_view.cc:381-387
// @ feb46ee808abee961e9321277b70b55697d3f8ad; :385 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The text is the DOM text node,
// which stands here for Blink's LayoutText. A nil view keeps nothing.
func (v *LayoutView) RegisterVariableLengthTransformResult(text *html.Node, result VariableLengthTransformResult) {
	if v == nil {
		return
	}
	if v.textToVariableLengthTransformResult == nil {
		v.textToVariableLengthTransformResult = map[*html.Node]*VariableLengthTransformResult{}
	}
	v.textToVariableLengthTransformResult[text] = &result
}

// UnregisterVariableLengthTransformResult is LayoutView::
// UnregisterVariableLengthTransformResult (layout_view.cc:389-393 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :393 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (v *LayoutView) UnregisterVariableLengthTransformResult(text *html.Node) {
	if v != nil {
		delete(v.textToVariableLengthTransformResult, text)
	}
}

// GetVariableLengthTransformResult is LayoutView::
// GetVariableLengthTransformResult (layout_view.cc:395-400 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :399 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and nil for a text whose
// transform kept its length, where Blink asks LayoutText::
// HasVariableLengthTransform first.
func (v *LayoutView) GetVariableLengthTransformResult(text *html.Node) *VariableLengthTransformResult {
	if v == nil {
		return nil
	}
	return v.textToVariableLengthTransformResult[text]
}

// setVariableLengthTransformResult is LayoutText::
// SetVariableLengthTransformResult and ClearHasVariableLengthTransform
// (core/layout/layout_text.cc:941-966 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :941 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the view keeps the offset map
// of a text whose transform changed its length, and drops the one of an
// earlier layout when it no longer does.
//
// The text of a ::first-letter is a node made for it, which paint does not
// ask about: its offsets stay those of the transformed text. Blink has the
// gap too (the TODO of OffsetMappingUnit::Concatenate, core/layout/inline/
// offset_mapping.cc:144 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *LayoutInputNode) setVariableLengthTransformResult(originalLength int, offsetMap *wtf.TextOffsetMap) {
	view := n.DocumentElement().LayoutView()
	if offsetMap.IsEmpty() {
		view.UnregisterVariableLengthTransformResult(n.DOMNode)
		return
	}
	view.RegisterVariableLengthTransformResult(n.DOMNode, VariableLengthTransformResult{OriginalLength: originalLength, OffsetMap: *offsetMap})
}

// previousInPreOrder is LayoutObject::PreviousInPreOrder (core/layout/
// layout_object.cc:1052-1061 @ feb46ee808abee961e9321277b70b55697d3f8ad):
// the last node of the subtree of the sibling before n, or n's parent.
func (n *LayoutInputNode) previousInPreOrder() *LayoutInputNode {
	if n.parent == nil || n.siblingIndex == 0 || n.siblingIndex >= len(n.parent.children) {
		return n.parent
	}
	o := n.parent.children[n.siblingIndex-1]
	for len(o.children) > 0 {
		o = o.children[len(o.children)-1]
	}
	return o
}

// isAnonymousBlockOfInlineRun reports whether n is the anonymous block that
// maybeWrapAnonymousBlocks puts around a run of inline-level children of a
// block container that has block-level children too.
func (n *LayoutInputNode) isAnonymousBlockOfInlineRun() bool {
	return n.isAnonymous && n.Style() != nil && n.parent != nil && !n.parent.IsFieldsetContainer() &&
		isBlockContainerStyle(n.parent.Style()) && n.Style().GetDisplay() == css.DisplayBlock
}

// isWhiteSpaceOfDOMText reports whether n is a text of the DOM that holds
// white space and nothing else: a text Blink may have no LayoutText for
// (textLayoutObjectIsNeeded). Generated content, whose DOM parent is the
// node of a pseudo-element, and the parts of a text that the tree builder
// split for a ::first-letter (the white space before the letter, the text
// after it) are no such texts: Blink has a LayoutTextFragment for them
// whatever they hold (FirstLetterPseudoElement::
// AttachFirstLetterTextLayoutObjects, core/dom/
// first_letter_pseudo_element.cc:518-600 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A part of a split text is
// beside the ::first-letter and is not among the children of its DOM
// parent, which is searched for that only.
func (n *LayoutInputNode) isWhiteSpaceOfDOMText() bool {
	if !n.IsText() {
		return false
	}
	original := originalText(n.DOMNode)
	if original == "" || !containsOnlyWhitespaceOrEmpty(original) {
		return false
	}
	if domParent := n.DOMNode.Parent; domParent == nil || strings.HasPrefix(domParent.TagName, "::") {
		return false
	}
	return !n.isBesideFirstLetterPseudoElement() || n.DOMNode.IndexInParent() >= 0
}

// isBesideFirstLetterPseudoElement reports whether a sibling next to n is
// the box of a ::first-letter.
func (n *LayoutInputNode) isBesideFirstLetterPseudoElement() bool {
	if n.parent == nil {
		return false
	}
	siblings := n.parent.children
	for _, i := range [...]int{n.siblingIndex - 1, n.siblingIndex + 1} {
		if i >= 0 && i < len(siblings) && siblings[i].isFirstLetterPseudoElement() {
			return true
		}
	}
	return false
}

// isFirstLetterPseudoElement reports whether n is the box of a
// ::first-letter, which wrapFirstLetterInChildren puts between the parts of
// the text it split.
func (n *LayoutInputNode) isFirstLetterPseudoElement() bool {
	return n.DOMNode != nil && n.DOMNode.Type == html.ElementNode && n.DOMNode.TagName == "::first-letter"
}

// previousInFlow is the candidate for AttachContext::previous_in_flow of n:
// the node before it among the children that the layout object of its DOM
// parent has when Blink attaches them, which are the children here with the
// anonymous boxes taken away. Floats and out-of-flow positioned boxes do not
// count (LayoutObject::AffectsWhitespaceSiblings, core/layout/
// layout_object.h:2635-2638 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// nor do texts without characters, which have no LayoutText. A text is split
// for a ::first-letter after its siblings are attached, so the letter stands
// for the text it was taken from. The text returned may be white space that
// has no LayoutText either: textLayoutObjectIsNeeded decides.
func (n *LayoutInputNode) previousInFlow() *LayoutInputNode {
	for {
		for n.siblingIndex == 0 {
			if n.parent == nil || !n.parent.isAnonymous {
				return nil
			}
			n = n.parent
		}
		if n.parent == nil || n.siblingIndex >= len(n.parent.children) {
			return nil
		}
		n = n.parent.children[n.siblingIndex-1]
		for (n.isAnonymous || n.isFirstLetterPseudoElement()) && len(n.children) > 0 {
			n = n.children[len(n.children)-1]
		}
		if n.isAnonymous || isOutOfFlowOrFloat(n) || n.IsText() && originalText(n.DOMNode) == "" {
			continue
		}
		return n
	}
}

// dropsWhitespaceChildren reports whether white space between the children
// of a box of this style has no LayoutText: the boxes that
// CanHaveWhitespaceChildren names (core/dom/text.cc:299-317 @
// feb46ee808abee961e9321277b70b55697d3f8ad), a table, its rows and row
// groups, a flex container and a grid container. SVG, frame sets and table
// columns have no text that is laid out here.
func dropsWhitespaceChildren(style *css.Style) bool {
	if style == nil {
		return false
	}
	switch display := style.GetDisplay(); display {
	case css.DisplayFlex, css.DisplayInlineFlex, css.DisplayGrid, css.DisplayInlineGrid:
		return true
	default:
		return isTableDisplay(display) || isTableRowOrSection(style)
	}
}

// textLayoutObjectIsNeeded is Text::TextLayoutObjectIsNeeded with
// CanHaveWhitespaceChildren (core/dom/text.cc:299-362 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :279-323 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for the tree of a document as it
// is parsed: whether Blink has a LayoutText for text. It has none for a text
// without characters, and none for a text of collapsible white space that
// has no inline-level box before it among the in-flow children of its
// parent, that follows a text ending in white space, or that is a child of
// a table, a flex container or a grid container and does not follow a text.
// The tree here keeps those texts; the walk of previousCharacter leaves them
// out.
//
// Blink asks the previous_in_flow of the attach context, which is the node
// before text that has a layout object (Text::AttachLayoutTree, :379-394,
// sets it only for a text that got one). The node before it here
// (previousInFlow) may be white space without one. When text is collapsible
// and that white space ends in white space once transformed, text has none
// either way: after it, or for the reason it has none. When it does not end
// in white space (full-width makes a preserved space U+3000, and a text of
// a display:contents element after it may be collapsible), text has one
// exactly when it has, so it is asked instead. Preserved white space asks
// only, in a table, flex or grid container, whether a text is before it,
// which is so exactly when a text is before all the white space before it:
// that goes back over the white space at every text of it that is asked, so
// a row of n such texts between out-of-flow positioned boxes of a flex or
// grid container that preserves white space is n*n/2 steps.
func (data *InlineItemsData) textLayoutObjectIsNeeded(layoutText *LayoutInputNode) bool {
	for {
		if !layoutText.isWhiteSpaceOfDOMText() {
			return originalText(layoutText.DOMNode) != ""
		}
		parent := layoutText.parent
		for parent != nil && parent.isAnonymous {
			parent = parent.parent
		}
		needsTextBefore := parent != nil && dropsWhitespaceChildren(parent.Style())
		style := layoutText.textStyle()
		preservesBreaks := style != nil && whiteSpacePreservesBreaks(style.GetWhiteSpace())
		if preservesBreaks && !needsTextBefore {
			return true
		}
		previous := layoutText.previousInFlow()
		switch {
		case previous == nil:
			return !needsTextBefore && parent != nil && isLayoutInline(parent)
		case !previous.isLayoutText():
			// IsInline: a box that is not a text and not anonymous is
			// inline-level where it is not block-level. The white space
			// between the parts of a table is gone from the tree here.
			return !needsTextBefore && !isBlockLevel(previous)
		case !previous.isWhiteSpaceOfDOMText():
			return preservesBreaks || !data.endsWithWhitespace(previous)
		case preservesBreaks:
			for previous != nil && previous.isWhiteSpaceOfDOMText() {
				previous = previous.previousInFlow()
			}
			return previous != nil && previous.isLayoutText()
		case data.endsWithWhitespace(previous):
			return false
		}
		layoutText = previous
	}
}

// endsWithWhitespace is EndsWithWhitespace (core/dom/text.cc:295-297 @
// feb46ee808abee961e9321277b70b55697d3f8ad) of the transformed text of a
// LayoutText: that of a <br> is a newline and that of a <wbr> a ZERO WIDTH
// SPACE.
//
// It does not look for the character before the text, which cannot matter:
// only capitalize asks for it, and only to know whether the text begins in
// the middle of a word, whose first character it then leaves as it is. A
// character is titled to letters and marks, never to white space, and
// white space is left as it is, so the text ends in white space after a
// letter exactly when it does after a space; what full-width and
// full-size-kana then make of each character depends on nothing before it.
// So a text whose last character is not kept (it has no transform, is of
// another inline formatting context, or is not collected yet) is
// transformed as after a space. That character is not kept here: it need
// not be the one a text after it is to see (lastTransformedCharacter).
//
// It must not look for it either: this is asked on the way to the
// character before a text, of a text that may be that text or one after it
// (see previousCharacter).
func (data *InlineItemsData) endsWithWhitespace(layoutText *LayoutInputNode) bool {
	if !layoutText.IsText() {
		return layoutText.DOMNode.TagName == "br"
	}
	last, ok := data.lastTransformedCharacters[layoutText]
	if !ok {
		last = lastCharacter(layoutText.transformedTextAfter(' '))
	}
	return textpkg.IsASCIISpace(last)
}

// hasLayoutObject reports whether n is in Blink's tree: every node is but a
// text without a LayoutText.
func (data *InlineItemsData) hasLayoutObject(n *LayoutInputNode) bool {
	return !n.IsText() || data.textLayoutObjectIsNeeded(n)
}

// startsWithInlineLevelChild reports whether the first of children that
// Blink's tree has (hasLayoutObject) is inline-level: neither a float nor an
// out-of-flow positioned box.
func (data *InlineItemsData) startsWithInlineLevelChild(children []*LayoutInputNode) bool {
	for _, child := range children {
		if data.hasLayoutObject(child) {
			return !isOutOfFlowOrFloat(child)
		}
	}
	return false
}

// lastInBlinkTree is the last of children that Blink's tree has, or nil.
func (data *InlineItemsData) lastInBlinkTree(children []*LayoutInputNode) *LayoutInputNode {
	for _, child := range slices.Backward(children) {
		if data.hasLayoutObject(child) {
			return child
		}
	}
	return nil
}

// hasInlineLevelChild reports whether one of children is inline-level in
// Blink's tree: neither a float, nor an out-of-flow positioned box, nor a
// text without a LayoutText. It looks from the end, where a run of
// inline-level children has one.
func (data *InlineItemsData) hasInlineLevelChild(children []*LayoutInputNode) bool {
	for _, child := range slices.Backward(children) {
		if !isOutOfFlowOrFloat(child) && data.hasLayoutObject(child) {
			return true
		}
	}
	return false
}

// hasInFlowSiblingBefore reports whether a child that is neither a float
// nor an out-of-flow positioned box is before siblings[index]: whether the
// run that such boxes before siblings[index] begin does not start the
// parent.
func hasInFlowSiblingBefore(siblings []*LayoutInputNode, index int) bool {
	for index > 0 && isOutOfFlowOrFloat(siblings[index-1]) {
		index--
	}
	return index > 0
}

// startsAnonymousBlockOfInlineRun reports whether n, a child of the
// anonymous block here of a run of inline-level children
// (isAnonymousBlockOfInlineRun), is the first child that Blink's anonymous
// block of the run has. Blink's block takes in the floats and out-of-flow
// positioned boxes before the first inline-level child of the run: every
// one of them when they start the parent (MakeChildrenNonInline wraps the
// run GetInlineRun finds, core/layout/layout_block_flow.cc:446-524 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and after a block only the last
// one (LayoutBlockFlow::AddChild leaves such a box among the block children,
// and for the first inline after it moves the boxes before the new
// anonymous block into it with ReparentPrecedingFloatingOrOutOfFlow, whose
// loop goes on from the next sibling, the new block, and so ends after one
// box: :117-125 and :254-276). This is the tree of a document as it is
// parsed; Blink's depends on the order in which the children came.
//
// The block here, which maybeWrapAnonymousBlocks made, begins at the first
// child that is no such box, white space without a LayoutText included: so
// those boxes are before it, among the children of its parent
// (startsAnonymousBlock), or after white space in it.
//
// Each case asks the children next to n first, so that a walk through a
// row of such boxes does not look over the row at every box.
func (data *InlineItemsData) startsAnonymousBlockOfInlineRun(n *LayoutInputNode) bool {
	block := n.parent
	siblings, index := block.parent.children, block.siblingIndex
	before, after := block.children[:n.siblingIndex], block.children[n.siblingIndex+1:]
	if !isOutOfFlowOrFloat(n) {
		// The first inline-level child, where no box is taken in.
		return data.hasLayoutObject(n) && data.lastInBlinkTree(before) == nil &&
			(index == 0 || !isOutOfFlowOrFloat(siblings[index-1]))
	}
	if index == 0 {
		// The run starts the parent: the first of the boxes.
		return data.lastInBlinkTree(before) == nil && data.hasInlineLevelChild(after)
	}
	// After a block: the last box before the first inline-level child.
	// Where the boxes before the block here start the parent, the first of
	// them starts Blink's.
	return data.startsWithInlineLevelChild(after) && !data.hasInlineLevelChild(before) &&
		hasInFlowSiblingBefore(siblings, index)
}

// startsAnonymousBlock reports whether n is the first child of an anonymous
// block in Blink's tree:
//   - the first child of the anonymous block of a run of inline-level
//     children: a child of the block here (startsAnonymousBlockOfInlineRun),
//     or a float or an out-of-flow positioned box before it, which is the
//     first child of the parent when such boxes start it, and after a block
//     the box just before the block here when that has no such box before
//     its first inline-level child;
//   - a text of a flex or grid container after a child that is no text. The
//     anonymous block of a run of texts there (LayoutBlock::AddChild puts an
//     inline child in the anonymous block before it or a new one, and every
//     other child, an out-of-flow positioned one too, is a direct child:
//     core/layout/layout_block.cc:121-172 and CanBeDirectChild,
//     layout_block.h:213-216 @ feb46ee808abee961e9321277b70b55697d3f8ad) is
//     made at layout here (buildFlexChildren, buildGridChildren) and is not
//     in the tree.
//
// White space without a LayoutText (textLayoutObjectIsNeeded) is not in
// Blink's tree: it starts no block, and the text after it does where the
// child before the white space is no text.
//
// A text has the style of the box it is in, so what asks whether a child is
// a float or out-of-flow positioned is isOutOfFlowOrFloat, which a text
// never is.
func (data *InlineItemsData) startsAnonymousBlock(n *LayoutInputNode) bool {
	parent := n.parent
	if parent == nil || parent.Style() == nil {
		return false
	}
	if parent.isAnonymousBlockOfInlineRun() {
		return data.startsAnonymousBlockOfInlineRun(n)
	}
	siblings := parent.children
	if isOutOfFlowOrFloat(n) {
		next := n.siblingIndex + 1
		if n.siblingIndex == 0 {
			for next < len(siblings) && isOutOfFlowOrFloat(siblings[next]) {
				next++
			}
		}
		if next >= len(siblings) || !siblings[next].isAnonymousBlockOfInlineRun() {
			return false
		}
		run := siblings[next].children
		if n.siblingIndex == 0 {
			return data.hasInlineLevelChild(run)
		}
		return data.startsWithInlineLevelChild(run) && hasInFlowSiblingBefore(siblings, n.siblingIndex)
	}
	if !parent.Style().BlockifiesChildren() || !data.isInTextRun(n) {
		return false
	}
	previous := data.lastInBlinkTree(siblings[:n.siblingIndex])
	return previous == nil || !data.isInTextRun(previous)
}

// isInTextRun reports whether n, a child of a flex or grid container, goes
// into the anonymous item of a run of texts in Blink's tree.
func (data *InlineItemsData) isInTextRun(n *LayoutInputNode) bool {
	if n.IsText() {
		return data.textLayoutObjectIsNeeded(n)
	}
	return joinsTextRun(n)
}

// previousLayoutObject is LayoutObject::PreviousInPreOrder over Blink's
// tree, for the walk of previousCharacter: previousInPreOrder, but for the
// anonymous blocks that Blink's tree has otherwise than the tree here. It is
// nil where the object before n in Blink's tree is such a block, at which
// that walk ends (startsAnonymousBlock). The first child of an anonymous
// block here that does not start Blink's is white space without a
// LayoutText, or Blink's block begins before it: either way what is before
// it is the end of the box before the block here.
//
// White space without a LayoutText is not in Blink's tree: it is passed,
// and it starts no anonymous block, so that is not asked of it.
func (data *InlineItemsData) previousLayoutObject(n *LayoutInputNode) *LayoutInputNode {
	if data.startsAnonymousBlock(n) {
		return nil
	}
	for {
		if parent := n.parent; parent != nil && n.siblingIndex == 0 && parent.isAnonymousBlockOfInlineRun() {
			n = parent.previousInPreOrder()
		} else {
			n = n.previousInPreOrder()
		}
		if n == nil || data.hasLayoutObject(n) {
			return n
		}
	}
}

// isLayoutText reports whether n is a LayoutText in Blink: a text, or a
// <br> or <wbr>, which are elements here (LayoutBR, LayoutWordBreak).
func (n *LayoutInputNode) isLayoutText() bool {
	return n.IsText() || n.DOMNode != nil && isLineBreakElement(n.DOMNode)
}

// isInlineFlowOrEmptyText is IsInlineFlowOrEmptyText (core/layout/
// layout_text.cc:812-818 @ feb46ee808abee961e9321277b70b55697d3f8ad): an
// inline box (LayoutInline, isLayoutInline) or a text without characters.
func isInlineFlowOrEmptyText(o *LayoutInputNode) bool {
	if o.isLayoutText() {
		return o.IsText() && o.TextContent() == ""
	}
	return isLayoutInline(o)
}

// isLayoutInline reports whether o, which is no LayoutText, is a
// LayoutInline in Blink: an inline box, a ruby and a ruby text included
// (LayoutObject::CreateObject, core/layout/layout_object.cc:504-509 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A floated or orthogonal inline
// is none: Blink's style adjuster makes its display block or inline-block.
func isLayoutInline(o *LayoutInputNode) bool {
	style := o.Style()
	if !IsLayoutInline(style, o.DOMNode) || style.IsFloating() {
		return false
	}
	if parent := o.parent; parent != nil && parent.Style() != nil {
		return !NewWritingDirectionMode(style).IsOrthogonalTo(NewWritingDirectionMode(parent.Style()))
	}
	return true
}

// textStyle is the style of the text n: its own, or its parent's.
func (n *LayoutInputNode) textStyle() *css.Style {
	if style := n.Style(); style != nil || n.parent == nil {
		return style
	}
	return n.parent.Style()
}

// TextTransformOfText returns the text-transform that layout transformed
// the DOM text node text of n's subtree with (transformLayoutText), and
// false when the subtree has no such text.
func (n *LayoutInputNode) TextTransformOfText(text *html.Node) (css.TextTransform, bool) {
	layoutText := n.layoutObjectFor(text)
	if layoutText == nil {
		return css.TextTransformNone, false
	}
	style := layoutText.textStyle()
	if style == nil {
		return css.TextTransformNone, false
	}
	return style.GetTextTransform(), true
}

// originalText is the text of the DOM node as it was written: what Blink's
// LayoutText holds before its transform. The parser collapses the white
// space of html.Node.Text and keeps the source in RawText.
func originalText(node *html.Node) string {
	if node.RawText != "" {
		return node.RawText
	}
	return node.Text
}

// previousCharacter is LayoutText::PreviousCharacter (core/layout/
// layout_text.cc:820-847 @ feb46ee808abee961e9321277b70b55697d3f8ad; :857 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the last character of the
// transformed text before text in pre-order, and a space when what is
// before it is no text. The walk passes inline boxes, texts without
// characters and out-of-flow positioned boxes; it enters every box from its
// end, so the text of a float or an atomic inline before text counts. It
// goes over Blink's tree: a text that starts an anonymous block there has a
// space before it, and white space that has no LayoutText there is not in
// the way (previousLayoutObject).
//
// That this ends: the functions of the walk are in three layers, none
// calls one of a layer above its own, and only the first comes back to
// itself.
//
//  1. previousCharacter(t) calls previousLayoutObject, and then
//     lastTransformedCharacter(p) of the text p that it found.
//     lastTransformedCharacter(p) calls previousCharacter(p), and only when
//     p is not kept and capitalize makes two ends of it. Every step of
//     previousLayoutObject is a previousInPreOrder, of the node or of its
//     parent, and both are before the node in the pre-order of the tree
//     (its siblingIndex is its place among the children of its parent, as
//     linkLayoutParents sets it): p is before t, and the texts asked go
//     backward through a tree that has an end. A row of n texts that
//     capitalize ends in a mark, each alone in an out-of-flow positioned
//     box, is n calls deep, on a stack that Go grows.
//  2. previousLayoutObject calls startsAnonymousBlock, which calls
//     startsAnonymousBlockOfInlineRun and isInTextRun.
//     startsAnonymousBlock and startsAnonymousBlockOfInlineRun call
//     hasInlineLevelChild, startsWithInlineLevelChild and lastInBlinkTree,
//     each of which goes once over the children of one box. Of the walk,
//     these seven call nothing else but the third layer.
//  3. hasLayoutObject calls textLayoutObjectIsNeeded, as isInTextRun does.
//     The loops of textLayoutObjectIsNeeded go from a node to its
//     previousInFlow, which is before it, and it calls endsWithWhitespace.
//     That reads the character kept or transforms the text, and calls
//     nothing of the walk.
//
// The second layer looks forward too, over the run after a float or an
// out-of-flow positioned box, and the third may then be asked of the white
// space after the very text whose previous character is looked for: were
// endsWithWhitespace to ask for that text's last character as
// lastTransformedCharacter does, the walk would come back to where it
// began.
func (data *InlineItemsData) previousCharacter(text *LayoutInputNode) rune {
	previousText := data.previousLayoutObject(text)
	for ; previousText != nil; previousText = data.previousLayoutObject(previousText) {
		if !previousText.isLayoutText() && previousText.Style() != nil && previousText.Style().HasOutOfFlowPosition() {
			continue
		}
		if !isInlineFlowOrEmptyText(previousText) {
			break
		}
	}
	// A <br> ends in a newline and a <wbr> in a ZERO WIDTH SPACE; neither
	// is a letter, which is all that is asked of the character.
	if previousText == nil || !previousText.IsText() {
		return ' '
	}
	return data.lastTransformedCharacter(previousText)
}

// lastTransformedCharacter is the last character of text's
// LayoutText::TransformedText, as far as a text after it asks: whether it
// goes on with a word (wtf.ShouldUseLetterSentinel). The texts collected so
// far are in data.lastTransformedCharacters; the text of another inline
// formatting context (that of a float, an out-of-flow positioned box or an
// atomic inline) is transformed here. endsWithWhitespace reads the
// character kept too: whether it is white space is the same whatever is
// before the text.
//
// What capitalize makes of such a text depends on the character before it
// in turn, and only on whether that one is a letter. Where both answers
// leave a last character that goes on with a word alike, the character
// before is not looked for, so that a row of such boxes is not walked once
// for every box in it. The character kept is then one of the two.
//
// Where the two differ (a text that capitalize ends in a mark, as U+01F0,
// which it titles to J and U+030C), the character before is looked for,
// and a row of n boxes with such texts is n*n/2 transforms: the characters
// kept are those of one inline formatting context, and each box is another.
func (data *InlineItemsData) lastTransformedCharacter(text *LayoutInputNode) rune {
	if last, ok := data.lastTransformedCharacters[text]; ok {
		return last
	}
	afterSpace := text.transformedTextAfter(' ')
	if style := text.textStyle(); style != nil && previousCharacterMatters(style, originalText(text.DOMNode)) {
		afterLetter := text.transformedTextAfter('a')
		endsDiffer := wtf.ShouldUseLetterSentinel(lastCharacter(afterSpace)) != wtf.ShouldUseLetterSentinel(lastCharacter(afterLetter))
		if endsDiffer && wtf.ShouldUseLetterSentinel(data.previousCharacter(text)) {
			return data.recordTransformedText(text, afterLetter)
		}
	}
	return data.recordTransformedText(text, afterSpace)
}

// transformedTextAfter is the text of the text n as its text-transform
// makes it after the character previous, and masked, without the walk for
// that character.
func (n *LayoutInputNode) transformedTextAfter(previous rune) string {
	original := originalText(n.DOMNode)
	if style := n.textStyle(); style != nil {
		return transformAndSecureTextAfter(previous, style, original, nil)
	}
	return original
}

func lastCharacter(s string) rune {
	last, _ := utf8.DecodeLastRuneInString(s)
	return last
}

// recordTransformedText keeps the last character of transformed, the
// transformed text of text, for previousCharacter and endsWithWhitespace,
// and returns it.
func (data *InlineItemsData) recordTransformedText(text *LayoutInputNode, transformed string) rune {
	last := lastCharacter(transformed)
	if data.lastTransformedCharacters == nil {
		data.lastTransformedCharacters = map[*LayoutInputNode]rune{}
	}
	data.lastTransformedCharacters[text] = last
	return last
}

// transformAndSecureText is LayoutText::TransformAndSecureText (core/
// layout/layout_text.cc:859-888 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :888 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): original, the text of
// the layout text, as the text-transform of style makes it, with the
// changes of length in offsetMap, which may be nil, and masked by
// -webkit-text-security (secureText). The walk for the character before the
// text is left out where that character does not matter
// (previousCharacterMatters): for the transforms other than capitalize, and
// for a text of white space, of which
// the tree here has many that Blink's has not (textLayoutObjectIsNeeded)
// and which would each walk over the others.
func (data *InlineItemsData) transformAndSecureText(text *LayoutInputNode, style *css.Style, original string, offsetMap *wtf.TextOffsetMap) string {
	if style == nil {
		return original
	}
	previous := ' '
	if previousCharacterMatters(style, original) {
		previous = data.previousCharacter(text)
	}
	return transformAndSecureTextAfter(previous, style, original, offsetMap)
}

// transformAndSecureTextAfter is transformAndSecureText for a text after the
// character previous.
func transformAndSecureTextAfter(previous rune, style *css.Style, original string, offsetMap *wtf.TextOffsetMap) string {
	mask := textSecurityMask(style)
	if mask == 0 {
		return style.ApplyTextTransform(original, previous, offsetMap)
	}
	var transformMap, secureMap wtf.TextOffsetMap
	transformed := style.ApplyTextTransform(original, previous, &transformMap)
	secured := secureText(transformed, mask, &secureMap)
	if offsetMap != nil {
		*offsetMap = wtf.NewTextOffsetMap(len(original), &transformMap, len(transformed), &secureMap, len(secured))
	}
	return secured
}

// textSecurityMask is the character that the -webkit-text-security of style
// shows in place of each of a text's, or 0 for none (LayoutText::
// TransformAndSecureText, core/layout/layout_text.cc:888-920 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func textSecurityMask(style *css.Style) rune {
	switch style.GetTextSecurity() {
	case "circle":
		return '◦'
	case "disc":
		return '•'
	case "square":
		return '■'
	}
	return 0
}

// secureText returns one mask for each grapheme cluster of plain, with the
// changes of length in offsetMap. Mirrors LayoutText::SecureText (core/layout/
// layout_text.cc:922 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); not ported:
// the last typed character, which a password field shows for a moment.
func secureText(plain string, mask rune, offsetMap *wtf.TextOffsetMap) string {
	var masked strings.Builder
	start := 0
	for _, end := range textpkg.GraphemeClusterEnds(plain) {
		masked.WriteRune(mask)
		if end-start != utf8.RuneLen(mask) {
			offsetMap.Append(end, masked.Len())
		}
		start = end
	}
	return masked.String()
}

// previousCharacterMatters reports whether what the text-transform of style
// makes of original depends on the character before it: capitalize does,
// but for a text of white space, which no character before it changes.
func previousCharacterMatters(style *css.Style, original string) bool {
	return style.GetTextTransform()&css.TextTransformCapitalize != 0 && !containsOnlyWhitespaceOrEmpty(original)
}

// transformLayoutText is what LayoutText::TextDidChangeWithoutInvalidation
// does with a text (core/layout/layout_text.cc:1014-1028 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1044-1058 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it returns content, the text
// of layoutText that is laid out, as the text-transform of style makes it,
// keeps its last character for the text after it, and gives the view the
// offset map of a transform that changed the length of the text.
//
// DOM offsets count in html.Node.Text, whose white space the parser
// collapsed, so where content is the source of the text instead (RawText)
// the map kept is that of the transform of Text: the transform of the one
// is the transform of the other but for its white space.
//
// White space that Blink has no LayoutText for (textLayoutObjectIsNeeded)
// has no mask either, and is dropped.
//
// A text without a transform or a mask, as most are, keeps nothing but the
// removal of the map of an earlier layout: lastTransformedCharacter transforms
// it when a text after it asks.
func (data *InlineItemsData) transformLayoutText(layoutText *LayoutInputNode, style *css.Style, content string) string {
	node := layoutText.DOMNode
	if style == nil || style.GetTextTransform() == css.TextTransformNone && textSecurityMask(style) == 0 {
		layoutText.setVariableLengthTransformResult(len(node.Text), nil)
		return content
	}
	if textSecurityMask(style) != 0 && !data.textLayoutObjectIsNeeded(layoutText) {
		layoutText.setVariableLengthTransformResult(len(node.Text), nil)
		return ""
	}
	var offsetMap wtf.TextOffsetMap
	transformed := data.transformAndSecureText(layoutText, style, content, &offsetMap)
	data.recordTransformedText(layoutText, transformed)
	if !offsetMap.IsEmpty() && content != node.Text {
		offsetMap.Clear()
		data.transformAndSecureText(layoutText, style, node.Text, &offsetMap)
	}
	layoutText.setVariableLengthTransformResult(len(node.Text), &offsetMap)
	return transformed
}
