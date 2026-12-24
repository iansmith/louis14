package layout

import (
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/html"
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

// anonymousBlockStart is the index, among the children of its parent, of
// the first child that the anonymous block n of a run of inline-level
// children has in Blink's tree; n's own index when that is its first child
// here. Blink's block takes in the floats and out-of-flow positioned boxes
// just before the run, which maybeWrapAnonymousBlocks leaves outside: every
// one of them when they start the parent (MakeChildrenNonInline wraps the
// run GetInlineRun finds, core/layout/layout_block_flow.cc:446-524 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and after a block only the last
// one (LayoutBlockFlow::AddChild leaves such a box among the block children,
// and for the first inline after it moves the boxes before the new
// anonymous block into it with ReparentPrecedingFloatingOrOutOfFlow, whose
// loop goes on from the next sibling, the new block, and so ends after one
// box: :117-125 and :254-276). This is the tree of a document as it is
// parsed; Blink's depends on the order in which the children came.
func (n *LayoutInputNode) anonymousBlockStart() int {
	siblings, start := n.parent.children, n.siblingIndex
	for start > 0 && isOutOfFlowOrFloat(siblings[start-1]) {
		start--
	}
	if start > 0 && start < n.siblingIndex {
		return n.siblingIndex - 1
	}
	return start
}

// startsAnonymousBlock reports whether n is the first child of an anonymous
// block in Blink's tree where it is not one here:
//   - a float or an out-of-flow positioned box that the anonymous block of
//     the run after it takes in (anonymousBlockStart);
//   - a text of a flex or grid container after a child that is no text. The
//     anonymous block of a run of texts there (LayoutBlock::AddChild puts an
//     inline child in the anonymous block before it or a new one, and every
//     other child, an out-of-flow positioned one too, is a direct child:
//     core/layout/layout_block.cc:121-172 and CanBeDirectChild,
//     layout_block.h:213-216 @ feb46ee808abee961e9321277b70b55697d3f8ad) is
//     made at layout here (buildFlexChildren, buildGridChildren) and is not
//     in the tree.
//
// A text has the style of the box it is in, so what asks whether a child is
// a float or out-of-flow positioned is isOutOfFlowOrFloat, which a text
// never is.
func (n *LayoutInputNode) startsAnonymousBlock() bool {
	parent := n.parent
	if parent == nil || parent.Style() == nil {
		return false
	}
	siblings := parent.children
	if isOutOfFlowOrFloat(n) {
		// The block begins with the box just before it, or with the
		// first child of the parent.
		next := n.siblingIndex + 1
		if n.siblingIndex == 0 {
			for next < len(siblings) && isOutOfFlowOrFloat(siblings[next]) {
				next++
			}
		}
		return next < len(siblings) && siblings[next].isAnonymousBlockOfInlineRun() &&
			siblings[next].anonymousBlockStart() == n.siblingIndex
	}
	if !n.isInTextRun() || n.siblingIndex > 0 && siblings[n.siblingIndex-1].isInTextRun() {
		return false
	}
	return parent.Style().BlockifiesChildren()
}

// isInTextRun reports whether n, a child of a flex or grid container, goes
// into the anonymous item of a run of texts.
func (n *LayoutInputNode) isInTextRun() bool {
	return n.IsText() || joinsTextRun(n)
}

// previousLayoutObject is LayoutObject::PreviousInPreOrder over Blink's
// tree, for the walk of previousCharacter: previousInPreOrder, but for the
// anonymous blocks that Blink's tree has otherwise than the tree here. It is
// nil where the object before n in Blink's tree is such a block, which is
// not in this tree and at which that walk ends (startsAnonymousBlock); for
// the first child of an anonymous block here that Blink's begins before, it
// is the end of the box before that block.
func (n *LayoutInputNode) previousLayoutObject() *LayoutInputNode {
	if n.startsAnonymousBlock() {
		return nil
	}
	if parent := n.parent; parent != nil && n.siblingIndex == 0 && parent.isAnonymousBlockOfInlineRun() && parent.anonymousBlockStart() != parent.siblingIndex {
		return parent.previousInPreOrder()
	}
	return n.previousInPreOrder()
}

// isLayoutText reports whether n is a LayoutText in Blink: a text, or a
// <br> or <wbr>, which are elements here (LayoutBR, LayoutWordBreak).
func (n *LayoutInputNode) isLayoutText() bool {
	return n.IsText() || n.DOMNode != nil && isLineBreakElement(n.DOMNode)
}

// isInlineFlowOrEmptyText is IsInlineFlowOrEmptyText (core/layout/
// layout_text.cc:812-818 @ feb46ee808abee961e9321277b70b55697d3f8ad): an
// inline box (LayoutInline) or a text without characters. A floated or
// orthogonal inline is no LayoutInline: Blink's style adjuster makes its
// display block or inline-block.
func isInlineFlowOrEmptyText(o *LayoutInputNode) bool {
	if o.isLayoutText() {
		return o.IsText() && o.TextContent() == ""
	}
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
// goes over Blink's tree (previousLayoutObject), in which the text that
// starts an anonymous block has a space before it.
func (data *InlineItemsData) previousCharacter(text *LayoutInputNode) rune {
	previousText := text.previousLayoutObject()
	for ; previousText != nil; previousText = previousText.previousLayoutObject() {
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
// LayoutText::TransformedText. The texts collected so far are in
// data.lastTransformedCharacters; the text of another inline formatting
// context (that of a float or an atomic inline) is transformed here.
func (data *InlineItemsData) lastTransformedCharacter(text *LayoutInputNode) rune {
	if last, ok := data.lastTransformedCharacters[text]; ok {
		return last
	}
	return data.recordTransformedText(text, data.transformAndSecureText(text, text.textStyle(), originalText(text.DOMNode), nil))
}

// recordTransformedText keeps the last character of transformed, the
// transformed text of text, for previousCharacter, and returns it.
func (data *InlineItemsData) recordTransformedText(text *LayoutInputNode, transformed string) rune {
	last, _ := utf8.DecodeLastRuneInString(transformed)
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
// changes of length in offsetMap, which may be nil. -webkit-text-security
// is not ported. The character before the text matters to capitalize only,
// so the walk for it is left out for the other transforms.
func (data *InlineItemsData) transformAndSecureText(text *LayoutInputNode, style *css.Style, original string, offsetMap *wtf.TextOffsetMap) string {
	if style == nil {
		return original
	}
	previous := ' '
	if style.GetTextTransform()&css.TextTransformCapitalize != 0 {
		previous = data.previousCharacter(text)
	}
	return style.ApplyTextTransform(original, previous, offsetMap)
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
// A text without a transform, as most are, keeps nothing but the removal of
// the map of an earlier layout: lastTransformedCharacter transforms it when
// a text after it asks.
func (data *InlineItemsData) transformLayoutText(layoutText *LayoutInputNode, style *css.Style, content string) string {
	node := layoutText.DOMNode
	if style == nil || style.GetTextTransform() == css.TextTransformNone {
		layoutText.setVariableLengthTransformResult(len(node.Text), nil)
		return content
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
