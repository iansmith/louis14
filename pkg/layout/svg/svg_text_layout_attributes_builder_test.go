package svg

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// These tests state the contract of SvgTextLayoutAttributesBuilder::Build
// (svg_text_layout_attributes_builder.cc:244-402). Every Blink reference in
// this file is under core/layout/svg/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a bare `:N` is
// svg_text_layout_attributes_builder.cc. Blink's own unit test file holds
// one case, TextPathCrash (svg_text_layout_attributes_builder_test.cc:13-22),
// which needs <textPath> and does not apply here.

// unset is the value of an x, y, dx, dy or rotate that no attribute gave.
var unset = svgCharacterDataEmptyValue()

// sameSvgCharacterData compares two SvgCharacterData, an unset field equal
// only to an unset field.
func sameSvgCharacterData(a, b SvgCharacterData) bool {
	same := func(x, y float64) bool {
		return x == y || (isSvgCharacterDataEmptyValue(x) && isSvgCharacterDataEmptyValue(y))
	}
	return same(a.X, b.X) && same(a.Y, b.Y) && same(a.Dx, b.Dx) && same(a.Dy, b.Dy) &&
		same(a.Rotate, b.Rotate) && a.AnchoredChunk == b.AnchoredChunk
}

func expectCharacterDataList(t *testing.T, got, want []SvgResolvedCharacterData) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("character data list = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Index != want[i].Index || !sameSvgCharacterData(got[i].Data, want[i].Data) {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// textItem, openTag and closeTag build the inline items of an SVG text's
// inline formatting context.
func textItem(start, end int) SVGInlineItem {
	return SVGInlineItem{Type: SVGInlineItemText, StartOffset: start, EndOffset: end}
}

func openTag(elt *fakeAdapter, offset int) SVGInlineItem {
	return SVGInlineItem{Type: SVGInlineItemOpenTag, Element: elt, StartOffset: offset, EndOffset: offset}
}

func closeTag(elt *fakeAdapter, offset int) SVGInlineItem {
	return SVGInlineItem{Type: SVGInlineItemCloseTag, Element: elt, StartOffset: offset, EndOffset: offset}
}

func svgElement(tag string, attrs map[string]string) *fakeAdapter {
	return &fakeAdapter{tag: tag, attrs: attrs}
}

// testLengthContext is a 200 by 100 viewport.
var testLengthContext = NewSVGLengthContext(geometry.SizeF{Width: 200, Height: 100})

// buildAttributes runs the builder over one <text>.
func buildAttributes(text *fakeAdapter, style *css.Style, content string, items []SVGInlineItem) *SvgTextLayoutAttributesBuilder {
	b := NewSvgTextLayoutAttributesBuilder(text, style, testLengthContext)
	b.Build(content, items)
	return b
}

// buildCharacterData is the resolved list of buildAttributes.
func buildCharacterData(text *fakeAdapter, style *css.Style, content string, items []SVGInlineItem) []SvgResolvedCharacterData {
	return buildAttributes(text, style, content, items).CreateSvgInlineNodeData().CharacterDataList
}

// <text x=10 y=20>A</text>: the one character takes the text's x and y, and
// starts an anchored chunk because an x (or y) is in effect
// (ShouldStartAnchoredChunk, :173-187).
func TestSvgTextLayoutAttributesBuilder_TextXY(t *testing.T) {
	text := svgElement("text", map[string]string{"x": "10", "y": "20"})
	got := buildCharacterData(text, nil, "A", []SVGInlineItem{textItem(0, 1)})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 10, Y: 20, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
}

// <text x=10 y=20><tspan dx=2000 style="display:contents">A</tspan></text>:
// a display:contents tspan has no layout object, so no open-tag item, so no
// frame (:264-266): its dx is never read. The contract of
// css-display/display-contents-svg-elements.html.
func TestSvgTextLayoutAttributesBuilder_TSpanWithoutOpenTagItemIsNotRead(t *testing.T) {
	text := svgElement("text", map[string]string{"x": "10", "y": "20"})
	text.children = []*fakeAdapter{svgElement("tspan", map[string]string{"dx": "2000"})}
	got := buildCharacterData(text, nil, "A", []SVGInlineItem{textItem(0, 1)})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 10, Y: 20, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
}

// The same tspan with a layout object: its open-tag item pushes a frame and
// its dx reaches the character.
func TestSvgTextLayoutAttributesBuilder_TSpanOpenTagPushesFrame(t *testing.T) {
	text := svgElement("text", map[string]string{"x": "10", "y": "20"})
	tspan := svgElement("tspan", map[string]string{"dx": "2000"})
	got := buildCharacterData(text, nil, "A", []SVGInlineItem{
		openTag(tspan, 0), textItem(0, 1), closeTag(tspan, 1),
	})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 10, Y: 20, Dx: 2000, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
}

// <text x="10 20 30">a<tspan x="100">bc</tspan>d</text>: the tspan's list is
// used up after "b", so "c" falls back to the text's frame at the index that
// frame has consumed, 2 (LayoutAttributesStack::X, :142-146; Advance moves
// every frame, :132-137). "d" has nothing left and gets no entry.
func TestSvgTextLayoutAttributesBuilder_ExhaustedListFallsBackToOuterFrame(t *testing.T) {
	text := svgElement("text", map[string]string{"x": "10 20 30"})
	tspan := svgElement("tspan", map[string]string{"x": "100"})
	got := buildCharacterData(text, nil, "abcd", []SVGInlineItem{
		textItem(0, 1), openTag(tspan, 1), textItem(1, 3), closeTag(tspan, 3), textItem(3, 4),
	})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 10, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
		{Index: 1, Data: SvgCharacterData{X: 100, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
		{Index: 2, Data: SvgCharacterData{X: 30, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
}

// A close-tag item pops the tspan's frame (:280-281): its remaining dy
// values do not reach the text after it.
func TestSvgTextLayoutAttributesBuilder_CloseTagPopsFrame(t *testing.T) {
	text := svgElement("text", nil)
	tspan := svgElement("tspan", map[string]string{"dy": "5 6 7"})
	got := buildCharacterData(text, nil, "ab", []SVGInlineItem{
		openTag(tspan, 0), textItem(0, 1), closeTag(tspan, 1), textItem(1, 2),
	})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: unset, Dy: 5, Rotate: unset, AnchoredChunk: false}},
	})
}

// With no x anywhere, the first character of a horizontal text gets x = 0,
// the initial inline offset of the current text position (:360-371). That
// is not an x attribute: it starts no anchored chunk, which is decided from
// the stack before (:318).
func TestSvgTextLayoutAttributesBuilder_NoXFirstCharIsZeroNotAnchored(t *testing.T) {
	got := buildCharacterData(svgElement("text", nil), nil, "AB", []SVGInlineItem{textItem(0, 2)})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: false}},
	})
}

// In a vertical text the first character gets y = 0 instead (:366-369).
func TestSvgTextLayoutAttributesBuilder_VerticalFirstCharYIsZero(t *testing.T) {
	style := css.NewStyle()
	style.Set("writing-mode", "vertical-rl")
	got := buildCharacterData(svgElement("text", nil), style, "AB", []SVGInlineItem{textItem(0, 2)})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: unset, Y: 0, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: false}},
	})
}

// A y alone starts an anchored chunk; a dx alone does not (:185-186).
func TestSvgTextLayoutAttributesBuilder_AnchoredChunkNeedsXOrY(t *testing.T) {
	gotY := buildCharacterData(svgElement("text", map[string]string{"y": "7"}), nil, "A", []SVGInlineItem{textItem(0, 1)})
	expectCharacterDataList(t, gotY, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: 7, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
	gotDx := buildCharacterData(svgElement("text", map[string]string{"dx": "5"}), nil, "A", []SVGInlineItem{textItem(0, 1)})
	expectCharacterDataList(t, gotDx, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: 5, Dy: unset, Rotate: unset, AnchoredChunk: false}},
	})
}

// rotate="10 20" over four characters: the last value repeats
// (LayoutAttributesIterator::MatchedOrLastRotate, :84-93).
func TestSvgTextLayoutAttributesBuilder_RotateRepeatsLastValue(t *testing.T) {
	text := svgElement("text", map[string]string{"rotate": "10 20"})
	got := buildCharacterData(text, nil, "abcd", []SVGInlineItem{textItem(0, 4)})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: unset, Dy: unset, Rotate: 10, AnchoredChunk: false}},
		{Index: 1, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: unset, Rotate: 20, AnchoredChunk: false}},
		{Index: 2, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: unset, Rotate: 20, AnchoredChunk: false}},
		{Index: 3, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: unset, Rotate: 20, AnchoredChunk: false}},
	})
}

// <text rotate="10 20">a<tspan rotate="45">bc</tspan>d</text>: the innermost
// frame with a rotate list wins, repeating its own last value; after it
// closes the text's frame repeats its last (LayoutAttributesStack::
// MatchedOrLastRotate, :163-171).
func TestSvgTextLayoutAttributesBuilder_RotateInnermostFrameWins(t *testing.T) {
	text := svgElement("text", map[string]string{"rotate": "10 20"})
	tspan := svgElement("tspan", map[string]string{"rotate": "45"})
	got := buildCharacterData(text, nil, "abcd", []SVGInlineItem{
		textItem(0, 1), openTag(tspan, 1), textItem(1, 3), closeTag(tspan, 3), textItem(3, 4),
	})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: unset, Dy: unset, Rotate: 10, AnchoredChunk: false}},
		{Index: 1, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: unset, Rotate: 45, AnchoredChunk: false}},
		{Index: 2, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: unset, Rotate: 45, AnchoredChunk: false}},
		{Index: 3, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: unset, Rotate: 20, AnchoredChunk: false}},
	})
}

// An open tag that is not a tspan (an <a>) pushes no frame (:264-266 tests
// IsSVGTSpan), and its close tag pops none.
func TestSvgTextLayoutAttributesBuilder_NonTSpanTagPushesNoFrame(t *testing.T) {
	text := svgElement("text", nil)
	anchor := svgElement("a", map[string]string{"x": "5", "dy": "9"})
	got := buildCharacterData(text, nil, "ab", []SVGInlineItem{
		openTag(anchor, 0), textItem(0, 1), closeTag(anchor, 1), textItem(1, 2),
	})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: false}},
	})
}

// An addressable character is one code point (:388-390), whatever its
// length in the text content: "é水𝄞a" is four characters at byte offsets 0,
// 2, 5 and 9.
func TestSvgTextLayoutAttributesBuilder_StepsByCodePoint(t *testing.T) {
	content := "é水𝄞a"
	text := svgElement("text", map[string]string{"x": "1 2 3 4"})
	b := buildAttributes(text, nil, content, []SVGInlineItem{textItem(0, len(content))})
	for i, want := range []int{0, 2, 5, 9} {
		if got := b.IfcTextContentOffsetAt(i); got != want {
			t.Errorf("IfcTextContentOffsetAt(%d) = %d, want %d", i, got, want)
		}
	}
	expectCharacterDataList(t, b.CreateSvgInlineNodeData().CharacterDataList, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 1, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
		{Index: 1, Data: SvgCharacterData{X: 2, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
		{Index: 2, Data: SvgCharacterData{X: 3, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
		{Index: 3, Data: SvgCharacterData{X: 4, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
}

// The offsets are those of the text content, not of the item: a second text
// item starts where it starts (item.StartOffset() + i, :386).
func TestSvgTextLayoutAttributesBuilder_OffsetsAcrossItems(t *testing.T) {
	text := svgElement("text", nil)
	tspan := svgElement("tspan", map[string]string{"x": "50"})
	b := buildAttributes(text, nil, "éab", []SVGInlineItem{
		textItem(0, 3), openTag(tspan, 3), textItem(3, 4), closeTag(tspan, 4),
	})
	if got := b.IfcTextContentOffsetAt(1); got != 3 {
		t.Errorf("IfcTextContentOffsetAt(1) = %d, want 3", got)
	}
	expectCharacterDataList(t, b.CreateSvgInlineNodeData().CharacterDataList, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 0, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: false}},
		{Index: 2, Data: SvgCharacterData{X: 50, Y: unset, Dx: unset, Dy: unset, Rotate: unset, AnchoredChunk: true}},
	})
}

// Lengths resolve as SVGLength::Value does with the element's
// SVGLengthContext (:71-82): a percentage of the viewport's width for x and
// dx and of its height for y and dy (SVGTextPositioningElement's list modes,
// core/svg/svg_text_positioning_element.cc:37-52 @ the same commit), a
// font-relative unit against the style of the element the attribute is on.
func TestSvgTextLayoutAttributesBuilder_LengthUnits(t *testing.T) {
	textStyle := css.NewStyle()
	textStyle.Set("font-size", "10px")
	tspanStyle := css.NewStyle()
	tspanStyle.Set("font-size", "30px")

	text := svgElement("text", map[string]string{"x": "50%", "y": "50%", "dx": "10%", "dy": "2em"})
	tspan := svgElement("tspan", map[string]string{"dy": "2em"})
	open := openTag(tspan, 1)
	open.Style = tspanStyle
	got := buildCharacterData(text, textStyle, "ab", []SVGInlineItem{
		textItem(0, 1), open, textItem(1, 2), closeTag(tspan, 2),
	})
	expectCharacterDataList(t, got, []SvgResolvedCharacterData{
		{Index: 0, Data: SvgCharacterData{X: 100, Y: 50, Dx: 20, Dy: 20, Rotate: unset, AnchoredChunk: true}},
		{Index: 1, Data: SvgCharacterData{X: unset, Y: unset, Dx: unset, Dy: 60, Rotate: unset, AnchoredChunk: false}},
	})
}

// An empty text content resolves nothing.
func TestSvgTextLayoutAttributesBuilder_EmptyContent(t *testing.T) {
	text := svgElement("text", map[string]string{"x": "10"})
	if got := buildCharacterData(text, nil, "", nil); len(got) != 0 {
		t.Errorf("character data list = %+v, want empty", got)
	}
}

// SvgCharacterData's constructor leaves every value unset
// (svg_character_data.h:50-55).
func TestNewSvgCharacterData(t *testing.T) {
	d := NewSvgCharacterData()
	if d.HasX() || d.HasY() || d.HasDx() || d.HasDy() || d.HasRotate() || d.AnchoredChunk {
		t.Errorf("NewSvgCharacterData() = %+v, want nothing set", d)
	}
	d.X, d.Dy, d.Rotate = 0, 0, 0
	if !d.HasX() || d.HasY() || d.HasDx() || !d.HasDy() || !d.HasRotate() {
		t.Errorf("after setting x, dy and rotate to 0: %+v", d)
	}
}

// The example of the class comment
// (resolved_text_layout_attributes_iterator.h:20-30).
func TestResolvedTextLayoutAttributesIterator_AdvanceTo(t *testing.T) {
	indexes := []int{0, 10, 42}
	var resolved []SvgResolvedCharacterData
	for _, index := range indexes {
		d := NewSvgCharacterData()
		d.X = float64(index)
		resolved = append(resolved, SvgResolvedCharacterData{Index: index, Data: d})
	}

	it := NewResolvedTextLayoutAttributesIterator(resolved)
	for i := 0; i <= 50; i++ {
		got := it.AdvanceTo(i)
		want := NewSvgCharacterData()
		if slices.Contains(indexes, i) {
			want.X = float64(i)
		}
		if !sameSvgCharacterData(got, want) {
			t.Errorf("AdvanceTo(%d) = %+v, want %+v", i, got, want)
		}
	}

	// The same index may be asked again, and indexes may be skipped.
	it = NewResolvedTextLayoutAttributesIterator(resolved)
	for _, i := range []int{10, 10, 41, 42, 42, 43} {
		got := it.AdvanceTo(i)
		if want := slices.Contains(indexes, i); got.HasX() != want {
			t.Errorf("AdvanceTo(%d).HasX() = %v, want %v", i, got.HasX(), want)
		}
	}

	if got := NewResolvedTextLayoutAttributesIterator(nil).AdvanceTo(3); !sameSvgCharacterData(got, NewSvgCharacterData()) {
		t.Errorf("AdvanceTo on an empty list = %+v, want nothing set", got)
	}
}
