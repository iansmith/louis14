package layout

import (
	"slices"
	"testing"
)

// Every line box has the base direction of its line, whichever way the line
// is made: that of its block, and with unicode-bidi: plaintext that of its own
// text (PhysicalLineBoxFragment::BaseDirection, core/layout/inline/
// physical_line_box_fragment.h:59-64 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). None is left at left to right in a
// right-to-left block.
func TestLineBox_BaseDirection(t *testing.T) {
	const hebrew = "\u05d0\u05d1"
	for _, tc := range []struct {
		name, body string
		lines      int
	}{
		{"wrapped", `<div style="width:60px">aa bb</div>`, 2},
		{"forced breaks and an empty line", `aa<br><br>bb`, 3},
		{"no in-flow content", `<span style="position:relative"><a style="position:absolute"></a></span>`, 1},
		{"ruby", `<ruby>aa<rt>bb</rt></ruby>`, 1},
		{"wrapped ruby", `<div style="width:60px"><ruby>aa<rt>bb</rt></ruby> <ruby>cc<rt>dd</rt></ruby></div>`, 2},
		{"inline-block", `aa <span style="display:inline-block">bb</span>`, 2},
		{"columns", `<div style="columns:2;width:200px;height:20px;line-height:20px">aa<br>bb</div>`, 2},
		{"block around lines", `<span>aa<div>bb</div>cc</span>`, 3},
		{"ellipsis", `<div style="width:60px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">aa bb cc dd</div>`, 1},
		{"text-box-trim", `<div style="text-box-trim:trim-both;text-box-edge:cap alphabetic">aa<br>bb</div>`, 2},
		{"vertical", `<div style="writing-mode:vertical-rl;height:60px">aa bb</div>`, 2},
		{"first line", `<style>.f::first-line{font-size:10px}</style><div class="f" style="width:60px">aa bb cc</div>`, 2},
		{"list item and its marker", `<ul><li>aa</ul>`, 2},
		{"table", `<table><td>aa</table>`, 1},
		{"text field", `<input value="aa" style="display:block">`, 1},
		{"textarea", `<textarea style="display:block">aa</textarea>`, 1},
		{"button", `<button style="display:block">aa</button>`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := baseDirections(layoutRootTestHTML(t, `<!DOCTYPE html><html dir="rtl"><style>body{font:20px/20px Ahem}</style><body>`+tc.body), nil)
			if want := slices.Repeat([]Direction{DirectionRTL}, tc.lines); !slices.Equal(got, want) {
				t.Errorf("base directions %v, want %v", got, want)
			}
		})
	}
	for _, dir := range []string{"ltr", "rtl"} {
		t.Run("plaintext, "+dir+" block", func(t *testing.T) {
			got := baseDirections(layoutRootTestHTML(t, `<!DOCTYPE html><div style="unicode-bidi:plaintext" dir="`+dir+`">aa<br>`+hebrew+`</div>`), nil)
			if want := []Direction{DirectionLTR, DirectionRTL}; !slices.Equal(got, want) {
				t.Errorf("base directions %v, want %v", got, want)
			}
		})
	}
}

// baseDirections appends the base directions of the line boxes in b to dirs,
// in box-tree order.
func baseDirections(b *Box, dirs []Direction) []Direction {
	if b.IsLineBox {
		dirs = append(dirs, b.BaseDirection)
	}
	for _, child := range b.Children {
		dirs = baseDirections(child, dirs)
	}
	return dirs
}
