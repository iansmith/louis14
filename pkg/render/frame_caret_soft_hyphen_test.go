package render_test

import (
	"fmt"
	"image"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// A caret beside a soft hyphen the line breaks at, as Chrome 159 paints it:
// before the soft hyphen at the end of the broken line; after it there too,
// unless the next line's text runs against the block's direction and no white
// space follows. A soft hyphen followed by white space is on that white
// space's line; a forced break ends its line, so preserved spaces after one do
// not move the soft hyphen to theirs. A soft hyphen that starts a line is not
// where the line broke, and the caret beside it stays on the line it starts.
// Where the soft hyphen only splits a line into pieces, the break has nothing
// to say.
//
// Where on its line Chrome paints the caret after a soft hyphen in left to
// right text of a right to left block turns on Blink's bidi adjustment,
// which louis14 does not have, so those rows check the line alone. X may be a
// pixel off: the bar straddles the offset, and the two can round it to
// different pixels.
func TestFrameCaret_OffsetAtSoftHyphen(t *testing.T) {
	// Chrome's UA style for contenteditable changes where lines break, which
	// louis14 does not have: the page sets the two properties back.
	const style = `<!doctype html><style>@font-face{font-family:Ar;src:url(NotoKufiArabic-Regular.ttf)}body{margin:0;background:white}#t{font:20px/20px Ahem;color:transparent;outline:none;line-break:auto;overflow-wrap:normal;caret-color:lime;caret-animation:manual;hyphenate-character:"Z"}</style>`
	for _, tc := range []struct {
		name, css, attr, body string
		offsets               []int       // UTF-16
		lineOnly              bool        // only the caret's line is checked: want.Y
		want                  image.Point // the caret's top left corner
	}{
		{name: "at the break", css: "width:70px", body: "XX&shy;YYYY", offsets: []int{2, 3}, want: image.Pt(40, 0)},
		{name: "two at the break", css: "width:70px", body: "XX&shy;&shy;YYYY", offsets: []int{2, 3, 4}, want: image.Pt(40, 0)},
		{name: "leading", css: "width:280px", body: "&shy;XXYYYY", offsets: []int{0, 1}, want: image.Pt(0, 0)},
		{name: "after a transform that changes lengths", css: "width:110px;text-transform:uppercase", body: "ßß&shy;YYYY", offsets: []int{2, 3}, want: image.Pt(80, 0)},
		{name: "before a forced break", css: "width:280px;white-space:pre", body: "XX&shy;\nYY", offsets: []int{2, 3}, want: image.Pt(40, 0)},
		{name: "starting a line, after a preserved space", css: "width:70px;white-space:pre-wrap", body: "XX &shy;YY", offsets: []int{3, 4}, want: image.Pt(0, 20)},
		{name: "starting a line, after a zero width space", css: "width:70px", body: "XXX&#x200B;&shy;YY", offsets: []int{4, 5}, want: image.Pt(0, 20)},
		{name: "at the break, after a preserved space", css: "width:90px;white-space:pre-wrap", body: "XX &shy;YY", offsets: []int{3, 4}, want: image.Pt(60, 0)},
		{name: "at the break, an empty hyphen", css: "width:70px;hyphenate-character:''", body: "XXX&shy;YY", offsets: []int{3, 4}, want: image.Pt(60, 0)},
		{name: "before a forced break, after a preserved space", css: "width:100px;white-space:pre-wrap", body: "XX &shy;\nYY", offsets: []int{3, 4}, want: image.Pt(60, 0)},
		{name: "starting a line, before a preserved space", css: "width:80px;white-space:pre-wrap", body: "XXX &shy; YY", offsets: []int{4, 5}, want: image.Pt(0, 20)},
		{name: "starting a line, before a collapsible space", css: "width:80px", body: "XXXX&#x200B;&shy; YY", offsets: []int{5, 6}, want: image.Pt(0, 20)},
		{name: "starting a line, before a collapsible newline", css: "width:80px", body: "XXXX&#x200B;&shy;\nYY", offsets: []int{5, 6}, want: image.Pt(0, 20)},
		{name: "before a forced break, preserved spaces after it", css: "width:80px;white-space:pre", body: "XX&shy;\n  YY", offsets: []int{2, 3}, want: image.Pt(40, 0)},
		{name: "ending a line, before a space that hangs", css: "width:80px;white-space:pre-wrap", body: "XXXX&shy; YY", offsets: []int{4, 5}, want: image.Pt(80, 0)},
		{name: "vertical", css: "writing-mode:vertical-rl;height:70px;width:100px", body: "XX&shy;YYYY", offsets: []int{2, 3}, want: image.Pt(80, 40)},
		{name: "right to left text in a right to left block", css: "width:70px;unicode-bidi:bidi-override", attr: "dir=rtl", body: "XX&shy;YYYY", offsets: []int{2, 3}, want: image.Pt(30, 0)},
		{name: "before, left to right text in a right to left block", css: "width:70px", attr: "dir=rtl", body: "XX&shy;&shy;YYY", offsets: []int{2, 3}, want: image.Pt(50, 0)},
		{name: "after, left to right text in a right to left block", css: "width:70px", attr: "dir=rtl", body: "XX&shy;YYY", offsets: []int{3}, lineOnly: true, want: image.Pt(0, 20)},
		{name: "after, white space following in a right to left block", css: "width:70px", attr: "dir=rtl", body: "XX&shy; YY", offsets: []int{3}, lineOnly: true, want: image.Pt(0, 0)},
		{name: "mid-line, between justified pieces", css: "width:200px;text-align:justify", body: "aa &shy;bb cc ddddddd", offsets: []int{3, 4}, want: image.Pt(80, 0)},
		{name: "mid-line, where the text changes direction", css: "width:280px;font-family:Ahem,Ar", body: "abc&shy;ابت", offsets: []int{4}, want: image.Pt(88, 0)},
		{name: "leading, the hyphen alone on its line", css: "width:40px", body: "&shy;XXXX", offsets: []int{0, 1}, want: image.Pt(0, 0)},
		{name: "leading, an empty hyphen alone on its line", css: "width:40px;hyphenate-character:''", body: "&shy;XX-", offsets: []int{0, 1}, want: image.Pt(0, 0)},
		{name: "the hyphen alone on a line between text", css: "width:40px;white-space:pre-wrap", body: "XX- &shy;XXX", offsets: []int{4, 5}, want: image.Pt(0, 20)},
		{name: "starting a line, after a line broken at an earlier one", css: "width:40px;white-space:pre-wrap;hyphens:none", body: "XXX-&shy; &shy;XXXXX", offsets: []int{6, 7}, want: image.Pt(0, 20)},
		{name: "ending a line, before a space and another one", css: "width:60px", body: "XXXX&shy; &shy; X", offsets: []int{4, 5}, want: image.Pt(80, 0)},
		{name: "ending a text, before an element on the next line", css: "width:80px;white-space:pre-wrap", body: `XXX &shy;<b style="font-weight:400">YY</b>`, offsets: []int{4, 5}, want: image.Pt(0, 20)},
		{name: "vertical, the hyphen alone on its line", css: "writing-mode:vertical-rl;height:40px;width:100px", body: "&shy;XXXX", offsets: []int{0, 1}, want: image.Pt(80, 0)},
		{name: "vertical, the hyphen alone on a line between text", css: "writing-mode:vertical-rl;height:40px;width:100px;white-space:pre-wrap", body: "XX- &shy;XXX", offsets: []int{4, 5}, want: image.Pt(60, 0)},
		{name: "right to left, the hyphen alone on its line", css: "width:40px;unicode-bidi:bidi-override", attr: "dir=rtl", body: "&shy;XXXX", offsets: []int{0, 1}, want: image.Pt(39, 0)},
		{name: "right to left, the hyphen alone on a line between text", css: "width:40px;white-space:pre-wrap;unicode-bidi:bidi-override", attr: "dir=rtl", body: "XX- &shy;XXX", offsets: []int{4, 5}, want: image.Pt(39, 20)},
		{name: "before, left to right text in a right to left block, alone on its line", css: "width:40px", attr: "dir=rtl", body: "&shy;XXXX", offsets: []int{0}, want: image.Pt(20, 0)},
		{name: "leading collapsed white space", css: "width:280px", body: " &shy;XX", offsets: []int{0, 1, 2}, want: image.Pt(0, 0)},
		{name: "mid-line, left to right text then right to left", css: "width:280px;font-family:Ahem,Ar", body: "abc&shy;ابت", offsets: []int{3}, want: image.Pt(60, 0)},
		{name: "mid-line, right to left text then left to right", css: "width:280px;font-family:Ahem,Ar", body: "ابت&shy;abc", offsets: []int{3}, want: image.Pt(28, 0)},
	} {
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
