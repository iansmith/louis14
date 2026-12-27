package layout

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"

	"github.com/go-text/typesetting/language"
)

// notoSerifFamily is the family of notoSerifFonts. The font has a ligature for
// "ffi" and kerning between "A" and "V".
const notoSerifFamily = "LOU1502"

// notoSerifFonts returns the default fonts and Noto Serif as notoSerifFamily.
func notoSerifFonts(t testing.TB) text.FontConfig {
	t.Helper()
	fonts := text.DefaultFontConfig()
	fonts.Registry = text.NewFontRegistry()
	registerTestFont(t, fonts, notoSerifFamily, "NotoSerif-Regular.ttf")
	return fonts
}

// registerTestFont adds a file of the default fonts' directory to fonts as
// family.
func registerTestFont(t testing.TB, fonts text.FontConfig, family, file string) {
	t.Helper()
	if _, err := fonts.Registry.RegisterFontFace(css.FontFaceRule{Family: family}, file, func(url string) ([]byte, error) {
		return os.ReadFile(filepath.Join(text.DefaultFontsDir(), url))
	}); err != nil {
		t.Fatal(err)
	}
}

// collectShapedItems returns the items layout breaks into lines for a block
// #m of 20px notoSerifFamily with style and content. style may close #m's
// rule and open another: see firstLine.
func collectShapedItems(t testing.TB, fonts text.FontConfig, style, content string) *InlineItemsData {
	t.Helper()
	tree := shapedItemsTree(t, fonts, style, content)
	data, _ := prepareInlineLayout(tree, fonts, NewWritingDirectionMode(tree.Style()).Dir)
	return data
}

// shapedItemsTree returns collectShapedItems' #m.
func shapedItemsTree(t testing.TB, fonts text.FontConfig, style, content string) *LayoutInputNode {
	t.Helper()
	page := `<!DOCTYPE html><html lang="en"><style>#m { font:20px ` + notoSerifFamily + `;` + style + `}</style><div id="m">` + content + `</div>`
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatalf("parse %q: %v", page, err)
	}
	return layoutTreeOf(doc, doc.Root.ElementByID("m"), fonts)
}

// collectShapedInlines returns the inline items of node with their shape
// results, as prepareInlineLayout does, but with no bidi levels.
func collectShapedInlines(node *LayoutInputNode, fonts text.FontConfig) *InlineItemsData {
	data := CollectInlines(node)
	data.segmentText()
	data.shapeTextIncludingFirstLine(node, fonts, data.rubyAnnotationRanges())
	return data
}

// firstLine is a style for collectShapedItems that ends #m's rule and starts
// one for its ::first-line.
func firstLine(style string) string { return "} #m::first-line {" + style }

// collectFirstLineItems returns collectShapedItems' items for a block with
// style for its ::first-line, and the items its first line has.
func collectFirstLineItems(t testing.TB, fonts text.FontConfig, style, content string) (data, first *InlineItemsData) {
	t.Helper()
	data = collectShapedItems(t, fonts, firstLine(style), content)
	if data.firstLineItems == nil {
		t.Fatal("no first-line items")
	}
	checkItemResults(t, data)
	checkItemResults(t, data.firstLineItems)
	return data, data.firstLineItems
}

// textItems returns the text items of data that have characters.
func textItems(data *InlineItemsData) []*InlineItem {
	var items []*InlineItem
	for _, item := range data.Items {
		if item.hasCharactersToShape() {
			items = append(items, item)
		}
	}
	return items
}

// checkItemResults checks what InlineNode::ShapeText checks of its results:
// each text item with characters has one, of the item's characters
// (core/layout/inline/inline_node.cc:1773-1783 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and it has the item's direction.
// No other item has one.
func checkItemResults(t testing.TB, data *InlineItemsData) {
	t.Helper()
	for i, item := range data.Items {
		if !item.hasCharactersToShape() && item.TextShapeResult != nil {
			t.Errorf("item %d has no characters, but a shape result", i)
		}
	}
	for i, item := range textItems(data) {
		result := item.TextShapeResult
		if result == nil {
			t.Fatalf("text item %d, %q, has no shape result", i, data.TextContent[item.StartOffset:item.EndOffset])
		}
		if result.StartIndex() != item.StartOffset || result.EndIndex() != item.EndOffset || Direction(result.Direction()) != item.Direction() {
			t.Errorf("text item %d: result of %d to %d, direction %v; want %d to %d, %v",
				i, result.StartIndex(), result.EndIndex(), result.Direction(), item.StartOffset, item.EndOffset, item.Direction())
		}
	}
}

// glyphCounts writes how many glyphs the result of each text item has.
func glyphCounts(data *InlineItemsData) string {
	var counts []string
	for _, item := range textItems(data) {
		counts = append(counts, fmt.Sprint(item.TextShapeResult.NumGlyphs()))
	}
	return strings.Join(counts, " ")
}

// shapedWidth is the sum of the widths of the text items' results.
func shapedWidth(data *InlineItemsData) float64 {
	width := 0.0
	for _, item := range textItems(data) {
		width += item.TextShapeResult.Width
	}
	return width
}

// TestShapeText_AcrossItems checks what text is shaped as one. "ffi" is one
// glyph then, which the item with the first "f" has (InlineNode::ShapeText,
// "the item that has its first code unit keeps the glyph", core/layout/inline/
// inline_node.cc:1738-1739 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// InlineNodeTest.ShouldNotResueLigature, inline_node_test.cc:1570 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). "ff" and "i" shaped apart are a
// glyph each.
func TestShapeText_AcrossItems(t *testing.T) {
	fonts := notoSerifFonts(t)
	const joined, apart = "1 0", "1 1"
	// Mixed text is cut at the items: see TestShapeText_Orientation.
	const vertical = "writing-mode:vertical-rl;text-orientation:sideways"
	for _, c := range []struct{ name, style, content, want string }{
		{"one item", "", `ffi`, "1"},
		{"open tag", "", `ff<span>i</span>`, joined},
		{"close tag", "", `<span>ff</span>i`, joined},
		{"three items", "", `f<i style="font-style:inherit">f<b style="font-weight:inherit">i</b></i>`, "1 0 0"},
		{"ligature after other text", "", `abff<span>i</span>`, "3 0"},
		{"multi-byte text before", "", `é€ff<span>i</span>`, "3 0"},
		{"another color", "", `ff<span style="color:red">i</span>`, joined},
		{"empty box", "", `ff<span></span>i`, joined},

		// kControl (:1629-1633 @ feb46ee8).
		{"forced break", "", `ff<br>i`, apart},
		{"wbr", "", `ff<wbr>i`, apart},
		{"tab", "white-space:pre", "ff\ti", apart},

		// ShouldBreakShapingBeforeText (:472-491 @ feb46ee8).
		{"another size", "", `ff<span style="font-size:21px">i</span>`, apart},
		{"another weight", "", `ff<b>i</b>`, apart},
		{"another family", "", `ff<span style="font-family:Ahem">i</span>`, apart},
		{"other features", "", `ff<span style="font-variant-numeric:tabular-nums">i</span>`, apart},
		{"another word-spacing", "", `ff<span style="word-spacing:1px">i</span>`, apart},
		{"another orientation", vertical, `ff<span style="text-orientation:upright">i</span>`, apart},
		{"another synthesis", "", `ff<span style="font-synthesis:none">i</span>`, apart},
		{"another size-adjust", "", `ff<span style="font-size-adjust:0.536">i</span>`, apart},
		{"another optical sizing", "", `ff<span style="font-optical-sizing:none">i</span>`, apart},
		{"another variation", "", `ff<span style="font-variation-settings:'wght' 400">i</span>`, apart},
		{"another alternates", "", `ff<span style="font-variant-alternates:historical-forms">i</span>`, apart},
		{"another language override", "", `ff<span style="font-language-override:'DEU'">i</span>`, apart},
		{"another text-spacing-trim", "", `ff<span style="text-spacing-trim:trim-start">i</span>`, apart},
		// The box inherits what the block has.
		{"orientation of the block", vertical, `ff<span>i</span>`, joined},
		{"synthesis of the block", "font-synthesis:none", `ff<span>i</span>`, joined},
		{"size-adjust of the block", "font-size-adjust:0.536", `ff<span>i</span>`, joined},
		{"optical sizing of the block", "font-optical-sizing:none", `ff<span>i</span>`, joined},
		{"variation of the block", "font-variation-settings:'wght' 400", `ff<span>i</span>`, joined},
		{"palette of the block", "font-palette:dark", `ff<span>i</span>`, joined},
		{"alternates of the block", "font-variant-alternates:historical-forms", `ff<span>i</span>`, joined},
		{"language override of the block", "font-language-override:'DEU'", `ff<span>i</span>`, joined},
		{"text-rendering of the block", "text-rendering:geometricPrecision", `ff<span>i</span>`, joined},
		{"text-spacing-trim of the block", "text-spacing-trim:trim-start", `ff<span>i</span>`, joined},
		{"smoothing of the block", "-webkit-font-smoothing:antialiased", `ff<span>i</span>`, joined},

		// ShouldBreakShapingBeforeBox (:494-509 @ feb46ee8).
		{"padding at the open tag", "", `ff<span style="padding-left:1px">i</span>`, apart},
		{"percentage padding at the open tag", "", `ff<span style="padding-left:1%">i</span>`, apart},
		{"zero percentage at the open tag", "", `ff<span style="padding-left:0%">i</span>`, joined},
		{"margin at the open tag", "", `ff<span style="margin-left:1px">i</span>`, apart},
		{"negative margin at the open tag", "", `ff<span style="margin-left:-1px">i</span>`, apart},
		{"border at the open tag", "", `ff<span style="border-left:1px solid">i</span>`, apart},
		{"vertical-align at the open tag", "", `ff<span style="vertical-align:super">i</span>`, apart},
		{"vertical-align of a length", "", `ff<span style="vertical-align:1px">i</span>`, apart},
		{"padding of the other edge at the open tag", "", `ff<span style="padding-right:1px">i</span>`, joined},
		{"margin of the other edge at the open tag", "", `ff<span style="margin-right:1px">i</span>`, joined},
		{"border of the other edge at the open tag", "", `ff<span style="border-right:1px solid">i</span>`, joined},
		{"block padding", "", `ff<span style="padding-top:1px">i</span>`, joined},
		{"block padding, vertical", vertical, `ff<span style="padding-left:1px">i</span>`, joined},
		{"inline padding, vertical", vertical, `ff<span style="padding-top:1px">i</span>`, apart},
		{"start edge of a right-to-left box", "", `ff<span style="direction:rtl;padding-right:1px"></span>i`, apart},
		{"border of no style", "", `ff<span style="border-left:1px none">i</span>`, joined},

		// ShouldBreakShapingAfterBox (:512-527 @ feb46ee8).
		{"padding at the close tag", "", `<span style="padding-right:1px">ff</span>i`, apart},
		{"margin at the close tag", "", `<span style="margin-right:1px">ff</span>i`, apart},
		{"border at the close tag", "", `<span style="border-right:1px solid">ff</span>i`, apart},
		{"vertical-align at the close tag", "", `<span style="vertical-align:super">ff</span>i`, apart},
		{"padding of the other edge at the close tag", "", `<span style="padding-left:1px">ff</span>i`, joined},

		// Any other item (:1657-1659 @ feb46ee8).
		{"atomic inline", "", `ff<span style="display:inline-block"></span>i`, apart},
		{"float", "", `ff<span style="float:left"></span>i`, apart},
		{"out-of-flow", "", `ff<span style="position:absolute"></span>i`, apart},
		{"ruby column", "", `ff<ruby>i<rt></rt></ruby>`, apart},
		{"after a ruby column", "", `<ruby>ff<rt></rt></ruby>i`, apart},
		{"bidi control", "", `ff<span style="unicode-bidi:isolate"></span>i`, apart},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := collectShapedItems(t, fonts, c.style, c.content)
			checkItemResults(t, data)
			if got := glyphCounts(data); got != c.want {
				t.Errorf("%s: the text items have %s glyphs, want %s", c.content, got, c.want)
			}
		})
	}
}

// TestEndOfTextShapedWith_ItemType: an item of any type but text and tags ends
// the text that is shaped as one, whether or not something else would beside
// it, and a text item without characters does not, whatever its font (:1635-
// 1659 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestEndOfTextShapedWith_ItemType(t *testing.T) {
	base, other := css.NewStyle(), css.NewStyle()
	other.Set("font-size", "40px")
	for _, c := range []struct {
		itemType InlineItemType
		stops    bool
	}{
		{InlineItemText, false},
		{InlineItemOpenTag, false},
		{InlineItemCloseTag, false},
		{InlineItemControl, true},
		{InlineItemAtomicInline, true},
		{InlineItemFloat, true},
		{InlineItemOutOfFlow, true},
		{InlineItemOpenRubyColumn, true},
		{InlineItemCloseRubyColumn, true},
		{InlineItemRubyLinePlaceholder, true},
		{InlineItemBlockInInline, true},
	} {
		data := &InlineItemsData{TextContent: "ffi", ContainerStyle: base, Items: []*InlineItem{
			{Type: InlineItemText, Style: base, StartOffset: 0, EndOffset: 2},
			{Type: c.itemType, Style: other, StartOffset: 2, EndOffset: 2},
			{Type: InlineItemText, Style: base, StartOffset: 2, EndOffset: 3},
		}}
		wantIndex, wantOffset := 3, 3
		if c.stops {
			wantIndex, wantOffset = 1, 2
		}
		if index, offset := data.endOfTextShapedWith(0); index != wantIndex || offset != wantOffset {
			t.Errorf("an item of type %v: the text ends at item %d, offset %d; want %d, %d", c.itemType, index, offset, wantIndex, wantOffset)
		}
	}
}

// TestShapeText_KerningAcrossItems: two characters that kern do so with a tag
// between them, and not over a U+200C that starts an item, which HarfBuzz
// alone kerns across ("Break shaping at ZWNJ so that it prevents kerning",
// core/layout/inline/inline_node.cc:1642-1646 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1654-1658 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShapeText_KerningAcrossItems(t *testing.T) {
	fonts := notoSerifFonts(t)
	width := func(content string) float64 {
		t.Helper()
		data := collectShapedItems(t, fonts, "", content)
		checkItemResults(t, data)
		return shapedWidth(data)
	}
	kerned, apart := width("AV"), width("A")+width("V")
	if kerned >= apart {
		t.Fatalf("test premise: AV is %v wide, and A and V %v", kerned, apart)
	}
	for _, c := range []struct {
		content string
		want    float64
	}{
		{`A<span>V</span>`, kerned},
		{`<span>A</span>V`, kerned},
		{`A<span style="padding-left:1px">V</span>`, apart},
		{`A<span>&zwnj;V</span>`, apart},
		// A soft hyphen stays in the text and takes no room.
		{`A&shy;V`, kerned},
		{`A<span>&shy;V</span>`, kerned},
		{`of&shy;fice`, width("office")},
	} {
		if got := width(c.content); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%s is %v wide, want %v", c.content, got, c.want)
		}
	}
}

// TestShapeText_SoftHyphen: a soft hyphen has no advance of its own.
func TestShapeText_SoftHyphen(t *testing.T) {
	data := collectShapedItems(t, notoSerifFonts(t), "", `no&shy;on`)
	checkItemResults(t, data)
	result := textItems(data)[0].TextShapeResult
	result.EnsurePositionData()
	if got := result.CachedWidth(2, 4).Float64(); got != 0 {
		t.Errorf("the soft hyphen is %v wide, want 0", got)
	}
}

// TestShapeText_Direction: text of each direction is shaped alone, in its
// direction.
func TestShapeText_Direction(t *testing.T) {
	fonts := notoSerifFonts(t)
	const hebrew = "\u05D0\u05D1"
	for _, c := range []struct{ style, content, want string }{
		{"", "ab" + hebrew + "ff<span>i</span>", "2 2 1 0"},
		{"direction:rtl", "ab" + hebrew + "ff<span>i</span>", "2 2 1 0"},
		{"", "\u05D0<span>\u05D1</span>", "1 1"},
		{"", `ff<bdo dir="rtl">i</bdo>`, "1 1"},
		// A box that starts no embedding does not change the direction of
		// its text; one that does ends the text that is shaped as one, also
		// where the direction stays (Blink has a bidi control item there).
		{"", `ff<span style="direction:rtl;unicode-bidi:normal">i</span>`, "1 0"},
		{"", `ff<span style="unicode-bidi:embed">i</span>`, "1 1"},
		{"", `<span style="unicode-bidi:embed">ff</span>i`, "1 1"},
		{"", `ff<span style="direction:rtl;unicode-bidi:embed">i</span>`, "1 1"},
	} {
		data := collectShapedItems(t, fonts, c.style, c.content)
		checkItemResults(t, data)
		if got := glyphCounts(data); got != c.want {
			t.Errorf("%s: the text items have %s glyphs, want %s", c.content, got, c.want)
		}
	}
}

// TestShapeText_RunSegment: items with different run segment data are shaped
// apart (InlineItem::EqualsRunSegment, core/layout/inline/inline_item.h:265 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Segmenting gives the text items
// of a node the same data, so they are made by hand.
func TestShapeText_RunSegment(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range []struct {
		second language.Script
		want   string
	}{{language.Latin, "1 0"}, {language.Greek, "1 1"}} {
		data := collectShapedItems(t, fonts, "", `ff<span>i</span>`)
		items := textItems(data)
		items[1].segmentData.script = c.second
		data.shapeText(data.shaper)
		checkItemResults(t, data)
		if got := glyphCounts(data); got != c.want {
			t.Errorf("Latin and %v: the text items have %s glyphs, want %s", c.second, got, c.want)
		}
	}
}

// TestShapeText_Orientation: the upright and the rotated characters of mixed
// vertical text are in one result, each standing its way (InlineItemSegments::
// ShapeText, core/layout/inline/inline_item_segment.cc:246 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Each item has segments of its
// own there, so no letters join or kern over a tag as they do in other text:
// in Chrome 159, a 200px "ffi" is 200px long and "ff<span>i</span>" 206px.
func TestShapeText_Orientation(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range []struct {
		content string
		upright bool // whether any of the text shaped as one is
		counts  string
	}{
		{"\u3042", true, "1"},
		{"ffi", false, "1"},
		{"ff<span>i</span>", false, "1 1"},
		{"\u3042ffi", true, "2"},
		{"\u3042<span>ffi</span>", true, "1 1"},
	} {
		data := collectShapedItems(t, fonts, "writing-mode:vertical-rl", c.content)
		checkItemResults(t, data)
		for i, item := range textItems(data) {
			if got := item.TextShapeResult.HasVerticalOffsets(); got != c.upright {
				t.Errorf("%s: text item %d has upright glyphs: %v, want %v", c.content, i, got, c.upright)
			}
		}
		if got := glyphCounts(data); got != c.counts {
			t.Errorf("%s: the text items have %s glyphs, want %s", c.content, got, c.counts)
		}
	}
}

// TestShapeTextForFirstLine checks the items of a block with a ::first-line
// (InlineNode::ShapeTextForFirstLineIfNeeded, core/layout/inline/
// inline_node.cc:1787-1855 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestShapeTextForFirstLine(t *testing.T) {
	fonts := notoSerifFonts(t)

	t.Run("none", func(t *testing.T) {
		if data := collectShapedItems(t, fonts, "", `ff<span>i</span>`); data.firstLineItems != nil {
			t.Error("a block without ::first-line has first-line items")
		}
	})

	t.Run("another size", func(t *testing.T) {
		data, first := collectFirstLineItems(t, fonts, "font-size:40px", `ff<span>i</span>`)
		if got := glyphCounts(first); got != "1 0" {
			t.Errorf("the first-line items have %s glyphs, want 1 0", got)
		}
		if got, want := shapedWidth(first), 2*shapedWidth(data); math.Abs(got-want) > 0.1 {
			t.Errorf("the first-line text is %v wide, want %v", got, want)
		}
		if got := textItems(data)[0].Style.GetFontSize(); got != 20 {
			t.Errorf("the item's own style has size %v, want 20", got)
		}
	})

	t.Run("an inline box with a size of its own", func(t *testing.T) {
		_, first := collectFirstLineItems(t, fonts, "font-size:40px", `ff<span style="font-size:20px">i</span>`)
		if got := glyphCounts(first); got != "1 1" {
			t.Errorf("the first-line items have %s glyphs, want 1 1", got)
		}
		own := shapedWidth(collectShapedItems(t, fonts, "", "i"))
		if got := textItems(first)[1].TextShapeResult.Width; got != own {
			t.Errorf("the box's own text is %v wide, want that of 20px, %v", got, own)
		}
	})

	t.Run("another color", func(t *testing.T) {
		data, first := collectFirstLineItems(t, fonts, "color:red", `ff<span>i</span>`)
		// The font is the same, so nothing is shaped again.
		for i, item := range textItems(first) {
			if base := textItems(data)[i]; item.TextShapeResult != base.TextShapeResult {
				t.Errorf("text item %d has result %p on the first line, want that of the others, %p", i, item.TextShapeResult, base.TextShapeResult)
			}
			if color, _ := item.Style.Get("color"); color != "red" {
				t.Errorf("text item %d has color %q on the first line, want red", i, color)
			}
		}
	})

	t.Run("text-transform", func(t *testing.T) {
		// ŉ is two bytes and ʼN three.
		data, first := collectFirstLineItems(t, fonts, "text-transform:uppercase", "a\u0149b<span>\u00DFc</span>")
		if got, want := textItemContents(first), []string{"A\u02BCNB", "SSC"}; !slices.Equal(got, want) {
			t.Errorf("the first-line items have the text %q, want %q", got, want)
		}
		if want := "a\u0149b\u00DFc"; data.TextContent != want {
			t.Errorf("the text of the other lines is %q, want %q", data.TextContent, want)
		}
		// Where a later line starts in the text of the first one
		// (InlineItemsData::OffsetMap).
		if got := first.offsetMap.MapOffset(3); got != 4 {
			t.Errorf("the offset after \u0149 is %d on the first line, want 4", got)
		}
	})

	t.Run("text-transform that removes the text of an item", func(t *testing.T) {
		// Greek uppercase has no accents.
		first := collectShapedItems(t, fonts, "-webkit-locale:'el'"+firstLine("text-transform:uppercase"), "\u03B1<span>\u0301</span>\u03B2").firstLineItems
		if want := "\u0391\u0392"; first.TextContent != want {
			t.Fatalf("the first-line text is %q, want %q", first.TextContent, want)
		}
		checkItemResults(t, first)
	})

	t.Run("text-transform with segments", func(t *testing.T) {
		data, first := collectFirstLineItems(t, fonts, "text-transform:uppercase", "a\u0149b\u3042<span>\u0149c</span>")
		if first.segments == nil {
			t.Fatal("no segments")
		}
		// ʼN is three bytes and ŉ two.
		got := segmentEnds(first.segments.Ranges(0, len(first.TextContent), 0))
		base := segmentEnds(data.segments.Ranges(0, len(data.TextContent), 0))
		if want := "[5 8 12] [4 7 10]"; fmt.Sprint(got, base) != want {
			t.Errorf("the segments end at %v on the first line and %v on the others, want %s", got, base, want)
		}
	})
}
