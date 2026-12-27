package layout

import (
	"strings"
	"testing"
)

// clampBox makes a block a vertical -webkit-box with a line-clamp. The number of
// lines goes after it.
const clampBox = "display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:"

// clampedText makes four lines in a width of 100px.
const clampedText = "aaa bbb ccc ddd eee fff ggg"

// TestLineClampLines checks that a line-clamp ends the box after that many
// lines and puts an ellipsis in the last one, if more content follows; the lines
// after it are laid out as overflow (InlineLayoutAlgorithm's GetLineClampState
// and CreateLine, core/layout/inline/inline_layout_algorithm.cc:353-467 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLineClampLines(t *testing.T) {
	const unclamped = "100x40 |0:@0aaa@40bbb |10:@0ccc@40ddd |20:@0eee@40fff |30:@0ggg"
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "1", clampedText, "100x10 |0:@0aaa@40bbb… |10:@0ccc@40ddd |20:@0eee@40fff |30:@0ggg"},
		{"100px", clampBox + "2", clampedText, "100x20 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg"},
		{"100px", clampBox + "2;overflow:hidden", clampedText, "100x20 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg"},
		// The content ends in the last line, or before it.
		{"100px", clampBox + "4", clampedText, unclamped},
		{"100px", clampBox + "5", clampedText, unclamped},
		// No clamp.
		{"100px", clampBox + "none", clampedText, unclamped},
		{"100px", clampBox + "1;-webkit-box-orient:horizontal", clampedText, unclamped},
		{"100px", clampBox + "1;display:block", clampedText, unclamped},
		{"100px", clampBox + "1;display:flex;flex-direction:column", clampedText, unclamped},
		// block-axis is vertical.
		{"100px", clampBox + "1;-webkit-box-orient:block-axis", "aaa bbb ccc", "100x10 |0:@0aaa@40bbb… |10:@0ccc"},
		// The ellipsis takes the place of what does not fit beside it.
		{"80px", clampBox + "1", "aaa bbbb cc dd", "80x10 |0:@0aaa@40bbb… |10:@0cc@30dd"},
		{"40px", clampBox + "2", "aaaaaaa bbbbbbb cc", "40x20 |0:@0aaaaaaa |10:@0bbb… |20:@0cc"},
		{"5px", clampBox + "1", "a b", "5x10 |0:@0a… |10:@0b"},
		// It follows the text where the line is aligned, and may overflow.
		{"100px", clampBox + "1;text-align:right", "aaa bbb ccc", "100x10 |0:@30aaa@70bbb… |10:@70ccc"},
		{"100px", clampBox + "1;direction:rtl", "aaa bbb ccc", "100x10 |0:@20…aaa@70bbb |10:@70ccc"},
		// text-overflow does not change it (line_truncator.cc:82-107).
		{"100px", clampBox + "1;text-overflow:'xx'", "aaa bbb ccc", "100x10 |0:@0aaa@40bbb… |10:@0ccc"},
		{"100px", clampBox + "1;text-overflow:'xx';overflow:hidden", "aaaaaaaaaaaa ccc", "100x10 |0:@0aaaaaaaaa… |10:@0ccc"},
		{"30px", clampBox + "2;text-overflow:'x';overflow:hidden", "aaaa bbbb cc", "30x20 |0:@0aax |10:@0bb… |20:@0cc"},
		// The width has no room for the ellipsis.
		{"max-content", clampBox + "1", "aaa<br>bb", "30x10 |0:@0aa… |10:@0bb"},
	})
}

// TestLineClampLineBreaks checks the ellipsis of a line that a <br> or a
// preserved newline ends, or that holds nothing else, and that a line with no
// height is not counted (inline_layout_algorithm.cc:1517-1532 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLineClampLineBreaks(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "2", "aaa<br>bbb<br>ccc<br>ddd", "100x20 |0:@0aaa |10:@0bbb… |20:@0ccc |30:@0ddd"},
		{"100px", clampBox + "2", "aaa<br><br>ccc", "100x20 |0:@0aaa |10:@0… |20:@0ccc"},
		{"100px", clampBox + "2", "aaa<br>bbb<br>", "100x20 |0:@0aaa |10:@0bbb"},
		{"100px", clampBox + "1;white-space:pre", "aaa\nbbb", "100x10 |0:@0aaa… |10:@0bbb"},
		{"100px", clampBox + "2", `<div></div><div><span></span></div><div>aaa</div><div> </div><div>bbb ccc ddd eee</div>`,
			"100x20 |0:@0aaa |10:@0bbb@40ccc… |20:@0ddd@40eee"},
	})
}

// TestLineClampInNestedBlocks checks that the lines are counted through the
// blocks in the formatting context of the box, that each of them ends after the
// clamped line, and that the blocks after it are laid out from there
// (UpdateAfterLayout, core/layout/block_layout_algorithm.cc:4266-4362 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLineClampInNestedBlocks(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "3", `<div class=q>aaa bbb ccc</div><div class=q>` + clampedText + `</div><div class=q style="text-align:right">zzz</div>`,
			"100x30 |0:@0aaa@40bbb |10:@0ccc |20:@0aaa@40bbb… |30:@0ccc@40dddzzz |40:@0eee@40fff |50:@0ggg [0,0,100,20] [0,20,100,10] [0,30,100,10]"},
		{"100px", clampBox + "2", `<div class=q>aaa</div><div class=q><div class=q>bbb</div><div class=q>ccc ddd eee</div></div>`,
			"100x20 |0:@0aaa |10:@0bbb… |20:@0ccc@40ddd |30:@0eee [0,0,100,10] [0,10,100,10] [0,20,100,10]"},
		// The blocks end with the lines: nothing is clamped.
		{"100px", clampBox + "3", `<div class=q>aaa bbb ccc</div><div class=q>ddd</div>`,
			"100x30 |0:@0aaa@40bbb |10:@0ccc |20:@0ddd [0,0,100,20] [0,20,100,10]"},
		// A block after the last line, though it is empty.
		{"100px", clampBox + "1", `<div class=q>aaa</div><div class=q></div>`, "100x10 |0:@0aaa… [0,0,100,10] [0,10,100,0]"},
		{"100px", clampBox + "1", `<div class=q>aaa</div><div class=q style="height:15px"></div>`,
			"100x10 |0:@0aaa… [0,0,100,10] [0,10,100,15]"},
		// The margins after the clamped line are not in the box, its padding is.
		{"100px", clampBox + "2", `<p style="margin:6px 0">aaa</p><p class=q style="margin:6px 0">bbb ccc ddd</p><p>eee</p>`,
			"100x32 |6:@0aaa |22:@0bbb@40ccc… |32:@0ddd |42:@0eee [0,22,100,10]"},
		{"100px", clampBox + "1;padding:5px 0", `<p style="margin:0 0 20px">aaa bbb ccc</p>`, "100x20 |5:@0aaa@40bbb… |15:@0ccc"},
		{"100px", clampBox + "1;padding:5px 0", `<p style="margin:0 0 20px">aaa bbb</p>`, "100x40 |5:@0aaa@40bbb"},
		{"100px", clampBox + "1", `<div class=q style="padding:4px 0 6px">aaa bbb ccc</div>`, "100x20 |4:@0aaa@40bbb… |14:@0ccc [0,0,100,20]"},
		// Heights that are set are kept.
		{"100px", clampBox + "2;height:35px", clampedText, "100x35 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg"},
		{"100px", clampBox + "2;min-height:35px", clampedText, "100x35 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg"},
		{"100px", clampBox + "2;max-height:15px", clampedText, "100x15 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg"},
		{"100px", clampBox + "2", `<div class=q style="height:55px">` + clampedText + `</div><div class=q>zz</div>`,
			"100x55 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg |55:@0zz [0,0,100,55] [0,55,100,10]"},
	})
}

// TestLineClampListItems checks that the line of an outside list marker counts,
// also where nothing else is on it, and also of a list item with no height
// (line_breaker.cc:1153-1155 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLineClampListItems(t *testing.T) {
	const marker = `<ul style="margin:0;padding-left:20px"><li></li></ul>`
	const rest = `<div class=q>aaa bbb ccc</div>`
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "1", marker + rest, "100x10 |0:@7• |10:@0aaa@40bbb |20:@0ccc [0,10,100,10]"},
		{"100px", clampBox + "2", `<div>zz</div>` + marker + rest, "100x20 |0:@0zz |10:@7• |20:@0aaa@40bbb |30:@0ccc [0,20,100,10]"},
		{"100px", clampBox + "2", marker + rest, "100x20 |0:@7• |10:@0aaa@40bbb… |20:@0ccc [0,10,100,10]"},
		{"100px", clampBox + "1", strings.Replace(marker, "<li>", `<li style="height:0">`, 1) + rest, "100x0 |0:@0a@7•@10aa@40bbb |10:@0ccc [0,0,100,10]"},
		{"100px", clampBox + "1", strings.Replace(marker, "<li>", `<li style="list-style:none">`, 1) + rest, "100x10 |0:@0aaa@40bbb… |10:@0ccc [0,0,100,10]"},
	})
}

// TestLineClampBlockInInline checks the lines of a block in an inline box: they
// are counted, and not the line that holds the block.
func TestLineClampBlockInInline(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "2", `<span>aa<div class=q>bbb ccc ddd</div><b style="padding-left:50px">ee</b></span>`, "100x20 |0:@0aa |10:@0bbb@40ccc… |20:@0ddd@50ee [0,10,100,10]"},
		{"100px", clampBox + "2", `<span>aa<div class=q>bbb</div></span>`, "100x20 |0:@0aa |10:@0bbb [0,10,100,10]"},
		{"100px", clampBox + "2", `<span>aa<div class=q style="overflow:hidden">bbb ccc ddd</div>ee ff gg hh ii</span>`,
			"100x40 |0:@0aa |10:@0bbb@40ccc |20:@0ddd |30:@0ee@30ff@60gg… |40:@0hh@30ii [0,10,100,20]"},
	})
}

// TestLineClampFormattingContexts checks that the lines of a formatting context
// in the box are not counted, and that the box does not grow for its floats
// (block_layout_algorithm.cc:3627 and :1296-1303 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLineClampFormattingContexts(t *testing.T) {
	const tallFloat = `<span class=q style="float:left;width:30px;height:35px"></span>`
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "1", `<div class=q style="overflow:hidden">aaa bbb ccc</div><div class=q>ddd eee fff</div>`,
			"100x30 |0:@0aaa@40bbb |10:@0ccc |20:@0ddd@40eee… |30:@0fff [0,0,100,20] [0,20,100,10]"},
		{"100px", clampBox + "1", `<div class=q style="display:flow-root">aaa bbb ccc</div>`, "100x20 |0:@0aaa@40bbb |10:@0ccc [0,0,100,20]"},
		{"100px", clampBox + "1", `<div>aaa</div><div class=q style="overflow:hidden">bbb ccc ddd</div>`,
			"100x10 |0:@0aaa… |10:@0bbb@40ccc |20:@0ddd [0,10,100,20]"},
		// A clamped box in a clamped box has a clamp of its own.
		{"100px", clampBox + "2", `<div>aaa</div><div class=q style="` + clampBox + `1">bbb ccc ddd</div><div class=q style="padding-left:40px">eee fff ggg</div>`,
			"100x30 |0:@0aaa |10:@0bbb@40ccc… |20:@0ddd@40eee… |30:@40fff |40:@40ggg [0,10,100,10] [0,20,100,10]"},
		{"100px", clampBox + "2", tallFloat + clampedText, "100x20 |0:@30aaa@70bbb |10:@30ccc@70dd… |20:@30eee@70fff |30:@30ggg [0,0,30,35]"},
		{"100px", clampBox + "2", tallFloat + "aaa", "100x10 |0:@30aaa [0,0,30,35]"},
		{"100px", clampBox + "2", `<div class=q>` + tallFloat + `aaa</div>`, "100x10 |0:@30aaa [0,0,100,10] [0,0,30,35]"},
	})
}

// TestLineClampBoxSizes checks a clamped box as an inline block, a float and
// an item, and by its intrinsic sizes.
func TestLineClampBoxSizes(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		// The baseline of the inline block is that of the clamped line.
		{"160px", "", `xx<span class=q style="width:100px;` + clampBox + `2;display:-webkit-inline-box">` + clampedText + `</span>`,
			"160x20 |0:@20aaa@60bbb |10:@0xxccc@60ddd… |20:@20eee@60fff |30:@20ggg [20,0,100,20]"},
		{"160px", "", `xx<span class=q style="width:100px;` + clampBox + `2;display:-webkit-inline-box"><div>aaa</div><div>bbb ccc ddd</div><div style="padding-left:50px">eee</div></span>`,
			"160x20 |0:@20aaa |10:@0xxbbb@60ccc… |20:@20ddd@70eee [20,0,100,20]"},
		{"min-content", clampBox + "2", "aaa bb cc", "30x20 |0:@0aaa |10:@0bb… |20:@0cc"},
		{"max-content", clampBox + "2", "aaa bb cc", "90x10 |0:@0aaa@40bb@70cc"},
		{"100px", "height:30px", `<div class=q style="float:left;` + clampBox + `1">aaa bb<br>cc</div>dd`, "100x30 |0:@0aaa@40b…dd |10:@0cc [0,0,60,10]"},
		{"160px", "display:flex", `<div class=q style="width:100px;` + clampBox + `2">` + clampedText + `</div>`,
			"160x20 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg [0,0,100,20]"},
		{"100px", "display:grid", `<div class=q style="` + clampBox + `2">` + clampedText + `</div>`,
			"100x20 |0:@0aaa@40bbb |10:@0ccc@40ddd… |20:@0eee@40fff |30:@0ggg [0,0,100,20]"},
	})
}

// TestLineClampTextFit checks a clamped box that also fits its text to its
// width. The block is laid out first to measure the lines, and again without
// the clamp if it ends with the last line: the two must not call each other for
// ever.
func TestLineClampTextFit(t *testing.T) {
	const fit = ";line-height:10px;text-fit:grow consistent"
	checkLinePositions(t, []linePositionCase{
		{"100px", clampBox + "2" + fit, "aaa<br>bb", "100x20 |-12:@0aaa |-2:@0bb"},
		{"100px", clampBox + "2" + fit, "aaa<br>bb<br>c", "100x20 |-12:@0aaa |-2:@0bb |8:@0c |17:@67…"},
		{"100px", clampBox + "2" + fit, "<div class=q>aaa<br>bb</div>", "100x20 |-12:@0aaa |-2:@0bb [0,0,100,20]"},
	})
}

// TestLineClampInColumns checks that a clamped box is not broken between
// columns: it moves whole to the next one, and overflows one that is too low
// for it (LayoutBox::IsMonolithic, core/layout/layout_box.cc:3576 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A line-clamp value alone does not
// keep a box together.
func TestLineClampInColumns(t *testing.T) {
	const columns = "columns:2;column-gap:0;column-fill:auto;orphans:1;widows:1;height:"
	checkLinePositions(t, []linePositionCase{
		{"200px", columns + "30px", spacer20 + `<div class=q style="` + clampBox + `2">` + clampedText + `</div>`,
			"200x30 |0:@100aaa@140bbb |10:@100ccc@140ddd… |20:@100eee@140fff |30:@100ggg [100,0,100,20]"},
		{"200px", columns + "15px", `<div class=q style="` + clampBox + `3">` + clampedText + `</div>`,
			"200x15 |0:@0aaa@40bbb |10:@0ccc@40ddd |20:@0eee@40fff… |30:@0ggg [0,0,100,30]"},
		{"200px", columns + "15px", spacer20 + `<div class=q style="` + clampBox + `3">` + clampedText + `</div>`,
			"200x15 |0:@200aaa@240bbb |10:@200ccc@240ddd |20:@200eee@240fff… |30:@200ggg [200,0,100,30]"},
		{"200px", columns + "30px", spacer20 + `<div style="` + clampBox + `2;display:block">` + clampedText + `</div>`,
			"200x30 |0:@100ccc@140ddd |10:@100eee@140fff |20:@0aaa@40bbb@100ggg"},
	})
}

// TestLineClampVertical checks the block sizes of a clamped box, and of the
// blocks in it, in a vertical writing mode.
func TestLineClampVertical(t *testing.T) {
	const content = `<div class=q>aaa</div><div class=q>` + clampedText + `</div>`
	for wm, want := range map[string]string{
		"vertical-rl": "30x100 [0,0,20,100] [20,0,10,100]",
		"vertical-lr": "30x100 [0,0,10,100] [10,0,20,100]",
	} {
		page := ahemBlockPage("height:100px;writing-mode:"+wm+";width:max-content;"+clampBox+"3", content)
		got := describeLayout(t, page, func(m *Box) string {
			return sizeNotation(m) + strings.Join(markedBoxes(m), "")
		})
		if got != want {
			t.Errorf("%s: got %s, want %s", wm, got, want)
		}
	}
}
