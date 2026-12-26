package layout

import (
	"slices"
	"testing"
)

// fieldsetRect lays src out and returns the single box rect of id.
func fieldsetRect(t *testing.T, rects map[string][]fragRect, id string) fragRect {
	t.Helper()
	got := rects[id]
	if len(got) != 1 {
		t.Fatalf("%s: want 1 box, got %d (%v)", id, len(got), got)
	}
	return got[0]
}

func checkFieldsetRect(t *testing.T, rects map[string][]fragRect, id string, want fragRect) {
	t.Helper()
	if got := fieldsetRect(t, rects, id); got != want {
		t.Errorf("%s: got %+v, want %+v", id, got, want)
	}
}

// TestFieldsetLegendAndContentBox pins FieldsetLayoutAlgorithm's placement:
// the legend sits at the block-start border edge (its border box is taller
// than the border) and is inset by border + padding inline; the content
// starts below the legend, inset by the fieldset padding, which the
// anonymous content box carries. Blink LayoutLegend / LayoutFieldsetContent
// (fieldset_layout_algorithm.cc:240-314, :316-428 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFieldsetLegendAndContentBox(t *testing.T) {
	rects := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
		`<fieldset id="f" style="margin:0;width:200px;border:4px solid;padding:10px">`+
		`<legend id="l" style="height:20px;padding:0;width:50px"></legend>`+
		`<div id="c" style="height:30px"></div></fieldset>`)
	checkFieldsetRect(t, rects, "f", fragRect{0, 0, 228, 74})
	checkFieldsetRect(t, rects, "l", fragRect{14, 0, 50, 20})
	checkFieldsetRect(t, rects, "c", fragRect{14, 30, 200, 30})
}

// TestFieldsetLegendCenteredOnThickBorder: a legend thinner than the
// block-start border is centered on it, and the content starts after the
// border (fieldset_layout_algorithm.cc:265-280 @ a9f50e522efa).
func TestFieldsetLegendCenteredOnThickBorder(t *testing.T) {
	rects := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
		`<fieldset id="f" style="margin:0;width:100px;border:0;border-top:30px solid;padding:0">`+
		`<legend id="l" style="height:10px;width:40px;padding:0"></legend>`+
		`<div id="c" style="height:20px"></div></fieldset>`)
	checkFieldsetRect(t, rects, "f", fragRect{0, 0, 100, 50})
	checkFieldsetRect(t, rects, "l", fragRect{0, 10, 40, 10})
	checkFieldsetRect(t, rects, "c", fragRect{0, 30, 100, 20})
}

// TestFieldsetColumnsApplyToContentBox: multicol on a fieldset is applied to
// its anonymous content box; the rendered legend stays outside the columns
// (layout_block_flow.cc:657-662, layout_fieldset.cc:130-141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFieldsetColumnsApplyToContentBox(t *testing.T) {
	rects := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
		`<fieldset id="f" style="margin:0;border:0;padding:0;width:200px;column-count:2;column-gap:0">`+
		`<legend id="l" style="height:10px;width:30px;padding:0"></legend>`+
		`<div id="a" style="height:20px"></div><div id="b" style="height:20px"></div></fieldset>`)
	checkFieldsetRect(t, rects, "f", fragRect{0, 0, 200, 30})
	checkFieldsetRect(t, rects, "l", fragRect{0, 0, 30, 10})
	checkFieldsetRect(t, rects, "a", fragRect{0, 10, 100, 20})
	checkFieldsetRect(t, rects, "b", fragRect{100, 10, 100, 20})
}

// TestFieldsetLegendTextAlignRight: a legend is aligned along the border by
// its text-align (ComputeLegendBlockAlignment, fieldset_layout_algorithm.cc:
// 29-56 @ a9f50e522efa).
func TestFieldsetLegendTextAlignRight(t *testing.T) {
	rects := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
		`<fieldset style="margin:0;border:0;padding:0;width:200px">`+
		`<legend id="l" style="height:10px;width:50px;padding:0;text-align:right"></legend></fieldset>`)
	checkFieldsetRect(t, rects, "l", fragRect{150, 0, 50, 10})
}

// TestFieldsetUAStyle pins the fieldset UA defaults (html.css:396-403 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): 2px inline margins, a 2px
// border, 0.35em/0.625em block and 0.75em inline padding.
func TestFieldsetUAStyle(t *testing.T) {
	rects := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font-size:20px">`+
		`<fieldset id="f" style="width:100px"><div id="c" style="height:10px"></div></fieldset>`)
	// Inline: 2 margin + 2 border + 15 padding; block: 2 border + 7 padding.
	checkFieldsetRect(t, rects, "c", fragRect{19, 9, 100, 10})
	// 100 + 30 + 4 wide; 10 + 7 + 12.5 + 4 tall.
	checkFieldsetRect(t, rects, "f", fragRect{2, 0, 134, 33.5})
}

// TestFieldsetFragmentation pins, against Chrome 159, how a fieldset is
// broken over columns, 30px high or balanced. The content that overflows a
// fixed block-size goes on in a flow of its own, so the fieldset ends where it
// fits and what follows it stays there, also with cloned decorations, which
// then do not repeat past its end. Where the fieldset itself breaks, its cloned block-end
// border stays with every fragment, and a break right before that border is a
// last resort. Blink's FinishFragmentation reads and sets all this on the
// builder of any box (fragmentation_utils.cc:676, :746-749, :776, :796, :813 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// What the legend and the content report about breaks, the fieldset reports
// too: forced breaks, how bad the best break is, and how much space was lacking,
// which is what balanced columns stretch by (AddResult, box_fragment_builder.cc:
// 180-233, and AttemptSoftBreak, fragmentation_utils.cc:1334-1340, same commit).
//
// A content-box max-block-size limits the content; the padding, and the cloned
// edges of all fragments, come on top of it (UpdateBorderPaddingForClonedBox-
// Decorations, box_fragment_builder.cc:88-99, same commit).
func TestFieldsetFragmentation(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		balance                     bool // balanced columns, as tall as needed; 30px ones otherwise
		before, style, inner, after string
		horizontal, verticalRL      map[string][]fragRect
	}{
		{name: "the content overflows the fixed block-size",
			style: `block-size:10px`,
			inner: `<div id="a" style="inline-size:4px;block-size:40px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 0, 40, 10}, {40, 0, 40, 0}},
				"a": {{2, 2, 4, 28}, {42, 0, 4, 12}},
				"n": {{0, 10, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{20, 0, 10, 40}, {30, 40, 0, 40}},
				"a": {{0, 2, 28, 4}, {18, 42, 12, 4}},
				"n": {{15, 0, 5, 4}}}},
		{name: "cloned decorations do not repeat past the end",
			style: `block-size:10px;box-decoration-break:clone`,
			inner: `<div id="a" style="inline-size:4px;block-size:40px"></div>` +
				`<div id="b" style="inline-size:20px;block-size:28px;break-inside:avoid"></div>`,
			horizontal: map[string][]fragRect{
				"s": {{0, 0, 40, 10}, {40, 0, 40, 0}, {80, 0, 40, 0}},
				"a": {{2, 2, 4, 28}, {42, 0, 4, 12}},
				"b": {{82, 0, 20, 28}}},
			verticalRL: map[string][]fragRect{
				"s": {{20, 0, 10, 40}, {30, 40, 0, 40}, {30, 80, 0, 40}},
				"a": {{0, 2, 28, 4}, {18, 42, 12, 4}},
				"b": {{2, 82, 28, 20}}}},
		{name: "no break before the cloned block-end border",
			style: `block-size:32px;border-block-end-width:5px;box-decoration-break:clone`,
			inner: `<div id="a" style="inline-size:4px;block-size:4px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 0, 40, 30}, {40, 0, 40, 2}},
				"a": {{2, 2, 4, 4}},
				"n": {{40, 2, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{0, 0, 30, 40}, {28, 40, 2, 40}},
				"a": {{24, 2, 4, 4}},
				"n": {{23, 40, 5, 4}}}},
		{name: "a break before the fieldset beats one before its block-end border",
			before: `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			style:  `border-block-start-width:5px;border-block-end-width:5px`,
			inner:  `<div id="a" style="inline-size:4px;block-size:20px"></div>`,
			after:  nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{40, 0, 40, 30}},
				"a": {{42, 5, 4, 20}},
				"n": {{80, 0, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{0, 40, 30, 40}},
				"a": {{5, 42, 20, 4}},
				"n": {{25, 80, 5, 4}}}},
		{name: "the same where the end margin leaves no room for the border",
			before: `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			style:  `border-block-start-width:5px;border-block-end-width:5px`,
			inner:  `<div id="a" style="inline-size:4px;block-size:4px;margin-block-end:20px"></div>`,
			after:  nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{40, 0, 40, 29}, {80, 0, 40, 5}},
				"a": {{42, 5, 4, 4}},
				"n": {{80, 5, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{1, 40, 29, 40}, {25, 80, 5, 40}},
				"a": {{21, 42, 4, 4}},
				"n": {{20, 80, 5, 4}}}},
		{name: "a forced break inside the content satisfies break-inside:avoid",
			before: `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			style:  `break-inside:avoid`,
			inner: `<div id="a" style="inline-size:4px;block-size:4px"></div>` +
				`<div id="b" style="inline-size:4px;block-size:4px;break-before:column"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 4, 40, 26}, {40, 0, 40, 6}},
				"a": {{2, 6, 4, 4}},
				"b": {{42, 0, 4, 4}},
				"n": {{40, 6, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{0, 0, 26, 40}, {24, 40, 6, 40}},
				"a": {{20, 2, 4, 4}},
				"b": {{26, 42, 4, 4}},
				"n": {{19, 40, 5, 4}}}},
		{name: "a forced break before the legend is one before the fieldset",
			before: `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			inner: `<legend id="l" style="padding:0;inline-size:4px;block-size:4px;break-before:column"></legend>` +
				`<div id="a" style="inline-size:4px;block-size:10px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{40, 0, 40, 16}},
				"l": {{42, 0, 4, 4}},
				"a": {{42, 4, 4, 10}},
				"n": {{40, 16, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{14, 40, 16, 40}},
				"l": {{26, 42, 4, 4}},
				"a": {{16, 42, 10, 4}},
				"n": {{9, 40, 5, 4}}}},
		{name: "a forced break inside the legend does not break it",
			before: `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			inner: `<legend id="l" style="padding:0;inline-size:10px"><div id="x" style="inline-size:4px;block-size:4px"></div>` +
				`<div id="y" style="inline-size:4px;block-size:4px;break-before:column"></div></legend>` +
				`<div id="a" style="inline-size:4px;block-size:10px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 4, 40, 20}},
				"l": {{2, 4, 10, 8}},
				"x": {{2, 4, 4, 4}},
				"y": {{2, 8, 4, 4}},
				"a": {{2, 12, 4, 10}},
				"n": {{0, 24, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{6, 0, 20, 40}},
				"l": {{18, 2, 8, 10}},
				"x": {{22, 2, 4, 4}},
				"y": {{18, 2, 4, 4}},
				"a": {{8, 2, 10, 4}},
				"n": {{1, 0, 5, 4}}}},
		{name: "balanced columns stretch by what the content moved to the next one lacked",
			balance: true,
			before:  `<div id="p" style="inline-size:4px;block-size:13px"></div>`,
			style:   `box-decoration-break:clone`,
			inner:   `<div id="a" style="inline-size:4px;block-size:24px;margin-block:2px"></div>`,
			after:   nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 13, 40, 9.328125}, {40, 0, 40, 22.328125}, {80, 0, 40, 8.34375}},
				"a": {{2, 17, 4, 3.328125}, {42, 2, 4, 18.328125}, {82, 2, 4, 2.34375}},
				"n": {{80, 8.34375, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{277.671875, 0, 9.328125, 40}, {277.671875, 40, 22.328125, 40}, {291.65625, 80, 8.34375, 40}},
				"a": {{279.671875, 2, 3.328125, 4}, {279.671875, 42, 18.328125, 4}, {295.65625, 82, 2.34375, 4}},
				"n": {{286.65625, 80, 5, 4}}}},
		{name: "balanced columns stretch to a legend taller than they are",
			balance: true,
			before:  `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			inner: `<legend id="l" style="padding:0;inline-size:10px;block-size:40px"></legend>` +
				`<div id="a" style="inline-size:4px;block-size:10px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{40, 0, 40, 40.34375}, {80, 0, 40, 11.65625}},
				"l": {{42, 0, 10, 40}},
				"a": {{42, 40, 4, 0.34375}, {82, 0, 4, 9.65625}},
				"n": {{80, 11.65625, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{259.65625, 40, 40.34375, 40}, {288.34375, 80, 11.65625, 40}},
				"l": {{260, 42, 40, 10}},
				"a": {{259.65625, 42, 0.34375, 4}, {290.34375, 82, 9.65625, 4}},
				"n": {{283.34375, 80, 5, 4}}}},
		{name: "balanced columns stretch rather than break at a bad place in the content",
			balance: true,
			before:  `<div id="p" style="inline-size:4px;block-size:4px"></div>`,
			inner: `<div id="a" style="inline-size:4px;block-size:10px"></div>` +
				`<div id="b" style="inline-size:4px;block-size:20px;break-before:avoid;break-inside:avoid"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{40, 0, 40, 32}, {80, 0, 40, 22}},
				"a": {{42, 2, 4, 10}},
				"b": {{82, 0, 4, 20}},
				"n": {{80, 22, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{268, 40, 32, 40}, {278, 80, 22, 40}},
				"a": {{288, 42, 10, 4}},
				"b": {{280, 82, 20, 4}},
				"n": {{273, 80, 5, 4}}}},
		{name: "padding comes on top of a content-box max-block-size",
			style: `border:0;padding-block:10px;box-sizing:content-box;max-block-size:50px`,
			inner: `<div id="a" style="inline-size:4px;block-size:45px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 0, 40, 30}, {40, 0, 40, 25}, {80, 0, 40, 10}},
				"a": {{0, 10, 4, 20}, {40, 0, 4, 25}},
				"n": {{80, 10, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{0, 0, 30, 40}, {5, 40, 25, 40}, {20, 80, 10, 40}},
				"a": {{0, 0, 20, 4}, {5, 40, 25, 4}},
				"n": {{15, 80, 5, 4}}}},
		{name: "every fragment's cloned edges come on top of a content-box max-block-size",
			style: `border-width:5px;box-sizing:content-box;box-decoration-break:clone;max-block-size:40px`,
			inner: `<div id="a" style="inline-size:4px;block-size:60px"></div>`,
			after: nextBlock,
			horizontal: map[string][]fragRect{
				"s": {{0, 0, 40, 30}, {40, 0, 40, 30}, {80, 0, 40, 0}},
				"a": {{5, 5, 4, 20}, {45, 5, 4, 25}, {85, 0, 4, 15}},
				"n": {{80, 0, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{0, 0, 30, 40}, {0, 40, 30, 40}, {30, 80, 0, 40}},
				"a": {{5, 5, 20, 4}, {0, 45, 25, 4}, {15, 85, 15, 4}},
				"n": {{25, 80, 5, 4}}}},
	} {
		src := tc.before + `<fieldset id="s" style="margin:0;padding:0;border:2px solid;box-sizing:border-box;` +
			tc.style + `">` + tc.inner + `</fieldset>` + tc.after
		columns := inLogicalColumns
		if tc.balance {
			columns = inBalancedLogicalColumns
		}
		t.Run(tc.name+"/horizontal-tb", func(t *testing.T) {
			expectFragmentsFrom(t, columns("horizontal-tb", src), tc.horizontal, "Chrome 159")
		})
		t.Run(tc.name+"/vertical-rl", func(t *testing.T) {
			expectFragmentsFrom(t, columns("vertical-rl", src), tc.verticalRL, "Chrome 159")
		})
	}
}

// TestFieldsetFragmentation_BlockEndBorder: with cloned decorations every
// fragment of a broken fieldset paints the block-end border, sliced ones leave
// it to the last (the painted pixels of Chrome 159).
func TestFieldsetFragmentation_BlockEndBorder(t *testing.T) {
	for _, tc := range []struct {
		decorationBreak string
		want            []float64
	}{
		{"slice", []float64{0, 5}},
		{"clone", []float64{5, 5}},
	} {
		t.Run(tc.decorationBreak, func(t *testing.T) {
			boxes := oofPageBoxes(t, gridPage(inLogicalColumns("horizontal-tb",
				`<fieldset id="s" style="margin:0;padding:0;border:2px solid;border-bottom-width:5px;box-sizing:border-box;`+
					`block-size:40px;box-decoration-break:`+tc.decorationBreak+`"><div style="block-size:4px"></div></fieldset>`)))["s"]
			var got []float64
			for _, b := range boxes {
				got = append(got, b.Border.Bottom)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("block-end borders = %v, want %v (Chrome 159)", got, tc.want)
			}
		})
	}
}
