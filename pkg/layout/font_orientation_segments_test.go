package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

func orientationTestStyle(writingMode, orientation string, more ...string) *css.Style {
	style := css.NewStyle()
	style.Set("font-family", "serif")
	style.Set("font-size", "20px")
	style.Set("writing-mode", writingMode)
	if orientation != "" {
		style.Set("text-orientation", orientation)
	}
	for i := 0; i < len(more); i += 2 {
		style.Set(more[i], more[i+1])
	}
	style.UpdateFont(text.NewCSSFontSelector(text.DefaultFontConfig()))
	return style
}

// spacedShapeResult is the shape result of content as the text of an item, with
// the spacing of style.
func spacedShapeResult(content string, style *css.Style, bidiLevel int, fonts text.FontConfig) *text.ShapeResult {
	result := textShapeResult(content, style, bidiLevel, fonts)
	if spacing := text.NewShapeResultSpacing(content, false); spacing.SetSpacing(style.GetLetterSpacing(), style.GetWordSpacing()) {
		result.ApplySpacing(spacing, 0)
	}
	return result
}

// Text under text-orientation: mixed is painted as one fragment for each run
// of upright or rotated characters (InlineNode::SegmentFontOrientation,
// core/layout/inline/inline_node.cc:1289-1329 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which together span the
// measured text. The font stays that of mixed.
func TestSegmentFontOrientation(t *testing.T) {
	fonts := text.DefaultFontConfig()
	const content = "ab あい c"
	for _, tc := range []struct{ writingMode, orientation, want string }{
		{"vertical-rl", "mixed", "ab |あい:upright| c"},
		{"vertical-lr", "", "ab |あい:upright| c"},
		{"vertical-rl", "upright", "ab あい c:upright"},
		{"vertical-rl", "sideways", "ab あい c:sideways"},
		{"sideways-rl", "mixed", "ab あい c"},
		{"horizontal-tb", "mixed", "ab あい c"},
	} {
		for _, level := range []int{0, 1} {
			style := orientationTestStyle(tc.writingMode, tc.orientation, "letter-spacing", "3px")
			result := spacedShapeResult(content, style, level, fonts)
			size := result.SnappedWidth().Float64()
			var got []string
			total := 0.0
			segments := segmentFontOrientation(content, size, style, result, level, fonts)
			for _, s := range segments {
				if s.offset != total {
					t.Errorf("%s %s level %d: %q is at %v, after %v of %v", tc.writingMode, tc.orientation, level, s.text, s.offset, total, size)
				}
				total += s.size
				run := s.text
				if to, _ := s.style.Get("text-orientation"); to != "" && to != "mixed" {
					run += ":" + to
				}
				if s.style.ChWidth != style.ChWidth {
					t.Errorf("%s %s: the font changed", tc.writingMode, tc.orientation)
				}
				got = append(got, run)
			}
			if level == 1 {
				slices.Reverse(got)
			}
			if joined := strings.Join(got, "|"); joined != tc.want || total != size {
				t.Errorf("%s %s: got %q, %v long, want %q, %v", tc.writingMode, tc.orientation, joined, total, tc.want, size)
			}
		}
	}
}

// Mixed text measures as its rotated characters do in a horizontal line and
// its upright ones do under text-orientation: upright, and letter-spacing
// goes between all of them.
func TestMeasureMixedOrientation(t *testing.T) {
	measure := func(s string, style *css.Style) float64 {
		return spacedShapeResult(s, style, 0, text.DefaultFontConfig()).Width
	}
	horizontal := orientationTestStyle("horizontal-tb", "")
	want := measure("ab ", horizontal) + measure("あい", orientationTestStyle("vertical-rl", "upright")) + measure("c", horizontal)
	if got := measure("ab あいc", orientationTestStyle("vertical-rl", "mixed")); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := measure("ab あいc", orientationTestStyle("vertical-rl", "mixed", "letter-spacing", "10px")); got != want+50 {
		t.Errorf("with letter-spacing: got %v, want %v", got, want+50)
	}
}

// A line breaks where it does when the text's orientation is all one: a
// change of orientation is no boundary to line breaking.
func TestMixedOrientationLineBreaks(t *testing.T) {
	for _, tc := range []struct{ name, content, css, want string }{
		{"a trailing space hangs", "漢字 漢字 abc", "height: 5.3em", "漢字 漢字|abc"},
		{"the trailing space is trimmed", "漢字 ab cd", "height: 4em", "漢字 ab|cd"},
		{"no line starts with a full stop", "漢字.", "height: 0.9em; word-break: break-all", "漢|字."},
		{"break-all fills the line", "abc漢字", "height: 2em; word-break: break-all", "abc|漢字"},
		{"a soft hyphen", "かな&shy;かな", "height: 3em; word-break: keep-all", "かな\u2010|かな"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(orientationTestLines(t, fmt.Sprintf(`<div id="t" style="font: 20px serif; writing-mode: vertical-rl; %s">%s</div>`, tc.css, tc.content)), "|")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A decoration's line is one across the segments of a fragment: only the
// first and the last one are its ends.
func TestOrientationSegmentDecorations(t *testing.T) {
	style := orientationTestStyle("vertical-rl", "mixed")
	style.AppliedTextDecorations = []css.AppliedTextDecoration{{}}
	var got []string
	fonts := text.DefaultFontConfig()
	for _, s := range segmentFontOrientation("a漢b", 40, style, textShapeResult("a漢b", style, 0, fonts), 0, fonts) {
		td := s.decorations(nil, 40)[0]
		if td.DecoratingBoxOffsetX != -s.offset || td.DecoratingBoxWidth != 40 {
			t.Errorf("%q: the decorating box is at %v, %v long", s.text, td.DecoratingBoxOffsetX, td.DecoratingBoxWidth)
		}
		got = append(got, strings.TrimSpace(fmt.Sprintln(s.text, td.IsFirstFragment, td.IsLastFragment, td.JoinedAtLeft, td.JoinedAtRight)))
	}
	if want := "a true false false true|漢 false false true true|b false true true false"; strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(got, "|"), want)
	}
	if style.AppliedTextDecorations[0].HasDecoratingBox {
		t.Error("the style's decorations changed")
	}
}

// With letter-spacing, a line whose trailing space is trimmed keeps room for
// all its characters.
func TestMixedOrientationTrimmedLetterSpacing(t *testing.T) {
	doc, err := html.Parse(`<div style="font: 20px serif; writing-mode: vertical-rl; letter-spacing: 10px">漢字漢字ab
</div>`)
	if err != nil {
		t.Fatal(err)
	}
	var heights []float64
	var walk func(*Box)
	walk = func(box *Box) {
		if box.Text != "" {
			heights = append(heights, box.Height)
		}
		for _, child := range box.Children {
			walk(child)
		}
	}
	for _, box := range NewLayoutEngine(800, 600).Layout(doc) {
		walk(box)
	}
	// Four characters with a space after each; two letters with one between.
	if len(heights) != 2 || heights[0] < 120 || heights[1] < 20 {
		t.Errorf("the segments are %v long", heights)
	}
}

// orientationTestLines returns the text of the lines page lays out, by the
// left edges of their text boxes, in vertical-rl.
func orientationTestLines(t *testing.T, page string) []string {
	t.Helper()
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	last := 0.0
	var walk func(*Box)
	walk = func(box *Box) {
		if box.Text != "" {
			if len(lines) == 0 || box.X+box.Width/2 < last-5 {
				lines = append(lines, "")
			}
			last = box.X + box.Width/2
			lines[len(lines)-1] += box.Text
		}
		for _, child := range box.Children {
			walk(child)
		}
	}
	for _, box := range NewLayoutEngine(800, 600).Layout(doc) {
		walk(box)
	}
	return lines
}
