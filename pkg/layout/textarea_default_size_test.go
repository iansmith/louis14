package layout

import (
	"strings"
	"testing"
)

// The expected values here are Chrome 159's. Its default textarea is 160x30
// against louis14's 167x48, so where a size comes from that default the tests
// compare two louis14 boxes instead of stating Chrome's number.

// layoutBody lays out body in a document whose body has no margin.
func layoutBody(t *testing.T, body string) *Box {
	t.Helper()
	return layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+body)
}

// textareaAloneSize is the border-box size of a textarea with style, alone in
// the body.
func textareaAloneSize(t *testing.T, style string) (width, height float64) {
	t.Helper()
	box := mustFindBox(t, layoutBody(t, `<textarea id="t" style="`+style+`">a</textarea>`), "t")
	return box.Width, box.Height
}

// wantTextareaAloneSize fails t unless textareaAloneSize(style) is as given.
func wantTextareaAloneSize(t *testing.T, style string, width, height float64) {
	t.Helper()
	if w, h := textareaAloneSize(t, style); w != width || h != height {
		t.Errorf("%s: %gx%g, want %gx%g", style, w, h, width, height)
	}
}

// textareaInParentSize is the border-box size of a textarea with style, alone
// in a div with the style parent.
func textareaInParentSize(t *testing.T, parent, style string) (width, height float64) {
	t.Helper()
	box := mustFindBox(t, layoutBody(t, `<div style="`+parent+`"><textarea id="t" style="`+style+`">a</textarea></div>`), "t")
	return box.Width, box.Height
}

const verticalRL = "writing-mode:vertical-rl;"

// grid200x200 is a grid of one column and one row, both 200px.
const grid200x200 = "display:grid;grid-template-columns:200px;grid-template-rows:200px"

// TestTextareaDefaultSizeHoldsItsScrollbar: the default size adds the
// scrollbar thickness, on top of an overflow:hidden textarea's, to the inline
// size for block-direction overflow scroll or auto, and to the block size for
// inline-direction overflow scroll only.
func TestTextareaDefaultSizeHoldsItsScrollbar(t *testing.T) {
	const overflowing = "a&#10;b&#10;c&#10;d&#10;e&#10;f"
	for _, tc := range []struct {
		mode, style, content  string
		widthMore, heightMore float64
	}{
		{"", "overflow:scroll", "a", 15, 15},
		{"", "overflow:scroll;width:auto;height:auto", "a", 15, 15},
		{"", "overflow:auto", "a", 15, 0},
		{"", "overflow:auto", overflowing, 15, 0},
		{"", "overflow-x:auto;overflow-y:hidden", "a", 0, 0},
		{"", "overflow-x:hidden;overflow-y:auto", "a", 15, 0},
		{"", "overflow-x:scroll;overflow-y:hidden", "a", 0, 15},
		{"", "overflow-x:hidden;overflow-y:scroll", "a", 15, 0},
		{"", "overflow:scroll;scrollbar-width:thin", "a", 10, 10},
		{"", "overflow:auto;scrollbar-width:thin", "a", 10, 0},
		{"", "overflow:scroll;scrollbar-width:none", "a", 0, 0},
		{"", "overflow:hidden;scrollbar-gutter:stable", "a", 0, 0},
		{verticalRL, "overflow:scroll", "a", 15, 15},
		{verticalRL, "overflow:auto", "a", 0, 15},
		{verticalRL, "overflow-x:auto;overflow-y:hidden", "a", 0, 15},
		{verticalRL, "overflow-x:hidden;overflow-y:auto", "a", 0, 0},
		{verticalRL, "overflow-x:scroll;overflow-y:hidden", "a", 0, 15},
		{verticalRL, "overflow-x:hidden;overflow-y:scroll", "a", 15, 0},
	} {
		hiddenWidth, hiddenHeight := textareaAloneSize(t, tc.mode+"overflow:hidden")
		box := mustFindBox(t, layoutBody(t, `<textarea id="t" style="`+tc.mode+tc.style+`">`+tc.content+`</textarea>`), "t")
		if box.Width-hiddenWidth != tc.widthMore || box.Height-hiddenHeight != tc.heightMore {
			t.Errorf("%s%s (%q): %gx%g, hidden %gx%g; want %gx%g more", tc.mode, tc.style, tc.content,
				box.Width, box.Height, hiddenWidth, hiddenHeight, tc.widthMore, tc.heightMore)
		}
	}
}

// TestTextareaSizeFromItsContainer: a textarea has no width or height of its
// own, so containers stretch it and percentage min and max sizes apply to it.
// A zero expectation is an axis left at the default size.
func TestTextareaSizeFromItsContainer(t *testing.T) {
	for _, overflow := range []string{"overflow:hidden", "overflow:auto", "overflow:scroll"} {
		for _, tc := range []struct {
			name, parent, style string
			width, height       float64
		}{
			{"flex row", "display:flex;width:400px;height:100px", "", 0, 100},
			{"flex column", "display:flex;flex-direction:column;width:400px", "", 400, 0},
			{"grid", "display:grid;grid-template-columns:300px;grid-template-rows:100px", "", 300, 100},
			{"absolute inset", "position:relative;width:400px;height:100px", "position:absolute;inset:0", 400, 100},
			{"absolute top bottom", "position:relative;width:400px;height:100px", "position:absolute;top:0;bottom:0", 0, 100},
			{"absolute left right", "position:relative;width:400px;height:100px", "position:absolute;left:0;right:0", 400, 0},
			{"min-width percent", "width:600px", "min-width:50%", 306, 0},
			{"max-width percent", "width:400px", "max-width:25%", 106, 0},
			{"min-height percent", "width:400px;height:200px", "min-height:50%", 0, 106},
			{"max-height percent", "width:400px;height:200px", "max-height:10%", 0, 26},
			{"table cell percent width", "display:table-cell;width:300px", "width:100%", 306, 0},
			{"table cell percent height", "display:table-cell;height:100px", "height:100%", 0, 106},
		} {
			style := overflow + ";" + tc.style
			wantWidth, wantHeight := textareaAloneSize(t, overflow)
			if tc.width != 0 {
				wantWidth = tc.width
			}
			if tc.height != 0 {
				wantHeight = tc.height
			}
			if w, h := textareaInParentSize(t, tc.parent, style); w != wantWidth || h != wantHeight {
				t.Errorf("%s, %s: %gx%g, want %gx%g", tc.name, style, w, h, wantWidth, wantHeight)
			}
		}
	}
}

// TestTextareaStretchedInGridKeepsItsLimits: a grid stretches a textarea only
// as far as its min and max sizes let it.
func TestTextareaStretchedInGridKeepsItsLimits(t *testing.T) {
	for _, overflow := range []string{"overflow:hidden", "overflow:auto", "overflow:scroll"} {
		for _, tc := range []struct {
			style         string
			width, height float64
		}{
			{"max-width:100px", 106, 200},
			{"min-width:300px", 306, 200},
			{"max-width:50%", 106, 200},
			{"min-width:300px;max-width:100px", 306, 200},
			{"max-height:30px", 200, 36},
			{"min-height:300px", 200, 306},
			{"max-height:50%", 200, 106},
			{"max-width:100px;max-height:30px", 106, 36},
			{verticalRL + "max-width:100px", 106, 200},
			{verticalRL + "max-height:30px", 200, 36},
		} {
			style := overflow + ";" + tc.style
			if w, h := textareaInParentSize(t, grid200x200, style); w != tc.width || h != tc.height {
				t.Errorf("%s: %gx%g, want %gx%g", style, w, h, tc.width, tc.height)
			}
		}
	}
}

// TestTextareaRatioFollowsItsStretchedLimits: where a grid stretches one side
// of a textarea with an aspect-ratio and a min or max size limits that side,
// the other side follows the limited one.
func TestTextareaRatioFollowsItsStretchedLimits(t *testing.T) {
	const autoRows = "display:grid;grid-template-columns:200px"
	const stretchBlock = "align-self:stretch;justify-self:start;"
	for _, overflow := range []string{"overflow:hidden", "overflow:auto", "overflow:scroll"} {
		for _, tc := range []struct {
			parent, style string
			width, height float64
		}{
			{autoRows, "max-width:100px", 106, 56},
			{autoRows, "align-self:stretch;max-width:100px", 106, 56},
			{autoRows, "justify-self:stretch;max-width:100px", 106, 56},
			{autoRows, "align-self:stretch;min-width:300px", 306, 156},
			{autoRows, "justify-self:stretch;min-width:300px", 306, 156},
			{grid200x200, stretchBlock + "max-height:30px", 66, 36},
			{grid200x200, stretchBlock + "min-height:250px", 506, 256},
			{grid200x200, stretchBlock + verticalRL + "max-height:30px", 66, 36},
		} {
			style := "aspect-ratio:2/1;" + overflow + ";" + tc.style
			if w, h := textareaInParentSize(t, tc.parent, style); w != tc.width || h != tc.height {
				t.Errorf("%s: %gx%g, want %gx%g", style, w, h, tc.width, tc.height)
			}
		}
	}
}

// TestTextareaContributionCountsItsScrollbarOnce: a shrink-to-fit parent of a
// textarea is as wide as the textarea, or as its length says, never a
// scrollbar more or less. Where the textarea has its default width, it is its
// scrollbar wider than an overflow:hidden one.
func TestTextareaContributionCountsItsScrollbarOnce(t *testing.T) {
	const float, minContent = "float:left", "width:min-content"
	for _, tc := range []struct {
		parent, style string
		// parentWidth and width are border-box; a zero parentWidth wants the
		// parent as wide as the textarea, and the textarea widthMore than an
		// overflow:hidden one there.
		parentWidth, width float64
		widthMore          float64
	}{
		{float, "", 0, 0, 15},
		{minContent, "", 0, 0, 15},
		{"width:max-content", "", 0, 0, 15},
		{"display:table", "", 0, 0, 15},
		{"display:inline-flex;flex-direction:column", "", 0, 0, 15},
		{"display:inline-grid", "", 0, 0, 15},
		// The later overflow wins: a gutter and no scrollbar.
		{float, "overflow:hidden;scrollbar-gutter:stable", 0, 0, 0},
		{float, "min-width:50%", 0, 0, 15},
		{minContent, "width:50%;min-width:max-content", 0, 0, 15},
		{float, "width:100px", 106, 106, 0},
		{minContent, "width:100px;box-sizing:border-box", 100, 100, 0},
		{float, "width:auto;min-width:300px", 306, 306, 0},
		{minContent, "width:auto;min-width:300px;box-sizing:border-box", 300, 300, 0},
		{float, "width:auto;max-width:100px", 106, 106, 0},
		{minContent, "width:auto;max-width:100px;box-sizing:border-box", 100, 100, 0},
		{float, "width:50%;min-width:300px", 306, 306, 0},
		{minContent, "width:50%;min-width:300px;box-sizing:border-box", 300, 300, 0},
		{float, "width:50%;max-width:100px", 106, 59, 0},
		{float, "width:50%;max-width:100px;box-sizing:border-box", 100, 50, 0},
		{minContent, "width:50%;min-width:100px", 106, 106, 0},
		{minContent, "width:50%;min-width:100px;box-sizing:border-box", 100, 100, 0},
		{minContent, "width:calc(50% + 100px)", 106, 159, 0},
		{minContent, "width:calc(50% + 100px);box-sizing:border-box", 100, 150, 0},
		{float, "width:calc(50% + 100px);max-width:80px", 86, 86, 0},
		{minContent, "width:calc(50% + 100px);max-width:80px;box-sizing:border-box", 80, 80, 0},
	} {
		layOut := func(style string) (parent, textarea *Box) {
			root := layoutBody(t, `<div style="width:400px"><div id="p" style="`+tc.parent+`"><textarea id="t" style="`+style+`">a</textarea></div></div>`)
			return mustFindBox(t, root, "p"), mustFindBox(t, root, "t")
		}
		style := "overflow:scroll;" + tc.style
		parent, box := layOut(style)
		wantParent, wantWidth := tc.parentWidth, tc.width
		if wantParent == 0 {
			_, hidden := layOut("overflow:hidden")
			wantParent, wantWidth = hidden.Width+tc.widthMore, hidden.Width+tc.widthMore
		}
		if parent.Width != wantParent || box.Width != wantWidth {
			t.Errorf("%s | %s: parent %g textarea %g, want %g and %g", tc.parent, style, parent.Width, box.Width, wantParent, wantWidth)
		}
	}
}

// TestTextareaContainIntrinsicSize: a contain-intrinsic-size length is a content
// size, so a size-contained textarea adds its own scrollbars and gutters to it,
// and a float around it takes that width.
func TestTextareaContainIntrinsicSize(t *testing.T) {
	const contain = "contain:size;contain-intrinsic-size:100px 80px;"
	const preWrap = "white-space:pre-wrap;"
	wide := strings.Repeat("abcdefgh ", 12)
	tall := strings.Repeat("x&#10;", 14)
	both := strings.Repeat(wide+"&#10;", 14)
	for _, tc := range []struct {
		style, content string
		width, height  float64
		noFloat        bool
	}{
		{style: "overflow:hidden", content: "a", width: 106, height: 86},
		{style: "overflow:auto", content: "a", width: 106, height: 86},
		{style: "overflow:auto;" + preWrap, content: tall, width: 121, height: 86},
		{style: "overflow:auto;white-space:pre", content: both, width: 121, height: 101},
		{style: "overflow:auto;white-space:pre", content: wide, width: 106, height: 101},
		{style: "overflow:scroll", content: "a", width: 121, height: 101},
		{style: "overflow:scroll;scrollbar-width:thin", content: "a", width: 116, height: 96},
		{style: "overflow:scroll;scrollbar-width:none", content: "a", width: 106, height: 86},
		{style: "overflow:hidden;scrollbar-gutter:stable", content: "a", width: 121, height: 86},
		{style: "overflow:hidden;scrollbar-gutter:stable both-edges", content: "a", width: 136, height: 86},
		{style: "overflow-x:scroll;overflow-y:hidden", content: "a", width: 106, height: 101},
		{style: "overflow:scroll;contain-intrinsic-size:auto 100px", content: "a", width: 121, height: 121},
		{style: "overflow:scroll;contain-intrinsic-size:auto 100px auto 80px", content: "a", width: 121, height: 101},
		{style: verticalRL + "overflow:auto", content: "a", width: 106, height: 86},
		{style: verticalRL + "overflow:auto;" + preWrap, content: tall, width: 106, height: 101},
		{style: verticalRL + "overflow:hidden;scrollbar-gutter:stable", content: "a", width: 106, height: 101},
		{style: verticalRL + "overflow:scroll", content: "a", width: 121, height: 101},
		// louis14 does not yet widen a float for this one's auto scrollbar.
		{style: verticalRL + "overflow:auto;white-space:pre", content: both, width: 121, height: 101, noFloat: true},
	} {
		textarea := `<textarea id="t" style="` + contain + tc.style + `">` + tc.content + `</textarea>`
		box := mustFindBox(t, layoutBody(t, `<div style="width:400px">`+textarea+`</div>`), "t")
		if box.Width != tc.width || box.Height != tc.height {
			t.Errorf("%s: %gx%g, want %gx%g", tc.style, box.Width, box.Height, tc.width, tc.height)
		}
		if tc.noFloat {
			continue
		}
		root := layoutBody(t, `<div id="p" style="float:left">`+textarea+`</div>`)
		parent, box := mustFindBox(t, root, "p"), mustFindBox(t, root, "t")
		if parent.Width != tc.width || box.Width != tc.width {
			t.Errorf("float, %s: parent %g textarea %g, want %g", tc.style, parent.Width, box.Width, tc.width)
		}
	}
}

// TestTextareaContainmentKeepsTheDefaultSize: the default size is not content,
// so size containment keeps it on every axis without a contain-intrinsic-size
// length.
func TestTextareaContainmentKeepsTheDefaultSize(t *testing.T) {
	for _, mode := range []string{"", verticalRL} {
		for _, overflow := range []string{"overflow:hidden", "overflow:auto", "overflow:scroll"} {
			width, height := textareaAloneSize(t, mode+overflow)
			for _, contain := range []string{"contain:size", "contain:inline-size", "contain:strict"} {
				wantTextareaAloneSize(t, mode+overflow+";"+contain, width, height)
			}
		}
	}
	// A length replaces the default size on the contained axes it names, and
	// there only.
	width, height := textareaAloneSize(t, "overflow:scroll")
	vrlWidth, _ := textareaAloneSize(t, verticalRL+"overflow:scroll")
	for _, tc := range []struct {
		style         string
		width, height float64
	}{
		{"contain:size;contain-intrinsic-width:100px", 121, height},
		{"contain:size;contain-intrinsic-height:80px", width, 101},
		{"contain:size;contain-intrinsic-size:0px", 21, 21},
		{"contain:inline-size;contain-intrinsic-size:100px 80px", 121, height},
		{verticalRL + "contain:size;contain-intrinsic-size:0px", 21, 21},
		{verticalRL + "contain:inline-size;contain-intrinsic-size:100px 80px", vrlWidth, 101},
	} {
		wantTextareaAloneSize(t, "overflow:scroll;"+tc.style, tc.width, tc.height)
	}
}

// TestTextareaIgnoresObjectViewBox: object-view-box applies to replaced content,
// which a textarea's default size is not.
func TestTextareaIgnoresObjectViewBox(t *testing.T) {
	width, height := textareaAloneSize(t, "overflow:auto")
	wantTextareaAloneSize(t, "overflow:auto;object-view-box:inset(10px)", width, height)
}
