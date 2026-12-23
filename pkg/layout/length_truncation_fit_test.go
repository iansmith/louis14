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
// grid/grid_layout_utils.cc CalculateAutomaticRepetitions (:185); table cell,
// column and row lengths, table/table_layout_utils.cc:275, :314 and
// table/table_layout_algorithm_types.cc:39-53; border-spacing,
// ComputedStyle::TableBorderSpacing (core/style/computed_style.h:2105-2111);
// insets, ResolveInset (relative_utils.cc:29-37) and ComputeOutOfFlowInsets
// (absolute_utils.cc:469-473); number line-heights,
// ComputedStyle::ComputedLineHeightAsFixed (core/style/computed_style.cc:
// 2451-2452).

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

// elements repeats a tag element with the given style n times, with ids a0,
// a1, ... as itemBoxes reads them.
func elements(tag string, n int, style string, content ...string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(`<` + tag + ` id="a` + strconv.Itoa(i) + `" style="` + style + `">` + strings.Join(content, "") + `</` + tag + `>`)
	}
	return b.String()
}

// items is elements of divs.
func items(n int, style string, content ...string) string {
	return elements("div", n, style, content...)
}

func TestLengthsSummedAgainstTruncatedSizesStillFit(t *testing.T) {
	// Wraps anywhere, and is wider than 33.4px when it does not.
	words := "<div>" + strings.Repeat(`<span style="display:inline-block;width:8px;height:1px"></span> `, 20) + "</div>"
	const row = `display:flex;flex-wrap:wrap;width:100.2px;`
	const column = `display:flex;flex-direction:column;flex-wrap:wrap;width:100px;height:100.2px;`
	tables := func(n int, style, rows string) string {
		return elements("table", n, "border-spacing:0;"+style, rows)
	}
	const shortColumn = `<div style="` + column + `height:30.42px">`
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
		{"table border-spacing", false, `<div style="width:80.28px">` + tables(2, "float:left;border-spacing:10.07px", `<tr><td style="padding:0"><div style="width:20px;height:10px"></div></td></tr>`) + `</div>`},
		{"table cell widths", false, `<div style="width:40.28px">` + tables(2, "float:left", `<tr><td style="padding:0;width:10.07px;height:10px"></td><td style="padding:0;width:10.07px"></td></tr>`) + `</div>`},
		{"table column widths", false, `<div style="width:40.28px">` + tables(2, "float:left", `<col style="width:10.07px"><col style="width:10.07px"><tr><td style="padding:0;height:10px"></td><td style="padding:0"></td></tr>`) + `</div>`},
		{"table cell heights", true, shortColumn + tables(3, "flex:none", `<tr><td style="padding:0;width:10px;height:10.14px"></td></tr>`) + `</div>`},
		{"table row heights", true, shortColumn + tables(3, "flex:none", `<tr style="height:10.14px"><td style="padding:0;width:10px"></td></tr>`) + `</div>`},
		// Three 648/64 multicols fit the 30.42px column.
		{"multicol column-height", true, shortColumn + items(3, "column-count:1;column-height:10.14px", `<div style="height:1px"></div>`) + `</div>`},
		{"inline insets", false, `<div style="position:relative;width:87.64px;height:50px"><div style="position:absolute;left:10.49px;right:10.49px">` + items(2, "float:left;width:33.33px;height:10px") + `</div></div>`},
		{"block insets", true, `<div style="position:relative;width:100px;height:121.39px"><div style="position:absolute;top:10.7px;bottom:10.7px;display:flex;flex-direction:column;flex-wrap:wrap">` + items(3, "flex:none;width:10px;height:33.33px") + `</div></div>`},
		// Two number line-heights of 1228/64 fit 38.4px's 2457/64.
		{"number line-height flex column", true, `<div style="` + column + `height:38.4px;font-size:16px">` + items(2, "width:10px;line-height:1.2", "x") + `</div>`},
		{"number line-height multicol", true, `<div style="column-count:2;column-gap:0;column-fill:auto;width:200px;height:38.4px;font-size:16px;line-height:1.2;orphans:1;widows:1">` + items(2, "", "x") + `</div>`},
		// Not a wrap: the offset has to cancel the float's width.
		{"relative inset", true, `<div id="a0" style="float:left;width:10.14px;height:10px"></div><div id="a1" style="float:left;width:10px;height:10px;position:relative;left:-10.14px"></div>`},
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

// A percentage or calc() gap truncates like any other length, before the
// columns share what is left. 100.2px is 6412/64.
func TestPercentAndCalcGapsTruncate(t *testing.T) {
	flex := items(2, "flex:none;width:10px;height:10px") + `</div>`
	blocks := items(2, "height:10px") + `</div>`
	// Both multicol gaps are 416.7/64 and cut to 416: four columns of
	// (6412 - 3*416) / 4 = 1291, the last at 3 * (1291 + 416). Uncut, it
	// lands half a 64th further and rounds up; with two columns it would not.
	four := items(4, "height:10px") + `</div>`
	const fourth = 3 * (1291 + 416.0) / 64
	cases := []struct {
		name string
		src  string
		want float64 // the last item's x
	}{
		{"flex %", `<div style="display:flex;width:100.2px;column-gap:30%">` + flex, (640 + 1923.0) / 64},
		{"flex calc", `<div style="display:flex;width:100.2px;column-gap:calc(10% + 0.4px)">` + flex, (640 + 666.0) / 64},
		{"grid %", `<div style="display:grid;width:100.2px;column-gap:30%;grid-template-columns:10px 10px">` + blocks, (640 + 1923.0) / 64},
		{"grid calc", `<div style="display:grid;width:100.2px;column-gap:calc(10% + 0.4px);grid-template-columns:10px 10px">` + blocks, (640 + 666.0) / 64},
		{"multicol %", `<div style="width:100.2px;column-count:4;column-gap:6.5%">` + four, fourth},
		{"multicol calc", `<div style="width:100.2px;column-count:4;column-gap:calc(6% + 0.5px)">` + four, fourth},
	}
	for _, c := range cases {
		boxes := itemBoxes(t, c.src)
		if last := len(boxes) - 1; boxes[last].X != c.want {
			t.Errorf("%s: item %d x = %v, want %v", c.name, last, boxes[last].X, c.want)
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

// A relative table cell's percentage inset resolves against its row's
// specified block size, itself a LayoutUnit: 300% of 10.14px is three times
// 648/64.
func TestTableRowPercentBasisTruncates(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><table style="border-spacing:0">`+
		`<tr style="height:10.14px"><td id="c" style="padding:0;position:relative;top:300%"></td></tr></table>`)
	if got, want := findBoxByID(root, "c").Y, 3*648.0/64; got != want {
		t.Errorf("cell y = %v, want %v", got, want)
	}
}

// A multicol's column-height is a LayoutUnit (LayoutUnit(Style().
// ColumnHeight()), column_layout_algorithm.h:241 and :246 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so with no row gap each row
// starts where a block of the same specified height ends.
func TestColumnHeightAgreesWithBlockHeights(t *testing.T) {
	boxes := itemBoxes(t, `<div style="column-count:1;column-height:10.14px;row-gap:0;width:100px">`+items(3, "height:10.14px")+`</div>`)
	const height = 648.0 / 64
	for i, b := range boxes {
		if want := float64(i) * height; b.Y != want || b.Height != height {
			t.Errorf("block %d: y, height = %v, %v; want %v, %v", i, b.Y, b.Height, want, height)
		}
	}
}
