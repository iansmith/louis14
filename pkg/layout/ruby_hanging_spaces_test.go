package layout

import "testing"

// TestSpacesHangInRubyWithoutText checks that a tab or preserved spaces at the
// start of what a ruby without ruby-text has on a line hang when they do not
// fit. HandleText takes them off the line and leaves them to
// HandleTrailingSpaces (core/layout/inline/line_breaker.cc:1480-1493 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Going back to the open of the ruby
// column instead starts every following line at the same place.
func TestSpacesHangInRubyWithoutText(t *testing.T) {
	for _, c := range []linePositionCase{
		{"30px", preWrapStyle, `X<ruby q>&#9;X X</ruby>`, "30x20 |0:@0X |10:@0X@20X [0,10,30,10] [10,0,70,10]"},
		{"30px", preWrapStyle, `X<ruby q>&#9;&#9;&#9;X X</ruby>`, "30x20 |0:@0X |10:@0X@20X [0,10,30,10] [10,0,230,10]"},
		{"30px", preWrapStyle, `<ruby q>&#9;X X</ruby>`, "30x20 |10:@0X@20X [0,0,80,10] [0,10,30,10]"},
		{"30px", preWrapStyle, `<ruby q>    X X</ruby>`, "30x20 |10:@0X@20X [0,0,40,10] [0,10,30,10]"},
		{"30px", preWrapStyle, `XXX<ruby q> X X</ruby>`, "30x20 |0:@0XXX |10:@0X@20X [0,10,30,10] [30,0,10,10]"},
		{"30px", preWrapStyle, `XXX<ruby q>  X</ruby>`, "30x20 |0:@0XXX |10:@0X [0,10,10,10] [30,0,20,10]"},
		{"30px", preWrapStyle, `X<ruby q>&#9;</ruby>X`, "30x20 |0:@0X |10:@0X [10,0,70,10]"},
		{"30px", preWrapStyle, `XX<ruby>X</ruby><ruby q>&#9;X</ruby>`, "30x20 |0:@0XXX |10:@0X [0,10,10,10] [30,0,50,10]"},
		{"30px", preWrapStyle, `X<ruby><ruby q>&#9;X X</ruby></ruby>`, "30x20 |0:@0X |10:@0X@20X [0,10,30,10] [10,0,70,10]"},
		{"30px", preWrapStyle, `X<ruby q><b>&#9;</b>X X</ruby>`, "30x20 |0:@0X |10:@0X@20X [0,10,30,10] [10,0,70,10]"},
		{"30px", preWrapStyle, `X<ruby q>&#9;<ib 20></></ruby>`, "30x22 |0:@0X [0,12,20,10] [10,0,70,10]"},
		{"30px", preWrapStyle, `X<ruby q>&#9;</ruby><br>X`, "30x20 |0:@0X |10:@0X [10,0,70,10]"},
		{"30px", preWrapStyle, `X<ruby q>&#9;<wbr>X</ruby>`, "30x20 |0:@0X |10:@0X [0,10,10,10] [10,0,70,10]"},
		{"30px", preWrapStyle, `X<ruby q>X X&#9;</ruby>X`, "30x30 |0:@0XX |10:@0X |20:@0X [0,10,80,10] [10,0,20,10]"},
		// With ruby-text, a ruby does not break inside.
		{"30px", preWrapStyle, `X<ruby q>&#9;X X<rt></rt></ruby>`, "30x10 |0:@0X@80X@100X [10,0,100,10]"},
		{"30px", preWrapStyle + ";tab-size:0", `X<ruby q>&#9;X X</ruby>`, "30x20 |0:@0XX |10:@0X [0,10,10,10] [10,0,20,10]"},
		{"30px", preWrapStyle + ";tab-size:99", `X<ruby q>&#9;X X</ruby>`, "30x20 |0:@0X |10:@0X@20X [0,10,30,10] [10,0,980,10]"},
		{"30px", preWrapStyle + ";direction:rtl", `X<ruby q>&#9;X X</ruby>`, "30x20 |0:@20X |10:@0X@20X [-50,0,70,10] [0,10,30,10]"},
		{"0px", preWrapStyle, `X<ruby q>&#9;X X</ruby>`, "0x30 |0:@0X |10:@0X |20:@0X [0,10,20,10] [0,20,10,10] [10,0,70,10]"},
		{"min-content", preWrapStyle, `X<ruby q>&#9;X X</ruby>`, "10x30 |0:@0X |10:@0X |20:@0X [0,10,20,10] [0,20,10,10] [10,0,70,10]"},
		{"max-content", preWrapStyle, `X<ruby q>&#9;X X</ruby>`, "110x10 |0:@0X@80X@100X [10,0,100,10]"},
		{"30px", preWrapStyle + ";overflow-wrap:anywhere", `X<ruby q>&#9;XXXX</ruby>`, "30x30 |0:@0X |10:@0XXX |20:@0X [0,10,30,10] [0,20,10,10] [10,0,70,10]"},
		{"30px", "white-space:break-spaces", `X<ruby q>&#9;X X</ruby>`, "30x20 |0:@0X |10:@0X@20X [0,10,30,10] [10,0,70,10]"},
		{"30px", "white-space:pre-line", `X<ruby q>&#9;X X</ruby>`, "30x20 |0:@0X@20X |10:@0X [0,10,10,10] [10,0,20,10]"},
	} {
		t.Run(c.width+" "+c.style+" "+c.content, func(t *testing.T) {
			c.content = inlineBoxNotation.Replace(c.content)
			// describeLayout gives up on a layout that never ends but leaves it
			// running and allocating: this fails before it starts.
			for _, width := range []float64{0, 30} {
				canBreakAfterCase{width: width, style: c.style, markup: linePositionNotation.Replace(c.content)}.
					breakIntoLines(t, LineBreakerContent, false, func(*LineBreaker, *LineInfo) {})
			}
			checkLinePositions(t, []linePositionCase{c})
		})
	}
}
