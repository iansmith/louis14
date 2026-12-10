package layout

import (
	"testing"

	"louis14/pkg/css"
)

// TestScrollbarExistence_FramesetHasNoScrollbars pins that a <frameset>
// never has scrollbars, whatever its overflow: PaintLayerScrollableArea::
// ComputeScrollbarExistence gives a frameset (and a fieldset) none
// (core/paint/paint_layer_scrollable_area.cc:1738-1747 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so none is reserved or
// painted. WPT css-overflow/overflow-no-frameset-propagation expects a
// blank page for `<frameset style="overflow:scroll">`; Chrome 157 reports
// the frameset's client size equal to its box.
func TestScrollbarExistence_FramesetHasNoScrollbars(t *testing.T) {
	for _, overflow := range []string{"scroll", "auto"} {
		t.Run(overflow, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><frameset id="f" style="overflow:`+overflow+`"></frameset>`)
			f := findBoxByID(root, "f")
			if f == nil {
				t.Fatal("missing frameset box")
			}
			if f.HasHorizontalScrollbar || f.HasVerticalScrollbar {
				t.Errorf("frameset scrollbars: horizontal %v, vertical %v; want none", f.HasHorizontalScrollbar, f.HasVerticalScrollbar)
			}
			if f.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("frameset reserves %+v for scrollbars, want nothing", f.Scrollbar)
			}
			if f.Height != 0 {
				t.Errorf("empty frameset is %v tall, want 0 (no horizontal scrollbar)", f.Height)
			}
		})
	}
}

// TestScrollbarExistence_FieldsetContainerHasNoScrollbars pins that a
// fieldset's own box has no scrollbars: its anonymous content box scrolls
// (ComputeScrollbarExistence's IsFieldset(), same Blink lines as above).
// The fieldset's min-content inline size therefore holds one scrollbar,
// the content box's: 300 of content, 2 x 12 of padding, 2 x 2 of border
// and the scrollbar (Chrome 157, 15px scrollbar: 343 for both overflow
// values).
func TestScrollbarExistence_FieldsetContainerHasNoScrollbars(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	for _, overflow := range []string{"scroll", "auto"} {
		t.Run(overflow, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><body style="margin:0">
<fieldset id="f" style="overflow:`+overflow+`; width:200px; height:100px; margin:0"><legend>L</legend><div style="height:300px;width:300px"></div></fieldset>`)
			f := findBoxByID(root, "f")
			if f == nil {
				t.Fatal("missing fieldset box")
			}
			if f.HasHorizontalScrollbar || f.HasVerticalScrollbar || f.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("fieldset scrollbars: horizontal %v, vertical %v, reserved %+v; want none",
					f.HasHorizontalScrollbar, f.HasVerticalScrollbar, f.Scrollbar)
			}
			if want := 300 + 2*12 + 2*2 + sb; f.Width != want {
				t.Errorf("fieldset is %v wide, want %v", f.Width, want)
			}
			content := f.Children[len(f.Children)-1]
			if !content.HasVerticalScrollbar || content.Scrollbar.Right != sb {
				t.Errorf("fieldset content box: vertical scrollbar %v, reserved %+v; want a %vpx scrollbar",
					content.HasVerticalScrollbar, content.Scrollbar, sb)
			}
		})
	}
}
