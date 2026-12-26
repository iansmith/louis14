package layout

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// paintedTextBoxes returns the text boxes under b that paint, in physical x
// order. A box hidden for paint (a child the line truncator hid) is skipped
// with its subtree.
func paintedTextBoxes(b *Box) []*Box {
	var boxes []*Box
	var walk func(*Box)
	walk = func(b *Box) {
		if b.IsHiddenForPaint {
			return
		}
		if b.Text != "" {
			boxes = append(boxes, b)
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(b)
	sort.SliceStable(boxes, func(i, j int) bool { return boxes[i].X < boxes[j].X })
	return boxes
}

// paintedTextRuns formats paintedTextBoxes(b) as `"text"@x+width`, marking
// the ellipsis.
func paintedTextRuns(b *Box) string {
	var out []string
	for _, box := range paintedTextBoxes(b) {
		f := fmt.Sprintf("%q@%g+%g", box.Text, box.X, box.Width)
		if box.IsEllipsis {
			f += " ellipsis"
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

// TestLineTruncator_TruncateLine checks that a line overflowing a scroll
// container with text-overflow other than clip is truncated in layout, as
// Blink's LineTruncator::TruncateLine does (inline/line_truncator.cc:173-240
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the children past the
// ellipsis are hidden for paint, the child the ellipsis follows is truncated
// to fit, and the ellipsis is placed next to it in the line's style.
//
// Ahem maps U+2026 to a 1em square, so the "…" is 100px wide here.
func TestLineTruncator_TruncateLine(t *testing.T) {
	const block = "font:100px/1 Ahem;width:400px;white-space:pre;overflow:hidden;text-overflow:ellipsis"
	cases := []struct {
		name       string
		tag        string // the block's element; div when empty
		style      string
		body       string
		want       string
		wantHidden []string // ids of boxes the truncator must hide
	}{
		{
			name: "ltr: the ellipsis follows the truncated text",
			body: "ppppp",
			want: `"ppp"@0+300 "…"@300+100 ellipsis`,
		},
		{
			name:  "rtl: the ellipsis precedes the truncated text on the left",
			style: "direction:rtl",
			body:  "ppppp",
			want:  `"…"@0+100 ellipsis "ppp"@100+300`,
		},
		{
			name:  "a <string> value replaces the ellipsis",
			style: `text-overflow:"XX"`,
			body:  "ppppp",
			want:  `"pp"@0+200 "XX"@200+200 ellipsis`,
		},
		{
			name:  "a centered line is truncated from the start edge (LOU-834)",
			style: "text-align:center",
			body:  "ppppp",
			want:  `"ppp"@0+300 "…"@300+100 ellipsis`,
		},
		{
			name:  "a <button>, centered by the UA, is truncated from its start edge (#421 review)",
			tag:   "button",
			style: "border:0;padding:0",
			body:  "ppppp",
			want:  `"ppp"@0+300 "…"@300+100 ellipsis`,
		},
		{
			name: "a line that fits is not truncated",
			body: "pppp",
			want: `"pppp"@0+400`,
		},
		{
			name:  "no truncation when the block is not a scroll container",
			style: "overflow:visible",
			body:  "ppppp",
			want:  `"ppppp"@0+500`,
		},
		{
			name:  "text-overflow:clip does not truncate",
			style: "text-overflow:clip",
			body:  "ppppp",
			want:  `"ppppp"@0+500`,
		},
		{
			name:       "an atomic inline that cannot fit beside the ellipsis is hidden",
			body:       `pp<span id=ib style="display:inline-block;width:150px;height:10px"></span>pp`,
			want:       `"pp"@0+200 "…"@200+100 ellipsis`,
			wantHidden: []string{"ib"},
		},
		{
			name: "a ruby base is a child the ellipsis can follow",
			body: `pp<ruby>X<rt>Y</rt></ruby>pp`,
			want: `"pp"@0+200 "X"@200+100 "Y"@225+50 "…"@300+100 ellipsis`,
		},
		{
			name: "the ellipsis is placed after the last child that fits",
			body: `pp<span style="color:red">pp</span>pp`,
			want: `"pp"@0+200 "p"@200+100 "…"@300+100 ellipsis`,
		},
		{
			// LineInfo::HasOverflow leaves out the preserved trailing spaces
			// (inline/line_info.h:182-183 @ a9f50e52, :176-177 @ feb46ee8).
			// They are a result, and so a painted run, of their own
			// (LineBreaker::HandleTrailingSpaces, inline/line_breaker.cc:
			// 2494 @ a9f50e52, :2529 @ feb46ee8).
			name:  "spaces that hang do not overflow the line",
			style: "white-space:pre-wrap",
			body:  "pppp  ",
			want:  `"pppp"@0+400 "  "@400+200`,
		},
		{
			name:  "U+3000 that hangs does not overflow the line",
			style: "white-space:normal",
			body:  "pppp\u3000",
			want:  `"pppp"@0+400 "\u3000"@400+100`,
		},
		{
			name: "U+3000 does not hang in white-space:pre",
			body: "pppp\u3000",
			want: `"ppp"@0+300 "…"@300+100 ellipsis`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tag := tc.tag
			if tag == "" {
				tag = "div"
			}
			src := fmt.Sprintf(`<!doctype html><style>body{margin:0}#t{%s;%s}</style><%s id=t>%s</%s>`,
				block, tc.style, tag, tc.body, tag)
			root := layoutRootTestHTML(t, src)
			div := findBoxByID(root, "t")
			if div == nil {
				t.Fatal("no box for #t")
			}
			if got := paintedTextRuns(div); got != tc.want {
				t.Errorf("painted text runs:\n got %s\nwant %s", got, tc.want)
			}
			for _, id := range tc.wantHidden {
				if b := findBoxByID(root, id); b == nil || !b.IsHiddenForPaint {
					t.Errorf("#%s past the ellipsis is not hidden for paint", id)
				}
			}
		})
	}
}

// TestLineTruncator_InsideShapedText checks which characters stay before the
// ellipsis where it cuts a ligature, kerned letters, or text shaped together
// over a tag. The texts are Chrome 159's, read from a screenshot.
func TestLineTruncator_InsideShapedText(t *testing.T) {
	widths := []int{150, 190, 200, 215, 230, 250, 270, 290}
	for _, tc := range []struct {
		body string
		want []string // at each of widths
	}{
		{"office", []string{"o…", "of…", "of…", "off…", "off…", "office", "office", "office"}},
		{"ofi<span>fi</span>x", []string{"o…", "of…", "of…", "ofi…", "ofifix", "ofifix", "ofifix", "ofifix"}},
		{"AVAVAV", []string{"A…", "A…", "A…", "A…", "AV…", "AV…", "AV…", "AVA…"}},
		{"AV<span>AVAV</span>", []string{"A…", "A…", "A…", "A…", "AV…", "AV…", "AV…", "AVA…"}},
	} {
		for i, width := range widths {
			src := fmt.Sprintf(`<!doctype html><style>body{margin:0}#t{font:100px/1 "Liberation Serif";width:%dpx;`+
				`white-space:nowrap;overflow:hidden;text-overflow:ellipsis}</style><div id=t>%s</div>`, width, tc.body)
			var got strings.Builder
			for _, box := range paintedTextBoxes(findBoxByID(layoutRootTestHTML(t, src), "t")) {
				got.WriteString(box.Text)
			}
			if got.String() != tc.want[i] {
				t.Errorf("%s in %dpx: %q, want %q", tc.body, width, got.String(), tc.want[i])
			}
		}
	}
}

// TestLineTruncator_EllipsisBidiRuns checks that the ellipsis text is split
// into visual bidi runs, each a box of its own with its run's level, ordered
// by the line's base direction, as LineTruncator::SetupEllipsis and
// PlaceEllipsisNextTo do (inline/line_truncator.cc:109-189 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLineTruncator_EllipsisBidiRuns(t *testing.T) {
	type run struct {
		text  string // logical order
		level int
	}
	const width = 400.0
	cases := []struct {
		name      string
		direction string
		value     string // the text-overflow <string>, as CSS
		style     string // more declarations of the block
		want      []run  // the ellipsis boxes, left to right
	}{
		{name: "ltr: Hebrew and a number", direction: "ltr", value: "שלום 1234",
			want: []run{{"1234", 2}, {"שלום ", 1}}},
		{name: "ltr: Latin and Hebrew", direction: "ltr", value: "A ום",
			want: []run{{"A ", 0}, {"ום", 1}}},
		// ICU counts the paragraph level among the directions of the text,
		// so Hebrew alone in an ltr line is mixed.
		{name: "ltr: Hebrew alone", direction: "ltr", value: "שלום",
			want: []run{{"שלום", 1}}},
		{name: "rtl: the runs are ordered by the line's direction", direction: "rtl", value: "A ום",
			want: []run{{" ום", 1}, {"A", 2}}},
		{name: "rtl: Hebrew alone", direction: "rtl", value: "שלום",
			want: []run{{"שלום", 1}}},
		// No character that may be right-to-left (MaybeBidiRtl): one run of
		// level 0, whatever the line's direction.
		{name: "rtl: Latin-1 text is not split", direction: "rtl", value: "abc",
			want: []run{{"abc", 0}}},
		{name: "rtl: fullwidth text is not split", direction: "rtl", value: "ＡＢ",
			want: []run{{"ＡＢ", 0}}},
		// MaybeBidiRtl is a range test over UTF-16 units, wider than the
		// right-to-left scripts.
		{name: "rtl: Devanagari may be bidi", direction: "rtl", value: "कख",
			want: []run{{"कख", 2}}},
		{name: "rtl: a surrogate pair may be bidi", direction: "rtl", value: "𝐀",
			want: []run{{"𝐀", 2}}},
		// ICU calls Arabic numbers alone left-to-right, but not beside a
		// neutral (directionFromFlags).
		{name: "ltr: Arabic numbers alone are unidirectional", direction: "ltr", value: "١٢",
			want: []run{{"١٢", 0}}},
		{name: "ltr: Arabic numbers around a space are mixed", direction: "ltr", value: "١ ٢",
			want: []run{{"٢", 2}, {" ", 1}, {"١", 2}}},
		// SuppressLineBreaks: a sequence of forced breaks is one space.
		{name: "ltr: line breaks become a space", direction: "ltr", value: `a\A\A b`,
			want: []run{{"a b", 0}}},
		// SetupEllipsis shapes the ellipsis with no ShapeResultSpacing.
		{name: "ltr: the ellipsis has no letter or word spacing", direction: "ltr", value: "A ום",
			style: "letter-spacing:10px;word-spacing:10px",
			want:  []run{{"A ", 0}, {"ום", 1}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := fmt.Sprintf(`<!doctype html><style>body{margin:0}#t{font:20px/1 monospace;width:%gpx;white-space:pre;overflow:hidden;direction:%s;text-overflow:"%s";%s}</style><div id=t>%s</div>`,
				width, tc.direction, tc.value, tc.style, strings.Repeat("p", 60))
			div := findBoxByID(layoutRootTestHTML(t, src), "t")
			if div == nil {
				t.Fatal("no box for #t")
			}
			var got []run
			var ellipsis, kept []*Box
			for _, b := range paintedTextBoxes(div) {
				if !b.IsEllipsis {
					kept = append(kept, b)
					continue
				}
				logical := logicalText(b)
				// Paint spaces a box's text as its style says.
				if ls, ws := b.Style.GetLetterSpacing(), b.Style.GetWordSpacing(); ls != 0 || ws != 0 {
					t.Errorf("ellipsis box %q is painted with letter-spacing %g and word-spacing %g", b.Text, ls, ws)
				}
				ellipsis = append(ellipsis, b)
				got = append(got, run{logical, b.BidiLevel})
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("ellipsis runs, left to right:\n got %#v\nwant %#v", got, tc.want)
			}
			if len(kept) != 1 {
				t.Fatalf("kept text boxes: got %s", paintedTextRuns(div))
			}
			// The boxes touch, the kept text on the line's start side.
			right := func(b *Box) float64 { return b.X + b.Width }
			touch := func(a, b float64) bool { return math.Abs(a-b) <= offsetToFitEpsilon }
			sum := 0.0
			for i, b := range ellipsis {
				sum += b.Width
				if i > 0 && !touch(b.X, right(ellipsis[i-1])) {
					t.Errorf("ellipsis boxes do not touch: %s", paintedTextRuns(div))
				}
			}
			text := kept[0]
			free, joined := width-right(text), touch(ellipsis[0].X, right(text))
			if tc.direction == "rtl" {
				free, joined = text.X, touch(right(ellipsis[len(ellipsis)-1]), text.X)
			}
			if !joined {
				t.Errorf("the ellipsis does not touch the kept text: %s", paintedTextRuns(div))
			}
			// The text is cut to leave the runs' total width free.
			charWidth := text.Width / float64(len(text.Text))
			if sum > free+offsetToFitEpsilon || free >= sum+charWidth {
				t.Errorf("ellipsis width %g does not fill the free space %g: %s", sum, free, paintedTextRuns(div))
			}
		})
	}
}

// TestLineTruncator_Tabs checks where the ellipsis goes in a line with tabs: a
// tab is a child of its own, which stays whole unless it is one of a run. The
// tabs that stay keep their stops, whatever the text-align, text-indent and
// direction. The positions are Chrome 159's.
func TestLineTruncator_Tabs(t *testing.T) {
	const block = "white-space:pre;overflow:hidden;text-overflow:ellipsis;"
	for _, c := range []struct{ style, content, want string }{
		{"width:60px", "XX\tXXXX", `"XX"@0+20 "…"@20+10 ellipsis`},
		{"width:100px", "XX\tXXXX", `"XX"@0+20 "\t"@20+60 "X"@80+10 "…"@90+10 ellipsis`},
		{"width:120px", "X\t\tXXXX", `"X"@0+10 "\t"@10+70 "…"@80+10 ellipsis`},
		{"width:120px;tab-size:30px", "X\t\t\t\tXXXX", `"X"@0+10 "\t\t\t"@10+80 "…"@90+10 ellipsis`},
		{"width:120px", "\t\tXXXX", `"\t"@0+80 "…"@80+10 ellipsis`},

		{"width:100px;text-align:center", "XX\tXXXX", `"XX"@0+20 "\t"@20+60 "X"@80+10 "…"@90+10 ellipsis`},
		{"width:85px;text-align:center", "XX\tXXXX", `"XX"@0+20 "…"@20+10 ellipsis`},
		{"width:110px;text-indent:15px", "XX\t\tXXXX", `"XX"@15+20 "\t"@35+45 "…"@80+10 ellipsis`},
		{"width:100px;direction:rtl", "XX\tXXXX", `"…"@0+10 ellipsis "X"@10+10 "\t"@20+60 "XX"@80+20`},
		{"width:60px;direction:rtl", "XX\tXXXX", `"…"@30+10 ellipsis "XX"@40+20`},
		// Of tabs the leftmost is the one that goes to the next stop, the
		// others are as wide as the stops are apart (ShapeResult::
		// CreateForTabulationCharacters).
		{"width:120px;direction:rtl", "X\t\tXXXX", `"…"@20+10 ellipsis "\t"@30+80 "X"@110+10`},
		{"width:120px;direction:rtl;text-indent:15px", "X\t\tXXXX", `"…"@5+10 ellipsis "\t"@15+80 "X"@95+10`},
		{"width:120px", `X<bdo dir="rtl">` + "\t\t</bdo>XXXX", `"X"@0+10 "\t"@10+70 "…"@80+10 ellipsis`},

		// The first of them is wider than that where the next stop is less than
		// half a space away.
		{"width:100px;tab-size:33px", "XXX\t\tXXXX", `"XXX"@0+30 "\t"@30+36 "…"@66+10 ellipsis`},
		{"width:100px;tab-size:33px;direction:rtl", "XXX\t\tXXXX", `"…"@27+10 ellipsis "\t"@37+33 "XXX"@70+30`},

		// The stops are counted in spaces of the block (InlineNode::FontForTab).
		{"width:200px", `<b style="letter-spacing:4px">X` + "\t\tX\tX</b>XXXX", `"X"@0+14 "\t\t"@14+146 "X"@160+14 "…"@174+10 ellipsis`},
		{"width:120px", `X<b style="letter-spacing:4px">` + "\t\t</b>XXXX", `"X"@0+10 "\t"@10+70 "…"@80+10 ellipsis`},
		{"width:120px;direction:rtl", `X<b style="letter-spacing:4px">` + "\t\t</b>XXXX", `"…"@20+10 ellipsis "\t"@30+80 "X"@110+10`},
		{"width:120px;letter-spacing:2px", `X<b style="letter-spacing:0">` + "\t\t</b>XXXX", `"X"@0+12 "\t"@12+84 "…"@96+10 ellipsis`},

		// A tab that starts the line stays, and the ellipsis after it is
		// clipped.
		{"width:60px", "\tXXXX", `"\t"@0+80 "…"@80+10 ellipsis`},
		{"width:60px", "<b>\t</b>XXXX", `"\t"@0+80 "…"@80+10 ellipsis`},
		{"width:60px", "<b>\tX</b>XXXX", `"\t"@0+80 "…"@80+10 ellipsis`},
	} {
		if got := describeLayout(t, ahemBlockPage(block+c.style, c.content), paintedTextRuns); got != c.want {
			t.Errorf("%q, %s:\n got %s\nwant %s", c.content, c.style, got, c.want)
		}
	}
}

// TestTruncateChild_FirstChildOfOneCluster checks that the first child of a
// line, which is ellipsized one cluster before its end where all of it is found
// to fit (LineTruncator::TruncateChild, core/layout/inline/
// line_truncator.cc:603-608 @ feb46ee808abee961e9321277b70b55697d3f8ad), keeps
// nothing where it is of one cluster, and no text at all where it has none. No
// page without a tab was found that gets here: other text is as wide in the
// truncator as in the line.
func TestTruncateChild_FirstChildOfOneCluster(t *testing.T) {
	style := css.NewStyle()
	style.Set("font-size", "10px")
	style.Set("font-family", "Ahem")
	for _, dir := range []Direction{DirectionLTR, DirectionRTL} {
		for _, content := range []string{"X", ""} {
			fonts := text.DefaultFontConfig()
			truncator := NewLineTruncator(style, 20, dir, fonts)
			child := LogicalLineItem{
				Fragment: &PhysicalFragment{Style: style, TextContent: content, TextShapeResult: textShapeResult(content, style, 0, fonts),
					Size: oldSizeToGeom(PhysicalSize{Width: 30, Height: 10})},
				InlineItem: &InlineItem{Type: InlineItemText, Style: style},
				InlineSize: 30,
			}
			ok, truncated := truncator.TruncateChild(20, true, &child, LineBoxPlacement{})
			if !ok || truncated == nil {
				t.Errorf("%q, %v: not truncated", content, dir)
				continue
			}
			if got := truncated.Fragment.TextContent; got != "" || truncated.InlineSize != 0 {
				t.Errorf("%q, %v: keeps %q, %v wide; want nothing", content, dir, got, truncated.InlineSize)
			}
		}
	}
}
