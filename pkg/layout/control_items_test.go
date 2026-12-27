package layout

import (
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// controlText writes the text of a control item: ~ for U+200B, and a line feed
// and a tab as their escapes.
var controlText = strings.NewReplacer("\u200B", "~", "\n", `\n`, "\t", `\t`)

// describeInlineItems writes the items CollectInlines makes of a block with
// style and content: a text item as its quoted text, a control item as
// controlText does, and < and > for the tags of an inline box.
func describeInlineItems(t *testing.T, style, content string) string {
	t.Helper()
	doc, err := html.Parse(ahemBlockPage(style, content))
	if err != nil {
		t.Fatalf("parse %q: %v", content, err)
	}
	data := CollectInlines(buildTestTree(doc.Root.ElementByID("m"), css.ApplyStylesToDocument(doc, 800, 600)))
	var items []string
	for _, item := range data.Items {
		text := data.TextContent[item.StartOffset:item.EndOffset]
		switch item.Type {
		case InlineItemText:
			items = append(items, fmt.Sprintf("%q", text))
		case InlineItemControl:
			items = append(items, controlText.Replace(text))
		case InlineItemOpenTag:
			items = append(items, "<")
		case InlineItemCloseTag:
			items = append(items, ">")
		default:
			items = append(items, fmt.Sprintf("?%d", item.Type))
		}
	}
	return strings.Join(items, " ")
}

// TestControlItems checks which characters are control items: a <wbr>, a run
// of preserved tabs, a forced break, and the break opportunities the builder
// generates, one where white space that wraps collapses with a space that does
// not, and one after the preserved spaces that start a line (InlineItemsBuilder
// ::AppendBreakOpportunity, AppendPreserveWhitespace, AppendCollapseWhitespace
// and InsertBreakOpportunityAfterLeadingPreservedSpaces, core/layout/inline/
// inline_items_builder.cc:1228, :1058, :802 and :1033 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1233, :1063, :806 and :1038 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestControlItems(t *testing.T) {
	const nowrap, normal = `<b style="white-space:nowrap">`, `<b style="white-space:normal">`
	for _, c := range []struct{ style, content, want string }{
		{"", "XX<wbr>XX", `"XX" ~ "XX"`},
		{"", "XX\tXX", `"XX XX"`},
		{"white-space:pre-wrap", "XX\tXX", `"XX" \t "XX"`},
		{"white-space:pre", "\t\tXX \t", `\t\t "XX " \t`},
		{"white-space:pre-wrap", "\t\nXX", `\t \n "XX"`},
		{"white-space:pre-line", "XX\tXX", `"XX XX"`},

		{"", nowrap + "XX </b> XX", `< "XX " > ~ "XX"`},
		{"", nowrap + "XX </b> ", `< "XX" > ~`},
		{"", nowrap + "XX </b> <i> XX</i>", `< "XX " > ~ < ~ "XX" >`},
		{"", nowrap + "XX</b> XX", `< "XX" > " XX"`},
		{"", nowrap + "XX </b>XX", `< "XX " > "XX"`},
		{"", "XX " + nowrap + " XX</b>", `"XX " < "XX" >`},
		{"", nowrap + "XX </b>" + nowrap + " XX</b>", `< "XX " > < "XX" >`},
		{"", nowrap + "XX<wbr> </b> XX", `< "XX" ~ " " > ~ "XX"`},
		{"white-space:nowrap", "XX " + normal + " XX</b>", `"XX " < ~ "XX" >`},
		{"white-space:pre", "XX " + normal + " XX</b>", `"XX " < " XX" >`},

		{"white-space:pre-wrap", "  XX", `"  " ~ "XX"`},
		{"white-space:break-spaces", "  XX  XX", `"  " ~ "XX  XX"`},
		{"white-space:pre-wrap", "  ", `"  " ~`},
		{"white-space:pre-wrap", "XX\n  XX", `"XX" \n "  " ~ "XX"`},
		{"white-space:pre-wrap", " \n\n \tXX", `" " ~ \n \n " " ~ \t "XX"`},
		{"white-space:pre-wrap", "XX<br> XX", `"XX" \n " " ~ "XX"`},
		{"white-space:pre-wrap", "\t XX", `\t " XX"`},
		{"white-space:pre-wrap", "XX<b> XX</b>", `"XX" < " XX" >`},
		{"white-space:pre", "  XX", `"  XX"`},
	} {
		if got := describeInlineItems(t, c.style, c.content); got != c.want {
			t.Errorf("%q, %s:\n got %s\nwant %s", c.content, c.style, got, c.want)
		}
	}
}

// TestGeneratedBreakOpportunityPositions checks that a line can end after a
// space that does not wrap where white space that does was collapsed into it:
// "collapsed spaces are zero advance width, invisible, but retain their soft
// wrap opportunity" (AppendCollapseWhitespace, core/layout/inline/
// inline_items_builder.cc:861-882 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :865-886 @ feb46ee808abee961e9321277b70b55697d3f8ad). The positions are
// Chrome 159's.
func TestGeneratedBreakOpportunityPositions(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"40px", "", `<n>XXX </> XXXX`, "40x20 |0:@0XXX |10:@0XXXX"},
		{"40px", "line-break:anywhere", `<n>XXX </> XXXX`, "40x20 |0:@0XXX |10:@0XXXX"},
		{"min-content", "", `<n>XXX </> XXXX`, "40x20 |0:@0XXX |10:@0XXXX"},
		{"min-content", "line-break:anywhere", `<n>XXX </> XXXX`, "30x30 |0:@0XXX |10:@0XXX |20:@0X"},
		{"min-content", "line-break:anywhere", `<n>XX&shy;XXX </> <span style="padding:0 6px">XXXX</>`, "50x30 |0:@0XXXXX |10:@6XXX |20:@0X"},
		{"30px", "", `<n>XX </><b> </b>XX`, "30x20 |0:@0XX |10:@0XX"},
		{"30px", "", `<n>XX </><b> XX</b>`, "30x20 |0:@0XX |10:@0XX"},
		{"30px", "", `<n>XX </><n> </> XX`, "30x20 |0:@0XX |10:@0XX"},
		{"30px", "white-space:nowrap", `XX <span style="white-space:normal"> XX</>`, "30x20 |0:@0XX |10:@0XX"},
		{"30px", "", `<n>XX XX </> XX`, "30x20 |0:@0XX@30XX |10:@0XX"},
		{"30px", "", `<n>XX </><span style="position:absolute"></> XX`, "30x20 |0:@0XX |10:@0XX"},
		{"40px", "white-space:pre-line", "<n>XX\n</> XX XX", "40x30 |0:@0XX |10:@0XX |20:@0XX"},
		// Paragraphs in which the text after the opportunity breaks anywhere.
		{"30px", "hyphens:none", `<span style="line-break:anywhere">XX</>  <n>あ。い <span style="margin-left:-8px">&shy;XX XX&shy;XXX</> </>  <span style="line-break:anywhere">X&nbsp;<span style="white-space:break-spaces">XX<wbr>XX   </></>XX　XX　XX-XX X`,
			"30x100 |0:@0XX |10:@0あ。い@32XX@62XXXXX |20:@0X@20X |30:@0XXX |50:@0XX |60:@0XX |70:@0XX- |80:@0XX |90:@0X"},
		{"75px", "word-break:break-word", `(XX) <E>X&nbsp; </>  <n>あい <S> XX-XX　「あ」 <b>XXX&shy; XXX&shy;</b> </> </> あ。い <span style="line-break:anywhere">XXX,　X</>`,
			"75x40 |0:@0(XX)@50X |10:@0あい@36XX-XX@96「あ」@136XXX@176XXX |20:@0あ。い@40XXX |30:@0,@20X"},
		{"min-content", "line-break:anywhere", `あいうXX あ。いあいうXX <span style="padding:0 6px">&shy;XX <n>XX&shy;XXX<S> XXX</> </></> <span style="padding:0 6px">あいうXX　X</>`,
			"102x40 |0:@0あいうXX@60あ。いあ |10:@0いうXX@56XX |20:@0XXXXX@66XXX |30:@6あいうXX@66X"},
		{"55px", "overflow-wrap:anywhere", `「あ」あいうXX <n>XX&shy;XXX あいうXX </> <b>XXX <PW>XXX　XX </><div>X</div></b>`,
			"55x70 |0:@0「あ」あい |10:@0うXX |20:@0XXXXX@60あいうXX |30:@0XXX |40:@0XXX |50:@0XX |60:@0X"},

		// The space before is one that wraps, stays or is not there.
		{"30px", "", `<n>XX </><PW> XX</>`, "30x20 |0:@0XX |10:@0XX"},
		{"30px", "", `<n>XX </><n> XX</> XX`, "30x20 |0:@0XX@30XX |10:@0XX"},
		{"30px", "", `<n>XX<br></> XX`, "30x20 |0:@0XX |10:@0XX"},

		// The spaces before it keep the letter spacing after the last of them.
		{"200px", "white-space:pre-wrap;letter-spacing:10px", `  X`, "200x10 |0:@40X"},
		{"200px", "white-space:pre-wrap;letter-spacing:10px", `X<br>  X`, "200x20 |0:@0X |10:@40X"},

		// Letter spacing before an opportunity follows no zero-width
		// character, no combining mark and no letter of a cursive script.
		{"200px", "letter-spacing:2px", `&#x200B;X <wbr>X`, "200x10 |0:@0\u200bX@24X"},
		{"200px", "letter-spacing:2px", `X&#x2060;<wbr><b>X</b>`, "200x10 |0:@0X\u2060X"},
		{"200px", "letter-spacing:2px", `Xe&#x301;<wbr>X`, "200x10 |0:@0Xe\u0301@24X"},
		{"200px", "letter-spacing:2px", `ا<wbr>X`, "200x10 |0:@0اX"},
	})
}

// TestTabItemPositions checks that a line with preserved tabs is broken as
// text is, now that they are items of their own (LineBreaker::
// HandleControlItem hands them to HandleText, core/layout/inline/
// line_breaker.cc:2944 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2980 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The positions are Chrome 159's.
func TestTabItemPositions(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		// A tab that does not hang is no part of the word before it.
		{"min-content", "white-space:break-spaces", `XX&#9;XX`, "80x20 |0:@0XX |10:@0XX"},
		{"min-content", "white-space:pre-wrap", `XX&#9;XX`, "20x20 |0:@0XX |10:@0XX"},
		{"min-content", "white-space:pre-wrap", `XX &#9; &#9;XX`, "20x20 |0:@0XX |10:@0XX"},
		{"max-content", "white-space:pre-wrap", `XX&#9;XX`, "100x10 |0:@0XX@80XX"},
		{"max-content", "white-space:pre-wrap", `XX&#9;`, "80x10 |0:@0XX"},
		{"30px", "white-space:pre-wrap", `XX&#9;XX`, "30x20 |0:@0XX |10:@0XX"},
		{"60px", "white-space:pre-wrap", `XX&#9;&#9;&#9;XX`, "60x20 |0:@0XX |10:@0XX"},
		{"100px", "white-space:pre-wrap", `XX &#9; XX`, "100x20 |0:@0XX |10:@0XX"},
		{"80px", "white-space:break-spaces", `XX&#9;&#9;XX`, "80x30 |0:@0XX |20:@0XX"},
		{"100px", "white-space:pre-wrap;text-align:right", `XX&#9;`, "100x10 |0:@20XX"},
		{"200px", "white-space:pre-wrap;text-align:justify;text-align-last:justify", `XX&#9; XX XX&#9;&#9;X`, "200x20 |0:@0XX@130XX@180XX |10:@0X"},
		{"100px", "white-space:pre-wrap;overflow-wrap:anywhere", `XX&#9;XXXXX`, "100x20 |0:@0XX |10:@0XXXXX"},
		{"100px", "white-space:pre-wrap;line-break:anywhere", `XX&#9;XXXXX`, "100x20 |0:@0XX@80XX |10:@0XXX"},

		// Tab stops are measured from the edge of the block, not from where
		// floats and text-indent let the line start.
		{"200px", "white-space:pre", `<span style="float:left;width:20px;height:10px"></>XX&#9;XX`, "200x10 |0:@20XX@80XX"},
		{"200px", "white-space:pre", `<span style="float:left;width:20px;height:10px"></>XX&#9;<b>XX</b>`, "200x10 |0:@20XX@80XX"},
		{"200px", "white-space:pre;direction:rtl", `<span style="float:right;width:20px;height:10px"></>XX&#9;XX`, "200x10 |0:@100XX@160XX"},
		{"200px", "white-space:pre-wrap;text-indent:15px", `<span style="float:left;width:20px;height:10px"></>XX&#9;XX`, "200x10 |0:@35XX@80XX"},
		{"200px", "white-space:pre-wrap", `XX <span style="float:left;width:20px;height:10px"></>XX&#9;XX`, "200x10 |0:@20XX@50XX@80XX"},
		{"150px", "white-space:pre-wrap;text-indent:-8px", `&#9;XX&#9;XX`, "150x10 |0:@0XX@80XX"},
		{"150px", "white-space:pre-wrap;text-indent:-8px", `&#9;&#9;XX`, "150x10 |0:@80XX"},

		// The first tab is at least half a space wide, else it goes to the
		// stop after the next.
		{"200px", "white-space:pre-wrap;tab-size:33px", `XXX&#9;X`, "200x10 |0:@0XXX@66X"},
		{"200px", "white-space:pre-wrap;tab-size:35px", `XXX&#9;X`, "200x10 |0:@0XXX@35X"},
		{"200px", "white-space:pre-wrap;tab-size:33px", `XXX&#9;&#9;X`, "200x10 |0:@0XXX@99X"},
		{"200px", "white-space:pre-wrap;tab-size:4px", `X&#9;&#9;X`, "200x10 |0:@0X@20X"},
		{"200px", "white-space:pre-wrap;tab-size:33px;direction:rtl", `XXX&#9;X`, "200x10 |0:@124X@170XXX"},
		{"200px", "white-space:pre-wrap;text-indent:-2px", `&#9;X`, "200x10 |0:@80X"},
		{"min-content", "white-space:break-spaces;tab-size:33px", `XXX&#9;X`, "66x20 |0:@0XXX |10:@0X"},
		{"max-content", "white-space:pre-wrap;tab-size:33px", `XXX&#9;X`, "76x10 |0:@0XXX@66X"},

		// Stops counted in spaces are apart by the spacing of a space too.
		{"200px", "white-space:pre-wrap;tab-size:4;letter-spacing:3px", `X&#9;X`, "200x10 |0:@0X@52X"},
		{"max-content", "white-space:pre-wrap;tab-size:4;word-spacing:5px", `XX&#9;X`, "70x10 |0:@0XX@60X"},
		{"200px", "white-space:pre-wrap;tab-size:33px;letter-spacing:3px", `X&#9;X`, "200x10 |0:@0X@33X"},
		// Where tab-size is 0 the stops are the letter spacing apart.
		{"max-content", "white-space:pre-wrap;tab-size:0", `XX&#9;XX`, "40x10 |0:@0XXXX"},
		{"max-content", "white-space:pre-wrap;tab-size:0px", `XX&#9;&#9;XX`, "40x10 |0:@0XXXX"},
		{"200px", "white-space:pre-wrap;tab-size:0;letter-spacing:3px", `&#9;&#9;X`, "200x10 |0:@9X"},
		// The text before a tab keeps the letter spacing after its last
		// character.
		{"200px", "white-space:pre-wrap;tab-size:20px;letter-spacing:10px", `X&#9;X`, "200x10 |0:@0X@40X"},
		{"200px", "white-space:pre-wrap;tab-size:40px;letter-spacing:10px", `X &#9;X`, "200x10 |0:@0X@80X"},
		{"200px", "white-space:pre;tab-size:20px;letter-spacing:10px", `X&shy;&#9;X`, "200x10 |0:@0X@40X"},
		{"200px", "white-space:pre;tab-size:20px;letter-spacing:10px;direction:rtl", `X&#9;<span style="letter-spacing:0">X</span>`, "200x10 |0:@150X@180X"},
		{"max-content", "white-space:pre;tab-size:20px;letter-spacing:10px", `X&#9;`, "40x10 |0:@0X"},
		{"200px", "white-space:pre-wrap;tab-size:0;letter-spacing:5px", `X&#9;X`, "200x10 |0:@0X@20X"},
		// The stops are counted in spaces of the block, whatever the inline box
		// of the tab has (InlineNode::FontForTab, core/layout/inline/
		// inline_node.cc:2394-2402 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
		// :2380-2388 @ feb46ee808abee961e9321277b70b55697d3f8ad), but as many
		// as its own tab-size says.
		{"300px", "white-space:pre", `<i style="letter-spacing:4px">X&#9;X</i>`, "300x10 |0:@0X@80X"},
		{"300px", "white-space:pre", `<i style="letter-spacing:4px">X&#9;&#9;X</i>`, "300x10 |0:@0X@160X"},
		{"300px", "white-space:pre;letter-spacing:5px", `<i style="letter-spacing:0">X&#9;&#9;X</i>`, "300x10 |0:@0X@240X"},
		{"300px", "white-space:pre;letter-spacing:4px", `<i style="letter-spacing:0">X&#9;X</i>`, "300x10 |0:@0X@112X"},
		{"300px", "white-space:pre;word-spacing:5px", `<i style="word-spacing:0">X&#9;X</i>`, "300x10 |0:@0X@120X"},
		{"500px", "white-space:pre", `<i style="font-size:20px">X&#9;X</i>`, "500x20 |0:@0X@80X"},
		{"500px", "white-space:pre", `<i style="font-size:20px">X&#9;&#9;X</i>`, "500x20 |0:@0X@160X"},
		{"max-content", "white-space:pre", `<i style="font-size:20px">X&#9;X</i>`, "100x20 |0:@0X@80X"},
		{"300px", "white-space:pre", `<i style="tab-size:4">X&#9;X</i>`, "300x10 |0:@0X@40X"},
		{"300px", "white-space:pre", `<i style="tab-size:0;letter-spacing:4px">X&#9;X</i>`, "300x10 |0:@0X@14X"},
		{"300px", "white-space:pre", `<i style="display:inline-block;letter-spacing:4px">X&#9;X</i>`, "300x10 |0:@0X@112X"},
		{"300px", "white-space:pre;tab-size:33px", `XXX<i style="font-size:20px">&#9;X</i>`, "300x20 |0:@66X |8:@0XXX"},
		{"300px", "white-space:pre;tab-size:33px;font-size:20px", `<i style="font-size:10px">XXX&#9;X</i>`, "300x20 |8:@0XXX@66X"},
		{"300px", "white-space:break-spaces;letter-spacing:10px", `XXXX<wbr><i style="letter-spacing:4px">X&#9;X</i>`, "300x10 |0:@0XXXX@80X@160X"},
		// Tabs of no width make a line box too.
		{"200px", "white-space:pre-wrap;tab-size:0", `&#9;`, "200x10"},
		{"200px", "white-space:break-spaces;tab-size:0", `X<br><b>&#9;</b>`, "200x20 |0:@0X"},

		// A float counts on the side the line's own base direction starts on.
		{"200px", "white-space:pre;unicode-bidi:plaintext", `<i style="float:left;width:20px;height:20px"></i>&#x200F;X&#9;X`, "200x10 |0:@110X@190X"},
		{"200px", "white-space:pre;unicode-bidi:plaintext", `<i style="float:right;width:20px;height:20px"></i>&#x200F;X&#9;X`, "200x10 |0:@110X@170X"},
		{"200px", "white-space:pre;unicode-bidi:plaintext;direction:rtl", `<i style="float:left;width:20px;height:20px"></i>X&#9;X`, "200x10 |0:@20X@80X"},
		{"200px", "white-space:pre;unicode-bidi:plaintext;direction:rtl", `<i style="float:right;width:20px;height:20px"></i>X&#9;X`, "200x10 |0:@0X@80X"},
		// Of a run of tabs only the leftmost is narrower than the stops are
		// apart, also where a line or a word starts inside the run.
		{"100px", "white-space:break-spaces", `<i style="float:left;width:20px;height:20px"></i>&#9;&#9;X`, "100x30 |20:@0X"},
		{"100px", "white-space:break-spaces;direction:rtl", `<i style="float:right;width:20px;height:20px"></i>&#9;&#9;X`, "100x20 |10:@10X"},
		{"min-content", "white-space:break-spaces;tab-size:3;direction:rtl", `XX&#9;&#9;X`, "50x20 |0:@30XX |10:@10X"},

		// The intrinsic sizes measure the tabs of the first line from the same
		// edge as the line does.
		{"max-content", "white-space:pre-wrap;text-indent:15px", `XXXXXXX&#9;XX`, "180x10 |0:@15XXXXXXX@160XX"},
		{"max-content", "white-space:pre-wrap;text-indent:15px", `XX&#9;XX`, "100x10 |0:@15XX@80XX"},
		{"max-content", "white-space:pre-wrap;text-indent:-15px", `XX&#9;XX`, "100x10 |0:@-15XX@80XX"},
		{"min-content", "white-space:pre;text-indent:15px", `XX&#9;XX`, "100x10 |0:@15XX@80XX"},
		// The indent is in the width of the first line only.
		{"min-content", "white-space:break-spaces;text-indent:-15px", `&#9;&#9;X`, "80x20 |10:@0X"},
		{"max-content", "white-space:pre;text-indent:-15px", `&#9;<br>XXXXXXXXX`, "90x20 |10:@0XXXXXXXXX"},
		{"min-content", "text-indent:15px", `X XXX X`, "30x30 |0:@15X |10:@0XXX |20:@0X"},
		{"max-content", "text-indent:15px", `X<br>XXX`, "30x20 |0:@15X |10:@0XXX"},
	})
}

// checkTabLengths checks how long content, which has tabs, is along the line in
// horizontal, sideways and upright vertical text, with fractional letter widths
// and with whole-pixel ones.
func checkTabLengths(t *testing.T, faceCSS, style, content string, fractional, whole float64) {
	t.Helper()
	for _, mode := range []string{"", "writing-mode:vertical-rl", "writing-mode:vertical-rl;text-orientation:upright"} {
		page := ahemBlockPage(style+";white-space:pre;inline-size:max-content;"+mode, content)
		for subpixel, want := range map[bool]float64{true: fractional, false: whole} {
			restore := text.SetSubpixelPositioning(subpixel)
			m := findBoxByID(layoutWithFontFaces(t, faceCSS, page), "m")
			restore()
			got := m.Width
			if mode != "" {
				got = m.Height
			}
			if got != want {
				t.Errorf("%s, %q, subpixel positioning %v: %q is %v long, want %v", style, mode, subpixel, content, got, want)
			}
		}
	}
}

// TestTabStopsOfPrimaryFontSpace checks that the stops of tabs are apart by the
// width of the space glyph of the block's font (SimpleFontData::SpaceWidth, read
// by Font::TabWidthInternal, platform/fonts/font.cc:365-379 @
// feb46ee808abee961e9321277b70b55697d3f8ad), whatever a space of the text is:
// not a small capital, and not as high as the line in upright vertical text. The
// wants are the lengths of two tabs along the line in Chrome 159, with
// fractional letter widths and with whole-pixel ones.
func TestTabStopsOfPrimaryFontSpace(t *testing.T) {
	for _, tt := range []struct {
		style             string
		fractional, whole float64
	}{
		{"font-size:24px", 96, 96},
		{"font-size:17px", 68, 64},
		{"font-size:24px;tab-size:3;letter-spacing:2px", 48, 48},
		{"font-size:24px;tab-size:3;word-spacing:5px", 66, 66},
	} {
		for _, caps := range []string{"normal", "small-caps", "all-small-caps", "petite-caps", "all-petite-caps", "unicase", "titling-caps"} {
			checkTabLengths(t, "", "font-family:'Liberation Serif';font-variant-caps:"+caps+";"+tt.style, "&#9;&#9;", tt.fractional, tt.whole)
		}
	}
}

// fontWithoutSpace declares the family LOU1313F: every letter is an em wide,
// there is no space, and .notdef is an em wide too.
const fontWithoutSpace = "@font-face{font-family:LOU1313F;src:url(../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/FontWithFancyFeatures.otf)}"

// TestTabStopsOfFontWithSpace checks that the space the stops are measured with
// is that of the first font of the list that has one, where the first has none
// (ShapeResult::CreateForTabulationCharacters, platform/fonts/shaping/
// shape_result.cc:2101 @ feb46ee808abee961e9321277b70b55697d3f8ad). The wants are
// Chrome 159's.
func TestTabStopsOfFontWithSpace(t *testing.T) {
	for _, caps := range []string{"normal", "all-small-caps"} {
		style := "font:16px LOU1313F,'Liberation Serif';font-variant-caps:" + caps
		checkTabLengths(t, fontWithoutSpace, style, "&#9;", 32, 32)
		checkTabLengths(t, fontWithoutSpace, style, "AB&#9;", 64, 64)
		checkTabLengths(t, fontWithoutSpace, style, "AB&#9;AB", 96, 96)
	}
}

// TestTabAndRubyOverhang checks that an annotation does not overhang a tab
// beside its base, which is a control item, unless ruby-overhang is `spaces`
// (GetOverhang, CanApplyStartOverhang and CommitPendingEndOverhang, core/
// layout/inline/ruby_utils.cc:356, :469, :541 and :574 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and that a tab in a base or in
// an annotation is wide. The positions are Chrome 159's.
func TestTabAndRubyOverhang(t *testing.T) {
	const rt = `<rt style="font-size:10px">`
	checkLinePositions(t, []linePositionCase{
		{"300px", "white-space:pre-wrap", `&#9;<ruby>X` + rt + `YYY</rt></ruby>X`, "300x20 |0:@80YYY |10:@90X@105X"},
		{"300px", "white-space:pre-wrap", `XXX&#9;<ruby>X` + rt + `YYY</rt></ruby>XXX`, "300x20 |0:@80YYY |10:@0XXX@90X@105XXX"},
		{"300px", "white-space:pre-wrap;ruby-overhang:spaces", `XXX&#9;<ruby>X` + rt + `YYY</rt></ruby>&#9;XXX`, "300x20 |0:@70YYY |10:@0XXX@80X@150XXX"},
		{"300px", "white-space:pre-wrap;ruby-overhang:spaces", `&#9;<ruby>X` + rt + `YYY</rt></ruby> &#9;XXX`, "300x20 |0:@70YYY |10:@80X@160XXX"},
		{"300px", "white-space:pre-wrap;ruby-overhang:spaces", `&#9; <ruby>X` + rt + `YYY</rt></ruby>&#9; XXX`, "300x20 |0:@80YYY |10:@90X@160XXX"},

		{"300px", "white-space:pre-wrap", `<ruby>X` + rt + `YYY</rt></ruby>&#9;X`, "300x20 |0:@0YYY |10:@10X@80X"},
		{"300px", "white-space:pre-wrap", `XXX<ruby>X` + rt + `YYY</rt></ruby>&#9;XXX`, "300x20 |0:@25YYY |10:@0XXX@35X@80XXX"},
		{"300px", "white-space:pre", `<ruby>X&#9;X` + rt + `Y</rt></ruby>X`, "300x20 |0:@40Y |10:@0X@80XX"},
		{"300px", "white-space:pre", `<ruby>XX` + rt + `Y&#9;Y</rt></ruby>X`, "300x20 |0:@0Y@80Y |10:@35XX@85X"},
		{"300px", "white-space:pre", `<ruby>&#9;X` + rt + `Y</rt></ruby>X`, "300x20 |0:@40Y |10:@80XX"},
		// A box that is moved takes the annotation of a base that starts
		// with a tab along.
		{"300px", "white-space:pre", `<span style="position:relative;left:10px;top:3px"><ruby>&#9;X` + rt + `Y</rt></ruby></>X`, "300x20 |3:@50Y |10:@90X |13:@90X"},
	})
}

// decoratedTextBoxes returns the text boxes below b that have a decoration,
// also those of white space.
func decoratedTextBoxes(b *Box) []*Box {
	var out []*Box
	if b.Text != "" && len(b.Style.GetAppliedTextDecorations()) > 0 {
		out = append(out, b)
	}
	for _, c := range b.Children {
		out = append(out, decoratedTextBoxes(c)...)
	}
	return out
}

// TestDecorationOverTab checks that a decorated run goes on over a tab, which
// can also be its first or last fragment and so take text-decoration-inset
// (TextDecorationInfo::ResolveDecorationInsets, core/paint/
// text_decoration_info.cc:514-578 @ 63d5917cdfd02239b178d242f23a04cdb751de11).
// In Chrome 159 an inset of 4px leaves the text beside a tab that starts or
// ends the run whole on that side.
func TestDecorationOverTab(t *testing.T) {
	for _, content := range []string{"XX\tXX", "XX\t", "\tXX", "XX<sup>\t</sup>XX"} {
		page := ahemBlockPage("width:400px;white-space:pre", `X<u style="text-decoration-inset:4px">`+content+`</u>X`)
		boxes := decoratedTextBoxes(findBoxByID(layoutRootTestHTML(t, page), "m"))
		var text strings.Builder
		for _, b := range boxes {
			text.WriteString(b.Text)
		}
		if want := strings.NewReplacer("<sup>", "", "</sup>", "").Replace(content); text.String() != want {
			t.Errorf("%q: decorated text %q, want %q", content, text.String(), want)
			continue
		}
		start, last := boxes[0].X, boxes[len(boxes)-1]
		for i, b := range boxes {
			decorations := effectiveDecorations(b)
			td := decorations[len(decorations)-1]
			want := td
			want.IsFirstFragment, want.IsLastFragment = i == 0, b == last
			want.JoinedAtLeft, want.JoinedAtRight = i > 0, b != last
			if len(boxes) > 1 {
				want.HasDecoratingBox = true
				want.DecoratingBoxOffsetX = start - b.X
				want.DecoratingBoxWidth = last.X + last.Width - start
			}
			if td != want {
				t.Errorf("%q, fragment %d %q:\n got %+v\nwant %+v", content, i, b.Text, td, want)
			}
		}
	}
}

// TestHasTextFragment checks which inline items the line has a text fragment
// with glyphs of: text and, of the controls, a tab alone (see
// InlineItem.hasTextFragment).
func TestHasTextFragment(t *testing.T) {
	const lastItemType = InlineItemBlockInInline
	for itemType := InlineItemText; itemType <= lastItemType; itemType++ {
		if itemType == InlineItemControl {
			continue
		}
		item := &InlineItem{Type: itemType}
		if got, want := item.hasTextFragment(), itemType == InlineItemText; got != want {
			t.Errorf("item type %d: hasTextFragment() = %v, want %v", itemType, got, want)
		}
		if got := item.fragmentItemType(); got != itemType {
			t.Errorf("item type %d: fragmentItemType() = %d, want its own", itemType, got)
		}
	}
	for _, c := range []struct {
		name string
		item InlineItem
		want bool
	}{
		{"tab", InlineItem{TextType: TextItemFlowControl, controlCharacter: '\t'}, true},
		{"<wbr>", InlineItem{TextType: TextItemFlowControl, controlCharacter: zeroWidthSpace}, false},
		{"generated break opportunity", InlineItem{TextType: TextItemFlowControl, controlCharacter: zeroWidthSpace, isGeneratedForLineBreak: true}, false},
		{"another flow control", InlineItem{TextType: TextItemFlowControl, controlCharacter: '\f'}, false},
		{"forced line break", InlineItem{TextType: TextItemForcedLineBreak}, false},
	} {
		c.item.Type = InlineItemControl
		wantType := InlineItemControl
		if c.want {
			wantType = InlineItemText
		}
		if got := c.item.hasTextFragment(); got != c.want {
			t.Errorf("%s: hasTextFragment() = %v, want %v", c.name, got, c.want)
		}
		if got := c.item.fragmentItemType(); got != wantType {
			t.Errorf("%s: fragmentItemType() = %d, want %d", c.name, got, wantType)
		}
	}
}
