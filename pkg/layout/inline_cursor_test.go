package layout

import "testing"

// Blink's text painter asks, per text fragment, whether it is the first and
// the last text on its line, where text of skip spaces only does not count
// (TextFragmentPainter::Paint, core/paint/text_fragment_painter.cc:548-590
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The expected values are what
// Chrome 159 paints for text-decoration-skip-spaces on the same pages.
func TestTextOnLineEnds(t *testing.T) {
	type ends struct{ first, last bool }
	const open = `<div style="font:20px/40px Ahem;white-space:pre;width:400px;text-decoration-skip-spaces:start end">`
	for _, tc := range []struct {
		name, body string
		want       map[string]ends // by Box.Text
	}{
		{"sibling spaces", `<span>  </span>XXX  <span>    </span>`, map[string]ends{
			"  ": {true, false}, "XXX  ": {true, true}, "    ": {false, true}}},
		{"atomic inline is no text", `<span style="display:inline-block;width:20px"></span>  XXX`,
			map[string]ends{"  XXX": {false, true}}},
		{"wbr is text", `XXX   <wbr>YYY`, map[string]ends{
			"XXX   ": {true, false}, "YYY": {false, true}}},
		// A tab is a skip space, and an item of its own.
		{"tab is a skip space", `XXX&#9;`, map[string]ends{
			"XXX": {true, true}, "\t": {false, true}}},
		{"tab before a wbr", `XXX&#9;<wbr>`, map[string]ends{
			"XXX": {true, false}, "\t": {false, false}}},
		{"wbr before spaces", `<wbr>   XXX`, map[string]ends{"   XXX": {false, true}}},
		// The break opportunity that the breaker adds after leading spaces is
		// no item, though its character is a <wbr>'s.
		{"generated break opportunity is no text", `<span style="white-space:pre-wrap">   XXX   </span>`,
			map[string]ends{"   ": {true, false}, "XXX   ": {true, true}}},
		// Annotation lines follow the line's own items.
		{"annotation follows the line", `<ruby>XX<rt>yy</rt></ruby>ZZ  `, map[string]ends{
			"XX": {true, true}, "ZZ  ": {false, false}, "yy": {true, true}}},
		// The walk stays inside the ruby's box fragment.
		{"inline box scopes the walk", `<ruby>XXX  <rt>yy</rt></ruby>  `, map[string]ends{
			"XXX  ": {true, true}, "  ": {false, false}, "yy": {true, true}}},
	} {
		root := layoutRootTestHTML(t, open+tc.body+`</div>`)
		for text, want := range tc.want {
			if b := findTextBox(root, text); b == nil {
				t.Errorf("%s: no box for %q (%s)", tc.name, text, paintedTextRuns(root))
			} else if got := (ends{b.IsFirstTextOnLine, b.IsLastTextOnLine}); got != want {
				t.Errorf("%s: %q first, last = %v, want %v", tc.name, text, got, want)
			}
		}
	}
}
