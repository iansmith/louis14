package layout

import (
	"fmt"
	"strings"
	"testing"
)

// rubyAlignStart has the room of ruby-align at the end of a line, so that it
// moves nothing in an LTR one. The wants of the lines with room before a glyph
// were read off a screenshot: getClientRects counts the room to the glyph.
const rubyAlignStart = "ruby-align:start"

const rtlRubyAlignStart = "direction:rtl;" + rubyAlignStart

// TestRubyAnnotationBidiReorder checks the visual order of an annotation line,
// which is reordered on its own, before the room of ruby-align goes between
// its items (LogicalLineBuilder::PlaceRubyAnnotation, core/layout/inline/
// logical_line_builder.cc:637-677 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :642-682 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159). An inline
// box in it keeps its edges at the sides of its contents.
func TestRubyAnnotationBidiReorder(t *testing.T) {
	const override = `<rt dir=rtl style="unicode-bidi:bidi-override">`
	checkLinePositions(t, []linePositionCase{
		{"100px", rubyAlignStart, `<ruby>XXXX<rt>אב 12</rt></ruby>`, "100x15 |0:@012@15בא |5:@0XXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXX<rt dir=rtl>X, Y!</rt></ruby>`, "100x15 |0:@0!X,@20Y |5:@0XXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXX<rt dir=rtl>X <ib 20></> Y</rt></ruby>`, "100x21 |6:@0X@35Y |11:@0XXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXXXX` + override + `XY<ib 20></>Y</rt></ruby>`, "100x21 |6:@0Y@25YX |11:@0XXXXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXXXX` + override + `XY<S>YY</>X</rt></ruby>`, "100x15 |0:@0X@11YYYX |5:@0XXXXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXXXX` + override + `XY<S>Y<E>XY</>X</>X</rt></ruby>`, "100x15 |0:@0X@11XYX@32YYX |5:@0XXXXXX"},
		{"100px", "", `<ruby>XXXXXX` + override + `XY<ib 20></>Y</rt></ruby>`, "100x21 |6:@13Y@38YX |11:@0XXXXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXXXX<rt>X<bdo dir=rtl>XY<B>Y</>X</bdo>Y</rt></ruby>`, "100x15 |0:@0XX@14Y@23YXY |5:@0XXXXXX"},
		{"100px", rubyAlignStart, `<ruby>XXXXXX<rt>XY<S>Y<E>XY</>X</>X</rt></ruby>`, "100x15 |0:@0XY@16YXY@37XX |5:@0XXXXXX"},
		{"100px", rtlRubyAlignStart, `<ruby>XXXXXX<rt>XY<S>Y<E>XY</>X</>X</rt></ruby>`, "100x15 |0:@53XY@69YXY@90XX |5:@40XXXXXX"},
		{"100px", "ruby-align:space-between", `<ruby>XXXXXX<rt dir=rtl>X, Y Y!</rt></ruby>`, "100x15 |0:@0!X,@33Y@55Y |5:@0XXXXXX"},
		{"100px", "ruby-align:center", `<ruby>XXXXXX<rt dir=rtl>X, Y Y!</rt></ruby>`, "100x15 |0:@13!X,@33Y@43Y |5:@0XXXXXX"},
		{"100px", "", `<ruby>XXXXXX<rt dir=rtl>X, Y Y!</rt></ruby>`, "100x15 |0:@4!X,@32Y@51Y |5:@0XXXXXX"},
	})
}

// TestRubyBaseBidiReorder checks the visual order of a ruby base with inline
// boxes: its items are reordered with those of the line the ruby is on, boxes
// and all (LogicalLineBuilder::PlaceRubyColumn, core/layout/inline/
// logical_line_builder.cc:550-635 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :555-640 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestRubyBaseBidiReorder(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"100px", rubyAlignStart, `<ruby><rb dir=rtl>X, Y!</rb><rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0!X,@40Y"},
		{"100px", rubyAlignStart, `<ruby><rb dir=rtl>X <ib 20></> Y</rb><rt>Y</rt></ruby>`, "100x17 |0:@0Y |7:@0X@50Y"},
		{"100px", rubyAlignStart, `<ruby><bdo dir=rtl>X<ib 20></>YY</bdo><rt>Y</rt></ruby>`, "100x17 |0:@0Y |7:@0YY@40X"},
		{"100px", rubyAlignStart, `<ruby><bdo dir=rtl>X<S>YY</>X</bdo><rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0X@16YYX"},
		{"100px", rubyAlignStart, `<ruby><bdo dir=rtl>X<E>YY</>X</bdo><rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0XYY@36X"},
		{"100px", rubyAlignStart, `<ruby><bdo dir=rtl>X<S>Y<E>XY</></>X</bdo><rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0X@16YX@42YX"},
		{"100px", rubyAlignStart, `<ruby><bdo dir=rtl>X<B>Y<B>XY</>Y</>X</bdo><rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0X@14Y@28YX@52Y@66X"},
		{"100px", rubyAlignStart, `<ruby><bdo dir=rtl><S>Y<span dir=ltr style="unicode-bidi:bidi-override;padding-left:3px">XY</span>Y</>X</bdo><rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0X@16Y@29XYY"},
		{"100px", rubyAlignStart, `<ruby>X<S>Y<E>XY</>Y</>X<rt>Y</rt></ruby>`, "100x15 |0:@0Y |5:@0X@16YXY@52YX"},
		{"100px", rtlRubyAlignStart, `<ruby>X<S>Y<E>XY</>Y</>X<rt>Y</rt></ruby>`, "100x15 |0:@95Y |5:@28X@44YXY@80YX"},
		{"100px", rtlRubyAlignStart, `<ruby>X <S>Y XX</>, Y<rt>Y</rt></ruby>`, "100x15 |0:@95Y |5:@4X@30Y@50XX,@90Y"},
	})
}

// TestRubyColumnAfterLastAnnotation checks that </ruby> removes the column the
// last </rt> opened only if no item follows that opening. The control character
// that ends the bidi context of the <rt> does, and so does an empty inline box
// (InlineItemsBuilder::ExitInline and Exit, core/layout/inline/
// inline_items_builder.cc:1649-1750 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Without the character the text after the ruby would still be in the context of
// the <rt>. A column that is kept takes no room of its own.
func TestRubyColumnAfterLastAnnotation(t *testing.T) {
	var cases []linePositionCase
	for _, bidi := range []string{
		"", " dir=ltr", " style=unicode-bidi:embed", " style=unicode-bidi:bidi-override",
		" style=unicode-bidi:isolate-override", " style=unicode-bidi:plaintext",
	} {
		cases = append(cases, linePositionCase{"100px", rubyAlignStart, `<ruby>אבג<rt` + bidi + `>Y</rt></ruby>אב X`, "100x15 |0:@0Y |5:@0גבאבא@35X"})
	}
	checkLinePositions(t, append(cases, []linePositionCase{
		{"100px", rubyAlignStart, `<ruby>XX<rt dir=ltr>Y</rt></ruby>XY`, "100x15 |0:@0Y |5:@0XXXY"},
		{"100px", rubyAlignStart, `<ruby>XX<rt>Y</rt><S></></ruby>XY`, "100x15 |0:@0Y |5:@0XX@26XY"},
		{"100px", rubyAlignStart, `<ruby>XX<rt>Y</rt><span></span></ruby>XY`, "100x15 |0:@0Y |5:@0XXXY"},
		{"100px", rubyAlignStart, `<ruby>XX<rt>Y</rt><span style="font-size:30px"></span></ruby>XY`, "100x30 |11:@0Y |16:@0XXXY"},
		{"100px", rubyAlignStart, `<ruby>XX<rt>Y</rt> </ruby>XY`, "100x15 |0:@0Y |5:@0XX@30XY"},
		{"100px", rubyAlignStart, `<ruby>XX<rt>Y</rt></ruby>XY`, "100x15 |0:@0Y |5:@0XXXY"},
	}...))
}

// inlineBoxNotation is what the contents of the tests below write for boxes that
// linePositions reports.
var inlineBoxNotation = strings.NewReplacer(
	"<L>", `<span class=q style="background:#9f9;padding-left:5px">`,
	"<Q>", `<span class=q style="background:#9f9">`,
	"<P>", `<span class=q style="background:#9f9;padding:0 2px 0 5px;margin:0 3px 0 4px">`,
	"<CLONE>", `<span class=q style="background:#9f9;padding:0 2px 0 5px;box-decoration-break:clone">`,
	"<REL>", `<span class=q style="background:#9f9;position:relative;left:7px;top:3px">`,
	"<ruby q>", `<ruby class=q style="background:#9f9">`,
	"<IB>", `<span class=q style="background:#9f9;display:inline-block;width:6px;height:5px"></span>`)

// checkInlineBoxPositions is checkLinePositions for contents in
// inlineBoxNotation.
func checkInlineBoxPositions(t *testing.T, cases []linePositionCase) {
	t.Helper()
	for i := range cases {
		cases[i].content = inlineBoxNotation.Replace(cases[i].content)
	}
	checkLinePositions(t, cases)
}

// TestRubyInlineBoxBidiSplit checks the fragments of an inline box of a ruby
// base or annotation whose edge is inside a run of the other direction. The
// reordering takes its contents apart, and each part has a fragment of its own,
// the first with the edge of the open tag and the last with that of the close
// tag, box-decoration-break: clone or not (InlineLayoutStateStack::
// UpdateBoxDataFragmentRange and BoxData::UpdateFragmentEdges, core/layout/
// inline/inline_box_state.cc:736-792, :837-853 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The relative offset of the box
// moves its own contents alone. The wants are Chrome 159's client rects,
// which the layout has to 1/16 px before the rounding; a base with boxes that
// have edges is without an annotation in rtl, where Chrome starts the
// annotation at the edge.
func TestRubyInlineBoxBidiSplit(t *testing.T) {
	checkInlineBoxPositions(t, []linePositionCase{
		{"300px", rubyAlignStart, `<ruby><Q>Xאב</><Q>גדY</><rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0XדגבאY [0,5,10,10] [10,5,8,10] [18,5,11,10] [29,5,10,10]"},
		{"300px", rubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><Q>Xאב</><Q>גדY</></rt></ruby>`, "300x15 |0:@0XדגבאY |5:@0XXXXXXXXXXXX [0,0,5,5] [14,0,106,5] [5,0,4,5] [9,0,5,5]"},
		{"300px", rubyAlignStart, `<ruby><Q>אבX</><Q>Yגד</><rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0באXYדג [0,5,21,10] [21,5,18,10]"},
		{"300px", rubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><Q>אבX</><Q>Yגד</></rt></ruby>`, "300x15 |0:@0באXYדג |5:@0XXXXXXXXXXXX [0,0,10,5] [10,0,110,5]"},
		{"300px", rubyAlignStart, `<ruby><P>Xאב</><P>גדY</><rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@9X@28דגבא@52Y [23,5,13,10] [36,5,13,10] [4,5,15,10] [52,5,12,10]"},
		{"300px", rubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><P>Xאב</><P>גדY</></rt></ruby>`, "300x15 |0:@9X@23דגבא@37Y |5:@0XXXXXXXXXXXX [18,0,9,5] [27,0,7,5] [37,0,80,5] [4,0,10,5]"},
		{"300px", rtlRubyAlignStart, `<ruby><Q>Xאב</><Q>גדY</><rt>Y</rt></ruby>`, "300x15 |0:@295Y |5:@261YדגבאX [261,5,18,10] [279,5,21,10]"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><Q>Xאב</><Q>גדY</></rt></ruby>`, "300x15 |0:@281YדגבאX |5:@180XXXXXXXXXXXX [180,0,110,5] [290,0,10,5]"},
		{"300px", rtlRubyAlignStart, `<ruby><Q>אבX</><Q>Yגד</><rt>Y</rt></ruby>`, "300x15 |0:@295Y |5:@261דגXYבא [261,5,8,10] [269,5,10,10] [279,5,10,10] [289,5,11,10]"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><Q>אבX</><Q>Yגד</></rt></ruby>`, "300x15 |0:@281דגXYבא |5:@180XXXXXXXXXXXX [180,0,105,5] [285,0,5,5] [290,0,5,5] [295,0,5,5]"},
		{"300px", rtlRubyAlignStart, `<ruby>X<P>Yאב</><P>גדX</>Y<rt></rt></ruby>`, "300x10 |0:@222XYדג@264באXY [217,0,15,10] [242,0,10,10] [259,0,16,10] [285,0,12,10]"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><P>Xאב</><P>גדY</></rt></ruby>`, "300x15 |0:@262Yדג@285באX |5:@180XXXXXXXXXXXX [184,0,89,5] [280,0,17,5]"},
		{"300px", rubyAlignStart, `<ruby><Q>X<P>Yאב</>ג</>דY<rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0X@19Yדגבא@53Y [0,5,29,10] [14,5,15,10] [34,5,19,10] [37,5,13,10]"},
		{"300px", rubyAlignStart, `<ruby>XXXXXXXXXXXX<rt><Q>X<P>Yאב</>ג</>דY</rt></ruby>`, "300x15 |0:@0X@14Yדגבא@33Y |5:@0XXXXXXXXXXXX [0,0,19,5] [21,0,12,5] [23,0,7,5] [9,0,10,5]"},
		{"300px", rubyAlignStart, `<ruby>X<CLONE>Yאב</>גדX<rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0X@15Yדגבא@46X [10,5,15,10] [33,5,13,10]"},
		{"300px", rubyAlignStart, `<ruby>X<REL>Yאב</>גדX<rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0X@20דג@39X |8:@17Y@35בא [17,8,10,10] [35,8,11,10]"},
		{"300px", rubyAlignStart, `<ruby>XXXXXXXXXXXX<rt>X<REL>Yאב</>גדX</rt></ruby>`, "300x15 |0:@0X@10דג@19X |3:@12Y@21בא |5:@0XXXXXXXXXXXX [12,3,5,5] [21,3,5,5]"},
		{"300px", rubyAlignStart, `<ruby>X<Q>Yא<IB>ב</>גדX<rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0XYדגב@39אX [10,5,10,10] [28,5,17,10] [33,8,6,5]"},
		{"300px", rubyAlignStart, `<Q>X<ruby>Yאב<rt>Y</rt></ruby></>גדX`, "300x15 |0:@10Y |5:@0XYבאדגX [0,5,31,10]"},
		// A box in one piece, in rtl: an empty one with its padding, and that
		// of the ruby text, whose padding at the top and bottom is the line's.
		{"300px", rtlRubyAlignStart, `<ruby>XXXXXXXX<rt>אב<CLONE></>גד</rt></ruby>`, "300x15 |0:@284דג@295בא |5:@220XXXXXXXX [288,0,7,5]"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXX<rt style="padding:7px 1px 2px 4px">אב</rt></ruby>`, "300x24 |7:@294בא |14:@260XXXX"},
	})

	for _, tc := range []struct{ writingMode, content, want string }{
		{"vertical-rl", `<ruby><Q>Xאב</><Q>גדY</><rt><Q>Xאב</>גדY</rt></ruby>`, " [0,0,10,10] [0,10,10,8] [0,18,10,11] [0,29,10,10] [10,0,5,5] [10,9,5,5]"},
		{"sideways-lr", `<ruby><Q>Xאב</><Q>גדY</><rt><Q>Xאב</>גדY</rt></ruby>`, " [0,286,5,5] [0,295,5,5] [5,261,10,10] [5,271,10,11] [5,282,10,8] [5,290,10,10]"},
	} {
		page := ahemBlockPage("height:300px;writing-mode:"+tc.writingMode+";"+rubyAlignStart, linePositionNotation.Replace(inlineBoxNotation.Replace(tc.content)))
		if got := describeLayout(t, page, func(m *Box) string { return strings.Join(markedBoxes(m), "") }); got != tc.want {
			t.Errorf("%q, %s:\n got %s\nwant %s", tc.content, tc.writingMode, got, tc.want)
		}
	}
}

// TestRubyLineReadInTextOrder checks what depends on the order of the text of a
// ruby base or annotation, whose results are in visual order: the containing
// block of an absolute box, which an empty inline box taken elsewhere by the
// reordering leaves alone; the padding at the top and bottom of a ruby text,
// of which only the margins count if nothing is in it (InlineLayoutStateStack::
// AnnotationBoxBlockAxisMargins, core/layout/inline/inline_box_state.cc:629-642
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); and which contents of a base are in
// a box with vertical-align: top. The wants are Chrome 159's.
func TestRubyLineReadInTextOrder(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"300px", rubyAlignStart, `<ruby>` + absRight + `X<span></span></span>אבגד<rt>Y</rt></ruby>`, "300x15 |0:@0Y |5:@0Xדגבא [7,5,3,5]"},
		{"300px", rtlRubyAlignStart, `<ruby>` + absLeft + `אב<span></span></span>XY<rt>Y</rt></ruby>`, "300x15 |0:@295Y |5:@269XYבא [289,5,3,5]"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXX<rt style="padding:7px 1px 2px 4px"><span></span></rt></ruby>`, "300x24 |14:@260XXXX"},
		{"300px", rubyAlignStart, `<ruby>XXXX<rt style="padding:7px 1px 2px 4px"><span></span></rt></ruby>`, "300x24 |14:@0XXXX"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXX<rt style="padding:7px 0 2px"><span></span></rt></ruby>`, "300x10 |0:@260XXXX"},
		{"300px", rubyAlignStart, `<ruby>XXXX<rt style="padding:7px 0 2px"></rt></ruby>`, "300x10 |0:@0XXXX"},
		{"300px", rtlRubyAlignStart, `<ruby>XXXX<rt style="margin:7px 0 2px;padding:3px 0 1px"><span></span></rt></ruby>`, "300x19 |9:@260XXXX"},
		{"300px", rubyAlignStart, `<ruby>XXXX<rt class=q style="background:#9f9;margin:7px 0 2px;padding:3px 0 1px"><span></span></rt></ruby>`, "300x19 |9:@0XXXX [0,7,40,0]"},
		// Edges that add up to nothing are edges.
		{"300px", rubyAlignStart, `<ruby>XXXX<rt style="padding:7px 5px;margin:0 -5px"></rt></ruby>`, "300x29 |19:@0XXXX"},
		{"300px", rubyAlignStart, `<ruby>XXXX<rt style="padding:7px 0 2px"><span style="padding-left:3px;margin-left:-3px"></span></rt></ruby>`, "300x24 |14:@0XXXX"},
	})

	page := ahemBlockPage("line-height:3;"+rubyAlignStart, `<ruby><span style="vertical-align:top">Xאב</span><span style="font-size:40px">גד</span>Y<rt>Y</rt></ruby>`)
	if got := describeLayout(t, page, func(m *Box) string { return fmt.Sprint(m.Height) }); got != "120" {
		t.Errorf("vertical-align: top in a base: the line is %spx high, want 120px", got)
	}
}

// TestRubyBaseEndsAtTheLevelOfWhatFollows checks where an empty inline box at
// the end of a ruby base goes: beside the text before it if the ruby text, which
// comes next, reads the same way, and to the end of the base if not. Blink ends
// the base with a kRubyLinePlaceholder (InlineItemsBuilder::EnterInline, core/
// layout/inline/inline_items_builder.cc:1600), which has the bidi level of the
// text after it (InlineItem::SetBidiLevel, inline_item.cc:238-251), and the tags
// before it take its level (LogicalLineBuilder::BidiReorder,
// logical_line_builder.cc:738-750, all @
// feb46ee808abee961e9321277b70b55697d3f8ad). The wants are Chrome 159's.
func TestRubyBaseEndsAtTheLevelOfWhatFollows(t *testing.T) {
	checkInlineBoxPositions(t, []linePositionCase{
		{"300px", rtlRubyAlignStart, `<ruby>XY<L></><rt>Y</rt></ruby>`, "300x15 |0:@295Y |5:@275XY [295,5,5,10]"},
		{"300px", rtlRubyAlignStart, `<ruby>XY<L></><rt>גד</rt></ruby>`, "300x15 |0:@296דג |5:@280XY [275,5,5,10]"},
		{"300px", rubyAlignStart, `<ruby>אב<L></><rt>ד</rt></ruby>`, "300x15 |0:@0ד |5:@5בא [0,5,5,10]"},
		{"300px", rubyAlignStart, `<ruby>אב<L></><rt>XY</rt></ruby>`, "300x15 |0:@0XY |5:@0בא [11,5,5,10]"},
		// A box that is not empty is where its text is.
		{"300px", rtlRubyAlignStart, `<ruby>XY<L>X</><rt>Y</rt></ruby>`, "300x15 |0:@295Y |5:@265XY@290X [285,5,15,10]"},
		{"300px", rtlRubyAlignStart, `<ruby>XY<L>X</><rt>גד</rt></ruby>`, "300x15 |0:@296דג |5:@265XY@290X [285,5,15,10]"},
		{"300px", rubyAlignStart, `<ruby>אב<L>ג</><rt>ד</rt></ruby>`, "300x15 |0:@0ד |5:@5גבא [0,5,8,10]"},
		// Without ruby text the end of the column comes next.
		{"300px", rtlRubyAlignStart, `<ruby>XY<L></><rt></rt></ruby>`, "300x10 |0:@280XY [275,0,5,10]"},
		{"300px", rtlRubyAlignStart, `<ruby>XY<L></></ruby>`, "300x10 |0:@280XY [275,0,5,10]"},
		{"300px", rubyAlignStart, `<ruby>אב<L></><rt></rt></ruby>`, "300x10 |0:@0בא [11,0,5,10]"},
		{"300px", rubyAlignStart, `<ruby>אב<L></></ruby>`, "300x10 |0:@0בא [11,0,5,10]"},
		// A ruby in the ruby text, and in the base.
		{"300px", rtlRubyAlignStart, `<ruby>XYXYXY<rt><ruby>XY<L></><rt>Y</rt></ruby></rt></ruby>`, "300x18 |0:@252Y |3:@285XY |8:@240XYXYXY [295,3,5,5]"},
		{"300px", rtlRubyAlignStart, `<ruby>XY<L></><rt><ruby>Y<rt>גד</rt></ruby></rt></ruby>`, "300x18 |0:@278דג |3:@295Y |8:@280XY [275,8,5,10]"},
		{"300px", rubyAlignStart, `<ruby>אבאבאב<rt><ruby>אב<L></><rt>ד</rt></ruby></rt></ruby>`, "300x18 |0:@0ד |3:@5בא |8:@0באבאבא [0,3,5,5]"},
		{"300px", rtlRubyAlignStart, `<ruby><ruby>XY<L></><rt>Y</rt></ruby><L></><rt>Y</rt></ruby>`, "300x20 |0:@295Y |5:@295Y |10:@275XY [270,10,5,10] [295,10,5,10]"},
		{"300px", rtlRubyAlignStart, `<ruby><ruby>XY<L></><rt>Y</rt></ruby><L></><rt>גד</rt></ruby>`, "300x20 |0:@296דג |5:@295Y |10:@275XY [270,10,5,10] [295,10,5,10]"},
		{"300px", rubyAlignStart, `<ruby><ruby>אב<L></><rt>ד</rt></ruby><L></><rt>ד</rt></ruby>`, "300x20 |0:@0ד |5:@0ד |10:@5בא [0,10,5,10] [16,10,5,10]"},
		{"300px", rubyAlignStart, `<ruby><ruby>אב<L></><rt>ד</rt></ruby><L></><rt>XY</rt></ruby>`, "300x20 |0:@0XY |5:@0ד |10:@5בא [0,10,5,10] [16,10,5,10]"},
	})
}
