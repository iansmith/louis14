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
		{name: "letter spacing, a soft hyphen before an element", css: "width:280px;letter-spacing:5px", body: `YY&shy;<b style="font-weight:400">XX</b>`, offsets: []int{2, 3}, want: image.Pt(50, 0)},
		{name: "negative letter spacing, a soft hyphen before an element", css: "width:280px;letter-spacing:-5px", body: `YY&shy;<b style="font-weight:400">XX</b>`, offsets: []int{2, 3}, want: image.Pt(30, 0)},
		{name: "a tab at the end", css: "width:280px;white-space:pre-wrap", body: "abc\t", offsets: []int{4}, want: image.Pt(160, 0)},
		{name: "negative letter spacing, a tab before the text", css: "width:280px;white-space:pre;letter-spacing:-5px", body: "\tX", offsets: []int{1}, want: image.Pt(120, 0)},
		{name: "negative letter spacing, after a tab", css: "width:280px;white-space:pre;letter-spacing:-5px", body: "\tX", offsets: []int{2}, want: image.Pt(135, 0)},
		// The DOM's text has this white space collapsed, and layout keeps it.
		{name: "the end, after two spaces", css: "width:280px;white-space:pre-wrap", body: "a  b", offsets: []int{4}, want: image.Pt(80, 0)},
		{name: "the end, after a tab and a newline", css: "width:280px;white-space:pre-wrap", body: "\t\nX", offsets: []int{3}, want: image.Pt(20, 20)},
		{name: "the end, before a newline after a space", css: "width:280px;white-space:pre;letter-spacing:-5px", body: "XXX \n", offsets: []int{4}, want: image.Pt(60, 0)},
		// Justification fills the line with widths that leave the spacing out.
		{name: "the end of a justified line, with letter spacing", css: "width:200px;text-align-last:justify;text-align:justify;letter-spacing:5px", body: "aa bb", offsets: []int{5}, want: image.Pt(200, 0)},
		{name: "a justified space at the end", css: "width:200px;text-align:justify", body: `aa <b style="font-weight:400">bb</b> cc ddddddd`, offsets: []int{3}, want: image.Pt(80, 0)},
	})
}

// The caret in text an ellipsis hides is where it would be if the text were
// not truncated (Blink searches the hidden item too, which comes first:
// ComputeInlineCaretPosition, core/layout/inline/
// inline_caret_position.cc:384-420 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// so it shows only where the box's overflow clip leaves room. Every want is
// what Chrome 159 paints; padding on the ellipsis's side makes that room.
func TestFrameCaret_OffsetInTruncatedText(t *testing.T) {
	const ell = "white-space:nowrap;overflow:hidden;text-overflow:ellipsis;"
	const (
		clip100 = ell + "width:100px"
		clip110 = ell + "width:110px"
		right   = ell + "width:110px;padding-right:150px"
		left    = ell + "width:110px;padding-left:150px"
		rtl     = ` dir="rtl"`
		a       = "abcdefghij"
		shy     = "a&shy;bcd&shy;efg&shy;hij"
		bdo     = `<bdo dir=rtl>abcdefghij</bdo>`
		mixed   = "ab\u00a7\u00a7cd"
		two     = "abcdefg\nhijklmn"
		lines   = "white-space:pre;overflow:hidden;text-overflow:ellipsis;width:90px;padding-right:100px"
		second  = `abcdefgh<b style="font-weight:400">ij</b>`
		vrl     = ell + "writing-mode:vertical-rl;width:20px;"
		vrl70   = vrl + "height:70px;padding-bottom:50px"
		eight   = "abcdefgh"
	)
	runCaretCases(t, []caretCase{
		{name: "clipped", css: clip100, body: a, offsets: []int{5, 6, 7, 8, 9, 10}, none: true},
		{name: "the end of what is kept", css: clip100, body: a, offsets: []int{4}, want: image.Pt(80, 0)},
		{name: "hidden but not clipped", css: clip110, body: a, offsets: []int{5}, want: image.Pt(100, 0)},
		{name: "clipped past the ellipsis", css: clip110, body: a, offsets: []int{6, 10}, none: true},
		{name: "hidden", css: right, body: a, offsets: []int{5}, want: image.Pt(100, 0)},
		{name: "hidden", css: right, body: a, offsets: []int{7}, want: image.Pt(140, 0)},
		{name: "the end", css: right, body: a, offsets: []int{10}, want: image.Pt(200, 0)},
		// A right-to-left line keeps the logical end of left-to-right text.
		{name: "against the line, hidden", css: left, attr: rtl, body: a, offsets: []int{1}, want: image.Pt(80, 0)},
		{name: "against the line, kept", css: left, attr: rtl, body: a, offsets: []int{6}, want: image.Pt(180, 0)},
		{name: "against the line, kept", css: left, attr: rtl, body: a, offsets: []int{9}, want: image.Pt(240, 0)},
		{name: "right to left, hidden", css: left + ";unicode-bidi:bidi-override", attr: rtl, body: a, offsets: []int{5}, want: image.Pt(160, 0)},
		{name: "right to left, the end", css: left + ";unicode-bidi:bidi-override", attr: rtl, body: a, offsets: []int{10}, want: image.Pt(60, 0)},
		{name: "right to left in a left-to-right line", css: right, body: bdo, offsets: []int{1}, want: image.Pt(180, 0)},
		{name: "right to left in a left-to-right line", css: right, body: bdo, offsets: []int{6}, want: image.Pt(80, 0)},
		{name: "right to left in a left-to-right line", css: right, body: bdo, offsets: []int{9}, want: image.Pt(20, 0)},
		{name: "soft hyphens, kept", css: right, body: shy, offsets: []int{5, 6}, want: image.Pt(80, 0)},
		{name: "soft hyphens, hidden", css: right, body: shy, offsets: []int{7}, want: image.Pt(100, 0)},
		{name: "soft hyphens, hidden", css: right, body: shy, offsets: []int{9, 10}, want: image.Pt(140, 0)},
		{name: "soft hyphens, the end", css: right, body: shy, offsets: []int{13}, want: image.Pt(200, 0)},
		{name: "soft hyphens against the line, hidden", css: left, attr: rtl, body: shy, offsets: []int{1, 2}, want: image.Pt(80, 0)},
		{name: "soft hyphens against the line, kept", css: left, attr: rtl, body: shy, offsets: []int{7}, want: image.Pt(160, 0)},
		{name: "soft hyphens against the line, kept", css: left, attr: rtl, body: shy, offsets: []int{12}, want: image.Pt(240, 0)},
		{name: "a transform that changes lengths", css: right + ";text-transform:uppercase", body: "ßßcdefgh", offsets: []int{3}, want: image.Pt(100, 0)},
		{name: "a transform that changes lengths", css: right + ";text-transform:uppercase", body: "ßßcdefgh", offsets: []int{8}, want: image.Pt(200, 0)},
		{name: "vertical, hidden", css: vrl70, body: a, offsets: []int{3}, want: image.Pt(0, 60)},
		{name: "vertical, hidden", css: vrl70, body: a, offsets: []int{5}, want: image.Pt(0, 100)},
		{name: "vertical, clipped", css: vrl70, body: a, offsets: []int{6}, none: true},
		// The text is three fragments, upright ones between sideways ones.
		{name: "cut in an upright fragment", css: vrl + "height:90px;padding-bottom:30px", body: mixed, offsets: []int{4}, want: image.Pt(0, 80)},
		{name: "a hidden fragment", css: vrl70, body: mixed, offsets: []int{3}, want: image.Pt(0, 60)},
		{name: "a hidden fragment", css: vrl70, body: mixed, offsets: []int{5}, want: image.Pt(0, 100)},
		{name: "two lines, the first", css: lines, body: two, offsets: []int{3}, want: image.Pt(60, 0)},
		{name: "two lines, the first", css: lines, body: two, offsets: []int{7}, want: image.Pt(140, 0)},
		{name: "two lines, the second", css: lines, body: two, offsets: []int{12}, want: image.Pt(80, 20)},
		{name: "letter spacing, at the cut", css: right + ";letter-spacing:5px", body: eight, offsets: []int{4}, want: image.Pt(100, 0)},
		{name: "letter spacing, the end", css: right + ";letter-spacing:5px", body: eight, offsets: []int{8}, want: image.Pt(200, 0)},
		{name: "letter spacing, clipped", css: clip110 + ";letter-spacing:5px", body: eight, offsets: []int{5}, none: true},
		{name: "negative letter spacing, hidden", css: ell + "width:90px;padding-right:120px;letter-spacing:-5px", body: eight, offsets: []int{5}, want: image.Pt(75, 0)},
		{name: "before a hidden element", css: right, body: second, offsets: []int{5}, want: image.Pt(100, 0)},
		{name: "in a hidden element", css: right, body: second, last: true, offsets: []int{1}, want: image.Pt(180, 0)},
	})
}

// A block caret at the end of a text is as wide as the first character of the
// next one, in the order of its text and not of the line: the i, at the right
// of what is drawn as "Wi" (ComputeNextCharacterLogicalRect, core/layout/
// inline/caret_rect.cc:129 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFrameCaret_BlockBeforeRightToLeftText(t *testing.T) {
	caret := func(dir, next string) image.Rectangle {
		img := render.RenderWithCaret(t, `<!doctype html><style>@font-face{font-family:f;src:url(NotoSerif-Regular.ttf)}body{margin:0}#t{font:40px/60px f;color:transparent;outline:none;caret-color:lime;caret-animation:manual;caret-shape:block}</style><div id=t contenteditable>aa<bdo dir=`+dir+`>`+next+`</bdo></div>`, true,
			func(target *html.Node) (*html.Node, int) { return render.CaretTextNode(target, false), 2 })
		return pixelBounds(img, isGreen)
	}
	want := caret("ltr", "iW")
	if want.Empty() || want == caret("ltr", "Wi") {
		t.Fatalf("test premise: the caret, at %v, is as wide as the next character", want)
	}
	if got := caret("rtl", "iW"); got != want {
		t.Errorf("caret at %v, want %v", got, want)
	}
}

// caretCase is a page and where its caret is painted.
type caretCase struct {
	name, css, attr, body string
	offsets               []int       // UTF-16
	lineOnly              bool        // only the caret's line is checked: want.Y
	none                  bool        // no caret shows
	last                  bool        // the offsets are into the last text
	want                  image.Point // the caret's top left corner
}

// runCaretCases checks the caret at each offset of each case's text,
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
					func(target *html.Node) (*html.Node, int) { return render.CaretTextNode(target, tc.last), off })
				caret := pixelBounds(img, isGreen)
				if tc.none {
					if !caret.Empty() {
						t.Errorf("caret at %v, want none", caret)
					}
					return
				}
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
