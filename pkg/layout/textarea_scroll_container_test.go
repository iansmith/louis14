package layout

import (
	"testing"

	"louis14/pkg/css"
)

// textareaScrollStyle gives the textareas of the tests below a 120x100
// content box holding 40px Ahem (three characters a line) with a 1px border.
const textareaScrollStyle = `<!DOCTYPE html><style>
body { margin: 0 }
textarea, div.d { font: 40px/1 Ahem; width: 120px; height: 100px;
	border: 1px solid; padding: 0; margin: 0;
	white-space: pre-wrap; overflow-wrap: break-word }
</style>`

// mustFindBox is findBoxByID for a box the test cannot go on without.
func mustFindBox(t *testing.T, root *Box, id string) *Box {
	t.Helper()
	box := findBoxByID(root, id)
	if box == nil {
		t.Fatalf("missing #%s", id)
	}
	return box
}

// boxClientSize is box's border box less its borders and scrollbars and
// scrollbar gutters (Element.clientWidth / clientHeight).
func boxClientSize(box *Box) PhysicalSize {
	return PhysicalSize{
		Width:  box.Width - box.Border.Left - box.Border.Right - box.Scrollbar.Left - box.Scrollbar.Right,
		Height: box.Height - box.Border.Top - box.Border.Bottom - box.Scrollbar.Top - box.Scrollbar.Bottom,
	}
}

// TestTextareaIsScrollContainer pins that a <textarea> with overflow scrolls
// like any block container (LayoutTextControlMultiLine is a LayoutBlockFlow,
// core/layout/forms/layout_text_control_multi_line.h:13 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad): its scrollbars take their room
// out of the content box, the border box stays, and its overflow is
// scrollable. Sizes are Chrome 159's, with classic 15px scrollbars. A div
// styled like the textarea and holding its text has the same ones here, as
// in css-text's white-space/trailing-space-and-text-alignment references.
func TestTextareaIsScrollContainer(t *testing.T) {
	const xAuto = "overflow-x: auto; overflow-y: hidden; "
	tests := []struct {
		name         string
		style, text  string
		offset       PhysicalSize
		client       PhysicalSize
		scroll       PhysicalSize
		hBar, vBar   bool
		minX, maxX   float64
		wrapperStyle string
	}{
		{name: "pre ltr", style: xAuto + "white-space: pre", text: "XXX &#10;X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 85}, scroll: PhysicalSize{160, 85},
			hBar: true, maxX: 40},
		{name: "pre rtl", style: xAuto + "white-space: pre; direction: rtl", text: "XXX &#10;X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 85}, scroll: PhysicalSize{160, 85},
			hBar: true, minX: -40},
		{name: "break-spaces ltr", style: xAuto + "white-space: break-spaces; overflow-wrap: normal", text: "XXX X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 85}, scroll: PhysicalSize{160, 85},
			hBar: true, maxX: 40},
		{name: "break-spaces rtl", style: xAuto + "white-space: break-spaces; overflow-wrap: normal; direction: rtl", text: "XXX X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 85}, scroll: PhysicalSize{160, 85},
			hBar: true, minX: -40},
		{name: "scroll", style: "overflow: scroll", text: "X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{105, 85}, scroll: PhysicalSize{105, 85},
			hBar: true, vBar: true},
		{name: "scroll thin", style: "overflow: scroll; scrollbar-width: thin", text: "X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{110, 90}, scroll: PhysicalSize{110, 90},
			hBar: true, vBar: true},
		{name: "hidden", style: "overflow: hidden; white-space: pre", text: "XXXXX",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 100}, scroll: PhysicalSize{200, 100},
			maxX: 80},
		{name: "hidden rtl", style: "overflow: hidden; white-space: pre; direction: rtl", text: "XXXXX",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 100}, scroll: PhysicalSize{200, 100},
			minX: -80},
		{name: "hidden, block-axis overflow", style: "overflow: hidden", text: "X&#10;X&#10;X&#10;X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{120, 100}, scroll: PhysicalSize{120, 160}},
		{name: "auto vertical scrollbar", style: "overflow: auto; height: 60px", text: "X&#10;X",
			offset: PhysicalSize{122, 62}, client: PhysicalSize{105, 60}, scroll: PhysicalSize{105, 80},
			vBar: true},
		{name: "auto, content rewraps beside the scrollbar", style: "overflow: auto", text: "XX XX XX XX",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{105, 100}, scroll: PhysicalSize{105, 160},
			vBar: true},
		{name: "auto with padding", style: "overflow: auto; padding: 10px 10px 0; white-space: pre", text: "XXXXX&#10;X&#10;X",
			offset: PhysicalSize{142, 112}, client: PhysicalSize{125, 95}, scroll: PhysicalSize{210, 130},
			hBar: true, vBar: true, maxX: 85},
		{name: "vertical-rl", style: "overflow: auto; white-space: pre; writing-mode: vertical-rl", text: "XXXXX&#10;X",
			offset: PhysicalSize{122, 102}, client: PhysicalSize{105, 100}, scroll: PhysicalSize{105, 200},
			vBar: true},
		{name: "border-box", style: xAuto + "white-space: pre; box-sizing: border-box", text: "XXX &#10;X",
			offset: PhysicalSize{120, 100}, client: PhysicalSize{118, 83}, scroll: PhysicalSize{160, 83},
			hBar: true, maxX: 42},
		{name: "percentage size", style: "overflow: scroll; width: 50%; height: 50%", text: "X",
			wrapperStyle: "width: 240px; height: 200px",
			offset:       PhysicalSize{122, 102}, client: PhysicalSize{105, 85}, scroll: PhysicalSize{105, 85},
			hBar: true, vBar: true},
		{name: "stretched flex item", style: "overflow: auto; height: auto; white-space: pre", text: "XXXXX",
			wrapperStyle: "display: flex; height: 150px",
			offset:       PhysicalSize{122, 150}, client: PhysicalSize{120, 133}, scroll: PhysicalSize{200, 133},
			hBar: true, maxX: 80},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layoutControl := func(open, end string) *Box {
				return mustFindBox(t, layoutRootTestHTML(t, textareaScrollStyle+
					`<div style="`+tt.wrapperStyle+`">`+open+` id="s" style="`+tt.style+`">`+tt.text+end+`</div>`), "s")
			}
			s := layoutControl("<textarea", "</textarea>")
			d := layoutControl(`<div class="d"`, "</div>")
			if s.Width != d.Width || s.Height != d.Height || s.Scrollbar != d.Scrollbar || s.ScrollSize != d.ScrollSize {
				t.Errorf("textarea %vx%v, scrollbar %+v, scroll size %v; a div has %vx%v, %+v, %v",
					s.Width, s.Height, s.Scrollbar, s.ScrollSize, d.Width, d.Height, d.Scrollbar, d.ScrollSize)
			}
			if got := (PhysicalSize{s.Width, s.Height}); got != tt.offset {
				t.Errorf("border box = %v, want %v", got, tt.offset)
			}
			if got := boxClientSize(s); got != tt.client {
				t.Errorf("client size = %v, want %v", got, tt.client)
			}
			if s.ScrollSize != tt.scroll {
				t.Errorf("scroll size = %v, want %v", s.ScrollSize, tt.scroll)
			}
			if s.HasHorizontalScrollbar != tt.hBar || s.HasVerticalScrollbar != tt.vBar {
				t.Errorf("scrollbars (horizontal, vertical) = %v, %v, want %v, %v",
					s.HasHorizontalScrollbar, s.HasVerticalScrollbar, tt.hBar, tt.vBar)
			}
			if s.MinimumScrollOffset.X != tt.minX || s.MaximumScrollOffset.X != tt.maxX {
				t.Errorf("horizontal scroll range = %v..%v, want %v..%v",
					s.MinimumScrollOffset.X, s.MaximumScrollOffset.X, tt.minX, tt.maxX)
			}
			if s.ScrollOffset.X != 0 {
				t.Errorf("scroll offset = %v, want 0", s.ScrollOffset.X)
			}
		})
	}
}

// TestTextareaShrunkFlexItems pins two textareas shrunk into a 100px row:
// their border boxes are 50px whether or not they hold a scrollbar (Chrome
// 159).
func TestTextareaShrunkFlexItems(t *testing.T) {
	tests := []struct {
		overflow string
		client   PhysicalSize
	}{
		{"hidden", PhysicalSize{48, 100}},
		{"auto", PhysicalSize{48, 85}},
		{"scroll", PhysicalSize{33, 85}},
	}
	for _, tt := range tests {
		t.Run(tt.overflow, func(t *testing.T) {
			ta := `<textarea style="width: 3ch; white-space: pre; overflow: ` + tt.overflow + `">XXXXX</textarea>`
			root := layoutRootTestHTML(t, textareaScrollStyle+`<div id="f" style="display: flex; width: 100px">`+ta+ta+`</div>`)
			f := mustFindBox(t, root, "f")
			if len(f.Children) != 2 {
				t.Fatalf("#f has %d items, want 2", len(f.Children))
			}
			for i, item := range f.Children {
				if got := (PhysicalSize{item.Width, item.Height}); got != (PhysicalSize{50, 102}) {
					t.Errorf("item %d border box = %v, want 50x102", i, got)
				}
				if got := boxClientSize(item); got != tt.client {
					t.Errorf("item %d client size = %v, want %v", i, got, tt.client)
				}
			}
		})
	}
}

// TestTextareaNarrowerThanItsScrollbar pins that a textarea too narrow for
// its vertical scrollbar keeps its width: the scrollbar takes what the
// content box has, as in any block container (CalculateInitialFragmentGeometry,
// core/layout/length_utils.cc:1715-1737 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Sizes are Chrome 159's.
func TestTextareaNarrowerThanItsScrollbar(t *testing.T) {
	root := layoutRootTestHTML(t, textareaScrollStyle+
		`<textarea id="s" style="overflow: scroll; box-sizing: border-box; width: 10px">X</textarea>`)
	s := mustFindBox(t, root, "s")
	if got := (PhysicalSize{s.Width, s.Height}); got != (PhysicalSize{10, 100}) {
		t.Errorf("border box = %v, want 10x100", got)
	}
	if got := boxClientSize(s); got != (PhysicalSize{0, 83}) {
		t.Errorf("client size = %v, want 0x83", got)
	}
}

// TestTextareaShorterThanItsScrollbar pins that a textarea too short for its
// horizontal scrollbar keeps its height, as any block container does: the
// block size resolves against border and padding alone (core/layout/
// block_layout_algorithm.cc:1403-1406 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Sizes are Chrome 159's.
func TestTextareaShorterThanItsScrollbar(t *testing.T) {
	tests := []struct {
		style          string
		offset, scroll PhysicalSize
	}{
		{"box-sizing: border-box; height: 10px", PhysicalSize{120, 10}, PhysicalSize{103, 40}},
		{"height: 5px", PhysicalSize{122, 7}, PhysicalSize{105, 40}},
	}
	for _, tt := range tests {
		t.Run(tt.style, func(t *testing.T) {
			root := layoutRootTestHTML(t, textareaScrollStyle+
				`<textarea id="s" style="overflow: scroll; `+tt.style+`">X</textarea>`)
			s := mustFindBox(t, root, "s")
			if got := (PhysicalSize{s.Width, s.Height}); got != tt.offset {
				t.Errorf("border box = %v, want %v", got, tt.offset)
			}
			if s.ScrollSize != tt.scroll {
				t.Errorf("scroll size = %v, want %v", s.ScrollSize, tt.scroll)
			}
		})
	}
}

// TestReplacedBoxStretchedBelowBorderAndPadding pins that a replaced box
// stretched into a track smaller than its border and padding is no shorter
// than they are. Sizes are Chrome 159's.
func TestReplacedBoxStretchedBelowBorderAndPadding(t *testing.T) {
	for _, tag := range []string{"iframe", "canvas", "video"} {
		t.Run(tag, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><div style="display: grid; grid-template-rows: 8px">`+
				`<`+tag+` id="s" style="border: 2px solid; padding: 5px; min-height: 0; align-self: stretch"></`+tag+`></div>`)
			if got := mustFindBox(t, root, "s").Height; got != 14 {
				t.Errorf("border-box height = %v, want 14", got)
			}
		})
	}
}

// TestTextareaScrollbarGutter pins that scrollbar-gutter reserves room in a
// textarea with no scrollbar (Chrome 159).
func TestTextareaScrollbarGutter(t *testing.T) {
	root := layoutRootTestHTML(t, textareaScrollStyle+
		`<textarea id="s" style="overflow: hidden; scrollbar-gutter: stable">X</textarea>`)
	s := mustFindBox(t, root, "s")
	if got := boxClientSize(s); got != (PhysicalSize{105, 100}) {
		t.Errorf("client size = %v, want 105x100", got)
	}
	if s.Width != 122 || s.HasVerticalScrollbar {
		t.Errorf("width = %v, vertical scrollbar = %v; want 122 and none", s.Width, s.HasVerticalScrollbar)
	}
}

// TestTextareaOverflowClipDoesNotScroll pins that overflow: clip makes no
// scroll container of a textarea.
func TestTextareaOverflowClipDoesNotScroll(t *testing.T) {
	root := layoutRootTestHTML(t, textareaScrollStyle+
		`<textarea id="s" style="overflow: clip; white-space: pre">XXXXX</textarea>`)
	s := mustFindBox(t, root, "s")
	if s.IsScrollContainer() {
		t.Error("overflow: clip textarea is a scroll container")
	}
	if got := boxClientSize(s); got != (PhysicalSize{120, 100}) {
		t.Errorf("client size = %v, want 120x100", got)
	}
}

// TestTextareaBaselineIsBottomEdge pins that a textarea sits on its line's
// baseline with its bottom edge, with and without scrollbars (Chrome 159),
// as an empty inline-block does.
func TestTextareaBaselineIsBottomEdge(t *testing.T) {
	root := layoutRootTestHTML(t, textareaScrollStyle+`<div style="font: 20px/1 Ahem; width: 600px">`+
		`<i id="r" style="display: inline-block; width: 10px; height: 10px"></i>`+
		`<textarea id="s" style="overflow: scroll">X</textarea>`+
		`<textarea id="h" style="overflow: hidden">X</textarea></div>`)
	r := mustFindBox(t, root, "r")
	for _, id := range []string{"s", "h"} {
		box := mustFindBox(t, root, id)
		if got, want := box.Y+box.Height, r.Y+r.Height; got != want {
			t.Errorf("#%s bottom edge = %v, want the baseline %v", id, got, want)
		}
	}
}

// TestInputAndSelectNeverScroll pins that <input> and <select> have no
// scrollbar whatever their overflow.
func TestInputAndSelectNeverScroll(t *testing.T) {
	for _, control := range []string{
		`<input id="s" style="overflow: scroll" value="XXXXXXXXXXXX">`,
		`<select id="s" style="overflow: scroll"><option>XXXXXXXXXXXX</option></select>`,
	} {
		root := layoutRootTestHTML(t, textareaScrollStyle+control)
		s := mustFindBox(t, root, "s")
		if s.Scrollbar != (css.BoxEdge{}) || s.HasHorizontalScrollbar || s.HasVerticalScrollbar || s.IsScrollContainer() {
			t.Errorf("%s: scrollbar = %+v, scroll container = %v; want none", control, s.Scrollbar, s.IsScrollContainer())
		}
	}
}
