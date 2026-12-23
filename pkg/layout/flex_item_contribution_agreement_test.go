package layout

import "testing"

// flexFollowerCase is a floated flex container around item, which has id i, and
// the rects of the container, of the item and of a 10x10 float after the
// container.
type flexFollowerCase struct {
	name, container, item string
	c, i, f               fragRect
}

// checkFlexItemAndFollower checks that each case's item is laid out at the size
// its container took from it, so that the content after the container does not
// overlap it.
func checkFlexItemAndFollower(t *testing.T, cases []flexFollowerCase) {
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, ahemPage+`<div style="display:flow-root;width:400px">`+
				`<div id=c style="float:left;display:flex;`+tc.container+`">`+tc.item+`</div>`+
				`<div id=f style="float:left;width:10px;height:10px"></div></div>`)
			for id, rects := range got {
				got[id] = rects[:1] // the rest are the line boxes of its text
			}
			checkRectsFrom(t, got, map[string][]fragRect{"c": {tc.c}, "i": {tc.i}, "f": {tc.f}}, "Chrome 158")
		})
	}
}

// followedRatioItem is the item #i with a 2/1 aspect ratio.
func followedRatioItem(style, text string) string {
	return `<div id=i style="aspect-ratio:2/1;` + style + `">` + text + `</div>`
}

// A keyword width is the flex base size of an item with flex-basis auto
// (ResolveMainInlineLength), not its max-content size (LOU-1335). Rects from
// Chrome 158 headless.
func TestFlexBaseSizeResolvesKeywordWidth(t *testing.T) {
	item := func(style string) string { return `<div id=i style="` + style + `">XXXX XX</div>` }
	small := fragRect{0, 0, 40, 20}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		{"flex none", "", item("flex:none;width:min-content"), small, small, fragRect{40, 0, 10, 10}},
		{"flex-shrink 0", "", item("flex-shrink:0;width:min-content"), small, small, fragRect{40, 0, 10, 10}},
		{"negative flex-basis", "", item("flex-basis:-1px;flex-shrink:0;width:min-content"), small, small, fragRect{40, 0, 10, 10}},
		{"beside a sibling", "", item("flex:none;width:min-content") + styledDiv("flex:none;width:min-content", "XX XXXXX"),
			fragRect{0, 0, 90, 20}, small, fragRect{90, 0, 10, 10}},
		{"narrow container", "width:30px;", item("flex:none;width:min-content"),
			fragRect{0, 0, 30, 20}, small, fragRect{30, 0, 10, 10}},
		{"fit-content", "width:30px;", item("flex:none;width:fit-content"),
			fragRect{0, 0, 30, 20}, small, fragRect{30, 0, 10, 10}},
		{"border-box", "", item("flex:none;width:min-content;box-sizing:border-box;padding:0 3px;border:1px solid"),
			fragRect{0, 0, 48, 22}, fragRect{0, 0, 48, 22}, fragRect{48, 0, 10, 10}},
	})
}

// A stretched item with an aspect ratio is laid out at its flexed main size: its
// ratio transfers from the line into its content sizes only, so its max-width
// and its flex-basis hold, and a wrapping container transfers nothing before its
// lines (BuildSpaceForLayout, WillChildCrossSizeBeContainerCrossSize)
// (LOU-1335). Rects from Chrome 158 headless.
func TestFlexLayoutOfStretchedRatioItemKeepsItsMainSize(t *testing.T) {
	sized := func(name, container, style string, w, h float64) flexFollowerCase {
		r := fragRect{0, 0, w, h}
		return flexFollowerCase{name, container, followedRatioItem(style, "XX"), r, r, fragRect{w, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		sized("wrapping", "height:100px;flex-wrap:wrap;", "", 20, 100),
		sized("max-width", "height:100px;", "max-width:30px", 30, 100),
		sized("max-width, wrapping", "height:100px;flex-wrap:wrap;", "max-width:30px", 20, 100),
		sized("zero basis, min-width zero", "height:40px;", "flex:0 0 0;min-width:0", 0, 40),
		sized("zero basis, scroll container", "height:40px;", "flex:0 0 0;overflow:hidden", 0, 40),
	})
}

// An item with an auto cross margin does not stretch (DoesItemStretch), so the
// container's cross size reaches neither its flex base size nor its automatic
// minimum (LOU-1335). Rects from Chrome 158 headless.
func TestFlexLayoutOfRatioItemWithAutoCrossMargin(t *testing.T) {
	at := func(name, container, style string, h, y float64) flexFollowerCase {
		return flexFollowerCase{name, container, followedRatioItem(style, "XX"),
			fragRect{0, 0, 20, h}, fragRect{0, y, 20, 10}, fragRect{20, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		at("both", "height:100px;", "margin:auto 0", 100, 45),
		at("top", "height:100px;", "margin-top:auto", 100, 90),
		at("both, short line", "height:40px;", "margin:auto 0", 40, 15),
		at("both, wrapping", "height:100px;flex-wrap:wrap;", "margin:auto 0", 100, 45),
	})
}

// emptyRatioCase is a flexFollowerCase around an empty item with a 2/1 aspect
// ratio, whose container is w by h and whose item is at item.
func emptyRatioCase(name, container, style string, w, h float64, item fragRect) flexFollowerCase {
	return flexFollowerCase{name, container, followedRatioItem(style, ""),
		fragRect{0, 0, w, h}, item, fragRect{w, 0, 10, 10}}
}

// The ratio an item's main size is transferred through is width over height
// whatever its writing mode, so it is turned into the item's logical axes
// (ComputedStyle::LogicalAspectRatio) (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexLayoutOfRatioItemTransfersItsLogicalRatio(t *testing.T) {
	const ortho = "writing-mode:vertical-rl"
	const vertical = "writing-mode:vertical-rl;"
	checkFlexItemAndFollower(t, []flexFollowerCase{
		emptyRatioCase("orthogonal item", "height:100px;", ortho, 200, 100, fragRect{0, 0, 200, 100}),
		emptyRatioCase("orthogonal item, wide container", "height:100px;width:300px;", ortho, 300, 100, fragRect{0, 0, 200, 100}),
		emptyRatioCase("orthogonal item, narrow container", "height:100px;width:50px;", ortho, 50, 100, fragRect{0, 0, 200, 100}),
		emptyRatioCase("orthogonal item, short column", "flex-direction:column;width:100px;height:10px;", ortho, 100, 10, fragRect{0, 0, 100, 50}),
		emptyRatioCase("vertical row", vertical+"width:100px;", "", 100, 50, fragRect{0, 0, 100, 50}),
		emptyRatioCase("vertical row, short", vertical+"width:100px;height:10px;", "", 100, 10, fragRect{0, 0, 100, 50}),
		emptyRatioCase("vertical column", vertical+"flex-direction:column;height:100px;width:300px;", "", 300, 100, fragRect{100, 0, 200, 100}),
		emptyRatioCase("horizontal item in a vertical row", vertical+"width:100px;", "writing-mode:horizontal-tb", 100, 50, fragRect{0, 0, 100, 50}),
	})
}

// A ratio with box-sizing: border-box relates the border boxes, in layout as in
// the contribution (ComputedStyle::BoxSizingForAspectRatio) (LOU-1335). Rects
// from Chrome 158 headless.
func TestFlexLayoutOfRatioItemTransfersThroughItsBoxSizing(t *testing.T) {
	const borderBox = "box-sizing:border-box;padding:10px"
	checkFlexItemAndFollower(t, []flexFollowerCase{
		emptyRatioCase("stretched", "height:100px;width:300px;", borderBox, 300, 100, fragRect{0, 0, 200, 100}),
		emptyRatioCase("automatic minimum", "height:100px;width:50px;", borderBox, 50, 100, fragRect{0, 0, 200, 100}),
		emptyRatioCase("orthogonal item", "height:100px;", "writing-mode:vertical-rl;"+borderBox, 200, 100, fragRect{0, 0, 200, 100}),
		emptyRatioCase("column", "flex-direction:column;width:100px;height:300px;",
			"box-sizing:border-box;border:10px solid", 100, 300, fragRect{0, 0, 100, 50}),
		emptyRatioCase("content-box in a vertical row", "writing-mode:vertical-rl;width:100px;height:300px;",
			"padding:10px", 100, 300, fragRect{0, 0, 100, 60}),
	})
}

// A math function with a percentage is not auto, so the item does not stretch,
// and while the container takes its cross size from the item the percentage has
// nothing to resolve against, so the size is that of the content (LOU-1335).
// Rects from Chrome 158 headless.
func TestFlexLayoutOfPercentageMathCrossSizeInAnAutoCrossContainer(t *testing.T) {
	checkbox := `<input type=checkbox id=i style="margin:0;border:0;padding:0;width:calc(50% + 2px)">`
	r := fragRect{0, 0, 13, 13}
	// The sibling gives the line a cross size the item must not take.
	sized := func(name, container, size string, item fragRect) flexFollowerCase {
		return flexFollowerCase{name, container,
			`<div id=i style="height:` + size + `">XX XX</div>` + styledDiv("height:40px;width:5px", ""),
			fragRect{0, 0, 55, 40}, item, fragRect{55, 0, 10, 10}}
	}
	line := fragRect{0, 0, 50, 10}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		{"checkbox, fixed main size", "writing-mode:vertical-rl;height:13px;", checkbox, r, r, fragRect{13, 0, 10, 10}},
		sized("calc()", "", "calc(50% + 2px)", line),
		sized("min()", "", "min(50%, 30px)", line),
		sized("min(), wrapping", "flex-wrap:wrap;", "min(50%, 30px)", line),
		sized("calc(), centered", "align-items:center;", "calc(50% + 2px)", fragRect{0, 15, 50, 10}),
	})
}
