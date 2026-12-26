package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/text"
)

// hyphenResult is the hyphen of a text item result the line breaks at a
// hyphenation point (HyphenResult, core/layout/inline/hyphen_result.cc:13-24 @
// feb46ee808abee961e9321277b70b55697d3f8ad): its string, shaped on its own,
// and the inline size of that, with no letter-spacing or word-spacing. It is
// generated text, no part of the result's text.
type hyphenResult struct {
	// added tells an empty hyphen string (hyphenate-character: '') from no
	// hyphen.
	added      bool
	text       string
	inlineSize float64
	// textSpacing is the letter-spacing between the result's text and the
	// hyphen, which textSpacing leaves out of a text's size and Blink
	// does not (letterSpacingBeforeControl). The text's part of the result
	// has it, not the hyphen's.
	textSpacing float64
}

// advance is how much wider the hyphen makes its result.
func (h hyphenResult) advance() float64 { return h.textSpacing + h.inlineSize }

// hyphenString is the string a hyphen of style's text shows: its
// hyphenate-character, which may be empty, and for auto U+2010 where the
// primary font has it, else U+002D (ComputedStyle::HyphenString, core/style/
// computed_style.cc:1815-1831 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func hyphenString(style *css.Style, font *text.Font) string {
	if s, ok := style.GetHyphenationString(); ok {
		return s
	}
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	if text.GlyphForCharacter(font.PrimaryFontPath(), fontSize, text.Hyphen) != 0 {
		return string(text.Hyphen)
	}
	return "-"
}

// shapeHyphen is the hyphen of item's text from offset start to end, in the
// style the line measures it in (InlineItemResult::ShapeHyphen,
// core/layout/inline/inline_item_result.cc:28-33 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (lb *LineBreaker) shapeHyphen(item *InlineItem, start, end int) hyphenResult {
	style := lb.styleOf(item)
	font := lb.itemsData.shaper.fontOf(style)
	s := hyphenString(style, font.font)
	h := hyphenResult{added: true, text: s, inlineSize: font.shape(s, item.BidiLevel).SnappedWidth().Float64()}
	if lb.letterSpacingBeforeControl(item, start, end) == 0 {
		h.textSpacing = leftOutLetterSpacing(style, lb.itemsData.TextContent[start:end])
	}
	return h
}

// hyphenLeft reports whether r's hyphen is line-left of its text. The hyphen is
// an item of its own after the text, at the text's bidi level
// (LogicalLineBuilder::HandleItemResults and PlaceHyphen, core/layout/inline/
// logical_line_builder.cc:250-257 and :452 @ feb46ee8), so bidi reordering
// puts it before the text of an RTL item.
func (r *InlineItemResult) hyphenLeft() bool { return r.Item.Direction() == DirectionRTL }

// textSpan is where the text of r is in the result, from its line-left edge,
// and how wide it is: all of it, but for a hyphen.
func (r *InlineItemResult) textSpan() (offset, size float64) {
	if r.hyphenLeft() {
		offset = r.hyphen.inlineSize
	}
	return offset, r.InlineSize - r.hyphen.inlineSize
}

// leftOutSpacing returns the letter-spacing after the text of r, a text item
// result, that r.InlineSize does not have: none before a hyphen, a tab or a
// break opportunity, where the line breaker added it, and none of a tab,
// whose size is that of its tab stop. What InlineSize has for soft hyphens
// counts against it.
func (r *InlineItemResult) leftOutSpacing(textContent string) float64 {
	spacing := 0.0
	if !r.justified && !r.hyphen.added && !r.Item.isTab() && !endsBeforeControl(textContent, r.Item, r.TextEnd) {
		spacing = leftOutLetterSpacing(r.EffectiveStyle(), textContent[r.TextStart:r.TextEnd])
	}
	return spacing
}

// hyphenOffset is where the hyphen of r is in the result, from its line-left
// edge.
func (r *InlineItemResult) hyphenOffset() float64 {
	if r.hyphenLeft() {
		return 0
	}
	return r.InlineSize - r.hyphen.inlineSize
}

// partDecorations returns tds, the decorations of r, as the fragment paints
// them that is size wide at offset from r's line-left edge, in style: a line
// goes on from the text of a hyphenated result under its hyphen. The fragments
// of a result without a hyphen keep tds.
func (r *InlineItemResult) partDecorations(tds []css.AppliedTextDecoration, style *css.Style, offset, size float64) []css.AppliedTextDecoration {
	if r.hyphen.text == "" {
		return tds
	}
	// The parts' sizes add up to InlineSize only as far as floats do.
	const tolerance = 0.01
	part := orientationSegment{offset: offset, size: size, style: style, first: offset < tolerance, last: offset+size > r.InlineSize-tolerance}
	return part.decorations(tds, r.InlineSize)
}

// hyphenBidiLevel is the level r's hyphen is shaped and painted at: the
// item's, made to run as style does. HyphenResult::Shape (core/layout/inline/
// hyphen_result.cc:13-24 @ feb46ee808abee961e9321277b70b55697d3f8ad) shapes
// the string in the style's direction, whatever that of the text before it.
func (r *InlineItemResult) hyphenBidiLevel(style *css.Style) int {
	level := r.Item.BidiLevel
	if (style.GetDirection() == css.DirectionRTL) != (DirectionFromLevel(level) == DirectionRTL) {
		level ^= 1
	}
	return level
}
