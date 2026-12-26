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
		want            []fragment // of the first text with a soft hyphen; nil checks the cover alone
	}{
		{name: "at a break", css: "width:70px", body: "XX&shy;YYYY",
			want: []fragment{{"XX", 0, 4}, {"YYYY", 4, 8}}},
		{name: "soft hyphens alone", css: "width:70px", body: "&shy;&shy;",
			want: []fragment{{"", 0, 4}}},
		{name: "alone on its line", css: "width:40px", body: "&shy;XXXX",
			want: []fragment{{"", 0, 2}, {"XXXX", 2, 6}}},
		{name: "ending a text, on the next line", css: "width:80px;white-space:pre-wrap", body: "XXX &shy;<b>YY</b>",
			want: []fragment{{"XXX ", 0, 4}, {"", 4, 6}}},
		{name: "a second text", css: "width:200px", body: "<b>QQ </b>XX&shy;YY",
			want: []fragment{{"XXYY", 0, 6}}},
		{name: "justified", css: "width:200px;text-align:justify", body: "aa &shy;bb cc ddddddd"},
		{name: "where the direction changes", css: "width:280px", body: "abc&shy;אבג"},
		{name: "upright and sideways", css: "writing-mode:vertical-rl;height:200px", body: "ab&shy;漢字&shy;cd"},
		{name: "a ruby base", css: "width:200px", body: "<ruby>XX&shy;YY ZZ<rt>a</rt></ruby>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, ahemBlockPage("font:20px/20px Ahem;"+tc.css, tc.body))
			var node *html.Node // the first text with a soft hyphen
			var boxes []*Box
			var walk func(b *Box)
			walk = func(b *Box) {
				if b.TextNode != nil && b.HyphenOf == nil && strings.ContainsRune(b.TextNode.Text, text.SoftHyphen) {
					if node = cmp.Or(node, b.TextNode); b.TextNode == node {
						boxes = append(boxes, b)
					}
				}
				for _, c := range b.FragmentItems() {
					walk(c)
				}
			}
			walk(root)
			if node == nil {
				t.Fatal("no text fragment")
			}
			slices.SortFunc(boxes, func(a, b *Box) int { return a.TextOffset.Start - b.TextOffset.Start })

			var got []fragment
			end := 0
			checkNoGap := func(to int) {
				if gap := node.Text[end:to]; strings.Trim(gap, " ") != "" {
					t.Errorf("%q is in no fragment", gap)
				}
			}
			for _, b := range boxes {
				r := b.TextOffset
				if r.Start < end || r.End < r.Start || r.End > len(node.Text) {
					t.Fatalf("fragment %q has range %v after %d of %d bytes", b.Text, r, end, len(node.Text))
				}
				checkNoGap(r.Start)
				logical := b.Text
				if DirectionFromLevel(b.BidiLevel) == DirectionRTL {
					logical = ReverseAndMirrorRunes(logical)
				}
				if shown := strings.ReplaceAll(node.Text[r.Start:r.End], string(text.SoftHyphen), ""); shown != logical {
					t.Errorf("fragment %q has range %v, which shows %q", logical, r, shown)
				}
				got = append(got, fragment{b.Text, r.Start, r.End})
				end = r.End
			}
			checkNoGap(len(node.Text))
			if tc.want != nil && !slices.Equal(got, tc.want) {
				t.Errorf("fragments %v, want %v", got, tc.want)
			}
		})
	}
}
