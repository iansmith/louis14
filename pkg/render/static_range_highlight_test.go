package render_test

import (
	"image"
	"testing"

	"louis14/pkg/render"
)

// Whether a StaticRange of a highlight is valid is asked when the highlight is
// painted, not when it is registered (StaticRange::IsValid, core/dom/
// static_range.cc:66-88 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The
// rectangles are where Chrome 159 paints the highlight.
func TestStaticRangeHighlightFollowsTree(t *testing.T) {
	for _, c := range []struct {
		// The arguments of range, and the script run before and after
		// CSS.highlights.set.
		name, ends    string
		before, after string
		want          image.Rectangle
	}{
		{"valid", "text, 1, text, 5", "", "", image.Rect(30, 20, 110, 40)},
		{"valid after set", "text, 1, text, 7", "", "text.data = 'abcdefg'", image.Rect(30, 20, 150, 40)},
		{"invalid after set", "text, 1, text, 5", "", "text.data = 'abc'", image.Rectangle{}},
		{"removed after set", "text, 1, text, 5", "", "text.remove()", image.Rectangle{}},
		{"back after set", "text, 1, text, 5", "text.remove()", "t.append(text)", image.Rect(30, 20, 110, 40)},
		{"ends past the text", "text, 1, text, 7", "", "", image.Rectangle{}},
		{"ends before its start", "text, 2, text, 1", "", "", image.Rectangle{}},
		{"ends in another tree", "text, 0, document.createElement('p'), 0", "", "", image.Rectangle{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			img, _ := renderScripted(t, `<style>::highlight(h){background:red;color:transparent}</style>`+
				`<body style="margin:0"><div id="t" style="position:absolute;left:10px;top:20px;font:20px/1 Ahem;color:transparent">abcdef</div><script>
				const t = document.getElementById("t"), text = t.firstChild;
				const range = (startContainer, startOffset, endContainer, endOffset) =>
					new StaticRange({startContainer, startOffset, endContainer, endOffset});
				const highlight = new Highlight(range(`+c.ends+`));
				`+c.before+`;
				CSS.highlights.set("h", highlight);
				`+c.after+`</script></body>`, 220, 80, render.WithEditingState())
			if got := pixelBounds(img, isRed); got != c.want {
				t.Errorf("highlight painted at %v, want %v", got, c.want)
			}
		})
	}
}
