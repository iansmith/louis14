package layout

import "testing"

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

// TestTextareaDefaultSizeHoldsItsScrollbar: the default size adds the
// scrollbar thickness, on top of an overflow:hidden textarea's, to the inline
// size for block-direction overflow scroll or auto, and to the block size for
// inline-direction overflow scroll only.
func TestTextareaDefaultSizeHoldsItsScrollbar(t *testing.T) {
	const overflowing = "a&#10;b&#10;c&#10;d&#10;e&#10;f"
	const vertical = "writing-mode:vertical-rl;"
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
		{vertical, "overflow:scroll", "a", 15, 15},
		{vertical, "overflow:auto", "a", 0, 15},
		{vertical, "overflow-x:auto;overflow-y:hidden", "a", 0, 15},
		{vertical, "overflow-x:hidden;overflow-y:auto", "a", 0, 0},
		{vertical, "overflow-x:scroll;overflow-y:hidden", "a", 0, 15},
		{vertical, "overflow-x:hidden;overflow-y:scroll", "a", 15, 0},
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
			box := mustFindBox(t, layoutBody(t, `<div style="`+tc.parent+`"><textarea id="t" style="`+style+`">a</textarea></div>`), "t")
			if box.Width != wantWidth || box.Height != wantHeight {
				t.Errorf("%s, %s: %gx%g, want %gx%g", tc.name, style, box.Width, box.Height, wantWidth, wantHeight)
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
