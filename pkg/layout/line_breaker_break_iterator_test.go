package layout

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// lineEndsForTest breaks the inline content of div at the available inline
// size width and returns the text offset each line ends at.
func lineEndsForTest(t *testing.T, div *html.Node, styles map[*html.Node]*css.Style, width float64) (ends []int, textContent string) {
	t.Helper()
	tree := buildTestTree(div, styles)
	ctx := testContext()
	ctx.FontConfig = text.DefaultFontConfig()
	space := ConstraintSpace{
		AvailableSize:    oldLogicalToGeom(LogicalSize{InlineSize: width, BlockSize: Indefinite}),
		WritingDirection: WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR},
	}
	data := CollectInlines(tree)
	lb := NewLineBreaker(data, ctx, space, ctx.FontConfig, LineBreakerContent)
	var line LineInfo
	for lb.NextLine(&line) {
		if len(ends) > len(data.TextContent) {
			t.Fatalf("the breaker does not advance: line ends %v", ends)
		}
		ends = append(ends, lb.currentTextOffset)
	}
	return ends, data.TextContent
}

// thirtyIdeographs is a paragraph without a space: UAX #14 allows a break
// between any two of its characters (class ID).
const thirtyIdeographs = "一二三四五六七八九十百千万亿兆甲乙丙丁戊己庚辛壬癸子丑寅卯辰"

// A paragraph of ideographs wraps between them, and at the same offsets
// when the text is cut into spans: the break iterator runs over the whole
// text content, so item boundaries are invisible to it (LineBreaker's
// break_iterator_, core/layout/inline/line_breaker.cc:495 @ a9f50e52;
// ComputeCanBreakAfter, line_breaker.cc:270-275 @ a9f50e52).
func TestLineBreakerWrapsIdeographs(t *testing.T) {
	block := makeStyle("display", "block", "font-size", "16px")
	inline := makeStyle("display", "inline", "font-size", "16px")

	plain := makeNode("div", makeTextNode(thirtyIdeographs))
	plainEnds, content := lineEndsForTest(t, plain, map[*html.Node]*css.Style{plain: block}, 100)
	if content != thirtyIdeographs {
		t.Fatalf("text content %q", content)
	}
	if len(plainEnds) < 3 {
		t.Fatalf("30 ideographs in 100px: line ends %v, want several lines", plainEnds)
	}
	for i, end := range plainEnds[:len(plainEnds)-1] {
		// An ideograph is 1em wide in any font: six of 16px fit in 100px.
		if want := (i + 1) * 6 * len("一"); end != want {
			t.Errorf("line %d ends at %d, want %d (line ends %v)", i, end, want, plainEnds)
		}
	}

	// The same text in spans of seven, four and nineteen characters.
	runes := []rune(thirtyIdeographs)
	styles := map[*html.Node]*css.Style{}
	var spans []*html.Node
	for _, part := range []string{string(runes[:7]), string(runes[7:11]), string(runes[11:])} {
		span := makeNode("span", makeTextNode(part))
		styles[span] = inline
		spans = append(spans, span)
	}
	cut := makeNode("div", spans...)
	styles[cut] = block
	cutEnds, content := lineEndsForTest(t, cut, styles, 100)
	if content != thirtyIdeographs {
		t.Fatalf("text content in spans %q", content)
	}
	if !slices.Equal(cutEnds, plainEnds) {
		t.Errorf("cut into spans the lines end at %v, want %v as uncut", cutEnds, plainEnds)
	}
}

// word-break: keep-all allows no break between ideographs
// (LineBreakType::kKeepAll, line_breaker.cc:4581-4584 @ a9f50e52), so the
// paragraph is one overflowing line; a space still breaks.
func TestLineBreakerKeepAll(t *testing.T) {
	style := makeStyle("display", "block", "font-size", "16px", "word-break", "keep-all")
	div := makeNode("div", makeTextNode(thirtyIdeographs))
	if ends, _ := lineEndsForTest(t, div, map[*html.Node]*css.Style{div: style}, 100); len(ends) != 1 {
		t.Errorf("keep-all: line ends %v, want one line", ends)
	}

	runes := []rune(thirtyIdeographs)
	spaced := string(runes[:10]) + " " + string(runes[10:])
	div = makeNode("div", makeTextNode(spaced))
	want := []int{len(string(runes[:10])) + 1, len(spaced)}
	if ends, _ := lineEndsForTest(t, div, map[*html.Node]*css.Style{div: style}, 100); !slices.Equal(ends, want) {
		t.Errorf("keep-all with a space: line ends %v, want %v", ends, want)
	}
}

// word-break: break-all does not break before the full stop, so the line
// that the full stop does not fit on ends at the last break opportunity
// before it (LOU-1264): 漢|字. in a box two characters wide.
func TestLineBreakerBreakAllBacksUpToBreakOpportunity(t *testing.T) {
	style := makeStyle("display", "block", "font-size", "16px", "word-break", "break-all")
	div := makeNode("div", makeTextNode("漢字."))
	want := []int{len("漢"), len("漢字.")}
	if ends, _ := lineEndsForTest(t, div, map[*html.Node]*css.Style{div: style}, 32); !slices.Equal(ends, want) {
		t.Errorf("break-all 漢字. in 2em: line ends %v, want %v", ends, want)
	}
}

// A line breaks after a hyphen-minus between letters and not at a solidus:
// the ASCII pairs of Blink's fast line break table
// (platform/text/character_property_data_generator.cc:457-495 @ a9f50e52).
// The min-content size follows the same opportunities.
func TestLineBreakerHyphenAndSolidus(t *testing.T) {
	cases := []struct {
		name, text, width string
		wantHeight        float64
		wantMinContent    float64
	}{
		// foo-|bar: two lines of 10px; min-content is "foo-".
		{"hyphen", "foo-bar", "50px", 20, 40},
		// a/b never breaks: one overflowing line.
		{"solidus", "a/b", "10px", 10, 30},
		// A hyphen before a digit breaks only after an alphanumeric
		// (ShouldBreakFast, platform/text/text_break_iterator.cc:216-260 @
		// a9f50e52).
		{"hyphen before a digit", "a -1", "20px", 20, 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0;font:10px/1 Ahem">`+
				`<div id="w" style="width:`+c.width+`">`+c.text+`</div>`+
				`<div id="m" style="width:min-content">`+c.text+`</div>`)
			w, m := findBoxByID(root, "w"), findBoxByID(root, "m")
			if w == nil || m == nil {
				t.Fatal("#w or #m not found")
			}
			if w.Height != c.wantHeight {
				t.Errorf("%q in %s: height %v, want %v", c.text, c.width, w.Height, c.wantHeight)
			}
			if m.Width != c.wantMinContent {
				t.Errorf("%q: min-content %v, want %v", c.text, m.Width, c.wantMinContent)
			}
		})
	}
}

// A break opportunity between two items is the iterator's too: none
// between a letter and an opening parenthesis in the next span, one after
// a hyphen that ends a span.
func TestLineBreakerOpportunityBetweenItems(t *testing.T) {
	cases := []struct {
		name, body string
		wantHeight float64
	}{
		{"after a hyphen", `<span>foo-</span><span>bar</span>`, 20},
		{"before a parenthesis", `<span>foo</span><span>(bar</span>`, 10},
		// The close tag of a span that does not wrap turns wrapping on
		// again, and the iterator is asked there (HandleCloseTag,
		// line_breaker.cc:4061-4062 @ a9f50e52), except after a space.
		{"after a hyphen in nowrap", `<span style="white-space:nowrap">foo-</span>bar`, 20},
		{"after a space in nowrap", `<span style="white-space:nowrap">foo </span>bar`, 10},
		// An open tag after that close tag does not ask again: wrapping
		// was already on (HandleOpenTag, line_breaker.cc:3992-3997 @
		// a9f50e52).
		{"after a space in nowrap, before an open tag", `<span style="white-space:nowrap">foo </span><b>bar</b>`, 10},
		// The space that ends a break-all line hangs: "ab " fits 20px.
		{"break-all before a space", `<div style="width:20px;word-break:break-all">ab cd</div>`, 20},
		// A break-all item whose first segment does not fit starts a line
		// where the iterator allows a break before it.
		{"break-all after a span", `<div style="width:25px;word-break:break-all"><span>aa</span>b</div>`, 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0;font:10px/1 Ahem">`+
				`<div id="w" style="width:50px">`+c.body+`</div>`)
			w := findBoxByID(root, "w")
			if w == nil {
				t.Fatal("#w not found")
			}
			if w.Height != c.wantHeight {
				t.Errorf("%s: height %v, want %v", c.body, w.Height, c.wantHeight)
			}
		})
	}
}

// The line may break after an atomic inline whatever follows it
// (CanBreakAfterAtomicInline, core/layout/inline/line_breaker.cc:1168-1187 @
// a9f50e52): the iterator, which would forbid a break between U+FFFC and a
// full stop, is not asked.
func TestLineBreakerBreaksAfterAtomicInline(t *testing.T) {
	const box = `<span style="display:inline-block;width:20px;height:10px"></span>`
	for _, after := range []string{"xx", ".xx", ")xx", "&nbsp;xx"} {
		t.Run(after, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0;font:10px/1 Ahem">`+
				`<div id="w" style="width:30px">`+box+after+`</div><div id="one" style="width:30px">`+box+`</div>`)
			w, one := findBoxByID(root, "w"), findBoxByID(root, "one")
			if w == nil || one == nil {
				t.Fatal("#w or #one not found")
			}
			if w.Height < one.Height+10 {
				t.Errorf("height %v, want a second line under the first (%v)", w.Height, one.Height)
			}
		})
	}
}
