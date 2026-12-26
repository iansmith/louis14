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

// TestFieldsetFragmentation pins, against Chrome 159, how a fieldset of a
// fixed block-size is broken over 30px columns. The content that overflows it
// goes on in a flow of its own, so the fieldset ends where it fits and what
// follows it stays there, also with cloned decorations, which then do not
// repeat past its end. Where the fieldset itself breaks, its cloned block-end
// border stays with every fragment, and a break right before that border is a
// last resort. Blink's FinishFragmentation reads and sets all this on the
// builder of any box (fragmentation_utils.cc:676, :746-749, :776, :796, :813 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFieldsetFragmentation(t *testing.T) {
	const next = `<div id="n" style="inline-size:4px;block-size:5px"></div>`
	for _, tc := range []struct {
		name, before, style, inner, after string
		horizontal, verticalRL            map[string][]fragRect
	}{
		{name: "the content overflows the fixed block-size",
			style: `block-size:10px`,
			inner: `<div id="a" style="inline-size:4px;block-size:40px"></div>`,
			after: next,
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
			after: next,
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
			after:  next,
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
			after:  next,
			horizontal: map[string][]fragRect{
				"s": {{40, 0, 40, 29}, {80, 0, 40, 5}},
				"a": {{42, 5, 4, 4}},
				"n": {{80, 5, 4, 5}}},
			verticalRL: map[string][]fragRect{
				"s": {{1, 40, 29, 40}, {25, 80, 5, 40}},
				"a": {{21, 42, 4, 4}},
				"n": {{20, 80, 5, 4}}}},
	} {
		src := tc.before + `<fieldset id="s" style="margin:0;padding:0;border:2px solid;box-sizing:border-box;` +
			tc.style + `">` + tc.inner + `</fieldset>` + tc.after
		t.Run(tc.name+"/horizontal-tb", func(t *testing.T) {
			expectFragmentsFrom(t, inLogicalColumns("horizontal-tb", src), tc.horizontal, "Chrome 159")
		})
		t.Run(tc.name+"/vertical-rl", func(t *testing.T) {
			expectFragmentsFrom(t, inLogicalColumns("vertical-rl", src), tc.verticalRL, "Chrome 159")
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
