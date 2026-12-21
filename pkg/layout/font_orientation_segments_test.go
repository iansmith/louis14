package layout

import (
	"fmt"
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
			wdm := NewWritingDirectionMode(style)
			fontSize, _, _, _, _ := fontPropsFromStyle(style)
			size := measureTextContent(content, fontSize, resolveFont(style, fonts), nil, 3, 0, measurementOrientation(style, wdm))
			var got []string
			total, start := 0.0, 0.0
			for _, s := range segmentFontOrientation(content, size, style, wdm, level, fonts) {
				if want := start; level == 0 && s.offset != want || level == 1 && s.offset != size-start-s.size {
					t.Errorf("%s %s level %d: %q is at %v, after %v of %v", tc.writingMode, tc.orientation, level, s.text, s.offset, want, size)
				}
				start += s.size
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
	style := orientationTestStyle("vertical-rl", "mixed")
	font := resolveFont(style, text.DefaultFontConfig())
	measure := func(s string, letterSpacing float64, orientation css.FontOrientation) float64 {
		return measureTextContent(s, 20, font, nil, letterSpacing, 0, orientation)
	}
	want := measure("ab ", 0, css.FontOrientationHorizontal) + measure("あい", 0, css.FontOrientationVerticalUpright) + measure("c", 0, css.FontOrientationHorizontal)
	if got := measure("ab あいc", 0, css.FontOrientationVerticalMixed); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := measure("ab あいc", 10, css.FontOrientationVerticalMixed); got != want+50 {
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
		{"a soft hyphen", "かな&shy;かな", "height: 3em; word-break: keep-all", "かな-|かな"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(orientationTestLines(t, fmt.Sprintf(`<div id="t" style="font: 20px serif; writing-mode: vertical-rl; %s">%s</div>`, tc.css, tc.content)), "|")
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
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
