package layout

import (
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/text"
)

// The anonymous block of a run of inline-level children takes in the floats
// and out-of-flow boxes before the run: every one of them where they start
// the parent (GetInlineRun, core/layout/layout_block_flow.cc:446-524 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and only the last one after a
// block (LayoutBlockFlow::AddChild and ReparentPrecedingFloatingOrOutOfFlow,
// :217-295 and :117-125 @ the same). A box in the block has its static
// position on the first line; one that stays in the parent is moved by the
// text-indent of the parent.
func TestAnonymousBlock_OutOfFlowBoxesAndFloatsBeforeTheRun(t *testing.T) {
	// The children of the block #t of a case, by letter.
	children := map[rune]string{
		'a': `<span id=a style="position:absolute; width:10px; height:10px"></span>`,
		'b': `<span id=b style="position:absolute; width:10px; height:10px"></span>`,
		'f': `<div id=f style="float:left; width:10px; height:10px"></div>`,
		'g': `<div id=g style="float:left; width:10px; height:10px"></div>`,
		'x': `<span id=x style="display:inline-block; width:30px; height:20px"></span>`,
		'e': `<span id=e></span>`,
		'D': `<div id=D style="height:10px"></div>`,
		'_': ` `,
	}

	for _, c := range []struct {
		name, style, children string
		// The children of #t in the layout tree: the id of an element, "_"
		// for white space, and an anonymous block in brackets.
		tree string
		want map[string]fragRect
	}{
		{"out-of-flow box starts the parent", "", "axD", "[ax]D",
			map[string]fragRect{"a": {20, 0, 10, 10}, "x": {20, 0, 30, 20}}},
		{"two out-of-flow boxes start the parent", "", "abxD", "[abx]D",
			map[string]fragRect{"a": {20, 0, 10, 10}, "b": {20, 0, 10, 10}, "x": {20, 0, 30, 20}}},
		{"float starts the parent", "", "fxD", "[fx]D",
			map[string]fragRect{"f": {0, 0, 10, 10}, "x": {30, 0, 30, 20}}},
		{"two floats start the parent", "", "fgxD", "[fgx]D",
			map[string]fragRect{"f": {0, 0, 10, 10}, "g": {10, 0, 10, 10}, "x": {40, 0, 30, 20}}},
		{"float and out-of-flow box start the parent", "", "faxD", "[fax]D",
			map[string]fragRect{"f": {0, 0, 10, 10}, "a": {30, 0, 10, 10}, "x": {30, 0, 30, 20}}},
		{"white space starts the parent", "", "_a_xD", "[_a_x]D",
			map[string]fragRect{"a": {20, 0, 10, 10}, "x": {20, 0, 30, 20}}},

		{"out-of-flow box after a block", "", "Dax", "D[ax]",
			map[string]fragRect{"a": {0, 10, 10, 10}, "x": {0, 10, 30, 20}}},
		{"two out-of-flow boxes after a block", "", "Dabx", "Da[bx]",
			map[string]fragRect{"a": {20, 10, 10, 10}, "b": {0, 10, 10, 10}, "x": {0, 10, 30, 20}}},
		{"float after a block", "", "Dfx", "D[fx]",
			map[string]fragRect{"f": {0, 10, 10, 10}, "x": {10, 10, 30, 20}}},
		{"two floats after a block", "", "Dfgx", "Df[gx]",
			map[string]fragRect{"f": {0, 10, 10, 10}, "g": {10, 10, 10, 10}, "x": {20, 10, 30, 20}}},
		{"out-of-flow box and float after a block", "", "Dafx", "Da[fx]",
			map[string]fragRect{"a": {20, 10, 10, 10}, "f": {0, 10, 10, 10}, "x": {10, 10, 30, 20}}},
		{"float and out-of-flow box after a block", "", "Dfax", "Df[ax]",
			map[string]fragRect{"f": {0, 10, 10, 10}, "a": {10, 10, 10, 10}, "x": {10, 10, 30, 20}}},
		{"before an empty inline box", "", "Dae", "D[ae]",
			map[string]fragRect{"a": {0, 10, 10, 10}}},
		{"block between the two", "", "aDbx", "aD[bx]",
			map[string]fragRect{"a": {20, 0, 10, 10}, "b": {0, 10, 10, 10}, "x": {0, 10, 30, 20}}},

		// Blink has no box for the white space after a block or an
		// out-of-flow box, and one for white space that is preserved
		// (Text::TextLayoutObjectIsNeeded, core/dom/text.cc:319-362 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		{"white space around an out-of-flow box", "", "D_a_x", "D[a_x]",
			map[string]fragRect{"a": {0, 10, 10, 10}, "x": {0, 10, 30, 20}}},
		{"white space around two out-of-flow boxes", "", "D_a_b_x", "Da[b_x]",
			map[string]fragRect{"a": {20, 10, 10, 10}, "b": {0, 10, 10, 10}, "x": {0, 10, 30, 20}}},
		{"preserved white space", "white-space:pre", "D_a_b_x", "D[_a_b_x]",
			map[string]fragRect{"a": {0, 10, 10, 10}, "b": {0, 10, 10, 10}, "x": {0, 10, 30, 20}}},

		{"after the text", "", "DxabD", "D[xab]D",
			map[string]fragRect{"x": {0, 10, 30, 20}, "a": {30, 10, 10, 10}, "b": {30, 10, 10, 10}}},
		{"no text between two blocks", "", "DabD", "DabD",
			map[string]fragRect{"a": {20, 10, 10, 10}, "b": {20, 10, 10, 10}}},
		{"white space between two blocks", "", "D_a_f_Dbx", "DafD[bx]",
			map[string]fragRect{"a": {20, 10, 10, 10}, "f": {0, 10, 10, 10}, "b": {0, 20, 10, 10}, "x": {0, 20, 30, 20}}},
		{"no block", "", "ax", "ax",
			map[string]fragRect{"a": {20, 0, 10, 10}, "x": {20, 0, 30, 20}}},
		{"an outside marker starts no run", "display:list-item", "aD", "aD",
			map[string]fragRect{"a": {20, 0, 10, 10}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var inner strings.Builder
			for _, letter := range c.children {
				inner.WriteString(children[letter])
			}
			page := `<div id=t style="width:100px; text-indent:20px; ` + c.style + `">` + inner.String() + `</div>`

			doc, err := html.Parse(gridPage(page))
			if err != nil {
				t.Fatal(err)
			}
			tree := layoutTreeOf(doc, findDOMElement(doc.Root, byID("t")), text.FontConfig{})
			if got := childrenAndAnonymousBlocks(tree); got != c.tree {
				t.Errorf("layout tree %s, want %s", got, c.tree)
			}

			want := map[string][]fragRect{}
			for id, rect := range c.want {
				want[id] = []fragRect{rect}
			}
			expectFragmentsFrom(t, page, want, "Chrome 159")
		})
	}
}

// childrenAndAnonymousBlocks returns the children of n: the id of an element,
// "_" for a text, and the children of an anonymous block in brackets.
func childrenAndAnonymousBlocks(n *LayoutInputNode) string {
	var s strings.Builder
	for _, child := range n.Children() {
		switch {
		case child.IsText():
			s.WriteString("_")
		case child.IsAnonymous():
			s.WriteString("[" + childrenAndAnonymousBlocks(child) + "]")
		default:
			id, _ := child.DOMNode.GetAttribute("id")
			s.WriteString(id)
		}
	}
	return s.String()
}
