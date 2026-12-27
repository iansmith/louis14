package layout

import (
	"testing"

	"louis14/pkg/html"
)

// TestFirstLineStyle_RubyColumn: the base and the annotation of a ruby on the
// first formatted line take the ::first-line style, and the annotation's
// side is the ruby's first-line ruby-position. Blink breaks a column's base
// and annotation with sub-breakers that use the parent's first-line style
// (LineBreaker::PrepareNextLine, third_party/blink/renderer/core/layout/
// inline/line_breaker.cc:815-822), reads the position from
// `parent->Style(use_first_line_style_)` (AddRubyColumnResult, :3599-3603),
// and ruby-position is valid for ::first-line (third_party/blink/renderer/
// core/css/css_properties.json5:7794-7803), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. A ::first-line on the ruby or the
// ruby text itself applies to nothing: neither is a block container.
//
// 16px/1 Ahem with an 8px annotation: an under annotation is at 16..24 of a
// 24px line that starts with the base, an over one at 0..8 of a 24px line
// (TestRubyPositionUnder).
func TestFirstLineStyle_RubyColumn(t *testing.T) {
	const sheet = `<style>.fl{color:green}.fl::first-line{ruby-position:under;color:orange}` +
		`ruby::first-line,rt::first-line{color:red}</style>`
	ruby := func(n, style string) string {
		return `<ruby style="` + style + `"><span id="b` + n + `">X</span><rt id="t` + n + `">X</rt></ruby>`
	}
	for _, tc := range []struct {
		name, body string
		rects      map[string]fragRect
		// The color of the first box of each element.
		colors map[string]string
	}{
		{"first and second line", ruby("1", "") + `<br>` + ruby("2", ""),
			map[string]fragRect{"b1": {0, 0, 16, 16}, "t1": {0, 16, 16, 8}, "t2": {0, 24, 16, 8}, "b2": {0, 32, 16, 16}},
			map[string]string{"b1": "orange", "t1": "orange", "b2": "green", "t2": "green"}},
		// The ruby's own declaration outranks the value it would inherit
		// from the ::first-line (LayoutObject::FirstLineStyleWithoutFallback,
		// third_party/blink/renderer/core/layout/layout_object.cc:4386-4404
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"declared on the ruby", ruby("1", "ruby-position:over;color:blue"),
			map[string]fragRect{"t1": {0, 0, 16, 8}, "b1": {0, 8, 16, 16}},
			map[string]string{"b1": "blue", "t1": "blue"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := sheet + `<div class="fl">` + tc.body + `</div>`
			expectRubyRects(t, body, tc.rects)
			doc, err := html.Parse(`<!DOCTYPE html><body style="margin:0"><div style="font:16px/1 Ahem;width:400px">` + body + `</div>`)
			if err != nil {
				t.Fatalf("html.Parse: %v", err)
			}
			colors := map[string]string{}
			var walk func(b *Box)
			walk = func(b *Box) {
				if b.Node != nil && b.Node.Type == html.ElementNode && b.Style != nil {
					if id, ok := b.Node.GetAttribute("id"); ok {
						if _, seen := colors[id]; !seen {
							colors[id], _ = b.Style.Get("color")
						}
					}
				}
				for _, c := range b.Children {
					walk(c)
				}
			}
			for _, b := range NewLayoutEngine(800, 600).Layout(doc) {
				walk(b)
			}
			for id, want := range tc.colors {
				if got, ok := colors[id]; !ok || got != want {
					t.Errorf("#%s: color %q (box found: %v), want %q", id, got, ok, want)
				}
			}
		})
	}
}
