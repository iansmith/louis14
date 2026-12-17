package render_test

import (
	"testing"

	"louis14/pkg/render"
)

// TestRotatedRunKeepsFractionalInlineOrigin checks that splitting rotated
// text into several runs does not move its glyphs. Blink paints each text
// fragment at its fractional physical offset through the writing-mode
// rotation, never snapping the inline origin to a pixel
// (TextFragmentPainter::Paint, core/paint/text_fragment_painter.cc:369-379,
// :516-522 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a run that starts
// at a fractional offset lands where the same glyphs land inside one run.
func TestRotatedRunKeepsFractionalInlineOrigin(t *testing.T) {
	for _, wm := range []string{"vertical-rl", "sideways-lr"} {
		t.Run(wm, func(t *testing.T) {
			page := func(content string) string {
				return `<!DOCTYPE html><html><body style="margin:0;background:white">` +
					`<div style="writing-mode:` + wm + `;font:bold 32px serif">` + content + `</div></body></html>`
			}
			split := render.RenderPage(t, page("the quick <span>brown</span> fox"), 100, 400)
			whole := render.RenderPage(t, page("the quick brown fox"), 100, 400)
			wantImagesWithin(t, split, whole, 0, "the same text as one run")
		})
	}
}
