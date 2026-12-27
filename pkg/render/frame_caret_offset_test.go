package render_test

import (
	"fmt"
	"image"
	"regexp"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// The caret after the last character of a text fragment is at the fragment's
// end: past its letter spacing, and past what justification or a tab has
// widened the fragment by. Every want is where Chrome 159 paints it.
func TestFrameCaret_OffsetAtTextEnd(t *testing.T) {
	const justified = "width:200px;text-align-last:justify"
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
		{name: "the end of a justified line, with letter spacing", css: justified + ";text-align:justify;letter-spacing:5px", body: "aa bb", offsets: []int{5}, want: image.Pt(200, 0)},
		{name: "a justified space at the end", css: "width:200px;text-align:justify", body: `aa <b style="font-weight:400">bb</b> cc ddddddd`, offsets: []int{3}, want: image.Pt(80, 0)},
		// A widened space of right-to-left text starts at its right.
		{name: "right to left, before a justified space", css: justified + ";unicode-bidi:bidi-override", attr: ` dir="rtl"`, body: "aa bb", offsets: []int{2}, want: image.Pt(160, 0)},
		{name: "right to left, after a justified space", css: justified + ";unicode-bidi:bidi-override", attr: ` dir="rtl"`, body: "aa bb", offsets: []int{3}, want: image.Pt(40, 0)},
		{name: "right to left in a justified left-to-right line", css: justified, body: "<bdo dir=rtl>aa bb</bdo>", offsets: []int{2}, want: image.Pt(160, 0)},
		{name: "right to left in a justified vertical line", css: "height:110px;width:20px;writing-mode:vertical-rl;text-align-last:justify", body: "<bdo dir=rtl>aa bb</bdo>", offsets: []int{2}, want: image.Pt(0, 70)},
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
		{name: "letter spacing against the line, hidden", css: left + ";letter-spacing:5px", attr: rtl, body: eight, offsets: []int{1}, want: image.Pt(85, 0)},
		{name: "letter spacing against the line, kept", css: left + ";letter-spacing:5px", attr: rtl, body: eight, offsets: []int{7}, want: image.Pt(235, 0)},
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
		return paintedCaret(t, caretCase{css: "font:40px/60px S;caret-shape:block", body: `aa<bdo dir=` + dir + `>` + next + `</bdo>`}, 2)
	}
	want := caret("ltr", "iW")
	if want.Empty() || want == caret("ltr", "Wi") {
		t.Fatalf("test premise: the caret, at %v, is as wide as the next character", want)
	}
	if got := caret("rtl", "iW"); got != want {
		t.Errorf("caret at %v, want %v", got, want)
	}
}

// A block caret inside a grapheme covers the next grapheme: before the shadda it
// is on the teh. In right-to-left text its left edge, which is where Chrome 159
// paints it, depends on its width.
func TestFrameCaret_BlockInsideGrapheme(t *testing.T) {
	runCaretCases(t, []caretCase{
		{name: "a combining mark", css: "width:280px;font:40px/60px Ar;caret-shape:block", attr: ` dir="rtl"`, body: "\u0645\u062f\u0651\u062a", offsets: []int{2, 3}, want: image.Pt(203, 0)},
	})
}

// A block or underscore caret paints nothing when negative letter spacing gives
// the next character a negative width, here 20px - 25px, as in Chrome 159.
func TestFrameCaret_NextCharacterOfNegativeWidth(t *testing.T) {
	const (
		box    = "margin:40px 100px;width:80px;height:40px;"
		spaced = "letter-spacing:-25px;"
		block  = box + spaced + "caret-shape:block;"
	)
	runCaretCases(t, []caretCase{
		{name: "block", css: block, body: "abcd", offsets: []int{1}, none: true},
		{name: "underscore", css: box + spaced + "caret-shape:underscore", body: "abcd", offsets: []int{1}, none: true},
		{name: "in the next text", css: box + "caret-shape:block", body: `a<b style="font-weight:400;` + spaced + `">bcd</b>`, offsets: []int{1}, none: true},
		{name: "right to left", css: block, body: "<bdo dir=rtl>abcd</bdo>", offsets: []int{1}, none: true},
		{name: "vertical", css: block + "writing-mode:vertical-rl", body: "abcd", offsets: []int{1}, none: true},
		{name: "sideways-lr", css: block + "writing-mode:sideways-lr", body: "abcd", offsets: []int{1}, none: true},
		{name: "still a positive width", css: box + "letter-spacing:-15px;caret-shape:block", body: "abcd", offsets: []int{1}, want: image.Pt(105, 40)},
	})
}

// The caret inside a text is where the glyphs of the text as it is drawn put
// it: joined and kerned, at an even share of a glyph that several graphemes
// share, and at the end of the grapheme it is inside of
// (FragmentItem::CaretInlinePositionForOffset, core/layout/inline/
// fragment_item.cc:1099 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// ShapeResult::CaretPositionForOffset, platform/fonts/shaping/
// shape_result.cc:855 @ feb46ee808abee961e9321277b70b55697d3f8ad). Every want
// is where Chrome 159 paints it, along the line.
//
// At the ends of a text against the direction of its line Chrome puts the caret
// at the other end (AdjustInlineCaretPositionForBidiText, core/layout/inline/
// inline_caret_position.cc:247 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// which layout.ComputeInlineCaretPosition does not do: againstLine leaves the
// two ends unchecked.
func TestFrameCaret_OffsetInShapedText(t *testing.T) {
	const (
		kufi  = "font:40px/60px Ar;"
		noto  = "font:40px/60px S;"
		liber = "font:54px/60px L;"
		htb   = "width:280px;"
		vrl   = "width:60px;height:110px;writing-mode:vertical-rl;"
		slr   = "width:60px;height:110px;writing-mode:sideways-lr;"
		rtl   = ` dir="rtl"`
		salam = "\u0633\u0644\u0627\u0645"
	)
	for _, tc := range []struct {
		name, css, attr, body string
		want                  []int // for each UTF-16 offset
		againstLine           bool
	}{
		{"joined, right to left", kufi + htb, rtl, salam, []int{279, 245, 231, 217, 191}, false},
		{"joined, left-to-right block", kufi + htb, "", salam, []int{0, 54, 40, 26, 89}, true},
		{"a ligature of two letters", kufi + htb, rtl, "\u0628\u0644\u0627", []int{279, 268, 254, 240}, false},
		{"a combining mark", kufi + htb, rtl, "\u0645\u062f\u0651\u062a", []int{279, 257, 234, 234, 203}, false},
		{"a ligature", noto + htb, "", "office", []int{0, 23, 36, 49, 63, 83, 104}, false},
		{"no ligature with letter spacing", noto + htb + "letter-spacing:5px", "", "office", []int{0, 28, 48, 68, 86, 111, 137}, false},
		{"a ligature the author asks for, with letter spacing", noto + htb + "letter-spacing:5px;font-feature-settings:'liga' 1", "", "office", []int{0, 28, 43, 58, 73, 98, 124}, false},
		{"joined, justified", kufi + htb + "text-align-last:justify;", rtl, salam + " \u0628\u064a\u062a", []int{279, 245, 231, 217, 191, 61, 49, 33, 0}, false},
		{"letter spacing after a combining mark", "letter-spacing:5px;" + htb, "", "a\u0301bc", []int{0, 25, 25, 50, 75}, false},
		{"kerned", liber + htb, "", "AVAVA", []int{0, 32, 64, 96, 128, 167}, false},
		{"vertical, a ligature", noto + vrl, "", "office", []int{0, 23, 36, 49, 63, 83, 104}, false},
		{"vertical, joined", kufi + vrl, rtl, salam, []int{109, 75, 61, 47, 21}, false},
		{"sideways-lr, joined", kufi + slr, "", salam, []int{109, 56, 70, 84, 21}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for offset, want := range tc.want {
				if tc.againstLine && (offset == 0 || offset == len(tc.want)-1) {
					continue
				}
				caret := paintedCaret(t, caretCase{css: tc.css, attr: tc.attr, body: tc.body}, offset)
				got := caret.Min.X
				if strings.Contains(tc.css, "writing-mode") {
					got = caret.Min.Y
				}
				if caret.Empty() {
					t.Fatalf("offset %d: no caret", offset)
				}
				wantWithinOne(t, got, float64(want), fmt.Sprintf("offset %d: caret", offset))
			}
		})
	}
}

// With unicode-bidi: plaintext a line has the direction of its text, here left
// to right in a right-to-left block. The caret at the end of text that runs
// with the line stays there, and after a soft wrap it is on the next line.
// Every want is where Chrome 159 paints it.
func TestFrameCaret_PlaintextLine(t *testing.T) {
	const (
		plaintext = "unicode-bidi:plaintext;"
		narrow    = plaintext + "width:75px;word-break:break-all"
		rtl       = ` dir="rtl"`
		mixed     = "XX\u05d0\u05d1XX"
		seven     = "XXXXXXX"
	)
	runCaretCases(t, []caretCase{
		{name: "before text against the line", css: plaintext + "width:280px", attr: rtl, body: mixed, offsets: []int{2}, want: image.Pt(40, 0)},
		{name: "before text against the line, left-to-right block", css: plaintext + "width:280px", body: mixed, offsets: []int{2}, want: image.Pt(40, 0)},
		{name: "before a soft wrap", css: narrow, attr: rtl, body: seven, offsets: []int{2}, want: image.Pt(40, 0)},
		{name: "after a soft wrap", css: narrow, attr: rtl, body: seven, offsets: []int{3}, want: image.Pt(0, 20)},
		{name: "after the second soft wrap", css: narrow, attr: rtl, body: seven, offsets: []int{6}, want: image.Pt(0, 40)},
		{name: "after a soft wrap behind text against the line", css: narrow, body: mixed, offsets: []int{4}, want: image.Pt(0, 20)},
	})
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
	for _, tc := range cases {
		for _, off := range tc.offsets {
			t.Run(fmt.Sprintf("%s/%d", tc.name, off), func(t *testing.T) {
				caret := paintedCaret(t, tc, off)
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

// paintedCaret is where the caret at offset off of tc's text is painted. The
// page has the fonts Ar, S and L if tc's css names them.
func paintedCaret(t *testing.T, tc caretCase, off int) image.Rectangle {
	t.Helper()
	// Chrome's UA style for contenteditable changes where lines break, which
	// louis14 does not have: the page sets the two properties back.
	const style = `body{margin:0;background:white}#t{font:20px/20px Ahem;color:transparent;outline:none;line-break:auto;overflow-wrap:normal;caret-color:lime;caret-animation:manual;hyphenate-character:"Z"}`
	var faces string
	for family, file := range map[string]string{"Ar": "NotoKufiArabic", "S": "NotoSerif", "L": "LiberationSerif"} {
		if regexp.MustCompile(`\b` + family + `\b`).MatchString(tc.css) {
			faces += "@font-face{font-family:" + family + ";src:url(" + file + "-Regular.ttf)}"
		}
	}
	img := render.RenderWithCaret(t, `<!doctype html><style>`+faces+style+`</style><div id=t contenteditable `+tc.attr+` style="`+tc.css+`">`+tc.body+`</div>`, true,
		func(target *html.Node) (*html.Node, int) { return render.CaretTextNode(target, tc.last), off })
	return pixelBounds(img, isGreen)
}
