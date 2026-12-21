package svg

import (
	"unicode/utf8"

	"louis14/pkg/geometry"
)

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a bare `:N` is
// layout/svg/svg_text_layout_algorithm.cc.

// svgPerCharacterInfo is the entry of one addressable character in the
// "result" array of the SVG text layout algorithm. Mirrors
// SvgPerCharacterInfo (layout/svg/svg_text_layout_algorithm.h:71-86),
// without the fields of what is left out (SvgTextLayoutAlgorithm): hidden,
// in_text_path, text_length_resolved, baseline_shift, length_adjust_scale
// and the text length shifts.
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
//   - step 5, "Apply 'textLength' attribute" (:239-423), step 7, "Apply
//     anchoring" (:499-602) and step 8, "Position on path" (:604-817), with
//     IsFirstCharacterInTextPath (:215-220, :477-483);
//   - the vertical branches (:158-166, :453-455, :845-853): the painter
//     draws SVG text along the x axis whatever its writing mode;
//   - bidi reordering of the items (:124-128): the fragments are in
//     logical order.
//
// no Blink analog for the scaling factor (ScalingFactorAt, :887-891):
// Blink lays SVG text out in a font scaled to the screen and scales the
// positions to match; louis14 paints through the DrawContext's matrix, so
// its factor is 1.
type SvgTextLayoutAlgorithm struct {
	// characterDataList is the resolved character data of the text
	// (InlineNode::SvgCharacterDataList).
	characterDataList []SvgResolvedCharacterData

	// result is "result" in the specification, with addressable characters
	// only, and cssPositions is "CSS_positions".
	result       []svgPerCharacterInfo
	cssPositions []geometry.PointF
}

// NewSvgTextLayoutAlgorithm returns the algorithm for the text whose
// SVG-specific data is nodeData.
func NewSvgTextLayoutAlgorithm(nodeData *SvgInlineNodeData) *SvgTextLayoutAlgorithm {
	return &SvgTextLayoutAlgorithm{characterDataList: nodeData.CharacterDataList}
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

	// 6. Adjust positions: x, y.
	a.adjustPositionsXY()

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
		info := svgPerCharacterInfo{rotate: svgCharacterDataEmptyValue(), itemIndex: i}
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
			a.result = append(a.result, svgPerCharacterInfo{rotate: svgCharacterDataEmptyValue(), middle: true, itemIndex: i})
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
			shift.X = resolve.X - a.cssPositions[i].X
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

// writeBackToFragmentItems gives each fragment the position of its first
// character and returns the union of the fragments' boxes. Mirrors
// WriteBackToFragmentItems (:819-885). Blink stores the box of a fragment,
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
		item.Angle = 0
		if !isSvgCharacterDataEmptyValue(info.rotate) {
			item.Angle = info.rotate
		}
		unscaledVisualRect = unscaledVisualRect.Union(item.Rect())
	}
	return unscaledVisualRect
}
