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
// size and characters are in Chrome 159.0.8154.59: "40x20 |0:@0XX |10:@0YX" is
// a block 40 wide and 20 high, with XX at the start of the line at y 0 and YX
// at the start of the one at y 10. A run of characters side by side has one
// "@x"; the spaces are left out. The content stands for: I U+3000; <n> a nowrap
// span and <PW> a pre-wrap one; <S>, <E> and <B> spans with a padding at the
// start, one at the end and borders on both sides; <m> a span with margins and
// <M-8> one with a negative end margin; <ib w> an inline-block w wide; <LD> and
// <FL> floats on the left, <C> one that clears them, <RD> and <F3> floats on
// the right, and <LR> one on each side.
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
	"<LD>", `<div style="float:left;width:20px;height:15px"></div>`,
	"<FL>", `<span style="float:left;width:20px;height:10px"></span>`,
	"<C>", `<span style="float:left;clear:left;width:10px;height:15px"></span>`,
	"<RD>", `<div style="float:right;width:25px;height:12px"></div>`,
	"<F3>", `<span style="float:right;width:30px;height:20px"></span>`,
	"<LR>", `<div style="float:left;width:10px;height:10px"></div><div style="float:right;width:20px;height:25px"></div>`)

// checkLinePositions lays out each case on its own.
func checkLinePositions(t *testing.T, cases []linePositionCase) {
	t.Helper()
	for _, c := range cases {
		page := ahemBlockPage("width:"+c.width+";"+c.style, linePositionNotation.Replace(c.content))
		if got := describeLayout(t, page, linePositions); got != c.want {
			t.Errorf("%q, %s, width %s:\n got %s\nwant %s", c.content, c.style, c.width, got, c.want)
		}
	}
}

// linePositions returns the size of m and the positions of the characters in
// it, in the notation of linePositionCase. Each character is 10 wide.
func linePositions(m *Box) string {
	type char struct {
		x, y float64
		r    rune
	}
	var chars []char
	for _, b := range collectTextBoxes(m, nil) {
		for i, r := range []rune(b.Text) {
			if !strings.ContainsRune(" \n\u00A0\u3000", r) {
				chars = append(chars, char{math.Round(b.X + float64(i)*10), math.Round(b.Y), r})
			}
		}
	}
	slices.SortStableFunc(chars, func(a, b char) int {
		return cmp.Or(cmp.Compare(a.y, b.y), cmp.Compare(a.x, b.x))
	})
	var s strings.Builder
	fmt.Fprintf(&s, "%gx%g", math.Round(m.Width), math.Round(m.Height))
	for i, c := range chars {
		startsLine := i == 0 || c.y != chars[i-1].y
		if startsLine {
			fmt.Fprintf(&s, " |%g:", c.y)
		}
		if startsLine || c.x != chars[i-1].x+10 {
			fmt.Fprintf(&s, "@%g", c.x)
		}
		s.WriteRune(c.r)
	}
	return s.String()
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
