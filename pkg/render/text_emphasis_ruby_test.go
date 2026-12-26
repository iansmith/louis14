package render_test

import (
	"bytes"
	"image"
	"os"
	"slices"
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
			ref := page(read(name + "-ref.html"))
			if !strings.HasPrefix(name, "vertical") {
				wantImagesWithin(t, test, ref, 0, "the nested-ruby reference")
				return
			}
			// An upright mark is not where the reference's ruby text is
			// along the line: its ink is centered on its character
			// (TestUprightEmphasisMarkInkIsCenteredOnItsCharacter).
			// Across the line, which is what this test is about, each
			// column holds the reference's ink. The comparison leaves
			// any distance along the line open, and is exact because
			// that distance is whole pixels: both glyphs are drawn on
			// whole pixel baselines.
			if got, want := columnInk(test), columnInk(ref); !slices.Equal(got, want) {
				t.Errorf("ink by column differs from the nested-ruby reference:\n got %v\nwant %v", got, want)
			}
		})
	}
}

// columnInk returns, for each column of img, the darkness of its pixels
// added up: what a shift of ink by whole pixels along a column leaves
// unchanged.
func columnInk(img *image.RGBA) []int {
	b := img.Bounds()
	ink := make([]int, b.Dx())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			ink[x-b.Min.X] += 3*255 - int(c.R) - int(c.G) - int(c.B)
		}
	}
	return ink
}
