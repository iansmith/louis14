package layout

import (
	"fmt"
	"strings"
	"testing"
)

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
	checkFlexAndFollower(t, "float:left;", cases)
}

// checkBlockFlexItemAndFollower is checkFlexItemAndFollower for a block-level
// container, which takes its width from the 400px around it.
func checkBlockFlexItemAndFollower(t *testing.T, cases []flexFollowerCase) {
	checkFlexAndFollower(t, "", cases)
}

func checkFlexAndFollower(t *testing.T, flow string, cases []flexFollowerCase) {
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, ahemPage+`<div style="display:flow-root;width:400px">`+
				`<div id=c style="`+flow+`display:flex;`+tc.container+`">`+tc.item+`</div>`+
				`<div id=f style="`+flow+`width:10px;height:10px"></div></div>`)
			for id, rects := range got {
				got[id] = rects[:1] // the rest are the line boxes of its text
			}
			checkRectsFrom(t, got, map[string][]fragRect{"c": {tc.c}, "i": {tc.i}, "f": {tc.f}}, "Chrome 158")
		})
	}
}

// followedDiv is the item #i.
func followedDiv(style, text string) string {
	return `<div id=i style="` + style + `">` + text + `</div>`
}

// followedRatioItem is the item #i with a 2/1 aspect ratio.
func followedRatioItem(style, text string) string {
	return followedDiv("aspect-ratio:2/1;"+style, text)
}

// shrinkWrappedCase is a flexFollowerCase whose container takes its item's size.
func shrinkWrappedCase(name, container, item string, w, h float64) flexFollowerCase {
	r := fragRect{0, 0, w, h}
	return flexFollowerCase{name, container, item, r, r, fragRect{w, 0, 10, 10}}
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
		return shrinkWrappedCase(name, container, followedRatioItem(style, "XX"), w, h)
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		sized("wrapping", "height:100px;flex-wrap:wrap;", "", 20, 100),
		sized("max-width", "height:100px;", "max-width:30px", 30, 100),
		sized("max-width, wrapping", "height:100px;flex-wrap:wrap;", "max-width:30px", 20, 100),
		sized("zero basis, min-width zero", "height:40px;", "flex:0 0 0;min-width:0", 0, 40),
		sized("zero basis, scroll container", "height:40px;", "flex:0 0 0;overflow:hidden", 0, 40),
	})
}

// align-self:normal is stretch for a flex item, whatever align-items holds
// (ResolvedAlignSelf) (LOU-1335). Rects from Chrome 158 headless.
func TestFlexLayoutOfAlignSelfNormalItemStretches(t *testing.T) {
	const centred = "height:100px;align-items:center;"
	const normal = "align-self:normal"
	checkFlexItemAndFollower(t, []flexFollowerCase{
		shrinkWrappedCase("ratio item", centred, followedRatioItem(normal, "XX"), 200, 100),
		shrinkWrappedCase("plain item", centred, followedDiv(normal, "XX"), 20, 100),
	})
}

// A percentage height inside a column flexbox's ratio item is indefinite while
// the item's content is measured: the base the item itself resolves against
// does not reach its children (CalculateChildPercentageSize). The item's own
// percentage height still transfers through the ratio; the cases with one have
// a definite width, their container not yet taking it from the item (LOU-1335).
// Rects from Chrome 158 headless.
func TestFlexContentSizeOfRatioItemWithPercentageChild(t *testing.T) {
	const column = "flex-direction:column;height:100px;align-items:flex-start;"
	const wrapping = "flex-direction:column;flex-wrap:wrap;height:100px;"
	const box = `<div style="height:100%;aspect-ratio:2/1"></div>`
	const inline = `<span style="display:inline-block;height:100%;aspect-ratio:1"></span>`
	at := func(name, container, style, child string, w float64, item fragRect) flexFollowerCase {
		return flexFollowerCase{name, container, followedRatioItem(style, child),
			fragRect{0, 0, w, 100}, item, fragRect{w, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		at("block child", column, "", box, 0, fragRect{0, 0, 0, 0}),
		at("inline child, wrapping", wrapping, "", inline, 0, fragRect{0, 0, 20, 10}),
		at("item with a percentage min-height", column+"width:100px;", "min-height:50%", box, 100, fragRect{0, 0, 100, 50}),
		at("item with a percentage height", column+"width:100px;", "height:50%", inline, 100, fragRect{0, 0, 100, 50}),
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

// A column item that does not stretch takes the line's cross size, or the
// container's, as its available inline size, which its margins, borders and
// padding come out of once (BuildSpaceForLayout) (LOU-1335). Rects from
// Chrome 158 headless.
func TestFlexLayoutOfColumnItemTakesItsMarginsOnce(t *testing.T) {
	const edges = "padding:2px 3px;border:1px solid"
	item := func(style string) string { return `<div id=i style="` + style + `">XXXX XX</div>` }
	checkFlexItemAndFollower(t, []flexFollowerCase{
		{"fit-content", "flex-direction:column;", item("width:fit-content;" + edges),
			fragRect{0, 0, 78, 16}, fragRect{0, 0, 78, 16}, fragRect{78, 0, 10, 10}},
		{"flex-start with margins", "flex-direction:column;align-items:flex-start;", item("margin:0 5px;" + edges),
			fragRect{0, 0, 88, 16}, fragRect{5, 0, 78, 16}, fragRect{88, 0, 10, 10}},
	})
}

// The content size of a column item with an aspect ratio is the ratio of the
// inline size it gets (BlockSizeFunc over InlineSizeFunc), and the ratio gives
// its content no percentage base (ComputeInitialBlockSizeForFragment with
// IsInitialBlockSizeIndefinite). The content the layout measured is held to the
// limits the ratio transfers from the inline ones (BlockSizeFunc(kIntrinsic),
// ComputeTransferredMinMaxBlockSizes) (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexContentSizeOfColumnRatioItem(t *testing.T) {
	const column = "flex-direction:column;"
	const wrap = "flex-direction:column;flex-wrap:wrap;width:100px;"
	const edges = "padding:2px 3px;border:1px solid;"
	fitted := func(name, style, text string, w, h float64) flexFollowerCase {
		return shrinkWrappedCase(name, column, followedRatioItem(style, text), w, h)
	}
	narrow := followedRatioItem("max-width:50px;flex:0 0 0", "XXXX XX")
	half := fragRect{0, 0, 50, 25}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		fitted("percentage child", "", `<div style="height:50%;width:50%"></div>XX`, 20, 10),
		fitted("keyword width, zero basis", "width:max-content;flex:0 0 0", "XXXX XX", 70, 35),
		{"wrapping, max-width", wrap, narrow, fragRect{0, 0, 100, 25}, half, fragRect{100, 0, 10, 10}},
		{"wrapping, fixed height", wrap + "height:40px;", narrow, fragRect{0, 0, 100, 40}, half, fragRect{100, 0, 10, 10}},
		fitted("max-width, zero basis", "max-width:20px;flex:0 0 0", "XX XX", 20, 10),
		fitted("border-box max-width, zero basis", "max-width:28px;box-sizing:border-box;"+edges+"flex:0 0 0", "XX XX", 28, 14),
		{"max-width, not stretched", column + "width:100px;align-items:flex-start;",
			followedRatioItem("max-width:20px;"+edges+"flex:0 0 0", "XX XX"),
			fragRect{0, 0, 100, 16}, fragRect{0, 0, 28, 16}, fragRect{100, 0, 10, 10}},
		{"max-width keyword, stretched", column + "width:100px;",
			followedRatioItem("max-width:min-content;flex:0 0 0", "XX XX"),
			fragRect{0, 0, 100, 10}, fragRect{0, 0, 20, 10}, fragRect{100, 0, 10, 10}},
	})
}

// A wrapping row container stretches nothing while it is sized from its items,
// so a ratio item's percentage min-height resolves against the container's
// cross size (BuildSpaceForIntrinsicInlineSize) (LOU-1335). Rects from Chrome
// 158 headless.
func TestFlexIntrinsicSizeOfWrappingRowContainerStretchesNothing(t *testing.T) {
	const wrap = "height:100px;flex-wrap:wrap;"
	const edges = "min-height:50%;padding:2px 3px;border:1px solid"
	ratio := fragRect{0, 0, 108, 100}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		{"percentage min-height, empty", wrap, followedRatioItem(edges, ""), ratio, ratio, fragRect{108, 0, 10, 10}},
		{"percentage min-height, text", wrap, followedRatioItem(edges, "XXXX XX"), ratio, ratio, fragRect{108, 0, 10, 10}},
	})
}

// An item's keyword min and max inline sizes hold at the size the flexbox
// fixes, and the minimum wins over the maximum (ClampSizeToMinAndMax; a fixed
// inline size is not clamped again, ComputeInlineSizeForFragment) (LOU-1335).
// Rects from Chrome 158 headless.
func TestFlexLayoutOfItemHoldsItsKeywordLimits(t *testing.T) {
	const line = "height:20px;"
	sized := func(name, container, style, text string, w, h float64) flexFollowerCase {
		return shrinkWrappedCase(name, container, followedDiv(style, text), w, h)
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		sized("max-width", line, "aspect-ratio:2/1;max-width:min-content", "XX", 40, 20),
		sized("max-width, tall ratio", line, "aspect-ratio:1/2;max-width:min-content", "XX", 10, 20),
		sized("min-width over width", line, "aspect-ratio:2/1;width:10px;min-width:min-content", "XX", 40, 20),
		sized("max-width under width", line, "aspect-ratio:1/1;width:100px;max-width:min-content", "XX", 20, 20),
		sized("minimum wins", "align-items:flex-start;",
			"aspect-ratio:1/1;flex:0 1 10px;min-width:min-content;max-width:20px", "XXX XX", 30, 30),
		sized("column, fit-content minimum", "flex-direction:column;",
			"aspect-ratio:1/1;flex:0 1 10px;min-width:fit-content;max-width:20px", "XXX XX", 60, 60),
	})
}

// A percentage max-width of an item resolves against the flexbox's inner width
// (child_percentage_size_) (LOU-1335). Rects from Chrome 158 headless.
func TestFlexLayoutOfRatioItemPercentageMaxWidth(t *testing.T) {
	checkFlexItemAndFollower(t, []flexFollowerCase{
		{"definite width", "width:400px;", followedDiv("aspect-ratio:1/1;max-width:50%", "XX"),
			fragRect{0, 0, 400, 20}, fragRect{0, 0, 20, 20}, fragRect{0, 20, 10, 10}},
		{"auto cross margins", "height:100px;", followedDiv("aspect-ratio:1/1;margin:auto 0;max-width:50%", "XX"),
			fragRect{0, 0, 20, 100}, fragRect{0, 45, 10, 10}, fragRect{20, 0, 10, 10}},
	})
}

// The limits an item's aspect ratio transfers from its min-block-size and
// max-block-size hold its content-based flex base size and automatic minimum
// where its main axis is its inline one (ComputeMinMaxSizes,
// ComputeMinMaxInlineSizesFromAspectRatio) (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexLayoutOfRatioItemHoldsItsTransferredLimits(t *testing.T) {
	const text = "XX XXX"
	const vertical = "writing-mode:vertical-rl;height:100px;"
	const horizontal = "width:100px;"
	across := func(name, style string, w, h float64) flexFollowerCase {
		return flexFollowerCase{name, vertical, followedDiv(style, text),
			fragRect{0, 0, 20, 100}, fragRect{0, 0, w, h}, fragRect{20, 0, 10, 10}}
	}
	along := func(name, style string, w, h float64) flexFollowerCase {
		c := fragRect{0, 0, 100, h}
		return flexFollowerCase{name, horizontal, followedDiv(style, text),
			c, fragRect{0, 0, w, h}, fragRect{100, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		across("vertical, max-width", "aspect-ratio:1/1;flex:0 1 10px;max-width:20px", 20, 20),
		across("vertical, max-width, wide ratio", "aspect-ratio:2/1;max-width:20px", 20, 10),
		across("vertical, content basis", "aspect-ratio:1/1;flex-basis:content;max-width:20px", 20, 20),
		along("max-height", "aspect-ratio:1/1;max-height:20px", 20, 20),
		along("max-height, tall ratio", "aspect-ratio:1/2;flex:0 1 10px;max-height:20px", 10, 20),
		along("max-height, content basis", "aspect-ratio:1/1;flex-basis:content;max-height:20px", 20, 20),
		along("min-height", "aspect-ratio:1/1;flex:0 1 10px;min-height:40px", 40, 40),
	})
}

// A row flexbox's cross axis is its block axis whatever an item's writing mode,
// so an orthogonal item's percentage height resolves against the flexbox's
// definite height before layout (LOU-1335). Rects from Chrome 158 headless.
func TestFlexLayoutOfOrthogonalRatioItemPercentageHeight(t *testing.T) {
	const definite = "width:300px;height:100px;"
	const vertical = "writing-mode:vertical-rl;align-self:flex-start;"
	across := func(name, style string, w, h float64) flexFollowerCase {
		return flexFollowerCase{name, definite, followedDiv(style, ""),
			fragRect{0, 0, 300, 100}, fragRect{0, 0, w, h}, fragRect{300, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		across("height", vertical+"aspect-ratio:1/1;height:50%", 50, 50),
		across("height, wide ratio", vertical+"aspect-ratio:2/1;height:100%", 200, 100),
		across("height, no align-self", "writing-mode:vertical-rl;aspect-ratio:1/1;height:50%", 50, 50),
		{"height, definite container height", "height:100px;", followedDiv(vertical+"aspect-ratio:1/1;height:50%", ""),
			fragRect{0, 0, 50, 100}, fragRect{0, 0, 50, 50}, fragRect{50, 0, 10, 10}},
	})
}

// A keyword min or max width of a ratio item with no definite cross size is a
// content size held to the limits its ratio transfers from min-height and
// max-height (BlockNode::ComputeMinMaxSizes) (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexLayoutOfRatioItemKeywordLimitsHoldTheTransferredOnes(t *testing.T) {
	const definite = "width:300px;"
	across := func(name, style, text string, side float64) flexFollowerCase {
		return flexFollowerCase{name, definite, followedDiv("aspect-ratio:1/1;"+style, text),
			fragRect{0, 0, 300, side}, fragRect{0, 0, side, side}, fragRect{300, 0, 10, 10}}
	}
	const text = "XX"
	checkFlexItemAndFollower(t, []flexFollowerCase{
		across("max-content maximum under min-height", "min-height:100px;max-width:max-content", text, 100),
		across("fit-content maximum under min-height", "min-height:100px;max-width:fit-content", text, 100),
		across("min-content maximum under min-height", "min-height:100px;max-width:min-content", text, 100),
		across("max-content minimum over max-height", "max-height:30px;min-width:max-content", "XXXXXXXXXX", 30),
		shrinkWrappedCase("shrink-wrapped", "",
			followedDiv("aspect-ratio:1/1;min-height:100px;max-width:max-content", text), 100, 100),
	})
}

// A keyword main size of an aspect-ratio item is its specified size
// suggestion (ResolveMainInlineLength, ResolveMainBlockLength), so the
// automatic minimum does not hold the item to its longer content (LOU-1335).
// Rects from Chrome 158 headless.
func TestFlexAutomaticMinimumOfRatioItemKeywordMainSize(t *testing.T) {
	text := "XXXXXXXXXX"
	row := "width:300px;height:200px;"
	inRow := func(name, style string, w float64) flexFollowerCase {
		return flexFollowerCase{name, row, followedDiv(style, text),
			fragRect{0, 0, 300, 200}, fragRect{0, 0, w, 30}, fragRect{300, 0, 10, 10}}
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		inRow("width against a max cross size", "aspect-ratio:2/1;max-height:30px;width:max-content", 60),
		inRow("width against a square ratio", "aspect-ratio:1/1;max-height:30px;width:max-content", 30),
		inRow("max-content width", "aspect-ratio:2/1;height:30px;width:max-content", 60),
		inRow("min-content width", "aspect-ratio:2/1;height:30px;width:min-content", 60),
		{"column height", "flex-direction:column;width:300px;height:5px;",
			followedDiv("align-self:flex-start;aspect-ratio:4/1;width:40px;height:max-content", "XXXX XXXX XXXX XXXX"),
			fragRect{0, 0, 300, 5}, fragRect{0, 0, 40, 10}, fragRect{300, 0, 10, 10}},
	})
}

// A keyword min or max height of an aspect-ratio item is the height its ratio
// transfers from its width, as its flex base size is (BlockSizeFunc for
// kContent), not the height of its content (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexKeywordBlockLimitsOfRatioItem(t *testing.T) {
	const ratio = "align-self:flex-start;aspect-ratio:1/1;"
	const container = "flex-direction:column;width:300px;"
	column := func(name, style string, w, h float64) flexFollowerCase {
		return flexFollowerCase{name, container, followedDiv(style, "XX"),
			fragRect{0, 0, 300, h}, fragRect{0, 0, w, h}, fragRect{300, 0, 10, 10}}
	}
	square := func(name, style string, side float64) flexFollowerCase {
		return column(name, style, side, side)
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		square("max-content max", ratio+"max-height:max-content", 20),
		square("min width", ratio+"min-width:100px;max-height:max-content", 100),
		square("min-content max", ratio+"min-width:100px;max-height:min-content", 100),
		square("fit-content max", ratio+"min-width:100px;max-height:fit-content", 100),
		square("width", ratio+"width:100px;max-height:max-content", 100),
		square("overflow hidden", ratio+"min-width:100px;max-height:max-content;overflow:hidden", 100),
		square("stretched", "aspect-ratio:1/1;max-height:max-content", 300),
		square("border-box", ratio+"max-height:max-content;padding:5px 7px;box-sizing:border-box", 34),
		column("padding", ratio+"min-width:100px;max-height:max-content;padding:5px 7px", 114, 110),
		square("max-content min", ratio+"width:100px;min-height:max-content;flex:0 0 0", 100),
		square("fit-content min", ratio+"width:100px;min-height:fit-content;flex:0 0 0", 100),
		{"shorter container", container + "height:5px;", followedDiv(ratio+"max-height:max-content", "XX"),
			fragRect{0, 0, 300, 5}, fragRect{0, 0, 20, 20}, fragRect{300, 0, 10, 10}},
	})
}

// A sizing value that is no size is auto: the cascade keeps `AUTO` and an
// invalid value as written, which Blink's parser reads as auto or drops, so
// the item stretches and keeps its automatic minimum
// (DoesItemComputedCrossSizeHaveAuto) (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexSizeThatIsNoSizeIsAuto(t *testing.T) {
	const row, column = "height:100px;", "flex-direction:column;width:300px;"
	stretchedColumn := fragRect{0, 0, 300, 10}
	var cases []flexFollowerCase
	for _, v := range []string{"AUTO", "foo", "content", "fit-content(20px)"} {
		cases = append(cases,
			shrinkWrappedCase("row height "+v, row, followedDiv("height:"+v, "XX"), 20, 100),
			flexFollowerCase{"column width " + v, column, followedDiv("width:"+v, "XX"),
				stretchedColumn, stretchedColumn, fragRect{300, 0, 10, 10}})
	}
	checkFlexItemAndFollower(t, append(cases,
		shrinkWrappedCase("ratio item, height foo", "height:50px;", followedRatioItem("height:foo", "XX"), 100, 50),
		shrinkWrappedCase("ratio item, min-width foo", "",
			followedDiv("aspect-ratio:1/1;height:20px;min-width:foo", "XXXXXXXXXX"), 100, 20),
	))
}

// The keyword min and max widths of a stretched replaced item resolve against
// the size it takes from its stretched height (MinMaxSizesFunc in the item's
// layout space) (LOU-1335). Rects from Chrome 158 headless.
func TestFlexKeywordLimitsOfStretchedReplacedItem(t *testing.T) {
	sized := func(name, item string, w, h float64) flexFollowerCase {
		return flexFollowerCase{name, "height:50px;width:300px;", item,
			fragRect{0, 0, 300, 50}, fragRect{0, 0, w, h}, fragRect{300, 0, 10, 10}}
	}
	canvas := func(style string) string {
		return `<canvas id=i width=40 height=20 style="` + style + `"></canvas>`
	}
	checkFlexItemAndFollower(t, []flexFollowerCase{
		sized("max-width max-content", canvas("max-width:max-content;flex:1"), 100, 50),
		sized("max-width min-content", canvas("max-width:min-content"), 100, 50),
		sized("max-width and max-height", canvas("max-width:max-content;max-height:30px;flex:1"), 60, 30),
		sized("min-width min-content", canvas("min-width:min-content;flex:0 0 0"), 100, 50),
		sized("svg with a viewBox", `<svg id=i viewBox="0 0 2 1" style="max-width:fit-content;flex:1"></svg>`, 100, 50),
	})
}

// inlineBoxes is two 30x20 inline-blocks: 60px of max-content width.
var inlineBoxes = strings.Repeat(styledDiv("display:inline-block;width:30px;height:20px", ""), 2)

// blockCase is a case of checkBlockFlexItemAndFollower, whose follower is below
// its container.
func blockCase(name, container, item string, cw, ch float64, i fragRect) flexFollowerCase {
	return flexFollowerCase{name, container, item, fragRect{0, 0, cw, ch}, i, fragRect{0, ch, 10, 10}}
}

// An item is measured in the space it is laid out in: a shrink-to-fit width is
// no percentage base, and an orthogonal item takes none (BuildSpaceForLayout)
// (LOU-1335). Rects from Chrome 158 headless.
func TestFlexContentSizeKeepsTheContainersPercentageBase(t *testing.T) {
	const wrapping = "flex-direction:column;flex-wrap:wrap;"
	block := styledDiv("width:40px;height:30px", "")
	half := followedDiv("max-width:50%", inlineBoxes)
	checkBlockFlexItemAndFollower(t, []flexFollowerCase{
		blockCase("orthogonal item", "", followedDiv("writing-mode:vertical-rl;overflow:hidden;max-width:50%", block),
			400, 30, fragRect{0, 0, 40, 30}),
		blockCase("wrapping column", wrapping, half, 400, 22, fragRect{0, 0, 200, 22}),
		blockCase("wrapping column with a height", wrapping+"height:100px;", half, 400, 100, fragRect{0, 0, 200, 22}),
	})
}

// A percentage block size is indefinite while the content of an item in an
// auto-height flexbox is measured (child_percentage_size_) (LOU-1335). Rects
// from Chrome 158 headless.
func TestFlexKeywordWidthOfRatioItemWithIndefiniteMaxHeight(t *testing.T) {
	var cases []flexFollowerCase
	for _, v := range []string{"max-content", "min-content", "fit-content"} {
		cases = append(cases, blockCase(v, "", followedDiv("aspect-ratio:1;width:"+v+";max-height:100%",
			styledDiv("width:30px;height:20px", "")), 400, 30, fragRect{0, 0, 30, 30}))
	}
	checkBlockFlexItemAndFollower(t, cases)
}

// The keyword min-height of an orthogonal replaced item is its natural inline
// size (ComputeReplacedSize with the inline lengths ignored) (LOU-1335). Rects
// from Chrome 158 headless.
func TestFlexKeywordLimitsOfOrthogonalReplacedItem(t *testing.T) {
	var cases []flexFollowerCase
	for _, v := range []string{"max-content", "min-content", "fit-content"} {
		cases = append(cases, blockCase("min-height "+v, "",
			`<canvas id=i width=30 height=50 style="writing-mode:vertical-rl;height:20px;min-height:`+v+`"></canvas>`,
			400, 50, fragRect{0, 0, 30, 50}))
	}
	checkBlockFlexItemAndFollower(t, cases)
}

// A wrapping column stretches no item before its lines, so a replaced item's
// flex basis comes from its natural size (BuildSpaceForLayout) (LOU-1335).
// Rects from Chrome 158 headless.
func TestFlexBaseSizeOfReplacedItemInWrappingColumn(t *testing.T) {
	const wrapping = "flex-direction:column;flex-wrap:wrap;align-items:normal;"
	canvas := `<canvas id=i width=30 height=50></canvas>`
	wide := `<canvas id=i width=40 height=20></canvas>` + styledDiv("width:10px;height:30px", "")
	checkBlockFlexItemAndFollower(t, []flexFollowerCase{
		blockCase("canvas", wrapping, canvas, 400, 50, fragRect{0, 0, 400, 50}),
		blockCase("canvas with a height", wrapping+"height:100px;", canvas, 400, 100, fragRect{0, 0, 400, 50}),
		blockCase("beside a sibling", wrapping, wide, 400, 50, fragRect{0, 0, 400, 20}),
	})
}

// A column flexbox measures a ratio item with its block size indefinite
// (IsInitialBlockSizeIndefinite), so its height gives its content width nothing
// (LOU-1335). Rects from Chrome 158 headless.
func TestFlexContentSizeOfColumnRatioItemIgnoresItsHeight(t *testing.T) {
	const column = "flex-direction:column;"
	const content = "aspect-ratio:3/1;height:30px;flex-basis:content;overflow:hidden;align-self:flex-start"
	const limited = "aspect-ratio:3/1;height:30px;min-width:30px;flex:1 1 0;align-self:flex-start"
	checkBlockFlexItemAndFollower(t, []flexFollowerCase{
		blockCase("content basis, empty", column, followedDiv(content, ""), 400, 0, fragRect{0, 0, 0, 0}),
		blockCase("content basis", column, followedDiv(content, "XXX"), 400, 10, fragRect{0, 0, 30, 10}),
		blockCase("min-width", column, followedDiv(limited, ""), 400, 10, fragRect{0, 0, 30, 10}),
	})
}

// The content of an orthogonal ratio item is measured at the cross size it
// takes, and a keyword flex-basis transfers through its ratio as an auto one
// does (BlockSizeFunc, MinMaxSizesFunc) (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexContentSizeOfOrthogonalRatioItem(t *testing.T) {
	const column = "flex-direction:column;height:160px;width:90px;"
	var cases []flexFollowerCase
	for _, basis := range []string{"max-content", "min-content", "fit-content", "content", "auto"} {
		style := "writing-mode:vertical-rl;flex-basis:" + basis + ";aspect-ratio:"
		cases = append(cases,
			blockCase("row "+basis, "height:100px;", followedDiv(style+"1/2", inlineBoxes), 400, 100, fragRect{0, 0, 50, 100}),
			flexFollowerCase{"column " + basis, column, followedDiv(style+"3/1", inlineBoxes),
				fragRect{0, 0, 90, 160}, fragRect{0, 0, 90, 30}, fragRect{0, 160, 10, 10}})
	}
	checkBlockFlexItemAndFollower(t, cases)
}

// In a vertical-rl flexbox a percentage max-width does not shrink an item's
// keyword width below the width it takes (LOU-1335). Rects from Chrome 158
// headless.
func TestFlexKeywordWidthWithPercentageMaxInVerticalContainer(t *testing.T) {
	const column = "flex-direction:column;writing-mode:vertical-rl;"
	var cases []flexFollowerCase
	for _, v := range []string{"max-content", "min-content", "fit-content"} {
		item := followedDiv("width:"+v+";max-width:50%", styledDiv("width:40px;height:30px", ""))
		cases = append(cases,
			flexFollowerCase{"column " + v, column, item, fragRect{0, 0, 40, 30}, fragRect{0, 0, 40, 30}, fragRect{0, 30, 10, 10}},
			flexFollowerCase{"column with a width " + v, column + "width:200px;", item,
				fragRect{0, 0, 200, 30}, fragRect{160, 0, 40, 30}, fragRect{0, 30, 10, 10}},
			flexFollowerCase{"row " + v, "writing-mode:vertical-rl;", item, fragRect{0, 0, 40, 30}, fragRect{0, 0, 40, 30}, fragRect{0, 30, 10, 10}})
	}
	checkBlockFlexItemAndFollower(t, cases)
}

// A sizing keyword is ASCII case-insensitive, so it keeps the automatic minimum
// written in any case (LOU-1335). Rects from Chrome 158 headless.
func TestFlexMinSizeKeywordInAnyCase(t *testing.T) {
	var cases []flexFollowerCase
	for _, v := range []string{"MIN-CONTENT", "Max-Content", "FIT-CONTENT"} {
		cases = append(cases, blockCase(v, "flex-direction:column;height:40px;",
			followedDiv("aspect-ratio:1;min-height:"+v, ""), 400, 40, fragRect{0, 0, 400, 400}))
	}
	checkBlockFlexItemAndFollower(t, cases)
}

// The line is what a `stretch` height fills, and no percentage base for an
// item a sizing keyword keeps from stretching (LOU-1335). Rects from Chrome
// 158 headless.
func TestFlexRowItemKeywordCrossSizeAgainstTheLine(t *testing.T) {
	block := styledDiv("width:40px;height:30px", "")
	beside := styledDiv("width:10px;height:50px", "")
	var cases []flexFollowerCase
	for _, v := range []string{"stretch", "-webkit-fill-available"} {
		cases = append(cases, blockCase(v, "", followedDiv("height:"+v, block)+beside,
			400, 50, fragRect{0, 0, 40, 50}))
	}
	cases = append(cases, blockCase("max-content with a percentage maximum", "",
		followedDiv("height:max-content;max-height:50%", block), 400, 30, fragRect{0, 0, 40, 30}))
	cases = append(cases, blockCase("a percentage that does not stretch", "",
		followedDiv("height:50%", block)+beside, 400, 50, fragRect{0, 0, 40, 30}))
	checkBlockFlexItemAndFollower(t, cases)
}

// The keyword min and max widths of a control that a percentage width
// compresses take the smaller min-content its container was sized from
// (ContentMinimumInlineSize) (LOU-1335). Rects from Chrome 158 headless.
func TestFlexKeywordLimitsOfPercentageWidthControl(t *testing.T) {
	const bare = "margin:0;padding:0;border:0;height:10px;width:50%;"
	var cases []flexFollowerCase
	for _, control := range []struct{ name, tag string }{
		{"text input", `<input id=i type=text style="%s">`},
		{"textarea", `<textarea id=i style="%s"></textarea>`},
		{"range", `<input id=i type=range style="%s">`},
		{"select", `<select id=i style="%s"><option>XXX</option></select>`},
		{"file input", `<input id=i type=file style="%s">`},
	} {
		sized := func(limit, style string, w float64) flexFollowerCase {
			cw := w + 7 // the square beside the item
			return flexFollowerCase{control.name + " " + limit, "",
				fmt.Sprintf(control.tag, bare+style) + styledDiv("width:7px;height:7px", ""),
				fragRect{0, 0, cw, 10}, fragRect{0, 0, w, 10}, fragRect{cw, 0, 10, 10}}
		}
		cases = append(cases,
			sized("max-width", "max-width:min-content;flex:0 0 70px", 0),
			sized("min-width", "min-width:min-content;flex:0 0 70px", 70),
			sized("min-width over the basis", "min-width:min-content;flex:0 0 3px", 3),
		)
	}
	checkFlexItemAndFollower(t, cases)
}
