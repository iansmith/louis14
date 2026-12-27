package render_test

import (
	"image"
	"testing"

	"louis14/pkg/render"
)

// An inline box is as high as its font and on the baseline, however high the
// line is (InlineLayoutStateStack::AddBoxFragmentPlaceholder,
// core/layout/inline/inline_box_state.cc:503-544 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, from :506 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and so is the box ::first-line
// paints (InlineBoxFragmentPainterBase::PaintBackgroundBorderShadow of the
// line box, core/paint/inline_box_fragment_painter.cc:244-262 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The rectangles are Chrome 159's.
func TestInlineBoxHasFontHeight(t *testing.T) {
	const background = `<span style="background:black">A</span>`
	for _, c := range []struct {
		name, style, body string
		want              image.Rectangle
	}{
		{"line as high as the font", "line-height:1", background, image.Rect(0, 30, 12, 42)},
		{"line lower than the font", "line-height:0", background, image.Rect(0, 24, 12, 36)},
		{"line twice as high", "line-height:2", background, image.Rect(0, 36, 12, 48)},
		{"line three times as high", "line-height:3", background, image.Rect(0, 42, 12, 54)},
		{"border", "line-height:2", `<span style="border:1px solid black">A</span>`, image.Rect(0, 35, 14, 49)},
		{"padding", "line-height:2", `<span style="background:black;padding:3px">A</span>`, image.Rect(0, 33, 18, 51)},
		{"outline", "line-height:2;left:1px", `<span style="outline:1px solid black">A</span>`, image.Rect(0, 35, 14, 49)},
		{"smaller font", "line-height:2", `A<span style="background:black;font-size:8px">A</span>`, image.Rect(12, 40, 20, 48)},
		{"larger font", "line-height:2", `A<span style="background:black;font-size:20px">A</span>`, image.Rect(12, 40, 32, 60)},
		{"vertical-rl", "line-height:2;writing-mode:vertical-rl", background, image.Rect(6, 30, 18, 42)},
		{"sideways-lr", "line-height:2;writing-mode:sideways-lr", background, image.Rect(6, 30, 18, 42)},
		{"ruby base", "line-height:3", `<ruby>` + background + `<rt>B</rt></ruby>`, image.Rect(0, 42, 12, 54)},
		{"::first-letter", "line-height:2", `<p class="letter">A</p>`, image.Rect(0, 36, 12, 48)},
		{"::first-line", "line-height:3", `<p class="line">A</p>`, image.Rect(0, 42, 12, 54)},
		{"::first-line, vertical", "line-height:3;writing-mode:vertical-rl", `<p class="line">A</p>`, image.Rect(12, 30, 24, 42)},
		{"::first-line with a larger font on it", "line-height:2", `<p class="line">A<span style="font-size:20px">A</span></p>`, image.Rect(0, 46, 32, 58)},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := renderClearAhem(t, c.style, c.body)
			if got := inkBounds(img); got != c.want {
				t.Errorf("painted %v, want %v", got, c.want)
			}
		})
	}
}

// The background of ::first-line is painted once: it is not inherited by the
// inline boxes on the line (LayoutObject::FirstLineStyleWithoutFallback,
// core/layout/layout_object.cc:4384-4407 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFirstLineBackgroundIsNotPaintedAgainByInlineBoxes(t *testing.T) {
	img := renderClearAhem(t, "line-height:1", `<p class="translucent">A<span>A</span></p>`)
	if line, span := img.RGBAAt(6, 36), img.RGBAAt(18, 36); span != line {
		t.Errorf("background %v in the span, %v before it", span, line)
	}
}

// A box that declares `background: inherit` has the background of its
// parent's first-line style: that of ::first-line, which itself does not
// inherit the block's (LayoutObject::FirstLineStyleWithoutFallback, as
// above). The rectangles are Chrome 159's.
func TestInlineBoxInheritsFirstLineBackground(t *testing.T) {
	const inherit = `<span style="background:inherit;font-size:20px">A</span>`
	onLine, inBox := image.Rect(0, 46, 32, 58), image.Rect(0, 40, 32, 60)
	for _, c := range []struct {
		name, body string
		want       image.Rectangle
	}{
		{"inherit", `<p class="line">A` + inherit + `</p>`, inBox},
		{"background-color alone", `<p class="line">A<span style="background-color:inherit;font-size:20px">A</span></p>`, inBox},
		{"::before", `<p class="line before">A</p>`, inBox},
		{"from a box that inherits it", `<p class="line">A<span style="background:inherit">` + inherit + `</span></p>`, inBox},
		{"from a box without one", `<p class="line">A<span>` + inherit + `</span></p>`, onLine},
		{"from a box with background: none", `<p class="line">A<span style="background:none">` + inherit + `</span></p>`, onLine},
		{"animated", `<p class="line">A<span class="animated" style="background:inherit;font-size:20px">A</span></p>`, onLine},
		{"::before, animated", `<p class="line before animated">A</p>`, onLine},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := renderClearAhem(t, "line-height:2", c.body)
			if got := inkBounds(img); got != c.want {
				t.Errorf("painted %v, want %v", got, c.want)
			}
		})
	}

	// Above the ::first-line box, the block's own background shows once.
	img := renderClearAhem(t, "line-height:2", `<p class="clear" style="background:#00f8">A`+inherit+`</p>`)
	if block, box := img.RGBAAt(6, 42), img.RGBAAt(22, 42); box != block {
		t.Errorf("background %v in the box, %v beside it", box, block)
	}
}

// renderClearAhem renders body in a box of the given style 30px down the page,
// in transparent 12px Ahem.
func renderClearAhem(t *testing.T, style, body string) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><style>
body, p { margin: 0 }
div { position: absolute; top: 30px; left: 0; font: 12px Ahem; color: transparent }
.letter::first-letter, .line::first-line { background: black }
.translucent::first-line { background: #00f8 }
.clear::first-line { color: transparent }
.before::before { content: "A"; background: inherit; font-size: 20px }
span.animated, .animated::before { animation: clear 10s -5s paused }
@keyframes clear { from, to { background-color: transparent } }
</style><div style="`+style+`">`+body+`</div>`, 100, 100)
}
