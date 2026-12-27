package layout

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// linePositionCase is a block of the given width and style, and where its
// size and characters are in Chrome 159.0.8154.59, unless the test says that
// its wants were not measured there: "40x20 |0:@0XX |10:@0YX" is
// a block 40 wide and 20 high, with XX at the start of the line at y 0 and YX
// at the start of the one at y 10. A run of characters side by side has one
// "@x"; the spaces are left out. In the wants "~" is the hyphen of a broken
// line, U+2010, which Ahem has, "-" a hyphen-minus of the content, and "…" the
// ellipsis of a truncated line, without the text that it hides. The content stands for: I U+3000; <n> a nowrap
// span and <PW> a pre-wrap one; <S>, <E> and <B> spans with a padding at the
// start, one at the end and borders on both sides; <m> a span with margins and
// <M-8> one with a negative end margin; <ib w> an inline-block w wide; <LD> and
// <FL> floats on the left, <C> one that clears them, <RD> and <F3> floats on
// the right, <L1> and <R2> a narrow float on each side, and <LR> the two of
// them. The boxes of the elements of class q
// follow, as [x,y,width,height].
type linePositionCase struct {
	width, style, content, want string
}

var linePositionNotation = strings.NewReplacer("I", "\u3000", "</>", "</span>",
	"<n>", `<span style="white-space:nowrap">`,
	"<PW>", `<span style="white-space:pre-wrap">`,
	"<S>", `<span style="padding-left:6px">`,
	"<E>", `<span style="padding-right:6px">`,
	"<B>", `<span style="border:solid;border-width:0 4px">`,
	"<m>", `<span style="margin:0 5px">`,
	"<M-8>", `<span style="margin-right:-8px">`,
	"<ib 60>", `<span style="display:inline-block;width:60px;height:10px">`,
	"<ib 35>", `<span style="display:inline-block;width:35px;height:10px">`,
	"<ib 20>", `<span style="display:inline-block;width:20px;height:10px">`,
	"<LD>", `<div style="float:left;width:20px;height:15px"></div>`,
	"<FL>", `<span style="float:left;width:20px;height:10px"></span>`,
	"<C>", `<span style="float:left;clear:left;width:10px;height:15px"></span>`,
	"<RD>", `<div style="float:right;width:25px;height:12px"></div>`,
	"<F3>", `<span style="float:right;width:30px;height:20px"></span>`,
	"<L1>", `<div style="float:left;width:10px;height:10px"></div>`,
	"<R2>", `<div style="float:right;width:20px;height:25px"></div>`,
	"<LR>", `<div style="float:left;width:10px;height:10px"></div><div style="float:right;width:20px;height:25px"></div>`)

// checkLinePositions lays out each case on its own, in English.
func checkLinePositions(t *testing.T, cases []linePositionCase) {
	t.Helper()
	checkLinePositionsInLang(t, "en", cases)
}

// checkLinePositionsInLang is checkLinePositions in the given language.
func checkLinePositionsInLang(t *testing.T, lang string, cases []linePositionCase) {
	t.Helper()
	for _, c := range cases {
		page := ahemBlockPageInLang(lang, "width:"+c.width+";"+c.style, linePositionNotation.Replace(c.content))
		if got := describeLayout(t, page, linePositions); got != c.want {
			t.Errorf("%q, lang=%s, %s, width %s:\n got %s\nwant %s", c.content, lang, c.style, c.width, got, c.want)
		}
	}
}

// rightToLeftMark is U+200F, &rlm; in the contents. It has no width.
const rightToLeftMark = "\u200F"

// visualText returns the text of a text box as it is read along the line, from
// left to right.
func visualText(b *Box) string {
	if DirectionFromLevel(b.BidiLevel) == DirectionRTL {
		return ReverseAndMirrorRunes(b.Text)
	}
	return b.Text
}

// linePositions returns the size of m and the positions of the characters in
// it that paint, in the notation of linePositionCase: a character has its position before it
// if it is not right after the glyph before it and the letter-spacing.
func linePositions(m *Box) string {
	type char struct {
		// next is where the next character of the text is.
		x, y, next float64
		text       string
	}
	var chars []char
	for _, b := range paintedTextBoxes(m) {
		characters := charactersOf(b, false)
		for i, c := range characters {
			if strings.ContainsAny(c.text, " \t\n\u00A0\u3000"+rightToLeftMark) {
				continue
			}
			x := b.X + c.start + c.before
			next := x + c.glyph
			if i+1 < len(characters) && c.glyph > 0 {
				next += b.Style.GetLetterSpacing()
			}
			valid := string([]rune(c.text)) // U+FFFD for each invalid byte
			chars = append(chars, char{math.Round(x), math.Round(b.Y), math.Round(next), valid})
		}
	}
	slices.SortStableFunc(chars, func(a, b char) int {
		return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x))
	})
	var s strings.Builder
	s.WriteString(sizeNotation(m))
	for i, c := range chars {
		startsLine := i == 0 || c.y != chars[i-1].y
		if startsLine {
			fmt.Fprintf(&s, " |%g:", c.y)
		}
		if startsLine || c.x != chars[i-1].next {
			fmt.Fprintf(&s, "@%g", c.x)
		}
		s.WriteString(strings.ReplaceAll(c.text, "\u2010", "~"))
	}
	for _, q := range markedBoxes(m) {
		s.WriteString(q)
	}
	return s.String()
}

// sizeNotation returns the size of m in the notation of linePositionCase.
func sizeNotation(m *Box) string {
	return fmt.Sprintf("%gx%g", math.Round(m.Width), math.Round(m.Height))
}

// markedBoxes returns the boxes under m of the elements of class q, in the
// notation of linePositionCase. An element without a width has no box.
func markedBoxes(m *Box) []string {
	var boxes []string
	var walk func(b *Box)
	walk = func(b *Box) {
		if b.Node != nil && b.Text == "" && b.Width >= 0.5 {
			if class, _ := b.Node.GetAttribute("class"); class == "q" {
				x, y := math.Round(b.X), math.Round(b.Y)
				boxes = append(boxes, fmt.Sprintf(" [%g,%g,%g,%g]", x, y, math.Round(b.X+b.Width)-x, math.Round(b.Y+b.Height)-y))
			}
		}
		for _, child := range b.Children {
			walk(child)
		}
	}
	walk(m)
	slices.Sort(boxes)
	return slices.Compact(boxes)
}

// TestTrailingSpacesEndLinePositions checks where a line ends when spaces that
// hang reach over its end, and the tags and text after them go on or not
// (LineBreakState::kTrailing and HandleTrailingSpaces, core/layout/inline/
// line_breaker.cc:2426-2534 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :2461-2569 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestTrailingSpacesEndLinePositions(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"20px", "overflow-wrap:anywhere", `<n>YX </>I`, "20x10 |0:@0YX"},
		{"20px", "overflow-wrap:anywhere", `<n>YX </>IX`, "20x20 |0:@0YX |10:@0X"},
		{"20px", "overflow-wrap:anywhere", `<n>YXX</>IX`, "20x20 |0:@0YXX |10:@0X"},
		{"20px", "", `<n>XYY</>I<n> </>X`, "20x20 |0:@0XYY |10:@0X"},
		{"25px", "line-break:anywhere", `XX<b>IX</b>`, "25x20 |0:@0XX |10:@0X"},
		{"25px", "word-break:break-all", `XX<b>I X</b>`, "25x20 |0:@0XX |10:@0X"},
		{"30px", "white-space:pre-wrap", `YI<n>IX</>`, "30x20 |0:@0Y |10:@10X"},
		{"40px", "", `XXI<n> Y</>X`, "40x20 |0:@0XX |10:@0YX"},
		{"45px", "word-break:break-all", `YXX YY<m> I</>`, "45x20 |0:@0YXX |10:@0YY"},
		{"45px", "word-break:break-all", `YY<m> I</>X`, "45x20 |0:@0YY |10:@0X"},
		{"45px", "", `XX YY<m> I</>`, "45x20 |0:@0XX |10:@0YY"},
		{"45px", "", `YY<m> I</>X`, "45x20 |0:@0YY |10:@0X"},
		{"50px", "overflow-wrap:anywhere", `<n>XYYXX </>I`, "50x10 |0:@0XYYXX"},
		{"50px", "text-indent:15px", `<m>I I</>`, "50x10"},
		{"50px", "", `XX YY<S><B> I</></>`, "50x20 |0:@0XX |10:@0YY"},
		{"73px", "", `<E><PW> &nbsp; XXXXX</> I</>`, "73x20 |10:@0XXXXX"},
		{"max-content", "white-space:break-spaces", `<M-8><span> </> </>`, "12x10"},
		{"30px", "white-space:pre-wrap", `<E>YY<wbr> </> X`, "30x20 |0:@0YY |10:@0X"},
	})
}

// TestSpaceAfterIndentThatOverflowsPositions starts a line with an indent that
// is wider than the line, and a space: the line has overflowed before its
// first result, where handleText asks for the opportunity before the text.
// The wants are louis14's own: they have not been measured in Chrome. See
// TestTextIndentWiderThanTheRoom for such an indent beside a float.
func TestSpaceAfterIndentThatOverflowsPositions(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"100px", "text-indent:200px", `IXX`, "100x20 |10:@0XX"},
		{"100px", "text-indent:120px", `IXX YY`, "100x20 |10:@0XX@30YY"},
		{"100px", "text-indent:101px", `IIXX`, "100x20 |10:@0XX"},
		{"100px", "text-indent:200px;overflow-wrap:anywhere", `IXX`, "100x20 |10:@0XX"},
		{"100px", "text-indent:200px;white-space:break-spaces", ` XX`, "100x20 |10:@0XX"},
		// The space hangs, is in a span, is collapsed, or the indent fits.
		{"100px", "text-indent:200px;white-space:pre-wrap", ` XX`, "100x20 |10:@0XX"},
		{"100px", "text-indent:200px", `<span>IXX</>`, "100x20 |10:@0XX"},
		{"100px", "text-indent:200px", ` XX`, "100x10 |0:@200XX"},
		{"100px", "text-indent:100px", `IXX`, "100x20 |10:@0XX"},
	})
}

// TestWbrPositions checks that a line ends at a <wbr> as at any opportunity,
// in text that does not wrap too: it is a control item of its own
// (HandleControlItem's kZeroWidthSpace, core/layout/inline/
// line_breaker.cc:2976 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :3010 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestWbrPositions(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"20px", "white-space:nowrap", `XX<wbr>XX`, "20x20 |0:@0XX |10:@0XX"},
		{"30px", "white-space:nowrap", `XX<wbr><b>XX</b>`, "30x20 |0:@0XX |10:@0XX"},
		{"30px", "", `XX<wbr>XX`, "30x20 |0:@0XX |10:@0XX"},
		{"25px", "word-break:break-all", `XX<wbr>IX`, "25x20 |0:@0XX |10:@0X"},
		{"25px", "word-break:break-all", `XX<b><wbr>IX</b>`, "25x20 |0:@0XX |10:@0X"},
		{"45px", "", `XY<wbr> I<m></> Y`, "45x20 |0:@0XY |10:@0Y"},
		{"45px", "text-indent:15px", `Y<wbr> I<m></> Y`, "45x20 |0:@15Y |10:@0Y"},
		{"30px", "", `XXX<wbr>I<wbr>X`, "30x20 |0:@0XXX |10:@0X"},
	})
}

// TestHangingSpacesInAlignment checks that spaces that hang do not move or
// stretch the text they follow (LineInfo::WidthForAlignment and
// EndOffsetForJustify, core/layout/inline/line_info.h:157-158, :221 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :157-158, :215 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestHangingSpacesInAlignment(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"15px", "text-align:right", `<PW>X </> XYY`, "15x20 |0:@5X |10:@0XYY"},
		{"20px", "text-align:right", `XYI<n> </>X`, "20x20 |0:@0XY |10:@10X"},
		{"30px", "text-align:right", `YYIXX`, "30x20 |0:@10YY |10:@10XX"},
		{"40px", "text-align:right", `YI`, "40x10 |0:@30Y"},
		{"40px", "text-align:right", `YI<br>YY`, "40x20 |0:@30Y |10:@20YY"},
		{"40px", "text-align:right", `YYI XX`, "40x20 |0:@20YY |10:@20XX"},
		{"40px", "text-align:center", `XX YYI XX`, "40x30 |0:@10XX |10:@10YY |20:@10XX"},
		{"40px", "text-align:center", `YYIXX`, "40x20 |0:@10YY |10:@10XX"},
		{"35px", "text-align:center", `<PW>XX   </>X`, "35x20 |0:@8XX |10:@13X"},
		{"40px", "text-align:justify", `X XI XXX`, "40x20 |0:@0X@30X |10:@0XXX"},
		{"50px", "text-align:justify;white-space:pre-wrap", `X X XX  XXXX X`, "50x40 |0:@0X@40X |10:@0XX |20:@0XXXX |30:@0X"},
		{"60px", "text-align:justify;direction:rtl;white-space:pre-wrap", `X XX   XXXX X`, "60x20 |0:@0X@40XX |10:@0XXXX@50X"},
		{"30px", "direction:rtl", `YIXX`, "30x20 |0:@20Y |10:@10XX"},
		{"40px", "direction:rtl", `YI <b>XX</b>X`, "40x20 |0:@30Y |10:@10XXX"},
		{"50px", "direction:rtl", `YXI XX`, "50x20 |0:@30YX |10:@30XX"},
		{"50px", "direction:rtl;white-space:pre-wrap", `XXXX<b>  </b>X`, "50x20 |0:@10XXXX |10:@40X"},
		{"50px", "direction:rtl;white-space:pre-wrap", `XX XX  X`, "50x20 |0:@0XX@30XX |10:@40X"},
		{"60px", "white-space:pre-wrap;text-align:center", `XXX&shy; YYYY`, "60x20 |0:@10XXX~ |10:@10YYYY"},
		{"50px", "white-space:pre-wrap;text-align:right", `XXXX&shy; YYYY`, "50x20 |0:@0XXXX~ |10:@10YYYY"},
		{"60px", "white-space:pre-wrap;direction:rtl", `XXX&shy; YYYY`, "60x20 |0:@20XXX~ |10:@20YYYY"},
		{"min-content", "white-space:pre-wrap", `XXX&shy; X`, "40x20 |0:@0XXX~ |10:@0X"},
		{"min-content", "white-space:pre-wrap;word-break:break-all", `X&shy;X X`, "20x20 |0:@0XX |10:@0X"},
	})
}

// TestInlineEdgesAfterBidiReorder checks which side of its text the padding of
// an inline box is on when the line is reordered (UpdateAfterReorder,
// core/layout/inline/inline_box_state.cc:690-722 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :702-734 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestInlineEdgesAfterBidiReorder(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"30px", "direction:rtl", `X<E> </>YY`, "30x20 |0:@20X |10:@10YY"},
		{"50px", "direction:rtl", `X<E> </>YYY`, "50x20 |0:@40X |10:@20YYY"},
		{"50px", "direction:rtl", `<E>X<E> </>YY</>`, "50x20 |0:@34X |10:@30YY"},
		{"50px", "direction:rtl", `<S>YI</>XXYY`, "50x20 |0:@40Y |10:@10XXYY"},
		{"60px", "direction:rtl", `X<S>Y</>XX`, "60x10 |0:@14X@30YXX"},
		{"60px", "direction:rtl", `<S>X</> <E>Y</>`, "60x10 |0:@24X@44Y"},
		{"80px", "", `<bdo dir=rtl>X<S>YY</>X</bdo>`, "80x10 |0:@0X@16YYX"},
		{"80px", "", `X<bdo dir=rtl>X<E>YY</>X</bdo>`, "80x10 |0:@0XXYY@46X"},
		{"80px", "direction:rtl", `X <S>YY XX</> Y`, "80x20 |0:@4X@30YY@60XX |10:@70Y"},
		{"60px", "direction:rtl;white-space:pre-wrap", `XX  <S>YY</>`, "60x20 |0:@40XX |10:@40YY"},
		{"90px", "", `<ruby><bdo dir=rtl><S>YX</></bdo><rt></rt></ruby>`, "90x10 |0:@6XY"},
		{"90px", "", `<ruby><bdo dir=rtl><E>YX</></bdo><rt></rt></ruby>`, "90x10 |0:@0XY"},
	})
}

// TestInlineEdgesBesideFloats checks the lines around forced breaks, floats
// and inline boxes with edges: a close tag stays on the line of the forced
// break before it (HandleForcedLineBreak, core/layout/inline/
// line_breaker.cc:2856-2940 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :2892-2976 @ feb46ee808abee961e9321277b70b55697d3f8ad), floats before the first content take part in the
// line's opportunity (PositionLeadingFloats, inline_layout_algorithm.cc:1732 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1745 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and an edge that takes the line
// back within its width undoes its overflow.
func TestInlineEdgesBesideFloats(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"30px", "", `<m></><FL>XX`, "30x10 |0:@30XX"},
		{"30px", "", `<br><m></><FL>XX`, "30x20 |10:@30XX"},
		{"30px", "", `<m><br> </>XX`, "30x20 |10:@0XX"},
		{"45px", "", `<E><br> </><FL>YXX`, "45x30 |20:@0YXX"},
		{"40px", "", `<LR><E>X<C><br></>`, "40x10 |0:@10X"},
		{"45px", "", `A<br><E> </><FL>XXX`, "45x20 |0:@0A |10:@26XXX"},
		{"73px", "", `<C><m><br>Y<FL>XXX<br></>`, "73x20 |10:@30YXXX"},
		{"73px", "", `<LD><E>XX YY<F3><br></>`, "73x10 |0:@20XX@50YY"},
		{"73px", "", `<LR><E>XX YY<F3><br></>`, "73x20 |0:@10XX |10:@0YY"},
		{"90px", "", `<LD>X YY<E> XXX<B><F3><br></></>`, "90x20 |0:@20X@40YY |10:@20XXX"},
		{"90px", "", `<RD><m>X<FL><m> X</><br></>`, "90x10 |0:@25X@50X"},
		{"min-content", "", `<RD><FL><B><br></>`, "25x22"},
		{"max-content", "white-space:nowrap", `<wbr>Y<M-8>X</>`, "12x10 |0:@0YX"},
		{"90px", "", `<ib 60></><M-8><ib 35></></>`, "90x12"},
	})
}

// TestHyphenatedSpacesOverflow checks that text with hyphenation whose spaces
// have no break opportunity in or right after them overflows the line instead
// of hanging them (word_end in ShapingLineBreaker::Hyphenate, platform/fonts/
// shaping/shaping_line_breaker.cc:142-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :145-175 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestHyphenatedSpacesOverflow(t *testing.T) {
	const style = "hyphens:auto;white-space:pre-wrap"
	checkLinePositions(t, []linePositionCase{
		{"20px", style, `XXI<b>!Y</b>`, "20x10 |0:@0XX@30!Y"},
		{"10px", style, `XX<b>I</b>!Y`, "10x10 |0:@0XX@30!Y"},
		{"30px", style, `XX<b>II</b>! Y`, "30x20 |0:@0XX@40! |10:@0Y"},
		{"30px", style, `XX<b>I</b> <b>I!Y</b>`, "30x20 |0:@0XX |10:@10!Y"},
	})
}

// TestHyphenatedSpacesHang checks that spaces after a word that text with
// hyphenation can break after hang, and end the line, also across inline boxes
// and beside floats (HandleOverflow, core/layout/inline/line_breaker.cc:
// 4069-4295 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4138-4364 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestHyphenatedSpacesHang(t *testing.T) {
	const preWrap = "hyphens:auto;white-space:pre-wrap"
	checkLinePositions(t, []linePositionCase{
		{"10px", "hyphens:auto", `XXI<n> X</>`, "10x20 |0:@0XX |10:@0X"},
		{"40px", "hyphens:auto", `XXI<n> X</>`, "40x20 |0:@0XX |10:@0X"},
		{"10px", preWrap, `XX <n> X</>`, "10x20 |0:@0XX |10:@0X"},
		{"35px", preWrap, `日日 <b> </b> X`, "35x20 |0:@0日日 |10:@0X"},
		{"40px", preWrap, `日日<b> </b> <b> </b>X`, "40x20 |0:@0日日 |10:@0X"},
		{"35px", preWrap, `XX<b> </b> IX`, "35x20 |0:@0XX |10:@10X"},
		{"35px", preWrap + ";overflow-wrap:anywhere", `XX<b> </b> IX`, "35x20 |0:@0XX |10:@0X"},
	})
}

// TestBreakAfterCloseTagBeforeSpace checks that a line can break between a
// close tag and the space after it, but not before spaces that end it or that
// start it (HandleCloseTag, core/layout/inline/line_breaker.cc:4046-4060 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4115-4129 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestBreakAfterCloseTagBeforeSpace(t *testing.T) {
	const q = `<span style="float:left">q</>`
	checkLinePositions(t, []linePositionCase{
		{"45px", "hyphens:auto", `日日<b> X</b>` + q + `<b> </b>XX`, "45x20 |0:@0日日@30X |10:@0qXX"},
		{"30px", "", `日日<b> </b><b> </b>`, "30x10 |0:@0日日"},
		{"40px", "", `日日<b></b>  <b></b><b>  </b><b></b>`, "40x10 |0:@0日日"},
		{"10px", "", `日日<b>  </b><b>  </b>I<b>  </b>I`, "10x20 |0:@0日 |10:@0日"},
		{"30px", "", `<m>X YYX</>` + q + `<br>`, "30x20 |0:@5X |10:@0YYX |20:@0q"},
		{"35px", "", `<b style="padding:0 4px">` + q + `</b> XY`, "35x10 |0:@0q@18XY"},
		{"40px", "overflow-wrap:anywhere", `<b><b>XX</b></b><b style="margin:0 9px">` + q + ` XXX</b>`, "40x20 |0:@0qXX |10:@0XXX"},
		// The control at the end of an embedding comes before the space.
		{"50px", "", `<span style="direction:rtl;unicode-bidi:embed">XX<b>-X</b></><n> </>X`, "50x20 |0:@0XX- |10:@0X@20X"},
		{"50px", "", `<span style="direction:rtl;unicode-bidi:embed">XX<b>-X</b></> X`, "50x20 |0:@0XX-X |10:@0X"},
	})
}

// TestOverflowBeforeRubyColumn checks that a line whose content is too wide
// already ends at an earlier opportunity when a ruby follows, and not before
// the ruby (HandleOverflowIfNeeded in HandleRuby, core/layout/inline/
// line_breaker.cc:3480 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3531 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestOverflowBeforeRubyColumn(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"30px", "word-break:break-all", `<span style="padding-right:10px">XX</><span style="padding-left:10px"> </><ruby>YYY<rt style="font-size:10px">ZZZ</rt></ruby>`, "30x40 |0:@0X |10:@0X |20:@0ZZZ |30:@0YYY"},
	})
}

// TestOverflowAfterEmptyRubyColumn checks that text that does not wrap stays on
// the line of the empty ruby column before it, also where the line starts at the
// column, and that text that wraps takes
// the column to its line (CanBreakAfterRubyColumn, core/layout/inline/
// line_breaker.cc:3640-3665 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :3697-3722 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestOverflowAfterEmptyRubyColumn(t *testing.T) {
	const nowrap = "white-space:nowrap"
	checkLinePositions(t, []linePositionCase{
		{"45px", nowrap, `<ruby><rt></rt></ruby>YYYYY ZZ`, "45x10 |0:@0YYYYY@60ZZ"},
		{"45px", nowrap, `<br><ruby><rt></rt></ruby><b>YYYYY</b>`, "45x20 |10:@0YYYYY"},
		{"30px", "", `AA <ruby><rt></rt></ruby>XXXX`, "30x20 |0:@0AA |10:@0XXXX"},
		{"30px", "", `<ruby>A<rt></rt></ruby> <ruby><rt></rt></ruby>XXXX`, "30x20 |0:@0A |10:@0XXXX"},
		{"30px", "", `<ruby><rt></rt></ruby>XXXX`, "30x10 |0:@0XXXX"},
		{"30px", "", `AA<br><ruby><rt></rt></ruby><b>XXXX</b> Y`, "30x30 |0:@0AA |10:@0XXXX |20:@0Y"},
		{"45px", "direction:rtl", `<ruby><rt></rt></ruby>&nbsp;YYYYY ZZ`, "45x20 |0:@-15YYYYY |10:@25ZZ"},
	})
}

// TestRubyColumnBeforeCloseTag checks that a line ends after a ruby column whose
// inline box's end edge does not fit, and that a column whose start edge begins
// the line stays with it: the end of the column is a result between it and the
// close tag, so its opportunity stays with it (HandleCloseTag and BreakLine,
// core/layout/inline/line_breaker.cc:4039-4045 and :1092-1097 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4108-4114 and :1107-1112 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestRubyColumnBeforeCloseTag(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"40px", "", `XX <span style="padding-right:26px"><ruby>P<rt></rt></ruby></>`, "40x10 |0:@0XX@30P"},
		{"40px", "", `<ib 20></><E><ruby>PP<rt></rt></ruby></>`, "40x12 |2:@20PP"},
		{"40px", "overflow-wrap:anywhere", `XX<E><ruby>PP<rt></rt></ruby></> Z`, "40x20 |0:@0XXPP |10:@0Z"},
		{"20px", "", `<S><ruby>PP<rt></rt></ruby></>`, "20x10 |0:@6PP"},
		{"min-content", "", `<S><ruby>PP<rt></rt></ruby></>`, "26x10 |0:@6PP"},
		{"min-content", "", `XX <S><ruby>PP<rt></rt></ruby></>`, "26x20 |0:@0XX |10:@6PP"},
		{"40px", "", `<FL><S><ruby>PP<rt></rt></ruby><ruby><rt></rt></ruby></> Z`, "40x30 |10:@6PP |20:@0Z"},
		{"40px", "", `<ib 20></><n><ruby>PP<rt></rt></ruby></><S></>`, "40x12 |2:@20PP"},
	})
}

// TestPaddingAfterEmptyRubyColumn checks that a line does not break after a ruby
// column with an empty base, which has no character to break after, unless the
// text ends there (CanBreakAfterRubyColumn, core/layout/inline/
// line_breaker.cc:3640-3665 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :3697-3722 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestPaddingAfterEmptyRubyColumn(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"50px", "", `XX XX<ruby><rt></rt></ruby><S></>`, "50x10 |0:@0XX@30XX"},
		{"20px", "", `<ib 20></><ruby><rt></rt></ruby><S></>`, "20x12"},
		{"40px", "", `<ruby><ruby>X </ruby><rt></rt></ruby><ruby><rt>a</rt></ruby>YXX`, "40x15 |0:@20a |5:@0X@25YXX"},
	})
}

// TestCloseTagTurnsWrappingOn checks that a line can break at the close tag that
// ends text that does not wrap, but not after a space or where the line's text
// starts (HandleCloseTag, core/layout/inline/line_breaker.cc:4061-4062 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4130-4131 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestCloseTagTurnsWrappingOn(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"30px", "", `<n><FL>X<S></></>`, "30x20 |10:@0X"},
		{"30px", "", `<n><FL>X<S></></> Y`, "30x30 |10:@0X |20:@0Y"},
		{"40px", "", `XXX-<S><n><FL></>XX YY</>`, "40x30 |0:@0XXX- |10:@26XX |20:@0YY"},
		{"40px", "", `<FL><S><n><FL></>XXX</>`, "40x20 |10:@26XXX"},
		{"50px", "", `XXX <S><n><FL></>XXX</>`, "50x20 |0:@0XXX |10:@26XXX"},
	})
}

// TestOverflowAtSoftHyphen checks that text with a soft hyphen moves below the
// floats it does not fit beside, is broken at any character where overflow-wrap
// allows it, and ends at its soft hyphen where its inline box's end edge does
// not fit (HandleOverflow, core/layout/inline/line_breaker.cc:4069-4295 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4138-4364 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestOverflowAtSoftHyphen(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"40px", "", `<FL>YY&shy;YYY`, "40x30 |10:@0YY~ |20:@0YYY"},
		{"50px", "", `<FL>YYY&shy;YYYY YY`, "50x40 |10:@0YYY~ |20:@0YYYY |30:@0YY"},
		{"50px", "", `<FL><E>YYY&shy;YY</>`, "50x30 |10:@0YYY~ |20:@0YY"},
		{"50px", "", `<E>YYY&shy;YY</> Z`, "50x20 |0:@0YYY~ |10:@0YY@36Z"},
		{"40px", "", `<S>XXY&shy;YY</>`, "40x20 |0:@6XXY~ |10:@0YY"},
		{"40px", "overflow-wrap:anywhere", `XX<span>YYYY&shy;YY</>`, "40x20 |0:@0XXYY |10:@0YYYY"},
		{"20px", "", `<ruby><rt></rt></ruby>XXXX&shy;YY`, "20x20 |0:@0XXXX~ |10:@0YY"},
		{"30px", "", `<FL>X&shy;Y<b>XX</b>`, "30x30 |10:@0X~ |20:@0YXX"},
		{"30px", "", `<FL>X&shy;Y<S>!</>`, "30x30 |10:@0X~ |20:@0Y@16!"},
		{"90px", "", `<ruby><ruby>X<E>!</>XX !</ruby><rt></rt></ruby>XXX&shy;`, "90x20 |0:@0X!@26XX@56! |10:@0XXX"},
	})
}

// TestSoftHyphenAtTextEnd checks that text that overflows at a soft hyphen the
// block or a forced break follows is not hyphenated (BreakLine and
// HandleForcedLineBreak, core/layout/inline/line_breaker.cc:1035-1037 and
// 2933-2935 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1050-1052 and
// :2969-2971 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159), but the
// min-content width counts its hyphen.
func TestSoftHyphenAtTextEnd(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"1px", "", `x<ruby>a&shy;</ruby>`, "1x10 |0:@0xa"},
		{"1px", "", `xa&shy;`, "1x10 |0:@0xa"},
		{"20px", "", `XXX&shy; `, "20x10 |0:@0XXX"},
		{"20px", "", `XXX&shy;<b> </b>`, "20x10 |0:@0XXX"},
		{"20px", "", `XXX&shy;<bdi></bdi>`, "20x10 |0:@0XXX"},
		{"20px", "", `XX XXX&shy;<b> </b>`, "20x20 |0:@0XX |10:@0XXX"},
		{"20px", "", `<FL>XXX&shy;`, "20x20 |10:@0XXX"},
		{"20px", "", `XXX&shy;YYY&shy;`, "20x20 |0:@0XXX~ |10:@0YYY"},
		{"20px", "", `xab&shy;<br>X`, "20x20 |0:@0xab |10:@0X"},
		{"20px", "white-space:pre-line", `xab&shy;&#10;X`, "20x20 |0:@0xab |10:@0X"},
		{"20px", "", `XXX&shy; &shy; `, "20x20 |0:@0XXX~"},
		// The line may end after the text, past the controls of the ruby
		// column (CanBreakAfter, :1238-1263 @ feb46ee8), so it ends before
		// the column, with the hyphen (40px of overflow in Chrome 159).
		{"20px", "", `XXX&shy;<ruby></ruby>`, "20x10 |0:@0XXX~"},
		{"20px", "", `XXX&shy;<ruby><rt></rt></ruby>`, "20x20 |0:@0XXX~"},
		{"min-content", "", `XXX&shy;<b></b>`, "40x10 |0:@0XXX"},
		{"min-content", "", `XX&shy;<b>X</b>`, "30x10 |0:@0XXX"},
		// Beside text of the same font, which it is measured with.
		{"min-content", "", `<n>X XX</>XXX&shy;`, "80x10 |0:@0X@20XXXXX"},
		{"min-content", "", `<n>X XX</>&shy;X`, "50x10 |0:@0X@20XXX"},
	})
}

// TestMinContentWordsBesideEmptyText checks that text sized as its widest word
// keeps that size beside text of the same font that takes no width
// (HandleTextForFastMinContent, core/layout/inline/line_breaker.cc:1884-2073 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestMinContentWordsBesideEmptyText(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"min-content", "", `<n>&zwnj;</>XX YYY<br>X`, "30x30 |0:@0\u200cXX |10:@0YYY |20:@0X"},
	})
}

// TestTabStopsAfterText checks that the stops of a tab are measured from the
// start of the line, not of the text it is in, when a line is broken
// (HandleControlItem, core/layout/inline/line_breaker.cc:2966-2972 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3000-3007 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestTabStopsAfterText(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"60px", "white-space:pre-wrap", `X &#9; Y`, "60x20 |0:@0X |10:@0Y"},
		{"60px", "white-space:break-spaces", `&#9;X`, "60x20 |10:@0X"},
		{"60px", "white-space:break-spaces", `XX&#9;<b>XX</b>`, "60x20 |0:@0XX |10:@0XX"},
		{"60px", "white-space:break-spaces", `XX&#9;<ruby>XX<rt></rt></ruby>`, "60x20 |0:@0XX |10:@0XX"},
		{"60px", "white-space:pre-wrap;word-break:break-all", `X&#9;Y&#9;Z`, "60x30 |0:@0X |10:@0Y |20:@0Z"},
		{"60px", "white-space:break-spaces;overflow-wrap:anywhere", `X&#9;Y&#9;Z`, "60x50 |0:@0X |20:@0Y |40:@0Z"},
		{"60px", "white-space:pre-wrap;tab-size:4;text-align:right", `XX&#9;Y&#9;ZZZ`, "60x20 |0:@10XX@50Y |10:@30ZZZ"},
		{"60px", "white-space:pre-wrap;tab-size:4;text-align:justify", `&#9;XX&#9;XXY`, "60x20 |0:@40XX |10:@0XXY"},
		{"45px", "white-space:pre-wrap;tab-size:4", `&#9;Y&#9;<b> </b>X`, "45x30 |10:@0Y |20:@0X"},
	})
}

// TestAnnotationsBesideFloats checks that a line with annotations goes on to
// the next layout opportunity when it is taller with them than the one beside
// the floats, so that they do not reach into a float (InlineLayoutAlgorithm::
// Layout, inline/inline_layout_algorithm.cc:1412-1433 and :1470-1477 @
// feb46ee8).
func TestAnnotationsBesideFloats(t *testing.T) {
	const floats = `<div style="float:left;width:50px;height:%dpx"></div><div style="float:left;clear:left;width:100px;height:50px"></div>`
	for _, c := range []struct {
		floatHeight          int
		style, content, want string // want is where the base is
	}{
		{12, "", `<ruby>XX<rt>x</rt></ruby>`, "|5:@100XX"},
		{12, "", `<ruby style="ruby-position:under">XX<rt>x</rt></ruby>`, "|0:@100XX"},
		{15, "", `<ruby>XX<rt>x</rt></ruby>`, "|5:@50XX"},
		{22, "line-height:2", `<ruby>XX<rt>x</rt></ruby>`, "|5:@50XX"},
		{12, "", `<span style="text-emphasis:filled dot">XX</span> XX`, "|5:@100XX@130XX"},
	} {
		page := ahemBlockPage("width:200px;"+c.style, fmt.Sprintf(floats, c.floatHeight)+c.content)
		if got := describeLayout(t, page, linePositions); !strings.Contains(got, c.want) {
			t.Errorf("%s %s after a float %d high:\n got %s\nwant %s", c.content, c.style, c.floatHeight, got, c.want)
		}
	}
}

// TestLayoutOpportunitiesBetweenFloats checks which floats close off a layout
// opportunity a line can be broken in: ones that narrow it, and take up inline
// space at all (ExclusionSpaceInternal::DerivedGeometry::Add, exclusions/
// exclusion_space.cc:348-600 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome
// 159; :330-582 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLayoutOpportunitiesBetweenFloats(t *testing.T) {
	float := func(style string) string { return `<i style="float:` + style + `"></i>` }
	const back = "right;clear:both;margin-top:-5px;width:30px;height:"
	wide := float("left;width:60px;height:15px")
	checkLinePositions(t, []linePositionCase{
		{"50px", "", wide + float(back+"0") + `Y X`, "50x25 |15:@0Y@20X"},
		{"50px", "", wide + float(back+"0") + `<br>Y X`, "50x35 |25:@0Y@20X"},
		{"50px", "", wide + float(back+"2px") + `<br>Y X`, "50x35 |25:@0Y@20X"},
		{"50px", "", wide + float(back+"9px") + `<br>Y X`, "50x35 |25:@0Y@20X"},
		{"50px", "", wide + float("left;clear:both;margin-top:-5px;width:30px;height:0") + `<br>Y X`, "50x25 |15:@0Y@20X"},
		{"100px", "", float("left;width:60px;height:10px") + float("left;width:0;height:20px") + `XXXXXX`, "100x20 |10:@0XXXXXX"},
		// The second float leaves less room than the first at every offset.
		{"100px", "", float("left;width:50px;height:20px") + float("left;clear:left;width:60px;height:20px") + `XXXXXX`, "100x50 |40:@0XXXXXX"},
		// The first opportunity has no block or inline size.
		{"0px", "", float("left;width:20px;height:10px") + `XX XX`, "0x20 |0:@20XX |10:@0XX"},
	})
}

// TestFirstLineHeightBesideFloats checks that a line goes on to the next
// layout opportunity by its height in the first-line style (the box states of
// InlineLayoutAlgorithm::CreateLine have the line's style, inline/
// inline_layout_algorithm.cc:1330-1361 and :1399-1420 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1343-1374 and :1412-1433 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestFirstLineHeightBesideFloats(t *testing.T) {
	const (
		floats200 = `<i style="float:left;width:50px;height:20px"></i><i style="float:left;clear:left;width:190px;height:100px"></i>`
		floats100 = `<i style="float:left;width:50px;height:20px"></i><i style="float:left;clear:left;width:90px;height:100px"></i>`
		floats2   = `<i style="float:left;width:50px;height:20px"></i><i style="float:left;clear:left;width:60px;height:20px"></i>`
	)
	block := func(style, firstLine, floats, content string) string {
		return `<style>.g{` + style + `}.g::first-line{` + firstLine + `}</style>` + floats + `<div class=g>` + content + `</div>`
	}
	checkLinePositions(t, []linePositionCase{
		{"200px", "", block("line-height:40px", "line-height:10px", floats200, `XX YY`), "200x10 |0:@50XX@80YY"},
		{"200px", "", block("font-size:20px;line-height:2", "font-size:10px;line-height:1", floats200, `XX YY`), "200x10 |0:@50XX@80YY"},
		{"200px", "", block("line-height:40px", "line-height:10px", floats200, `XX <span>YY</span>`), "200x10 |0:@50XX@80YY"},
		{"100px", "", block("line-height:40px", "line-height:10px", floats100, `XX <span>YYYY</span> ZZ`), "100x160 |0:@50XX |135:@0YYYY@50ZZ"},
		{"100px", "", block("line-height:40px", "line-height:10px", floats100, `<span>XX YYYY</span> ZZ`), "100x160 |0:@50XX |135:@0YYYY@50ZZ"},
		{"200px", "", block("line-height:10px", "line-height:40px", floats200, `XX YY`), "200x160 |135:@0XX@30YY"},
		{"200px", "", block("line-height:10px", "line-height:20px", floats200, `<span style="line-height:40px">XX</span> YY`), "200x160 |135:@0XX@30YY"},
		{"200px", "", block("line-height:40px", "line-height:10px", floats200, `XX <span style="line-height:40px">YY</span>`), "200x160 |135:@0XX@30YY"},
		{"100px", "", block("line-height:10px", "line-height:30px", floats2, `XX <span>YY</span> ZZ`), "100x50 |10:@60XX |30:@60YY |40:@0ZZ"},
	})
}

// TestPlaintextLines checks that a line whose own base direction is not its
// container's (LineBreaker::ComputeBaseDirection, inline/line_breaker.cc:
// 641-675 @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159; the
// paragraph's bidi levels @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) hangs its
// spaces, indents its text and places its out-of-flow boxes in that direction
// (AdjustLineOffsetForHanging, inline/inline_layout_algorithm.cc:315-323, the
// text-indent :492-493 and PlaceOutOfFlowObjects :804 @ feb46ee8).
func TestPlaintextLines(t *testing.T) {
	const (
		ltr     = "unicode-bidi:plaintext;"
		rtl     = "direction:rtl;" + ltr
		preWrap = "white-space:pre-wrap;"
		abs     = `<i class=q style="position:absolute;width:5px;height:5px"></i>`
		block   = `<b class=q style="position:absolute;display:block;width:5px;height:5px"></b>`
	)
	checkLinePositions(t, []linePositionCase{
		{"40px", rtl + preWrap, `XX YY`, "40x20 |0:@0XX |10:@0YY"},
		{"40px", rtl + preWrap + "text-align:left", `XX YY`, "40x20 |0:@0XX |10:@0YY"},
		{"40px", rtl + preWrap + "text-align:center", `XX YY`, "40x20 |0:@10XX |10:@10YY"},
		{"40px", rtl + preWrap + "text-align:right", `XX YY`, "40x20 |0:@20XX |10:@20YY"},
		{"40px", rtl, `XXIYY`, "40x20 |0:@0XX |10:@0YY"},
		{"40px", rtl + preWrap, `XX YY<br>&rlm;XX YY`, "40x40 |0:@0XX |10:@0YY |20:@20XX |30:@20YY"},
		{"40px", rtl + preWrap, `&rlm;XX YY<br>XX YY`, "40x40 |0:@20XX |10:@20YY |20:@0XX |30:@0YY"},
		{"40px", ltr + preWrap, `&rlm;XX YY`, "40x20 |0:@20XX |10:@20YY"},
		{"40px", ltr + preWrap + "text-align:left", `&rlm;XX YY`, "40x20 |0:@0XX |10:@0YY"},
		{"40px", ltr + preWrap + "text-align:center", `&rlm;XX YY`, "40x20 |0:@10XX |10:@10YY"},
		{"40px", ltr, `&rlm;XXIYY`, "40x20 |0:@20XX |10:@20YY"},

		{"200px", rtl + "text-indent:10px", `XX YY`, "200x10 |0:@10XX@40YY"},
		{"200px", ltr + "text-indent:10px", `&rlm;XX YY`, "200x10 |0:@140XX@170YY"},
		{"200px", ltr + "text-indent:10px;text-align:center", `&rlm;XX YY`, "200x10 |0:@70XX@100YY"},
		{"200px", ltr + "text-indent:10px;text-align:left", `&rlm;XX YY`, "200x10 |0:@0XX@30YY"},
		{"200px", rtl + "text-indent:10px;text-align:right", `XX YY`, "200x10 |0:@150XX@180YY"},
		{"200px", "direction:rtl;text-indent:10px", `XX YY`, "200x10 |0:@140XX@170YY"},
		{"50px", rtl + "text-indent:10px", `XX YY`, "50x20 |0:@10XX |10:@0YY"},
		{"50px", ltr + "text-indent:10px", `&rlm;XX YY`, "50x20 |0:@20XX |10:@30YY"},
		{"60px", rtl + "text-indent:10px;text-align:justify", `X Y YYYY`, "60x20 |0:@10X@50Y |10:@0YYYY"},

		{"200px", rtl + "position:relative", `XX` + abs, "200x10 |0:@0XX [20,0,5,5]"},
		{"200px", ltr + "position:relative", `&rlm;XX` + abs, "200x10 |0:@180XX [175,0,5,5]"},
		{"200px", ltr + "position:relative", `&rlm;XX` + abs + `YY`, "200x10 |0:@160XXYY [180,0,5,5]"},
		{"200px", rtl + "position:relative", `XX` + block + `YY`, "200x10 |0:@0XXYY [195,10,5,5]"},
		{"200px", ltr + "position:relative", `&rlm;XX` + block + `YY`, "200x10 |0:@160XXYY [0,10,5,5]"},
	})
}

// TestOutOfFlowStaticPosition checks that an absolutely positioned inline
// without insets is where its line puts it: after the alignment, the indent and
// the floats, and on the edge its justify-self names (InlineLayoutAlgorithm::
// PlaceOutOfFlowObjects, inline/inline_layout_algorithm.cc:760 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :769 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159, and FragmentBuilder::
// AddOutOfFlowInlineChildCandidate, core/layout/fragment_builder.cc:545-590 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestOutOfFlowStaticPosition(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"200px", "position:relative;text-align:center", `XX<i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@90XX [110,0,5,5]"},
		{"200px", "position:relative;text-align:right", `XX<i class=q style="position:absolute;width:5px;height:5px"></i>YY`, "200x10 |0:@160XXYY [180,0,5,5]"},
		{"200px", "position:relative;text-align:right", `XX<br><i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@180XX [200,10,5,5]"},
		{"200px", "position:relative;text-indent:20px", `XX<i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@20XX [40,0,5,5]"},
		{"200px", "position:relative;", `<i style="float:left;width:20px;height:10px"></i>XX<i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@20XX [40,0,5,5]"},
		{"200px", "position:relative;", `<i style="float:left;width:20px;height:10px"></i><i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x0 [20,0,5,5]"},
		{"200px", "position:relative;direction:rtl;text-align:left", `XX<i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@0XX [-5,0,5,5]"},
		{"200px", "position:relative;direction:rtl;text-indent:20px", `&rlm;XX<i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@160XX [155,0,5,5]"},
		{"200px", "position:relative;direction:rtl;text-align:center", `&rlm;XX<i class=q style="position:absolute;width:5px;height:5px"></i>YY`, "200x10 |0:@80XXYY [100,0,5,5]"},
		{"200px", "position:relative;direction:rtl;unicode-bidi:plaintext", `<i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x0 [195,0,5,5]"},
		{"200px", "position:relative;direction:rtl;unicode-bidi:plaintext", `&rlm;XX<br><i class=q style="position:absolute;width:5px;height:5px"></i>`, "200x10 |0:@180XX [0,10,5,5]"},
		{"200px", "position:relative;text-align:center", `XX<i class=q style="position:absolute;width:5px;height:5px;justify-self:center"></i>YY`, "200x10 |0:@80XXYY [98,0,5,5]"},
		{"200px", "position:relative;direction:rtl;text-align:center", `&rlm;XX<i class=q style="position:absolute;width:5px;height:5px;justify-self:end"></i>YY`, "200x10 |0:@80XXYY [95,0,5,5]"},
		{"200px", "position:relative;direction:rtl;text-align:center", `&rlm;XX<i class=q style="position:absolute;width:5px;height:5px;justify-self:self-end;direction:ltr"></i>YY`, "200x10 |0:@80XXYY [95,0,5,5]"},
		{"200px", "position:relative;unicode-bidi:plaintext;text-align:center", `&rlm;XX<i class=q style="position:absolute;width:5px;height:5px;justify-self:self-start"></i>YY`, "200x10 |0:@80XXYY [100,0,5,5]"},
	})
}

// TestPlaintextLineInlineEdges checks that an inline box has the edges of its
// own direction, whatever the direction of its line and of its container
// (InlineLayoutStateStack::AddBoxData and BoxData::UpdateFragmentEdges, inline/
// inline_box_state.cc:595-600 and :837-853 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159, :583-588 and :825-841 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPlaintextLineInlineEdges(t *testing.T) {
	const (
		unevenEdges = "border:solid;border-width:0 3px 0 1px;padding:0 10px 0 4px;margin:0 5px 0 7px"

		ltr     = "unicode-bidi:plaintext"
		rtl     = "direction:rtl;" + ltr
		uneven  = `<span class=q style="` + unevenEdges + `">`
		borders = `<span class=q style="border:solid;border-width:0 3px 0 1px">`
	)
	checkLinePositions(t, []linePositionCase{
		{"200px", rtl, `<span class=q style="border:2px solid;padding:0 10px;margin:0 5px">XX</>`, "200x10 |0:@17XX [5,-2,44,14]"},
		{"200px", rtl, uneven + `XX</>`, "200x10 |0:@12XX [7,0,38,10]"},
		{"200px", ltr, uneven + `&rlm;XX</>`, "200x10 |0:@162XX [157,0,38,10]"},
		{"200px", ltr, uneven + `XX</>`, "200x10 |0:@12XX [7,0,38,10]"},
		{"200px", rtl, uneven + `&rlm;XX</>`, "200x10 |0:@162XX [157,0,38,10]"},
		{"200px", rtl, borders + `XX<br>&rlm;XX</>`, "200x20 |0:@0XX |10:@180XX [0,0,23,10] [179,10,21,10]"},
		{"200px", ltr, borders + `XX<br>&rlm;XX</>`, "200x20 |0:@1XX |10:@177XX [0,0,21,10] [177,10,23,10]"},
		{"200px", rtl, `XX ` + borders + `YY</> &rlm;ZZ`, "200x10 |0:@0XX@31YY@64ZZ [30,0,24,10]"},
		{"40px", ltr, borders + `&rlm;XX YY</>`, "40x20 |0:@20XX |10:@17YY [17,10,23,10] [19,0,21,10]"},
		{"40px", rtl, borders + `XX YY</>`, "40x20 |0:@0XX |10:@1YY [0,0,23,10] [0,10,21,10]"},

		{"50px", "", `A <span class=q style="direction:rtl;` + unevenEdges + `">XX YYYY ZZ</> B`, "50x50 |0:@0A |10:@0XX |20:@0YYYY |30:@12ZZ |40:@0B [0,10,33,10] [0,20,40,10] [7,30,25,10]"},
		{"50px", "direction:rtl", `A <span class=q style="direction:ltr;` + unevenEdges + `">XX YYYY ZZ</> B`, "50x50 |0:@40A |10:@30XX |20:@10YYYY |30:@12ZZ |40:@40B [10,20,40,10] [12,30,33,10] [25,10,25,10]"},
		{"50px", "", `A <span class=q style="direction:rtl;border:solid;border-width:0;border-inline-end-width:7px">XX YYYY ZZ</> B`, "50x30 |0:@0A@20XX |10:@0YYYY |20:@7ZZ@37B [0,10,40,10] [0,20,27,10] [20,0,20,10]"},
	})
}

// TestBreakSpacesInRTL checks that a space of break-spaces text that a line
// ends after is not a trailing space, which bidi would move to the end of the
// line (BreakText leaves trailing_whitespace_ kNone when it breaks inside the
// text, inline/line_breaker.cc:1778-1791 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1737-1750 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and SplitTrailingBidiPreservedSpace
// then returns, :2800-2803 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :2764-2767 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, Chrome 159).
func TestBreakSpacesInRTL(t *testing.T) {
	const style = "direction:rtl;white-space:break-spaces;"
	checkLinePositions(t, []linePositionCase{
		{"40px", style, `XX YY`, "40x20 |0:@10XX |10:@20YY"},
		{"40px", style, `XXIYY`, "40x20 |0:@10XX |10:@20YY"},
		{"40px", style, `XX  YY`, "40x20 |0:@0XX |10:@20YY"},
		{"40px", style, `XX   YY`, "40x20 |0:@0XX |10:@20YY"},
		{"40px", style, `XXX YY`, "40x20 |0:@0XXX |10:@20YY"},
		{"40px", style, `XXXX YY`, "40x20 |0:@-10XXXX |10:@20YY"},
		{"40px", "unicode-bidi:plaintext;white-space:break-spaces", `&rlm;XX YY`, "40x20 |0:@10XX |10:@20YY"},
		{"40px", style, `XX <span>YY</span>`, "40x20 |0:@20XX |10:@20YY"},
		{"40px", style, `<span>XX </span>YY`, "40x20 |0:@20XX |10:@20YY"},
		{"40px", style, `XX <br>YY`, "40x20 |0:@20XX |10:@20YY"},
		{"40px", style, `XX `, "40x10 |0:@20XX"},
		{"40px", style + "word-break:break-all", `XX YYYY`, "40x20 |0:@0XX@30Y |10:@10YYY"},
		{"40px", style + "line-break:anywhere", `XX  YYYY`, "40x20 |0:@20XX |10:@0YYYY"},
		{"40px", style + "overflow-wrap:anywhere", `XXXXX YY`, "40x20 |0:@0XXXX |10:@0X@20YY"},
		{"40px", style + "unicode-bidi:plaintext", `XX YY`, "40x20 |0:@0XX |10:@0YY"},
	})
}

// TestJustifiedSpaces checks which spaces a justified line widens: U+00A0 as
// U+0020, and U+3000 on both sides (JustificationContext::CheckOpportunity,
// platform/text/justification_opportunity.cc:39-133 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestJustifiedSpaces(t *testing.T) {
	const justify = "text-align:justify"
	checkLinePositions(t, []linePositionCase{
		{"60px", justify, `XIYXX YY`, "60x20 |0:@0X@30YXX |10:@0YY"},
		{"60px", justify, `XIY Z XXXX`, "60x20 |0:@0X@27Y@50Z |10:@0XXXX"},
		{"60px", justify, `XIIY XXXX`, "60x20 |0:@0X@50Y |10:@0XXXX"},
		{"60px", justify, `XI<span>Y</span> Z XXXX`, "60x20 |0:@0X@27Y@50Z |10:@0XXXX"},
		{"60px", justify + ";direction:rtl", `XIY Z XXXX`, "60x20 |0:@0X@27Y@50Z |10:@20XXXX"},
		{"60px", "text-align-last:justify", `XIY`, "60x10 |0:@0X@50Y"},
		{"60px", justify + ";white-space:pre-wrap", `XIY  XXXX`, "60x20 |0:@0X@50Y |10:@0XXXX"},
		{"60px", justify, `X&nbsp;Y XXXX`, "60x20 |0:@0X@50Y |10:@0XXXX"},
		{"60px", justify, `XIあ XXXX`, "60x20 |0:@0X@50あ |10:@0XXXX"},
		{"60px", justify, `X YI XXXX`, "60x20 |0:@0X@50Y |10:@0XXXX"},
		{"60px", justify, `XIY<br>ZZ`, "60x20 |0:@0X@20Y |10:@0ZZ"},
		{"40px", justify + ";direction:rtl;unicode-bidi:plaintext", `XIY YY YY`, "40x30 |0:@0X@30Y |10:@0YY |20:@0YY"},
		{"50px", justify + ";unicode-bidi:plaintext", `&rlm;XX Y YYY`, "50x20 |0:@0XX@40Y |10:@20YYY"},

		{"60px", justify + ";direction:rtl", `X IY ZZZZ`, "60x20 |0:@0X@43Y |10:@20ZZZZ"},
		{"60px", justify + ";direction:rtl", `XX YYYY`, "60x20 |0:@40XX |10:@20YYYY"},
		{"60px", justify + ";text-align-last:justify", `X Y<br>YYYY`, "60x20 |0:@0X@50Y |10:@0YYYY"},
		{"60px", justify, `<span style="direction:rtl;unicode-bidi:bidi-override">XX Y</> ZZZZ`, "60x20 |0:@0Y@40XX |10:@0ZZZZ"},
		{"60px", justify, `<span style="direction:rtl;unicode-bidi:bidi-override">XI Y</> ZZZZ`, "60x20 |0:@0Y@43X |10:@0ZZZZ"},
		{"60px", justify + ";text-indent:10px", `X Y ZZZZ`, "60x20 |0:@10X@50Y |10:@0ZZZZ"},
		{"100px", justify + ";position:relative", `X <i class=q style="position:absolute;width:5px;height:5px"></i>YY ZZZZZZZZ`, "100x20 |0:@0X@80YY |10:@0ZZZZZZZZ [80,0,5,5]"},
	})
}

// TestRubyColumnAtJustifiedLineEnd checks that the spaces before a ruby column
// that ends a line with spaces after it, or in it, hang as those spaces do, and
// that nothing of the column is justified: its items are opaque to white-space
// collapsing, so LineInfo::ComputeTrailingSpaceWidth goes on past it
// (core/layout/inline/line_info.cc:291-416 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestRubyColumnAtJustifiedLineEnd(t *testing.T) {
	const preWrap = "white-space:pre-wrap;text-align:"
	checkLinePositions(t, []linePositionCase{
		{"100px", preWrap + "justify", `X Y <ruby>XX<rt></rt></ruby> ZZZZZZ`, "100x20 |0:@0X@70Y@90XX |10:@0ZZZZZZ"},
		{"100px", preWrap + "justify", `X Y <span><ruby>XX<rt></rt></ruby></span> ZZZZZZ`, "100x20 |0:@0X@70Y@90XX |10:@0ZZZZZZ"},
		{"100px", "text-align:justify", `X Y <ruby>XXI<rt></rt></ruby>ZZZZZZ`, "100x20 |0:@0X@60Y@80XX |10:@0ZZZZZZ"},
		{"100px", "text-align:justify", `X Y <ruby>X XXI<rt></rt></ruby>ZZZZZZ`, "100x20 |0:@0X@40Y@60X@80XX |10:@0ZZZZZZ"},
		{"100px", preWrap + "justify", `X Y <ruby>XX <rt></rt></ruby>ZZZZZZ`, "100x20 |0:@0X@60Y@80XX |10:@0ZZZZZZ"},
		{"100px", preWrap + "justify", `X Y XX <ruby>X<rt></rt></ruby> <b>ZZZZZZ</b>`, "100x20 |0:@0X@35Y@70XX@100X |10:@0ZZZZZZ"},
		{"100px", preWrap + "justify", `<ruby>XX<rt></rt></ruby> ZZZZZZZZ`, "100x20 |0:@0XX |10:@0ZZZZZZZZ"},
		{"100px", preWrap + "justify", `<ruby>AAAAAAAA <rt></rt>XX B<rt></rt></ruby> ZZZZZZZZ`, "100x30 |0:@0AAAAAAAA |10:@0XX@30B |20:@0ZZZZZZZZ"},
		{"100px", "text-align:justify", `<ruby>AAAAAAAA <rt></rt>XX B&#x3000;<rt></rt></ruby>ZZZZZZZZ`, "100x30 |0:@0AAAAAAAA |10:@0XX@30B |20:@0ZZZZZZZZ"},
		{"100px", preWrap + "right", `X Y <ruby>XX<rt></rt></ruby> ZZZZZZ`, "100x20 |0:@50X@70Y@90XX |10:@40ZZZZZZ"},
		{"100px", preWrap + "center", `X Y <ruby>XX<rt></rt></ruby> ZZZZZZ`, "100x20 |0:@25X@45Y@65XX |10:@20ZZZZZZ"},
		{"100px", "text-align:right", `X Y <ruby>XXI<rt></rt></ruby>ZZZZZZ`, "100x20 |0:@40X@60Y@80XX |10:@40ZZZZZZ"},
		{"100px", "white-space:pre-wrap;text-align-last:justify", `<ruby>P Q<rt></rt></ruby><ruby>P <rt></rt></ruby><ruby><rt></rt></ruby>`, "100x10 |0:@0P@20QP"},
	})
}

// TestJustifiedRubyBase checks that the base of a ruby column in a justified
// line is justified with the line (SetupItemJustificationOpportunity and
// JustifyResults, core/layout/inline/justification_utils.cc:38-79 and :116-179
// @ feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159), and that in a
// right-to-left line its text is in visual order.
func TestJustifiedRubyBase(t *testing.T) {
	const justify, rtl = "text-align:justify", ";direction:rtl"
	checkLinePositions(t, []linePositionCase{
		{"113px", justify, `X <ruby>XX B<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@31XX@72B@103Y |10:@0ZZZZZZZZ"},
		{"113px", justify, `X <ruby>A <b>XX B</b><rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@23A@47XX@80B@103Y |10:@0ZZZZZZZZ"},
		{"113px", justify, `X <ruby><ruby>XX B<rt></rt></ruby> C<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@23XX@57B@80C@103Y |10:@0ZZZZZZZZ"},
		{"113px", justify, `X <ruby>IXXI<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@43XX@103Y |10:@0ZZZZZZZZ"},
		{"113px", justify + ";white-space:break-spaces", `X Y <ruby>XX <rt></rt></ruby> ZZZZZZZZ`, "113x20 |0:@0X@31Y@62XX |10:@0ZZZZZZZZ"},
		{"113px", justify + rtl, `X <ruby>XX B<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@31XX@72B@103Y |10:@33ZZZZZZZZ"},
		{"113px", justify + rtl, `X <ruby><b>XX</b> B<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@31XX@72B@103Y |10:@33ZZZZZZZZ"},
		{"113px", justify + rtl, `X <ruby>XXIB<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@28XX@75B@103Y |10:@33ZZZZZZZZ"},
		{"113px", justify + rtl, `X <ruby>XXI<rt></rt></ruby> Y ZZZZZZZZ`, "113x20 |0:@0X@73XX@103Y |10:@33ZZZZZZZZ"},
	})
}

// TestJustifiedTabBeforeSpace checks that what hangs at the end of a line is
// its last space, and nothing of the tab before that
// (LineInfo::ComputeTrailingSpaceWidth, core/layout/inline/line_info.cc:291-416
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestJustifiedTabBeforeSpace(t *testing.T) {
	const style = "white-space:pre-wrap;text-align:justify"
	checkLinePositions(t, []linePositionCase{
		{"100px", style, `XXX&#9;B <b>CC</b>`, "100x20 |0:@0XXX@90B |10:@0CC"},
		{"300px", style, `XXX&#9;B <b>ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ</b>`, "300x20 |0:@0XXX@290B |10:@0ZZZZZZZZZZZZZZZZZZZZZZZZZZZZZZ"},
	})
}

// TestJustifiedTabAndHyphen checks that the hyphen a line ends in is not part
// of the text whose tabs share what the rest of the text leaves. The tabs here
// are as wide as a character.
func TestJustifiedTabAndHyphen(t *testing.T) {
	const style = "text-align:justify;white-space:pre-wrap"
	checkLinePositions(t, []linePositionCase{
		{"200px", style, `X Y XXX&#9;Z XX&shy;ZZZZZZZZZZZZZZZZZZZZ`, "200x20 |0:@0X@38Y@75XXX@133Z@170XX~ |10:@0ZZZZZZZZZZZZZZZZZZZZ"},
		{"200px", style + ";tab-size:1", `X Y&#9;Z&#9;XX&shy;ZZZZZZZZZZZZZZZZZZZZ`, "200x20 |0:@0X@57Y@113Z@170XX~ |10:@0ZZZZZZZZZZZZZZZZZZZZ"},
		{"200px", style + ";tab-size:1", `XIY&#9;Z&#9;XX&shy;ZZZZZZZZZZZZZZZZZZZZ`, "200x20 |0:@0X@75Y@123Z@170XX~ |10:@0ZZZZZZZZZZZZZZZZZZZZ"},
		{"200px", style + ";tab-size:1", `X Y&#9;<b>Z&#9;XX&shy;ZZZZZZZZZZZZZZZZZZZZ</b>`, "200x20 |0:@0X@57Y@113Z@170XX~ |10:@0ZZZZZZZZZZZZZZZZZZZZ"},
	})
}

// TestJustifiedInvalidUTF8 checks that a byte that is not UTF-8 in justified
// text is laid out as the U+FFFD it is shown as, though it is shorter.
func TestJustifiedInvalidUTF8(t *testing.T) {
	const content = "X \xe9\xe9\xe9 Y ZZZZ"
	for _, style := range []string{
		"width:80px",
		"height:80px;writing-mode:vertical-rl",
		"height:80px;writing-mode:vertical-rl;text-orientation:upright",
	} {
		style += ";white-space:pre-wrap;text-align:justify"
		got := describeLayout(t, ahemBlockPage(style, content), linePositions)
		want := describeLayout(t, ahemBlockPage(style, strings.ReplaceAll(content, "\xe9", "\uFFFD")), linePositions)
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", style, got, want)
		}
	}
}

// TestTrailingSpacesBesideBidiControls checks that a bidi control between the
// line's content and spaces that hang does not end the line, and that the
// spaces end it before the text after them (HandleBidiControlItem, core/
// layout/inline/line_breaker.cc:3035-3080 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159, :3000 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTrailingSpacesBesideBidiControls(t *testing.T) {
	const (
		oof     = `<i style="position:absolute"></i>`
		isolate = `<span style="unicode-bidi:isolate">`
	)
	checkLinePositions(t, []linePositionCase{
		{"50px", "", `XXXXXX<B>` + oof + isolate + ` </></>`, "50x10 |0:@0XXXXXX"},
		{"50px", "", `XXXXX<B>` + oof + isolate + ` </></>`, "50x10 |0:@0XXXXX"},
		{"50px", "", `XXXXX<B>` + oof + `<span style="unicode-bidi:embed"> </></>`, "50x10 |0:@0XXXXX"},
		{"50px", "", `XXXXX<B>` + oof + `<span style="unicode-bidi:bidi-override"> </></>`, "50x10 |0:@0XXXXX"},
		{"50px", "", `XXXXX<B>` + isolate + oof + ` </></>`, "50x10 |0:@0XXXXX"},
		{"50px", "", `XXXXX<B>` + oof + isolate + ` Y</></>`, "50x20 |0:@0XXXXX |10:@0Y"},
		{"50px", "", `XXXXX<B>` + isolate + ` </></>`, "50x10 |0:@0XXXXX"},
		{"50px", "", `XXXXX <B>` + oof + isolate + `Y</></>`, "50x20 |0:@0XXXXX |10:@4Y"},

		{"30px", "direction:rtl", `XX<span style="border-right:6px solid"><span style="direction:rtl;unicode-bidi:embed"> YY</></>`, "30x20 |0:@4XX |10:@10YY"},
		{"30px", "", `XX<span style="border-left:12px solid">` + isolate + ` YY</></>`, "30x20 |0:@0XX |10:@0YY"},
		{"30px", "", `XX<span style="border-left:12px solid"><span> YY</></>`, "30x20 |0:@0XX |10:@12YY"},
		{"30px", "", `XX<span style="border-left:6px solid">` + isolate + ` YY</></>`, "30x20 |0:@0XX |10:@0YY"},

		{"30px", "direction:rtl", `XX<span style="border-right:6px solid"><span style="direction:ltr;unicode-bidi:embed"> YY</></>`, "30x20 |0:@4XX |10:@10YY"},
		{"30px", "direction:rtl", `XX<span style="border-right:6px solid"><span style="unicode-bidi:isolate"> YY</></>`, "30x20 |0:@10XX |10:@10YY"},
		{"30px", "direction:rtl", `XX<span style="border-right:6px solid"><span> YY</></>`, "30x20 |0:@10XX |10:@10YY"},
		{"30px", "direction:rtl", `XX<span style="direction:rtl;unicode-bidi:embed;border-right:6px solid"> </>YY`, "30x20 |0:@4XX |10:@10YY"},
		{"30px", "direction:rtl", `XX<span style="direction:rtl;unicode-bidi:embed;border-right:6px solid"> YY</>`, "30x20 |0:@10XX |10:@10YY"},
		{"30px", "direction:rtl", `XX<span style="direction:rtl;unicode-bidi:isolate;border-right:6px solid"> </>YY`, "30x20 |0:@4XX |10:@10YY"},
		{"30px", "direction:rtl", `XX<span style="direction:ltr;unicode-bidi:isolate;border:solid;border-width:0 6px 0 3px"> </>YY`, "30x20 |0:@1XX |10:@10YY"},
		{"30px", "direction:rtl", `<span style="direction:rtl;unicode-bidi:embed">XX<span style="direction:rtl;unicode-bidi:isolate;border-right:6px solid"> </></>YY`, "30x20 |0:@10XX |10:@10YY"},
		{"30px", "direction:rtl", `<span style="direction:ltr;unicode-bidi:embed">XX<span style="border-right:6px solid"> </></>YY`, "30x20 |0:@4XX |10:@10YY"},
		{"50px", "", `XXXXX <span style="border-left:12px solid"><span style="unicode-bidi:isolate"><span style="unicode-bidi:isolate"> Y</></></>`, "50x20 |0:@0XXXXX |10:@0Y"},
		{"50px", "", `XXX<span style="border-left:30px solid"><span style="unicode-bidi:isolate"><span style="unicode-bidi:isolate"> Y</></></>`, "50x20 |0:@0XXX |10:@0Y"},
		{"50px", "", `XXX<span style="border-left:30px solid"><span style="unicode-bidi:isolate"><span style="border-left:5px solid"> Y</></></>`, "50x20 |0:@0XXX |10:@5Y"},
		{"50px", "", `XXX<span style="border-left:30px solid"><span style="border-left:5px solid"><span style="unicode-bidi:isolate"> Y</></></>`, "50x20 |0:@0XXX |10:@0Y"},
	})
}

// TestLineAfterFirstColumn checks that only the first line of the block has the
// text indent, not the first line of each column: the break token says that the
// first formatted line is past (LineBreaker::is_first_formatted_line_, core/
// layout/inline/line_breaker.cc:478-482 and :820-850 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :484-488 and :824-862 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestLineAfterFirstColumn(t *testing.T) {
	const float = `<i style="float:right;clear:right;width:30px;height:30px"></i>`
	checkLinePositions(t, []linePositionCase{
		{"85px", "columns:2;text-indent:15px", `-XX` + float + ` Y`, "85x30 |0:@15- |10:@0XX |20:@48Y"},
		{"85px", "columns:2;text-indent:15px", `XX XX XX XX`, "85x20 |0:@15XX@48XX |10:@0XX@48XX"},
		{"85px", "columns:2;text-indent:15px", `XX XX XX XX XX XX`, "85x30 |0:@15XX@48XX |10:@0XX@48XX |20:@0XX@48XX"},
		{"85px", "columns:2;text-indent:15px;direction:rtl", `XX XX XX XX`, "85x20 |0:@18XX@50XX |10:@18XX@65XX"},
		{"85px", "columns:2;text-indent:15px", `<br>XX XX XX XX`, "85x30 |0:@48XX |10:@0XX@48XX |20:@0XX"},
	})
}

// TestBreakAfterOutOfFlowAfterCollapsedSpace checks that an out-of-flow box
// after a space that collapsed away has the opportunity of its place in the
// text, not that of the result before it (LineBreaker::
// HandleOutOfFlowPositioned, core/layout/inline/line_breaker.cc:3909-3922 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3978-3991 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestBreakAfterOutOfFlowAfterCollapsedSpace(t *testing.T) {
	const (
		oof  = `<i style="position:absolute"></i>`
		back = `<span style="margin-left:-6px">`
	)
	checkLinePositions(t, []linePositionCase{
		{"40px", "", `XXXX ` + back + ` ` + oof + `</>Z`, "40x20 |0:@0XXXX |10:@0Z"},
		{"40px", "", `XXXX <span style="margin-left:6px"> ` + oof + `</>Z`, "40x20 |0:@0XXXX |10:@0Z"},
		{"40px", "", `XXXX ` + back + ` ` + oof + `Z</>`, "40x20 |0:@0XXXX |10:@0Z"},
		{"40px", "", `XXXX ` + back + oof + `</>Z`, "40x20 |0:@0XXXX |10:@-6Z"},
		{"40px", "", `XXXX ` + back + oof + `Z</>`, "40x20 |0:@0XXXX |10:@-6Z"},
		{"40px", "", `XXXX ` + back + ` Z</>`, "40x20 |0:@0XXXX |10:@-6Z"},
		{"40px", "", `XXXX ` + back + ` </>Z`, "40x20 |0:@0XXXX |10:@0Z"},
		{"60px", "", `XXXXXX <span style="margin-left:6px"> ` + oof + `XXXXXX</>`, "60x20 |0:@0XXXXXX |10:@0XXXXXX"},
		{"40px", "", `XXXX ` + back + `<b> ` + oof + `</b></>Z`, "40x20 |0:@0XXXX |10:@0Z"},
		{"40px", "", `XXXX ` + back + ` <b style="margin-left:3px"> ` + oof + `</b></>Z`, "40x20 |0:@0XXXX |10:@0Z"},
		{"40px", "", `XXXX<br><span style="margin-left:6px"> ` + oof + `</>XXXX Z`, "40x30 |0:@0XXXX |10:@6XXXX |20:@0Z"},
	})
}

// TestBreakAfterBidiControl checks that the opportunity at the start or end of
// an embedding is after its bidi control: the tags before the control stay on
// the line, and the text before it has no opportunity of its own
// (HandleBidiControlItem, core/layout/inline/line_breaker.cc:3034-3081 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :3000-3041 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b does so only at an element's end;
// Chrome 159).
func TestBreakAfterBidiControl(t *testing.T) {
	const (
		box     = `<i style="display:inline-block;width:20px;height:5px"></i>`
		wideBox = `<i style="display:inline-block;width:60px;height:5px"></i>`
		tag     = `<span style="margin-left:5px">`
		back    = `<span style="margin-left:-5px">`
		embed   = `<span style="unicode-bidi:embed">`
		isolate = `<span style="unicode-bidi:isolate">`
	)
	checkLinePositions(t, []linePositionCase{
		{"40px", "", box + tag + embed + `XXXX</></>`, "40x20 |10:@0XXXX"},
		{"40px", "", box + tag + tag + isolate + `XXXX</></></>`, "40x20 |10:@0XXXX"},
		{"30px", "direction:rtl", box + `<span style="margin:0 5px"><span style="direction:rtl;unicode-bidi:embed">XXX Y</> </>X`, "30x40 |10:@0XXX |20:@20Y |30:@20X"},
		{"40px", "", `XX-` + tag + `<b></b>` + embed + `XXXX</></>`, "40x20 |0:@0XX- |10:@0XXXX"},
		{"40px", "", `XX-` + tag + embed + tag + `漢漢</></></>`, "40x20 |0:@0XX- |10:@5漢漢"},
		{"40px", "", `XX ` + tag + embed + `XXXX</></>`, "40x20 |0:@0XX |10:@5XXXX"},
		{"40px", "", `XX ` + tag + embed + tag + `漢漢</></></>`, "40x20 |0:@0XX |10:@5漢漢"},
		{"40px", "", `XXX-` + back + embed + `X X</></>`, "40x20 |0:@0XXX- |10:@0X@20X"},
		{"60px", "", `<bdo dir=rtl>!</bdo><ruby>XXXX</ruby>XX`, "60x10 |0:@0!XXXXXX"},
		{"60px", "", `<bdo dir=rtl>!</bdo><ruby>XXXX<rt></rt></ruby>XX`, "60x10 |0:@0!XXXXXX"},
		{"75px", "", `<PW><ruby><bdo dir=rtl>XX </bdo><rt></rt></ruby>!</>XXXX`, "75x10 |0:@10XX!XXXX"},
		// The tag before the control does not fit, and nothing before it has
		// an opportunity.
		{"40px", "", `漢漢漢漢` + tag + embed + `XXXX</></>`, "40x30 |0:@0漢漢漢 |10:@0漢 |20:@0XXXX"},
		{"40px", "", `漢漢漢漢` + tag + embed + `X X</></>`, "40x30 |0:@0漢漢漢 |10:@0漢@15X |20:@0X"},
		{"40px", "", `XXX-` + tag + embed + `XXXX</></>`, "40x20 |0:@0XXX- |10:@0XXXX"},
		{"40px", "", `漢漢<n>` + tag + embed + `XXXX</></></>`, "40x20 |0:@0漢 |10:@0漢@15XXXX"},
		{"40px", "", `漢漢` + tag + `<i style="float:left;width:3px;height:5px"></i>` + embed + `XXXX</></>`, "40x20 |0:@3漢漢 |10:@0XXXX"},
		// At the start of a line only what comes after the control counts.
		{"40px", "", `XXXX<br>` + tag + embed + wideBox + `</></>`, "40x30 |0:@0XXXX"},
		// An atomic inline after the control gives the text before it no
		// opportunity.
		{"40px", "", `漢漢<n>` + tag + embed + box + `</></></>Y`, "40x30 |0:@0漢 |10:@0漢 |20:@0Y"},
	})
}

// TestAtomicInlineMarginsMoveToNextLine checks that an atomic inline that moves
// to the next line takes its margins along: the line it leaves is aligned
// without them (an InlineItemResult's inline_size includes the margins,
// LineBreaker::HandleAtomicInline, core/layout/inline/line_breaker.cc:3150 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3189 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestAtomicInlineMarginsMoveToNextLine(t *testing.T) {
	const box = `<i style="display:inline-block;width:20px;height:5px;margin:0 -4px 0 7px"></i>`
	checkLinePositions(t, []linePositionCase{
		{"75px", "text-align:right", `<n>XX` + box + `</><n>` + box + `XX</>`, "75x20 |0:@32XX |10:@55XX"},
		{"75px", "text-align:center", `<n>XX` + box + `</><n>` + box + `XX</>`, "75x20 |0:@16XX |10:@39XX"},
		{"60px", "text-align:right", `XX <span style="margin:0 5px">` + box + `</><n>XX` + box + `X</>`, "60x30 |0:@40XX |20:@7XX@50X"},
	})
}

// TestMarkAtLineStart checks that a line that starts with combining marks,
// which &rlm; is one of, does not end after them: Blink's iterator starts with
// the line, where they stand for a letter (UAX #14 LB10; break_iterator_.
// SetStartOffset, core/layout/inline/line_breaker.cc:550 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :557 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestMarkAtLineStart(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"17px", "", `XI&rlm;XX`, "17x20 |0:@0X |10:@0XX"},
		{"17px", "", `XI&rlm;&rlm;XX`, "17x20 |0:@0X |10:@0XX"},
		{"17px", "", `XI<b>&rlm;</b>XX`, "17x20 |0:@0X |10:@0XX"},
		{"17px", "", `XI&rlm;X<b>XX</b> X`, "17x30 |0:@0X |10:@0XXX |20:@0X"},
		{"17px", "white-space:pre-wrap", `XI&rlm;XX`, "17x20 |0:@0X |10:@0XX"},
		{"20px", "overflow-wrap:break-word", `XYI&rlm;XXX X`, "20x40 |0:@0XY |10:@0XX |20:@0X |30:@0X"},
	})
}

// TestNegativeEdgeAfterOverflow checks that a space that does not hang stays on
// the line when the tags after it bring the position back: neither the space
// nor a tag, a float or an out-of-flow box ends the line, only the text after
// them (HandleText and BreakLine, core/layout/inline/line_breaker.cc:1355-1372
// and :1009-1147 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1391-1408 and
// :1024-1162 @ feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestNegativeEdgeAfterOverflow(t *testing.T) {
	const (
		style = "white-space:break-spaces"
		box   = `<i style="display:inline-block;width:20px;height:5px"></i>`
		back  = `<b style="margin-left:-20px">`
		float = `<i style="float:left;width:10px;height:5px"></i>`
		oof   = `<i style="position:absolute"></i>`
	)
	checkLinePositions(t, []linePositionCase{
		{"75px", style, `XXXX YY<b> </b><b style="margin-left:-5px"></b>`, "75x10 |0:@0XXXX@50YY"},
		{"75px", style, `XXXX YY<b> </b><b style="margin-right:-6px"></b>`, "75x10 |0:@0XXXX@50YY"},
		{"75px", style, `XXXX YY<b> </b><b style="margin-left:-6px"></b> Z`, "75x20 |0:@0XXXX@50YY |10:@10Z"},
		{"60px", style, `XXXX` + box + ` ` + back + `</b>`, "60x10 |0:@0XXXX"},
		{"60px", style, `XXXX` + box + ` ` + back + `Z</b>`, "60x10 |0:@0XXXX@50Z"},
		{"60px", style, `XXXX` + box + ` ` + back + `</b><br>Z`, "60x20 |0:@0XXXX |10:@0Z"},
		{"60px", style, `XXXX` + box + ` ` + float + back + `</b>`, "60x10 |0:@0XXXX"},
		{"60px", style, `XXXXYY<b> </b><i style="position:absolute;width:3px;height:3px"></i>` + back + `</b> Z`, "60x20 |0:@0XXXXYY |10:@0Z"},
		// The spaces overflow, and the close tag stays with them.
		{"40px", "", `<PW><span style="margin-right:-6px">XXXXZ  ` + oof + `</> </>X Y ZX`, "40x30 |0:@0XXXXZ |10:@0X@20Y |20:@0ZX"},
		{"40px", "", `<PW><span style="margin-right:-6px"><n>XXX Z</>  ` + oof + `</> </>X Y ZX`, "40x30 |0:@0XXX@40Z |10:@0X@20Y |20:@0ZX"},
	})
}

// TestNegativeLineWidthInAlignment checks that a negative margin that takes a
// line's width to below 0, or below that of its text, counts in full where the
// line is aligned (LineInfo::WidthForAlignment, core/layout/inline/
// line_info.h:157-158 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :157-159 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestNegativeLineWidthInAlignment(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"55px", "direction:rtl", `YY <b style="margin-left:-20px"></b>`, "55x10 |0:@35YY"},
		{"55px", "direction:rtl", `XXXX YY<b> </b><b style="margin-left:-20px"></b>`, "55x20 |0:@15XXXX |10:@35YY"},
		{"55px", "text-align:right", `YY<b style="margin-left:-25px"></b>`, "55x10 |0:@60YY"},
	})
}

// TestOpaqueItemsInReordering checks that a tag, and text whose characters all
// collapsed, take the level of what comes after them, and of the paragraph at
// the end of the line (LogicalLineBuilder::BidiReorder, core/layout/inline/
// logical_line_builder.cc:734-745 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :738-750 @ feb46ee808abee961e9321277b70b55697d3f8ad; LogicalLineItem::
// IsOpaqueToBidiReordering, logical_line_item.h:181-195 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Chrome 159).
func TestOpaqueItemsInReordering(t *testing.T) {
	const back = `<span style="margin-left:-6px"> </>`
	checkLinePositions(t, []linePositionCase{
		{"100px", "direction:rtl", `<span style="margin-left:6px"> </>Y`, "100x10 |0:@90Y"},
		{"100px", "direction:rtl", back + `Y`, "100x10 |0:@90Y"},
		{"100px", "direction:rtl", back + `<span style="margin-right:-3px">Y</>`, "100x10 |0:@93Y"},
		{"30px", "direction:rtl", `XX<S><b></b> </>YY`, "30x20 |0:@10XX |10:@10YY"},
	})
}

// TestRubyColumnInReordering checks where a ruby column goes on a reordered
// line: the bidi control that opens a column with an annotation is not on the
// line, and the one that closes it is (LogicalLineBuilder::PlaceRubyColumn and
// HandleItemResults, core/layout/inline/logical_line_builder.cc:550-635 and
// :337-338 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :555-640 and :342-343 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestRubyColumnInReordering(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"90px", "direction:rtl", `XX<ruby>PQ<rt></rt></ruby>`, "90x10 |0:@50XXPQ"},
		{"90px", "direction:rtl", `XX<b><ruby>PQ<rt></rt></ruby></b>`, "90x10 |0:@50XXPQ"},
		{"90px", "direction:rtl", `XX<ruby>PQ</ruby>`, "90x10 |0:@50PQXX"},
		{"90px", "direction:rtl", `<ruby>PQ<rt></rt></ruby>XX`, "90x10 |0:@50XXPQ"},
		{"90px", "direction:rtl", `<ruby>PQ</ruby>XX`, "90x10 |0:@50XXPQ"},
		{"90px", "direction:rtl", `<ruby>PQ<rt></rt></ruby><bdo dir=ltr>RS</bdo>`, "90x10 |0:@50RSPQ"},
		{"90px", "direction:rtl", `<bdo dir=ltr>RS</bdo><ruby>PQ<rt></rt></ruby>`, "90x10 |0:@50PQRS"},
		{"90px", "direction:rtl", `XX<ruby>PQ<rt></rt></ruby><ruby>RS<rt></rt></ruby>`, "90x10 |0:@30RSXXPQ"},
		{"90px", "direction:rtl", `<bdi>XX</bdi><ruby>PQ<rt></rt></ruby>YY`, "90x10 |0:@30YYPQXX"},
	})
}

// TestFloatsAfterRightToLeftLine checks that the floats that do not fit beside
// a line are placed after it in the line's visual order, so right to left the
// last one is first (PlaceFloatingObjects goes through the line after
// BidiReorder, core/layout/inline/inline_layout_algorithm.cc:875-886 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :886-897 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestFloatsAfterRightToLeftLine(t *testing.T) {
	const (
		box  = `<i style="display:inline-block;width:30px;height:25px;vertical-align:top"></i>`
		wide = `<i style="float:%s;width:55px;height:5px"></i>`
		slim = `<i style="float:%s;width:20px;height:5px"></i>`
	)
	wideLeft := box + fmt.Sprintf(wide, "left") + fmt.Sprintf(slim, "right") + `XX`
	wideRight := box + fmt.Sprintf(wide, "right") + fmt.Sprintf(slim, "left") + `XX`
	checkLinePositions(t, []linePositionCase{
		{"45px", "direction:rtl", wideLeft, "45x45 |35:@25XX"},
		{"45px", "direction:rtl", wideRight, "45x45 |35:@25XX"},
		{"45px", "", wideLeft, "45x40 |30:@0XX"},
		{"45px", "", wideRight, "45x40 |30:@20XX"},
	})
}

// TestSpaceAfterIdeographicSpace checks that a line whose text is broken at a
// run of spaces that starts with U+3000 takes the whole run, the collapsible
// spaces in it too, where a run in an item that fits loses its last one
// (HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2472-2485 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2507-2520 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestSpaceAfterIdeographicSpace(t *testing.T) {
	const box = `<span class=q style="border:solid;border-width:0 4px">`
	checkLinePositions(t, []linePositionCase{
		{"80px", "", box + `X YI ZZZZZZ</>`, "80x20 |0:@4X@24Y |10:@0ZZZZZZ [0,0,54,10] [0,10,64,10]"},
		{"80px", "", box + `X YII I ZZZZZZ</>`, "80x20 |0:@4X@24Y |10:@0ZZZZZZ [0,0,84,10] [0,10,64,10]"},
		{"80px", "", box + `X YI <i style="position:absolute"></i>ZZZZZZ</>`, "80x20 |0:@4X@24Y |10:@0ZZZZZZ [0,0,44,10] [0,10,64,10]"},
		{"80px", "hyphens:auto", box + `X YI ZZZZZZ</>`, "80x20 |0:@4X@24Y |10:@0ZZZZZZ [0,0,44,10] [0,10,64,10]"},
		{"80px", "text-align:justify", box + `X YI ZZZZZZ</>`, "80x20 |0:@4X@70Y |10:@0ZZZZZZ [0,0,100,10] [0,10,64,10]"},
		{"65px", "text-align:right", box + `X Y I ZZZZZZ</>`, "65x30 |0:@35X@55Y |20:@1ZZZZZZ [1,20,64,10] [31,0,34,10] [55,10,10,10]"},
		{"80px", "direction:rtl", box + `X YI ZZZZZZ</>`, "80x20 |0:@46X@66Y |10:@20ZZZZZZ [16,10,64,10] [26,0,54,10]"},
		{"40px", "", `X` + box + `XI Y</>X`, "40x20 |0:@0X@14X |10:@0Y@14X [0,10,14,10] [10,0,34,10]"},
	})
}

// TestTrailingSpacesAfterRewind checks that a line that went back to an earlier
// opportunity finds out again what spaces it ends in, so that they do not
// widen when it is justified, where text broken inside has none (Rewind sets
// trailing_whitespace_ to kUnknown, core/layout/inline/line_breaker.cc:4442 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4511 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestTrailingSpacesAfterRewind(t *testing.T) {
	const style = "text-align:justify;white-space:break-spaces"
	checkLinePositions(t, []linePositionCase{
		{"80px", style, `YY ZXIY<i style="position:absolute"></i>XX`, "80x20 |0:@0YY@50ZX |10:@0YXX"},
		{"80px", style, `YY ZXIYXX`, "80x20 |0:@0YY@40ZX |10:@0YXX"},
	})
}

// TestOpenTagThatWraps checks that an open tag that turns wrapping on gives the
// text before it no opportunity: HandleOpenTag asks IsPreviousItemOfType after
// MoveToNextOf, and so looks at the tag itself (core/layout/inline/
// line_breaker.cc:3988-3996 and :4635-4638 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4057-4066 and :4704-4707 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestOpenTagThatWraps(t *testing.T) {
	const (
		oof    = `<i style="position:absolute"></i>`
		embed  = `<span style="unicode-bidi:embed">`
		normal = `<span style="white-space:normal">`
	)
	checkLinePositions(t, []linePositionCase{
		{"50px", "white-space:nowrap", `<n>YXXXI</><PW></>Y`, "50x10 |0:@0YXXX@50Y"},
		{"50px", "white-space:nowrap", `YXXXI<PW></>Y`, "50x10 |0:@0YXXX@50Y"},
		{"50px", "white-space:nowrap", `<n>YXXXI</>` + normal + `</>Y`, "50x10 |0:@0YXXX@50Y"},
		{"50px", "white-space:nowrap", `<n>YXXXI</><PW>Z</>Y`, "50x10 |0:@0YXXX@50ZY"},
		{"50px", "white-space:nowrap", `<n>YXXXI</><PW>` + oof + `</>Y`, "50x10 |0:@0YXXX@50Y"},
		{"50px", "white-space:nowrap", `<n>YXXXI</><PW><i style="display:inline-block;width:5px;height:5px"></i></>Y`, "50x20 |0:@0YXXX |10:@0Y"},
		// The box and the control after the tag have one.
		{"60px", "white-space:nowrap", `XXXX <span style="margin-left:-6px;white-space:normal"> ` + oof + `ZZ</>`, "60x20 |0:@0XXXX |10:@0ZZ"},
		{"40px", "white-space:nowrap", embed + `漢漢</>` + normal + `<span style="margin-left:5px">` + embed + `XXXX</></></>`, "40x20 |0:@0漢漢 |10:@0XXXX"},
	})
}

// TestBoxEdgesBeforeTrailingOpenTag checks that an inline box that starts
// after a line's last space moves to the next line before the levels of the
// trailing spaces are resolved, so it does not change where the boxes on the
// line get their edges (RemoveTrailingCollapsibleSpace rewinds the open tags
// before SplitTrailingBidiPreservedSpace,
// core/layout/inline/line_breaker.cc:2564-2569, :925-930 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2600-2605 @
// feb46ee808abee961e9321277b70b55697d3f8ad; Chrome 159).
func TestBoxEdgesBeforeTrailingOpenTag(t *testing.T) {
	const (
		back = `<span style="margin-left:-6px">`
		pad  = `<span style="padding-right:6px"> </span>`
	)
	checkLinePositions(t, []linePositionCase{
		{"40px", "direction:rtl;text-align:left", `XXXX` + back + ` XXXX</span>` + pad + `<span>XY</span>`, "40x30 |0:@0XXXX |10:@0XXXX |20:@0XY"},
		{"40px", "direction:rtl;text-align:left", `XXXX` + back + ` XXXX</span>` + pad + `XY`, "40x30 |0:@0XXXX |10:@0XXXX |20:@0XY"},
	})
}

// TestFloatsGoWithLineBrokenBefore checks that the floats that start a line go
// to the next column with it when orphans and widows move the break before the
// line: the relayout breaks there before anything of the line is laid out
// (BlockLayoutAlgorithm::Layout, core/layout/block_layout_algorithm.cc:1074-1089
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; Chrome 159).
func TestFloatsGoWithLineBrokenBefore(t *testing.T) {
	const (
		style  = "columns:2;column-gap:5px;column-fill:auto;height:35px"
		low    = `<i style="float:left;width:30px;height:5px;font-size:5px;line-height:5px">P</i>`
		second = `<i style="float:right;clear:both;width:30px;height:20px">Q</i>`
		high   = `<i style="float:left;width:30px;height:15px">P</i>`
	)
	checkLinePositions(t, []linePositionCase{
		{"65px", style, `X<br>X<br>` + low + second + `<br>XXXX`, "65x35 |0:@0X@35P |5:@35Q |10:@0X |25:@35XXXX"},
		{"65px", style, `X<br>X<br>` + low + `<b>Y</b><br>XXXX`, "65x35 |0:@0X@35P |5:@35Y |10:@0X |15:@35XXXX"},
		{"65px", style, `X<br>X<br>` + high + `Y<br>Z`, "65x35 |0:@0X@35P |10:@0X |15:@35Y |25:@35Z"},
		// The first line of a block has nothing before it to break after.
		{"65px", style, `<div style="height:20px"></div><div>` + high + `Y<br>Z</div>`, "65x35 |0:@35Y |10:@35Z |20:@0P"},
	})
}

// TestBidiLevelOfBoundaryNeutrals checks that characters of the bidi class BN,
// which <wbr> and the controls of an embedding are, take no part in resolving
// the levels, and get the level of the character after them (resolveExplicitLevels
// and adjustWSLevels, third_party/icu/source/common/ubidi.cpp:1299-1303 and
// :2288-2330 @ d3c612f4414600bd06a68db89944df130b5bc248, the ICU of Chrome 159).
func TestBidiLevelOfBoundaryNeutrals(t *testing.T) {
	const (
		wbr   = `<span class=q style="border:solid;border-width:0 4px"><wbr></span>`
		embed = `<span class=q style="unicode-bidi:embed;direction:%s;border:solid;border-width:0 4px"></span>`
	)
	checkLinePositions(t, []linePositionCase{
		{"800px", "direction:rtl", wbr + `X`, "800x10 |0:@790X [782,0,8,10]"},
		{"800px", "direction:rtl", wbr + `-`, "800x10 |0:@782- [792,0,8,10]"},
		{"800px", "direction:rtl", `X` + wbr, "800x10 |0:@790X [782,0,8,10]"},
		{"800px", "direction:rtl", `X` + wbr + `X`, "800x10 |0:@772X@790X [782,0,8,10]"},
		{"800px", "direction:rtl", `-` + wbr + `X`, "800x10 |0:@780X- [772,0,8,10]"},
		{"800px", "direction:rtl", `- ` + wbr + `X`, "800x10 |0:@770X@790- [762,0,8,10]"},
		{"800px", "direction:rtl", `1` + wbr + `X`, "800x10 |0:@7721@790X [782,0,8,10]"},
		{"800px", "direction:rtl", `1<wbr>X`, "800x10 |0:@7801X"},
		{"800px", "direction:rtl", `1,<wbr>1`, "800x10 |0:@7701,1"},
		{"800px", "direction:rtl", `1&shy;X`, "800x10 |0:@7801X"},
		{"800px", "", `1` + fmt.Sprintf(embed, "rtl") + `,1`, "800x10 |0:@01@18,1 [10,0,8,10]"},
		{"800px", "direction:rtl", `1` + fmt.Sprintf(embed, "rtl") + `,1`, "800x10 |0:@7621@780,1 [772,0,8,10]"},
		{"800px", "direction:rtl", `1<bdo dir=ltr>-</bdo>X`, "800x10 |0:@770X-1"},
	})
}

// TestFloatAfterNegativeEdge checks that a float after an open tag is pushed
// after the line when it does not fit, also when the tag's edges take the line
// back: only floats before any content are positioned regardless
// (LineBreaker::HandleFloat and ShouldPushFloatAfterLine, inline/
// line_breaker.cc:3727-3842 and :3673 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3784-3906 and :3730-3768 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
func TestFloatAfterNegativeEdge(t *testing.T) {
	float := func(edge, float string) string {
		return `<span style="` + edge + `"><i class=q style="height:30px;` + float + `"></i>`
	}
	const back, left40 = "margin-left:-6px", "float:left;width:40px"
	checkLinePositions(t, []linePositionCase{
		{"30px", "", float(back, left40) + `<b class=q style="display:inline-block;width:20px;height:10px;vertical-align:top"></b></> XXX`, "30x50 |40:@0XXX [-6,0,20,10] [0,10,40,30]"},
		{"30px", "", float(back, left40) + `XX</> XXX`, "30x50 |0:@-6XX |40:@0XXX [0,10,40,30]"},
		{"30px", "", float(back, "float:right;width:40px") + `XX</> XXX`, "30x50 |0:@-6XX |40:@0XXX [-10,10,40,30]"},
		{"30px", "", float(back, "float:left;width:30px") + `XX</> XXX`, "30x40 |0:@24XX |30:@0XXX [0,0,30,30]"},
		{"30px", "", float(back, "float:left;width:26px") + `XX</> XXX`, "30x40 |0:@20XX |30:@0XXX [0,0,26,30]"},
		{"30px", "", float(back, "float:left;width:34px") + `XX</> XXX`, "30x40 |0:@28XX |30:@0XXX [0,0,34,30]"},
		{"30px", "", float("margin-left:6px", left40) + `XX</> XXX`, "30x50 |0:@6XX |40:@0XXX [0,10,40,30]"},
		{"30px", "", float("padding-left:6px", left40) + `XX</> XXX`, "30x50 |0:@6XX |40:@0XXX [0,10,40,30]"},
	})
}

// TestRewoundLineKeepsItsTags moves tags and atomic inlines to the next line with
// the space after them, or leaves them (RewindTrailingOpenTags, core/layout/
// inline/line_breaker.cc:2536-2560 @ a9f50e52, :2571-2596 @ feb46ee8, and
// HandleTrailingSpaces, :2426-2534 / :2461-2569).
func TestRewoundLineKeepsItsTags(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"60px", "", `XXXX <span><FL> X</>`, "60x20 |0:@20XXXX |10:@0X"},
		{"60px", "", `XXXX <span><b><FL> X</b></>`, "60x20 |0:@20XXXX |10:@0X"},
		{"40px", "", `X <m> <ib 35>X</></>`, "40x20 |0:@0X |10:@5X"},
		{"40px", "text-align:right", `X <m> <ib 35>X</></>`, "40x20 |0:@30X |10:@30X"},
		{"40px", "", `X <S><b> <ib 35>X</></b></>`, "40x20 |0:@0X |10:@6X"},
		{"40px", "", `X <S> <b><ib 35>X</></b></>`, "40x20 |0:@0X |10:@6X"},
		{"min-content", "", `<ib 20>XX</><S> Y</>`, "20x20 |0:@0XX |10:@6Y"},
		{"min-content", "", `<ib 20>XX</><S><S> Y</></>`, "22x20 |0:@0XX |10:@12Y"},
		{"min-content", "", `<ib 20>XX</><b></b><S> Y</>`, "20x20 |0:@0XX |10:@6Y"},
		{"min-content", "", `<n><ib 20>XX</></>I<S> Y</>`, "20x20 |0:@0XX |10:@6Y"},
		{"min-content", "", `XX<S> Y</>`, "26x20 |0:@0XX |10:@0Y"},
		{"min-content", "", `<ib 20>XX</><S>I Y</>`, "26x20 |0:@0XX |10:@0Y"},
		{"20px", "", `<PW>XXX </><m> Y</>`, "20x20 |0:@0XXX |10:@0Y"},
		{"20px", "", `<PW>XXX  </><S> Y</>`, "20x20 |0:@0XXX |10:@0Y"},
		{"30px", "", `<PW>XXX </><S> Y</>`, "30x20 |0:@0XXX |10:@6Y"},
		{"20px", "", `XXX<S> Y</>`, "20x20 |0:@0XXX |10:@0Y"},
	})
}

// TestTextBrokenAgainBeforeItsSpaces overflows after text that ends in spaces: the text
// is broken again and the line ends in those spaces (HandleOverflow, core/
// layout/inline/line_breaker.cc:4131-4174 @ a9f50e52, :4200-4243 @ feb46ee8).
func TestTextBrokenAgainBeforeItsSpaces(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"60px", "", `<m>XX YXX </><m><FL>Y</>`, "60x30 |0:@5XX |10:@20YXX |20:@0Y"},
		{"73px", "", `X YY <S>X <M-8></>Y</>`, "73x20 |0:@0X@20YY@56X |10:@0Y"},
		{"40px", "", `<B>X <M-8>X <F3></></>X`, "40x20 |0:@4X@24X |10:@0X"},
		{"60px", "word-spacing:5px", `<RD>XX <B><C>Y</>`, "60x20 |0:@10XX |10:@10Y"},
		{"20px", "", `<m>X X </><S><F3>X</>`, "20x50 |0:@5X |10:@0X |40:@0X"},
		{"30px", "", `<B>X X </><M-8><C>X</>`, "30x30 |0:@4X |10:@10X |20:@10X"},
		{"73px", "", `<LD><B>X XXXX </><m><F3>X</>`, "73x30 |0:@24X |10:@20XXXX |20:@0X"},
		{"40px", "", `X<B><m>X </><S><F3>Y</></>`, "40x40 |0:@0X@19X |30:@0Y"},
		{"60px", "", `XXX<B></><M-8> X<b> <F3></b></>X`, "60x20 |0:@0XXX@48X |10:@0X"},
		{"45px", "word-break:break-all", `<PW>X  </> <PW> Y</>`, "45x20 |0:@0X |10:@0Y"},
		{"min-content", "overflow-wrap:anywhere", `XXX <n>Y</>`, "10x40 |0:@0X |10:@0X |20:@0X |30:@0Y"},
		{"min-content", "word-break:break-all", `XYY<n>X</>`, "10x40 |0:@0X |10:@0Y |20:@0Y |30:@0X"},
	})
}

// TestRetryWithOverflowWrap overflows without an opportunity, so that the line is broken
// a second time with break-word (override_break_anywhere_ in HandleOverflow and
// RetryAfterOverflow, core/layout/inline/line_breaker.cc:4249-4255 and
// :4299-4320 @ a9f50e52, :4318-4324 and :4368-4389 @ feb46ee8).
func TestRetryWithOverflowWrap(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"20px", "overflow-wrap:anywhere", `XX<S> <ib 20>X</></>`, "20x20 |0:@0XX |10:@6X"},
		{"20px", "", `XX<S> <ib 20>X</></>`, "20x20 |0:@0XX |10:@0X"},
		{"70px", "overflow-wrap:anywhere", `<n>XX XXXX</><S><B> </>X</>`, "70x20 |0:@0XX@30XXXX |10:@14X"},
		{"70px", "overflow-wrap:anywhere", `XXXXXXX<S> <br></>`, "70x20 |0:@0XXXXXXX"},
		{"70px", "", `XXXXXXX<S> <br></>`, "70x10 |0:@0XXXXXXX"},
		{"70px", "overflow-wrap:anywhere", `XXXXXXX<S> </><br>`, "70x20 |0:@0XXXXXXX"},
		{"70px", "overflow-wrap:anywhere", `XXXXXXX<S> <b>X</b></>`, "70x20 |0:@0XXXXXXX |10:@6X"},
		{"70px", "overflow-wrap:anywhere", `XXXXXXX<S> </>X`, "70x20 |0:@0XXXXXXX |10:@0X"},
		{"60px", "overflow-wrap:anywhere", `XXXXXXX<S> <br></>`, "60x20 |0:@0XXXXXX |10:@0X"},
	})
}

// TestIdeographicSpaceAtTheLineEnd breaks lines at U+3000, which hangs only where the
// line ends in it by HandleTrailingSpaces, not where BreakText cuts the text
// after it (core/layout/inline/line_breaker.cc:1737-1750 and :2471-2515 @
// a9f50e52, :1778-1791 and :2506-2550 @ feb46ee8).
func TestIdeographicSpaceAtTheLineEnd(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"30px", "white-space:pre-wrap", ` I<n>IXXI</>`, "30x20 |10:@20XX"},
		{"30px", "white-space:pre-wrap", ` II<n>IXX</>`, "30x20 |10:@30XX"},
		{"40px", "white-space:pre-wrap", `X I<n>IXX</>`, "40x20 |0:@0X |10:@10XX"},
		{"30px", "word-break:break-all;white-space:pre-wrap", ` I<n> &nbsp;</>XXXX`, "30x30 |10:@30X |20:@0XXX"},
		{"40px", "white-space:pre-wrap", ` I<n> &nbsp;</>XXXX`, "40x20 |10:@30XXXX"},
		{"70px", "", `YX I<n>IXXXX</>`, "70x20 |0:@0YX |10:@20XXXX"},
		{"20px", "", `YX I<n>IXXXX</>`, "20x20 |0:@0YX |10:@20XXXX"},
		{"min-content", "", `YX I<n>I &nbsp;</> XXX`, "30x30 |0:@0YX |20:@0XXX"},
		{"min-content", "", `YX <S>I<n>I &nbsp;</> </>XXX`, "30x30 |0:@0YX |20:@0XXX"},
		{"min-content", "", `YX I<n>IX</> XXX`, "30x30 |0:@0YX |10:@20X |20:@0XXX"},
		{"min-content", "", `YX <S>I<n>IXX</></> XXX`, "30x30 |0:@0YX |10:@26XX |20:@0XXX"},
		{"min-content", "", `YX II<n>IXXXX</>`, "50x20 |0:@0YX |10:@30XXXX"},
		{"min-content", "", `YX I<n> XXXX</>`, "40x20 |0:@0YX |10:@20XXXX"},
		{"min-content", "", `YX<br>I<n>IXXXX</> XXX`, "60x30 |0:@0YX |10:@20XXXX |20:@0XXX"},
		{"80px", "text-align:justify", `XX YX <b></b>IXXX`, "80x20 |0:@0XX@35YX |10:@0XXX"},
		{"80px", "text-align:right", `XX Y<S>X </>IXXX`, "80x20 |0:@4XX@34Y@50X |10:@50XXX"},
		{"80px", "text-align:right", `XXXXXXX<b>IXXX</b>`, "80x20 |0:@0XXXXXXX |10:@50XXX"},
		{"80px", "text-align:right", `XXXXXX <b>IIXXX</b>`, "80x20 |0:@0XXXXXX |10:@50XXX"},
		{"80px", "text-align:right", `XXXXXX <b>I IXXX</b>`, "80x20 |0:@20XXXXXX |10:@50XXX"},
		{"80px", "white-space:pre-line;text-align:right", `XXXXXX<b>IXXX</b>`, "80x20 |0:@10XXXXXX |10:@50XXX"},
		{"80px", "white-space:pre-wrap;text-align:right", `XXXXXX<b>IXXX</b>`, "80x20 |0:@20XXXXXX |10:@50XXX"},
		{"60px", "text-align:center", `XXX <S>IXXX</>`, "60x20 |0:@2XXX |10:@15XXX"},
		{"60px", "text-align:right", `XXXX<n> </>IXXX`, "60x20 |0:@0XXXX |10:@30XXX"},
		{"60px", "direction:rtl", `XXX <S>IXXX</>`, "60x20 |0:@10XXX |10:@30XXX"},
		{"60px", "text-align:right;word-break:break-all", `XXXXX<b>IXXX</b>`, "60x20 |0:@0XXXXX |10:@30XXX"},
		{"60px", "text-align:right", `Y<span>IX</>YYXXXXXXXX`, "60x20 |0:@50Y |10:@0XYYXXXXXXXX"},
		{"90px", "", `XXXXXX <S>XX YY<E>I I</></>`, "90x20 |0:@0XXXXXX |10:@6XX@36YY"},
		{"90px", "", `XXXXXX <S>XX YY<E>I I</></>Z`, "90x30 |0:@0XXXXXX |10:@6XX@36YY |20:@0Z"},
		{"90px", "", `XXXXXX <m>XX YY<E>I I</></>`, "90x20 |0:@0XXXXXX |10:@5XX@35YY"},
		{"90px", "", `XXXXXX <S>XX YY<E>III</></>`, "90x30 |0:@0XXXXXX |10:@6XX |20:@0YY"},
	})
}

// TestTextIndentWiderThanTheRoom indents a line beside floats by more than the room
// they leave: position_ starts at the indent, so the line overflows from the
// start (core/layout/inline/line_breaker.cc:879 @ a9f50e52, :883 @ feb46ee8).
func TestTextIndentWiderThanTheRoom(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"40px", "text-indent:15px", `<LR><br>X`, "40x30 |20:@0X"},
		{"40px", "text-indent:15px", `<LR><n><br></>X`, "40x30 |20:@0X"},
		{"40px", "text-indent:15px", `<LR><br><F3><m> X </>XXX XX YY`, "40x85 |45:@5X |55:@0XXX |65:@0XX |75:@0YY"},
		{"40px", "text-indent:5px", `<LR><br>X`, "40x20 |10:@0X"},
		{"20px", "text-indent:15px", `<LR><br>X`, "20x55 |45:@0X"},
		{"20px", "text-indent:15px", `<LR><B> <n><br></></>X`, "20x45 |35:@0X"},
		{"20px", "text-indent:15px", `<LR><B><n><br></></>X`, "20x55 |45:@0X"},
		{"40px", "text-indent:15px", `<LR><B> <n>X</></>X`, "40x35 |25:@0X@14X"},
		{"40px", "text-indent:15px", `<LR><n>X</>X`, "40x35 |25:@15XX"},
		{"30px", "text-indent:15px", `<LD><PW> X</>`, "30x20 |10:@20X"},
		{"30px", "text-indent:15px", `<LD><PW> <br>X</>`, "30x30 |20:@0X"},
		{"30px", "text-indent:15px", `<LD> <S><PW><C> X</> X</>`, "30x30 |10:@20X |20:@10X"},
		{"60px", "text-indent:15px", `<LR><FL><PW>  X</>`, "60x20 |10:@0X"},
		{"60px", "text-indent:15px", `<LR><FL><PW>  <E>X  </>XX</> XX YYXX`, "60x50 |10:@0X |20:@0XX |30:@0XX |40:@0YYXX"},
		{"20px", "text-indent:15px", `<LD><PW> XX YYX  </>XXX`, "20x45 |15:@0XX |25:@0YYX |35:@0XXX"},
		{"30px", "text-indent:15px", `<LD>IX`, "30x35 |25:@0X"},
	})
}

// TestOverflowBesideFloats has lines that do not fit beside floats, through empty tags,
// preserved spaces and negative margins, and move below them or stay
// (HandleText and HandleOverflow, core/layout/inline/line_breaker.cc:1355-1372
// and :4069-4295 @ a9f50e52, :1391-1408 and :4138-4364 @ feb46ee8).
func TestOverflowBesideFloats(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"40px", "white-space:pre-wrap", `<R2><span style="margin:0 25px"></> X`, "40x20 |10:@0X"},
		{"40px", "white-space:pre-wrap", `<R2><span style="margin:0 25px"></>  X`, "40x20 |10:@0X"},
		{"40px", "white-space:pre-wrap", `<R2><span style="margin:0 25px"><F3></>  X`, "40x20 |10:@0X"},
		{"40px", "white-space:pre-wrap", `<R2><span style="margin:0 25px"></> `, "40x10"},
		{"40px", "white-space:pre-wrap", `<R2><span style="margin:0 15px"></> X`, "40x20 |10:@0X"},
		{"30px", "white-space:pre-wrap", `<LR><m><F3></> X`, "30x20 |10:@0X"},
		{"30px", "white-space:pre-wrap", `<LR><m> X</>`, "30x35 |25:@0X"},
		{"45px", "white-space:break-spaces", `<C><M-8>XXX </> `, "45x25 |15:@0XXX"},
		{"45px", "white-space:break-spaces", `<C><M-8>XXX </>X`, "45x25 |15:@0XXX@32X"},
		{"45px", "white-space:break-spaces", `<C><M-8>XXX </> X`, "45x35 |15:@0XXX |25:@0X"},
		{"max-content", "white-space:break-spaces", `<L1><M-8>XX</>`, "22x20 |10:@0XX"},
		{"max-content", "white-space:break-spaces", `<L1>YX <M-8>XX YY </>`, "92x20 |0:@10YX@40XX |10:@0YY"},
		{"max-content", "", `<LR><M-8></>`, "30x10"},
		{"73px", "", `<RD><M-8></><FL>X<F3>XXX`, "73x22 |12:@0XXXX"},
		{"73px", "", `<RD><S></><FL>X<F3>XXX`, "73x22 |12:@0XXXX"},
		{"53px", "", `<RD><M-8></>X<F3>XXX`, "53x22 |12:@0XXXX"},
		{"73px", "", `<RD><FL>X<F3>XXX`, "73x22 |12:@0XXXX"},
		{"45px", "", `<F3>X<S><M-8> </></>Y`, "45x20 |0:@0X |10:@0Y"},
		{"45px", "", `<F3>X<S><M-8> </> Y</>X`, "45x30 |0:@0X |20:@0YX"},
		{"45px", "", `<F3>X<S><M-8> </></>YYYYY`, "45x30 |0:@0X |20:@0YYYYY"},
		{"45px", "", `<F3>X<S> </>Y`, "45x30 |20:@0X@26Y"},
		{"45px", "", `<F3>XX<M-8> </>Y`, "45x30 |20:@0XX@22Y"},
		{"45px", "white-space:break-spaces", `<R2>X<M-8>X </>`, "45x35 |25:@0XX"},
		{"45px", "white-space:break-spaces", `<R2>X<M-8>X<b> </b></>`, "45x10 |0:@0XX"},
		{"45px", "white-space:break-spaces", `<R2>XX<M-8> </>`, "45x10 |0:@0XX"},
		{"45px", "white-space:break-spaces", `<R2>XX<M-8> </>Y`, "45x20 |0:@0XX |10:@0Y"},
		{"45px", "white-space:break-spaces", `<R2>XX<M-8>  </>Y`, "45x35 |25:@0XX@32Y"},
	})
}

// TestBreakAfterSoftHyphenAtItemEnd ends a line after a soft hyphen that ends its
// text: the break iterator answers for the end of an item as for any other offset
// (LineBreaker::CanBreakAfter, core/layout/inline/line_breaker.cc:1225-1291 @
// feb46ee8, ComputeCanBreakAfter, :271-276), and the hyphen is part of the
// size that has to fit (BreakText, :1639-1800). The numbers here and in the
// tests below are those of Chrome 159.
func TestBreakAfterSoftHyphenAtItemEnd(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"min-content", "", `<span>XXX&shy;</><span>YYY</>`, "40x20 |0:@0XXX~ |10:@0YYY"},
		{"min-content", "", `<b>XXX&shy;</b>YYYYY ZZ`, "50x30 |0:@0XXX~ |10:@0YYYYY |20:@0ZZ"},
		{"min-content", "", `XXX&shy;<b>YYYYY</b>`, "50x20 |0:@0XXX~ |10:@0YYYYY"},
		{"min-content", "", `XXXX&shy;<b>YYYYY</b>ZZ`, "70x20 |0:@0XXXX~ |10:@0YYYYYZZ"},
		{"50px", "", `<span>XXX&shy;</><span>YYY</>`, "50x20 |0:@0XXX~ |10:@0YYY"},
		{"100px", "", `XXXX XXX&shy;<b>XXX</b> XX`, "100x20 |0:@0XXXX@50XXX~ |10:@0XXX@40XX"},
		{"60px", "text-align:right", `XX XX&shy;<span>YY</>`, "60x20 |0:@0XX@30XX~ |10:@40YY"},
		{"30px", "text-align:right", `XXX&shy;<b>YYY</b>`, "30x20 |0:@0XXX~ |10:@0YYY"},
	})
}

// TestSoftHyphenUnderHyphensNone: a line that breaks at any character may end
// after a soft hyphen although hyphens is none, and then shows its hyphen
// (ShapingLineBreaker::SetBreakOffset, platform/fonts/shaping/
// shaping_line_breaker.cc:210-224 @ a9f50e52, :214-228 @ feb46ee8, looks only at
// the character). Where the hyphen does not fit, the text before it breaks
// earlier. The numbers are Chrome 159's.
func TestSoftHyphenUnderHyphensNone(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"40px", "hyphens:none;word-break:break-all", `XXXX&shy;XX`, "40x20 |0:@0XXX |10:@0XXX"},
		{"50px", "hyphens:none;line-break:anywhere", `XXXXX&shy;XX XXXXX`, "50x30 |0:@0XXXX |10:@0XXX@40X |20:@0XXXX"},
		{"50px", "hyphens:none", `XX-XX<span style="line-break:anywhere">&shy;XX</span>`, "50x20 |0:@0XX- |10:@0XXXX"},
		{"50px", "hyphens:none", `XX-XX<span style="word-break:break-all">&shy;XX</span>`, "50x20 |0:@0XX- |10:@0XXXX"},
	})
}

// TestSoftHyphenBeforeWbr has the opportunity of a soft hyphen and that of a <wbr> at
// one place. The line ends after both, with the hyphen.
func TestSoftHyphenBeforeWbr(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		// At the end of the block the hyphen is removed (BreakLine,
		// core/layout/inline/line_breaker.cc:1050-1052 @ feb46ee8).
		{"20px", "", `XXX&shy;<wbr>`, "20x10 |0:@0XXX"},
		{"100px", "text-align:right", `XXX&shy;<wbr>YYYYYYYYY`, "100x20 |0:@60XXX~ |10:@10YYYYYYYYY"},
		{"30px", "text-align:right", `X<wbr>XXX&shy;<wbr>Y`, "30x30 |0:@20X |10:@0XXX~ |20:@20Y"},
	})
}

// TestTabInTextBrokenAgain breaks text with a tab in it a second time, because of what
// follows it: the tab keeps the width it has up to its stop.
func TestTabInTextBrokenAgain(t *testing.T) {
	const style = "white-space:pre-wrap;tab-size:8"
	checkLinePositions(t, []linePositionCase{
		{"95px", style, "X\tY&shy;Z", "95x20 |0:@0X |10:@0YZ"},
		{"130px", style, "X\tY ZZZ<span>XXX</>", "130x20 |0:@0X@80Y |10:@0ZZZXXX"},
		{"130px", style + ";text-align:right", "X\tY ZZZ<span>XXX</>", "130x20 |0:@40X@120Y |10:@70ZZZXXX"},
		{"130px", style + ";text-align:center", "X\tY ZZZ<span>XXX</>", "130x20 |0:@20X@100Y |10:@35ZZZXXX"},
	})
}

// TestHyphenOfTextBrokenAgainBeforeSpace breaks text again at a soft hyphen before a
// space, because of what follows it. The hyphen is there as at the first break
// (HandleOverflow breaks it with BreakText, core/layout/inline/
// line_breaker.cc:4212-4215 @ feb46ee8).
func TestHyphenOfTextBrokenAgainBeforeSpace(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"80px", "text-align:right", `XXX&shy; YYY<span>ZZ</>`, "80x20 |0:@40XXX~ |10:@30YYYZZ"},
		{"80px", "text-align:right", `XXX&shy; YYYZZ`, "80x20 |0:@40XXX~ |10:@30YYYZZ"},
	})
}

// TestBreakAnywhereAfterEmptyRubyColumn starts a line with a ruby column without a
// base. The text after it is on its line, since a line that only has empty
// results has no opportunity to go back to.
func TestBreakAnywhereAfterEmptyRubyColumn(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"0px", "line-break:anywhere", `<ruby><rt></rt></ruby>XY`, "0x20 |0:@0X |10:@0Y"},
		{"0px", "line-break:anywhere", `<ruby><rt>x</rt></ruby>XY`, "0x25 |0:@0x |5:@5X |15:@0Y"},
	})
}

// TestBreakAnywhereOfBreakAll overflows in text with word-break: break-all that may
// also break anywhere: the text is broken again, between any two characters
// (override_break_anywhere_, HandleOverflow, core/layout/inline/
// line_breaker.cc:4318-4324 @ feb46ee8).
func TestBreakAnywhereOfBreakAll(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"10px", "word-break:break-all;overflow-wrap:anywhere", `。、a`, "10x30 |0:@0。 |10:@0、 |20:@0a"},
		{"10px", "word-break:break-all", `。、a`, "10x20 |0:@0。、 |10:@0a"},
	})
}

// TestManySoftHyphens lays out text with thousands of soft hyphens within the time
// describeLayout gives a page: one that cannot be broken at, or each on a line of
// its own, in text that is measured for its min-content size and then broken.
func TestManySoftHyphens(t *testing.T) {
	for _, c := range []struct {
		name, width, content, want string
	}{
		{"before what overflows", "50px", "aaaaa" + strings.Repeat("&shy;", 40000) + "<span>cc</span>", "50x20"},
		{"in one word", "min-content", strings.Repeat("aa&shy;", 5000) + "aa", "30x50010"},
		{"in words", "min-content", strings.Repeat("aaa&shy;aaa ", 3000), "40x60000"},
	} {
		if got := describeLayout(t, ahemBlockPage("width:"+c.width, c.content), func(m *Box) string {
			return fmt.Sprintf("%gx%g", m.Width, m.Height)
		}); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestZeroWidthTextBrokenAgain checks that text without a width that is broken
// again before a padding that does not fit has no second line: Chrome 159 shows
// the rest of it nowhere (LineBreaker::HandleOverflow, core/layout/inline/
// line_breaker.cc:4135-4142 @ a9f50e52, :4204-4211 @ feb46ee8).
func TestZeroWidthTextBrokenAgain(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"50px", "", `<span style="font-size:0;padding-right:60px">aa bb</span>`, "50x10 |8:@0aa"},
		{"50px", "", `XXX<span style="font-size:0;padding-right:30px">aa bb</span> X`, "50x20 |0:@0XXX |8:@30aa |10:@0X"},
	})
}

// TestOverflowBeforeBlockInInline checks that content that does not fit moves
// below when a block-in-inline follows it, as before a <br>, and that the line
// before the block has no hyphen (LineBreaker::HandleBlockInInline,
// core/layout/inline/line_breaker.cc:3227-3232 @ a9f50e52, :3270-3275 @
// feb46ee8). Measured in Chrome 159.
func TestOverflowBeforeBlockInInline(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"100px", "", `<span>XXXX <span style="display:inline-block;width:80px"></span><div>X</div></span>`, "100x30 |0:@0XXXX |20:@0X"},
		{"40px", "", `<span>XX <span style="white-space:nowrap">XXX</span><div>X</div></span>`, "40x30 |0:@0XX |10:@0XXX |20:@0X"},
		{"50px", "", `<span>XX <E>XX</><E></><div>X</div></span>`, "50x30 |0:@0XX |10:@0XX |20:@0X"},
		{"50px", "", `<span>XX XX&shy;<div>X</div></span>`, "50x30 |0:@0XX |10:@0XX |20:@0X"},
		{"60px", "", `<span>XX XX&shy;<div>X</div></span>`, "60x20 |0:@0XX@30XX |10:@0X"},
		{"min-content", "", `<span>XX <span style="display:inline-block;width:30px"></span><div>X</div></span>`, "30x30 |0:@0XX |20:@0X"},
		{"max-content", "", `<span>XX XX&shy;<div>X</div>X</span>`, "50x40 |0:@0XX |10:@0XX |20:@0X |30:@0X"},
	})
}

// TestBreakAllAfterCombiningMark checks that a line of word-break: break-all
// does not end after a combining mark if it could end elsewhere. The opportunity
// is looked for backwards from the character that does not fit, and the iterator
// that starts after a mark takes the mark for the class before the break
// (LazyLineBreakIterator::NextBreakablePosition, platform/text/
// text_break_iterator.cc:277-281 @ a9f50e52, :296-300 @ feb46ee8). Measured in Chrome 159.
func TestBreakAllAfterCombiningMark(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"50px", "word-break:break-all", `XXX&#x301;XXX`, "50x20 |0:@0XXX\u0301XX |10:@0X"},
		{"30px", "word-break:break-all", `XXX&#x301;XXX`, "30x30 |0:@0XX |10:@0X\u0301XX |20:@0X"},
		{"20px", "word-break:break-all", `XXX&#x301;XXX`, "20x30 |0:@0XX |10:@0X\u0301X |20:@0XX"},
		{"20px", "word-break:break-all", `XX&#x301;XX&#x301;XX`, "20x40 |0:@0X |10:@0X\u0301X |20:@0X\u0301X |30:@0X"},
		{"40px", "word-break:break-all", `XX&#x301;XX&#x301;XX`, "40x20 |0:@0XX\u0301X |10:@0X\u0301XX"},
		{"40px", "word-break:break-all", `XX X&#x301;XX`, "40x20 |0:@0XX |10:@0X\u0301XX"},
		{"50px", "word-break:break-all", `XX X&#x301;X&#x301;X`, "50x20 |0:@0XX |10:@0X\u0301X\u0301X"},
		{"20px", "word-break:break-all", `X&#x301;X&#x301;X`, "20x10 |0:@0X\u0301X\u0301X"},
		{"10px", "word-break:break-all", `X&#x301;X&#x301;X`, "10x20 |0:@0X\u0301X\u0301 |10:@0X"},
	})
}

// TestNestedAtomicInlinesLaidOutOnce checks that an atomic inline is laid out
// once when its line is broken again to break at any character
// (LineBreaker::RetryAfterOverflow, core/layout/inline/line_breaker.cc:4366-4389
// @ feb46ee808abee961e9321277b70b55697d3f8ad), so that the layouts do not double
// at every level of nested ones. In Blink the layout cache of the box answers
// the second time.
func TestNestedAtomicInlinesLaidOutOnce(t *testing.T) {
	runs := func(depth int) int64 {
		return nestedLayoutRuns(t, "width:100px;overflow-wrap:anywhere", func(level int) string {
			return fmt.Sprintf(`<div style="display:inline-block;width:%dpx">`, 110+10*level)
		}, depth)
	}
	if once, twice := runs(6), runs(12); twice > 3*once {
		t.Errorf("12 nested inline-blocks took %d layouts, 6 took %d", twice, once)
	}
}

// TestLineBreakingWorkGrowsLinearly breaks a line of n items and one of 2n:
// each item, layout opportunity or character may be looked at a few times, not once
// for every other one. A line that overflows keeps its items on it, so each
// new one used to start a search through all of them.
func TestLineBreakingWorkGrowsLinearly(t *testing.T) {
	const n = 100
	steppedFloats := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `<div style="float:left;clear:left;width:%dpx;height:3px"></div>`, 900-i%50)
		}
		return b.String() + strings.Repeat("X", 60)
	}
	repeat := func(before, each, after string) func(int) string {
		return func(n int) string { return before + strings.Repeat(each, n) + strings.Repeat(after, n) }
	}
	for _, c := range []struct {
		name, style string
		content     func(n int) string
	}{
		{"a word of many spans", "width:100px", repeat("", "<span>X</span>", "")},
		{"spans that do not wrap", "width:100px;white-space:nowrap", repeat("", "<span>X</span>", "")},
		{"spans and spaces that do not wrap", "width:100px;white-space:nowrap", repeat("", "<span>X</span> ", "")},
		{"atomic inlines that do not wrap", "width:100px;white-space:nowrap", repeat("", `<span style="display:inline-block;width:20px"></span>`, "")},
		{"empty spans after an overflowing word", "width:40px", repeat("XXXXXXXX", "<b></b>", "")},
		{"nested spans around an overflowing word", "width:40px", repeat("XX ", "<b>X", "</b>")},
		{"floats narrower and narrower beside a long word", "width:1000px", steppedFloats},
		{"floats wider and wider beside a long word", "width:3000px", func(n int) string {
			var b strings.Builder
			for i := range n {
				fmt.Fprintf(&b, `<div style="float:left;clear:left;width:%dpx;height:3px"></div>`, 500+i)
			}
			return b.String() + strings.Repeat("X", 290)
		}},
		{"floats before the text", "width:1000px", func(n int) string {
			return strings.Repeat(`<span style="float:left;width:3px;height:3px"></span>`, n) + "X"
		}},
		{"ruby and text that do not wrap", "width:100px;white-space:nowrap", repeat("", "<ruby>XX<rt>ZZZZZZ</rt></ruby>X", "")},
		{"marks at the line's start", "width:5px", func(n int) string { return "X<br>" + strings.Repeat("\u0301", n) + "<span>X</span>" }},
		{"spaces of a justified line", "width:9000px;text-align-last:justify", repeat("", "X ", "")},
		{"marks each on a line of its own", "width:5px;line-break:anywhere", repeat("", "<span>\u1038</span>", "")},
		{"empty spans and atomic inlines after a text-indent that does not fit", "width:100px;text-indent:200px;white-space:nowrap", repeat("", "<b></b>", `<span style="display:inline-block"></span>`)},
		{"spaces that hang at the end of each line", "width:20px;white-space:pre-wrap", repeat("", "XX ", "")},
		{"floats after a word that overflows", "width:40px", repeat("XXXXXXXX", `<span style="float:left;width:3px;height:3px"></span>`, "")},
	} {
		work := func(n int) (steps int) {
			lineWork = &steps
			defer func() { lineWork = nil }()
			describeLayout(t, ahemBlockPage(c.style, c.content(n)), func(*Box) string { return "" })
			return steps
		}
		if once, twice := work(n), work(2*n); once < n || twice > 3*once {
			t.Errorf("%s: %d steps for %d, %d for %d", c.name, once, n, twice, 2*n)
		}
	}
}
