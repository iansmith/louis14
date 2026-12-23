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
func followedRatioItem(style string) string {
	return `<div id=i style="aspect-ratio:2/1;` + style + `">XX</div>`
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
		return flexFollowerCase{name, container, followedRatioItem(style), r, r, fragRect{w, 0, 10, 10}}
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
		return flexFollowerCase{name, container, followedRatioItem(style),
			fragRect{0, 0, 20, h}, fragRect{0, y, 20, 10}, fragRect{20, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		at("both", "height:100px;", "margin:auto 0", 100, 45),
		at("top", "height:100px;", "margin-top:auto", 100, 90),
		at("both, short line", "height:40px;", "margin:auto 0", 40, 15),
		at("both, wrapping", "height:100px;flex-wrap:wrap;", "margin:auto 0", 100, 45),
	})
}
