package layout

import "testing"

// rubyAlignStart has the room of ruby-align at the end of a line, so that it
// moves nothing in an LTR one. The wants of the lines with room before a glyph
// were read off a screenshot: getClientRects counts the room to the glyph.
const rubyAlignStart = "ruby-align:start"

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
		{"100px", "direction:rtl;" + rubyAlignStart, `<ruby>XXXXXX<rt>XY<S>Y<E>XY</>X</>X</rt></ruby>`, "100x15 |0:@53XY@69YXY@90XX |5:@40XXXXXX"},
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
		{"100px", "direction:rtl;" + rubyAlignStart, `<ruby>X<S>Y<E>XY</>Y</>X<rt>Y</rt></ruby>`, "100x15 |0:@95Y |5:@28X@44YXY@80YX"},
		{"100px", "direction:rtl;" + rubyAlignStart, `<ruby>X <S>Y XX</>, Y<rt>Y</rt></ruby>`, "100x15 |0:@95Y |5:@4X@30Y@50XX,@90Y"},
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
