package svg

import (
	"math"
	"slices"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a bare `:N` is
// layout/svg/svg_text_layout_algorithm.cc.

// svgPerCharacterInfo is the entry of one addressable character in the
// "result" array of the SVG text layout algorithm. Mirrors
// SvgPerCharacterInfo (layout/svg/svg_text_layout_algorithm.h:71-86),
// without the fields of what is left out (SvgTextLayoutAlgorithm): hidden,
// in_text_path, baseline_shift and text_length_shift_y. Make one with
// newSvgPerCharacterInfo.
type svgPerCharacterInfo struct {
	x, y float64
	// rotate is the empty value (svgCharacterDataEmptyValue) when the
	// character has none.
	rotate float64
	// middle is set on every character of a fragment after its first.
	middle bool
	// anchoredChunk is set on a character that starts an anchored chunk.
	// Step 7, "Apply anchoring", reads it.
	anchoredChunk bool
	// inlineSize is the inline size of the character's fragment, on the
	// fragment's first character.
	inlineSize float64
	// itemIndex is the index of the character's fragment.
	itemIndex int
	// textLengthResolved is set once a textLength has moved the character.
	textLengthResolved bool
	// lengthAdjustScale is the scale of lengthAdjust="spacingAndGlyphs" on
	// the character's fragment, 1 without one.
	lengthAdjustScale float64
	// textLengthShiftX is how far textLength has moved the character.
	textLengthShiftX float64
}

// newSvgPerCharacterInfo returns the entry of a character of the fragment
// at itemIndex with nothing set: no rotate, and a lengthAdjust scale of 1
// (the member initializers, layout/svg/svg_text_layout_algorithm.h:71-86).
func newSvgPerCharacterInfo(itemIndex int) svgPerCharacterInfo {
	return svgPerCharacterInfo{rotate: svgCharacterDataEmptyValue(), itemIndex: itemIndex, lengthAdjustScale: 1}
}

// SvgTextLayoutAlgorithm positions the fragments of one SVG <text>, which
// inline layout has put one after the other on a line, where the x, y, dx
// and dy attributes of the text positioning elements say: the SVG text
// layout algorithm (https://svgwg.org/svg2-draft/text.html#TextLayoutAlgorithm)
// over addressable characters only. Mirrors Blink's SvgTextLayoutAlgorithm
// (layout/svg/svg_text_layout_algorithm.h:24-104), which
// FragmentItemsBuilder::ToFragmentItems runs on the items of an SVG text
// (layout/inline/fragment_items_builder.cc:444-456).
//
// Left out:
//   - step 8, "Position on path" (:604-817), with
//     IsFirstCharacterInTextPath (:215-220, :477-483) and the <textPath>
//     scope of an anchored chunk (:517-529);
//   - the vertical branches (:158-166, :283-285, :322-328, :371-377,
//     :400-406, :453-455, :543-545, :559-561, :591-597, :845-853): the
//     painter draws SVG text along the x axis whatever its writing mode;
//   - bidi reordering of the items (:124-128, :361-366): the fragments are
//     in logical order.
//
// no Blink analog for the scaling factor (ScalingFactorAt, :887-891):
// Blink lays SVG text out in a font scaled to the screen and scales the
// positions to match; louis14 paints through the DrawContext's matrix, so
// its factor is 1.
type SvgTextLayoutAlgorithm struct {
	// characterDataList is the resolved character data of the text
	// (InlineNode::SvgCharacterDataList).
	characterDataList []SvgResolvedCharacterData
	// textLengthRangeList is InlineNode::SvgTextLengthRangeList.
	textLengthRangeList []SvgTextContentRange

	// result is "result" in the specification, with addressable characters
	// only, and cssPositions is "CSS_positions".
	result       []svgPerCharacterInfo
	cssPositions []geometry.PointF
}

// NewSvgTextLayoutAlgorithm returns the algorithm for the text whose
// SVG-specific data is nodeData.
func NewSvgTextLayoutAlgorithm(nodeData *SvgInlineNodeData) *SvgTextLayoutAlgorithm {
	return &SvgTextLayoutAlgorithm{
		characterDataList:   nodeData.CharacterDataList,
		textLengthRangeList: nodeData.TextLengthRangeList,
	}
}

// Layout sets the position and angle of each of items, the fragments of the
// text whose inline sizes and font heights are known, and returns the union
// of their boxes. Mirrors SvgTextLayoutAlgorithm::Layout (:36-89), which
// returns that union's far corner as the size of the text; the union is
// what LayoutSVGText::ObjectBoundingBox makes of the items again
// (layout/svg/layout_svg_text.cc:285-310).
func (a *SvgTextLayoutAlgorithm) Layout(items []SVGTextFragment) geometry.RectF {
	// 1. Setup (:91-111): nothing to do for an empty text.
	a.result, a.cssPositions = a.result[:0], a.cssPositions[:0]
	if len(items) == 0 {
		return geometry.RectF{}
	}

	// 2. Set flags and assign initial positions.
	a.setFlags(items)

	// 3. Resolve character positioning. SvgTextLayoutAttributesBuilder has
	// done it; copy the rotate and anchored chunk fields (:61-71).
	iterator := NewResolvedTextLayoutAttributesIterator(a.characterDataList)
	for i := range a.result {
		resolve := iterator.AdvanceTo(i)
		if resolve.HasRotate() {
			a.result[i].rotate = resolve.Rotate
		}
		if resolve.AnchoredChunk {
			a.result[i].anchoredChunk = true
		}
	}

	// 4. Adjust positions: dx, dy.
	a.adjustPositionsDxDy()

	// 5. Apply 'textLength' attribute.
	a.applyTextLengthAttribute()

	// 6. Adjust positions: x, y.
	a.adjustPositionsXY()

	// 7. Apply anchoring.
	a.applyAnchoring(items)

	return a.writeBackToFragmentItems(items)
}

// setFlags fills result and cssPositions, an entry for each code point of
// each fragment in order. Mirrors SetFlags (:114-192).
func (a *SvgTextLayoutAlgorithm) setFlags(items []SVGTextFragment) {
	foundFirstCharacter := false
	// The items of the one line follow each other from the line's start
	// (LineBreaker::SplitTextIntoSegments, layout/inline/line_breaker.cc:
	// 1526 and :1572): the inline offset of an item is the sum of the
	// sizes before it.
	inlineOffset := 0.0
	for i, item := range items {
		// A zero-length item is not addressable.
		if item.Text == "" {
			continue
		}
		info := newSvgPerCharacterInfo(i)
		// 2.3. If the character at index i corresponds to a typographic
		// character at the beginning of a line, then set the "anchored
		// chunk" flag of result[i] to true.
		if !foundFirstCharacter {
			foundFirstCharacter = true
			info.anchoredChunk = true
		}
		// 2.4. If addressable is true and middle is false then set
		// CSS_positions[i] to the position of the corresponding
		// typographic character as determined by the CSS renderer. Inline
		// layout puts an item its ascent above the baseline of an SVG
		// text's line, which is at 0 (InlineLayoutAlgorithm,
		// layout/inline/inline_layout_algorithm.cc:593-619), so the item's
		// block offset plus its ascent (:150-158) is its baseline shift:
		// 0, louis14 having no baseline-shift.
		cssPosition := geometry.PointF{X: inlineOffset}
		a.cssPositions = append(a.cssPositions, cssPosition)
		info.inlineSize = item.InlineSize
		inlineOffset += item.InlineSize
		a.result = append(a.result, info)

		// 2.2. Set middle to true if the character at index i is the
		// second or later character that corresponds to a typographic
		// character.
		for range utf8.RuneCountInString(item.Text) - 1 {
			middle := newSvgPerCharacterInfo(i)
			middle.middle = true
			a.result = append(a.result, middle)
			a.cssPositions = append(a.cssPositions, cssPosition)
		}
	}
}

// adjustPositionsDxDy moves each character by the dx and dy accumulated up
// to it. Mirrors AdjustPositionsDxDy (:194-237).
func (a *SvgTextLayoutAlgorithm) adjustPositionsDxDy() {
	// 1. Let shift be the cumulative x and y shifts due to 'x' and 'y'
	// attributes, initialized to (0,0).
	var shift geometry.PointF
	// 2. For each array element with index i in result:
	iterator := NewResolvedTextLayoutAttributesIterator(a.characterDataList)
	for i := range a.result {
		resolve := iterator.AdvanceTo(i)
		// https://github.com/w3c/svgwg/issues/846
		if resolve.HasX() {
			shift.X = 0
		}
		if resolve.HasY() {
			shift.Y = 0
		}

		// 2.1. If resolve_x[i] is unspecified, set it to 0. If
		// resolve_y[i] is unspecified, set it to 0.
		// 2.2. Let shift.x = shift.x + resolve_x[i] and
		// shift.y = shift.y + resolve_y[i].
		if resolve.HasDx() {
			shift.X += resolve.Dx
		}
		if resolve.HasDy() {
			shift.Y += resolve.Dy
		}
		// 2.3. Let result[i].x = CSS_positions[i].x + shift.x and
		// result[i].y = CSS_positions[i].y + shift.y.
		a.result[i].x = a.cssPositions[i].X + shift.X
		a.result[i].y = a.cssPositions[i].Y + shift.Y
	}
}

// applyTextLengthAttribute resolves each textLength range, those of an
// element's descendants before its own. Mirrors ApplyTextLengthAttribute
// (:239-247).
func (a *SvgTextLayoutAlgorithm) applyTextLengthAttribute() {
	// The start indexes of the highest textLength elements that
	// resolveTextLength has handled.
	var resolvedDescendantNodeStarts []int
	for _, textLengthRange := range a.textLengthRangeList {
		resolvedDescendantNodeStarts = a.resolveTextLength(textLengthRange, resolvedDescendantNodeStarts)
	}
}

// resolveTextLength moves the characters of textLengthRange so that they
// take its textLength, and returns resolvedDescendantNodeStarts with the
// range's start in place of those of the ranges inside it. Step 2 of
// "Procedure: resolve text length". Mirrors ResolveTextLength (:263-423).
func (a *SvgTextLayoutAlgorithm) resolveTextLength(textLengthRange SvgTextContentRange, resolvedDescendantNodeStarts []int) []int {
	i, jPlus1 := textLengthRange.StartIndex, textLengthRange.EndIndex+1
	textLength := textLengthRange.TextLength
	inRange := func(startIndex int) bool { return i <= startIndex && startIndex < jPlus1 }
	characters := a.result[i:jPlus1]

	// 2.1. Let a = +Infinity and b = −Infinity.
	// 2.3. For each index k in the range [i, j]: set a = min(a, pos) and
	// b = max(b, pos + advance). A range is never empty, so step 2.4's
	// test of a against +Infinity always holds.
	minPosition, maxPosition := math.Inf(1), math.Inf(-1)
	for _, info := range characters {
		minPosition = min(minPosition, info.x)
		maxPosition = max(maxPosition, info.x+info.inlineSize)
	}
	// 2.4.1. Find the distance delta = 'textLength' computed value −
	// (b − a).
	delta := textLength - (maxPosition - minPosition)

	var shift float64
	if textLengthRange.LengthAdjust == SVGLengthAdjustSpacingAndGlyphs {
		// If the target range contains no glyphs, we do nothing.
		if minPosition >= maxPosition {
			return resolvedDescendantNodeStarts
		}
		lengthAdjustScale := textLength / (maxPosition - minPosition)
		for k := range characters {
			info := &characters[k]
			originalX := info.x
			info.x = minPosition + (info.x-minPosition)*lengthAdjustScale
			info.textLengthShiftX += info.x - originalX
			if !info.middle && !info.textLengthResolved {
				info.lengthAdjustScale = lengthAdjustScale
				info.inlineSize *= lengthAdjustScale
			}
			info.textLengthResolved = true
		}
		shift = delta
	} else {
		// 2.4.2. Find n, the total number of typographic characters in
		// this node including any descendant nodes that are not resolved
		// descendant nodes or within a resolved descendant node.
		n := 0
		for _, info := range characters {
			if !info.middle && !info.textLengthResolved {
				n++
			}
		}
		// 2.4.3. Let n = n + number of resolved descendant nodes − 1.
		for _, startIndex := range resolvedDescendantNodeStarts {
			if inRange(startIndex) {
				n++
			}
		}
		n--
		// 2.4.4. Find the per-character adjustment small-delta = delta/n:
		// 0 when the textLength has no adjustable character.
		characterDelta := 0.0
		if n != 0 {
			characterDelta = delta / float64(n)
		}
		// 2.4.5. Let shift = 0.
		// 2.4.6. For each index k in the range [i,j]:
		for k := range characters {
			info := &characters[k]
			// 2.4.6.1. Add shift to the x coordinate of the position in
			// result[k].
			info.x += shift
			info.textLengthShiftX += shift
			// 2.4.6.2. If the "middle" flag for result[k] is not true and
			// k is not a character in a resolved descendant node other
			// than the first character then shift = shift + small-delta.
			if !info.middle && (slices.Contains(resolvedDescendantNodeStarts, i+k) || !info.textLengthResolved) {
				shift += characterDelta
			}
			info.textLengthResolved = true
		}
	}
	// The characters up to the end of the text chunk move too, which the
	// specification does not say and the major SVG engines do (:395-408).
	for k := jPlus1; k < len(a.result) && !a.result[k].anchoredChunk; k++ {
		a.result[k].x += shift
	}

	// Remove the entries of the descendant nodes, and register this node.
	resolvedDescendantNodeStarts = slices.DeleteFunc(resolvedDescendantNodeStarts, inRange)
	return append(resolvedDescendantNodeStarts, i)
}

// adjustPositionsXY moves each character to the position its x and y
// attributes give, plus the shift of its dx and dy and the baseline shift
// of inline layout. Mirrors AdjustPositionsXY (:425-497).
func (a *SvgTextLayoutAlgorithm) adjustPositionsXY() {
	// 1. Let shift be the current adjustment due to the 'x' and 'y'
	// attributes, initialized to (0,0).
	var shift geometry.PointF
	// 3. While index < count:
	iterator := NewResolvedTextLayoutAttributesIterator(a.characterDataList)
	for i := range a.result {
		resolve := iterator.AdvanceTo(i)
		// 3.1. If resolved_x[index] is set, then let
		// shift.x = resolved_x[index] − result.x[index].
		// https://github.com/w3c/svgwg/issues/845
		if resolve.HasX() {
			shift.X = resolve.X - a.cssPositions[i].X - a.result[i].textLengthShiftX
		}
		// 3.2. If resolved_y[index] is set, then let
		// shift.y = resolved_y[index] − result.y[index]. The baseline
		// shift, which is all cssPositions[i].Y holds, stays (:467-469).
		if resolve.HasY() {
			shift.Y = resolve.Y
		}

		// 3.3. Let result.x[index] = result.x[index] + shift.x and
		// result.y[index] = result.y[index] + shift.y.
		a.result[i].x += shift.X
		a.result[i].y += shift.Y
		// 3.4. If the "middle" and "anchored chunk" flags of
		// result[index] are both true, then:
		if a.result[i].middle && a.result[i].anchoredChunk {
			// 3.4.1. Set the "anchored chunk" flag of result[index] to
			// false.
			a.result[i].anchoredChunk = false
			// 3.4.2. If index + 1 < count, then set the "anchored chunk"
			// flag of result[index + 1] to true.
			if i+1 < len(a.result) {
				a.result[i+1].anchoredChunk = true
			}
		}
	}
}

// applyAnchoring moves each anchored chunk, the characters from one with
// the "anchored chunk" flag up to the next, along the x axis so that the
// chunk's start, middle or end, as text-anchor says, is where its first
// character was. Mirrors ApplyAnchoring (:499-602).
func (a *SvgTextLayoutAlgorithm) applyAnchoring(items []SVGTextFragment) {
	// 1. For each slice result[i..j] (inclusive of both i and j), where:
	//  * the "anchored chunk" flag of result[i] is true,
	//  * the "anchored chunk" flags of result[k] where i < k ≤ j are
	//    false, and
	//  * j = count − 1 or the "anchored chunk" flag of result[j + 1] is
	//    true;
	for i := 0; i < len(a.result); {
		j := i
		for j+1 < len(a.result) && !a.result[j+1].anchoredChunk {
			j++
		}
		chunk := a.result[i : j+1]

		// 1.1. Let a = +Infinity and b = −Infinity.
		// 1.2. For each index k in the range [i, j]: set a = min(a, pos)
		// and b = max(b, pos + advance), pos being the smaller edge of the
		// character (:536-553). A chunk is never empty, so step 1.3's test
		// of a against +Infinity always holds.
		minPosition, maxPosition := math.Inf(1), math.Inf(-1)
		for _, info := range chunk {
			minPosition = min(minPosition, info.x)
			maxPosition = max(maxPosition, info.x+info.inlineSize)
		}

		// 1.3.1. Let shift be the x coordinate of result[i].
		// 1.3.2. Adjust shift based on the value of text-anchor and
		// direction of the element the character at index i is in:
		//  -> (start, ltr) or (end, rtl): shift = shift − a.
		//  -> (start, rtl) or (end, ltr): shift = shift − b.
		//  -> (middle, ltr) or (middle, rtl): shift = shift − (a + b) / 2.
		// A fragment without a style has the initial values.
		shift := chunk[0].x
		anchor, isLTR := css.TextAnchorStart, true
		if style := items[chunk[0].itemIndex].Style; style != nil {
			anchor, isLTR = style.GetTextAnchor(), style.GetDirection() == css.DirectionLTR
		}
		switch anchor {
		case css.TextAnchorStart:
			if isLTR {
				shift -= minPosition
			} else {
				shift -= maxPosition
			}
		case css.TextAnchorEnd:
			if isLTR {
				shift -= maxPosition
			} else {
				shift -= minPosition
			}
		case css.TextAnchorMiddle:
			shift -= (minPosition + maxPosition) / 2
		}

		// 1.3.3. For each index k in the range [i, j]: add shift to the x
		// coordinate of the position in result[k].
		for k := range chunk {
			chunk[k].x += shift
		}
		i = j + 1
	}
}

// writeBackToFragmentItems gives each fragment the position, the inline
// size and the lengthAdjust scale of its first character and returns the
// union of the fragments' boxes. Mirrors WriteBackToFragmentItems (:819-885). Blink stores the box of a fragment,
// whose top is its ascent above the character's y (:842); louis14 stores
// the baseline start the painter draws from, and the box is
// SVGTextFragment.Rect.
//
// The union is of the boxes as they are before a fragment's rotation,
// which Blink maps them through (:871-876); painting the rotation is not
// ported.
func (a *SvgTextLayoutAlgorithm) writeBackToFragmentItems(items []SVGTextFragment) geometry.RectF {
	var unscaledVisualRect geometry.RectF
	for _, info := range a.result {
		if info.middle {
			continue
		}
		item := &items[info.itemIndex]
		item.X, item.Y = info.x, info.y
		item.InlineSize, item.LengthAdjustScale = info.inlineSize, info.lengthAdjustScale
		item.Angle = 0
		if !isSvgCharacterDataEmptyValue(info.rotate) {
			item.Angle = info.rotate
		}
		unscaledVisualRect = unscaledVisualRect.Union(item.Rect())
	}
	return unscaledVisualRect
}
