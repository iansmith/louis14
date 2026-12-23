package layout

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// groupChain names the paint groups a box paints inside, innermost first: the
// id of each group's element.
func groupChain(b *Box) string {
	chain := ""
	for g := b.PaintGroup; g != nil; g = g.EnclosingPaintGroup {
		id, _ := g.Node.GetAttribute("id")
		if chain != "" {
			chain += " "
		}
		chain += id
	}
	return chain
}

// rubyBoxes lays out body as rubyPage does and visits each text box, named by
// its text, and each element's box, named "#" and its id, in paint tree order.
func rubyBoxes(t *testing.T, body string, visit func(name string, b *Box)) {
	t.Helper()
	var walk func(b *Box)
	walk = func(b *Box) {
		name := b.Text
		if name == "" && b.Node != nil && b.Node.Type == html.ElementNode {
			if id, ok := b.Node.GetAttribute("id"); ok {
				name = "#" + id
			}
		}
		if name != "" {
			visit(name, b)
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(layoutRootTestHTML(t, rubyPage(body)))
}

// TestRubyPaintGroup: the fragments of a ruby's base and annotation lines
// paint inside the self-painting layers of their inline boxes, as
// blink::LayoutObject::PaintingLayer (core/layout/layout_object.cc:1211 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1333 @
// feb46ee808abee961e9321277b70b55697d3f8ad) finds them: up the parents, but
// from ruby-text straight to its containing block. So what an annotation holds
// with no layer of its own is in no layer of the ruby or of the inline boxes
// around it, while a layer inside an annotation nests in theirs.
func TestRubyPaintGroup(t *testing.T) {
	const (
		opacity = `style="opacity:.5"`
		zIndex  = `style="position:relative;z-index:2"`
	)
	for _, tc := range []struct {
		name, body string
		want       map[string]string
	}{
		{
			name: "boxes in the base",
			body: `<ruby><span id="o" ` + opacity + `>aa<span id="p" ` + zIndex + `>bb</span></span><rt>x</rt></ruby>`,
			want: map[string]string{"aa": "o", "bb": "p o", "#o": "o", "#p": "p o", "x": ""},
		},
		{
			name: "boxes in the annotation",
			body: `<ruby>a<rt><span id="o" ` + opacity + `>xx<span id="p" ` + zIndex + `>yy</span></span></rt></ruby>`,
			want: map[string]string{"a": "", "xx": "o", "yy": "p o", "#o": "o", "#p": "p o"},
		},
		{
			name: "the ruby-text box",
			body: `<ruby>a<rt id="r" ` + opacity + `>x<span id="s">y</span></rt></ruby>`,
			want: map[string]string{"a": "", "x": "r", "y": "r"},
		},
		{
			name: "ruby",
			body: `<ruby id="u" ` + zIndex + `>a<rt>x</rt></ruby>`,
			want: map[string]string{"a": "u", "x": ""},
		},
		{
			name: "inline box around the ruby",
			body: `<span id="o" ` + opacity + `><ruby><span id="s">a</span><rt>x<span id="p" ` + zIndex + `>y</span></rt></ruby></span>`,
			want: map[string]string{"a": "o", "x": "", "y": "p o"},
		},
		{
			name: "inline-block in the base",
			body: `<span id="o" ` + opacity + `><ruby>` + rubyIB("b", 10, 10, "") + `<rt>x</rt></ruby></span>`,
			want: map[string]string{"#b": "o", "x": ""},
		},
		{
			name: "inline-block in a group in the annotation",
			body: `<span id="o" ` + opacity + `><ruby>a<rt id="r" ` + zIndex + `>` + rubyIB("t", 10, 10, "") + `</rt></ruby></span>`,
			want: map[string]string{"a": "o", "#t": "r o"},
		},
		{
			name: "nested ruby",
			body: `<span id="o" ` + opacity + `><ruby><ruby id="u" ` + zIndex + `>a<rt>x<span id="p" ` + zIndex + `>y</span></rt></ruby><rt>z</rt></ruby></span>`,
			want: map[string]string{"a": "u o", "x": "", "y": "p u o", "z": ""},
		},
		{
			name: "ruby in ruby-text",
			body: `<ruby>a<rt id="r" ` + opacity + `><ruby><span id="p" ` + zIndex + `>b</span><rt>x<span id="s" ` + zIndex + `>y</span></rt></ruby></rt></ruby>`,
			want: map[string]string{"a": "", "b": "p r", "x": "", "y": "s r"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := map[string]string{}
			rubyBoxes(t, tc.body, func(name string, b *Box) { got[name] = groupChain(b) })
			for name, want := range tc.want {
				if g, ok := got[name]; !ok {
					t.Errorf("%s: no box", name)
				} else if g != want {
					t.Errorf("%s: paint groups %q, want %q", name, g, want)
				}
			}
		})
	}
}

// TestRubyInlineBoxInItsOwnLayer: an inline box of a base or annotation line
// comes before what it holds, so that in a layer of its own its background
// paints under its text, and it is then its font box, clear of the annotation
// the line grew for.
func TestRubyInlineBoxInItsOwnLayer(t *testing.T) {
	const style = `style="opacity:.5;background:red"`
	body := `<ruby><span id="o" ` + style + `><span id="p" ` + style + `>aa</span></span>` +
		`<rt><span id="q" ` + style + `>x</span></rt></ruby>`
	var got []string
	rubyBoxes(t, body, func(name string, _ *Box) { got = append(got, name) })
	if want := "#c #o #p aa #q x"; strings.Join(got, " ") != want {
		t.Errorf("boxes %q, want %q", strings.Join(got, " "), want)
	}
	// 16px Ahem with 8px annotation: the base's text is 8px down the line.
	expectRubyRects(t, body, map[string]fragRect{"o": {0, 8, 32, 16}, "p": {0, 8, 32, 16}})
}
