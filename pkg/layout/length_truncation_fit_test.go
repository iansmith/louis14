package layout

import (
	"strconv"
	"strings"
	"testing"
)

// LOU-516. Sizes truncate to LayoutUnit, so every length summed against one
// truncates too, as Blink converts them all in layout: what fits in decimal
// CSS must still fit. Blink @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// core/layout/: flex-basis, ResolveInlineLengthInternal (length_utils.cc:
// 79-107); gaps, ResolveColumnGapLength and ResolveRowGapLength (:1348-1370),
// flex/flex_layout_algorithm.cc RowGap (:155) and
// grid/grid_track_sizing_algorithm.cc CalculateGutterSize (:156);
// column-width, ResolveUsedColumnCount (:1290-1321); grid tracks,
// grid/grid_track_collection.cc:1216-1243; auto repeat,
// grid/grid_layout_utils.cc CalculateAutomaticRepetitions (:185).

// itemBoxes lays src out in an 800x600 viewport with no body margin and
// returns the boxes #a0, #a1, ... that items made.
func itemBoxes(t *testing.T, src string) []*Box {
	t.Helper()
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+src)
	var boxes []*Box
	for b := findBoxByID(root, "a0"); b != nil; b = findBoxByID(root, "a"+strconv.Itoa(len(boxes))) {
		boxes = append(boxes, b)
	}
	if len(boxes) == 0 {
		t.Fatalf("no #a0 in %s", src)
	}
	return boxes
}

// items repeats a div with the given style n times, with ids a0, a1, ...
func items(n int, style string, content ...string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(`<div id="a` + strconv.Itoa(i) + `" style="` + style + `">` + strings.Join(content, "") + `</div>`)
	}
	return b.String()
}

func TestLengthsSummedAgainstTruncatedSizesStillFit(t *testing.T) {
	// Wraps anywhere, and is wider than 33.4px when it does not.
	words := "<div>" + strings.Repeat(`<span style="display:inline-block;width:8px;height:1px"></span> `, 20) + "</div>"
	const row = `display:flex;flex-wrap:wrap;width:100.2px;`
	const column = `display:flex;flex-direction:column;flex-wrap:wrap;width:100px;height:100.2px;`
	cases := []struct {
		name string
		// sameX: the items share a line when they share an x (a column, or a
		// vertical writing mode), else when they share a y.
		sameX bool
		src   string
	}{
		{"flex-basis", false, `<div style="` + row + `">` + items(3, "flex:0 0 33.4px;height:10px") + `</div>`},
		{"flex-basis column", true, `<div style="` + column + `">` + items(3, "flex:0 0 33.4px;width:10px") + `</div>`},
		{"flex-basis calc", false, `<div style="` + row + `">` + items(3, "flex:0 0 calc(0% + 33.4px);height:10px") + `</div>`},
		{"flex-basis calc column", true, `<div style="` + column + `">` + items(3, "flex:0 0 calc(0% + 33.4px);width:10px") + `</div>`},
		{"inline-flex basis", false, `<div style="display:inline-flex;flex-wrap:wrap">` + items(3, "flex:0 0 33.33px;height:10px") + `</div>`},
		{"flex column-gap", false, `<div style="` + row + `column-gap:0.2px">` + items(2, "flex:none;width:50px;height:10px") + `</div>`},
		{"flex row-gap", true, `<div style="` + column + `row-gap:0.2px">` + items(2, "flex:none;width:10px;height:50px") + `</div>`},
		{"flex calc column-gap", false, `<div style="` + row + `column-gap:calc(0% + 0.2px)">` + items(2, "flex:none;width:50px;height:10px") + `</div>`},
		{"inline-flex column-gap", false, `<div style="display:inline-flex;flex-wrap:wrap;column-gap:0.2px">` + items(3, "flex:0 0 33.33px;height:10px") + `</div>`},
		{"grid auto-fill", false, `<div style="display:grid;width:100.2px;grid-template-columns:repeat(auto-fill,33.4px)">` + items(3, "height:10px") + `</div>`},
		{"grid auto-fill column-gap", false, `<div style="display:grid;width:100.39px;column-gap:0.2px;grid-template-columns:repeat(auto-fill,33.33px)">` + items(3, "height:10px") + `</div>`},
		{"grid auto-fill minmax", false, `<div style="display:grid;width:100.2px;grid-template-columns:repeat(auto-fill,minmax(33.4px,1fr))">` + items(3, "height:10px") + `</div>`},
		{"grid auto-fill rows", true, `<div style="display:grid;width:300px;height:100.2px;grid-auto-flow:column;grid-auto-columns:10px;grid-template-rows:repeat(auto-fill,33.4px)">` + items(3, "") + `</div>`},
		{"grid fit-content track", false, `<div style="width:100.2px">` + items(3, "float:left;font-size:0;display:grid;grid-template-columns:fit-content(33.4px)", words) + `</div>`},
		{"multicol column-width", false, `<div style="width:100.2px;column-width:33.4px;column-gap:0">` + items(3, "height:10px") + `</div>`},
		{"multicol column-gap", false, `<div style="width:100.2px;column-width:50px;column-gap:0.2px">` + items(2, "height:10px") + `</div>`},
		{"contain-intrinsic-width", false, `<div style="` + row + `">` + items(3, "flex:none;contain:size;contain-intrinsic-width:33.4px;height:10px") + `</div>`},
		{"vertical-rl flex-basis", true, `<div style="writing-mode:vertical-rl;display:flex;flex-wrap:wrap;width:100px;height:100.2px">` + items(3, "flex:0 0 33.4px;width:10px") + `</div>`},
		{"vertical-rl column-gap", true, `<div style="writing-mode:vertical-rl;display:flex;flex-wrap:wrap;width:100px;height:100.2px;column-gap:0.2px">` + items(2, "flex:none;width:10px;height:50px") + `</div>`},
	}
	for _, c := range cases {
		boxes := itemBoxes(t, c.src)
		for i, b := range boxes[1:] {
			got, want := b.Y, boxes[0].Y
			if c.sameX {
				got, want = b.X, boxes[0].X
			}
			if got != want {
				t.Errorf("%s: item %d left the line (at %v, item 0 at %v)", c.name, i+1, got, want)
			}
		}
	}
}

// A percentage or calc() gap truncates like any other length, and the columns
// that share the rest divide in LayoutUnit. 100.2px is 6412/64.
func TestPercentAndCalcGapsTruncate(t *testing.T) {
	flex := items(2, "flex:none;width:10px;height:10px") + `</div>`
	blocks := items(2, "height:10px") + `</div>`
	cases := []struct {
		name string
		src  string
		want float64 // item 1's x
	}{
		{"flex %", `<div style="display:flex;width:100.2px;column-gap:30%">` + flex, (640 + 1923.0) / 64},
		{"flex calc", `<div style="display:flex;width:100.2px;column-gap:calc(10% + 0.4px)">` + flex, (640 + 666.0) / 64},
		{"grid %", `<div style="display:grid;width:100.2px;column-gap:30%;grid-template-columns:10px 10px">` + blocks, (640 + 1923.0) / 64},
		{"grid calc", `<div style="display:grid;width:100.2px;column-gap:calc(10% + 0.4px);grid-template-columns:10px 10px">` + blocks, (640 + 666.0) / 64},
		// (6412 - 1923) / 2 = 2244 columns.
		{"multicol %", `<div style="width:100.2px;column-count:2;column-gap:30%">` + blocks, (2244 + 1923.0) / 64},
		{"multicol calc", `<div style="width:100.2px;column-count:2;column-gap:calc(10% + 0.4px)">` + blocks, (2873 + 666.0) / 64},
	}
	for _, c := range cases {
		boxes := itemBoxes(t, c.src)
		if len(boxes) != 2 || boxes[1].X != c.want {
			t.Errorf("%s: item 1 x = %v, want %v", c.name, boxes[len(boxes)-1].X, c.want)
		}
	}
}

// Intrinsic sizing sums the same truncated lengths layout does.
func TestIntrinsicSizesSumTruncatedLengths(t *testing.T) {
	flexItems := items(3, "flex:0 0 33.33px;height:10px")
	const multicol = `column-count:2;column-width:33.4px;column-gap:0.2px`
	const grid = `display:grid;column-gap:0.2px;grid-template-columns:33.4px 33.4px`
	cases := []struct {
		name  string
		style string
		body  string
		want  float64 // container's border-box width
	}{
		{"flex max-content", "display:flex;width:max-content;column-gap:0.2px", flexItems, (3*2133 + 2*12.0) / 64},
		{"flex min-content", "display:flex;width:min-content;column-gap:0.2px", flexItems, (3*2133 + 2*12.0) / 64},
		{"grid max-content", grid + ";width:max-content", items(2, "height:10px"), (2*2137 + 12.0) / 64},
		{"grid min-content", grid + ";width:min-content", items(2, "height:10px"), (2*2137 + 12.0) / 64},
		{"multicol max-content", multicol + ";width:max-content", items(2, "height:10px"), (2*2137 + 12.0) / 64},
	}
	for _, c := range cases {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><div id="c" style="`+c.style+`">`+c.body+`</div>`)
		if got := findBoxByID(root, "c").Width; got != c.want {
			t.Errorf("%s: width = %v, want %v", c.name, got, c.want)
		}
	}
}

// The checkbox's natural size is what its padding leaves of 13px, so the
// padding that sizes it is the padding that lays it out.
func TestCheckboxWithFractionalPaddingStays13px(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><input id="c" type="checkbox" style="margin:0;padding:0.2px">`)
	if b := findBoxByID(root, "c"); b.Width != 13 || b.Height != 13 {
		t.Errorf("checkbox = %v x %v, want 13 x 13", b.Width, b.Height)
	}
}
