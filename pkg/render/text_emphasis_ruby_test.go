package render_test

import (
	"bytes"
	"image"
	"os"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// TestTextEmphasisOverRubyMatchesNestedRuby: emphasized text that is a ruby
// base paints its marks past the ruby's annotation, where a ruby around
// that ruby has its own annotation. testdata/text_emphasis_ruby holds WPT's
// css-text-decor/text-emphasis-ruby-001.html to -004.html and their
// references with Latin letters for the Japanese ones (over, under, and
// the two in vertical-rl, which sit on the central baseline), and lang="en",
// so that they paint in the bundled serif font: in the font of lang="ja" a
// mark is wider than some of the letters, and only the reference's ruby
// makes room for it. Each reference writes the marks as the ruby
// text of a ruby whose base is the test's ruby.
//
// The vertical references move the marks up by a pixel: a mark has the middle
// of its glyph's box at the middle of the character, a ruby text the middle of
// its advance, and Chrome 159.0.8154.59 paints the marks of the tests a pixel
// before those of the unmoved references.
//
// The reference needs the ruby in the base drawn, with the outer annotation
// on the second ruby line (LogicalLineBuilder::PlaceRubyColumn,
// third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:
// 587-632 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the test needs the
// mark offset by the annotation of its base (TextPainter::SetEmphasisMark
// reading FragmentItem::AnnotationMetrics, core/paint/text_painter.cc:
// 510-543 @ the same SHA).
func TestTextEmphasisOverRubyMatchesNestedRuby(t *testing.T) {
	for _, name := range []string{"over", "under", "vertical-over", "vertical-under"} {
		t.Run(name, func(t *testing.T) {
			read := func(file string) string {
				t.Helper()
				src, err := os.ReadFile("testdata/text_emphasis_ruby/" + file)
				if err != nil {
					t.Fatal(err)
				}
				return string(src)
			}
			page := func(src string) *image.RGBA { return render.RenderPage(t, src, 400, 200) }
			src := read(name + ".html")
			test := page(src)
			// The comparison means something only if the marks are painted.
			unmarked := strings.Replace(src, "text-emphasis: circle", "text-emphasis: none", 1)
			if unmarked == src || bytes.Equal(test.Pix, page(unmarked).Pix) {
				t.Fatal("the test page paints no emphasis marks")
			}
			wantImagesWithin(t, test, page(read(name+"-ref.html")), 0, "the nested-ruby reference")
		})
	}
}
