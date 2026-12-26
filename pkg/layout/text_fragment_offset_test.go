package layout

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/text"
)

// TestTextFragmentTextOffset pins the range of its text each text fragment
// holds, as Blink's FragmentItem::TextOffset does (core/layout/inline/
// fragment_item.h:450 @ feb46ee808abee961e9321277b70b55697d3f8ad): soft
// hyphens are in it though they show nothing, and a fragment of soft hyphens
// alone has no text. The fragments of a text cover it, without overlap; only
// spaces that collapsed are in none.
func TestTextFragmentTextOffset(t *testing.T) {
	type fragment struct {
		text       string
		start, end int // bytes of the text; a soft hyphen is two
	}
	for _, tc := range []struct {
		name, css, body string
		// laid is the first text with a soft hyphen as laid out, where
		// that is not the text itself: the offsets are into it.
		laid string
		want []fragment // of that text; nil checks the cover alone
	}{
		{name: "at a break", css: "width:70px", body: "XX&shy;YYYY",
			want: []fragment{{"XX", 0, 4}, {"YYYY", 4, 8}}},
		{name: "soft hyphens alone", css: "width:70px", body: "&shy;&shy;",
			want: []fragment{{"", 0, 4}}},
		{name: "alone on its line", css: "width:40px", body: "&shy;XXXX",
			want: []fragment{{"", 0, 2}, {"XXXX", 2, 6}}},
		{name: "ending a text, on the next line", css: "width:80px;white-space:pre-wrap", body: "XXX &shy;<b>YY</b>",
			// The preserved space at the break is a fragment of its own.
			want: []fragment{{"XXX", 0, 3}, {" ", 3, 4}, {"", 4, 6}}},
		{name: "a second text", css: "width:200px", body: "<b>QQ </b>XX&shy;YY",
			want: []fragment{{"XXYY", 0, 6}}},
		{name: "after a transform that changes lengths", css: "width:110px;text-transform:uppercase", body: "ßß&shy;YYYY",
			laid: "SSSS\u00adYYYY", want: []fragment{{"SSSS", 0, 6}, {"YYYY", 6, 10}}},
		{name: "justified", css: "width:200px;text-align:justify", body: "aa &shy;bb cc ddddddd"},
		{name: "where the direction changes", css: "width:280px", body: "abc&shy;אבג"},
		{name: "upright and sideways", css: "writing-mode:vertical-rl;height:200px", body: "ab&shy;漢字&shy;cd"},
		{name: "a ruby base", css: "width:200px", body: "<ruby>XX&shy;YY ZZ<rt>a</rt></ruby>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, ahemBlockPage("font:20px/20px Ahem;"+tc.css, tc.body))
			var nodes []*html.Node // the texts with fragments, in box order
			boxes := map[*html.Node][]*Box{}
			for _, b := range textFragments(root) {
				n := b.TextNode
				if boxes[n] == nil {
					nodes = append(nodes, n)
				}
				boxes[n] = append(boxes[n], b)
			}
			hyphenated := slices.IndexFunc(nodes, func(n *html.Node) bool { return strings.ContainsRune(n.Text, text.SoftHyphen) })
			if hyphenated < 0 {
				t.Fatal("no fragment of a text with a soft hyphen")
			}
			for i, node := range nodes {
				laid := node.Text
				if i == hyphenated {
					laid = cmp.Or(tc.laid, laid)
				}
				slices.SortFunc(boxes[node], func(a, b *Box) int { return a.TextOffset.Start - b.TextOffset.Start })
				var got []fragment
				end := 0
				checkNoGap := func(to int) {
					if gap := laid[end:to]; strings.Trim(gap, " ") != "" {
						t.Errorf("%q of %q is in no fragment", gap, laid)
					}
				}
				for _, b := range boxes[node] {
					r := b.TextOffset
					if r.Start < end || r.End < r.Start || r.End > len(laid) {
						t.Fatalf("fragment %q of %q has range %v after %d", b.Text, laid, r, end)
					}
					checkNoGap(r.Start)
					logical := logicalText(b)
					if shown := strings.ReplaceAll(laid[r.Start:r.End], string(text.SoftHyphen), ""); shown != logical {
						t.Errorf("fragment %q has range %v, which shows %q", logical, r, shown)
					}
					got = append(got, fragment{b.Text, r.Start, r.End})
					end = r.End
				}
				checkNoGap(len(laid))
				if i == hyphenated && tc.want != nil && !slices.Equal(got, tc.want) {
					t.Errorf("fragments %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// TestTruncatedTextFragmentTextOffset pins the ranges of the text fragments
// of a truncated line: the hidden one keeps its whole range, and the one put
// in its place has the part it shows, the start of the text if it runs in the
// line's direction and its end otherwise (LineTruncator::TruncateText,
// core/layout/inline/line_truncator.cc:612-631 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Its letter spacing left out is
// that of its own last character.
func TestTruncatedTextFragmentTextOffset(t *testing.T) {
	type fragment struct {
		text       string
		start, end int // bytes of the text as laid out
		hidden     bool
		leftOut    float64
	}
	const a = "abcdefghij"
	const shy = "a&shy;bcd&shy;efg&shy;hij"
	for _, tc := range []struct {
		name, css, body string
		want            []fragment
	}{
		{name: "the start", css: "width:110px", body: a,
			want: []fragment{{text: a, end: 10, hidden: true}, {text: "abcd", end: 4}}},
		{name: "against the line", css: "width:110px;direction:rtl", body: a,
			want: []fragment{{text: a, end: 10, hidden: true}, {text: "ghij", start: 6, end: 10}}},
		{name: "soft hyphens", css: "width:110px", body: shy,
			want: []fragment{{text: a, end: 16, hidden: true}, {text: "abcd", end: 8}}},
		{name: "soft hyphens against the line", css: "width:110px;direction:rtl", body: shy,
			want: []fragment{{text: a, end: 16, hidden: true}, {text: "ghij", start: 10, end: 16}}},
		{name: "a transform that changes lengths", css: "width:110px;text-transform:uppercase", body: "ßßcdefgh",
			want: []fragment{{text: "SSSSCDEFGH", end: 10, hidden: true}, {text: "SSSS", end: 4}}},
		{name: "cut in an upright fragment", css: "writing-mode:vertical-rl;height:90px", body: "ab§§cd",
			want: []fragment{{text: "ab", end: 2}, {text: "§§", start: 2, end: 6, hidden: true}, {text: "§", start: 2, end: 4}, {text: "cd", start: 6, end: 8, hidden: true}}},
		{name: "letter spacing", css: "width:110px;letter-spacing:5px", body: a,
			want: []fragment{{text: a, end: 10, hidden: true, leftOut: 5}, {text: "abc", end: 3, leftOut: 5}}},
		// A combining mark leaves the whole text no spacing to leave out.
		{name: "letter spacing the whole text has none of", css: "width:110px;letter-spacing:5px", body: "abcdefghie&#x301;",
			want: []fragment{{text: "abcdefghie\u0301", end: 12, hidden: true}, {text: "abc", end: 3, leftOut: 5}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, ahemBlockPage("font:20px/20px Ahem;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;"+tc.css, tc.body))
			var got []fragment
			for _, b := range textFragments(root) {
				logical := logicalText(b)
				if shownText(b.laidText) != logical || len(b.laidText) != b.TextOffset.End-b.TextOffset.Start {
					t.Errorf("fragment %q has range %v of %q", logical, b.TextOffset, b.laidText)
				}
				got = append(got, fragment{logical, b.TextOffset.Start, b.TextOffset.End, b.IsHiddenForPaint, b.LeftOutSpacing})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("fragments %+v, want %+v", got, tc.want)
			}
		})
	}
}

// textFragments returns the boxes of the text fragments under b, b's among
// them, in the order of the fragment items.
func textFragments(b *Box) []*Box {
	var boxes []*Box
	if b.TextNode != nil {
		boxes = append(boxes, b)
	}
	for _, c := range b.FragmentItems() {
		boxes = append(boxes, textFragments(c)...)
	}
	return boxes
}

// logicalText returns the text of a text box in logical order.
func logicalText(b *Box) string {
	if DirectionFromLevel(b.BidiLevel) == DirectionRTL {
		return ReverseAndMirrorRunes(b.Text)
	}
	return b.Text
}
