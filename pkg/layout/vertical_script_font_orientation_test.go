package layout

import (
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// TestCollectTextNode_VerticalScriptKeepsItsStyle: text of a script written
// vertically has the style of its parent like any other text, text-orientation
// and font included. Blink has no rule for such text of its own:
// InlineItemsBuilder makes the items of a LayoutText with the style the
// LayoutText has (AppendText and AppendTextItem, core/layout/inline/
// inline_items_builder.cc:601-642, :301-314 @
// feb46ee808abee961e9321277b70b55697d3f8ad); which characters lie on their
// side is for the font orientation segments to say.
// louis14 used to give it a clone with text-orientation: sideways, which took
// the "0" advance of a sideways font and the alphabetic baseline with it.
func TestCollectTextNode_VerticalScriptKeepsItsStyle(t *testing.T) {
	parent := css.NewStyle()
	parent.Set("font-family", "serif")
	parent.Set("font-size", "20px")
	parent.Set("writing-mode", "vertical-rl")
	parent.Set("text-orientation", "upright")
	parent.UpdateFont(text.NewCSSFontSelector(text.DefaultFontConfig()))
	// Liberation Serif's height fallback at 20px: hhea 1825/-443 at upem
	// 2048 → 18 + 4.
	const upright = 22.0
	if parent.ChWidth != upright {
		t.Fatalf("upright parent ZeroWidth = %v, want the serif Height %v", parent.ChWidth, upright)
	}

	data := &InlineItemsData{}
	var b strings.Builder
	collectTextNode(&LayoutInputNode{DOMNode: &html.Node{Type: html.TextNode, Text: "ᠮᠣᠩᠭᠣᠯ"}}, parent, data, &b, nil)

	if len(data.Items) == 0 {
		t.Fatal("no item collected for the text")
	}
	for _, it := range data.Items {
		if to, _ := it.Style.Get("text-orientation"); to != "upright" || it.Style.ChWidth != upright {
			t.Errorf("the item has text-orientation %q and ZeroWidth %v, want its parent's upright and %v", to, it.Style.ChWidth, upright)
		}
	}
}
