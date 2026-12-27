package layout

import (
	"strings"
	"testing"
)

// Letter-spacing and word-spacing are part of the advances of the shape
// result: InlineNode::ShapeText and LineBreaker::ShapeText add them where they
// shape a text (ShapeResult::ApplySpacing, platform/fonts/shaping/
// shape_result.cc:1171 @ feb46ee808abee961e9321277b70b55697d3f8ad), so every
// width layout takes from a result has them. The sizes and positions in this
// file are Chrome 159's.

// The boxes of a text, with the spacing of each character where
// ShapeResultSpacing::ComputeSpacing puts it (platform/fonts/shaping/
// shape_result_spacing.cc:104 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestLetterAndWordSpacing(t *testing.T) {
	for _, c := range []struct {
		name, style, content, want string
	}{
		// Each character has its spacing after it, the last one as well.
		{"letter-spacing", "letter-spacing:5px", "abc", "abc@0+45"},
		{"over a tag", "letter-spacing:1px", "x<span>y</span>", "x@0+11 y@11+11"},
		{"none in a box of the text", "letter-spacing:5px", `ab<span style="letter-spacing:0">c</span>d`, "ab@0+30 c@30+10 d@40+15"},
		{"over a ruby", "letter-spacing:5px;line-height:1", `a<ruby>b</ruby>c`, "a@0+15 b@15+15 c@30+15"},
		{"with word-spacing", "letter-spacing:5px;word-spacing:7px", "ab cd&nbsp;ef", "ab cd\u00A0ef@0+134"},

		// The start of the text has no word-spacing, unless it is a
		// no-break space or the block preserves white space.
		{"preserved space at the start", "word-spacing:7px", `<span style="white-space:pre"> ab</span> c`, " ab@0+30  c@30+27"},
		{"preserved space after a collapsed one", "word-spacing:7px", ` <span style="white-space:pre"> ab</span> c`, " ab@0+30  c@30+27"},
		{"no-break space at the start", "word-spacing:7px", "&nbsp;ab c", "\u00A0ab c@0+64"},
		{"space at the start of a block that preserves", "word-spacing:7px;white-space:pre", " ab c", " ab c@0+64"},

		{"at the end of a line that breaks", "letter-spacing:5px;width:90px", "abc def", "abc@0+45 | def@0+45"},
		{"all fits, the last spacing too", "letter-spacing:5px;width:105px", "abc def", "abc def@0+105"},
		{"all but the last spacing fits", "letter-spacing:5px;width:104px", "abc def", "abc@0+45 | def@0+45"},
		{"right-aligned", "letter-spacing:5px;width:85px;text-align:right", "abc", "abc@40+45"},
		{"centered", "letter-spacing:5px;width:85px;text-align:center", "abc", "abc@20+45"},
		// The space between them, wider by 15px, is a box of its own.
		{"justified", "letter-spacing:5px;width:120px;text-align:justify", "abc def ghi", "abc@0+45 def@75+45 | ghi@0+45"},
		{"right to left", "letter-spacing:5px;width:85px;direction:rtl;unicode-bidi:bidi-override", "abc", "cba@40+45"},

		{"in generated content", "letter-spacing:.5em", `<style>#m::before{content:"X X"}</style>`, "X X@0+45"},
		{"in generated content on a ::first-line", "letter-spacing:.5em", `<style>#m::before{content:"X X"}#m::first-line{color:green}</style>`, "X X@0+45"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := describeLayout(t, ahemBlockPage(c.style, c.content), textBoxLines); got != c.want {
				t.Errorf("%q, %s:\n got %s\nwant %s", c.content, c.style, got, c.want)
			}
		})
	}
}

// The min-content size of a letter-spaced text with characters that have no
// width: they get no spacing, and keep none from the characters before them.
func TestLetterSpacingMinContent(t *testing.T) {
	const style = "letter-spacing:5px;hyphens:none;width:min-content"
	for _, c := range []struct{ content, want string }{
		{"ab&lrm;c&rlm; de", "45: "},
		{"ab&shy;c de", "45: "},
		{"ab<span>&shy;c</span> de", "45: "},
		// The soft hyphen at the end of the line shows as a hyphen, which no
		// spacing follows.
		{"abc&shy; de", "55: "},
		{"ab&#x202d;cd&#x202c; e", "60: "},
	} {
		got := describeLayout(t, ahemBlockPage(style, c.content), lineTexts)
		if !strings.HasPrefix(got, c.want) {
			t.Errorf("%q is %s wide, want %s", c.content, got, c.want)
		}
	}
}

// Letter-spacing that takes away the whole width of the characters leaves
// nothing that does not fit, so no line breaks, even where any two characters
// may be parted.
func TestLetterSpacingToNoWidth(t *testing.T) {
	const content = "abc def ghi jkl"
	for _, style := range []string{
		"letter-spacing:-10px;width:100px",
		"letter-spacing:-10px;width:5px",
		"letter-spacing:-10px;width:0",
		"letter-spacing:-10px;width:0;word-break:break-all",
		"letter-spacing:-10px;width:0;overflow-wrap:anywhere",
		"letter-spacing:-10px;width:min-content",
		"letter-spacing:-10px;width:max-content",
		"letter-spacing:-12px;width:20px",
		"letter-spacing:-12px;width:5px;word-break:break-all",
		"letter-spacing:-12px;width:min-content",
	} {
		if got, want := describeLayout(t, ahemBlockPage(style, content), textBoxLines), content+"@0+0"; got != want {
			t.Errorf("%s:\n got %s\nwant %s", style, got, want)
		}
	}
}
