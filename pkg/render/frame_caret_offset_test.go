package render_test

import (
	"fmt"
	"image"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// The caret after the last character of a text fragment is past its letter
// spacing, which the fragment's width leaves out. Where justification or a
// tab has widened the fragment, it is at the fragment's end. Every want is
// where Chrome 159 paints it.
func TestFrameCaret_OffsetAtTextEnd(t *testing.T) {
	runCaretCases(t, []caretCase{
		{name: "letter spacing", css: "width:280px;letter-spacing:5px", body: "abc", offsets: []int{3}, want: image.Pt(75, 0)},
		{name: "negative letter spacing", css: "width:280px;letter-spacing:-5px", body: "abc", offsets: []int{3}, want: image.Pt(45, 0)},
		{name: "letter spacing, before an element", css: "width:280px;letter-spacing:5px", body: `abc<b style="font-weight:400">de</b>`, offsets: []int{3}, want: image.Pt(75, 0)},
		{name: "letter spacing, at a soft wrap", css: "width:120px;letter-spacing:5px", body: "abcd efgh", offsets: []int{4}, want: image.Pt(100, 0)},
		{name: "letter spacing, before a forced break", css: "width:280px;letter-spacing:5px;white-space:pre", body: "abc\ndef", offsets: []int{3}, want: image.Pt(75, 0)},
		{name: "a tab at the end", css: "width:280px;white-space:pre-wrap", body: "abc\t", offsets: []int{4}, want: image.Pt(160, 0)},
		{name: "a justified space at the end", css: "width:200px;text-align:justify", body: `aa <b style="font-weight:400">bb</b> cc ddddddd`, offsets: []int{3}, want: image.Pt(80, 0)},
	})
}

// caretCase is a page and where its caret is painted.
type caretCase struct {
	name, css, attr, body string
	offsets               []int       // UTF-16
	lineOnly              bool        // only the caret's line is checked: want.Y
	want                  image.Point // the caret's top left corner
}

// runCaretCases checks the caret at each offset of each case's first text,
// in an editable block of 20px Ahem. X may be a pixel off: the bar straddles
// the offset, and the two can round it to different pixels.
func runCaretCases(t *testing.T, cases []caretCase) {
	// Chrome's UA style for contenteditable changes where lines break, which
	// louis14 does not have: the page sets the two properties back.
	const style = `<!doctype html><style>@font-face{font-family:Ar;src:url(NotoKufiArabic-Regular.ttf)}body{margin:0;background:white}#t{font:20px/20px Ahem;color:transparent;outline:none;line-break:auto;overflow-wrap:normal;caret-color:lime;caret-animation:manual;hyphenate-character:"Z"}</style>`
	for _, tc := range cases {
		for _, off := range tc.offsets {
			t.Run(fmt.Sprintf("%s/%d", tc.name, off), func(t *testing.T) {
				img := render.RenderWithCaret(t, style+`<div id=t contenteditable `+tc.attr+` style="`+tc.css+`">`+tc.body+`</div>`, true,
					func(target *html.Node) (*html.Node, int) { return target.Children[0], off })
				caret := pixelBounds(img, isGreen)
				if caret.Empty() {
					t.Fatal("no caret")
				}
				d := caret.Min.Sub(tc.want)
				if tc.lineOnly {
					d.X = 0
				}
				if d.X < -1 || d.X > 1 || d.Y != 0 {
					t.Errorf("caret at %v, want %v", caret, tc.want)
				}
			})
		}
	}
}
