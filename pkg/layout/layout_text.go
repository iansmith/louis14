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
// end, so the text of a float or an atomic inline before text counts.
func (data *InlineItemsData) previousCharacter(text *LayoutInputNode) rune {
	previousText := text.previousInPreOrder()
	for ; previousText != nil; previousText = previousText.previousInPreOrder() {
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
