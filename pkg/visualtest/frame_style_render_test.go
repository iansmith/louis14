package visualtest

import (
	"image/color"
	"testing"
)

// The style sheets of a frame's document style everything in it: the shapes
// of its inline SVG, and its elements after the embedding page inserts a
// sheet. Chrome 159 paints both green.
func TestRender_FrameStyleSheets(t *testing.T) {
	green := color.RGBA{0, 128, 0, 255}
	for _, tc := range []struct{ name, page string }{
		{"SVG shape", `<iframe srcdoc="<!doctype html><style>body{margin:0}rect{fill:green}</style><svg width=100 height=100><rect width=50 height=50 /></svg>"></iframe>`},
		{"sheet the page inserts", `<iframe id="frame" srcdoc="<!doctype html><body style='margin:0'><div style='width:50px;height:50px;background:red'></div>"></iframe>
<script>
onload = () => {
  const inner = document.getElementById("frame").contentDocument;
  const sheet = inner.createElement("style");
  sheet.textContent = "div { background: green !important }";
  inner.head.appendChild(sheet);
};
</script>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWithBase(t, t.TempDir(), 200, 200, `<!doctype html><style>body{margin:0}iframe{display:block;border:0}</style>`+tc.page)
			assertPixel(t, img, 20, 20, green, tc.name)
		})
	}
}
